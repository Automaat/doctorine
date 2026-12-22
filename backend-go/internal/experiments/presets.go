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

func (p preset) exclusion(pref profile.Preferences) string {
	goal := func(name string) bool {
		return pref.Goals == nil || slices.Contains(pref.Goals, name)
	}
	switch {
	case p.Habit == "walk" && pref.Mobility == "seated":
		return "Walking is hidden because you chose seated movement."
	case p.Habit == "walk" && !goal("walking"):
		return "Walking is outside your selected goals."
	case p.Habit == "cycle" && pref.Mobility == "seated":
		return "Cycling is hidden because you chose seated movement."
	case p.Habit == "cycle" && !goal("endurance"):
		return "Cycling requires an endurance goal."
	case p.Habit == "cycle" && !slices.Contains(pref.Devices, "bike"):
		return "Cycling requires a bicycle in your equipment list."
	case p.Habit == "stretch" && !goal("mobility"):
		return "Seated stretches require a mobility goal."
	case p.Habit == "co2" && !slices.Contains(pref.Devices, "co2_monitor"):
		return "The CO₂ check requires a monitor in your equipment list."
	case p.Habit == "yogurt" && pref.Diet == "vegan":
		return "Dairy yogurt is outside your vegan diet."
	case p.Habit == "yogurt" && slices.Contains(pref.Exclusions, "dairy"):
		return "Yogurt is hidden because you excluded dairy."
	case p.Habit == "caffeine" && slices.Contains(pref.Exclusions, "caffeine"):
		return "Drink timing is hidden because you excluded caffeine."
	case p.Habit == "alcohol_free" && pref.Alcohol != "limit":
		return "This routine requires an explicit preference to limit intake."
	}
	return ""
}

type catalog struct {
	Available []preset `json:"available"`
	Excluded  []string `json:"excluded"`
}

func suggestions(pref profile.Preferences) catalog {
	result := catalog{Excluded: []string{}}
	for _, p := range presets {
		if reason := p.exclusion(pref); reason == "" {
			result.Available = append(result.Available, p)
		} else if p.Habit != "alcohol_free" {
			// Even an explanation would introduce an unwanted alcohol prompt.
			result.Excluded = append(result.Excluded, reason)
		}
	}
	return result
}
