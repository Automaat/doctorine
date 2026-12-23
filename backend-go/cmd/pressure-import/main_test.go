package main

import (
	"encoding/json"
	"strings"
	"testing"
)

const (
	monitor         = "01234567-89ab-4cde-8012-3456789abcde"
	panel           = `{"resourceType":"Observation","id":"panel-one","meta":{"versionId":"1"},"status":"final","subject":{"reference":"Patient/synthetic"},"device":{"reference":"Device/cuff"},"effectiveDateTime":"2026-01-02T00:01:00+02:00","code":{"coding":[{"system":"http://loinc.org","code":"85354-9"}]},"component":[`
	sys             = `{"code":{"coding":[{"system":"http://loinc.org","code":"8480-6"}]},"valueQuantity":{"system":"http://unitsofmeasure.org","code":"mm[Hg]","value":121}}`
	dia             = `{"code":{"coding":[{"system":"http://loinc.org","code":"8462-4"}]},"valueQuantity":{"system":"http://unitsofmeasure.org","code":"mm[Hg]","value":81}}`
	pulse           = `{"code":{"coding":[{"system":"http://loinc.org","code":"8867-4"}]},"valueQuantity":{"system":"http://unitsofmeasure.org","code":"/min","value":69}}`
	observationLine = panel + dia + "," + sys + "," + pulse + "]}"
)

func TestConvertMonitorObservations(t *testing.T) {
	other := strings.Replace(observationLine, "panel-one", "panel-two", 1)
	raw, err := convert(strings.NewReader(strings.Join([]string{observationLine, other, observationLine}, "\n")), 1, 7, monitor)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"Patient", "synthetic", "panel-one", "Device", "cuff", "coding"} {
		if strings.Contains(string(raw), key) {
			t.Fatalf("unfiltered export field %s", key)
		}
	}
	var b request
	if err := json.Unmarshal(raw, &b); err != nil || b.Account != 1 || b.Cursor != 7 || len(b.Pressures) != 2 {
		t.Fatal("wrong batch", err)
	}
	first := b.Pressures[0]
	if !first.Valid() || first.ReadingID == b.Pressures[1].ReadingID || first.MonitorID != monitor ||
		first.Pulse == nil || *first.Pulse != 69 || first.Systolic == nil || *first.Systolic != 121 ||
		first.Diastolic == nil || *first.Diastolic != 81 || first.ObservedAt != "2026-01-02T00:01:00+02:00" {
		t.Fatal("lost reading identity or paired fields")
	}
	corrected := strings.NewReplacer(`"versionId":"1"`, `"versionId":"2"`, "final", "corrected", "121", "128").Replace(panel + sys + "," + dia + "]}")
	raw, err = convert(strings.NewReader(corrected), 1, 8, monitor)
	b = request{}
	if err != nil || json.Unmarshal(raw, &b) != nil || len(b.Pressures) != 1 {
		t.Fatal("correction failed", err)
	}
	p := b.Pressures[0]
	if p.ReadingID != first.ReadingID || p.Revision != 2 || p.Pulse != nil || p.Systolic == nil || *p.Systolic != 128 {
		t.Fatal("correction changed identity or retained pulse")
	}
}

func TestRejectAmbiguousMonitorExport(t *testing.T) {
	for name, input := range map[string]string{
		"conflicting unit label":   strings.Replace(observationLine, `"value":81`, `"unit":"kPa","value":81`, 1),
		"empty":                    "",
		"unavailable":              panel + sys + "]}",
		"partial pair across rows": panel + sys + "]}\n" + panel + dia + "]}",
		"repeated pressure":        panel + sys + "," + sys + "," + dia + "]}",
		"repeated pulse":           panel + sys + "," + dia + "," + pulse + "," + pulse + "]}",
		"wrong pressure unit":      strings.Replace(observationLine, "mm[Hg]", "kPa", 1),
		"wrong pulse unit":         strings.Replace(observationLine, "/min", "mm[Hg]", 1),
		"comparator":               strings.Replace(observationLine, `"value":81`, `"value":81,"comparator":"<"`, 1),
		"null":                     strings.Replace(observationLine, `"value":81`, `"value":null`, 1),
		"repeated key":             strings.Replace(observationLine, `"value":81`, `"value":81,"Value":82`, 1),
		"offset absent":            strings.Replace(observationLine, "+02:00", "", 1),
		"mixed patients":           observationLine + "\n" + strings.Replace(observationLine, "Patient/synthetic", "Patient/other", 1),
		"mixed monitors":           observationLine + "\n" + strings.Replace(observationLine, "Device/cuff", "Device/other", 1),
		"competing versions":       observationLine + "\n" + strings.Replace(observationLine, "121", "127", 1),
		"tentative":                strings.Replace(observationLine, "final", "preliminary", 1),
		"non-integer version":      strings.Replace(observationLine, `"versionId":"1"`, `"versionId":"a"`, 1),
		"unparseable tail":         observationLine + "\n{",
	} {
		if raw, err := convert(strings.NewReader(input), 1, 0, monitor); err == nil || raw != nil {
			t.Errorf("accepted %s", name)
		}
	}
}
