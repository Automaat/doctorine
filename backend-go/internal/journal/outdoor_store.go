package journal

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	errBoundary = errors.New("unsupported local day")
	errCooldown = errors.New("outdoor cooldown")
	errRequest  = errors.New("invalid outdoor request")
)

type outdoorRequest struct {
	Confirmation string `json:"confirmation,omitempty"`
	Account      int    `json:"account_id"`
	Action       string `json:"action"`
	Purpose      string `json:"purpose"`
	Day          string `json:"day"`
	Selection    string `json:"selection"`
	Grant        int    `json:"grant_revision"`
	Settings     int    `json:"settings_revision"`
	Revision     int    `json:"day_revision"`
}

type outdoorState struct {
	Purpose    string     `json:"purpose"`
	Area       string     `json:"area"`
	Settings   int        `json:"settings_revision"`
	Revision   int        `json:"day_revision"`
	Withdrawn  bool       `json:"withdrawn"`
	NoCoverage bool       `json:"no_coverage"`
	AreaCode   string     `json:"area_code"`
	Retired    bool       `json:"retired"`
	Attempted  *time.Time `json:"attempted_at"`
	Fetched    *time.Time `json:"fetched_at"`
	Summary    *summary   `json:"summary"`
}

func disconnectOutdoor(ctx context.Context, tx pgx.Tx, owner int, purpose string) error {
	_, err := tx.Exec(ctx, `UPDATE outdoor_settings SET area_id=NULL,revision=revision+1
 WHERE owner_id=$1 AND purpose=$2 AND area_id IS NOT NULL`, owner, purpose)
	return err
}

func outdoorStatus(ctx context.Context, q querier, owner int, purpose, day string) (outdoorState, error) {
	s := outdoorState{Purpose: purpose}
	err := q.QueryRow(ctx, `SELECT COALESCE(s.area_id,''),COALESCE(s.revision,0),COALESCE(d.revision,0),
 COALESCE(d.withdrawn,false),COALESCE(d.no_coverage,false),COALESCE(d.area_code,''),COALESCE(d.retired,false),
 d.attempted_at,d.fetched_at,d.payload
 FROM (SELECT $1::integer AS owner_id,$2::text AS purpose) k
 LEFT JOIN outdoor_settings s USING(owner_id,purpose)
 LEFT JOIN outdoor_days d ON d.owner_id=k.owner_id AND d.purpose=k.purpose AND d.local_day=$3`,
		owner, purpose, day).Scan(&s.Area, &s.Settings, &s.Revision, &s.Withdrawn, &s.NoCoverage, &s.AreaCode, &s.Retired,
		&s.Attempted, &s.Fetched, &s.Summary)
	return s, err
}

func (o Outdoors) apply(ctx context.Context, pool *pgxpool.Pool, r outdoorRequest, auto bool) error {
	// A client disconnect must not roll back the cooldown after a disclosure.
	dbctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	var failure error
	err := pgx.BeginFunc(dbctx, pool, func(tx pgx.Tx) error {
		// Protect deletion order without blocking unrelated journal actions
		// during provider I/O. Serialize only this owner's outdoor purpose.
		var id int
		if err := tx.QueryRow(dbctx, "SELECT id FROM users WHERE id=$1 FOR KEY SHARE", r.Account).Scan(&id); err != nil {
			return err
		}
		err := tx.QueryRow(dbctx, `SELECT owner_id FROM source_consents
 WHERE owner_id=$1 AND source='open_meteo' AND purpose=$2 FOR UPDATE NOWAIT`, r.Account, r.Purpose).Scan(&id)
		var busy *pgconn.PgError
		if errors.As(err, &busy) && busy.Code == "55P03" {
			return ErrConflict
		}
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrDenied
		}
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		s, err := outdoorStatus(dbctx, tx, r.Account, r.Purpose, r.Day)
		if err != nil {
			return err
		}
		if s.Settings != r.Settings {
			return ErrConflict
		}
		if r.Action == "stop" {
			return disconnectOutdoor(dbctx, tx, r.Account, r.Purpose)
		}
		if !auto && r.Action != "start" && s.Revision != r.Revision {
			return ErrConflict
		}
		if r.Action == "withdraw" {
			return withdrawOutdoor(dbctx, tx, r, s)
		}
		a, err := o.authorize(dbctx, tx, r, auto, s.Area)
		if err != nil {
			return err
		}
		if r.Action == "start" {
			return o.startDaily(dbctx, tx, r, a)
		}
		if r.Action == "confirm" {
			replacement, ok := o.verifyReplacement(r, s)
			if !ok {
				return ErrConflict
			}
			return saveOutdoor(dbctx, tx, r, replacement, a.id)
		}
		if auto && (s.Summary != nil || s.Withdrawn) {
			return nil
		}
		now := o.now()
		if !a.allowed(r.Day, now) {
			return errRequest
		}
		if _, _, ok := bounds(r.Day, a.zone); !ok {
			return errBoundary
		}
		if err := recordOutdoorAttempt(dbctx, tx, r, now); err != nil {
			return err
		}
		// Leave time to commit a failed attempt even after waiting for the grant lock.
		deadline, _ := dbctx.Deadline()
		if time.Until(deadline) < 2*time.Second {
			return context.DeadlineExceeded
		}
		requestCtx, stop := context.WithDeadline(ctx, deadline.Add(-time.Second))
		defer stop()
		result, err := o.fetch(requestCtx, a, r.Day, r.Purpose)
		if err != nil {
			failure = err
			return nil
		}
		if !result.hasValues() {
			_, err = tx.Exec(dbctx, `UPDATE outdoor_days SET no_coverage=true
 WHERE owner_id=$1 AND purpose=$2 AND local_day=$3`, r.Account, r.Purpose, r.Day)
			return err
		}
		if !auto && s.Summary != nil {
			if lost := missingMeasures(*s.Summary, result); len(lost) > 0 {
				failure = o.proposeReplacement(r, now, result, lost)
				return nil
			}
		}
		return saveOutdoor(dbctx, tx, r, result, a.id)
	})
	if err != nil {
		return err
	}
	return failure
}

func recordOutdoorAttempt(ctx context.Context, tx pgx.Tx, r outdoorRequest, now time.Time) error {
	tag, err := tx.Exec(ctx, `INSERT INTO outdoor_days(owner_id,purpose,local_day,attempted_at)
 VALUES($1,$2,$3,$4) ON CONFLICT(owner_id,purpose,local_day) DO UPDATE
 SET attempted_at=EXCLUDED.attempted_at,no_coverage=false
 WHERE outdoor_days.attempted_at <= EXCLUDED.attempted_at-interval '6 hours'`, r.Account, r.Purpose, r.Day, now)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return errCooldown
	}
	return nil
}

func withdrawOutdoor(ctx context.Context, tx pgx.Tx, r outdoorRequest, s outdoorState) error {
	if s.Summary == nil {
		return ErrConflict
	}
	_, err := tx.Exec(ctx, `UPDATE outdoor_days SET withdrawn=true,payload=NULL,fetched_at=NULL,revision=revision+1,
 area_code=NULL,retired=false,no_coverage=false
 WHERE owner_id=$1 AND purpose=$2 AND local_day=$3`, r.Account, r.Purpose, r.Day)
	if err != nil {
		return err
	}
	return disconnectOutdoor(ctx, tx, r.Account, r.Purpose)
}

func (o Outdoors) startDaily(ctx context.Context, tx pgx.Tx, r outdoorRequest, a *area) error {
	_, yesterday := a.dates(o.now())
	if _, _, ok := bounds(yesterday, a.zone); !ok {
		return errBoundary
	}
	_, err := tx.Exec(ctx, `INSERT INTO outdoor_settings(owner_id,purpose,area_id,revision) VALUES($1,$2,$3,1)
 ON CONFLICT(owner_id,purpose) DO UPDATE SET area_id=EXCLUDED.area_id,revision=outdoor_settings.revision+1`,
		r.Account, r.Purpose, a.id)
	return err
}

func (o Outdoors) authorize(ctx context.Context, tx pgx.Tx, r outdoorRequest, auto bool, current string) (*area, error) {
	if err := RequireConsent(ctx, tx, r.Account, "open_meteo", r.Purpose); err != nil {
		return nil, err
	}
	var revision int
	if err := tx.QueryRow(ctx, "SELECT revision FROM source_consents WHERE owner_id=$1 AND source='open_meteo' AND purpose=$2",
		r.Account, r.Purpose).Scan(&revision); err != nil {
		return nil, err
	}
	if !auto && revision != r.Grant {
		return nil, ErrConflict
	}
	for i := range o.areas {
		a := &o.areas[i]
		if a.token != r.Selection || (auto && a.id != current) {
			continue
		}
		var valid bool
		err := tx.QueryRow(ctx, "SELECT true FROM outdoor_catalog WHERE area_id=$1 AND signature=$2 FOR SHARE", a.id, a.signature).Scan(&valid)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrConflict
		}
		if err != nil {
			return nil, err
		}
		return a, nil
	}
	return nil, errRequest
}
