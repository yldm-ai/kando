package main

import (
	"time"

	"kando/apps/kando/analytics"
)

// funnelUI is what the analytics follow of the Kando account and Kando Plus between two looks: the sign-in last seen (cred), and one that landed at signedInAt whose account Kando Cloud has not named yet (landing); Settings › 会员 showing (page); the presses of 订阅 and 买断 seen (presses, of plusState); and the plans the account had at Kando Cloud's last answer (plans).
//
// The plans are kept in settings.json, so Plus paid for while Kando was closed still counts when it next starts, and Plus there all along is not counted at each start. They are the held account's: a sign-in or a sign-out forgets them.
type funnelUI struct {
	cred       *kandoCred
	landing    *kandoCred
	signedInAt time.Time
	page       bool
	presses    int
	plans      analytics.Plans
	// record, when set, gets each event a test wants to see, as a test binary sends none.
	record func(analytics.Event)
}

func newFunnelUI() funnelUI { return funnelUI{} }

// savedFunnel is the plans' part of settings.json.
type savedFunnel struct {
	AnalyticsPlans analytics.Plans `json:"analyticsPlans,omitempty"`
}

func (s *savedFunnel) clean() {
	if !s.AnalyticsPlans.Valid() {
		s.AnalyticsPlans = analytics.PlansUnknown
	}
}

// funnelHooks: account_signed_in, plus_page_viewed, plus_buy_clicked and plus_activated as the app's state changes (funnelFollow). The sign-in Kando starts with is no new one: kandoAccountHooks' restore, which runs before this one, has made it.
func (a *app) funnelHooks() areaHooks {
	return areaHooks{
		save:        func(saved *savedSettings) { saved.savedFunnel = savedFunnel{AnalyticsPlans: a.funnel.plans} },
		restore:     func(saved savedSettings) { a.funnel.plans, a.funnel.cred = saved.AnalyticsPlans, a.kando.cred },
		afterChange: a.funnelFollow,
	}
}

// funnelSend sends e (analyticsCapture, which sends nothing in offline mode or with the analytics off).
func (a *app) funnelSend(e analytics.Event) {
	if a.funnel.record != nil {
		a.funnel.record(e)
	}
	a.analyticsCapture(e.Name, e.Props)
}

// funnelFollow sends what changed since the last look. It changes nothing a binding reads.
func (a *app) funnelFollow() bool {
	f, p, k := &a.funnel, &a.plus, &a.kando
	plans := f.plans
	if k.cred != f.cred {
		f.cred, f.landing, plans = k.cred, k.cred, analytics.PlansUnknown
		f.signedInAt = p.now()
	}
	// The event waits for who the account is, which kandoSignedIn asks at once, as that says when it was made.
	if f.landing != nil && k.meFor == f.landing {
		f.landing = nil
		a.funnelSend(analytics.SignedIn(k.created, f.signedInAt))
	}
	if p.shown != f.page {
		f.page = p.shown
		if f.page {
			a.funnelSend(analytics.Event{Name: "plus_page_viewed"})
		}
	}
	if p.presses != f.presses {
		f.presses = p.presses
		a.funnelSend(analytics.Event{Name: "plus_buy_clicked", Props: map[string]any{"plan": p.pressed}})
	}
	if a.plusFresh() {
		now := analytics.PlansOf(p.plus.MonthlyActive, p.plus.Lifetime)
		for _, e := range analytics.PlansEvents(plans, now) {
			a.funnelSend(e)
		}
		plans = now
	}
	if plans != f.plans {
		f.plans = plans
		_ = a.saveSettingsChanged()
	}
	return false
}
