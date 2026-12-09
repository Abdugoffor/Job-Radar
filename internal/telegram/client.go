package telegram

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"
)

type Client struct {
	token  string
	client *http.Client
}

func New(token string) *Client {
	return &Client{token: token, client: &http.Client{Timeout: 45 * time.Second}}
}

type Button struct {
	Text string `json:"text"`
	Data string `json:"callback_data,omitempty"`
	URL  string `json:"url,omitempty"`
}
type Update struct {
	ID      int64 `json:"update_id"`
	Message *struct {
		Text string
		Chat struct{ ID int64 }
	}
	Callback *struct {
		ID, Data string
		Message  *struct{ Chat struct{ ID int64 } }
	} `json:"callback_query"`
}

func (a *Client) Call(method string, payload any, result any) error {
	b, e := json.Marshal(payload)
	if e != nil {
		return e
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	req, e := http.NewRequestWithContext(ctx, "POST", "https://api.telegram.org/bot"+a.token+"/"+method, bytes.NewReader(b))
	if e != nil {
		return errors.New("Telegram request error")
	}
	req.Header.Set("Content-Type", "application/json")
	res, e := a.client.Do(req)
	if e != nil {
		return errors.New("Telegram network error")
	}
	defer res.Body.Close()
	var r struct {
		OK          bool
		Description string
		Result      json.RawMessage
	}
	if e = json.NewDecoder(res.Body).Decode(&r); e != nil {
		return e
	}
	if !r.OK {
		return fmt.Errorf("Telegram %s: %s", method, r.Description)
	}
	if result != nil {
		return json.Unmarshal(r.Result, result)
	}
	return nil
}
func (a *Client) Send(chat string, s string, buttons [][]Button) error {
	return a.send(chat, cut(s, 3900), "", buttons)
}

func (a *Client) SendHTML(chat string, s string, buttons [][]Button) error {
	return a.send(chat, s, "HTML", buttons)
}

func (a *Client) send(chat, s, parseMode string, buttons [][]Button) error {
	p := map[string]any{"chat_id": chat, "text": s, "link_preview_options": map[string]bool{"is_disabled": true}}
	if parseMode != "" {
		p["parse_mode"] = parseMode
	}
	if len(buttons) > 0 {
		p["reply_markup"] = map[string]any{"inline_keyboard": buttons}
	}
	return a.Call("sendMessage", p, nil)
}

func cut(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}
