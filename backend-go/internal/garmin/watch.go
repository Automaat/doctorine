package garmin

import (
	"encoding/json"
	"slices"
	"time"

	"github.com/Automaat/doctorine/backend-go/internal/measurements"
)

// An unsupported optional field must not invalidate other metrics in the response.
type watchField[T any] struct {
	value   *T
	invalid bool
}

func (f *watchField[T]) UnmarshalJSON(data []byte) error {
	var v *T
	f.invalid = json.Unmarshal(data, &v) != nil
	if f.invalid {
		v = nil
	}
	f.value = v
	return nil
}

type dailyMetrics struct {
	Moderate     watchField[int32]   `json:"moderateIntensityMinutes"`
	Vigorous     watchField[int32]   `json:"vigorousIntensityMinutes"`
	Distance     watchField[int32]   `json:"totalDistanceMeters"`
	Sedentary    watchField[int32]   `json:"sedentarySeconds"`
	ActiveEnergy watchField[float64] `json:"activeKilocalories"`
	High         watchField[int32]   `json:"bodyBatteryHighestValue"`
	Low          watchField[int32]   `json:"bodyBatteryLowestValue"`
}

func (r dailyMetrics) addActivity(b *batch, group string, at time.Time) {
	day := dayStart(at, 1).Sub(at)
	if v := r.Moderate.value; v != nil && *v >= 0 && float64(*v) <= day.Minutes() {
		b.add(group, "moderate_intensity", "daily_total", "min", float64(*v), at, nil)
	}
	if v := r.Vigorous.value; v != nil && *v >= 0 && float64(*v) <= day.Minutes() {
		b.add(group, "vigorous_intensity", "daily_total", "min", float64(*v), at, nil)
	}
	if v := r.Distance.value; v != nil && *v >= 0 {
		b.add(group, "distance", "daily_total", "m", float64(*v), at, nil)
	}
	if v := r.ActiveEnergy.value; v != nil && *v >= 0 {
		b.add(group, "active_energy", "daily_total", "kcal", *v, at, nil)
	}
}

func (r dailyMetrics) addWellness(b *batch, group string, at time.Time) {
	day := dayStart(at, 1).Sub(at)
	if v := r.Sedentary.value; v != nil && *v >= 0 && time.Duration(*v)*time.Second <= day {
		b.add(group, "sedentary_time", "daily_total", "min", float64(*v)/60, at, nil)
	}
	high, low := r.High.value, r.Low.value
	validHigh := high != nil && *high >= 5 && *high <= 100
	validLow := low != nil && *low >= 5 && *low <= 100
	if validHigh && validLow && *high < *low {
		return
	}
	if validHigh {
		b.add(group, "body_battery_high", "garmin_daily_max", "score", float64(*high), at, nil)
	}
	if validLow {
		b.add(group, "body_battery_low", "garmin_daily_min", "score", float64(*low), at, nil)
	}
}

var sleepMetricNames = []string{
	"sleep", "sleep_score", "sleep_awake", "sleep_awakenings",
	"sleep_heart_rate", "sleep_respiration", "sleep_stress",
}

// Missing fields survive a partial replay only while their window still matches.
func (b *batch) reconcileWindow(group string, start, end time.Time, metrics []string, current []measurements.Sample) {
	start, end = start.Truncate(time.Microsecond), end.Truncate(time.Microsecond)
	for _, metric := range metrics {
		previous, found := b.existing[group+"-"+metric]
		if !found || slices.ContainsFunc(current, func(s measurements.Sample) bool { return s.Metric == metric }) {
			continue
		}
		if previous.Timezone != b.cfg.zone.String() || !previous.ObservedAt.Equal(start) || !previous.EndedAt.Equal(end) {
			b.retract(group, metric)
		}
	}
}

type sleepScores struct {
	Overall struct {
		Value *int32 `json:"value"`
	} `json:"overall"`
}

type sleepMetrics struct {
	Scores      watchField[sleepScores] `json:"sleepScores"`
	Awake       watchField[int32]       `json:"awakeSleepSeconds"`
	Awakenings  watchField[int32]       `json:"awakeCount"`
	HeartRate   watchField[float64]     `json:"avgHeartRate"`
	Respiration watchField[float64]     `json:"averageRespirationValue"`
	Stress      watchField[float64]     `json:"avgSleepStress"`
}

func (r night) addSleep(b *batch, start, end time.Time) {
	group := recordID("sleep", r.ID)
	before := len(b.samples)
	remaining := end.Sub(start) + time.Second
	if r.Seconds != nil {
		b.add(group, "sleep", "total", "min", float64(*r.Seconds)/60, start, &end)
		remaining -= time.Duration(*r.Seconds) * time.Second
	}
	if scores := r.Scores.value; scores != nil {
		if v := scores.Overall.Value; v != nil && *v >= 0 && *v <= 100 {
			b.add(group, "sleep_score", "garmin_overall", "score", float64(*v), start, &end)
		}
	}
	if v := r.Awake.value; v != nil && *v >= 0 && time.Duration(*v)*time.Second <= remaining {
		b.add(group, "sleep_awake", "awake_duration", "min", float64(*v)/60, start, &end)
	}
	if v := r.Awakenings.value; v != nil && *v >= 0 {
		b.add(group, "sleep_awakenings", "awake_count", "count", float64(*v), start, &end)
	}
	if v := r.HeartRate.value; v != nil && *v > 0 {
		b.add(group, "sleep_heart_rate", "average", "bpm", *v, start, &end)
	}
	if v := r.Respiration.value; v != nil && *v > 0 {
		b.add(group, "sleep_respiration", "average", "brpm", *v, start, &end)
	}
	if v := r.Stress.value; v != nil && *v >= 0 && *v <= 100 {
		b.add(group, "sleep_stress", "garmin_average", "score", *v, start, &end)
	}
	// With no usable measurements, require explicit confirmation before hiding prior readings.
	if len(b.samples) > before || (r.Confirmed.value != nil && *r.Confirmed.value) {
		b.reconcileWindow(group, start, end, sleepMetricNames, b.samples[before:])
		if b.cfg.contextEnabled {
			b.addContext(group, "sleep", "", start, end, r.StartLocal, r.EndLocal)
		}
	}
}
