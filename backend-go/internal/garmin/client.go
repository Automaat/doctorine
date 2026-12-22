package garmin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	origin      = "https://personal.connectapi.garmin.com"
	tokenPath   = "/personalapitoken-service/personal-api/personal-api-key/token"
	profilePath = "/userprofile-service/userprofile/settings"
)

var (
	errAccess      = errors.New("expired or revoked Garmin access")
	errProfile     = errors.New("unverified Garmin profile")
	errResponse    = errors.New("invalid Garmin response")
	errUnavailable = errors.New("temporarily unavailable Garmin service")
	errLimited     = errors.New("rate limited by Garmin")
	errUnsupported = errors.New("unsupported Garmin endpoint")
	errNotFound    = fmt.Errorf("%w: not found", errUnsupported)
	errDenied      = errors.New("access to Garmin endpoint denied")
)

type client struct {
	cfg           config
	http          *http.Client
	token         string
	renewAt       time.Time
	retryAt       time.Time
	generation    string
	beforeRequest func(context.Context) error
}

func newClient(cfg config) *client {
	return &client{cfg: cfg, http: &http.Client{
		Timeout:       15 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

func (c *client) request(ctx context.Context, method, path, auth string) ([]byte, error) {
	if c.beforeRequest != nil {
		if err := c.beforeRequest(ctx); err != nil {
			return nil, err
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, origin+path, http.NoBody)
	if err != nil {
		return nil, errResponse
	}
	req.Header.Set("Authorization", auth)
	if path == tokenPath {
		req.Header.Set("Accept", "*/*")
	} else {
		req.Header.Set("Accept", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, errUnavailable
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusNoContent:
		if path == tokenPath || path == profilePath {
			return nil, errAccess
		}
		return nil, nil
	case http.StatusUnauthorized:
		return nil, errAccess
	case http.StatusForbidden:
		if path == tokenPath || path == profilePath {
			return nil, errAccess
		}
		return nil, errDenied
	case http.StatusTooManyRequests:
		c.retryAt = retryTime(resp.Header.Get("Retry-After"), time.Now())
		return nil, errLimited
	case http.StatusNotFound:
		if path == tokenPath || path == profilePath {
			return nil, errUnsupported
		}
		return nil, errNotFound
	case http.StatusNotImplemented:
		return nil, errUnsupported
	case http.StatusBadRequest:
		if path == tokenPath {
			return nil, errAccess
		}
		return nil, errResponse
	case http.StatusOK:
	default:
		return nil, errUnavailable
	}
	const maxBytes = 4 << 20
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil || len(body) > maxBytes {
		return nil, errResponse
	}
	return body, nil
}

func retryTime(header string, now time.Time) time.Time {
	if seconds, err := strconv.ParseUint(header, 10, 32); err == nil {
		return now.Add(time.Duration(max(seconds, 60)) * time.Second)
	}
	if date, err := http.ParseTime(header); err == nil && date.After(now) {
		return date
	}
	return now.Add(15 * time.Minute)
}

func (c *client) authorize(ctx context.Context) error {
	now := time.Now()
	if !now.Before(c.cfg.expires) {
		return errAccess
	}
	if c.token != "" && now.Before(c.renewAt) {
		return nil
	}
	body, err := c.request(ctx, http.MethodPost, tokenPath, "ApiKey "+c.cfg.key)
	if err != nil {
		return err
	}
	token := strings.TrimSpace(string(body))
	if token == "" || strings.ContainsAny(token, " \r\n\t{}\"") {
		return errResponse
	}
	c.token = token
	c.renewAt = now.Add(23 * time.Hour)
	return nil
}

func (c *client) get(ctx context.Context, path string, out any) error {
	for range 2 {
		if err := c.authorize(ctx); err != nil {
			return err
		}
		body, err := c.request(ctx, http.MethodGet, path, "Bearer "+c.token)
		if err == nil && body != nil && json.Unmarshal(body, out) != nil {
			return errResponse
		}
		if !errors.Is(err, errAccess) {
			return err
		}
		c.token = ""
	}
	return errAccess
}

func (c *client) verify(ctx context.Context) error {
	var user struct {
		identity
		Name string `json:"displayName"`
		Zone string `json:"timeZone"`
	}
	if err := c.get(ctx, profilePath, &user); err != nil {
		return err
	}
	if !user.matches(c.cfg.profile, false) || user.Name != c.cfg.name || user.Zone != c.cfg.zone.String() {
		return errProfile
	}
	return nil
}
