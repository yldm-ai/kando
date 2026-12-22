package media

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// TestTraceTellsHowEachRequestWent checks that a request the server failed and the retry it answered are traced one by one, with the model, the status and why the first failed.
func TestTraceTellsHowEachRequestWent(t *testing.T) {
	old := retryBaseDelay
	retryBaseDelay = time.Millisecond
	t.Cleanup(func() { retryBaseDelay = old })
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Longer than a tick of the Windows clock, or a request could seem to take no time.
		time.Sleep(20 * time.Millisecond)
		if calls++; calls == 1 {
			http.Error(w, "busy", http.StatusServiceUnavailable)
			return
		}
		usageReply(w, "hello", 90, 12)
	}))
	t.Cleanup(srv.Close)
	var got []ChatTrace
	tr := ChatTranslator{BaseURL: srv.URL, Model: "gpt-4.1-mini", Trace: func(c ChatTrace) { got = append(got, c) }}
	if _, err := tr.Chat(context.Background(), "s", "u"); err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("traced %+v", got)
	}
	for i := range got {
		if got[i].Took <= 0 || got[i].Usage.Prompt == 0 {
			t.Errorf("trace %d: %+v", i, got[i])
		}
		got[i].Took = 0
	}
	got[0].Usage = ChatUsage{}
	want := []ChatTrace{
		{Pass: PassChat, Host: "127.0.0.1", Model: "gpt-4.1-mini", Status: http.StatusServiceUnavailable, Failed: true, Fail: TranslateBusy},
		{Pass: PassChat, Host: "127.0.0.1", Model: "gpt-4.1-mini", Status: http.StatusOK, Usage: ChatUsage{Prompt: 90, Completion: 12}},
	}
	if got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("traced %+v, want %+v", got, want)
	}
}

// TestTraceLeavesOutAStoppedRequest checks that a request the user stopped is not traced as a failure.
func TestTraceLeavesOutAStoppedRequest(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		// The server notices the connection closing only once the body is read.
		_, _ = io.Copy(io.Discard, r.Body)
		cancel()
		<-r.Context().Done()
	}))
	t.Cleanup(srv.Close)
	tr := ChatTranslator{BaseURL: srv.URL, Model: "m", Trace: func(c ChatTrace) { t.Errorf("traced %+v", c) }}
	if _, err := tr.Chat(ctx, "s", "u"); err == nil {
		t.Fatal("a stopped chat succeeded")
	}
}
