package subscribe

import (
	"slices"
	"strconv"

	"kando/apps/kando/live"
	"kando/apps/kando/locales"
	"kando/apps/kando/theme"
	"kando/packages/core"

	ns "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

// List is the sidebar's 订阅 section: its title with the + button that opens the dialog a link is pasted in, then a row for each subscription of the open library, its site's mark, its name and, at its end, an orange ! when its site renamed or deleted it, how many new videos wait for the user, or that it is being checked. Choosing a row shows the subscription's page. While there is none, a line says how to subscribe. The sidebar (package sidebar) places it under its other lists.
type List struct{ App App }

// Render implements ns.Node.
func (l List) Render(cx *ns.Scope) ns.Node {
	a := l.App
	rows := ns.NewMemoFunc(cx, live.Func(a, a.Subscriptions), slices.Equal[[]Item])
	add := ui.IconButton{Icon: lucide.Plus, LabelFunc: func() string { return locales.SubscribeAddButton(cx) }, Tooltip: func() string { return locales.SubscribeAddTooltip(cx) }, Size: 22, TestID: "subscribe-add", OnPress: live.Do(a, a.AskSubscription), Style: ns.Style{FlexShrink: ns.NoShrink}}
	empty := ns.Text{TestID: "subscribe-empty", ContentFunc: func() string { return locales.SubscribeEmpty(cx) }, Style: ns.Style{FontSize: 11, LineHeight: 16, Padding: ns.Edges{Top: 2, Right: 10, Left: 10}, Color: ns.ColorTextMuted}}
	return ui.Sidebar{
		TestID: "sidebar-subscriptions",
		SectionsFunc: func() []ui.SidebarSection {
			list := rows.Get()
			items := make([]ui.SidebarItem, len(list))
			for i, it := range list {
				items[i] = ui.SidebarItem{ID: it.ID, Text: rowName(cx, it), TestID: "subscription-" + it.ID, Content: ns.Dynamic(func(cx *ns.Scope) ns.Node {
					// ui.Sidebar keeps the content an item had when its ID first showed, so the content follows its subscription itself.
					list := rows.Get()
					at := slices.IndexFunc(list, func(o Item) bool { return o.ID == it.ID })
					if at < 0 {
						return nil
					}
					return rowContent(cx, list[at])
				})}
			}
			section := ui.SidebarSection{Title: locales.SubscribeSection(cx), Items: items, Actions: add}
			if len(list) == 0 {
				section.Note = empty
			}
			return []ui.SidebarSection{section}
		},
		Selected: live.Func(a, a.SubscriptionShown),
		OnSelect: live.On(a, func(id string) {
			if id != a.SubscriptionShown() {
				a.ShowSubscription(id)
			}
		}),
	}
}

// rowName is a row's accessible name: the subscription's name, with how many new videos wait, which the row draws as a number.
func rowName(cx *ns.Scope, it Item) string {
	if it.Waiting > 0 && it.Warn == WarnNone {
		return locales.SubscribeRowNew(cx, it.Name, it.Waiting)
	}
	return it.Name
}

// rowContent is a row's mark, name and what is at its end: the warning, the new videos' count or 检查中…, one of them, in that order of weight. A paused subscription's name is faded.
func rowContent(cx *ns.Scope, it Item) ns.Node {
	colors, k := ui.ColorsOf(cx), theme.Of(cx)
	name := ns.Text{Content: it.Name, Style: ns.Style{FontSize: 13, FontWeight: ui.Regular, Color: ns.ColorText}}
	name.MaxLines, name.Style.FlexGrow, name.Style.FlexShrink = 1, 1, ns.Shrink(1)
	if it.Paused {
		name.Style.Color = ns.ColorTextMuted
	}
	children := []ns.Node{Mark(it.Platform, 18), name}
	switch {
	case it.Warn != WarnNone:
		tip := locales.SubscribeWarnRenamed(cx)
		if it.Warn == WarnGone {
			tip = locales.SubscribeWarnGone(cx)
		}
		bang := ns.Text{Content: "!", Label: tip, TestID: "subscription-warn-" + it.ID, MaxLines: 1,
			Style:     ns.Style{Width: ns.Pt(16), Height: ns.Pt(16), CornerRadius: 8, FontSize: 11, LineHeight: 16, FontWeight: ui.Bold, TextAlign: ns.TextAlignCenter, FlexShrink: ns.NoShrink},
			StyleFunc: func() ns.Style { return ns.Style{Background: k.WarnMark(), Color: colors.OnAccent()} }}
		children = append(children, ui.Tooltip{Text: tip, Trigger: bang, Style: ns.Style{FlexShrink: ns.NoShrink}})
	case it.Checking:
		children = append(children, ns.Text{Content: locales.SubscribeChecking(cx), MaxLines: 1, Style: ns.Style{FontSize: 11, FlexShrink: ns.NoShrink, Color: ns.ColorTextMuted}})
	case it.Waiting > 0:
		count := ns.Text{Content: strconv.Itoa(it.Waiting), TestID: "subscription-waiting-" + it.ID, MaxLines: 1,
			Style:     ns.Style{FontSize: 10, LineHeight: 16, FontWeight: ui.Bold, Padding: ns.Symmetric(0, 6), CornerRadius: 8, FlexShrink: ns.NoShrink, FontVariant: ns.FontTabularNums},
			StyleFunc: func() ns.Style { return ns.Style{Background: colors.AccentFill(), Color: colors.OnAccent()} }}
		children = append(children, count)
	}
	return ns.Group(children)
}

// Mark is a site's mark, size points square: YouTube's red with a ▶, bilibili's blue with a B, any other site's grey with a ◎, the white glyph on the site's own color (theme's source marks) as the sidebar of the design draws them.
func Mark(platform core.Platform, size ns.Points) ns.Node {
	glyph, fill := siteMark(platform)
	return ns.View{Role: ns.RoleNone, Style: ns.Style{Width: ns.Pt(size), Height: ns.Pt(size), CornerRadius: size * 5 / 18, Background: fill, AlignItems: ns.AlignCenter, JustifyContent: ns.JustifyCenter, FlexShrink: ns.NoShrink},
		Children: []ns.Node{ns.Text{Content: glyph, Role: ns.RoleNone, MaxLines: 1, Style: ns.Style{FontSize: size * 10 / 18, FontWeight: ui.Bold, Color: ns.RGB(0xFFFFFF)}}}}
}

// Thumb is a site's mark as wide as width and as high as height, as the design's card draws a list it has no picture of.
func Thumb(platform core.Platform, width, height ns.Points) ns.Node {
	glyph, fill := siteMark(platform)
	return ns.View{Role: ns.RoleNone, Style: ns.Style{Width: ns.Pt(width), Height: ns.Pt(height), CornerRadius: 10, Background: fill, AlignItems: ns.AlignCenter, JustifyContent: ns.JustifyCenter, FlexShrink: ns.NoShrink},
		Children: []ns.Node{ns.Text{Content: glyph, Role: ns.RoleNone, MaxLines: 1, Style: ns.Style{FontSize: 18, FontWeight: ui.Bold, Color: ns.RGB(0xFFFFFF)}}}}
}

// SiteBadge is text on the site's own color, as the design tags a list with its site and kind.
func SiteBadge(text string, platform core.Platform) ns.Node {
	_, fill := siteMark(platform)
	return ns.Text{Content: text, MaxLines: 1, Role: ns.RoleNone,
		Style: ns.Style{FontSize: 10, LineHeight: 17, FontWeight: ui.Bold, Padding: ns.Symmetric(0, 7), CornerRadius: 7, Background: fill, Color: ns.RGB(0xFFFFFF), FlexShrink: ns.NoShrink}}
}

// siteMark is a site's glyph and color: YouTube's ▶ on its red, bilibili's B on its blue, ◎ on grey for any other.
func siteMark(platform core.Platform) (string, ns.Color) {
	switch platform {
	case core.PlatformYouTube:
		return "▶", theme.SourceYouTube
	case core.PlatformBilibili:
		return "B", theme.SourceBilibili
	}
	return "◎", theme.SourceLocal
}
