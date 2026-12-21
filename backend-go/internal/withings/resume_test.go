package withings

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Automaat/doctorine/backend-go/internal/measurements"
)

func TestReplayPreservesOriginalTimezone(t *testing.T) {
	var calls atomic.Int32
	h, owner, _ := setup(t, func(w http.ResponseWriter, r *http.Request) {
		if r.FormValue("action") == "requesttoken" {
			fmt.Fprint(w, tokenResponse)
			return
		}
		group := strings.NewReplacer("1704067205", "1704067300", "1234", "1171").Replace(validGroup)
		switch calls.Add(1) {
		case 1:
			fmt.Fprint(w, strings.Replace(pageOne, validGroup, group, 1))
		case 2:
			fmt.Fprint(w, strings.NewReplacer("Europe/Warsaw", "America/New_York", validGroup, group).Replace(pageTwo))
		default:
			second := strings.NewReplacer("5586822735", "7002", "1704067300", "1704067301").Replace(group)
			fmt.Fprint(w, strings.NewReplacer("Europe/Warsaw", "America/New_York", validGroup, group+","+second).Replace(pageTwo))
		}
	})
	ctx := t.Context()
	connect(t, h, owner)
	for range 2 {
		if err := h.sync(ctx, owner); err != nil {
			t.Fatal(err)
		}
	}
	day := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	history, err := measurements.NewStore(h.Pool).Pressure(ctx, owner, day.AddDate(0, 0, -1), day)
	if err != nil || len(history.Readings) != 2 {
		t.Fatalf("replayed reading blocked new group: %v", err)
	}
	for _, r := range history.Readings {
		if r.Systolic != 117.1 || (r.GroupID == "5586822735" && r.Timezone != "Europe/Warsaw") || (r.GroupID == "7002" && r.Timezone != "America/New_York") {
			t.Fatalf("unexpected reading %+v", r)
		}
	}
}

func TestLongHistoryResumes(t *testing.T) {
	var calls atomic.Int32
	h, owner, _ := setup(t, func(w http.ResponseWriter, r *http.Request) {
		if r.FormValue("action") == "requesttoken" {
			fmt.Fprint(w, tokenResponse)
			return
		}
		page := int(calls.Add(1))
		offset := ""
		if page > 1 {
			offset = strconv.Itoa(page - 1)
		}
		if r.FormValue("offset") != offset || r.FormValue("lastupdate") != "0" {
			t.Errorf("wrong resume at page %d", page)
		}
		more := 1
		if page == 150 {
			more = 0
		}
		g := strings.Replace(validGroup, "5586822735", strconv.Itoa(page), 1)
		fmt.Fprintf(w, `{"status":0,"body":{"timezone":"UTC","updatetime":%d,"more":%d,"offset":%d,"measuregrps":[%s]}}`, 1704067300+page, more, page, g)
	})
	connect(t, h, owner)
	ctx := t.Context()
	for i, want := range []int{100, 150} {
		if err := h.sync(ctx, owner); err != nil {
			t.Fatal(err)
		}
		s, err := h.status(ctx, owner)
		if err != nil || s.More != (i == 0) || (i == 0 && s.LastUpdate != 0) || (i == 1 && s.LastUpdate != 1704067301) {
			t.Fatalf("cursor %+v %v", s, err)
		}
		day := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
		history, err := measurements.NewStore(h.Pool).Pressure(ctx, owner, day, day)
		if err != nil || len(history.Readings) != want {
			t.Fatalf("expected %d readings, got %d: %v", want, len(history.Readings), err)
		}
	}
}

func TestSaveOffsetBeforeDeadline(t *testing.T) {
	cfg := config(t, func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, pageOne) })
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	b, err := cfg.fetch(ctx, "fake", cursor{})
	if err != nil || b.offset != 42 || b.updated != 1704067300 {
		t.Fatal("lost progress near deadline", err)
	}
}
