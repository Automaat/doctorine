package journal

import (
	"fmt"
	"strings"
	"testing"
)

func TestPressureSyncSchema(t *testing.T) {
	const prefix = `{"account_id":1,"cursor":0,"pressures":[`
	const identity = `"monitor_id":"01234567-89ab-4cde-8012-3456789abcde","reading_id":"0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef","revision":1`
	const row = `{` + identity + `,"observed_at":"2026-01-02T00:00:00Z","systolic_mmhg":120,"diastolic_mmhg":81,"pulse_bpm":70}`
	if !validBatch(t, prefix+row+"]}") || !validBatch(t, prefix+strings.Replace(row, `,"pulse_bpm":70`, "", 1)+"]}") {
		t.Fatal("valid pressure group rejected")
	}
	for _, bad := range []string{
		row + "," + row,
		strings.Replace(row, `"systolic_mmhg":120,`, "", 1),
		strings.Replace(row, `"diastolic_mmhg":81,`, "", 1),
		strings.Replace(row, `"diastolic_mmhg":81`, `"diastolic_mmhg":81,"Diastolic_mmhg":82`, 1),
		strings.Replace(row, `"diastolic_mmhg":81`, `"diastolic_mmhg":81,"dia\u017ftolic_mmhg":82`, 1),
		strings.Replace(row, "diastolic_mmhg", "diastolic_kpa", 1),
		strings.Replace(row, "pulse_bpm", "pulse", 1),
		strings.Replace(row, `"pulse_bpm":70`, `"pulse_bpm":null`, 1),
		strings.Replace(row, `"pulse_bpm":70`, `"pulse_bpm":0`, 1),
		strings.Replace(row, `"systolic_mmhg":120`, `"systolic_mmhg":1000`, 1),
		strings.Replace(row, "Z", "+14:01", 1),
		strings.Replace(row, "Z", "-00:00", 1),
		strings.Replace(row, "monitor_id", "source", 1),
		strings.Replace(row, "01234567-89ab", "invalid", 1),
		strings.Replace(row, `"revision":1`, `"revision":1,"withdrawn":true`, 1),
	} {
		if validBatch(t, prefix+bad+"]}") {
			t.Errorf("accepted malformed group %s", bad)
		}
	}
	rows := make([]string, 100)
	for i := range rows {
		rows[i] = strings.Replace(row, "01234567-", fmt.Sprintf("%08x-", i), 1)
	}
	full := prefix + strings.Join(rows, ",") + "]"
	if !validBatch(t, full+"}") || validBatch(t, full+`,"aggregates":[{"family":"music","day":"2026-01-02","offset_minutes":0,"revision":1,"coverage":"partial","values":{"plays":1}}]}`) ||
		validBatch(t, full+strings.Repeat(" ", 64<<10)+"}") {
		t.Fatal("incorrect mixed batch count or byte limit")
	}
}
