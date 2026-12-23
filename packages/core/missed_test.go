package core

import "testing"

func TestAFilmMayHoldMissedLines(t *testing.T) {
	heard := Job{Stage: StageComplete, Transcribed: true, VideoPath: "/v.mp4", SpokenLanguage: "ja"}
	if !heard.MayHoldMissedLines() {
		t.Error("a film heard before gaps were may not")
	}
	for name, change := range map[string]func(*Job){
		"its gaps heard":                func(j *Job) { j.GapsHeard = true },
		"still being made":              func(j *Job) { j.Stage = StageTranslating },
		"not heard":                     func(j *Job) { j.Transcribed = false },
		"its site's subtitles":          func(j *Job) { j.PlatformSubtitles = true },
		"no video kept":                 func(j *Job) { j.SubtitlesOnly = true },
		"a media source's":              func(j *Job) { j.Linked = true },
		"spoken in a language not told": func(j *Job) { j.SpokenLanguage = "" },
	} {
		j := heard
		if change(&j); j.MayHoldMissedLines() {
			t.Errorf("a film %s may", name)
		}
	}
}
