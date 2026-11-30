# Best Encryption Bot

Telegram bot for **Best Encryption**: encrypt seed words (or any text) with a seed phrase of your choice, right in Telegram. Vaults are fully compatible with the offline Best Encryption app.

| | |
| --- | --- |
| 🔐 Official bot in Telegram | [@best_encryption_bot](https://t.me/best_encryption_bot) |
| 🤖 Bot source | [github.com/AsQqqq/Best-Encryption-Bot](https://github.com/AsQqqq/Best-Encryption-Bot) |
| 💻 Desktop app (offline) | [github.com/AsQqqq/Best-Encryption](https://github.com/AsQqqq/Best-Encryption) · [download](https://github.com/AsQqqq/Best-Encryption/releases/latest) |
| 👨‍💻 Developer | [@danilka_pikaso](https://t.me/danilka_pikaso) |

## Features

- 🔒 Encrypt → get a vault as text and as a `.vault` file
- 🔓 Decrypt → paste the vault or send the file, enter the seed phrase
- Same crypto as the app: Argon2id (256 MiB) + XChaCha20-Poly1305
- Messages with text and seed phrases are deleted right after reading
- Decrypted text is a spoiler, protected from forwarding, auto-deleted after 60 s
- Nothing is written to disk or logged; idle sessions are wiped
- Public-ready: global Argon2id slots, per-user rate limit, size limits, rejects crafted vaults

> ⚠️ Bot chats are **not end-to-end encrypted**: Telegram and the server operator could technically see the text. The bot says so to every user. For high-value secrets recommend the [offline app](https://github.com/AsQqqq/Best-Encryption/releases/latest).

## Setup

1. Create a bot with [@BotFather](https://t.me/BotFather) (`/newbot`, name: `Best Encryption Bot`) and copy the token.
2. Create `.env` next to the binary:

   ```env
   TELEGRAM_BOT_TOKEN=123456:ABC...
   ```

3. Run:

   ```bash
   ./bestencryptionbot
   ```

Real environment variables override `.env`. Stop with `Ctrl+C` — pending auto-deletions are executed before exit.

## Configuration

| Variable | Default | Meaning |
| --- | --- | --- |
| `TELEGRAM_BOT_TOKEN` | — | **required**, bot token |
| `BOT_ALLOWED_USERS` | empty | comma-separated user IDs; empty = public bot |
| `BOT_MAX_PARALLEL` | `2` | concurrent Argon2id runs (256 MiB RAM each) |
| `BOT_QUEUE_TIMEOUT` | `2m` | max wait for a free slot |
| `BOT_RESULT_TTL` | `60s` | auto-delete decrypted results after |
| `BOT_SESSION_TTL` | `10m` | wipe idle sessions after |
| `BOT_RATE_LIMIT` | `6` | key derivations per user per window |
| `BOT_RATE_WINDOW` | `10m` | rate limit window |
| `BOT_MAX_SESSIONS` | `10000` | max chats in memory |

RAM needed ≈ `BOT_MAX_PARALLEL × 256 MiB` + ~50 MiB.

## Docker

Image is built from `scratch`: just the static binary and CA certificates, runs as `nobody`, read-only.

```bash
docker compose up -d --build     # uses .env, see docker-compose.yml
docker compose logs -f
```

Without Compose:

```bash
docker build -t bestencryptionbot .
docker run -d --name bestencryptionbot --env-file .env --read-only \
  --cap-drop ALL --security-opt no-new-privileges:true \
  --ulimit core=0 --ulimit memlock=-1 --memory 768m \
  --restart unless-stopped bestencryptionbot
```

Multi-arch image (amd64 + arm64) to your registry: `make docker-multiarch IMAGE=<registry>/bestencryptionbot`.

Raise the memory limit if you raise `BOT_MAX_PARALLEL` (256 MiB per slot).

## Build

Requires Go 1.24+ and a C++ compiler.

```bash
make linux      # static Linux x64 + arm64 for servers (needs: brew install zig)
make native     # current machine (on Linux: apt install build-essential)
make macos      # macOS universal
make windows    # Windows x64 (needs: brew install mingw-w64)
make docker     # Docker image
```

Output goes to `dist/`.

## Run as a service (Linux, systemd)

```ini
# /etc/systemd/system/bestencryptionbot.service
[Unit]
Description=Best Encryption Bot
After=network-online.target

[Service]
WorkingDirectory=/opt/bestencryptionbot
ExecStart=/opt/bestencryptionbot/bestencryptionbot
Restart=on-failure
User=bestencryption
NoNewPrivileges=true
ProtectSystem=strict
ProtectHome=true
PrivateTmp=true
LimitCORE=0

[Install]
WantedBy=multi-user.target
```

```bash
sudo systemctl enable --now bestencryptionbot
```

Keep `.env` readable only by the service user (`chmod 600 .env`).

## License

[MIT](LICENSE) · made by [@danilka_pikaso](https://t.me/danilka_pikaso)
