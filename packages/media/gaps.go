package media

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"

	"kando/packages/core"
	"kando/packages/track"
)

// 空段复听：人声检测认不出电话里的声音、压低的独白、念诗和唱歌，这些地方整段没有字幕。整片听完后，把没有字幕的地方不经检测、换两种切法各听一遍：真有人说的话两遍听到的字基本一样，whisper 在没人说话处编的话换个切法就变。

// gapHearer is a Pipeline that hears the parts of a video its Hear left without a line, as Tools does (HearGaps).
type gapHearer interface {
	hearsGaps(ctx context.Context) bool
	HearGaps(ctx context.Context, videoPath string, gaps []core.Span, heard func(core.Segment)) error
}

const (
	// gapShortest is the shortest time without a line that is heard again: less holds no more than a word, which is not told from what whisper makes up.
	gapShortest = 1500 * time.Millisecond
	// gapSyllables is the least a line heard in a gap must say: the shorter ones, as "はい" or "Thank you", are what whisper says over any sound, both times it hears it.
	gapSyllables = 4
	// gapLetters is the fewest different characters a line heard in a gap is written with: fewer write a gasp or a laugh drawn out, as "あああああ".
	gapLetters = 3
	// gapAgree is how much of a line the other hearing must have heard near it (said), within gapNear of it.
	gapAgree = 0.5
	gapNear  = 3 * time.Second
	// gapHeld is the least time a line heard in a gap shows within it: one that shows for less is the start of the line the gap ends at.
	gapHeld = 600 * time.Millisecond
	// gapRepeats is how many times one line heard in the film's gaps is taken for one whisper makes up.
	gapRepeats = 3
	// gapSlowest is the fewest syllables a second a line heard in a gap says: whisper says one line over and over through a sound it cannot read, which is made one line as long as all of them (collapseRepeats).
	gapSlowest = 1
)

// gapCut is a way the gaps are cut into the chunks whisper hears: the sound taken before and after each, and the longest chunk.
type gapCut struct{ before, after, longest time.Duration }

// gapCuts are the two ways the gaps are cut, as far apart as they can be while each keeps the words around a line: whisper starts at another moment and reads another stretch at once, so what it makes up over a sound comes out otherwise, and what is said does not.
var gapCuts = [2]gapCut{
	{200 * time.Millisecond, 200 * time.Millisecond, 25 * time.Second},
	{2 * time.Second, time.Second, 17 * time.Second},
}

// hearsGaps reports whether HearGaps can hear the parts of a video left without a line: where Hear hears its speech alone, as only there is a part left out for holding none.
func (t Tools) hearsGaps(ctx context.Context) bool { return t.hearsSpeech(ctx) }

// HearGaps hears gaps, parts of the video at videoPath in the film's order that hold no line, whole and twice, cut otherwise each time (gapCuts), and hands heard, in the film's time and within its gap, each line of the first hearing that the second heard too (gapLines). It needs the language of the film (withSpeechLanguage), as what whisper says where no one speaks is known by language (Tools.noVoice).
func (t Tools) HearGaps(ctx context.Context, videoPath string, gaps []core.Span, heard func(core.Segment)) error {
	gaps = slices.DeleteFunc(slices.Clone(gaps), func(g core.Span) bool { return g.End-g.Start < gapShortest })
	if len(gaps) == 0 {
		return nil
	}
	_, language := t.hearing(ctx)
	if language == "" || language == "auto" {
		return errors.New("the language of the film is not known")
	}
	dir, err := os.MkdirTemp("", "kando-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	from := max(gaps[0].Start-gapCuts[1].before, 0)
	to := gaps[len(gaps)-1].End + gapCuts[1].after
	audio := filepath.Join(dir, "gaps.wav")
	args := []string{"-nostdin", "-loglevel", "error", "-y", "-ss", ffmpegTime(from), "-i", videoPath, "-t", ffmpegTime(to - from), "-vn", "-ac", "1", "-ar", "16000", "-c:a", "pcm_s16le", audio}
	if _, err := runStage(ctx, t.FFmpeg, args...); err != nil {
		return err
	}
	pcm, err := readPCM(audio)
	if err != nil {
		return err
	}
	var hearings [2][]core.Segment
	again := gaps
	for i, cut := range gapCuts {
		chunks := cut.chunks(again, from, pcmLength(pcm))
		if err := t.hearChunks(ctx, dir, i, pcm, chunks, from, language, func(s core.Segment) { hearings[i] = append(hearings[i], s) }); err != nil {
			return err
		}
		// Only the gaps the first hearing heard a line in that may be kept are heard again: most hold none.
		again = slices.DeleteFunc(slices.Clone(gaps), func(g core.Span) bool { return len(gapSaid([]core.Span{g}, hearings[0])) == 0 })
	}
	for _, s := range gapLines(gaps, hearings[0], hearings[1]) {
		s.Text = NormalizePunctuation(s.Text)
		heard(s)
	}
	return nil
}

// chunks is gaps, in the film's time, as the chunks of a sound that starts at from and is length long, each gap cut evenly into as few as keep to c.longest. They are quiet (chunk.quiet): what whisper hears in them is kept only where a voice could say it (madeUp).
func (c gapCut) chunks(gaps []core.Span, from, length time.Duration) []chunk {
	var out []chunk
	for _, g := range gaps {
		start, end := max(g.Start-from-c.before, 0), min(g.End-from+c.after, length)
		if end <= start {
			continue
		}
		n := (end - start + c.longest - 1) / c.longest
		for i := range n {
			s := span{start + (end-start)*i/n, start + (end-start)*(i+1)/n}
			out = append(out, chunk{span: s, speech: []span{s}, quiet: true})
		}
	}
	return out
}

// gapLines is the lines of first someone says in gaps (gapSaid), of which second heard gapAgree at least within gapNear.
func gapLines(gaps []core.Span, first, second []core.Segment) []core.Segment {
	return slices.DeleteFunc(gapSaid(gaps, first), func(s core.Segment) bool { return said(s.Text, textsNear(s, second)) < gapAgree })
}

// textsNear is the texts of lines within gapNear of s.
func textsNear(s core.Segment, lines []core.Segment) []string {
	var near []string
	for _, o := range lines {
		if o.End > s.Start-gapNear && o.Start < s.End+gapNear {
			near = append(near, o.Text)
		}
	}
	return near
}

// gapSaid is the lines of first that fall in one of gaps, held to it, and that someone may say there: of gapSyllables at least, no slower than gapSlowest, of gapLetters at least and not said gapRepeats times over.
func gapSaid(gaps []core.Span, first []core.Segment) []core.Segment {
	times := map[string]int{}
	for _, s := range first {
		times[voiceless(s.Text)]++
	}
	var out []core.Segment
	for _, s := range first {
		n := syllables(withoutSounds(s.Text))
		if n < gapSyllables || n < gapSlowest*(s.End-s.Start).Seconds() || times[voiceless(s.Text)] >= gapRepeats || !variedLetters(s.Text) {
			continue
		}
		mid := (s.Start + s.End) / 2
		at := slices.IndexFunc(gaps, func(g core.Span) bool { return mid >= g.Start && mid < g.End })
		if at < 0 {
			continue
		}
		s.Start, s.End = max(s.Start, gaps[at].Start), min(s.End, gaps[at].End)
		if s.End-s.Start >= gapHeld {
			out = append(out, s)
		}
	}
	return out
}

// variedLetters reports whether text is written with gapLetters different characters or more.
func variedLetters(text string) bool {
	letters := map[rune]bool{}
	for _, r := range voiceless(text) {
		letters[r] = true
	}
	return len(letters) >= gapLetters
}

// said is how much of text is in heard, from 0 to 1: of its words, or, where its script writes no spaces between them, of its pairs of characters next to each other.
func said(text string, heard []string) float64 {
	have := map[string]int{}
	for _, h := range heard {
		for _, u := range saidUnits(h) {
			have[u]++
		}
	}
	units := saidUnits(text)
	n := 0
	for _, u := range units {
		if have[u] > 0 {
			have[u]--
			n++
		}
	}
	return float64(n) / float64(max(1, len(units)))
}

// saidUnits is what said compares of text: its words in lower case, and the pairs of characters of a run of a script written without spaces.
func saidUnits(text string) []string {
	var out []string
	for _, word := range strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsMark(r) && !unicode.IsNumber(r) }) {
		runes := []rune(word)
		if len(runes) < 2 || !slices.ContainsFunc(runes, unspaced) {
			out = append(out, word)
			continue
		}
		for i := range len(runes) - 1 {
			out = append(out, string(runes[i:i+2]))
		}
	}
	return out
}

// heardGaps is the lines heard in the gaps of unit's block, or why they were not.
type heardGaps struct {
	unit  track.Unit
	lines []core.Segment
	err   error
}

// gapsOf is the parts of the film, length long, that generation gen holds no line over and that start in unit's block, each whole, though it reach into the next, so a line said across two blocks is not cut between them.
func (m *making) gapsOf(gen string, unit track.Unit, length time.Duration) []core.Span {
	from, _ := unit.Span()
	to := from + track.Block*track.Cell
	var out []core.Span
	at := time.Duration(0)
	gap := func(end time.Duration) {
		if end > at && at >= from && at < to {
			out = append(out, core.Span{Start: at, End: end})
		}
	}
	for _, l := range m.doc.Lines(gen) {
		gap(l.Start)
		at = max(at, l.End)
	}
	gap(length)
	return out
}

// hearGaps hears gaps, those of unit's block.
func (m *making) hearGaps(ctx context.Context, unit track.Unit, gaps []core.Span) heardGaps {
	out := heardGaps{unit: unit}
	out.err = m.p.(gapHearer).HearGaps(ctx, m.hearFrom, gaps, func(s core.Segment) { out.lines = append(out.lines, s) })
	return out
}

// commitGaps writes the lines heard in the gaps of a block, marked as heard so (track.GapSource), then that its gaps are heard, at once. It leaves out a line another shows over by now, one a line beside its gap says already, as both hearings hear the start of the line the gap ends at, and one the film's gaps held gapRepeats-1 times.
func (m *making) commitGaps(gen string, g heardGaps) {
	have := m.doc.Lines(gen)
	originals := track.Originals(have)
	inGap := m.gapLineIDs()
	times := map[string]int{}
	for _, l := range have {
		if inGap[l.ID] {
			times[voiceless(l.Original.Text)]++
		}
	}
	var events []track.Event
	for _, s := range g.lines {
		text := voiceless(s.Text)
		if overlapsAny(s, have) || said(s.Text, textsNear(s, originals)) >= gapAgree || times[text] >= gapRepeats-1 {
			continue
		}
		times[text]++
		id := track.NewID()
		events = append(events,
			track.Event{Kind: track.KindLine, Gen: gen, Line: id, Start: s.Start.Milliseconds(), End: s.End.Milliseconds()},
			track.Event{Kind: track.KindRev, Line: id, Side: track.Original, Layer: track.LayerHeard, Text: s.Text, Source: track.GapSource},
		)
	}
	m.append(append(events, g.unit.Made())...)
}

// errNoGapHearing is why a RedoGaps job fails where the speech is not found before it is heard (Tools.hearsSpeech).
var errNoGapHearing = errors.New("this whisper-cli cannot find speech, which hearing a film's gaps needs")

// fillGaps hears the gaps of job's done film, whose document is doc and which shows gen, a block at a time from where watch says it is watched, and writes the lines heard into gen (commitGaps), beside those it has. A block whose gaps were heard already, as by a job stopped partway, is passed over. It returns the document with them.
func fillGaps(ctx context.Context, p Pipeline, job *core.Job, doc track.Doc, gen, device string, watch Watcher, report func(core.Job)) (track.Doc, error) {
	g, ok := p.(gapHearer)
	if !ok || !g.hearsGaps(ctx) {
		return doc, errNoGapHearing
	}
	language := cmpOr(job.SpeechLanguage, job.SpokenLanguage)
	ctx = withSpeechLanguage(ctx, language)
	length := p.Length(ctx, job.VideoPath)
	if length <= 0 {
		return doc, errors.New("the length of the video is not known")
	}
	m := &making{ctx: ctx, p: p, job: job, base: job.FileBase(), hearFrom: job.VideoPath, device: device, doc: doc}
	const block = track.Block * track.Cell
	blocks := int((length + block - 1) / block)
	first := min(int(watch.Playhead()/block), blocks-1)
	job.Stage, job.Progress = core.StageTranscribing, core.Progress{}
	started := time.Now()
	for i := range blocks {
		if err := ctx.Err(); err != nil {
			return m.doc, err
		}
		progress := core.Fraction(float64(i) / float64(blocks))
		progress.Started = started
		job.Progress = progress
		report(*job)
		unit := track.Unit{Work: track.WorkGaps, Gen: gen, Cell: (first + i) % blocks * track.Block, Key: language + speechHearing}
		if m.made(unit) {
			continue
		}
		heard := m.hearGaps(ctx, unit, m.gapsOf(gen, unit, length))
		if heard.err != nil {
			return m.doc, heard.err
		}
		if m.commitGaps(gen, heard); m.writeErr != nil {
			return m.doc, m.writeErr
		}
	}
	return m.doc, nil
}

// made reports whether the film's document holds the record that u was made.
func (m *making) made(u track.Unit) bool {
	want := u.Made()
	return slices.ContainsFunc(m.doc.Events, func(e track.Event) bool {
		return e.Kind == want.Kind && e.Source == want.Source && e.Gen == want.Gen && e.Start == want.Start && e.Key == want.Key
	})
}

// gapLineIDs is the lines heard in the gaps of the film (commitGaps), which are drafted apart from the others (track.WorkGapDraft).
func (m *making) gapLineIDs() map[string]bool {
	out := map[string]bool{}
	for _, e := range m.doc.Events {
		if e.Kind == track.KindRev && e.Layer == track.LayerHeard && e.Source == track.GapSource {
			out[e.Line] = true
		}
	}
	return out
}
