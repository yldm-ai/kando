package analytics

import "time"

// Plans is which plans of Kando Plus an account has, as settings.json keeps it between two answers of Kando Cloud: PlansNone, or the plans. "" is not known, as before the first answer for an account.
type Plans string

// The values of Plans.
const (
	PlansUnknown  Plans = ""
	PlansNone     Plans = "none"
	PlansMonthly  Plans = "monthly"
	PlansLifetime Plans = "lifetime"
	PlansBoth     Plans = "monthly+lifetime"
)

// PlansOf is the Plans of an account with the monthly plan, or lifetime, or both.
func PlansOf(monthly, lifetime bool) Plans {
	switch {
	case monthly && lifetime:
		return PlansBoth
	case monthly:
		return PlansMonthly
	case lifetime:
		return PlansLifetime
	}
	return PlansNone
}

// Valid reports whether p is one of the values of Plans, so that settings.json can hold nothing else there.
func (p Plans) Valid() bool {
	switch p {
	case PlansUnknown, PlansNone, PlansMonthly, PlansLifetime, PlansBoth:
		return true
	}
	return false
}

func (p Plans) monthly() bool  { return p == PlansMonthly || p == PlansBoth }
func (p Plans) lifetime() bool { return p == PlansLifetime || p == PlansBoth }

// PlansEvents are the events an account's plans going from was to now says happened: plus_activated for each plan it did not have and has now. Plans not known before say nothing, as the account may have had them all along: a sign-in to an account that already has Kando Plus activates nothing.
func PlansEvents(was, now Plans) []Event {
	if was == PlansUnknown || now == PlansUnknown {
		return nil
	}
	var out []Event
	if now.monthly() && !was.monthly() {
		out = append(out, Event{Name: "plus_activated", Props: map[string]any{"plan": "monthly"}})
	}
	if now.lifetime() && !was.lifetime() {
		out = append(out, Event{Name: "plus_activated", Props: map[string]any{"plan": "lifetime"}})
	}
	return out
}

// newAccountFor is how old an account may be when a sign-in lands for that sign-in to be the one that made it: the sign-in page stays open for 10 minutes, and the computer's clock may be a little off.
const newAccountFor = 15 * time.Minute

// SignedIn is the event of a sign-in to the Kando account that landed at now: account_signed_in, with new_account saying whether the sign-in made the account, left out when created, when the account was made, is zero, as it is not known.
func SignedIn(created, now time.Time) Event {
	e := Event{Name: "account_signed_in", Props: map[string]any{}}
	if !created.IsZero() {
		e.Props["new_account"] = now.Sub(created).Abs() < newAccountFor
	}
	return e
}
