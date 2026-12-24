# Device sync

## Pair and disconnect

All collection starts off. This API has no collectors or delivery jobs.
Use a trusted HTTPS origin. Keep the Go API internal. Configure the SvelteKit
proxy with `PROTOCOL_HEADER=x-forwarded-proto` behind a trusted TLS terminator
that **overwrites** that header, blocks direct access and never logs headers
or bodies. Pairing and uploads through the frontend require forwarded HTTPS.

1. In **Settings → Consents**, turn on **Journal entries** for
   structured events, individual device totals or [monitor pressure readings](#local-blood-pressure-monitor-export).
   Each purpose has a separate grant. Consent alone gives no client access.
2. Open **Settings → Connections → Phone and computer**, choose **Connect a
   device**, select only the purposes needed and choose **Create key**. Use one client per installation. Transfer the account
   number and one-time display of the device key directly to that client.
   Hide the key. Keep it in protected local storage, separate from the queue.
   Never put keys, records or request bodies in logs, URLs or messages.
3. **Refresh the list** shows device numbers, scopes, last data, expiry and
   disconnection. Consent versions and the cursor are under **Technical
   details**. Select **Disconnect** to stop one client. Stop local collection and securely erase its key and queue.
   Expiry is 30 days after approval. Revoke a lost key and pair again.
4. To stop one purpose across clients, revoke its consent. Even after enabling
   it again the old client grant for that purpose stays invalid. Other scopes
   continue to work. A commit already serialized ahead of revocation remains
   saved. Review or withdraw it in Doctorine.

### Session API

Use an authenticated Doctorine session. Personal tokens, including full tokens,
cannot manage clients, read synced records or upload. Existing read-only
tokens retain their original scope. Send uncompressed JSON with no query
parameters on POST. Client management and owner corrections allow 8192 bytes.

- Read `GET /api/consents` as described in [Journal](journal.md#consent).
  Scope `journal` uses `doctorine/journal`. Each daily scope uses `device/<family>`.
  Scope `pressure` uses `device/pressure` and only accepts grouped readings.
- `POST /api/sync/clients` accepts the current account and a nonempty map of
  selected scopes to their displayed, granted consent revisions. For example,
  `{"account_id":1,"scopes":{"journal":1,"calendar":3}}`. Unknown, stale and
  disabled scopes fail closed. Success returns `id`, `account_id`, `scopes`,
  `created_at`, `expires_at`, `last_sync`, `revoked_at`, `cursor` and a
  `token` displayed only on creation. Only a hash is stored.
- `GET /api/sync/clients` lists the same metadata without the key. On an
  uncertain approval, inspect this list and revoke unrecognized grants.
  `POST /api/sync/clients/revoke` accepts `{"account_id":1,"id":2}`.
  Revocation is idempotent and keeps retained records.

## Upload protocol v1

Send `POST /api/sync/v1` with `Authorization: Bearer <device key>`,
`Content-Type: application/json` and no cookies or query parameters. The
credential works only on this upload route. The account ID guards the durable
queue against an account change. Never move a queue between accounts.
Send 1–100 records in at most 65536 bytes. Omit unused arrays and unavailable
fields. Null, duplicate keys, unknown fields, arbitrary blobs and repeated
record identities in one batch are invalid.

```json
{
	"account_id": 1,
	"cursor": 0,
	"entries": [
		{
			"source": "device",
			"client_id": "01234567-89ab-4cde-8012-3456789abcde",
			"revision": 1,
			"kind": "check_in",
			"observed_at": "2026-01-02T08:30:00Z",
			"scores": { "energy": 4 }
		}
	],
	"aggregates": [
		{
			"family": "calendar",
			"day": "2026-01-02",
			"offset_minutes": 0,
			"revision": 1,
			"coverage": "partial",
			"values": { "meetings": 1, "busy_seconds": 3600 }
		}
	]
}
```

The server commits every record and the client cursor together. A successful
first response is `{"cursor":1}`. Serialize batches per client. Start at zero,
persist the exact pending request before sending, and atomically advance to
the returned cursor and remove only acknowledged items. The cursor counts
batches, independently of record revisions. Retrying the last accepted batch
at its original cursor returns the same receipt while its revisions are
current and permissions still hold. No second revision is inserted.

### Identity and priority

- Journal identity is account, source `device` and a stable, locally generated
  lowercase UUIDv4 per event. Use the [journal fields](journal.md#entries)
  with RFC 3339 offsets at each instant. Omit timezone names, free text,
  activity and the sensitive rating. Manual events use a separate source.
- Daily identity is account, family and local day. A family represents a
  single consolidated total. Merge overlapping inputs locally. The first
  successful client owns corrections for that identity. A second client
  gets 409 even if it guesses the next revision. The server never sums
  competing totals or changes manual entries or measurement source priority.
- Start at revision 1. Send a complete replacement at exactly the next revision.
  Repeating the current revision unchanged by the same writer is idempotent.
  A withdrawal sends only identity fields, the next revision and
  `"withdrawn":true`. It is terminal. Sync uploads, including withdrawals,
  require the current client grant and consent. The owner can always withdraw
  through a session. No client can replace an owner edit.

### Daily totals

Use `day` as YYYY-MM-DD and `offset_minutes` as the UTC offset at the start
of that local day, east positive, −840 to 840. Split intervals at local
midnight before aggregation. Compute elapsed seconds using actual instants
including clock changes. Keep zone rules locally. Mark coverage `complete`
or `partial`. If a day is unavailable send no record. If one field is unknown
omit it. Use zero only for observed zero. Send at least one value.

All values are nonnegative integers. Durations are bounded at 90000 seconds
to accommodate a 25-hour day. Other maxima are shown in parentheses.

| Family        | Allowed values                                                                                                                                                                                                  |
| ------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `calendar`    | `busy_seconds`, `meetings` (10000), `leave` and `workday` (0 or 1)                                                                                                                                              |
| `work`        | `start_second` (89999) paired with `finish_second` (90000), `active_seconds`, `longest_seconds`, `breaks` (10000), `switches` (100000), `coding_seconds`, `evening_seconds`, `editing_seconds`, `hobby_seconds` |
| `reading`     | `reading_seconds`, `sessions` (10000)                                                                                                                                                                           |
| `photography` | `captures`, `imports`, `edits` (100000 each), `observed_seconds`, `inferred_seconds`                                                                                                                            |
| `music`       | `listening_seconds`, `plays` and `skips` (10000 each)                                                                                                                                                           |
| `nutrition`   | `energy_kcal` (50000), `protein_mg` (2000000), `iron_ug` (1000000), `calcium_mg` (50000), `vitamin_d_ug` (10000)                                                                                                |
| `movies`      | `movies` (10000), `watching_seconds`                                                                                                                                                                            |

Work boundaries are elapsed seconds from day start, start inclusive and
finish exclusive. Active time cannot exceed their span. Each active category
and the longest session fit within known active time. Convert dietary amounts
locally to kilocalories, milligrams or micrograms (`ug`) as indicated, round
only the final total, and exclude supplements. The bounds are transport
limits. Keep raw observations, names, locations, media metadata, provider
identifiers and credentials off the wire.

## Local blood pressure monitor export

The offline converter accepts a single monitor's **FHIR R4 Observation NDJSON**
export, one complete [blood pressure panel](https://hl7.org/fhir/R4/observation-example-bloodpressure.json.html)
per line. It reads no credentials and makes no requests. It supports a
strict subset of FHIR. It cannot read a Bundle, vendor CSV, averages, separate
pulse observations, partial panels or records without a stable ID.

1. Enable **Device · Blood pressure and associated pulse** in Journal
   consent settings. Approve only that purpose on a dedicated sync client.
   Check the account and cursor in Settings. Existing approvals gain no rights.
2. Verify the file belongs to this account and one monitor. Generate a random
   lowercase UUIDv4 locally once per monitor and account. Keep the mapping
   with the local client across exports and re-pairing. Never use a serial
   number or change this ID to get past a conflict.
3. From `backend-go`, run the converter with a protected directory outside
   the repository for input and output. This example uses synthetic IDs.

```sh
go run ./cmd/pressure-import -account 1 -cursor 0 \
  -monitor 01234567-89ab-4cde-8012-3456789abcde \
  -out "$private/pending.json" < "$private/monitor.ndjson"
```

4. The command creates a new owner-only file and refuses to overwrite an
   existing one. Treat both files as private health data. Supply the output
   unchanged as the request body to the approved client's [v1 upload](#upload-protocol-v1).
   Keep the exact file until acknowledgment. Use the returned cursor next time.
   Stop and reconcile on a conflict. The converter does no background sync.

The converter cannot see server history. Before uploading a cumulative
export after re-pairing, compare the converted `monitor_id` and `reading_id`
with `profile` and `group_id` in the owner's `GET /api/blood-pressure` history
for the relevant dates. Check the account export for withdrawn or moved
readings. Exclude panels previously uploaded by another client from the
NDJSON input. Reconvert only new panels, keeping the same monitor ID.
Correct earlier panels through the owner session.

### Supported panel

- Each line must be shorter than 64 KiB, with `resourceType` equal to
  `Observation`, a stable FHIR `id`, a `subject.reference` and an
  `effectiveDateTime` including seconds and an RFC 3339 offset. Keep at most
  six fractional digits. All rows must agree on subject and optional
  `device.reference`. The converter cannot verify who owns the file.
- Use status `final`, `amended` or `corrected`. Use a positive decimal
  `meta.versionId` starting at `"1"` and increasing by one per correction.
  An absent version means revision 1. Upload each version in order in
  separate batches. Keep at most 100 distinct readings per batch.
  A first export already at version 2 requires version 1 on the server.
  A missing initial or intermediate revision returns 409 and rolls back
  the entire batch without advancing the cursor. Set the affected panel
  aside, reconvert unaffected panels at the same cursor and upload them.
  Import the missing versions in order if available. If unavailable, leave
  the panel out. Never renumber a version or assign a new observation ID.
- Use one `http://loinc.org` coding per concept. The panel code is
  `85354-9`. Include exactly one systolic component `8480-6` and one
  diastolic component `8462-4`. The only optional component is pulse
  `8867-4` from the same observation. Each `valueQuantity` needs a number
  above 0 and below 1000, system `http://unitsofmeasure.org` and UCUM code
  `mm[Hg]` for pressure or `/min` for pulse. Omit the unit label or use the
  code, `mmHg` or `bpm` respectively. Extra components, unsupported fields,
  conflicting units, duplicate keys and nulls reject the entire file.
- The converter drops identifiers and narrative from the export. It derives
  `reading_id` as lowercase hexadecimal SHA-256 of the UTF-8 monitor UUID,
  a slash and the observation ID. It collapses identical repeats within a
  file. Distinct observation IDs remain separate even at the same instant.
  Use one stable feed for a monitor. Reassigned IDs cannot be reconciled by
  time or values alone.

Each item in the v1 `pressures` array counts as one record. Units are fixed
by the field names. An example wire record with a synthetic reading ID follows.

```json
{
	"monitor_id": "01234567-89ab-4cde-8012-3456789abcde",
	"reading_id": "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
	"revision": 1,
	"observed_at": "2026-01-02T00:01:00+02:00",
	"systolic_mmhg": 121,
	"diastolic_mmhg": 81,
	"pulse_bpm": 67
}
```

### Review and disconnect

In **Blood pressure**, check the FHIR monitor ID, local time, offset,
values and inclusion status. Each local day uses one source for the period
summary. Manual readings take priority, followed by Withings, Health Auto
Export and then FHIR monitors in ascending ID order. Other readings remain
visible. Synced pressure is visible only in an owner session.

Priority applies per source-local day. Two independent IDs with matching
values and instants can both count if their offsets place them on different
days. Matching values and times alone cannot confirm shared identity.
If you entered a monitor reading manually, leave it out of the input or
withdraw the imported copy after confirming it represents the same reading.

The original client can resend the same current revision or replace the
whole group at the next revision. Omit pulse to remove it. A different
client, conflicting payload or stale revision returns 409. Revoke the
client and consent to stop uploads. Delete any local files separately.
Retained revisions and writer attribution are in the account export under
`sync_pressures.jsonl`. Account erasure removes them.

For owner recovery, use the exported IDs and latest revision. Send a session
`POST /api/sync/pressures` with `account_id` and `pressure` containing the
full next revision of an existing group. A correction requires current
pressure consent. For terminal withdrawal send only `monitor_id`, `reading_id`,
the next revision and `"withdrawn":true` inside `pressure`. Withdrawal remains
available after revocation. An owner edit blocks later device revisions.

Migration 030 follows 029 (journal interviews) and adds an empty pressure
history without enabling collection or changing existing consent or schedules.
Keep the schema when disconnecting. Downgrading drops all monitor revisions.
For rollback, pause writes and use the [offline restore procedure](account-ownership.md#rollback-retention-and-restore)
with a matching 029 snapshot. Reconcile subsequent erasures, edits
and revocations and invalidate restored client keys before resuming.

## Conflicts and recovery

For iOS and macOS, protect the key in Keychain. Persist each queued record with
its account, client ID, purpose and approved consent revision. Keep a separate
durable record of the one in-flight request, including its cursor. Restore both
after restart. Pause when protected storage is locked or the account changes.

- **Queued and unsent.** No server write has occurred. After disconnect or
  consent withdrawal, quarantine affected records and stop background retries.
  Never silently attach old data to another account, a replacement key or a
  later consent revision. Offer local deletion or an explicit owner review
  before preparing a new submission.
- **Sent with no receipt.** The server may already have committed the batch.
  With the same valid authorization, retry the exact request, including its
  original cursor, even after restart. A matching receipt acknowledges the
  original commit. Never advance the local cursor on a timeout. If authorization
  ended, reconcile the saved records and cursor in an owner session instead
  of resending under a new grant.

Error responses contain no stored records. Rejected requests leave the cursor
and all rows unchanged. Treat 401 and 403 as terminal for the affected request.

- **400** Correct the schema, time, size or account guard. Split oversized
  queues and send successive revisions in separate batches.
- **401** Stop sending. Check the account and expiry. Revoke the old client
  and pair again if needed. A fresh key starts at cursor zero. It has no
  authority over a previous client's records.
- **403** Check the selected purposes, consent revisions and HTTPS proxy.
  Even one denied scope rejects the whole batch. Re-enabling a purpose never
  revives the old grant. After confirming the cursor, send only unaffected
  records under their still-valid original scopes. Leave denied items paused.
- **409** Pause the batch. Compare the client cursor in Settings and review
  the affected identities and latest revisions in the owner session. An owner
  edit can invalidate a previously accepted receipt. Mark only verified
  acknowledgements complete. Keep conflicts in a separate pending list and
  send unaffected records at the confirmed cursor, preserving their IDs and
  revisions. Never invent new IDs or auto-increment a conflicting revision.
- **5xx or lost response** Keep the pending request intact and retry it with
  backoff. After restart use that same persisted request.

### Owner recovery after expiry or revocation

A signed-in owner can correct or withdraw an existing device record without
re-pairing. New values require current purpose consent. Withdrawal needs no
collection consent. Use **Correct** or **Withdraw** in the entry's menu in **Journal**
or `POST /api/journal` with the original source and ID. For totals use the
session API below. The latest revision includes a tombstone if withdrawn.

1. Read `GET /api/sync/aggregates?family=calendar&from=2026-01-02&to=2026-01-02`.
   Dates are inclusive. Read access is owner-only and survives revocation.
   Account-bound pages should append `&account_id=1` with the expected owner.
   This optional positive decimal ID only restricts the current session.
   A mismatch returns 409 without totals. Clear stale results and reload the
   page. Malformed or repeated IDs return 400.
2. For a correction send `POST /api/sync/aggregates` with `account_id` and
   `aggregate` containing the full replacement, unchanged family and day,
   and next revision. A new day cannot be created through this route.
   To withdraw the example instead, send
   `{"account_id":1,"aggregate":{"family":"calendar","day":"2026-01-02","revision":2,"withdrawn":true}}`.
3. Only one competing mutation at the same revision can commit. Refresh on 409.
   Owner revisions preserve the original `sync_client_id` and record
   `owner_edit=true` separately. Further changes to this identity require a
   session. A new client can upload new events and new days.

## Extension and lifecycle

A companion needing history must introduce independent read and edit scopes,
separate session approval, consent checks, owner-bound endpoints and
revocation tests. Never infer either permission from `journal` or expose a
session to a collector. For grouped readings or new typed observations, add
a distinct scope, consent label, validated record type, identity and units.
Validate the whole group before applying it in the same owner-locked batch.
Reuse the relevant measurement store and priority rules. Never encode grouped
measurements in the daily map. Preserve v1 limits and error semantics or
introduce a separately versioned endpoint.

Migration 028 follows 027 and adds empty `sync_clients` and `sync_aggregates` tables and
journal attribution. Account export includes all aggregate revisions,
journal revisions, consent settings and client metadata, excluding key hashes
and batch digests. Account erasure cascades to these tables. It cannot wipe
offline copies. Clear each local client separately.

To stop, revoke grants and consents, pause clients and keep the schema for
history and export. For rollback follow the [offline restore procedure](account-ownership.md#rollback-retention-and-restore)
with a matched 027 snapshot from before migration 028. The down migration loses
sync history and attribution. Keep writes paused and reconcile every later
change, erasure and revocation. Invalidate restored keys and require fresh
approval before any collection resumes.
