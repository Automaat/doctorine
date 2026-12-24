# Work and hobbies on macOS

DoctorineWork is a local SwiftUI application for macOS 14 or later. It starts
paused with no selected categories. There is no login item, installer or
background service. The app uses only the [device sync](device-sync.md)
`work` scope. It cannot read history or change manual entries.

## Build and test

Use a Swift 6 toolchain with the macOS SDK. From the repository root run

```sh
swift build --package-path macos
swift test --package-path macos
```

These commands do not start collection. The tests use synthetic foreground
samples, disposable storage, a fake Keychain and simulated upload responses.
If the standalone Command Line Tools cannot locate `TestingMacros`, supply
the installed plugin directory explicitly.

```sh
swift test --package-path macos -Xswiftc -plugin-path -Xswiftc "$(xcode-select -p)/usr/lib/swift/host/plugins/testing"
```

## Opt in

1. Run `swift run --package-path macos DoctorineWork` to open the controls.
   The SwiftPM executable requests regular macOS window focus so the form
   can accept keyboard input. Opening it leaves collection and sync off.
2. In Doctorine, turn on **Work and hobbies on the computer** in
   **Settings → Consents**. In **Settings → Connections → Phone and computer**,
   connect a fresh client with only that purpose. Keep one writer for the same account and day.
3. Enter the trusted site's HTTPS origin without a path, account number,
   client number, work consent revision and one-time device key. Check these
   values against the approval before saving. Hide the key in Settings.
   Never use a personal access token. Pairing is local until the first upload.
4. Select categories, then **Start collection and sync**. On a later launch
   choose **Load existing pairing from Keychain**, verify the account and
   select categories again. **Pause collection and uploads** before changing
   categories. Changes affect future samples. Starting also sends queued
   totals collected under the same grant.
5. In **Journal**, choose the day and refresh **Work and hobbies** to see
   synced totals and source coverage. Revoking consent stops new uploads.
   Retained totals remain available to the signed-in owner.

## How to read the totals

The client samples the foreground app and system idle duration every five
seconds. It matches bundle identifiers in memory. Inspect the exact list
beside each toggle or in [Activity.swift](../macos/Sources/DoctorineWork/Activity.swift).

| Category | Examples                                 |
| -------- | ---------------------------------------- |
| Coding   | Xcode, Visual Studio Code, IntelliJ IDEA |
| Work     | Pages, Numbers, Word                     |
| Editing  | Lightroom Classic, Lightroom, Photoshop  |
| Hobby    | GarageBand, Logic Pro, Blender           |

- Only the selected foreground app contributes to active time. Background
  apps, unmapped apps and time after five minutes idle do not count.
  Work contributes to active time without a separate category field.
  Editing measures foreground time, independent of photo imports or edits.
- Start and finish are the first and last active boundaries, expressed as
  elapsed time since local midnight. The finish is exclusive. Days split at
  midnight, including 23- and 25-hour days. Evening counts from 18:00 local.
- The longest session spans consecutive active samples. A switch is a
  change of foreground process between adjacent active intervals. A break
  is a gap of at least five minutes between active intervals on the same
  day. This includes pauses and sleep, so it does not establish rest.
- Consecutive intense days count back from the selected date, up to 31
  days, with at least eight observed active hours per day across all selected
  categories. Gaps, withdrawn days and days below the threshold end the count.
  A partial day below the threshold cannot establish a zero-day streak.
- Coverage is always partial. Brief switches can be missed. Gaps over 12
  seconds are skipped, including delays from background scheduling. The
  frequency of these gaps under App Nap has not been measured. A backwards
  clock or a different day-start offset can leave gaps. An app with no bundle
  identifier counts as unmapped. A missing foreground process or unavailable
  idle signal pauses the client. Lock, display sleep,
  system sleep and user-switch notifications pause collection until an
  explicit restart. No observations means no new total. A missing field
  differs from an observed zero.

The app does not request screen recording or accessibility access. It never
captures keystrokes, messages, screen contents, window titles, file paths or
app history. Only the current sampling interval needs a process identifier.
No app identifier or timezone name is stored or sent.

## Retry and recovery

The non-synchronizing Keychain item `DoctorineWork` holds the device key and
local encryption key. The encrypted queue in Application Support stores daily
totals and revisions, the account, client, work consent revision, installation,
origin, cursor and exact in-flight request. One process owns the queue at a
time. The Mac retains totals until wiped. Keep the queue with its pairing.

- The client sends one changed day per request, oldest first. It uploads
  roughly every five minutes during collection and drains older queued days
  first. A timeout, redirect, 404, server error or missing receipt keeps the
  same request for retry after 15 seconds, doubling to at most 15 minutes.
  Redirects are never followed. A valid receipt advances the cursor without
  discarding changes made during upload.
- Keychain denial or a pairing mismatch pauses the app. A 400, 401 or 403
  stops retries. Grants expire after 30 days. Check the owner session for
  uploads that committed before a disconnect. An offline client cannot learn
  about revocation until it contacts the server. Pause locally as well.
- If Doctorine reports its specific HTTPS forwarding error, repair the proxy
  and verify that the original client and work consent revision are still
  active. Check the client cursor in Settings, enter it and explicitly allow
  retry. Starting sync replays the original request unchanged. A consent
  denial or expired key cannot be resumed this way.
- A 409 pauses sync without advancing the cursor. Refresh **Settings →
  Connections → Phone and computer**, check the client number and compare the affected day with Doctorine.
  Enter the server cursor to set that day aside. Use the last receipt number
  (initially zero) or one higher if a receipt was lost. This selection survives
  restart and stays separate from the last receipt until an upload succeeds.
- If you entered the wrong number, pause and choose **Correct upload cursor
  only** with the refreshed value. If another day already got a 409, set it
  aside at the correct cursor first. Check which day is missing from Doctorine,
  enter the refreshed cursor again and choose **Queue [date] for retry** for
  that day. Start sync to send it. Other set-aside days and their later changes
  stay local. Leave owner corrections set aside. A saved request awaiting a
  receipt must finish before you can change the cursor or queue another retry.
- For a cursor outside the two allowed values, keep the queue paused and follow
  [owner recovery](device-sync.md#owner-recovery-after-expiry-or-revocation).
  Never transfer queued data to a new pairing or account.

## Disconnect, uninstall or roll back

1. Pause the app. Disconnect its client in **Settings → Connections → Phone and computer**.
   Turn off the work consent in **Settings → Consents** to stop every client for this purpose.
2. Review receipts and any unsent days. Choose **Wipe local data** and
   confirm. This deletes the local Keychain item and queue, including unsent
   changes. It cannot recall requests already received by the server.
3. Quit and remove the local build and the remaining
   `~/Library/Application Support/DoctorineWork` directory. If the app is
   unavailable, remove its `DoctorineWork` / `work-sync` item in Keychain
   Access and remove that directory after quitting.
4. To roll back, keep collection paused and return to the previous client
   and web build. No database change is required. Existing device totals
   follow the usual [export and erasure rules](device-sync.md#extension-and-lifecycle).
   Account erasure cannot remove local copies. Wipe each Mac separately.
