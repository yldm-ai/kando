package analytics

import (
	"slices"
	"testing"
	"time"
)

func TestPlansEvents(t *testing.T) {
	for _, c := range []struct {
		was, now Plans
		want     []string
	}{
		{PlansUnknown, PlansMonthly, nil},
		{PlansUnknown, PlansNone, nil},
		{PlansNone, PlansNone, nil},
		{PlansNone, PlansMonthly, []string{"monthly"}},
		{PlansNone, PlansLifetime, []string{"lifetime"}},
		{PlansNone, PlansBoth, []string{"monthly", "lifetime"}},
		{PlansMonthly, PlansBoth, []string{"lifetime"}},
		{PlansLifetime, PlansBoth, []string{"monthly"}},
		{PlansMonthly, PlansMonthly, nil},
		{PlansBoth, PlansLifetime, nil},
		{PlansMonthly, PlansNone, nil},
	} {
		var got []string
		for _, e := range PlansEvents(c.was, c.now) {
			if e.Name != "plus_activated" || len(e.Props) != 1 {
				t.Errorf("%q to %q: %+v", c.was, c.now, e)
			}
			got = append(got, e.Props["plan"].(string))
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%q to %q: activated %q, want %q", c.was, c.now, got, c.want)
		}
	}
}

func TestPlansOf(t *testing.T) {
	for _, monthly := range []bool{false, true} {
		for _, lifetime := range []bool{false, true} {
			p := PlansOf(monthly, lifetime)
			if !p.Valid() || p == PlansUnknown || p.monthly() != monthly || p.lifetime() != lifetime {
				t.Errorf("PlansOf(%v, %v) = %q", monthly, lifetime, p)
			}
		}
	}
	if Plans("mika@example.com").Valid() {
		t.Error("anything is valid")
	}
}

func TestSignedIn(t *testing.T) {
	now := time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		created time.Time
		want    any
	}{
		{now.Add(-time.Minute), true},
		{now.Add(time.Minute), true},
		{now.Add(-24 * time.Hour), false},
		{time.Time{}, nil},
	} {
		e := SignedIn(c.created, now)
		if e.Name != "account_signed_in" || e.Props["new_account"] != c.want {
			t.Errorf("made at %v: %+v, want new_account %v", c.created, e, c.want)
		}
	}
}
