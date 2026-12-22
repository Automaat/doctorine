package experiments

import (
	"strings"
	"testing"

	"github.com/Automaat/doctorine/backend-go/internal/profile"
)

func TestPresetPreferences(t *testing.T) {
	for _, tc := range []struct {
		name             string
		pref             profile.Preferences
		include, exclude []string
	}{
		{
			"unspecified",
			profile.Preferences{},
			[]string{"walk", "screens", "reading", "daylight", "wind_down", "ventilation"},
			[]string{"cycle", "co2", "alcohol_free"},
		},
		{
			"explicit none",
			profile.Preferences{Goals: []string{}, Devices: []string{}, Exclusions: []string{}},
			[]string{"ventilation", "yogurt", "caffeine"},
			[]string{"stretch", "walk", "cycle", "co2"},
		},
		{
			"movement overrides goals and equipment",
			profile.Preferences{
				Mobility: "seated", Goals: []string{"walking", "endurance", "mobility"}, Devices: []string{"bike"},
			},
			[]string{"stretch", "reading"},
			[]string{"walk", "cycle"},
		},
		{
			"goals and equipment",
			profile.Preferences{
				Goals: []string{"endurance"}, Devices: []string{"bike", "co2_monitor"}, Alcohol: "limit",
			},
			[]string{"cycle", "co2", "alcohol_free"},
			[]string{"walk", "stretch"},
		},
		{
			"exclusions override diet",
			profile.Preferences{
				Diet: "unrestricted", Exclusions: []string{"dairy", "caffeine"}, Alcohol: "abstinent",
			},
			[]string{"ventilation", "wind_down"},
			[]string{"yogurt", "caffeine", "alcohol_free"},
		},
		{
			"diet independent of exclusions",
			profile.Preferences{
				Diet: "vegan", Exclusions: []string{}, Goals: []string{"walking"}, Mobility: "low_impact", Devices: []string{"bike"},
			},
			[]string{"walk", "caffeine"},
			[]string{"yogurt", "cycle"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			seen := map[string]bool{}
			options := suggestions(tc.pref)
			for _, p := range options.Available {
				if seen[p.Habit] || strings.TrimSpace(p.Reason) == "" {
					t.Errorf("duplicate or unexplained option %+v", p)
				}
				if tc.pref.Alcohol == "abstinent" && strings.Contains(strings.ToLower(p.Habit+p.Reason), "alcohol") {
					t.Errorf("alcohol prompt for abstinent user: %+v", p)
				}
				seen[p.Habit] = true
			}
			for _, habit := range tc.include {
				if !seen[habit] {
					t.Errorf("missing %s", habit)
				}
			}
			for _, habit := range tc.exclude {
				if seen[habit] {
					t.Errorf("unexpected %s", habit)
				}
			}
			for _, reason := range options.Excluded {
				if strings.TrimSpace(reason) == "" || strings.Contains(strings.ToLower(reason), "alcohol") {
					t.Errorf("unexpected explanation: %q", reason)
				}
			}
		})
	}
}
