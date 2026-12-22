package supplements

import (
	"testing"
	"time"
)

func TestCalendarSchedule(t *testing.T) {
	zone, err := time.LoadLocation("Europe/Warsaw")
	if err != nil {
		t.Fatal(err)
	}
	plan := &Plan{Anchor: "2026-03-28", A: &Dose{Servings: "1"}, B: &Dose{Servings: "2"}}
	edited := *plan
	edited.A = &Dose{Servings: "3", Times: []string{"08:00", "16:00"}}
	restarted := edited
	restarted.Anchor = "2026-04-04"
	var s Supplement
	record := func(date, action string, p *Plan) {
		s.History = append(s.History, Revision{Revision: len(s.History) + 1, Change: Change{Action: action, EffectiveOn: date, Plan: p}})
	}
	record("2026-03-28", "start", plan)
	record("2026-03-31", "pause", nil)
	record("2026-04-01", "resume", plan)
	record("2026-04-02", "change", &edited)
	record("2026-04-03", "stop", nil)
	record("2026-04-04", "restart", &restarted)
	for date, want := range map[string]string{
		"2026-03-27": "", "2026-03-28": "A1", "2026-03-29": "B2", "2026-03-30": "A1", "2026-03-31": "",
		"2026-04-01": "A1", "2026-04-02": "B2", "2026-04-03": "", "2026-04-04": "A3", "2026-04-05": "B2",
		"2026-10-24": "B2", "2026-10-25": "A3", "2026-10-26": "B2",
	} {
		local, err := time.ParseInLocation(time.DateOnly, date, zone)
		if err != nil {
			t.Fatal(err)
		}
		day := PreviewDay([]Supplement{s}, local)
		got := ""
		if len(day.Products) > 0 {
			p := day.Products[0]
			got = p.Phase + p.Dose.Servings
		}
		if got != want || day.Date != date {
			t.Errorf("%s got %s want %s", date, got, want)
		}
	}
}

func TestIngredientTotals(t *testing.T) {
	a := Plan{Anchor: "2026-01-01", A: &Dose{Servings: "1.5"}, B: &Dose{Servings: "0"}, Product: Quantity{"1", "g"}, Components: []Component{
		{"EPA", false, Quantity{"0.1", "g"}},
		{"DHA", false, Quantity{"", "mg"}},
		{"Mineral", true, Quantity{"15", "mg"}},
		{"Other", false, Quantity{"4", "IU"}},
		{"Unknown", false, Quantity{"2", ""}},
	}}
	b := Plan{Anchor: a.Anchor, A: &Dose{Servings: "1"}, Components: []Component{
		{"epa", false, Quantity{"125", "µg"}}, {"DHA", false, Quantity{"25", "mg"}}, {"Mineral", false, Quantity{"30", "mg"}}, {"Other", false, Quantity{"4", "µg"}},
	}}
	var items []Supplement
	for _, p := range []*Plan{&a, &b} {
		items = append(items, Supplement{History: []Revision{{Change: Change{EffectiveOn: p.Anchor, Action: "start", Plan: p}}}})
	}
	date := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	day := PreviewDay(items, date)
	if len(day.Totals) != 7 || day.Products[0].Product.Amount != "1.5" || day.Products[0].Components[0].Amount != "0.15" || day.Products[1].Phase != "Daily" {
		t.Fatal(day)
	}
	for i, want := range [][3]string{{"150.125", "mg", "75.125"}, {"", "mg", ""}, {"22.5", "mg", "11.25"}, {"6", "IU", "3"}, {"", "", ""}, {"30", "mg", "30"}, {"0.004", "mg", "0.004"}} {
		total := day.Totals[i]
		if [3]string{total.Amount, total.Unit, total.CycleAverage} != want {
			t.Errorf("total %d: %+v", i, total)
		}
	}
	off := PreviewDay(items, date.AddDate(0, 0, 1))
	if off.Products[0].ProductCycleAverage != "0.75" || off.Products[0].Product.Amount != "0" {
		t.Fatal(off.Products[0])
	}
	if off.Totals[0].Amount != "0.125" || off.Totals[0].CycleAverage != "75.125" || off.Totals[1].Amount != "25" || off.Totals[1].CycleAverage != "" {
		t.Fatal(off)
	}
	a.A.Servings = ""
	if d := PreviewDay(items, date); d.Totals[0].Amount != "" || d.Totals[0].CycleAverage != "" {
		t.Fatal(d)
	}
}

func TestInvalidSchedules(t *testing.T) {
	for _, alter := range []func(*Plan){
		func(p *Plan) { p.Anchor = "2026-02-29" },
		func(p *Plan) { p.Anchor = "2027-01-01" },
		func(p *Plan) { p.A = nil },
		func(p *Plan) { p.A.Servings = "0" },
		func(p *Plan) { p.A.Servings = "-1" },
		func(p *Plan) { p.A.Times = []string{"08:00", "08:00"} },
		func(p *Plan) { p.B = &Dose{Servings: "0", Times: []string{"09:00"}} },
		func(p *Plan) { p.A.Times = []string{"25:00"} },
		func(p *Plan) { p.Product.Amount = "1e100" },
		func(p *Plan) { p.Product.Unit = "tablet" },
		func(p *Plan) {
			p.Components = []Component{{Name: "Mineral", Elemental: true, Quantity: Quantity{"50", "IU"}}}
		},
		func(p *Plan) { p.Components = []Component{{Name: "EPA"}, {Name: " epa "}} },
	} {
		p := &Plan{Anchor: "2026-01-01", A: &Dose{Servings: "1"}}
		c := Change{Action: "start", EffectiveOn: p.Anchor, Plan: p}
		if detail := c.validate(); detail != "" {
			t.Fatal(detail)
		}
		alter(p)
		if c.validate() == "" {
			t.Errorf("accepted %+v", p)
		}
	}
}
