package garmin

import (
	"encoding/json"
	"strconv"
	"time"

	"github.com/Automaat/doctorine/backend-go/internal/measurements"
)

type activityType struct {
	Key string `json:"typeKey"`
}

func (a activity) category() string {
	if a.Type.value == nil {
		return ""
	}
	switch key := a.Type.value.Key; key {
	case "running", "walking", "cycling", "swimming", "hiking", "strength_training",
		"yoga", "cardio", "rowing", "elliptical", "skiing", "multisport":
		return key
	case "trail_running", "treadmill_running", "track_running", "indoor_running":
		return "running"
	case "road_biking", "mountain_biking", "indoor_cycling", "virtual_ride":
		return "cycling"
	case "lap_swimming", "open_water_swimming":
		return "swimming"
	case "multi_sport":
		return "multisport"
	default:
		return ""
	}
}

func (a activity) addContext(b *batch, group string, start, end time.Time) {
	b.addContext(group, "activity", a.category(), start, end, a.StartLocal, a.EndLocal)
	c := &b.contexts[len(b.contexts)-1]
	if a.Begin > 0 && a.Start != "" {
		gmt, err := time.Parse(time.DateTime, a.Start)
		if err != nil || !gmt.Equal(start) {
			c.StartOffset, c.StartProvenance = nil, "unknown"
		}
	}
	// Duration is not an absolute end timestamp and can exclude pauses.
	if a.End == "" && c.EndProvenance == "device" {
		c.EndOffset, c.EndProvenance = nil, "unknown"
	}
}

func (b *batch) addContext(group, kind, category string, start, end time.Time, localStart, localEnd json.RawMessage) {
	day := start
	if kind == "sleep" {
		day = end
	}
	c := measurements.GarminContext{
		SourceID: b.cfg.source.SourceID, Profile: b.cfg.source.Profile, GroupID: group,
		Day: day.In(b.cfg.zone).Format(time.DateOnly), Kind: kind,
		StartedAt: start.UTC().Truncate(time.Microsecond), EndedAt: end.UTC().Truncate(time.Microsecond),
	}
	if category != "" {
		c.Category = &category
	}
	c.StartOffset, c.StartProvenance = clockOffset(start, localStart, b.cfg.zone)
	c.EndOffset, c.EndProvenance = clockOffset(end, localEnd, b.cfg.zone)
	b.contexts = append(b.contexts, c)
}

// Compare wall time as a UTC tuple, never by resolving it in the profile zone.
// This keeps both occurrences of a repeated hour distinct.
func clockOffset(at time.Time, raw json.RawMessage, zone *time.Location) (*int, string) {
	_, seconds := at.In(zone).Zone()
	delta, provenance := time.Duration(seconds)*time.Second, "profile"
	if len(raw) != 0 && string(raw) != "null" {
		wall, ok := wallClock(raw, at)
		if !ok {
			return nil, "unknown"
		}
		delta, provenance = wall.Sub(at), "device"
	}
	if delta%time.Minute != 0 || delta < -12*time.Hour || delta > 14*time.Hour {
		return nil, "unknown"
	}
	minutes := int(delta / time.Minute)
	return &minutes, provenance
}

func wallClock(raw json.RawMessage, at time.Time) (time.Time, bool) {
	var value string
	if json.Unmarshal(raw, &value) != nil {
		value = string(raw)
	}
	if ms, err := strconv.ParseInt(value, 10, 64); err == nil && ms > 0 {
		return time.UnixMilli(ms).UTC(), true
	}
	for _, layout := range []string{time.DateTime, "2006-01-02T15:04:05"} {
		if t, err := time.Parse(layout, value); err == nil {
			return t, true
		}
	}
	t, err := time.Parse(time.RFC3339Nano, value)
	if err != nil || !t.Equal(at) {
		return time.Time{}, false
	}
	_, seconds := t.Zone()
	return at.Add(time.Duration(seconds) * time.Second), true
}
