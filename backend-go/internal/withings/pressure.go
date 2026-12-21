package withings

import (
	"context"
	"encoding/json"
	"math"
	"net/url"
	"strconv"
	"time"

	"github.com/Automaat/doctorine/backend-go/internal/measurements"
)

const metric = "blood_pressure"

type page struct {
	Updated json.Number `json:"updatetime"`
	Zone    string      `json:"timezone"`
	Groups  []group     `json:"measuregrps"`
	More    *int        `json:"more"`
	Offset  int         `json:"offset"`
}

type group struct {
	ID       int64 `json:"grpid"`
	Date     int64 `json:"date"`
	Modified int64 `json:"modified"`
	Category int   `json:"category"`
	Attrib   int   `json:"attrib"`
	Measures []struct {
		Type  int   `json:"type"`
		Value int64 `json:"value"`
		Unit  *int  `json:"unit"`
	} `json:"measures"`
}

type pair struct {
	revision            int64
	observed            time.Time
	zone, quality       string
	systolic, diastolic float64
}

func (g group) pressure(zone string) pair {
	p := pair{revision: g.Modified, observed: time.Unix(g.Date, 0).UTC(), zone: zone, quality: "measured"}
	if g.Attrib == 5 {
		p.quality = "device_average"
	}
	if g.Category != 1 || (g.Attrib != 0 && g.Attrib != 5 && g.Attrib != 8) || g.Date <= 0 || p.observed.Year() > 9999 {
		return p
	}
	var systolic, diastolic float64
	for _, m := range g.Measures {
		var field *float64
		switch m.Type {
		case 10:
			field = &systolic
		case 9:
			field = &diastolic
		default:
			continue
		}
		if *field != 0 || m.Unit == nil || *m.Unit < -6 || *m.Unit > 2 {
			return p
		}
		value := float64(m.Value)
		if *m.Unit < 0 {
			value /= math.Pow10(-*m.Unit)
		} else {
			value *= math.Pow10(*m.Unit)
		}
		if value <= 0 || value >= 1000 {
			return p
		}
		*field = value
	}
	if systolic != 0 && diastolic != 0 {
		p.systolic, p.diastolic = systolic, diastolic
	}
	return p
}

type batch struct {
	updated int64
	offset  int
	groups  map[int64]pair
}

func (b *batch) add(page page) error {
	updated, err := page.Updated.Int64()
	if err != nil || updated <= 0 || updated > time.Now().Add(5*time.Minute).Unix() || page.Groups == nil || page.More == nil || (*page.More != 0 && *page.More != 1) ||
		page.Zone == "" || page.Zone == "Local" {
		return errRequest
	}
	if _, err := time.LoadLocation(page.Zone); err != nil {
		return errRequest
	}
	if b.updated == 0 {
		b.updated = updated
	}
	for _, g := range page.Groups {
		if g.ID <= 0 || g.Modified <= 0 || g.Modified > updated {
			return errRequest
		}
		p := g.pressure(page.Zone)
		old := b.groups[g.ID]
		if p.revision == old.revision {
			// The response timezone can change between pages of the same revision.
			p.zone = old.zone
			if p != old {
				return errRequest
			}
		}
		if p.revision > old.revision {
			b.groups[g.ID] = p
		}
	}
	return nil
}

func (b *batch) samples() ([]measurements.Sample, int) {
	samples := make([]measurements.Sample, 0, 2*len(b.groups))
	incomplete := 0
	for id, p := range b.groups {
		if p.systolic == 0 || p.diastolic == 0 {
			incomplete++
			continue
		}
		groupID := strconv.FormatInt(id, 10)
		for _, part := range []struct {
			name  string
			value float64
		}{{"systolic", p.systolic}, {"diastolic", p.diastolic}} {
			samples = append(samples, measurements.Sample{
				SampleID: groupID + ":" + part.name, GroupID: groupID,
				Metric: metric, Definition: part.name, Unit: "mmHg", Value: part.value, ObservedAt: &p.observed,
				Timezone: p.zone, Revision: p.revision, Quality: p.quality,
			})
		}
	}
	return samples, incomplete
}

type cursor struct {
	last, pending int64
	offset        int
}

func (c *Config) fetch(ctx context.Context, token string, start cursor) (batch, error) {
	// Overlap one second at the first page's server time for same-second updates.
	form := url.Values{"action": {"getmeas"}, "category": {"1"}, "meastypes": {"10,9"}, "lastupdate": {strconv.FormatInt(max(0, start.last-1), 10)}}
	b := batch{groups: make(map[int64]pair), updated: start.pending, offset: start.offset}
	for range 100 {
		if b.offset > 0 {
			form.Set("offset", strconv.Itoa(b.offset))
		}
		var page page
		if err := c.post(ctx, "/measure", token, form, &page); err != nil {
			return batch{}, err
		}
		if err := b.add(page); err != nil || b.updated < start.last {
			return batch{}, errRequest
		}
		if *page.More == 0 {
			b.offset = 0
			return b, nil
		}
		if page.Offset <= b.offset {
			return batch{}, errRequest
		}
		b.offset = page.Offset
		// Leave room for a full provider request or resume on the next sync.
		if deadline, ok := ctx.Deadline(); ok && time.Until(deadline) <= c.http.Timeout+time.Second {
			break
		}
	}
	return b, nil
}
