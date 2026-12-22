package main

import (
	"fmt"
	"slices"
	"testing"

	"kando/apps/kando/analytics"
	"kando/apps/kando/kandocloud"
	"kando/apps/kando/kandocloud/kandocloudtest"
	"kando/apps/kando/settings"

	"github.com/nsgo-dev/nsgo/core"
)

// funnelRecord has a record its account and Plus events, and gives a function that takes those since the last call, each as its name and its plan or new_account.
func funnelRecord(t *testing.T, a *app) func() []string {
	t.Helper()
	var got []string
	a.funnel.record = func(e analytics.Event) {
		s := e.Name
		for k, v := range e.Props {
			if k != "plan" && k != "new_account" {
				t.Errorf("%s has the property %s", e.Name, k)
			}
			s += fmt.Sprintf(" %v", v)
		}
		got = append(got, s)
	}
	return func() []string {
		out := got
		got = nil
		return out
	}
}

func wantEvents(t *testing.T, step string, got []string, want ...string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Fatalf("%s: events %q, want %q", step, got, want)
	}
}

// Buying Kando Plus in Kando: the page, the press, the checkout and the plan each make one event, a press whose checkout failed makes no plus_checkout_started, and answers that change nothing make none.
func TestAnalyticsPlusFunnel(t *testing.T) {
	a, tt, updates, f, clock := plusApp(t)
	events := funnelRecord(t, a)
	f.SetPlus(plusAnswerBoth)
	kandoTestSignIn(a, f)
	a.funnel.cred = a.kando.cred // the sign-in Kando started with
	tt = settingsOpenAt(a, tt, settings.SectionPlus)
	plusSettle(t, a, updates)
	plusInKando(tt)
	refresh(tt, a)
	wantEvents(t, "the page", events(), "plus_page_viewed")
	if a.funnel.plans != analytics.PlansNone {
		t.Fatalf("plans %q", a.funnel.plans)
	}

	bought := func() {
		t.Helper()
		waitUntil(t, tt, a, updates, func() bool { return a.plus.buying == "" && !a.plus.checking })
	}
	f.Fail("/v1/billing/checkout", 500)
	tt.Press("id:settings-plus-lifetime")
	refresh(tt, a)
	bought()
	wantEvents(t, "a checkout that failed", events(), "plus_buy_clicked lifetime")
	f.Fail("/v1/billing/checkout", 0)
	tt.Press("id:settings-plus-lifetime")
	refresh(tt, a)
	bought()
	wantEvents(t, "the checkout", events(), "plus_buy_clicked lifetime", "plus_checkout_started lifetime")

	// Paid: the checkout comes back to the account site, and the next ask finds the plan.
	tt.Navigate("id:settings-plus-checkout-page", core.WebNavigation{URL: a.kando.cfg.AccountSite() + "return/?order=1"})
	refresh(tt, a)
	f.SetPlus(plusAnswerLifetime)
	*clock = clock.Add(plusPollEvery)
	a.plusPoll()
	plusSettle(t, a, updates)
	refresh(tt, a)
	wantEvents(t, "paid", events(), "plus_activated lifetime")
	a.plusCheck()
	plusSettle(t, a, updates)
	refresh(tt, a)
	wantEvents(t, "the same answer", events())
	if saved := a.settingsFile(); saved.AnalyticsPlans != analytics.PlansLifetime {
		t.Fatalf("settings.json keeps %q", saved.AnalyticsPlans)
	}
}

// Without a web view the press opens the account site in the browser: it counts as a press, and no checkout started in Kando.
func TestAnalyticsPlusInTheBrowser(t *testing.T) {
	a, tt, updates, f, _ := plusApp(t)
	events := funnelRecord(t, a)
	f.SetPlus(plusAnswerOffer)
	kandoTestSignIn(a, f)
	a.funnel.cred = a.kando.cred
	tt = settingsOpenAt(a, tt, settings.SectionPlus)
	plusSettle(t, a, updates)
	refresh(tt, a)
	tt.Press("id:settings-plus-subscribe")
	refresh(tt, a)
	wantEvents(t, "订阅", events(), "plus_page_viewed", "plus_buy_clicked "+kandocloud.PlanMonthly)
}

// Kando Plus already there is not activated at each start, nor by signing in to its account; paid for while Kando was closed, it is.
func TestAnalyticsPlusActivatedOnce(t *testing.T) {
	for _, c := range []struct {
		name  string
		saved analytics.Plans
		want  []string
	}{
		{"known", analytics.PlansMonthly, nil},
		{"first start with the analytics", analytics.PlansUnknown, nil},
		{"paid while closed", analytics.PlansNone, []string{"plus_activated monthly"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			a, tt, _, f, _ := plusApp(t)
			events := funnelRecord(t, a)
			cred := kandoTestSignIn(a, f)
			a.funnel.cred, a.funnel.plans = cred, c.saved
			plusTestKnown(a, kandocloud.Plus{Active: true, MonthlyActive: true})
			refresh(tt, a)
			refresh(tt, a)
			wantEvents(t, c.name, events(), c.want...)
			if a.funnel.plans != analytics.PlansMonthly {
				t.Fatalf("plans %q", a.funnel.plans)
			}
		})
	}
}

// Signing in makes one account_signed_in, once Kando Cloud said when the account was made; signing out makes none and forgets the plans.
func TestAnalyticsAccountSignedIn(t *testing.T) {
	browseTo(t)
	a, tt, updates, f, _ := plusApp(t)
	events := funnelRecord(t, a)
	f.SetPlus(plusAnswerActive)
	page := settingsOpenAt(a, tt, settings.SectionPlus)
	wantEvents(t, "the page", events(), "plus_page_viewed")
	page.Press("id:settings-plus-signin")
	waitUntil(t, tt, a, updates, func() bool { return a.kando.name == kandocloudtest.Account.Name && a.plusFresh() })
	wantEvents(t, "signed in", events(), "account_signed_in false")
	if a.funnel.plans != analytics.PlansMonthly {
		t.Fatalf("plans %q", a.funnel.plans)
	}
	page.Press("id:settings-plus-signout")
	refresh(tt, a)
	wantEvents(t, "signed out", events())
	if a.funnel.plans != analytics.PlansUnknown {
		t.Fatalf("signed out, plans %q", a.funnel.plans)
	}
}

func TestSavedFunnelClean(t *testing.T) {
	s := savedFunnel{AnalyticsPlans: "mika@example.com"}
	s.clean()
	if s.AnalyticsPlans != analytics.PlansUnknown {
		t.Fatalf("kept %q", s.AnalyticsPlans)
	}
}
