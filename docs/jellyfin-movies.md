# Jellyfin movie totals

DoctorineMovies is a foreground command for macOS 14 or later. Nothing runs
on install or starts in the background. Use a private terminal and one Mac
per Doctorine account. Build from the repository root with Swift 6.

```sh
swift build --package-path macos --product DoctorineMovies
```

The commands below use the executable in `macos/.build/debug/`. Keep its
location stable for Keychain access.

## Pair

1. Use a trusted HTTPS origin for each service, with no path prefix, query,
   embedded credentials or redirect. Use an ordinary Jellyfin user with
   remote control of other users disabled. The client needs only
   [GET /Users/Me](https://github.com/jellyfin/jellyfin/blob/master/Jellyfin.Api/Controllers/UserController.cs)
   and [GET /Sessions](https://github.com/jellyfin/jellyfin/blob/master/Jellyfin.Api/Controllers/SessionController.cs).
   Use a dedicated, revocable per-user token. Never use an administrator,
   server API key or another person's login. A normal Jellyfin session can
   have broader permissions. For enforced read-only access use an operator
   managed HTTPS gateway with a separate user-bound credential restricted to
   those two GETs. Keep headers and bodies out of logs. Leave the client off
   if per-user access is unavailable.
2. In **Settings → Consents**, enable **Jellyfin films**. In **Settings →
   Connections → Phone and computer**, choose **Connect a device** and select
   only **Jellyfin films**. Keep the one-time key visible only while transferring
   it. In another tab, open **Journal → Jellyfin films → Jellyfin connection**
   and choose **Check movie pairing**. Match the device number and check the
   account, consent version and position (cursor) of zero. Check for changed
   consent in Settings before proceeding. Enter numbers without grouping spaces
   or commas at the prompts.
3. Run `DoctorineMovies pair`. Enter the Doctorine origin, device key, account
   number, client number, movies consent revision, Jellyfin origin and user
   token at the hidden prompts. Never put secrets in command arguments or
   environment variables. Hide the displayed key. Pairing verifies the
   Jellyfin user. Doctorine checks the device grant on upload. The upload
   key cannot inspect its own scopes.
4. Pairing stores the pinned Jellyfin user ID, credentials and settings
   in local Keychain. A separate Keychain entry holds the account, client,
   purpose, consent revision, pairing identifier, daily totals, cursor and
   any unconfirmed batch. Locked or unavailable storage stops the operation.
   Other clients have independent state.

## Observe and review

- Run `DoctorineMovies observe` during playback. Stop with Control-C before
  running another command. The first poll establishes a baseline. Each
  subsequent poll follows a ten-second wait. Each read rechecks the user
  and policy. Network errors stop observation. No history is fetched.
- Use `DoctorineMovies preview` to inspect local totals and any unconfirmed
  request. It makes no network requests. Run `DoctorineMovies sync` explicitly
  to send one queued day, oldest first. Preview again and repeat for remaining
  days. Later changes replace the full day at its next revision.
- In Journal, select the day and choose **Refresh movie totals**. **Withdraw
  movie totals** permanently retires that day after confirmation. Owner reads
  and withdrawal still work after consent revocation. The device key grants
  neither action. Use [owner corrections](device-sync.md#owner-recovery-after-expiry-or-revocation)
  for mistakes.

## Coverage

Supported players report a primary user, stable session and movie IDs,
`NowPlayingItem.Type = Movie`, a UTC playback check-in, pause state and
position ticks. Only the paired primary user's sessions qualify. Shared
sessions attributed to someone else, episodes and incomplete records are
ignored. Media metadata, session IDs and positions stay in memory during
observation. Preview and uploads include no titles, paths or playback IDs.

- **Observed playbacks** counts a movie once per local day in each run when
  two reports show qualifying progress, even for a partial play. A replay or
  client handoff during the same run adds eligible time without increasing
  that count. Each new session needs two reports. Restarting observation
  clears the in-memory IDs, so resuming the same movie can count again that
  day. The sync field `movies` carries this partial count. Exclude it from
  unique-movie totals and analyses requiring uniqueness.
- **Watching time** counts the union of whole-second intervals between
  consecutive unpaused check-ins for the same session and movie. Check-ins
  must be at most 30 seconds old. Check-ins and polls must each be 1–30
  seconds apart. Forward progress must match elapsed time within two seconds.
  This excludes stalls, backward seeks and large jumps. Small seeks or
  brief pauses between reports can go undetected. Irregular reporting and
  speed changes can undercount. After a restart with saved totals or a long
  polling gap, only time from the first new poll onward is eligible. A late
  report cannot fill that gap or add earlier seconds a second time.
  Runtime never contributes.
- Duplicate reports and overlapping streams share elapsed seconds. Different
  concurrent movies each count. Intervals split at local midnight using the
  Mac's time zone at launch and the offset at each day's start. Keep client
  and server clocks aligned. Each day is partial. An unobserved day has no
  record. There is no backfill for offline playback or missing reports.
- Restarting observation in another time zone can assign a different
  midnight offset to a date already saved. Observation then stops at the
  first qualifying interval. The cursor message also covers this case.
  Leave the saved day intact. Resume in the original zone or on a day without
  a conflicting offset. Do not quarantine a day for a time zone change.

For example, one movie observed for 20 seconds, then for 25 more seconds
on another player after restarting the observer, gives **2 observed
playbacks**, **45 seconds** and **partial** coverage. Replaying a committed
upload after a lost response leaves both values unchanged.

## Recovery and removal

- If Doctorine is offline or the receipt is missing, wait at least one minute
  and retry `sync` with the original pairing. The client saves the exact body
  before sending and advances only on a matching receipt. New observations
  remain queued separately from the unconfirmed request.
- On conflict (409), compare `preview`, the saved day in Journal and the
  client cursor in Settings. A lost receipt followed by an owner correction
  can invalidate a replay. Run `DoctorineMovies quarantine` and enter the
  position shown for this client only if it is N or N+1 as described below.
  The conflicting day and its later edits stay local. Resolve owner corrections in Doctorine.
- The last acknowledged cursor N starts at zero. Selecting N or N+1 does
  not acknowledge any day. To correct a mistaken selection after a restart,
  run `DoctorineMovies review`, enter the verified cursor and leave the day
  blank. Only a matching receipt advances the acknowledged cursor.
- If the displayed position is above N+1, stop syncing. This can happen
  when two uploads commit, each loses its receipt and the owner edits each
  day before replay. Both `quarantine` and `review` refuse N+2. Do not guess
  a lower position or undo the owner's changes. Use `preview` to inspect
  retained totals. This pairing cannot resume uploads at that position.
  Keep the local data until you have reviewed everything you need. To start
  over, disconnect the device, revoke the Jellyfin credential and only then
  run `remove`. **This permanently deletes all local totals, including held,
  queued and unconfirmed days.** A new pairing starts empty.
- If an unrelated day received a 409 after a manual cursor selection,
  verify the cursor again and quarantine that second conflict. The client
  retains the rejected aggregate and whether the cursor was selected manually.
  Only an unchanged first revision rejected on a manual selection can appear
  as **held for review**. Original conflicts, edited days, previously
  acknowledged days and older holds without that evidence stay local.
- Check Journal to confirm the unrelated day was never saved. Run `review`
  with the verified cursor, enter **only that day** as YYYY-MM-DD and type
  `RETRY` to confirm. Check `preview`, then run `sync` to send the original
  aggregate at the corrected cursor. Review cannot replace a request awaiting
  a receipt. A refused or cancelled selection leaves all holds in place.
- A rejected request (400) keeps its original bytes and stops uploads.
  Check the account and request format. This response gives no evidence
  of a cursor change. Never invent a revision or move data to another grant.
- On account change, disconnect, expiry or rollback, stop observation, revoke
  the client in Settings and invalidate the dedicated Jellyfin credential.
  Revoke movies consent to end the purpose across all clients. Remote
  revocation cannot reach an offline process. A denied read or upload
  (401/403) pauses the pairing. Review uncertain writes in Doctorine.
- Run `DoctorineMovies remove` to delete both movie Keychain entries,
  including pending data. Remove the executable if uninstalling. A new
  pairing starts empty. Device grants expire after 30 days. Removing local
  state leaves past uploads in the account's existing revision history and
  export. Account erasure removes server records but cannot clear the Mac.
  No server migration or rollback is needed.

## Synthetic checks

`swift test --package-path macos --filter DoctorineMoviesTests` uses generated
responses and injected storage and upload operations. The panel tests run with
`npm run test -- run src/routes/journal/MovieTotals.test.ts`. Neither suite
uses a live account, player or Keychain entry.
