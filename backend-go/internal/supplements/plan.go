package supplements

import (
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/shopspring/decimal"
)

var amountPattern = regexp.MustCompile(`^(0|[1-9][0-9]{0,8})(\.[0-9]{1,6})?$`)

func validAmount(amount string) bool {
	return amount == "" || amountPattern.MatchString(amount)
}

func (q Quantity) valid() bool {
	if !validAmount(q.Amount) {
		return false
	}
	switch q.Unit {
	case "", "g", "mg", "µg", "IU", "mL":
		return true
	}
	return false
}

func (d Dose) valid() bool {
	if !validAmount(d.Servings) || len(d.Times) > 24 || (d.off() && len(d.Times) > 0) {
		return false
	}
	slices.Sort(d.Times)
	for i, t := range d.Times {
		if v, err := time.Parse("15:04", t); err != nil || v.Format("15:04") != t || i > 0 && d.Times[i-1] == t {
			return false
		}
	}
	return true
}

func (d Dose) off() bool {
	return d.Servings != "" && decimal.RequireFromString(d.Servings).IsZero()
}

func validDate(date string) bool {
	t, err := time.Parse(time.DateOnly, date)
	return err == nil && t.Year() > 0
}

func (p *Plan) validate(date string) string {
	if !validDate(p.Anchor) || p.Anchor > date {
		return "Day A anchor must be on or before the effective date"
	}
	if p.A == nil || !p.A.valid() || (p.B != nil && !p.B.valid()) {
		return "Use non-negative servings and unique HH:MM times. Leave times empty on days off."
	}
	if p.A.off() && (p.B == nil || p.B.off()) {
		return "Use pause or stop for a schedule with no servings"
	}
	p.Purpose = strings.TrimSpace(p.Purpose)
	if utf8.RuneCountInString(p.Purpose) > 1000 {
		return "Purpose must be 1000 characters or fewer"
	}
	if !p.Product.valid() || len(p.Components) > 50 {
		return "Invalid product amount or component count"
	}
	seen := map[string]bool{}
	for i := range p.Components {
		c := &p.Components[i]
		c.Name = strings.Join(strings.Fields(c.Name), " ")
		key := strings.ToLower(c.Name)
		if utf8.RuneCountInString(c.Name) > 120 {
			return "Ingredient name must be 120 characters or fewer"
		}
		if key == "" || seen[key] {
			return "Enter each named component once per product"
		}
		if !c.valid() || c.Elemental && (c.Unit == "IU" || c.Unit == "mL") {
			return "Invalid component amount or unit. Elemental quantities require mass units."
		}
		seen[key] = true
	}
	return ""
}

func (c Change) validate() string {
	if !validDate(c.EffectiveOn) {
		return "Enter an effective date"
	}
	if len(c.ResultIDs) > 50 {
		return "Select at most 50 confirmed results"
	}
	slices.Sort(c.ResultIDs)
	for i, id := range c.ResultIDs {
		if id <= 0 || id > 2147483647 || i > 0 && id == c.ResultIDs[i-1] {
			return "Invalid result selection"
		}
	}
	switch c.Action {
	case "pause", "stop":
		if c.Plan != nil {
			return "Pause and stop do not take a plan"
		}
		return ""
	case "start", "change", "resume", "restart":
		if c.Plan == nil {
			return "Schedule required"
		}
		return c.Plan.validate(c.EffectiveOn)
	}
	return "Unknown schedule action"
}

func allowed(previous, action string) bool {
	switch previous {
	case "":
		return action == "start"
	case "pause":
		return action == "resume" || action == "stop"
	case "stop":
		return action == "restart"
	default:
		return action == "change" || action == "pause" || action == "stop"
	}
}
