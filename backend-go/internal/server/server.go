package server

import (
	"context"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Automaat/doctorine/backend-go/internal/auth"
	"github.com/Automaat/doctorine/backend-go/internal/documents"
	"github.com/Automaat/doctorine/backend-go/internal/examinations"
	"github.com/Automaat/doctorine/backend-go/internal/experiments"
	"github.com/Automaat/doctorine/backend-go/internal/healthexport"
	"github.com/Automaat/doctorine/backend-go/internal/history"
	"github.com/Automaat/doctorine/backend-go/internal/homeassistant"
	"github.com/Automaat/doctorine/backend-go/internal/illnesses"
	"github.com/Automaat/doctorine/backend-go/internal/journal"
	"github.com/Automaat/doctorine/backend-go/internal/measurements"
	"github.com/Automaat/doctorine/backend-go/internal/metrics"
	"github.com/Automaat/doctorine/backend-go/internal/overview"
	"github.com/Automaat/doctorine/backend-go/internal/profile"
	"github.com/Automaat/doctorine/backend-go/internal/reminders"
	"github.com/Automaat/doctorine/backend-go/internal/results"
	"github.com/Automaat/doctorine/backend-go/internal/supplements"
	"github.com/Automaat/doctorine/backend-go/internal/testorders"
	"github.com/Automaat/doctorine/backend-go/internal/treatments"
	"github.com/Automaat/doctorine/backend-go/internal/visit"
	"github.com/Automaat/doctorine/backend-go/internal/weights"
	"github.com/Automaat/doctorine/backend-go/internal/withings"
)

const requestTimeout = 60 * time.Second

type Config struct {
	Addr            string
	CORSOrigins     string
	CookieSecure    bool
	UploadDir       string
	WebhookURL      string
	WebhookOwner    int
	Telegram        *reminders.Telegram
	JournalTelegram *journal.Telegram
	OIDC            *auth.OIDCConfig
	HomeAssistant   *homeassistant.Config
	Withings        *withings.Config
	Outdoors        journal.Outdoors
}

type Deps struct {
	Pool *pgxpool.Pool
}

// ResolveJournalOwner keeps an erased account's configuration from disabling
// the API or assigning its bot to a different account on restart.
func (cfg *Config) ResolveJournalOwner(ctx context.Context, pool *pgxpool.Pool, logger *slog.Logger) error {
	if cfg.JournalTelegram == nil {
		return nil
	}
	found, err := cfg.JournalTelegram.HasOwner(ctx, pool)
	if err != nil {
		return err
	}
	if !found {
		logger.Warn("journal Telegram disabled because the configured account is absent")
		cfg.JournalTelegram = nil
	}
	return nil
}

// New builds the HTTP handler and a drain func that blocks until background work
// (e.g. outbound webhooks) finishes or its context is done. Callers invoke drain
// after the HTTP server has shut down.
func New(cfg Config, logger *slog.Logger, deps Deps) (http.Handler, func(context.Context)) {
	if logger == nil {
		logger = slog.Default()
	}
	r := chi.NewRouter()
	r.Use(requestObserver(logger))
	r.Use(middleware.Recoverer)
	r.Use(middleware.Timeout(requestTimeout))
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   splitOrigins(cfg.CORSOrigins),
		AllowedMethods:   []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"*"},
		AllowCredentials: true,
	}))

	var healthPool pinger
	if deps.Pool != nil {
		healthPool = deps.Pool
	}
	r.Get("/health", healthHandler(logger, healthPool))
	r.Handle("/metrics", metrics.Handler())

	drain := func(context.Context) {}
	if deps.Pool != nil {
		drain = registerRoutes(r, cfg, deps.Pool, logger)
	}
	return r, drain
}

func requestObserver(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "private, no-store")
			start := time.Now()
			ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
			next.ServeHTTP(ww, r)
			status := ww.Status()
			if status == 0 {
				status = http.StatusOK
			}
			route := chi.RouteContext(r.Context()).RoutePattern()
			duration := time.Since(start)
			metrics.ObserveRequest(r.Method, route, status, duration)
			logger.Info("request",
				"method", r.Method,
				"route", route,
				"status", status,
				"bytes", ww.BytesWritten(),
				"latency_ms", float64(duration.Microseconds())/1000.0,
			)
		})
	}
}

func registerRoutes(r chi.Router, cfg Config, pool *pgxpool.Pool, logger *slog.Logger) func(context.Context) {
	store := auth.NewStore(pool)
	authHandler := auth.NewHandler(store, cfg.CookieSecure, logger)

	r.Post("/api/auth/login", authHandler.Login)
	r.Post("/api/auth/logout", authHandler.Logout)
	healthexport.Register(r, pool, store)
	journal.RegisterDeviceSync(r, pool)

	oidcHandler := auth.NewOIDCHandler(cfg.OIDC, authHandler)
	r.Get("/api/auth/oidc/status", oidcHandler.Status)
	r.Get("/api/auth/oidc/login", oidcHandler.Login)
	r.With(oidcLoginProtection(cfg.OIDC).Handler).Post("/api/auth/oidc/login", oidcHandler.Login)
	r.Get("/api/auth/oidc/callback", oidcHandler.Callback)

	drain := func(context.Context) {}
	testOrderStore := testorders.NewStore(pool)
	// Auto-complete matching coach orders whenever an examination is created.
	notifiers := []examinations.Notifier{testorders.NewCompleter(testOrderStore, logger)}
	if cfg.WebhookURL != "" && cfg.WebhookOwner > 0 {
		httpNotifier := examinations.NewHTTPNotifier(cfg.WebhookURL, logger)
		httpNotifier.BindOwner(pool, cfg.WebhookOwner)
		notifiers = append(notifiers, httpNotifier)
		drain = httpNotifier.Shutdown
	}

	r.Group(func(r chi.Router) {
		r.Use(auth.Authenticate(store))
		journal.RegisterWithSignals(r, pool, cfg.JournalTelegram, homeassistant.Presence{}, journal.LifeContext{Home: homeassistant.SleepConditions})
		cfg.Outdoors.Register(r, pool)
		account := Account{pool: pool, uploads: cfg.UploadDir, secure: cfg.CookieSecure}
		r.Method(http.MethodGet, "/api/account/export", auth.RequireSession(http.HandlerFunc(account.Export)))
		r.Method(http.MethodDelete, "/api/account", auth.RequireSession(http.HandlerFunc(account.Delete)))
		preferences := auth.RequireSession(profile.Handler{Pool: pool})
		r.Method(http.MethodGet, "/api/account/profile", preferences)
		r.Method(http.MethodPost, "/api/account/profile", preferences)
		r.Get("/api/auth/me", authHandler.Me)
		withings.Handler{Pool: pool, Config: cfg.Withings}.Register(r)
		settings := auth.RequireSession(reminders.Handler{Pool: pool, Bot: cfg.Telegram})
		for _, method := range []string{http.MethodGet, http.MethodPost, http.MethodDelete} {
			r.Method(method, "/api/reminders", settings)
		}
		r.Method(http.MethodGet, "/api/tokens", auth.RequireSession(http.HandlerFunc(authHandler.ListTokens)))
		r.Method(http.MethodPost, "/api/tokens", auth.RequireSession(http.HandlerFunc(authHandler.CreateToken)))
		r.Method(http.MethodDelete, "/api/tokens/{id}", auth.RequireSession(http.HandlerFunc(authHandler.RevokeToken)))

		documentStore := documents.NewStore(pool)
		documentsHandler := documents.NewHandler(documentStore, cfg.UploadDir, logger)
		illnessHandler := illnesses.NewHandler(illnesses.NewStore(pool), logger)
		examinationHandler := examinations.NewHandler(examinations.NewStore(pool), logger, notifiers...)
		supplementHandler := supplements.NewHandler(supplements.NewStore(pool), logger)
		treatmentHandler := treatments.NewHandler(treatments.NewStore(pool), logger)
		weightHandler := weights.NewHandler(weights.NewStore(pool), logger)
		resultHandler := results.NewHandler(results.NewStore(pool), logger)
		overviewHandler := overview.NewHandler(pool, documentStore, logger)

		r.Get("/api/overview", overviewHandler.Get)
		r.Method(http.MethodGet, "/api/visit-summary", auth.RequireSession(visit.Handler{Pool: pool}))
		r.Method(http.MethodPost, "/api/history/query", auth.RequireSession(history.Handler{Pool: pool}))
		experiments.Register(r, pool)
		homeassistant.Register(r, pool, cfg.HomeAssistant)
		r.Get("/api/illnesses", illnessHandler.List)
		r.Post("/api/illnesses", illnessHandler.Create)
		r.Get("/api/supplements", supplementHandler.List)
		r.Post("/api/supplements", supplementHandler.Create)
		r.Post("/api/supplements/{id}/revisions", supplementHandler.Revise)
		r.Get("/api/supplements/evidence", supplementHandler.Evidence)
		r.Get("/api/supplements/preview", supplementHandler.Preview)
		r.Get("/api/treatment-events", treatmentHandler.List)
		r.Post("/api/treatment-events", treatmentHandler.Create)
		r.Get("/api/treatment-events/{id}/revisions", treatmentHandler.Revisions)
		r.Post("/api/treatment-events/{id}/corrections", treatmentHandler.Correct)
		r.Get("/api/weights", weightHandler.List)
		r.Post("/api/weights", weightHandler.Create)
		r.Delete("/api/weights/{id}", weightHandler.Delete)
		measurementStore := measurements.NewStore(pool)
		r.Get("/api/measurements", measurementStore.Read)
		r.Get("/api/measurements/daily", measurementStore.ReadDaily)
		r.Get("/api/measurements/health", measurementStore.ReadHealth)
		r.Get("/api/measurements/garmin-context", measurementStore.ReadGarminContext)
		r.Get("/api/blood-pressure", measurementStore.ReadPressure)
		r.Post("/api/blood-pressure", measurementStore.WritePressure)
		r.Patch("/api/blood-pressure/{id}", measurementStore.WritePressure)
		r.Delete("/api/blood-pressure/{id}", measurementStore.WritePressure)
		r.Get("/api/results/latest", resultHandler.Latest)
		r.Get("/api/results/trend/{test_key}", resultHandler.Trend)
		testorders.Register(r, testOrderStore, logger)
		r.Get("/api/examinations", examinationHandler.List)
		r.Get("/api/examinations/{id}", examinationHandler.Get)
		r.Post("/api/examinations", examinationHandler.Create)
		r.Delete("/api/examinations/{id}", examinationHandler.Delete)
		r.Get("/api/documents", documentsHandler.List)
		r.Post("/api/documents", documentsHandler.Upload)
		r.Get("/api/documents/{id}/download", documentsHandler.Download)
		r.Get("/api/documents/{id}/preview", documentsHandler.Preview)
		r.Post("/api/documents/{id}/confirm", examinationHandler.ConfirmReport)
		r.Delete("/api/documents/{id}", documentsHandler.Delete)
	})

	return drain
}

func splitOrigins(raw string) []string {
	if raw == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		cleaned := strings.TrimSpace(part)
		if cleaned != "" {
			out = append(out, cleaned)
		}
	}
	return out
}

// SvelteKit forwards the public origin to an API with a different internal host.
// Only the configured callback origin needs to submit the sign-in form.
func oidcLoginProtection(cfg *auth.OIDCConfig) *http.CrossOriginProtection {
	protection := http.NewCrossOriginProtection()
	if cfg == nil {
		return protection
	}
	callback, err := url.Parse(cfg.RedirectURL)
	if err != nil {
		return protection
	}
	if err := protection.AddTrustedOrigin(callback.Scheme + "://" + callback.Host); err != nil {
		return http.NewCrossOriginProtection()
	}
	return protection
}
