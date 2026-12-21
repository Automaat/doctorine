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
  Use `group_id` for related values such as a blood pressure pair.
- Use positive, increasing revisions per sample. An identical retry is safe.
  Different content at the same revision returns `ErrConflict` and rolls back
  the batch. A higher revision replaces the entire reading in both views.
  Older revisions stay in storage and cannot resurrect the previous date.
- Supply absolute instants, an IANA timezone, the metric definition, unit and
  quality label. PostgreSQL stores instants at microsecond precision.
  The local day uses the start for sessions and the wake time for sleep.
  Both require an end after the start. Use a room ID for room observations
  and leave it empty for the person. CO₂ requires a room and `ppm`.
- Send steps as `steps / daily_total / count` and weights as
  `weight / body_mass / kg`. Distinguish HRV definitions such as
  `hrv / rmssd / ms` and `hrv / sdnn / ms`.
- Report each attempted metric with its check time and one of `ok`, `missing`,
  `unsupported`, `denied` or `failed`. A status-only batch needs no samples.
  The newest check determines the state. Only `ok` advances the last success.
- Stop syncing a disconnected profile before calling
  `DeleteSource(ctx, owner, sourceID, profile)`. This removes its revisions
  and health, preserving other profiles and manual records.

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
- `GET /api/measurements/health` lists reported states by source, profile and
  metric. `lag_seconds` is the elapsed time since the last successful check.
  It and `last_success` are null until the first success.

Manual weight entries have priority zero. Their date is exact, with
`observed_at: null` and no invented timezone. Notes stay in the weights API.
The upgrade assigns legacy rows only when exactly one account exists.
Otherwise the rows stay in `weight_entries` with a null owner, hidden from
all accounts until an operator verifies ownership and assigns them. Check for
same-day conflicts before assignment. A downgrade refuses duplicate dates.

## Local verification

Point `DOCTORINE_TEST_DATABASE_URL` at a disposable local PostgreSQL database.
From `backend-go`, run `go test -count=1 ./internal/db ./internal/measurements`.
The tests use synthetic accounts and a separate schema per upgrade scenario.
