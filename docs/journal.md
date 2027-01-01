# Journal and consent

Open **Settings → Consents**. Everything starts off. Grant Doctorine journal access to record events. The optional
libido scale also requires the separate sensitive rating grant. Revoking a
grant stops new collection. You can still read, export and withdraw saved
entries. A withdrawal hides the entry from current results but retains earlier
versions in history and export. Account erasure removes all versions and grants.

See [Device sync](device-sync.md) for pairing, structured journal uploads,
daily aggregate schemas and owner recovery after a device is disconnected.

When journal access is on, answer the [optional check-in](journal-observations.md)
or choose **Skip** before viewing entries. Device sleep data still
requires a separate request after a morning rating. The check-in and **Zapisz
senność** use the local date, time and UTC offset when the form opens, even
when viewing history. For a past event, choose the local day, then **Add entry**.
Leave unavailable ratings blank.
Intensity measures the event itself, recovery measures how restored you felt
after it, and an amount uses the chosen unit. Choose **Supplement taken** to confirm
a dose or **Supplement missed** to report a missed dose. No entry means unknown.
Neither event changes a schedule or planned total. A gap in a schedule, no data
or a zero amount never implies a missed dose. Check the UTC offset for the observation,
especially when clocks change. The editor uses a fixed start offset and elapsed
minutes. Use the API to set named zones, fractional seconds or distinct end offsets.
Corrections preserve these values when the time fields stay unchanged.

Use [Travel and daily context](daily-context.md) for manual schedules, presence,
confirmed trips and recovery days. These periods share the journal grant and
revision history.

To record caffeine, choose **Add entry → Caffeine**. Enter the local time
and check the UTC offset. Add the dose in mg if known. Leave the field blank
for unknown or enter 0 mg for a known zero dose. Use ml for drink volume only.
Switching units clears the field. To change the time or dose, choose **Correct**
on that entry. If the corrected date has a different local offset, check
the stored offset and choose the local one if appropriate. Record another
drink as a separate entry.

For a Polish preview, enter one event like “Drzemka o 14:30 przez 20 minut”,
“Kawa o 10:00 80 mg” or “Nastrój 4/5 o 08:15”. Supported phrases use one
exact clock time on the selected day. Ratings support energia, nastrój,
senność and skupienie. Events support drzemka, hobby, skupienie, kawa and
posiłek. Caffeine also accepts English, for example “Coffee at 10:00” or
“Caffeine at 02:30 +01:00 45 mg”. Supply the offset for a repeated local time
or use the editor. Separate a negative offset from the time with a space.
Enter quantities without thousands separators and with up to two decimal
places in a sentence. Use the editor for more precision. Parsing runs in the browser.
Inspect and edit the structured preview, then **Save entry** or **Cancel**.
Only confirmed fields reach the server. Keep private details in Doctorine.

The Telegram grant alone never pairs an account or starts delivery. A separate
verified private chat integration is required. Only Polish-labeled 1–5 scores
and allowlisted non-sensitive quick buttons are eligible there. Never send text
replies. No Telegram text parsing, sensitive prompts, private details or
confirmation flows are supported. The manual entry API rejects Telegram
observations. Journal data is excluded from reminders and application logs.

## Private Telegram buttons

This optional integration starts off. It uses a dedicated bot for one owner.
Telegram sees the prompt and button clicks, including the selected score.
Keep sensitive ratings, private details and unstructured confirmations in
authenticated Doctorine. Never reply with text. The consumer requests only
callback queries and skips other queued updates without reading message text.

1. The operator must independently verify the intended positive private chat
   and user IDs, the existing Doctorine account and the dedicated bot. The
   owner must already be able to receive private messages from this bot.
   Never share the reminder bot, configure a webhook or run a second poller.
   Keep tokens and identifiers outside the repository. Configure only the API
   through its protected environment, using the following variables.
2. In **Settings → Consents**, turn on **Entries from Telegram**.
   This is independent of manual journal consent. Click **Connect Telegram**.
   Tap **Połącz** in the verified private chat within five minutes. Back in
   Doctorine, click **Refresh connection** to confirm pairing.
3. Click **Send energy question**. Tap **1** (low) through **5** (high) once.
   Tap **Cofnij ocenę** in that same menu to withdraw it. The entire menu lasts
   five minutes. A new menu invalidates the previous buttons. Refresh in
   Doctorine to see the entry. You can still withdraw it there after expiry.
   The time recorded is the server processing time in the configured zone.
4. **Disconnect Telegram** cancels the link and outstanding buttons locally.
   Revoking Telegram consent also disconnects. Granting it again requires
   fresh pairing. Neither action deletes existing journal history or messages
   already in Telegram. The account keeps its send and retry cooldowns.
   Use account erasure for Doctorine data. If the configured account is
   missing on restart, the API disables the journal bot and keeps the
   remaining accounts available. Remove the obsolete configuration.

After pairing, the same message reads **✅ Połączono**. A saved rating
shows **✅ Zapisano** with just **Cofnij ocenę** until the original
deadline. Undo changes it to **↩️ Cofnięto** and removes the keyboard.
The bot marks answered interview rows with ✅ and keeps only unanswered
rows and **Pomiń**. Snoozing, skipping or finishing closes the keyboard.
Quick events show **✅ Zapisano**. Only the current persistent shortcut
keeps **Otwórz menu**. Replacing or expiring a prompt retires its other
buttons. These edits never repeat an answer or send a confirmation message.

| Backend variable                       | Required value                                                          |
| -------------------------------------- | ----------------------------------------------------------------------- |
| `DOCTORINE_JOURNAL_TELEGRAM_ENABLED`   | `true` for availability, defaults to `false`                            |
| `DOCTORINE_JOURNAL_TELEGRAM_BOT_TOKEN` | Separate bot credential, distinct bot ID even if reminders are disabled |
| `DOCTORINE_JOURNAL_TELEGRAM_CHAT_ID`   | Independently verified positive private chat ID                         |
| `DOCTORINE_JOURNAL_TELEGRAM_USER_ID`   | Independently verified user ID matching the private chat                |
| `DOCTORINE_JOURNAL_TELEGRAM_OWNER_ID`  | Positive ID of the linked Doctorine user                                |
| `DOCTORINE_JOURNAL_TELEGRAM_TIMEZONE`  | Explicit IANA zone such as `UTC`                                        |

No values are inherited from reminders. Keep the existing reminder token
visible to the API for the shared-bot check if reminders are configured.
There is no public webhook. Changing bot credentials, recipient or zone
invalidates the current binding. Disconnect before reconfiguration.
No Telegram traffic starts until the owner requests pairing with consent.
If Telegram reports a conflict, disconnect, remove the competing consumer
or webhook outside Doctorine and pair again. Doctorine never removes a
webhook. Wait at least ten seconds between menus and observe provider backoff.
After a timeout refresh before retrying. An unconfirmed send can leave an
inert button in chat. Check the journal for the committed result.

**Disconnect Telegram** stays available while a pairing or menu request
is waiting for Telegram. Disconnect and consent withdrawal take effect
locally. An in-flight message can still appear, but its buttons are inert.
A late response cannot restore the link, change the screen or write a
journal entry. Only the provider cooldown can increase after a late HTTP 429. All instances honor that deadline, including after a new consent grant.
Wait for the old delivery to finish and the cooldown to expire before pairing
again.

### Optional interviews and quick events

Pairing leaves all interviews and the quick shortcut off. To opt in, use
**Settings → Consents → Scheduled questions** in the paired account.
Check the displayed bot time zone. Leave unwanted times blank, set the
daytime count to Off, One or Two and choose **Save schedule**. Only this
account can change delivery. A silent prompt still appears in Telegram.

| Local time                                                                    | Optional 1–5 ratings                                                  |
| ----------------------------------------------------------------------------- | --------------------------------------------------------------------- |
| Morning before 11:00                                                          | Rest, energy, mood, getting up, sleepiness, drive to start the day    |
| One variable time from 11:00 to 13:59, optionally another from 14:30 to 17:29 | Sleepiness, energy, directed focus, starting, switching, sensory load |
| Evening from 18:00                                                            | Difficulty getting started, enjoyment, overload, overall day          |

Daytime asks about the present moment. Each unanswered item shows what
1 and 5 mean. Use 3 for the midpoint and skip any item you cannot rate.

| Item                              | 1             | 5               |
| --------------------------------- | ------------- | --------------- |
| A · Sleepiness                    | Not sleepy    | Very sleepy     |
| B · Energy                        | No energy     | A lot of energy |
| C · Focusing on the intended task | Very hard     | Very easy       |
| D · Getting started               | No difficulty | Very hard       |
| E · Switching tasks               | No difficulty | Very hard       |
| F · Sensory overload              | None          | Very strong     |

Each answer saves immediately. Eight optional buttons record separate events in the journal
without assigning a score. Telegram sees these taps. Unselected signals
stay unknown. Use **Gotowe** to close the keyboard after any answer.
A signal alone also cancels the one-hour reminder. The question layout
of an outstanding interview stays fixed through a restart or snooze.
Earlier interest and focus ratings retain their original meaning.

When the server has a public HTTPS origin, the evening slot sends only
**Podsumuj dzień**. The button points to `/journal/evening/YYYY-MM-DD`
using the scheduled local day. It contains no account identifier, answer or
login token. Sign in to Doctorine as usual. Check the displayed date and
account before saving. For password and OIDC sign-in the date is held in an
HTTP-only cookie for up to 15 minutes. The original link still opens the
same day later, even after midnight.

Set `DOCTORINE_JOURNAL_TELEGRAM_ORIGIN` to an HTTPS origin without a
path, credentials, query or fragment. By default the server takes it from
`DOCTORINE_OIDC_REDIRECT_URL` ending in `/api/auth/oidc/callback`.
Without either origin, the evening slot keeps its original inline ratings.

The same form is available from **Journal → Add entry → Review the day**.
Journal consent is required. Save one or more answers, including up to
two feelings. Expand **More details** for additional ratings, influences,
experiences and a short note. Reopening the link edits the current entry.
Answers stay in the account's journal and its export. There is no Telegram
callback or automatic expiry for this link.

For **One**, check **Choose a daytime window** to replace the first fixed
window. Enter both times in the displayed time zone. Start is inclusive,
end is exclusive and both must be whole minutes between 11:00 and 18:00
on the same day. The end must be later than the start. No custom times are
prefilled. Clear the checkbox and save to return to the fixed window.
Saving **Off** or **Two** also removes the custom range. Returning to **One**
uses 11:00–14:00 until you select and save a custom window again.

Doctorine picks one random minute per owner and local date from the saved
range, excluding quiet and nonexistent minutes. If none are available, it
skips the interview. Replicas and restarts use the same choice. The first
occurrence of a repeated minute counts. The five-minute delivery opportunity
ends early at the exclusive end. **Za 15 min** can still postpone an
interview beyond the range at your request.

With **One**, you can opt into a single reminder one hour after Telegram
accepts the daytime interview (`daytime_reminder: true`, off by default).
It can arrive outside the original window, but only on the same local day,
outside quiet hours and before 17:30. The bot has five minutes to send it.
It opens a fresh 30-minute interview. Any answer, **Pomiń**, **Za 15 min**,
a replacement menu or a schedule save cancels the reminder. An uncertain
send never schedules another attempt. Saving **Off** or **Two** clears
the option.

Saving takes effect on the next poll without a restart. Before any daytime
attempt, editing the range or quiet hours recalculates today's minute from
the whole eligible range. An expired opportunity stays missed, with no
catch-up send. After a daytime attempt, including an uncertain delivery,
saving a custom window cannot add another prompt today. Switching from an
attempted custom interview to **Two** also waits until tomorrow.

You have 30 minutes from delivery to answer an inline Telegram interview. All rows share one deadline. Answering a row does not restart
the timer. A snoozed interview gets a fresh 30 minutes when it arrives.
The separate energy menu and **Cofnij ocenę** still share five minutes.

Match each letter in the Polish prompt to its row. Choose 1 for very low
through 5 for very high. Each row accepts one tap and stores one independent
journal entry. Missing answers stay unknown. Tap **Pomiń** to close the
remaining rows. Answering every row also closes the interview.
If an inline evening answer crosses local midnight, Doctorine uses the prompt's
send attempt time so the answer stays on the day being rated. This also
applies to a snoozed interview.
Before answering, **Za 15 min** postpones the interview once
if it stays on the same local day and outside quiet hours. A new menu or
schedule replaces the current interview and cancels a pending snooze.
The next automatic interview also cancels a pending snooze when its send
is claimed, even if delivery fails. For example, an evening interview can
replace a snoozed daytime interview.
Refresh the journal to review or withdraw entries. After recording morning
rest, **Show device summary** optionally reads the day's available sleep
duration and score in Doctorine. No device reading is needed for a rating.
The bot never calls Garmin or sends measurements. Delivery time itself
can reveal approximate waking time.

There are two independent ways to bring today's morning survey forward.
Both start off and require a saved morning time in the bot's time zone.

- **Show the “I’m awake” button** adds **I’m awake** (**Już wstałem**)
  above the Telegram schedule in **Settings → Consents**. Save the schedule,
  then tap the button before the morning time, outside quiet hours.
  No Garmin connection or sleep data is needed. The next worker poll can
  send immediately. The request expires after five minutes or at the normal
  time, whichever comes first. Refresh the connection to check its status.
  Saving the schedule cancels the request.
- **Ask earlier after waking** uses the enabled Garmin profile with context
  consent. A single device-timed sleep interval of at least three hours must
  match the local wake day and offset. A poll from 10 to under 15 minutes
  after waking can start the interview early. Successful Garmin syncs
  schedule the next import 12 hours later, so the data often arrives too late.

All paths use one morning slot. A pause, quiet hours, another active prompt
or provider backoff can prevent an early attempt. If neither early path
claims the slot, the usual morning window still applies. An attempt counts
even if Telegram never confirms it. Daytime and evening keep their own slots.

**Journal → Add entry → Morning** opens optional details. A check-in from
Doctorine can include a nonempty `morning` object with `wake` (natural,
alarm or other), `snoozes` (0–99), `awake_minutes` (0–1439) and boolean
`awakenings`, `anxiety`, `fog`. False and zero are different from skipping.
One detail alone is enough. Correct or withdraw it like any check-in.

**Send persistent quick menu** enables a reusable **Otwórz menu** button.
Keep that original message. Tap one of **Drzemka**, **Posiłek**, **Hobby**
or **Skupienie** to record one event at processing time. Only event buttons
and ratings from the latest menu work, for five minutes. After a selection
or expiry, use the original shortcut for another menu. Wait at least ten
seconds between menus and finish any current interview first. The shortcut
can only request fresh buttons. It never writes an event itself. If Telegram
omits the original bot sender and returns a zero date for an old message,
only this request works, with the paired user, private chat, saved message
ID and shortcut nonce still required. The shortcut keeps
the consumer listening for callbacks until disabled or replaced. Use
**Disable quick shortcut** to turn it off independently.

For details, open Doctorine from your own bookmark, sign in and go to
**Journal** → **Add entry**. The Polish prompt gives those navigation
steps. No deployment address, session link, entry identifier or private
content is sent with them. Use Doctorine alone for text, confirmations,
sensitive ratings, symptoms and supplements.

- Quiet hours use the saved start inclusive and end exclusive, including
  across midnight. They suppress scheduled sends and shortcut delivery.
  The one-off energy menu remains available in Doctorine. **Pause interviews and
  quick shortcut** takes effect on save and disables the shortcut. Resume
  by clearing pause and saving, then request a new shortcut if wanted.
- The scheduler has five minutes to start each interview. It skips missed
  windows, including nonexistent local times during clock changes. A
  repeated local time cannot repeat an attempted slot. Daytime minutes
  vary by owner and date and survive restarts. An active prompt or provider
  cooldown can prevent delivery. A slot is claimed before sending, so
  an uncertain send or process crash can lose a prompt without repeating it.
- Clear both times, turn daytime off and save to stop interviews. Disconnect
  or revoke consent to clear the entire schedule, shortcut and pending actions.
  Messages already in flight can arrive with inert buttons.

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
`telegram/journal`, `telegram/reporting`, `garmin-personal/context` for
[Garmin clock evidence and workout categories](../backend-go/internal/garmin/README.md#optional-sleep-and-activity-clocks)
and `garmin-personal/extended` for
[stress, recovery and training](../backend-go/internal/garmin/README.md#optional-stress-recovery-and-training).
The Garmin grants are independent. For `home-assistant`, grant `presence`,
`temperature`, `humidity` and `light` separately. For `open_meteo`, grant `weather`
and `air` separately. For `device`, grant each [daily aggregate family](device-sync.md#daily-totals)
individually. Change one scope with `POST /api/consents`.

```json
{ "account_id": 1, "source": "doctorine", "purpose": "journal", "granted": true, "revision": 1 }
```

Send the next revision for that pair. To revoke, set granted to false. HTTP 200
returns the setting without account_id. An identical retry of the current
revision succeeds. Stale grants cannot undo a revocation.

**Telegram ratings in reports** starts off. It controls analysis separately
from recording, pairing and schedules. Both journal grants must also be on
for reports to use the answers. Turning off reporting leaves entries available
to the owner for review, withdrawal and export.

When enabling `telegram/reporting`, include `"history":"new"` for answers saved
from now on or `"history":"all"` for existing and future answers. Omit history
on revocation and on other scopes. Switching back to **From now on** starts
a new revision. The bot stamps the current reporting revision at insertion
under the same owner lock as permission changes. A retry never changes the
stamp, even after re-enabling. The current choice is returned in `history`.

#### Source evidence

- The only insertion path is `appendEntry`. Session writes were limited to
  Doctorine before Telegram support (#506). Since #508 they can also **withdraw**
  a Telegram entry. Since #513 synced entries and their corrections require
  the device source. A matching client ID in another source or account has
  no effect on a Telegram answer.
- The paired bot validates the sender, chat, current message and nonce.
  `telegram_poll.go` stores a bare `rand.Text()` ID for one energy action
  and can append a withdrawal. Quick event buttons also use a bare ID but
  supply no score. `telegram_buttons.go` has recorded a single interview
  answer under `nonce.key` since #514. Neither external clients nor the
  schedule API supply this identifier. No writer has issued a Telegram
  score correction. The latest revision wins before date and history filters.
- For pre-032 data the reader recognizes the historical 26-character
  base32 nonce and requires a matching score suffix. Only a key unique
  to one historical interview proves its slot. Since #555 both morning
  and daytime include sleepiness. Ambiguous or unrecognized context stays
  on the authorized timeline only. No grouping by hour establishes identity.
- Migration 032 records the bot's context and receipt time independently
  of the journal timestamp. An evening reply after midnight can refer to
  the previous day. The receipt is when the server processed the callback,
  never a claim about the exact tap time. The timeline shows the receipt
  with its recorded UTC offset and includes the date if it differs from
  the journal day. Older replies without a receipt show an unknown time.
  These fields and grant choices follow the existing owner export and cascade
  deletion paths. No prompt or client ID is returned in report JSON.
- Upgrade from 031 before running the new code. No backfill or activation is
  required. Stop writers and report access before migrating down to 031.
  Rollback drops the new metadata and reporting choices, preserving journal
  entries and other consents. Older versions do not enforce reporting consent.
  Keep reports unavailable until 032 and its reader are restored.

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
- For an existing `device` entry, preserve its source and UUID when correcting
  or withdrawing it. A session correction takes permanent priority over device
  writes to that entry. New device entries require a paired client.
- Use RFC 3339 with seconds, at most six fractional digits and Z or an explicit
  offset (up to ±14 hours). An optional IANA `timezone` must match each supplied
  offset at its instant. An optional `day` must match the start. End must be after
  start and within 24 elapsed hours, except for multi-day `context` periods.
  Context uses explicit offsets only.
- `check_in` accepts a nonempty `scores` object of optional integers 1–5
  or an explicit activity, morning or momentary answer. See the [observation contract](journal-observations.md)
  for owner-only `provenance`, `activity_attempt`, `desire_to_act` and event kinds.
  Keys are `morning_rest`, `getting_up`, `morning_drive`, `energy`, `mood`, `sleepiness`, `interest`, `focus`,
  `initiation_difficulty`, `pleasure`, `overload`, `day_rating` and `libido`.
- Quick event kinds are `energy`, `focus`, `nap`, `caffeine`, `meal`, `supplement`, `supplement_missed`,
  `symptom`, `sensory_load` and `hobby`. Optional fields include `ended_at`,
  `activity` (up to 120 characters), `intensity` and `recovery` (integers 1–5).
  Positive `amount` up to 100000 requires a `unit` of mg or ml for caffeine,
  g or kcal for meals, dose or mg for confirmed supplements. Only owner
  entries with `source: "doctorine"`, `kind: "caffeine"` and `unit: "mg"` also
  accept zero. Omit both amount and unit if unknown. An explicit
  `supplement_missed` accepts no amount or unit.

Withdraw with a terminal revision. A new observation needs a new ID.
The same withdrawal shape is allowed for source `telegram` with its existing
client ID. Creating or correcting Telegram observations through this API
is forbidden.

```json
{
	"account_id": 1,
	"entry": { "source": "doctorine", "client_id": "sample-2", "revision": 2, "withdrawn": true }
}
```

### Telegram connection

`GET /api/journal/telegram` returns `status`, one of `unavailable`,
`disconnected`, `pending`, `paired` or `conflict`. POST to the same route
with the current `account_id` and `action` of `pair`, `menu` (energy),
`quick` (persistent shortcut), `hide`, `schedule`, `wake` or `disconnect`.
Paired responses include `timezone`, `schedule`, `shortcut` and `revision`.
For `hide`, `schedule` and `wake`, echo that revision unchanged. Refresh on HTTP 409.
Only `schedule` takes a settings object. Times are local HH:MM. Empty
morning or evening disables that slot. Daytime accepts 0, 1 or 2. Supply
distinct quiet times even when paused.

Set `schedule.manual_wake` for the button and `schedule.after_wake` for
automatic Garmin timing. Clearing the morning time disables both.
With the button enabled, `wake.status` is `available`, `unavailable`, `pending`,
`expired` or `attempted`. Only `available` includes `wake.day`. Echo this local
date as `wake_day` with action `wake`. The server records its own request
time in Telegram progress. Repeated clicks cannot extend the window.
A successful request queues delivery without changing the schedule revision
or creating a journal entry.

For `daytime: 1`, set `schedule.daytime_window` to an object containing
`start` and `end` in HH:MM. Omitting the field preserves an existing
custom window for legacy clients. Send JSON `null` to restore the fixed
window. Switching to 0 or 2 clears the window. An older client can echo the
unchanged saved window when switching modes at the current revision. A
different window with either count, a missing or invalid time, or an empty
or reversed interval returns HTTP 400. The paired response
includes the object only when configured.

```json
{
	"account_id": 1,
	"action": "schedule",
	"revision": 0,
	"schedule": {
		"morning": "08:15",
		"daytime": 1,
		"evening": "",
		"quiet_start": "22:00",
		"quiet_end": "07:00",
		"paused": false
	}
}
```

HTTP 429 indicates a cooldown, an ongoing delivery or a previous poll finishing after disconnect.
Wait briefly and retry. HTTP 503 indicates a delivery or consumer failure.
Only the configured owner's authenticated session can perform these actions.

The single consumer requests up to 20 updates per poll with a one-second
pause between successful polls. It skips unrelated updates and stops at
the first accepted action. The journal revision, cursor and pending
acknowledgment and desired edit commit together. The next offset leaves the rest of the
batch available after an acknowledgment retry or restart. Backlogs, provider
backoff and outages do not extend the original response deadline.
The pairing probe requests one update. If a poll exceeds 1 MiB, Doctorine
halves the batch size at the same offset and checks consent again. If a
single update exceeds the cap, Doctorine cannot safely identify or confirm
it. Polling backs off without advancing the cursor. Later updates remain
blocked until the provider removes the oversized update, so a prompt can
expire before its response is reached.

Acknowledgments and edits run after commit. A failed acknowledgment is
discarded unless Telegram requests backoff. Edits are best effort. Each
poll can retry a pending edit, up to three attempts, with local delays of
five and ten seconds for transport failures. HTTP 429 pauses all bot traffic
until the provider deadline. A newer result for a message replaces its
pending edit. A restart can repeat an edit without repeating the action.
Telegram can reject an edit, time out after applying it, or leave old
buttons visible. Doctorine still rejects expired, replaced and used
actions. Check the journal for the authoritative result.

No migration is required beyond Tern 030. The existing
`journal_telegram.progress` JSON gains an optional `edits` queue for up
to 16 messages with IDs, prompt kinds, completed row masks, result codes
and retry metadata. It contains no scores or message bodies. Disconnect
or consent withdrawal clears it locally. Older consumers ignore these
fields and can drop pending edits when saving progress. Stop old
consumers before upgrading. To roll back, disconnect first, stop the new
consumer and restore the previous API. No database rollback is needed.
Existing journal entries remain available.

In a local run with PostgreSQL 18.7 (Debian), Go's race detector and a fake
transport, a pairing callback behind 321 stale updates succeeded in 17 polls
(16.2 seconds). Disconnect completed in under 1 ms during both stalled
pairing and menu sends, before either response was released. These figures
measure the synthetic fixture only. Run `TestTelegramBacklog` and
`TestTelegramDisconnectDuringDelivery` with the disposable database below.

Scheduling runs in the same polling loop. `Telegram.action` and
`Telegram.issue` use `withDelivery` across replicas and `authorized` before
each request and at completion. Provider waits occur outside account and
consent locks. A changed schedule revision or invalidated binding rejects
late delivery. The consumer verifies chat, sender, bot, message, nonce and
action. Only the reusable menu request can outlive its menu's deadline
and only for its own message. The consumer never decodes a message text field.

## Home Assistant context

1. Keep the existing [room CO₂ setup](../README.md#home-assistant-room-co₂)
   including a nonempty room map, local origin, backend token, owner ID and
   explicit IANA time zone. Leave the room schedule as configured.
2. Set `DOCTORINE_HA_CONTEXT_ENABLED=true` on the backend (default false).
   Set `DOCTORINE_HA_CONTEXT_ENTITIES` to a nonempty JSON object. Include
   only the types you want. A synthetic example is
   `{"presence":"person.example","temperature":"sensor.temp","humidity":"sensor.rh","light":"sensor.lux"}`.
   Presence accepts `person` or `device_tracker`, the others require `sensor`.
   Object IDs match `[a-z0-9_]{1,200}`. Duplicate keys, repeated entities,
   additional keys and overlap with room sensors are invalid. Restart the backend.
3. Connect Home Assistant in **Settings → Connections**. In **Settings →
   Consents** turn on each desired type separately. Return to **Conditions at
   home** on the Home Assistant page to refresh a single type or explicitly enable its daily schedule. Neither
   connecting nor granting consent starts a collection. A manual refresh or
   the first scheduled refresh includes the preceding eight days of history.

Daily checks run at local noon with same-day catch-up on startup. A manual
check since noon counts for that day. A failed check during the first hour
gets one retry an hour later. Missing readings and denied access wait until
the next day. When both schedules are due, each waits up to 25 seconds for
the connection lock and checks again once after a minute if it stays busy.
Each checks for an earlier import after obtaining the lock. Revoking a grant
waits for its active transaction, prevents further reads from the source and
keeps stored history. Granting it again requires a fresh daily opt-in. Changing
the selected entity requires a separate daily selection for the new source.
Settings and export distinguish sources by a numeric `series_id`. Each source
keeps its own history even when timestamps overlap. Only the currently
configured source has refresh controls. **Disconnect** clears all daily
context selections and preserves history. **Remove imported data** deletes
both room and context history, schedules and selections.

Only `home` and `not_home` map to home and away. All other states become
unknown. Doctorine discards named zones, coordinates, addresses and raw
attributes. It stores temperature in °C (accepts °C and °F), relative humidity
in % (0–100) and illuminance in lx (lx or lux). A missing or incompatible unit,
an incompatible device class or an unavailable reading breaks coverage.
Repeated readings at the same instant update one observation per owner, type and source.
Failed fetches leave earlier observations intact.

Select **Load day** for a local calendar day. Today's coverage ends at the
current time. Sleep follows the same wake date, source priority and labeled
22:00–07:00 fallback as room history. Both windows use elapsed time and exclude
future readings and gaps.
Only adjacent known readings up to 15 minutes apart contribute duration.
The earlier value applies until the next reading. Averages weight covered
seconds. Transitions count observed changes between home and away within
that gap limit. A quiet sensor or tracker can leave long gaps even while
its state is steady. A gap never establishes absence.

Use the signed-in session. `GET /api/home-assistant/context?day=2026-01-02`
defaults to today. It returns `account_id`, sleep bounds and a `types` array
with consent revision, availability, daily status, last check, day and sleep
summaries. Send `{"account_id":1,"purpose":"humidity","revision":1}` to
`POST /api/home-assistant/context/sync` with the displayed consent revision.
For `POST /api/home-assistant/context/schedule` also include `"daily":true`
or `"daily":false`. A 204 response acknowledges the action. Read status for
provider failures. Reload on 403 (consent) or 409 (stale, unavailable or busy).

Migration 026 adds empty `home_context_points` and `home_context_sync` tables.
Account export includes both as JSON Lines without the mapping digest.
Account erasure removes both. To stop only context collection, turn off daily
refresh, revoke the four grants and disable `DOCTORINE_HA_CONTEXT_ENABLED`.
Restart with the current schema to retain historical reads. For an application
rollback, use the offline procedure below with a matching pre-026 snapshot,
schema 025 and prior images. The down migration destroys context data.

## Outdoor context

Open **Settings → Consents**. Weather and air have independent
permissions, both off by default. Each refresh discloses a one-degree grid
point, UTC date range, requested metrics and the server IP to Open-Meteo.
The provider can infer a region and an interest in that date. Requests contain
no account identifiers, journal data, cookies or health details. Granting
permission alone sends nothing. Doctorine never reads GPS, tracks or entry
content to select an area.

1. Ask the operator which opaque code covers the desired area. Grant the
   desired purpose and select a code under **Outdoor context**.
2. Select one of the last seven completed days in that area's local calendar.
   **Refresh this day** fetches only that purpose and replaces that day's
   aggregate on success. Use it again after six hours to pick up corrections.
3. Optionally select **Enable daily refresh** for each purpose. This saves
   only the area code as a location reference. On API startup and hourly, the
   worker checks yesterday in the selected zone. It skips saved and withdrawn
   summaries, including observations saved under a different area. Changing
   the schedule never relabels past observations. To correct a saved day,
   select the intended area and use manual refresh. Older gaps require manual refresh.
4. **Disconnect daily refresh** stops future checks for that purpose. Revoke
   its consent to stop manual collection too. **Withdraw summary** clears that
   day's values and stops the schedule. Previously saved days stay readable
   and exportable. Regranting never restarts a schedule. Only a new manual
   refresh can replace a withdrawn day.

### Operator configuration

Leave `DOCTORINE_OUTDOOR_AREAS` unset, empty or `[]` to disable both adapters.
Use one API process. No additional job, API key or endpoint setting is needed.
Before enabling, check [Open-Meteo usage terms](https://open-meteo.com/en/terms)
and quotas for the intended use. The following JSON is a synthetic parser
fixture only.

```json
[{ "id": "cell-a", "latitude": 0, "longitude": 0, "timezone": "UTC" }]
```

Provide at most 32 objects. Use exactly the four case-sensitive keys above,
each once. IDs must be unique, match `^[a-z][a-z0-9_-]{0,31}$` and contain
no personal or geographic details. Use JSON integers for latitude (−90 to 90) and longitude (−180 to 180). Strings, decimals, exponents, booleans and
null are rejected. Use UTC or a loadable IANA zone, excluding Local. Invalid
configuration fails startup without printing the input. Keep the mapping
private and tell users the meaning of the codes separately.

Restart the API to apply changes. Startup compares catalog fingerprints
before accepting traffic. Removed or changed definitions, including a change
of timezone, disconnect their subscriptions. Restoring a code later requires
a new opt-in. Prior observations keep the original opaque `area_code` and
are marked `retired` in the API and export. The journal labels these as a
previous definition even after a code is reused. The server keeps coordinates in configuration only. Treat the
global catalog fingerprints as private because the grid is coarse. They are
excluded from API responses and exports. Browser selections expire on restart.

### Coverage and limits

The [Open-Meteo forecast API](https://open-meteo.com/en/docs) supplies
2 m temperature (°C), surface pressure (hPa), cloud cover (%) and sunshine
duration (seconds). The [Open-Meteo air quality API](https://open-meteo.com/en/docs/air-quality-api)
uses Copernicus Atmosphere Monitoring Service (CAMS ENSEMBLE) data for
particulate matter (PM2.5 and PM10 in μg/m³) and available alder, birch,
grass, mugwort, olive and ragweed pollen (grains/m³). These model estimates
describe an area. Coverage varies by season and model.

Doctorine requests Unix timestamps for the UTC dates covering the selected
local day, in one request per purpose. It uses the area's IANA timezone to
include observations at the first instant of the date and exclude those at
the start of the next date. Half-hour and quarter-hour offsets are preserved
exactly. Clock changes can produce 23 or 25 hourly observations. When a
clock change skips or repeats midnight, the day starts at its first valid
instant. A skipped calendar date has no observations.

Point measurements are means of the available samples. Each metric records
its unit, sample count and quality (`complete`, `partial` or `unavailable`).
Zero is a measurement. Missing values stay null. Sunshine sums the durations
of complete preceding hours ending through the next local midnight. When
an hourly interval straddles either day boundary, sunshine alone is
unavailable (`unaligned_interval`). Missing hours also prevent a sunshine
total. Temperature, pressure, cloud cover, particles and pollen remain
eligible for both manual and daily refresh.

Manual and automatic work share one attempt per account, day and purpose
per six hours, including failures and changes of area. Each attempt has a
three-second HTTP timeout, no redirects and a 128 KiB response limit. A failed
request preserves the previous result. When every reading is unavailable,
`no_coverage` is true. The attempt leaves any saved values, retrieval time,
revision and recorded area unchanged. An initial empty response creates no
observation and remains eligible for retry. Fewer samples for a measure
can replace the old reading, with the new coverage. Zero is a reading.
If a manual refresh loses an entire measure, the page lists what would be
lost. Cancel or reload to keep the saved summary. Confirm within 15 minutes
to replace it irreversibly without another network request to the provider.
The retrieval time stays at the original attempt. A newer attempt, grant,
setting, day revision or server restart invalidates the offer. Changing
area replaces the whole summary without carrying over earlier values. Automatic retries end when the target
day is no longer yesterday. There is one saved summary per key, no raw hourly
cache and no cross-account reuse. Only aggregated values, source date,
opaque area code, retirement and coverage flags, retrieval and attempt
times, revision and withdrawal state are retained for
the day. Summary correction replaces the earlier values.

### Outdoor session API

`GET /api/journal/outdoors?day=2026-01-02&account_id=1` returns `areas`
(id, selection token, first and last eligible dates and day support) and
`states` for both purposes, including schedule, revisions and daily summaries.
POST to the same path without query parameters. For example, to fetch a day,
replace the placeholder with the selected area's current token.

```json
{
	"account_id": 1,
	"day": "2026-01-02",
	"purpose": "weather",
	"action": "refresh",
	"selection": "<token>",
	"grant_revision": 1,
	"settings_revision": 0,
	"day_revision": 0
}
```

Use `weather` or `air`. Send the current settings revision on every action.
When the response includes `replacement`, show `lost` and keep its token only
in the current page. For explicit acceptance, repeat the same request with
action `confirm` and the token as `confirmation`. Never log the token.
`refresh` and `start` require the current grant revision and selection.
`refresh` and `withdraw` check the current day revision. `stop` disconnects
without requiring a grant. Success returns updated state. Reload on conflict.
HTTP 409 also covers a busy purpose. HTTP 422 means a nonexistent local date,
429 a cooldown and 502 an unavailable
source. Account export includes `outdoor_settings.jsonl` and
`outdoor_days.jsonl`. Account erasure deletes both and the grants.

### Outdoor rollback

Tern 027 adds empty catalog, subscription and daily tables. Stop collection
by revoking grants and restarting with an empty area list. Keep the current
schema for continued read, withdrawal and export access. Before upgrading,
take a protected offline snapshot of schema 026, files, configuration and
matching images. To revert, use the isolated restore and reconciliation
steps below with that snapshot and verify schema 026. Keep all collectors
disabled until fresh user opt-in. The 027 down migration destroys outdoor
history and preferences.

## Upgrade and rollback

Tern 023 adds empty owner-scoped tables after 022. The account archive includes
`journal_entries.jsonl` (including payload and recording time) and
`source_consents.jsonl`. After the Garmin context upgrade in 024,
Tern 025 adds the empty, owner-scoped
`journal_telegram` table. Tern 029 adds disabled interview
settings and private delivery state to existing links. The account archive
contains connection status and schedule only. Message IDs, nonces, cursors,
acknowledgments and binding data stay out of exports.

Custom windows use the existing 029 schedule and progress JSONB columns.
Upgrade all API replicas before saving a custom window. No migration or
data rewrite is needed. Old replicas ignore the range, can send at fixed
times and can discard new fields on writes. To roll back to the previous
029 application, first save **Off** for daytime and confirm it, then replace
all replicas. Re-enable a fixed schedule only if wanted. Keep schema 029.
For rollback to the application before interviews, use a matching offline
schema 028 snapshot and prior images.
The interview down migration discards schedules, disables paired menus and
preserves journal history and provider cooldowns.
Account deletion cascades to connection state. Test with a disposable local
PostgreSQL database using `DOCTORINE_TEST_DATABASE_URL` and
`go test ./internal/db ./internal/journal ./internal/server` in
`backend-go`.

**To stop collection**, turn off the applicable consents in **Settings → Consents** and
disable any connected collectors. For Telegram, disconnect, set
`DOCTORINE_JOURNAL_TELEGRAM_ENABLED=false` and restart the API. Keep the
current application and schema 029. See [Device sync](device-sync.md#extension-and-lifecycle)
for the client and aggregate export files and migration 028 rollback.
Existing history, withdrawal and export remain available.

Before upgrading from 024, take the same protected offline snapshot described
below. To restore 024, stop writers and restore the matching pre-upgrade
snapshot and images offline. Verify version 24 and reconcile all later
changes, including withdrawals and revocations, before reopening. The 025
down migration drops connection state and does not remove Telegram entries
from journal history. Require fresh pairing after a restore.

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
