package supplements

import (
	"testing"
	"time"

	"github.com/Automaat/doctorine/backend-go/internal/treatments"
)

func TestKnownElementalIntake(t *testing.T) {
	local := time.Date(2026, 3, 28, 12, 0, 0, 0, time.UTC)
	const date = "2026-03-28"
	plan := func(id int, c Component, off bool) Supplement {
		p := &Plan{Anchor: date, A: &Dose{Servings: "1"}, Components: []Component{c}}
		if off {
			p.B = &Dose{Servings: "0"}
		}
		return Supplement{ID: id, Name: "Same label", History: []Revision{{Change: Change{Action: "start", EffectiveOn: date, Plan: p}}}}
	}
	items := []Supplement{
		plan(1, Component{"Zinc", true, Quantity{"0.08", "g"}}, true),
		plan(2, Component{"zinc", true, Quantity{"0.000001", "µg"}}, false),
		plan(3, Component{"ZINC", true, Quantity{"", "mg"}}, false),
		plan(4, Component{"Zinc", false, Quantity{"5", "IU"}}, false),
		plan(5, Component{"Zinc", true, Quantity{"20", ""}}, false),
		plan(6, Component{"Magnesium", false, Quantity{"400", "mg"}}, false),
		plan(7, Component{"Magnesium", true, Quantity{"350", "mg"}}, false),
		plan(8, Component{"Magnesium", true, Quantity{"700", "mg"}}, false),
		plan(9, Component{"Zinc", true, Quantity{"70", "mg"}}, false),
	}
	items[7].History = append(items[7].History, Revision{Change: Change{EffectiveOn: date, Action: "stop"}})
	items[8].History = append(items[8].History, Revision{Change: Change{EffectiveOn: date, Action: "pause"}})
	day := PreviewDay(items, local)
	if day.Elemental["zinc"] != (subtotal{"80.000000001", "40.000000001", true}) ||
		day.Elemental["magnesium"] != (subtotal{"350", "350", true}) ||
		day.Products[0].Components[0].CycleAverage != "0.04" || day.Totals[0].Amount != "" {
		t.Fatal(day)
	}
	off := PreviewDay(items, local.AddDate(0, 0, 1))
	if off.Elemental["zinc"] != (subtotal{"0.000000001", "40.000000001", true}) {
		t.Fatal(off)
	}
	unknown := PreviewDay(items[3:6], local)
	if unknown.Elemental["zinc"] != (subtotal{Incomplete: true}) || unknown.Elemental["magnesium"] != (subtotal{Incomplete: true}) {
		t.Fatal(unknown)
	}
}

func TestZeroIngredient(t *testing.T) {
	const date = "2026-03-28"
	plan := &Plan{
		Anchor: date, A: &Dose{Servings: "1"}, B: &Dose{},
		Components: []Component{
			{Name: "Iron", Quantity: Quantity{"0", ""}},
			{Name: "Calcium", Quantity: Quantity{"0.000", "mg"}},
			{Name: "Unknown", Quantity: Quantity{"", "mg"}},
			{Name: "No unit", Quantity: Quantity{"10", ""}},
			{Name: "Known", Quantity: Quantity{"10", "mg"}},
		},
	}
	items := []Supplement{{History: []Revision{{Change: Change{Action: "start", EffectiveOn: date, Plan: plan}}}}}
	local := time.Date(2026, 3, 28, 12, 0, 0, 0, time.UTC)
	for offset, known := range []string{"10", ""} {
		day := PreviewDay(items, local.AddDate(0, 0, offset))
		for i, want := range [][2]string{{"0", "0"}, {"0", "0"}, {"", ""}, {"", ""}, {known, ""}} {
			component := day.Products[0].Components[i]
			if component.Amount != want[0] || component.CycleAverage != want[1] || day.Totals[i].CycleAverage != want[1] {
				t.Errorf("%s: %+v, want day and average %q", day.Date, component, want)
			}
		}
	}
}

func TestTabletHistory(t *testing.T) {
	local := time.Date(2026, 3, 28, 12, 0, 0, 0, time.UTC)
	start, change, stop := "2026-03-27", "2026-03-28", "2026-03-29"
	events := []treatments.Event{
		{Details: treatments.Details{Name: "Synthroid", Kind: "start", EffectiveOn: &start, Instructions: "Daily 23:30"}},
		{Details: treatments.Details{Name: "LEVOTHYROXINE sodium", Kind: "change", EffectiveOn: &change, Instructions: "07:30"}},
		{Details: treatments.Details{Name: "Levothyroxine", Kind: "stop", EffectiveOn: &stop}},
		{Details: treatments.Details{Name: "Different tablet", Kind: "start", Instructions: "05:00"}},
	}
	if got := tabletTimes(events, local); len(got) != 2 || got[0].Offset != -1 || got[0].Time != "23:30" || got[1].Offset != 0 || got[1].Time != "07:30" {
		t.Fatal(got)
	}
	for _, unsupported := range []string{"7:30", "25:00", "07:30 if needed", "07:30, 11:30", "after breakfast"} {
		events[1].Instructions = unsupported
		if got, ok := tabletOn(events, change); !ok || got.Time != "" || got.Uncertain {
			t.Fatal(got)
		}
	}
	events[2].EffectiveOn = &change
	if got, ok := tabletOn(events, change); !ok || !got.Uncertain {
		t.Fatal(got)
	}
	events[2].EffectiveOn = nil
	if got, ok := tabletOn(events, start); !ok || !got.Uncertain {
		t.Fatal(got)
	}
}
