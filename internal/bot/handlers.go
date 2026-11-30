package bot

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"html"
	"log"
	"strings"
	"time"
	"unicode/utf8"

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

	// Vault limits for uploads and pasted text.
	maxVaultFileBytes = 64 * 1024

	// Upper bounds for Argon2id parameters accepted from uploaded vaults, so
	// a crafted vault cannot exhaust the server. The default vault uses
	// 256 MiB / 4 passes / 4 threads.
	maxVaultMemoryKiB = 512 * 1024
	maxVaultTime      = 8
	maxVaultThreads   = 8

	// Above this size results are sent as files instead of messages.
	maxInlineResultChars = 3500
)

// Callback data of inline buttons.
const (
	cbEncrypt   = "enc"
	cbDecrypt   = "dec"
	cbHelp      = "help"
	cbAbout     = "about"
	cbMenu      = "menu"
	cbCancel    = "cancel"
	cbWeakOK    = "weak_ok"
	cbWeakRetry = "weak_retry"
	cbDelete    = "del"
)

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
	case stEncText:
		b.onPlaintext(ctx, s, m)
	case stEncPass:
		b.onNewPassphrase(ctx, s, m)
	case stEncWeak:
		b.deleteUserMessage(ctx, m)
		b.sendText(ctx, s.chatID, msgUseButtons, kbWeak())
	case stEncRepeat:
		b.onRepeatPassphrase(ctx, s, m)
	case stDecVault:
		b.onVault(ctx, s, m)
	case stDecPass:
		b.onDecryptPassphrase(ctx, s, m)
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
		b.startEncrypt(ctx, s)
	case "/decrypt":
		b.startDecrypt(ctx, s)
	case "/cancel":
		s.reset()
		b.sendText(ctx, s.chatID, msgCancelled, kbMenu())
	default:
		return false
	}
	return true
}

func (b *Bot) onCallback(ctx context.Context, s *session, cq *telegram.CallbackQuery) {
	_ = b.api.AnswerCallbackQuery(ctx, cq.ID, "")
	switch cq.Data {
	case cbEncrypt:
		b.startEncrypt(ctx, s)
	case cbDecrypt:
		b.startDecrypt(ctx, s)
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
			b.sendText(ctx, s.chatID, msgEncAskRepeat, kbCancel())
		}
	case cbWeakRetry:
		if s.state == stEncWeak {
			s.pass.Destroy()
			s.pass = nil
			s.state = stEncPass
			b.sendText(ctx, s.chatID, msgEncAskPassAgain, kbCancel())
		}
	case cbDelete:
		if cq.Message != nil {
			b.deleter.cancel(cq.Message.Chat.ID, cq.Message.MessageID)
			_ = b.api.DeleteMessage(ctx, cq.Message.Chat.ID, cq.Message.MessageID)
		}
	}
}

// ---------------------------------------------------------------------------
// Encrypt
// ---------------------------------------------------------------------------

func (b *Bot) startEncrypt(ctx context.Context, s *session) {
	s.reset()
	s.state = stEncText
	b.sendText(ctx, s.chatID, msgEncAskText, kbCancel())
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
	s.state = stEncPass
	words := len(strings.Fields(text))
	b.sendText(ctx, s.chatID, fmt.Sprintf(msgEncAskPass, words, len(text)), kbCancel())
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
	if runes < minRecommendedPassphraseRunes || level <= 1 {
		s.state = stEncWeak
		b.sendText(ctx, s.chatID, fmt.Sprintf(msgEncWeak, meter, runes), kbWeak())
		return
	}
	s.state = stEncRepeat
	b.sendText(ctx, s.chatID, meter+"\n\n"+msgEncAskRepeat, kbCancel())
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
	b.doEncrypt(ctx, s)
}

func (b *Bot) doEncrypt(ctx context.Context, s *session) {
	defer s.reset()

	if ok, wait := b.limiter.allow(s.chatID); !ok {
		b.sendText(ctx, s.chatID, fmt.Sprintf(msgRateLimited, humanDuration(wait)), kbMenu())
		return
	}
	release := b.acquire(ctx, s.chatID)
	if release == nil {
		b.sendText(ctx, s.chatID, msgBusy, kbMenu())
		return
	}
	status := b.sendText(ctx, s.chatID, msgEncWorking, nil)

	blob, err := vault.Encrypt(s.plaintext.Bytes(), s.pass.Bytes(), vault.DefaultParams)
	if err == nil {
		// Self-check: the vault must decrypt back to the original text.
		var check *securemem.Buffer
		check, err = vault.Decrypt(blob, s.pass.Bytes())
		if err == nil && subtle.ConstantTimeCompare(check.Bytes(), s.plaintext.Bytes()) != 1 {
			err = errors.New("self-check mismatch")
		}
		check.Destroy()
	}
	release()

	if err != nil {
		b.updateStatus(ctx, s.chatID, status, msgEncFailed)
		log.Printf("encrypt: %v", err)
		b.sendText(ctx, s.chatID, msgMenu, kbMenu())
		return
	}
	b.updateStatus(ctx, s.chatID, status, msgEncDone)

	armored := vault.Armor(blob)
	if len(armored) <= maxInlineResultChars {
		b.sendText(ctx, s.chatID, msgVaultInline+"\n<pre>"+html.EscapeString(armored)+"</pre>", nil)
	}
	name := fmt.Sprintf("vault-%s.vault", time.Now().UTC().Format("20060102-150405"))
	if _, err := b.api.SendDocument(ctx, s.chatID, name, []byte(armored), msgVaultCaption, telegram.MessageOptions{}); err != nil {
		log.Printf("send vault file: %v", err)
	}
	b.sendText(ctx, s.chatID, msgMenu, kbMenu())
}

// ---------------------------------------------------------------------------
// Decrypt
// ---------------------------------------------------------------------------

func (b *Bot) startDecrypt(ctx context.Context, s *session) {
	s.reset()
	s.state = stDecVault
	b.sendText(ctx, s.chatID, msgDecAskVault, kbCancel())
}

func (b *Bot) onVault(ctx context.Context, s *session, m *telegram.Message) {
	var data []byte
	switch {
	case m.Document != nil:
		if m.Document.FileSize > maxVaultFileBytes {
			b.sendText(ctx, s.chatID, msgVaultTooLarge, kbCancel())
			return
		}
		f, err := b.api.GetFile(ctx, m.Document.FileID)
		if err != nil {
			log.Printf("get file: %v", err)
			b.sendText(ctx, s.chatID, msgDownloadFailed, kbCancel())
			return
		}
		data, err = b.api.DownloadFile(ctx, f.FilePath, maxVaultFileBytes)
		if err != nil {
			log.Printf("download: %v", err)
			b.sendText(ctx, s.chatID, msgDownloadFailed, kbCancel())
			return
		}
	case m.Text != "":
		if len(m.Text) > maxVaultFileBytes {
			b.sendText(ctx, s.chatID, msgVaultTooLarge, kbCancel())
			return
		}
		data = []byte(m.Text)
	default:
		b.sendText(ctx, s.chatID, msgDecAskVault, kbCancel())
		return
	}

	blob, err := vault.Dearmor(data)
	if err != nil {
		b.sendText(ctx, s.chatID, msgNotAVault, kbCancel())
		return
	}
	p, err := vault.PeekParams(blob)
	if err != nil {
		b.sendText(ctx, s.chatID, msgNotAVault, kbCancel())
		return
	}
	if p.MemoryKiB > maxVaultMemoryKiB || p.Time > maxVaultTime || p.Threads > maxVaultThreads {
		b.sendText(ctx, s.chatID, msgVaultTooCostly, kbMenu())
		s.reset()
		return
	}

	s.blob = blob
	s.attempts = 0
	s.state = stDecPass
	b.sendText(ctx, s.chatID, msgDecAskPass, kbCancel())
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
	if ok, wait := b.limiter.allow(s.chatID); !ok {
		// The vault is kept, so the user can retry after the wait.
		b.sendText(ctx, s.chatID, fmt.Sprintf(msgRateLimited, humanDuration(wait)), kbCancel())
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
		b.sendText(ctx, s.chatID, msgBusy, kbCancel())
		return
	}
	status := b.sendText(ctx, s.chatID, msgDecWorking, nil)
	plain, err := vault.Decrypt(s.blob, pass.Bytes())
	pass.Destroy()
	release()
	if status != nil {
		_ = b.api.DeleteMessage(ctx, s.chatID, status.MessageID)
	}

	if errors.Is(err, vault.ErrDecrypt) {
		s.attempts++
		if s.attempts >= maxDecryptAttempts {
			s.reset()
			b.sendText(ctx, s.chatID, msgDecWrongFinal, kbMenu())
			return
		}
		b.sendText(ctx, s.chatID, fmt.Sprintf(msgDecWrong, s.attempts, maxDecryptAttempts), kbCancel())
		return
	}
	if err != nil {
		b.fail(ctx, s, err)
		return
	}
	defer plain.Destroy()
	defer s.reset()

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

func (b *Bot) fail(ctx context.Context, s *session, err error) {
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
		{{Text: "🔒 Encrypt", CallbackData: cbEncrypt}, {Text: "🔓 Decrypt", CallbackData: cbDecrypt}},
		{{Text: "ℹ️ How it works", CallbackData: cbHelp}, {Text: "👤 About", CallbackData: cbAbout}},
		{{Text: "💻 Download the desktop app", URL: linkAppReleases}},
	}}
}

func kbAbout() *telegram.InlineKeyboardMarkup {
	return &telegram.InlineKeyboardMarkup{InlineKeyboard: [][]telegram.InlineKeyboardButton{
		{{Text: "💻 Desktop app", URL: linkAppReleases}, {Text: "🤖 Bot source", URL: linkBot}},
		{{Text: "👨‍💻 Developer", URL: linkDeveloper}},
		{{Text: "⬅️ Menu", CallbackData: cbMenu}},
	}}
}

func kbCancel() *telegram.InlineKeyboardMarkup {
	return &telegram.InlineKeyboardMarkup{InlineKeyboard: [][]telegram.InlineKeyboardButton{
		{{Text: "✖️ Cancel", CallbackData: cbCancel}},
	}}
}

func kbWeak() *telegram.InlineKeyboardMarkup {
	return &telegram.InlineKeyboardMarkup{InlineKeyboard: [][]telegram.InlineKeyboardButton{
		{{Text: "🔁 Enter another", CallbackData: cbWeakRetry}},
		{{Text: "⚠️ Use it anyway", CallbackData: cbWeakOK}},
		{{Text: "✖️ Cancel", CallbackData: cbCancel}},
	}}
}

func kbDelete() *telegram.InlineKeyboardMarkup {
	return &telegram.InlineKeyboardMarkup{InlineKeyboard: [][]telegram.InlineKeyboardButton{
		{{Text: "🗑 Delete now", CallbackData: cbDelete}},
	}}
}

var botCommands = []telegram.BotCommand{
	{Command: "encrypt", Description: "Encrypt text with a seed phrase"},
	{Command: "decrypt", Description: "Decrypt a vault"},
	{Command: "cancel", Description: "Cancel and wipe the current session"},
	{Command: "help", Description: "How it works and privacy"},
	{Command: "about", Description: "Desktop app, source code and developer"},
	{Command: "menu", Description: "Main menu"},
}
