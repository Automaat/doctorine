# Photography in Journal

The optional Lightroom Classic plug-in runs only when invoked. It previews
one selection on the Mac. The separate Doctorine client queues one day at
a time and sends only on confirmation. Nothing runs in the background.
There is no Adobe sign-in, cloud API, catalog file access, server plug-in,
new port or server credential. Lightroom cloud, mobile and web are unsupported.

## Pair on a trusted Mac

1. Turn on **Lightroom** under **Settings → Consents**. In
   **Settings → Connections → Phone and computer**, connect a fresh client
   with **Lightroom** alone. Use a separate client from the work collector.
2. Build the client with `swift build --package-path macos --product DoctorinePhotography`.
   In a private interactive terminal, run
   `macos/.build/debug/DoctorinePhotography pair`. Enter the trusted bare
   HTTPS origin, account number, new client number, approved photography
   consent revision and one-time device key at the hidden prompt. Check the
   revision in the client's scopes under [Device sync](device-sync.md#session-api).
   Never pass a key as an argument or put it in a file. Hide it in Settings.
3. Pairing saves a separate local Keychain item for the key and another for
   the grant and queue. Access is checked on upload. If Keychain is locked,
   unlock it before continuing. Use a private terminal without transcripts
   or session recording. The preview and upload confirmation show daily totals.

## Preview and send

1. Add `lightroom/Doctorine.lrplugin` in Lightroom Classic's Plug-in Manager.
   Select originals for the days you want to summarize, including both sides
   of midnight for sessions across days. Invoke **Library → Plug-in Extras →
   Preview photography totals** and approve this read once. No selection,
   cancellation or failed access produces no handoff. Select at most ten
   distinct days including edits.
2. Inspect each row. For example, `LRC1 2026-01-03 60 3 1 60` means the
   local date, UTC offset in minutes at day start, three captures, one last
   edit and 60 inferred seconds. A dash means unknown. Verify the dates and
   offsets before proceeding. Close the preview to discard it.
3. Run `macos/.build/debug/DoctorinePhotography queue`. Verify the displayed
   account, client, consent revision and origin. Type one complete row at
   the prompt. Avoid shared clipboards. Review the parsed values and type
   `SAVE` to queue offline. A pending day cannot be overwritten.
4. Run `macos/.build/debug/DoctorinePhotography send` once online. Check the
   destination and exact batch, then type `SEND`. The client uses the
   [device upload protocol](device-sync.md#upload-protocol-v1) with
   `photography` alone. After a matching receipt, repeat for each other
   day. Open the date in Journal to see coverage, counts and durations.

To update a day, select the **whole set** of originals for that day again,
including the earlier photos. The client keeps the latest accepted daily
aggregate and revision per day in this pairing's Keychain queue. Identical
totals and offset need no upload. A changed row replaces the entire day at
the next revision. Check the previous totals before saving. Only a matching
receipt updates the local record. For older uploads without a local record,
review the saved day in Doctorine and use owner correction.

## What gets counted

- The [Classic selection API](https://lrc.mcor.dev/modules/LrCatalog.html)
  can return the filmstrip when nothing is selected. The plug-in first
  requires an active photo. It omits videos and virtual copies. A transient
  in-memory set of catalog-local numbers prevents repeated references to the
  same original from counting twice. Separate catalog records for copies
  cannot be matched without more data. No identifiers leave the selection
  pass. No photos, thumbnails, names, locations, EXIF blocks or individual
  timestamps enter the preview or queue. There are no catalog writes.
- The [photo metadata API](https://lrc.mcor.dev/modules/LrPhoto.html)
  supplies capture time (`dateTimeOriginal`). An edited original contributes
  at most once on its latest edit day (`editCount` positive and
  `lastEditTime` present). These are snapshot counts, not a history of
  editing actions. Import time is unavailable. Neither edits nor digitization
  stand in for imports or captures. Missing values stay unknown. All days
  have partial coverage. Days without usable observations are omitted.
- The plug-in uses [local day boundaries](https://lrc.mcor.dev/modules/LrDate.html)
  on the Mac. It sorts captures to whole seconds and sums only positive
  gaps up to and including 15 minutes. A longer gap ends the session.
  A gap across midnight is split at midnight. Simultaneous shots still
  count separately. A lone capture gives no duration. The estimate excludes
  time before the first and after the last capture. Catalog clock errors
  and a different computer time zone affect the result.
- With separate Journal consent, add a timed **Hobby** entry with activity
  **Photography** or **Fotografia**. The signed-in panel combines overlapping
  current entries once and clips them to the day. Split overnight sessions
  manually if the offset changes across midnight. Without an unambiguous
  split those entries are omitted. Journal time takes precedence over a
  saved observed value. Estimates and observed times are displayed separately.
  The panel never adds work editing time. The device key cannot read Journal.
- [Life comparisons](life-comparisons.md) use separate measures for
  `observed_seconds` and `inferred_seconds`. A selected set of photos
  supplies only partial coverage, so its estimate cannot establish a full
  day or zero activity. The Journal panel computes hobby time for display
  without copying it into device totals.

## Recovery, revocation and rollback

- After network loss, a missing or unexpected receipt, a redirect, HTTP
  404, 408, 425, 429 or a server error, wait before retrying `send` with
  the same grant. The client never follows redirects.
  The exact pending bytes and cursor survive a restart. A matching receipt
  advances the cursor once. An identical submission at the same revision cannot
  add a second daily total.
- **409 conflict.** The client pauses without advancing the cursor. Run
  `macos/.build/debug/DoctorinePhotography reconcile` to see the pending
  batch. Sign in at the displayed origin, review the latest photography
  revision for that day and refresh **Settings → Connections → Phone and computer**. Check
  that the original client and photography consent are still active.
  Enter the confirmed account, client, consent revision and server cursor.
  Type `RECONCILE` only after verifying all four. This local command does
  not read the server. Cancel if access ended or the records disagree.
- **Check the cursor.** The client shows the last receipt (initially zero)
  and the upload cursor separately. Only a matching receipt changes the
  first number. The upload cursor can equal it or be exactly one higher
  after a lost receipt. To correct a typo or stale choice, run `reconcile`
  again, even after restart. You can change the choice before a queued
  request is sent. Once attempted, a request with an uncertain outcome
  must be retried unchanged.
- **Cursor outside that range.** Two lost receipts with intervening owner
  corrections can leave the server more than one ahead. Stop and keep the
  queue paused. Never guess a cursor. Review each pending day and held edit
  in the owner session before clearing local data. Revoke the old client,
  then pair a fresh client for new days only.
- **Keep the original day local.** Use
  `macos/.build/debug/DoctorinePhotography conflicts` to review the held
  batch and later local edits in Keychain. Further `queue` submissions for
  that day append local edits, even while another day is pending. They
  never enter an upload or change a revision. Make any
  [owner correction](device-sync.md#owner-recovery-after-expiry-or-revocation)
  separately in Doctorine.
- **Retry a different day.** If the selected cursor caused another 409,
  run `reconcile` with the corrected cursor to hold that second batch.
  Verify in Doctorine that the second day has no saved revision, including
  a withdrawal. With no upload pending, run
  `macos/.build/debug/DoctorinePhotography retry`, enter only that date,
  review the rejected batch and reconfirm the active grant and cursor.
  Type `RETRY` to queue that one unchanged day with its original revision.
  Only days rejected on a manually selected cursor without later local
  edits qualify. Run `send` to review and authorize the upload separately.
  Neither command releases the original conflict.
- **401 or 403.** The old queue stays locked even if consent is granted
  again. Reconcile saved data in the owner session before clearing and
  pairing afresh. Other permanent client errors also stay paused. Never
  transfer queued data to another grant. Stop before changing accounts.
- To disconnect, revoke the client in Settings and disable photography
  consent in Journal. Disable or remove the plug-in. Run
  `macos/.build/debug/DoctorinePhotography clear` and type `CLEAR` to delete
  both local Keychain items, including accepted totals, unsent days, conflicts
  and local edits. Review held versions first. Clear terminal
  scrollback. The empty home-directory lock file contains no records.
  Remove the client to roll back. No schema change is involved.
- Revocation preserves history. Withdraw a saved day in the owner session.
  Account export and erasure include the existing device aggregate records.
  Erasure cannot clear offline copies, so clear each Mac separately.

## Synthetic checks

From the repository root, run `mise exec lua@5.5.1 -- lua lightroom/test.lua`,
`swift test --package-path macos --filter PhotographyTests` with the Swift
Testing framework available, and
`npm run test -- --run src/lib/PhotographySummary.test.ts`. The synthetic
SDK selection produces [three daily rows](../lightroom/preview.txt). The
client tests check the exact [aggregate](../lightroom/aggregate.json) used
by the panel test, transient retries, both valid conflict cursors, refusal
of other cursors or grants, terminal denial, and recovery after an incorrect
cursor choice in either direction across restarts. These checks do not open
Lightroom, Keychain or a network connection.
