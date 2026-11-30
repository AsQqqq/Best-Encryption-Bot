// Package bot implements the public Best Encryption Bot: the same
// encryption as the Best Encryption command-line app (vaults are compatible),
// with Telegram as the user interface.
//
// Design for a public service:
//   - nothing is ever written to disk or logged (no message text, no user IDs);
//   - user messages containing text or seed phrases are deleted right after
//     they are read; decrypted results are hidden as spoilers, protected from
//     forwarding and deleted automatically;
//   - per-chat sessions live only in memory and are wiped after inactivity;
//   - Argon2id runs are limited globally (memory) and per user (rate limit),
//     and vaults with oversized cost parameters are rejected.
package bot

import (
	"context"
	"log"
	"sync"
	"sync/atomic"
	"time"

	"bestencryptionbot/internal/securemem"
	"bestencryptionbot/internal/telegram"
	"bestencryptionbot/internal/vault"
)

// Config controls limits and timings of the bot.
type Config struct {
	// AllowedUsers restricts the bot to these Telegram user IDs.
	// Empty means the bot is public.
	AllowedUsers map[int64]bool
	// Admins may use /stats (aggregate counters only, never user data).
	Admins map[int64]bool
	// MaxParallel is the number of concurrent Argon2id runs (256 MiB each).
	MaxParallel int
	// QueueTimeout is how long a request may wait for a free Argon2id slot.
	QueueTimeout time.Duration
	// ResultTTL is how long decrypted text stays in the chat.
	ResultTTL time.Duration
	// SessionTTL wipes a session after this much inactivity.
	SessionTTL time.Duration
	// RateLimit key derivations per RateWindow per user.
	RateLimit  int
	RateWindow time.Duration
	// MaxSessions caps the number of chats held in memory at once.
	MaxSessions int
}

func (c *Config) setDefaults() {
	if c.MaxParallel <= 0 {
		c.MaxParallel = 2
	}
	if c.QueueTimeout <= 0 {
		c.QueueTimeout = 2 * time.Minute
	}
	if c.ResultTTL <= 0 {
		c.ResultTTL = 60 * time.Second
	}
	if c.SessionTTL <= 0 {
		c.SessionTTL = 10 * time.Minute
	}
	if c.RateLimit <= 0 {
		c.RateLimit = 6
	}
	if c.RateWindow <= 0 {
		c.RateWindow = 10 * time.Minute
	}
	if c.MaxSessions <= 0 {
		c.MaxSessions = 10000
	}
}

// Bot is the running bot.
type Bot struct {
	api     *telegram.Client
	cfg     Config
	sem     chan struct{}
	limiter *rateLimiter
	deleter *deleter
	stats   *stats

	mu       sync.Mutex
	sessions map[int64]*session
	wg       sync.WaitGroup
}

// New creates a bot.
func New(api *telegram.Client, cfg Config) *Bot {
	cfg.setDefaults()
	return &Bot{
		api:      api,
		cfg:      cfg,
		sem:      make(chan struct{}, cfg.MaxParallel),
		limiter:  newRateLimiter(cfg.RateLimit, cfg.RateWindow),
		deleter:  newDeleter(api),
		stats:    newStats(),
		sessions: make(map[int64]*session),
	}
}

// Run polls Telegram until ctx is cancelled.
func (b *Bot) Run(ctx context.Context) error {
	// Also verifies the token: fails fast if it is wrong.
	if err := b.api.DeleteWebhook(ctx); err != nil {
		return err
	}
	if err := b.api.SetMyCommands(ctx, botCommands); err != nil {
		log.Printf("set commands: %v", err)
	}
	// Admins additionally see /stats in their command menu. This fails for
	// admins who have not started the bot yet; the command still works.
	for id := range b.cfg.Admins {
		if err := b.api.SetChatCommands(ctx, id, adminCommands()); err != nil {
			log.Printf("set admin commands: %v", err)
		}
	}
	log.Printf("bot started (parallel=%d, public=%t, admins=%d)",
		b.cfg.MaxParallel, len(b.cfg.AllowedUsers) == 0, len(b.cfg.Admins))

	go b.janitor(ctx)

	var offset int64
	for ctx.Err() == nil {
		updates, err := b.api.GetUpdates(ctx, offset, 50)
		if err != nil {
			if ctx.Err() != nil {
				break
			}
			log.Printf("polling: %v", err)
			sleepCtx(ctx, 3*time.Second)
			continue
		}
		for _, u := range updates {
			offset = u.UpdateID + 1
			b.dispatch(ctx, u)
		}
	}

	b.shutdown()
	log.Printf("bot stopped")
	return nil
}

// ---------------------------------------------------------------------------
// Sessions
// ---------------------------------------------------------------------------

type state int

const (
	stIdle           state = iota
	stEncChooseType        // waiting for an encryption type button
	stEncSplitParams       // waiting for K and N
	stEncText              // waiting for the text
	stEncPass              // waiting for the seed phrase
	stEncWeak              // weak phrase: waiting for "use anyway" / "another"
	stEncRepeat            // waiting for the phrase again
	stEncKeyFile           // waiting for a key file (or "generate")
	stDecChooseType        // waiting for a decryption type button
	stDecVault             // waiting for the vault
	stDecKeyFile           // waiting for the key file
	stDecPass              // waiting for the seed phrase
	stDecShares            // collecting shares
)

// mode is an encryption type.
type mode int

const (
	modePhrase mode = iota
	modeKeyFile
	modeSplit
)

// session holds the state of one private chat. All fields except queue and
// lastActive are owned by the session's worker goroutine.
type session struct {
	chatID     int64
	queue      chan telegram.Update
	lastActive atomic.Int64

	state     state
	mode      mode
	plaintext *securemem.Buffer
	pass      *securemem.Buffer
	keyFile   *vault.KeyFile
	blob      []byte
	threshold int
	count     int
	shares    [][]byte
	infos     []vault.ShareInfo
	attempts  int
}

func (s *session) touch() { s.lastActive.Store(time.Now().UnixNano()) }

func (s *session) idleFor() time.Duration {
	return time.Since(time.Unix(0, s.lastActive.Load()))
}

// reset wipes all secrets and returns to the idle state.
func (s *session) reset() {
	s.plaintext.Destroy()
	s.plaintext = nil
	s.pass.Destroy()
	s.pass = nil
	s.keyFile.Destroy()
	s.keyFile = nil
	s.blob = nil
	for _, sh := range s.shares {
		securemem.Wipe(sh)
	}
	s.shares = nil
	s.infos = nil
	s.threshold, s.count = 0, 0
	s.attempts = 0
	s.mode = modePhrase
	s.state = stIdle
}

func (b *Bot) dispatch(ctx context.Context, u telegram.Update) {
	var chat telegram.Chat
	var from *telegram.User
	switch {
	case u.Message != nil:
		chat, from = u.Message.Chat, u.Message.From
	case u.CallbackQuery != nil && u.CallbackQuery.Message != nil:
		chat, from = u.CallbackQuery.Message.Chat, &u.CallbackQuery.From
	default:
		return
	}
	if from == nil || from.IsBot || chat.Type != "private" {
		return // groups and channels are not supported (secrets must stay private)
	}
	if len(b.cfg.AllowedUsers) > 0 && !b.cfg.AllowedUsers[from.ID] {
		go b.sendText(ctx, chat.ID, msgPrivateBot, nil)
		return
	}

	b.mu.Lock()
	defer b.mu.Unlock()
	s, ok := b.sessions[chat.ID]
	if !ok {
		if len(b.sessions) >= b.cfg.MaxSessions {
			go b.rejectUpdate(ctx, u, chat.ID, msgServerFull)
			return
		}
		s = &session{chatID: chat.ID, queue: make(chan telegram.Update, 16)}
		b.sessions[chat.ID] = s
		b.wg.Add(1)
		go b.worker(ctx, s)
	}
	s.touch()
	select {
	case s.queue <- u:
	default:
		go b.rejectUpdate(ctx, u, chat.ID, msgSlowDown)
	}
}

// rejectUpdate answers an update that cannot be processed. A message is
// deleted anyway, because it may contain a secret.
func (b *Bot) rejectUpdate(ctx context.Context, u telegram.Update, chatID int64, text string) {
	if u.Message != nil {
		_ = b.api.DeleteMessage(ctx, chatID, u.Message.MessageID)
	}
	if u.CallbackQuery != nil {
		_ = b.api.AnswerCallbackQuery(ctx, u.CallbackQuery.ID, "")
	}
	b.sendText(ctx, chatID, text, nil)
}

func (b *Bot) worker(ctx context.Context, s *session) {
	defer b.wg.Done()
	for u := range s.queue {
		b.safeHandle(ctx, s, u)
	}
	// The queue was closed: session expired or the bot is shutting down.
	if s.state != stIdle {
		b.stats.expired.Add(1)
		notifyCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		b.sendText(notifyCtx, s.chatID, msgSessionExpired, kbMenu())
		cancel()
	}
	s.reset()
}

func (b *Bot) safeHandle(ctx context.Context, s *session, u telegram.Update) {
	defer func() {
		if r := recover(); r != nil {
			// Never log the panic value: it might contain user data.
			log.Printf("handler panic recovered")
			s.reset()
		}
	}()
	b.handle(ctx, s, u)
}

// janitor wipes idle sessions and prunes the rate limiter.
func (b *Bot) janitor(ctx context.Context) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		b.mu.Lock()
		for id, s := range b.sessions {
			if s.idleFor() > b.cfg.SessionTTL && len(s.queue) == 0 {
				delete(b.sessions, id)
				close(s.queue)
			}
		}
		b.mu.Unlock()
		b.limiter.prune()
	}
}

func (b *Bot) shutdown() {
	b.mu.Lock()
	for id, s := range b.sessions {
		delete(b.sessions, id)
		close(s.queue)
	}
	b.mu.Unlock()
	b.wg.Wait()
	b.deleter.flush()
}

// ---------------------------------------------------------------------------
// Argon2id slots and rate limiting
// ---------------------------------------------------------------------------

// acquire waits for a free Argon2id slot. It returns a release function, or
// nil when the server is too busy.
func (b *Bot) acquire(ctx context.Context, chatID int64) func() {
	release := func() { <-b.sem }
	select {
	case b.sem <- struct{}{}:
		return release
	default:
	}
	b.stats.queued.Add(1)
	b.sendText(ctx, chatID, msgQueued, nil)
	timer := time.NewTimer(b.cfg.QueueTimeout)
	defer timer.Stop()
	select {
	case b.sem <- struct{}{}:
		return release
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return nil
	}
}

type rateLimiter struct {
	mu     sync.Mutex
	limit  int
	window time.Duration
	hits   map[int64][]time.Time
}

func newRateLimiter(limit int, window time.Duration) *rateLimiter {
	return &rateLimiter{limit: limit, window: window, hits: make(map[int64][]time.Time)}
}

// allow records one operation for id. When the limit is reached it returns
// false and how long to wait.
func (r *rateLimiter) allow(id int64) (bool, time.Duration) {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := time.Now()
	recent := r.hits[id][:0]
	for _, t := range r.hits[id] {
		if now.Sub(t) < r.window {
			recent = append(recent, t)
		}
	}
	if len(recent) >= r.limit {
		r.hits[id] = recent
		return false, recent[0].Add(r.window).Sub(now)
	}
	r.hits[id] = append(recent, now)
	return true, 0
}

func (r *rateLimiter) prune() {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := time.Now()
	for id, hits := range r.hits {
		if len(hits) == 0 || now.Sub(hits[len(hits)-1]) >= r.window {
			delete(r.hits, id)
		}
	}
}

// ---------------------------------------------------------------------------
// Scheduled deletion of sensitive bot messages
// ---------------------------------------------------------------------------

type msgKey struct{ chatID, messageID int64 }

type deleter struct {
	api    *telegram.Client
	mu     sync.Mutex
	timers map[msgKey]*time.Timer
}

func newDeleter(api *telegram.Client) *deleter {
	return &deleter{api: api, timers: make(map[msgKey]*time.Timer)}
}

// schedule deletes the message after ttl.
func (d *deleter) schedule(chatID, messageID int64, ttl time.Duration) {
	key := msgKey{chatID, messageID}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.timers[key] = time.AfterFunc(ttl, func() {
		d.mu.Lock()
		delete(d.timers, key)
		d.mu.Unlock()
		d.deleteNow(key)
	})
}

// cancel forgets a scheduled deletion (the message was deleted manually).
func (d *deleter) cancel(chatID, messageID int64) {
	key := msgKey{chatID, messageID}
	d.mu.Lock()
	defer d.mu.Unlock()
	if t, ok := d.timers[key]; ok {
		t.Stop()
		delete(d.timers, key)
	}
}

// flush deletes all pending messages immediately (used on shutdown).
func (d *deleter) flush() {
	d.mu.Lock()
	keys := make([]msgKey, 0, len(d.timers))
	for k, t := range d.timers {
		t.Stop()
		keys = append(keys, k)
	}
	d.timers = make(map[msgKey]*time.Timer)
	d.mu.Unlock()
	for _, k := range keys {
		d.deleteNow(k)
	}
}

func (d *deleter) deleteNow(k msgKey) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := d.api.DeleteMessage(ctx, k.chatID, k.messageID); err != nil {
		log.Printf("auto-delete: %v", err)
	}
}

// ---------------------------------------------------------------------------
// Small helpers
// ---------------------------------------------------------------------------

func (b *Bot) sendText(ctx context.Context, chatID int64, html string, markup *telegram.InlineKeyboardMarkup) *telegram.Message {
	msg, err := b.api.SendMessage(ctx, chatID, html, telegram.MessageOptions{Markup: markup})
	if err != nil {
		log.Printf("send: %v", err)
		return nil
	}
	return msg
}

func (b *Bot) deleteUserMessage(ctx context.Context, m *telegram.Message) {
	if err := b.api.DeleteMessage(ctx, m.Chat.ID, m.MessageID); err != nil {
		log.Printf("delete user message: %v", err)
	}
}

func sleepCtx(ctx context.Context, d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
	case <-t.C:
	}
}
