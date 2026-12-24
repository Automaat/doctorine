# Doctorine

Private health status and medical document manager.

[Internal demo and pilot checklist (Polish)](docs/demo-pl.md) uses synthetic records only.

## Stack

- Frontend: SvelteKit 2 + Svelte 5 + TypeScript 6
- Backend: Go + chi + pgx
- Database: PostgreSQL 18
- UI: [SUI](https://github.com/smykla-skalski/sui) + Tailwind CSS, in Polish by default
  and English by choice. See the [interface guide](docs/ui.md)
- Deployment: Docker Compose

Exact versions live in `package.json` and `backend-go/go.mod`.

## Development

```bash
npm install
cd backend-go
go build ./...
cd ..
cp .env.example .env
mise run dev
```

Dev URLs:

- Frontend: http://localhost:5175
- Backend: http://localhost:8010
- Postgres: localhost:5434

Dev login defaults:

- Username: `admin`
- Password: `admin`

`mise run dev` enables `DOCTORINE_SEED_DEMO_DATA=true` by default, which inserts
synthetic demo illnesses, lab results, and supplements into an empty or existing
development database without duplicating rows.

## Garmin Connect

The optional [Garmin Personal API worker](backend-go/internal/garmin/README.md)
imports activity, sleep, weight and daily measurements for one noncommercial
account. It is disabled by default.

## Data Model

- Illnesses: diagnosis/status notes
- Examinations: result records and review status
- Supplements: free-text records, dated daily or alternating schedules, ingredients and confirmed results
- Treatment history: personal start, change and stop events with versioned corrections
- Documents: uploaded PDFs/scans/images, stored outside the web root
- Today: recent measurements, results out of range and the follow-up plan

Uploads are stored under `DOCTORINE_UPLOAD_DIR`; metadata lives in Postgres.

### Account data

Open **Journal** to check in, add entries and correct or withdraw them. Turn
sources on or off in **Settings → Consents**. See the [journal and consent API](docs/journal.md).

Open **Settings → Account and access** to download a private ZIP or confirm
erasure. Read the [account upgrade and restore guide](docs/account-ownership.md)
before upgrading a nonempty installation. External enrollment remains disabled.

### History questions

Open **Results → Ask** and choose a test or recent treatment events. Nothing is
queried until you choose. This works without internet access when the local
Doctorine server is available. It uses fixed queries and sends no records to
a model. It cannot provide diagnoses, treatment, dosing or emergency decisions.

- `POST /api/history/query` requires a signed-in browser session. Send
  `{"question":"tests"}` for saved test keys, then `{"question":"latest","test_key":"marker"}`
  or `{"question":"trend","test_key":"marker"}` with a key from that list.
  Results and citations are limited to the signed-in account.
- Results cite the exam date, exam and result IDs, and the document and page
  when available. The comparison uses the latest two distinct dates. It needs
  one exact numeric value per date and matching units. Ties are ambiguous,
  with up to 20 records shown. Unconfirmed report previews are excluded.
- `{"question":"events"}` returns the signed-in user's ten most recently
  recorded or corrected treatment events. Each cites the current revision
  and recording date. An unknown effective date stays unknown.

### Supplement schedules

Open **Medicines** to add a product or attach a schedule to an existing
free-text entry. Original values, frequencies and notes stay intact. The
seven-day preview shows planned amounts based on the browser's local date.
Day A repeats every other calendar day from the anchor, even across a pause
or a clock change. Resume keeps the anchor by default. Restart sets a new one.

- `POST /api/supplements` accepts the original free-text fields or a name,
  optional notes and a `start` object with `action: "start"`, `effective_on`,
  `plan` and optional `result_ids`. Choose IDs from `GET /api/supplements/evidence`.
  Deleting an examination removes its links and preserves schedule history.
- `GET /api/supplements` includes each product's ascending `history`. Send the
  latest `revision` (0 for a free-text entry) and the new action and fields
  to `POST /api/supplements/{id}/revisions`. Start, change, resume and restart
  take a complete plan. Pause and stop take a null plan. Effective dates must
  stay the same or advance for new events. **Correct the latest entry** sends
  `correction: true` with the same action and a replacement snapshot. It can
  move the last event back as far as the preceding event's effective date.
  Superseded revisions stay in history and are excluded from previews.
- A plan has a local `anchor` (YYYY-MM-DD), `purpose`, `product`, `components`,
  daily dose `a` and optional alternate dose `b`. Each dose holds total
  `servings` for the day and optional local `times` (HH:MM). Zero means a day
  off. Product and component quantities use `amount` per serving and `unit`.
  Components also carry a `name` and an `elemental` flag. Enter EPA and DHA
  separately. Amounts and servings use decimal strings with up to nine
  integer and six fractional digits. Empty strings mean unknown.
- `GET /api/supplements/preview?from=YYYY-MM-DD` returns seven dates with
  product contributions and totals for listed ingredients. Matching names
  and elemental flags combine across products. Mass totals convert g and µg
  to mg. IU and mL stay separate. Each cycle average uses the schedule in
  effect on that date, averaging A and B including zero days. Missing
  quantities stay unknown. Free-text entries are excluded from calculations.

#### Schedule checks

The preview uses the signed-in account's schedules and corrected treatment
history. Checks run in Doctorine without sending records to reference sites.
These limited checks cannot establish safety or verify actual intake.

- **Names** of calcium, iron, magnesium and zinc are recognized in Polish,
  English and Latin, ignoring case and accents. Salts count as their mineral,
  so `Magnez`, `cytrynian magnezu` and `Magnesium citrate` are one ingredient.
  Calcium pantothenate, calcium folates and magnesium stearate do not count,
  because they hold next to none of the mineral. A product name such as
  `Żelazo` counts with an unknown amount when no listed ingredient covers
  that mineral.
  Supplement brand names are not recognized. The list of names is in
  `backend-go/internal/supplements/names.go`.
- **Possible duplicates** match these minerals, and the names of other
  ingredients ignoring case, across products on the selected day. A separate
  product ID counts separately, even with the same label. Two salts in one
  product are not a duplicate. Unknown amounts stay visible. Days off, zero
  amounts, paused and stopped products do not trigger duplicate or timing
  alerts. See [NIH ODS, Safety and Risk, January 2023](https://ods.od.nih.gov/factsheets/WYNTK-Consumer/).
- **Timing** covers oral levothyroxine with calcium and iron. The US labels
  describe reduced absorption within four hours. See section 17 of
  [levothyroxine sodium tablets, v108, October 28, 2026](https://dailymed.nlm.nih.gov/dailymed/fda/fdaDrugXsl.cfm?setid=d79526e0-d327-4545-a50c-99678766d817&type=display)
  and [Synthroid, v1537, February 29, 2024](https://dailymed.nlm.nih.gov/dailymed/fda/fdaDrugXsl.cfm?setid=1e11ad30-1041-4520-10b0-8f9d30d30fcc),
  and section 7.1 of [Tirosint-SOL](https://dailymed.nlm.nih.gov/dailymed/drugInfo.cfm?setid=5d378add-f13d-40f2-99dc-0f2340ab44b7).
  The Polish Euthyrox N label says to take it at least two hours before iron
  and calcium salts (section 4.5). The check keeps the stricter four, either
  way. Levothyroxine is recognized by its Polish, English and Latin names, by
  `Synthroid` and by the products in the
  [Polish register](https://rejestry.ezdrowie.gov.pl/rpl/search/public) in
  December 2026: Althyxin, Eferox, Eltroxin, Euthyrox, Letrox, Levothyroxine
  Accord, Medithyrox, Novothyral and Tirosint, with or without a strength.
  All these names share one timeline. The last effective start or
  change applies until a stop. A missing date, multiple events on the latest
  effective date or a stop that names a different product leave the treatment
  uncertain. `Euthyrox` and `Euthyrox N 50` are the same product. `Euthyrox N 50`
  and `Euthyrox N 75` are not. Only a single daily clock time written as
  `HH:MM`, `Daily HH:MM` or `Codziennie HH:MM` is recognized. Other instructions
  remain unknown. The comparison uses local clock minutes on the selected
  and adjacent dates, including midnight, without time zone or DST adjustment.
- **US tolerable upper intake levels** apply here only when the viewer selects
  a healthy adult aged 19 or older without medical mineral treatment. This
  choice stays in the preview. Both NIH ODS references use Table 3, updated
  January 6, 2026. [Magnesium](https://ods.od.nih.gov/factsheets/magnesium-HealthProfessional/)
  covers supplements and medicines (350 mg/day), excluding food.
  [Zinc](https://ods.od.nih.gov/factsheets/Zinc-HealthProfessional/) covers
  food and supplements together (40 mg/day). Only known elemental masses
  of magnesium or zinc count. An ingredient that names several minerals leaves
  their totals incomplete. Food and medication amounts are unknown.
  The [habitual intake limit](https://www.ncbi.nlm.nih.gov/books/NBK109818/)
  is compared with the repeating cycle average. A single day above the same
  number is shown separately. A known subtotal above the reference establishes
  an excess. Otherwise, even at equality, the comparison stays undetermined
  because food or medicine amounts are missing.

Each preview date includes per-ingredient `cycle_average` in the original
unit and recognized `minerals`, per-product `minerals` found only in the
product name, `elemental_mg` subtotals (`day`, `average`, `incomplete`) and
`levothyroxine` times with local date offsets −1, 0 and 1. A known subtotal
can remain available when the full total is unknown. Unparsed treatment
instructions are never included in the preview.

### Supplement reviews

Choose **Plan a review** on an active product. Pick a date or enter the
number of days from today and choose the required tests. The product shows
the days since its schedule anchor, its purpose and the latest relevant
confirmed result. Older results provide context only. A change, pause or
stop retires the review when it takes effect. Correcting a plan that remains
active preserves the latest review. Removing its evidence or moving the
start date past a selected result reopens that review. Schedule a new
review after a change or restart if you still need one.

- A signed-in session can create a one-time review with
  `POST /api/supplements/{id}/reviews`. Send the active schedule `revision`,
  IANA `zone`, `due_on`, `requirements`, a stable `request_key` and optional
  `digest` (defaults to false). The interval option calculates a calendar
  date. The saved zone defines the local day for the schedule and cycle.
- The follow-up plan on **Today** lists due reviews and new candidates first.
  Confirm one or more matching examinations saved since scheduling and
  dated within the cycle. Every required group needs a confirmed result.
  Removing an examination invalidates its match. Results never change doses
  or stop products.
- Use `PATCH /api/supplements/reviews/{order_id}` with the order `revision`
  and a follow-up action. Edit `plan` and optional `digest`, snooze with
  `defer_until`, cancel, or complete with explicit `evidence_ids`. Snoozing
  hides the review from Now and digests until that date. Including it in
  the generic count also requires the private Telegram opt-in in Settings.

### Treatment history

Open **Medicines → Treatment history**. Each signed-in
user sees their own events. Record instructions as written. The timeline
does not calculate doses or change supplement records.

- `POST /api/treatment-events` accepts `name`, `kind` (`start`, `change` or
  `stop`), `instructions`, a required `effective_on` (YYYY-MM-DD or null for unknown)
  and an optional `document_id`. Deleting a document clears its links and
  keeps the events.
- `GET /api/treatment-events` returns the latest version of each event with
  its stable `id`, `revision` and `recorded_at`. Events sort by effective date
  then ID, with unknown dates last. Repeat `id` to select events. Inclusive
  `from` and `to` bounds exclude unknown dates.
- `POST /api/treatment-events/{id}/corrections` takes the full event fields
  and current `revision`. Include both `effective_on` and `document_id` in every
  correction. Send null to clear either field. Omitting either returns 422.
  A correction appends a version or returns 409 if that version
  is stale or unavailable. `GET /api/treatment-events/{id}/revisions` returns
  all versions, oldest first.

### Visit summary

Open **Doctor visit**, choose a period and load the records. Select
sections or individual rows, enter up to three questions and preview the Polish
A4 page. Print from the PDF viewer or download the same file. If it does not
fit, shorten the period, edit questions or deselect rows. The browser creates
the PDF in memory with a bundled font. Questions and PDF bytes stay local.
Close the preview to release it. Downloaded copies remain on your device.

`GET /api/visit-summary?from=2026-03-01&to=2026-03-31&pressure=true` requires
an interactive session. Orders and examination results belong to the signed-in account. The browser
rechecks access and records before creating the preview.

- Results use confirmed values and ranges saved with each examination.
  Changes compare the oldest and newest selected unqualified numeric values
  for the same marker and unit on different dates.
- Treatment events use the latest revision and a known effective date within
  the period. Open follow-ups include all due dates, including unscheduled ones.
- Pressure is optional and limited to 31 days. The report uses the same
  complete pairs and day coverage as **Measurements → Blood pressure**.

## Habit experiments

Open **Habits** to compare a usual routine (A in the API) with a preset habit (B).
The four-week schedule starts on the local date in the device’s
time zone. The order, primary 1–10 rating and minimum improvement are
fixed at creation. Use the morning option under **More settings** to rate yesterday’s routine
before looking at wearable data. The diary does not load sleep scores.

When you open a new plan, `GET /api/experiments/presets` returns the signed-in
session’s selectable routines in `available` with a brief reason for each.
The `excluded` list explains hidden routines without offering them as choices.
It omits alcohol-related explanations. Set preferences in
**Settings → General**. An unspecified goal leaves activities open.
Choosing no goals hides goal-specific activities. Seated-only movement
takes precedence over walking goals. Equipment routines require a listed
device. Food exclusions apply alongside the selected diet. The alcohol-free
drink option appears only for people who explicitly limit alcohol.

`POST /api/experiments` checks the current profile again and returns 422 for
unavailable routines. Both listing presets and starting a plan require a
session because either response can reveal private preferences. Profile read
errors block suggestions and new plans. Existing plans, diary entries and
decisions remain available independently.

The authenticated `GET /api/experiments` returns the current user’s reports,
newest first. The shared `Experiment` type in `src/lib/experiments.ts` defines
the response. Entries are keyed by routine date, including next-morning
ratings. `last_due` is the latest eligible date. A missing key means no entry.
The optional secondary rating is mood for morning energy, otherwise energy.

- `all` and `unflagged` each include four weekly means and counts.
  The second view excludes missed routines and reported confounders.
- `difference` is the mean of all observed B days minus the mean of all
  observed A days. Empty means and unavailable differences are null.
- Each comparison supplies a descriptive `conclusion` or a `reason` for
  withholding it. Only the user sets `decision` to keep, drop or repeat.
  An early stop locks the diary and suppresses both conclusions.

## Laboratory PDF review

Open **Results → Documents**, add a PDF and choose **Read results**. Compare each page
with the proposed Polish lab rows. Use **Run local OCR** for scans. If the
preview fails, download the original and add rows manually on the matching page.
Check the date, history key, qualifier, unit and reference range before selecting
each row. Save one date per examination. Only checked rows enter history and
trigger the usual examination callbacks. Discarding a review leaves the uploaded
file in Documents.

The API image includes Poppler, Linux `prlimit` and Tesseract with Polish data.
Native development without those tools supports manual entry. Processing stays
local, with one active page, a 15-second deadline, 512 MiB of address space per
tool, 16 MiB per PDF and up to 100 pages. The review holds up to 300 rows.
The database rejects repeated imports of the same PDF digest, page, date and test key.
Deleting a document keeps its digest and page on confirmed results.

## Home Assistant room CO₂

The optional connector reads [local history](https://developers.home-assistant.io/docs/api/rest/#get-apihistoryperiodtimestamp)
for the connected owner. By default, only **Sync history** in **Settings** starts a refresh.
Set all five backend variables together. Leave them empty to disable access.

- `DOCTORINE_HA_OWNER_ID` is the numeric Doctorine user ID.
- `DOCTORINE_HA_URL` is the local HTTP(S) origin. Use HTTPS on a trusted network.
  The backend connects to private or loopback addresses without proxies or redirects.
- `DOCTORINE_HA_TOKEN` belongs to a dedicated account with the minimum access
  needed to read the selected sensors. Keep it in the backend secret store.
- `DOCTORINE_HA_TIMEZONE` is an IANA zone such as `Europe/Warsaw`.
- `DOCTORINE_HA_SENSORS` maps up to 16 distinct room IDs to distinct CO₂ sensors,
  for example `{"east":"sensor.east_co2","west":"sensor.west_co2"}`. Use short
  lowercase room IDs without personal information. No discovery request runs.

Sign in with a browser session to manage the connection. Select the initial
sleeping room and choose **Connect**, then **Sync history**.
Each sync reads the preceding eight local days in daily requests with a
32 MiB limit per response and a 20-second budget for the entire fetch.
A failed request cancels the import. Room changes apply from the
selected wake date until the next change. **Disconnect** keeps saved readings.
**Remove imported data** also clears saved selections and sync health. Restore
the original configuration or remove its data before changing the mapping,
origin or zone. This keeps readings from different configurations separate.
Token rotation leaves the mapping intact.

To enable daily refresh, set `DOCTORINE_HA_AUTO_SYNC=true` on the backend
and restart it. The default is `false`. This setting never connects an account.

- The backend checks at 10:00 in `DOCTORINE_HA_TIMEZONE`, including across
  daylight saving changes. A restart after 10:00 catches up for today only.
  The latest manual or scheduled check since 10:00 counts for that day.
- A failed check between 10:00 and 11:00 gets one retry an hour later.
  Missing readings and access denials wait until the next day. Check the
  status in **Settings**, correct the connection or sensor configuration
  and choose **Sync history** to retry immediately. Outages longer than
  eight days can leave gaps.
- Only one sync runs at a time. If the connection is busy, the scheduler
  checks again once after a minute. **Disconnect** waits for an active import
  and prevents further requests, including pending retries. To return to
  manual sync, set the flag to `false` and restart the backend.

`GET /api/home-assistant/nights?from=2026-03-24&to=2026-03-30` returns up to
31 days inclusive. It uses sleep by wake date, preferring the highest-priority
source and then the longest interval. Missing sleep uses the labeled local
22:00–07:00 window. Durations use elapsed seconds across clock changes.
Each valid ppm reading covers time until the next valid, consecutive reading
at most 15 minutes later. Unknown states, unavailable sensors, other units
and longer gaps break coverage. Freshness describes recorded history at sync
time. A steady value without a new history entry and a silent sensor both
leave a gap. The mean weights each covered interval by its
duration within the window and is null without coverage. Peak also includes
isolated valid points and is null without observations. Individual readings remain in the
[measurement history](backend-go/internal/measurements/README.md).

For separate, optional presence, temperature, humidity and illuminance
summaries see [Home Assistant context](docs/journal.md#home-assistant-context).
The room schedule never opts you into these sources.

Run `go test -race -count=1 ./internal/homeassistant` in `backend-go` with
`DOCTORINE_TEST_DATABASE_URL` pointing to disposable local PostgreSQL for
the lifecycle tests. They use synthetic accounts and a loopback HA server.

## Single Sign-On (OIDC)

Optional login through Authelia (or any OIDC provider) next to the
password login. Set all four backend variables to enable it; leave all
unset to disable it. A partial set fails startup.

| Variable                       | Example                                                 |
| ------------------------------ | ------------------------------------------------------- |
| `DOCTORINE_OIDC_ISSUER_URL`    | `https://auth.mskalski.dev`                             |
| `DOCTORINE_OIDC_CLIENT_ID`     | `doctorine`                                             |
| `DOCTORINE_OIDC_CLIENT_SECRET` | client secret registered with the provider              |
| `DOCTORINE_OIDC_REDIRECT_URL`  | `https://doctorine.mskalski.dev/api/auth/oidc/callback` |

- Flow: authorization code with PKCE (S256), `client_secret_basic`,
  scopes `openid profile email`.
- `preferred_username` (from the ID token, or from userinfo for the
  same subject when the ID token omits it, as Authelia does by default)
  must exactly match an existing Doctorine username. No users are
  created; unknown users are refused.
- Both sign-in methods use the same session policy. By default the cookie
  lasts for the browser session and the server expires it after 24 hours.
  On a private device, select **Remember me for 30 days** before signing
  in for a persistent session with a fixed 30-day expiry. Signing out
  revokes the session. Existing sessions keep their original expiry.
  Password login and personal access tokens keep working, so they stay
  available as a fallback while the provider is down.
- Provider discovery runs on first use and is retried until it
  succeeds, so the backend starts even when the provider is down.
- The short-lived state cookie is HMAC-signed with a key derived from
  `DOCTORINE_JWT_SECRET` (or the client secret when that is unset).
- The issuer URL must match the provider's `issuer` exactly (watch for
  trailing slashes).

Authelia client example:

```yaml
identity_providers:
  oidc:
    clients:
      - client_id: doctorine
        client_name: Doctorine
        client_secret: '$pbkdf2-sha512$...'
        redirect_uris:
          - https://doctorine.mskalski.dev/api/auth/oidc/callback
        scopes: [openid, profile, email]
        response_types: [code]
        grant_types: [authorization_code]
        require_pkce: true
        pkce_challenge_method: S256
        token_endpoint_auth_method: client_secret_basic
```

## Commands

- `npm run dev`
- `npm run check`
- `npm run lint`
- `npm run test`
- `npm run test:e2e`
- `cd backend-go && go test ./...`
- `mise run dev`
- `mise run down`

## Security Notes

- Auth required for all `/api/*` routes except login/logout and the
  `/api/auth/oidc/*` login flow
- Session token stored in an HttpOnly cookie
- Production compose defaults `DOCTORINE_COOKIE_SECURE=true`; serve behind
  HTTPS and set an `https://` `ORIGIN` so secure cookies are sent. Local
  dev compose keeps it `false` for plain HTTP.
- Browser API calls route through SvelteKit `/api` proxy
- [Health Auto Export setup and repair](backend-go/internal/healthexport/README.md)
  uses a separate, expiring phone token for selected measurements
- Uploaded files are not served as static assets
- Personal app, not compliance-certified medical record software

### Required repository security settings

These GitHub settings are managed manually (not in code) and must stay enabled:

- Dependency graph — prerequisite; alerts are not generated without it
  (always on for public repos, enable explicitly for private ones)
- Dependabot alerts — surfaces vulnerable dependencies as security alerts
- Dependabot security updates — opens automated PRs for vulnerable deps

Renovate handles routine version bumps; Dependabot provides the vulnerability
signal. Verify with `gh api repos/Automaat/doctorine/dependabot/alerts`
(returns a JSON list when enabled, `403` when disabled). Re-enable via:

```bash
gh api -X PUT repos/Automaat/doctorine/vulnerability-alerts
gh api -X PUT repos/Automaat/doctorine/automated-security-fixes
```

## License

Private project

## Follow-up scheduling contract

Use the authenticated test orders API for Today, reminders, weekly
reviews and visit reports. Templates stay local until the user enables one.
Dates use UTC except for supplement reviews, which use the saved schedule
zone. Read the server's `today` value instead
of comparing dates in the browser's timezone.

- `GET /api/test-orders?status=requested` returns the active cycles. Use
  `(id, revision)` as the scheduling identity and recheck both before acting.
  A null `due_on` is unscheduled. `date_source` explains the date.
- `POST /api/test-orders` accepts a stable `request_key`. Retrying the same
  normalized request returns the current order. Reusing the key for another
  payload returns 409. Legacy callers can still send `test_keys` (all required).
- `PATCH /api/test-orders/{id}` accepts `revision` plus one action. Send
  `plan` with the replacement rule, `defer_until` with a later date,
  `status: canceled`, or `status: completed` with either `completed_on`
  (manual) or `evidence_ids` (explicit document selection). Refresh on 409.
  A completed cycle can create at most one active successor.
- `GET /api/test-orders/history` returns prior and current snapshots, newest
  first. The history contains private data and excludes retry keys and payloads.

Example of a user-enabled plan with one required marker and one alternative
group, repeated 12 calendar months after completion

```json
{
	"source": "user",
	"request_key": "sample-plan-1",
	"requirements": [["marker_a"], ["marker_b", "marker_c"]],
	"due_on": "2028-02-29",
	"cadence_months": 12,
	"preparation": "Bring previous reports"
}
```

The first cycle starts on `starts_on` (default today). A subsequent cycle
starts the day after the last completion. An overdue cycle stays open until
completed or canceled. Only saved results dated within that cycle through
today qualify. A single unambiguous new examination can complete an order
unless `manual_only` is set. Existing results, overlapping matches and
combined documents require explicit selection. The latest selected exam date
anchors the next due date, clamped to the last day of the target month.
Deleting evidence reopens the affected cycle and retires its pending successor.
A later independent completion or explicit cancellation is preserved.

## Withings blood pressure

Follow the [Withings setup and removal guide](docs/withings.md) to enable
optional, on-demand imports in Settings. Each user authorizes their own account.

## Private Telegram reminders

For optional button-only journal ratings, use a [separate private journal bot](docs/journal.md#private-telegram-buttons).

Delivery is off by default. Only the sole administrator of a private
single-user installation can opt in. Keep it off for demos. The sender
uses the follow-up plan directly and has no access to the examination
webhook payload. It accepts no inbound Telegram commands.

1. Independently confirm the numeric ID of the intended owner's private
   chat with the bot. Keep that ID and the bot token outside the repository.
2. Set these backend environment variables through the deployment's secret
   and configuration store. Leave the feature disabled until verified.

| Variable                              | Value                                                         |
| ------------------------------------- | ------------------------------------------------------------- |
| `DOCTORINE_TELEGRAM_ENABLED`          | `true` to make enrollment available                           |
| `DOCTORINE_TELEGRAM_BOT_TOKEN`        | Bot credential                                                |
| `DOCTORINE_TELEGRAM_VERIFIED_CHAT_ID` | Independently verified positive numeric chat ID               |
| `DOCTORINE_TELEGRAM_ORIGIN`           | HTTPS application origin without a path, query or credentials |
| `DOCTORINE_TELEGRAM_TIMEZONE`         | IANA zone such as `Europe/Warsaw`                             |

3. Sign in, open **Settings**, enter the matching ID and choose **Verify
   and enable reminders**. Telegram must confirm the same private chat
   during enrollment and before each send. Changing the configured ID
   pauses delivery. Disable the existing registration before opting in
   again. Personal tokens cannot manage this setting.

The scheduler checks at startup and every minute. It compares plan date
labels with the local calendar day, starting at 09:00 and stopping before
21:00. Due dates and the days seven days before and after each due date
qualify. Sunday's recap includes overdue cycles and the coming seven days.
Each active cycle counts once. Mute either category or snooze both until
the selected local date. Missed days are never replayed. A protected
message contains only the count and a fixed `/login` link with previews off.

### Ownership and recovery

- `telegram_preferences.user_id` owns the private destination and consent.
  `telegram_deliveries` is the outbox and log, unique by owner and local
  day. Both reference `users(id)` with cascading deletion. Revocation
  removes preferences and cancels pending work, retaining the daily key.
- Scheduling and the final locked check use only the recipient's orders.
  A second account suspends delivery to the installation-wide chat.
- Pending work holds only cycle IDs and revisions. The worker refreshes
  these against active orders and clears them when leaving pending state.
  A changed or withdrawn plan cancels stale work. A crash or lost response
  can leave an `uncertain` row even when no message arrived. Never retry
  that day automatically. A confirmed response records `sent`.
- Run `go test -race ./internal/reminders` in the Go backend with
  `DOCTORINE_TEST_DATABASE_URL` pointing to an isolated local PostgreSQL
  test server with database creation rights. Each test creates and drops
  its own database. All Telegram traffic goes to local HTTP test servers.
