package analytics

import (
	"path/filepath"

	"kando/packages/core"
)

// Event is an event to send: its name and its properties, none of which says what the film is.
type Event struct {
	Name  string
	Props map[string]any
}

// Job is what the events follow of a job on the shelf between two looks at it.
type Job struct {
	Stage       core.Stage
	Transcribed bool
	Redo        core.Redo
}

// JobOf is what the events follow of job.
func JobOf(job core.Job) Job {
	return Job{Stage: job.Stage, Transcribed: job.Transcribed, Redo: job.Redo}
}

// JobEvents are the events job's change since was says happened: known is false for a job the shelf did not hold at the last look.
//   - film_imported: a new job, a link or a video the user added, not a video of the library's folder taken in or a done film made again.
//   - transcription_completed: the job saved the speech it heard (core.Job.Transcribed).
//   - translation_completed: the job completed with its subtitles translated, not a film heard in the language of its subtitles, nor one whose translation failed or that only downloaded its video.
func JobEvents(was Job, known bool, job core.Job) []Event {
	if !known {
		if job.Stage.Done() || job.FromFolder || job.Redo != "" {
			return nil
		}
		return []Event{{Name: "film_imported", Props: map[string]any{"source_type": SourceKind(job.Source), "target_language": job.Language}}}
	}
	var out []Event
	if job.Transcribed && !was.Transcribed {
		out = append(out, Event{Name: "transcription_completed", Props: map[string]any{
			"source_type":     SourceKind(job.Source),
			"spoken_language": job.SpokenLanguage,
			"redo":            string(was.Redo),
		}})
	}
	if job.Stage == core.StageComplete && !was.Stage.Done() && was.Stage != "" &&
		was.Redo != core.RedoVideo && job.TranslationErr == "" && !job.SameLanguage {
		out = append(out, Event{Name: "translation_completed", Props: map[string]any{
			"source_type":     SourceKind(job.Source),
			"spoken_language": job.SpokenLanguage,
			"target_language": job.Language,
			"untranslated":    job.Untranslated > 0,
			"redo":            string(was.Redo),
		}})
	}
	return out
}

// SourceKind is the kind of place source, a job's link or path, is: youtube, bilibili, web, local or source (a media source), or other for one Kando cannot read. The link itself is never sent.
func SourceKind(source string) string {
	link, ok := core.ParseLink(source)
	if !ok && filepath.IsAbs(source) {
		return string(core.PlatformLocal)
	}
	if !ok || link.Platform == "" {
		return "other"
	}
	return string(link.Platform)
}
