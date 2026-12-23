# Garmin Connect Personal API

This optional worker supports one person's own noncommercial account per
installation. It is off by default. The API server never starts the worker
or accepts Garmin credentials over HTTP. See Garmin's [Personal API FAQ](https://developer.garmin.com/gc-developer-program/personal/personal-faq/),
[OpenAPI schema](https://developer.garmin.com/gc-developer-program/personal/swagger-docs/)
and [token client](https://github.com/garmin/connect-personal-api-python/blob/main/src/garmin_personal_api/auth.py).

## Local verification

From `backend-go`, run `go test -race -count=1 ./internal/garmin`. Tests use
synthetic records and route all provider requests to a loopback fake server.
No key, Garmin account or running Doctorine service is needed. To include
transaction and concurrency tests, set `DOCTORINE_TEST_DATABASE_URL` to an
empty disposable local PostgreSQL database and run
`go test -race -count=1 ./internal/garmin ./internal/measurements ./internal/db`.
These tests apply migrations, insert synthetic users and exercise duplicate
imports, throttling, revocation and deletion during a blocked request.

## Operator configuration

Use the backend image's `api` binary in a separate worker process. Apply
the normal backend migrations first. Supply these variables only to the
worker using your private environment or secret manager.

| Variable                            | Value                                                                                                 |
| ----------------------------------- | ----------------------------------------------------------------------------------------------------- |
| `DOCTORINE_MODE`                    | Exactly `personal`. Commercial and unset modes disable all remote operations.                         |
| `DOCTORINE_GARMIN_OWNER_ID`         | Existing Doctorine user ID. Check it against the intended account before connecting.                  |
| `DOCTORINE_GARMIN_PROFILE_ID`       | Positive Garmin profile ID, such as the `userProfileId` of your daily summary.                        |
| `DOCTORINE_GARMIN_DISPLAY_NAME`     | Exact `displayName` returned by your Garmin profile settings.                                         |
| `DOCTORINE_GARMIN_TIMEZONE`         | Matching IANA `timeZone`, e.g. `Europe/Warsaw`.                                                       |
| `DOCTORINE_GARMIN_SCOPES`           | Comma-separated subset of `daily,sleep,activities,hrv,weight`. Only these data endpoints are queried. |
| `DOCTORINE_GARMIN_API_KEY`          | Personal API key from Garmin Connect Web. Keep it out of arguments, logs and source control.          |
| `DOCTORINE_GARMIN_KEY_EXPIRES_AT`   | Key expiry as an RFC 3339 instant with offset.                                                        |
| `DOCTORINE_GARMIN_CONTEXT_ENABLED`  | Worker only. Boolean, off by default. Enables candidate clocks for `sleep` or `activities`.           |
| `DOCTORINE_GARMIN_EXTENDED_ENABLED` | Worker only. Boolean, off by default. Enables optional metrics for `daily` or `activities`.           |
| `DATABASE_URL`                      | Required for every command except the database-free [preview cases](#preview-and-consent) below.      |

1. `api garmin preview` verifies the profile and prints 30-day counts, skipped
   rows, metric states and a key expiry warning. It contacts Garmin without
   writing to the database. Verify the owner and coverage before connecting.
2. `api garmin connect` enables the connection and requests the initial 30
   local dates including today. A second connect on an enabled connection
   honors the existing schedule.
3. Keep `api garmin run` running. Every 12 hours it repairs the latest seven
   dates. Alternatively, a scheduler can invoke `api garmin sync` regularly
   to process a single due run. Both use the same persistent due time.
   Failed requests keep the pending window. A 429 defers work according to
   `Retry-After` or 15 minutes by default. Other transient failures retry
   after 15 minutes. No partial fetch is committed on these failures.
4. The worker warns on standard output during the last week of key validity.
   Tokens stay in memory, renew after 23 hours and retry once on a 401.
   Expired keys, revoked access and profile check failures disable syncing.
   Stop the worker, replace the key and expiry, preview, reconnect and restart.
   Use the history command below for older dates on an enabled connection.
5. `api garmin disconnect` stops imports and retains history. Stop the worker
   process and revoke the key in Garmin Connect Web to remove external access.
   `api garmin delete` stops imports and removes this profile's local readings,
   revisions, health and connection state. Both local operations need only the
   database, owner ID and profile ID. They wait for any active sync, invalidate
   pending retries and leave other sources alone.

## Preview and consent

`api garmin preview` verifies the configured Garmin profile and fetches the
usual 30 days. It writes no readings, context or schedule. Both flags belong
only on the personal worker. Omitted or `false` means off. The selected
scopes determine which flags take effect.

| Context flag | Extended flag | Configured scopes                | Preview database and consent check               |
| ------------ | ------------- | -------------------------------- | ------------------------------------------------ |
| Off          | Off           | Any                              | None                                             |
| On           | Off           | Any                              | None                                             |
| Either       | On            | Neither `daily` nor `activities` | None                                             |
| Off          | On            | `daily` or `activities` or both  | `DATABASE_URL` and the extended grant check      |
| On           | On            | `daily` or `activities` or both  | `DATABASE_URL` and the extended grant check only |

When required, a missing `DATABASE_URL` stops preview before the fetch.
After a successful fetch, the worker checks `garmin-personal/extended` for
the configured owner in a transaction. A missing or revoked grant omits
extended counts and metric states. A database error fails preview.

Ordinary metric counts and states do not require either optional grant.
With the context flag on and `sleep` or `activities` selected, preview also
reports `contexts`, the count of candidate windows, even when zero. It never
checks `garmin-personal/context` or prints window details, including when
both flags are on and the extended grant is absent. Otherwise it omits
`contexts`.

History preview (without `--apply`) always requires the database and an
enabled connection. Like history apply and scheduled sync, it checks the
owner's context grant for candidate windows and the extended grant for
enabled daily or activity metrics after fetching. Each grant controls only
its own data. Weight-only history uses neither grant.

## Backfill history or recover missed weigh-ins

Run these commands in the configured worker environment with the existing
connection enabled. Leave regular sync running. Both dates are inclusive
in the configured time zone and must be today or earlier. Set the first
weight date to the earliest date you want to recover. The examples preview
three years of scale data and 365 days of watch data.

```sh
api garmin history --scope weight --from 2022-01-01 --to 2024-12-31
api garmin history --scope watch --from 2023-01-01 --to 2023-12-31
```

Preview contacts Garmin and reads the database. Check each JSON line for the
date range, metric states, valid sample counts, skipped records and proposed
sample changes. A gap alone leaves existing samples unchanged. Corrections can
invalidate related readings as described below. Weight includes the configured
scale metrics. Watch includes every
configured scope except weight. An empty selection or unknown scope fails.

To apply the same windows and then verify them, run

```sh
api garmin history --scope weight --from 2022-01-01 --to 2024-12-31 --apply
api garmin history --scope watch --from 2023-01-01 --to 2023-12-31 --apply
api garmin history --scope weight --from 2022-01-01 --to 2024-12-31
api garmin history --scope watch --from 2023-01-01 --to 2023-12-31
```

With unchanged provider data, each verification line should show
`"changes":0`. Weight chunks cover at most 364 local dates and watch chunks
at most 31. Requests start at least 250 ms apart. Each successful chunk
commits independently. History leaves the schedule, pending initial sync,
connection settings and health reports alone.

On failure the command exits nonzero. Keep the original scope and end date.
Wait until `retry_at` (UTC) after throttling. Check the worker configuration
on identity or access errors. If regular sync or another import advanced the
revision during a fetch, retry the interrupted chunk. For a watch failure
with `"restart_from":"2023-02-01"`, preview and resume with

```sh
api garmin history --scope watch --from 2023-02-01 --to 2023-12-31
api garmin history --scope watch --from 2023-02-01 --to 2023-12-31 --apply
```

If interrupted without a restart line, repeat the original window. Replaying
unchanged samples adds no revisions. Do not disconnect or delete for repair.

## Optional sleep and activity clocks

Apply migration 024 after journal migration 023. In Doctorine, the owner
must grant **Garmin · Sleep and activity clocks** under **Journal → Consent
settings** (`garmin-personal/context`). No journal entry grant is needed. Set
`DOCTORINE_GARMIN_CONTEXT_ENABLED=true` only on the personal worker and
restart it. Omission or `false` keeps metric-only imports. The worker uses
the configured `sleep` and `activities` scopes, profile checks and schedule.
No new scope, endpoint request or reconnect is needed. [Standalone preview](#preview-and-consent)
counts candidate windows. History and scheduled sync exclude those windows
when clock consent is absent or revoked, leaving metric imports running.
Use `history --scope watch` with the usual inclusive dates for older records.
History reports `context_changes` separately and includes it in `changes`.
An unchanged replay reports zero changes.

The worker pairs each sleep start and end timestamp in GMT with the
corresponding local timestamp. For activities it compares `startTimeLocal`
with `beginTimestamp` or `startTimeGMT`, and `endTimeLocal` with `endTimeGMT`.
A conflicting pair of absolute starts leaves the start offset unknown,
including subsecond differences. The worker keeps the original instant
without rounding it to manufacture a match. Both `multisport` and
`multi_sport` activity keys map to the `multisport` category.
Without an absolute activity end, the original session calculation still
uses duration. A local end alone cannot establish a device offset.

Local clock inputs can be epoch milliseconds representing wall time,
date and time separated by a space or `T`, or RFC 3339 with an explicit
offset that resolves to the same instant. Each offset must be a whole
number of minutes between −720 and +840. The two offsets can differ,
including across a clock change. Missing local fields use the profile
offset at each instant. Malformed or inconsistent fields remain unknown.
An offset does not identify a destination, time zone or travel event.
No coordinates, routes, activity names or raw payloads are saved.

The [context read](../measurements/README.md#garmin-context) shows the
latest collected version for each group. A missing row in a later fetch
leaves its stored version alone. Corrections replace that group's context
under the same revision lock used for metrics. Context-only changes leave
metric revisions, profile days and source priority alone.

To stop collection, revoke the grant or set the flag to `false` and restart
the worker. Existing context remains readable and is included in account
exports as `garmin_context.jsonl`. Disconnect retains history. Garmin
delete removes the profile's context **and metrics**. Account erasure
removes the owner's data. For a database rollback, first restore the
previous API and worker versions. Downgrading migration 024 drops all
stored Garmin context and leaves measurement tables intact.

## Optional stress, recovery and training

The existing imports already cover average daily and sleep stress, Body
Battery at wake and daily extremes, resting heart rate, overnight HRV,
sleep, daily activity and intensity, and session duration. Workout categories
come from the separate [clock option](#optional-sleep-and-activity-clocks).
The extension adds these fields from the Personal API
[OpenAPI schema](https://developer.garmin.com/gc-developer-program/personal/swagger-docs/).

| Scope      | Field                     | Metric                      | Definition               | Unit   |
| ---------- | ------------------------- | --------------------------- | ------------------------ | ------ |
| daily      | `maxStressLevel`          | `stress_max`                | `garmin_daily_max`       | score  |
| daily      | `stressDuration`          | `stress_time`               | `daily_total`            | min    |
| daily      | `restStressDuration`      | `stress_rest`               | `daily_total`            | min    |
| daily      | `bodyBatteryChargedValue` | `body_battery_charged`      | `daily_total`            | points |
| daily      | `bodyBatteryDrainedValue` | `body_battery_drained`      | `daily_total`            | points |
| activities | `movingDuration`          | `training_moving`           | `moving_duration`        | min    |
| activities | `elapsedDuration`         | `training_elapsed`          | `elapsed_duration`       | min    |
| activities | `aerobicTrainingEffect`   | `training_aerobic_effect`   | `garmin_training_effect` | score  |
| activities | `anaerobicTrainingEffect` | `training_anaerobic_effect` | `garmin_training_effect` | score  |

1. With migrations 023 and 024 applied, the owner grants **Garmin · Stress,
   recovery and training** in **Journal → Consent settings**
   (`garmin-personal/extended`). This needs no journal or clock grant.
2. Set `DOCTORINE_GARMIN_EXTENDED_ENABLED=true` on the personal worker only
   and restart it. The default is off. No new migration, scope, connection,
   schedule or provider request is needed. The worker uses whichever of
   `daily` and `activities` are already configured.
3. Use `api garmin preview` for counts, `history --scope watch` for older
   dates and the normal scheduler for ongoing imports. The
   [preview rules](#preview-and-consent) explain when the worker needs
   `DATABASE_URL` and which counts remain visible without consent.
4. Open **Measurement history** for daily coverage or **Training sessions**
   for each workout's type, durations and effort. The
   [measurement API](../measurements/README.md#garmin-context) retains the
   same source priority and group IDs. No route or free text is collected.

Daily values require wellness data. Maximum stress uses 0–100. Stress and
rest durations must fit the local day. Charge and drain are nonnegative
daily totals, separate from the battery level. Durations use seconds divided
by 60. Moving time cannot exceed session duration. Elapsed time covers at
least the session duration and at most 31 days. The two
[training effects](https://www8.garmin.com/manuals/webhelp/fenix5/EN-US/GUID-7275629E-743A-4658-A284-C84F42A66AE5.html)
use 0–5. Recovery time and training readiness are unsupported by this
import. No recovery score is inferred.

Zero counts as a reading where valid. Missing, null, malformed and
out-of-range fields leave gaps. An available endpoint with no valid value
reports `missing`, while an unsupported endpoint reports `unsupported` in
scheduled sync. Corrections reuse the sample ID. Missing fields on an
unchanged workout retain earlier readings. A corrected interval or time
zone retracts omitted workout fields during extended import. Even with
unchanged timestamps, a duration correction retracts incompatible moving
or elapsed times. Measurement history hides incompatible times even when
extended collection is off. A missing workout leaves history intact.

To roll back, revoke the grant or remove the flag and restart the worker.
The next due sync removes inactive extended metrics from the current sync
report. Ordinary metrics and their status continue updating. Re-enable the
flag and grant to resume on the normal schedule. Use watch history for
older gaps. History and preview leave sync status unchanged.
Past readings remain readable and exports include `measurement_samples.jsonl`,
`measurement_health.jsonl` and `source_consents.jsonl`. No schema downgrade
is needed. Disconnect retains history. Garmin delete removes all readings
for this connection. Account erasure removes the owner's data and consent.

## Data semantics

- The worker verifies the display name and time zone every run and checks
  provider profile IDs where available. It rejects guest flags and conflicting
  identities, and skips weigh-ins marked unassigned or carrying a null
  profile ID. The documented weight response omits profile IDs and guest flags.
  It relies on Garmin returning only the verified account's assigned entries.
  Disable the weight scope if the account contains other people's measurements.
- The daily endpoint accepts one date. Steps, resting heart rate, average stress
  and Body Battery at wake use that local date. HRV uses Garmin's overnight
  average in milliseconds. Date-only summaries are anchored to local midnight.
  Missing fields stay missing. A measured zero step count remains zero.
- Sleep uses the confirmed GMT interval, grouped by local wake date, with
  measured minutes excluding naps. The range limit is 31 days. Activity search
  uses 50-row pages. Training minutes are top-level session duration in seconds
  divided by 60. No route, FIT file, free text or raw payload is stored.
- The all-weights endpoint accepts up to 364 days. The adapter accepts JSON
  numbers up to 64 bytes long. It treats 10,000–250,000 as grams and
  10–250 as legacy kilograms, including both endpoints. These disjoint
  ranges are import limits. Values outside them, strings and conflicting or
  unsupported `unit` or `weightUnit` fields skip the entire weigh-in. A null
  unit counts as absent. Each supplied unit must match the range exactly
  (`g` or `kg`).
  For example, `72500.0` becomes 72.5 kg and
  `72500.2` becomes 72.5002 kg. Equivalent representations at the same
  instant do not create a revision.
  Weigh-ins receive random local IDs. A unique matching instant preserves
  the ID across value corrections. Duplicate instants and ambiguous same-day
  replacements are skipped. Absence never deletes a prior measurement.
- Use the authenticated [measurement reads](../measurements/README.md)
  to inspect samples and per-metric coverage. Source `garmin-personal` has
  priority 10. Manual weight has priority zero.

## Index body composition

The `weight` scope uses one normalizer for preview and import. Each
[Index measurement](https://www8.garmin.com/manuals/webhelp/indexscale/EN-GB/GUID-CB348359-1E39-491B-86B5-79CB12FB6A8C.html)
shares the weight's group, observation time and timezone. An invalid optional
field does not discard the weigh-in. Missing or null fields produce no sample.

- `muscleMass` (skeletal muscle) and `boneMass` are integer grams in the
  verified Index response. Divide by 1,000 for kilograms. Each must be
  positive and below the same row's normalized weight. When both pass but
  their sum reaches or exceeds that weight, omit both. A non-null
  `muscleMassUnit` or `boneMassUnit` must be `g`. Without a unit, omit
  values up to 250 to avoid mistaking legacy kilograms for grams.
- Keep positive BMI and numeric body fat and water percentages from 0 to
  100 inclusive. An explicit zero differs from an absent percentage.
- Calculate fat mass as weight in kg × (body fat percentage / 100) and
  fat-free mass as weight in kg minus fat mass. Both require the percentage
  and weight from that response row. Never combine different weigh-ins,
  cached fields or manual weight. Only these two samples have quality
  `derived`. Other scale samples have quality `reported`.
- If a weight correction lacks a valid fat percentage, the worker retracts
  the two calculations for that weigh-in. Both API views hide them while
  retaining earlier revisions and reported percentages. A later complete
  row restores the calculations. The worker also retracts earlier muscle
  or bone values that conflict with a corrected weight or component.
  Replaying a correction adds no revisions.

## Watch metrics

The `sleep` and `daily` scopes use the same fields for scheduled sync and
historical import. The tables map the Personal API [OpenAPI schema](https://developer.garmin.com/gc-developer-program/personal/swagger-docs/)
to the authenticated [measurement reads](../measurements/README.md).
Each metric has its own sample ID and coverage state. Values are reported by
Garmin. Missing, null, malformed or out-of-range optional values leave gaps.
An explicit zero is valid for counts, awake time, daily activity durations,
distance, energy, sleep score and stress.

### Sleep

Each `DailySleepDTO` uses the confirmed GMT start and end, with the local
wake date as its day. The samples share the group of the provider sleep ID.
We skip duplicate IDs, explicitly unconfirmed or off-wrist windows, intervals
over 24 hours and intervals that collapse at database precision. A reported
sleep total must be positive and fit the window within one second. A missing
total leaves other valid readings available. We never infer durations from
the interval, sleep stages or naps. A malformed confirmation flag or type
skips only that night.

On an unchanged interval, missing fields retain their earlier readings.
When Garmin corrects the interval or the profile time zone changes, both
measurement views hide omitted readings from the old window. If the corrected
window has no usable measurements, this requires `sleepWindowConfirmed: true`.
The worker keeps earlier revisions and restores readings if Garmin reports
them again.

| Provider field              | Metric              | Definition       | Unit    |
| --------------------------- | ------------------- | ---------------- | ------- |
| `sleepScores.overall.value` | `sleep_score`       | `garmin_overall` | `score` |
| `awakeSleepSeconds`         | `sleep_awake`       | `awake_duration` | `min`   |
| `awakeCount`                | `sleep_awakenings`  | `awake_count`    | `count` |
| `avgHeartRate`              | `sleep_heart_rate`  | `average`        | `bpm`   |
| `averageRespirationValue`   | `sleep_respiration` | `average`        | `brpm`  |
| `avgSleepStress`            | `sleep_stress`      | `garmin_average` | `score` |

Only the overall score and [stress](https://support.garmin.com/en-IE/?faq=WT9BmhjacO4ZpxbCc0EKn9)
use the 0–100 scale here. Heart rate and [respiration](https://support.garmin.com/en-GB/?faq=2yEgS0Pax53UDqUH7q4WC6)
must be positive, in beats and breaths per minute respectively. Awake time
is omitted if it and measured sleep exceed the window by more than one
second. Score components, feedback and notes are ignored.

### Daily activity

Each `UserDailySummaryDto` uses the local summary date at midnight and the
same group as steps. Daily durations must fit the local day, including
daylight saving changes. Intensity minutes stay separate, with no doubling
of vigorous minutes. Distance already includes activity and step distance.
We never add session totals to these summaries.

When `includesWellnessData` is false and `includesActivityData` is true, the
worker imports only reported distance, active energy and intensity minutes.
Without either kind of data it skips the summary.

| Provider field             | Metric               | Definition         | Unit    |
| -------------------------- | -------------------- | ------------------ | ------- |
| `moderateIntensityMinutes` | `moderate_intensity` | `daily_total`      | `min`   |
| `vigorousIntensityMinutes` | `vigorous_intensity` | `daily_total`      | `min`   |
| `totalDistanceMeters`      | `distance`           | `daily_total`      | `m`     |
| `sedentarySeconds`         | `sedentary_time`     | `daily_total`      | `min`   |
| `activeKilocalories`       | `active_energy`      | `daily_total`      | `kcal`  |
| `bodyBatteryHighestValue`  | `body_battery_high`  | `garmin_daily_max` | `score` |
| `bodyBatteryLowestValue`   | `body_battery_low`   | `garmin_daily_min` | `score` |

Active energy excludes basal calories and shares the Health Auto Export
series, so the daily view selects one source. The adapter uses the same
[5–100 range](https://support.garmin.com/en-GB/?faq=VOFJAsiXut9K19k1qEn5W5)
as Body Battery at wake. A single valid extreme can stand alone. If both
are in range and the high is below the low, both are omitted.
