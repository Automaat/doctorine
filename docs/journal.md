# Journal and consent

Open **Journal → Consent settings**, also linked from **Settings**. Everything
starts off. Grant Doctorine journal access to record events. The optional
libido scale also requires the separate sensitive rating grant. Revoking a
grant stops new collection. You can still read, export and withdraw saved
entries. A withdrawal hides the entry from current results but retains earlier
versions in history and export. Account erasure removes all versions and grants.

Choose the local day, then **Add entry**. Leave unavailable ratings blank.
Intensity measures the event itself, recovery measures how restored you felt
after it, and an amount uses the chosen unit. Choose **Supplement taken** to confirm
a dose or **Supplement missed** to report a missed dose. No entry means unknown.
Neither event changes a schedule or planned total. A gap in a schedule, no data
or a zero amount never implies a missed dose. Check the UTC offset for the observation,
especially when clocks change. The editor uses a fixed start offset and elapsed
minutes. Use the API to set named zones, fractional seconds or distinct end offsets.
Corrections preserve these values when the time fields stay unchanged.

For a Polish preview, enter one event like “Drzemka o 14:30 przez 20 minut”,
“Kawa o 10:00 80 mg” or “Nastrój 4/5 o 08:15”. Supported phrases use one
exact clock time on the selected day. Ratings support energia, nastrój,
senność and skupienie. Events support drzemka, hobby, skupienie, kawa and
posiłek. Enter ambiguous descriptions and repeated local clock times manually,
with the intended offset. Parsing runs in the browser.
Inspect and edit the structured preview, then **Confirm entry** or **Discard**.
Only confirmed fields reach the server. Keep private details in Doctorine.

The Telegram grant alone never pairs an account or starts delivery. A separate
verified private chat integration is required. Only Polish-labeled 1–5 scores
and allowlisted non-sensitive quick buttons are eligible there. Never send text
replies. No Telegram text parsing, sensitive prompts, private details or
confirmation flows are supported. These APIs reject Telegram submissions.
Journal data is excluded from notification payloads and application logs.

## Session API

Use the signed-in session for all calls. Personal tokens are rejected. Send
`Content-Type: application/json` with POST, at most 8192 bytes and no query
parameters. Echo the displayed account's numeric `account_id` as a stale-session
guard. The server scopes reads and writes to the authenticated user. Responses
are private and uncached. HTTP 400 indicates invalid input, 401 missing session,
403 missing consent or unsupported authentication, 409 a revision conflict and
500 an unavailable store. Re-read state on conflict. Never silently increment
a conflicting revision to overwrite a different edit.

### Consent

`GET /api/consents` returns an array of supported scopes. Each has `source`,
`purpose`, `granted` and `revision`. Missing settings read as false at revision 0.
The supported pairs are `doctorine/journal`, `doctorine/sensitive`,
`telegram/journal` and `garmin-personal/context`. The last controls
[Garmin clock evidence](../backend-go/internal/garmin/README.md#optional-sleep-and-activity-clocks)
independently of metric imports. Change one scope with `POST /api/consents`.

```json
{ "account_id": 1, "source": "doctorine", "purpose": "journal", "granted": true, "revision": 1 }
```

Send the next revision for that pair. To revoke, set granted to false. HTTP 200
returns the setting without account_id. An identical retry of the current
revision succeeds. Stale grants cannot undo a revocation.

To extend the contract, register a source and purpose in the Go
`internal/journal` catalog and provide a clear display label in the journal UI.
Before persisting any observations call
`journal.RequireConsent(ctx, tx, owner, source, purpose)` in the same transaction,
using the authenticated owner and server-selected scope. On any error roll back.
Unknown pairs fail closed even when stored. A shared row lock serializes the
write with revocation. A grant does not establish a trusted client identity.

### Entries

`GET /api/journal?from=2026-01-02&to=2026-01-03` returns an array of current,
non-withdrawn entries, newest instant first. Both dates are required, inclusive
local start dates. Selection uses the latest revision across **all** days before
filtering. Append `&history=true` to include superseded versions on their own
dates and withdrawals on the last active date. Each withdrawal contains only
the source, client ID, revision and withdrawal flag.

`POST /api/journal` accepts one entry. HTTP 200 returns the entry with its
derived `day` (YYYY-MM-DD) for observations. For example, these two events
belong to the same day.

```json
{
	"account_id": 1,
	"entry": {
		"source": "doctorine",
		"client_id": "sample-1",
		"revision": 1,
		"observed_at": "2026-01-02T08:30:00Z",
		"timezone": "UTC",
		"kind": "check_in",
		"scores": { "morning_rest": 4, "energy": 3 }
	}
}
```

```json
{
	"account_id": 1,
	"entry": {
		"source": "doctorine",
		"client_id": "sample-2",
		"revision": 1,
		"observed_at": "2026-01-02T23:50:00+02:00",
		"ended_at": "2026-01-03T00:10:00+02:00",
		"kind": "hobby",
		"activity": "Drawing",
		"intensity": 2,
		"recovery": 4
	}
}
```

- Use source `doctorine` and a stable, opaque client ID of 1–100 ASCII letters,
  digits, dots, underscores, colons or hyphens. Start at revision 1. Corrections
  replace the complete observation with the next revision for that owner, source
  and ID. Identical offline retries succeed without restoring a superseded
  version. Keep the same timestamp spelling and values. Collection still requires
  current consent. The browser does not persist an offline queue.
- Use RFC 3339 with seconds, at most six fractional digits and Z or an explicit
  offset (up to ±14 hours). An optional IANA `timezone` must match each supplied
  offset at its instant. An optional `day` must match the start. End must be after
  start and within 24 elapsed hours.
- `check_in` accepts only a nonempty `scores` object of optional integers 1–5.
  Keys are `morning_rest`, `energy`, `mood`, `sleepiness`, `interest`, `focus`,
  `initiation_difficulty`, `pleasure`, `overload`, `day_rating` and `libido`.
- Quick event kinds are `energy`, `focus`, `nap`, `caffeine`, `meal`, `supplement`, `supplement_missed`,
  `symptom`, `sensory_load` and `hobby`. Optional fields include `ended_at`,
  `activity` (up to 120 characters), `intensity` and `recovery` (integers 1–5).
  Positive `amount` up to 100000 requires a `unit` of mg or ml for caffeine,
  g or kcal for meals, dose or mg for confirmed supplements. An explicit
  `supplement_missed` accepts no amount or unit.

Withdraw with a terminal revision. A new observation needs a new ID.

```json
{
	"account_id": 1,
	"entry": { "source": "doctorine", "client_id": "sample-2", "revision": 2, "withdrawn": true }
}
```

## Upgrade and rollback

Tern 023 adds empty owner-scoped tables after 022. The account archive includes
`journal_entries.jsonl` (including payload and recording time) and
`source_consents.jsonl`. Test with a disposable local PostgreSQL database using
`DOCTORINE_TEST_DATABASE_URL` and `go test ./internal/db ./internal/server` in
`backend-go`.

**To stop collection**, revoke the applicable grants in Consent settings and
disable any connected collectors. Keep the current application and schema 023.
Existing history, withdrawal and export remain available.

**To roll back the application**, restore a matched offline snapshot. The
previous API rejects schema 023 at startup. Never edit the version table or
bypass migration checks. Running the 023 down migration destroys journal and
consent data.

1. Before upgrading, pause writes and take a protected, consistent snapshot of
   the 022 database, uploads and configuration. Record the matching API and
   frontend image digests, counts and file hashes. Rehearse the restore offline.
2. Stop traffic, jobs and writers. Preserve the current database, files and
   configuration separately for reconciliation. Keep both environments isolated
   with provider access, collection and message delivery disabled.
3. Follow the [account restore procedure](account-ownership.md#rollback-retention-and-restore)
   to restore the pre-upgrade dump into a fresh database and the matching files
   into an empty uploads directory. Restore the matching offline configuration.
   Verify `SELECT version FROM public.schema_version` returns 22, check the
   counts, permissions and hashes, then start the matching prior images in
   isolation. Verify `GET /health`, account isolation and document access.
4. Before reopening service, reconcile every later write, correction, withdrawal,
   account deletion, file removal and revoked consent. Invalidate restored
   sessions, tokens and integration grants. Restoring a backup never authorizes
   collection. Require fresh opt-in before enabling a source. If later changes
   cannot be represented safely on 022, keep both copies offline and reconcile
   under a compatible newer schema before resuming.
