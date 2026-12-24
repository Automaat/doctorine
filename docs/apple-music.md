# Apple Music listening totals

DoctorineMusic is a local macOS command-line client. Collection starts off.
There is no background job. Only `send` contacts Doctorine. The web panel reads
daily totals through your signed-in session. It never receives your export,
Apple account details, song metadata, playback positions or device key.

## Preview a history export

Request a copy of **Apple Media Services information** through
[Apple Data and Privacy](https://support.apple.com/en-lamr/102283). Extract
**Apple Music Activity → Apple Music Play Activity.csv** locally, outside the
repository and synced folders. Keep the archive private. See the
[export field guide](https://depth.fm/guides/apple-music-play-history) for file
variants. Use the event file, as daily lists and last-played dates don't
identify overlapping intervals. No Apple sign-in or Automation permission is
needed to preview the CSV.

From the repository root, use `swift run --package-path macos DoctorineMusic`
in place of `DoctorineMusic` below, or build that executable with SwiftPM.
Use only your own exports. Supply all overlapping parts together.

```sh
DoctorineMusic preview "Apple Music Play Activity.csv"
```

Preview reads the files in memory and prints only daily totals. Use a private
terminal. Paths can appear in shell history and totals in scrollback.
The supported CSV uses these headers in any order.

- `Event Type` must be `PLAY_END`. Other event types are ignored.
- `Event Start Timestamp` and `Event End Timestamp` use ISO 8601 instants,
  for example `2026-03-15T12:01:00Z`. Missing starts reject the import.
- `Play Duration Milliseconds` measures playback. Missing duration or an
  unusable window leaves time unknown. Track length is never listening time.
- `End Reason Type` distinguishes `TRACK_SKIPPED_FORWARDS` and
  `TRACK_SKIPPED_BACKWARDS` from other events. A skip still contributes any
  supported seconds played. Counts identify events by start instant and
  category, so a repeat with a new start counts again. Simultaneous events
  in one category count once. Counts describe events, not unique songs.

The client uses the Mac's current calendar zone for the entire import.
Keep the same time zone for all imports. Changing zones can count the same
playback on two adjacent dates. The client splits continuous intervals at
local midnight and uses the offset at day
start. It merges overlaps across files and players. For events with pauses
inside one day, the exact positions of pauses are unknown. Each overlapping
group contributes the larger of the continuous union and longest reported
playback duration, a conservative lower bound. A chain of overlapping paused
events can therefore count as little as one event. A paused interval spanning
midnight contributes only its event count on the starting day. A zero-duration
skip cannot establish zero listening time on any day touched by an event
with missing or unplaceable time. Measured positive seconds still count.
Seconds are truncated once per day. All client days are partial. Unobserved
days stay absent. A missing value differs from an observed zero.
Journal comparisons use only complete days with known listening time and
active consent. Partial days with measured time appear in coverage, while
counts alone leave listening time missing. Mark a day complete in an owner
correction only if you can verify the entire day's coverage.

## Pair, review and sync

Follow [Device sync](device-sync.md) to turn on **Apple Music** and
approve a fresh, music-only client at cursor zero. Use its HTTPS origin,
account number, client number and music consent revision. In these examples
replace the synthetic values with your own. Enter the key at the hidden
terminal prompt. Never pass it on the command line.

```sh
DoctorineMusic pair https://example.invalid 7 2 1
DoctorineMusic import 7 2 2026-03-15 "Apple Music Play Activity.csv"
DoctorineMusic status 7 2
DoctorineMusic send 7 2
```

`import` previews one day and asks before queuing it. Reimporting an unchanged
acknowledged total does nothing. A changed day **replaces the full day** at
the next revision. Include every file part for that day. Resolve the one
pending request before importing another day. Neither import nor preview
uploads data.

For current listening on a Mac with Music's scripting interface,
`DoctorineMusic observe 7 2 600` requests ten minutes of observation
(2–3600 seconds). Confirm in the terminal and allow Automation access to
Music only if desired. The client samples the running Music app's player
state, subscription status and position about once a second. Only forward
progress consistent with elapsed time counts. Pauses, seeks, repeat resets,
stops and sampling gaps break continuity. Counts are unavailable in this
mode. Unsupported tracks, other clients and remote playback can be missing.
Denied access or no usable playback yields no queued day. A scripting error
ends the session and discards earlier samples. Use the CSV for history.
Choose one displayed day and confirm to queue it. A new observation
also replaces a whole day, so avoid overwriting a fuller total.

The device key and pairing are held in Keychain. The private
`~/Library/Application Support/DoctorineMusic` directory holds pairing metadata,
acknowledged daily totals, cursor, pending aggregate bytes and held conflicts.
Keep the Mac and local account protected. When storage is locked or the pairing
differs, stop and check the original client. Never move a queue to a different
account. `send` uses that device key and the shared HTTPS upload route
`/api/sync/v1`. No new server secrets or ports are needed.

## Check, correct and remove

In **Journal**, open **Listening** below the entries and select **Show listening time**. Compare recorded
seconds and days with positive time among timed days for two adjacent weeks
ending on the Journal date. Differences in coverage affect comparisons.
Correct a saved day while consent is enabled. Leave unknown fields blank.
An owner correction prevents further client changes to the day. Withdrawal
works after revocation and permanently closes the day to replacement.
Previous revisions remain in account export until account erasure.

- If a receipt is lost, check `status`, wait at least a minute and repeat
  `send` with the original pairing. The same bytes survive restart. Only a
  matching receipt marks the pending revision acknowledged. If the clock
  moves backwards and the saved wait exceeds a minute, a manual retry is
  available immediately with the same pending bytes.
- A 409 stops the queue without advancing its cursor. Follow the
  [conflict procedure](#recover-after-a-409) below.
- On 400, 401 or 403 the request stays stopped. Check the format, account,
  expiry and consent. Follow [owner recovery](device-sync.md#owner-recovery-after-expiry-or-revocation).
- To stop or roll back, interrupt observation, revoke the client in Settings
  and disable the music consent. Remove Automation access in macOS Privacy
  & Security. Run `DoctorineMusic forget` to remove the local key, pending
  request and saved totals. Remove exported files separately. Revocation and
  account erasure cannot clear offline copies. Removing the executable and
  panel requires no schema rollback.

### Recover after a 409

1. Run `DoctorineMusic status 7 2`. Note the last receipt (zero before the
   first receipt), selected upload cursor if present, conflicting day and
   pending revision. Refresh **Settings → Connections → Phone and computer** for this same
   account and client. Check the client is still approved and music consent
   remains active. Stop if authorization expired or was revoked.
2. Compare the day and its latest revision in the signed-in owner session
   using [owner recovery](device-sync.md#owner-recovery-after-expiry-or-revocation).
   An owner correction or withdrawal can prevent a replay even if the
   original upload committed before its receipt was lost.
3. Run `DoctorineMusic recover 7 2 1`, replacing the last number with the
   **server cursor you verified**. It must equal the last receipt or be
   exactly one greater. Check the displayed day, revision and cursor before
   typing `YES`. The selection survives restarts. Only an upload receipt
   changes the last acknowledged cursor. Cancel if unsure. Other cursor
   values leave the queue stopped. Never guess or reuse a different pairing.
4. Recovery stores the original request separately, without treating it as
   acknowledged. You can now import and send other days at the reviewed
   cursor. Further imports or observations for the conflicting day can only
   be held for local review. They stay separate from the original revision
   across restarts. Inspect them with `status`. Reimporting an identical total
   adds no change. Held changes never upload automatically. `forget` removes
   all held data along with the pairing.

### Correct a cursor choice

Refresh Settings again for the same active grant. Review requires a held
conflict and no pending upload or stop. With a last receipt of zero, you can
change a mistaken selection of one back to zero using
`DoctorineMusic review 7 2 0`. Use the verified server cursor as the last
number. This leaves every held day local. A later receipt clears the selection.

If a request is pending, use `send` with its exact saved bytes. A timeout
does not permit changing its cursor. If an unrelated day gets a 409 because
the selection was stale, first use `recover` to hold that day at the newly
verified cursor. Then check the day and revision in the owner session.
Only select an unchanged day rejected under a manual cursor choice. Verify
the cursor alone caused the rejection and that the day has no saved record
or withdrawal. For example, with a verified server cursor of
one, run `DoctorineMusic review 7 2 1 2026-03-16`. Confirm the displayed
total and revision, then use `DoctorineMusic send 7 2`. This queues only
the named day with its original revision. The first conflict and its later
edits remain local. Neither command unlocks a 401 or 403.

### Resolve held edits

Review the original and later totals in `status`. A changed day stays local.
For an existing day, use the signed-in owner correction flow. A withdrawn
day stays closed. Owner corrections cannot create a missing day.

For a genuinely missing day with edits, keep the old queue intact and
preserve the source export. Verify the intended total with `preview`. If
you need to upload it, approve a fresh music-only client at cursor zero in
a separate local account for the same Doctorine owner. Import only the
verified missing day from the source. Never transfer the old key or queue.
If you cannot reproduce the total, retain the local observations for review.

Two consecutive lost receipts followed by owner changes can put the server
more than one step ahead of the last receipt. Leave that queue stopped.
Reconcile each day as above and revoke the old client. Use `forget` only
after preserving everything you need from that pairing.
