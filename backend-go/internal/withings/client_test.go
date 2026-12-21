package withings

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const (
	validGroup    = `{"grpid":5586822735,"attrib":0,"category":1,"date":1704067200,"modified":1704067205,"measures":[{"type":10,"value":1234,"unit":-1},{"type":9,"value":8,"unit":1},{"type":11,"value":55,"unit":0}]}`
	missingGroup  = `{"grpid":99,"category":1,"date":1704067200,"modified":1704067205,"measures":[{"type":10,"value":121,"unit":0}]}`
	pageOne       = `{"status":0,"body":{"timezone":"Europe/Warsaw","updatetime":"1704067300","more":1,"offset":42,"measuregrps":[` + validGroup + `,` + missingGroup + `]}}`
	pageTwo       = `{"status":0,"body":{"timezone":"Europe/Warsaw","updatetime":1704067310,"more":0,"measuregrps":[` + validGroup + `]}}`
	tokenResponse = `{"status":0,"body":{"userid":42,"access_token":"fake-access","refresh_token":"fake-refresh","expires_in":10800,"scope":"user.metrics","token_type":"Bearer"}}`
)

func config(t *testing.T, server http.HandlerFunc) *Config {
	t.Helper()
	local := httptest.NewServer(server)
	t.Cleanup(local.Close)
	values := map[string]string{
		"DOCTORINE_WITHINGS_CLIENT_ID":     "test-id",
		"DOCTORINE_WITHINGS_CLIENT_SECRET": "test-secret",
		"DOCTORINE_WITHINGS_REDIRECT_URL":  "https://app.example/api/withings/callback",
		"DOCTORINE_WITHINGS_KEY":           base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, 32)),
	}
	cfg, enabled, err := Load(func(k string) string { return values[k] })
	if !enabled || err != nil {
		t.Fatalf("config: %v", err)
	}
	cfg.endpoint = local.URL
	return &cfg
}

func TestDisabledAndEncrypted(t *testing.T) {
	if _, enabled, err := Load(func(string) string { return "" }); err != nil || enabled {
		t.Fatal("enabled without configuration")
	}
	if _, _, err := Load(func(string) string { return "incomplete" }); err == nil {
		t.Fatal("accepted invalid config")
	}
	cfg := config(t, nil)
	token := credentials{UserID: 42, Access: "fake-access", Refresh: "fake-refresh"}
	encrypted, err := cfg.seal(5, token)
	if err != nil || bytes.Contains(encrypted, []byte("fake-")) {
		t.Fatal("credentials exposed")
	}
	profile := cfg.profile(42)
	if got, err := cfg.open(5, profile, encrypted); err != nil || got != token {
		t.Fatal("cannot read credentials")
	}
	if _, err := cfg.open(6, profile, encrypted); err == nil {
		t.Fatal("accepted credentials of another owner")
	}
	if _, err := cfg.open(5, cfg.profile(43), encrypted); err == nil {
		t.Fatal("accepted credentials of another profile")
	}
}

func TestPressureGroups(t *testing.T) {
	var p page
	raw := `{"updatetime":1704067300,"timezone":"Europe/Warsaw","more":0,"measuregrps":[` + validGroup + `,` + missingGroup + `,{"grpid":100,"category":1,"date":1704067200,"modified":1704067205,"measures":[{"type":9,"value":75,"unit":0}]}]}`
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		t.Fatal(err)
	}
	b := batch{groups: make(map[int64]pair)}
	if err := b.add(p); err != nil {
		t.Fatal(err)
	}
	samples, incomplete := b.samples()
	if incomplete != 2 || len(samples) != 2 {
		t.Fatal("paired incomplete groups")
	}
	a, d := samples[0], samples[1]
	if a.Definition != "systolic" || d.Definition != "diastolic" || a.Value != 123.4 || d.Value != 80 ||
		a.Unit != "mmHg" || d.Unit != "mmHg" || a.GroupID != "5586822735" || a.GroupID != d.GroupID ||
		a.SampleID == d.SampleID || a.Timezone != "Europe/Warsaw" || a.Timezone != d.Timezone || a.ObservedAt.Unix() != 1704067200 ||
		!a.ObservedAt.Equal(*d.ObservedAt) {
		t.Fatalf("unexpected pair: %+v", samples)
	}
	for _, change := range []struct{ from, to string }{
		{`"unit":-1`, `"unit":null`},
		{`"unit":-1`, `"unit":-999`},
		{`"unit":1`, `"unit":3`},
		{`"type":11`, `"type":9`},
		{`"value":8`, `"value":0`},
		{`"attrib":0`, `"attrib":1`},
		{`"category":1`, `"category":2`},
	} {
		var g group
		if err := json.Unmarshal([]byte(strings.Replace(validGroup, change.from, change.to, 1)), &g); err != nil {
			t.Fatal(err)
		}
		if g.pressure("UTC").systolic != 0 {
			t.Errorf("accepted %v", change)
		}
	}
	p.Groups[0].Attrib = 5
	if p.Groups[0].pressure("UTC").quality != "device_average" {
		t.Fatal("device average treated as an individual reading")
	}
}

func TestProviderValidation(t *testing.T) {
	for _, reply := range []string{pageOne, strings.Replace(pageTwo, "Europe/Warsaw", "Not/AZone", 1), `{"body":{}}`, `{"status":0,"body":{}}`} {
		cfg := config(t, func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, reply) })
		if _, err := cfg.fetch(t.Context(), "fake", cursor{}); !errors.Is(err, errRequest) {
			t.Fatal("accepted invalid page or stalled offset")
		}
	}
	cfg := config(t, func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, tokenResponse) })
	if _, err := cfg.token(t.Context(), "", credentials{UserID: 7}); !errors.Is(err, errDenied) {
		t.Fatal("accepted profile change")
	}
	for _, code := range []int{200, 429} {
		cfg = config(t, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Retry-After", "120")
			w.WriteHeader(code)
			fmt.Fprint(w, `{"status":601}`)
		})
		_, err := cfg.fetch(t.Context(), "fake", cursor{})
		if limit, ok := errors.AsType[*rateLimitError](err); !ok || time.Until(limit.retry) < 119*time.Second {
			t.Fatalf("rate limit %v", err)
		}
	}
}
