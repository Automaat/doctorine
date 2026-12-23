package homeassistant

import (
	"context"
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Automaat/doctorine/backend-go/internal/measurements"
)

const (
	sourceID        = "home-assistant"
	profile         = "local"
	maxGap          = 15 * time.Minute
	maxHistoryBytes = 32 << 20
)

type state struct {
	Entity     string    `json:"entity_id"`
	State      string    `json:"state"`
	Updated    time.Time `json:"last_updated"`
	Changed    time.Time `json:"last_changed"`
	Attributes struct {
		Unit  string `json:"unit_of_measurement"`
		Class string `json:"device_class"`
	} `json:"attributes"`
}

func (c *Config) history(ctx context.Context, now time.Time) ([]measurements.Sample, string) {
	selected, status := c.states(ctx, now, c.rooms)
	if status != "ok" {
		return nil, status
	}
	return c.samples(selected, now.UTC().Truncate(time.Second))
}

func (c *Config) states(ctx context.Context, now time.Time, entities map[string]string) (map[string][]state, string) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	now = now.UTC().Truncate(time.Second)
	from := now.In(c.zone).AddDate(0, 0, -8).UTC()
	selected := make(map[string][]state, len(entities))
	for _, entity := range entities {
		selected[entity] = nil
	}
	for day := range 8 {
		start := from.AddDate(0, 0, day)
		end := start.AddDate(0, 0, 1)
		if day == 7 {
			end = now
		}
		// Recorder may exclude both endpoints. Overlap the requests, then
		// assign each observation to a single range before joining intervals.
		chunk, status := c.historyRange(ctx, start.Add(-time.Second), end, entities)
		if status != "ok" {
			return nil, status
		}
		for _, series := range chunk {
			for _, s := range series {
				if _, ok := selected[s.Entity]; !ok {
					continue
				}
				if s.Updated.IsZero() {
					s.Updated = s.Changed
				}
				if s.Updated.IsZero() {
					return nil, "failed"
				}
				if s.Updated.Before(start) || !s.Updated.Before(end) {
					continue
				}
				s.Updated = s.Updated.UTC().Truncate(time.Microsecond)
				selected[s.Entity] = append(selected[s.Entity], s)
			}
		}
	}
	return selected, "ok"
}

func (c *Config) historyRange(ctx context.Context, from, now time.Time, entities map[string]string) ([][]state, string) {
	query := url.Values{
		"filter_entity_id":         {strings.Join(slices.Sorted(maps.Values(entities)), ",")},
		"end_time":                 {now.Format(time.RFC3339)},
		"significant_changes_only": {"0"},
		"skip_initial_state":       {"1"},
	}
	path := c.base + "/api/history/period/" + from.Format(time.RFC3339) + "?" + query.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, path, http.NoBody)
	if err != nil {
		return nil, "failed"
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	resp, err := localClient.Do(req)
	if err != nil {
		return nil, "failed"
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return nil, "denied"
	}
	if resp.StatusCode != http.StatusOK {
		return nil, "failed"
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxHistoryBytes+1))
	var history [][]state
	if err != nil || len(body) > maxHistoryBytes || json.Unmarshal(body, &history) != nil || history == nil {
		return nil, "failed"
	}
	return history, "ok"
}

func (c *Config) samples(selected map[string][]state, now time.Time) ([]measurements.Sample, string) {
	var samples []measurements.Sample
	status := "ok"
	for room, entity := range c.rooms {
		points, ok := selected[entity]
		if !ok || len(points) == 0 {
			status = "missing"
			continue
		}
		slices.SortStableFunc(points, func(a, b state) int { return a.Updated.Compare(b.Updated) })
		points = slices.CompactFunc(points, func(a, b state) bool {
			return a.Updated.Equal(b.Updated) && a.State == b.State && a.Attributes == b.Attributes
		})
		readings := convert(room, c.zone.String(), points)
		samples = append(samples, readings...)
		last := points[len(points)-1]
		if _, valid := last.ppm(); !valid || now.Sub(last.Updated) > maxGap {
			status = "missing"
		}
	}
	return samples, status
}

func (s state) ppm() (float64, bool) {
	v, err := strconv.ParseFloat(s.State, 64)
	return v, err == nil && v > 0 && v <= 1_000_000 && s.Attributes.Unit == "ppm" &&
		(s.Attributes.Class == "" || s.Attributes.Class == "carbon_dioxide")
}

func convert(room, tz string, points []state) []measurements.Sample {
	var out []measurements.Sample
	for i, p := range points {
		v, ok := p.ppm()
		if !ok {
			continue
		}
		// Recorder history has no stable row ID. Fingerprint the provider event, including its sensor.
		sample := measurements.Sample{
			SampleID: digest("co2", p.Entity, p.Updated.Format(time.RFC3339Nano), p.State),
			Revision: 1, Metric: "co2", Definition: "concentration", Unit: "ppm", Value: v, ObservedAt: &p.Updated,
			Timezone: tz, RoomID: room, Quality: "measured",
		}
		// An isolated point carries no duration. A later sync can confirm its right boundary.
		if i+1 < len(points) {
			next := points[i+1]
			gap := next.Updated.Sub(p.Updated)
			if _, valid := next.ppm(); valid && gap > 0 && gap <= maxGap {
				sample.EndedAt = &next.Updated
			}
		}
		out = append(out, sample)
	}
	return out
}

// A late state can shorten or break a previously observed interval.
func changes(samples []measurements.Sample, existing []measurements.Reading) []measurements.Sample {
	previous := make(map[string]measurements.Sample)
	for _, r := range existing {
		if r.SourceID == sourceID && r.Profile == profile && r.Metric == "co2" {
			previous[r.SampleID] = r.Sample
		}
	}
	out := samples[:0]
	for _, s := range samples {
		if old, ok := previous[s.SampleID]; ok {
			if (old.EndedAt == nil && s.EndedAt == nil) ||
				(old.EndedAt != nil && s.EndedAt != nil && old.EndedAt.Equal(*s.EndedAt)) {
				continue
			}
			s.Revision = old.Revision + 1
		}
		out = append(out, s)
	}
	return out
}
