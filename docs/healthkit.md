# HealthKit import

## Scope and consent

HealthKit starts off. Keep the existing journal client and its key unchanged.

1. In Doctorine, grant the desired types under **Settings → Consents →
   Phone**. In [Device sync](device-sync.md), approve a separate client
   for just those types. Journal, monitor and other device scopes cannot
   share this key. Each type is tied to its approved consent revision.
2. In the unlocked iPhone journal, open Apple Health. Check the account and
   server, enter the new client number and one-time key and confirm background
   sync. The HealthKit key is stored separately in the passcode-bound,
   device-only Keychain. It is available while the phone is unlocked.
   The journal key still requires user presence.
3. Enter each approved revision and choose **Allow read and upload** for
   that type. Review the system prompt. Check the status on the phone and
   refresh **Phone and computer** for the server cursor and last sync for each type.

The app requests read access only. The first query
starts at midnight UTC on the opt-in day. A partial first day can include
earlier observations from that day.

| Device purpose                 | Measurement                           | Selection                                                                                        |
| ------------------------------ | ------------------------------------- | ------------------------------------------------------------------------------------------------ |
| `healthkit_steps`              | Steps, count                          | HealthKit cumulative statistics reconcile overlapping devices.                                   |
| `healthkit_sleep`              | Time asleep, min                      | Longest sleep session by UTC wake day, excluding awake and in-bed stages.                        |
| `healthkit_resting_heart_rate` | Resting heart rate, bpm               | Latest resting sample each day. Stable sample identity breaks ties.                              |
| `healthkit_weight`             | Body mass, kg                         | Individual readings.                                                                             |
| `healthkit_blood_pressure`     | Systolic and diastolic pressure, mmHg | One HealthKit correlation containing one of each component. Never join separate samples by time. |

Days use UTC. Comparisons with sources that use a different local clock can
fall on adjacent days near midnight. A sleep interval that starts before
the initial query boundary is outside the import. The phone hashes individual
sample identifiers locally and omits raw identifiers, device names, origins,
coordinates and notes. The pressure receiver accepts an optional pulse in
bpm belonging to the same group. The iPhone adapter does not request or
estimate pulse from unrelated heart rate samples.

[Apple restricts visibility of read permission](https://developer.apple.com/documentation/healthkit/hkauthorizationstatus).
No readable data can mean denial or absence. An empty query alone never
creates a zero or removes earlier readings. An observed zero step count is
a real value. Explicit source deletions withdraw corresponding results.

## Daily coverage

Steps use UTC midnight as the start of a 24-hour bucket. Sleep uses the
UTC wake date and resting heart rate uses the UTC observation date.
These dates do not establish a local offset, a clock change or travel.

- The opt-in day and the unfinished day carry `coverage: "partial"`.
- For other dates, a total without evidence covering the full UTC day
  carries `coverage: "unknown"`. Apple Health's readable samples and
  cumulative statistics alone cannot certify full-day coverage. The
  current adapter therefore never claims a complete day.
- The receiver stores partial, unknown and omitted coverage as
  `quality=partial`. Measured values, including zero, remain visible in
  history. Journal comparisons exclude them. Time passing cannot promote
  a partial reading.
- An explicit full-day correction uses `coverage: "complete"` with the
  type's UTC opt-in date in `first_day` (YYYY-MM-DD). The receiver requires
  a date strictly after that boundary and before the current UTC day.
  A coverage-only change creates a revision even if the value is unchanged.
  Retries keep the original coverage and batch ID.

Individual weight and pressure readings and withdrawals omit both fields.
The phone sends no observation for a missing day.

## Priority and identity

HealthKit writes only to the owner's `healthkit/personal` measurement
profile. The lower number wins when sources compete for the same day and
series. Manual entries have priority 0, direct connections such as Garmin
and Withings 10, Health Auto Export 20, monitor imports 30 and HealthKit 40.
The raw history retains source provenance. The daily view selects one
source. Use grouped pressure history for intact pairs and summary counts.
A HealthKit correction or withdrawal cannot change another source.

Measurement reads require an interactive session, the current consent
revision for that type and the original client's matching, unrevoked grant.
Revoking one type leaves other approved types available. Client expiry
stops uploads. Revocation hides the affected readings from selection and
history views but preserves the account export. Approving a new client or
revision does not make old readings eligible. A new upload under the new
grant creates a new revision even when the value has not changed.

The phone counts overlapping sleep intervals once. It groups intervals
separated by up to 30 minutes into a session, without counting the gap
as sleep. The last wake time determines the UTC day. Only the session
with the most asleep minutes for that day is imported. A tie goes to
the later session. Separate shorter naps do not extend the overnight
room measurement window or add to the imported duration. The journal timeline
prefers the higher-priority source when sleep spans overlap across wake
dates. The daily view compares adjacent step buckets only when both have
explicit intervals and those intervals overlap. A complete UTC step day
ends at the next UTC midnight. An incomplete total has no inferred end.

At the same instant, the daily view prefers a higher-priority weight and
pressure summaries prefer a higher-priority complete pair, even across a
date boundary. Distinct HealthKit weights or pressure groups at the same
instant remain in history but are ambiguous and excluded from selection.
The daily view never fills a preferred pair's missing pulse from HealthKit.
Matching values alone cannot identify duplicate samples or pressure pairs.
The daily view retains preferred device averages. They do not enter
individual pressure summaries, even via a HealthKit copy at the same instant.

Step, sleep and resting heart identities use the UTC date. Weight and
pressure identities use a 64-character lowercase SHA-256 digest of the
sample or correlation UUID. Two different identifiers remain distinct
even if their times match. A replacement preserves the identity. Removing
a pressure group retracts all components together. Omitting an existing
pulse in a replacement withdraws that pulse. Earlier revisions remain in
account history.

## Receipt and retry protocol

Use the [device upload transport](device-sync.md#upload-protocol-v1) with
`POST /api/sync/healthkit/v1`. Each type has its own cursor, independent of
the journal. One active client owns each type for the account. To switch
writers, revoke the first client or its purpose and approve a new one.

First send a probe with only `account_id`, `client_id`, `consent_revision`
and `metric`. The metric is the purpose without the `healthkit_` prefix.
The server verifies the device key, account, client, expiry, scope and
current consent. It returns `cursor` and the last accepted `batch_id` when
present. A new stream starts at zero.

For a write include the current cursor, a fresh lowercase UUIDv4 batch ID
and 1–100 distinct changes. The request limit is 65536 bytes. A synthetic
example follows.

```json
{
	"account_id": 1,
	"client_id": 2,
	"consent_revision": 1,
	"metric": "steps",
	"cursor": 0,
	"batch_id": "01234567-89ab-4cde-8012-3456789abcde",
	"changes": [
		{
			"id": "2026-01-02",
			"at": "2026-01-02T00:00:00Z",
			"value": 0,
			"unit": "count",
			"coverage": "partial"
		}
	]
}
```

Use `value` for the measurement or systolic pressure. Sleep requires
`end`, pressure requires `diastolic`. For withdrawal send only `id` and
`"deleted": true`. The receiver commits changes and the next receipt in
one transaction. Repeating the latest identical batch returns its receipt.
An uncertain request is reconciled by matching its cursor and batch ID
against the probe before retrying or replacing a pending correction.

Each encrypted, account-bound file stores its type's anchor, local sample
index, acknowledged values and pending batch. An unsettled batch keeps
the previous anchor so a restart can repeat the change query. Background
delivery is opportunistic. Device lock cancels work. Storage and queries
must be available before resuming. Unavailable inputs and network errors
retry with backoff. A rejected grant or conflicting cursor stops the type.
Re-enabling server consent cannot revive an earlier grant.

Samples outside the supported value ranges and incomplete or inverted
pressure pairs are skipped. Future observations are deferred until the
phone clock catches up. If the receiver rejects a write with HTTP 400,
the phone retains the last confirmed cursor and anchor. Check the device
clock and correct the source data. The next update or manual sync rebuilds
the rejected batch. An uncertain delivery keeps its original batch ID.

On HTTP 409, compare the affected type’s last confirmed cursor in the
app with Device sync and inspect the server history before disconnecting.
The phone keeps the pending batch and the last confirmed anchor across
restart. It never adopts a different batch’s cursor. If the records
disagree, retain the device copy until you have reconciled them. To start
again, revoke the old client, disconnect and pair a new HealthKit client.
Disconnecting clears the local queues for **all** types on that client.

## Disconnection and rollback

Disable the local type to cancel the observer and clear its queue. Revoke
the client in Doctorine and remove unwanted access in Apple Health.
A request already accepted can remain saved. Offline copies require local
erasure. A fresh pairing starts a new stream. Inspect retained data before
switching clients.

Migration 031 links each HealthKit sample revision to its per-client,
per-type delivery state. Export includes
the client number, metric, approved revision, cursor and last sync in
`healthkit_streams.jsonl`. Keys, batch IDs and request digests are excluded.
Account-owned measurement tables retain provenance, history and source health. Account
erasure cascades to stream state and readings. For rollback, stop clients,
revoke grants, pause writes and follow the [offline restore procedure](account-ownership.md#rollback-retention-and-restore)
with a matched 030 snapshot. The down migration removes HealthKit readings
and receipts. Reconcile subsequent erasures and revocations before resuming.

Synthetic tests use in-memory HealthKit objects, a fake store and injected
transport. They do not verify physical lock protection, system permission
prompts, delivery timing, actual device overlap or live collection.
