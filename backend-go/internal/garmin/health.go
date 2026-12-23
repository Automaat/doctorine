package garmin

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"math/big"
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
	dailyMetrics
	extendedDaily
	Date     string           `json:"calendarDate"`
	Wellness *bool            `json:"includesWellnessData"`
	Activity watchField[bool] `json:"includesActivityData"`
	Steps    *int32           `json:"totalSteps"`
	Resting  *int32           `json:"restingHeartRate"`
	Stress   *int32           `json:"averageStressLevel"`
	Battery  *int32           `json:"bodyBatteryAtWakeTime"`
}

func (c *client) daily(ctx context.Context, b *batch) error {
	for at := b.from; !at.After(b.to); at = dayStart(at, 1) {
		date := at.Format(time.DateOnly)
		var r dailySummary
		if err := c.get(ctx, "/usersummary-service/usersummary/daily?calendarDate="+date, &r); err != nil {
			if errors.Is(err, errNotFound) {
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
		wellness := r.Wellness == nil || *r.Wellness
		if !r.matches(c.cfg.profile, true) || r.Date != date || (!wellness && (r.Activity.value == nil || !*r.Activity.value)) {
			b.skipped++
			continue
		}
		group := opaque("daily", date)
		r.addActivity(b, group, at)
		if !wellness {
			continue
		}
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
		r.addWellness(b, group, at)
		if b.cfg.extendedEnabled {
			r.queue(b, group, at)
		}
	}
	return nil
}

type night struct {
	identity
	sleepMetrics
	ID           int64              `json:"id"`
	Start        json.RawMessage    `json:"sleepStartTimestampGMT"`
	End          json.RawMessage    `json:"sleepEndTimestampGMT"`
	StartLocal   json.RawMessage    `json:"sleepStartTimestampLocal"`
	EndLocal     json.RawMessage    `json:"sleepEndTimestampLocal"`
	Seconds      *int32             `json:"sleepTimeSeconds"`
	Confirmed    watchField[bool]   `json:"sleepWindowConfirmed"`
	Confirmation watchField[string] `json:"sleepWindowConfirmationType"`
}

func (r night) confirmedWindow() bool {
	if r.Confirmed.invalid || r.Confirmation.invalid || (r.Confirmed.value != nil && !*r.Confirmed.value) {
		return false
	}
	kind := r.Confirmation.value
	return kind == nil || (*kind != "unconfirmed" && *kind != "off_wrist")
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
			!end.Truncate(time.Microsecond).After(start) || end.Sub(start) > 24*time.Hour ||
			!r.confirmedWindow() ||
			(r.Seconds != nil && (*r.Seconds <= 0 || time.Duration(*r.Seconds)*time.Second > end.Sub(start)+time.Second)) {
			b.skipped++
			continue
		}
		before := len(b.samples)
		r.addSleep(b, start, end)
		if len(b.samples) == before {
			b.skipped++
		}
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
		day, err := parseDay(r.Date, c.cfg.zone)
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
	Profile      json.RawMessage `json:"userProfilePk"`
	User         json.RawMessage `json:"userProfileId"`
	Guest        json.RawMessage `json:"guest"`
	IsGuest      json.RawMessage `json:"isGuest"`
	Assigned     json.RawMessage `json:"assigned"`
	IsAssigned   json.RawMessage `json:"isAssigned"`
	Unassigned   json.RawMessage `json:"unassigned"`
	IsUnassigned json.RawMessage `json:"isUnassigned"`
	Date         string          `json:"calendarDate"`
	Timestamp    float64         `json:"timestampGMT"`
	Weight       json.RawMessage `json:"weight"`
	Unit         json.RawMessage `json:"unit"`
	WeightUnit   json.RawMessage `json:"weightUnit"`
	Fat          json.RawMessage `json:"bodyFat"`
	Water        json.RawMessage `json:"bodyWater"`
	BMI          json.RawMessage `json:"bmi"`
	Muscle       json.RawMessage `json:"muscleMass"`
	MuscleUnit   json.RawMessage `json:"muscleMassUnit"`
	Bone         json.RawMessage `json:"boneMass"`
	BoneUnit     json.RawMessage `json:"boneMassUnit"`
}

func (r weighIn) assignedTo(profile int64) bool {
	// Account-scoped rows omit profile IDs. An explicit null is ambiguous.
	id := strconv.FormatInt(profile, 10)
	for _, flag := range []json.RawMessage{r.Guest, r.IsGuest, r.Unassigned, r.IsUnassigned} {
		if flag != nil && string(flag) != "false" {
			return false
		}
	}
	return (r.Assigned == nil || string(r.Assigned) == "true") && (r.IsAssigned == nil || string(r.IsAssigned) == "true") &&
		(r.Profile == nil || string(r.Profile) == id) && (r.User == nil || string(r.User) == id)
}

const maxKg = 250

func (r weighIn) kilograms() (float64, bool) {
	const minKg, gramsPerKg = 10, 1000
	// Bound decimal parsing, including exponents, before exact conversion.
	if len(r.Weight) > 64 {
		return 0, false
	}
	raw := string(r.Weight)
	value, err := strconv.ParseFloat(raw, 64)
	if err != nil || value < minKg || value > maxKg*gramsPerKg {
		return 0, false
	}
	// Round only once so fractional grams and equivalent legacy kg compare
	// identically when replaying a sample.
	mass, ok := new(big.Rat).SetString(raw)
	if !ok {
		return 0, false
	}
	unit := "kg"
	if value >= minKg*gramsPerKg {
		unit = "g"
		mass.Quo(mass, big.NewRat(gramsPerKg, 1))
	}
	for _, hint := range []json.RawMessage{r.Unit, r.WeightUnit} {
		var declared string
		if hint != nil && string(hint) != "null" && (json.Unmarshal(hint, &declared) != nil || declared != unit) {
			return 0, false
		}
	}
	if mass.Cmp(big.NewRat(minKg, 1)) < 0 || mass.Cmp(big.NewRat(maxKg, 1)) > 0 {
		return 0, false
	}
	kg, _ := mass.Float64()
	return kg, true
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
		kg, ok := r.kilograms()
		if !ok || !r.assignedTo(c.cfg.profile) || id == "" || !b.contains(at) || at.In(c.cfg.zone).Format(time.DateOnly) != r.Date {
			b.skipped++
			continue
		}
		b.add(id, "weight", "body_mass", "kg", kg, at, nil)
		r.addComposition(b, id, kg, at)
	}
	return nil
}

func componentGrams(raw, unit json.RawMessage, weight float64) (int64, bool) {
	grams, err := strconv.ParseInt(string(raw), 10, 32)
	if err != nil || grams <= 0 {
		return 0, false
	}
	if unit == nil || string(unit) == "null" {
		// A small integer without a unit could be a legacy kg value.
		if grams <= maxKg {
			return 0, false
		}
	} else if string(unit) != `"g"` {
		return 0, false
	}
	return grams, float64(grams)/1000 < weight
}

func percentage(raw json.RawMessage) (float64, bool) {
	value, err := strconv.ParseFloat(string(raw), 64)
	return value, err == nil && value >= 0 && value <= 100
}

func (b *batch) retract(id, metric string) {
	if previous, found := b.existing[id+"-"+metric]; found {
		previous.Quality = "retracted"
		b.samples = append(b.samples, previous)
	}
}

func retainedGrams(previous, weight float64) int64 {
	if previous >= weight {
		return 0
	}
	return int64(math.Round(previous * 1000))
}

func (r weighIn) addComposition(b *batch, id string, kg float64, at time.Time) {
	if fat, ok := percentage(r.Fat); ok {
		b.add(id, "body_fat", "mass_fraction", "percent", fat, at, nil)
		fatKg := kg * (fat / 100)
		b.addWithQuality(id, "fat_mass", "from_weight_and_body_fat", "kg", fatKg, at, nil, "derived")
		b.addWithQuality(id, "fat_free_mass", "from_weight_and_body_fat", "kg", kg-fatKg, at, nil, "derived")
	} else if old, ok := b.existing[id+"-weight"]; ok && old.Value != kg {
		// A correction invalidates calculations based on the superseded weight.
		b.retract(id, "fat_mass")
		b.retract(id, "fat_free_mass")
	}
	if water, ok := percentage(r.Water); ok {
		b.add(id, "body_water", "mass_fraction", "percent", water, at, nil)
	}
	if bmi, err := strconv.ParseFloat(string(r.BMI), 64); err == nil && bmi > 0 {
		b.add(id, "bmi", "body_mass_index", "kg/m2", bmi, at, nil)
	}
	muscle, hasMuscle := componentGrams(r.Muscle, r.MuscleUnit, kg)
	bone, hasBone := componentGrams(r.Bone, r.BoneUnit, kg)
	if hasMuscle && hasBone && float64(muscle+bone)/1000 >= kg {
		hasMuscle, hasBone = false, false
	}
	// A partial correction can also make a previously reported mass impossible.
	oldMuscle := b.existing[id+"-skeletal_muscle_mass"].Value
	oldBone := b.existing[id+"-bone_mass"].Value
	if !hasMuscle {
		muscle = retainedGrams(oldMuscle, kg)
	}
	if !hasBone {
		bone = retainedGrams(oldBone, kg)
	}
	conflict := float64(muscle+bone)/1000 >= kg
	if hasMuscle {
		b.add(id, "skeletal_muscle_mass", "garmin_index", "kg", float64(muscle)/1000, at, nil)
	} else if oldMuscle >= kg || conflict {
		b.retract(id, "skeletal_muscle_mass")
	}
	if hasBone {
		b.add(id, "bone_mass", "garmin_index", "kg", float64(bone)/1000, at, nil)
	} else if oldBone >= kg || conflict {
		b.retract(id, "bone_mass")
	}
}
