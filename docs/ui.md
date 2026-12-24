# Interface guide

Doctorine answers three questions in this order: how am I doing, what needs
attention, what do I do next. Every page follows the same rules so a reader
learns it once.

## Pages

- Wrap each page in `src/lib/ui/Page.svelte`. It draws the title, the one main
  action and the tabs of the page's area.
- Add a page to `src/lib/navigation.ts`. The sidebar lists ten areas. A page
  that belongs to an area becomes a tab, not another sidebar row.
- Show the reader's data first. A form to add a record opens from the page's
  main action in `src/lib/ui/FormModal.svelte`. A page opened with `?add` starts
  with that form open.
- Group content in SUI `Section`. Use rows for lists. Keep cards for tiles that
  link somewhere. Never nest frames.
- Put rules, sources, revisions and other rare detail in a closed SUI
  `Disclosure`. Keep warnings that change a decision visible.
- An empty page says what will appear there and offers the next step. Use SUI
  `EmptyState`.
- Ask before deleting with SUI `ConfirmDialog`. Confirm a save with `toast()`.

## Words

- The app speaks Polish by default and English by choice. The choice lives in
  the `doctorine_lang` cookie on each device and is set in **Settings → General**.
- Write both languages where the words are used: `tr('Dodaj', 'Add')`. Use
  `count()` for a number with its noun. Read them while rendering, never in a
  `load` function or at module level.
- Text from the server goes through `src/lib/serverText.ts`. Text a person
  wrote, lab names and the visit PDF stay as they are.
- Use short, plain sentences. Say "Zgody", not "Consent settings". Avoid internal
  words such as revision, provenance, candidate or free text.
- Print dates with `formatDate`, periods with `formatRange`, numbers with
  `formatNumber` and measurements with `src/lib/metrics.ts`. Never show raw ISO
  dates, metric keys or status codes.

## Data

- Show a lab value with its reference range on `RangeBar`, as the
  [2024 review of lab result displays](https://www.jmir.org/2024/1/e53993/)
  recommends. A flagged value has a word, a red diamond and a red pill, never
  color alone.
- Draw levels over time with `TrendChart` as a line and daily sums as bars. List
  the same values as text on the page.
- Never judge a change as good or bad. Doctorine describes records and gives no
  diagnosis.

## Checks

- Every page fits 320 px without sideways scroll, in light and dark.
- Controls have visible labels, focus is visible, and targets on a phone are
  44 px.
- Unit tests read English unless they set `document.documentElement.lang = 'pl'`.
  Playwright signs in with the English cookie and covers Polish separately.
