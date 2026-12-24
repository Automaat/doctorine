# Work, hobbies and sleep comparisons

Open **Journal → Comparisons** with the Doctorine journal grant. Select a
question or keep **All comparisons**. The report uses the dates you choose and the
[usual comparisons](journal-comparisons.md) for personal sleep baseline,
reported absorption, travel and return, training, social and sensory load,
leave and seasons. A private question still requires a separate confirmation.

See [source compatibility, controls and rollback](personal-history.md).

## Stored inputs

Grant only the sources you want to compare in consent settings. A report
reads saved summaries in a single snapshot. It never schedules a refresh,
pairs a device or contacts a provider. Missing or revoked sources contribute
no observations. Revoke a grant and load the report again to exclude that
source. A withdrawal supersedes the earlier revision, even on replay.

These cutoffs define descriptive groups. They are fixed for the report and
have no clinical interpretation. Each row uses the following local day
unless the row specifies the same night.

- **Device work.** Compare at least 18 hours of active time over three
  consecutive local dates with less time over three dates. The outcomes
  are energy and interest, separately. A third question compares the high
  group with sleep at least 60 minutes below personal baseline against the
  low group with sleep at or above baseline. Omit mixed cases. Never add
  app categories to the active total. The selected apps can include hobbies.
  Reported absorption stays separate. Compare at least 30 app switches
  or at least three breaks against fewer, each with a separate focus score
  comparison. A switch need not be an interruption. A break can include
  sleep. The current [Mac tracker](macos.md) marks its days partial, so
  they contribute coverage only.
- **Calendar.** Compare at least four busy hours with fewer, and explicit
  leave with explicit workdays, against morning rest. Leave needs both
  flags with opposite values. The saved busy total already merges overlaps.
  It cannot establish attendance. Never add it to device time.
- **Hobbies.** Compare at least 30 minutes of reading, listening or
  photography with shorter times for next-day energy. Observed photography
  and inferred time are separate questions. For movies use at least 60
  minutes of viewing versus less. Playback counts do not identify distinct
  films. Partial histories never establish total viewing time or zero.
  Each comparison stands alone. Activities can overlap across sources.
- **Reading regularity.** Compare four or more dates with recorded reading
  against fewer in a seven-day window with records on the first and last
  dates and a consistent recorded offset. This counts dates with positive
  timer evidence, including partial days. Gaps between records stay unknown.
  Both groups describe lower bounds. Selective imports can affect the result.
- **Observed playbacks.** Compare at least two recorded plays with fewer.
  A restart can count the same film twice. The count and duration in history
  and digests cover observations only. Partial days stay out of the separate
  full-day viewing time question.
- **Logged meals.** Compare at least 1,500 logged kcal with fewer against
  next-day energy. Missing meals and selective logging affect this comparison.
  Partial records describe only the log. The cutoff is not a target.
- **Monitor readings.** Compare daily mean systolic pressure at or above
  120 mmHg with lower readings and separately mean pulse at or above
  70 beats per minute with lower readings. Use next-day energy. Each
  day contributes once. Missing pulse stays unknown. The number and time
  of readings can differ. The cutoffs define groups only.
- **Home Assistant.** Compare average temperature of at least 21 °C,
  humidity of at least 50% or light of at least 10 lx with lower values,
  separately, against sleep minutes on that same night. Use the measured
  interval and its source wake date. Gaps over 15 minutes, unresolved samples
  or competing sensor series prevent full coverage. Room measurements alone
  cannot establish presence.
- **Outdoor summaries.** Compare stored daily temperature of at least
  20 °C or PM2.5 of at least 15 μg/m³ with lower values, separately, against
  sleep minutes on the following local date. Only complete saved readings
  count. Collection stays off by default. A daily estimate gives no evidence
  of personal exposure.

## Reading the result

Coverage counts complete days, the subset with observed zero, partial days
and days without that input. Exclusions count complete dates that cannot
form a contrast, for example after a gap in the three-day history. Offset
changes compare adjacent complete dates within the same source. Keep each
source's local date. Matching dates do not guarantee simultaneous clocks.

[HealthKit](healthkit.md) uses UTC dates. A UTC bucket supplies no evidence
of a local offset. Only complete days from the original, unrevoked client
with the current grant for that type qualify. Select overlapping sleep
intervals by source priority before splitting reports by date. Home readings
use the selected session's bounds. The duration is its measured sleep
minutes, excluding awake time and separate naps.

Use the main window first. Other lags and isolated or consecutive exposures
are exploratory. The shared estimator matches comparable times and day types
and reports disjoint pairs, differences and standard errors in points or
minutes. A change in routine, a trip, season, other activity or selective
reporting can explain a difference. Repeated questions can use the same
days, so their results are related. Sparse observations leave the estimate
unavailable.

## Withdrawal and rollback

There is no new data collection, schema or saved analysis. Existing export,
withdrawal and account erasure still apply to the underlying records.
Restore the previous application version to remove these questions while
keeping existing records and consent settings. No data migration is needed.
