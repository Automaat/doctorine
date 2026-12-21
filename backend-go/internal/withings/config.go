package withings

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

const callbackPath = "/api/withings/callback"

type Config struct {
	id, secret, redirect string
	box                  cipher.AEAD
	http                 *http.Client
	endpoint             string
}

// Load enables Withings only when the complete server-side configuration is present.
func Load(getenv func(string) string) (Config, bool, error) {
	id, secret := getenv("DOCTORINE_WITHINGS_CLIENT_ID"), getenv("DOCTORINE_WITHINGS_CLIENT_SECRET")
	redirect, key := getenv("DOCTORINE_WITHINGS_REDIRECT_URL"), getenv("DOCTORINE_WITHINGS_KEY")
	if id == "" && secret == "" && redirect == "" && key == "" {
		return Config{}, false, nil
	}
	u, err := url.Parse(redirect)
	if id == "" || secret == "" || err != nil || u.Hostname() == "" || u.Path != callbackPath ||
		u.User != nil || u.RawQuery != "" || u.Fragment != "" || !validScheme(u) {
		return Config{}, false, errors.New("invalid Withings configuration")
	}
	raw, err := base64.StdEncoding.DecodeString(key)
	if err != nil || len(raw) != 32 {
		return Config{}, false, errors.New("invalid Withings key")
	}
	block, err := aes.NewCipher(raw)
	if err != nil {
		return Config{}, false, err
	}
	box, err := cipher.NewGCM(block)
	if err != nil {
		return Config{}, false, err
	}
	return Config{
		id: id, secret: secret, redirect: redirect, box: box, endpoint: "https://wbsapi.withings.net",
		http: &http.Client{Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
	}, true, nil
}

func validScheme(u *url.URL) bool {
	return u.Scheme == "https" || (u.Scheme == "http" && (u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1"))
}

type credentials struct {
	UserID  int64     `json:"userid"`
	Access  string    `json:"access"`
	Refresh string    `json:"refresh"`
	Expires time.Time `json:"expires"`
}

func (c *Config) profile(userID int64) string {
	h := hmac.New(sha256.New, []byte(c.secret))
	h.Write([]byte("withings-profile:" + strconv.FormatInt(userID, 10)))
	return base64.RawURLEncoding.EncodeToString(h.Sum(nil))
}

func (c *Config) seal(owner int, t credentials) ([]byte, error) {
	encoded, err := json.Marshal(t)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, c.box.NonceSize())
	rand.Read(nonce)
	return c.box.Seal(nonce, nonce, encoded, []byte(strconv.Itoa(owner))), nil
}

func (c *Config) open(owner int, profile string, sealed []byte) (credentials, error) {
	var t credentials
	n := c.box.NonceSize()
	if len(sealed) < n {
		return credentials{}, errors.New("truncated Withings credentials")
	}
	raw, err := c.box.Open(nil, sealed[:n], sealed[n:], []byte(strconv.Itoa(owner)))
	if err != nil || json.Unmarshal(raw, &t) != nil || c.profile(t.UserID) != profile {
		return credentials{}, errors.New("invalid Withings credentials")
	}
	return t, nil
}
