package journal

import (
	"context"
	"errors"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrDenied   = errors.New("consent required")
	ErrConflict = errors.New("conflicting revision")
)

type Scope struct {
	Source  string `json:"source"`
	Purpose string `json:"purpose"`
}

var catalog = []Scope{
	{"doctorine", "journal"},
	{"doctorine", "sensitive"},
	{"telegram", "journal"},
	{"telegram", "reporting"},
	{"garmin-personal", "context"},
	{"garmin-personal", "extended"},
	{"home-assistant", "presence"},
	{"home-assistant", "temperature"},
	{"home-assistant", "humidity"},
	{"home-assistant", "light"},
	{"open_meteo", "weather"},
	{"open_meteo", "air"},
	{"device", "calendar"},
	{"device", "work"},
	{"device", "reading"},
	{"device", "photography"},
	{"device", "music"},
	{"device", "nutrition"},
	{"device", "movies"},
	{"device", "pressure"},
	{"device", "healthkit_steps"},
	{"device", "healthkit_sleep"},
	{"device", "healthkit_resting_heart_rate"},
	{"device", "healthkit_weight"},
	{"device", "healthkit_blood_pressure"},
}

type Consent struct {
	Scope
	Granted  bool   `json:"granted"`
	Revision int32  `json:"revision"`
	History  string `json:"history,omitempty"`
}

// RequireConsent holds the grant against concurrent revocation until tx ends.
// Call before writing, with the authenticated owner and a server-selected scope.
func RequireConsent(ctx context.Context, tx pgx.Tx, owner int, source, purpose string) error {
	_, err := consentRevision(ctx, tx, owner, Scope{source, purpose})
	return err
}

func consentRevision(ctx context.Context, tx pgx.Tx, owner int, scope Scope) (int32, error) {
	if !slices.Contains(catalog, scope) {
		return 0, ErrDenied
	}
	var revision int32
	err := tx.QueryRow(ctx, `SELECT revision FROM source_consents
 WHERE owner_id=$1 AND source=$2 AND purpose=$3 AND granted FOR SHARE`, owner, scope.Source, scope.Purpose).Scan(&revision)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrDenied
	}
	return revision, err
}

func consents(ctx context.Context, pool *pgxpool.Pool, owner int) ([]Consent, error) {
	rows, err := pool.Query(ctx, `SELECT source,purpose,granted,revision,coalesce(report_history,'') FROM source_consents WHERE owner_id=$1`, owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	saved := make(map[Scope]Consent)
	for rows.Next() {
		var c Consent
		if err := rows.Scan(&c.Source, &c.Purpose, &c.Granted, &c.Revision, &c.History); err != nil {
			return nil, err
		}
		saved[c.Scope] = c
	}
	result := make([]Consent, 0, len(catalog))
	for _, scope := range catalog {
		c := saved[scope]
		c.Scope = scope
		result = append(result, c)
	}
	return result, rows.Err()
}

func change(ctx context.Context, pool *pgxpool.Pool, owner int, c Consent) error {
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if c.Source == "open_meteo" && c.Granted {
			// An identical retry is read-only. Do not queue behind a refresh while holding the owner lock.
			var replay bool
			err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT FROM source_consents
 WHERE owner_id=$1 AND source=$2 AND purpose=$3 AND granted AND revision=$4)`,
				owner, c.Source, c.Purpose, c.Revision).Scan(&replay)
			if err != nil || replay {
				return err
			}
		}
		if c.Source == "open_meteo" && !c.Granted && c.Revision > 1 {
			// A slow provider holds only its grant. Never wait for it with
			// the owner-wide write lock, which would stall unrelated purposes.
			var id int
			if err := tx.QueryRow(ctx, "SELECT id FROM users WHERE id=$1 FOR KEY SHARE", owner).Scan(&id); err != nil {
				return err
			}
		} else if err := lockOwner(ctx, tx, owner); err != nil {
			return err
		}
		var old Consent
		err := tx.QueryRow(ctx, `SELECT granted,revision,coalesce(report_history,'') FROM source_consents
 WHERE owner_id=$1 AND source=$2 AND purpose=$3 FOR UPDATE`, owner, c.Source, c.Purpose).Scan(&old.Granted, &old.Revision, &old.History)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if old.Revision == c.Revision && old.Granted == c.Granted && old.History == c.History {
			return nil
		}
		if c.Revision != old.Revision+1 {
			return ErrConflict
		}
		_, err = tx.Exec(ctx, `INSERT INTO source_consents(owner_id,source,purpose,granted,revision,report_history)
 VALUES($1,$2,$3,$4,$5,nullif($6,'')) ON CONFLICT(owner_id,source,purpose)
 DO UPDATE SET granted=EXCLUDED.granted,revision=EXCLUDED.revision,report_history=EXCLUDED.report_history,updated_at=now()`,
			owner, c.Source, c.Purpose, c.Granted, c.Revision, c.History)
		if err == nil && c.Source == "telegram" && c.Purpose == "journal" && !c.Granted {
			return disconnectTelegram(ctx, tx, owner)
		}
		if err == nil && c.Source == "open_meteo" && !c.Granted {
			return disconnectOutdoor(ctx, tx, owner, c.Purpose)
		}
		return err
	})
}
