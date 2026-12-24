package supplements

import (
	"slices"
	"strings"
	"time"

	"github.com/shopspring/decimal"
)

type Day struct {
	Date          string              `json:"date"`
	Products      []Scheduled         `json:"products"`
	Totals        []Total             `json:"totals"`
	Elemental     map[string]subtotal `json:"elemental_mg"`
	Levothyroxine []tabletTime        `json:"levothyroxine"`
}

type Scheduled struct {
	SupplementID        int                  `json:"supplement_id"`
	Name                string               `json:"name"`
	Revision            int                  `json:"revision"`
	Phase               string               `json:"phase"`
	Dose                Dose                 `json:"dose"`
	Product             Quantity             `json:"product"`
	ProductCycleAverage string               `json:"product_cycle_average"`
	Components          []scheduledComponent `json:"components"`
	// Minerals in the product name that no listed ingredient covers.
	Minerals []string `json:"minerals"`
}

type scheduledComponent struct {
	Component
	CycleAverage string   `json:"cycle_average"`
	Minerals     []string `json:"minerals"`
}

type Total struct {
	Component
	CycleAverage string `json:"cycle_average"`
}

// On selects the last recorded revision effective on a local calendar date.
func (s Supplement) On(date string) (Revision, bool) {
	for i, v := range slices.Backward(s.History) {
		if i+1 < len(s.History) && s.History[i+1].Correction {
			continue
		}
		if v.EffectiveOn <= date {
			return v, true
		}
	}
	return Revision{}, false
}

// PreviewDay uses civil dates only. A paused or missed day never shifts the anchor.
func PreviewDay(items []Supplement, local time.Time) Day {
	date := local.Format(time.DateOnly)
	day := Day{Date: date, Products: []Scheduled{}, Totals: []Total{}, Elemental: make(map[string]subtotal)}
	midnight, _ := time.Parse(time.DateOnly, date)
	type key struct {
		name, unit string
		elemental  bool
	}
	indexes := map[key]int{}
	for _, s := range items {
		v, ok := s.On(date)
		if !ok || v.Plan == nil {
			continue
		}
		p := v.Plan
		phase, dose := "Daily", p.A
		if p.B != nil {
			anchor, _ := time.Parse(time.DateOnly, p.Anchor)
			phase = "A"
			if (midnight.Unix()-anchor.Unix())/86400%2 != 0 {
				phase, dose = "B", p.B
			}
		}
		entry := Scheduled{
			SupplementID: s.ID, Name: s.Name, Revision: v.Revision, Phase: phase,
			Dose: *dose, Product: p.Product, ProductCycleAverage: p.cycleAverage(p.Product),
			Components: []scheduledComponent{},
		}
		entry.Product.Amount = scaled(p.Product, dose.Servings)
		listed := []string{}
		for _, c := range p.Components {
			average := p.cycleAverage(c.Quantity)
			c.Amount = scaled(c.Quantity, dose.Servings)
			names := minerals(c.Name)
			listed = append(listed, names...)
			entry.Components = append(entry.Components, scheduledComponent{c, average, names})
			// Only convert like masses. Keep IU, volume and elemental amounts separate.
			shift := int32(0)
			switch c.Unit {
			case "g":
				shift = 3
			case "µg":
				shift = -3
			}
			if shift != 0 {
				c.Unit = "mg"
				c.Amount = shiftAmount(c.Amount, shift)
				average = shiftAmount(average, shift)
			}
			day.addElemental(names, c, average)
			k := key{strings.ToLower(c.Name), c.Unit, c.Elemental}
			if i, found := indexes[k]; found {
				t := &day.Totals[i]
				t.Amount = add(t.Amount, c.Amount)
				t.CycleAverage = add(t.CycleAverage, average)
			} else {
				indexes[k] = len(day.Totals)
				day.Totals = append(day.Totals, Total{Component: c, CycleAverage: average})
			}
		}
		entry.Minerals = slices.DeleteFunc(minerals(s.Name), func(m string) bool { return slices.Contains(listed, m) })
		day.addElemental(entry.Minerals, Component{}, "")
		day.Products = append(day.Products, entry)
	}
	return day
}

func (p *Plan) cycleAverage(q Quantity) string {
	a := scaled(q, p.A.Servings)
	if p.B == nil {
		return a
	}
	sum := add(a, scaled(q, p.B.Servings))
	if sum == "" {
		return ""
	}
	return decimal.RequireFromString(sum).Mul(decimal.New(5, -1)).String()
}

func scaled(q Quantity, servings string) string {
	var amount decimal.Decimal
	if q.Amount != "" {
		amount = decimal.RequireFromString(q.Amount)
		if amount.IsZero() {
			return "0"
		}
	}
	if servings == "" {
		return ""
	}
	count := decimal.RequireFromString(servings)
	if count.IsZero() {
		return "0"
	}
	if q.Amount == "" || q.Unit == "" {
		return ""
	}
	return amount.Mul(count).String()
}

func add(a, b string) string {
	if a == "" || b == "" {
		return ""
	}
	return decimal.RequireFromString(a).Add(decimal.RequireFromString(b)).String()
}

func shiftAmount(amount string, shift int32) string {
	if amount == "" {
		return ""
	}
	return decimal.RequireFromString(amount).Shift(shift).String()
}
