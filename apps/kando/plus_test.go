package main

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"kando/apps/kando/kandocloud"
	"kando/apps/kando/kandocloud/kandocloudtest"
	"kando/apps/kando/locales/testlocale"
	"kando/apps/kando/settings"
	"kando/packages/media"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// plusAnswerActive is GET /v1/me/plus for an account with Kando Plus renewing, $1.20 of its $5 allowance used and 1.2 GB of Kando Hosted's 10 GB.
const plusAnswerActive = `{"active":true,"plan_name":"Kando Plus","renews_at":"2026-12-21T00:00:00Z","expires_at":"2026-12-21T00:00:00Z","grace_until":null,"delete_at":null,"allowance":{"total_usd":5,"used_usd":1.2,"resets_at":"2026-12-21T00:00:00Z"},"hosted":{"quota_bytes":10737418240,"used_bytes":1288490188},"manage_url":"https://kando.yldm.ai/account/manage/","pay_url":null,"subscription_status":"active"}`

// plusAnswerOffer is GET /v1/me/plus for an account without Kando Plus while it is on sale.
const plusAnswerOffer = `{"active":false,"plan_name":"","renews_at":null,"expires_at":null,"grace_until":null,"delete_at":null,"allowance":{"total_usd":0,"used_usd":0,"resets_at":null},"hosted":{"quota_bytes":0,"used_bytes":0},"manage_url":null,"pay_url":null,"subscription_status":null,"offer":{"price":"4.99","currency":"USD","interval_unit":"month","interval_count":1,"allowance_usd":5,"hosted_quota_bytes":10737418240}}`

// plusAnswerBoth is GET /v1/me/plus from a Kando Cloud that sells Kando Plus lifetime, for an account without Kando Plus: the monthly plan and lifetime on sale.
const plusAnswerBoth = `{"active":false,"plan_name":"","renews_at":null,"expires_at":null,"grace_until":null,"delete_at":null,"allowance":{"total_usd":0,"used_usd":0,"resets_at":null},"hosted":{"quota_bytes":0,"used_bytes":0},"manage_url":null,"pay_url":null,"subscription_status":null,"offer":{"price":"4.99","currency":"USD","interval_unit":"month","interval_count":1,"allowance_usd":5,"hosted_quota_bytes":10737418240},"lifetime":false,"lifetime_since":null,"monthly_active":false,"monthly_expires_at":null,"offers":{"monthly":{"plan":"monthly","price":"4.99","currency":"USD","interval_unit":"month","interval_count":1,"allowance_usd":5,"hosted_quota_bytes":10737418240},"lifetime":{"plan":"lifetime","price":"49.99","currency":"USD","hosted_quota_bytes":10737418240}}}`

// plusAnswerLifetime is GET /v1/me/plus for a lifetime member without the monthly plan, which is offered for its AI allowance.
const plusAnswerLifetime = `{"active":true,"plan_name":"Kando Plus","renews_at":null,"expires_at":null,"grace_until":null,"delete_at":null,"allowance":{"total_usd":0,"used_usd":0,"resets_at":null},"hosted":{"quota_bytes":10737418240,"used_bytes":123},"manage_url":null,"pay_url":null,"subscription_status":null,"lifetime":true,"lifetime_since":"2026-12-02T10:00:00Z","monthly_active":false,"monthly_expires_at":null,"offers":{"monthly":{"plan":"monthly","price":"4.99","currency":"USD","interval_unit":"month","interval_count":1,"allowance_usd":5,"hosted_quota_bytes":10737418240}}}`

// kandoTestCloud points a's Kando account at a fake Kando Cloud, and gives it.
func kandoTestCloud(t *testing.T, a *app) *kandocloudtest.Server {
	t.Helper()
	f := kandocloudtest.New(t)
	a.kando.cfg = kandocloud.Config{Base: f.URL}
	return f
}

// kandoTestSignIn has a hold a sign-in to f's account, read and usable, as one signed in before; it gives the sign-in.
func kandoTestSignIn(a *app, f *kandocloudtest.Server) *kandoCred {
	access, refresh := f.Issue()
	cred := newKandoCred()
	k := &a.kando
	cred.ready(kandocloud.NewSession(k.cfg, kandocloud.Tokens{Access: access, Expires: time.Now().Add(15 * time.Minute), Refresh: refresh}, a.kandoSessionHooks(cred, a.kandoStore())), nil)
	k.cred, k.signedIn, k.loaded, k.missing = cred, true, true, false
	return cred
}

// plusTestKnown has a hold a Kando account whose Kando Plus Kando Cloud last answered plus, for a test that needs no Kando Cloud.
func plusTestKnown(a *app, plus kandocloud.Plus) {
	cred := a.kando.cred
	if cred == nil {
		cred = newKandoCred()
		cred.ready(nil, errKandoMissing)
		a.kando.cred, a.kando.signedIn = cred, true
	}
	p := &a.plus
	p.plus, p.known, p.err, p.with, p.followed = plus, true, nil, cred, cred
	p.checkedAt, p.answeredAt = p.now(), p.now()
}

// plusApp is a test app whose Kando account goes to a fake Kando Cloud, with a clock of its own for Kando Plus.
func plusApp(t *testing.T) (*app, *nsgotest.App, chan func(), *kandocloudtest.Server, *time.Time) {
	t.Helper()
	a, tt, updates := newTestApp(t, media.Tools{Translator: media.ChatTranslator{BaseURL: "https://api.deepseek.com/v1", APIKey: "sk-deepseek-0123456789"}})
	clock := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	a.plus.now = func() time.Time { return clock }
	// The tests of the browser's way want a platform without a web view; plusInKando turns it on.
	env := testEnvironment()
	env.HasWebView = false
	tt.SetEnvironment(env)
	f := kandoTestCloud(t, a)
	return a, tt, updates, f, &clock
}

// plusSettle applies the app's updates until no ask of Kando Plus is under way.
func plusSettle(t *testing.T, a *app, updates chan func()) {
	t.Helper()
	timeout := time.After(10 * time.Second)
	for a.plus.checking {
		select {
		case fn := <-updates:
			onEngine(a, fn)
		case <-timeout:
			t.Fatal("Kando Plus was not answered")
		}
	}
}

// 使用 Google 登录 on Settings › 会员 signs in to the Kando account in the browser with PKCE and a loopback redirect: the refresh token goes to the secure store, never settings.json, which keeps who is signed in; the page names the account and shows its Kando Plus, which is asked as the account is held; a feedback issue never carries the tokens. 退出登录 revokes the sign-in at Kando Cloud and deletes it from the store.
func TestKandoSignInAndOut(t *testing.T) {
	browseTo(t)
	a, tt, updates, f, _ := plusApp(t)
	f.SetPlus(plusAnswerActive)
	msgs := testlocale.Messages()
	page := settingsOpenAt(a, tt, settings.SectionPlus)
	if !page.Exists("id:settings-plus-signin") || page.Exists("id:settings-plus-status") {
		t.Fatalf("signed out: %q", page.Texts())
	}
	page.Press("id:settings-plus-signin")
	waitUntil(t, tt, a, updates, func() bool { return a.kando.signedIn && a.kando.name != "" && a.plusFresh() })
	vault := a.kandoStore()
	refreshToken, _, _ := vault.Get(kandoAccountRefresh)
	if refreshToken == "" || f.Revoked(refreshToken) || f.Requests("/v1/auth/token") != 1 {
		t.Fatalf("kept %q, %d token requests", refreshToken, f.Requests("/v1/auth/token"))
	}
	var saved savedSettings
	a.areasSave(&saved)
	if !saved.KandoSignedIn || saved.KandoName != kandocloudtest.Account.Name || saved.KandoEmail != kandocloudtest.Account.Email || saved.KandoFallbackRefresh != "" {
		t.Fatalf("settings.json keeps %+v", saved.savedKandoAccount)
	}
	if !a.plusUsable() || a.plus.plus.Allowance.UsedUSD != 1.2 {
		t.Fatalf("plus %+v, err %v", a.plus.plus, a.plus.err)
	}
	if !hasText(page, msgs.PlusAccountNameEmail(kandocloudtest.Account.Name, kandocloudtest.Account.Email)) || !page.Exists("id:settings-plus-allowance") || !page.Exists("id:settings-plus-manage") || page.Exists("id:settings-plus-signin") {
		t.Fatalf("signed in: %q", page.Texts())
	}
	if !slices.Contains(a.feedbackSecrets(), refreshToken) {
		t.Fatal("a feedback issue may carry the refresh token")
	}

	page.Press("id:settings-plus-signout")
	refresh(tt, a)
	if a.kando.signedIn || a.kando.cred != nil || a.plusFresh() || page.Exists("id:settings-plus-status") || !page.Exists("id:settings-plus-signin") {
		t.Fatalf("signed out: %q", page.Texts())
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		kept, _, _ := vault.Get(kandoAccountRefresh)
		if kept == "" && f.Revoked(refreshToken) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("signing out did not revoke the sign-in or delete it: kept %q", kept)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// A sign-in refused in the browser says so and keeps nothing; one stopped with 取消 keeps nothing either.
func TestKandoSignInFails(t *testing.T) {
	browseTo(t)
	a, tt, updates, f, _ := plusApp(t)
	f.Deny(true)
	page := settingsOpenAt(a, tt, settings.SectionPlus)
	page.Press("id:settings-plus-signin")
	waitUntil(t, tt, a, updates, func() bool { return !a.kando.signingIn })
	if a.kando.signedIn || a.kandoAccountState().Problem != settings.KandoDenied || !hasText(page, testlocale.Messages().PlusSignInDenied()) {
		t.Fatalf("denied: %+v, %q", a.kandoAccountState(), page.Texts())
	}
	saved := kandoLogin
	t.Cleanup(func() { kandoLogin = saved })
	kandoLogin = func(ctx context.Context, _ kandocloud.Config, _ kandocloud.Browser) (kandocloud.Tokens, error) {
		<-ctx.Done()
		return kandocloud.Tokens{}, ctx.Err()
	}
	page.Press("id:settings-plus-signin")
	refresh(tt, a)
	if !a.kando.signingIn || !page.Exists("id:settings-plus-cancel") {
		t.Fatalf("signing in: %q", page.Texts())
	}
	page.Press("id:settings-plus-cancel")
	refresh(tt, a)
	if a.kando.signingIn || a.kando.signedIn || a.kandoAccountState().Problem != settings.KandoNoProblem {
		t.Fatalf("stopped: %+v", a.kandoAccountState())
	}
	if kept, _, _ := a.kandoStore().Get(kandoAccountRefresh); kept != "" {
		t.Fatalf("kept %q", kept)
	}
}

// At startup the sign-in settings.json says Kando holds is read from the secure store once the window is ready; the first ask renews the access token, whose rotated refresh token is kept before it is used, and Kando Plus follows. A sign-in not in the store says so and asks nothing.
func TestKandoStartupReadsTheStoredSignIn(t *testing.T) {
	a, tt, updates, f, _ := plusApp(t)
	_, stored := f.Issue()
	vault := a.kandoStore()
	if err := vault.Set(kandoAccountRefresh, stored); err != nil {
		t.Fatal(err)
	}
	a.kandoRestore(savedSettings{savedKandoAccount: savedKandoAccount{KandoSignedIn: true, KandoName: "Mika"}})
	if acc := a.kandoAccountState(); !acc.Loading || acc.SignedIn {
		t.Fatalf("before the store was read: %+v", acc)
	}
	a.kandoLoad()
	waitUntil(t, tt, a, updates, func() bool { return a.kando.loaded })
	waitUntil(t, tt, a, updates, func() bool { return a.plus.known })
	kept, _, _ := vault.Get(kandoAccountRefresh)
	if !a.kandoAccountState().SignedIn || f.Requests("/v1/me/plus") != 1 || kept == stored || kept == "" || f.Revoked(kept) {
		t.Fatalf("account %+v, %d asks, kept %q", a.kandoAccountState(), f.Requests("/v1/me/plus"), kept)
	}

	b, btt, bupdates, bf, _ := plusApp(t)
	b.kandoRestore(savedSettings{savedKandoAccount: savedKandoAccount{KandoSignedIn: true}})
	b.kandoLoad()
	waitUntil(t, btt, b, bupdates, func() bool { return b.kando.loaded })
	if acc := b.kandoAccountState(); acc.SignedIn || acc.Problem != settings.KandoMissing || b.plus.checking || bf.Requests("/v1/me/plus") != 0 {
		t.Fatalf("missing: %+v, %d asks", acc, bf.Requests("/v1/me/plus"))
	}
}

// A sign-in Kando Cloud no longer takes, as one revoked from another computer, signs Kando out with why, and Kando Plus is no longer known.
func TestKandoSignInEndedByKandoCloud(t *testing.T) {
	a, tt, updates, f, _ := plusApp(t)
	cred := kandoTestSignIn(a, f)
	if err := kandocloud.Logout(context.Background(), a.kando.cfg, cred.session.Tokens().Refresh); err != nil {
		t.Fatal(err)
	}
	f.ExpireAccess()
	a.plusCheck()
	waitUntil(t, tt, a, updates, func() bool { return !a.kando.signedIn && !a.plus.checking })
	if acc := a.kandoAccountState(); acc.Problem != settings.KandoEnded || a.plus.known || a.plusUsable() {
		t.Fatalf("account %+v, plus known %v", acc, a.plus.known)
	}
}

// Kando Plus is asked as the account is held, once for each; the answer counts only while that account is held, so signing out leaves Plus unknown at once, sending nothing.
func TestPlusFollowsTheAccount(t *testing.T) {
	a, tt, updates, f, _ := plusApp(t)
	f.SetPlus(plusAnswerActive)
	kandoTestSignIn(a, f)
	refresh(tt, a)
	plusSettle(t, a, updates)
	if !a.plusUsable() || a.plus.plus.Hosted.QuotaBytes != 10<<30 || f.Requests("/v1/me/plus") != 1 {
		t.Fatalf("plus %+v, err %v, %d requests", a.plus.plus, a.plus.err, f.Requests("/v1/me/plus"))
	}
	refresh(tt, a)
	if a.plus.checking || f.Requests("/v1/me/plus") != 1 {
		t.Fatal("asked again for the same account")
	}
	// Another AI service changes nothing: Plus is the account's.
	a.pipeline = media.Tools{Translator: media.ChatTranslator{BaseURL: media.EveryAPIBaseURL, APIKey: "sk-everyapi-0123456789"}}
	a.areasLLMChanged()
	if !a.plusUsable() || a.plus.checking {
		t.Fatal("the AI service changed Plus")
	}
	apply(tt, a, a.kandoSignOut)
	if a.plusUsable() || a.plusFresh() || a.plus.checking || f.Requests("/v1/me/plus") != 1 {
		t.Fatalf("Plus still counts after signing out, or asked: %d requests", f.Requests("/v1/me/plus"))
	}
}

// An ask that fails keeps the last answer, stale, which no longer counts; 429 holds the next ask back for plusBackoff; offline mode sends nothing.
func TestPlusFailuresAndBackoff(t *testing.T) {
	a, _, updates, f, clock := plusApp(t)
	f.SetPlus(plusAnswerActive)
	kandoTestSignIn(a, f)
	a.plusCheck()
	plusSettle(t, a, updates)
	if !a.plusUsable() {
		t.Fatalf("err %v", a.plus.err)
	}
	f.Fail("/v1/me/plus", http.StatusBadGateway)
	a.plusCheck()
	plusSettle(t, a, updates)
	if a.plus.err == nil || a.plusUsable() || !a.plus.known || !a.plus.plus.Active {
		t.Fatalf("after a 502: err %v, usable %v, known %v, last %+v", a.plus.err, a.plusUsable(), a.plus.known, a.plus.plus)
	}
	f.Fail("/v1/me/plus", http.StatusTooManyRequests)
	a.plusCheck()
	plusSettle(t, a, updates)
	sent := f.Requests("/v1/me/plus")
	a.plusCheck()
	*clock = clock.Add(plusBackoff - time.Second)
	a.plusCheck()
	if a.plus.checking || f.Requests("/v1/me/plus") != sent {
		t.Fatalf("asked within the backoff: %d requests", f.Requests("/v1/me/plus")-sent)
	}
	f.Fail("/v1/me/plus", 0)
	*clock = clock.Add(2 * time.Second)
	a.plusCheck()
	plusSettle(t, a, updates)
	if !a.plusUsable() || f.Requests("/v1/me/plus") != sent+1 {
		t.Fatalf("after the backoff: err %v, %d requests", a.plus.err, f.Requests("/v1/me/plus")-sent)
	}
	a.privacy.offline = true
	a.plusCheck()
	if a.plus.checking || f.Requests("/v1/me/plus") != sent+1 {
		t.Fatalf("offline: %d requests", f.Requests("/v1/me/plus")-sent-1)
	}
}

// An ask asked for while one is under way, as signing in to another account during it, runs once it lands, and only its answer is kept; but when the one under way got a 429, the one asked for waits out plusBackoff too.
func TestPlusAsksAgainForTheNewAccount(t *testing.T) {
	a, _, updates, f, clock := plusApp(t)
	f.SetPlus(plusAnswerActive)
	first := kandoTestSignIn(a, f)
	a.plusCheck()
	second := kandoTestSignIn(a, f)
	a.plusCheck()
	if !a.plus.again {
		t.Fatal("the second ask was dropped")
	}
	onEngine(a, <-updates)
	if a.plus.known || !a.plus.checking || a.plus.gen != 0 || a.plus.asking != second {
		t.Fatalf("the first answer was kept: known %v, checking %v", a.plus.known, a.plus.checking)
	}
	plusSettle(t, a, updates)
	if !a.plusUsable() || a.plus.with != second || a.plus.gen != 1 {
		t.Fatalf("the second account: with first %v, err %v", a.plus.with == first, a.plus.err)
	}

	f.Fail("/v1/me/plus", http.StatusTooManyRequests)
	sent := f.Requests("/v1/me/plus")
	a.plusCheck()
	kandoTestSignIn(a, f)
	a.plusCheck()
	if !a.plus.again {
		t.Fatal("the ask after the 429 was dropped before it landed")
	}
	onEngine(a, <-updates)
	if a.plus.checking || f.Requests("/v1/me/plus") != sent+1 || !errors.Is(a.plus.err, kandocloud.ErrRateLimited) || a.plus.gen != 2 {
		t.Fatalf("asked again right after a 429: checking %v, %d requests, err %v", a.plus.checking, f.Requests("/v1/me/plus")-sent, a.plus.err)
	}
	f.Fail("/v1/me/plus", 0)
	*clock = clock.Add(plusBackoff)
	a.plusCheck()
	plusSettle(t, a, updates)
	if !a.plusUsable() || f.Requests("/v1/me/plus") != sent+2 {
		t.Fatalf("after the backoff: %d requests, err %v", f.Requests("/v1/me/plus")-sent, a.plus.err)
	}
}

// Settings › 会员 asks Kando Cloud as it opens, once each time; offline mode asks nothing and shows nothing Kando Cloud said.
func TestPlusPageAsksAsItOpens(t *testing.T) {
	a, tt, updates, f, _ := plusApp(t)
	f.SetPlus(plusAnswerActive)
	kandoTestSignIn(a, f)
	refresh(tt, a)
	plusSettle(t, a, updates)
	tt = settingsOpenAt(a, tt, settings.SectionPlus)
	plusSettle(t, a, updates)
	refresh(tt, a)
	if f.Requests("/v1/me/plus") != 2 || !tt.Exists("id:settings-plus-status") || !tt.Exists("id:settings-plus-signout") {
		t.Fatalf("%d requests, texts %q", f.Requests("/v1/me/plus"), tt.Texts())
	}
	// Staying on the page asks no more; opening it again asks again.
	refresh(tt, a)
	a.OpenSettings(settings.SectionGeneral)
	refresh(tt, a)
	if f.Requests("/v1/me/plus") != 2 {
		t.Fatalf("%d requests while the page stayed", f.Requests("/v1/me/plus"))
	}
	a.OpenSettings(settings.SectionPlus)
	refresh(tt, a)
	plusSettle(t, a, updates)
	if f.Requests("/v1/me/plus") != 3 {
		t.Fatalf("%d requests after opening it again", f.Requests("/v1/me/plus"))
	}
	a.privacy.offline = true
	a.OpenSettings(settings.SectionGeneral)
	refresh(tt, a)
	a.OpenSettings(settings.SectionPlus)
	refresh(tt, a)
	if a.plus.checking || f.Requests("/v1/me/plus") != 3 {
		t.Fatalf("offline: %d requests", f.Requests("/v1/me/plus")-3)
	}
	if x := a.PlusAccount(); !x.Account.Offline || x.Known || !tt.Exists("id:settings-plus-privacy") || tt.Exists("id:settings-plus-status") {
		t.Fatalf("offline: account %+v, texts %q", x, tt.Texts())
	}
}

// 订阅 opens the account site, and the page asks again every plusPollEvery while it shows, until plusPollFor passed, or Kando Cloud answered 429, or the answer changed; kando://plus, the site's way back, opens 会员 and asks at once. 付款 opens the payment page Kando Cloud named, 管理 the site's page for managing; leaving the page stops the asks.
func TestPlusSubscribeAndComingBack(t *testing.T) {
	a, tt, updates, f, clock := plusApp(t)
	f.SetPlus(plusAnswerOffer)
	kandoTestSignIn(a, f)
	tt = settingsOpenAt(a, tt, settings.SectionPlus)
	plusSettle(t, a, updates)
	refresh(tt, a)
	if !tt.Exists("id:settings-plus-subscribe") || !tt.Exists("id:settings-plus-compare-price") {
		t.Fatalf("texts %q", tt.Texts())
	}
	site := a.kando.cfg.PlanSite(kandocloud.PlanMonthly)
	if !strings.HasPrefix(site, f.URL) || !strings.HasSuffix(site, "/account/?plan=monthly") {
		t.Fatalf("account site %q", site)
	}
	tt.Press("id:settings-plus-subscribe")
	refresh(tt, a)
	if !slices.Contains(tt.OpenedURLs, site) || a.plus.awaitUntil.IsZero() || a.plus.pollStop == nil {
		t.Fatalf("opened %q, await until %v", tt.OpenedURLs, a.plus.awaitUntil)
	}
	// The scheduled ask fires on the window's clock.
	sent := f.Requests("/v1/me/plus")
	*clock = clock.Add(plusPollEvery)
	tt.Advance(plusPollEvery)
	plusSettle(t, a, updates)
	if f.Requests("/v1/me/plus") != sent+1 || a.plus.pollStop == nil {
		t.Fatalf("the poll: %d requests", f.Requests("/v1/me/plus")-sent)
	}
	*clock = clock.Add(plusPollFor)
	a.plusPoll()
	if a.plus.checking || f.Requests("/v1/me/plus") != sent+1 || !a.plus.awaitUntil.IsZero() || a.plus.pollStop != nil {
		t.Fatalf("after plusPollFor: await until %v", a.plus.awaitUntil)
	}
	// A 429 ends the asks.
	tt.Press("id:settings-plus-subscribe")
	f.Fail("/v1/me/plus", http.StatusTooManyRequests)
	*clock = clock.Add(plusPollEvery)
	a.plusPoll()
	plusSettle(t, a, updates)
	*clock = clock.Add(plusPollEvery)
	sent = f.Requests("/v1/me/plus")
	a.plusPoll()
	if a.plus.checking || f.Requests("/v1/me/plus") != sent || a.plus.pollStop != nil {
		t.Fatalf("after a 429: %d requests", f.Requests("/v1/me/plus")-sent)
	}
	// An answer that changed from the one shown when 订阅 was pressed ends the asks.
	f.Fail("/v1/me/plus", 0)
	*clock = clock.Add(plusBackoff)
	tt.Press("id:settings-plus-subscribe")
	f.SetPlus(plusAnswerActive)
	*clock = clock.Add(plusPollEvery)
	a.plusPoll()
	plusSettle(t, a, updates)
	*clock = clock.Add(plusPollEvery)
	sent = f.Requests("/v1/me/plus")
	a.plusPoll()
	if a.plus.checking || f.Requests("/v1/me/plus") != sent || a.plus.pollStop != nil {
		t.Fatalf("after the answer changed: %d requests", f.Requests("/v1/me/plus")-sent)
	}
	// Subscribed: the site comes back with kando://plus, from another section.
	f.SetPlus(strings.Replace(plusAnswerActive, `"pay_url":null`, `"pay_url":"https://pay.example.com/i/7"`, 1))
	*clock = clock.Add(plusBackoff)
	a.OpenSettings(settings.SectionGeneral)
	refresh(tt, a)
	sent = f.Requests("/v1/me/plus")
	a.areasOpenLinks([]string{"kando://add?url=https://example.com/v", "kando://plus"})
	wantSettings(t, a, settings.SectionPlus)
	refresh(tt, a)
	plusSettle(t, a, updates)
	refresh(tt, a)
	if f.Requests("/v1/me/plus") != sent+1 {
		t.Fatalf("kando://plus sent %d requests", f.Requests("/v1/me/plus")-sent)
	}
	if !a.plusUsable() || !tt.Exists("id:settings-plus-allowance") || tt.Exists("id:settings-plus-subscribe") || !tt.Exists("id:settings-plus-pay") {
		t.Fatalf("back with Plus: usable %v, texts %q", a.plusUsable(), tt.Texts())
	}
	tt.Press("id:settings-plus-pay")
	if !slices.Contains(tt.OpenedURLs, "https://pay.example.com/i/7") {
		t.Fatalf("opened %q", tt.OpenedURLs)
	}
	tt.Press("id:settings-plus-manage")
	if !slices.Contains(tt.OpenedURLs, "https://kando.yldm.ai/account/manage/") || a.plus.pollStop == nil {
		t.Fatalf("opened %q", tt.OpenedURLs)
	}
	a.OpenSettings(settings.SectionGeneral)
	refresh(tt, a)
	if a.plus.pollStop != nil || !a.plus.awaitUntil.IsZero() {
		t.Fatal("the asks went on after the page closed")
	}
}

// 买断 opens the account site with lifetime chosen, and the page asks again until the purchase lands: the lifetime answer ends the asks, as does each change of lifetime or the monthly plan. A lifetime member is then offered the monthly plan for the AI allowance, whose 订阅 opens the site with the monthly plan chosen.
func TestPlusBuyLifetime(t *testing.T) {
	a, tt, updates, f, clock := plusApp(t)
	f.SetPlus(plusAnswerBoth)
	kandoTestSignIn(a, f)
	tt = settingsOpenAt(a, tt, settings.SectionPlus)
	plusSettle(t, a, updates)
	refresh(tt, a)
	if !tt.Exists("id:settings-plus-lifetime") || !tt.Exists("id:settings-plus-subscribe") || !tt.Exists("id:settings-plus-compare-plans") {
		t.Fatalf("texts %q", tt.Texts())
	}
	tt.Press("id:settings-plus-lifetime")
	refresh(tt, a)
	lifetimeSite := a.kando.cfg.PlanSite(kandocloud.PlanLifetime)
	if !strings.HasSuffix(lifetimeSite, "/account/?plan=lifetime") || !slices.Contains(tt.OpenedURLs, lifetimeSite) || a.plus.pollStop == nil {
		t.Fatalf("opened %q, await until %v", tt.OpenedURLs, a.plus.awaitUntil)
	}
	f.SetPlus(plusAnswerLifetime)
	*clock = clock.Add(plusPollEvery)
	a.plusPoll()
	plusSettle(t, a, updates)
	*clock = clock.Add(plusPollEvery)
	sent := f.Requests("/v1/me/plus")
	a.plusPoll()
	if a.plus.checking || f.Requests("/v1/me/plus") != sent || a.plus.pollStop != nil || !a.plusUsable() || !a.plus.plus.Lifetime {
		t.Fatalf("after lifetime landed: %d requests, plus %+v", f.Requests("/v1/me/plus")-sent, a.plus.plus)
	}
	refresh(tt, a)
	msgs := testlocale.Messages()
	if !hasText(tt, msgs.PlusLifetime()) || !tt.Exists("id:settings-plus-monthly-ai") || !tt.Exists("id:settings-plus-relay") || tt.Exists("id:settings-plus-lifetime") || tt.Exists("id:settings-plus-allowance") || tt.Exists("id:settings-plus-compare-ai") {
		t.Fatalf("lifetime: %q", tt.Texts())
	}
	tt.Press("id:settings-plus-subscribe")
	refresh(tt, a)
	if !slices.Contains(tt.OpenedURLs, a.kando.cfg.PlanSite(kandocloud.PlanMonthly)) || a.plus.pollStop == nil {
		t.Fatalf("opened %q", tt.OpenedURLs)
	}
	for _, c := range []struct {
		name string
		edit func(*kandocloud.Plus)
	}{
		{"lifetime", func(p *kandocloud.Plus) { p.Lifetime = true }},
		{"monthly", func(p *kandocloud.Plus) { p.MonthlyActive = true }},
	} {
		var was kandocloud.Plus
		now := was
		c.edit(&now)
		if plusMarkOf(was) == plusMarkOf(now) {
			t.Errorf("plusMarkOf misses %s", c.name)
		}
	}
}

// The app menu's 会员… opens Settings › 会员; it has no key, so the shortcut table lists it nowhere else.
func TestPlusMenu(t *testing.T) {
	a, _, _ := newTestApp(t, &fakePipeline{})
	it := findMenuItem(t, a.menuBar(a.cx), "看懂", "会员…")
	if it.Shortcut != "" || it.OnSelect == nil {
		t.Fatalf("会员…: %+v", it)
	}
	onEngine(a, it.OnSelect)
	wantSettings(t, a, settings.SectionPlus)
}

// plusInKando has the test app's platform show web views, so Kando Plus is paid for in the checkout sheet.
func plusInKando(tt *nsgotest.App) {
	env := testEnvironment()
	env.HasWebView = true
	tt.SetEnvironment(env)
}

// Where the platform has a web view, 买断 and 订阅 ask Kando Cloud for the checkout with the sign-in Kando holds and show it in a sheet over the page, without the browser and without signing in again on the account site; the button waits meanwhile. The sheet stays on the payment pages, sends a link the user clicked to the browser, and closes once the checkout comes back to the account site, or with 关闭, after which the page asks again. A failed ask says why; one saying the account already has the plan asks for Kando Plus again. A platform that turns out to have no web view goes on in the browser, 付款 opens in the sheet too, and leaving the page closes it.
func TestPlusCheckoutInKando(t *testing.T) {
	a, tt, updates, f, clock := plusApp(t)
	f.SetPlus(plusAnswerBoth)
	kandoTestSignIn(a, f)
	tt = settingsOpenAt(a, tt, settings.SectionPlus)
	plusSettle(t, a, updates)
	plusInKando(tt)
	refresh(tt, a)
	msgs := testlocale.Messages()
	opened := len(tt.OpenedURLs)
	bought := func() {
		t.Helper()
		waitUntil(t, tt, a, updates, func() bool { return a.plus.buying == "" && !a.plus.checking })
	}

	tt.Press("id:settings-plus-lifetime")
	if a.plus.buying != kandocloud.PlanLifetime {
		t.Fatalf("buying %q", a.plus.buying)
	}
	bought()
	lifetime := f.CheckoutURL(kandocloud.PlanLifetime)
	if a.plus.checkout != lifetime || !tt.Exists("id:settings-plus-checkout") || tt.FindMounted("id:settings-plus-checkout-page").Web.Source.Src != lifetime || !a.modalOpen() {
		t.Fatalf("the sheet: checkout %q, texts %q", a.plus.checkout, tt.Texts())
	}
	if len(tt.OpenedURLs) != opened || !slices.Equal(f.Checkouts(), []string{kandocloud.PlanLifetime}) {
		t.Fatalf("opened %q, checkouts %q", tt.OpenedURLs[opened:], f.Checkouts())
	}
	tt.Navigate("id:settings-plus-checkout-page", core.WebNavigation{URL: lifetime + "/card"})
	onEngine(a, func() {
		a.plusCheckoutOpenWindow(core.WebWindowRequest{URL: "https://pay.example.com/popup"})
		a.plusCheckoutOpenWindow(core.WebWindowRequest{URL: "https://pay.example.com/terms", UserInitiated: true})
	})
	refresh(tt, a)
	if a.plus.checkout != lifetime || slices.Contains(tt.OpenedURLs, "https://pay.example.com/popup") || !slices.Contains(tt.OpenedURLs, "https://pay.example.com/terms") {
		t.Fatalf("on the payment pages: checkout %q, opened %q", a.plus.checkout, tt.OpenedURLs[opened:])
	}
	// Paid: the checkout comes back to the account site.
	tt.Navigate("id:settings-plus-checkout-page", core.WebNavigation{URL: a.kando.cfg.AccountSite() + "return/?order=1"})
	refresh(tt, a)
	if a.plus.checkout != "" || tt.Exists("id:settings-plus-checkout") || a.modalOpen() || a.plus.pollStop == nil {
		t.Fatalf("back on the account site: checkout %q, modal %v, poll %v", a.plus.checkout, a.modalOpen(), a.plus.pollStop != nil)
	}

	for _, c := range []struct {
		status int
		text   string
	}{
		{http.StatusInternalServerError, msgs.PlusBuyFailed()},
		{http.StatusTooManyRequests, msgs.PlusBuyRateLimited()},
		{http.StatusConflict, msgs.PlusBuyOwned()},
	} {
		f.Fail("/v1/billing/checkout", c.status)
		asked := f.Requests("/v1/me/plus")
		tt.Press("id:settings-plus-subscribe")
		bought()
		if a.plus.checkout != "" || !hasText(tt, c.text) {
			t.Errorf("%d: checkout %q, texts %q", c.status, a.plus.checkout, tt.Texts())
		}
		if again := f.Requests("/v1/me/plus") - asked; (c.status == http.StatusConflict) != (again == 1) {
			t.Errorf("%d: asked for Kando Plus %d times", c.status, again)
		}
	}
	f.Fail("/v1/billing/checkout", 0)
	*clock = clock.Add(plusBackoff)
	tt.Press("id:settings-plus-subscribe")
	bought()
	monthly := f.CheckoutURL(kandocloud.PlanMonthly)
	if a.plus.checkout != monthly || hasText(tt, msgs.PlusBuyOwned()) {
		t.Fatalf("monthly: checkout %q, texts %q", a.plus.checkout, tt.Texts())
	}
	tt.Press("id:settings-plus-checkout-close")
	refresh(tt, a)
	if a.plus.checkout != "" || a.modalOpen() || a.plus.pollStop == nil || len(tt.OpenedURLs) != opened+1 {
		t.Fatalf("关闭: checkout %q, modal %v, opened %q", a.plus.checkout, a.modalOpen(), tt.OpenedURLs[opened:])
	}

	// No web view after all: the checkout goes on in the browser.
	tt.Press("id:settings-plus-subscribe")
	bought()
	onEngine(a, func() { a.plusCheckoutFailed(&core.WebError{Message: "no web view", Err: errors.ErrUnsupported}) })
	refresh(tt, a)
	if a.plus.checkout != "" || a.modalOpen() || !slices.Contains(tt.OpenedURLs[opened:], monthly) {
		t.Fatalf("unsupported: checkout %q, opened %q", a.plus.checkout, tt.OpenedURLs[opened:])
	}

	// 付款 opens in the sheet; leaving the page closes it.
	plusTestKnown(a, kandocloud.Plus{Active: true, PayURL: "https://pay.example.com/i/7", ManageURL: "https://kando.yldm.ai/account/manage/"})
	refresh(tt, a)
	tt.Press("id:settings-plus-pay")
	refresh(tt, a)
	if a.plus.checkout != "https://pay.example.com/i/7" || !tt.Exists("id:settings-plus-checkout") || slices.Contains(tt.OpenedURLs, "https://pay.example.com/i/7") {
		t.Fatalf("付款: checkout %q, opened %q", a.plus.checkout, tt.OpenedURLs[opened:])
	}
	a.OpenSettings(settings.SectionGeneral)
	refresh(tt, a)
	if a.plus.checkout != "" || a.modalOpen() {
		t.Fatalf("left the page: checkout %q, modal %v", a.plus.checkout, a.modalOpen())
	}
}
