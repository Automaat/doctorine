// Package garmin implements a single operator-managed, personal-only import.
package garmin

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Automaat/doctorine/backend-go/internal/db"
	"github.com/Automaat/doctorine/backend-go/internal/measurements"
)

var errConfig = errors.New("invalid or disabled Garmin personal configuration")

type config struct {
	owner           int
	profile         int64
	name            string
	zone            *time.Location
	key             string
	expires         time.Time
	source          measurements.Source
	scopes          map[string]bool
	contextEnabled  bool
	extendedEnabled bool
}

func load(getenv func(string) string, local bool) (config, error) {
	var cfg config
	get := func(key string) string { return getenv("DOCTORINE_GARMIN_" + key) }
	owner, e1 := strconv.Atoi(get("OWNER_ID"))
	profile, e2 := strconv.ParseInt(get("PROFILE_ID"), 10, 64)
	if e1 != nil || owner <= 0 || e2 != nil || profile <= 0 {
		return cfg, errConfig
	}
	cfg.owner = owner
	cfg.profile = profile
	cfg.source = measurements.Source{SourceID: "garmin-personal", Profile: recordID("profile", profile), Priority: 10}
	if local {
		return cfg, nil
	}
	if getenv("DOCTORINE_MODE") != "personal" {
		return cfg, errConfig
	}
	if flag := get("CONTEXT_ENABLED"); flag != "" {
		cfg.contextEnabled, e1 = strconv.ParseBool(flag)
		if e1 != nil {
			return cfg, errConfig
		}
	}
	if flag := get("EXTENDED_ENABLED"); flag != "" {
		cfg.extendedEnabled, e1 = strconv.ParseBool(flag)
		if e1 != nil {
			return cfg, errConfig
		}
	}
	cfg.scopes = map[string]bool{}
	for scope := range strings.SplitSeq(get("SCOPES"), ",") {
		switch scope {
		case "daily", "sleep", "hrv", "activities", "weight":
			cfg.scopes[scope] = true
		default:
			return cfg, errConfig
		}
	}
	cfg.extendedEnabled = cfg.extendedEnabled && (cfg.scopes["daily"] || cfg.scopes["activities"])
	cfg.name = get("DISPLAY_NAME")
	cfg.key = get("API_KEY")
	zone := get("TIMEZONE")
	if cfg.name == "" || strings.EqualFold(cfg.name, "guest") || cfg.key == "" ||
		strings.ContainsAny(cfg.key, " \t\r\n") || zone == "" || zone == "Local" {
		return cfg, errConfig
	}
	cfg.zone, e1 = time.LoadLocation(zone)
	cfg.expires, e2 = time.Parse(time.RFC3339, get("KEY_EXPIRES_AT"))
	if e1 != nil || e2 != nil {
		return cfg, errConfig
	}
	return cfg, nil
}

// Command keeps credentials out of HTTP handlers, request logs and the database.
func Command(ctx context.Context, args []string, getenv func(string) string, out io.Writer) error {
	if len(args) == 0 || (args[0] != "history" && len(args) != 1) {
		return errConfig
	}
	action := args[0]
	switch action {
	case "preview", "connect", "run", "sync", "disconnect", "delete", "history":
	default:
		return errConfig
	}
	local := action == "disconnect" || action == "delete"
	cfg, err := load(getenv, local)
	if err != nil {
		return err
	}
	client := newClient(cfg)
	output := json.NewEncoder(out)
	if action == "preview" && !cfg.extendedEnabled {
		return client.preview(ctx, nil, output)
	}
	var plan historyPlan
	if action == "history" {
		plan, err = client.parseHistory(args[1:], time.Now())
		if err != nil {
			return err
		}
	}
	dsn := getenv("DATABASE_URL")
	if dsn == "" {
		return errConfig
	}
	pool, err := db.New(ctx, dsn)
	if err != nil {
		return errStorage
	}
	defer pool.Close()
	if action == "preview" {
		return client.preview(ctx, pool, output)
	}
	if action == "history" {
		return client.history(ctx, pool, plan, output, 250*time.Millisecond)
	}
	if local {
		err := disconnect(ctx, pool, cfg, action == "delete")
		if err != nil && !errors.Is(err, errDisconnected) {
			return errStorage
		}
		return err
	}
	return client.run(ctx, pool, action, output)
}

func (c *client) run(ctx context.Context, pool *pgxpool.Pool, action string, output *json.Encoder) error {
	warned := false
	for {
		if !warned && time.Until(c.cfg.expires) <= 7*24*time.Hour {
			if err := output.Encode("Garmin key expires within seven days or has expired"); err != nil {
				return err
			}
			warned = true
		}
		result, err := c.sync(ctx, pool, action == "connect")
		if action == "run" && errors.Is(err, context.Canceled) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := result.write(output); err != nil {
			return err
		}
		if action != "run" || errors.Is(result.failure, errAccess) || errors.Is(result.failure, errProfile) {
			return result.failure
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(time.Until(result.next)):
		}
	}
}

func (c *client) preview(ctx context.Context, pool *pgxpool.Pool, output *json.Encoder) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	b := newBatch(c.cfg, time.Now(), 30, nil)
	if err := c.collect(ctx, b); err != nil {
		return err
	}
	if c.cfg.extendedEnabled {
		if pool == nil || pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
			return b.applyExtended(ctx, tx)
		}) != nil {
			return errStorage
		}
	}
	summary := b.summary()
	summary["key_expiring"] = time.Until(c.cfg.expires) <= 7*24*time.Hour
	return output.Encode(summary)
}

func (o outcome) write(output *json.Encoder) error {
	summary := map[string]any{}
	if o.batch != nil {
		summary = o.batch.summary()
	}
	if o.failure != nil {
		summary["error"] = o.failure.Error()
	}
	if !errors.Is(o.failure, errAccess) && !errors.Is(o.failure, errProfile) {
		summary["next_sync"] = o.next
	}
	return output.Encode(summary)
}
