package withings

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

var (
	errDenied  = errors.New("withings authorization denied")
	errRequest = errors.New("withings request failed")
)

type rateLimitError struct{ retry time.Time }

func (e *rateLimitError) Error() string { return "Withings rate limit" }

func rateLimit(value string) error {
	if date, err := http.ParseTime(value); err == nil && date.After(time.Now()) {
		return &rateLimitError{date}
	}
	seconds, err := strconv.ParseInt(value, 10, 32)
	if err != nil || seconds < 1 {
		seconds = 60
	}
	return &rateLimitError{time.Now().Add(time.Duration(seconds) * time.Second)}
}

func (c *Config) post(ctx context.Context, path, access string, form url.Values, target any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint+path, strings.NewReader(form.Encode()))
	if err != nil {
		return errRequest
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if access != "" {
		req.Header.Set("Authorization", "Bearer "+access)
	}
	res, err := c.http.Do(req)
	if err != nil {
		return errRequest
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusTooManyRequests {
		return rateLimit(res.Header.Get("Retry-After"))
	}
	if res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusForbidden {
		return errDenied
	}
	if res.StatusCode >= 500 || res.StatusCode >= 300 && res.StatusCode < 400 {
		return errRequest
	}
	var reply struct {
		Status *int            `json:"status"`
		Error  string          `json:"error"`
		Body   json.RawMessage `json:"body"`
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if err != nil || json.Unmarshal(raw, &reply) != nil {
		return errRequest
	}
	if reply.Error == "invalid_grant" || reply.Error == "access_denied" {
		return errDenied
	}
	if reply.Status == nil {
		return errRequest
	}
	switch *reply.Status {
	case 0:
		if res.StatusCode != http.StatusOK || (target != nil && json.Unmarshal(reply.Body, target) != nil) {
			return errRequest
		}
		return nil
	case 100, 101, 102, 200, 214, 401, 403:
		return errDenied
	case 429, 601:
		return rateLimit(res.Header.Get("Retry-After"))
	default:
		return errRequest
	}
}

func (c *Config) token(ctx context.Context, code string, previous credentials) (credentials, error) {
	form := url.Values{"action": {"requesttoken"}, "client_id": {c.id}, "client_secret": {c.secret}}
	if code != "" {
		form.Set("grant_type", "authorization_code")
		form.Set("code", code)
		form.Set("redirect_uri", c.redirect)
	} else {
		form.Set("grant_type", "refresh_token")
		form.Set("refresh_token", previous.Refresh)
	}
	var body struct {
		UserID   json.Number `json:"userid"`
		Access   string      `json:"access_token"`
		Refresh  string      `json:"refresh_token"`
		Scope    string      `json:"scope"`
		Lifetime int64       `json:"expires_in"`
	}
	if err := c.post(ctx, "/v2/oauth2", "", form, &body); err != nil {
		return credentials{}, err
	}
	userID, err := body.UserID.Int64()
	if err != nil || userID <= 0 || (previous.UserID != 0 && previous.UserID != userID) ||
		!slices.Contains(strings.Split(body.Scope, ","), "user.metrics") {
		return credentials{}, errDenied
	}
	if body.Access == "" || body.Refresh == "" || body.Lifetime <= 0 || body.Lifetime > 1<<31 {
		return credentials{}, errRequest
	}
	return credentials{UserID: userID, Access: body.Access, Refresh: body.Refresh, Expires: time.Now().Add(time.Duration(body.Lifetime) * time.Second)}, nil
}

func (c *Config) signed(action, key, value string) url.Values {
	mac := hmac.New(sha256.New, []byte(c.secret))
	mac.Write([]byte(strings.Join([]string{action, c.id, value}, ",")))
	return url.Values{"action": {action}, "client_id": {c.id}, key: {value}, "signature": {hex.EncodeToString(mac.Sum(nil))}}
}

func (c *Config) revoke(ctx context.Context, userID int64) error {
	var body struct {
		Nonce string `json:"nonce"`
	}
	params := c.signed("getnonce", "timestamp", strconv.FormatInt(time.Now().Unix(), 10))
	if err := c.post(ctx, "/v2/signature", "", params, &body); err != nil {
		return err
	}
	if body.Nonce == "" {
		return errRequest
	}
	form := c.signed("revoke", "nonce", body.Nonce)
	form.Set("userid", strconv.FormatInt(userID, 10))
	return c.post(ctx, "/v2/oauth2", "", form, nil)
}
