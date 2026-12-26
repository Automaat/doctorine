# Journal comparisons

Open **Comparisons** at `/journal/comparisons` in a signed-in session. The
first report uses **All comparisons** and the last 90 completed local days. Each
question keeps its catalog order within its group, ready ones first.
You can select one question, change the period, select isolated observations
or runs, or inspect a different lag. The first report does not pick a winner.

The daily plan suggests one routine check-in at a comparable time each day.
Energy, sleepiness and mood are optional. Skipping an answer leaves it
missing. A day without an opportunity, a day with no attempt, and an attempt
with no reported enjoyment are distinct. **Pause the plan** hides the
suggestion for that account in this tab until resumed or the tab closes.
The tab stores only a pause flag. This has no effect on recording, permissions,
schedules, reminders, delivery or the other clients.

## Access and withdrawal

- Enable the Doctorine journal grant to use saved observations. Without
  it the catalog and plan remain visible with locked results. Journal-only
  questions work without any connector. Garmin data requires its context
  grant. Missing inputs never authorize collection.
- With both journal grants and [Telegram reporting](journal.md#consent),
  verified interview answers contribute to routine ratings. Coverage counts
  each day once across sources. `telegram_interview` counts the subset with
  verified Telegram interviews. Menu actions, quick events and uncertain
  interviews contribute no scores, coverage or clocks. An interview alone
  never establishes an activity attempt. The bot's configured zone does
  not count as an observed clock. Interview scores count toward coverage
  even when the day has no observed offset or several different offsets.
  Only a single unambiguous journal or device offset allows matching by
  six-hour band. It applies to the observation instant on the recorded
  journal day, independently of when the server received the reply.
  Each period uses the same fresh
  snapshot and current history permission, including the previous period.
  Consumers call `journal.ReadTelegramRatings` with `TelegramComparisons`
  for each inclusive local date range and discard results after that read.
- Select a private question separately and confirm a single read. Sensitive
  ratings also require the existing sensitive grant. Private dates and
  results stay out of query strings, notifications, Telegram, digests and
  assistant inputs. **All comparisons** never reads a selected private comparison.
  Closing or hiding the tab, changing the choice or withdrawing clears the
  rendered result and cancels pending requests. Each new read checks current
  owner permissions and revisions.
- For a private date, enter the exact civil date of an existing event.
  Only the latest revision of an event belonging to the signed-in account
  can match. The query checks date membership without loading names,
  instructions, documents or notes. A correction invalidates the old date
  unless a different current event also matches. The report never lists
  available event dates.
- The report is computed on demand in a read-only database snapshot.
  No results or selections are persisted. Existing journal export, correction,
  withdrawal and account erasure remain authoritative. See [source evidence
  and rollback](journal.md#source-evidence) for migration 032.

## API for reports and other consumers

Send a session-authenticated `POST /api/journal/comparisons` as JSON with
the current account ID. The response is private and non-cacheable. Personal
tokens and cross-account requests are rejected. The inclusive local range
is 1–366 days. A synthetic first request follows.

```json
{
	"account_id": 1,
	"from": "2026-01-01",
	"to": "2026-03-31",
	"question": "all"
}
```

- `question` selects `all` or one catalog ID. `pattern` defaults to `all`
  and also accepts `isolated` or `run` for the exposed group. Omit `lag` to
  use each question's primary window. Other values are `same`, `next`,
  `2-7`, `8-14` and `15-28`. Bounds are inclusive calendar days after
  the anchor. A changed lag or pattern is exploratory.
- `private: true` only applies to one explicitly confirmed private question.
  It is invalid for `all` or a public question. Only `treatment` accepts
  `treatment_day`, with explicit confirmation. Its before/after design
  is fixed. Never serialize private selections in links or logs.
- The typed client in `src/lib/comparisons.ts` exports `publicComparisons`
  for #499 and #503. Only consume public questions from that report.
  Link to a public view with `/journal/comparisons?question=short_sleep`.
  Preserve source labels, readiness, missing inputs and the catalog order.
  Never send the report to an outbound channel.
- `plan` names the suggested scores. `coverage` counts distinct local days
  by observation, including `routine`, `spontaneous`, `unknown`,
  `spontaneous_sleepiness`, `attempted`, `tried_not_started`, `no_attempt`,
  `no_opportunity` and `attempt_missing`. Absent count keys mean zero observed days.
  A day can contain several observation types. `offset_days` marks UTC
  offset changes. `context_days` marks leave, travel, the week after a
  return, conflicting evidence and confounded or non-adherent experiment
  entries. Experiment scores use a different scale and stay separate.
- Each item of `questions` declares its contrast, outcome, unit, primary
  and selected lag, exploratory status, `readiness` (locked, insufficient
  or ready), `missing` and `next`. `eligible_days` counts possible anchors
  with room for the entire follow-up. `exposure_days` and `reference_days`
  count classified candidates after grouping. `observed_days` counts
  usable windows before matching. `pairs` gives the two anchor dates and
  exact outcome dates used. `independent_pairs` counts disjoint matches.
  Missing estimates are absent, distinct from an observed zero difference.

## Prespecified comparisons

All scores are the original 1–5 points. Thresholds define descriptive
groups only. They are fixed before loading the observations.

| IDs                                           | First group versus reference                                                                  | Primary outcome and lag                                            |
| --------------------------------------------- | --------------------------------------------------------------------------------------------- | ------------------------------------------------------------------ |
| short_sleep                                   | At least 60 minutes below personal mean vs at or above mean                                   | Energy next day                                                    |
| engagement, combined                          | Recorded absorption ≥90 vs <90 min, combined also requires shorter vs at least baseline sleep | Energy next day                                                    |
| travel, return                                | Confirmed trip or first day after return vs marked home outside the recovery week             | Energy that day                                                    |
| training, variability                         | Monday–Sunday with ≥3 vs 1 observed training days, anchored Sunday                            | Mean or within-window SD of energy on days 2–7                     |
| social, sensory                               | Separate spontaneous intensity 4–5 vs 1–2                                                     | Energy next day                                                    |
| rest                                          | Sleep <7 vs 7–9 hours                                                                         | Morning rest that day                                              |
| clock                                         | Observed offset change vs unchanged offset                                                    | HRV in ms next day, matching the same definition                   |
| strength                                      | Strength vs other categorized training                                                        | Mood next day                                                      |
| meal                                          | ≥5000 vs fewer measured daily steps                                                           | Routine sleepiness within two hours after a recorded meal that day |
| focus                                         | Recorded focus ≥90 vs <90 minutes                                                             | First routine overload score after that session ends that day      |
| initiation                                    | Difficulty 4–5 vs 1–2 on attempted activities                                                 | Enjoyment at the same check-in                                     |
| leave, weekend                                | Marked leave or weekend vs workday                                                            | Energy that day                                                    |
| season, spring                                | Jun–Aug vs Dec–Feb, Mar–May vs Sep–Nov                                                        | Energy that day, sampled weekly from the range start               |
| private_sleep, private_mood, private_activity | Same sleep bands, mood 4–5 vs 1–2, or same step bands                                         | Sensitive rating that day                                          |
| thyroid                                       | Increase vs decrease across consecutive numeric TSH results of the same unit                  | Energy next day                                                    |
| treatment                                     | 28 days after vs 28 days before one explicitly selected date                                  | Descriptive paired energy difference only                          |

Use current confirmed examination results, one per local date, latest ID
first. Ignore qualified or missing numbers. Training reflects recorded days.
A gap in recording gives no information about unobserved exercise. Step
totals describe the whole day, not the exact activity around a meal.
Season groups are month contrasts. They do not infer location.

## How to read the estimate

1. Resolve the latest journal revision by owner, source and client ID before
   filtering dates. Use only non-withdrawn entries. Use the first routine
   observation per score and local day. Keep spontaneous and unknown
   provenance separate. For loads and durations, a qualifying high event
   takes precedence over a low one. Never count taps as independent days.
2. Reuse timeline source priority, overlapping sleep selection, device clock
   alignment, local wake dates and confirmed travel periods. A trip can
   return on a local date before its departure date. Include the overlapping
   days even when the report ends on that return date. Use the first
   selected total sleep reading on each date. The baseline uses at least
   seven observed nights in the preceding 28 local days within the report,
   excluding conflicts, the current day and future dates. Offset changes
   use the latest instant each day, independent of source order. They
   are clock context only. A change does not establish travel.
3. Default to weekday or weekend unless edited by the owner. Drop conflicting
   dates and flagged experiment days. Collapse adjacent exposed dates at
   the last non-conflicting date. Reserve the entire run, including any
   conflicting tail. Isolated means no adjacent recorded exposure.
   For calendar seasons sample one anchor per week. Missing days can break
   a run. Ignore truncated follow-up windows.
4. Require at least half the dates in a window to have an outcome in the
   first observed six-hour clock band. Match the same band, local day types
   and relative observation dates, except when day type is the contrast.
   Match chronologically to the nearest available reference in the selected
   range, earlier date first on ties. Reserve the entire run or training
   week through the last follow-up day, including a one-day separation.
5. Require four disjoint pairs and observed windows for at least half of
   each classified group. Otherwise show **za mało danych**. Subtract the
   reference window mean from the exposed window mean and average paired
   differences. Report the sample standard error in the original unit.
   For variability, compute a sample standard deviation inside each window
   and average the paired differences between standard deviations. This
   requires at least two observations per window. For training at the
   primary lag, four pairs require at least 161 days of history.
6. For a selected event, match the same weekday in the corresponding
   week before and after the date, excluding the event day. Require the
   same clock band and day type. Four matched days allow a descriptive
   difference. All dates belong to one episode, so uncertainty remains
   unavailable and readiness stays insufficient.

Matching cannot eliminate unrecorded factors, selective missingness,
residual dependence, multiple comparisons or changes in routine. A small
standard error does not resolve these limitations. No score, diagnosis,
treatment recommendation or causal interpretation follows.

## Six fixed journal questions

These public questions use fixed timing even when the report changes lag or
pattern for other questions. They need no new fields, grants or scheduled
prompts. The same rules apply separately inside each period.

- `topic_energy` compares intense absorption explicitly marked single-topic
  with other explicitly classified absorption. Intervals must end on their
  start date. Mixed or unknown topics exclude the day. Subtract the first
  routine energy rating (including evening summaries) from the next calendar day's first rating in the
  same six-hour band. The second rating must follow the interval.
- `short_high` compares sleep at least 60 minutes below the person's mean
  with sleep at or above it. High energy means at least one point above
  the person's mean for that six-hour band on the 1–5 scale. Use the first
  routine rating only if after the measured sleep interval. Each mean needs
  seven observations in the preceding 28 days inside this period. A constant
  sleep duration supplies no short nights. A baseline above 4 puts the
  threshold beyond the scale, so the outcome stays unavailable.
- `racing_thoughts` compares a single evening entry from 18:00 with racing
  thoughts against an explicit “none”. Use the sleep that ended earlier that
  day and the mood-change score on that entry, separately. Count co-reported
  impulsive decisions among racing entries. An unchecked signal stays unknown,
  so this count cannot estimate the prevalence of impulsivity.
- `after_start` uses the first complete routine start each day. Subtract
  difficulty before starting from difficulty afterwards on **the same entry**.
  Only actual starts enter the coverage denominator. Both groups describe
  the same days. Neither unsuccessful attempts nor unpaired ratings fill gaps.
- `yawn_context` uses the first routine check-in with both answers for each
  contrast. Compare reported yawning by boredom (yes versus no) and
  sleepiness (4–5 versus 1–2). A first complete score of 3 stays neutral.
  Without a complete check-in, the first recorded context still counts
  toward the group size, with a missing outcome. Separate spontaneous
  events have no negative
  denominator. Show their context counts only among answered fields.
  Compare logged daily caffeine totals of at least 100 mg with lower totals,
  including explicit zero. This grouping is descriptive. Any unknown dose
  or volume alone excludes the day and an empty log stays unclassified.
  Use the last positive dose, or the last logged zero on zero-only days.
  Match by the six-hour band of that event. Use the first routine yawning,
  energy or unease answer strictly after it, within four hours on the same
  day, separately for each outcome. Use the selected sleep ending the next
  day only if it began after the dose and within 24 hours.
- `morning_reluctance` contrasts first morning drive of 1–2 with 4–5 from
  05:00 to before noon. Count low drive to act (1–2) on the last routine
  answer from noon to midnight. Skip entries with no opportunity. This
  compares two ratings, without inferring what happened in between.

Use `question.trend.metrics` for these questions, never legacy scalar defaults.
A question is ready when any metric is ready. Pair periods by question and
metric ID, unit and window. Each metric gives days, exclusions, classified
counts, counts with outcomes, group means before matching and dated pairs.
Binary means are percentages and differences are percentage points.
Unclassified days are the remainder after exclusions and classified days.
The two groups overlap only for linked starts. A zero value is observed.
An absent mean, difference or standard error is unavailable.

Routine scores include verified interviews only where permitted and where
an observed offset confirms the local date. The reported permission is
independent of how many answers exist. The journal grant gates all metrics.
Sleep needs an identified interval from the selected reading. Inconsistent
offsets and conflicting context exclude days. Each outcome needs coverage
on at least half the classified days per group and four pairs. Except for
linked starts, match nearest disjoint windows of the same day types with
a one-day gap. The standard error describes variation in paired differences.
Shared baselines, repeated ratings, selective reporting, multiple contrasts
and unmeasured context limit interpretation. These comparisons do not
establish cause or support a diagnosis.

## Adapter contract for #498 and #504

Pass an optional `journal.ComparisonAdapter` to `RegisterComparisons` or
`ReadComparisons(ctx, tx, owner, request, adapters...)`. Use the caller's
read-only repeatable-read transaction. `Questions() []ComparisonQuestion`
declares unique public IDs, labeled contrasts, units, outcome keys and
primary lags before data access. Use existing routine keys such as
`energy`, `interest`, `focus` and `mood`, or measured `sleep` (minutes)
and `hrv` (ms). Label measured and inferred predictors separately.

`Observations(context.Context, pgx.Tx, int, time.Time, time.Time)` returns
`([]ComparisonObservation, error)`. Read only this owner's consented local
summaries. Resolve revisions and overlap before classifying a day. Supply
`{Day, Question, Exposed}` once per known day and contrast. False indicates
an observed reference. Omit partial, revoked or unknown observations and
return no rows for an unavailable source. Inconsistent duplicate arms are
discarded. Return database failures as errors. Never pull remote inputs,
raw identifiers, document content or private details. The shared estimator
computes readiness and matching for every registered contrast.
