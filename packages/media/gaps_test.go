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

func gapSeg(from, to float64, text string) core.Segment {
	return core.Segment{Start: seconds(from), End: seconds(to), Text: text}
}

// A line heard in a gap is kept when the other hearing heard it too, near it; one whisper makes up comes out otherwise the second time.
func TestALineHeardTwiceInAGapIsKept(t *testing.T) {
	gaps := []core.Span{{Start: 10 * time.Second, End: 60 * time.Second}}
	for _, c := range []struct {
		name   string
		first  core.Segment
		second []core.Segment
		want   bool
	}{
		{"heard alike", gapSeg(12, 15, "荷物は二階に運んでおいたよ"), []core.Segment{gapSeg(12.4, 14, "荷物は二階に"), gapSeg(14, 16, "運んでおいたから")}, true},
		{"heard otherwise", gapSeg(12, 15, "荷物は二階に運んでおいたよ"), []core.Segment{gapSeg(12, 15, "次の駅で降りてください")}, false},
		{"heard alike far away", gapSeg(12, 15, "荷物は二階に運んでおいたよ"), []core.Segment{gapSeg(40, 43, "荷物は二階に運んでおいたよ")}, false},
		{"English heard alike", gapSeg(12, 15, "I left your bags upstairs."), []core.Segment{gapSeg(12, 15, "Well, I left your bags upstairs")}, true},
		{"English sharing small words", gapSeg(12, 15, "I left your bags upstairs."), []core.Segment{gapSeg(12, 15, "I am your friend")}, false},
		{"Korean heard alike", gapSeg(12, 15, "가방은 이층에 올려놨어요"), []core.Segment{gapSeg(12, 15, "가방은 이층에 올려놨어요")}, true},
		{"too short to tell", gapSeg(12, 13, "はい"), []core.Segment{gapSeg(12, 13, "はい")}, false},
		{"a gasp", gapSeg(12, 15, "ああああああっ"), []core.Segment{gapSeg(12, 15, "ああああああっ")}, false},
		{"one line said through the gap", gapSeg(12, 40, "明日は朝から晴れるでしょう"), []core.Segment{gapSeg(12, 40, "明日は朝から晴れるでしょう")}, false},
		{"the start of the line after the gap", gapSeg(59.6, 60.3, "荷物は二階に運んでおいたよ"), []core.Segment{gapSeg(59.6, 61, "荷物は二階に運んでおいたよ")}, false},
		{"outside the gap", gapSeg(5, 8, "荷物は二階に運んでおいたよ"), []core.Segment{gapSeg(5, 8, "荷物は二階に運んでおいたよ")}, false},
	} {
		got := gapLines(gaps, []core.Segment{c.first}, c.second)
		if (len(got) == 1) != c.want {
			t.Errorf("%s: kept %v, want %v", c.name, got, c.want)
		}
	}
	// Said again and again over the gaps, it is what whisper says of a sound; and a line reaching past its gap is held to it.
	loop := []core.Segment{gapSeg(12, 14, "ありがとうございました"), gapSeg(22, 24, "ありがとうございました"), gapSeg(32, 34, "ありがとうございました")}
	if got := gapLines(gaps, loop, loop); len(got) != 0 {
		t.Errorf("kept %v of a line said three times", got)
	}
	over := []core.Segment{gapSeg(8, 14, "荷物は二階に運んでおいたよ")}
	if got := gapLines(gaps, over, over); len(got) != 1 || got[0].Start != 10*time.Second {
		t.Errorf("a line over the gap's edge = %v, want it from 10s", got)
	}
}

// Every moment of a gap is in a chunk of each cut, none longer than it takes.
func TestGapsAreCutIntoChunks(t *testing.T) {
	gaps := []core.Span{{Start: 100 * time.Second, End: 160 * time.Second}, {Start: 170 * time.Second, End: 172 * time.Second}}
	for _, cut := range gapCuts {
		chunks := cut.chunks(gaps, 98*time.Second, 200*time.Second)
		for _, c := range chunks {
			if c.to-c.from > cut.longest || !c.quiet {
				t.Errorf("chunk %v", c)
			}
		}
		for at := 2 * time.Second; at < 62*time.Second; at += time.Second {
			if !slices.ContainsFunc(chunks, func(c chunk) bool { return at >= c.from && at <= c.to }) {
				t.Errorf("%v is in no chunk", at)
			}
		}
	}
}

// gapFilm is a makeFilm whose Hear leaves out what gapSays says, which HearGaps hears.
type gapFilm struct {
	*makeFilm
	gapSays []core.Segment
	gapErr  error
	// gapTakes is how long hearing the gaps of a block takes.
	gapTakes time.Duration
	asked    [][]core.Span
}

func (f *gapFilm) hearsGaps(context.Context) bool { return true }
func (f *gapFilm) HearGaps(ctx context.Context, _ string, gaps []core.Span, heard func(core.Segment)) error {
	f.mu.Lock()
	f.asked = append(f.asked, slices.Clone(gaps))
	f.mu.Unlock()
	time.Sleep(f.gapTakes)
	if err := ctx.Err(); err != nil {
		return err
	}
	if f.gapErr != nil {
		return f.gapErr
	}
	for _, s := range f.gapSays {
		if slices.ContainsFunc(gaps, func(g core.Span) bool { return s.Start >= g.Start && s.End <= g.End }) {
			heard(s)
		}
	}
	return nil
}

// What the film's gaps hold is heard once every cell is, and translated apart from the lines heard before, which are not sent again.
func TestMakeHearsWhatItsGapsHold(t *testing.T) {
	job, video := makeJob(t)
	f := &gapFilm{makeFilm: &makeFilm{length: 330 * time.Second, language: "ja"}, gapSays: []core.Segment{gapSeg(14, 17, "said on the phone"), gapSeg(325, 328, "said at the end")}}
	done, reports := makeFilmOf(t, f, job, 0)
	if done.Stage != core.StageComplete || done.Untranslated != 0 {
		t.Fatalf("job ended %s: %v, %d untranslated", done.Stage, done.Err, done.Untranslated)
	}
	doc, _ := track.Read(video)
	lines := doc.View()
	at := slices.IndexFunc(lines, func(l track.Line) bool { return l.Original.Text == "said on the phone" })
	if len(lines) != 35 || at < 0 || lines[at].Translation.Text != "译:said on the phone" || lines[at].Start != 14*time.Second {
		t.Fatalf("%d lines, the gap's at %d: %+v", len(lines), at, lines)
	}
	sent := map[string]int{}
	for _, batch := range f.translated {
		for _, text := range batch {
			sent[text]++
		}
	}
	for text, n := range sent {
		if n != 1 {
			t.Errorf("%q translated %d times", text, n)
		}
	}
	// A block at a time: ten cells, then the last.
	if len(f.asked) != 2 || f.asked[0][0] != (core.Span{Start: 2 * time.Second, End: 10 * time.Second}) || f.asked[1][len(f.asked[1])-1].End != 330*time.Second {
		t.Errorf("gaps heard: %v", f.asked)
	}
	last := 0.0
	for _, r := range reports {
		if r.Stage == core.StageTranscribing && r.Progress.Fraction < last {
			t.Errorf("progress went back from %v to %v", last, r.Progress.Fraction)
		} else if r.Stage == core.StageTranscribing {
			last = r.Progress.Fraction
		}
	}
}

// A block is proofread as a whole once, with what its gaps hold.
func TestTheFinalProofreadWaitsForTheGaps(t *testing.T) {
	job, _ := makeJob(t)
	f := &gapFilm{makeFilm: &makeFilm{length: 60 * time.Second, language: "ja"}, gapSays: []core.Segment{gapSeg(24, 27, "said on the phone")}, gapTakes: 200 * time.Millisecond}
	done := Make(WithReview(context.Background(), core.ProofAutoAll), f, job, "简体中文", "mac", From(0), func(core.Job) {})
	if done.Stage != core.StageComplete || !slices.Equal(f.reviewed, []int{7}) {
		t.Fatalf("job ended %s: %v, blocks proofread of %v lines, want one of 7", done.Stage, done.Err, f.reviewed)
	}
}

// Gaps that cannot be heard leave the film as it was heard.
func TestAFilmWhoseGapsCannotBeHeardIsMade(t *testing.T) {
	job, _ := makeJob(t)
	f := &gapFilm{makeFilm: &makeFilm{length: 60 * time.Second, language: "ja"}, gapErr: errors.New("whisper-cli died")}
	done, _ := makeFilmOf(t, f, job, 0)
	if done.Stage != core.StageComplete || done.Err != nil || len(f.asked) != 1 {
		t.Fatalf("job ended %s: %v after %d attempts", done.Stage, done.Err, len(f.asked))
	}
}

// A gap's line that the line after the gap says already is not shown twice, nor one the film's gaps hold over and over.
func TestAGapsLineIsShownOnce(t *testing.T) {
	job, video := makeJob(t)
	f := &gapFilm{makeFilm: &makeFilm{length: 330 * time.Second, language: "ja", say: func(at time.Duration) string {
		if at == 10*time.Second {
			return "we leave tomorrow morning"
		}
		return "line " + at.String()
	}}, gapSays: []core.Segment{gapSeg(8, 9.9, "we leave tomorrow"), gapSeg(23, 26, "thanks for watching this"), gapSeg(63, 66, "thanks for watching this"), gapSeg(303, 306, "thanks for watching this")}}
	if done, _ := makeFilmOf(t, f, job, 0); done.Stage != core.StageComplete {
		t.Fatalf("job ended %s: %v", done.Stage, done.Err)
	}
	doc, _ := track.Read(video)
	times := map[string]int{}
	for _, l := range doc.View() {
		times[l.Original.Text]++
	}
	if times["we leave tomorrow"] != 0 || times["thanks for watching this"] != gapRepeats-1 {
		t.Errorf("lines shown: %v", times)
	}
}

// What is heard in the gap a cell given up leaves is translated.
func TestALineInACellGivenUpIsTranslated(t *testing.T) {
	doc := track.Doc{Events: []track.Event{{Kind: track.KindGen, Gen: "g", Source: makeSource}}}
	hear := track.Unit{Work: track.WorkHear, Gen: "g", Cell: 0, Key: "ja"}
	for range track.Attempts {
		doc.Events = append(doc.Events, hear.Failed("no"))
	}
	doc.Events = append(doc.Events, track.Event{Kind: track.KindLine, Gen: "g", Line: "l", Start: 1000, End: 3000}, track.Event{Kind: track.KindRev, Line: "l", Side: track.Original, Layer: track.LayerHeard, Text: "said", Source: track.GapSource},
		track.Unit{Work: track.WorkGaps, Gen: "g", Cell: 0, Key: "ja"}.Made())
	p := doc.Plan(track.Making{Gen: "g", Length: 30 * time.Second, Hearing: "ja", Language: "简体中文", Gaps: true})
	if len(p.Draft) != 1 || p.Draft[0].Work != track.WorkGapDraft || p.Done() {
		t.Errorf("plan = %+v, want the gap's line drafted", p)
	}
}

// A film whose language is not told, or that is translated again, has no gaps heard.
func TestGapsAreNotHeardWithoutALanguageOrInACopy(t *testing.T) {
	job, _ := makeJob(t)
	f := &gapFilm{makeFilm: &makeFilm{length: 60 * time.Second}}
	if done, _ := makeFilmOf(t, f, job, 0); done.Stage != core.StageComplete || len(f.asked) != 0 {
		t.Fatalf("job ended %s: %v, gaps asked %v", done.Stage, done.Err, f.asked)
	}
	job, _ = makeJob(t)
	f = &gapFilm{makeFilm: &makeFilm{length: 60 * time.Second, language: "ja"}}
	done, _ := makeFilmOf(t, f, job, 0)
	asked := len(f.asked)
	done.Redo, done.RedoLanguage, done.Stage = core.RedoTranslation, "English", core.StageQueued
	again := Make(context.Background(), f, done, "English", "mac", From(0), func(core.Job) {})
	if again.Stage != core.StageComplete || len(f.asked) != asked {
		t.Fatalf("job ended %s: %v, gaps asked %d times, %d before", again.Stage, again.Err, len(f.asked), asked)
	}
}

// A done film made before its gaps were heard gets the lines they hold, translated, beside those it has, which are not sent again and stay final.
func TestADoneFilmGetsTheLinesItMissed(t *testing.T) {
	job, video := makeJob(t)
	f := &gapFilm{makeFilm: &makeFilm{length: 330 * time.Second, language: "ja"}, gapSays: []core.Segment{gapSeg(14, 17, "said on the phone"), gapSeg(325, 328, "said at the end")}}
	done := Make(WithReview(context.Background(), core.ProofAutoAll), f.makeFilm, job, "简体中文", "mac", From(0), func(core.Job) {})
	if done.Stage != core.StageComplete || !done.MayHoldMissedLines() {
		t.Fatalf("job ended %s: %v, may hold missed lines %v", done.Stage, done.Err, done.MayHoldMissedLines())
	}
	before, _ := track.Read(video)
	was := before.View()
	f.translated = nil

	redo := done
	redo.Redo, redo.Stage = core.RedoGaps, core.StageQueued
	// It stops partway the first time, and goes on from there.
	ctx, stop := context.WithCancel(context.Background())
	stopped := Make(ctx, f, redo, "简体中文", "mac", From(0), func(j core.Job) {
		if len(f.asked) == 1 {
			stop()
		}
	})
	if stopped.Stage != core.StageFailed || len(f.asked) == 0 {
		t.Fatalf("stopped job ended %s after %d blocks", stopped.Stage, len(f.asked))
	}
	again := Make(context.Background(), f, redo, "简体中文", "mac", From(0), func(core.Job) {})
	if again.Stage != core.StageComplete || again.Untranslated != 0 || !again.GapsHeard || again.MayHoldMissedLines() || again.Redo != "" {
		t.Fatalf("job ended %+v", again)
	}
	doc, _ := track.Read(video)
	lines := doc.View()
	if len(lines) != len(was)+2 {
		t.Fatalf("%d lines, want %d and the two missed", len(lines), len(was))
	}
	drafts := DraftSpans(doc, "简体中文")
	for _, l := range was {
		at := slices.IndexFunc(lines, func(n track.Line) bool { return n.ID == l.ID })
		if at < 0 || lines[at] != l {
			t.Errorf("line %+v changed", l)
		}
		if drafts[core.Span{Start: l.Start, End: l.End}] {
			t.Errorf("line at %v is a draft again", l.Start)
		}
	}
	for _, batch := range f.translated {
		for _, text := range batch {
			if text != "said on the phone" && text != "said at the end" {
				t.Errorf("%q was translated again", text)
			}
		}
	}
	data, _ := os.ReadFile(again.SubtitlePath)
	if !strings.Contains(string(data), "译:said on the phone\nsaid on the phone") {
		t.Errorf("the subtitles lack the line: %s", data)
	}
}

// A film in its own language gets the lines it missed without an AI service, and none translated.
func TestAFilmInItsOwnLanguageGetsTheLinesItMissed(t *testing.T) {
	job, _ := makeJob(t)
	f := &gapFilm{makeFilm: &makeFilm{length: 60 * time.Second, language: "zh", say: func(at time.Duration) string { return "这是第 " + at.String() }}, gapSays: []core.Segment{gapSeg(14, 17, "电话里说的话")}}
	done, _ := makeFilmOf(t, f.makeFilm, job, 0)
	if !done.SameLanguage {
		t.Fatalf("job = %+v", done)
	}
	f.translated = nil
	done.Redo, done.Stage = core.RedoGaps, core.StageQueued
	again, _ := makeFilmOf(t, f, done, 0)
	data, _ := os.ReadFile(again.SubtitlePath)
	if again.Stage != core.StageComplete || len(f.translated) != 0 || !strings.Contains(string(data), "电话里说的话") {
		t.Fatalf("job ended %s: %v, translated %v", again.Stage, again.Err, f.translated)
	}
}
