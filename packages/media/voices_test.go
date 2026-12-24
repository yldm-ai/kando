package media

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"kando/packages/core"
)

// hearLanguages is the language each line of a 60-second film in Chinese is heard in, in order, by tools whose whisper-cli answers as fake says.
func hearLanguages(t *testing.T, ctx context.Context, tools Tools) []string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(tools.WhisperModel), 0o755); err != nil {
		t.Fatal(err)
	}
	var in []string
	last := time.Duration(-1)
	language, err := tools.Hear(ctx, filepath.Join(t.TempDir(), "film.mkv"), 0, 50*time.Second, func(s core.Segment) {
		if s.Start < last {
			t.Errorf("a line at %v came after one at %v", s.Start, last)
		}
		last = s.Start
		in = append(in, s.Text)
		// A line in another language than the film's says so.
		if want := strings.ReplaceAll(s.Text, "zh", ""); s.Language != want {
			t.Errorf("a line heard in %q is said to be in %q", s.Text, s.Language)
		}
	})
	if err != nil || language != "zh" {
		t.Fatalf("heard in %q (%v)", language, err)
	}
	return in
}

func TestHearHearsEachVoiceInItsOwnLanguage(t *testing.T) {
	fake := fakeTool{Says: "-l", Speech: [][2]float64{{2, 5}, {5.5, 9}, {15, 18}, {25, 28}, {35, 38}}, Voices: []string{"zh (p = 0.990000)", "en (p = 0.990000)", "ja (p = 0.950000)", "ja (p = 0.890000)", "zh (p = 0.990000)"}}
	zh := withSpeechLanguage(context.Background(), "zh")
	// The first two are said half a second apart and are cut apart; whisper is not sure enough of the fourth, which no voice is near, so it is heard as the film is.
	if got, want := hearLanguages(t, zh, speechTools(t, fake)), []string{"zh", "en", "ja", "zh", "zh"}; !slices.Equal(got, want) {
		t.Fatalf("heard in %q, want %q", got, want)
	}
	// The language named for the film is the one all of it is heard in.
	if got, want := hearLanguages(t, withOneLanguage(zh), speechTools(t, fake)), []string{"zh", "zh", "zh", "zh"}; !slices.Equal(got, want) {
		t.Fatalf("heard in %q, want %q", got, want)
	}
}

func TestHearHearsAllInTheFilmsLanguageWhenVoicesCannotBeTold(t *testing.T) {
	speech := [][2]float64{{2, 5}, {15, 18}, {25, 28}, {35, 38}}
	sure := "en (p = 0.990000)"
	want := []string{"zh", "zh", "zh", "zh"}
	zh := withSpeechLanguage(context.Background(), "zh")
	t.Run("an answer missing", func(t *testing.T) {
		tools := speechTools(t, fakeTool{Says: "-l", Speech: speech, Voices: []string{sure, "failed", sure, sure}})
		if got := hearLanguages(t, zh, tools); !slices.Equal(got, want) {
			t.Fatalf("heard in %q", got)
		}
		if !tools.tellsVoices(zh, "zh") {
			t.Fatal("told no more after one failure")
		}
	})
	t.Run("too slow", func(t *testing.T) {
		tools := speechTools(t, fakeTool{Says: "-l", Speech: speech, Voices: []string{sure, sure, sure, sure}, VoiceTakes: 700})
		if got := hearLanguages(t, zh, tools); !slices.Equal(got, want) {
			t.Fatalf("heard in %q", got)
		}
		if tools.tellsVoices(zh, "zh") {
			t.Fatal("still told by a whisper-cli that is too slow")
		}
	})
	t.Run("a language not offered", func(t *testing.T) {
		tools := speechTools(t, fakeTool{Says: "-l", Speech: speech, Voices: []string{"yue (p = 0.990000)", "yue (p = 0.990000)"}})
		if got := hearLanguages(t, zh, tools); !slices.Equal(got, want) {
			t.Fatalf("heard in %q", got)
		}
	})
}

func TestInOwnLanguageLeavesAFilmInOneLanguageAsItWas(t *testing.T) {
	tools := speechTools(t, fakeTool{Voices: slices.Repeat([]string{"zh (p = 0.990000)"}, 20)})
	pcm := make([]byte, 60*pcmBytesPerSecond)
	chunks := withQuiet(packChunks([]span{{sec(1), sec(19)}, {sec(19.5), sec(21)}, {sec(30), sec(31)}}, span{0, sec(60)}), []span{{sec(40), sec(44)}}, span{0, sec(60)})
	got, err := tools.inOwnLanguage(context.Background(), t.TempDir(), pcm, chunks, "zh")
	if err != nil || !slices.EqualFunc(got, chunks, sameChunk) {
		t.Fatalf("chunks %+v (%v), want %+v", got, err, chunks)
	}
}

func sameChunk(a, b chunk) bool {
	return a.span == b.span && a.quiet == b.quiet && a.language == b.language && slices.Equal(a.speech, b.speech)
}

// A stretch of speech with no pause in it is cut in the quietest moment near where the language turns, and a quiet voice between two in another language is heard in theirs.
func TestInOwnLanguageCutsWhereTheLanguageTurns(t *testing.T) {
	// 20 seconds of speech, told in four windows of 5; the sound is loud but for a moment at 10.8 s.
	pcm := []byte(strings.Repeat("\x00\x40", 40*16000))
	clear(pcmSlice(pcm, span{sec(10.8), sec(11)}))
	tools := speechTools(t, fakeTool{Voices: []string{"zh (p = 0.990000)", "zh (p = 0.500000)", "en (p = 0.990000)", "en (p = 0.990000)", "en (p = 0.990000)"}})
	chunks := []chunk{
		{span: span{0, sec(20.3)}, speech: []span{{0, sec(20)}}},
		{span: span{sec(22), sec(25)}, speech: []span{{sec(22.3), sec(24.7)}}, quiet: true},
		{span: span{sec(27.7), sec(31.3)}, speech: []span{{sec(28), sec(31)}}},
	}
	got, err := tools.inOwnLanguage(context.Background(), t.TempDir(), pcm, chunks, "zh")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 4 {
		t.Fatalf("chunks %+v", got)
	}
	cut := got[0].to
	if cut < sec(10.8) || cut > sec(11) {
		t.Fatalf("cut at %v", cut)
	}
	want := []chunk{
		{span: span{0, cut}, speech: []span{{0, cut}}},
		{span: span{cut, sec(20.3)}, speech: []span{{cut, sec(20)}}, language: "en"},
		{span: span{sec(22), sec(25)}, speech: chunks[1].speech, quiet: true, language: "en"},
		{span: chunks[2].span, speech: chunks[2].speech, language: "en"},
	}
	if !slices.EqualFunc(got, want, sameChunk) {
		t.Fatalf("chunks %+v, want %+v", got, want)
	}
}

func TestLikeNearestTakesTheLanguageOfTheSpeechBesideIt(t *testing.T) {
	at := func(from, to float64, language string) voice { return voice{span{sec(from), sec(to)}, language} }
	voices := []voice{
		at(0, 2, "en"), at(2.5, 3, ""), at(4, 6, "zh"), // nearer the first
		at(7, 8, ""), at(9, 10, "en"), // as near to both
		at(10.5, 11, ""), at(11.5, 12, ""), // the last of a run, through one not told
		at(20, 21, ""), // alone
	}
	likeNearest(voices, "zh")
	var got []string
	for _, v := range voices {
		got = append(got, v.language)
	}
	if want := []string{"en", "en", "zh", "zh", "en", "en", "en", "zh"}; !slices.Equal(got, want) {
		t.Fatalf("languages %q, want %q", got, want)
	}
}

func TestVoiceWindowsCutsOnlyLongSpeech(t *testing.T) {
	if got := voiceWindows(span{sec(1), sec(9)}); !slices.Equal(got, []span{{sec(1), sec(9)}}) {
		t.Fatalf("windows %v", got)
	}
	if got := voiceWindows(span{sec(1), sec(10)}); !slices.Equal(got, []span{{sec(1), sec(5.5)}, {sec(5.5), sec(10)}}) {
		t.Fatalf("windows %v", got)
	}
}
