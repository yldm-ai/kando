package analytics

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"kando/packages/core"
)

func TestAllowedIsFalseInTests(t *testing.T) {
	t.Setenv("KANDO_ANALYTICS", "")
	if Allowed() {
		t.Fatal("a test binary may send events")
	}
}

func TestOff(t *testing.T) {
	for _, v := range []string{"off", "OFF", " 0 ", "false", "no"} {
		if !Off(v) {
			t.Errorf("Off(%q) = false", v)
		}
	}
	for _, v := range []string{"", "on", "1", "yes"} {
		if Off(v) {
			t.Errorf("Off(%q) = true", v)
		}
	}
}

func TestNewIDIsAValidRandomUUID(t *testing.T) {
	a, b := NewID(), NewID()
	if !ValidID(a) || !ValidID(b) || a == b {
		t.Fatalf("NewID gave %q and %q", a, b)
	}
	if a[14] != '4' {
		t.Errorf("%q is not a version 4 UUID", a)
	}
	for _, bad := range []string{"", "not-an-id", "ABCDEF00-0000-4000-8000-000000000000", "abcdef00x0000-4000-8000-000000000000"} {
		if ValidID(bad) {
			t.Errorf("ValidID(%q) = true", bad)
		}
	}
}

// received is a PostHog stand-in that hands each event it is posted to the test.
func received(t *testing.T) (*httptest.Server, chan event) {
	t.Helper()
	got := make(chan event, 8)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var e event
		if r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/json" || json.Unmarshal(body, &e) != nil {
			t.Errorf("%s %s %q", r.Method, r.Header.Get("Content-Type"), body)
		}
		got <- e
	}))
	t.Cleanup(srv.Close)
	return srv, got
}

func TestCaptureSendsTheEventAnonymously(t *testing.T) {
	srv, got := received(t)
	c := New(srv.URL, "phc_test", nil)
	c.Capture("id-1", "app_started", map[string]any{"os": "darwin"})
	select {
	case e := <-got:
		if e.APIKey != "phc_test" || e.Event != "app_started" || e.DistinctID != "id-1" || e.Timestamp == "" {
			t.Fatalf("sent %+v", e)
		}
		if e.Properties["os"] != "darwin" || e.Properties["$process_person_profile"] != false || e.Properties["$lib"] != "kando-desktop" {
			t.Fatalf("properties %v", e.Properties)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("nothing was sent")
	}
}

func TestCaptureSendsNothingWhileOff(t *testing.T) {
	srv, got := received(t)
	var off atomic.Bool
	off.Store(true)
	c := New(srv.URL, "phc_test", off.Load)
	c.Capture("id-1", "dropped", nil)
	select {
	case e := <-got:
		t.Fatalf("sent %q while off", e.Event)
	case <-time.After(500 * time.Millisecond):
	}
}

func TestCaptureNeverBlocks(t *testing.T) {
	// A server that never answers, with a queue far past full.
	block := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-block }))
	t.Cleanup(func() { close(block); srv.Close() })
	c := New(srv.URL, "phc_test", nil)
	done := make(chan struct{})
	go func() {
		for range queueSize * 4 {
			c.Capture("id-1", "e", nil)
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Capture waited for the network")
	}
}

func TestCaptureNeedsAnIDAndAName(t *testing.T) {
	var nilClient *Client
	nilClient.Capture("id", "e", nil)
	c := New("http://127.0.0.1:0", "phc_test", nil)
	c.Capture("", "e", nil)
	c.Capture("id", "", nil)
	if len(c.queue) != 0 {
		t.Fatalf("queued %d events", len(c.queue))
	}
}

func TestSourceKindSaysNoMoreThanThePlatform(t *testing.T) {
	for source, want := range map[string]string{
		"https://www.youtube.com/watch?v=abc":     "youtube",
		"https://youtu.be/abc":                    "youtube",
		"https://www.bilibili.com/video/BV1xx":    "bilibili",
		"https://example.com/talk.mp4":            "web",
		core.FileURL("/Users/me/Movies/clip.mp4"): "local",
		"kando-source://nas1/Films/clip.mkv":      "source",
		"":                                        "other",
	} {
		if got := SourceKind(source); got != want {
			t.Errorf("SourceKind(%q) = %q, want %q", source, got, want)
		}
	}
}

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
