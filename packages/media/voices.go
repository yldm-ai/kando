package media

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"kando/packages/core"
)

// Hearing each voice in its own language: whisper-cli hears a file in one language, and what is said in another it leaves out or makes up in the one it was told. So where a film's speech turns to another language, as a few lines of English in a Chinese film, Hear hears those lines in that one (inOwnLanguage).

const (
	// voiceSure is how sure whisper must be of the language of a stretch of speech for it to be heard in it rather than in the film's: over the speech of whole films in one language, it was never this sure of another.
	voiceSure = 0.9
	// voiceShortest is the shortest speech the language is told from: whisper mistakes that of shorter speech.
	voiceShortest = 1500 * time.Millisecond
	// voiceWhole is the longest stretch of speech whose language is told at once; a longer one may hold two people speaking two languages with no pause between them, so its language is told about every voiceWindow.
	voiceWhole  = 8 * time.Second
	voiceWindow = 5 * time.Second
	// voiceTurn is how far around the end of a window the turn from one language to the other is looked for, in the quietest voiceQuiet there.
	voiceTurn  = 1500 * time.Millisecond
	voiceQuiet = 100 * time.Millisecond
	// voiceSlow is the longest whisper-cli may take over a window: on a computer slower than that, telling the languages would take about as long as the hearing itself.
	voiceSlow = 500 * time.Millisecond
	// voiceTimed is how many windows, after the first, say how long whisper-cli takes over one.
	voiceTimed = 2
)

// voicesSlow holds, by whisper-cli and speech model, those that took longer than voiceSlow over a window, until Kando is started again.
var voicesSlow sync.Map

// errVoicesSlow is why the languages of a film's voices are not told: whisper-cli takes too long over them.
var errVoicesSlow = errors.New("whisper-cli is too slow to tell the language of each voice")

type oneLanguageKey struct{}

// withOneLanguage returns ctx telling Tools.Hear to hear the whole of the video in the language withSpeechLanguage names, as the user named it for this film.
func withOneLanguage(ctx context.Context) context.Context {
	return context.WithValue(ctx, oneLanguageKey{}, true)
}

// tellsVoices reports whether Hear tells the language of each voice of a film in language.
func (t Tools) tellsVoices(ctx context.Context, language string) bool {
	if one, _ := ctx.Value(oneLanguageKey{}).(bool); one || !KnownSpeechLanguage(language) {
		return false
	}
	_, slow := voicesSlow.Load(t.Whisper + "\x00" + t.WhisperModel)
	return !slow
}

// voice is a stretch of speech, and the language it is in: "" while it is not told.
type voice struct {
	span
	language string
}

// inOwnLanguage is chunks of the sound pcm of a film in language, those whose speech is in another heard in it (chunk.language), and one whose speech turns from one language to another cut where it does. The others are as they were, and so are all of them when the languages cannot be told.
func (t Tools) inOwnLanguage(ctx context.Context, dir string, pcm []byte, chunks []chunk, language string) ([]chunk, error) {
	if !t.tellsVoices(ctx, language) {
		return chunks, nil
	}
	var voices []voice
	// of is the chunk each of voices is in, and asked those whose language whisper is asked.
	var of, asked []int
	for i, c := range chunks {
		if c.quiet {
			continue
		}
		for _, s := range c.speech {
			for _, w := range voiceWindows(s) {
				if w.to-w.from >= voiceShortest {
					asked = append(asked, len(voices))
				}
				voices, of = append(voices, voice{span: w}), append(of, i)
			}
		}
	}
	if len(asked) == 0 {
		return chunks, nil
	}
	sounds := make([][]byte, len(asked))
	for i, v := range asked {
		sounds[i] = pcmSlice(pcm, voices[v].span)
	}
	told, err := t.tellVoices(ctx, dir, sounds)
	if err != nil {
		if ctx.Err() != nil {
			return nil, err
		}
		logf(ctx, "hear: all of this part is heard in %s: %v", language, err)
		return chunks, nil
	}
	foreign := false
	for i, v := range asked {
		if told[i].p < voiceSure {
			continue
		}
		// A language Kando does not offer to hear is as likely one close to the film's, as Cantonese is to Chinese, and is heard as the film's is.
		voices[v].language = language
		if KnownSpeechLanguage(told[i].language) {
			voices[v].language = told[i].language
		}
		foreign = foreign || voices[v].language != language
	}
	if !foreign {
		return chunks, nil
	}
	likeNearest(voices, language)
	perChunk := make([][]voice, len(chunks))
	for i, v := range voices {
		perChunk[of[i]] = append(perChunk[of[i]], v)
	}
	var out []chunk
	for i, c := range chunks {
		if !c.quiet {
			out = append(out, turns(pcm, c, perChunk[i], language)...)
			continue
		}
		// A quiet voice in the middle of a scene in another language is heard in it too.
		before, after := nearestVoice(voices, c.from, -1), nearestVoice(voices, c.to, 1)
		if before != nil && after != nil && before.language == after.language && before.language != language && after.from-before.to < 2*chunkMax {
			c.language = before.language
		}
		out = append(out, c)
	}
	return out, nil
}

// voiceWindows is s in the windows its language is told from: whole, or cut in equal parts of about voiceWindow.
func voiceWindows(s span) []span {
	length := s.to - s.from
	if length <= voiceWhole {
		return []span{s}
	}
	n := int((length + voiceWindow/2) / voiceWindow)
	out := make([]span, n)
	for i := range out {
		out[i] = span{s.from + length*time.Duration(i)/time.Duration(n), s.from + length*time.Duration(i+1)/time.Duration(n)}
	}
	return out
}

// likeNearest gives each of voices whose language is not told that of the nearest told in the same run of speech, with no pause of chunkGap in it: a short answer is in the language of what it answers. One as near to two languages, or in a run where none is told, is in language, the film's.
func likeNearest(voices []voice, language string) {
	told := make([]string, len(voices))
	for i, v := range voices {
		told[i] = v.language
	}
	near := func(i, step int) (string, time.Duration) {
		for j := i + step; j >= 0 && j < len(voices); j += step {
			a, b := voices[min(j, j-step)], voices[max(j, j-step)]
			if b.from-a.to >= chunkGap {
				break
			}
			if told[j] != "" {
				first, last := voices[min(i, j)], voices[max(i, j)]
				return told[j], last.from - first.to
			}
		}
		return "", math.MaxInt64
	}
	for i := range voices {
		if told[i] != "" {
			continue
		}
		before, back := near(i, -1)
		after, ahead := near(i, 1)
		switch {
		case before == after && before != "", back < ahead:
			voices[i].language = before
		case ahead < back:
			voices[i].language = after
		default:
			voices[i].language = language
		}
	}
}

// nearestVoice is the last of voices to end by at, for step -1, or the first to start from it, for step 1; nil when there is none.
func nearestVoice(voices []voice, at time.Duration, step int) *voice {
	if step > 0 {
		for i := range voices {
			if voices[i].from >= at {
				return &voices[i]
			}
		}
		return nil
	}
	for i := len(voices) - 1; i >= 0; i-- {
		if voices[i].to <= at {
			return &voices[i]
		}
	}
	return nil
}

// turns is c cut where its voices turn from one language to another: in the middle of the pause between them, or, with none, in the quietest moment about there. language is the film's, whose chunks name none.
func turns(pcm []byte, c chunk, voices []voice, language string) []chunk {
	named := func(l string) string {
		if l == language {
			return ""
		}
		return l
	}
	var out []chunk
	for i, v := range voices {
		if i > 0 && voices[i-1].language == v.language {
			last := &out[len(out)-1]
			if n := len(last.speech) - 1; last.speech[n].to == v.from {
				// Two windows of the same stretch of speech are the one stretch again.
				last.speech[n].to = v.to
			} else {
				last.speech = append(last.speech, v.span)
			}
			continue
		}
		next := chunk{span: span{c.from, c.to}, speech: []span{v.span}, language: named(v.language)}
		if i > 0 {
			last := &out[len(out)-1]
			end := &last.speech[len(last.speech)-1]
			cut := (end.to + v.from) / 2
			if end.to == v.from {
				cut = quietest(pcm, span{max(end.from, cut-voiceTurn), min(v.to, cut+voiceTurn)})
				end.to, next.speech[0].from = cut, cut
			}
			last.to, next.from = min(cut, end.to+chunkPad), max(cut, next.speech[0].from-chunkPad)
		}
		out = append(out, next)
	}
	return out
}

// quietest is the middle of the quietest voiceQuiet of s in the sound pcm.
func quietest(pcm []byte, s span) time.Duration {
	best, at := math.Inf(1), (s.from+s.to)/2
	for from := s.from; from+voiceQuiet <= s.to; from += voiceQuiet / 4 {
		sound := pcmSlice(pcm, span{from, from + voiceQuiet})
		loud := 0.0
		for i := 0; i+1 < len(sound); i += 2 {
			v := float64(int16(uint16(sound[i]) | uint16(sound[i+1])<<8))
			loud += v * v
		}
		if loud < best {
			best, at = loud, from+voiceQuiet/2
		}
	}
	return at
}

// toldVoice is the language whisper tells a sound as, and how sure it is of it.
type toldVoice struct {
	language string
	p        float64
}

// tellVoices has whisper-cli tell the language of each of sounds, repeated to fill the 30 seconds it tells it from. It stops with errVoicesSlow, and tells no more until Kando is started again, once whisper-cli takes longer than voiceSlow over one.
func (t Tools) tellVoices(ctx context.Context, dir string, sounds [][]byte) ([]toldVoice, error) {
	args := append(t.whisperBase("auto", WhisperPrompt(t.WhisperHints)), "-dl")
	for i, sound := range sounds {
		path := filepath.Join(dir, fmt.Sprintf("voice-%04d.wav", i))
		if err := writePCM(path, fill(sound, 30*time.Second)); err != nil {
			return nil, err
		}
		defer os.Remove(path)
		args = append(args, "-f", path)
	}
	run, stop := context.WithCancel(ctx)
	defer stop()
	var told []toldVoice
	var first time.Time
	slow := false
	follow := func(line string) {
		m := detectedSureLine.FindStringSubmatch(line)
		if m == nil {
			return
		}
		p, _ := strconv.ParseFloat(m[2], 64)
		told = append(told, toldVoice{m[1], p})
		// The first answer waits for the model to load, so the time is taken from it on.
		switch n := len(told) - 1; {
		case n == 0:
			first = time.Now()
		case n == min(voiceTimed, len(sounds)-1) && time.Since(first) > time.Duration(n)*voiceSlow:
			slow = true
			voicesSlow.Store(t.Whisper+"\x00"+t.WhisperModel, true)
			stop()
		}
	}
	_, _, err := runFollowing(run, true, follow, t.Whisper, args...)
	switch {
	case ctx.Err() != nil:
		return nil, ctx.Err()
	case slow:
		return nil, errVoicesSlow
	case err != nil:
		return nil, err
	case len(told) != len(sounds):
		// A sound whisper-cli could not read is not answered for, and nothing says which.
		return nil, fmt.Errorf("whisper-cli told the language of %d of %d sounds", len(told), len(sounds))
	}
	return told, nil
}

// hearVoices hears chunks as hearChunks does, each in its own language (chunk.language), which its lines say (core.Segment.Language), else in language: those in one language after another in one whisper-cli run, in the order they are said, as the lines must come in it.
func (t Tools) hearVoices(ctx context.Context, dir string, stage int, pcm []byte, chunks []chunk, from time.Duration, language string, heard func(core.Segment)) error {
	for i := 0; i < len(chunks); {
		n := i + 1
		for n < len(chunks) && chunks[n].language == chunks[i].language {
			n++
		}
		spoken, say := language, heard
		if in := chunks[i].language; in != "" {
			spoken = in
			say = func(s core.Segment) {
				s.Language = in
				heard(s)
			}
		}
		if i > 0 {
			// Each run's files are its own, so what one wrote is not read as what the next hears.
			var err error
			if dir, err = os.MkdirTemp(dir, "voices-*"); err != nil {
				return err
			}
		}
		if err := t.hearChunks(ctx, dir, stage, pcm, chunks[i:n], from, spoken, say); err != nil {
			return err
		}
		i = n
	}
	return nil
}
