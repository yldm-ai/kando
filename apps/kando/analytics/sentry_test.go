package analytics

import (
	"errors"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"kando/packages/core"
	"kando/packages/media"
)

// toSentry is what reporting events sent, while off says no.
func toSentry(t *testing.T, off func() bool, events ...Event) []string {
	t.Helper()
	var mu sync.Mutex
	var sent []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if strings.Contains(string(body), `"type":"event"`) {
			mu.Lock()
			sent = append(sent, string(body))
			mu.Unlock()
		}
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()
	s := NewErrors(strings.Replace(srv.URL, "http://", "http://public@", 1)+"/1", off)
	if s == nil {
		t.Fatal("no client")
	}
	for _, e := range events {
		props := map[string]any{"app_version": "1.12.0", "os": "darwin", "arch": "arm64", "app_language": "ja"}
		maps.Copy(props, e.Props)
		s.Send(Event{Name: e.Name, Props: props})
	}
	s.sentry.Flush(5 * time.Second)
	mu.Lock()
	defer mu.Unlock()
	return sent
}

func jobFailed(t *testing.T, stage media.Stage, text string) Event {
	t.Helper()
	e, ok := JobFailure(JobOf(core.Job{ID: "1", Stage: core.StageDownloading}), true, core.Job{ID: "1", Stage: core.StageFailed, Err: &media.StageError{Stage: stage, Err: errors.New(text)}})
	if !ok {
		t.Fatal("no event")
	}
	return e
}

func TestErrorsReportsACrash(t *testing.T) {
	crash := Event{Name: Exception, Props: exception("panic", "runtime error: index out of range [3] with length 3", "", false, []map[string]any{
		{"function": "main.(*app).run", "filename": "main.go", "lineno": 12, "in_app": true},
		{"function": "main.main", "filename": "main.go", "lineno": 3, "in_app": true},
	}).Props}
	sent := toSentry(t, nil, crash, crash)
	if len(sent) != 1 {
		t.Fatalf("%d reports, want the crash once: %q", len(sent), sent)
	}
	for _, want := range []string{`"level":"fatal"`, `"release":"kando@1.12.0"`, `"handled":false`, "index out of range [3]", `"function":"main.(*app).run"`, `"os":"darwin"`, `"server_name":"kando-desktop"`} {
		if !strings.Contains(sent[0], want) {
			t.Errorf("did not send %q: %s", want, sent[0])
		}
	}
	if strings.Index(sent[0], "main.main") > strings.Index(sent[0], "main.(*app).run") {
		t.Errorf("the innermost function is not last: %s", sent[0])
	}
	host, _ := os.Hostname()
	for _, private := range []string{`"contexts"`, `"modules"`, `"breadcrumbs"`, `"request":`, `"ip_address"`, `"app_language"`, `"server_name":"` + host + `"`} {
		if strings.Contains(sent[0], private) {
			t.Errorf("sent %s: %s", private, sent[0])
		}
	}
}

func TestErrorsReportsOnlyFailuresNoReasonExplains(t *testing.T) {
	sent := toSentry(t, nil,
		jobFailed(t, media.StageDownload, "https://example.com/secret-title broke at /Users/mika/film.mp4"),
		jobFailed(t, media.StageDownload, "yt-dlp: ERROR: [youtube] abc: HTTP Error 429: Too Many Requests"),
		jobFailed(t, media.StageTranslate, media.ErrNoAPIKey.Error()),
		Event{Name: "app_started"},
	)
	if len(sent) != 1 || !strings.Contains(sent[0], "job_failed: download") || !strings.Contains(sent[0], `"fingerprint":["job","download","unknown"]`) {
		t.Fatalf("sent %q", sent)
	}
	for _, private := range []string{"secret", "mika", "example.com", "film.mp4"} {
		if strings.Contains(sent[0], private) {
			t.Errorf("sent %q: %s", private, sent[0])
		}
	}
}

func TestErrorsTellsUnexplainedDownloadsApart(t *testing.T) {
	sent := toSentry(t, nil,
		jobFailed(t, media.StageDownload, "yt-dlp: exit status 1: ERROR: [youtube] secret-id: Unable to download webpage: HTTP Error 403: Forbidden"),
		jobFailed(t, media.StageDownload, "yt-dlp: exit status 101: ERROR: [download] Got error: HTTP Error 503: Service Unavailable. Giving up after 10 retries"),
		jobFailed(t, media.StageDownload, "yt-dlp: exit status 101: ERROR: \r[download] Got error: 2000 bytes read, 771476 more expected. Giving up after 10 retries"),
		jobFailed(t, media.StageDownload, "yt-dlp: exit status 101: ERROR: unable to write data: [Errno 28] No space left on device"),
		jobFailed(t, media.StageDownload, "yt-dlp: exit status 127: /home/mika/yt-dlp: error while loading shared libraries: secret.so"),
	)
	if len(sent) != 2 {
		t.Fatalf("%d reports, want the 403 and the crashed tool: %q", len(sent), sent)
	}
	all := strings.Join(sent, "\n")
	for _, want := range []string{`"value":"http_403"`, `"fingerprint":["job","download","http_403"]`, `"exit_code":"1"`, `"value":"tool_crashed"`, `"exit_code":"127"`} {
		if !strings.Contains(all, want) {
			t.Errorf("did not send %s: %s", want, all)
		}
	}
	for _, private := range []string{"secret", "mika", "Forbidden", "/home"} {
		if strings.Contains(all, private) {
			t.Errorf("sent %q: %s", private, all)
		}
	}
}

func TestErrorsSendsNothingOnceOff(t *testing.T) {
	if sent := toSentry(t, func() bool { return true }, jobFailed(t, media.StageDownload, "broke")); len(sent) != 0 {
		t.Fatalf("sent %q", sent)
	}
}

func TestErrorsWithoutADSN(t *testing.T) {
	// The SDK would read the variable itself for an empty DSN.
	t.Setenv("SENTRY_DSN", "https://public@example.com/1")
	for _, dsn := range []string{"", "nonsense"} {
		if s := NewErrors(dsn, nil); s != nil {
			t.Errorf("%q made a client", dsn)
		}
	}
	(*Errors)(nil).Send(Event{Name: Exception})
	if SentryDSN != "" {
		t.Error("a build that is no release has a DSN")
	}
}
