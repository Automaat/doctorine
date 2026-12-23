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

## Delivery and rollback

The digest makes read-only requests to the existing comparison endpoint.
It stores no report, creates no backlog and sends no messages. Retrying
replaces the view. Existing [private reminders](../README.md#private-telegram-reminders)
remain a separate opt-in with a count and sign-in link only. Use **Settings**
to mute the Sunday recap, snooze or disable delivery. Viewing the digest
never enables a source or changes a schedule.

Existing journal export, withdrawal and account erasure still govern
the underlying records. To roll back, remove the weekly digest component
and its import from the weekly page or restore the previous frontend.
No database migration or reminder change is required.
