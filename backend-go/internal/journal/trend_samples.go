package journal

import "time"

func sample(rows []trendDay, i int, id string) trendSample {
	d := &rows[i]
	switch id {
	case "change":
		if d.topicConflict {
			return trendSample{excluded: true}
		}
		a, b := d.energy.first, rows[i+1].energy.first
		s := trendSample{arm: d.topic}
		if a.value != 0 && b.value != 0 && !a.conflict && !b.conflict && b.at.After(d.topicEnd) && b.at.After(a.at) && band(a.at) == band(b.at) {
			s.value, s.band = new(float64(b.value-a.value)), band(a.at)
		}
		return s
	case "high":
		return highEnergy(rows[max(0, i-28):i], d)
	case "sleep", "mood_change":
		s := trendSample{arm: d.racing(), excluded: d.eveningConflict}
		if id == "sleep" && !d.night.End.IsZero() && d.night.End.Before(d.eveningAt) {
			s.value = &d.sleep
		} else if id == "mood_change" && d.moodChange > 0 {
			s.value = new(float64(d.moodChange))
		}
		return s
	case "low_drive":
		a, b := d.drive.first, d.later.last
		if a.value == 0 || a.value == 3 || a.conflict {
			return trendSample{excluded: a.conflict}
		}
		s := trendSample{arm: new(a.value <= 2)}
		if b.at.After(a.at) && !b.conflict {
			s.value, s.band = percent(b.value <= 2), band(b.at)
		}
		return s
	case "bored", "sleepy":
		return d.yawnSample(id)
	default:
		mg, last, known := d.dose()
		if !known {
			return trendSample{excluded: len(d.caffeine) > 0}
		}
		s := trendSample{arm: new(mg >= 100), band: band(last)}
		if id == "next_sleep" {
			next := &rows[i+1]
			if next.night.Start.After(last) && next.night.Start.Sub(last) <= 24*time.Hour {
				s.value = &next.sleep
			}
			return s
		}
		return d.afterDose(s, id, last)
	}
}

func highEnergy(history []trendDay, d *trendDay) trendSample {
	e, ok := d.wakingEnergy()
	if d.night.End.IsZero() {
		return trendSample{}
	}
	var nights, energy []float64
	for i := range history {
		prev := &history[i]
		if prev.excluded || prev.night.End.IsZero() {
			continue
		}
		nights = append(nights, prev.sleep)
		if v, known := prev.wakingEnergy(); known && band(prev.energy.first.at) == band(d.energy.first.at) {
			energy = append(energy, v)
		}
	}
	if len(nights) < 7 {
		return trendSample{excluded: true}
	}
	mean := average(nights)
	if d.sleep > mean-60 && d.sleep < mean {
		return trendSample{excluded: true}
	}
	s := trendSample{arm: new(d.sleep <= mean-60)}
	if ok && len(energy) >= 7 && average(energy) <= 4 {
		s.value, s.band = percent(e >= average(energy)+1), band(d.energy.first.at)
	}
	return s
}

func (d *trendDay) yawnSample(id string) trendSample {
	// Prefer the first linked response. Without one, retain the first
	// context for coverage without borrowing a yawn from another entry.
	var complete, partial trendSample
	var at, fallback time.Time
	for _, e := range d.entries {
		if !at.IsZero() && e.at.After(at) {
			break
		}
		arm := e.Bored
		if id == "sleepy" {
			n := e.Scores["sleepiness"]
			if n == 0 {
				continue
			}
			if n == 3 {
				if e.Yawned != nil {
					return trendSample{}
				}
				if fallback.IsZero() {
					fallback = e.at
				}
				continue
			}
			arm = new(n >= 4)
		}
		if arm == nil {
			continue
		}
		if e.Yawned == nil {
			if fallback.IsZero() {
				fallback = e.at
				partial.arm = arm
			} else if fallback.Equal(e.at) && partial.arm != nil && *partial.arm != *arm {
				partial = trendSample{excluded: true}
			}
			continue
		}
		value := percent(*e.Yawned)
		if complete.arm != nil && (*complete.arm != *arm || complete.value == nil || *complete.value != *value) {
			return trendSample{excluded: true}
		}
		at = e.at
		complete = trendSample{arm: arm, value: value, band: band(at)}
	}
	if at.IsZero() {
		return partial
	}
	return complete
}

func (d *trendDay) afterDose(s trendSample, id string, last time.Time) trendSample {
	var at time.Time
	for _, e := range d.entries {
		if !e.at.After(last) {
			continue
		}
		if e.at.Sub(last) > 4*time.Hour || !at.IsZero() && e.at.After(at) {
			break
		}
		var v *float64
		switch id {
		case "energy":
			if n := e.Scores["energy"]; n > 0 {
				v = new(float64(n))
			}
		case "uneasy":
			if e.Uneasy != nil {
				v = percent(*e.Uneasy)
			}
		case "yawned":
			if e.Yawned != nil {
				v = percent(*e.Yawned)
			}
		}
		if v == nil {
			continue
		}
		if s.value != nil && *s.value != *v {
			return trendSample{excluded: true}
		}
		s.value = v
		at = e.at
	}
	return s
}
