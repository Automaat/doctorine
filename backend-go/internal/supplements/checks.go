package supplements

import (
	"regexp"
	"strings"
	"time"

	"github.com/Automaat/doctorine/backend-go/internal/treatments"
)

type subtotal struct {
	Day        string `json:"day"`
	Average    string `json:"average"`
	Incomplete bool   `json:"incomplete"`
}

// Keep known subtotals even if another entry makes the full total unknown.
func (s subtotal) include(c Component, average string) subtotal {
	if !c.Elemental || c.Unit != "mg" {
		s.Incomplete = true
		return s
	}
	s.Incomplete = s.Incomplete || c.Amount == "" || average == ""
	s.Day = addKnown(s.Day, c.Amount)
	s.Average = addKnown(s.Average, average)
	return s
}

// One amount cannot be split between several minerals, so it only marks their totals incomplete.
func (d *Day) addElemental(names []string, c Component, average string) {
	if len(names) > 1 {
		c = Component{}
	}
	for _, name := range names {
		if name == "zinc" || name == "magnesium" {
			d.Elemental[name] = d.Elemental[name].include(c, average)
		}
	}
}

func addKnown(a, b string) string {
	if a == "" {
		return b
	}
	if b == "" {
		return a
	}
	return add(a, b)
}

type tabletTime struct {
	Name      string `json:"name"`
	Date      string `json:"date"`
	Offset    int    `json:"offset"`
	Time      string `json:"time"`
	Uncertain bool   `json:"uncertain"`
}

func tabletTimes(events []treatments.Event, local time.Time) []tabletTime {
	result := []tabletTime{}
	for offset := -1; offset <= 1; offset++ {
		date := local.AddDate(0, 0, offset)
		if date.Year() < 1 || date.Year() > 9999 {
			continue
		}
		if dose, ok := tabletOn(events, date.Format(time.DateOnly)); ok {
			dose.Offset = offset
			result = append(result, dose)
		}
	}
	return result
}

var dailyClock = regexp.MustCompile(`^(?:(?:daily|codziennie)(?: at| o)? )?(\d\d:\d\d)$`)

// The treatment store returns corrected events in date order, undated last.
// An event ID cannot establish the order of changes within a single day. A stop that names another
// product may close an older entry, so it must not silence the checks of the current one.
func tabletOn(events []treatments.Event, date string) (tabletTime, bool) {
	var dose tabletTime
	var latest string
	var active bool
	for _, event := range events {
		if !isLevothyroxine(event.Name) {
			continue
		}
		if event.EffectiveOn == nil {
			return tabletTime{Date: date, Uncertain: true}, true
		}
		if *event.EffectiveOn > date {
			continue
		}
		if latest == *event.EffectiveOn {
			dose = tabletTime{Date: date, Uncertain: true}
			active = true
			continue
		}
		latest = *event.EffectiveOn
		if event.Kind == "stop" && active && !sameProduct(event.Name, dose.Name) {
			dose = tabletTime{Date: date, Uncertain: true}
			continue
		}
		active = event.Kind != "stop"
		dose = tabletTime{Name: event.Name, Date: date}
		clock := dailyClock.FindStringSubmatch(strings.ToLower(strings.TrimSpace(event.Instructions)))
		if clock == nil {
			continue
		}
		if _, err := time.Parse("15:04", clock[1]); err == nil {
			dose.Time = clock[1]
		}
	}
	return dose, active
}
