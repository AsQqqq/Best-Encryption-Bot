package bot

import (
	"bytes"
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"html"
	"log"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"bestencryptionbot/internal/qrcode"
	"bestencryptionbot/internal/securemem"
	"bestencryptionbot/internal/telegram"
	"bestencryptionbot/internal/vault"
)

const (
	// Telegram text messages are limited to 4096 characters.
	maxPlaintextBytes  = 4000
	maxPassphraseBytes = 1024

	// Phrases shorter than this trigger a warning.
	minRecommendedPassphraseRunes = 16

	maxPassphraseAttempts = 3
	maxDecryptAttempts    = 3

	// Upload limits.
	maxVaultFileBytes = 64 * 1024
	maxKeyFileBytes   = 10 << 20

	// Upper bounds for Argon2id parameters accepted from uploaded vaults, so
	// a crafted vault cannot exhaust the server. The default vault uses
	// 256 MiB / 4 passes / 4 threads.
	maxVaultMemoryKiB = 512 * 1024
	maxVaultTime      = 8
	maxVaultThreads   = 8

	// Above this size results are sent as files instead of messages.
	maxInlineResultChars = 3500
	// Telegram limit for photo and document captions.
	maxCaptionChars = 1024
)

// Callback data of inline buttons.
const (
	cbEncrypt         = "enc"
	cbDecrypt         = "dec"
	cbEncPhrase       = "enc_phrase"
	cbEncKeyFile      = "enc_keyfile"
	cbEncSplit        = "enc_split"
	cbDecPhrase       = "dec_phrase"
	cbDecKeyFile      = "dec_keyfile"
	cbDecSplit        = "dec_split"
	cbHelp            = "help"
	cbAbout           = "about"
	cbMenu            = "menu"
	cbCancel          = "cancel"
	cbWeakOK          = "weak_ok"
	cbWeakRetry       = "weak_retry"
	cbKeyFileGenerate = "kf_gen"
	cbDelete          = "del"
	cbSplitPrefix     = "split:" // split:K:N
)

var splitPresets = []struct{ k, n int }{{2, 3}, {3, 5}, {4, 7}}

func encryptSteps(m mode) int {
	if m == modeKeyFile {
		return 4
	}
	return 3
}

func decryptSteps(m mode) int {
	if m == modeKeyFile {
		return 3
	}
	return 2
}

func (b *Bot) handle(ctx context.Context, s *session, u telegram.Update) {
	if u.CallbackQuery != nil {
		b.onCallback(ctx, s, u.CallbackQuery)
		return
	}
	m := u.Message
	if m == nil {
		return
	}
	if cmd := command(m.Text); cmd != "" && b.onCommand(ctx, s, m, cmd) {
		return
	}

	switch s.state {
	case stEncChooseType:
		b.deleteUserMessage(ctx, m) // may contain a secret typed too early
		b.sendText(ctx, s.chatID, msgUseButtons, kbEncTypes())
	case stDecChooseType:
		b.deleteUserMessage(ctx, m)
		b.sendText(ctx, s.chatID, msgUseButtons, kbDecTypes())
	case stEncSplitParams:
		b.onSplitParams(ctx, s, m)
	case stEncText:
		b.onPlaintext(ctx, s, m)
	case stEncPass:
		b.onNewPassphrase(ctx, s, m)
	case stEncWeak:
		b.deleteUserMessage(ctx, m)
		b.sendText(ctx, s.chatID, msgUseButtons, kbWeak())
	case stEncRepeat:
		b.onRepeatPassphrase(ctx, s, m)
	case stEncKeyFile:
		b.onEncryptKeyFile(ctx, s, m)
	case stDecVault:
		b.onVault(ctx, s, m)
	case stDecKeyFile:
		b.onDecryptKeyFile(ctx, s, m)
	case stDecPass:
		b.onDecryptPassphrase(ctx, s, m)
	case stDecShares:
		b.onShares(ctx, s, m)
	default:
		b.sendText(ctx, s.chatID, msgMenu, kbMenu())
	}
}

// command extracts a bot command such as "/start" (without @botname).
func command(text string) string {
	if !strings.HasPrefix(text, "/") {
		return ""
	}
	cmd := strings.Fields(text)[0]
	if i := strings.IndexByte(cmd, '@'); i >= 0 {
		cmd = cmd[:i]
	}
	return strings.ToLower(cmd)
}

// onCommand handles known commands and reports whether it did. Unknown
// "commands" fall through to the state handlers, because a seed phrase may
// legitimately start with "/".
func (b *Bot) onCommand(ctx context.Context, s *session, m *telegram.Message, cmd string) bool {
	switch cmd {
	case "/start":
		s.reset()
		b.sendText(ctx, s.chatID, msgWelcome, kbMenu())
	case "/menu":
		s.reset()
		b.sendText(ctx, s.chatID, msgMenu, kbMenu())
	case "/help":
		b.sendText(ctx, s.chatID, msgHelp, kbMenu())
	case "/about":
		b.sendText(ctx, s.chatID, msgAbout, kbAbout())
	case "/encrypt":
		b.startEncryptChoice(ctx, s)
	case "/encrypt_phrase":
		b.startEncrypt(ctx, s, modePhrase)
	case "/encrypt_keyfile":
		b.startEncrypt(ctx, s, modeKeyFile)
	case "/encrypt_split":
		b.startEncrypt(ctx, s, modeSplit)
	case "/decrypt":
		b.startDecryptChoice(ctx, s)
	case "/decrypt_phrase":
		b.startDecrypt(ctx, s, modePhrase)
	case "/decrypt_keyfile":
		b.startDecrypt(ctx, s, modeKeyFile)
	case "/decrypt_split":
		b.startDecrypt(ctx, s, modeSplit)
	case "/cancel":
		s.reset()
		b.sendText(ctx, s.chatID, msgCancelled, kbMenu())
	case "/stats":
		// Private chats only, so the chat ID is the user ID. For everyone
		// else the command does not exist.
		if !b.cfg.Admins[s.chatID] {
			return false
		}
		b.sendText(ctx, s.chatID, b.renderStats(), nil)
	default:
		return false
	}
	return true
}

func (b *Bot) onCallback(ctx context.Context, s *session, cq *telegram.CallbackQuery) {
	_ = b.api.AnswerCallbackQuery(ctx, cq.ID, "")
	switch cq.Data {
	case cbEncrypt:
		b.startEncryptChoice(ctx, s)
	case cbDecrypt:
		b.startDecryptChoice(ctx, s)
	case cbEncPhrase:
		b.startEncrypt(ctx, s, modePhrase)
	case cbEncKeyFile:
		b.startEncrypt(ctx, s, modeKeyFile)
	case cbEncSplit:
		b.startEncrypt(ctx, s, modeSplit)
	case cbDecPhrase:
		b.startDecrypt(ctx, s, modePhrase)
	case cbDecKeyFile:
		b.startDecrypt(ctx, s, modeKeyFile)
	case cbDecSplit:
		b.startDecrypt(ctx, s, modeSplit)
	case cbHelp:
		b.sendText(ctx, s.chatID, msgHelp, kbMenu())
	case cbAbout:
		b.sendText(ctx, s.chatID, msgAbout, kbAbout())
	case cbMenu:
		s.reset()
		b.sendText(ctx, s.chatID, msgMenu, kbMenu())
	case cbCancel:
		s.reset()
		b.sendText(ctx, s.chatID, msgCancelled, kbMenu())
	case cbWeakOK:
		if s.state == stEncWeak && s.pass != nil {
			s.state = stEncRepeat
			b.sendText(ctx, s.chatID, fmt.Sprintf(msgEncAskRepeat, 3, encryptSteps(s.mode)), kbCancel())
		}
	case cbWeakRetry:
		if s.state == stEncWeak {
			s.pass.Destroy()
			s.pass = nil
			s.state = stEncPass
			b.sendText(ctx, s.chatID, msgEncAskPassAgain, kbCancel())
		}
	case cbKeyFileGenerate:
		if s.state == stEncKeyFile {
			b.generateKeyFile(ctx, s)
		}
	case cbDelete:
		if cq.Message != nil {
			b.deleter.cancel(cq.Message.Chat.ID, cq.Message.MessageID)
			_ = b.api.DeleteMessage(ctx, cq.Message.Chat.ID, cq.Message.MessageID)
		}
	default:
		if s.state == stEncSplitParams && strings.HasPrefix(cq.Data, cbSplitPrefix) {
			var k, n int
			if _, err := fmt.Sscanf(strings.TrimPrefix(cq.Data, cbSplitPrefix), "%d:%d", &k, &n); err == nil {
				b.setSplitParams(ctx, s, k, n)
			}
		}
	}
}

// ---------------------------------------------------------------------------
// Encrypt
// ---------------------------------------------------------------------------

func (b *Bot) startEncryptChoice(ctx context.Context, s *session) {
	s.reset()
	s.state = stEncChooseType
	b.sendText(ctx, s.chatID, msgEncChooseType, kbEncTypes())
}

func (b *Bot) startEncrypt(ctx context.Context, s *session, m mode) {
	s.reset()
	s.mode = m
	if m == modeSplit {
		s.state = stEncSplitParams
		b.sendText(ctx, s.chatID, msgSplitAskParams, kbSplit())
		return
	}
	s.state = stEncText
	b.sendText(ctx, s.chatID, fmt.Sprintf(msgEncAskText, 1, encryptSteps(m)), kbCancel())
}

var splitParamsRe = regexp.MustCompile(`^\s*(\d{1,2})\D+(\d{1,2})\s*$`)

func (b *Bot) onSplitParams(ctx context.Context, s *session, m *telegram.Message) {
	match := splitParamsRe.FindStringSubmatch(m.Text)
	if match == nil {
		b.deleteUserMessage(ctx, m)
		b.sendText(ctx, s.chatID, msgSplitBadParams, kbSplit())
		return
	}
	k, _ := strconv.Atoi(match[1])
	n, _ := strconv.Atoi(match[2])
	b.setSplitParams(ctx, s, k, n)
}

func (b *Bot) setSplitParams(ctx context.Context, s *session, k, n int) {
	if n < vault.MinShares || n > vault.MaxShares || k < 2 || k > n {
		b.sendText(ctx, s.chatID, msgSplitBadParams, kbSplit())
		return
	}
	s.threshold, s.count = k, n
	s.state = stEncText
	b.sendText(ctx, s.chatID, fmt.Sprintf(msgSplitAskText, k, n), kbCancel())
}

func (b *Bot) onPlaintext(ctx context.Context, s *session, m *telegram.Message) {
	b.deleteUserMessage(ctx, m)
	text := m.Text
	if strings.TrimSpace(text) == "" {
		b.sendText(ctx, s.chatID, msgSendAsText, kbCancel())
		return
	}
	if len(text) > maxPlaintextBytes {
		b.sendText(ctx, s.chatID, fmt.Sprintf(msgTextTooLong, maxPlaintextBytes), kbCancel())
		return
	}
	buf, err := securemem.FromString(text)
	if err != nil {
		b.fail(ctx, s, err)
		return
	}
	s.plaintext = buf
	if s.mode == modeSplit {
		b.doSplit(ctx, s)
		return
	}
	s.state = stEncPass
	words := len(strings.Fields(text))
	b.sendText(ctx, s.chatID, fmt.Sprintf(msgEncAskPass, words, len(text), 2, encryptSteps(s.mode)), kbCancel())
}

func (b *Bot) onNewPassphrase(ctx context.Context, s *session, m *telegram.Message) {
	b.deleteUserMessage(ctx, m)
	if m.Text == "" {
		b.sendText(ctx, s.chatID, msgSendAsText, kbCancel())
		return
	}
	if len(m.Text) > maxPassphraseBytes {
		b.sendText(ctx, s.chatID, msgPassTooLong, kbCancel())
		return
	}
	pass, err := securemem.FromString(m.Text)
	if err != nil {
		b.fail(ctx, s, err)
		return
	}
	s.pass = pass

	level, verdict := passphraseStrength(pass.Bytes())
	meter := strengthMeter(level, verdict)
	runes := utf8.RuneCount(pass.Bytes())
	// With a key file the phrase is not the only secret, so weak phrases are
	// shown on the meter but not questioned.
	if s.mode == modePhrase && (runes < minRecommendedPassphraseRunes || level <= 1) {
		s.state = stEncWeak
		b.sendText(ctx, s.chatID, fmt.Sprintf(msgEncWeak, meter, runes), kbWeak())
		return
	}
	s.state = stEncRepeat
	b.sendText(ctx, s.chatID, meter+"\n\n"+fmt.Sprintf(msgEncAskRepeat, 3, encryptSteps(s.mode)), kbCancel())
}

func (b *Bot) onRepeatPassphrase(ctx context.Context, s *session, m *telegram.Message) {
	b.deleteUserMessage(ctx, m)
	repeat := []byte(m.Text)
	match := s.pass != nil && subtle.ConstantTimeCompare(s.pass.Bytes(), repeat) == 1
	securemem.Wipe(repeat)
	if !match {
		s.attempts++
		s.pass.Destroy()
		s.pass = nil
		if s.attempts >= maxPassphraseAttempts {
			s.reset()
			b.sendText(ctx, s.chatID, msgEncMismatchFinal, kbMenu())
			return
		}
		s.state = stEncPass
		b.sendText(ctx, s.chatID, msgEncMismatch, kbCancel())
		return
	}
	if s.mode == modeKeyFile {
		s.state = stEncKeyFile
		b.sendText(ctx, s.chatID, fmt.Sprintf(msgEncAskKeyFile, 4, 4), kbKeyFile())
		return
	}
	b.doEncrypt(ctx, s)
}

func (b *Bot) onEncryptKeyFile(ctx context.Context, s *session, m *telegram.Message) {
	kf, ok := b.receiveKeyFile(ctx, s, m, kbKeyFile())
	if !ok {
		return
	}
	s.keyFile = kf
	b.doEncrypt(ctx, s)
}

func (b *Bot) generateKeyFile(ctx context.Context, s *session) {
	data, err := vault.GenerateKeyFile()
	if err != nil {
		b.fail(ctx, s, err)
		return
	}
	defer securemem.Wipe(data)
	name := fmt.Sprintf("best-encryption-%s.key", time.Now().UTC().Format("20060102-150405"))
	// Not protected: the user must be able to download and keep it.
	if _, err := b.api.SendDocument(ctx, s.chatID, name, data, msgKeyFileGenerated,
		telegram.MessageOptions{Markup: kbDelete()}); err != nil {
		b.fail(ctx, s, err)
		return
	}
	kf, err := vault.NewKeyFile(data)
	if err != nil {
		b.fail(ctx, s, err)
		return
	}
	b.stats.keyFilesMade.Add(1)
	s.keyFile = kf
	b.doEncrypt(ctx, s)
}

func (b *Bot) doEncrypt(ctx context.Context, s *session) {
	defer s.reset()

	if !b.allow(ctx, s, kbMenu()) {
		return
	}
	release := b.acquire(ctx, s.chatID)
	if release == nil {
		b.stats.busy.Add(1)
		b.sendText(ctx, s.chatID, msgBusy, kbMenu())
		return
	}
	status := b.sendText(ctx, s.chatID, msgEncWorking, nil)

	start := time.Now()
	var blob []byte
	var err error
	if s.mode == modeKeyFile {
		blob, err = vault.EncryptWithKeyFile(s.plaintext.Bytes(), s.pass.Bytes(), s.keyFile, vault.DefaultParams)
	} else {
		blob, err = vault.Encrypt(s.plaintext.Bytes(), s.pass.Bytes(), vault.DefaultParams)
	}
	if err == nil {
		// Self-check: the vault must decrypt back to the original text.
		var check *securemem.Buffer
		if s.mode == modeKeyFile {
			check, err = vault.DecryptWithKeyFile(blob, s.pass.Bytes(), s.keyFile)
		} else {
			check, err = vault.Decrypt(blob, s.pass.Bytes())
		}
		if err == nil && subtle.ConstantTimeCompare(check.Bytes(), s.plaintext.Bytes()) != 1 {
			err = errors.New("self-check mismatch")
		}
		check.Destroy()
	}
	release()
	b.stats.observeKDF(time.Since(start))

	if err != nil {
		b.stats.internalError.Add(1)
		b.updateStatus(ctx, s.chatID, status, msgEncFailed)
		log.Printf("encrypt: %v", err)
		b.sendText(ctx, s.chatID, msgMenu, kbMenu())
		return
	}
	b.updateStatus(ctx, s.chatID, status, msgEncDone)
	b.stats.encrypted[s.mode].Add(1)

	ts := time.Now().UTC().Format("20060102-150405")
	b.sendArtifact(ctx, s.chatID, "Your vault", vault.Armor(blob), "vault-"+ts+".vault")
	done := msgVaultDone
	if s.mode == modeKeyFile {
		done = msgVaultDoneKeyFile
	}
	b.sendText(ctx, s.chatID, done, kbMenu())
}

func (b *Bot) doSplit(ctx context.Context, s *session) {
	defer s.reset()

	if !b.allow(ctx, s, kbMenu()) {
		return
	}
	k, n := s.threshold, s.count
	shares, err := vault.Split(s.plaintext.Bytes(), k, n)
	if err == nil {
		// Self-check with two different groups of K shares.
		for _, group := range [][][]byte{shares[:k], shares[n-k:]} {
			plain, cerr := vault.Combine(group)
			if cerr != nil {
				err = cerr
				break
			}
			ok := subtle.ConstantTimeCompare(plain.Bytes(), s.plaintext.Bytes()) == 1
			plain.Destroy()
			if !ok {
				err = errors.New("self-check mismatch")
				break
			}
		}
	}
	if err != nil {
		b.stats.internalError.Add(1)
		log.Printf("split: %v", err)
		b.sendText(ctx, s.chatID, msgEncFailed, kbMenu())
		return
	}
	b.stats.encrypted[modeSplit].Add(1)

	b.sendText(ctx, s.chatID, fmt.Sprintf(msgSplitDone, n, k), nil)
	for i, sh := range shares {
		title := fmt.Sprintf("Share %d of %d", i+1, n)
		b.sendArtifact(ctx, s.chatID, title, vault.Armor(sh), fmt.Sprintf("share-%d-of-%d.share", i+1, n))
	}
	b.sendText(ctx, s.chatID, fmt.Sprintf(msgSplitAdvice, k, n), kbMenu())
}

// sendArtifact sends a vault or share as a QR code (with the text in the
// caption when it fits) and as a file.
func (b *Bot) sendArtifact(ctx context.Context, chatID int64, title, armored, fileName string) {
	pre := "<b>" + title + "</b>\n<pre>" + html.EscapeString(armored) + "</pre>"
	textSent := false

	if png, err := qrcode.PNG(armored); err == nil {
		caption := "<b>" + title + "</b>"
		// Caption limit counts visible characters; armor needs no escaping.
		if utf8.RuneCountInString(title)+1+len(armored) <= maxCaptionChars {
			caption = pre
			textSent = true
		}
		if _, err := b.api.SendPhoto(ctx, chatID, "qr.png", png, caption, telegram.MessageOptions{}); err != nil {
			log.Printf("send QR: %v", err)
			textSent = false
		}
	}
	if !textSent && len(pre) <= maxInlineResultChars {
		b.sendText(ctx, chatID, pre, nil)
	}
	if _, err := b.api.SendDocument(ctx, chatID, fileName, []byte(armored), "<b>"+title+"</b>, file", telegram.MessageOptions{}); err != nil {
		log.Printf("send file: %v", err)
	}
}

// ---------------------------------------------------------------------------
// Decrypt
// ---------------------------------------------------------------------------

func (b *Bot) startDecryptChoice(ctx context.Context, s *session) {
	s.reset()
	s.state = stDecChooseType
	b.sendText(ctx, s.chatID, msgDecChooseType, kbDecTypes())
}

func (b *Bot) startDecrypt(ctx context.Context, s *session, m mode) {
	s.reset()
	s.mode = m
	if m == modeSplit {
		s.state = stDecShares
		b.sendText(ctx, s.chatID, msgDecAskShares, kbCancel())
		return
	}
	s.state = stDecVault
	b.sendText(ctx, s.chatID, fmt.Sprintf(msgDecAskVault, 1, decryptSteps(m)), kbCancel())
}

// readArmoredInput returns the text of a message or the content of an
// uploaded vault/share file.
func (b *Bot) readArmoredInput(ctx context.Context, s *session, m *telegram.Message) ([]byte, bool) {
	switch {
	case m.Document != nil:
		if m.Document.FileSize > maxVaultFileBytes {
			b.sendText(ctx, s.chatID, msgVaultTooLarge, kbCancel())
			return nil, false
		}
		data, err := b.download(ctx, m.Document.FileID, maxVaultFileBytes)
		if err != nil {
			b.sendText(ctx, s.chatID, msgDownloadFailed, kbCancel())
			return nil, false
		}
		return data, true
	case m.Text != "":
		if len(m.Text) > maxVaultFileBytes {
			b.sendText(ctx, s.chatID, msgVaultTooLarge, kbCancel())
			return nil, false
		}
		return []byte(m.Text), true
	default:
		return nil, false
	}
}

func (b *Bot) download(ctx context.Context, fileID string, limit int64) ([]byte, error) {
	f, err := b.api.GetFile(ctx, fileID)
	if err != nil {
		log.Printf("get file: %v", err)
		return nil, err
	}
	data, err := b.api.DownloadFile(ctx, f.FilePath, limit)
	if err != nil {
		log.Printf("download: %v", err)
		return nil, err
	}
	return data, nil
}

func (b *Bot) onVault(ctx context.Context, s *session, m *telegram.Message) {
	data, ok := b.readArmoredInput(ctx, s, m)
	if !ok {
		if m.Document == nil && m.Text == "" {
			b.sendText(ctx, s.chatID, fmt.Sprintf(msgDecAskVault, 1, decryptSteps(s.mode)), kbCancel())
		}
		return
	}
	blobs, err := vault.DearmorAll(data)
	if err != nil {
		b.sendText(ctx, s.chatID, msgNotAVault, kbCancel())
		return
	}
	if vault.KindOf(blobs[0]) == vault.KindShare {
		b.deleteUserMessage(ctx, m)
		s.mode = modeSplit
		s.state = stDecShares
		b.sendText(ctx, s.chatID, msgSwitchedToShares, nil)
		b.addShares(ctx, s, blobs)
		return
	}
	if len(blobs) != 1 {
		b.sendText(ctx, s.chatID, msgOneVault, kbCancel())
		return
	}
	blob := blobs[0]
	p, err := vault.PeekParams(blob)
	if err != nil {
		b.sendText(ctx, s.chatID, msgNotAVault, kbCancel())
		return
	}
	if p.MemoryKiB > maxVaultMemoryKiB || p.Time > maxVaultTime || p.Threads > maxVaultThreads {
		s.reset()
		b.sendText(ctx, s.chatID, msgVaultTooCostly, kbMenu())
		return
	}

	switch kind := vault.KindOf(blob); {
	case kind == vault.KindKeyFile && s.mode != modeKeyFile:
		s.mode = modeKeyFile
		b.sendText(ctx, s.chatID, msgSwitchedToKeyFile, nil)
	case kind == vault.KindPhrase && s.mode == modeKeyFile:
		s.mode = modePhrase
		b.sendText(ctx, s.chatID, msgSwitchedToPhrase, nil)
	}

	s.blob = blob
	s.attempts = 0
	total := decryptSteps(s.mode)
	if s.mode == modeKeyFile {
		s.state = stDecKeyFile
		b.sendText(ctx, s.chatID, fmt.Sprintf(msgDecAskKeyFile, 2, total), kbCancel())
		return
	}
	s.state = stDecPass
	b.sendText(ctx, s.chatID, "Vault loaded.\n\n"+fmt.Sprintf(msgDecAskPass, 2, total), kbCancel())
}

func (b *Bot) onDecryptKeyFile(ctx context.Context, s *session, m *telegram.Message) {
	kf, ok := b.receiveKeyFile(ctx, s, m, kbCancel())
	if !ok {
		return
	}
	s.keyFile = kf
	s.state = stDecPass
	b.sendText(ctx, s.chatID, fmt.Sprintf(msgDecAskPass, 3, 3), kbCancel())
}

// receiveKeyFile downloads and hashes a key file sent as a document, then
// deletes the user's message. Only the SHA-256 digest is kept.
func (b *Bot) receiveKeyFile(ctx context.Context, s *session, m *telegram.Message, retry *telegram.InlineKeyboardMarkup) (*vault.KeyFile, bool) {
	defer b.deleteUserMessage(ctx, m)
	switch {
	case len(m.Photo) > 0:
		b.sendText(ctx, s.chatID, msgKeyFileAsPhoto, retry)
		return nil, false
	case m.Document == nil:
		b.sendText(ctx, s.chatID, msgSendKeyFile, retry)
		return nil, false
	case m.Document.FileSize > maxKeyFileBytes:
		b.sendText(ctx, s.chatID, msgKeyFileTooLarge, retry)
		return nil, false
	}
	data, err := b.download(ctx, m.Document.FileID, maxKeyFileBytes)
	if err != nil {
		b.sendText(ctx, s.chatID, msgDownloadFailed, retry)
		return nil, false
	}
	defer securemem.Wipe(data)
	kf, err := vault.NewKeyFile(data)
	if err != nil {
		b.sendText(ctx, s.chatID, msgKeyFileEmpty, retry)
		return nil, false
	}
	b.sendText(ctx, s.chatID, msgKeyFileReceived, nil)
	return kf, true
}

func (b *Bot) onDecryptPassphrase(ctx context.Context, s *session, m *telegram.Message) {
	b.deleteUserMessage(ctx, m)
	if m.Text == "" {
		b.sendText(ctx, s.chatID, msgSendAsText, kbCancel())
		return
	}
	if len(m.Text) > maxPassphraseBytes {
		b.sendText(ctx, s.chatID, msgPassTooLong, kbCancel())
		return
	}
	// The vault (and key file) are kept, so the user can retry after the wait.
	if !b.allow(ctx, s, kbCancel()) {
		return
	}

	pass, err := securemem.FromString(m.Text)
	if err != nil {
		b.fail(ctx, s, err)
		return
	}
	release := b.acquire(ctx, s.chatID)
	if release == nil {
		pass.Destroy()
		b.stats.busy.Add(1)
		b.sendText(ctx, s.chatID, msgBusy, kbCancel())
		return
	}
	status := b.sendText(ctx, s.chatID, msgDecWorking, nil)
	start := time.Now()
	var plain *securemem.Buffer
	if s.mode == modeKeyFile {
		plain, err = vault.DecryptWithKeyFile(s.blob, pass.Bytes(), s.keyFile)
	} else {
		plain, err = vault.Decrypt(s.blob, pass.Bytes())
	}
	pass.Destroy()
	release()
	b.stats.observeKDF(time.Since(start))
	if status != nil {
		_ = b.api.DeleteMessage(ctx, s.chatID, status.MessageID)
	}

	if errors.Is(err, vault.ErrDecrypt) || errors.Is(err, vault.ErrDecryptKeyFile) {
		b.stats.wrongSecret.Add(1)
		s.attempts++
		if s.attempts >= maxDecryptAttempts {
			b.stats.failedFinal.Add(1)
			s.reset()
			b.sendText(ctx, s.chatID, msgDecWrongFinal, kbMenu())
			return
		}
		wrong := msgDecWrong
		if s.mode == modeKeyFile {
			wrong = msgDecWrongKeyFile
		}
		b.sendText(ctx, s.chatID, fmt.Sprintf(wrong, s.attempts, maxDecryptAttempts), kbCancel())
		return
	}
	if err != nil {
		b.fail(ctx, s, err)
		return
	}
	defer plain.Destroy()
	defer s.reset()

	b.stats.decrypted[s.mode].Add(1)
	b.sendResult(ctx, s.chatID, plain.Bytes())
	b.sendText(ctx, s.chatID, msgMenu, kbMenu())
}

func (b *Bot) onShares(ctx context.Context, s *session, m *telegram.Message) {
	data, ok := b.readArmoredInput(ctx, s, m)
	b.deleteUserMessage(ctx, m) // shares are secret material
	if !ok {
		if m.Document == nil && m.Text == "" {
			b.sendText(ctx, s.chatID, msgDecAskShares, kbCancel())
		}
		return
	}
	blobs, err := vault.DearmorAll(data)
	if err != nil {
		b.sendText(ctx, s.chatID, msgNotAShare, kbCancel())
		return
	}
	b.addShares(ctx, s, blobs)
}

// addShares adds shares to the session and restores the text as soon as
// enough shares from one split are present.
func (b *Bot) addShares(ctx context.Context, s *session, blobs [][]byte) {
	for _, blob := range blobs {
		info, err := vault.InspectShare(blob)
		if err != nil {
			if errors.Is(err, vault.ErrNotAShare) {
				b.sendText(ctx, s.chatID, msgVaultInShares, nil)
			} else {
				b.sendText(ctx, s.chatID, msgNotAShare, nil)
			}
			continue
		}
		if len(s.infos) > 0 && !info.SameSet(s.infos[0]) {
			b.sendText(ctx, s.chatID, msgShareMixed, nil)
			continue
		}
		duplicate := false
		for _, have := range s.infos {
			if have.Index == info.Index {
				duplicate = true
				break
			}
		}
		if duplicate {
			b.sendText(ctx, s.chatID, msgShareDuplicate, nil)
			continue
		}
		s.shares = append(s.shares, bytes.Clone(blob))
		s.infos = append(s.infos, info)
	}

	if len(s.infos) == 0 {
		b.sendText(ctx, s.chatID, msgDecAskShares, kbCancel())
		return
	}
	need := s.infos[0].Threshold
	if len(s.shares) < need {
		b.sendText(ctx, s.chatID, fmt.Sprintf(msgShareProgress, len(s.shares), need, need-len(s.shares)), kbCancel())
		return
	}

	defer s.reset()
	plain, err := vault.Combine(s.shares)
	if err != nil {
		b.stats.wrongSecret.Add(1)
		b.sendText(ctx, s.chatID, msgSharesCorrupted, kbMenu())
		return
	}
	defer plain.Destroy()
	b.stats.decrypted[modeSplit].Add(1)
	b.sendResult(ctx, s.chatID, plain.Bytes())
	b.sendText(ctx, s.chatID, msgMenu, kbMenu())
}

// sendResult shows decrypted text as a spoiler (or a file when long),
// protected from forwarding, and schedules its deletion.
func (b *Bot) sendResult(ctx context.Context, chatID int64, plain []byte) {
	opts := telegram.MessageOptions{Markup: kbDelete(), Protect: true}
	ttl := b.cfg.ResultTTL
	escaped := html.EscapeString(string(plain))

	var msg *telegram.Message
	var err error
	if len(escaped) <= maxInlineResultChars {
		text := fmt.Sprintf(msgDecResult, humanDuration(ttl)) + "\n\n<tg-spoiler>" + escaped + "</tg-spoiler>"
		msg, err = b.api.SendMessage(ctx, chatID, text, opts)
	} else {
		caption := fmt.Sprintf(msgDecResultFile, humanDuration(ttl))
		msg, err = b.api.SendDocument(ctx, chatID, "decrypted.txt", plain, caption, opts)
	}
	if err != nil {
		log.Printf("send result: %v", err)
		b.sendText(ctx, chatID, msgSendResultFailed, nil)
		return
	}
	b.deleter.schedule(chatID, msg.MessageID, ttl)
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

// allow applies the per-user rate limit and tells the user when it is hit.
func (b *Bot) allow(ctx context.Context, s *session, markup *telegram.InlineKeyboardMarkup) bool {
	if ok, wait := b.limiter.allow(s.chatID); !ok {
		b.stats.rateLimited.Add(1)
		b.sendText(ctx, s.chatID, fmt.Sprintf(msgRateLimited, humanDuration(wait)), markup)
		return false
	}
	return true
}

func (b *Bot) fail(ctx context.Context, s *session, err error) {
	b.stats.internalError.Add(1)
	log.Printf("internal error: %v", err)
	s.reset()
	b.sendText(ctx, s.chatID, msgInternalError, kbMenu())
}

func (b *Bot) updateStatus(ctx context.Context, chatID int64, status *telegram.Message, text string) {
	if status == nil {
		b.sendText(ctx, chatID, text, nil)
		return
	}
	if err := b.api.EditMessageText(ctx, chatID, status.MessageID, text, nil); err != nil {
		b.sendText(ctx, chatID, text, nil)
	}
}

func humanDuration(d time.Duration) string {
	if d < time.Minute {
		secs := int(d.Round(time.Second).Seconds())
		if secs < 1 {
			secs = 1
		}
		return fmt.Sprintf("%d s", secs)
	}
	return fmt.Sprintf("%d min", int((d+time.Minute-1)/time.Minute))
}

func strengthMeter(level int, verdict string) string {
	cells := []string{"⬜", "⬜", "⬜", "⬜"}
	fill := "🟥"
	switch {
	case level == 2:
		fill = "🟨"
	case level >= 3:
		fill = "🟩"
	}
	for i := 0; i < level && i < len(cells); i++ {
		cells[i] = fill
	}
	return "Strength: " + strings.Join(cells, "") + " <b>" + verdict + "</b>"
}

// ---------------------------------------------------------------------------
// Keyboards
// ---------------------------------------------------------------------------

func kbMenu() *telegram.InlineKeyboardMarkup {
	return &telegram.InlineKeyboardMarkup{InlineKeyboard: [][]telegram.InlineKeyboardButton{
		{{Text: "Encrypt", CallbackData: cbEncrypt}, {Text: "Decrypt", CallbackData: cbDecrypt}},
		{{Text: "How it works", CallbackData: cbHelp}, {Text: "About", CallbackData: cbAbout}},
		{{Text: "Download the desktop app", URL: linkAppReleases}},
	}}
}

func kbEncTypes() *telegram.InlineKeyboardMarkup {
	return &telegram.InlineKeyboardMarkup{InlineKeyboard: [][]telegram.InlineKeyboardButton{
		{{Text: "Seed phrase", CallbackData: cbEncPhrase}},
		{{Text: "Seed phrase + key file", CallbackData: cbEncKeyFile}},
		{{Text: "Split into shares", CallbackData: cbEncSplit}},
		{{Text: "Cancel", CallbackData: cbCancel}},
	}}
}

func kbDecTypes() *telegram.InlineKeyboardMarkup {
	return &telegram.InlineKeyboardMarkup{InlineKeyboard: [][]telegram.InlineKeyboardButton{
		{{Text: "Seed phrase", CallbackData: cbDecPhrase}},
		{{Text: "Seed phrase + key file", CallbackData: cbDecKeyFile}},
		{{Text: "Restore from shares", CallbackData: cbDecSplit}},
		{{Text: "Cancel", CallbackData: cbCancel}},
	}}
}

func kbSplit() *telegram.InlineKeyboardMarkup {
	row := make([]telegram.InlineKeyboardButton, 0, len(splitPresets))
	for _, p := range splitPresets {
		row = append(row, telegram.InlineKeyboardButton{
			Text:         fmt.Sprintf("%d of %d", p.k, p.n),
			CallbackData: fmt.Sprintf("%s%d:%d", cbSplitPrefix, p.k, p.n),
		})
	}
	return &telegram.InlineKeyboardMarkup{InlineKeyboard: [][]telegram.InlineKeyboardButton{
		row,
		{{Text: "Cancel", CallbackData: cbCancel}},
	}}
}

func kbKeyFile() *telegram.InlineKeyboardMarkup {
	return &telegram.InlineKeyboardMarkup{InlineKeyboard: [][]telegram.InlineKeyboardButton{
		{{Text: "Generate a key file", CallbackData: cbKeyFileGenerate}},
		{{Text: "Cancel", CallbackData: cbCancel}},
	}}
}

func kbAbout() *telegram.InlineKeyboardMarkup {
	return &telegram.InlineKeyboardMarkup{InlineKeyboard: [][]telegram.InlineKeyboardButton{
		{{Text: "Desktop app", URL: linkAppReleases}, {Text: "Bot source", URL: linkBot}},
		{{Text: "Developer", URL: linkDeveloper}},
		{{Text: "Back to menu", CallbackData: cbMenu}},
	}}
}

func kbCancel() *telegram.InlineKeyboardMarkup {
	return &telegram.InlineKeyboardMarkup{InlineKeyboard: [][]telegram.InlineKeyboardButton{
		{{Text: "Cancel", CallbackData: cbCancel}},
	}}
}

func kbWeak() *telegram.InlineKeyboardMarkup {
	return &telegram.InlineKeyboardMarkup{InlineKeyboard: [][]telegram.InlineKeyboardButton{
		{{Text: "Enter another phrase", CallbackData: cbWeakRetry}},
		{{Text: "Use it anyway", CallbackData: cbWeakOK}},
		{{Text: "Cancel", CallbackData: cbCancel}},
	}}
}

func kbDelete() *telegram.InlineKeyboardMarkup {
	return &telegram.InlineKeyboardMarkup{InlineKeyboard: [][]telegram.InlineKeyboardButton{
		{{Text: "Delete now", CallbackData: cbDelete}},
	}}
}

var botCommands = []telegram.BotCommand{
	{Command: "encrypt", Description: "Encrypt: choose the type"},
	{Command: "encrypt_phrase", Description: "Encrypt with a seed phrase"},
	{Command: "encrypt_keyfile", Description: "Encrypt with a seed phrase and a key file"},
	{Command: "encrypt_split", Description: "Split text into shares (Shamir)"},
	{Command: "decrypt", Description: "Decrypt: choose the type"},
	{Command: "decrypt_phrase", Description: "Decrypt a seed phrase vault"},
	{Command: "decrypt_keyfile", Description: "Decrypt a vault with a key file"},
	{Command: "decrypt_split", Description: "Restore text from shares"},
	{Command: "cancel", Description: "Cancel and wipe the current session"},
	{Command: "help", Description: "How it works and privacy"},
	{Command: "about", Description: "Desktop app, source code and developer"},
	{Command: "menu", Description: "Main menu"},
}

// adminCommands is the command menu shown to admins only.
func adminCommands() []telegram.BotCommand {
	cmds := append([]telegram.BotCommand(nil), botCommands...)
	return append(cmds, telegram.BotCommand{Command: "stats", Description: "Bot statistics (admins only)"})
}
