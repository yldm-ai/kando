package lock

import (
	"kando/apps/kando/locales"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	nsdesktop "github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

// Screen covers the whole window while Shown returns true, in place of a locked library: a lock, the library's name, its password field, and a way to another library. Its button, or Return in the field, runs OnUnlock with what was typed and empties the field; it is disabled while Look is Busy or the field is empty. Others are the items of the menu its second button opens, the other libraries and the ways to make or open one, built as it opens. Neither Escape nor a press on it closes it: only unlocking or opening another library does.
type Screen struct {
	Shown    func() bool
	Look     func() Look
	OnUnlock func(password string)
	Others   func() []nsdesktop.MenuItem
}

// Render implements core.Node.
func (s Screen) Render(cx *core.Scope) core.Node {
	look := core.NewMemo(cx, s.Look)
	name := core.NewMemo(cx, func() string { return look.Get().Name })
	return core.Show{When: s.Shown, Then: func(cx *core.Scope) core.Node {
		// The screen is built again for another library, which empties the field; the words follow the language through their bindings.
		return core.Dynamic(func(cx *core.Scope) core.Node {
			n := name.Get()
			screenTitle := func() string { return locales.LockScreenTitle(cx, n) }
			f := newForm(cx, Unlock)
			unlock := func() {
				if look.Get().Busy || !f.filled() {
					return
				}
				password, _, _ := f.take()
				if s.OnUnlock != nil {
					s.OnUnlock(password)
				}
			}
			// place is the row around the second button, which ui.Button takes no Ref for, so the menu opens under it.
			place := &core.Ref{}
			others := func() {
				if s.Others == nil {
					return
				}
				at := core.Point{}
				if b, ok := place.Bounds(); ok {
					at = core.Point{X: b.Origin.X, Y: b.Origin.Y + b.Size.Height + 4}
				}
				nsdesktop.PopupMenu(cx, s.Others(), at, nil)
			}
			heading := core.Text{ContentFunc: screenTitle, Role: core.RoleHeader, TestID: "lock-screen-title", MaxLines: 2,
				Style: ui.TypeTitle.Merge(core.Style{TextAlign: core.TextAlignCenter, Color: core.ColorText})}
			field := core.View{Style: core.Style{AlignSelf: core.AlignStretch}, Children: f.fields(unlock)}
			unlockButton := ui.Button{TextFunc: func() string { return locales.LockUnlockButton(cx) }, TestID: "lock-screen-unlock", Disabled: func() bool { return look.Get().Busy || !f.filled() }, OnPress: unlock}
			otherButton := core.View{Ref: place, Children: []core.Node{
				ui.Button{TextFunc: func() string { return locales.LockScreenOthers(cx) }, Variant: ui.ButtonGhost, TestID: "lock-screen-others", OnPress: others},
			}}
			// The band under the title bar still moves the window, as the window's own does.
			band := core.View{Desktop: core.DesktopViewProps{WindowDrag: core.WindowDragOn}, PointerEvents: core.PointerEventsBoxOnly,
				Style: core.Style{Position: core.Absolute, Top: core.Pt(0), Left: core.Pt(0), Right: core.Pt(0), Height: core.Pt(40)}}
			return base.Dialog{
				TestID:                 "lock-screen",
				LabelFunc:              screenTitle,
				Open:                   func() bool { return true },
				NoCloseOnEscape:        true,
				NoCloseOnBackdropPress: true,
				BackdropStyleFunc:      func() core.Style { return core.Style{Background: core.ColorBackground} },
				PopupStyle:             core.Style{Width: core.Pt(300), AlignItems: core.AlignCenter, Gap: 14},
				Before:                 []core.Node{band},
				Children: []core.Node{
					core.Icon{SVG: lucide.LockKeyhole(), Style: core.Style{Width: core.Pt(40), Height: core.Pt(40), Color: core.ColorTextMuted}},
					heading,
					field,
					problemLine(cx, look.Get),
					unlockButton,
					otherButton,
				},
			}
		})
	}}
}
