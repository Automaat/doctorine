# Measurement adapters

Use `measurements.NewStore(pool).Import(ctx, owner, source, samples, reports)`
from a trusted adapter. Resolve the owner from the authenticated user or an
owner-bound connection. Verify the provider profile before calling Import.
Use opaque local IDs for the source and profile. Never pass credentials,
provider payloads or personal names as IDs or quality labels.

- A source identifies a configured connection and profile. Pass its current
  positive priority on every call. Lower numbers win. The ID `manual` is reserved.
- Give each sample a stable ID unique within that source and profile, including
  a metric discriminator for multi-value records. Do not key by timestamp.
  Use the same nonempty `group_id` for all parts of one multi-value record.
- Use positive, increasing revisions per sample. An identical retry is safe.
  Different content at the same revision returns `ErrConflict` and rolls back
  the batch. A higher revision replaces the entire reading in both views.
  Older revisions stay in storage and cannot resurrect the previous date.
  To withdraw a reading, submit a higher revision of that sample with
  quality `retracted`. Both reading views omit it until a later revision
  supplies a valid reading.
- Supply absolute instants, an IANA timezone, the metric definition, unit and
  quality label. PostgreSQL stores instants at microsecond precision.
  The local day uses the start for sessions and the wake time for sleep.
  Both require an end after the start at microsecond precision.
  Use a room ID for room observations
  and leave it empty for the person. CO₂ requires a room and `ppm`.
- Send steps as `steps / daily_total / count` and weights as
  `weight / body_mass / kg`. Distinguish HRV definitions such as
  `hrv / rmssd / ms` and `hrv / sdnn / ms`.
- Report each attempted metric with its check time and one of `ok`, `missing`,
  `unsupported`, `denied` or `failed`. A status-only batch needs no samples.
  Use the adapter's local check time. Unknown states and future check times
  reject the batch with `ErrInvalid`. The newest check determines the state.
  Only `ok` advances the last success.
- Stop scheduling syncs, cancel pending retries and wait for every in-flight
  import for the disconnected profile to return before calling
  `DeleteSource(ctx, owner, sourceID, profile)`. This removes its revisions
  and health, preserving other profiles and manual records. A subsequent
  import registers the profile again.

## Authenticated reads

The API uses the authenticated owner, including for read-only access tokens.

- `GET /api/measurements?from=2026-03-01&to=2026-03-31` lists all current
  samples, including multiple weigh-ins. Both local dates are inclusive.
  Request at most 31 days at once.
- `GET /api/measurements/daily` takes the same dates. It selects one profile
  per day, metric, definition, unit and room. Ties use source ID then profile
  in ascending order. Steps and weight use the latest selected sample,
  breaking timestamp ties by ascending sample ID. Other series retain all
  selected samples and original intervals. No gaps are filled.
- Both reading endpoints accept an optional comma-separated metric filter,
  e.g. `&metrics=weight,sleep`. This also filters manual entries. Omit it
  for all metrics.
- `GET /api/measurements/health` lists reported states by source, profile and
  metric. `lag_seconds` is the elapsed time since the last successful check.
  It and `last_success` are null until the first success.

For blood pressure, use `List` or `GET /api/measurements` and group by
`(source_id, profile, group_id)` within the owner. Validate that the group
has both systolic and diastolic values before selecting a pair. Equal
timestamps or group IDs from different sources do not establish a pair.
The daily view selects each definition independently and cannot guarantee
that a complete group survives selection.

Manual weight entries have priority zero. Their date is exact, with
`observed_at: null` and no invented timezone. Notes stay in the weights API.
The upgrade assigns legacy rows only when exactly one account exists.
Otherwise the rows stay in `weight_entries` with a null owner, hidden from
all accounts until an operator verifies ownership and assigns them. Check for
same-day conflicts before assignment. A downgrade refuses duplicate dates.

### Garmin context

Both measurement reading endpoints include an optional `activity_category`
on Garmin `session` rows. The category comes from the owner's saved activity
context only when source, profile, group, local day and both instants match.
The field is absent for unknown categories and stale windows. For per-workout
[extended metrics](../garmin/README.md#optional-stress-recovery-and-training),
request the training metrics alongside `session`. Match their source, profile,
group, day, interval and timezone within the authenticated account. Each
metric has an independent revision. A day can have several workouts, even at
the same time.

`GET /api/measurements/garmin-context?from=2026-03-01&to=2026-03-31`
returns an array for the authenticated owner, ordered by day, start,
profile and group. Both dates are required and inclusive (1–31 days).
The result is empty when no context has been collected. See the
[worker opt-in](../garmin/README.md#optional-sleep-and-activity-clocks).

- Match `source_id` (`garmin-personal`), `profile` and `group_id` to
  measurement rows. `revision` identifies the last context change and can
  differ from the metric revision. `day` uses the profile's sleep wake
  date or workout start date, even if the device date differs.
- `kind` is `sleep` or `activity`. `category` is null for sleep and
  unrecognized activities. Supported values are `running`, `walking`,
  `cycling`, `swimming`, `hiking`, `strength_training`, `yoga`, `cardio`,
  `rowing`, `elliptical`, `skiing` and `multisport`.
- `started_at` and `ended_at` are UTC instants at measurement precision.
  Add `start_offset_minutes` and `end_offset_minutes` respectively to
  reconstruct each local clock. For example, 23:30 UTC with +345 minutes
  gives 05:15 on the next day. Use the UTC instants for elapsed time.
- `start_provenance` and `end_provenance` are independent. `device` means
  a matched provider pair, `profile` means a configured zone fallback,
  and `unknown` means a null offset. Zero is a valid offset.

## Watch and scale series

The [Garmin adapter](../garmin/README.md) uses source `garmin-personal`,
priority 10 and a distinct opaque profile. For other adapters, reuse a
definition only when its meaning matches. Use a higher priority number for
a secondary copy of the same readings. Select comparable series with
`Daily` and use `List` for alternative weigh-ins and provenance.

| Metric                 | Definition                 | Unit      | Local day     |
| ---------------------- | -------------------------- | --------- | ------------- |
| `weight`               | `body_mass`                | `kg`      | Weigh-in      |
| `bmi`                  | `body_mass_index`          | `kg/m2`   | Weigh-in      |
| `body_fat`             | `mass_fraction`            | `percent` | Weigh-in      |
| `body_water`           | `mass_fraction`            | `percent` | Weigh-in      |
| `skeletal_muscle_mass` | `garmin_index`             | `kg`      | Weigh-in      |
| `bone_mass`            | `garmin_index`             | `kg`      | Weigh-in      |
| `fat_mass`             | `from_weight_and_body_fat` | `kg`      | Weigh-in      |
| `fat_free_mass`        | `from_weight_and_body_fat` | `kg`      | Weigh-in      |
| `steps`                | `daily_total`              | `count`   | Summary date  |
| `sleep`                | `total`                    | `min`     | Wake date     |
| `session`              | `training_duration`        | `min`     | Session start |
| `resting_heart_rate`   | `daily_resting`            | `bpm`     | Summary date  |
| `hrv`                  | `garmin_overnight_average` | `ms`      | Summary date  |
| `stress`               | `garmin_daily_average`     | `score`   | Summary date  |
| `body_battery`         | `garmin_at_wake`           | `score`   | Summary date  |

Group Index samples by `(source_id, profile, group_id)` in the authenticated
owner's raw readings. The daily view keeps Garmin composition even when a
manual weight wins. Fat and fat-free mass have quality `derived` and use
the original Garmin weight. See [Index body composition](../garmin/README.md#index-body-composition)
for the formulas and input checks.

Use the sleep interval for room alignment and its measured value for
duration. Awake time can make these differ. Keep the Garmin HRV average
separate from SDNN and RMSSD. Missing data has no sample.
See the [Garmin watch mappings](../garmin/README.md#watch-metrics) for sleep
scores, awakenings, overnight averages, daily activity and Body Battery extrema.

[Health Auto Export](../healthexport/README.md) uses priority 20. Weight,
daily steps and total sleep share the series above. Its sleep day follows
the local wake time. Apple Exercise Time (`activity / exercise / min`) and
active energy (`active_energy / daily_total / kcal`) are daily totals.
Garmin training sessions remain separate. Phone HRV is unsupported. Phone pressure readings
use the complete individual pairs below.

## Blood pressure

[Local FHIR monitor exports](../../../docs/device-sync.md#local-blood-pressure-monitor-export)
use a separate device grant. The measurement store expands only the latest
complete revision from `sync_pressures` into samples for interactive sessions.
Source `fhir-monitor` uses the local monitor UUID as its profile, priority 30
and the observation's fixed UTC offset for the local day. Correct or withdraw
these groups through sync. Existing provider sample imports follow below.

Import each individual reading under its own stable `group_id`. Use a separate
sample ID per component. All components use `metric: blood_pressure` with
the same instant, timezone, session and quality. Leave room and end time empty.

| Definition  | Unit   | Required for a pair |
| ----------- | ------ | ------------------- |
| `systolic`  | `mmHg` | Yes                 |
| `diastolic` | `mmHg` | Yes                 |
| `pulse`     | `bpm`  | No                  |

- Send positive values below 1000. Use `quality: measured` for individual
  readings. Use `device_average` and a separate group ID for a device
  aggregate. Preserve the underlying readings.
- Set the same optional `session_id` on all readings in a session. Choose
  a unique ID per session within a source and profile, even across midnight.
  Leave it empty for a standalone reading.
- Incomplete imports remain in `List` for repair. Missing, ambiguous or
  inconsistent pairs never enter pressure history. Correct an imported
  component through its sample revision. Remove a disconnected profile with
  `DeleteSource`.

Use `Store.Pressure(ctx, owner, from, to)` with UTC calendar dates or
`GET /api/blood-pressure?from=2026-03-01&to=2026-03-31` (1–31 local days).
The response contains the following fields.

- `readings` lists complete pairs newest first with source, profile, group,
  optional session, time, local day, pressures in mmHg, optional pulse in bpm,
  `device_average` and `included`. Device averages appear only in history.
- `summary` uses all individual pairs marked `included`. For each local day
  the lowest priority number wins among profiles with complete individual
  pairs. Ties use ascending source ID then profile. Manual entries have
  priority zero. `count` counts pairs, `days` counts distinct local dates
  and `period_days` covers the requested interval. `mean_systolic` and
  `mean_diastolic` are arithmetic means rounded to one decimal place,
  or null without contributing pairs.
- `sessions` uses the same summary fields for each named session with
  individual pairs in range. Each source and profile has separate sessions
  containing all of its own individual pairs, regardless of daily priority.

Create a manual pair with `POST /api/blood-pressure`. The response contains
the new `group_id`. Replace a manual pair using the same body with
`PATCH /api/blood-pressure/{group_id}` or delete it with
`DELETE /api/blood-pressure/{group_id}`. Only the signed-in owner's manual
entries can be changed. Omit pulse or use null to clear it.

```json
{
	"observed_at": "2026-03-01T22:58:00Z",
	"timezone": "Europe/Warsaw",
	"session_id": "session-1",
	"systolic": 120,
	"diastolic": 80,
	"unit": "mmHg",
	"pulse": 72
}
```

## Local verification

Point `DOCTORINE_TEST_DATABASE_URL` at a disposable local PostgreSQL database.
From `backend-go`, run `go test -count=1 ./internal/db ./internal/measurements`.
The tests use synthetic accounts and a separate schema per upgrade scenario.
