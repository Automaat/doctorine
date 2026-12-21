package reminders

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"time"
	_ "time/tzdata"
)

type Telegram struct {
	client   *http.Client
	endpoint string
	chat     int64
	login    string
	zone     *time.Location
}

var tokenPattern = regexp.MustCompile(`^[0-9]+:[a-zA-Z0-9_-]+$`)

// Load enables reminders only with explicit opt-in and a complete configuration.
func Load(getenv func(string) string) (Telegram, bool, error) {
	if getenv("DOCTORINE_TELEGRAM_ENABLED") != "true" {
		return Telegram{}, false, nil
	}
	token := getenv("DOCTORINE_TELEGRAM_BOT_TOKEN")
	chat, err := strconv.ParseInt(getenv("DOCTORINE_TELEGRAM_VERIFIED_CHAT_ID"), 10, 64)
	origin, parseErr := url.Parse(getenv("DOCTORINE_TELEGRAM_ORIGIN"))
	zoneName := getenv("DOCTORINE_TELEGRAM_TIMEZONE")
	zone, zoneErr := time.LoadLocation(zoneName)
	if !tokenPattern.MatchString(token) || err != nil || chat <= 0 || parseErr != nil ||
		origin.Scheme != "https" || origin.Hostname() == "" || origin.User != nil ||
		(origin.Path != "" && origin.Path != "/") || origin.RawQuery != "" || origin.Fragment != "" ||
		zoneName == "" || zoneName == "Local" || zoneErr != nil {
		return Telegram{}, false, errors.New("invalid Telegram reminder configuration")
	}
	return Telegram{
		client:   &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
		endpoint: "https://api.telegram.org/bot" + token + "/",
		chat:     chat,
		login:    "https://" + origin.Host + "/login",
		zone:     zone,
	}, true, nil
}

type chatInfo struct {
	ID   int64  `json:"id"`
	Type string `json:"type"`
}

func (t *Telegram) matches(c chatInfo) bool {
	return c.Type == "private" && c.ID == t.chat
}

func (t *Telegram) verify(ctx context.Context) bool {
	var response struct {
		OK     bool     `json:"ok"`
		Result chatInfo `json:"result"`
	}
	return t.call(ctx, "getChat", map[string]any{"chat_id": t.chat}, &response) && response.OK && t.matches(response.Result)
}

func (t *Telegram) send(ctx context.Context, count int) bool {
	var response struct {
		OK     bool `json:"ok"`
		Result struct {
			ID   int64    `json:"message_id"`
			Chat chatInfo `json:"chat"`
		} `json:"result"`
	}
	body := map[string]any{
		"chat_id":              t.chat,
		"text":                 fmt.Sprintf("Reminders: %d\nSign in: %s", count, t.login),
		"protect_content":      true,
		"link_preview_options": map[string]bool{"is_disabled": true},
	}
	return t.call(ctx, "sendMessage", body, &response) && response.OK && response.Result.ID > 0 && t.matches(response.Result.Chat)
}

// Transport errors include the bot URL. Never return them or API bodies to callers.
func (t *Telegram) call(ctx context.Context, method string, body, result any) bool {
	data, err := json.Marshal(body)
	if err != nil {
		return false
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, t.endpoint+method, bytes.NewReader(data))
	if err != nil {
		return false
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := t.client.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return false
	}
	data, err = io.ReadAll(io.LimitReader(resp.Body, 65537))
	return err == nil && len(data) <= 65536 && json.Unmarshal(data, result) == nil
}
