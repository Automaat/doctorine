# Private journal on iPhone

The companion captures structured events and individual 1–5 ratings. History
shows the latest local version of each entry created by **this installation**.
Entries from the web, other devices and Telegram are outside this view. The
client has no read or owner-edit permission. Pairing, [quick capture](ios-quick-capture.md),
local reminders and [Apple Health imports](healthkit.md) start off. The
journal uploads only while active and unlocked.

## Build and test

Open `ios/Doctorine.xcodeproj` in Xcode 16 or newer. Select the shared
**Doctorine** scheme and an iPhone Simulator with iOS 17 or newer. The project
has no external Swift dependencies. Run Product → Test or use this command
from the repository root with Xcode selected and `jq` available.

```sh
bash ios/test-simulator.sh
```

The `ios-simulator` job runs the same command on a GitHub-hosted macOS runner
for iOS changes. It creates a fresh iPhone, builds the app and embedded
WidgetKit extension and runs hosted XCTest cases. It checks both executables
and requires at least 27 passing tests including 11 distinct HealthKit tests
and ten quick capture tests with no failures. It then removes the simulator
and build output. No distribution account,
signing secrets, external endpoints or live records are needed.

Tests use synthetic data, temporary encrypted files, a fake credential store,
an injected authentication result and an in-memory upload responder. They
cover cold restart, lost receipts, exact replay, reconnect, conflicting
revisions, access denial, account isolation, late responses, missing scores
and local midnight. The Simulator builds the platform adapters. It cannot
establish hardware protection. On a dedicated test device, verify passcode
and Face ID prompts, cancellation, lock and app switcher redaction, Keychain
accessibility, complete file protection and erasure with synthetic data before
relying on them. Never attach private screenshots or records to a test report.

## Opt in

1. Set a device passcode. Follow [device pairing](device-sync.md#pair-and-disconnect)
   in a trusted Doctorine session. Enable journal consent, then approve a **new**
   client for **Structured journal entries** only. Reserve it for this installation.
2. Unlock the companion with device authentication. Check the trusted HTTPS
   origin carefully. Enter only the origin, account number, client number,
   approved journal revision and one-time device key. The approved revision
   is displayed next to the purpose during pairing and in the client list.
   Never send the key in messages or URLs. Hide it in Settings after entry.
3. Enable local saving and upload, then select **Pair journal**. This stores
   the pairing locally. The first upload checks the device grant on the
   server. The server binds the key to its account, scopes and consent
   revisions. The client cannot inspect a key or verify manually entered
   metadata offline. If the details are wrong, revoke and erase before
   pairing again.
4. Choose a rating and score, or a timestamped event such as a nap. Save
   with the current time or select an observation time. **Edit** replaces
   the complete local observation at the next revision. The picker shows
   and retains the recorded UTC offset even after travel. When correcting
   across a daylight saving change, check the offset before saving. Use the
   web editor if the offset itself must change. History sorts by instant.
   No free text, sensitive rating or inferred values are sent.

## Offline use and conflicts

- The app stores the key and a random encryption key in a passcode-bound,
  device-only Keychain item requiring user presence. A single AES-GCM
  encrypted file holds the pairing metadata, history, pending revisions,
  cursor and exact in-flight body. Atomic replacements stay in a directory
  excluded from backup. Physical iPhones also require complete file protection.
- Locking or leaving the app hides private content and cancels uploads.
  Unlock again to resume. Unsaved fields are discarded. A sent request can
  still commit. Retry uses the same body, identifier and cursor under the
  same pairing. Each [v1 upload](device-sync.md#upload-protocol-v1) carries
  one revision. Network errors and invalid receipts back off from two seconds
  to five minutes while unlocked.
- Saving an offline edit persists a full replacement with the same event ID
  and the next revision. If the previous version is awaiting a receipt at
  restart, the app retries that version first. Re-pairing requires erasure
  and starts with an empty queue, a new encryption key and cursor zero,
  even for the same account. Old receipts cannot acknowledge new entries.
- For a rejected or conflicting entry, check its identity in Doctorine and
  **Refresh** the client cursor in **Settings → Connections → Phone and computer**, under **Technical details**. Confirm only the displayed
  server cursor if it matches the local cursor or is one ahead after a lost
  receipt. Choose **Retry this entry** if the cursor was stale. The event ID
  and revision stay the same. If an owner edit superseded the entry, choose
  **Set aside** to keep its edits local and resume unrelated entries.
  Resolve the saved version through the owner session.
  Never guess a cursor. For larger differences, stop and reconcile manually.
- After expiry, revocation or a denied purpose, a 401 or 403 quarantines
  this installation for local review. New entries, edits and retries stop.
  Offline devices cannot detect a remote change until an upload. Check
  saved records and uncertain receipts in the owner session before erasing.
  Later consent cannot reactivate the old queue.

## Disconnect and rollback

Revoke the client in Settings. Unlock the companion, select **Sign out or
change account**, then confirm local erasure. This removes the Keychain item
and encrypted file, including unsent entries. Resolve any erasure error
before changing accounts. A missing key or unreadable file requires local
recovery or confirmed erasure. Always pair a new client after erasing.

Server-side journal history, export and account erasure retain the
[existing lifecycle](device-sync.md#extension-and-lifecycle). Local erasure
does not delete server records. Remote erasure cannot wipe an offline phone.
For rollback, stop use, revoke and clear each installation, then remove the
app. No database or server rollback is necessary.

## Extension boundaries

- [Apple Health](healthkit.md) uses its own grant, encrypted storage, anchors
  and transport state. A background HealthKit wake never imports quick ratings.
- [Widgets, reminders and Shortcuts](ios-quick-capture.md) use a separate
  protected App Group inbox. The unlocked app checks the opt-in generation
  in its private vault before importing. If an interruption occurs after a
  save, the existing journal ID prevents a duplicate, even after upload.
  Device keys, detailed capture and history stay inside Doctorine.
