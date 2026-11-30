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

Encrypt seed words or any text so that only you can open it.

<b>Encryption types</b>
<b>Seed phrase.</b> One phrase of your choice opens the vault.
<b>Seed phrase + key file.</b> The phrase and a file are both required.
<b>Split into shares.</b> The text is split into N shares; any K of them restore it.

Every result comes as text, a file and a QR code. Vaults also open in the offline ` + appLinkHTML + `.

⚠️ <b>Privacy:</b> bot chats are <b>not end-to-end encrypted</b>. Your text passes through Telegram and this bot's server. The bot stores nothing and deletes your messages immediately, but for valuable secrets use the offline ` + appLinkHTML + `, which never connects to the internet.

` + linksFooter + `

Choose an action.`

const msgMenu = `Choose an action.`

const msgHelp = `<b>How it works</b>

<b>Seed phrase.</b> The phrase is stretched with <b>Argon2id</b> (256 MiB of memory, random salt) into a 256-bit key. Every guess costs an attacker the same heavy work.

<b>Seed phrase + key file.</b> The key is derived from the phrase <b>and</b> a file. Either one alone is useless. Any file works (send it as a file, not as a photo) or let the bot generate one. The file must never change.

<b>Split into shares.</b> The text is encrypted with a random key that is split with Shamir's secret sharing into N shares. Any K shares restore the text; fewer reveal nothing. No phrase is needed: keep the shares in different places.

All types use <b>XChaCha20-Poly1305</b>: a wrong secret or modified data is detected and reveals nothing. Text is padded to 256-byte blocks, so 12 and 24 words look identical.

<b>What happens to your data</b>
• Kept only in memory during the operation, then wiped.
• Your messages with text, seed phrases, key files and shares are deleted immediately.
• Decrypted text is hidden as a spoiler, cannot be forwarded and is deleted automatically.
• Nothing is written to disk, nothing about you is logged.

⚠️ <b>Keep in mind</b>
• Bot chats are not end-to-end encrypted: Telegram and the server operator could technically see the text.
• Lose the phrase, the key file or too many shares and the data is lost. There is no recovery.

<b>Commands</b>
/encrypt_phrase /encrypt_keyfile /encrypt_split
/decrypt_phrase /decrypt_keyfile /decrypt_split
/encrypt /decrypt /cancel /about /menu`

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

const msgEncChooseType = `<b>Encrypt</b>

Choose the encryption type.

<b>Seed phrase</b>: one phrase opens the vault.
<b>Seed phrase + key file</b>: the phrase and a file are both required.
<b>Split into shares</b>: any K of N shares restore the text.`

// %d = step, %d = total steps
const msgEncAskText = `<b>Encrypt · step %d of %d</b>

Send the text to protect, seed words or anything else, in a single message.

<i>Your message is deleted from the chat right after it is read.</i>`

// %d = words, %d = bytes, %d = step, %d = total steps
const msgEncAskPass = `Text received: %d words, %d bytes.

<b>Encrypt · step %d of %d</b>

Send your <b>seed phrase</b>: one line, any words, symbols or language.

• Every character, space and letter case counts.
• Recommended: 5+ unrelated words or 16+ mixed characters.

<i>The message is deleted immediately.</i>`

const msgEncAskPassAgain = `Send a new seed phrase.`

// %s = strength meter, %d = characters
const msgEncWeak = `%s

⚠️ <b>Weak phrase</b> (%d characters). Anyone who obtains your vault could guess it. A phrase of 5+ unrelated words is much safer.`

// %d = step, %d = total steps
const msgEncAskRepeat = `<b>Encrypt · step %d of %d</b>

Send the same seed phrase <b>once more</b> to confirm.`

const msgEncMismatch = `The phrases do not match. Send your seed phrase again.`

const msgEncMismatchFinal = `The phrases did not match several times. The session was wiped, please start over.`

// %d = step, %d = total steps
const msgEncAskKeyFile = `Seed phrase confirmed.

<b>Encrypt · step %d of %d</b>

Send the <b>key file</b>: any file you will keep unchanged (a document, an image sent <b>as a file</b>, random bytes), or let the bot generate one.

<i>The message is deleted immediately.</i>`

const msgKeyFileGenerated = `<b>Your key file.</b> Download it and keep a backup copy. Without this exact file the vault cannot be opened. Then delete it from the chat.`

const msgKeyFileReceived = `Key file received.`

const msgSendKeyFile = `Please send the key file as a file (attachment), or use the button below.`

const msgKeyFileAsPhoto = `This was sent as a compressed photo: Telegram changes photos, so it cannot be used as a key file. Send the image <b>as a file</b> instead.`

const msgKeyFileTooLarge = `The key file is too large (max 10 MB).`

const msgKeyFileEmpty = `The key file is empty. Send another file.`

const msgEncWorking = `Encrypting (Argon2id, 256 MiB)…`

const msgEncDone = `Encrypted and verified: the vault decrypts back to your text.`

const msgEncFailed = `Encryption failed. Nothing was saved.`

const msgVaultDone = `Store the vault anywhere: it is useless without your seed phrase. Open it with /decrypt_phrase or the offline ` + appLinkHTML + `.`

const msgVaultDoneKeyFile = `Store the vault anywhere: it is useless without your seed phrase <b>and</b> your key file. Keep a backup of the key file. Open it with /decrypt_keyfile or the offline ` + appLinkHTML + `.`

// ---------------------------------------------------------------------------
// Split into shares
// ---------------------------------------------------------------------------

const msgSplitAskParams = `<b>Split into shares · step 1 of 2</b>

How many shares? <b>K of N</b> means N shares are created and any K of them restore the text. Fewer than K reveal nothing.

Choose below or send two numbers, for example <code>3 5</code> (N up to 16).`

const msgSplitBadParams = `Send two numbers K and N with 2 ≤ K ≤ N ≤ 16, for example <code>3 5</code>.`

// %d = K, %d = N
const msgSplitAskText = `<b>Split into shares · step 2 of 2</b>

%d of %d. Send the text to split, in a single message.

<i>Your message is deleted from the chat right after it is read.</i>`

// %d = N, %d = K
const msgSplitDone = `Created <b>%d shares</b>, any <b>%d</b> restore the text (verified). Each share follows as a QR code with text and as a file.`

// %d = K, %d = N
const msgSplitAdvice = `⚠️ Keep the shares in <b>different places</b> and delete them from this chat. Any %d of %d restore the text, fewer reveal nothing. Restore with /decrypt_split or the offline ` + appLinkHTML + `.`

// ---------------------------------------------------------------------------
// Decrypt
// ---------------------------------------------------------------------------

const msgDecChooseType = `<b>Decrypt</b>

What do you want to open?

<b>Seed phrase</b>: a vault and its seed phrase.
<b>Seed phrase + key file</b>: a vault, its seed phrase and the key file.
<b>Restore from shares</b>: K of N shares.`

// %d = step, %d = total steps
const msgDecAskVault = `<b>Decrypt · step %d of %d</b>

Send your vault: paste the BEGIN … END block or upload the <code>.vault</code> file.`

const msgVaultTooLarge = `This vault is too large.`

const msgDownloadFailed = `Could not download the file. Please try again.`

const msgNotAVault = `This is not a Best Encryption vault. Send the full BEGIN … END block or the .vault file.`

const msgOneVault = `Please send exactly one vault.`

const msgVaultTooCostly = `This vault uses key settings too heavy for the bot. Open it with the offline ` + appLinkHTML + `.`

const msgSwitchedToKeyFile = `This vault was created with a key file. Switched to <b>seed phrase + key file</b>.`

const msgSwitchedToPhrase = `This vault was created without a key file. Switched to <b>seed phrase</b>.`

const msgSwitchedToShares = `This is a share. Switched to <b>restore from shares</b>.`

// %d = step, %d = total steps
const msgDecAskKeyFile = `Vault loaded.

<b>Decrypt · step %d of %d</b>

Send the <b>key file</b> used for this vault, as a file.

<i>The message is deleted immediately.</i>`

// %d = step, %d = total steps
const msgDecAskPass = `<b>Decrypt · step %d of %d</b>

Send your <b>seed phrase</b>.

<i>The message is deleted immediately.</i>`

const msgDecWorking = `Decrypting…`

// %d = attempt, %d = max attempts
const msgDecWrong = `Wrong seed phrase (attempt %d of %d). Try again.`

// %d = attempt, %d = max attempts
const msgDecWrongKeyFile = `Wrong seed phrase or key file (attempt %d of %d). Send the seed phrase again, or /cancel to start over with another key file.`

const msgDecWrongFinal = `Too many wrong attempts. The session was wiped.`

const msgDecAskShares = `<b>Restore from shares</b>

Send the shares: paste BEGIN … END blocks (one or several per message) or upload <code>.share</code> files.

<i>Messages with shares are deleted immediately.</i>`

// %d = shares received, %d = shares needed, %d = shares still missing
const msgShareProgress = `Shares: <b>%d of %d</b>. Send %d more.`

const msgNotAShare = `This is not a Best Encryption share.`

const msgVaultInShares = `This is a vault, not a share. Use /decrypt to open it.`

const msgShareMixed = `This share belongs to a different split and was ignored.`

const msgShareDuplicate = `This share was already added.`

const msgSharesCorrupted = `The shares are damaged or do not belong together. The session was wiped.`

// %s = time until auto-delete
const msgDecResult = `<b>Decrypted.</b> Tap to reveal. This message is deleted in %s.`

// %s = time until auto-delete
const msgDecResultFile = `Decrypted text. This file is deleted from the chat in %s.`

const msgSendResultFailed = `Could not send the result. Please try again.`
