package bot

// All user-facing texts (Telegram HTML). Format verbs are documented inline.
//
// Style: plain and strict. No decorative emoji; the only symbols allowed are
// the warning sign and the strength meter squares.

// ---------------------------------------------------------------------------
// Project links
// ---------------------------------------------------------------------------

const (
	linkDeveloper   = "https://t.me/danilka_pikaso"
	linkApp         = "https://github.com/AsQqqq/Best-Encryption"
	linkAppReleases = linkApp + "/releases/latest"
	linkBot         = "https://github.com/AsQqqq/Best-Encryption-Bot"

	developerHandle = "@danilka_pikaso"
)

// appLinkHTML is an inline link to the desktop app download page.
const appLinkHTML = `<a href="` + linkAppReleases + `">Best Encryption app</a>`

// linksFooter is a compact one-line footer with all project links.
const linksFooter = `<a href="` + linkAppReleases + `">Desktop app</a>` +
	` · <a href="` + linkBot + `">Bot source</a>` +
	` · <a href="` + linkDeveloper + `">Developer</a>`

// ---------------------------------------------------------------------------
// General
// ---------------------------------------------------------------------------

const msgWelcome = `<b>Best Encryption Bot</b>

Encrypt seed words or any text with a seed phrase only you know.

<b>How it works</b>
1. Send the text you want to protect.
2. Choose a seed phrase: any words, any language.
3. Receive an encrypted <b>vault</b> as a text block and a <code>.vault</code> file.

Without the exact phrase the vault cannot be opened by anyone, even with the full source code. Vaults also open in the offline ` + appLinkHTML + `.

⚠️ <b>Privacy:</b> bot chats are <b>not end-to-end encrypted</b>. Your text passes through Telegram and this bot's server. The bot stores nothing and deletes your messages immediately, but for valuable secrets use the offline ` + appLinkHTML + `, which never connects to the internet.

` + linksFooter + `

Choose an action.`

const msgMenu = `Choose an action.`

const msgHelp = `<b>How it works</b>

<b>Key.</b> Your seed phrase is stretched with <b>Argon2id</b> (256 MiB of memory, random salt) into a 256-bit key. Every guess costs an attacker the same heavy work.
<b>Encryption.</b> <b>XChaCha20-Poly1305</b>. A wrong phrase or a modified vault is detected and reveals nothing.
<b>Padding.</b> Text is padded to 256-byte blocks, so 12 and 24 words look identical.

<b>What happens to your data</b>
• Kept only in memory during the operation, then wiped.
• Your messages with text and seed phrase are deleted immediately.
• Decrypted text is hidden as a spoiler, cannot be forwarded and is deleted automatically.
• Nothing is written to disk, nothing about you is logged.

⚠️ <b>Keep in mind</b>
• Bot chats are not end-to-end encrypted: Telegram and the server operator could technically see the text.
• Use a long, unique seed phrase (5+ random words). If you lose it, the data is lost. There is no recovery.

Commands: /encrypt /decrypt /cancel /about /menu`

const msgAbout = `<b>About</b>

<b>Best Encryption Bot</b> is free and open source (MIT).

<b>Desktop app</b>, offline, macOS / Linux / Windows:
` + linkApp + `

<b>Bot source code</b>, run your own copy, Docker included:
` + linkBot + `

<b>Developer:</b> <a href="` + linkDeveloper + `">` + developerHandle + `</a>`

const msgPrivateBot = `This is a private bot.

The source code is free: ` + linkBot

const msgServerFull = `The server is at capacity. Please try again in a few minutes.`

const msgSlowDown = `Too many messages at once. Please wait for the bot to reply.`

const msgSessionExpired = `Your session timed out and all its data was wiped. Start again from the menu.`

const msgCancelled = `Cancelled. All data from this session has been wiped.`

const msgUseButtons = `Please use the buttons below.`

const msgSendAsText = `Please send it as a regular text message.`

// %d = byte limit
const msgTextTooLong = `The text is too long for Telegram (max %d bytes). For large texts use the offline ` + appLinkHTML + `.`

const msgPassTooLong = `The seed phrase is too long. Please send a shorter one.`

const msgInternalError = `Something went wrong. The session was wiped, please try again.`

const msgBusy = `The server is busy. Please try again in a minute.`

const msgQueued = `The server is busy, your request is queued…`

// %s = wait time
const msgRateLimited = `Too many operations in a row. Try again in %s.`

// ---------------------------------------------------------------------------
// Encrypt
// ---------------------------------------------------------------------------

const msgEncAskText = `<b>Encrypt · step 1 of 3</b>

Send the text to protect, seed words or anything else, in a single message.

<i>Your message is deleted from the chat right after it is read.</i>`

// %d = words, %d = bytes
const msgEncAskPass = `Text received: %d words, %d bytes.

<b>Encrypt · step 2 of 3</b>

Send your <b>seed phrase</b>: one line, any words, symbols or language.

• This is the <b>only</b> key. Every character, space and letter case counts.
• Recommended: 5+ unrelated words or 16+ mixed characters.

<i>The message is deleted immediately.</i>`

const msgEncAskPassAgain = `Send a new seed phrase.`

// %s = strength meter, %d = characters
const msgEncWeak = `%s

⚠️ <b>Weak phrase</b> (%d characters). Anyone who obtains your vault could guess it. A phrase of 5+ unrelated words is much safer.`

const msgEncAskRepeat = `<b>Encrypt · step 3 of 3</b>

Send the same seed phrase <b>once more</b> to confirm.`

const msgEncMismatch = `The phrases do not match. Send your seed phrase again.`

const msgEncMismatchFinal = `The phrases did not match several times. The session was wiped, please start over.`

const msgEncWorking = `Encrypting (Argon2id, 256 MiB)…`

const msgEncDone = `Encrypted and verified: the vault decrypts back to your text.`

const msgEncFailed = `Encryption failed. Nothing was saved.`

const msgVaultInline = `<b>Your vault.</b> Copy all of it including the BEGIN/END lines, or keep the file below.`

const msgVaultCaption = `Your encrypted vault. Store it anywhere: it is useless without your seed phrase.
Open it with /decrypt or the offline ` + appLinkHTML + `.`

// ---------------------------------------------------------------------------
// Decrypt
// ---------------------------------------------------------------------------

const msgDecAskVault = `<b>Decrypt · step 1 of 2</b>

Send your vault: paste the BEGIN … END block or upload the <code>.vault</code> file.`

const msgVaultTooLarge = `This vault is too large.`

const msgDownloadFailed = `Could not download the file. Please try again.`

const msgNotAVault = `This is not a Best Encryption vault. Send the full BEGIN … END block or the .vault file.`

const msgVaultTooCostly = `This vault uses key settings too heavy for the bot. Open it with the offline ` + appLinkHTML + `.`

const msgDecAskPass = `Vault loaded.

<b>Decrypt · step 2 of 2</b>

Send your <b>seed phrase</b>.

<i>The message is deleted immediately.</i>`

const msgDecWorking = `Decrypting…`

// %d = attempt, %d = max attempts
const msgDecWrong = `Wrong seed phrase (attempt %d of %d). Try again.`

const msgDecWrongFinal = `Too many wrong attempts. The session was wiped.`

// %s = time until auto-delete
const msgDecResult = `<b>Decrypted.</b> Tap to reveal. This message is deleted in %s.`

// %s = time until auto-delete
const msgDecResultFile = `Decrypted text. This file is deleted from the chat in %s.`

const msgSendResultFailed = `Could not send the result. Please try again.`
