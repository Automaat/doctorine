package journal

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type Telegram struct {
	now             func() time.Time
	owner           int
	bot, chat, user int64
	zone            *time.Location
	binding         [sha256.Size]byte
	endpoint        string
	summaryOrigin   string
	client          *http.Client
}

var (
	errConfig    = errors.New("invalid journal Telegram configuration")
	errTransport = errors.New("journal Telegram unavailable")
	errOversized = fmt.Errorf("%w: oversized response", errTransport)
	errConsumer  = errors.New("journal Telegram consumer conflict")
	tokenFormat  = regexp.MustCompile(`^[1-9][0-9]*:[a-zA-Z0-9_-]+$`)
)

// LoadTelegram returns no consumer until the dedicated integration is enabled.
func LoadTelegram(getenv func(string) string) (Telegram, bool, error) {
	const prefix = "DOCTORINE_JOURNAL_TELEGRAM_"
	if getenv(prefix+"ENABLED") != "true" {
		return Telegram{}, false, nil
	}
	token := getenv(prefix + "BOT_TOKEN")
	botID, _, _ := strings.Cut(token, ":")
	reminderID, _, _ := strings.Cut(getenv("DOCTORINE_TELEGRAM_BOT_TOKEN"), ":")
	bot, err := strconv.ParseInt(botID, 10, 64)
	if err != nil || !tokenFormat.MatchString(token) || strings.TrimLeft(reminderID, "0") == botID {
		return Telegram{}, false, errConfig
	}
	owner, err := strconv.ParseInt(getenv(prefix+"OWNER_ID"), 10, 32)
	if err != nil || owner <= 0 {
		return Telegram{}, false, errConfig
	}
	chat, err := strconv.ParseInt(getenv(prefix+"CHAT_ID"), 10, 64)
	if err != nil || chat <= 0 || chat == bot {
		return Telegram{}, false, errConfig
	}
	user, err := strconv.ParseInt(getenv(prefix+"USER_ID"), 10, 64)
	if err != nil || user != chat {
		return Telegram{}, false, errConfig
	}
	name := getenv(prefix + "TIMEZONE")
	zone, err := time.LoadLocation(name)
	if err != nil || name == "" || name == "Local" {
		return Telegram{}, false, errConfig
	}
	origin, err := eveningOrigin(getenv(prefix+"ORIGIN"), getenv("DOCTORINE_OIDC_REDIRECT_URL"))
	if err != nil {
		return Telegram{}, false, err
	}
	return Telegram{
		summaryOrigin: origin,
		now:           time.Now, owner: int(owner), bot: bot, chat: chat, user: user, zone: zone,
		binding:  sha256.Sum256([]byte(token + "\x00" + strconv.FormatInt(chat, 10) + "\x00" + name)),
		endpoint: "https://api.telegram.org/bot" + token + "/",
		client:   &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
	}, true, nil
}

// Only use a configured HTTPS origin. Never derive links from request headers.
func eveningOrigin(origin, callback string) (string, error) {
	if origin == "" {
		if !strings.HasSuffix(callback, "/api/auth/oidc/callback") {
			return "", nil
		}
		candidate := strings.TrimSuffix(callback, "/api/auth/oidc/callback")
		if !strings.HasPrefix(candidate, "https://") {
			return "", nil
		}
		origin = candidate
	}
	u, err := url.Parse(origin)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || (origin != "https://"+u.Host && origin != "https://"+u.Host+"/") {
		return "", errConfig
	}
	return "https://" + u.Host, nil
}

type telegramChat struct {
	ID   int64  `json:"id"`
	Type string `json:"type"`
}
type telegramUser struct {
	ID  int64 `json:"id"`
	Bot *bool `json:"is_bot"`
}
type telegramMessage struct {
	ID          int64         `json:"message_id"`
	Chat        telegramChat  `json:"chat"`
	From        *telegramUser `json:"from"`
	Date        *int64        `json:"date"`
	Forward     *struct{}     `json:"forward_origin"`
	ForwardDate int64         `json:"forward_date"`
	Automatic   bool          `json:"is_automatic_forward"`
}
type telegramCallback struct {
	ID      string          `json:"id"`
	From    telegramUser    `json:"from"`
	Message telegramMessage `json:"message"`
	Data    string          `json:"data"`
	Inline  string          `json:"inline_message_id"`
}

// Only the update cursor and callback envelope are decoded. Old queued messages are skipped.
type telegramUpdate struct {
	ID       int64            `json:"update_id"`
	Callback telegramCallback `json:"callback_query"`
}

type rateLimitError struct{ after time.Duration }

func (*rateLimitError) Error() string { return "journal Telegram rate limited" }

// Never propagate provider errors, response bodies or request URLs.
func (b *Telegram) call(ctx context.Context, method string, params, result any) error {
	data, err := json.Marshal(params)
	if err != nil {
		return errTransport
	}
	if method != "getUpdates" {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 4*time.Second)
		defer cancel()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, b.endpoint+method, bytes.NewReader(data))
	if err != nil {
		return errTransport
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := b.client.Do(req)
	if err != nil {
		return errTransport
	}
	defer resp.Body.Close()
	var envelope struct {
		OK         bool `json:"ok"`
		Code       int  `json:"error_code"`
		Parameters struct {
			RetryAfter int `json:"retry_after"`
		} `json:"parameters"`
		Result any `json:"result"`
	}
	envelope.Result = result
	const limit = 1 << 20
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	valid := err == nil && len(body) <= limit && json.Unmarshal(body, &envelope) == nil
	switch {
	case resp.StatusCode == http.StatusConflict || envelope.Code == http.StatusConflict:
		return errConsumer
	case resp.StatusCode == http.StatusTooManyRequests || envelope.Code == http.StatusTooManyRequests:
		return &rateLimitError{time.Duration(min(max(1, envelope.Parameters.RetryAfter), 86400)) * time.Second}
	case resp.StatusCode == http.StatusOK && len(body) > limit:
		return errOversized
	case !valid || resp.StatusCode != http.StatusOK || !envelope.OK || envelope.Result == nil:
		return errTransport
	}
	return nil
}

func (b *Telegram) matches(c telegramChat) bool { return c.Type == "private" && c.ID == b.chat }

func (b *Telegram) checkWebhook(ctx context.Context) error {
	var webhook struct {
		URL *string `json:"url"`
	}
	if err := b.call(ctx, "getWebhookInfo", struct{}{}, &webhook); err != nil {
		return err
	}
	if webhook.URL == nil || *webhook.URL != "" {
		return errConsumer
	}
	return nil
}

func (b *Telegram) checkChat(ctx context.Context) error {
	var chat telegramChat
	if err := b.call(ctx, "getChat", map[string]int64{"chat_id": b.chat}, &chat); err != nil {
		return err
	}
	if !b.matches(chat) {
		return errTransport
	}
	return nil
}

func (b *Telegram) updates(ctx context.Context, offset int64, timeout, limit int) ([]telegramUpdate, error) {
	var updates []telegramUpdate
	err := b.call(ctx, "getUpdates", map[string]any{
		"offset": offset, "timeout": timeout, "limit": limit, "allowed_updates": []string{"callback_query"},
	}, &updates)
	return updates, err
}

type button struct {
	Text string `json:"text"`
	Data string `json:"callback_data"`
}

func (b *Telegram) send(ctx context.Context, plan deliveryPlan, prompt string) (int64, error) {
	text, buttons := keyboard(plan, prompt)
	var rows any = buttons
	if plan.kind == "summary" {
		if b.summaryOrigin == "" || !validDay(plan.day) {
			return 0, ErrConflict
		}
		text = "Czas na wieczorne podsumowanie w Doctorine."
		links := [][]map[string]string{{{"text": "Podsumuj dzień", "url": b.summaryOrigin + "/journal/evening/" + plan.day}}}
		if plan.weekly {
			links = append(links, []map[string]string{{"text": "Otwórz tydzień", "url": b.summaryOrigin + "/weekly/summary"}})
		}
		rows = links
	} else if len(buttons) == 0 {
		return 0, ErrConflict
	}
	var m telegramMessage
	err := b.call(ctx, "sendMessage", map[string]any{
		"chat_id": b.chat, "text": text, "protect_content": true, "disable_notification": true,
		"reply_markup": map[string]any{"inline_keyboard": rows},
	}, &m)
	if err != nil {
		return 0, err
	}
	if m.ID <= 0 || !b.matches(m.Chat) || !b.sentByBot(m) {
		return 0, errTransport
	}
	return m.ID, nil
}

func (b *Telegram) sentByBot(m telegramMessage) bool {
	return m.From != nil && m.From.ID == b.bot && m.From.Bot != nil && *m.From.Bot && m.Forward == nil && m.ForwardDate == 0 && !m.Automatic
}
