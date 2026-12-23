package garmin

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Automaat/doctorine/backend-go/internal/journal"
)

var (
	extendedDailyMetrics    = []string{"stress_max", "stress_time", "stress_rest", "body_battery_charged", "body_battery_drained"}
	extendedActivityMetrics = []string{"training_moving", "training_elapsed", "training_aerobic_effect", "training_anaerobic_effect"}
)

func (b *batch) hasExtendedScope() bool {
	return b.cfg.extendedEnabled && (b.states["steps"] != "" || b.states["session"] != "")
}

// Defer normalization until the post-fetch grant check, including coverage and corrections.
func (b *batch) applyExtended(ctx context.Context, tx pgx.Tx) error {
	if !b.hasExtendedScope() {
		return nil
	}
	err := journal.RequireConsent(ctx, tx, b.cfg.owner, "garmin-personal", "extended")
	if errors.Is(err, journal.ErrDenied) {
		b.extended = nil
		return nil
	}
	if err != nil {
		return err
	}
	b.addExtended()
	return nil
}

func (b *batch) addExtended() {
	b.extendedCoverage(b.states["steps"], extendedDailyMetrics)
	b.extendedCoverage(b.states["session"], extendedActivityMetrics)
	for _, add := range b.extended {
		add()
	}
	b.extended = nil
}

// Only scheduled sync owns the current health report. Preview and history leave it intact.
func (b *batch) syncExtended(ctx context.Context, tx pgx.Tx) error {
	if err := b.applyExtended(ctx, tx); err != nil {
		return err
	}
	var inactive []string
	for _, metrics := range [][]string{extendedDailyMetrics, extendedActivityMetrics} {
		for _, metric := range metrics {
			if _, reported := b.states[metric]; !reported {
				inactive = append(inactive, metric)
			}
		}
	}
	if len(inactive) == 0 {
		return nil
	}
	_, err := tx.Exec(ctx, `DELETE FROM measurement_health
		WHERE owner_id=$1 AND source_id=$2 AND profile=$3 AND metric=ANY($4::text[])`,
		b.cfg.owner, b.cfg.source.SourceID, b.cfg.source.Profile, inactive)
	return err
}

func (b *batch) extendedCoverage(state string, metrics []string) {
	if state == "" {
		return
	}
	if state == "ok" {
		state = "missing"
	}
	for _, metric := range metrics {
		b.states[metric] = state
	}
}

type extendedDaily struct {
	MaxStress  watchField[int32] `json:"maxStressLevel"`
	StressTime watchField[int32] `json:"stressDuration"`
	StressRest watchField[int32] `json:"restStressDuration"`
	Charged    watchField[int32] `json:"bodyBatteryChargedValue"`
	Drained    watchField[int32] `json:"bodyBatteryDrainedValue"`
}

func (d extendedDaily) queue(b *batch, group string, at time.Time) {
	b.extended = append(b.extended, func() {
		if v := d.MaxStress.value; v != nil && *v >= 0 && *v <= 100 {
			b.add(group, "stress_max", "garmin_daily_max", "score", float64(*v), at, nil)
		}
		day := dayStart(at, 1).Sub(at).Seconds()
		for _, field := range []struct {
			metric  string
			seconds *int32
		}{
			{"stress_time", d.StressTime.value}, {"stress_rest", d.StressRest.value},
		} {
			if v := field.seconds; v != nil && *v >= 0 && float64(*v) <= day {
				b.add(group, field.metric, "daily_total", "min", float64(*v)/60, at, nil)
			}
		}
		if v := d.Charged.value; v != nil && *v >= 0 {
			b.add(group, "body_battery_charged", "daily_total", "points", float64(*v), at, nil)
		}
		if v := d.Drained.value; v != nil && *v >= 0 {
			b.add(group, "body_battery_drained", "daily_total", "points", float64(*v), at, nil)
		}
	})
}

type extendedActivity struct {
	Moving    watchField[float64] `json:"movingDuration"`
	Elapsed   watchField[float64] `json:"elapsedDuration"`
	Aerobic   watchField[float64] `json:"aerobicTrainingEffect"`
	Anaerobic watchField[float64] `json:"anaerobicTrainingEffect"`
}

func (a extendedActivity) queue(b *batch, group string, start, end time.Time, seconds float64) {
	b.extended = append(b.extended, func() {
		before := len(b.samples)
		// Garmin can correct duration without changing either window endpoint.
		if v := a.Moving.value; v != nil && *v >= 0 && *v <= seconds {
			b.add(group, "training_moving", "moving_duration", "min", *v/60, start, &end)
		} else if old, ok := b.existing[group+"-training_moving"]; ok && old.Value > seconds/60 {
			b.retract(group, "training_moving")
		}
		if v := a.Elapsed.value; v != nil && *v >= seconds && *v <= 31*86400 {
			b.add(group, "training_elapsed", "elapsed_duration", "min", *v/60, start, &end)
		} else if old, ok := b.existing[group+"-training_elapsed"]; ok && old.Value < seconds/60 {
			b.retract(group, "training_elapsed")
		}
		if v := a.Aerobic.value; v != nil && *v >= 0 && *v <= 5 {
			b.add(group, "training_aerobic_effect", "garmin_training_effect", "score", *v, start, &end)
		}
		if v := a.Anaerobic.value; v != nil && *v >= 0 && *v <= 5 {
			b.add(group, "training_anaerobic_effect", "garmin_training_effect", "score", *v, start, &end)
		}
		b.reconcileWindow(group, start, end, extendedActivityMetrics, b.samples[before:])
	})
}
