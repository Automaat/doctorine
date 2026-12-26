# Google Calendar on a Mac

Collection is off by default. The Mac command reads selected Google calendars
only during an explicit preview. It saves a reviewed batch locally. Upload is
a separate command. There is no background job, new Doctorine endpoint, server
credential, deployment setting, permanent listener or schema migration.

## Prepare a dedicated client

Use a private Mac user account, macOS 14 or newer, Swift 6, an unlocked
Keychain, the system browser and a private terminal without recording. The
instructions below use the `macos` directory. Run `swift build --product DoctorineCalendar`
and use `.build/debug/DoctorineCalendar` for the commands below. Keep the
same executable and local user so Keychain can recognize the client.
The Calendar and Work targets share the package and upload code. Their
pairings and queues are independent. See [macOS build and test](macos.md#build-and-test)
for the standalone Swift Testing plugin path.

Before pairing, have the operator verify the [HTTPS proxy configuration](device-sync.md#pair-and-disconnect).
Use the same trusted HTTPS origin for pairing and upload. The TLS terminator
must overwrite `X-Forwarded-Proto` with `https` on both POST routes,
`/api/sync/clients` and `/api/sync/v1`. SvelteKit must use
`PROTOCOL_HEADER=x-forwarded-proto`. Check the route configuration before
issuing a key. A successful pairing alone cannot prove the upload route
is configured the same way.

1. In Doctorine turn on **Google Calendar** in **Settings → Consents** and open
   **Settings → Connections → Google Calendar**. Under **Phone and computer**, connect
   a fresh client with **only** that purpose. Keep its one-time key separate
   from the work tracker. Do not copy it into chat, a file or shell arguments.
2. Select **Show the numbers for the Mac** on the calendar page. Check
   account number, client number, consent revision, cursor zero and UTC expiry.
   Use `.build/debug/DoctorineCalendar pair`. Enter the trusted bare HTTPS
   origin, those exact values and the matching one-time device key. The origin
   and key prompts do not echo. Hide the key in Settings. Pairing is local.
   Upload-only keys cannot look up their own grant. Check the displayed
   account and client against Settings before previewing or uploading.
3. Separately, the operator needs a Google Cloud project with Calendar API
   enabled, its OAuth audience and allowed users configured and a **Desktop app**
   OAuth client. Keep its downloaded JSON in a private, owner-readable location
   outside the checkout, sync folders and build artifacts. No registration,
   credential or live Google account is required for tests.

The [Google desktop authorization flow](https://developers.google.com/identity/protocols/oauth2/native-app)
uses a fresh state and PKCE S256 challenge. The Mac opens the system browser
and accepts one callback on a randomly assigned IPv4 loopback port. Empty
connections close immediately and idle ones close after two seconds. The
listener closes before token exchange, on failure, on cancellation or after
three minutes. Control-C stops the command. No external bind or port
forwarding is needed. The installed client ID and any client secret stay
local to the Google flow. The sole requested scope is
`https://www.googleapis.com/auth/calendar.events.readonly`. Google grants
access across calendars. The Mac restricts requests to your explicit list.
Access tokens stay in memory, and each preview requires authorization.

## Preview and refresh

Run `.build/debug/DoctorineCalendar preview`. Confirm the client is still
active, enter the Desktop JSON path, an inclusive range of 1–31 dates and
up to ten calendar IDs, one per hidden prompt. Use `primary` for the main
calendar. End the list with a blank line. Confirm sign-in and choose the
intended Google account. Use the same calendar set and Mac time zone on
refresh. Changing either can replace a complete day with different totals.

- The Mac requests expanded instances from
  [Google Events.list](https://developers.google.com/workspace/calendar/api/v3/reference/events/list).
  It follows every page. Each refresh rebuilds the range, including moved
  exceptions and removals. A transient hash of the iCalendar UID and
  original instance time deduplicates shared copies. Differing copies,
  permission loss, missing pages or unusable event boundaries stop the
  preview. Unavailable data never replaces a saved day with a zero.
- Cancelled and transparent events contribute nothing. A meeting is a
  timed, busy event of the default type, including tentative events. It
  counts once on its start day. This is a workload estimate. It does not
  infer attendance or distinguish personal appointments from meetings.
  A zero-duration timed meeting counts once and adds no occupied time.
  The client requests neither attendees nor titles, descriptions, places
  or meeting links.
- Busy seconds are the union of occupied spans clipped at Mac-local
  midnights. All-day dates are floating with an exclusive end. The query
  pads boundaries to cover differing calendar zones. Elapsed time and the
  offset at day start account for clock changes. A successfully observed
  empty day has zero meetings and zero busy seconds.
- Set leave and workday independently per day. Enter `1` for yes, `0` for
  no, `?` for unknown or return to keep the last acknowledged designation.
  Unknown fields are omitted. No title, weekday or schedule rule assigns
  these flags. Review the changed days before confirming the local queue.
  Repeating an unchanged preview creates no batch.

### How the Mac confirms an empty page

The Mac requests only `nextPageToken` and selected fields inside `items`.
Google's [Events.list reference](https://developers.google.com/workspace/calendar/api/v3/reference/events/list)
allows a page with no events even when more results follow. Neither that
reference nor the [partial response guide](https://developers.google.com/workspace/calendar/api/guides/performance#partial-response)
guarantees an explicit `"items": []` for this selection. Google's
[Python quickstart](https://developers.google.com/workspace/calendar/api/quickstart/python)
defaults a missing list to empty in an example without a field selection.
It gives no way to distinguish `{}` from an incomplete response here.

The Mac therefore requires HTTP 200 and an explicit `items` array on every
page. The preview stops on a missing, null or malformed array, a trailing
comma, a duplicate or unexpected top-level field such as `error`, or a
null, blank or repeated page token.
Even after an empty array, the Mac [follows each page token](https://developers.google.com/workspace/calendar/api/guides/pagination)
until the token is absent. Only after every selected calendar finishes can
the preview report zero activity for a day. If Google omits the array on
an empty calendar, the preview stops and the saved totals stay intact.

## Send or recover a batch

Run `.build/debug/DoctorineCalendar status` to review the pairing and queue.
Keychain holds the device key and its original origin, account, client,
consent revision and expiry. A mismatch with the encrypted queue stops use. The encrypted file
`~/Library/Application Support/DoctorineCalendar/queue.v1` binds the
account, client, consent revision, expiry, original origin, cursor, last
acknowledged totals and pending request to that key. Keep the terminal
private because it displays aggregates. The Google configuration, calendar
IDs, raw events and Google credentials are absent from this file.

Run `.build/debug/DoctorineCalendar upload` and confirm the account, grant
and totals. The [device protocol](device-sync.md) sends only account,
cursor and calendar aggregates over HTTPS to `POST /api/sync/v1`. The
client records the exact pending bytes before sending. A matching next
cursor in a successful response acknowledges the batch automatically.
One batch can be outstanding.

- For an unsent batch use `discard` to delete it locally, or `upload`
  later. While offline, keep the encrypted batch in place.
- After a lost receipt, a server error or a 4xx other than 400, 401, 403
  or 409, wait at least 30 seconds and use `upload` with the original
  pairing. Fix any intermediary error such as 405 or 421 first. An earlier
  attempt may have committed. Keep the batch intact and retry the exact
  bytes, even after restart. Never reassign it to another device, key or
  account. If the Mac clock moves back and the saved deadline is more than
  30 seconds away, the next explicit upload starts a fresh 30-second delay.
- A 401 or 403 stops this client permanently, including a 403 from the HTTPS
  proxy. Repairing the proxy does not resume a rejected queue. Keep the
  original Keychain item and encrypted file intact. Do not erase or rebind
  them. Use `status` to compare each pending day, revision and value with
  **Show days** and the client cursor in **Phone and computer**. Consult
  account export for earlier revisions. Preserve confirmed history and
  resolve discrepancies through the [owner session](device-sync.md#owner-recovery-after-expiry-or-revocation).
  Leave unresolved dates quarantined. After reconciling and checking the
  proxy, revoke the old grant. A new client can submit new days only.
- For a 400, correct the inputs. Use `discard` only after confirming that
  Settings still shows the local cursor.

### Recover after HTTP 409

The client pauses the original request without advancing its cursor.
For example, the server can commit two days together, lose the receipt,
then reject an exact retry because the owner corrected one day. A timeout
or cursor number alone never confirms a write.

1. In Settings verify the original account, active client, consent revision
   and cursor. Compare every day in `status` with **Review totals**. Use
   [owner recovery](device-sync.md#owner-recovery-after-expiry-or-revocation)
   for full payloads and account export for earlier revisions. If you cannot
   verify the whole batch, leave it paused.
2. Run `.build/debug/DoctorineCalendar recover`. Enter the server cursor
   for the original client. The only choices are the last confirmed receipt
   (zero initially) or one higher. The choice sets the next upload position.
   Only a matching server receipt advances the confirmed cursor.

   **Stop if the server cursor is outside those two choices.** For example,
   after two lost receipts, each followed by an owner edit and a 409, the
   server can be at 2 while the last confirmed cursor is 0. Do not guess a
   cursor or use `correct` to force a retry. Keep the encrypted queue,
   original Keychain item and later local edits intact. Never erase or
   rebind them. Reconcile each pending and held day with the owner history
   and account export. Preserve saved revisions and leave unresolved dates
   paused. After reconciliation, revoke the old grant. A new client can
   submit new dates only.

3. Enter `hold` for conflicting, already saved or uncertain days. When the
   server cursor differs from the rejected request, hold the entire batch.
   At the same cursor you can enter `retry` for each verified missing,
   unaffected day. The next upload includes only those days at the original
   revisions. Return at a day prompt cancels the review. Confirm to save it
   locally. Nothing is sent by this command.

Held dates stay out of automatic batch preparation. The encrypted file keeps
the original conflict and the latest local preview you explicitly save for
that day. Review both with `status` after restart. Resolve owner corrections
and withdrawals in Doctorine. Other dates continue independently.

### Correct a mistaken cursor

If the selected position was one too high or one too low, refresh Settings.
For another 409, use `recover` to hold those days first. An outstanding
request without a receipt must finish exact replay before you can correct
the cursor. With no pending batch, run `.build/debug/DoctorineCalendar correct`
and enter the refreshed server cursor. Press return at the date prompt to
change just the upload position. Both choices remain relative to the last
confirmed receipt, even across restarts.

For a held date that is **verified missing** or **still matches the original
revision and values**, run `correct` and enter that date. Review the original
values before running `upload` separately. This replays the original row.
An identical current row from the same client is idempotent. Only a matching
receipt releases that date. If the local preview changed, the client then
queues those changes at the next revision for a separate explicit upload.
Other held dates stay untouched. Do not retry owner edits or withdrawals.
Stop for expired
or revoked clients. A 401 or 403 cannot be cleared with `recover`, `correct`
or `discard`.

## Revoke, erase or roll back

Stop the command and disconnect the client in **Phone and computer**. Withdraw calendar
consent to stop all clients for this purpose. Remove the app separately in
[Google Account connections](https://myaccount.google.com/connections).
Use `.build/debug/DoctorineCalendar erase` to remove the calendar Keychain
item and encrypted file, then remove the private OAuth file when no longer
needed. Remove the executable to uninstall. No background service remains.

**Review totals** shows the latest owner-visible revisions and supports
confirmed terminal withdrawal. [Owner recovery](device-sync.md#owner-recovery-after-expiry-or-revocation)
covers corrections. Previous revisions remain in account export. Server
account erasure removes synced records and client grants. Clear local copies
and backups separately. To roll back, disconnect first and return to the
previous client and UI. Keep the device-sync schema and history intact.
