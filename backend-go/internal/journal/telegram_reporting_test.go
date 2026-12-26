package journal

import (
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Automaat/doctorine/backend-go/internal/measurements"
)

func TestTelegramHistoricalProof(t *testing.T) {
	const nonce = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	for _, tc := range []struct{ id, key, want string }{
		{nonce, "energy", "menu"},
		{nonce + ".energy", "energy", "morning"},
		{nonce + ".interest", "interest", "daytime"},
		{nonce + ".overload", "overload", "evening"},
		{nonce + ".sleepiness", "sleepiness", "unknown"},
		{nonce + ".mood", "energy", "unknown"},
		{nonce + ".focus.extra", "focus", "unknown"},
		{"other.energy", "energy", "unknown"},
		{nonce, "mood", "unknown"},
	} {
		r := TelegramRating{ID: tc.id, Key: tc.key, ObservedAt: "2026-04-04T08:30:00+02:00"}
		r.classify()
		if r.Context != tc.want || (r.Prompt == nonce) != (tc.want != "menu" && tc.want != "unknown") {
			t.Errorf("%s %s: %+v", tc.id, tc.key, r)
		}
	}
}

func TestTelegramReportingHistory(t *testing.T) {
	ctx := t.Context()
	pool := telegramDB(t)
	bot, _, err := loadBot(telegramSettings())
	if err != nil {
		t.Fatal(err)
	}
	grant := func(scope Scope, rev int32, on bool, history string) {
		t.Helper()
		if err := change(ctx, pool, 1, Consent{Scope: scope, Granted: on, Revision: rev, History: history}); err != nil {
			t.Fatal(err)
		}
	}
	recording, reporting := Scope{"telegram", "journal"}, Scope{"telegram", "reporting"}
	grant(Scope{"doctorine", "journal"}, 1, true, "")
	grant(recording, 1, true, "")
	at := time.Date(2026, 1, 1, 23, 59, 0, 0, time.UTC)
	bot.now = func() time.Time { return at }
	answer := func(letter, kind, action string, received time.Time) {
		t.Helper()
		nonce := strings.Repeat(letter, 26)
		err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
			if err := lockOwner(ctx, tx, 1); err != nil {
				return err
			}
			s := telegramState{Status: "paired", prompt: nonce, lastUpdate: received, progress: progress{Kind: kind, EveningAt: at}}
			accepted, err := bot.apply(ctx, tx, &s, nonce+":"+action)
			if err == nil && !accepted {
				return ErrConflict
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	read := func(use TelegramUse, n int) []TelegramRating {
		t.Helper()
		var rows []TelegramRating
		err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
			var err error
			day := at.Truncate(24 * time.Hour)
			rows, err = ReadTelegramRatings(ctx, tx, 1, day, day, use)
			return err
		})
		if err != nil || len(rows) != n {
			t.Fatalf("expected %d, got %+v: %v", n, rows, err)
		}
		return rows
	}
	answer("A", "menu", "2", at)
	read(TelegramTimeline, 0)
	grant(reporting, 1, true, "new")
	answer("A", "menu", "2", at) // replay cannot move an answer into a new grant
	read(TelegramTimeline, 0)
	answer("B", "morning", "E3", at)
	answer("C", "daytime", "A4", at)
	answer("D", "evening", "A5", at.Add(5*time.Minute))
	answer("E", "menu", "4", at)
	answer("F", "quick", "meal", at)
	grant(reporting, 1, true, "new")
	read(TelegramTimeline, 4)
	rows := read(TelegramComparisons, 3)
	if rows[0].Context != "morning" || rows[1].Context != "daytime" || rows[0].Key != "sleepiness" || rows[1].Key != "sleepiness" ||
		rows[2].Context != "evening" || rows[2].ObservedAt != "2026-01-01T23:59:00.000000Z" || rows[2].ReceivedAt != "2026-01-02T00:04:00.000000Z" {
		t.Fatal(rows)
	}
	grant(reporting, 2, false, "")
	read(TelegramTimeline, 0)
	answer("G", "menu", "1", at)
	grant(reporting, 3, true, "new")
	read(TelegramTimeline, 0)
	grant(reporting, 4, true, "all")
	read(TelegramTimeline, 6)
	withdrawal := Entry{Source: "telegram", ClientID: strings.Repeat("B", 26) + ".sleepiness", Revision: 2, Withdrawn: true}
	for range 2 {
		if err := save(ctx, pool, 1, withdrawal); err != nil {
			t.Fatal(err)
		}
	}
	read(TelegramTimeline, 5)
	read(TelegramComparisons, 2)
	grant(Scope{"doctorine", "journal"}, 2, false, "")
	read(TelegramTimeline, 0)
}

func TestInterviewComparisonOrder(t *testing.T) {
	day := "2026-03-29"
	entries := map[string][]Entry{day: {{Source: "doctorine", Observation: Observation{
		Kind: "check_in", Provenance: Routine, Day: day, ObservedAt: day + "T01:30:00Z", Scores: map[string]int{"energy": 5},
	}}}}
	addInterviews(entries, []TelegramRating{{Day: day, ObservedAt: day + "T03:00:00+02:00", Key: "energy", Value: 2}})
	d := newComparisonDay(time.Date(2026, 3, 29, 0, 0, 0, 0, time.UTC))
	coverage := map[string]int{}
	d.addEntries(entries[day], coverage)
	if d.values["energy"].value != 2 || coverage["routine"] != 1 || coverage["telegram_interview"] != 1 || d.arms["clock"] {
		t.Fatal(d, coverage)
	}
}

func TestInterviewObservationBand(t *testing.T) {
	const day = "2026-01-05"
	tokyo, paris := 540, 60
	device := measurements.GarminContext{StartProvenance: "device", StartOffset: &tokyo}
	profile := measurements.GarminContext{StartProvenance: "profile", StartOffset: &paris}
	for _, tc := range []struct {
		name, journal string
		clocks        []measurements.GarminContext
		band          string
		change        bool
	}{
		{"later journal clock", "12:00:00+09:00", nil, "06–12", false},
		{"earlier journal clock", "07:00:00+09:00", nil, "06–12", false},
		{"device only", "", []measurements.GarminContext{device}, "06–12", false},
		{"same offset twice", "09:00:00+09:00", []measurements.GarminContext{device}, "06–12", false},
		{"profile ignored", "", []measurements.GarminContext{profile}, "", false},
		{"bot only", "", nil, "", false},
		{"observed change", "09:00:00+01:00", []measurements.GarminContext{device}, "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			days := comparisonFixture(1)
			d := &days[0]
			grouped := map[string][]Entry{}
			if tc.journal != "" {
				grouped[day] = []Entry{{Source: "doctorine", Observation: Observation{ObservedAt: day + "T" + tc.journal}}}
			}
			addInterviews(grouped, []TelegramRating{{Day: day, ObservedAt: day + "T00:00:00+01:00", Key: "energy", Value: 3}})
			d.applyTimeline(&TimelineDay{Clocks: tc.clocks})
			d.addEntries(grouped[day], map[string]int{})
			if d.values["energy"] != (dayValue{3, tc.band}) || d.arms["clock"] != tc.change {
				t.Fatal(d.values, d.arms)
			}
			if tc.journal == "" && tc.band == "" && d.offset != nil {
				t.Fatal("configured clock counted as observed")
			}
			q := ComparisonResult{ComparisonQuestion: ComparisonQuestion{Outcome: "energy"}, Lag: "same"}
			if _, ok := followUp(days, 0, q); ok != (tc.band != "") {
				t.Fatal("only a known band can be matched")
			}
		})
	}
}

func TestInterviewMissingOffsetsDoNotMatch(t *testing.T) {
	days := comparisonFixture(9)
	for i := range days {
		days[i].values["energy"] = dayValue{3, ""}
	}
	var q ComparisonResult
	q.beforeAfter(days, days[7].date)
	if q.EligibleDays == 0 || q.ObservedDays != 0 {
		t.Fatal(q)
	}
}
