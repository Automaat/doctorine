package supplements

import (
	"slices"
	"testing"
	"time"

	"github.com/Automaat/doctorine/backend-go/internal/treatments"
)

func TestMineralNames(t *testing.T) {
	for name, want := range map[string][]string{
		"Magnez":                                {"magnesium"},
		"cytrynian magnezu":                     {"magnesium"},
		"Magnesium glycinate":                   {"magnesium"},
		"Magnesii citras":                       {"magnesium"},
		"Mg":                                    {"magnesium"},
		"Cynk":                                  {"zinc"},
		"Glukonian cynku":                       {"zinc"},
		"ZINC picolinate":                       {"zinc"},
		"Wapń":                                  {"calcium"},
		"Wapń":                                 {"calcium"},
		"wapn":                                  {"calcium"},
		"Wapno musujące":                        {"calcium"},
		"Węglan wapnia":                         {"calcium"},
		"Fosforan trójwapniowy":                 {"calcium"},
		"Calcium carbonate":                     {"calcium"},
		"Żelazo":                                {"iron"},
		"ZELAZO":                                {"iron"},
		"Siarczan żelaza(II)":                   {"iron"},
		"Fumaran żelazawy":                      {"iron"},
		"Ferrous sulfate":                       {"iron"},
		"Iron":                                  {"iron"},
		"Żelazo z kwasem foliowym":              {"iron"},
		"Wapń + magnez":                         {"calcium", "magnesium"},
		"Pantotenian wapnia":                    {},
		"Calcium D-pantothenate":                {},
		"L-metylofolian wapnia":                 {},
		"Calcium L-5-methyltetrahydrofolate":    {},
		"Stearynian magnezu":                    {},
		"Cytrynian magnezu, stearynian magnezu": {"magnesium"},
		"Węglan wapnia, pantotenian wapnia":     {"calcium"},
		"Mangan":                                {},
		"Manganese":                             {},
		"Laktoferyna":                           {},
		"Lactoferrin":                           {},
		"Cholecalciferol":                       {},
		"Calcifediol":                           {},
		"Kwas hialuronowy":                      {},
		"Hyaluronic acid":                       {},
		"Witamina C 500 mg":                     {},
		"EPA":                                   {},
		"":                                      {},
	} {
		if got := minerals(name); !slices.Equal(got, want) {
			t.Errorf("%q: got %v, want %v", name, got, want)
		}
	}
}

func TestLevothyroxineNames(t *testing.T) {
	for _, name := range []string{
		"Althyxin", "Eferox", "Eltroxin", "Euthyrox N 50", "euthyrox", "Eutyrox 75", "Letrox 125 mikrogramów",
		"Levothyroxine Accord", "Medithyrox", "Novothyral 75", "Tirosint Sol", "Synthroid", "Lewotyroksyna",
		"Lewotyroksyna sodowa", "Levothyroxinum natricum", "L-Thyroxine", "Levothyroxine sodium tablets",
	} {
		if !isLevothyroxine(name) {
			t.Errorf("%q is not recognized", name)
		}
	}
	for _, name := range []string{"Thyrozol", "Metizol", "Liotyronina", "Emcitate", "Euphyllin", "Letrozole", "Jod", ""} {
		if isLevothyroxine(name) {
			t.Errorf("%q is taken for levothyroxine", name)
		}
	}
}

func TestPolishTreatmentHistory(t *testing.T) {
	event := func(name, kind, date, instructions string) treatments.Event {
		return treatments.Event{Details: treatments.Details{Name: name, Kind: kind, EffectiveOn: &date, Instructions: instructions}}
	}
	const start, stop, today = "2026-01-10", "2026-03-10", "2026-03-28"
	for _, clock := range []string{"07:00", "Codziennie 07:00", "codziennie o 07:00", "daily at 07:00"} {
		got, ok := tabletOn([]treatments.Event{event("Euthyrox N 50", "start", start, clock)}, today)
		if want := (tabletTime{Name: "Euthyrox N 50", Date: today, Time: "07:00"}); !ok || got != want {
			t.Errorf("%q: got %+v, want %+v", clock, got, want)
		}
	}
	for name, test := range map[string]struct {
		current, stopped  string
		active, uncertain bool
	}{
		"same name":                   {"Euthyrox N 50", "Euthyrox N 50", false, false},
		"shorter name":                {"Euthyrox N 50", "euthyrox", false, false},
		"longer name":                 {"Euthyrox", "Euthyrox N 50", false, false},
		"previous brand":              {"Letrox 50", "Euthyrox N 50", true, true},
		"previous strength":           {"Euthyrox N 75", "Euthyrox N 50", true, true},
		"brand of a generic":          {"Lewotyroksyna", "Euthyrox N 50", true, true},
		"another medicine is ignored": {"Letrox 50", "Metizol", true, false},
	} {
		t.Run(name, func(t *testing.T) {
			events := []treatments.Event{
				event(test.current, "start", start, "07:00"),
				event(test.stopped, "stop", stop, "Koniec"),
			}
			got, active := tabletOn(events, today)
			if active != test.active || got.Uncertain != test.uncertain {
				t.Fatalf("active %v, %+v", active, got)
			}
		})
	}
}

func TestPolishIngredients(t *testing.T) {
	const date = "2026-03-28"
	local := time.Date(2026, 3, 28, 12, 0, 0, 0, time.UTC)
	product := func(id int, name string, components ...Component) Supplement {
		p := &Plan{Anchor: date, A: &Dose{Servings: "1"}, Components: components}
		return Supplement{ID: id, Name: name, History: []Revision{{Change: Change{Action: "start", EffectiveOn: date, Plan: p}}}}
	}
	day := PreviewDay([]Supplement{
		product(1, "Magnez", Component{"Cytrynian magnezu", true, Quantity{"0.2", "g"}}),
		product(2, "Multi", Component{"Magnesium", true, Quantity{"100", "mg"}}, Component{"Cynk", true, Quantity{"15", "mg"}}),
	}, local)
	if day.Elemental["magnesium"] != (subtotal{"300", "300", false}) || day.Elemental["zinc"] != (subtotal{"15", "15", false}) {
		t.Fatal(day.Elemental)
	}
	if got := day.Products[0]; len(got.Minerals) != 0 || !slices.Equal(got.Components[0].Minerals, []string{"magnesium"}) {
		t.Fatal(got)
	}
	named := PreviewDay([]Supplement{
		product(1, "Żelazo i cynk"),
		product(2, "Cynk z witaminą C", Component{"Witamina C", false, Quantity{"500", "mg"}}),
		product(3, "Multi", Component{"Cynk + magnez", true, Quantity{"400", "mg"}}, Component{"Cynk", true, Quantity{"10", "mg"}}),
	}, local)
	if !slices.Equal(named.Products[0].Minerals, []string{"iron", "zinc"}) || !slices.Equal(named.Products[1].Minerals, []string{"zinc"}) {
		t.Fatal(named.Products)
	}
	if named.Elemental["zinc"] != (subtotal{"10", "10", true}) || named.Elemental["magnesium"] != (subtotal{Incomplete: true}) {
		t.Fatal(named.Elemental)
	}
}
