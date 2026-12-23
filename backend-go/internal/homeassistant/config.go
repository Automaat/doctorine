package homeassistant

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	owner       int
	base, token string
	rooms       map[string]string
	zone        *time.Location
	id          string
	autoSync    bool
	entities    map[string]string
}

var (
	errConfig = errors.New("invalid Home Assistant configuration")
	roomID    = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,47}$`)
	entityID  = regexp.MustCompile(`^sensor\.[a-z0-9_]{1,200}$`)
)

func LoadConfig(getenv func(string) string) (*Config, error) {
	base, token := getenv("DOCTORINE_HA_URL"), getenv("DOCTORINE_HA_TOKEN")
	raw, tz, id := getenv("DOCTORINE_HA_SENSORS"), getenv("DOCTORINE_HA_TIMEZONE"), getenv("DOCTORINE_HA_OWNER_ID")
	enabled := getenv("DOCTORINE_HA_CONTEXT_ENABLED") == "true"
	if !enabled && base == "" && token == "" && raw == "" && tz == "" && id == "" {
		return &Config{}, nil
	}
	u, err := url.Parse(base)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil ||
		(u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" ||
		token == "" || strings.ContainsAny(token, " \r\n\t") {
		return nil, errConfig
	}
	owner, err := strconv.Atoi(id)
	if err != nil || owner <= 0 {
		return nil, errConfig
	}
	loc, err := time.LoadLocation(tz)
	if err != nil || tz == "" || tz == "Local" {
		return nil, errConfig
	}
	var rooms map[string]string
	if json.Unmarshal([]byte(raw), &rooms) != nil || len(rooms) == 0 || len(rooms) > 16 {
		return nil, errConfig
	}
	seen := map[string]bool{}
	for room, entity := range rooms {
		if !roomID.MatchString(room) || !entityID.MatchString(entity) || seen[entity] {
			return nil, errConfig
		}
		seen[entity] = true
	}
	base = strings.TrimSuffix(base, "/")
	mapping, err := json.Marshal(rooms)
	if err != nil {
		return nil, errConfig
	}
	cfg := &Config{
		owner: owner, base: base, token: token, rooms: rooms, zone: loc,
		id: digest(base, tz, string(mapping)), autoSync: getenv("DOCTORINE_HA_AUTO_SYNC") == "true",
	}
	if enabled {
		cfg.entities, err = contextEntities(getenv("DOCTORINE_HA_CONTEXT_ENTITIES"), seen)
		if err != nil {
			return nil, err
		}
	}
	return cfg, nil
}

func digest(fields ...string) string {
	h := sha256.Sum256([]byte(strings.Join(fields, "\x00")))
	return hex.EncodeToString(h[:])
}

var localClient = &http.Client{
	Timeout:       20 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	Transport:     &http.Transport{DialContext: dialLocal},
}

// Dial the checked address directly, including when a local hostname resolves via DNS.
func dialLocal(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil {
		return nil, err
	}
	var d net.Dialer
	for _, ip := range ips {
		if ip.IsLoopback() || ip.IsPrivate() {
			conn, err := d.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
			if err == nil {
				return conn, nil
			}
		}
	}
	return nil, errConfig
}
