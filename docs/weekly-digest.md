# Weekly journal digest

Sign in and open **Week**. Go to the week you want, then choose the
**Period** and **Show summary** under **Journal summary**. Opening the page
alone does not request the digest. The first section selects up to three observations by the number of
matched pairs, one per question. Ties follow catalog order, then metric
order. A measured zero qualifies just like any other difference. A
missing estimate or standard error does not. Choose **Inspect evidence**
to open the corresponding comparison in this same snapshot. For a
multi-outcome question, each metric has its own readiness and counts.
An earlier result appears only for the same question, contrast, outcome,
lag and compatible metric ID, unit and time window. A ready result in one
period never fills gaps in the other.

The full view includes
every unlocked public question, including unavailable sources. Locked
questions show only a general link to journal permissions. To inspect an
individual question, expand its row and follow **Open comparison**. The
[comparison page](journal-comparisons.md) opens with its own date range
and handles any separate, single-read private consent.

**Hide summary**, changing the period, leaving the page or hiding
the tab clears the digest and cancels pending reads. Reopening checks the
current account and grants again. **Pause the plan** hides the optional
daily suggestion in both reports for this account in this tab. Choose
**Resume the plan** to resume. Only the pause flag survives navigation.

## Reading the periods

- The default uses 13 weeks to leave room for multiple independent pairs.
  Choose 1, 4, 13, 26 or 52 weeks. Today is excluded. The previous window
  has the same number of local calendar days and matching weekdays, even
  across a clock change. Skipped dates stay empty.
- Each period lists its own observed offset changes and count of days with
  additional context. A change across the boundary appears in the current
  period only when both adjacent days have recorded offsets. This annotation
  adds no days to either estimate or its coverage.
- Compare routine, spontaneous and unknown days separately. A day can
  include more than one type. Missing answers, no opportunity and no
  attempt provide no rating.
- Within each readiness group the catalog order stays fixed. The report
  uses the primary outcome, contrast and lag for each question. **Too little data** means the matching or coverage requirements were not met.
  Even a complete week can be too short. Try a longer period.
- Differences compare the two groups within each period. The previous
  estimate appears alongside the current one for the same contrast.
  Standard errors describe the individual estimates. They do not test
  whether the estimates changed. Selective recording, changes in routine,
  clock shifts and chance can all affect the result.

## Paired reads

The digest uses one authenticated `POST /api/journal/comparisons` with
`question: "all"` and `include_previous: true`. The server derives the
immediately preceding range of the same length (1–366 days per period)
and returns it as `previous`. Both periods use the same read-only database
snapshot and owner grants. Paired reads exclude private questions and
require the default pattern and lag. The original single-period API
remains available to other views.

After withdrawal, reopening refreshes both periods. Revoking a source
removes its contribution from both, including Telegram day counts. An
already displayed digest is a snapshot. Close and reopen it to see changes
made elsewhere. If either period is missing, the digest asks you to retry.

## Optional Sunday shortcut

The Week page works with messaging disabled. For a paired journal bot
with an existing evening time and HTTPS evening link, open **Settings →
Privacy → Scheduled questions**, select **Add a weekly button on Sunday
evenings** and save. This setting starts off. It adds a second generic
button to the existing Sunday message in the configured time zone.
The existing quiet hours, pause, five-minute slot, backoff and claim
before sending still apply. No new job, delivery attempt or prompt is
scheduled. Without an HTTPS origin the existing interview stays unchanged.

The destination is exactly `/weekly/summary` on the configured journal
origin. Sign in, then choose **Show summary**. The browser sends the
same paired request to `POST /api/journal/telegram/weekly`. In one
read-only snapshot the server checks the session owner, configured bot
binding, active paired schedule, weekly opt-in and both journal grants.
The normal reporting and history permissions still control which answers
are visible. New-only history never falls back to older answers. The
shortcut neither grants access nor opts anyone into reporting. Another
account, a paused or disconnected schedule, or revoked access cannot
use it. Quiet hours restrict delivery, not manual reading.

The paired owner's `GET /api/journal/telegram` exposes `evening_link`,
`revision` and `schedule`. An omitted `schedule.weekly_link` is off.
Save the full schedule with `action: "schedule"`, the signed-in
`account_id`, current `revision` and the desired boolean. Keep all other
settings, including the daytime window and morning options. Saving
increments the revision and retires an outstanding interview. On conflict
refresh the status and review the schedule before saving again. Clearing
the evening time or saving without an HTTPS origin clears the option.
Disconnecting resets the schedule. Export and account deletion cover it.

## Delivery and rollback

The digest stores no report, creates no backlog and sends no messages. Retrying
replaces the view. Existing [private reminders](../README.md#private-telegram-reminders)
remain a separate opt-in with a count and sign-in link only. Use **Settings**
to mute the Sunday recap, snooze or disable delivery. Viewing the digest
never enables a source or changes a schedule.

Existing journal export, withdrawal and account erasure still govern
the underlying records. To remove the shortcut, clear the checkbox and save before reverting
the frontend and backend together. Previously delivered buttons carry no
access and the restored version has no shortcut route. Existing schedule
JSON needs no schema change or rollback. The separate reminder settings
are unchanged.
