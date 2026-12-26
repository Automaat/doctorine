# Travel and daily context

Open **Journal → Travel and days**. Select the first day of a week
to review, or navigate by seven local dates. The timeline only reads saved
data. It never requests device location or contacts a provider.

## Record a period

1. Under **Settings → Consents**, turn on **Journal entries** to
   write manual periods. [Garmin clock evidence](../backend-go/internal/garmin/README.md#optional-sleep-and-activity-clocks)
   has a separate, optional grant and worker setting. Both start off.
2. Choose **Add period** and pick workday, weekend, leave, home, away or
   travel. Enter each local date, time and UTC offset. Enter separate periods
   for overlaps. A missing last date means a single day except for travel.
3. For travel, tick **I confirm this trip** after checking the dates. Omit the return
   for an open trip. Use **Correct** when you return or need to fix a label
   or offset. **Week after return** opens the next seven dates.
4. **Withdraw** removes a period and its recovery markers from current views.
   Revoking consent stops new writes and corrections. It preserves withdrawal,
   history and export. Account deletion removes all revisions and source data.

The label applies to both endpoint dates and intervening dates. The return
date uses the last timestamp's own offset, including when that date precedes
the departure date. The timeline does not reconstruct the route, intermediate
clock changes or how much time you spent on a day. It never creates a trip
from clocks, a weekend, a calendar event or presence.

## Session API

Follow the [journal contract](journal.md#session-api) for authentication,
consent, idempotent retries, revision conflicts and withdrawal. POST this
synthetic example to `/api/journal` only after the owner's confirmation.

```json
{
	"account_id": 1,
	"entry": {
		"source": "doctorine",
		"client_id": "period-1",
		"revision": 1,
		"kind": "context",
		"context": "travel",
		"confirmed": true,
		"observed_at": "2026-01-30T23:00:00-03:30",
		"ended_at": "2026-02-02T00:15:00+05:45"
	}
}
```

Only `travel` requires and accepts positive confirmation. Other labels are
`workday`, `weekend`, `leave`, `home` and `away`. Omit free text, named zones,
scores, amounts and location fields. End must follow start in absolute time.
A correction replaces the whole period. Use the same ID and next revision.
The journal lists these entries on the start date.

`GET /api/journal/timeline?from=2026-02-01&to=2026-02-07` covers 1–31
inclusive dates. The private session response contains `periods` (current
journal entries overlapping the range or supplying a recovery marker) and
`days` in ascending order. Empty collections within a day can be null.
The client checks `account_id` against the signed-in account before display.
The same owner snapshot supplies `journal_enabled` and `telegram_reporting`.
The latter requires both journal grants plus the Telegram reporting grant.
Only when all three grants are active does `telegram_history` return
`all` or `new`. For `new`, the timeline and coverage include only answers
under the current reporting grant. The notice depends on the grant alone
and reveals neither the presence nor the number of earlier answers.
With journal consent off, the timeline omits ratings and changes. Owners
can still review and withdraw periods.

- `day` is a local date. `labels` contains distinct manual labels only.
  `conflicts` flags competing schedule or presence labels, contradictory
  device offsets at the same instant, or a stale measurement pairing.
  Manual labels remain visible together until corrected.
- `after_return` lists days 1–7 after each recorded return. Multiple windows
  can overlap. Compare the observed series and self-reported recovery.
  No score, trend or health conclusion is inferred.
- `ratings` contains the journal source, original timestamp and available
  mood, energy, sleepiness or event recovery scores. The optional
  `provenance` records routine and spontaneous observations. With [Telegram reporting](journal.md#consent),
  the timeline also shows authorized Telegram ratings. Each has a
  `telegram_context` of `morning`, `daytime`, `evening`, `menu` or `unknown`
  and a `received_at` timestamp when captured. Additional scales use `score`
  and `value`. The timeline omits private notes. Coverage counts dates with at least one observation for
  each category. A missing value stays unknown.
- `clocks` preserves [both Garmin endpoints](../backend-go/internal/measurements/README.md#garmin-context),
  including exact minutes, independent provenance, source, profile, group,
  revision and original profile date. `clock_status` reports the best anchor
  on the date (`device`, `profile`, `unknown`), `stale` for evidence only on
  the previous date or `absent` for neither. Earlier clocks never carry forward.
- `readings` includes sleep, sessions, daily activity, steps and HRV.
  Match source, profile, group and both instants before using the wake offset
  for sleep or start offset for activity. Keep the measured duration.
  Missing, unknown or mismatched clocks keep the source date, as do daily
  summaries. See `original_day` and `alignment` on each reading. Preferred
  sources are selected per aligned date, metric, definition and unit.
  For overlapping sleep intervals with the same definition and unit, the
  preferred source wins before date filtering, even across a clock change.
  Separate HRV definitions and activities remain distinct.

## Within-day ratings

Open **Within-day ratings** on the timeline for energy, mood and sleepiness.
Each local date shows separate observations in instant order, even during
a repeated hour. Times retain their recorded offset. The Telegram clock
comes from the bot configuration. Neither an offset nor a time of day
establishes a location or an interview slot. The callback receipt is
separate from the journal time.

The optional `changes` map contains the last minus the first routine score
for each measure on that date. Only explicitly routine journal entries
and verified Telegram interviews qualify. A difference needs distinct
instants and agreement among any scores tied at each endpoint. An unchanged
score gives zero. Missing endpoints, conflicting ties and single observations
leave the key absent. No score fills a gap between observations.

Telegram ratings keep their bot date and original timestamp. The timeline
checks offsets from current manual and device ratings (including focus),
meals and naps. With Garmin context consent, each device-recorded sleep
endpoint also supplies an offset on its own local date. Profile times do
not count. These additional clocks add no ratings or coverage.

When the offsets agree, the timeline omits a change if its endpoints fall
on different local dates. For example, 09:00 at UTC+09 and 17:00 at UTC+01
on the same recorded date span midnight at UTC+09. Without a consistent
offset, the timeline uses the recorded date and makes no assumption about
the owner's location. This check affects only `changes`. It never moves
observations or alters the comparisons API.

Individual Telegram actions, spontaneous ratings, device entries and
unknown historical context stay visible as observations. They count toward
days with data, separately from eligibility for change. A sleepiness event
supplies its explicit intensity. Yawning supplies sleepiness only when
separately rated. A generic event intensity, recovery or overall day
score never substitutes for energy, mood or sleepiness.

For comparisons use `journal.ReadRatingAccess` and
`journal.ReadTelegramRatings` with `TelegramComparisons` for the same owner
inside one read-only repeatable-read transaction. Recheck access for each
new report. An effective grant can return no rows under its history choice.
Keep event identifiers and prompt keys internal to that snapshot.

## Optional aggregate adapter

The registered server uses Home Assistant presence only with the current
presence grant. The timeline reads saved points in the same snapshot as the
manual periods. Each series has its own home, away and gap seconds for the
local date in the saved time zone. Unknown endpoints and intervals over
15 minutes contribute no coverage. Series can overlap. Never add them or
read a gap as absence. These observations cannot mark travel, move a return
date or override a manual period. Revoke presence and reload to hide them.

Other integrations can implement `journal.AggregateAdapter.Signals(ctx, tx, owner,
from, to)` using the provided read-only transaction and authenticated owner.
Read only authorized local aggregates. Apply the source's consent and erasure
rules. Return no signals for missing or revoked sources. Never fetch remote
data or pass through identifiers, coordinates, locations or free text.
Propagate storage errors so the timeline shows unavailable data.

A synthetic `signals` item looks like
`{"source":"summary","day":"2026-02-02","as_of":"2026-02-01","label":"away"}`.
Use a fixed source key, target date, last evidence date and a schedule or
presence label. Older evidence displays as stale. Only same-day suggestions
participate in conflicts. Future dates relative to the target, travel labels
and unsupported labels are discarded. No signal updates a journal entry.
Go consumers can call `journal.ReadTimeline` with a repeatable-read snapshot,
the authenticated owner, UTC calendar dates and a nil or approved adapter.

## Rollback

This change uses schema 029 without a migration. Revoke the relevant grants
to stop collection. Before reverting application code, pause writers and
preserve the current database, configuration and uploads together. Older
journal clients cannot edit context periods safely. Keep journal writes
disabled on those clients until the compatible release is restored. Preserve
`journal_entries.jsonl`, consent and Garmin history in protected account
exports. Verify owner isolation, deletions and revocations before resuming.
Avoid downgrading the schema or restoring grants from older backups.
