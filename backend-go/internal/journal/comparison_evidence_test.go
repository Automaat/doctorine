package journal

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

func TestComparisonRetainedEvidence(t *testing.T) {
	pool := telegramDB(t)
	ctx := t.Context()
	const at = "2026-10-25T02:25:00.123456+01:00"
	const date = "2026-10-25"
	_, err := pool.Exec(ctx, `INSERT INTO source_consents(owner_id,source,purpose,granted,revision,report_history)
 VALUES (1,'doctorine','journal',true,1,NULL),(1,'telegram','journal',true,1,NULL),(1,'telegram','reporting',true,1,'all')`)
	if err != nil {
		t.Fatal(err)
	}
	_, err = pool.Exec(ctx, `INSERT INTO journal_entries
 (owner_id,source,client_id,revision,observed_at,local_day,withdrawn,payload,telegram_context)
 SELECT 1,source,id,1,$1::text::timestamptz,$2::text::date,false,
 jsonb_build_object('source',source,'client_id',id,'revision',1,'day',$2::text,'observed_at',$1::text) || body::jsonb,slot
 FROM (VALUES
 ('doctorine','private-flags','{"kind":"check_in","provenance":"routine","yawned":false,"bored":false,"uneasy":false}',NULL),
 ('doctorine','private-evening','{"kind":"evening","provenance":"routine","evening":{"note":"private-text","signals":["racing"]}}',NULL),
 ('doctorine','private-dose','{"kind":"caffeine","amount":0,"unit":"mg","activity":"private-activity"}',NULL),
 ('doctorine','private-volume','{"kind":"caffeine","amount":200,"unit":"ml"}',NULL),
 ('device','00000000-0000-4000-8000-000000000001','{"kind":"check_in","scores":{"energy":2}}',NULL),
 ('telegram','private-prompt.energy','{"kind":"check_in","scores":{"energy":4}}','morning'),
 ('telegram','private-prompt.mood','{"kind":"check_in","scores":{"mood":3}}','morning'),
 ('telegram','private-menu','{"kind":"check_in","scores":{"energy":1}}','menu'),
 ('telegram','private-ambiguous.sleepiness','{"kind":"check_in","scores":{"sleepiness":4}}',NULL)
 ) AS evidence(source,id,body,slot)`, at, date)
	if err != nil {
		t.Fatal(err)
	}

	start := time.Date(2026, 10, 25, 0, 0, 0, 0, time.UTC)
	data := newComparisonData(start, start)
	opts := pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}
	err = pgx.BeginTxFunc(ctx, pool, opts, func(tx pgx.Tx) error {
		grants, err := comparisonGrants(ctx, tx, 1)
		if err != nil {
			return err
		}
		return data.readDays(ctx, tx, 1, start, start, false, grants)
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(data.interviews) != 2 || data.interviews[0].Prompt != "private-prompt" ||
		data.interviews[1].Prompt != data.interviews[0].Prompt || data.interviews[0].Key == data.interviews[1].Key {
		t.Fatal("expected one verified interview with two independent answers")
	}
	assertRetainedEntries(t, data.entries[date], at)
	report, err := json.Marshal(data.report)
	if err != nil || strings.Contains(string(report), "private-") {
		t.Fatal("internal evidence escaped into report")
	}
}

func assertRetainedEntries(t *testing.T, entries []Entry, at string) {
	t.Helper()
	var flags, evening, zero, volume, device bool
	for _, e := range entries {
		if e.Source == "telegram" || e.ObservedAt != at || e.ClientID != "" || e.Activity != "" {
			t.Fatal("unexpected source, clock or private context")
		}
		switch e.Kind {
		case "check_in":
			if e.Source == "device" {
				device = e.Scores["energy"] == 2
			} else {
				flags = e.Yawned != nil && !*e.Yawned && e.Bored != nil && !*e.Bored && e.Uneasy != nil && !*e.Uneasy
			}
		case "evening":
			evening = e.Evening != nil && e.Evening.Note == "" && len(e.Evening.Signals) == 1 && e.Evening.Signals[0] == "racing"
		case "caffeine":
			dose, known := e.CaffeineDoseMG()
			if e.Unit == "ml" {
				volume = !known && e.Amount != nil && *e.Amount == 200
			} else {
				zero = known && dose == 0
			}
		}
	}
	if len(entries) != 5 || !flags || !evening || !zero || !volume || !device {
		t.Fatal("the retained projection lost independent evidence")
	}
}
