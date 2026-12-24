package journal

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	areaName = regexp.MustCompile("^[a-z][a-z0-9_-]{0,31}$")
	errAreas = errors.New("invalid DOCTORINE_OUTDOOR_AREAS")
)

type areaConfig struct {
	ID        string `json:"id"`
	Latitude  *int   `json:"latitude"`
	Longitude *int   `json:"longitude"`
	Timezone  string `json:"timezone"`
}

func (c *areaConfig) UnmarshalJSON(data []byte) error {
	dec := json.NewDecoder(strings.NewReader(string(data)))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return errAreas
	}
	fields := map[string]any{"id": &c.ID, "latitude": &c.Latitude, "longitude": &c.Longitude, "timezone": &c.Timezone}
	for dec.More() {
		key, err := dec.Token()
		name, ok := key.(string)
		if err != nil || !ok || fields[name] == nil || dec.Decode(fields[name]) != nil {
			return errAreas
		}
		delete(fields, name)
	}
	if len(fields) != 0 {
		return errAreas
	}
	return nil
}

type area struct {
	id, token           string
	latitude, longitude int
	zone                *time.Location
	signature           []byte
}

type Outdoors struct {
	confirmationKey string
	Clock           func() time.Time
	areas           []area
	client          *http.Client
}

func (o Outdoors) now() time.Time {
	if o.Clock != nil {
		return o.Clock()
	}
	return time.Now()
}

// LoadOutdoors accepts only operator-defined cells. Browser selections expire on restart.
func LoadOutdoors(raw string, transport http.RoundTripper) (Outdoors, error) {
	if raw == "" {
		return Outdoors{}, nil
	}
	var cfg []areaConfig
	dec := json.NewDecoder(strings.NewReader(raw))
	if dec.Decode(&cfg) != nil || cfg == nil || len(cfg) > 32 || dec.Decode(new(any)) != io.EOF {
		return Outdoors{}, errAreas
	}
	out := Outdoors{confirmationKey: rand.Text(), client: &http.Client{
		Transport: transport, Timeout: 3 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
	for _, c := range cfg {
		if !areaName.MatchString(c.ID) || out.lookup(c.ID) != nil ||
			c.Latitude == nil || *c.Latitude < -90 || *c.Latitude > 90 ||
			c.Longitude == nil || *c.Longitude < -180 || *c.Longitude > 180 ||
			c.Timezone == "" || c.Timezone == "Local" {
			return Outdoors{}, errAreas
		}
		loc, err := time.LoadLocation(c.Timezone)
		if err != nil {
			return Outdoors{}, errAreas
		}
		normalized, err := json.Marshal(c)
		if err != nil {
			return Outdoors{}, errAreas
		}
		sig := sha256.Sum256(normalized)
		out.areas = append(out.areas, area{id: c.ID, token: rand.Text(), latitude: *c.Latitude, longitude: *c.Longitude, zone: loc, signature: sig[:]})
	}
	return out, nil
}

func (o Outdoors) lookup(id string) *area {
	for i := range o.areas {
		if o.areas[i].id == id {
			return &o.areas[i]
		}
	}
	return nil
}

// Reconcile invalidates old subscriptions before starting the API or worker.
func (o Outdoors) Reconcile(ctx context.Context, pool *pgxpool.Pool) error {
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		// Freeze selections while detaching subscriptions from changed cells.
		if _, err := tx.Exec(ctx, "LOCK TABLE outdoor_catalog IN EXCLUSIVE MODE"); err != nil {
			return err
		}
		ids := make([]string, 0, len(o.areas))
		for _, a := range o.areas {
			ids = append(ids, a.id)
			if _, err := tx.Exec(ctx, `UPDATE outdoor_days SET retired=true
 WHERE area_code=$1 AND NOT retired AND EXISTS(SELECT FROM outdoor_catalog WHERE area_id=$1 AND signature<>$2)`, a.id, a.signature); err != nil {
				return err
			}
			_, err := tx.Exec(ctx, `UPDATE outdoor_settings SET area_id=NULL,revision=revision+1
 WHERE area_id=$1 AND EXISTS(SELECT FROM outdoor_catalog WHERE area_id=$1 AND signature<>$2)`, a.id, a.signature)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `INSERT INTO outdoor_catalog(area_id,signature) VALUES($1,$2)
 ON CONFLICT(area_id) DO UPDATE SET signature=EXCLUDED.signature`, a.id, a.signature); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE outdoor_days SET retired=true
 WHERE area_code IS NOT NULL AND NOT retired AND area_code<>ALL($1)`, ids); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE outdoor_settings SET area_id=NULL,revision=revision+1
 WHERE area_id IS NOT NULL AND area_id<>ALL($1)`, ids); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, "DELETE FROM outdoor_catalog WHERE area_id<>ALL($1)", ids)
		return err
	})
}
