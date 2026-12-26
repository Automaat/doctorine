package journal

import (
	"context"
	"math"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Automaat/doctorine/backend-go/internal/measurements"
)

type comparisonData struct {
	days       []comparisonDay
	byDay      map[string]*comparisonDay
	report     ComparisonReport
	nights     []SleepWindow
	coverage   map[string]LifeCoverage
	entries    map[string][]Entry
	interviews []TelegramRating
	offsets    dayOffsets
}

func newComparisonData(from, to time.Time) *comparisonData {
	data := &comparisonData{
		byDay: make(map[string]*comparisonDay),
		report: ComparisonReport{
			From: from.Format(time.DateOnly), To: to.Format(time.DateOnly),
			Plan: []string{"energy", "sleepiness", "mood"}, Coverage: map[string]int{}, OffsetDays: []string{}, ContextDays: []string{},
		},
	}
	for date := from; !date.After(to); date = date.AddDate(0, 0, 1) {
		data.days = append(data.days, newComparisonDay(date))
	}
	for i := range data.days {
		data.byDay[data.days[i].date] = &data.days[i]
	}
	return data
}

func comparisonGrants(ctx context.Context, tx pgx.Tx, owner int) (map[Scope]bool, error) {
	grants, _, err := readGrants(ctx, tx, owner)
	return grants, err
}

func readGrants(ctx context.Context, tx pgx.Tx, owner int) (map[Scope]bool, string, error) {
	rows, err := tx.Query(ctx, `SELECT source,purpose,coalesce(report_history,'')
 FROM source_consents WHERE owner_id=$1 AND granted`, owner)
	if err != nil {
		return nil, "", err
	}
	defer rows.Close()
	grants := map[Scope]bool{}
	var history string
	for rows.Next() {
		var s Scope
		var choice string
		if err := rows.Scan(&s.Source, &s.Purpose, &choice); err != nil {
			return nil, "", err
		}
		grants[s] = true
		if s == (Scope{"telegram", "reporting"}) {
			history = choice
		}
	}
	return grants, history, rows.Err()
}

func (data *comparisonData) readDays(ctx context.Context, tx pgx.Tx, owner int, from, to time.Time, sensitive bool, grants map[Scope]bool) error {
	// Match timelineEntries for periods crossing the date line. Only periods can extend past to.
	start, end := from.AddDate(0, 0, -3), to.AddDate(0, 0, 2)
	rows, err := tx.Query(ctx, `SELECT (CASE WHEN $4 THEN payload ELSE payload #- '{scores,libido}' END)
 - 'activity' - 'client_id' - 'timezone' #- '{evening,note}'
 FROM journal_entries j WHERE j.owner_id=$1 AND NOT withdrawn AND source IN ('doctorine','device')
 AND (local_day BETWEEN $2 AND $3 OR (payload->>'kind'='context' AND local_day<=$5 AND
 (left(payload->>'ended_at',10)::date >= $2::date-7 OR (payload->>'context'='travel' AND NOT payload ? 'ended_at'))))
 AND NOT EXISTS (SELECT FROM journal_entries n WHERE n.owner_id=j.owner_id AND n.source=j.source
 AND n.client_id=j.client_id AND n.revision>j.revision)
 ORDER BY observed_at,source,client_id`, owner, from, to, sensitive, end)
	if err != nil {
		return err
	}
	entries, err := pgx.CollectRows(rows, pgx.RowTo[Entry])
	if err != nil {
		return err
	}
	var timeline Timeline
	for _, d := range data.days {
		timeline.Days = append(timeline.Days, TimelineDay{Day: d.date})
	}
	grouped := map[string][]Entry{}
	for _, e := range entries {
		if e.Kind == "check_in" && !e.hasCheckInAnswer() {
			continue
		}
		if e.Kind == "context" {
			timeline.addPeriod(e)
		} else {
			grouped[e.Day] = append(grouped[e.Day], e)
		}
	}
	ratings, err := ReadTelegramRatings(ctx, tx, owner, from, to, TelegramComparisons)
	if err != nil {
		return err
	}
	data.entries, data.interviews = grouped, ratings
	grouped = withInterviews(data.entries, data.interviews)
	store := measurements.NewTxStore(tx)
	samples, err := store.TimelineReadings(ctx, owner, start, end)
	if err != nil {
		return err
	}
	var clocks []measurements.GarminContext
	if grants[Scope{"garmin-personal", "context"}] {
		clocks, err = store.ListGarminContext(ctx, owner, start, end)
		if err != nil {
			return err
		}
	} else {
		samples = slices.DeleteFunc(samples, func(r measurements.Reading) bool { return r.SourceID == "garmin-personal" })
	}
	data.offsets = dayOffsets{}
	data.offsets.addSleep(clocks)
	for day, rows := range data.entries {
		for _, row := range rows {
			data.offsets.addObservation(day, row.ObservedAt)
		}
	}
	samples = timeline.align(clocks, comparisonSamples(samples))
	nights := sleepIntervals(samples)
	for i := range data.days {
		d := &data.days[i]
		sleep := d.applyTimeline(&timeline.Days[i])
		d.addEntries(grouped[d.date], data.report.Coverage)
		if night, ok := nights.selected(&timeline.Days[i], sleep); ok {
			data.nights = append(data.nights, night)
		}
	}
	return data.readExperiments(ctx, tx, owner)
}

func addInterviews(grouped map[string][]Entry, ratings []TelegramRating) {
	for _, r := range ratings {
		grouped[r.Day] = append(grouped[r.Day], Entry{Source: "telegram", Observation: Observation{
			Kind: "check_in", Provenance: Routine, Day: r.Day, ObservedAt: r.ObservedAt, Scores: map[string]int{r.Key: r.Value},
		}})
	}
	if len(ratings) > 0 {
		// Compare instants across offsets. Keep each source's deterministic order on ties.
		for _, day := range grouped {
			slices.SortStableFunc(day, func(a, b Entry) int {
				left, _ := time.Parse(time.RFC3339, a.ObservedAt)
				right, _ := time.Parse(time.RFC3339, b.ObservedAt)
				return left.Compare(right)
			})
		}
	}
}

func (data *comparisonData) readExperiments(ctx context.Context, tx pgx.Tx, owner int) error {
	rows, err := tx.Query(ctx, `SELECT DISTINCT key FROM habit_experiments, jsonb_each(entries)
 WHERE user_id=$1 AND key BETWEEN $2 AND $3 AND (value->>'confounder'<>'' OR value->>'adhered'='false')`,
		owner, data.report.From, data.report.To)
	if err != nil {
		return err
	}
	dates, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	for _, date := range dates {
		if d := data.byDay[date]; d != nil {
			d.context = true
			d.conflict = true
		}
	}
	return nil
}

func (data *comparisonData) readThyroid(ctx context.Context, tx pgx.Tx, owner int) error {
	rows, err := tx.Query(ctx, `SELECT to_char(e.exam_date,'YYYY-MM-DD'), er.value_numeric::float8, er.unit
 FROM examination_results er JOIN examinations e ON e.owner_id=er.owner_id AND e.id=er.examination_id
 WHERE er.owner_id=$1 AND e.exam_date BETWEEN $2::text::date AND $3::text::date AND er.test_key='tsh'
 AND er.value_numeric IS NOT NULL AND COALESCE(er.value_prefix,'')='' AND COALESCE(er.unit,'')<>''
 ORDER BY e.exam_date,er.id DESC`, owner, data.report.From, data.report.To)
	if err != nil {
		return err
	}
	defer rows.Close()
	var previous float64
	var day, unit string
	for rows.Next() {
		var date, u string
		var value float64
		if err := rows.Scan(&date, &value, &u); err != nil {
			return err
		}
		if date == day || math.IsNaN(value) || math.IsInf(value, 0) {
			continue
		}
		if d := data.byDay[date]; d != nil && unit == u && value != previous {
			d.arms["thyroid"] = value > previous
		}
		previous, unit, day = value, u, date
	}
	return rows.Err()
}

func selectedDate(ctx context.Context, tx pgx.Tx, owner int, date string) (string, error) {
	if date == "" {
		return "", nil
	}
	var ok bool
	err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT FROM treatment_events e
 WHERE user_id=$1 AND effective_on=$2::text::date AND NOT EXISTS
 (SELECT FROM treatment_events n WHERE n.user_id=e.user_id AND n.id=e.id AND n.revision>e.revision))`, owner, date).Scan(&ok)
	if !ok {
		return "", err
	}
	return date, err
}

func (data *comparisonData) summarize() {
	deriveComparisons(data.days)
	for _, d := range data.days {
		if d.arms["clock"] {
			data.report.OffsetDays = append(data.report.OffsetDays, d.date)
		}
		if d.context || d.conflict {
			data.report.ContextDays = append(data.report.ContextDays, d.date)
		}
		for _, key := range []string{"energy", "sleepiness", "mood", "steps", "training", "sleep", "hrv"} {
			if _, ok := d.values[key]; ok {
				data.report.Coverage[key]++
			}
		}
	}
}

func trendQuestion(id string) bool {
	switch id {
	case "topic_energy", "short_high", "racing_thoughts", "after_start", "yawn_context", "morning_reluctance":
		return true
	}
	return false
}

func questionResult(q ComparisonQuestion, r ComparisonRequest) ComparisonResult {
	lag := q.PrimaryLag
	if trendQuestion(q.ID) {
		r.Lag, r.Pattern = "", ""
	}
	if r.Lag != "" && q.ID != "treatment" {
		lag = r.Lag
	}
	exploratory := lag != q.PrimaryLag || (r.Pattern != "" && r.Pattern != "all")
	return ComparisonResult{ComparisonQuestion: q, Lag: lag, Exploratory: exploratory, Readiness: "insufficient", Missing: []string{}, Pairs: []ComparisonPair{}}
}

type comparisonSource struct {
	adapter ComparisonAdapter
	ids     []string
}

func selectQuestions(id string, private bool, adapters []ComparisonAdapter) ([]ComparisonQuestion, []comparisonSource, error) {
	catalog := comparisonCatalog()
	var sources []comparisonSource
	for _, a := range adapters {
		source := comparisonSource{adapter: a}
		for _, q := range a.Questions() {
			if _, ok := windows[q.PrimaryLag]; !ok || q.Private || q.Outcome == "libido" || q.Outcome == "" || q.Unit == "" || q.Title == "" || q.Contrast == "" || !clientID.MatchString(q.ID) || q.ID == "all" ||
				slices.ContainsFunc(catalog, func(c ComparisonQuestion) bool { return c.ID == q.ID }) {
				return nil, nil, errComparison
			}
			catalog = append(catalog, q)
			if id == "all" || id == q.ID {
				source.ids = append(source.ids, q.ID)
			}
		}
		if len(source.ids) > 0 {
			sources = append(sources, source)
		}
	}
	if id != "all" {
		idx := slices.IndexFunc(catalog, func(q ComparisonQuestion) bool { return q.ID == id })
		if idx < 0 || (private && !catalog[idx].Private) {
			return nil, nil, errComparison
		}
		catalog = catalog[idx : idx+1]
	}
	return catalog, sources, nil
}

func (data *comparisonData) adapters(ctx context.Context, tx pgx.Tx, owner int, from, to time.Time, sources []comparisonSource) error {
	for _, source := range sources {
		if a, ok := source.adapter.(interface {
			forReport(*comparisonData, []string) ComparisonAdapter
		}); ok {
			source.adapter = a.forReport(data, source.ids)
		}
		observations, err := source.adapter.Observations(ctx, tx, owner, from, to)
		if err != nil {
			return err
		}
		seen := map[[2]string]bool{}
		for _, v := range observations {
			d := data.byDay[v.Day]
			if d == nil || !slices.Contains(source.ids, v.Question) {
				continue
			}
			key := [2]string{v.Day, v.Question}
			if seen[key] {
				if d.arms[v.Question] != v.Exposed {
					delete(d.arms, v.Question)
				}
				continue
			}
			d.arms[v.Question] = v.Exposed
			seen[key] = true
		}
	}
	return nil
}

type comparisonSelection struct {
	catalog []ComparisonQuestion
	sources []comparisonSource
	grants  map[Scope]bool
	access  RatingAccess
}

// ReadComparisons uses the authenticated owner and a single read-only snapshot.
func ReadComparisons(ctx context.Context, tx pgx.Tx, owner int, r ComparisonRequest, adapters ...ComparisonAdapter) (ComparisonReport, error) {
	from, to, err := r.bounds(owner)
	if err != nil {
		return ComparisonReport{}, err
	}
	priorFrom := from.Add(-to.Sub(from)).AddDate(0, 0, -1)
	if r.IncludePrevious && priorFrom.Year() < 2 {
		return ComparisonReport{}, errComparison
	}
	catalog, sources, err := selectQuestions(r.Question, r.Private, adapters)
	if err != nil {
		return ComparisonReport{}, err
	}
	grants, history, err := readGrants(ctx, tx, owner)
	if err != nil {
		return ComparisonReport{}, err
	}
	selection := comparisonSelection{catalog: catalog, sources: sources, grants: grants, access: ratingAccess(grants, history)}
	current, err := selection.read(ctx, tx, owner, r, from, to)
	if err != nil {
		return ComparisonReport{}, err
	}
	if r.IncludePrevious {
		previous, err := selection.read(ctx, tx, owner, r, priorFrom, from.AddDate(0, 0, -1))
		if err != nil {
			return ComparisonReport{}, err
		}
		current.attachPrevious(previous)
	}
	return current.report, nil
}

func (data *comparisonData) attachPrevious(previous *comparisonData) {
	// Only annotate the boundary. Keep each period's matching and coverage independent.
	last := previous.days[len(previous.days)-1]
	first := data.days[0]
	if last.offset != nil && first.offset != nil && *last.offset != *first.offset && !first.arms["clock"] {
		data.report.OffsetDays = append([]string{first.date}, data.report.OffsetDays...)
	}
	data.report.Previous = &previous.report
}

func (s comparisonSelection) read(ctx context.Context, tx pgx.Tx, owner int, r ComparisonRequest, from, to time.Time) (*comparisonData, error) {
	enabled := s.grants[Scope{"doctorine", "journal"}]
	sensitive := s.catalog[0].Outcome == "libido"
	private := enabled && r.Private && (!sensitive || s.grants[Scope{"doctorine", "sensitive"}])
	data := newComparisonData(from, to)
	data.report.Questions = []ComparisonResult{}
	if enabled {
		if err := data.readDays(ctx, tx, owner, from, to, private && sensitive, s.grants); err != nil {
			return nil, err
		}
		if private && r.Question == "thyroid" {
			if err := data.readThyroid(ctx, tx, owner); err != nil {
				return nil, err
			}
		}
		if private && r.Question == "treatment" {
			date, err := selectedDate(ctx, tx, owner, r.TreatmentDay)
			if err != nil {
				return nil, err
			}
			r.TreatmentDay = date
		}
		data.summarize()
		if err := data.adapters(ctx, tx, owner, from, to, s.sources); err != nil {
			return nil, err
		}
	}
	var observations []trendDay
	for _, q := range s.catalog {
		if r.IncludePrevious && (!enabled || q.Private) {
			continue
		}
		result := questionResult(q, r)
		if coverage, ok := data.coverage[q.ID]; ok {
			result.SourceCoverage = &coverage
		}
		switch {
		case !enabled || (q.Private && !private):
			result.Readiness = "locked"
			result.Next = "Włącz dziennik w ustawieniach zgód"
			if enabled {
				result.Next = "Wybierz osobno i potwierdź dostęp dla tego raportu"
				if q.Outcome == "libido" {
					result.Next += " przy aktywnej zgodzie na dane wrażliwe"
				}
			}
			result.Missing = append(result.Missing, result.Next)
		case trendQuestion(q.ID):
			if observations == nil {
				observations = data.trendDays()
			}
			result.describeTrend(data.days, observations, s.access, s.grants[Scope{"garmin-personal", "context"}])
		case q.ID == "treatment":
			result.beforeAfter(data.days, r.TreatmentDay)
		default:
			result.estimate(data.days, r.Pattern)
		}
		data.report.Questions = append(data.report.Questions, result)
	}
	return data, nil
}
