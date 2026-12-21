package garmin

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"strconv"
	"time"
)

type identity struct {
	Guest   bool   `json:"guest"`
	IsGuest bool   `json:"isGuest"`
	Profile *int64 `json:"userProfilePk"`
	User    *int64 `json:"userProfileId"`
}

func (id identity) matches(profile int64, requireID bool) bool {
	return !id.Guest && !id.IsGuest && (!requireID || id.Profile != nil || id.User != nil) &&
		(id.Profile == nil || *id.Profile == profile) && (id.User == nil || *id.User == profile)
}

// Account-level responses can reveal a misconfigured profile before we
// accept any account-scoped weight records without their own profile ID.
func (id identity) conflicts(profile int64) bool {
	return !id.Guest && !id.IsGuest && !id.matches(profile, false)
}

type dailySummary struct {
	identity
	Date     string `json:"calendarDate"`
	Wellness *bool  `json:"includesWellnessData"`
	Steps    *int32 `json:"totalSteps"`
	Resting  *int32 `json:"restingHeartRate"`
	Stress   *int32 `json:"averageStressLevel"`
	Battery  *int32 `json:"bodyBatteryAtWakeTime"`
}

func (c *client) daily(ctx context.Context, b *batch) error {
	for at := b.from; !at.After(b.to); at = at.AddDate(0, 0, 1) {
		date := at.Format(time.DateOnly)
		var r dailySummary
		if err := c.get(ctx, "/usersummary-service/usersummary/daily?calendarDate="+date, &r); err != nil {
			if errors.Is(err, errUnsupported) {
				continue
			}
			return err
		}
		if r.conflicts(c.cfg.profile) {
			return errProfile
		}
		if r.Date == "" {
			continue
		}
		if !r.matches(c.cfg.profile, true) || r.Date != date || (r.Wellness != nil && !*r.Wellness) {
			b.skipped++
			continue
		}
		group := opaque("daily", date)
		if r.Steps != nil && *r.Steps >= 0 {
			b.add(group, "steps", "daily_total", "count", float64(*r.Steps), at, nil)
		}
		if r.Resting != nil && *r.Resting > 0 {
			b.add(group, "resting_heart_rate", "daily_resting", "bpm", float64(*r.Resting), at, nil)
		}
		if r.Stress != nil && *r.Stress >= 0 && *r.Stress <= 100 {
			b.add(group, "stress", "garmin_daily_average", "score", float64(*r.Stress), at, nil)
		}
		if r.Battery != nil && *r.Battery >= 5 && *r.Battery <= 100 {
			b.add(group, "body_battery", "garmin_at_wake", "score", float64(*r.Battery), at, nil)
		}
	}
	return nil
}

type night struct {
	identity
	ID      int64           `json:"id"`
	Start   json.RawMessage `json:"sleepStartTimestampGMT"`
	End     json.RawMessage `json:"sleepEndTimestampGMT"`
	Seconds int32           `json:"sleepTimeSeconds"`
}

// The schema specifies date-time, while the field description specifies UTC milliseconds.
func sleepTime(raw json.RawMessage) time.Time {
	var s string
	if json.Unmarshal(raw, &s) != nil {
		s = string(raw)
	}
	if ms, err := strconv.ParseInt(s, 10, 64); err == nil && ms > 0 {
		return time.UnixMilli(ms).UTC()
	}
	t, _ := time.Parse(time.RFC3339Nano, s)
	return t
}

func (c *client) sleep(ctx context.Context, b *batch) error {
	var rows []night
	if err := c.get(ctx, "/sleep-service/sleep/dailySleepSummariesByDate?"+b.dates(), &rows); err != nil {
		return err
	}
	unique := uniqueIDs(rows, func(r night) int64 { return r.ID })
	for _, r := range rows {
		start, end := sleepTime(r.Start), sleepTime(r.End)
		if !r.matches(c.cfg.profile, true) || !unique[r.ID] || start.IsZero() || !b.contains(end) ||
			!end.After(start) || end.Sub(start) > 24*time.Hour || r.Seconds <= 0 || time.Duration(r.Seconds)*time.Second > end.Sub(start)+time.Second {
			b.skipped++
			continue
		}
		b.add(recordID("sleep", r.ID), "sleep", "total", "min", float64(r.Seconds)/60, start, &end)
	}
	return nil
}

type hrvSummary struct {
	Date    string `json:"calendarDate"`
	Average int32  `json:"lastNightAvg"`
	Status  string `json:"status"`
}

func (c *client) hrv(ctx context.Context, b *batch) error {
	var response struct {
		identity
		Summaries []hrvSummary `json:"hrvSummaries"`
	}
	path := "/hrv-service/hrv/daily/" + b.from.Format(time.DateOnly) + "/" + b.to.Format(time.DateOnly)
	if err := c.get(ctx, path, &response); err != nil {
		return err
	}
	if response.conflicts(c.cfg.profile) {
		return errProfile
	}
	counts := map[string]int{}
	for _, r := range response.Summaries {
		counts[r.Date]++
	}
	for _, r := range response.Summaries {
		day, err := time.ParseInLocation(time.DateOnly, r.Date, c.cfg.zone)
		if err != nil || !b.contains(day) || !response.matches(c.cfg.profile, true) || counts[r.Date] != 1 ||
			r.Average <= 0 || r.Status == "INVALID" {
			b.skipped++
			continue
		}
		b.add(opaque("hrv", r.Date), "hrv", "garmin_overnight_average", "ms", float64(r.Average), day, nil)
	}
	return nil
}

type weighIn struct {
	identity
	Date      string  `json:"calendarDate"`
	Timestamp float64 `json:"timestampGMT"`
	Weight    float64 `json:"weight"`
	Fat       float64 `json:"bodyFat"`
	Water     float64 `json:"bodyWater"`
	BMI       float64 `json:"bmi"`
}

func (r weighIn) millis() int64 {
	// Accept decimal and exponent forms of whole milliseconds without
	// rounding fractional timestamps into another weigh-in.
	if r.Timestamp <= 0 || r.Timestamp >= 1<<53 || math.Trunc(r.Timestamp) != r.Timestamp {
		return 0
	}
	return int64(r.Timestamp)
}

func (c *client) weights(ctx context.Context, b *batch) error {
	var rows []weighIn
	path := "/weight-service/weight/all/" + b.from.Format(time.DateOnly) + "/" + b.to.Format(time.DateOnly)
	if err := c.get(ctx, path, &rows); err != nil {
		return err
	}
	groups := b.weightGroups(rows)
	for _, r := range rows {
		key := r.millis()
		at := time.UnixMilli(key).UTC()
		id := groups[key]
		if !r.matches(c.cfg.profile, false) || id == "" || !b.contains(at) || at.In(c.cfg.zone).Format(time.DateOnly) != r.Date ||
			r.Weight <= 0 || r.Weight >= 1000 {
			b.skipped++
			continue
		}
		b.add(id, "weight", "body_mass", "kg", r.Weight, at, nil)
		if r.Fat > 0 && r.Fat <= 100 {
			b.add(id, "body_fat", "mass_fraction", "percent", r.Fat, at, nil)
		}
		if r.Water > 0 && r.Water <= 100 {
			b.add(id, "body_water", "mass_fraction", "percent", r.Water, at, nil)
		}
		if r.BMI > 0 {
			b.add(id, "bmi", "body_mass_index", "kg/m2", r.BMI, at, nil)
		}
	}
	return nil
}
