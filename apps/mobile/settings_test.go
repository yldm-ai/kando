package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"kando/apps/mobile/locales"
	"kando/apps/mobile/look"
	"kando/apps/mobile/store"
	"kando/packages/sync"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// Settings › Language shows the interface in the language picked there at once, keeps it, and follows the system's again with Automatic.
func TestTheInterfaceLanguageIsTheOneChosenInSettings(t *testing.T) {
	dir := t.TempDir()
	keepTalk(t, dir)
	p := startPhone(t, dir)
	p.app.WaitFor(talkRow("gonedesk"), wait)
	p.openTab(settingsTab, msgs.SettingsTitle())
	if got, want := p.texts("id:settings-language"), msgs.SettingsLanguage()+"\n"+msgs.SettingsLanguageSystem(); got != want {
		t.Fatalf("the Language row reads %q, want %q", got, want)
	}
	p.app.Press("id:settings-language")
	p.app.WaitFor("id:settings-language-page", wait)
	p.app.Press("id:settings-language-en")
	en := locales.In("en")
	p.app.WaitUntil(wait, func() bool { return p.app.Find("id:settings-language-en").Props.Checked })
	p.app.WaitFor("text:"+en.SettingsLanguageSystem(), wait)
	p.app.WaitUntil(wait, func() bool { prefs, _ := store.Open(dir).Prefs(); return prefs.Language == "en" })
	// The Settings page under the Language page follows too, its switches' spoken names with it.
	p.app.Back()
	p.app.WaitFor("id:settings-page", wait)
	p.app.WaitUntil(wait, func() bool { return p.app.Find("id:settings-remind-switch").Props.Label == en.SettingsRemind() })
	p.app.Press("id:settings-language")
	p.app.WaitFor("id:settings-language-page", wait)

	p.app.Press("id:settings-language-system")
	p.app.WaitFor("text:"+msgs.SettingsLanguageSystem(), wait)
	p.app.WaitUntil(wait, func() bool { prefs, _ := store.Open(dir).Prefs(); return prefs.Language == "" })
}

// Automatic is the system's language at launch, after a language picked in Settings › Language, and at the next launch alike: picking one keeps nothing of it once Automatic is picked again. On iOS what NSGo writes into the app's defaults for the system is kept in check by package syslang, which its own tests cover.
func TestAutomaticIsTheSystemsLanguageAfterPickingAnother(t *testing.T) {
	dir := t.TempDir()
	keepTalk(t, dir)
	system := nsgotest.Environment(core.Environment{Locale: "zh-Hans-JP", OS: core.OSIOS})
	zh, en := locales.In("zh-Hans"), locales.In("en")
	p := startPhone(t, dir, system)
	p.app.WaitFor(talkRow("gonedesk"), wait)
	p.openTab(settingsTab, zh.SettingsTitle())
	p.app.WaitFor("id:settings-language", wait)
	if got, want := p.texts("id:settings-language"), zh.SettingsLanguage()+"\n"+zh.SettingsLanguageSystem(); got != want {
		t.Fatalf("at launch the Language row reads %q, want %q", got, want)
	}
	p.app.Press("id:settings-language")
	p.app.WaitFor("id:settings-language-page", wait)
	p.app.Press("id:settings-language-en")
	p.app.WaitFor("text:"+en.SettingsLanguageSystem(), wait)
	p.app.Press("id:settings-language-system")
	p.app.WaitFor("text:"+zh.SettingsLanguageSystem(), wait)
	p.app.WaitUntil(wait, func() bool { prefs, _ := store.Open(dir).Prefs(); return prefs.Language == "" })
	p.app.Back()
	p.app.WaitFor("id:settings-page", wait)
	if got, want := p.texts("id:settings-language"), zh.SettingsLanguage()+"\n"+zh.SettingsLanguageSystem(); got != want {
		t.Fatalf("back on Automatic the Language row reads %q, want %q", got, want)
	}

	p = startPhone(t, dir, system)
	p.app.WaitFor(talkRow("gonedesk"), wait)
	p.openTab(settingsTab, zh.SettingsTitle())
	if got, want := p.texts("id:settings-language"), zh.SettingsLanguage()+"\n"+zh.SettingsLanguageSystem(); got != want {
		t.Fatalf("at the next launch the Language row reads %q, want %q", got, want)
	}
}

// The system's tab bar of an iPhone takes the tabs' names in the language picked in Settings › Language at once, and its own name with them. UIKit shows the names the app hands it here; VoiceOver keeps reading the old ones until NSGo labels the items with them too (the TODO in package shell).
func TestTheSystemTabBarFollowsTheInterfaceLanguage(t *testing.T) {
	dir := t.TempDir()
	keepTalk(t, dir)
	p := startPhone(t, dir, nsgotest.Environment(core.Environment{Locale: lang, OS: core.OSIOS}))
	p.app.WaitFor(talkRow("gonedesk"), wait)
	// titles are the names of the tabs the system's bar is given, and its own.
	titles := func() ([]string, string) {
		bars := p.app.QueryMounted("id:tab-bar")
		if len(bars) != 1 || bars[0].Component == "" {
			t.Fatalf("%d tab bars are mounted, want one of the system's", len(bars))
		}
		items, _ := bars[0].NativeProps["items"].([]any)
		var out []string
		for _, it := range items {
			tab, _ := it.(map[string]any)
			title, _ := tab["title"].(string)
			out = append(out, title)
		}
		label, _ := bars[0].NativeProps["label"].(string)
		return out, label
	}
	named := func(m locales.Messages) []string {
		return []string{m.FilmsTitle(), m.JobsTitle(), m.LearnTitle(), m.SettingsTitle()}
	}
	p.app.WaitUntil(wait, func() bool { got, _ := titles(); return slices.Equal(got, named(msgs)) })
	p.app.SelectTab("id:tab-bar", settingsTab)
	p.app.WaitFor("id:settings-language", wait)
	p.app.Press("id:settings-language")
	p.app.WaitFor("id:settings-language-page", wait)
	p.app.Press("id:settings-language-ja")
	ja := locales.In("ja")
	p.app.WaitUntil(wait, func() bool { got, label := titles(); return slices.Equal(got, named(ja)) && label == ja.AppName() })
}

// What another tab shows follows a change of the interface language where it stands, built once: the tab bar's name and its tabs', and Learn's review modes and a saved line's remove action, which the screen reader reads from bindings.
func TestOtherTabsFollowTheInterfaceLanguage(t *testing.T) {
	d := studyDesktop(t)
	dir, f := keptFrom(t, d)
	p := startPhone(t, dir, pairedWith(t, d, dir))
	p.waitLearned(f.Desktop)
	p.openTab(learnTab, msgs.LearnTitle())
	p.app.WaitFor("id:learn-line-l-fine", wait)
	p.app.WaitFor("id:learn-review-mode", wait)
	// mounted is the one view of selector mounted, shown or in a tab that is not.
	mounted := func(selector string) *nsgotest.View {
		views := p.app.QueryMounted(selector)
		if len(views) != 1 {
			t.Fatalf("%d views %s are mounted, want 1", len(views), selector)
		}
		return views[0]
	}
	line := mounted("id:learn-line-l-fine")

	p.openTab(settingsTab, msgs.SettingsTitle())
	p.app.Press("id:settings-language")
	p.app.WaitFor("id:settings-language-page", wait)
	p.app.Press("id:settings-language-zh-Hans")
	zh := locales.In("zh-Hans")
	p.app.WaitUntil(wait, func() bool { return mounted("id:tab-bar").Props.Label == zh.AppName() })
	if got, want := mounted("id:bar-tab-learn").Props.Label, zh.LearnTitle(); got != want {
		t.Errorf("Learn's tab is read as %q, want %q", got, want)
	}
	if got, want := mounted("id:learn-review-mode").Props.Label, zh.LearnReviewMode(); got != want {
		t.Errorf("the review modes are read as %q, want %q", got, want)
	}
	if got, want := mounted("id:learn-review-cards").Props.Label, zh.LearnReviewCards(); got != want {
		t.Errorf("the cards mode is read as %q, want %q", got, want)
	}
	if got := mounted("id:learn-line-l-fine").Props.ActionList(); len(got) != 1 || got[0].Label != zh.LearnRemove() {
		t.Errorf("the saved line offers %+v, want its remove action read as %q", got, zh.LearnRemove())
	}
	if mounted("id:learn-line-l-fine") != line {
		t.Error("the saved line's card was built again")
	}
}

// Settings › Offline Films lists the films saved on the device, and Delete, once confirmed, deletes one from it. Where the system does not say the room on the device, the page shows what the films take alone.
func TestOfflineFilmsListsAndDeletesTheSavedFilms(t *testing.T) {
	dir := t.TempDir()
	f := keepTalk(t, dir)
	p := startPhone(t, dir)
	p.app.WaitFor(talkRow("gonedesk"), wait)
	p.openTab(settingsTab, msgs.SettingsTitle())
	if got, want := p.texts("id:settings-offline"), msgs.SettingsOffline()+"\n"+msgs.SettingsOfflineCount(1); got != want {
		t.Fatalf("the Offline Films row reads %q, want %q", got, want)
	}
	p.app.Press("id:settings-offline")
	p.app.WaitFor("id:offline-film-"+f.Key(), wait)
	// The group says the film is saved; its row says the room it takes.
	if got, want := p.texts("id:offline-film-"+f.Key()), f.Film.Title+"\n"+look.Size(f.Film.VideoSize); got != want {
		t.Fatalf("the saved film's row reads %q, want %q", got, want)
	}
	if p.app.Exists("id:offline-space-bar") || p.app.Exists("id:offline-space-free") {
		t.Fatal("the page shows the room on a device that does not say it")
	}
	// Delete is named for what it does, not by the question it asks.
	if got, want := p.app.Find("id:offline-delete-"+f.Key()).Props.Label, msgs.SettingsOfflineDelete(f.Film.Title); got != want {
		t.Fatalf("Delete is read as %q, want %q", got, want)
	}
	p.app.Press("id:offline-delete-" + f.Key())
	p.app.Answer(0)
	if !p.app.Exists("id:offline-film-" + f.Key()) {
		t.Fatal("cancelling deleted the film")
	}
	p.app.Press("id:offline-delete-" + f.Key())
	p.app.Answer(1)
	p.app.WaitFor("id:offline-empty", wait)
	p.app.WaitUntil(wait, func() bool { films, _ := store.Open(dir).Films(); return len(films) == 0 })
}

// Settings › Offline Films lists the downloads not finished, each with how far it got, over the films saved whole, each group largest first by the room it takes, so what takes the space shows at the top of each.
func TestOfflineFilmsGroupUnfinishedDownloadsAboveSavedOnesLargestFirst(t *testing.T) {
	dir := t.TempDir()
	talk := keepTalk(t, dir)
	saved, partial := offlineShelf(t, dir)
	kyoto, ocean := saved[0], saved[1]
	ramen, tokyo := partial[0], partial[1]
	p := startPhone(t, dir)
	p.app.WaitFor(talkRow("gonedesk"), wait)
	p.openTab(settingsTab, msgs.SettingsTitle())
	p.app.Press("id:settings-offline")
	p.app.WaitFor("id:offline-film-"+talk.Key(), wait)

	// in reports whether the titles show under group in the order given.
	in := func(group string, films ...store.Film) {
		t.Helper()
		got := p.texts("id:" + group)
		at := -1
		for _, f := range films {
			i := strings.Index(got, f.Film.Title)
			if i < 0 {
				t.Fatalf("%s reads %q, without %q", group, got, f.Film.Title)
			}
			if i < at {
				t.Fatalf("%s reads %q, with %q out of order", group, got, f.Film.Title)
			}
			at = i
		}
	}
	// The paused downloads take 340 MB and 2.7 MB so far, of 1.2 GB and 980 MB; the saved films 1.4 GB, 820 MB and the talk's few hundred KB.
	in("offline-unfinished", ramen, tokyo)
	in("offline-saved", kyoto, ocean, talk)
	for _, f := range []store.Film{ramen, tokyo} {
		if strings.Contains(p.texts("id:offline-saved"), f.Film.Title) {
			t.Errorf("the paused download %q is listed with the saved films", f.Film.Title)
		}
	}
	page := p.texts("id:offline-page")
	if strings.Index(page, ramen.Film.Title) > strings.Index(page, kyoto.Film.Title) {
		t.Errorf("the saved films come before the unfinished downloads: %q", page)
	}

	// A paused download says the room its part takes and where it stopped, and shows how far it got on a bar; a saved film says its size alone.
	if got, want := p.texts("id:offline-film-"+ramen.Key()), ramen.Film.Title+"\n"+look.Size(340<<20)+" · "+msgs.FilmPaused(28); got != want {
		t.Errorf("the paused download's row reads %q, want %q", got, want)
	}
	if !p.app.Exists("id:offline-progress-" + ramen.Key()) {
		t.Error("the paused download shows no bar of how far it got")
	}
	if got, want := p.texts("id:offline-film-"+kyoto.Key()), kyoto.Film.Title+"\n"+look.Size(1400<<20); got != want {
		t.Errorf("the saved film's row reads %q, want %q", got, want)
	}
	if p.app.Exists("id:offline-progress-" + kyoto.Key()) {
		t.Error("a saved film shows a download bar")
	}
	// Titles take two lines, as most films' are long.
	var title *nsgotest.View
	var find func(v *nsgotest.View)
	find = func(v *nsgotest.View) {
		if v.Kind == nsgotest.KindText && v.Text == kyoto.Film.Title {
			title = v
		}
		for _, c := range v.Children {
			find(c)
		}
	}
	find(p.app.Find("id:offline-film-" + kyoto.Key()))
	if title == nil || title.MaxLines != 2 {
		t.Errorf("the title is %+v, want it on two lines at most", title)
	}
	// The film without a poster shows a film's mark in its place; one with a poster does not.
	if !p.app.Exists("id:offline-poster-" + ocean.Key() + "-mark") {
		t.Error("the film without a poster shows an empty tile")
	}
	if p.app.Exists("id:offline-poster-" + kyoto.Key() + "-mark") {
		t.Error("the film with a poster shows the placeholder mark")
	}
}

// Deleting a paused download from Settings › Offline Films asks first, then removes it and its part from the device; with the last unfinished download gone, its group leaves the page and the saved films stay.
func TestOfflineFilmsDeleteAPausedDownload(t *testing.T) {
	dir := t.TempDir()
	talk := keepTalk(t, dir)
	_, partial := offlineShelf(t, dir)
	p := startPhone(t, dir)
	p.app.WaitFor(talkRow("gonedesk"), wait)
	p.openTab(settingsTab, msgs.SettingsTitle())
	p.app.Press("id:settings-offline")
	p.app.WaitFor("id:offline-unfinished", wait)
	for _, f := range partial {
		del := p.app.Find("id:offline-delete-" + f.Key())
		if got, want := del.Props.Label, msgs.SettingsOfflineDelete(f.Film.Title); got != want {
			t.Fatalf("Delete is read as %q, want %q", got, want)
		}
		// Delete is a quiet icon, not a button in danger's color: its glyph is the muted text's.
		if p.texts("id:offline-delete-"+f.Key()) != "" {
			t.Fatalf("Delete shows text %q, want an icon alone", p.texts("id:offline-delete-"+f.Key()))
		}
		p.app.Press("id:offline-delete-" + f.Key())
		p.app.Answer(0)
		if !p.app.Exists("id:offline-film-" + f.Key()) {
			t.Fatal("cancelling deleted the download")
		}
		p.app.Press("id:offline-delete-" + f.Key())
		p.app.Answer(1)
		p.app.WaitForGone("id:offline-film-"+f.Key(), wait)
		folder := store.Open(dir).FilmDir(f.Desktop, f.Film.ID)
		p.app.WaitUntil(wait, func() bool { _, err := os.Stat(filepath.Join(folder, store.PartFile)); return os.IsNotExist(err) })
	}
	p.app.WaitForGone("id:offline-unfinished", wait)
	if !p.app.Exists("id:offline-film-" + talk.Key()) {
		t.Error("deleting the downloads took the saved film too")
	}
}

// Settings › Offline Films lists, and Settings counts, only the films with video on the phone: a film kept to stream and one kept by its lines alone hold none, so they are on neither; a download started and paused before any of its video came is.
func TestOfflineFilmsLeaveOutFilmsWithoutVideo(t *testing.T) {
	dir := t.TempDir()
	talk := keepTalk(t, dir)
	st := store.Open(dir)
	record := func(id, title string) store.Film {
		return store.Film{Desktop: "gonedesk", Library: "Japanese Class", Added: now(),
			Film: sync.Film{ID: id, Title: title, DurationMS: 20 * 60_000, VideoSize: 700 << 20}}
	}
	streamed := record("streamed", "Your Name.")
	streamed.Streamed = true
	lines := record("lines", "Thunderbolt Fantasy")
	lines.LinesOnly = true
	for _, f := range []store.Film{streamed, lines} {
		if err := st.SaveFilm(f); err != nil {
			t.Fatal(err)
		}
		if err := st.SaveCues(f.Desktop, f.Film.ID, talkCues); err != nil {
			t.Fatal(err)
		}
	}
	// A download asked for and paused before its first byte leaves an empty part.
	begun := keepOffline(t, dir, record("begun", "Kiki's Delivery Service"), 0, "")
	p := startPhone(t, dir)
	p.app.WaitFor(talkRow("gonedesk"), wait)
	p.openTab(settingsTab, msgs.SettingsTitle())
	if got, want := p.texts("id:settings-offline"), msgs.SettingsOffline()+"\n"+msgs.SettingsOfflineCount(2); got != want {
		t.Fatalf("the Offline Films row reads %q, want %q", got, want)
	}
	p.app.Press("id:settings-offline")
	p.app.WaitFor("id:offline-film-"+talk.Key(), wait)
	if !p.app.Exists("id:offline-film-" + begun.Key()) {
		t.Error("the download paused before its first byte is not listed")
	}
	if got := p.texts("id:offline-unfinished"); !strings.Contains(got, begun.Film.Title) {
		t.Errorf("the unfinished downloads read %q, without %q", got, begun.Film.Title)
	}
	for _, f := range []store.Film{streamed, lines} {
		if p.app.Exists("id:offline-film-" + f.Key()) {
			t.Errorf("%q, which keeps no video on the phone, is listed", f.Film.Title)
		}
	}
}

// Settings › Offline Films shows the films' share of the device on a bar, beside what the rest of the device holds, and about how much of it is free, as the system says.
func TestOfflineFilmsShowTheirShareOfTheDevice(t *testing.T) {
	dir := t.TempDir()
	f := keepTalk(t, dir)
	p := startPhone(t, dir, nsgotest.DiskSpace(core.DiskSpace{Total: 128 << 30, Available: 38<<30 + 300<<20, Opportunistic: 30 << 30}, nil))
	p.app.WaitFor(talkRow("gonedesk"), wait)
	p.openTab(settingsTab, msgs.SettingsTitle())
	p.app.Press("id:settings-offline")
	p.app.WaitFor("id:offline-space-free", wait)
	if got, want := p.texts("id:offline-space-free"), msgs.SettingsOfflineFree("38 GB"); got != want {
		t.Errorf("the page says %q, want %q", got, want)
	}
	for _, part := range []string{"id:offline-space-films", "id:offline-space-others"} {
		if !p.app.Exists(part) {
			t.Errorf("the bar has no %s", part)
		}
	}
	if !p.app.Find("id:offline-space-bar").Props.ElementsHidden {
		t.Error("assistive technology reads the bar, which the texts say")
	}

	// With the film deleted, the films take no room, and their share leaves the bar.
	p.app.Press("id:offline-delete-" + f.Key())
	p.app.Answer(1)
	p.app.WaitFor("id:offline-empty", wait)
	p.app.WaitForGone("id:offline-space-films", wait)
	if !p.app.Exists("id:offline-space-others") {
		t.Error("the rest of the device left the bar")
	}
}

// The subtitle size control shows the sizes' short names and says their full names to assistive technology.
func TestTheSubtitleSizeControlSaysTheSizesInFull(t *testing.T) {
	dir := t.TempDir()
	keepTalk(t, dir)
	p := startPhone(t, dir)
	p.app.WaitFor(talkRow("gonedesk"), wait)
	p.openTab(settingsTab, msgs.SettingsTitle())
	p.app.Press("id:settings-style")
	p.app.WaitFor("id:style-page", wait)
	if got, want := p.app.Find("id:style-size-small").Props.Label, msgs.StyleSmall(); got != want {
		t.Fatalf("the small size is read as %q, want %q", got, want)
	}
	if got, want := p.texts("id:style-size-small"), msgs.StyleSizeShortSmall(); got != want {
		t.Fatalf("the small size shows %q, want %q", got, want)
	}
}

// Settings gives the app's version once, in its About row, which opens the releases; the footer under it says the license alone.
func TestSettingsSaysTheVersionOnce(t *testing.T) {
	dir := t.TempDir()
	keepTalk(t, dir)
	p := startPhone(t, dir)
	p.app.WaitFor(talkRow("gonedesk"), wait)
	p.openTab(settingsTab, msgs.SettingsTitle())
	p.app.WaitFor("id:settings-footer", wait)
	if got, want := p.texts("id:settings-footer"), msgs.SettingsLicense(); got != want {
		t.Fatalf("the footer says %q, want %q", got, want)
	}
	if v := core.App().Version; v != "" {
		if n := strings.Count(p.texts("id:settings-page"), v); n != 1 {
			t.Fatalf("Settings gives the version %s %d times, want once", v, n)
		}
	}
}

// keepOffline puts f on the phone as Offline Films lists it: its video, size bytes long, whole when f names its Video, else the part a paused download left; and its poster, a file of testdata/store, when poster is not "". The video is a sparse file, so a film of gigabytes takes no room.
func keepOffline(t *testing.T, dir string, f store.Film, size int64, poster string) store.Film {
	t.Helper()
	st := store.Open(dir)
	if f.Added.IsZero() {
		f.Added = now()
	}
	folder := st.FilmDir(f.Desktop, f.Film.ID)
	if err := os.MkdirAll(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	if poster != "" {
		f.Poster = "poster.jpg"
		if err := os.WriteFile(filepath.Join(folder, f.Poster), storeAsset(t, poster), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.SaveFilm(f); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveCues(f.Desktop, f.Film.ID, talkCues); err != nil {
		t.Fatal(err)
	}
	name := store.PartFile
	if f.Video != "" {
		name = f.Video
	}
	video, err := os.Create(filepath.Join(folder, name))
	if err != nil {
		t.Fatal(err)
	}
	if err := video.Truncate(size); err != nil {
		t.Fatal(err)
	}
	if err := video.Close(); err != nil {
		t.Fatal(err)
	}
	return f
}

// offlineShelf is what the Offline Films tests and scene keep on the phone beside the talk: two films saved whole, one of them without a poster, and two downloads paused partway, one barely begun, all with the long titles films have.
func offlineShelf(t *testing.T, dir string) (saved, partial []store.Film) {
	t.Helper()
	film := func(id, title string, size int64) store.Film {
		return store.Film{Desktop: "gonedesk", Library: "Japanese Class",
			Film: sync.Film{ID: id, Title: title, DurationMS: 20 * 60_000, Spoken: "ja", Translation: "简体中文", VideoSize: size}}
	}
	whole := func(f store.Film) store.Film { f.Video = "video.mp4"; return f }
	kyoto := keepOffline(t, dir, whole(film("kyoto", "A Walk Through Old Kyoto: Temples, Gardens and the Quiet Streets Between Them", 1400<<20)), 1400<<20, "poster-kyoto.jpg")
	ocean := keepOffline(t, dir, whole(film("ocean", "Life in the Deep Ocean, Episode 3: Creatures of the Midnight Zone", 820<<20)), 820<<20, "")
	ramen := keepOffline(t, dir, film("ramen", "Ramen from Scratch: A Master Chef's Twelve-Hour Tonkotsu Broth", 1200<<20), 340<<20, "poster-ramen.jpg")
	tokyo := keepOffline(t, dir, film("tokyo", "Tokyo After Dark: Night Markets, Izakayas and the Last Train Home", 980<<20), 27<<17, "poster-city.jpg")
	return []store.Film{kyoto, ocean}, []store.Film{ramen, tokyo}
}

// The anonymous usage statistics are on until Usage Statistics is turned off in Settings, which the phone keeps, and on again once it is turned back on.
func TestTheUsageStatisticsSwitch(t *testing.T) {
	dir := t.TempDir()
	keepTalk(t, dir)
	p := startPhone(t, dir)
	p.app.WaitFor(talkRow("gonedesk"), wait)
	p.openTab(settingsTab, msgs.SettingsTitle())
	p.app.WaitFor("id:settings-analytics-switch", wait)
	if !p.app.Find("id:settings-analytics-switch").Props.Checked {
		t.Fatal("the usage statistics are not on by default")
	}
	if got := p.app.Find("id:settings-analytics-switch").Props.Label; got != msgs.SettingsAnalytics() {
		t.Fatalf("the switch is named %q", got)
	}
	p.app.Press("id:settings-analytics-switch")
	p.app.WaitUntil(wait, func() bool { prefs, _ := store.Open(dir).Prefs(); return prefs.NoAnalytics })
	p.app.WaitUntil(wait, func() bool { return !p.app.Find("id:settings-analytics-switch").Props.Checked })
	p.app.Press("id:settings-analytics-switch")
	p.app.WaitUntil(wait, func() bool { prefs, _ := store.Open(dir).Prefs(); return !prefs.NoAnalytics })
}
