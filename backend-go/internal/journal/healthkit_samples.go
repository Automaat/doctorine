package journal

import (
	"context"
	"math"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Automaat/doctorine/backend-go/internal/measurements"
)

var healthMetrics = map[string]struct{ definition, unit string }{
	"steps":              {"daily_total", "count"},
	"sleep":              {"total", "min"},
	"resting_heart_rate": {"daily_resting", "bpm"},
	"weight":             {"body_mass", "kg"},
	"blood_pressure":     {"systolic", "mmHg"},
}

var healthID = regexp.MustCompile("^[0-9a-f]{64}$")

type healthChange struct {
	ID        string     `json:"id"`
	At        *time.Time `json:"at,omitempty"`
	End       *time.Time `json:"end,omitempty"`
	Value     *float64   `json:"value,omitempty"`
	Unit      string     `json:"unit,omitempty"`
	Diastolic *float64   `json:"diastolic,omitempty"`
	Pulse     *float64   `json:"pulse,omitempty"`
	Deleted   bool       `json:"deleted,omitempty"`
	Coverage  string     `json:"coverage,omitempty"`
	FirstDay  string     `json:"first_day,omitempty"`
}

func (c healthChange) validCoverage(daily bool, now time.Time) bool {
	if !daily || c.Deleted {
		return c.Coverage == "" && c.FirstDay == ""
	}
	switch c.Coverage {
	case "", "unknown", "partial":
		return c.FirstDay == ""
	case "complete":
		first, err := time.Parse(time.DateOnly, c.FirstDay)
		return err == nil && first.Year() >= 1900 && c.FirstDay < c.ID && c.ID < now.UTC().Format(time.DateOnly)
	default:
		return false
	}
}

func (c healthChange) valid(metric string, now time.Time) bool {
	daily := metric != "weight" && metric != "blood_pressure"
	if !c.validCoverage(daily, now) {
		return false
	}
	if daily {
		day, err := time.Parse(time.DateOnly, c.ID)
		if err != nil || day.Year() < 1900 || day.After(now) {
			return false
		}
	} else if !healthID.MatchString(c.ID) {
		return false
	}
	if c.Deleted {
		return c.At == nil && c.End == nil && c.Value == nil && c.Diastolic == nil && c.Pulse == nil && c.Unit == ""
	}
	if c.At == nil || c.At.Year() < 1900 || c.At.After(now) || c.Value == nil || c.Unit != healthMetrics[metric].unit {
		return false
	}
	if metric != "blood_pressure" && (c.Diastolic != nil || c.Pulse != nil) {
		return false
	}
	at := c.At
	if metric == "sleep" {
		if c.End == nil || c.End.After(now) || c.End.UnixMicro() <= at.UnixMicro() || c.End.Sub(*at) > 48*time.Hour {
			return false
		}
		at = c.End
	} else if c.End != nil {
		return false
	}
	if daily && c.ID != at.UTC().Format(time.DateOnly) {
		return false
	}
	v := *c.Value
	switch metric {
	case "sleep":
		return v > 0 && v <= c.End.Sub(*c.At).Minutes()+1.0/60
	case "steps":
		return at.Equal(at.UTC().Truncate(24*time.Hour)) && v >= 0 && v <= 1_000_000 && math.Trunc(v) == v
	case "weight", "resting_heart_rate":
		return v > 0 && v < 1000
	case "blood_pressure":
		return v > 0 && v < 1000 && c.Diastolic != nil && *c.Diastolic > 0 && *c.Diastolic < v &&
			(c.Pulse == nil || (*c.Pulse > 0 && *c.Pulse < 1000))
	}
	return false
}

func (c healthChange) samples(metric string) []measurements.Sample {
	spec := healthMetrics[metric]
	base := measurements.Sample{
		SampleID: metric + ":" + c.ID, Metric: metric, Definition: spec.definition,
		Unit: spec.unit, Quality: "measured", Timezone: "UTC", ObservedAt: c.At, EndedAt: c.End,
	}
	if c.Value != nil {
		base.Value = *c.Value
	}
	// Comparisons exclude partial readings. Missing evidence is never a full day.
	if metric != "weight" && metric != "blood_pressure" && c.Coverage != "complete" {
		base.Quality = "partial"
	}
	if metric == "steps" && c.Coverage == "complete" && c.At != nil {
		end := c.At.UTC().AddDate(0, 0, 1)
		base.EndedAt = &end
	}
	if metric != "blood_pressure" {
		return []measurements.Sample{base}
	}
	base.GroupID = base.SampleID
	base.SampleID = base.GroupID + ":systolic"
	low := base
	low.Definition = "diastolic"
	low.SampleID = base.GroupID + ":diastolic"
	if c.Diastolic != nil {
		low.Value = *c.Diastolic
	}
	pulse := base
	pulse.Value = 0
	pulse.Definition = "pulse"
	pulse.Unit = "bpm"
	pulse.SampleID = base.GroupID + ":pulse"
	if c.Pulse != nil {
		pulse.Value = *c.Pulse
	}
	return []measurements.Sample{base, low, pulse}
}

func (b healthRequest) importChanges(ctx context.Context, tx pgx.Tx) error {
	var candidates []measurements.Sample
	var ids []string
	for _, change := range b.Changes {
		for _, sample := range change.samples(b.Metric) {
			ids = append(ids, sample.SampleID)
			candidates = append(candidates, sample)
		}
	}
	rows, err := tx.Query(ctx, `SELECT DISTINCT ON (sample_id) sample_id,revision,value,observed_at,ended_at,quality,healthkit_client_id
 FROM measurement_samples WHERE owner_id=$1 AND source_id='healthkit' AND profile='personal'
 AND sample_id=ANY($2) ORDER BY sample_id,revision DESC`, b.Account, ids)
	if err != nil {
		return err
	}
	previous := make(map[string]measurements.Sample)
	for rows.Next() {
		var old measurements.Sample
		if err := rows.Scan(&old.SampleID, &old.Revision, &old.Value, &old.ObservedAt, &old.EndedAt,
			&old.Quality, &old.HealthKitClientID); err != nil {
			rows.Close()
			return err
		}
		previous[old.SampleID] = old
	}
	if err := rows.Err(); err != nil {
		return err
	}
	var changes []measurements.Sample
	var withdrawn []string
	for _, s := range candidates {
		old := previous[s.SampleID]
		s.Revision = old.Revision + 1
		s.HealthKitClientID = &b.Client
		if s.ObservedAt == nil || (s.Definition == "pulse" && s.Value == 0) {
			if old.Revision == 0 || old.Quality == "retracted" {
				continue
			}
			// A missing pulse on a corrected pair withdraws the old component too.
			withdrawn = append(withdrawn, s.SampleID)
			continue
		} else if old.HealthKitClientID != nil && *old.HealthKitClientID == b.Client &&
			old.Quality == s.Quality && old.Value == s.Value && sameInstant(old.ObservedAt, s.ObservedAt) && sameInstant(old.EndedAt, s.EndedAt) {
			continue
		}
		changes = append(changes, s)
	}
	if len(withdrawn) != 0 {
		// Copy the validated components, including their original clock and grouping.
		_, err = tx.Exec(ctx, `INSERT INTO measurement_samples
 (owner_id,source_id,profile,sample_id,revision,metric,definition,unit,value,observed_at,ended_at,
 timezone,local_day,quality,room_id,group_id,session_id,healthkit_client_id)
 SELECT DISTINCT ON (sample_id) owner_id,source_id,profile,sample_id,revision+1,metric,definition,
 unit,value,observed_at,ended_at,timezone,local_day,'retracted',room_id,group_id,session_id,$3
 FROM measurement_samples WHERE owner_id=$1 AND source_id='healthkit' AND profile='personal'
 AND sample_id=ANY($2) ORDER BY sample_id,revision DESC`, b.Account, withdrawn, b.Client)
		if err != nil {
			return err
		}
	}
	src := measurements.Source{SourceID: "healthkit", Profile: "personal", Priority: 40}
	report := measurements.Report{Metric: b.Metric, State: "ok", CheckedAt: time.Now()}
	return measurements.NewTxStore(tx).Import(ctx, b.Account, src, changes, []measurements.Report{report})
}

func sameInstant(a, b *time.Time) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.UnixMicro() == b.UnixMicro()
}
