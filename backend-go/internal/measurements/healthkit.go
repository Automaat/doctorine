package measurements

import "slices"

// An exact instant can identify a preferred source, but it cannot tell
// which of two distinct HealthKit identities at that instant is genuine.
type instantSources struct {
	best  Source
	count int
}

func (s instantSources) add(src Source) instantSources {
	if s.count == 0 || compareSources(src, s.best) < 0 {
		return instantSources{best: src, count: 1}
	}
	if src == s.best {
		s.count++
	}
	return s
}

func (s instantSources) excludes(src Source) bool {
	return src.SourceID == "healthkit" && (s.best != src || s.count != 1)
}

// ExcludeHealthKitOverlaps filters an analysis slice in place. Call after
// purpose filtering and before clipping to the requested calendar days.
// Neither a matching value nor a source-local date establishes a duplicate.
func ExcludeHealthKitOverlaps(rows []Reading) []Reading {
	type series struct{ metric, definition, unit, room string }
	type instant struct {
		series
		at int64
	}
	windows := make(map[series][]Reading)
	points := make(map[instant]instantSources)
	for _, r := range rows {
		if r.ObservedAt == nil {
			continue
		}
		key := series{r.Metric, r.Definition, r.Unit, r.RoomID}
		switch r.Metric {
		case "sleep", "steps":
			if r.EndedAt != nil && r.SourceID != "healthkit" {
				windows[key] = append(windows[key], r)
			}
		case "weight":
			k := instant{key, r.ObservedAt.UnixMicro()}
			points[k] = points[k].add(r.Source)
		}
	}
	return slices.DeleteFunc(rows, func(r Reading) bool {
		if r.SourceID != "healthkit" || r.ObservedAt == nil {
			return false
		}
		key := series{r.Metric, r.Definition, r.Unit, r.RoomID}
		if r.Metric == "weight" {
			return points[instant{key, r.ObservedAt.UnixMicro()}].excludes(r.Source)
		}
		// Daily resting rates and totals without end times have no known
		// comparison interval. Never turn a bucket label into a clock.
		return r.EndedAt != nil && slices.ContainsFunc(windows[key], func(other Reading) bool {
			return compareSources(other.Source, r.Source) < 0 &&
				other.ObservedAt.Before(*r.EndedAt) && r.ObservedAt.Before(*other.EndedAt)
		})
	})
}

// On days with a HealthKit correlation, select whole groups. Otherwise an
// incomplete competing reading can supply one component or a missing pulse.
func selectDailyPressure(rows []Reading) []Reading {
	days := make(map[string]bool)
	for _, r := range rows {
		if r.SourceID == "healthkit" && r.Metric == "blood_pressure" {
			days[r.Day] = true
		}
	}
	if len(days) == 0 {
		return rows
	}
	// Daily history retains device averages. Only the individual-reading
	// summary excludes them, so its winner need not be the daily winner.
	winners := make(map[string]Source)
	eligible := make(map[pressureKey]bool)
	for _, p := range selectPressurePairs(rows) {
		if !days[p.Day] || (p.SourceID == "healthkit" && !p.Included) {
			continue
		}
		eligible[pressureKey{p.SourceID, p.Profile, p.GroupID}] = true
		if old, ok := winners[p.Day]; !ok || compareSources(p.Source, old) < 0 {
			winners[p.Day] = p.Source
		}
	}
	return slices.DeleteFunc(rows, func(r Reading) bool {
		return r.Metric == "blood_pressure" && days[r.Day] &&
			(r.Source != winners[r.Day] || !eligible[pressureKey{r.SourceID, r.Profile, r.GroupID}])
	})
}
