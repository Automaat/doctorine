package journal

import (
	"context"
	"slices"
	"strconv"

	"github.com/jackc/pgx/v5"
)

var daySignals = []question{
	{"signal_absorbed", "Trudno przerwać"},
	{"signal_stuck", "Nie mogę zacząć"},
	{"signal_racing", "Gonitwa myśli"},
	{"signal_scattered", "Skaczę po zadaniach"},
	{"signal_quiet", "Potrzebuję ciszy"},
	{"signal_unclear", "Nie wiem, co czuję"},
	{"signal_yawning", "Mocno ziewam"},
	{"signal_drained", "Brak sił psych."},
}

func signalRows(prefix string, selected []string) [][]button {
	var rows [][]button
	for i, signal := range daySignals {
		if slices.Contains(selected, signal.key) {
			continue
		}
		if len(rows) == 0 || len(rows[len(rows)-1]) == 2 {
			rows = append(rows, []button{})
		}
		rows[len(rows)-1] = append(rows[len(rows)-1], button{signal.label, prefix + "s" + strconv.Itoa(i+1)})
	}
	return rows
}

// Keep just the count in delivery metadata. A signal is itself an answer.
// Its ordinal in the journal reflects tap order, not the button position.
// A withdrawal never makes a stale callback eligible for replay.
func (b *Telegram) selectedSignals(ctx context.Context, tx pgx.Tx, s telegramState) ([]string, error) {
	n := s.progress.SignalCount
	if n == 0 {
		return nil, nil
	}
	if n < 0 || n > len(daySignals) || s.prompt == "" {
		return nil, ErrConflict
	}
	ids := make([]string, n)
	for i := range ids {
		ids[i] = s.prompt + ".signal" + strconv.Itoa(i+1)
	}
	var selected []string
	err := tx.QueryRow(ctx, `SELECT array_agg(payload->>'kind') FROM journal_entries
 WHERE owner_id=$1 AND source='telegram' AND client_id=ANY($2) AND revision=1`, b.owner, ids).Scan(&selected)
	if err != nil {
		return nil, err
	}
	if len(selected) != n {
		return nil, ErrConflict
	}
	return selected, nil
}

func (b *Telegram) recordSignal(ctx context.Context, tx pgx.Tx, s *telegramState, action string, entry Entry) (bool, error) {
	if len(action) != 2 || action[1] < '1' || int(action[1]-'1') >= len(daySignals) {
		return false, nil
	}
	signal := daySignals[action[1]-'1']
	selected, err := b.selectedSignals(ctx, tx, *s)
	if err != nil || slices.Contains(selected, signal.key) {
		return false, err
	}
	entry.Kind = signal.key
	entry.ClientID += ".signal" + strconv.Itoa(len(selected)+1)
	if !entry.validate() {
		return false, ErrConflict
	}
	if err := saveLocked(ctx, tx, b.owner, entry, telegramOrigin{}); err != nil {
		return false, err
	}
	s.progress.SignalCount++
	if s.progress.completeInterview() {
		s.prompt = ""
	}
	return true, nil
}
