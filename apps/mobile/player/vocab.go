package player

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"kando/apps/mobile/cues"
	"kando/apps/mobile/learning"
	"kando/apps/mobile/locales"
	"kando/apps/mobile/theme"
	"kando/packages/core/segment"
	kstudy "kando/packages/study"
	"kando/packages/sync"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

// filmWord is a word of the film as the Words tab lists it: the word as the vocabulary lists it, its dictionary form, else as tapped; tapped as it reads in the line it was looked up in, line, -1 when the film has that line no more; what the computer answered of it; and whether it is in the vocabulary. How many times the film says it is counted apart, off the UI's goroutine (play.timesSaid).
type filmWord struct {
	word, tapped string
	entry        sync.WordEntry
	line         int
	saved        bool
}

// filmWords are the words of the film: those looked up in its lines on the phone and those of the vocabulary looked up in it, on any device, each once, in the order the film says them. Read it in a binding.
func (p *play) filmWords() []filmWord {
	list := p.list()
	if len(list) == 0 {
		return nil
	}
	f, _ := p.s.LinesFilm(p.key)
	originals := make([]string, len(list))
	for i, c := range list {
		originals[i] = strings.TrimSpace(c.Original)
	}
	lineOf := func(original string) int { return slices.Index(originals, strings.TrimSpace(original)) }
	byKey := map[string]int{}
	var out []filmWord
	add := func(w filmWord) {
		k := kstudy.WordKey(w.word)
		if k == "" {
			return
		}
		if i, ok := byKey[k]; ok {
			out[i].saved = out[i].saved || w.saved
			return
		}
		byKey[k] = len(out)
		out = append(out, w)
	}
	vocab := p.s.Vocabulary(p.key)
	inVocab := func(word string) bool {
		k := kstudy.WordKey(word)
		return slices.ContainsFunc(vocab, func(it learning.Item) bool { return kstudy.WordKey(it.Text) == k })
	}
	for _, l := range p.s.LookedUp(p.key, originals) {
		word := cmp.Or(strings.TrimSpace(l.Entry.Word), l.Word)
		add(filmWord{word: word, tapped: l.Word, entry: l.Entry, line: lineOf(l.Line), saved: inVocab(word)})
	}
	for _, it := range vocab {
		if it.Film != f.Film.ID {
			continue
		}
		line := lineOf(it.Context)
		if line < 0 {
			line = cues.Index(list, it.Start)
		}
		add(filmWord{word: it.Text, tapped: it.Text, entry: sync.WordEntry{Word: it.Text, Reading: it.Reading, Meaning: it.Meaning}, line: line, saved: true})
	}
	slices.SortStableFunc(out, func(a, b filmWord) int {
		// A word whose line is gone goes last.
		la, lb := a.line, b.line
		if la < 0 {
			la = len(list)
		}
		if lb < 0 {
			lb = len(list)
		}
		return la - lb
	})
	return out
}

// wordCounts is how many times lines say each word, by its key (kstudy.WordKey), each line cut into its words as tokens cuts it (segment.Words, which calls loaded once a dictionary it needs is read). It runs off the UI's goroutine (play.said) and stops with ctx's error once a newer count is wanted.
func wordCounts(ctx context.Context, lines []cues.Cue, loaded func()) (map[string]int, error) {
	counts := map[string]int{}
	for _, c := range lines {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		for _, tok := range segment.Words(strings.TrimSpace(c.Original), loaded) {
			if k := kstudy.WordKey(tok.Text); tok.Word && k != "" {
				counts[k]++
			}
		}
	}
	return counts, nil
}

// timesSaid is how many times the film's lines say one of words, in whatever case, once they are cut (play.said); 0 until then. Read it in a binding.
func (p *play) timesSaid(words ...string) int {
	counts, _ := p.said.Get()
	var keys []string
	n := 0
	for _, w := range words {
		if k := kstudy.WordKey(w); k != "" && !slices.Contains(keys, k) {
			keys = append(keys, k)
			n += counts[k]
		}
	}
	return n
}

// inVocabulary reports whether the word looked up in the card is in the vocabulary. Read it in a binding.
func (w *words) inVocabulary() bool {
	l := w.lookup.Get()
	_, ok := w.p.s.VocabularyWord(w.p.key, cmp.Or(strings.TrimSpace(l.entry.Word), l.word))
	return ok
}

// toggleWord puts word, tapped in line i as e answers it, in the vocabulary, or takes it out, and says which.
func (p *play) toggleWord(word string, e sync.WordEntry, i int) {
	if !p.s.Studyable(p.key) {
		p.say("word", locales.PlayerCannotAddWord(p.cx))
		return
	}
	shown := cmp.Or(strings.TrimSpace(e.Word), strings.TrimSpace(word))
	if p.s.ToggleWord(p.key, word, e, p.studyCue(i)) {
		p.say("word", locales.PlayerWordAdded(p.cx, shown))
		return
	}
	p.say("word", locales.PlayerWordRemoved(p.cx, shown))
}

// vocabButton is the button of the word card that puts the word looked up in the vocabulary, on the accent, or, once it is in, takes it out, on the fill, once the computer has answered: height tall, radius round, its text size big.
func vocabButton(cx *core.Scope, p *play, w *words, height, radius, size core.Points) core.Node {
	colors := ui.ColorsOf(cx)
	press := func(core.PressEvent) {
		l := w.lookup.GetUntracked()
		p.toggleWord(l.word, l.entry, l.line)
	}
	text := func() string {
		if w.inVocabulary() {
			return locales.PlayerWordInVocabulary(cx)
		}
		return locales.PlayerWordAdd(cx)
	}
	return core.Show{When: w.answered, Then: func(cx *core.Scope) core.Node {
		return base.Button{TestID: "player-word-vocab", LabelFunc: text, Selected: w.inVocabulary, OnPress: press,
			Style: core.Style{FlexGrow: 1, FlexBasis: core.Pt(0), MinWidth: core.Pt(0), Height: core.Pt(height), Padding: core.Symmetric(0, 12), CornerRadius: radius, BorderCurve: core.BorderCurveContinuous,
				AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Active: &core.Style{Opacity: core.Alpha(0.7)}},
			StyleFunc: func() core.Style {
				if w.inVocabulary() {
					return core.Style{Background: colors.Inset(), Color: colors.Text()}
				}
				return core.Style{Background: colors.Accent(), Color: colors.OnAccent()}
			},
			Children: []core.Node{core.Text{ContentFunc: text, MaxLines: 1, Style: core.Style{FontSize: size, LineHeight: size + 5, FontWeight: core.FontWeightBold}}}}
	}}
}

// wordsPage is the Words tab: the words of the film looked up or in the vocabulary, each with its reading, its meaning and how many times the film says it, and a round button that puts it in the vocabulary or takes it out; a tap shows its card.
func wordsPage(cx *core.Scope, p *play, w *words) core.Node {
	all := func() []filmWord { return p.filmWords() }
	said := func(fw filmWord) int { return p.timesSaid(fw.tapped, fw.word) }
	return core.Scroll{TestID: "player-words", Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1)}, Children: []core.Node{
		core.View{Style: core.Style{Padding: core.Edges{Top: 12, Right: 8, Bottom: 16, Left: 8}}, Children: []core.Node{
			core.Show{When: func() bool { return len(all()) == 0 },
				Then: func(cx *core.Scope) core.Node {
					return core.Text{TestID: "player-words-empty", ContentFunc: func() string { return locales.PlayerWordsEmpty(cx) }, Style: core.Style{FontSize: 13, LineHeight: 18, Padding: core.Symmetric(0, 10), Color: faint(0.55)}}
				},
				Else: func(cx *core.Scope) core.Node {
					return core.Text{TestID: "player-words-intro", ContentFunc: func() string { return locales.PlayerWordsIntro(cx) }, Style: core.Style{FontSize: 12, LineHeight: 16, Padding: core.Edges{Left: 10, Right: 10, Bottom: 4}, Color: faint(0.55)}}
				}},
			core.Each(all, func(fw filmWord) string { return kstudy.WordKey(fw.word) }, func(cx *core.Scope, fw func() filmWord, _ func() int) core.Node {
				return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 10, MinHeight: core.Pt(58), Padding: core.Symmetric(9, 10)},
					Children: []core.Node{
						core.View{TestID: "player-film-word", Role: core.RoleButton, LabelFunc: func() string { return fw().word },
							OnPress: func(core.PressEvent) {
								if x := fw(); x.line >= 0 {
									w.look(x.line, x.tapped)
								}
							},
							Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), Gap: 2, Active: &core.Style{Opacity: core.Alpha(0.7)}},
							Children: []core.Node{
								core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignBaseline, Gap: 8}, Children: []core.Node{
									core.Text{ContentFunc: func() string { return fw().word }, MaxLines: 1, Style: core.Style{FontSize: 16, LineHeight: 21, FontWeight: core.FontWeightBold, FlexShrink: core.Shrink(1), Color: theme.PlayerInk}},
									core.Text{ContentFunc: func() string { return fw().entry.Reading }, MaxLines: 1, Style: core.Style{FontSize: 12, LineHeight: 16, FlexShrink: core.Shrink(1), Color: faint(0.5)}},
								}},
								core.Show{When: func() bool { return fw().entry.Meaning != "" }, Then: func(cx *core.Scope) core.Node {
									return core.Text{ContentFunc: func() string { return fw().entry.Meaning }, MaxLines: 2, Style: core.Style{FontSize: 13, LineHeight: 18, Color: faint(0.7)}}
								}},
							}},
						core.Show{When: func() bool { return said(fw()) > 0 }, Then: func(cx *core.Scope) core.Node {
							return core.Text{ContentFunc: func() string { return locales.PlayerWordAppears(cx, said(fw())) }, MaxLines: 1, Style: core.Style{FontSize: 11, LineHeight: 14, Color: faint(0.5)}}
						}},
						base.Button{TestID: "player-film-word-star", Selected: func() bool { return fw().saved },
							LabelFunc: func() string {
								if fw().saved {
									return locales.PlayerWordRemoveNamed(cx, fw().word)
								}
								return locales.PlayerWordAddNamed(cx, fw().word)
							},
							OnPress: func(core.PressEvent) {
								x := fw()
								p.toggleWord(x.tapped, x.entry, x.line)
							},
							Style: core.Style{Width: core.Pt(34), Height: core.Pt(34), CornerRadius: 17, FlexShrink: core.NoShrink, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Active: &core.Style{Opacity: core.Alpha(0.7)}},
							StyleFunc: func() core.Style {
								if fw().saved {
									return core.Style{Background: theme.SubtitleYellow}
								}
								return core.Style{Background: faint(0.14)}
							},
							Children: []core.Node{core.Icon{SVGFunc: func() *core.SVG {
								if fw().saved {
									return lucide.Check()
								}
								return lucide.Plus()
							}, Style: core.Style{Width: core.Pt(18), Height: core.Pt(18)}, StyleFunc: func() core.Style {
								return core.Style{Color: func() core.Color {
									if fw().saved {
										return theme.PlayerOnLight
									}
									return theme.PlayerInk
								}()}
							}}}},
					}}
			}),
		}},
	}}
}
