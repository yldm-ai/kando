package media

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"kando/packages/core"
	"kando/packages/track"
)

// foreignFilm is a film of 95 seconds in Mandarin, a line every ten seconds, whose lines at 40 and 50 seconds are said in English and at 80 in Japanese.
func foreignFilm() *makeFilm {
	said := map[time.Duration][2]string{40 * time.Second: {"en", "How are you?"}, 50 * time.Second: {"en", "Fine."}, 80 * time.Second: {"ja", "元気です"}}
	return &makeFilm{length: 95 * time.Second, language: "zh",
		say: func(at time.Duration) string {
			if s, ok := said[at]; ok {
				return s[1]
			}
			return "这是中文"
		},
		foreign: func(at time.Duration) string { return said[at][0] },
	}
}

// translationsOf is each translated line of the film at video, its original first.
func translationsOf(t *testing.T, video string) []string {
	t.Helper()
	doc, err := track.Read(video)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, l := range doc.View() {
		if l.Translation.Text != "" {
			out = append(out, l.Original.Text+" = "+l.Translation.Text)
		}
	}
	return out
}

var foreignTranslated = []string{"How are you? = 译:How are you?", "Fine. = 译:Fine.", "元気です = 译:元気です"}

// In a film heard in the language its subtitles are for, only the lines said in another are translated, those of one language at a time, with the lines said before them as context.
func TestMakeTranslatesTheLinesSaidInAnotherLanguage(t *testing.T) {
	job, video := makeJob(t)
	f := foreignFilm()
	done := makeFilmWith(t, context.Background(), f, job, 0)
	if done.Stage != core.StageComplete || !done.SameLanguage || done.Untranslated != 0 {
		t.Fatalf("job = %+v", done)
	}
	if got := translationsOf(t, video); !slices.Equal(got, foreignTranslated) {
		t.Fatalf("translated %q", got)
	}
	if !slices.Equal(f.from, []string{"en", "ja"}) || len(f.earlier[0]) == 0 || f.earlier[0][len(f.earlier[0])-1].Line != "这是中文" {
		t.Fatalf("translated from %q after %+v", f.from, f.earlier)
	}
	data, _ := os.ReadFile(done.SubtitlePath)
	if cues, _ := ParseSRT(data); cues[4].Text != "译:How are you?\nHow are you?" || cues[3].Text != "这是中文" {
		t.Fatalf("subtitles = %+v", cues)
	}

	// Translated again into its own language, the same lines are translated again, and no other.
	done.Redo, done.RedoLanguage, done.Stage = core.RedoTranslation, "简体中文", core.StageQueued
	f = foreignFilm()
	f.translate = func(s string) (string, error) { return "又:" + s, nil }
	if again := makeFilmWith(t, context.Background(), f, done, 0); again.Stage != core.StageComplete || !again.SameLanguage || again.Untranslated != 0 {
		t.Fatalf("again = %+v", again)
	}
	if got := translationsOf(t, video); len(got) != 3 || !strings.HasSuffix(got[0], "又:How are you?") || len(f.translated) != 2 {
		t.Fatalf("translated again %q in %q", got, f.translated)
	}

	// A redo whose translation fails leaves the film as it was.
	done.Stage = core.StageQueued
	f.translate = func(string) (string, error) { return "", errors.New("502 bad gateway") }
	if failed := makeFilmWith(t, context.Background(), f, done, 0); failed.Stage != core.StageFailed {
		t.Fatalf("failed = %+v", failed)
	}
	if got := translationsOf(t, video); len(got) != 3 || !strings.HasSuffix(got[0], "又:How are you?") {
		t.Fatalf("a failed redo left %q", got)
	}
}

// Without proofreading, or once it fails, the lines said in another language are translated all the same; the cells without one send nothing and are not said to be made.
func TestMakeTranslatesForeignLinesWithoutProofreading(t *testing.T) {
	job, video := makeJob(t)
	job.SpeechLanguage = "zh"
	f := foreignFilm()
	f.proofread, f.proofreadErr = correctFoo(1), func(int) error { return ErrOffline }
	if done := makeFilmWith(t, context.Background(), f, job, 0); done.Stage != core.StageComplete || done.Untranslated != 0 {
		t.Fatalf("job = %+v", done)
	}
	if got := translationsOf(t, video); !slices.Equal(got, foreignTranslated) {
		t.Fatalf("translated %q", got)
	}
	doc, _ := track.Read(video)
	var made []int64
	for _, e := range doc.Events {
		if e.Kind == track.KindUnit && track.Work(e.Source) == track.WorkForeign {
			made = append(made, e.Start/track.Cell.Milliseconds())
		}
	}
	if !slices.Equal(made, []int64{1, 2}) {
		t.Fatalf("foreign lines translated in cells %v", made)
	}
}

// A service that fails leaves the film made with the foreign lines untranslated, and counted; 补译未译的句子 translates them alone.
func TestForeignLinesLeftAreTranslatedLater(t *testing.T) {
	job, video := makeJob(t)
	f := foreignFilm()
	f.translate = func(string) (string, error) { return "", ErrOffline }
	done := makeFilmWith(t, context.Background(), f, job, 0)
	if done.Stage != core.StageComplete || !done.SameLanguage || done.Untranslated != 3 {
		t.Fatalf("job = %+v", done)
	}
	// Hearing what the film left out needs no translation, nor sends one.
	hears := &gapFilm{makeFilm: f, gapSays: []core.Segment{gapSeg(14, 17, "电话里说的话")}}
	gaps := done
	gaps.Redo, gaps.Stage = core.RedoGaps, core.StageQueued
	f.translated = nil
	if got := makeFilmWith(t, context.Background(), hears, gaps, 0); got.Stage != core.StageComplete || got.Untranslated != 3 || len(f.translated) != 0 {
		t.Fatalf("gaps = %+v, translated %q", got, f.translated)
	}
	done.Redo, done.Stage = core.RedoMissing, core.StageQueued
	f.translate, f.from = nil, nil
	if filled := makeFilmWith(t, context.Background(), f, done, 0); filled.Stage != core.StageComplete || filled.Untranslated != 0 {
		t.Fatalf("filled = %+v", filled)
	}
	if got := translationsOf(t, video); !slices.Equal(got, foreignTranslated) || !slices.Equal(f.from, []string{"en", "ja"}) {
		t.Fatalf("filled %q from %q", got, f.from)
	}
}

// Lines moved in another editor make a new generation of the film, whose other lines are still said in the language they were.
func TestLinesTakenInKeepTheirLanguage(t *testing.T) {
	lines := []track.Line{{ID: "a", Start: 0, End: sec(1), Language: "en"}, {ID: "b", Start: sec(2), End: sec(3), Language: "ja"}}
	paired := []core.Line{{Start: 0, End: sec(1), Original: "Hi", Translation: "嗨"}, {Start: sec(2.5), End: sec(3), Original: "はい"}}
	var got []string
	for _, e := range trackTakeIn(lines, paired) {
		if e.Kind == track.KindLine {
			got = append(got, e.Language)
		}
	}
	if !slices.Equal(got, []string{"en", ""}) {
		t.Fatalf("languages %q", got)
	}
}

// A redo that gives up one cell's foreign lines, those of a cell apart from it translated, fails too rather than lose the translation they had.
func TestARedoThatGivesUpAForeignLineFails(t *testing.T) {
	apart := func() *makeFilm {
		f := foreignFilm()
		say, foreign := f.say, f.foreign
		// The lines in English are said in the first cell, not the one before that in Japanese.
		at := func(d time.Duration) time.Duration {
			return map[time.Duration]time.Duration{10 * time.Second: 40 * time.Second, 40 * time.Second: 0, 50 * time.Second: 0}[d]
		}
		f.say = func(d time.Duration) string {
			if d <= 50*time.Second {
				d = at(d)
			}
			return say(d)
		}
		f.foreign = func(d time.Duration) string {
			if d <= 50*time.Second {
				d = at(d)
			}
			return foreign(d)
		}
		return f
	}
	job, video := makeJob(t)
	done := makeFilmWith(t, context.Background(), apart(), job, 0)
	want := []string{"How are you? = 译:How are you?", "元気です = 译:元気です"}
	if got := translationsOf(t, video); !slices.Equal(got, want) {
		t.Fatalf("translated %q", got)
	}
	done.Redo, done.RedoLanguage, done.Stage = core.RedoTranslation, "简体中文", core.StageQueued
	f := apart()
	f.translate = func(s string) (string, error) {
		if s == "元気です" {
			return "", errors.New("502 bad gateway")
		}
		return "又:" + s, nil
	}
	if failed := makeFilmWith(t, context.Background(), f, done, 80*time.Second); failed.Stage != core.StageFailed {
		t.Fatalf("job = %+v", failed)
	}
	if got := translationsOf(t, video); !slices.Equal(got, want) {
		t.Fatalf("a failed redo left %q", got)
	}
}

// A term found in the film's own lines is not put in those said in another language, whose translations are of what they say.
func TestATermIsNotPutInAForeignLine(t *testing.T) {
	job, video := makeJob(t)
	job.SpeechLanguage = "zh"
	f := ownLanguageFilm(240*time.Second, correctFoo(3))
	f.say = func(at time.Duration) string {
		if at == 0 {
			return "这是foo"
		}
		return "这是foo"
	}
	f.foreign = func(at time.Duration) string {
		if at == 0 {
			return "en"
		}
		return ""
	}
	if done := makeFilmWith(t, context.Background(), f, job, 0); done.Stage != core.StageComplete {
		t.Fatalf("job = %+v", done)
	}
	doc, _ := track.Read(video)
	if lines := doc.View(); lines[0].Original.Text != "这是foo" || lines[1].Original.Text != "这是bar" {
		t.Fatalf("lines read %q, %q", lines[0].Original.Text, lines[1].Original.Text)
	}
}

// The lines heard that the uploader's captions leave in a film keep their language (siteCell writes them again).
func TestSiteHeardLinesKeepTheirLanguage(t *testing.T) {
	m := &making{doc: track.Doc{Events: []track.Event{{Kind: track.KindLine, Gen: "g", Line: "a", End: 1000, Language: "en"}}}}
	if got := m.siteHeardLines("g", map[int]bool{0: true}); len(got) != 1 || got[0].seg.Language != "en" {
		t.Fatalf("lines %+v", got)
	}
}
