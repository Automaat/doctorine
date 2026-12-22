package profile

import "testing"

func TestPreferences(t *testing.T) {
	for _, p := range []Preferences{
		{Alcohol: "sometimes"},
		{Diet: "other"},
		{Activity: "none"},
		{Mobility: "unknown"},
		{Exclusions: []string{"fish", "fish"}},
		{Goals: []string{"invalid"}},
		{Devices: []string{""}},
	} {
		if p.valid() {
			t.Fatalf("accepted invalid preferences %+v", p)
		}
	}
	for _, p := range []Preferences{
		{Alcohol: "no_preference"},
		{Diet: "unrestricted"},
		{Mobility: "unrestricted"},
		{Exclusions: []string{}},
		{Goals: []string{}},
		{Devices: []string{}},
	} {
		if !p.valid() || p.empty() {
			t.Fatalf("lost explicit answer %+v", p)
		}
	}
	if p := (Preferences{}); !p.valid() || !p.empty() {
		t.Fatal("zero value must represent an unset profile")
	}
}
