package experiments

import (
	"slices"

	"github.com/Automaat/doctorine/backend-go/internal/profile"
)

type preset struct {
	Habit  string `json:"habit"`
	Reason string `json:"reason"`
}

var presets = []preset{
	{"walk", "A short, low-impact walk needs no equipment."},
	{"screens", "Changes only the timing of your screen use."},
	{"reading", "A quiet routine you can do seated."},
	{"daylight", "Time outdoors can be spent sitting down."},
	{"wind_down", "Keeps your evening routine the same and changes when it starts."},
	{"ventilation", "A bedroom routine that needs no monitor."},
	{"co2", "Uses the CO₂ monitor you listed to check your bedroom."},
	{"cycle", "Uses your bicycle for a short endurance activity."},
	{"stretch", "A seated mobility routine needs no equipment."},
	{"yogurt", "Changes the timing of a usual dairy snack."},
	{"caffeine", "Changes the timing of caffeine you already consume."},
	{"alcohol_free", "Fits your preference to limit alcohol."},
}

func findPreset(habit string) (preset, bool) {
	for _, p := range presets {
		if p.Habit == habit {
			return p, true
		}
	}
	return preset{}, false
}

func (p preset) matches(pref profile.Preferences) bool {
	goal := func(name string) bool {
		return pref.Goals == nil || slices.Contains(pref.Goals, name)
	}
	switch p.Habit {
	case "walk":
		return pref.Mobility != "seated" && goal("walking")
	case "cycle":
		return pref.Mobility != "seated" && goal("endurance") && slices.Contains(pref.Devices, "bike")
	case "stretch":
		return goal("mobility")
	case "co2":
		return slices.Contains(pref.Devices, "co2_monitor")
	case "yogurt":
		return pref.Diet != "vegan" && !slices.Contains(pref.Exclusions, "dairy")
	case "caffeine":
		return !slices.Contains(pref.Exclusions, "caffeine")
	case "alcohol_free":
		return pref.Alcohol == "limit"
	default:
		return true
	}
}

func suggestions(pref profile.Preferences) []preset {
	var matches []preset
	for _, p := range presets {
		if p.matches(pref) {
			matches = append(matches, p)
		}
	}
	return matches
}
