package films

import (
	"time"

	"kando/apps/kando/live"
	"kando/apps/kando/locales"
	"kando/apps/kando/theme"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

// Handoff is where a paired phone last left a film of the open library, which the bar under the top bar offers to continue from here: the film, the phone's name, where it was left and when. A zero Film.Key is none to offer.
type Handoff struct {
	Film   Film
	Device string
	At     time.Duration
	When   time.Time
}

// handoffBar is the bar under the message bar that says where a phone left a film, with 从 m:ss 接着看, which opens it there, and ×, which closes the bar until a phone leaves a film again (CloseHandoff). It stays hidden while the hero under it offers the same: the film the phone left, to continue where it was left on that phone (handoffInHero).
type handoffBar struct {
	a App
	// hero is the film the hero under the bar shows, false when none shows; nil where the page has no hero (the list).
	hero func() (Film, bool)
}

// Render implements core.Node.
func (h handoffBar) Render(cx *core.Scope) core.Node {
	a := h.a
	look := live.Memo(cx, a, a.Handoff)
	shown := live.Func(a, func() bool {
		l := look()
		if l.Film.Key == "" {
			return false
		}
		if h.hero == nil {
			return true
		}
		film, ok := h.hero()
		return !ok || !handoffInHero(a, l, film)
	})
	return core.Show{When: shown, Then: func(cx *core.Scope) core.Node {
		k := theme.Of(cx)
		title := core.Text{TestID: "handoff-title", ContentFunc: func() string {
			l := look()
			return locales.FilmsHandoff(cx, l.Device, filmName(l.Film), Clock(l.At))
		}, MaxLines: 2, EllipsizeMode: core.EllipsizeTail, Style: core.Style{FontSize: 13, LineHeight: 18, FontWeight: ui.Semibold, Color: core.ColorText}}
		// Read through live.Func, so it follows time as well as the offer: the app runs the bindings again once a minute while the bar shows (phoneClockArm).
		when := core.Text{ContentFunc: live.Func(a, func() string { return locales.FilmsHandoffWhen(cx, ago(cx, look().When)) }), MaxLines: 1,
			Style: core.Style{FontSize: 11, LineHeight: 15, Color: core.ColorTextMuted}}
		text := core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), Gap: 1}, Children: []core.Node{title, when}}
		dot := core.View{Style: core.Style{Width: core.Pt(8), Height: core.Pt(8), CornerRadius: 4, FlexShrink: core.NoShrink, Background: core.ColorAccent}}
		resume := core.Dynamic(func(cx *core.Scope) core.Node {
			return ui.Button{Text: locales.FilmsHandoffResume(cx, Clock(look().At)), Size: ui.SizeSmall, TestID: "handoff-resume",
				OnPress: live.Do(a, func() {
					l := look()
					a.CloseHandoff()
					a.OpenAt(l.Film, l.At)
				})}
		})
		close := base.Button{TestID: "handoff-close", LabelFunc: func() string { return locales.FilmsCloseNotice(cx) },
			OnPress: live.On(a, func(core.PressEvent) { a.CloseHandoff() }),
			Style: core.Style{Width: core.Pt(24), Height: core.Pt(24), CornerRadius: 12, FlexShrink: core.NoShrink, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
				Cursor: core.CursorDefault, FocusVisible: ui.FocusRing(-2)},
			StyleFunc: func() core.Style { return core.Style{Hover: &core.Style{Background: k.Shade(0.06)}} },
			Children:  []core.Node{core.Text{Content: "×", Style: core.Style{FontSize: 15, Color: core.ColorTextMuted}}}}
		return core.View{
			TestID:     "films-handoff",
			LiveRegion: core.LiveRegionPolite,
			Role:       core.RoleGroup,
			LabelFunc:  func() string { l := look(); return locales.FilmsHandoff(cx, l.Device, filmName(l.Film), Clock(l.At)) },
			Style: core.Style{Direction: core.Row, MinHeight: core.Pt(52), Margin: core.Edges{Bottom: 14}, Padding: core.Edges{Top: 8, Right: 10, Bottom: 8, Left: 14}, Gap: 12,
				AlignItems: core.AlignCenter, CornerRadius: 14, BorderWidth: 0.5},
			StyleFunc: func() core.Style { return core.Style{Background: k.Panel(), BorderColor: k.Shade(0.08)} },
			Children:  []core.Node{dot, text, resume, close},
		}
	}}
}

// handoffInHero reports whether the hero, showing film, already offers what the handoff bar would: the film the phone left, its kicker naming the phone (继续观看 · 在 iPhone 上看到这里) and its button continuing from where the phone left it.
func handoffInHero(a App, h Handoff, film Film) bool {
	if film.Key != h.Film.Key || a.LeftOn(film.VideoPath) != h.Device {
		return false
	}
	at, ok := ResumeFrom(a, film)
	return ok && (at-h.At).Abs() < time.Second
}

// ago is how long before now at was, in the interface's language.
func ago(cx *core.Scope, at time.Time) string {
	d := time.Since(at)
	switch {
	case d < time.Minute:
		return locales.PhoneSyncAgoNow(cx)
	case d < time.Hour:
		return locales.PhoneSyncAgoMinutes(cx, int(d/time.Minute))
	case d < 24*time.Hour:
		return locales.PhoneSyncAgoHours(cx, int(d/time.Hour))
	}
	return locales.PhoneSyncAgoDays(cx, int(d/(24*time.Hour)))
}
