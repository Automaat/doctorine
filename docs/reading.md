# Reading with KOReader

The local importer is off by default. It runs once when invoked. Previewing
a CSV needs no account, key or network. Doctorine receives daily totals only.
Use Node 24 with the repository dependencies installed and SQLite's CLI.

## Prepare a timer export

Use a consistent offline snapshot of KOReader's statistics database from
each device. Close the reader first and include any uncheckpointed WAL when
making the snapshot. Work in a private directory outside the repository.
Export only the two timer columns from the
[KOReader Statistics plugin](https://github.com/koreader/koreader/blob/master/plugins/statistics.koplugin/main.lua).
Use native timer records only. Exclude periods with legacy migrated statistics
or manually estimated durations. The table cannot distinguish those estimates.

```sh
sqlite3 -readonly -csv -header -cmd '.once timers.csv' statistics.sqlite3 \
  'SELECT start_time, duration FROM page_stat_data;'
```

The header is `start_time,duration`. Both values are integers in seconds,
with the start relative to the Unix epoch. Never supply the database itself.
Do not include book details, file names, annotations, text or device identifiers.
Protect the CSV, local state and preview output as private records.

## Synthetic walkthrough

From the repository root, preview a synthetic export in a private temporary directory.

```sh
sample=$(mktemp -d)
sqlite3 "$sample/demo.sqlite" \
  'CREATE TABLE page_stat_data (start_time integer,duration integer);
   INSERT INTO page_stat_data VALUES (1767311940,120), (1767312000,90),
     (1767312200,40), (1767312400,0);'
sqlite3 -readonly -csv -header -cmd ".once $sample/demo.csv" "$sample/demo.sqlite" \
  'SELECT start_time, duration FROM page_stat_data;'
mise exec -- node scripts/reading.ts --zone UTC --from 2026-01-01 --to 2026-01-03 "$sample/demo.csv"
mise exec -- npx vitest run src/routes/journal/reading.test.ts
```

Expect 60 seconds on January 1 and 130 seconds across two sessions on
January 2. January 3 has no timer evidence. One zero-duration row is skipped.
The test splits the sample across two exports, simulates a scoped upload
and opens the SUI Reading panel for January 2. It requests the totals only
after a click. The second apply reports zero changes and sends no request.
Remove the sample after use.

## Interpret the results

- Select an inclusive window of 1–100 days and one IANA time zone for all
  exports. Supply all devices together as positional CSV paths. The adapter
  unions overlapping and adjacent intervals, then splits them at local midnight.
  Each contiguous span counts once per day it touches. Gaps contribute no time.
  The offset is measured at day start. Clock changes affect elapsed seconds.
- KOReader records timer duration under its configured timing limits. It
  cannot establish attention. Opening a book, page counts and gaps between
  events provide no duration. Missing, malformed, zero, negative and over-24-hour
  timers are skipped and counted. A missing file or wrong header stops the run.
- Coverage is always partial. A day without a valid interval stays unavailable.
  Regularity is a lower bound on reading days in the selected window. The
  Journal shows the trailing seven days ending on its selected date, including
  partial days and days without duration. An explicit zero from an owner
  correction counts as known. Withdrawals never count as activity.
- The preview names KOReader. In the Journal, **Źródło i szczegóły** (Source
  and details) shows the paired device as the source, the saved version
  and the number of partial days. The sync protocol carries no reader name,
  time zone name, individual intervals or book metadata. A plain preview assumes an
  empty import history. Use the paired preview to compare with local receipts.

## Opt in and apply

1. In **Ustawienia → Zgody → Komputer i aplikacje** (Settings → Consents →
   Computer and apps), turn on **Czytanie** (Reading). Open **Ustawienia →
   Połączenia → Telefon i komputer** (Settings → Connections → Phone and
   computer). Choose **Połącz urządzenie** (Connect a device), select only
   Reading and choose **Utwórz klucz** (Create key). Follow
   [device pairing](device-sync.md#pair-and-disconnect). Keep the key in
   protected storage. Use the displayed account number for `--account`,
   device number for `--client` and reading consent version for `--consent`.
2. Use one private directory (mode 0700, owned by you) per pairing outside
   the repository on a local disk. Pipe the key from a protected store on
   standard input. Never pass it in arguments or put it in the queue.
   Replace the synthetic values and paths below. The origin must be a trusted
   HTTPS origin without a trailing slash, path, credentials or query. Use the
   same zone and pairing arguments on every run. Create the private directory
   before the first paired preview, for example with `mkdir -m 700 "$HOME/.reading-sync"`.

```sh
mise exec -- node scripts/reading.ts --zone UTC --from 2026-01-01 --to 2026-01-03 \
  --origin https://example.invalid --account 1 --client 2 --consent 3 \
  --state "$HOME/.reading-sync" "$HOME/timers.csv" < "$HOME/.protected/reading-key"
```

3. Inspect the paired preview, especially skipped rows and replacements.
   Add `--apply` to submit the changed days. Add `--replace` too for a
   correction. Each replacement covers the entire day, so include every
   contributing export. The client starts at cursor zero. Each changed day
   advances its own revision once. Missing days never delete older records.
   Open **Dziennik → Wpisy** (Journal → Entries), select the date and choose
   **Pokaż czas czytania** (Show reading time) in **Czytanie** (Reading).
   Changing the account, day or consent clears the panel. Choose the action
   again to load that selection. If the account changed during a request,
   reopen the journal. Turning off consent keeps saved history available.
   Use [owner recovery](device-sync.md#owner-recovery-after-expiry-or-revocation)
   with family `reading` for withdrawals or an owner correction. Owner edits
   take precedence. The importer compares against local receipts only.

## Recovery and rollback

- The private state stores confirmed totals, the cursor and at most one
  pending batch. Its binding covers origin, account, client, reading grant
  revision, zone and key. Never reuse this state with a new pairing.
- After an interrupted upload, a missing receipt or a server error, keep
  the state. With the original active grant, repeat the paired command using
  `--apply --retry` and omit dates, CSV paths and `--replace`. This retries
  the original batch at its original cursor. There are no background retries.
  If a process crashed, confirm it exited before removing a stale empty
  `reading.lock` directory or incomplete `reading.json.new`. Keep `reading.json`.
- A 4xx pauses the queue without advancing its cursor. A 401 or 403 is
  terminal. Stop on revocation, changed account or lost state. Never move
  requests to a replacement key or grant. Follow
  [sync recovery](device-sync.md#conflicts-and-recovery).

### Reconcile a 409

With the original authorization still active, open the paired device's
**Szczegóły techniczne** (Technical details) in Settings. The displayed
**pozycja** (position) is the client cursor. Compare **every** pending day
with its latest revision and values in the signed-in account. If the result
is uncertain, stay paused.
Only the owner can classify conflicts. The importer never infers acceptance
from a 409. Use the original pairing arguments without the date range,
exports, `--replace` or `--retry`. Repeat `--conflict-day` for every disputed
day. These examples assume local cursor 1 and two pending days.

- If Settings still shows 1, use `--apply --archive-conflict-at 1 --conflict-day 2026-01-01`.
  The January 2 total stays pending at its original revision and cursor.
  Use the paired `--apply --retry` command to send only the remaining batch.
- If Settings shows 2 after a lost receipt and the January 2 total matches,
  use `--apply --archive-conflict-at 2 --conflict-day 2026-01-01 --ack-day 2026-01-02`.
  Name every verified unaffected day with `--ack-day`. The importer holds
  those observations provisionally and selects cursor 2 for the next upload.
  The last receipt and its saved revisions remain unchanged.

Neither reconciliation command sends data. Other cursors, duplicate or
unknown days and incomplete classifications at the next cursor leave the
queue paused. Review the reported pending count before importing again.
Only a matching server receipt advances the saved cursor. Until then,
`cursor` is the last receipt and `selectedCursor` is the reversible choice.
Paired previews list disputed dates under `heldDays` separately from
uploadable totals. Even with `--replace`, later imports keep the original
dispute and latest local proposal for each held date in private state.
Handle the original dispute and any edits in Doctorine. Other dates
continue syncing normally.

### Correct a cursor choice

Refresh Settings and compare the affected days again. Use the same pairing
and omit dates and exports. The selection survives restarts. The only choices
are the last receipt number and one higher.

- If you selected 2 but Settings shows 1, use `--apply --select-cursor 1`.
  This restores the unaffected rows at their original revisions. Send them
  with `--apply --retry`. If you selected 1 and Settings shows 2, use
  `--apply --select-cursor 2` with `--ack-day` for each verified unaffected
  day. These selection commands alone never send a request.
- If an edit to a provisionally acknowledged day got a 409 at cursor 2,
  name the edited day with `--conflict-day` when archiving the rejection.
  If Settings shows 1, returning to 1 restores the original revision for
  `--apply --retry`. The rejected edit stays local under `heldDays`, even
  after that retry succeeds. Review it in Doctorine before correcting the
  saved total. Reimporting the original values does not erase the proposal.
- If an unrelated January 3 import already got a 409 at the wrong cursor,
  first set that day aside using the refreshed cursor, for example
  `--apply --archive-conflict-at 2 --conflict-day 2026-01-03`.
  Set aside every day rejected on an attempted upload one ahead of the
  last receipt. Finish any outstanding unaffected rows first.
  Refresh Settings again and confirm that the original client and grant
  remain active. Review the rejected day in the signed-in account. Verify
  that only the cursor caused the rejection and that no saved revision or
  withdrawal exists. Then use a separate invocation with
  `--apply --select-cursor 2 --retry-day 2026-01-03 --confirm-unsaved`.
  This confirmation is yours. The upload key cannot read account history.
  The command sends only the unchanged January 3 total at revision 1.
  A matching receipt releases only that day.
- Only an unrelated, previously unsaved day rejected while a manual cursor
  was already in use qualifies. The original dispute, earlier saved days
  and older holds without that evidence stay local. An identical reimport
  leaves eligibility unchanged. A change to the offset, duration or session
  count keeps the day local even after reimporting the original values.
  Neither `--replace` nor `--confirm-unsaved` overrides these restrictions.
- If a retry of the original unaffected rows gets a 409 after a lost
  receipt, compare those days too. At the next cursor, use
  `--archive-conflict-at` with `--apply` and name every verified row with
  `--ack-day` and any disputed row with `--conflict-day`.
- While a request awaits a receipt, cursor changes and individual retries
  are locked. Use `--apply --retry` with the original grant to replay that
  exact batch. Neither recovery action unlocks a 401 or 403.

### Disconnect

- To disconnect, revoke the client and reading consent, stop running the
  importer and erase its key, state and exports. Account export includes
  saved revisions. Account erasure removes server history but cannot remove
  offline files. No schema change is needed. To roll back, disconnect first,
  then remove the adapter and panel. Existing records remain available through
  the aggregate API until account erasure.
