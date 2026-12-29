package sourcebrowser

import (
	"slices"

	"kando/apps/kando/live"
	"kando/apps/kando/locales"
	"kando/apps/kando/theme"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

// SidebarList is the sidebar's 媒体来源 section: its title with the + button that adds a source (AddMediaBrowseSource), then a row for each source added, its name, which shows its folders on the 媒体来源 page. While there is none, a line says what a source is. The sidebar (package sidebar) places it under the library's sources.
type SidebarList struct{ App App }

// Render implements core.Node.
func (l SidebarList) Render(cx *core.Scope) core.Node {
	a := l.App
	list := core.NewMemoFunc(cx, live.Func(a, a.MediaBrowseSources), slices.Equal[[]Source])
	add := ui.IconButton{Icon: lucide.Plus, LabelFunc: func() string { return locales.MediaSourceAddSource(cx) }, Size: 22, TestID: "media-sources-sidebar-add", OnPress: live.Do(a, a.AddMediaBrowseSource), Style: core.Style{FlexShrink: core.NoShrink}}
	empty := core.Text{TestID: "media-sources-sidebar-empty", ContentFunc: func() string { return locales.MediaSourceSidebarEmpty(cx) }, Style: core.Style{FontSize: 11, LineHeight: 16, Padding: core.Edges{Top: 2, Right: 10, Left: 10}, Color: core.ColorTextMuted}}
	return ui.Sidebar{
		TestID: "sidebar-media-sources",
		SectionsFunc: func() []ui.SidebarSection {
			sources := list.Get()
			items := make([]ui.SidebarItem, len(sources))
			for i, s := range sources {
				// ui.Sidebar keeps the content an item had when its ID first showed, so the name is bound to follow the source's.
				name := core.Text{ContentFunc: func() string {
					list := list.Get()
					if at := slices.IndexFunc(list, func(o Source) bool { return o.ID == s.ID }); at >= 0 {
						return list[at].Name
					}
					return s.Name
				}, Style: core.Style{FontSize: 13, FontWeight: ui.Regular, Color: core.ColorText}}
				name.MaxLines, name.Style.FlexGrow, name.Style.FlexShrink = 1, 1, core.Shrink(1)
				items[i] = ui.SidebarItem{ID: s.ID, Text: s.Name, TestID: "media-sources-source-" + s.ID, Content: core.Group{core.Icon{SVG: lucide.Server(), Style: core.Style{Width: core.Pt(16), Height: core.Pt(16), Color: theme.ColorGlyph}}, name}}
			}
			section := ui.SidebarSection{Title: locales.MediaSourceSidebar(cx), Items: items, Actions: add}
			if len(sources) == 0 {
				section.Note = empty
			}
			return []ui.SidebarSection{section}
		},
		Selected: live.Func(a, a.MediaBrowseSidebarSource),
		OnSelect: live.On(a, func(id string) {
			if id != a.MediaBrowseSidebarSource() {
				a.ShowMediaBrowseSource(id)
			}
		}),
	}
}
