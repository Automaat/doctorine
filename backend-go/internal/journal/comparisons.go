package journal

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Automaat/doctorine/backend-go/internal/auth"
	"github.com/Automaat/doctorine/backend-go/internal/httputil"
)

type ComparisonRequest struct {
	AccountID       int    `json:"account_id"`
	From            string `json:"from"`
	To              string `json:"to"`
	Question        string `json:"question"`
	Lag             string `json:"lag,omitempty"`
	Pattern         string `json:"pattern,omitempty"`
	Private         bool   `json:"private,omitempty"`
	TreatmentDay    string `json:"treatment_day,omitempty"`
	IncludePrevious bool   `json:"include_previous,omitempty"`
}

type ComparisonReport struct {
	From        string             `json:"from"`
	To          string             `json:"to"`
	Plan        []string           `json:"plan"`
	Coverage    map[string]int     `json:"coverage"`
	OffsetDays  []string           `json:"offset_days"`
	ContextDays []string           `json:"context_days"`
	Questions   []ComparisonResult `json:"questions"`
	Previous    *ComparisonReport  `json:"previous,omitempty"`
}

type ComparisonQuestion struct {
	ID         string `json:"id"`
	Title      string `json:"title"`
	Contrast   string `json:"contrast"`
	Outcome    string `json:"outcome"`
	Unit       string `json:"unit"`
	PrimaryLag string `json:"primary_lag"`
	Private    bool   `json:"private"`
}

type ComparisonResult struct {
	ComparisonQuestion
	Trend            *JournalTrend    `json:"trend,omitempty"`
	Lag              string           `json:"lag"`
	Exploratory      bool             `json:"exploratory"`
	Readiness        string           `json:"readiness"`
	Missing          []string         `json:"missing"`
	Next             string           `json:"next"`
	EligibleDays     int              `json:"eligible_days"`
	ObservedDays     int              `json:"observed_days"`
	ExposureDays     int              `json:"exposure_days"`
	ReferenceDays    int              `json:"reference_days"`
	IndependentPairs int              `json:"independent_pairs"`
	Pairs            []ComparisonPair `json:"pairs"`
	Difference       *float64         `json:"difference,omitempty"`
	Uncertainty      *float64         `json:"uncertainty,omitempty"`
	SourceCoverage   *LifeCoverage    `json:"source_coverage,omitempty"`
}

type ComparisonPair struct {
	Exposed        string   `json:"exposed"`
	Reference      string   `json:"reference"`
	ExposureDates  []string `json:"exposure_dates"`
	ReferenceDates []string `json:"reference_dates"`
}

// ComparisonAdapter declares fixed public contrasts before loading consented daily aggregates.
type ComparisonAdapter interface {
	Questions() []ComparisonQuestion
	Observations(context.Context, pgx.Tx, int, time.Time, time.Time) ([]ComparisonObservation, error)
}

// ComparisonObservation represents one complete local day. Omit unknown or partial values.
type ComparisonObservation struct {
	Day      string
	Question string
	Exposed  bool
}

var (
	windows       = map[string][2]int{"same": {0, 0}, "next": {1, 1}, "2-7": {2, 7}, "8-14": {8, 14}, "15-28": {15, 28}}
	errComparison = errors.New("invalid comparison")
)

func comparisonCatalog() []ComparisonQuestion {
	return []ComparisonQuestion{
		{"short_sleep", "Sen i energia", "Sen krótszy o ≥60 min od własnej średniej vs co najmniej średnia", "energy", "pkt", "next", false},
		{"engagement", "Pochłonięcie", "Potwierdzone pochłonięcie ≥90 vs <90 min", "energy", "pkt", "next", false},
		{"combined", "Krótki sen i pochłonięcie", "Krótszy sen i ≥90 min pochłonięcia vs sen od średniej i <90 min", "energy", "pkt", "next", false},
		{"travel", "Podróż", "Potwierdzona podróż vs pobyt w domu", "energy", "pkt", "same", false},
		{"return", "Po powrocie", "Pierwszy dzień po powrocie vs dom poza tygodniem powrotu", "energy", "pkt", "same", false},
		{"training", "Regularność treningów", "Tydzień z ≥3 dniami treningu vs 1 dzień", "energy", "pkt", "2-7", false},
		{"variability", "Zmienność energii", "Tydzień z ≥3 dniami treningu vs 1 dzień", "energy_sd", "pkt", "2-7", false},
		{"social", "Obciążenie społeczne", "Natężenie 4–5 vs 1–2", "energy", "pkt", "next", false},
		{"sensory", "Obciążenie sensoryczne", "Natężenie 4–5 vs 1–2", "energy", "pkt", "next", false},
		{"rest", "Długość snu i wypoczęcie", "Sen <7 h vs 7–9 h", "morning_rest", "pkt", "same", false},
		{"clock", "Zmiana czasu i HRV", "Zmiana przesunięcia UTC vs stałe przesunięcie", "hrv", "ms", "next", false},
		{"strength", "Trening i nastrój", "Trening siłowy vs inny trening", "mood", "pkt", "next", false},
		{"meal", "Senność po posiłku", "Dni z ≥5000 vs <5000 kroków, ocena do 2 h po posiłku", "post_meal", "pkt", "same", false},
		{"focus", "Skupienie i przeciążenie", "Sesja skupienia ≥90 vs <90 min", "overload", "pkt", "same", false},
		{"initiation", "Rozpoczęcie i przyjemność", "Trudność 4–5 vs 1–2 przy podjętej próbie", "pleasure", "pkt", "same", false},
		{"leave", "Wolne", "Zaznaczone wolne vs dzień roboczy", "energy", "pkt", "same", false},
		{"weekend", "Typ dnia", "Weekend vs dzień roboczy", "energy", "pkt", "same", false},
		{"season", "Pory roku", "Czerwiec–sierpień vs grudzień–luty", "energy", "pkt", "same", false},
		{"spring", "Pory przejściowe", "Marzec–maj vs wrzesień–listopad", "energy", "pkt", "same", false},
		{"topic_energy", "Jeden temat i energia", "Pochłonięcie jednym tematem a pochłonięcie wieloma tematami", "trend", "pkt", "next", false},
		{"short_high", "Krótki sen i wysoka energia", "Sen krótszy o co najmniej godzinę od własnej średniej a sen co najmniej tak długi jak średnia", "trend", "pp", "same", false},
		{"racing_thoughts", "Gonitwa myśli", "Gonitwa myśli a wyraźnie zaznaczony brak sygnałów", "trend", "mixed", "same", false},
		{"after_start", "Trudność po rozpoczęciu", "Trudność po rozpoczęciu a trudność przed rozpoczęciem tej samej czynności", "trend", "pkt", "same", false},
		{"yawn_context", "Ziewanie i kofeina", "Znudzenie, senność i zapisana dawka kofeiny", "trend", "mixed", "same", false},
		{"morning_reluctance", "Poranna niechęć do działania", "Mała chęć rozpoczęcia dnia (1–2) a duża (4–5)", "trend", "pp", "same", false},
		{"private_sleep", "Prywatna ocena i sen", "Sen <7 h vs 7–9 h", "libido", "pkt", "same", true},
		{"private_mood", "Prywatna ocena i nastrój", "Nastrój 4–5 vs 1–2", "libido", "pkt", "same", true},
		{"private_activity", "Prywatna ocena i ruch", "≥5000 vs <5000 kroków", "libido", "pkt", "same", true},
		{"thyroid", "Trend TSH i energia", "Wzrost vs spadek między kolejnymi wynikami w tej samej jednostce", "energy", "pkt", "next", true},
		{"treatment", "Prywatna data i energia", "28 dni po vs 28 dni przed wybraną datą", "energy", "pkt", "same", true},
	}
}

func (r ComparisonRequest) bounds(owner int) (time.Time, time.Time, error) {
	from, e1 := time.Parse(time.DateOnly, r.From)
	to, e2 := time.Parse(time.DateOnly, r.To)
	_, known := windows[r.Lag]
	if owner < 1 || r.AccountID != owner || e1 != nil || e2 != nil || from.Year() < 2 || to.Year() > 9998 || to.Before(from) || to.After(from.AddDate(0, 0, 365)) ||
		(!known && r.Lag != "") || !slices.Contains([]string{"", "all", "isolated", "run"}, r.Pattern) ||
		(r.TreatmentDay != "" && (!r.Private || r.Question != "treatment" || !validDay(r.TreatmentDay) || r.TreatmentDay < r.From || r.TreatmentDay > r.To)) ||
		(r.Private && r.Question == "all") ||
		(r.IncludePrevious && (r.Question != "all" || r.Lag != "" || r.Pattern != "" && r.Pattern != "all")) {
		return from, to, errComparison
	}
	return from, to, nil
}

func registerComparisons(r chi.Router, pool *pgxpool.Pool, bot *Telegram, adapters ...ComparisonAdapter) {
	r.Method(http.MethodPost, "/api/journal/comparisons", auth.RequireSession(comparisonHandler(pool, bot, false, adapters)))
	r.Method(http.MethodPost, "/api/journal/telegram/weekly", auth.RequireSession(comparisonHandler(pool, bot, true, adapters)))
}

func comparisonHandler(pool *pgxpool.Pool, bot *Telegram, weekly bool, adapters []ComparisonAdapter) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		var request ComparisonRequest
		if !decode(w, r, &request) || (weekly && !request.IncludePrevious) {
			httputil.WriteDetailError(w, 400, "Invalid comparison")
			return
		}
		ctx := r.Context()
		var report ComparisonReport
		err := pgx.BeginTxFunc(ctx, pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
			owner := auth.OwnerID(ctx)
			if weekly {
				if err := bot.weeklyAccess(ctx, tx, owner); err != nil {
					return err
				}
			}
			var err error
			report, err = ReadComparisons(ctx, tx, owner, request, adapters...)
			return err
		})
		if errors.Is(err, errComparison) {
			httputil.WriteDetailError(w, 400, "Invalid comparison")
			return
		}
		respond(w, report, err)
	}
}

// The shared URL grants nothing. Recheck the binding and grants in the report snapshot.
func (b *Telegram) weeklyAccess(ctx context.Context, tx pgx.Tx, owner int) error {
	if b == nil || b.owner != owner || b.summaryOrigin == "" {
		return ErrDenied
	}
	s, err := b.state(ctx, tx)
	if err != nil {
		return err
	}
	if !s.bound || s.Status != "paired" || !s.schedule.WeeklyLink || s.schedule.Evening == "" || s.schedule.Paused || !s.schedule.valid() {
		return ErrDenied
	}
	grants, err := comparisonGrants(ctx, tx, owner)
	if err != nil {
		return err
	}
	if !grants[Scope{"telegram", "journal"}] || !grants[Scope{"doctorine", "journal"}] {
		return ErrDenied
	}
	return nil
}
