package settings

import (
	"maps"
	"slices"

	"kando/apps/kando/account"
	"kando/apps/kando/live"
	"kando/apps/kando/locales"
	"kando/apps/kando/settings/form"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

// MediaSourcesApp is what 设置 › 媒体来源 reads and does: the NAS shares and servers Kando browses and imports films from (docs/media-sources.md), the dialog that adds or edits one and the confirmation that removes one. Like PluginsApp it is an App of its own, which the window is given (Window.MediaSources), so App does not grow. What it says is in the interface's language.
type MediaSourcesApp interface {
	live.State

	// MediaSources are the sources added, in the order they were.
	MediaSources() []MediaSource
	// MediaSourceStatus is how the last Test of the source id went; id "" is the dialog's draft.
	MediaSourceStatus(id string) MediaSourceStatus
	// TestMediaSource connects to the source id, or with id "" to the dialog's draft, off the engine's goroutine, lists its root and reports in MediaSourceStatus.
	TestMediaSource(id string)
	AddMediaSource()
	EditMediaSource(id string)
	// AskRemoveMediaSource asks whether to remove the source id (MediaSourceRemoving).
	AskRemoveMediaSource(id string)
	// BrowseMediaSource closes the settings and shows the source id on the 媒体来源 page, where its videos are imported.
	BrowseMediaSource(id string)

	// MediaSourceEditing is whether the dialog is open, MediaSourceIsNew whether it adds a source rather than edits one.
	MediaSourceEditing() bool
	MediaSourceIsNew() bool
	// MediaSourceKinds are the kinds of source the dialog's drop-down offers: the built-in ones, the plugins', then Kando's official plugins that add one while they are not on, which MediaSourceOffer names once chosen.
	MediaSourceKinds() []MediaSourceKind
	// MediaSourceOffer is the official plugin the draft's kind offers to install or turn on, its Name "" for a kind of source; InstallMediaSourceOffer installs it, through the install confirmation, or turns it on, then opens the dialog again on its kind.
	MediaSourceOffer() MediaSourceOffer
	InstallMediaSourceOffer()
	// MediaSourceDraft is the dialog's source as typed, which its fields change in place; SetMediaSourceKind chooses another kind for it.
	MediaSourceDraft() *MediaSourceDraft
	SetMediaSourceKind(kind string)
	// MediaSourceFields are the fields the draft's kind asks for, in its order.
	MediaSourceFields() []MediaSourceField
	// MediaSourceWarnings are what the dialog says under the fields about the draft's kind and settings, as SMB's: it cannot prove which server it reached.
	MediaSourceWarnings() []string
	// MediaSourceSignIn is the sign-in the draft's kind offers, as Plex's, which fills its address and token; StartMediaSourceSignIn opens it in the browser and waits for the person, starting over if one was waiting; ChooseMediaSourceSignInServer fills the draft with another server of the account signed in to.
	MediaSourceSignIn() MediaSourceSignIn
	StartMediaSourceSignIn()
	ChooseMediaSourceSignInServer(id string)
	// MediaSourceProblem is what kept Save from saving the draft, "" when nothing did or Save was not pressed yet; MediaSourceSaving is whether Save is keeping its secrets in the system's secure store.
	MediaSourceProblem() string
	MediaSourceSaving() bool
	SaveMediaSource()
	CloseMediaSource()

	// MediaSourceHostKey is the fingerprint of the server's key the draft trusts, "" before the first Test asked about it.
	MediaSourceHostKey() string
	// MediaSourceAlert is the question a Test asks about a server's key, or about the certificate of a plugin's source's server the system does not trust (Certificate), of the draft or of a source saved, Kind account.AlertNone when none is open; AnswerMediaSourceAlert answers it: yes trusts or replaces the key or certificate and tests again, no leaves the source as it was.
	MediaSourceAlert() account.Alert
	AnswerMediaSourceAlert(yes bool)

	// MediaSourceRemoving is the confirmation open of removing a source, Open false when none is.
	MediaSourceRemoving() MediaSourceRemoval
	// AnswerRemoveMediaSource answers it: yes removes the source and forgets its secrets; no leaves it.
	AnswerRemoveMediaSource(yes bool)
}

// MediaSource is a source as the page lists it: its name, and its kind and where it is (Summary), as "SMB · nas.local/media".
type MediaSource struct {
	ID, Name, Summary string
}

// MediaSourceStatus is how the last Test of a source went: running, connected, or not, with what to say, as the shares a server without a share offers or why the connection failed. The zero status is no test yet.
type MediaSourceStatus struct {
	Busy, OK bool
	Text     string
}

// MediaSourceKind is a kind of source the dialog offers: its ID and its name.
type MediaSourceKind struct {
	ID, Title string
}

// MediaSourceOffer is an official plugin the dialog offers in place of a kind's fields: its name, and whether it is installed already, only off, which turning it on is enough for.
type MediaSourceOffer struct {
	Name      string
	Installed bool
}

// MediaSourceDraft is a source as its dialog edits it: its name, its kind's ID and the values of its fields by key, each as typed, a switch's as "true" or "".
type MediaSourceDraft struct {
	Name   string
	Kind   string
	Values map[string]string
}

// Equal reports whether d and o hold the same, as a memo of the draft tells a change.
func (d MediaSourceDraft) Equal(o MediaSourceDraft) bool {
	return d.Name == o.Name && d.Kind == o.Kind && maps.Equal(d.Values, o.Values)
}

// MediaSourceField is a field of the draft's kind as the dialog draws it: its key, its type (mediasource.FieldType's values: text, number, secret, bool, hostKey), its label, the line under it and what an empty field shows; Multiline is a field of several lines, as a private key, shown as typed in a small monospaced face. A hostKey field is not typed in: it shows MediaSourceHostKey, or Placeholder before a key is trusted, with Hint under it once one is.
type MediaSourceField struct {
	Key, Type, Title, Hint, Placeholder string
	Multiline                           bool
}

// MediaSourceSignIn is the sign-in a kind offers in its dialog: Offered when it does; Busy while it waits for the person to sign in in the browser; Text what to say of it, Failed when that is why it did not work; the servers of the account signed in to and the one the draft was filled with (Server).
type MediaSourceSignIn struct {
	Offered, Busy, Failed bool
	Text                  string
	Servers               []MediaSourceKind
	Server                string
}

// MediaSourceRemoval is the confirmation of removing the source Name: Linked is how many films were indexed from it rather than copied, which keep only their subtitles once it goes.
type MediaSourceRemoval struct {
	Open   bool
	Name   string
	Linked int
}

// MediaSources is the 媒体来源 page: the sources, the dialog and the confirmation it opens over the settings window.
type MediaSources struct{ App MediaSourcesApp }

// Render implements core.Node.
func (p MediaSources) Render(cx *core.Scope) core.Node {
	a := p.App
	return form.Page(
		form.Label(locales.SettingsSourcesLabel(cx), 6),
		form.Card(mediaSourceRows(cx, a), mediaSourceAddRow{a}),
		form.Note(func() string { return locales.SettingsSourcesNote(cx) }, 0),
		mediaSourceDialog{a},
		mediaSourceRemove{a},
		account.HostKeyAlert{State: a, Alert: a.MediaSourceAlert, Answer: a.AnswerMediaSourceAlert, TestID: "media-source"},
	)
}

// mediaSourceRows are the card's rows, one per source: its name over its kind and place, Browse, which shows it on the 媒体来源 page, Test, Edit and Remove, and under them how the last Test went.
func mediaSourceRows(cx *core.Scope, a MediaSourcesApp) core.Node {
	list := core.NewMemoFunc(cx, live.Func(a, a.MediaSources), slices.Equal[[]MediaSource])
	return core.Each(list.Get, func(s MediaSource) string { return s.ID }, func(cx *core.Scope, s func() MediaSource, index func() int) core.Node {
		id := s().ID
		status := core.NewMemo(cx, live.Func(a, func() MediaSourceStatus { return a.MediaSourceStatus(id) }))
		buttons := []core.Node{
			form.Button{TestID: "media-source-browse-" + id, Label: locales.SettingsSourcesBrowseLabel(cx, s().Name), Text: locales.SettingsSourcesBrowse(cx),
				OnPress: live.Do(a, func() { a.BrowseMediaSource(id) })},
			form.Button{TestID: "media-source-test-" + id, Label: locales.AccountLocationTestLabel(cx, s().Name), Text: locales.AccountLocationTest(cx),
				Disabled: func() bool { return status.Get().Busy }, OnPress: live.Do(a, func() { a.TestMediaSource(id) })},
			form.Button{TestID: "media-source-edit-" + id, Label: locales.AccountLocationEditLabel(cx, s().Name), Text: locales.AccountLocationEdit(cx),
				OnPress: live.Do(a, func() { a.EditMediaSource(id) })},
			form.Button{TestID: "media-source-remove-" + id, Label: locales.AccountLocationRemoveLabel(cx, s().Name), Text: locales.AccountLocationRemove(cx),
				OnPress: live.Do(a, func() { a.AskRemoveMediaSource(id) })},
		}
		return core.View{TestID: "media-source-" + id, Style: core.Style{FlexShrink: core.NoShrink, AlignItems: core.AlignStretch}, Children: []core.Node{
			core.Show{When: func() bool { return index() > 0 }, Then: func(*core.Scope) core.Node { return form.Separator(true) }},
			core.View{Style: core.Style{Direction: core.Row, FlexShrink: core.NoShrink, MinHeight: core.Pt(46), Padding: core.Symmetric(6, 14), Gap: 10, AlignItems: core.AlignCenter},
				Role: core.RoleGroup, LabelFunc: func() string { return s().Name },
				Children: []core.Node{
					mediaSourceTitles(cx, func() string { return s().Name }, func() string { return s().Summary }),
					core.View{Style: core.Style{Direction: core.Row, FlexShrink: core.NoShrink, AlignItems: core.AlignCenter, Gap: 8}, Children: buttons},
				}},
			mediaSourceStatusLine(cx, "media-source-status-"+id, status.Get, core.Edges{Right: 14, Bottom: 8, Left: 14}),
		}}
	})
}

// mediaSourceTitles is a row's title over its subtitle, both of which change with the app's state, taking the room the row leaves.
func mediaSourceTitles(cx *core.Scope, title, subtitle func() string) core.Node {
	return core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)}, Children: []core.Node{
		core.Text{ContentFunc: title, MaxLines: 1, Style: core.Style{FontSize: 13, LineHeight: 18, Color: core.ColorText}},
		core.Text{ContentFunc: subtitle, MaxLines: 1, EllipsizeMode: core.EllipsizeMiddle, Style: core.Style{FontSize: 11, LineHeight: 16, Color: core.ColorTextMuted}},
	}}
}

// mediaSourceStatusLine is how a Test went, under its row or in the dialog: muted while it runs, the accent once connected, the danger color when it failed; nothing before the first Test.
func mediaSourceStatusLine(cx *core.Scope, test string, status func() MediaSourceStatus, pad core.Edges) core.Node {
	colors := ui.ColorsOf(cx)
	text := func() string {
		if s := status(); s.Busy {
			return locales.AccountLocationTesting(cx)
		}
		return status().Text
	}
	color := func() core.Color {
		switch s := status(); {
		case s.Busy:
			return colors.Muted()
		case s.OK:
			return colors.Accent()
		default:
			return colors.Danger()
		}
	}
	return core.Show{When: func() bool { return text() != "" }, Then: func(*core.Scope) core.Node {
		return core.Text{TestID: test, ContentFunc: text, Selectable: core.SelectableOn, Style: core.Style{FontSize: 11, LineHeight: 15, Padding: pad},
			StyleFunc: func() core.Style { return core.Style{Color: color()} }}
	}}
}

// mediaSourceAddRow is the card's last row: that there is no source yet while there is none, and 添加… at its end.
type mediaSourceAddRow struct{ a MediaSourcesApp }

// Render implements core.Node.
func (r mediaSourceAddRow) Render(cx *core.Scope) core.Node {
	a := r.a
	empty := live.Memo(cx, a, func() bool { return len(a.MediaSources()) == 0 })
	add := form.Button{TestID: "media-source-add", Text: locales.SettingsSourcesAdd(cx), OnPress: live.Do(a, a.AddMediaSource)}
	said := core.Text{TestID: "media-sources-empty", ContentFunc: func() string {
		if empty() {
			return locales.SettingsSourcesEmpty(cx)
		}
		return ""
	}, Style: core.Style{FontSize: 13, LineHeight: 18, FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), Color: core.ColorText}}
	return core.Group{
		core.Show{When: func() bool { return !empty() }, Then: func(*core.Scope) core.Node { return form.Separator(true) }},
		core.View{Style: core.Style{Direction: core.Row, FlexShrink: core.NoShrink, MinHeight: core.Pt(40), Padding: core.Symmetric(6, 14), Gap: 10, AlignItems: core.AlignCenter},
			Children: []core.Node{said, add}},
	}
}

// mediaSourceDialogWidth is the dialog's width, room for a label beside a field.
const mediaSourceDialogWidth core.Points = 560

// mediaSourceDialog edits the draft of a source: its name and kind and the fields its kind asks for, built again when another kind is chosen, which scroll, and under them what to know about it, which stays in sight; Test tries the draft as it is, Save keeps it.
type mediaSourceDialog struct{ a MediaSourcesApp }

// Render implements core.Node.
func (d mediaSourceDialog) Render(cx *core.Scope) core.Node {
	a := d.a
	return core.Show{When: live.Func(a, a.MediaSourceEditing), Then: func(cx *core.Scope) core.Node {
		kind := live.Memo(cx, a, func() string { return a.MediaSourceDraft().Kind })
		status := core.NewMemo(cx, live.Func(a, func() MediaSourceStatus { return a.MediaSourceStatus("") }))
		problem := live.Func(a, a.MediaSourceProblem)
		saving := live.Func(a, a.MediaSourceSaving)
		closeDialog := live.Do(a, a.CloseMediaSource)
		fields := core.Dynamic(func(cx *core.Scope) core.Node {
			_ = kind()
			return mediaSourceFields(cx, a)
		})
		warnings := core.NewMemoFunc(cx, live.Func(a, a.MediaSourceWarnings), slices.Equal[[]string])
		notes := core.Each(warnings.Get, func(s string) string { return s }, func(cx *core.Scope, s func() string, _ func() int) core.Node {
			return core.Text{ContentFunc: s, Style: core.Style{FontSize: 11, LineHeight: 15, FlexShrink: core.NoShrink, Padding: core.Symmetric(0, 12), Color: core.ColorTextMuted}}
		})
		offer := core.NewMemo(cx, live.Func(a, a.MediaSourceOffer))
		offered := func() bool { return offer.Get().Name != "" }
		test := form.Button{TestID: "media-source-dialog-test", Text: locales.AccountLocationTest(cx), Disabled: func() bool { return status.Get().Busy || offered() },
			OnPress: live.Do(a, func() { a.TestMediaSource("") })}
		said := core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)}, Children: []core.Node{
			core.Show{When: func() bool { return problem() != "" }, Then: func(*core.Scope) core.Node {
				return core.Text{TestID: "media-source-dialog-problem", ContentFunc: problem, Style: core.Style{FontSize: 11, LineHeight: 15, Color: core.ColorDanger}}
			}},
			core.Show{When: func() bool { return problem() == "" && saving() }, Then: func(cx *core.Scope) core.Node {
				return core.Text{TestID: "media-source-dialog-saving", Content: locales.SettingsSourcesSaving(cx), Style: core.Style{FontSize: 11, LineHeight: 15, Color: core.ColorTextMuted}}
			}},
			core.Show{When: func() bool { return problem() == "" && !saving() }, Then: func(cx *core.Scope) core.Node {
				return mediaSourceStatusLine(cx, "media-source-dialog-status", status.Get, core.Edges{})
			}},
		}}
		title := locales.SettingsSourcesEditTitle(cx)
		if core.Untracked(cx, live.Func(a, a.MediaSourceIsNew)) {
			title = locales.SettingsSourcesAddTitle(cx)
		}
		return ui.Dialog{
			TestID:                 "media-source-dialog",
			Open:                   func() bool { return true },
			Title:                  title,
			NoCloseOnBackdropPress: true,
			OnOpenChange: func(open bool, _ base.Reason) {
				if !open {
					closeDialog()
				}
			},
			Style: core.Style{Width: core.Pt(mediaSourceDialogWidth)},
			// The fields scroll when the window is too short for all of them, so what to know, the test row and the footer stay in the dialog.
			Children: []core.Node{core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinHeight: core.Pt(0), Gap: 10, AlignItems: core.AlignStretch}, Children: []core.Node{
				core.Scroll{TestID: "media-source-dialog-fields", Style: core.Style{FlexShrink: core.Shrink(1), MinHeight: core.Pt(0)}, Children: []core.Node{
					form.Card(fields),
				}},
				core.View{Style: core.Style{Gap: 4, FlexShrink: core.NoShrink, AlignItems: core.AlignStretch}, Children: []core.Node{notes}},
				core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 10, FlexShrink: core.NoShrink}, Children: []core.Node{test, said}},
			}}},
			Footer: []core.Node{
				ui.Button{Text: locales.AccountLocationCancel(cx), Variant: ui.ButtonSecondary, TestID: "media-source-dialog-cancel", OnPress: closeDialog},
				ui.Button{Text: locales.AccountLocationSave(cx), TestID: "media-source-dialog-save", Disabled: func() bool { return saving() || offered() }, OnPress: live.Do(a, a.SaveMediaSource)},
			},
		}
	}}
}

// mediaSourceFields are the dialog's rows: the name and the kind, then the fields of the draft's kind (MediaSourceFields), each a text field, or a switch for a bool; or, for an official plugin to install or turn on, what it takes and the button that does it.
func mediaSourceFields(cx *core.Scope, a MediaSourcesApp) core.Node {
	rows := []core.Node{
		form.Row{Title: locales.AccountLocationName(cx), NoGroup: true, Trailing: []core.Node{mediaSourceInput(a, "media-source-name", locales.AccountLocationName(cx), locales.AccountLocationNamePlaceholder(cx), false,
			live.Func(a, func() string { return a.MediaSourceDraft().Name }), func(s string) { a.MediaSourceDraft().Name = s })}},
		form.Separator(true),
		form.Row{Title: locales.AccountLocationKind(cx), NoGroup: true, Trailing: []core.Node{mediaSourceKindSelect(cx, a)}},
	}
	if o := core.Untracked(cx, live.Func(a, a.MediaSourceOffer)); o.Name != "" {
		return core.Group(append(rows, form.Separator(true), mediaSourceOfferRow(cx, a, o)))
	}
	if core.Untracked(cx, live.Func(a, a.MediaSourceSignIn)).Offered {
		rows = append(rows, form.Separator(true), mediaSourceSignInRows(cx, a))
	}
	for _, f := range core.Untracked(cx, live.Func(a, a.MediaSourceFields)) {
		key := f.Key
		value := func() string { return a.MediaSourceDraft().Values[key] }
		set := func(s string) { a.MediaSourceDraft().Values[key] = s }
		rows = append(rows, form.Separator(true))
		if f.Type == "hostKey" {
			rows = append(rows, mediaSourceHostKeyRow(cx, a, f))
			continue
		}
		if f.Type == "bool" {
			rows = append(rows, form.SwitchRow{Title: f.Title, Subtitle: f.Hint, TestID: "media-source-field-" + key,
				On: live.Func(a, func() bool { return value() == "true" }),
				OnChange: live.On(a, func(on bool) {
					if on {
						set("true")
					} else {
						set("")
					}
				})})
			continue
		}
		in := mediaSourceInput(a, "media-source-field-"+key, f.Title, f.Placeholder, f.Type == "secret" && !f.Multiline, live.Func(a, value), set)
		if f.Multiline {
			in.Multiline = true
			in.Style = core.Style{Width: core.Pt(300), Height: core.Pt(64), FontFamily: ui.Mono, FontSize: 10}
		}
		rows = append(rows, form.Row{Title: f.Title, Subtitle: f.Hint, NoGroup: true, Trailing: []core.Node{in}})
	}
	return core.Group(rows)
}

// mediaSourceOfferRow is the row of an official plugin the draft's kind offers: that the kind comes from Kando's official plugin, which reaches only the server filled in here, and 安装插件…, which asks before installing it, or 启用插件 for one installed and off.
func mediaSourceOfferRow(cx *core.Scope, a MediaSourcesApp, o MediaSourceOffer) core.Node {
	note, button := locales.SettingsSourcesOfferInstall(cx, o.Name), locales.SettingsSourcesOfferInstallButton(cx)
	if o.Installed {
		note, button = locales.SettingsSourcesOfferTurnOn(cx, o.Name), locales.SettingsSourcesOfferTurnOnButton(cx)
	}
	return core.View{TestID: "media-source-offer", Style: core.Style{Gap: 10, Padding: core.Symmetric(12, 14), AlignItems: core.AlignStart, FlexShrink: core.NoShrink}, Children: []core.Node{
		core.Text{TestID: "media-source-offer-note", Content: note, Style: core.Style{FontSize: 12, LineHeight: 17, Color: core.ColorTextMuted}},
		ui.Button{TestID: "media-source-offer-install", Text: button, OnPress: live.Do(a, a.InstallMediaSourceOffer)},
	}}
}

// mediaSourceSignInRows are the sign-in the draft's kind offers: a row with its button and what to say of it, and once the account has several servers, the one that chooses which the draft is filled with.
func mediaSourceSignInRows(cx *core.Scope, a MediaSourcesApp) core.Node {
	colors := ui.ColorsOf(cx)
	link := core.NewMemoFunc(cx, live.Func(a, a.MediaSourceSignIn), func(x, y MediaSourceSignIn) bool {
		return x.Busy == y.Busy && x.Failed == y.Failed && x.Text == y.Text && x.Server == y.Server && slices.Equal(x.Servers, y.Servers)
	})
	servers := core.NewMemoFunc(cx, func() []MediaSourceKind { return link.Get().Servers }, slices.Equal[[]MediaSourceKind])
	status := core.Show{When: func() bool { return link.Get().Text != "" }, Then: func(*core.Scope) core.Node {
		return core.Text{TestID: "media-source-sign-in-status", ContentFunc: func() string { return link.Get().Text }, Style: core.Style{FontSize: 11, LineHeight: 15},
			StyleFunc: func() core.Style {
				return core.Style{Color: func() core.Color {
					if link.Get().Failed {
						return colors.Danger()
					}
					return colors.Muted()
				}()}
			}}
	}}
	button := ui.Button{TestID: "media-source-sign-in", Text: locales.SettingsSourcesPlexSignIn(cx), OnPress: live.Do(a, a.StartMediaSourceSignIn)}
	return core.Group([]core.Node{
		form.Row{Title: locales.SettingsSourcesPlexAccount(cx), NoGroup: true, Trailing: []core.Node{
			core.View{Style: core.Style{Width: core.Pt(300), Gap: 4, AlignItems: core.AlignStart}, Children: []core.Node{button, status}},
		}},
		core.Show{When: func() bool { return len(servers.Get()) > 1 }, Then: func(cx *core.Scope) core.Node {
			return core.Group([]core.Node{form.Separator(true), core.Dynamic(func(cx *core.Scope) core.Node {
				var options []ui.Option[string]
				for _, s := range servers.Get() {
					options = append(options, ui.Option[string]{Value: s.ID, Label: s.Title})
				}
				return form.Row{Title: locales.SettingsSourcesPlexServer(cx), NoGroup: true, Trailing: []core.Node{
					ui.Select[string]{TestID: "media-source-sign-in-server", Label: locales.SettingsSourcesPlexServer(cx), Options: options,
						Value: func() string { return link.Get().Server }, OnChange: live.On(a, a.ChooseMediaSourceSignInServer), Style: core.Style{Width: core.Pt(300)}},
				}}
			})})
		}},
	})
}

// mediaSourceHostKeyRow is the fingerprint of the server's key the draft trusts, with the field's hint under it, or what an empty field shows before the first Test asks about the key: the key changes only through that question (MediaSourceAlert).
func mediaSourceHostKeyRow(cx *core.Scope, a MediaSourcesApp, f MediaSourceField) core.Node {
	fingerprint := live.Func(a, a.MediaSourceHostKey)
	shown := core.Text{TestID: "media-source-field-" + f.Key, ContentFunc: func() string {
		if fp := fingerprint(); fp != "" {
			return fp
		}
		return f.Placeholder
	}, Selectable: core.SelectableOn, MaxLines: 1, EllipsizeMode: core.EllipsizeMiddle,
		Style: core.Style{FontFamily: ui.Mono, FontSize: 11, Width: core.Pt(300), Color: core.ColorTextMuted}}
	return form.Row{Title: f.Title, SubtitleFunc: func() string {
		if fingerprint() != "" {
			return f.Hint
		}
		return ""
	}, NoGroup: true, Trailing: []core.Node{shown}}
}

// mediaSourceInput is a field of the dialog, 300 points wide, named label, its value read with value and changed with set; masked hides a secret.
func mediaSourceInput(a MediaSourcesApp, test, label, placeholder string, masked bool, value func() string, set func(string)) ui.Input {
	return ui.Input{TestID: test, Label: label, Placeholder: placeholder, Masked: masked, NoAutoCorrect: true, AutoCapitalize: core.AutoCapitalizeNone,
		Value: value, OnChange: live.On(a, set), Style: core.Style{Width: core.Pt(300)}}
}

// mediaSourceKindSelect chooses the draft's kind among those the app knows.
func mediaSourceKindSelect(cx *core.Scope, a MediaSourcesApp) core.Node {
	var options []ui.Option[string]
	for _, k := range core.Untracked(cx, live.Func(a, a.MediaSourceKinds)) {
		options = append(options, ui.Option[string]{Value: k.ID, Label: k.Title})
	}
	return ui.Select[string]{TestID: "media-source-kind", Label: locales.AccountLocationKind(cx), Options: options,
		Value: live.Func(a, func() string { return a.MediaSourceDraft().Kind }), OnChange: live.On(a, a.SetMediaSourceKind), Style: core.Style{Width: core.Pt(300)}}
}

// mediaSourceRemove is the confirmation of removing a source. Cancel is the default, so Return removes nothing.
type mediaSourceRemove struct{ a MediaSourcesApp }

// Render implements core.Node.
func (d mediaSourceRemove) Render(cx *core.Scope) core.Node {
	a := d.a
	removal := core.NewMemo(cx, live.Func(a, a.MediaSourceRemoving))
	yes := live.Do(a, func() { a.AnswerRemoveMediaSource(true) })
	no := live.Do(a, func() { a.AnswerRemoveMediaSource(false) })
	return core.Show{When: func() bool { return removal.Get().Open }, Then: func(cx *core.Scope) core.Node {
		return ui.AlertDialog{
			TestID:          "media-source-remove-confirm",
			Open:            func() bool { return true },
			TitleFunc:       func() string { return locales.AccountLocationRemoveTitle(cx, removal.Get().Name) },
			DescriptionFunc: func() string { return locales.SettingsSourcesRemoveConfirm(cx, removal.Get().Linked) },
			Actions: []ui.AlertAction{
				{Text: locales.AccountLocationCancel(cx), Variant: ui.ButtonSecondary, Role: core.AlertCancel, Default: true, OnPress: no, TestID: "media-source-remove-cancel"},
				{Text: locales.AccountLocationRemoveButton(cx), Variant: ui.ButtonDanger, Role: core.AlertDestructive, OnPress: yes, TestID: "media-source-remove-ok"},
			},
		}
	}}
}
