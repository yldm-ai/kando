package analytics

import (
	"context"
	"errors"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"kando/packages/core"
	"kando/packages/media"
	"kando/packages/track"
)

// Exception is an error, as PostHog's error tracking takes it.
const Exception = "$exception"

// exception is the event of an error of kind, told as value, grouped with those of the same fingerprint, "" leaving that to PostHog.
func exception(kind, value, fingerprint string, handled bool, frames []map[string]any) Event {
	item := map[string]any{
		"type":      kind,
		"value":     value,
		"mechanism": map[string]any{"type": "generic", "handled": handled, "synthetic": false},
	}
	if len(frames) > 0 {
		item["stacktrace"] = map[string]any{"type": "raw", "frames": frames}
	}
	level := "error"
	if !handled {
		level = "fatal"
	}
	props := map[string]any{"$exception_level": level, "$exception_list": []map[string]any{item}}
	if fingerprint != "" {
		props["$exception_fingerprint"] = fingerprint
	}
	return Event{Name: Exception, Props: props}
}

// reasons are the errors a job is known to fail with, by the name JobFailure gives them. A failed job read back from library.json has only its error's text, so they are told by it.
var reasons = []struct {
	err  error
	name string
}{
	{core.ErrLibraryGone, "library_gone"},
	{media.ErrEveryAPILoginSignedOut, "signed_out"},
	{media.ErrEveryAPISignedOut, "signed_out"},
	{media.ErrEveryAPILoginMissing, "sign_in_missing"},
	{media.ErrEveryAPIMissing, "everyapi_missing"},
	{media.ErrNoAPIKey, "no_api_key"},
	{media.ErrNoModel, "no_model"},
	{media.ErrNoBaseURL, "no_base_url"},
	{media.ErrNoJSRuntime, "no_js_runtime"},
	{media.ErrNoSpeech, "no_speech"},
	{media.ErrNoAudio, "no_audio"},
	{media.ErrNoTranscript, "no_transcript"},
	{media.ErrSubtitlesChanged, "subtitles_changed"},
	{media.ErrNoLength, "no_length"},
	{media.ErrNoHTTP, "ffmpeg_no_http"},
	{media.ErrStalled, "stalled"},
	{media.ErrDisconnected, "disconnected"},
	{track.ErrNewer, "newer_kando"},
}

// unknown is the reason of a failure none describes.
const unknown = "unknown"

// stopped are the errors of a job that was stopped rather than failed: by the user, by a library opened over it, by offline mode or by the monthly limit of tokens.
var stopped = []error{context.Canceled, core.ErrLibrarySwitched, media.ErrOffline, media.ErrMonthlyCap}

// JobFailure is the $exception of job's change since was, known being false for a job the shelf did not hold at the last look, if the change is that it failed, or completed without the translation it asked for: the step it failed at and the reason, one of a fixed set of words, "unknown" for an error none of them describes, with the code its tool ended with, if one did. The error's text, which may hold a link, a path or what a service answered, is never part of it. A job that was stopped did not fail.
func JobFailure(was Job, known bool, job core.Job) (Event, bool) {
	if !known || was.Stage == job.Stage {
		return Event{}, false
	}
	var stage media.Stage
	detail := ""
	switch {
	case job.Stage == core.StageFailed && job.Err != nil:
		detail = job.Err.Error()
		var failed *media.StageError
		if errors.As(job.Err, &failed) {
			stage = failed.Stage
			if failed.Source != "" {
				// A translation source is a plugin's, whose name and words are its own.
				return failure(stage, "translation_source"), true
			}
		}
	case job.Stage == core.StageComplete && !was.Stage.Done() && job.TranslationErr != "":
		stage, detail = media.StageTranslate, job.TranslationErr
		if job.TranslationSource != "" {
			return failure(stage, "translation_source"), true
		}
	default:
		return Event{}, false
	}
	for _, err := range stopped {
		if strings.Contains(detail, err.Error()) {
			return Event{}, false
		}
	}
	e := failure(stage, reasonOf(stage, job.Source, detail))
	if code := exitCode(detail); code != "" {
		e.Props["exit_code"] = code
	}
	return e, true
}

func failure(stage media.Stage, reason string) Event {
	if stage == "" {
		stage = unknown
	}
	e := exception("job_failed: "+string(stage), reason, "job:"+string(stage)+":"+reason, true, nil)
	e.Props["stage"], e.Props["reason"] = string(stage), reason
	return e
}

// reasonOf names why stage failed with detail for a job made from source.
func reasonOf(stage media.Stage, source, detail string) string {
	for _, r := range reasons {
		if strings.Contains(detail, r.err.Error()) {
			return r.name
		}
	}
	if strings.Contains(detail, "is not installed") {
		return "tool_missing"
	}
	reason := ""
	switch stage {
	case media.StageDownload:
		if reason = string(media.ClassifyDownload(detail)); reason == "" {
			reason = downloadCause(source, detail)
		}
	case media.StageTranslate:
		reason = string(media.ClassifyTranslate(detail))
	}
	if reason == "" {
		return unknown
	}
	return reason
}

const (
	// maxFrames bounds a crash's stack.
	maxFrames = 40
	// maxValue bounds what a crash says.
	maxValue = 200
)

var (
	// startLine is the line each run logs as it opens the log (logsOpen), with the version that ran.
	startLine = regexp.MustCompile(`(?m)^\d{4}/\d\d/\d\d \d\d:\d\d:\d\d Kando (\S+) started on `)
	// crashLine is how the Go runtime starts a crash's report: a panic, a fatal error of its own or a signal.
	crashLine = regexp.MustCompile(`(?m)^(panic|fatal error|SIG[A-Z]+): ?(.*)$`)
	// frameFile is the line of a stack that says where the function named on the line before is.
	frameFile = regexp.MustCompile(`^\t(.+):(\d+)(?: \+0x[0-9a-f]+)?$`)
)

// LastCrash is the $exception of the crash that ended the run before the last one in log, the app's log file, and whether it ended in one. It says what kind of crash it was, with the Go runtime's own words for its own errors, which hold only types and numbers, and never a panic's value, which may hold anything; the version that crashed; and the functions, file names and line numbers of the goroutine that did, without their arguments or folders.
func LastCrash(log string) (Event, bool) {
	starts := startLine.FindAllStringSubmatchIndex(log, -1)
	if len(starts) < 2 {
		return Event{}, false
	}
	last := starts[len(starts)-2]
	version, run := log[last[2]:last[3]], log[last[1]:starts[len(starts)-1][0]]
	// A crash is the last thing its run writes, and has a stack; a line of a tool's that only looks like one has none.
	crashes := crashLine.FindAllStringSubmatchIndex(run, -1)
	if len(crashes) == 0 {
		return Event{}, false
	}
	m := crashes[len(crashes)-1]
	if !strings.Contains(run[m[1]:], "\ngoroutine ") {
		return Event{}, false
	}
	kind, said := run[m[2]:m[3]], strings.TrimSpace(run[m[4]:m[5]])
	said, _, _ = strings.Cut(said, " [recovered")
	if kind == "panic" && !strings.HasPrefix(said, "runtime error: ") && !strings.HasPrefix(said, "interface conversion: ") {
		said = "panic"
	}
	if len(said) > maxValue {
		said = strings.ToValidUTF8(said[:maxValue], "")
	}
	e := exception(kind, said, "", false, framesOf(run[m[1]:]))
	e.Props["app_version"] = version
	return e, true
}

// framesOf is the stack of the first goroutine in report, a crash's, innermost function first.
func framesOf(report string) []map[string]any {
	lines := strings.Split(strings.ReplaceAll(report, "\r\n", "\n"), "\n")
	start := slices.IndexFunc(lines, func(line string) bool { return strings.HasPrefix(line, "goroutine ") })
	if start < 0 {
		return nil
	}
	var out []map[string]any
	for i := start + 1; i+1 < len(lines) && len(out) < maxFrames; i++ {
		if lines[i] == "" {
			break
		}
		m := frameFile.FindStringSubmatch(lines[i+1])
		if m == nil {
			continue
		}
		function := strings.TrimPrefix(lines[i], "created by ")
		function, _, _ = strings.Cut(function, " in goroutine ")
		// The arguments are the last parentheses; a method's receiver has some of its own, as main.(*app).run(0x1400).
		if strings.HasSuffix(function, ")") {
			function = function[:strings.LastIndexByte(function, '(')]
		}
		n, _ := strconv.Atoi(m[2])
		out = append(out, map[string]any{
			"platform": "go",
			"function": function,
			"filename": path.Base(strings.ReplaceAll(m[1], `\`, "/")),
			"lineno":   n,
			"in_app":   strings.HasPrefix(function, "main.") || strings.HasPrefix(function, "kando/"),
		})
		i++
	}
	return out
}
