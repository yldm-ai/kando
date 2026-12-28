package settings

import (
	"fmt"
	"time"

	"kando/apps/kando/kandocloud"
	"kando/apps/kando/live"
	"kando/apps/kando/locales"
	"kando/apps/kando/settings/form"
	"kando/apps/kando/theme"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

// KandoProblem is why the last sign-in to the Kando account failed, or why the sign-in ended (KandoAccount.Problem).
type KandoProblem uint8

const (
	KandoNoProblem KandoProblem = iota
	// KandoMissing is the sign-in settings.json says Kando holds not being in the secure store.
	KandoMissing
	// KandoBrowserClosed is the browser not opening the sign-in page.
	KandoBrowserClosed
	// KandoDenied is the sign-in refused in the browser.
	KandoDenied
	// KandoTimedOut is the browser not coming back in time.
	KandoTimedOut
	// KandoEnded is Kando Cloud no longer taking the sign-in: it expired or was revoked.
	KandoEnded
	// KandoFailed is any other failure.
	KandoFailed
)

// KandoAccount is the Kando account as the 会员 page shows it: offline mode, which reaches no service; its sign-in being read from the secure store (Loading), held (SignedIn), or under way in the browser (SigningIn); the account's name and email as Kando Cloud said them; the last renewal not kept (NotSaved); and what went wrong.
type KandoAccount struct {
	Offline, Loading, SignedIn, SigningIn, NotSaved bool
	Name, Email                                     string
	Problem                                         KandoProblem
}

// PlusBuyProblem is why the last ask for a checkout of Kando Plus failed (PlusAccount.BuyProblem).
type PlusBuyProblem uint8

const (
	PlusBuyNoProblem PlusBuyProblem = iota
	// PlusBuyOwned is the account already having the plan it asked to buy.
	PlusBuyOwned
	// PlusBuyRateLimited is Kando Cloud answering that Kando asked too often.
	PlusBuyRateLimited
	// PlusBuyFailed is any other failure.
	PlusBuyFailed
)

// PlusAccount is what Settings › 会员 shows: the Kando account, and its Kando Plus as Kando Cloud last said. Known is an answer for the account held now, Plus what it said; Checking an ask under way, and Failed the last ask failing, at CheckedAt, which leaves a known answer stale. Now is the time the page reads the dates against. Buying is the plan whose checkout Kando Cloud is being asked for (kandocloud.PlanMonthly or PlanLifetime), "" while none is, and BuyProblem why the last such ask failed.
type PlusAccount struct {
	Account    KandoAccount
	Checking   bool
	Known      bool
	Failed     bool
	CheckedAt  time.Time
	Plus       kandocloud.Plus
	Now        time.Time
	Buying     string
	BuyProblem PlusBuyProblem
}

// asks reports whether there is an account whose Kando Plus the page shows.
func (x PlusAccount) asks() bool { return x.Account.SignedIn && !x.Account.Offline }

// active reports whether the account has Kando Plus, as the last answer said.
func (x PlusAccount) active() bool { return x.Known && x.Plus.Active }

// grace reports whether Kando Plus ended and the grace after it, in which Kando Hosted only reads, still runs.
func (x PlusAccount) grace() bool { return x.Known && x.Plus.Grace(x.Now) }

// ended reports whether Kando Plus ended and the grace after it ran out.
func (x PlusAccount) ended() bool { return x.Known && x.Plus.Ended(x.Now) }

// offer is the monthly plan the account can subscribe to while it has no Kando Plus, nil when it is not on sale.
func (x PlusAccount) offer() *kandocloud.Offer {
	if !x.Known || x.Plus.Active {
		return nil
	}
	return x.Plus.Offer
}

// lifetimeOffer is Kando Plus lifetime as the account can buy it while it has no Kando Plus, nil when it is not on sale.
func (x PlusAccount) lifetimeOffer() *kandocloud.Offer {
	if !x.Known || x.Plus.Active {
		return nil
	}
	return x.Plus.LifetimeOffer
}

// lifetimeNoAI reports whether the page says, below 买断, that lifetime includes no AI allowance: while lifetime is on sale beside the monthly plan, which includes one.
func (x PlusAccount) lifetimeNoAI() bool {
	o := x.offer()
	return x.lifetimeOffer() != nil && o != nil && o.AllowanceUSD > 0
}

// onSale reports whether the account has no Kando Plus and Kando Cloud offers the monthly plan, lifetime or both.
func (x PlusAccount) onSale() bool { return x.offer() != nil || x.lifetimeOffer() != nil }

// allowance reports whether the card shows this period's AI allowance: the monthly plan's, which a lifetime member has only while it subscribes to that plan too.
func (x PlusAccount) allowance() bool {
	return x.active() && (!x.Plus.Lifetime || x.Plus.MonthlyActive) && x.Plus.Allowance.TotalUSD > 0
}

// monthlyForAI is the monthly plan offered to a lifetime member without it, for the AI allowance lifetime does not include; nil otherwise.
func (x PlusAccount) monthlyForAI() *kandocloud.Offer {
	if !x.active() || !x.Plus.Lifetime || x.Plus.MonthlyActive || x.Plus.Offer == nil || x.Plus.Offer.AllowanceUSD <= 0 {
		return nil
	}
	return x.Plus.Offer
}

// plusMoney writes an amount of US dollars as the page shows it.
func plusMoney(usd float64) string { return fmt.Sprintf("$%.2f", usd) }

// plus is the 会员 page: the Kando account, Kando Plus as Kando Cloud last said, and, while the account has no Kando Plus and Kando Cloud offers it, what it adds and what it costs, monthly and lifetime side by side when both are on sale. What is free stays as visible as what is bought. Subscribing, buying lifetime and paying happen in a sheet over the page (plusCheckoutSheet), managing on the account site, in the browser.
type plus struct{ s screen }

// Render implements core.Node.
func (p plus) Render(cx *core.Scope) core.Node {
	a := p.s.a
	acc := live.Func(a, a.PlusAccount)
	status := core.Show{When: func() bool { return acc().asks() }, Then: func(cx *core.Scope) core.Node { return plusStatus(cx, a, acc) }}
	compare := core.Show{When: func() bool { x := acc(); return x.asks() && x.onSale() }, Then: func(cx *core.Scope) core.Node { return plusCompare(cx, acc) }}
	note := func() string {
		if acc().Account.Offline {
			return ""
		}
		return locales.PlusUsageNote(cx)
	}
	return form.Page(plusAccountCard(cx, a, acc), form.Note(note, 0), status, compare, plusCheckoutSheet{a})
}

// plusAccountCard is the Kando account: offline, a link to 隐私; signed out, 使用 Google 登录; signing in, 取消; signed in, who, with 退出登录.
func plusAccountCard(cx *core.Scope, a App, acc func() PlusAccount) core.Node {
	account := func() KandoAccount { return acc().Account }
	line := func() string {
		x := account()
		switch {
		case x.Offline:
			return locales.PlusOffline(cx)
		case x.Loading:
			return locales.PlusAccountLoading(cx)
		case x.SigningIn:
			return locales.PlusSigningIn(cx)
		case x.SignedIn && x.NotSaved:
			return locales.PlusAccountNotSaved(cx)
		case x.SignedIn && x.Name != "" && x.Email != "":
			return locales.PlusAccountNameEmail(cx, x.Name, x.Email)
		case x.SignedIn && x.Email != "":
			return x.Email
		case x.SignedIn && x.Name != "":
			return x.Name
		case x.SignedIn:
			return locales.PlusAccountSignedIn(cx)
		}
		switch x.Problem {
		case KandoMissing:
			return locales.PlusSignInMissing(cx)
		case KandoBrowserClosed:
			return locales.PlusSignInBrowser(cx)
		case KandoDenied:
			return locales.PlusSignInDenied(cx)
		case KandoTimedOut:
			return locales.PlusSignInTimedOut(cx)
		case KandoEnded:
			return locales.PlusSignInEnded(cx)
		case KandoFailed:
			return locales.PlusSignInFailed(cx)
		}
		return locales.PlusSignedOutNote(cx)
	}
	privacy := core.Show{When: func() bool { return account().Offline }, Then: func(cx *core.Scope) core.Node {
		return form.Button{Text: locales.PlusOpenPrivacy(cx), TestID: "settings-plus-privacy", OnPress: live.Do(a, func() { a.SetSettingsSection(SectionPrivacy) })}
	}}
	signIn := core.Show{When: func() bool { x := account(); return !x.Offline && !x.SignedIn && !x.SigningIn }, Then: func(cx *core.Scope) core.Node {
		return ui.Button{Text: locales.PlusSignIn(cx), Size: ui.SizeSmall, TestID: "settings-plus-signin",
			Disabled: func() bool { return account().Loading },
			OnPress:  live.Do(a, a.KandoSignIn)}
	}}
	cancel := core.Show{When: func() bool { return account().SigningIn }, Then: func(cx *core.Scope) core.Node {
		return form.Button{Text: locales.PlusCancelSignIn(cx), TestID: "settings-plus-cancel", OnPress: live.Do(a, a.KandoCancelSignIn)}
	}}
	signOut := core.Show{When: func() bool { x := account(); return x.SignedIn && !x.Offline }, Then: func(cx *core.Scope) core.Node {
		return form.Button{Text: locales.PlusSignOut(cx), TestID: "settings-plus-signout", OnPress: live.Do(a, a.KandoSignOut)}
	}}
	// The page opens with the card, whose row names the account, 6 points lower than one that opens with a section label, as the AI page does.
	card := form.Card(form.Row{Title: locales.PlusKandoAccount(cx), SubtitleFunc: line, TestID: "settings-plus-account", Trailing: []core.Node{privacy, signIn, cancel, signOut}})
	card.Style.Margin = core.Edges{Top: 6}
	return card
}

// plusStatus is the Kando Plus card: its state with 订阅, 买断, 付款 or 管理, below 买断, while the monthly plan is on sale beside it, that lifetime includes no AI allowance; this period's AI allowance and Kando Hosted while it is active, a lifetime member without the monthly plan being offered it for the AI allowance instead; that nothing is on sale yet while it is not; and when the last ask failed, when the answer shown is from, with 重试.
func plusStatus(cx *core.Scope, a App, acc func() PlusAccount) core.Node {
	statusLine := func() string {
		x := acc()
		pl := x.Plus
		switch {
		case !x.Known && x.Failed && !x.Checking:
			return locales.PlusCheckFailed(cx)
		case !x.Known:
			return locales.PlusChecking(cx)
		case pl.Active && pl.Lifetime:
			return locales.PlusLifetime(cx)
		case pl.Active && pl.PayURL != "" && !pl.ExpiresAt.IsZero():
			return locales.PlusPayDue(cx, pl.ExpiresAt)
		case pl.Active && pl.PayURL != "":
			return locales.PlusPayDueUndated(cx)
		case pl.Active && pl.PastDue() && !pl.ExpiresAt.IsZero():
			return locales.PlusPastDue(cx, pl.ExpiresAt)
		case pl.Active && !pl.RenewsAt.IsZero():
			return locales.PlusRenews(cx, pl.RenewsAt)
		case pl.Active && !pl.ExpiresAt.IsZero():
			return locales.PlusExpires(cx, pl.ExpiresAt)
		case pl.Active:
			return locales.PlusActive(cx)
		case x.grace() && !pl.DeleteAt.IsZero():
			return locales.PlusGrace(cx, pl.GraceUntil, pl.DeleteAt)
		case x.grace():
			return locales.PlusGraceNoDelete(cx, pl.GraceUntil)
		case x.ended():
			return locales.PlusEnded(cx)
		}
		return locales.PlusFree(cx)
	}
	subscribe := core.Show{When: func() bool { return acc().offer() != nil }, Then: func(cx *core.Scope) core.Node {
		return ui.Button{Size: ui.SizeSmall, TestID: "settings-plus-subscribe", OnPress: live.Do(a, a.PlusSubscribe), Busy: plusBuying(acc, kandocloud.PlanMonthly), TextFunc: func() string {
			x := acc()
			o := x.offer()
			switch {
			case o == nil:
				return ""
			case x.grace() || x.ended():
				return locales.PlusPurchaseAgain(cx)
			case o.PriceDisplay() != "" && o.Period() != "" && x.lifetimeOffer() != nil:
				// Beside 买断 the button names what it buys: the monthly plan.
				return locales.PlusSubscribePrice(cx, o.PriceDisplay(), o.Period())
			case o.PriceDisplay() != "" && o.Period() != "":
				return locales.PlusPurchasePrice(cx, o.PriceDisplay(), o.Period())
			}
			return locales.PlusPurchase(cx)
		}}
	}}
	lifetime := core.Show{When: func() bool { return acc().lifetimeOffer() != nil }, Then: func(cx *core.Scope) core.Node {
		// A secondary button, as form.Button draws one, with the spinner while its checkout is asked for.
		return ui.Button{Variant: ui.ButtonSecondary, Size: ui.SizeSmall, TestID: "settings-plus-lifetime", OnPress: live.Do(a, a.PlusBuyLifetime), Busy: plusBuying(acc, kandocloud.PlanLifetime), TextFunc: func() string {
			if o := acc().lifetimeOffer(); o != nil && o.PriceDisplay() != "" {
				return locales.PlusBuyLifetimePrice(cx, o.PriceDisplay())
			}
			return locales.PlusBuyLifetime(cx)
		}}
	}}
	pay := core.Show{When: func() bool { return acc().Known && acc().Plus.PayURL != "" }, Then: func(cx *core.Scope) core.Node {
		return ui.Button{Text: locales.PlusPay(cx), Size: ui.SizeSmall, TestID: "settings-plus-pay", OnPress: live.Do(a, a.PlusPay)}
	}}
	manage := core.Show{When: func() bool { x := acc(); return x.active() && x.Plus.ManageURL != "" }, Then: func(cx *core.Scope) core.Node {
		return form.Button{Text: locales.PlusManage(cx), TestID: "settings-plus-manage", OnPress: live.Do(a, a.PlusManage)}
	}}
	retry := core.Show{When: func() bool { x := acc(); return x.Failed && !x.Checking }, Then: func(cx *core.Scope) core.Node {
		return form.Button{Text: locales.PlusRetry(cx), TestID: "settings-plus-retry", OnPress: live.Do(a, a.PlusRetry)}
	}}
	allowance := core.Show{When: func() bool { return acc().allowance() }, Then: func(cx *core.Scope) core.Node {
		return core.Group([]core.Node{form.Separator(true), plusAllowanceRow(cx, acc)})
	}}
	monthlyForAI := core.Show{When: func() bool { return acc().monthlyForAI() != nil }, Then: func(cx *core.Scope) core.Node {
		return core.Group([]core.Node{form.Separator(true), plusMonthlyForAIRow(cx, a, acc)})
	}}
	hosted := core.Show{When: func() bool { x := acc(); return (x.active() || x.grace()) && x.Plus.Hosted.QuotaBytes > 0 }, Then: func(cx *core.Scope) core.Node {
		return core.Group([]core.Node{form.Separator(true), form.Row{Title: locales.PlusRelay(cx), TestID: "settings-plus-relay", SubtitleFunc: func() string {
			pl := acc().Plus
			if pl.HostedFull() {
				return locales.PlusRelayFull(cx)
			}
			return locales.PlusRelayUsed(cx, byteSize(pl.Hosted.UsedBytes), byteSize(pl.Hosted.QuotaBytes))
		}}})
	}}
	// Lifetime includes no AI allowance; said where it is bought, before paying.
	lifetimeNoAI := core.Show{When: func() bool { return acc().lifetimeNoAI() }, Then: func(cx *core.Scope) core.Node {
		return form.Note(func() string { return locales.PlusLifetimeNoAI(cx) }, 0)
	}}
	closed := core.Show{When: func() bool { x := acc(); return x.Known && !x.Plus.Active && !x.onSale() }, Then: func(cx *core.Scope) core.Node {
		return form.Note(func() string { return locales.PlusNotOnSale(cx) }, 0)
	}}
	stale := core.Show{When: func() bool { x := acc(); return x.Known && x.Failed && !x.CheckedAt.IsZero() }, Then: func(cx *core.Scope) core.Node {
		return form.Note(func() string { return locales.PlusStale(cx, acc().CheckedAt) }, 0)
	}}
	buyFailed := core.Show{When: func() bool { return acc().BuyProblem != PlusBuyNoProblem }, Then: func(cx *core.Scope) core.Node {
		return form.Note(func() string {
			switch acc().BuyProblem {
			case PlusBuyOwned:
				return locales.PlusBuyOwned(cx)
			case PlusBuyRateLimited:
				return locales.PlusBuyRateLimited(cx)
			}
			return locales.PlusBuyFailed(cx)
		}, 0)
	}}
	card := form.Card(
		form.Row{Title: locales.PlusName(cx), SubtitleFunc: statusLine, TestID: "settings-plus-status", Trailing: []core.Node{retry, manage, pay, lifetime, subscribe}},
		allowance,
		monthlyForAI,
		hosted,
	)
	// Its first row is titled Kando Plus, so the card goes without a label above it.
	card.Style.Margin = core.Edges{Top: 12}
	return core.Group([]core.Node{card, buyFailed, lifetimeNoAI, closed, stale})
}

// plusAllowanceRow is this period's AI allowance: how much of it is used and when it resets, with a bar; or that it is used up, in the warning color, until it resets.
func plusAllowanceRow(cx *core.Scope, acc func() PlusAccount) core.Node {
	allowance := func() kandocloud.Allowance { return acc().Plus.Allowance }
	line := func() string {
		al := allowance()
		switch {
		case al.Exhausted() && !al.ResetsAt.IsZero():
			return locales.PlusAllowanceExhausted(cx, al.ResetsAt)
		case al.Exhausted():
			return locales.PlusAllowanceExhaustedUndated(cx)
		case !al.ResetsAt.IsZero():
			return locales.PlusAllowanceUsedResets(cx, plusMoney(al.UsedUSD), plusMoney(al.TotalUSD), al.ResetsAt)
		}
		return locales.PlusAllowanceUsed(cx, plusMoney(al.UsedUSD), plusMoney(al.TotalUSD))
	}
	k := theme.Of(cx)
	fill := core.View{TestID: "settings-plus-allowance-fill", Style: core.Style{Height: core.Pct(100)}, StyleFunc: func() core.Style {
		al := allowance()
		share := float32(1)
		if al.TotalUSD > 0 && al.UsedUSD < al.TotalUSD {
			share = float32(al.UsedUSD / al.TotalUSD)
		}
		color := theme.Accent
		if al.Exhausted() {
			color = theme.StatusWarn
		}
		return core.Style{Width: core.Pct(share * 100), Background: color}
	}}
	bar := core.View{TestID: "settings-plus-allowance-bar", Role: core.RoleImage, LabelFunc: line,
		Style: core.Style{Width: core.Pt(140), Height: core.Pt(8), CornerRadius: 4, Overflow: core.Hidden, FlexShrink: core.NoShrink}, StyleFunc: func() core.Style { return core.Style{Background: k.Shade(0.08)} },
		Children: []core.Node{fill}}
	return form.Row{Title: locales.PlusAllowance(cx), SubtitleFunc: line, TestID: "settings-plus-allowance", Trailing: []core.Node{bar}}
}

// plusMonthlyForAIRow is the AI allowance a lifetime member gets by also subscribing to the monthly plan, with 订阅 and its price.
func plusMonthlyForAIRow(cx *core.Scope, a App, acc func() PlusAccount) core.Node {
	offer := func() kandocloud.Offer {
		if o := acc().monthlyForAI(); o != nil {
			return *o
		}
		return kandocloud.Offer{}
	}
	line := func() string {
		o := offer()
		return locales.PlusMonthlyAI(cx, plusMoney(o.AllowanceUSD), o.Period())
	}
	subscribe := ui.Button{Size: ui.SizeSmall, TestID: "settings-plus-subscribe", OnPress: live.Do(a, a.PlusSubscribe), Busy: plusBuying(acc, kandocloud.PlanMonthly), TextFunc: func() string {
		if o := offer(); o.PriceDisplay() != "" && o.Period() != "" {
			return locales.PlusSubscribePrice(cx, o.PriceDisplay(), o.Period())
		}
		return locales.PlusSubscribe(cx)
	}}
	return form.Row{Title: locales.PlusCompareAI(cx), SubtitleFunc: line, TestID: "settings-plus-monthly-ai", Trailing: []core.Node{subscribe}}
}

// plusCompareColumn is how wide a column of the compare card is while it has two, monthly and lifetime, so their values line up under their headings.
const plusCompareColumn = 112

// plusCompare is what Kando Plus adds and what it costs, as Kando Cloud offers it: its AI allowance, Kando Hosted and its price, per period for the monthly plan and once for lifetime, in a column each when both are on sale, under 月付 and 买断; and that everything else stays free.
func plusCompare(cx *core.Scope, acc func() PlusAccount) core.Node {
	offer := func() kandocloud.Offer {
		if o := acc().offer(); o != nil {
			return *o
		}
		return kandocloud.Offer{}
	}
	lifetimeOffer := func() kandocloud.Offer {
		if o := acc().lifetimeOffer(); o != nil {
			return *o
		}
		return kandocloud.Offer{}
	}
	two := func() bool { return acc().lifetimeOffer() != nil }
	// A value stands at the row's end, as the card has one column; with two it takes the column's width, aligned to its end, so the columns line up.
	cell := func(cx *core.Scope, text func() string, id string, muted bool) core.Node {
		colors := ui.ColorsOf(cx)
		color := colors.Text
		if muted {
			color = colors.Muted
		}
		return core.Text{TestID: id, ContentFunc: text, MaxLines: 1, Style: core.Style{FontSize: 13, LineHeight: 18, TextAlign: core.TextAlignEnd}, StyleFunc: func() core.Style {
			st := func() core.Style { return core.Style{Color: color()} }()
			if two() {
				st.Width = core.Pt(plusCompareColumn)
			}
			return st
		}}
	}
	values := func(monthly, lifetime func() string, id string) []core.Node {
		return []core.Node{core.Func(func(cx *core.Scope) core.Node { return cell(cx, monthly, id, false) }),
			core.Show{When: two, Then: func(cx *core.Scope) core.Node { return cell(cx, lifetime, id+"-lifetime", false) }}}
	}
	perPeriod := func(amount string, o kandocloud.Offer) string {
		switch {
		case amount == "":
			return "—"
		case o.Period() == "":
			return amount
		}
		return locales.PlusPerPeriod(cx, amount, o.Period())
	}
	allowance := func() string {
		o := offer()
		if o.AllowanceUSD <= 0 {
			return "—"
		}
		return perPeriod(plusMoney(o.AllowanceUSD), o)
	}
	hostedOf := func(o kandocloud.Offer) string {
		if o.HostedQuotaBytes > 0 {
			return byteSize(o.HostedQuotaBytes)
		}
		return "—"
	}
	price := func() string { o := offer(); return perPeriod(o.PriceDisplay(), o) }
	lifetimePrice := func() string {
		if p := lifetimeOffer().PriceDisplay(); p != "" {
			return p
		}
		return "—"
	}
	// Lifetime includes no AI allowance: the monthly plan adds it.
	none := func() string { return "—" }
	headings := core.Show{When: two, Then: func(cx *core.Scope) core.Node {
		return core.Group([]core.Node{
			form.Row{NoGroup: true, TestID: "settings-plus-compare-plans", Trailing: []core.Node{
				cell(cx, func() string { return locales.PlusCompareMonthly(cx) }, "settings-plus-compare-monthly", true),
				cell(cx, func() string { return locales.PlusCompareLifetime(cx) }, "settings-plus-compare-lifetime", true),
			}},
			form.Separator(true),
		})
	}}
	card := form.Card(
		headings,
		form.Row{Title: locales.PlusCompareAI(cx), TestID: "settings-plus-compare-ai", Trailing: values(allowance, none, "settings-plus-compare-ai-value")},
		form.Separator(true),
		form.Row{Title: locales.PlusCompareRelay(cx), TestID: "settings-plus-compare-relay", Trailing: values(func() string { return hostedOf(offer()) }, func() string { return hostedOf(lifetimeOffer()) }, "settings-plus-compare-relay-value")},
		form.Separator(true),
		form.Row{Title: locales.PlusComparePrice(cx), TestID: "settings-plus-compare-price", Trailing: values(price, lifetimePrice, "settings-plus-compare-price-value")},
	)
	return core.Group([]core.Node{form.Label(locales.PlusCompare(cx), 12), card, form.Note(func() string { return locales.PlusFreeNote(cx) }, 0)})
}

// plusBuying is whether the checkout of plan is being asked for, which the button that buys it shows with a spinner.
func plusBuying(acc func() PlusAccount, plan string) func() bool {
	return func() bool { return acc().Buying == plan }
}

// plusCheckoutSheet is the payment page, the checkout Kando Cloud started or the payment that is due, in a web view in a sheet over the 会员 page while it is open (App.PlusCheckout). It closes by itself once the page comes back to the account site, and with 关闭 or Escape, not with a press beside it, which would lose a payment half typed in. 在浏览器中打开 goes on in the browser, which the sheet also says to do when the page does not load.
type plusCheckoutSheet struct{ a App }

// Render implements core.Node.
func (s plusCheckoutSheet) Render(cx *core.Scope) core.Node {
	a := s.a
	open := live.Func(a, func() bool { link, _ := a.PlusCheckout(); return link != "" })
	return core.Show{When: open, Then: func(cx *core.Scope) core.Node {
		link, _ := a.PlusCheckout()
		failed := live.Func(a, func() bool { _, failed := a.PlusCheckout(); return failed })
		closeSheet := live.Do(a, a.PlusCheckoutClose)
		web := core.WebView{
			TestID:                  "settings-plus-checkout-page",
			LabelFunc:               func() string { return locales.PlusCheckoutPage(cx) },
			Source:                  core.WebSrc(link),
			OnNavigationStateChange: live.On(a, a.PlusCheckoutNavigated),
			OnOpenWindow:            live.On(a, a.PlusCheckoutOpenWindow),
			OnError:                 live.On(a, a.PlusCheckoutFailed),
			Style:                   core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinHeight: core.Pt(0), CornerRadius: 8, Overflow: core.Hidden, Background: core.RGB(0xFFFFFF)},
		}
		problem := core.Show{When: failed, Then: func(cx *core.Scope) core.Node {
			return form.Note(func() string { return locales.PlusCheckoutLoadFailed(cx) }, 0)
		}}
		return ui.Dialog{
			TestID:                 "settings-plus-checkout",
			NoCloseOnBackdropPress: true,
			Open:                   func() bool { return true },
			TitleFunc:              func() string { return locales.PlusName(cx) },
			OnOpenChange: func(open bool, _ base.Reason) {
				if !open {
					closeSheet()
				}
			},
			Style:    core.Style{Width: core.Pt(560), Height: core.Pt(600), MaxWidth: core.Pct(100), MaxHeight: core.Pct(100)},
			Children: []core.Node{core.View{Style: core.Style{FlexGrow: 1, MinHeight: core.Pt(0), Gap: 8}, Children: []core.Node{problem, web}}},
			Footer: []core.Node{
				ui.Button{TextFunc: func() string { return locales.PlusCheckoutInBrowser(cx) }, Variant: ui.ButtonSecondary, TestID: "settings-plus-checkout-browser", OnPress: live.Do(a, a.PlusCheckoutInBrowser)},
				ui.Button{TextFunc: func() string { return locales.PlusCheckoutClose(cx) }, TestID: "settings-plus-checkout-close", OnPress: closeSheet},
			},
		}
	}}
}
