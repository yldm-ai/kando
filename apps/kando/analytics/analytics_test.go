package analytics

import (
	"testing"

	"kando/packages/core"
)

func names(events []Event) []string {
	var out []string
	for _, e := range events {
		out = append(out, e.Name)
	}
	return out
}

func TestJobEvents(t *testing.T) {
	link := "https://www.youtube.com/watch?v=abc"
	queued := core.Job{ID: "1", Source: link, Language: "zh-Hans", Stage: core.StageQueued}
	if got := names(JobEvents(Job{}, false, queued)); len(got) != 1 || got[0] != "film_imported" {
		t.Fatalf("a new job: %v", got)
	}
	e := JobEvents(Job{}, false, queued)[0]
	if e.Props["source_type"] != "youtube" || e.Props["target_language"] != "zh-Hans" {
		t.Fatalf("film_imported %v", e.Props)
	}
	for _, props := range []map[string]any{e.Props} {
		for _, v := range props {
			if v == link {
				t.Fatal("the link was sent")
			}
		}
	}
	// A video of the folder's, a done film read back and a film made again are not imports.
	for _, job := range []core.Job{
		{ID: "2", Source: link, Stage: core.StageQueued, FromFolder: true},
		{ID: "3", Source: link, Stage: core.StageComplete},
		{ID: "4", Source: link, Stage: core.StageQueued, Redo: core.RedoTranslation},
	} {
		if got := JobEvents(Job{}, false, job); len(got) != 0 {
			t.Errorf("job %s: %v", job.ID, names(got))
		}
	}

	transcribing := core.Job{ID: "1", Source: link, Language: "zh-Hans", Stage: core.StageTranscribing}
	heard := transcribing
	heard.Stage, heard.Transcribed, heard.SpokenLanguage = core.StageTranslating, true, "ja"
	if got := names(JobEvents(JobOf(transcribing), true, heard)); len(got) != 1 || got[0] != "transcription_completed" {
		t.Fatalf("transcribed: %v", got)
	}
	if got := JobEvents(JobOf(heard), true, heard); len(got) != 0 {
		t.Fatalf("no change: %v", names(got))
	}

	done := heard
	done.Stage = core.StageComplete
	got := JobEvents(JobOf(heard), true, done)
	if names(got) == nil || names(got)[0] != "translation_completed" {
		t.Fatalf("completed: %v", names(got))
	}
	if p := got[0].Props; p["spoken_language"] != "ja" || p["target_language"] != "zh-Hans" || p["untranslated"] != false {
		t.Fatalf("translation_completed %v", p)
	}
	// Not when the film was heard in its subtitles' language, its translation failed, it only downloaded its video, or it failed.
	same := done
	same.SameLanguage = true
	failedTranslation := done
	failedTranslation.TranslationErr = "no AI service"
	video := heard
	video.Redo = core.RedoVideo
	failed := heard
	failed.Stage = core.StageFailed
	for name, c := range map[string]struct {
		was Job
		job core.Job
	}{
		"same language":      {JobOf(heard), same},
		"translation failed": {JobOf(heard), failedTranslation},
		"video only":         {JobOf(video), done},
		"failed":             {JobOf(heard), failed},
		"already done":       {JobOf(done), done},
	} {
		if got := JobEvents(c.was, true, c.job); len(got) != 0 {
			t.Errorf("%s: %v", name, names(got))
		}
	}
}
