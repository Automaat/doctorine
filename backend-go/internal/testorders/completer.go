package testorders

import (
	"context"
	"log/slog"
	"time"

	"github.com/Automaat/doctorine/backend-go/internal/auth"
	"github.com/Automaat/doctorine/backend-go/internal/examinations"
)

const completeTimeout = 5 * time.Second

// MatchStore completes orders covered by a created examination.
type MatchStore interface {
	CompleteMatching(ctx context.Context, examinationID int, examTestKeys []string) (int, error)
}

// Completer checks the saved examination synchronously before the response.
type Completer struct {
	store  MatchStore
	logger *slog.Logger
}

func NewCompleter(store MatchStore, logger *slog.Logger) *Completer {
	if logger == nil {
		logger = slog.Default()
	}
	return &Completer{store: store, logger: logger}
}

func (c *Completer) ExaminationCreated(event examinations.ExaminationCreatedEvent) {
	ctx, cancel := context.WithTimeout(auth.WithUser(context.Background(), &auth.User{ID: event.OwnerID}), completeTimeout)
	defer cancel()
	completed, err := c.store.CompleteMatching(ctx, event.ExaminationID, event.TestKeys)
	if err != nil {
		c.logger.Error("auto-complete test orders", "err", err, "examination_id", event.ExaminationID)
		return
	}
	if completed > 0 {
		c.logger.Info("auto-completed test orders", "count", completed, "examination_id", event.ExaminationID)
	}
}
