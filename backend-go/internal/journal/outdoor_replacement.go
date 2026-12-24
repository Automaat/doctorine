package journal

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type replacementOfferError struct {
	Lost  []string `json:"lost"`
	Token string   `json:"token"`
}

func (*replacementOfferError) Error() string { return "outdoor replacement needs confirmation" }

func missingMeasures(saved, candidate summary) []string {
	available := map[string]bool{}
	for _, r := range candidate.Readings {
		if r.Value != nil {
			available[r.Name] = true
		}
	}
	var lost []string
	for _, r := range saved.Readings {
		if r.Value != nil && !available[r.Name] {
			lost = append(lost, r.Name)
		}
	}
	return lost
}

// Keep the proposed summary only in the initiating page. The signed request binds
// it to the grant, area selection, settings, saved revision and actual fetch attempt.
type outdoorProposal struct {
	Request outdoorRequest `json:"request"`
	Attempt int64          `json:"attempt"`
	Summary summary        `json:"summary"`
}

func (o Outdoors) signature(payload []byte) []byte {
	mac := hmac.New(sha256.New, []byte(o.confirmationKey))
	mac.Write(payload)
	return mac.Sum(nil)
}

func (o Outdoors) proposeReplacement(r outdoorRequest, now time.Time, result summary, lost []string) error {
	payload, err := json.Marshal(outdoorProposal{r, now.UnixMicro(), result})
	if err != nil {
		return err
	}
	encode := base64.RawURLEncoding.EncodeToString
	return &replacementOfferError{lost, encode(payload) + "." + encode(o.signature(payload))}
}

func (o Outdoors) verifyReplacement(r outdoorRequest, s outdoorState) (summary, bool) {
	body, tag, ok := strings.Cut(r.Confirmation, ".")
	if !ok || o.confirmationKey == "" || s.Attempted == nil || s.Summary == nil || s.Withdrawn {
		return summary{}, false
	}
	raw, err := base64.RawURLEncoding.DecodeString(body)
	if err != nil {
		return summary{}, false
	}
	sig, err := base64.RawURLEncoding.DecodeString(tag)
	if err != nil || !hmac.Equal(sig, o.signature(raw)) {
		return summary{}, false
	}
	var p outdoorProposal
	r.Action, r.Confirmation = "refresh", ""
	if json.Unmarshal(raw, &p) != nil || p.Request != r || p.Attempt != s.Attempted.UnixMicro() || !o.now().Before(s.Attempted.Add(15*time.Minute)) {
		return summary{}, false
	}
	return p.Summary, true
}

func saveOutdoor(ctx context.Context, tx pgx.Tx, r outdoorRequest, result summary, areaID string) error {
	_, err := tx.Exec(ctx, `UPDATE outdoor_days SET payload=$4,fetched_at=attempted_at,revision=revision+1,withdrawn=false,
 area_code=$5,retired=false,no_coverage=false
 WHERE owner_id=$1 AND purpose=$2 AND local_day=$3`, r.Account, r.Purpose, r.Day, result, areaID)
	return err
}
