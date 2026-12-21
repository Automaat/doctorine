package experiments

import (
	"math"
	"strings"
	"time"
	_ "time/tzdata"
)

const days = 28

type setup struct {
	Habit       string  `json:"habit"`
	Outcome     string  `json:"outcome"`
	Threshold   float64 `json:"threshold"`
	TimeZone    string  `json:"time_zone"`
	PreviousDay bool    `json:"previous_day"`
}

type plan struct {
	setup
	Start string `json:"start_on"`
	Order string `json:"order"`
}

type entry struct {
	Score      int    `json:"score"`
	Adhered    *bool  `json:"adhered"`
	Confounder string `json:"confounder"`
	Secondary  *int   `json:"secondary"`
}

type experiment struct {
	ID        int              `json:"id"`
	Version   int              `json:"version"`
	Plan      plan             `json:"plan"`
	Entries   map[string]entry `json:"entries"`
	StoppedOn string           `json:"stopped_on"`
	Decision  string           `json:"decision"`
}

func (s setup) valid() bool {
	switch s.Habit {
	case "walk", "screens", "reading", "daylight":
	default:
		return false
	}
	switch s.Outcome {
	case "energy", "focus", "mood":
	default:
		return false
	}
	return s.Threshold > 0 && s.Threshold <= 9 && math.Trunc(s.Threshold*10) == s.Threshold*10
}

// Calendar arithmetic uses civil dates even when the local day has 23 or 25 hours.
func localDate(now time.Time, zone string) (time.Time, error) {
	loc, err := time.LoadLocation(zone)
	if err != nil {
		return time.Time{}, err
	}
	y, m, d := now.In(loc).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC), nil
}

func (e entry) valid() bool {
	return e.Score >= 1 && e.Score <= 10 && e.Adhered != nil &&
		(e.Secondary == nil || (*e.Secondary >= 1 && *e.Secondary <= 10)) &&
		len([]rune(e.Confounder)) <= 160 && !strings.ContainsRune(e.Confounder, 0)
}

func (e entry) flagged() bool {
	return e.Adhered == nil || !*e.Adhered || e.Confounder != ""
}

type schedule struct {
	Today    string `json:"today"`
	LastDue  string `json:"last_due"`
	End      string `json:"end_on"`
	Complete bool   `json:"complete"`
}

func (x *experiment) schedule(today time.Time) schedule {
	start, _ := time.Parse(time.DateOnly, x.Plan.Start)
	end := start.AddDate(0, 0, days-1).Format(time.DateOnly)
	due := today
	if x.Plan.PreviousDay {
		due = due.AddDate(0, 0, -1)
	}
	date := due.Format(time.DateOnly)
	_, lastRecorded := x.Entries[end]
	return schedule{
		Today: today.Format(time.DateOnly), LastDue: min(date, end), End: end,
		Complete: date > end || (date == end && lastRecorded),
	}
}

type change struct {
	Version  int    `json:"version"`
	Date     string `json:"date"`
	Entry    *entry `json:"entry"`
	Stop     bool   `json:"stop"`
	Decision string `json:"decision"`
}

func (x *experiment) apply(c change, s schedule) bool {
	if x.Decision != "" {
		return false
	}
	switch {
	case c.Decision != "":
		if c.Date != "" || c.Entry != nil || c.Stop || (!s.Complete && x.StoppedOn == "") {
			return false
		}
		switch c.Decision {
		case "keep", "drop", "repeat":
			x.Decision = c.Decision
			return true
		}
	case x.StoppedOn != "":
		return false
	case c.Stop:
		if c.Date != "" || c.Entry != nil || s.Complete {
			return false
		}
		x.StoppedOn = s.Today
		return true
	case c.Entry != nil:
		if _, err := time.Parse(time.DateOnly, c.Date); err != nil || c.Date < x.Plan.Start || c.Date > s.LastDue || !c.Entry.valid() {
			return false
		}
		x.Entries[c.Date] = *c.Entry
		return true
	}
	return false
}
