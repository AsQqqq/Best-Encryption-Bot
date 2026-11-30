// Package telegram is a minimal, dependency-free client for the Telegram Bot
// API (long polling). It implements only what the bot needs.
//
// The bot token is part of every request URL. Errors returned by this package
// never contain the URL, so the token cannot leak into logs.
package telegram

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

const apiHost = "https://api.telegram.org"

// Client talks to the Bot API.
type Client struct {
	token string
	http  *http.Client
}

// New creates a client for the given bot token.
func New(token string) *Client {
	return &Client{
		token: token,
		// Must exceed the long-polling timeout used in GetUpdates.
		http: &http.Client{Timeout: 90 * time.Second},
	}
}

// APIError is an error reported by Telegram.
type APIError struct {
	Method      string
	Code        int
	Description string
	RetryAfter  int
}

func (e *APIError) Error() string {
	return fmt.Sprintf("telegram %s: %d %s", e.Method, e.Code, e.Description)
}

type apiResponse struct {
	OK          bool            `json:"ok"`
	Result      json.RawMessage `json:"result"`
	ErrorCode   int             `json:"error_code"`
	Description string          `json:"description"`
	Parameters  *struct {
		RetryAfter int `json:"retry_after"`
	} `json:"parameters"`
}

// ---------------------------------------------------------------------------
// Types
// ---------------------------------------------------------------------------

type Update struct {
	UpdateID      int64          `json:"update_id"`
	Message       *Message       `json:"message"`
	CallbackQuery *CallbackQuery `json:"callback_query"`
}

type User struct {
	ID           int64  `json:"id"`
	IsBot        bool   `json:"is_bot"`
	FirstName    string `json:"first_name"`
	LanguageCode string `json:"language_code"`
}

type Chat struct {
	ID   int64  `json:"id"`
	Type string `json:"type"`
}

type Document struct {
	FileID   string `json:"file_id"`
	FileName string `json:"file_name"`
	FileSize int64  `json:"file_size"`
}

type Message struct {
	MessageID int64     `json:"message_id"`
	From      *User     `json:"from"`
	Chat      Chat      `json:"chat"`
	Date      int64     `json:"date"`
	Text      string    `json:"text"`
	Caption   string    `json:"caption"`
	Document  *Document `json:"document"`
	// Photo is set when an image was sent as a compressed photo (not as a
	// file). Only its presence matters to the bot.
	Photo []PhotoSize `json:"photo"`
}

type PhotoSize struct {
	FileID string `json:"file_id"`
}

type CallbackQuery struct {
	ID      string   `json:"id"`
	From    User     `json:"from"`
	Message *Message `json:"message"`
	Data    string   `json:"data"`
}

type InlineKeyboardButton struct {
	Text         string `json:"text"`
	CallbackData string `json:"callback_data,omitempty"`
	URL          string `json:"url,omitempty"`
}

type InlineKeyboardMarkup struct {
	InlineKeyboard [][]InlineKeyboardButton `json:"inline_keyboard"`
}

type File struct {
	FileID   string `json:"file_id"`
	FileSize int64  `json:"file_size"`
	FilePath string `json:"file_path"`
}

type BotCommand struct {
	Command     string `json:"command"`
	Description string `json:"description"`
}

// MessageOptions are optional settings for sent messages.
type MessageOptions struct {
	Markup *InlineKeyboardMarkup
	// Protect forbids forwarding and saving the message in Telegram clients.
	Protect bool
}

// ---------------------------------------------------------------------------
// Methods
// ---------------------------------------------------------------------------

// GetUpdates long-polls for new updates.
func (c *Client) GetUpdates(ctx context.Context, offset int64, timeoutSec int) ([]Update, error) {
	params := map[string]any{
		"offset":          offset,
		"timeout":         timeoutSec,
		"allowed_updates": []string{"message", "callback_query"},
	}
	var updates []Update
	err := c.call(ctx, "getUpdates", params, &updates)
	return updates, err
}

// DeleteWebhook makes sure long polling works even if a webhook was set.
func (c *Client) DeleteWebhook(ctx context.Context) error {
	return c.call(ctx, "deleteWebhook", map[string]any{"drop_pending_updates": false}, nil)
}

// SetMyCommands sets the command menu shown to all users.
func (c *Client) SetMyCommands(ctx context.Context, cmds []BotCommand) error {
	return c.call(ctx, "setMyCommands", map[string]any{"commands": cmds}, nil)
}

// SetChatCommands sets a command menu shown only in one private chat (used
// to show admin commands to admins only).
func (c *Client) SetChatCommands(ctx context.Context, chatID int64, cmds []BotCommand) error {
	return c.call(ctx, "setMyCommands", map[string]any{
		"commands": cmds,
		"scope":    map[string]any{"type": "chat", "chat_id": chatID},
	}, nil)
}

// SendMessage sends an HTML-formatted text message.
func (c *Client) SendMessage(ctx context.Context, chatID int64, html string, opts MessageOptions) (*Message, error) {
	params := map[string]any{
		"chat_id":              chatID,
		"text":                 html,
		"parse_mode":           "HTML",
		"link_preview_options": map[string]any{"is_disabled": true},
	}
	if opts.Markup != nil {
		params["reply_markup"] = opts.Markup
	}
	if opts.Protect {
		params["protect_content"] = true
	}
	var msg Message
	if err := c.call(ctx, "sendMessage", params, &msg); err != nil {
		return nil, err
	}
	return &msg, nil
}

// EditMessageText replaces the text (and keyboard) of a sent message.
func (c *Client) EditMessageText(ctx context.Context, chatID, messageID int64, html string, markup *InlineKeyboardMarkup) error {
	params := map[string]any{
		"chat_id":              chatID,
		"message_id":           messageID,
		"text":                 html,
		"parse_mode":           "HTML",
		"link_preview_options": map[string]any{"is_disabled": true},
	}
	if markup != nil {
		params["reply_markup"] = markup
	}
	return c.call(ctx, "editMessageText", params, nil)
}

// DeleteMessage deletes a message from a chat.
func (c *Client) DeleteMessage(ctx context.Context, chatID, messageID int64) error {
	return c.call(ctx, "deleteMessage", map[string]any{
		"chat_id":    chatID,
		"message_id": messageID,
	}, nil)
}

// AnswerCallbackQuery acknowledges an inline button press.
func (c *Client) AnswerCallbackQuery(ctx context.Context, id, text string) error {
	params := map[string]any{"callback_query_id": id}
	if text != "" {
		params["text"] = text
	}
	return c.call(ctx, "answerCallbackQuery", params, nil)
}

// SendDocument uploads data as a file.
func (c *Client) SendDocument(ctx context.Context, chatID int64, fileName string, data []byte, captionHTML string, opts MessageOptions) (*Message, error) {
	return c.sendFile(ctx, "sendDocument", "document", chatID, fileName, data, captionHTML, opts)
}

// SendPhoto uploads a PNG or JPEG image shown inline in the chat. Captions
// are limited to 1024 characters by Telegram.
func (c *Client) SendPhoto(ctx context.Context, chatID int64, fileName string, data []byte, captionHTML string, opts MessageOptions) (*Message, error) {
	return c.sendFile(ctx, "sendPhoto", "photo", chatID, fileName, data, captionHTML, opts)
}

func (c *Client) sendFile(ctx context.Context, method, field string, chatID int64, fileName string, data []byte, captionHTML string, opts MessageOptions) (*Message, error) {
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	fields := map[string]string{
		"chat_id":    strconv.FormatInt(chatID, 10),
		"caption":    captionHTML,
		"parse_mode": "HTML",
	}
	if opts.Protect {
		fields["protect_content"] = "true"
	}
	if opts.Markup != nil {
		raw, err := json.Marshal(opts.Markup)
		if err != nil {
			return nil, err
		}
		fields["reply_markup"] = string(raw)
	}
	for k, v := range fields {
		if err := w.WriteField(k, v); err != nil {
			return nil, err
		}
	}
	part, err := w.CreateFormFile(field, fileName)
	if err != nil {
		return nil, err
	}
	if _, err := part.Write(data); err != nil {
		return nil, err
	}
	if err := w.Close(); err != nil {
		return nil, err
	}

	var msg Message
	if err := c.do(ctx, method, w.FormDataContentType(), body.Bytes(), &msg); err != nil {
		return nil, err
	}
	return &msg, nil
}

// GetFile resolves a file_id to a downloadable path.
func (c *Client) GetFile(ctx context.Context, fileID string) (*File, error) {
	var f File
	if err := c.call(ctx, "getFile", map[string]any{"file_id": fileID}, &f); err != nil {
		return nil, err
	}
	return &f, nil
}

// DownloadFile downloads a file returned by GetFile, refusing files larger
// than limit bytes.
func (c *Client) DownloadFile(ctx context.Context, filePath string, limit int64) ([]byte, error) {
	u := apiHost + "/file/bot" + c.token + "/" + filePath
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, errors.New("telegram download: bad request")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("telegram download: %w", redact(err))
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("telegram download: HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, fmt.Errorf("telegram download: %w", redact(err))
	}
	if int64(len(data)) > limit {
		return nil, errors.New("telegram download: file is too large")
	}
	return data, nil
}

// ---------------------------------------------------------------------------
// Transport
// ---------------------------------------------------------------------------

func (c *Client) call(ctx context.Context, method string, params any, out any) error {
	body, err := json.Marshal(params)
	if err != nil {
		return err
	}
	return c.do(ctx, method, "application/json", body, out)
}

// do performs a request and retries once when Telegram asks to slow down.
func (c *Client) do(ctx context.Context, method, contentType string, body []byte, out any) error {
	for attempt := 0; ; attempt++ {
		err := c.doOnce(ctx, method, contentType, body, out)
		var apiErr *APIError
		if attempt == 0 && errors.As(err, &apiErr) && apiErr.RetryAfter > 0 && apiErr.RetryAfter <= 30 {
			select {
			case <-time.After(time.Duration(apiErr.RetryAfter) * time.Second):
				continue
			case <-ctx.Done():
				return ctx.Err()
			}
		}
		return err
	}
}

func (c *Client) doOnce(ctx context.Context, method, contentType string, body []byte, out any) error {
	u := apiHost + "/bot" + c.token + "/" + method
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("telegram %s: bad request", method)
	}
	req.Header.Set("Content-Type", contentType)

	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("telegram %s: %w", method, redact(err))
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return fmt.Errorf("telegram %s: %w", method, redact(err))
	}
	var r apiResponse
	if err := json.Unmarshal(raw, &r); err != nil {
		return fmt.Errorf("telegram %s: invalid response (HTTP %d)", method, resp.StatusCode)
	}
	if !r.OK {
		e := &APIError{Method: method, Code: r.ErrorCode, Description: r.Description}
		if r.Parameters != nil {
			e.RetryAfter = r.Parameters.RetryAfter
		}
		return e
	}
	if out != nil && len(r.Result) > 0 {
		if err := json.Unmarshal(r.Result, out); err != nil {
			return fmt.Errorf("telegram %s: decode result: %v", method, err)
		}
	}
	return nil
}

// redact strips the request URL (which contains the bot token) from
// transport errors.
func redact(err error) error {
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		if urlErr.Timeout() {
			return errors.New("request timed out")
		}
		return errors.New(urlErr.Err.Error())
	}
	return err
}
