# Optional journal observations

Use the signed-in [journal](journal.md) with the existing Doctorine journal
grant. Each answer is optional. The short check-in offers energy, sleepiness
and mood before results. Open **More questions** for additional questions or
choose **Skip** to continue without saving. Skipping the entire form
creates no record. Individual omissions stay absent. Each scale names its
endpoints in words. Higher means more of the named attribute, or a better
mood or day. A 5 for difficulty means starting was very difficult.

Choose **Add entry → Body signals → Yawning** to record a moment on the selected
day. Save it alone or add boredom and sleepiness (1–5). This is a spontaneous
`yawning` entry with an optional `scores.sleepiness`. An omitted rating
stays unknown. The event never supplies a daily rating.

The day list groups simple check-ins by local hour, offset, time zone,
source and provenance. Routine check-ins stay separate. Each answer keeps
its time, actions and history. Repeated ratings are never averaged.

## Input for #497

Use current, non-withdrawn `journal.Entry` values for the signed-in owner.
Resolve the latest revision per owner, source and client ID before filtering
by day. A correction can move the observation to another day. Retain the
reported `day`, RFC 3339 `observed_at`, offset, optional `timezone` and
`ended_at`. Compare instants for elapsed time. Two IDs can describe two
events on the same day. A retry or a correction adds no independent event.

The additive fields below use source `doctorine` only. The session endpoint
accepts them under `entry` in the existing `POST /api/journal` envelope.
Device uploads, corrections of device entries and Telegram cannot set them.
No new consent, schedule, permission or automatic collection is introduced.
Sensitive ratings still require their separate grant.

- `provenance` is `routine` for a routine `check_in` or `spontaneous` for a
  voluntary event or unscheduled check-in. Absence means unknown. Keep these
  groups separate even if their kinds, sources or clock times coincide.
- The minimal daily inputs are the optional `scores.energy`,
  `scores.sleepiness` and `scores.mood` on a routine check-in. Use only the
  scores present. Low energy and sleepiness are independent. Retain the
  original 1–5 integers. Never invert one scale to fill another.
- Additional optional scores include `morning_rest` (subjective restfulness
  on waking), `interest` (general interest), `desire_to_act` (motivation to
  act), `initiation_difficulty` (difficulty getting started), `focus` and
  `overload`. Existing scales retain their meanings.
- `activity_attempt` on a check-in can stand alone without any scores.
  A check-in needs at least one explicit answer.

| `activity_attempt`  | Interpretation                    | `scores.pleasure`                             |
| ------------------- | --------------------------------- | --------------------------------------------- |
| `attempted`         | Activity started                  | Optional enjoyment after starting, 1–5        |
| `tried_not_started` | Tried but did not start           | Must be absent                                |
| `no_attempt`        | Opportunity available, no attempt | Must be absent                                |
| `no_opportunity`    | No opportunity                    | Must be absent                                |
| Omitted             | Unknown                           | Only the earlier general rating is compatible |

The existing **Activity started** answer uses `attempted`. Only this answer
allows `after_start_difficulty` (1–5, from no difficulty to very difficult).
Compare it with `scores.initiation_difficulty` from the same check-in only.
Neither enjoyment nor a separate later check-in establishes that pair.

On a check-in, `yawned`, `bored` and `uneasy` describe the moment of the
observation. Each is an independent optional boolean. False means an
explicit negative. An omitted answer stays unknown. A `yawning` entry
already records the event and can include `bored` and `scores.sleepiness`.
An `absorption` interval accepts `single_topic` to distinguish intense
absorption in one topic from absorption across several topics. Neither
focus nor duration supplies this answer. Evening emotions and signals
remain day-level reports. Morning anxiety refers to waking only.

An unmarked legacy check-in without provenance, attempt or `desire_to_act`
can carry general pleasure. Never count that score as confirmed enjoyment.
Neither omission nor inapplicability yields a zero, failed attempt or rating.
For example, the following complete check-in has no numeric observation.

```json
{
	"source": "doctorine",
	"client_id": "sample-daily",
	"revision": 1,
	"kind": "check_in",
	"observed_at": "2026-02-01T10:00:00+02:00",
	"provenance": "routine",
	"activity_attempt": "no_opportunity"
}
```

## Spontaneous events

These entries require `provenance: "spontaneous"` and use the existing
timestamp and interval rules. None accepts amounts. Only yawning accepts a score.

| Kind          | Observation                                                                                                           |
| ------------- | --------------------------------------------------------------------------------------------------------------------- |
| `sleepiness`  | Instant with `intensity` 1–5 only. Keep separate from routine sleepiness.                                             |
| `yawning`     | Instant with optional `scores.sleepiness` 1–5. Only an explicit rating counts toward spontaneous sleepiness coverage. |
| `social_load` | Social load, separate from the existing `sensory_load` event.                                                         |
| `absorption`  | Owner-confirmed period of intense absorption. Requires `ended_at`. Never derive this from focus or device activity.   |
| `rest`        | Rest period with required `ended_at`. Distinct from a nap and from morning restfulness.                               |

The last three support optional activity, intensity and recovery. Social load
can also have an end time. The existing `focus` and `sensory_load` kinds keep
their existing fields.

## Compatibility and rollback

The payload stays in `journal_entries.payload` JSONB. No migration or backfill
is needed. Prior clients can continue writing the original shapes. Corrections
still replace the entire observation. Edit extended records with a compatible
client to preserve the new fields. Withdrawal, revocation, export and account
erasure use the existing journal lifecycle.

To roll back, stop the new UI writes first and retain the compatible API
while clients have pending revisions. A previous API rejects the new fields
and kinds and cannot reliably compare their retries. Preserve the JSONB
history and avoid editing extended entries with older clients. Restore the
compatible API before retrying pending writes with the original IDs and
revisions.
