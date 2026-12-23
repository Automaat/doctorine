package journal

import (
	"context"
	"errors"
	"net/http"
	"reflect"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Automaat/doctorine/backend-go/internal/auth"
	"github.com/Automaat/doctorine/backend-go/internal/httputil"
)

// Pressure is one complete monitor observation. Units are part of the wire keys.
type Pressure struct {
	MonitorID  string   `json:"monitor_id"`
	ReadingID  string   `json:"reading_id"`
	Revision   int32    `json:"revision"`
	Withdrawn  bool     `json:"withdrawn,omitempty"`
	ObservedAt string   `json:"observed_at,omitempty"`
	Systolic   *float64 `json:"systolic_mmhg,omitempty"`
	Diastolic  *float64 `json:"diastolic_mmhg,omitempty"`
	Pulse      *float64 `json:"pulse_bpm,omitempty"`
}

var readingID = regexp.MustCompile("^[0-9a-f]{64}$")

// Valid applies the same bounds to local conversion and device uploads.
func (p Pressure) Valid() bool {
	if !eventID.MatchString(p.MonitorID) || !readingID.MatchString(p.ReadingID) || p.Revision < 1 {
		return false
	}
	if p.Withdrawn {
		return p.ObservedAt == "" && p.Systolic == nil && p.Diastolic == nil && p.Pulse == nil
	}
	t, ok := instant(p.ObservedAt, "")
	valid := func(v *float64) bool { return v != nil && *v > 0 && *v < 1000 }
	return ok && t.UTC().Year() >= 1 && t.UTC().Year() <= 9999 &&
		valid(p.Systolic) && valid(p.Diastolic) && (p.Pulse == nil || valid(p.Pulse))
}

// The owner lock serializes corrections with consent changes and whole-batch retries.
func appendPressure(ctx context.Context, tx pgx.Tx, owner, device int, p Pressure) error {
	var latest Pressure
	var writer int
	var ownerEdit bool
	err := tx.QueryRow(ctx, `SELECT payload,sync_client_id,owner_edit FROM sync_pressures
 WHERE owner_id=$1 AND monitor_id=$2::text::uuid AND reading_id=$3 ORDER BY revision DESC LIMIT 1`,
		owner, p.MonitorID, p.ReadingID).Scan(&latest, &writer, &ownerEdit)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	byOwner := device == 0
	if latest.Revision > 0 {
		if !canRevise(device, writer, ownerEdit, p.Revision, latest.Revision) {
			return ErrConflict
		}
		device = writer
	} else if byOwner || p.Withdrawn {
		return ErrConflict
	}
	if reflect.DeepEqual(p, latest) {
		return nil
	}
	if p.Revision != latest.Revision+1 || latest.Withdrawn {
		return ErrConflict
	}
	var day *string
	if !p.Withdrawn {
		at, _ := instant(p.ObservedAt, "")
		day = new(at.Format(time.DateOnly))
	}
	_, err = tx.Exec(ctx, `INSERT INTO sync_pressures
 (owner_id,monitor_id,reading_id,revision,local_day,payload,sync_client_id,owner_edit)
 VALUES($1,$2::text::uuid,$3,$4,$5::text::date,$6,$7,$8)`,
		owner, p.MonitorID, p.ReadingID, p.Revision, day, p, device, byOwner)
	return err
}

func (h handler) correctPressure(w http.ResponseWriter, r *http.Request) {
	var req struct {
		AccountID int      `json:"account_id"`
		Pressure  Pressure `json:"pressure"`
	}
	ctx := r.Context()
	owner := auth.OwnerID(ctx)
	if !decodeUpload(w, r, 8192, &req) || req.AccountID != owner || !req.Pressure.Valid() {
		httputil.WriteDetailError(w, http.StatusBadRequest, "Invalid correction")
		return
	}
	err := pgx.BeginFunc(ctx, h.pool, func(tx pgx.Tx) error {
		if err := lockOwner(ctx, tx, owner); err != nil {
			return err
		}
		if !req.Pressure.Withdrawn {
			if err := RequireConsent(ctx, tx, owner, "device", "pressure"); err != nil {
				return err
			}
		}
		return appendPressure(ctx, tx, owner, 0, req.Pressure)
	})
	respond(w, req.Pressure, err)
}
