package analytics

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"kando/packages/core"
	"kando/packages/media"
)

func TestJobFailure(t *testing.T) {
	running := core.Job{ID: "1", Stage: core.StageDownloading}
	failed := func(err error) core.Job { return core.Job{ID: "1", Stage: core.StageFailed, Err: err} }
	at := func(stage media.Stage, text string) error {
		return &media.StageError{Stage: stage, Err: errors.New(text)}
	}
	for name, c := range map[string]struct {
		job  core.Job
		want string
	}{
		"rate limited":      {failed(at(media.StageDownload, "yt-dlp: ERROR: [youtube] abc: HTTP Error 429: Too Many Requests")), "job:download:ratelimit"},
		"unknown download":  {failed(at(media.StageDownload, "https://example.com/secret-title broke")), "job:download:unknown"},
		"out of credit":     {failed(at(media.StageTranslate, "translation API returned 402 Payment Required: secret-title")), "job:translate:quota"},
		"no speech":         {failed(at(media.StageTranscribe, "whisper: "+media.ErrNoSpeech.Error())), "job:transcribe:no_speech"},
		"read back":         {failed(errors.New("/Users/me/secret-title.mp4: broken")), "job:unknown:unknown"},
		"a plugin's source": {failed(&media.StageError{Stage: media.StageTranslate, Source: "secret-title", Err: errors.New("no")}), "job:translate:translation_source"},
		"no translation":    {core.Job{ID: "1", Stage: core.StageComplete, TranslationErr: "secret-title: " + media.ErrNoAPIKey.Error()}, "job:translate:no_api_key"},
	} {
		e, ok := JobFailure(JobOf(running), true, c.job)
		if !ok || e.Name != Exception || e.Props["$exception_fingerprint"] != c.want {
			t.Errorf("%s: %v %+v, want %s", name, ok, e, c.want)
		}
		if sent, _ := json.Marshal(e.Props); strings.Contains(string(sent), "secret") || strings.Contains(string(sent), "/Users") {
			t.Errorf("%s: sent %s", name, sent)
		}
	}
	for name, c := range map[string]struct {
		was   Job
		known bool
		job   core.Job
	}{
		"cancelled":       {JobOf(running), true, failed(context.Canceled)},
		"offline":         {JobOf(running), true, failed(fmt.Errorf("download: %w", media.ErrOffline))},
		"monthly limit":   {JobOf(running), true, core.Job{Stage: core.StageComplete, TranslationErr: media.ErrMonthlyCap.Error()}},
		"failed before":   {JobOf(failed(errors.New("x"))), true, failed(errors.New("x"))},
		"read at startup": {Job{}, false, failed(errors.New("x"))},
		"completed":       {JobOf(running), true, core.Job{Stage: core.StageComplete}},
	} {
		if e, ok := JobFailure(c.was, c.known, c.job); ok {
			t.Errorf("%s: %+v", name, e)
		}
	}
}

const started = "2026/12/22 10:00:00 Kando 1.12.0 started on darwin/arm64\n"

func TestLastCrash(t *testing.T) {
	stack := `
goroutine 34 [running]:
panic({0x104f3c2a0?, 0x14000112018?})
	/Users/runner/go/src/runtime/panic.go:787 +0x124
main.(*app).queueStart(0x14000180008, {0x14000200000, 0x12})
	/Users/me/secret/apps/kando/queue.go:412 +0x1c8
kando/packages/media.Make(...)
	C:/Users/me/secret/packages/media/make.go:90
created by main.(*app).run in goroutine 1
	/Users/me/secret/apps/kando/main.go:210 +0x90

goroutine 1 [select]:
main.other()
	/x/other.go:1 +0x1
`
	log := started + "2026/12/22 10:00:01 job 1 failed\n" +
		"panic: runtime error: index out of range [5] with length 3 [recovered]\n" + stack +
		strings.Replace(started, "1.12.0", "1.12.1", 1)
	e, ok := LastCrash(log)
	if !ok || e.Props["app_version"] != "1.12.0" || e.Props["$exception_level"] != "fatal" {
		t.Fatalf("%v %+v", ok, e)
	}
	item := e.Props["$exception_list"].([]map[string]any)[0]
	if item["type"] != "panic" || item["value"] != "runtime error: index out of range [5] with length 3" {
		t.Fatalf("crash %+v", item)
	}
	var got []string
	for _, f := range item["stacktrace"].(map[string]any)["frames"].([]map[string]any) {
		got = append(got, fmt.Sprintf("%s %s:%d %v", f["function"], f["filename"], f["lineno"], f["in_app"]))
	}
	want := []string{
		"panic panic.go:787 false",
		"main.(*app).queueStart queue.go:412 true",
		"kando/packages/media.Make make.go:90 true",
		"main.(*app).run main.go:210 true",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("frames\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}

	private, ok := LastCrash(started + "panic: cannot open /Users/me/secret-title.mp4\n" + stack + started)
	if sent, _ := json.Marshal(private.Props); !ok || strings.Contains(string(sent), "secret") {
		t.Fatalf("%v, sent %s", ok, sent)
	}
	fatal, ok := LastCrash(started + "fatal error: concurrent map writes\n" + stack + started)
	if !ok || fatal.Props["$exception_list"].([]map[string]any)[0]["value"] != "concurrent map writes" {
		t.Fatalf("%v %+v", ok, fatal)
	}
}

func TestLastCrashFindsNone(t *testing.T) {
	crash := "panic: x\n\ngoroutine 1 [running]:\nmain.main()\n\t/x/main.go:1 +0x1\n\n"
	for name, log := range map[string]string{
		"empty":                "",
		"the first run":        started,
		"a run that quit":      started + "2026/12/22 10:00:02 Kando is quitting\n" + started,
		"an earlier crash":     started + crash + started + started,
		"a tool's line":        started + "panic: said yt-dlp\n" + started,
		"a crash not followed": crash + started,
	} {
		if e, ok := LastCrash(log); ok {
			t.Errorf("%s: %+v", name, e)
		}
	}
}
