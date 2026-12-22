package main

import (
	"context"
	"errors"
	"log"
	"time"

	"kando/apps/kando/kandocloud"
)

// Kando Plus as the app knows it, shared by everything that follows it: the hosted relay of 手机同步 (state_phonesync_relay_host.go), the card of a job whose AI allowance is spent (everyapiPlanRemedy), and Settings › 会员 (state_plus_page.go). Kando Cloud is the only record of it: the app keeps the last answer of GET /v1/me/plus for the Kando account in memory, to show and to enable what needs Plus, never on disk, and Kando Cloud enforces everything itself. Offline mode asks nothing.
//
// It asks with the Kando account Kando holds (state_kandoaccount.go): once the account is held, as read from the secure store or signed in, and again each time it changes (plusFollow), and as Settings › 会员 or the 手机同步 page with the relay on opens (plusCheck). An answer counts only while that account is still the one held (plusState.with), so signing out leaves Plus unknown at once, without asking.

// plusCheckFor bounds one ask of Kando Plus.
const plusCheckFor = 30 * time.Second

// plusBackoff is how long the app asks nothing more after Kando Cloud answered that it asked too often (kandocloud.ErrRateLimited).
const plusBackoff = time.Minute

// plusState is Kando Plus as Kando Cloud last said.
type plusState struct {
	// plus is the last answer, known once one came, for the account with. err is why the last ask failed, nil when it did not; a failure that is not about the account keeps the last answer, stale, which plusUsable does not count.
	plus  kandocloud.Plus
	known bool
	err   error
	with  *kandoCred
	// checking is an ask under way, asking with its account, again another asked for meanwhile, which runs once it lands, as the account may have changed since. checkedAt is when the last one landed; gen counts them, so an area that follows each answer (phoneHostFollow) sees a new one. followed is the account plusFollow last saw, so it asks once for each.
	checking  bool
	asking    *kandoCred
	again     bool
	checkedAt time.Time
	gen       int
	followed  *kandoCred
	// retryAt is when the app may ask again after Kando Cloud answered 429.
	retryAt time.Time
	now     func() time.Time
	// answeredAt is when the last answer that did not fail landed, which the 会员 page shows once a later ask failed.
	answeredAt time.Time
	// shown is Settings › 会员 showing at the last afterChange, so it asks as the page opens. awaitUntil is how long, after 订阅, 付款 or 管理 sent the user to the account site, the page asks again every plusPollEvery while it shows, in case the site's way back (kando://plus) does not reach Kando; awaitFrom is when those asks began, awaitMark the answer shown then, which they stop once it changes, and pollStop stops the next of them.
	shown      bool
	awaitFrom  time.Time
	awaitUntil time.Time
	awaitMark  plusMark
	pollStop   func() bool
	// buying is the plan whose checkout Kando Cloud is being asked for (plusBuy), "" while none is; buyErr why the last ask failed, nil once one worked or the page closed. checkout is the address the checkout sheet shows, "" while it is closed; checkoutFailed its page not loading; checkoutRelease gives back the modal flag the sheet holds (holdModal), nil while it is closed. See state_plus_checkout.go.
	// presses counts the times 订阅 or 买断 went ahead, in the sheet or in the browser, and pressed is the plan of the last, so an area that follows them (funnelFollow) sees each.
	buying          string
	buyErr          error
	checkout        string
	checkoutFailed  bool
	checkoutRelease func()
	pressed         string
	presses         int
}

func newPlusState() plusState { return plusState{now: time.Now} }

// plusHooks: Kando Plus follows the Kando account (plusFollow) and Settings › 会员 (plusFollowPage), which asks as it opens, and so does the link the account site comes back to Kando with once Kando Plus was subscribed to or managed (plusOpenLinks).
func (a *app) plusHooks() areaHooks {
	return areaHooks{
		afterChange: func() bool {
			followed := a.plusFollow()
			return a.plusFollowPage() || followed
		},
		openLinks: a.plusOpenLinks,
	}
}

// plusFollow asks for Kando Plus once the Kando account held changed, as signing in, or the sign-in being read from the secure store at startup; signing out changes nothing to ask, as plusFresh drops the answer at once. It reports whether that started an ask.
func (a *app) plusFollow() bool {
	p, cred := &a.plus, a.kando.cred
	if cred == p.followed {
		return false
	}
	p.followed = cred
	if cred == nil {
		return false
	}
	checking := p.checking
	a.plusCheck()
	return p.checking != checking
}

// plusUsable reports whether the last answer, for the account held now and not stale, is that it has Kando Plus. Whatever Plus enables follows it, so an ask that failed, or none yet, leaves it disabled.
func (a *app) plusUsable() bool { return a.plusFresh() && a.plus.plus.Active }

// plusFresh reports whether the last answer is for the account held now and the last ask did not fail. UI thread only.
func (a *app) plusFresh() bool {
	p := &a.plus
	return p.known && p.err == nil && p.with != nil && p.with == a.kando.cred
}

// plusCheck asks Kando Cloud for the account's Kando Plus off the engine's goroutine; the answer lands through update (plusLanded). Offline mode sends nothing, nor does Kando without an account; an ask under way has this one run once it lands, and none is sent until plusBackoff passed after a 429.
func (a *app) plusCheck() {
	p, cred := &a.plus, a.kando.cred
	if a.privacy.offline || cred == nil || a.kando.missing {
		return
	}
	if p.checking {
		p.again = true
		return
	}
	if p.now().Before(p.retryAt) {
		return
	}
	p.checking, p.asking = true, cred
	update, net := a.update, a.privacyContext()
	go func() {
		ctx, cancel := context.WithTimeout(net, plusCheckFor)
		defer cancel()
		session, err := cred.wait(ctx)
		var plus kandocloud.Plus
		if err == nil {
			plus, err = kandocloud.FetchPlus(ctx, session)
		}
		update(func() { a.plusLanded(plus, err) })
	}()
}

// plusLanded keeps what an ask found, unless another was asked for meanwhile, which may hold another account: that one runs now and its answer is kept instead. A sign-in Kando Cloud no longer takes, or one not found, is no account to speak of: the last answer goes. Any other failure keeps it, stale. A 429 holds the next ask back for plusBackoff, the one asked for meanwhile too, which then waits for the next occasion to ask; this one's answer is kept, failed, until then.
func (a *app) plusLanded(plus kandocloud.Plus, err error) {
	p := &a.plus
	p.checking = false
	if errors.Is(err, kandocloud.ErrRateLimited) {
		p.retryAt = p.now().Add(plusBackoff)
	}
	if p.again {
		p.again = false
		a.plusCheck()
		if p.checking {
			return
		}
	}
	p.checkedAt = p.now()
	p.gen++
	switch {
	case err == nil:
		p.plus, p.known, p.err, p.with = plus, true, nil, p.asking
		p.answeredAt = p.checkedAt
	case errors.Is(err, kandocloud.ErrSignedOut), errors.Is(err, errKandoMissing):
		p.plus, p.known, p.err, p.with = kandocloud.Plus{}, false, err, p.asking
	default:
		if !errors.Is(err, context.Canceled) {
			log.Printf("kandocloud: asking for Kando Plus failed: %v", err)
		}
		p.err = err
	}
}
