package homeassistant

import (
	"cmp"
	"slices"
	"time"

	"github.com/Automaat/doctorine/backend-go/internal/measurements"
)

type Night struct {
	Day           string    `json:"day"`
	RoomID        string    `json:"room_id"`
	Start         time.Time `json:"start"`
	End           time.Time `json:"end"`
	Fallback      bool      `json:"fallback"`
	SleepSourceID string    `json:"sleep_source_id,omitempty"`
	SleepProfile  string    `json:"sleep_profile,omitempty"`
	SleepSampleID string    `json:"sleep_sample_id,omitempty"`
	Duration      float64   `json:"duration_seconds"`
	Covered       float64   `json:"covered_seconds"`
	Average       *float64  `json:"average_ppm"`
	Peak          *float64  `json:"peak_ppm"`
}

type roomChange struct {
	Day  string
	Room string
}

func summarize(from, to time.Time, zone *time.Location, room string, changes []roomChange, readings []measurements.Reading) []Night {
	sleep := map[string]measurements.Reading{}
	byRoom := map[string][]measurements.Reading{}
	for _, r := range readings {
		if r.ObservedAt == nil {
			continue
		}
		switch r.Metric {
		case "sleep":
			if r.EndedAt == nil || !r.EndedAt.After(*r.ObservedAt) {
				continue
			}
			if prev, ok := sleep[r.Day]; !ok || prefer(r, prev) {
				sleep[r.Day] = r
			}
		case "co2":
			if r.SourceID == sourceID && r.Profile == profile && r.Unit == "ppm" {
				byRoom[r.RoomID] = append(byRoom[r.RoomID], r)
			}
		}
	}
	for _, points := range byRoom {
		slices.SortFunc(points, func(a, b measurements.Reading) int {
			return cmp.Or(a.ObservedAt.Compare(*b.ObservedAt), cmp.Compare(a.SampleID, b.SampleID))
		})
	}
	out := []Night{}
	for day := from; !day.After(to); day = day.AddDate(0, 0, 1) {
		key := day.Format(time.DateOnly)
		for len(changes) > 0 && changes[0].Day <= key {
			room, changes = changes[0].Room, changes[1:]
		}
		n := Night{Day: key, RoomID: room}
		if s, ok := sleep[key]; ok {
			n.Start, n.End = s.ObservedAt.In(zone), s.EndedAt.In(zone)
			n.SleepSourceID, n.SleepProfile, n.SleepSampleID = s.SourceID, s.Profile, s.SampleID
		} else {
			n.Fallback = true
			y, m, d := day.Date()
			n.Start = time.Date(y, m, d-1, 22, 0, 0, 0, zone)
			n.End = time.Date(y, m, d, 7, 0, 0, 0, zone)
		}
		n.aggregate(byRoom[room])
		out = append(out, n)
	}
	return out
}

func prefer(a, b measurements.Reading) bool {
	return cmp.Or(cmp.Compare(a.Priority, b.Priority),
		cmp.Compare(b.EndedAt.Sub(*b.ObservedAt), a.EndedAt.Sub(*a.ObservedAt)),
		cmp.Compare(a.SourceID, b.SourceID), cmp.Compare(a.Profile, b.Profile), cmp.Compare(a.SampleID, b.SampleID)) < 0
}

func (n *Night) aggregate(points []measurements.Reading) {
	n.Duration = n.End.Sub(n.Start).Seconds()
	cursor := n.Start
	var sum, peak float64
	for _, p := range points {
		if !p.ObservedAt.Before(n.End) {
			break
		}
		// Isolated readings still establish observed peaks, without adding duration.
		if !p.ObservedAt.Before(n.Start) {
			peak = max(peak, p.Value)
		}
		if p.EndedAt == nil || p.EndedAt.Sub(*p.ObservedAt) > maxGap {
			continue
		}
		start, end := *p.ObservedAt, *p.EndedAt
		if start.Before(cursor) {
			start = cursor
		}
		if end.After(n.End) {
			end = n.End
		}
		if !end.After(start) {
			continue
		}
		seconds := end.Sub(start).Seconds()
		n.Covered += seconds
		sum += p.Value * seconds
		peak = max(peak, p.Value)
		cursor = end
	}
	if n.Covered > 0 {
		average := sum / n.Covered
		n.Average = &average
	}
	if peak > 0 {
		n.Peak = &peak
	}
}
