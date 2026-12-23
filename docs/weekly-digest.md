# Weekly journal digest

Sign in and open **Weekly review**. Choose the week ending date, then
choose **Pełne tygodnie** and **Pokaż podsumowanie**. Opening the page
alone does not request the digest. The initial **Wszystko** view includes
every unlocked public question, including unavailable sources. Locked
questions show only a general link to journal permissions. To inspect an
individual question, expand its row and follow **Porównanie**. The
[comparison page](journal-comparisons.md) opens with its own date range
and handles any separate, single-read private consent.

**Wyłącz podsumowanie**, changing the period, leaving the page or hiding
the tab clears the digest and cancels pending reads. Reopening checks the
current account and grants again. **Wstrzymaj plan** hides the optional
daily suggestion in both reports for this account in this tab. Choose
**Wznów plan** to resume. Only the pause flag survives navigation.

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
  uses the primary outcome, contrast and lag for each question. **za mało
  danych** means the matching or coverage requirements were not met.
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

## Delivery and rollback

The digest stores no report, creates no backlog and sends no messages. Retrying
replaces the view. Existing [private reminders](../README.md#private-telegram-reminders)
remain a separate opt-in with a count and sign-in link only. Use **Settings**
to mute the Sunday recap, snooze or disable delivery. Viewing the digest
never enables a source or changes a schedule.

Existing journal export, withdrawal and account erasure still govern
the underlying records. To roll back, remove the weekly digest component
and its import from the weekly page or restore the previous frontend
before restoring the previous backend.
No database migration or reminder change is required.
