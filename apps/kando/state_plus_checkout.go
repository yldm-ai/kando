package main

import (
	"context"
	"errors"
	"log"

	"kando/apps/kando/desktop"
	"kando/apps/kando/kandocloud"
	"kando/apps/kando/live"
	"kando/apps/kando/settings"

	"github.com/nsgo-dev/nsgo/core"
)

// Paying for Kando Plus inside Kando (Settings › 会员): 订阅 and 买断 ask Kando Cloud for the account's checkout with the sign-in Kando already holds (kandocloud.Checkout), and 付款 takes the payment page Kando Cloud named; the page shows in a sheet over the settings, in a web view, so the user neither leaves Kando nor signs in a second time on the account site. The checkout comes back to the account site once it is paid or abandoned: the sheet closes as its web view goes there, or as the user closes it, and the page then asks again while it shows (plusAwait). Where the platform has no web view, 订阅 and 买断 open the account site in the browser as before (plusOpen).

// plusInApp reports whether the checkout shows inside Kando: the platform has a web view.
func (a *app) plusInApp() bool { return a.cx != nil && a.cx.Env().HasWebView() }

// plusBuy buys plan, kandocloud.PlanMonthly or PlanLifetime: it asks Kando Cloud for the checkout off the engine's goroutine and shows it in the sheet once it lands (plusBought), or, without a web view, opens the account site with plan chosen. One ask at a time, and none while the sheet is open.
func (a *app) plusBuy(plan string) {
	p, cred := &a.plus, a.kando.cred
	if !a.plusInApp() {
		p.pressed, p.presses = plan, p.presses+1
		a.plusOpen(a.kando.cfg.PlanSite(plan))
		return
	}
	if p.buying != "" || p.checkout != "" || cred == nil || a.privacy.offline {
		return
	}
	p.buying, p.buyErr = plan, nil
	p.pressed, p.presses = plan, p.presses+1
	update, net := a.update, a.privacyContext()
	go func() {
		ctx, cancel := context.WithTimeout(net, plusCheckFor)
		defer cancel()
		session, err := cred.wait(ctx)
		var link string
		if err == nil {
			link, err = kandocloud.Checkout(ctx, session, plan)
		}
		update(func() { a.plusBought(cred, link, err) })
	}()
}

// errPlusCheckoutLink is a checkout address the sheet does not open: neither https nor http on this computer.
var errPlusCheckoutLink = errors.New("kando plus: the checkout's address is not https")

// plusBought shows the checkout at link, unless the page closed or the account changed while it was asked for. A failure stays for the page to say (plusBuyProblem); one saying that the account already has the plan asks for Kando Plus again, so the page shows it.
func (a *app) plusBought(cred *kandoCred, link string, err error) {
	p := &a.plus
	p.buying = ""
	if cred != a.kando.cred || !p.shown {
		return
	}
	if err == nil && !plusLinkOK(link) {
		err = errPlusCheckoutLink
	}
	if err != nil {
		if !errors.Is(err, context.Canceled) {
			log.Printf("kandocloud: asking for the checkout of Kando Plus failed: %v", err)
		}
		p.buyErr = err
		if kandocloud.Owned(err) {
			a.plusCheck()
		}
		return
	}
	a.plusCheckoutOpen(link)
}

// plusBuyProblem is why the last ask for a checkout failed, as the page words it.
func (a *app) plusBuyProblem() settings.PlusBuyProblem {
	err := a.plus.buyErr
	switch {
	case err == nil:
		return settings.PlusBuyNoProblem
	case kandocloud.Owned(err):
		return settings.PlusBuyOwned
	case errors.Is(err, kandocloud.ErrRateLimited):
		return settings.PlusBuyRateLimited
	}
	return settings.PlusBuyFailed
}

// plusCheckoutOpen shows link in the sheet, holding the window's modal flag until it closes.
func (a *app) plusCheckoutOpen(link string) {
	p := &a.plus
	p.checkout, p.checkoutFailed = link, false
	if p.checkoutRelease == nil {
		p.checkoutRelease = a.holdModal()
	}
}

// plusCheckoutDrop closes the sheet without asking again, as the page closing does (plusFollowPage), and forgets a failed ask.
func (a *app) plusCheckoutDrop() {
	p := &a.plus
	p.checkout, p.checkoutFailed, p.buyErr = "", false, nil
	if p.checkoutRelease != nil {
		p.checkoutRelease()
		p.checkoutRelease = nil
	}
}

// plusCheckoutClose closes the sheet, as its close button, Escape or the checkout coming back to the account site do, and has the page ask again while it shows, as the payment may have gone through (plusAwait).
func (a *app) plusCheckoutClose() {
	if a.plus.checkout == "" {
		return
	}
	a.plusCheckoutDrop()
	if a.cx != nil {
		a.plusAwait()
	}
}

// plusCheckoutNavigated follows the sheet's web view: a page of the account site, where the checkout comes back to once it is paid or abandoned, closes the sheet; a page starting to load clears a failure the sheet showed.
func (a *app) plusCheckoutNavigated(nav core.WebNavigation) {
	if a.plus.checkout == "" {
		return
	}
	if a.kando.cfg.OnAccountSite(nav.URL) {
		a.plusCheckoutClose()
		return
	}
	if nav.Loading {
		a.plus.checkoutFailed = false
	}
}

// plusCheckoutOpenWindow is a window the payment page asked for, which the web view never opens itself: the account site closes the sheet as navigating there does, and a link the user clicked, such as the payment service's terms, opens in the browser, so the checkout stays in the sheet. A window a script opens by itself opens nowhere.
func (a *app) plusCheckoutOpenWindow(req core.WebWindowRequest) {
	switch {
	case a.plus.checkout == "":
	case a.kando.cfg.OnAccountSite(req.URL):
		a.plusCheckoutClose()
	case req.UserInitiated:
		a.plusOpenExternal(req.URL)
	}
}

// plusCheckoutFailed is the sheet's page not loading: where the platform turns out to have no web view, the checkout opens in the browser instead; otherwise the sheet says so, with 在浏览器中打开 at hand.
func (a *app) plusCheckoutFailed(err error) {
	p := &a.plus
	if p.checkout == "" {
		return
	}
	if errors.Is(err, errors.ErrUnsupported) {
		a.plusCheckoutInBrowser()
		return
	}
	log.Printf("kando plus: the checkout did not load: %v", err)
	p.checkoutFailed = true
}

// plusCheckoutInBrowser closes the sheet and opens its checkout in the browser, where it goes on; the page asks again while it shows.
func (a *app) plusCheckoutInBrowser() {
	link := a.plus.checkout
	if link == "" {
		return
	}
	a.plusCheckoutClose()
	a.plusOpenExternal(link)
}

// plusOpenExternal opens link in the browser, saying where it is when no app opened it.
func (a *app) plusOpenExternal(link string) {
	if !plusLinkOK(link) || a.cx == nil {
		return
	}
	desktop.OpenURL(a.cx, link, live.On(a, func(opened bool) {
		if !opened {
			a.warn(a.messages().PlusOpenFailed(link), "")
		}
	}))
}
