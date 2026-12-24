# Journal assistant

Sign in and open **Asystent dziennika** at `/journal/assistant`. The assistant
starts off. **Włącz asystenta na ten widok** allows a single visit to use the
non-private part of [Journal comparisons](journal-comparisons.md). The
Doctorine journal grant is also required. Nothing here enables a connector,
changes a reminder or starts a conversation elsewhere.

## One optional question

- **Pokaż jedno pytanie** clears the previous report, checks today's routine
  coverage and reads the 90-day history again with current permissions.
  Withdrawing a source removes its contribution from the display and question
  selection. An existing routine check-in ends the interview, even when some answers are missing.
  A spontaneous observation stays separate. **Wszystko** in the comparison
  report never adds questions.
- The assistant offers at most one question per account, local day and tab.
  **Pomiń dzisiaj** leaves the answer missing. Sleepiness, drive and pleasure
  are separate. Optional activity details belong in the journal. No attempt,
  no opportunity and a skipped rating never produce a pleasure score.
- Choose a 1–5 rating, select **Sprawdź odpowiedź**, then **Edytuj** or
  **Potwierdź i zapisz**. Only confirmation submits a normal routine entry.
  If the server does not confirm the save, the answer may already exist.
  **Ponów ten sam zapis** retries the identical preview. Editing and skipping
  stay disabled until you resolve the uncertain save. A conflict with an
  earlier answer, including a withdrawn one, never overwrites that entry.
  Open the journal to check history, edit, withdraw or add an entry. Journal export and
  account erasure apply to them.
- **Wstrzymaj plan** also pauses the comparison plan for this account in
  this tab. **Wznów plan** resumes the plan. Enabling the assistant is
  still a separate choice. Tab storage retains only the shared pause flag
  and the last day a question was shown, never an answer or report.
- **Wycofaj zgodę i wyczyść**, leaving the view or hiding the tab cancels
  pending reads and clears the analysis and draft. A submission already
  accepted by the server stays in the journal. Check the journal after an
  interrupted save. To withdraw journal access, open **Dziennik i zgody**.

## How to read the evidence

The first view counts days with each routine rating over the last 90
completed local days. On day one these counts start at zero. The assistant
selects a least-covered rating from the comparison plan. With equal
coverage it uses a local statistical model to compare potential reductions
in the variance of paired means. For each eligible primary comparison
the estimated reduction for one more independent pair is
`standard error² / (pair count + 1)`, assuming unchanged sample variance.
The largest reduction breaks the tie. One answer does not guarantee a
pair. Without a usable estimate the plan order breaks ties. This works
without downloading or contacting a model. If the current report cannot
be read, the offline view offers a self-check only. It never uses old
evidence or queues answers.

Choose a comparison to see its groups, outcome, lag, usable windows,
independent pairs and dated evidence. **Za mało danych** means the
comparison cannot support an estimate. A reported zero is distinct from
missing data. Exploratory results do not drive question selection.
Repeated taps, adjacent observations and changing clock offsets make raw
counts misleading. The comparison service groups related days and matches
comparable windows. Timing, missing observations and changes in routine
can still explain a difference. Results are descriptive and cannot
establish cause or support medical decisions.

**Sprawdź dostępne nawyki** uses the existing filtered experiment catalog.
If the session check is temporarily unavailable, the draft stays in this
view and you can retry. Before forwarding a save or a catalog request,
the app checks that the signed-in account still matches this view.
An expired session, a denied request or a different account clears the view.
The proposed four-week test compares one change with the usual routine
and tracks next-morning energy on the separate 1–10 experiment scale.
Review the routine and outcome in **Habit experiments**. Only **Start
experiment** there confirms the plan.

## Privacy and rollback

The assistant uses signed-in Doctorine requests only. Private comparisons,
including locked questions, are discarded before inference. No documents,
names, private event details, raw journal history or free text are inputs.
There is no remote model, telemetry, bot interview or extra notification.
Telegram remains limited to Polish-labeled 1–5 ratings and approved
non-sensitive quick buttons in a verified private chat. Never send text
replies or sensitive details there. Enter and confirm details inside
signed-in Doctorine.

To roll back, remove the assistant route and its journal link or restore
the previous frontend. No migration or worker change is required. Existing
journal entries, experiments and consent settings remain intact.
