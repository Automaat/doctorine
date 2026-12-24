# Quick capture on iPhone

Quick capture starts off for each [paired installation](ios.md#opt-in).
Unlock Doctorine, choose the start and end of quiet hours under **Quick
capture**, then select **Enable quick capture**. Quiet hours follow the phone's
clock, include the start hour and exclude the end hour. They can span midnight.
During quiet hours new quick ratings and shortcut drafts are unavailable.
You can still cancel or use the unlocked journal.

## Choose a control

- Add the medium **Doctorine → Quick ratings** widget to the Home Screen.
  Tap 1 through 5 in **Energy** or **Sleepiness**. After the widget refreshes,
  **Undo last** cancels the last pending rating before its import starts.
  Once import starts, check the journal even if the app was interrupted.
  An old widget cannot change a new selection. If controls are stale, unlock Doctorine
  and check history before trying again.
- For one optional local reminder, choose the rating and a time at least
  one minute ahead within the next 24 hours. Select **Schedule one local
  reminder**. Allow notifications only if you want these prompts. If a
  system prompt locks the app, unlock and check the schedule again. If
  permission is refused, no reminder is scheduled. Use **Cancel reminder**
  before delivery or dismiss the notification to skip it.
- A reminder names the rating, which can be visible on a locked screen.
  It never shows a past score or journal entry. Expand it and choose **1/5**,
  **3/5**, **5/5** or **Cancel**. Unlock the device when prompted. A dismissal
  while locked is reconciled when you reopen the unlocked journal. Use the
  widget or open the journal for the full scale. Responses expire 15 minutes
  after the scheduled time. Focus settings and clock changes can delay or
  invalidate a prompt. Cancel and reschedule after a time zone change.

## Shortcuts, Siri and Action Button

1. In Shortcuts, add a shortcut with the Doctorine action **Open journal
   capture**. Set **Event** to **Nap** and save it as **Review nap**.
   Other choices include a rating, meal, caffeine and hobby.
2. Run **Review nap**. Unlock the phone and Doctorine. Check the draft, then
   choose **Confirm and save now** or **Cancel**. A draft expires after five
   minutes and saves nothing on its own.
3. For a hands-free launch, say “Open capture in Doctorine” to Siri. Choose
   a rating and score inside the unlocked app. Siri receives no journal
   history. The action takes no dictated text. Do not speak private details
   to Siri or add a dictation action.
4. On an iPhone with a configurable Action Button, choose **Shortcut** in
   Action Button settings and select **Review nap**. The same confirmation
   applies.

## Storage, recovery and rollback

Quick ratings use a protected, backup-excluded App Group inbox with room for
64 pending selections. The widget gets no device key, account details or
journal history. Treat the controls as unavailable when the phone is locked.
Widget buttons expire after an hour without refresh. Open and unlock Doctorine
to import selections into the existing offline queue. A retry uses the same
entry ID. Check the journal before repeating a tap after an interruption.
Server-side revocation is detected on upload, which requires connectivity.

Choose **Disable and discard pending quick ratings** before removing the
widget and saved shortcuts. This also cancels the reminder. To change
accounts, follow [disconnect and rollback](ios.md#disconnect-and-rollback).
Imported entries follow the normal journal export and erasure rules.

## Telegram stays separate

This feature never sends anything to Telegram. Only the existing
[verified private chat](journal.md#private-telegram-buttons) supports
Polish-labeled 1–5 scores and specifically allowed non-sensitive buttons.
Never reply with text. Doctorine skips free-text replies and does not parse,
log or store their contents. Keep private details, sensitive actions and
unstructured confirmations inside authenticated Doctorine.

## Verification limits

Synthetic tests invoke the widget and capture intents with temporary storage,
construct a local notification request and exercise the response handler.
They do not grant permissions or deliver a notification. Siri recognition,
Action Button presses, actual notification presentation, widget refresh
timing and physical device protection require separate device verification.
