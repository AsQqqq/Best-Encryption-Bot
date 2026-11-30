package bot

// All user-facing texts (Telegram HTML). Format verbs are documented inline.

const msgWelcome = `🔐 <b>Best Encryption Bot</b> — encrypt seed words or any text with your own seed phrase.

• You send a text, then a seed phrase of your choice.
• You get an encrypted <b>vault</b>. Without the exact phrase nobody can open it — not even with the source code.
• Vaults are compatible with the offline Best Encryption app.

⚠️ <b>Privacy, please read:</b> chats with bots are <b>not end-to-end encrypted</b>. Your text passes through Telegram and this bot's server. The bot stores nothing and deletes your messages right away, but for really valuable secrets the offline Best Encryption app is the safer choice.

Choose an action:`

const msgMenu = `Choose an action:`

const msgHelp = `ℹ️ <b>How it works</b>

1. Your seed phrase is stretched with <b>Argon2id</b> (256 MiB of memory, random salt) into a 256-bit key — every guess costs an attacker the same work.
2. The text is encrypted with <b>XChaCha20-Poly1305</b>. A wrong phrase or any change to the vault is detected and reveals nothing.
3. The text is padded to 256-byte blocks, so 12 and 24 words look the same.

🛡 <b>What the bot does with your data</b>
• Keeps it only in memory during the operation, then wipes it.
• Deletes your messages with text and seed phrase immediately.
• Shows decrypted text as a spoiler, blocks forwarding and auto-deletes it.
• Writes nothing to disk and logs nothing about you.

⚠️ <b>What you must know</b>
• Bot chats are not end-to-end encrypted: Telegram and the server operator could technically see the text.
• Use a long, unique seed phrase (5+ random words). Forget it and the data is gone.

Commands: /encrypt /decrypt /cancel /menu`

const msgPrivateBot = `⛔ This bot is private.`

const msgServerFull = `⏳ The server is busy right now. Please try again in a few minutes.`

const msgSlowDown = `🐢 Too many messages at once. Please wait for the bot to answer.`

const msgSessionExpired = `⌛ Your session ended and all its data was wiped. Start again from the menu.`

const msgCancelled = `✖️ Cancelled. All data from this session was wiped.`

const msgUseButtons = `Please use the buttons below.`

const msgSendAsText = `Please send it as a regular text message.`

// %d = byte limit
const msgTextTooLong = `❌ The text is too long for a Telegram message (max %d bytes). Use the offline Best Encryption app for large texts.`

const msgPassTooLong = `❌ The seed phrase is too long. Please send a shorter one.`

const msgInternalError = `❌ Something went wrong. The session was wiped, please try again.`

const msgBusy = `⏳ The server is busy. Please try again in a minute.`

const msgQueued = `⏳ Many people are encrypting right now — you are in the queue…`

// %s = wait time
const msgRateLimited = `🐢 Too many operations. Please try again in %s.`

// ---------------------------------------------------------------------------
// Encrypt
// ---------------------------------------------------------------------------

const msgEncAskText = `🔒 <b>Encrypt — step 1/3</b>

Send the text to encrypt: seed words or anything else, in one message.

<i>Your message will be deleted from the chat right after I read it.</i>`

// %d = words, %d = bytes
const msgEncAskPass = `✅ Text received: %d words, %d bytes.

🔒 <b>Encrypt — step 2/3</b>

Now send your <b>seed phrase</b> — one line, anything you like: words, symbols, any language.

• It is the ONLY key. Every character, space and letter case matters.
• Use 5+ unrelated words or 16+ mixed characters.

<i>The message will be deleted immediately.</i>`

const msgEncAskPassAgain = `🔒 Send a new seed phrase.`

// %s = strength meter, %d = characters
const msgEncWeak = `%s

⚠️ <b>This phrase is weak</b> (%d characters). Anyone who gets your vault could guess it. A long phrase of 5+ unrelated words is strongly recommended.`

const msgEncAskRepeat = `🔒 <b>Encrypt — step 3/3</b>

Send the same seed phrase <b>once more</b> to confirm it.`

const msgEncMismatch = `❌ The phrases do not match. Send your seed phrase again.`

const msgEncMismatchFinal = `❌ The phrases did not match several times. The session was wiped — please start again.`

const msgEncWorking = `⏳ Encrypting (Argon2id, 256 MiB)… this takes a few seconds.`

const msgEncDone = `✅ Encrypted and verified: the vault decrypts back to your text.`

const msgEncFailed = `❌ Encryption failed. Nothing was saved.`

const msgVaultInline = `📦 <b>Your vault</b> — copy everything including the BEGIN/END lines, or keep the file below:`

const msgVaultCaption = `📦 Your encrypted vault. Keep it anywhere — it is useless without your seed phrase.
Decrypt with /decrypt or the offline Best Encryption app.`

// ---------------------------------------------------------------------------
// Decrypt
// ---------------------------------------------------------------------------

const msgDecAskVault = `🔓 <b>Decrypt — step 1/2</b>

Send the vault: paste the text (BEGIN … END block) or send the <code>.vault</code> file.`

const msgVaultTooLarge = `❌ This vault is too large.`

const msgDownloadFailed = `❌ Could not download the file. Please try again.`

const msgNotAVault = `❌ This does not look like a Best Encryption vault. Send the full BEGIN … END block or the .vault file.`

const msgVaultTooCostly = `❌ This vault uses key-derivation settings that are too heavy for the bot. Please open it with the offline Best Encryption app.`

const msgDecAskPass = `✅ Vault loaded.

🔓 <b>Decrypt — step 2/2</b>

Send your <b>seed phrase</b>.

<i>The message will be deleted immediately.</i>`

const msgDecWorking = `⏳ Decrypting…`

// %d = attempt, %d = max attempts
const msgDecWrong = `❌ Wrong seed phrase (attempt %d of %d). Send it again.`

const msgDecWrongFinal = `❌ Too many wrong attempts. The session was wiped.`

// %s = time until auto-delete
const msgDecResult = `🔓 <b>Decrypted</b> — tap to reveal. This message will be deleted in %s.`

// %s = time until auto-delete
const msgDecResultFile = `🔓 Decrypted text. This file will be deleted from the chat in %s.`

const msgSendResultFailed = `❌ Could not send the result. Please try again.`
