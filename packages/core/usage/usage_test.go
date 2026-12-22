package usage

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
	c := New(srv.URL, "phc_test", LibDesktop, nil)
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
	c := New(srv.URL, "phc_test", LibDesktop, off.Load)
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
	c := New(srv.URL, "phc_test", LibDesktop, nil)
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
	c := New("http://127.0.0.1:0", "phc_test", LibMobile, nil)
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
