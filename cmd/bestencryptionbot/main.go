// Command bestencryptionbot runs the public Best Encryption Bot.
//
// Configuration is read from environment variables (never from flags, so the
// token does not appear in the process list). Variables may also be put into
// a ".env" file in the working directory (KEY=VALUE per line); real
// environment variables take precedence over the file.
//
//	TELEGRAM_BOT_TOKEN   required, token from @BotFather
//	BOT_ALLOWED_USERS    optional, comma-separated Telegram user IDs;
//	                     empty = public bot (anyone can use it)
//	BOT_ADMIN_IDS        optional, comma-separated Telegram user IDs that may
//	                     use /stats (aggregate counters only, no user data)
//	BOT_MAX_PARALLEL     concurrent Argon2id runs, 256 MiB RAM each (default 2)
//	BOT_QUEUE_TIMEOUT    max wait for a free slot (default 2m)
//	BOT_RESULT_TTL       auto-delete decrypted results after (default 60s)
//	BOT_SESSION_TTL      wipe idle sessions after (default 10m)
//	BOT_RATE_LIMIT       key derivations per user per window (default 6)
//	BOT_RATE_WINDOW      rate limit window (default 10m)
//	BOT_MAX_SESSIONS     max chats in memory at once (default 10000)
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"bestencryptionbot/internal/bot"
	"bestencryptionbot/internal/securemem"
	"bestencryptionbot/internal/telegram"
)

func main() {
	log.SetFlags(log.LstdFlags)

	if err := securemem.HardenProcess(); err != nil {
		log.Printf("warning: %v", err)
	}
	if err := loadDotEnv(".env"); err != nil {
		log.Fatalf(".env: %v", err)
	}

	token := strings.TrimSpace(os.Getenv("TELEGRAM_BOT_TOKEN"))
	if token == "" {
		log.Fatal("TELEGRAM_BOT_TOKEN is not set")
	}
	cfg, err := loadConfig()
	if err != nil {
		log.Fatalf("config: %v", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	b := bot.New(telegram.New(token), cfg)
	if err := b.Run(ctx); err != nil {
		log.Fatalf("bot: %v", err)
	}
}

func loadConfig() (bot.Config, error) {
	var cfg bot.Config
	var err error

	if cfg.AllowedUsers, err = envIDs("BOT_ALLOWED_USERS"); err != nil {
		return cfg, err
	}
	if cfg.Admins, err = envIDs("BOT_ADMIN_IDS"); err != nil {
		return cfg, err
	}

	if cfg.MaxParallel, err = envInt("BOT_MAX_PARALLEL"); err != nil {
		return cfg, err
	}
	if cfg.RateLimit, err = envInt("BOT_RATE_LIMIT"); err != nil {
		return cfg, err
	}
	if cfg.MaxSessions, err = envInt("BOT_MAX_SESSIONS"); err != nil {
		return cfg, err
	}
	if cfg.QueueTimeout, err = envDuration("BOT_QUEUE_TIMEOUT"); err != nil {
		return cfg, err
	}
	if cfg.ResultTTL, err = envDuration("BOT_RESULT_TTL"); err != nil {
		return cfg, err
	}
	if cfg.SessionTTL, err = envDuration("BOT_SESSION_TTL"); err != nil {
		return cfg, err
	}
	if cfg.RateWindow, err = envDuration("BOT_RATE_WINDOW"); err != nil {
		return cfg, err
	}
	return cfg, nil
}

// loadDotEnv reads KEY=VALUE lines from path (if it exists) into the process
// environment without overriding variables that are already set. Empty
// lines and lines starting with '#' are ignored; values may be quoted.
// Error messages never include values, because the file holds the token.
func loadDotEnv(path string) error {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for i, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		key, value, ok := strings.Cut(line, "=")
		key = strings.TrimSpace(key)
		if !ok || key == "" {
			return fmt.Errorf("line %d: expected KEY=VALUE", i+1)
		}
		value = strings.TrimSpace(value)
		if len(value) >= 2 && (value[0] == '"' || value[0] == '\'') && value[len(value)-1] == value[0] {
			value = value[1 : len(value)-1]
		}
		if _, exists := os.LookupEnv(key); exists {
			continue
		}
		if err := os.Setenv(key, value); err != nil {
			return fmt.Errorf("line %d: %v", i+1, err)
		}
	}
	return nil
}

// envIDs parses a comma-separated list of Telegram user IDs. An unset or
// empty variable gives nil.
func envIDs(name string) (map[int64]bool, error) {
	raw := strings.TrimSpace(os.Getenv(name))
	if raw == "" {
		return nil, nil
	}
	ids := make(map[int64]bool)
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		id, err := strconv.ParseInt(part, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("%s: invalid user ID %q", name, part)
		}
		ids[id] = true
	}
	return ids, nil
}

// envInt returns 0 (meaning "use the default") when the variable is unset.
func envInt(name string) (int, error) {
	raw := strings.TrimSpace(os.Getenv(name))
	if raw == "" {
		return 0, nil
	}
	v, err := strconv.Atoi(raw)
	if err != nil || v < 0 {
		return 0, fmt.Errorf("%s: invalid number %q", name, raw)
	}
	return v, nil
}

// envDuration returns 0 (meaning "use the default") when the variable is
// unset. Values look like "90s", "10m" or "1h".
func envDuration(name string) (time.Duration, error) {
	raw := strings.TrimSpace(os.Getenv(name))
	if raw == "" {
		return 0, nil
	}
	v, err := time.ParseDuration(raw)
	if err != nil || v < 0 {
		return 0, fmt.Errorf("%s: invalid duration %q", name, raw)
	}
	return v, nil
}
