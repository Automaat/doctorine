package treatments

import (
	"slices"
	"strings"
	"testing"
)

func TestEventDetails(t *testing.T) {
	date := "2024-02-29"
	d := Details{Name: "  Example  ", Kind: "change", EffectiveOn: &date, Instructions: "  First line\nSecond line  "}
	if detail := d.validate(); detail != "" || d.Name != "Example" || d.Instructions != "First line\nSecond line" {
		t.Fatalf("unexpected normalized details: %+v %s", d, detail)
	}
	for _, bad := range []string{"", " ", "2023-02-29", "0000-01-01", "2026-2-01", "2026-01-01T00:00:00Z", "2026-04-31"} {
		d.EffectiveOn = &bad
		if d.validate() == "" {
			t.Errorf("accepted invalid date %q", bad)
		}
	}
	d.EffectiveOn = nil
	for _, kind := range []string{"start", "change", "stop"} {
		d.Kind = kind
		if detail := d.validate(); detail != "" {
			t.Errorf("unknown date rejected for %s: %s", kind, detail)
		}
	}
	for _, change := range []func(*Details){
		func(d *Details) { d.Name = "  " },
		func(d *Details) { d.Name = strings.Repeat("ą", 201) },
		func(d *Details) { d.Kind = "recommend" },
		func(d *Details) { d.Instructions = " " },
		func(d *Details) { d.Instructions = strings.Repeat("x", 4001) },
		func(d *Details) { d.Instructions = "a\x00b" },
		func(d *Details) { d.DocumentID = new(int32) },
	} {
		invalid := d
		change(&invalid)
		if invalid.validate() == "" {
			t.Error("accepted invalid event")
		}
	}
}

func TestTimelineSelection(t *testing.T) {
	filter, ok := parseFilter("id=2&id=1&from=2024-02-29&to=2024-02-29")
	if !ok || !slices.Equal(filter.IDs, []int32{2, 1}) || *filter.From != "2024-02-29" || *filter.To != *filter.From {
		t.Fatalf("unexpected filter: %+v", filter)
	}
	for _, query := range []string{
		"id=", "id=0", "id=-1", "id=2147483648", "id=1&id=bad", "from=2025-02-29", "to=",
		"from=2025-01-01&to=2024-01-01", "to=2023-01-01&to=2024-01-01", "id=%XX", "ids=1",
	} {
		if _, ok := parseFilter(query); ok {
			t.Errorf("accepted invalid selection %q", query)
		}
	}
}
