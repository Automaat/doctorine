package journal

import (
	"errors"
	"slices"
	"testing"
	"time"
)

func TestOutdoorConfirmationBoundToAttempt(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 123456700, time.UTC)
	o := Outdoors{confirmationKey: "synthetic", Clock: func() time.Time { return now }}
	saved := summary{Readings: []reading{{Name: "pm2_5", Samples: 24, Value: new(0.)}, {Name: "pm10", Samples: 2, Value: new(1.)}}}
	next := summary{Readings: []reading{{Name: "pm2_5", Samples: 1, Value: new(2.)}, {Name: "pm10", Samples: 0}}}
	lost := missingMeasures(saved, next)
	if !slices.Equal(lost, []string{"pm10"}) {
		t.Fatal(lost)
	}
	r := outdoorRequest{Account: 1, Action: "refresh", Selection: "first", Day: "2025-12-31", Purpose: "air", Grant: 1, Settings: 1, Revision: 3}
	attempted := now.Truncate(time.Microsecond)
	s := outdoorState{Attempted: &attempted, Summary: &saved}
	var offer *replacementOfferError
	if !errors.As(o.proposeReplacement(r, now, next, lost), &offer) {
		t.Fatal("missing offer")
	}
	r.Action, r.Confirmation = "confirm", offer.Token
	if proposed, ok := o.verifyReplacement(r, s); !ok || len(proposed.Readings) != 2 || proposed.Readings[0].Samples != 1 {
		t.Fatal("expected proposed readings")
	}
	for _, edit := range []func(*outdoorRequest){
		func(x *outdoorRequest) { x.Account++ }, func(x *outdoorRequest) { x.Grant++ }, func(x *outdoorRequest) { x.Settings++ },
		func(x *outdoorRequest) { x.Revision++ }, func(x *outdoorRequest) { x.Day = "2025-12-30" }, func(x *outdoorRequest) { x.Selection = "other" },
		func(x *outdoorRequest) { x.Confirmation = "invalid" }, func(x *outdoorRequest) { x.Purpose = "weather" },
	} {
		changed := r
		edit(&changed)
		if _, ok := o.verifyReplacement(changed, s); ok {
			t.Fatal("accepted changed request")
		}
	}
	attempted = attempted.Add(time.Second)
	if _, ok := o.verifyReplacement(r, s); ok {
		t.Fatal("accepted a superseded attempt")
	}
	attempted = attempted.Add(-time.Second)
	now = now.Add(15 * time.Minute)
	if _, ok := o.verifyReplacement(r, s); ok {
		t.Fatal("accepted expired confirmation")
	}
}
