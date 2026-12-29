package category

import (
	"slices"
	"strconv"

	"kando/apps/kando/live"
	"kando/apps/kando/locales"
	"kando/apps/kando/theme"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

// List is the sidebar's 分类 section: its title with the + button that names a new category, then 全部, a row for each category with how many films it holds, and 未分类 while the library has a category. Choosing a row shows the library page's films in it, among those of the source, the language, the watch state and the search chosen, as all apply. A category's row has a menu to rename it or delete it. While the library has no category, a line says what categories are for. It shows while the open library holds done films. The sidebar (package sidebar) places it under the watch states.
type List struct{ App App }

// Render implements core.Node.
func (l List) Render(cx *core.Scope) core.Node {
	a := l.App
	rows := core.NewMemoFunc(cx, live.Func(a, a.CategoryRows), slices.Equal[[]Row])
	current := live.Func(a, a.CategoryFilter)
	add := ui.IconButton{Icon: lucide.Plus, LabelFunc: func() string { return locales.CategoryNew(cx) }, Size: 22, TestID: "category-add", OnPress: live.Do(a, func() { a.AskNewCategory() }), Style: core.Style{FlexShrink: core.NoShrink}}
	empty := core.Text{TestID: "category-empty", ContentFunc: func() string { return locales.CategoryEmpty(cx) }, Style: core.Style{FontSize: 11, LineHeight: 16, Padding: core.Edges{Top: 2, Right: 10, Left: 10}, Color: core.ColorTextMuted}}
	return core.Show{When: live.Func(a, a.CategoriesShown), Then: func(cx *core.Scope) core.Node {
		return core.View{
			// The list takes the room its rows need and scrolls when the sidebar is too short for it.
			Style: core.Style{FlexShrink: core.Shrink(1), MinHeight: core.Pt(0), Padding: core.Symmetric(0, 8)},
			Children: []core.Node{ui.Sidebar{
				TestID: "sidebar-categories",
				SectionsFunc: func() []ui.SidebarSection {
					list := rows.Get()
					all := locales.CategoryAll(cx)
					items := []ui.SidebarItem{{ID: All, Text: all, TestID: "category-" + All, Content: core.Dynamic(func(cx *core.Scope) core.Node { return rowContent(Row{ID: All, Name: locales.CategoryAll(cx)}, false) })}}
					for _, r := range list {
						item := ui.SidebarItem{ID: r.ID, Text: rowName(cx, r), TestID: "category-" + r.ID, Content: core.Dynamic(func(*core.Scope) core.Node {
							// ui.Sidebar keeps the content an item had when its ID first showed, so the content follows its row itself.
							list := rows.Get()
							at := slices.IndexFunc(list, func(o Row) bool { return o.ID == r.ID })
							if at < 0 {
								return nil
							}
							return rowContent(list[at], true)
						})}
						if r.ID != None {
							item.Menu = rowMenu(cx, a, r.ID)
						}
						items = append(items, item)
					}
					section := ui.SidebarSection{Title: locales.CategorySection(cx), Items: items, Actions: add}
					if len(list) == 0 {
						section.Note = empty
					}
					return []ui.SidebarSection{section}
				},
				Selected: current,
				OnSelect: live.On(a, func(id string) {
					if id != current() {
						a.SetCategoryFilter(id)
					}
				}),
			}},
		}
	}}
}

// rowName is a row's accessible name: its name, with how many films it holds, which the row draws as a number.
func rowName(cx *core.Scope, r Row) string {
	if r.ID == All {
		return r.Name
	}
	return locales.CategoryRowCount(cx, r.Name, r.Count)
}

// rowContent is a row's mark, name and, when counted, how many films it holds: a stack of tags for 全部, a tag for a category and a dashed circle for 未分类.
func rowContent(r Row, counted bool) core.Node {
	icon := lucide.Tag
	switch r.ID {
	case All:
		icon = lucide.Tags
	case None:
		icon = lucide.CircleDashed
	}
	name := core.Text{Content: r.Name, Style: core.Style{FontSize: 13, FontWeight: ui.Regular, Color: core.ColorText}}
	name.MaxLines, name.Style.FlexGrow, name.Style.FlexShrink = 1, 1, core.Shrink(1)
	children := []core.Node{core.Icon{SVGFunc: icon, Style: core.Style{Width: core.Pt(16), Height: core.Pt(16), Color: theme.ColorGlyph}}, name}
	if counted {
		count := core.Text{Content: strconv.Itoa(r.Count), Style: core.Style{FontSize: 12, FontWeight: ui.Regular, Color: core.ColorTextMuted, FontVariant: core.FontTabularNums}}
		count.TestID, count.Style.FlexShrink = "category-count-"+r.ID, core.NoShrink
		children = append(children, count)
	}
	return core.Group(children)
}

// rowMenu is a category row's menu: 重命名… and 删除分类…. ui.Sidebar keeps the menu a row first had, so its words are bound to follow the interface language.
func rowMenu(cx *core.Scope, a App, id string) []core.Node {
	return []core.Node{
		ui.MenuItem{TextFunc: func() string { return locales.CategoryRename(cx) }, TestID: "category-rename-" + id, OnSelect: live.Do(a, func() { a.AskRenameCategory(id) })},
		ui.MenuItem{TextFunc: func() string { return locales.CategoryDelete(cx) }, Variant: ui.MenuItemDanger, TestID: "category-delete-" + id, OnSelect: live.Do(a, func() { a.AskDeleteCategory(id) })},
	}
}
