package subscribe

import (
	"strings"

	"kando/apps/kando/locales"

	"github.com/nsgo-dev/nsgo/base"
	ns "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

// Pick is a channel the subscribe dialog recommends: its name, as its site shows it, and the link the dialog reads when it is chosen.
type Pick struct {
	Name, Link string
}

// Picks are the channels recommended for learning one language, which the dialog names in the interface's language.
type Picks struct {
	Language func(cx *ns.Scope) string
	Channels []Pick
}

// Recommended are the channels the subscribe dialog offers before a link is typed, a few for each language: native speakers talking clearly, with subtitles, that put out new videos often.
var Recommended = []Picks{
	{locales.SettingsLanguageEnglish, []Pick{
		{"TED", "https://www.youtube.com/@TED"},
		{"BBC Learning English", "https://www.youtube.com/@bbclearningenglish"},
		{"Kurzgesagt – In a Nutshell", "https://www.youtube.com/@kurzgesagt"},
		{"CNN 10", "https://www.youtube.com/@CNN10"},
	}},
	{locales.SettingsLanguageJapanese, []Pick{
		{"日本語の森", "https://www.youtube.com/@nihongonomori2013"},
		{"YUYU NIHONGO", "https://www.youtube.com/@YuYuNihongo"},
		{"Japanese with Shun", "https://www.youtube.com/@JapanesewithShun"},
		{"ANNnewsCH", "https://www.youtube.com/@ANNnewsCH"},
	}},
	{locales.SettingsLanguageKorean, []Pick{
		{"Talk To Me In Korean", "https://www.youtube.com/@talktomeinkorean"},
		{"Korean Unnie 한국언니", "https://www.youtube.com/@KoreanUnnie"},
		{"YTN", "https://www.youtube.com/@ytnnews24"},
	}},
	{locales.SettingsLanguageSimplifiedChinese, []Pick{
		{"Mandarin Corner", "https://www.youtube.com/@MandarinCorner2"},
	}},
	{locales.SettingsLanguageSpanish, []Pick{
		{"Dreaming Spanish", "https://www.youtube.com/@DreamingSpanish"},
		{"Easy Spanish", "https://www.youtube.com/@EasySpanish"},
	}},
	{locales.SettingsLanguageFrench, []Pick{
		{"innerFrench", "https://www.youtube.com/@innerFrench"},
		{"Easy French", "https://www.youtube.com/@EasyFrench"},
	}},
	{locales.SettingsLanguageGerman, []Pick{
		{"Easy German", "https://www.youtube.com/@EasyGerman"},
	}},
}

// recommended is the dialog's list of Recommended under the link field: the languages as tabs, and the chosen language's channels, each of which, pressed, is read as if its link had been typed (OnLink, OnSubmit).
func (d Ask) recommended(cx *ns.Scope) ns.Node {
	colors := ui.ColorsOf(cx)
	chosen := ns.NewSignal(cx, 0)
	options := make([]ui.Option[int], len(Recommended))
	for i, p := range Recommended {
		options[i] = ui.Option[int]{Value: i, LabelFunc: func() string { return p.Language(cx) }}
	}
	tabs := ui.Tabs[int]{TestID: "subscribe-recommended-language", LabelFunc: func() string { return locales.SubscribeAddRecommended(cx) }, Size: ui.SizeSmall,
		Options: options, Value: chosen.Get, OnChange: chosen.Set}
	list := ns.Dynamic(func(cx *ns.Scope) ns.Node {
		picks := Recommended[chosen.Get()].Channels
		rows := make([]ns.Node, len(picks))
		for i, p := range picks {
			rows[i] = base.Button{TestID: "subscribe-recommended-" + p.Link[strings.LastIndex(p.Link, "@")+1:], Label: p.Name,
				OnPress: func(ns.PressEvent) { d.OnLink(p.Link); d.OnSubmit() }, Disabled: d.Reading,
				Style: ns.Style{Direction: ns.Row, AlignItems: ns.AlignCenter, JustifyContent: ns.JustifySpaceBetween, Gap: 8, Padding: ns.Symmetric(7, 10), CornerRadius: 8, Cursor: ns.CursorDefault,
					FocusVisible: ui.FocusRing(2), Disabled: &ns.Style{Opacity: ns.Alpha(0.45)}},
				StyleFunc: func() ns.Style { return ns.Style{Hover: &ns.Style{Background: colors.Text().Faded(0.05)}} },
				Children: []ns.Node{
					ns.Text{Content: p.Name, MaxLines: 1, PointerEvents: ns.PointerEventsNone, Style: ns.Style{FontSize: 13, LineHeight: 18, FontWeight: ui.Semibold, FlexShrink: ns.Shrink(1), MinWidth: ns.Pt(0), Color: ns.ColorText}},
					ns.Text{Content: strings.TrimPrefix(p.Link, "https://www."), MaxLines: 1, PointerEvents: ns.PointerEventsNone, Style: ns.Style{FontSize: 12, LineHeight: 17, FlexShrink: ns.Shrink(1), MinWidth: ns.Pt(0), Color: ns.ColorTextMuted}},
				}}
		}
		return ns.View{TestID: "subscribe-recommended", Style: ns.Style{Gap: 2, AlignItems: ns.AlignStretch}, Children: rows}
	})
	return ns.View{Style: ns.Style{Gap: 8, AlignItems: ns.AlignStretch, Padding: ns.Edges{Top: 6}}, Children: []ns.Node{
		ns.Text{ContentFunc: func() string { return locales.SubscribeAddRecommended(cx) }, Style: ns.Style{FontSize: 12, LineHeight: 17, FontWeight: ui.Semibold, Color: ns.ColorTextMuted}},
		tabs, list,
	}}
}
