package media

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"kando/packages/core"
	"kando/packages/track"
)

func numberedReply(pairs ...any) string {
	var out []map[string]any
	for i := 0; i < len(pairs); i += 2 {
		out = append(out, map[string]any{"id": pairs[i], "translation": pairs[i+1]})
	}
	data, _ := json.Marshal(out)
	return string(data)
}

func apartLines(texts ...string) []core.Segment {
	out := make([]core.Segment, len(texts))
	for i, text := range texts {
		out[i] = core.Segment{Start: time.Duration(i) * time.Minute, End: time.Duration(i)*time.Minute + time.Second, Text: text}
	}
	return out
}

func textsOf(lines []core.Segment) (out []string) {
	for _, l := range lines {
		out = append(out, l.Text)
	}
	return out
}

// Lines apart in the film are read by the number each reply names, whatever their order, and a reply that has a number twice, one of no line, one without a translation or too few is asked for again.
func TestLinesApartAreTranslatedByNumber(t *testing.T) {
	right := numberedReply(2, "二", 1, "一", 3, "三")
	for name, c := range map[string]struct {
		replies []string
		calls   int
	}{
		"out of order":        {[]string{right}, 1},
		"in a code fence":     {[]string{"```json\n" + right + "\n```"}, 1},
		"a number twice":      {[]string{numberedReply(1, "一", 1, "二", 3, "三"), right}, 2},
		"a number of no line": {[]string{numberedReply(1, "一", 2, "二", 4, "三"), right}, 2},
		"a line short":        {[]string{numberedReply(1, "一", 2, "二三"), right}, 2},
		"no translation":      {[]string{`[{"id":1,"text":"一"},{"id":2,"text":"二"},{"id":3,"text":"三"}]`, right}, 2},
		"a plain array":       {[]string{`["一","二","三"]`}, 1},
	} {
		srv, calls := replyChat(t, c.replies...)
		tr := ChatTranslator{BaseURL: srv.URL + "/v1", Model: "m"}
		got, err := tr.Translate(WithApart(context.Background(), true), apartLines("one", "two", "three"), "简体中文")
		if err != nil || !slices.Equal(textsOf(got), []string{"一", "二", "三"}) || *calls != c.calls {
			t.Errorf("%s: %q, %v after %d requests, want %d", name, textsOf(got), err, *calls, c.calls)
		}
	}
}

// Only lines apart are sent by number: a film's lines in a row, and a line alone, are sent as they were.
func TestLinesInARowAreSentPlain(t *testing.T) {
	srv, seen := fakeChat(t, upper)
	tr := ChatTranslator{BaseURL: srv.URL + "/v1", APIKey: "secret", Model: "m"}
	if _, err := tr.Translate(WithApart(context.Background(), false), apartLines("one", "two"), "简体中文"); err != nil {
		t.Fatal(err)
	}
	if _, err := tr.Translate(WithApart(context.Background(), true), apartLines("one"), "简体中文"); err != nil {
		t.Fatal(err)
	}
	for _, r := range *seen {
		if !strings.HasSuffix(r.Messages[0].Content, replyRule("简体中文", false)) {
			t.Errorf("sent with %q", r.Messages[0].Content)
		}
	}
}

// wantApart checks that each batch f was sent says its lines are apart just when lines has others between them, and that some batch was.
func wantApart(t *testing.T, f *makeFilm, lines []track.Line, reword func(string) string) {
	t.Helper()
	some := false
	for i, batch := range f.translated {
		var at []int
		for _, text := range batch {
			k := slices.IndexFunc(lines, func(l track.Line) bool { return reword(l.Original.Text) == reword(text) })
			if k < 0 {
				t.Fatalf("no line reads %q", text)
			}
			at = append(at, k)
		}
		if want := skips(at); f.apart[i] != want {
			t.Errorf("batch %q said apart %v, want %v", batch, f.apart[i], want)
		}
		some = some || f.apart[i]
	}
	if !some {
		t.Error("no batch had lines apart")
	}
}

func same(text string) string { return text }

// The lines heard in a film's gaps are translated as lines apart, in a film being made and in a done one.
func TestLinesHeardInGapsAreSentAsApart(t *testing.T) {
	says := []core.Segment{gapSeg(4, 7, "said first"), gapSeg(14, 17, "said on the phone"), gapSeg(45, 48, "said last")}
	job, video := makeJob(t)
	f := &gapFilm{makeFilm: &makeFilm{length: 60 * time.Second, language: "ja"}, gapSays: says}
	if done, _ := makeFilmOf(t, f, job, 0); done.Stage != core.StageComplete {
		t.Fatalf("job ended %s: %v", done.Stage, done.Err)
	}
	doc, _ := track.Read(video)
	// The cells were drafted before their gaps were heard, when nothing was between their lines.
	for i := len(f.translated) - 1; i >= 0; i-- {
		if !strings.HasPrefix(f.translated[i][0], "said") {
			f.translated, f.apart = slices.Delete(f.translated, i, i+1), slices.Delete(f.apart, i, i+1)
		}
	}
	wantApart(t, f.makeFilm, doc.View(), same)

	job, video = makeJob(t)
	f = &gapFilm{makeFilm: &makeFilm{length: 60 * time.Second, language: "ja"}, gapSays: says}
	done, _ := makeFilmOf(t, f.makeFilm, job, 0)
	f.translated, f.apart = nil, nil
	done.Redo, done.Stage = core.RedoGaps, core.StageQueued
	if again, _ := makeFilmOf(t, f, done, 0); again.Stage != core.StageComplete {
		t.Fatalf("job ended %s: %v", again.Stage, again.Err)
	}
	doc, _ = track.Read(video)
	wantApart(t, f.makeFilm, doc.View(), same)
}

// The lines a term found late changes are drafted again as lines apart when others are between them.
func TestLinesDraftedAgainForATermAreSentAsApart(t *testing.T) {
	job, video := makeJob(t)
	job.SpeechLanguage = "ja"
	say := func(at time.Duration) string {
		if at%(20*time.Second) == 0 {
			return "say foo at " + at.String()
		}
		return "nothing at " + at.String()
	}
	f := &makeFilm{length: 240 * time.Second, language: "ja", say: say, proofread: correctFoo(3)}
	if done, _ := makeFilmOf(t, f, job, 0); done.Stage != core.StageComplete {
		t.Fatalf("job ended %s: %v", done.Stage, done.Err)
	}
	doc, _ := track.Read(video)
	wantApart(t, f, doc.View(), func(text string) string { return strings.ReplaceAll(text, "foo", "bar") })
}

// A cell drafted once its gaps were heard sends its lines as apart when a gap's line, drafted on its own, is between them.
func TestADraftAroundAGapsLineIsSentAsApart(t *testing.T) {
	doc := track.Doc{Events: []track.Event{{Kind: track.KindGen, Gen: "g", Source: makeSource}}}
	for i, source := range []string{makeSource, track.GapSource, makeSource} {
		id := fmt.Sprint("l", i)
		doc.Events = append(doc.Events, track.Event{Kind: track.KindLine, Gen: "g", Line: id, Start: int64(5000 * i), End: int64(5000*i + 2000)},
			track.Event{Kind: track.KindRev, Line: id, Side: track.Original, Layer: track.LayerHeard, Text: "said " + id, Source: source})
	}
	m := &making{doc: doc, job: &core.Job{}}
	if in := m.draftOf("g", []track.Unit{{Work: track.WorkDraft, Gen: "g"}}); !slices.Equal(in.ids, []string{"l0", "l2"}) || !in.apart {
		t.Errorf("draft of %v, apart %v", in.ids, in.apart)
	}
	if in := m.draftOf("g", []track.Unit{{Work: track.WorkGapDraft, Gen: "g"}}); !slices.Equal(in.ids, []string{"l1"}) || in.apart {
		t.Errorf("gaps' draft of %v, apart %v", in.ids, in.apart)
	}
}

// The lines a draft left untranslated, and those of a block a term changes before its final proofread, are sent as apart when others are between them.
func TestLinesTranslatedAgainAreSentAsApart(t *testing.T) {
	for _, c := range []struct {
		again []int
		apart bool
	}{{[]int{0, 2}, true}, {[]int{1, 2}, false}} {
		lines, translated := apartLines("one", "two", "three"), apartLines("一", "二", "三")
		for _, i := range c.again {
			translated[i].Text = ""
		}
		f := &makeFilm{}
		(&making{p: f}).translateLeft(context.Background(), draftInput{lines: lines}, lines, translated, "简体中文")
		if !slices.Equal(f.apart, []bool{c.apart}) || translated[2].Text != "译:three" {
			t.Errorf("lines %v left: apart %v, %q", c.again, f.apart, textsOf(translated))
		}

		lines, translated = apartLines("one now", "two now", "three now"), apartLines("一", "二", "三")
		for _, i := range c.again {
			lines[i].Text = strings.ReplaceAll(lines[i].Text, "now", "foo")
		}
		f = &makeFilm{}
		out := make(chan drafted, 1)
		(&making{p: f}).final(context.Background(), draftInput{lines: lines, translations: translated, site: make([]bool, 3), terms: []Fix{{From: "foo", To: "bar"}}}, "简体中文", core.ProofAutoAll, out)
		if d := <-out; d.err != nil || !slices.Equal(f.apart, []bool{c.apart}) {
			t.Errorf("lines %v changed: apart %v, %v", c.again, f.apart, d.err)
		}
	}
}

// A batch apart that is cut off is sent again in halves, by number too.
func TestLinesApartCutOffAreSentAgainInHalves(t *testing.T) {
	srv, calls := replyChat(t, `[{"id":1,"translation":"一"},{"id":2,"tra`, numberedReply(2, "二", 1, "一"), numberedReply(2, "四", 1, "三"))
	tr := ChatTranslator{BaseURL: srv.URL + "/v1", Model: "m"}
	got, err := tr.Translate(WithApart(context.Background(), true), apartLines("one", "two", "three", "four"), "简体中文")
	var left *UntranslatedError
	if errors.As(err, &left) || err != nil || !slices.Equal(textsOf(got), []string{"一", "二", "三", "四"}) || *calls != 3 {
		t.Errorf("%q, %v after %d requests", textsOf(got), err, *calls)
	}
}
