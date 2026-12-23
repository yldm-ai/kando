package media

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"kando/packages/core"
)

// fakeChat answers each request with reply(lines), recording the requests it saw.
func fakeChat(t *testing.T, reply func(lines []string) string) (*httptest.Server, *[]chatRequest) {
	t.Helper()
	var seen []chatRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer secret" {
			http.Error(w, "unexpected request "+r.URL.Path, http.StatusUnauthorized)
			return
		}
		var req chatRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		seen = append(seen, req)
		var lines []string
		if err := json.Unmarshal([]byte(req.Messages[1].Content), &lines); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]string{"role": "assistant", "content": reply(lines)}}},
		})
	}))
	t.Cleanup(srv.Close)
	return srv, &seen
}

func upper(lines []string) string {
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = strings.ToUpper(l)
	}
	data, _ := json.Marshal(out)
	return "```json\n" + string(data) + "\n```"
}

func TestChatTranslatorBatchesAndKeepsTiming(t *testing.T) {
	srv, seen := fakeChat(t, upper)
	segments := make([]core.Segment, translateBatch+3)
	for i := range segments {
		segments[i] = core.Segment{Start: time.Duration(i) * time.Second, End: time.Duration(i+1) * time.Second, Text: fmt.Sprintf("line %d", i)}
	}

	tr := ChatTranslator{BaseURL: srv.URL + "/v1/", APIKey: "secret", Model: "test-model"}
	got, err := tr.Translate(context.Background(), segments, "English")
	if err != nil {
		t.Fatal(err)
	}
	if len(*seen) != 2 {
		t.Fatalf("made %d requests, want 2", len(*seen))
	}
	if req := (*seen)[0]; req.Model != "test-model" || !strings.Contains(req.Messages[0].Content, "English") {
		t.Fatalf("unexpected request: %#v", req)
	}
	if len(got) != len(segments) {
		t.Fatalf("got %d segments", len(got))
	}
	for i, s := range got {
		if s.Text != fmt.Sprintf("LINE %d", i) || s.Start != segments[i].Start || s.End != segments[i].End {
			t.Fatalf("segment %d = %#v", i, s)
		}
	}
}

// A reply with too few lines is not taken for the batch's: a batch whose two lines come back as one is sent once in halves, a line each, and fails when a line alone comes back wrong too.
func TestChatTranslatorRejectsWrongLineCount(t *testing.T) {
	srv, seen := fakeChat(t, func(lines []string) string {
		if len(lines) == 2 {
			return `["A B"]`
		}
		return upper(lines)
	})
	tr := ChatTranslator{BaseURL: srv.URL + "/v1", APIKey: "secret", Model: "m"}
	got, err := tr.Translate(context.Background(), []core.Segment{{Text: "a"}, {Text: "b"}}, "English")
	if err != nil || got[0].Text != "A" || got[1].Text != "B" || len(*seen) != maxBatchSends+2 {
		t.Fatalf("got %+v, %v after %d requests", got, err, len(*seen))
	}
	srv, _ = fakeChat(t, func([]string) string { return `["one", "two", "three"]` })
	tr.BaseURL = srv.URL + "/v1"
	if _, err := tr.Translate(context.Background(), []core.Segment{{Text: "a"}, {Text: "b"}}, "English"); err == nil || !strings.Contains(err.Error(), "lines for") {
		t.Fatalf("err = %v", err)
	}
}

func TestChatTranslatorReportsHTTPErrors(t *testing.T) {
	srv, _ := fakeChat(t, upper)
	tr := ChatTranslator{BaseURL: srv.URL + "/v1", APIKey: "wrong", Model: "m"}
	_, err := tr.Translate(context.Background(), []core.Segment{{Text: "a"}}, "English")
	if err == nil || !strings.Contains(err.Error(), "401") {
		t.Fatalf("err = %v", err)
	}
}

// flakyChat fails with the given statuses in order, then translates by echoing.
func flakyChat(t *testing.T, statuses ...int) (*httptest.Server, *int) {
	t.Helper()
	old := retryBaseDelay
	retryBaseDelay = time.Millisecond
	t.Cleanup(func() { retryBaseDelay = old })
	var calls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls <= len(statuses) {
			http.Error(w, `{"error":{"code":"channel:capacity_limited"}}`, statuses[calls-1])
			return
		}
		var req chatRequest
		json.NewDecoder(r.Body).Decode(&req)
		json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]string{"role": "assistant", "content": req.Messages[1].Content}}},
		})
	}))
	t.Cleanup(srv.Close)
	return srv, &calls
}

func TestChatTranslatorRetriesCapacityErrors(t *testing.T) {
	srv, calls := flakyChat(t, http.StatusTooManyRequests, http.StatusServiceUnavailable)
	tr := ChatTranslator{BaseURL: srv.URL, Model: "m"}
	got, err := tr.Translate(context.Background(), []core.Segment{{Text: "hello"}}, "English")
	if err != nil {
		t.Fatal(err)
	}
	if *calls != 3 || got[0].Text != "hello" {
		t.Fatalf("calls = %d, got %#v", *calls, got)
	}
}

func TestChatTranslatorGivesUpAfterMaxAttempts(t *testing.T) {
	srv, calls := flakyChat(t, http.StatusTooManyRequests, http.StatusTooManyRequests, http.StatusTooManyRequests, http.StatusTooManyRequests)
	tr := ChatTranslator{BaseURL: srv.URL, Model: "m"}
	_, err := tr.Translate(context.Background(), []core.Segment{{Text: "hello"}}, "English")
	if err == nil || !strings.Contains(err.Error(), "capacity_limited") || *calls != maxAttempts {
		t.Fatalf("calls = %d, err = %v", *calls, err)
	}
}

func TestChatTranslatorDoesNotRetryClientErrors(t *testing.T) {
	srv, calls := flakyChat(t, http.StatusUnauthorized)
	tr := ChatTranslator{BaseURL: srv.URL, Model: "m"}
	if _, err := tr.Translate(context.Background(), []core.Segment{{Text: "hello"}}, "English"); err == nil || *calls != 1 {
		t.Fatalf("calls = %d, err = %v", *calls, err)
	}
}

func TestChatTranslatorStopsRetryingWhenCancelled(t *testing.T) {
	srv, _ := flakyChat(t, http.StatusTooManyRequests, http.StatusTooManyRequests)
	retryBaseDelay = time.Hour
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	tr := ChatTranslator{BaseURL: srv.URL, Model: "m"}
	if _, err := tr.Translate(ctx, []core.Segment{{Text: "hello"}}, "English"); err != context.DeadlineExceeded {
		t.Fatalf("err = %v", err)
	}
}

func TestChatTranslatorRenewsRejectedLogin(t *testing.T) {
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.Header.Get("Authorization"))
		if len(seen) == 1 {
			http.Error(w, `{"error":{"code":"invalid_api_key"}}`, http.StatusUnauthorized)
			return
		}
		json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]string{"role": "assistant", "content": `["hello"]`}}},
		})
	}))
	t.Cleanup(srv.Close)
	var renews int
	tr := ChatTranslator{
		Model: "m",
		Credential: func(_ context.Context, renew bool) (Endpoint, error) {
			renews++
			key := "old"
			if renew {
				key = "new"
			}
			return Endpoint{BaseURL: srv.URL, APIKey: key}, nil
		},
	}
	got, err := tr.Translate(context.Background(), []core.Segment{{Text: "a"}}, "English")
	if err != nil {
		t.Fatal(err)
	}
	if got[0].Text != "hello" || renews != 2 {
		t.Fatalf("renews = %d, got %#v", renews, got)
	}
	if !reflect.DeepEqual(seen, []string{"Bearer old", "Bearer new"}) {
		t.Fatalf("authorization = %v", seen)
	}
}

func TestTranslatePromptAndContext(t *testing.T) {
	srv, seen := fakeChat(t, upper)
	segments := make([]core.Segment, translateBatch+1)
	for i := range segments {
		segments[i] = core.Segment{Text: fmt.Sprintf("line %d", i)}
	}
	tr := ChatTranslator{
		BaseURL: srv.URL + "/v1", APIKey: "secret", Model: "m", Context: true,
		Prompt: "Translate into {{language}} in a formal tone.",
	}
	if _, err := tr.Translate(context.Background(), segments, "日本語"); err != nil {
		t.Fatal(err)
	}
	first := (*seen)[0].Messages[0].Content
	second := (*seen)[1].Messages[0].Content
	if !strings.Contains(first, "Translate into 日本語 in a formal tone.") || strings.Contains(first, "Earlier lines") {
		t.Fatalf("first prompt = %q", first)
	}
	if !strings.Contains(second, "line 0") || !strings.Contains(second, "Earlier lines") {
		t.Fatalf("second prompt = %q", second)
	}
}

func TestChatTranslatorRequiresLanguage(t *testing.T) {
	if _, err := (ChatTranslator{}).Translate(context.Background(), []core.Segment{{Text: "a"}}, " "); err == nil {
		t.Fatal("expected an error")
	}
}

func TestPing(t *testing.T) {
	if err := (ChatTranslator{BaseURL: "https://example.com/v1"}).Ping(context.Background()); err == nil {
		t.Fatal("expected an empty model to fail")
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer secret" {
			http.Error(w, "no", http.StatusUnauthorized)
			return
		}
		var req chatRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if req.Model != "m" || len(req.Messages) != 1 {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]string{"role": "assistant", "content": "ok"}}},
		})
	}))
	defer srv.Close()
	tr := ChatTranslator{BaseURL: srv.URL + "/v1", APIKey: "secret", Model: "m", Client: srv.Client()}
	if err := tr.Ping(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestChatTranslatorReportsEachBatchAndRetryWait(t *testing.T) {
	srv, _ := flakyChat(t, http.StatusTooManyRequests)
	segments := make([]core.Segment, translateBatch+3)
	for i := range segments {
		segments[i] = core.Segment{Text: fmt.Sprintf("line %d", i)}
	}
	var steps []core.Progress
	ctx := WithTrace(context.Background(), &Trace{Progress: func(p core.Progress) { steps = append(steps, p) }})
	tr := ChatTranslator{BaseURL: srv.URL, Model: "m"}
	if _, err := tr.Translate(ctx, segments, "English"); err != nil {
		t.Fatal(err)
	}
	// Batch 1 of 2 starts, waits once for the rate limit, carries on, then batch 2 starts and the translation ends.
	if len(steps) != 5 {
		t.Fatalf("steps = %+v", steps)
	}
	first, waiting, resumed, second, done := steps[0], steps[1], steps[2], steps[3], steps[4]
	if first.Batch != 1 || first.Batches != 2 || first.BatchSize != translateBatch || first.Fraction != 0 || first.RetryIn != 0 || first.Lines != 0 || first.Of != len(segments) {
		t.Fatalf("first = %+v", first)
	}
	if waiting.RetryIn <= 0 || waiting.Attempt != 1 || waiting.Attempts != maxAttempts-1 || waiting.Batch != 1 {
		t.Fatalf("waiting = %+v", waiting)
	}
	if resumed.RetryIn != 0 || resumed.Batch != 1 {
		t.Fatalf("resumed = %+v", resumed)
	}
	if second.Batch != 2 || second.Fraction != float64(translateBatch)/float64(len(segments)) || second.Lines != translateBatch || second.Of != len(segments) {
		t.Fatalf("second = %+v", second)
	}
	if !done.Known || done.Fraction != 1 {
		t.Fatalf("done = %+v", done)
	}
}

// TestChatSendsTheConversationAndReturnsTheReply checks that Chat posts the system and user messages to the configured endpoint with its key and model, and returns the model's reply as it wrote it, without the code fence a model may wrap around it.
func TestChatSendsTheConversationAndReturnsTheReply(t *testing.T) {
	var seen chatRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer secret" {
			http.Error(w, "unexpected request", http.StatusUnauthorized)
			return
		}
		if err := json.NewDecoder(r.Body).Decode(&seen); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]string{"role": "assistant", "content": "```json\n{\"answer\":\"ok\"}\n```"}}},
		})
	}))
	t.Cleanup(srv.Close)
	tr := ChatTranslator{BaseURL: srv.URL + "/v1", APIKey: "secret", Model: "m1"}
	got, err := tr.Chat(context.Background(), "be brief", "why?")
	if err != nil {
		t.Fatal(err)
	}
	if got != `{"answer":"ok"}` {
		t.Fatalf("reply %q", got)
	}
	want := []chatMessage{{Role: "system", Content: "be brief"}, {Role: "user", Content: "why?"}}
	if seen.Model != "m1" || !reflect.DeepEqual(seen.Messages, want) {
		t.Fatalf("request %+v", seen)
	}
}

// TestChatRenewsRejectedLogin checks that Chat asks the credential for a new key once after the API rejected the first, as Translate does.
func TestChatRenewsRejectedLogin(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer fresh" {
			http.Error(w, "expired", http.StatusUnauthorized)
			return
		}
		json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]string{"role": "assistant", "content": "hi"}}},
		})
	}))
	t.Cleanup(srv.Close)
	var renewed []bool
	tr := ChatTranslator{Model: "m1", Credential: func(_ context.Context, renew bool) (Endpoint, error) {
		renewed = append(renewed, renew)
		key := "stale"
		if renew {
			key = "fresh"
		}
		return Endpoint{BaseURL: srv.URL, APIKey: key}, nil
	}}
	got, err := tr.Chat(context.Background(), "s", "u")
	if err != nil || got != "hi" {
		t.Fatalf("reply %q err %v", got, err)
	}
	if !reflect.DeepEqual(renewed, []bool{false, true}) {
		t.Fatalf("credential asked %v", renewed)
	}
}

// TestChatWithSendsTheLimitAndHeadersAndCountsTheTokens checks that ChatWith sends max_tokens and the extra headers, which cannot replace the key's Authorization, and returns the reply with the tokens the service counted.
func TestChatWithSendsTheLimitAndHeadersAndCountsTheTokens(t *testing.T) {
	var seen chatRequest
	var title, auth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		title, auth = r.Header.Get("X-Title"), r.Header.Get("Authorization")
		if err := json.NewDecoder(r.Body).Decode(&seen); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]string{"role": "assistant", "content": "```json\n{}\n```"}}},
			"usage":   map[string]int{"prompt_tokens": 120, "completion_tokens": 30, "total_tokens": 150},
		})
	}))
	t.Cleanup(srv.Close)
	tr := ChatTranslator{BaseURL: srv.URL + "/v1", APIKey: "secret", Model: "m1"}
	header := http.Header{"X-Title": {"Kando plugin acme.task"}, "Authorization": {"Bearer stolen"}}
	got, err := tr.ChatWith(context.Background(), ChatRequest{System: "s", User: "u", MaxTokens: 400, Header: header})
	if err != nil {
		t.Fatal(err)
	}
	if got.Text != "{}" || got.Usage != (ChatUsage{Prompt: 120, Completion: 30}) || got.Usage.Total() != 150 {
		t.Fatalf("reply %+v", got)
	}
	if seen.MaxTokens != 400 || title != "Kando plugin acme.task" || auth != "Bearer secret" {
		t.Fatalf("request max_tokens %d, X-Title %q, Authorization %q", seen.MaxTokens, title, auth)
	}
}

// TestChatWithEstimatesTheTokensOfAServiceThatSaysNone checks that a reply without usage is counted from the characters sent and received, and that Chat sends no max_tokens, as before.
func TestChatWithEstimatesTheTokensOfAServiceThatSaysNone(t *testing.T) {
	var raw map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw = nil
		json.NewDecoder(r.Body).Decode(&raw)
		json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]string{"role": "assistant", "content": "你好"}}},
		})
	}))
	t.Cleanup(srv.Close)
	tr := ChatTranslator{BaseURL: srv.URL, Model: "m1"}
	got, err := tr.ChatWith(context.Background(), ChatRequest{System: "abcdefgh", User: "日本語"})
	if err != nil {
		t.Fatal(err)
	}
	if want := (ChatUsage{Prompt: 2 + 3, Completion: 2, Estimated: true}); got.Usage != want {
		t.Fatalf("usage %+v, want %+v", got.Usage, want)
	}
	if _, err := tr.Chat(context.Background(), "s", "u"); err != nil {
		t.Fatal(err)
	}
	if _, ok := raw["max_tokens"]; ok {
		t.Fatalf("Chat sent max_tokens: %v", raw)
	}
	if v, ok := raw["temperature"]; !ok || v != float64(0) {
		t.Fatalf("Chat no longer sends temperature 0: %v", raw)
	}
}

// TestChatWithCountsTheRequestsThatWentUnanswered checks the usage ChatWith returns besides the reply: a request retried after a server error counts the estimate of its prompt on top of the answer's usage; one that timed out after it was sent counts its prompt with the error; one that never reached a service counts nothing.
func TestChatWithCountsTheRequestsThatWentUnanswered(t *testing.T) {
	old := retryBaseDelay
	retryBaseDelay = time.Millisecond
	t.Cleanup(func() { retryBaseDelay = old })
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			http.Error(w, "busy", http.StatusBadGateway)
			return
		}
		json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]string{"role": "assistant", "content": "ok"}}},
			"usage":   map[string]int{"prompt_tokens": 10, "completion_tokens": 5},
		})
	}))
	t.Cleanup(srv.Close)
	req := ChatRequest{System: "abcdefgh", User: "日本語"} // an estimate of 5 tokens
	got, err := ChatTranslator{BaseURL: srv.URL, Model: "m"}.ChatWith(context.Background(), req)
	if err != nil || got.Usage != (ChatUsage{Prompt: 5 + 10, Completion: 5, Estimated: true}) {
		t.Fatalf("after a retry: %+v, %v", got.Usage, err)
	}

	release := make(chan struct{})
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-release:
		}
	}))
	t.Cleanup(slow.Close)
	t.Cleanup(func() { close(release) })
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	got, err = ChatTranslator{BaseURL: slow.URL, Model: "m", Attempts: 1}.ChatWith(ctx, req)
	if err == nil || got.Usage != (ChatUsage{Prompt: 5, Estimated: true}) {
		t.Fatalf("a request that timed out: %+v, %v", got.Usage, err)
	}

	gone := httptest.NewServer(http.NotFoundHandler())
	gone.Close()
	got, err = ChatTranslator{BaseURL: gone.URL, Model: "m", Attempts: 1}.ChatWith(context.Background(), req)
	if err == nil || got.Usage.Total() != 0 {
		t.Fatalf("a request that reached nothing: %+v, %v", got.Usage, err)
	}
}

// TestChatWithSaysAReplyWasCutOff checks that a reply the model stopped at its token limit is ErrReplyCutOff, with what it wrote and the tokens it took, and that Chat gives the text as before.
func TestChatWithSaysAReplyWasCutOff(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]string{"role": "assistant", "content": `{"a": "half`}, "finish_reason": "length"}},
			"usage":   map[string]int{"prompt_tokens": 10, "completion_tokens": 64},
		})
	}))
	t.Cleanup(srv.Close)
	tr := ChatTranslator{BaseURL: srv.URL, Model: "m"}
	got, err := tr.ChatWith(context.Background(), ChatRequest{System: "s", User: "u", MaxTokens: 64})
	if !errors.Is(err, ErrReplyCutOff) || got.Text != `{"a": "half` || got.Usage.Total() != 74 {
		t.Fatalf("cut off: %+v, %v", got, err)
	}
	if text, err := tr.Chat(context.Background(), "s", "u"); err != nil || text != `{"a": "half` {
		t.Fatalf("Chat: %q, %v", text, err)
	}
}

// TestEstimateTokens checks the estimate a budget falls back on.
func TestEstimateTokens(t *testing.T) {
	for text, want := range map[string]int{"": 0, "a": 1, "abcd": 1, "abcde": 2, "你好世界": 4, "hi 你好": 3} {
		if got := EstimateTokens(text); got != want {
			t.Errorf("EstimateTokens(%q) = %d, want %d", text, got, want)
		}
	}
}

// TestChatNeedsAModelAndAnEndpoint checks that Chat says what is missing rather than posting nowhere.
func TestChatNeedsAModelAndAnEndpoint(t *testing.T) {
	if _, err := (ChatTranslator{BaseURL: "http://127.0.0.1:1"}).Chat(context.Background(), "s", "u"); err == nil {
		t.Fatal("no error without a model")
	}
	if _, err := (ChatTranslator{Model: "m"}).Chat(context.Background(), "s", "u"); err == nil {
		t.Fatal("no error without a base URL")
	}
}

// replyChat answers the n-th request (from 0) with the chat reply content replies[n], the last one again after them, recording how many requests it saw.
func replyChat(t *testing.T, replies ...string) (*httptest.Server, *int) {
	t.Helper()
	var calls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		content := replies[min(calls, len(replies)-1)]
		calls++
		json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]string{"role": "assistant", "content": content}}},
		})
	}))
	t.Cleanup(srv.Close)
	return srv, &calls
}

// A request the API does not answer in time is sent again, as a rate limit is, and the batch it carried is translated.
func TestChatTranslatorRetriesATimeout(t *testing.T) {
	old := retryBaseDelay
	retryBaseDelay = time.Millisecond
	t.Cleanup(func() { retryBaseDelay = old })
	// The retry arrives while the first request's handler still sleeps, so the two handlers count on one counter at once.
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			time.Sleep(300 * time.Millisecond)
		}
		json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]string{"role": "assistant", "content": `["你好"]`}}},
		})
	}))
	t.Cleanup(srv.Close)
	var waits []core.Progress
	ctx := WithTrace(context.Background(), &Trace{Progress: func(p core.Progress) {
		if p.RetryIn > 0 {
			waits = append(waits, p)
		}
	}})
	tr := ChatTranslator{BaseURL: srv.URL, Model: "m", Client: &http.Client{Timeout: 100 * time.Millisecond}}
	got, err := tr.Translate(ctx, []core.Segment{{Text: "hello"}}, "简体中文")
	if err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 2 || got[0].Text != "你好" {
		t.Fatalf("calls = %d, got %#v", calls.Load(), got)
	}
	if len(waits) != 1 || !waits[0].Unanswered {
		t.Fatalf("waits = %+v, want one wait for a request that was not answered", waits)
	}
}

// A reply cut off before its JSON ends is asked for again rather than failing the film.
func TestChatTranslatorRetriesAReplyItCannotRead(t *testing.T) {
	old := retryBaseDelay
	retryBaseDelay = time.Millisecond
	t.Cleanup(func() { retryBaseDelay = old })
	var calls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls == 1 {
			w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"[\"你`))
			return
		}
		json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]string{"role": "assistant", "content": `["你好"]`}}},
		})
	}))
	t.Cleanup(srv.Close)
	tr := ChatTranslator{BaseURL: srv.URL, Model: "m"}
	got, err := tr.Translate(context.Background(), []core.Segment{{Text: "hello"}}, "简体中文")
	if err != nil {
		t.Fatal(err)
	}
	if calls != 2 || got[0].Text != "你好" {
		t.Fatalf("calls = %d, got %#v", calls, got)
	}
}

// A model sometimes answers a half sentence split across two cues with a nested array for one of them; its parts are that line's translation, joined.
func TestChatTranslatorJoinsANestedLine(t *testing.T) {
	srv, calls := replyChat(t, `["我们去", ["河边", "看看"], "好吗"]`)
	tr := ChatTranslator{BaseURL: srv.URL, Model: "m"}
	got, err := tr.Translate(context.Background(), []core.Segment{{Text: "let's go"}, {Text: "to the river and"}, {Text: "see, ok?"}}, "简体中文")
	if err != nil {
		t.Fatal(err)
	}
	if *calls != 1 || got[1].Text != "河边看看" {
		t.Fatalf("calls = %d, got %#v", *calls, got)
	}
	if joined := joinParts([]string{"to the river", "and look"}); joined != "to the river and look" {
		t.Fatalf("joined words %q", joined)
	}
}

// A reply that is not the batch's lines, too few of them or not an array at all, is asked for again.
func TestChatTranslatorResendsAMalformedBatch(t *testing.T) {
	srv, calls := replyChat(t, `["只有一句"]`, `好的，以下是翻译`, `["一", "二"]`)
	tr := ChatTranslator{BaseURL: srv.URL, Model: "m"}
	got, err := tr.Translate(context.Background(), []core.Segment{{Text: "one"}, {Text: "two"}}, "简体中文")
	if err != nil {
		t.Fatal(err)
	}
	if *calls != 3 || got[0].Text != "一" || got[1].Text != "二" {
		t.Fatalf("calls = %d, got %#v", *calls, got)
	}
}

// A nearly complete large reply is split into smaller requests after retries,
// so a single omitted line does not fail the whole film.
func TestChatTranslatorSplitsANearlyCompleteBatch(t *testing.T) {
	srv, seen := fakeChat(t, func(lines []string) string {
		if len(lines) == 8 {
			return upper(lines[:7])
		}
		return upper(lines)
	})
	segments := make([]core.Segment, 8)
	for i := range segments {
		segments[i] = core.Segment{Text: fmt.Sprintf("line %d", i)}
	}
	tr := ChatTranslator{BaseURL: srv.URL + "/v1", APIKey: "secret", Model: "m"}
	got, err := tr.Translate(context.Background(), segments, "English")
	if err != nil {
		t.Fatal(err)
	}
	if len(*seen) != maxBatchSends+2 || len(got) != len(segments) {
		t.Fatalf("requests = %d, segments = %d", len(*seen), len(got))
	}
	for i, s := range got {
		if s.Text != fmt.Sprintf("LINE %d", i) {
			t.Fatalf("segment %d = %#v", i, s)
		}
	}
}

// A batch that still fails after it was sent again, and in halves, stays untranslated where it fails, the rest of the film is translated, and the error says how many lines were left.
func TestChatTranslatorLeavesAFailedBatchUntranslated(t *testing.T) {
	var calls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		var req chatRequest
		json.NewDecoder(r.Body).Decode(&req)
		var lines []string
		json.Unmarshal([]byte(req.Messages[1].Content), &lines)
		content := upper(lines)
		if lines[0] == "line 0" {
			content = `["broken"]`
		}
		json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]string{"role": "assistant", "content": content}}},
		})
	}))
	t.Cleanup(srv.Close)
	segments := make([]core.Segment, translateBatch+3)
	for i := range segments {
		segments[i] = core.Segment{Start: time.Duration(i) * time.Second, Text: fmt.Sprintf("line %d", i)}
	}
	tr := ChatTranslator{BaseURL: srv.URL, Model: "m"}
	got, err := tr.Translate(context.Background(), segments, "English")
	var partial *UntranslatedError
	// The batch's first half, which starts with line 0, fails again; its second half comes back.
	half := translateBatch / 2
	if !errors.As(err, &partial) || partial.Lines != half || partial.Total != len(segments) {
		t.Fatalf("err = %v", err)
	}
	if calls != 2*maxBatchSends+2 || len(got) != len(segments) {
		t.Fatalf("calls = %d, %d segments", calls, len(got))
	}
	if got[0].Text != "" || got[half-1].Text != "" || got[half].Text != fmt.Sprintf("LINE %d", half) || got[translateBatch].Text != fmt.Sprintf("LINE %d", translateBatch) || got[translateBatch].Start != segments[translateBatch].Start {
		t.Fatalf("got %#v", got)
	}
}

// Batches that fail one after another are the service's trouble, not their lines': the translation stops rather than sending every batch of the film in vain.
func TestChatTranslatorStopsAfterFailedBatchesInARow(t *testing.T) {
	srv, calls := replyChat(t, `not json`)
	segments := make([]core.Segment, translateBatch*(maxFailedBatches+2))
	for i := range segments {
		segments[i] = core.Segment{Text: "a"}
	}
	tr := ChatTranslator{BaseURL: srv.URL, Model: "m"}
	_, err := tr.Translate(context.Background(), segments, "English")
	var partial *UntranslatedError
	if err == nil || errors.As(err, &partial) || ClassifyTranslate(err.Error()) != TranslateMalformed {
		t.Fatalf("err = %v", err)
	}
	if *calls != maxFailedBatches*maxBatchSends {
		t.Fatalf("calls = %d", *calls)
	}
}

// A key the API rejects is not a batch's trouble: the translation fails at once.
func TestChatTranslatorFailsAtOnceOnARejectedKey(t *testing.T) {
	srv, calls := flakyChat(t, http.StatusForbidden)
	tr := ChatTranslator{BaseURL: srv.URL, Model: "m"}
	segments := make([]core.Segment, translateBatch*2)
	_, err := tr.Translate(context.Background(), segments, "English")
	if err == nil || *calls != 1 || ClassifyTranslate(err.Error()) != TranslateAuth {
		t.Fatalf("calls = %d, err = %v", *calls, err)
	}
}

func TestClassifyTranslate(t *testing.T) {
	for msg, want := range map[string]TranslateFail{
		"translation API returned 401 Unauthorized: invalid key":                                                                         TranslateAuth,
		"translation API returned 403 Forbidden: ":                                                                                       TranslateAuth,
		"translation API returned 404 Not Found: no such model":                                                                          TranslateRejected,
		"translation API returned 400 Bad Request: model is required":                                                                    TranslateRejected,
		"translation API returned 429 Too Many Requests: slow down":                                                                      TranslateBusy,
		"translation API returned 503 Service Unavailable: capacity_limited":                                                             TranslateBusy,
		"translation API returned 402 Payment Required: Insufficient Balance":                                                            TranslateQuota,
		`translation API returned 429 Too Many Requests: {"error":{"type":"insufficient_quota"}}`:                                        TranslateQuota,
		"translation API returned 403 Forbidden: Arrearage":                                                                              TranslateQuota,
		`Post "https://api.example.com/v1/chat/completions": context deadline exceeded (Client.Timeout exceeded while awaiting headers)`: TranslateTimeout,
		"decode translation response: context deadline exceeded (Client.Timeout or context cancellation while reading body)":             TranslateTimeout,
		`Post "https://api.example.com/v1/chat/completions": dial tcp: lookup api.example.com: no such host`:                             TranslateNetwork,
		`Post "http://127.0.0.1:1/chat/completions": dial tcp 127.0.0.1:1: connect: connection refused`:                                  TranslateNetwork,
		"decode translation response: unexpected EOF":                                                                                    TranslateNetwork,
		"decode translation response: invalid character 'c' looking for beginning of value":                                              TranslateMalformed,
		"translation is not a JSON array of strings: invalid character '好'":                                                              TranslateMalformed,
		"translation returned 3 lines for 40":                                                                                            TranslateMalformed,
		"translation API returned no choices":                                                                                            TranslateMalformed,
		"something nobody has seen":                                                                                                      "",
	} {
		if got := ClassifyTranslate("translate: " + msg); got != want {
			t.Errorf("%q: %q, want %q", msg, got, want)
		}
	}
}

// TestChatTranslatorListsModels checks that Models asks the endpoint's /models with the key, returns the ids sorted, and renews a key the API rejects once through Credential, as Chat does.
func TestChatTranslatorListsModels(t *testing.T) {
	var auth []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/v1/models" {
			http.NotFound(w, r)
			return
		}
		auth = append(auth, r.Header.Get("Authorization"))
		if r.Header.Get("Authorization") != "Bearer fresh" {
			http.Error(w, `{"error":"expired"}`, http.StatusUnauthorized)
			return
		}
		_, _ = io.WriteString(w, `{"object":"list","data":[{"id":"zeta-chat"},{"id":"alpha-chat"},{"id":""},{"id":"alpha-chat"}]}`)
	}))
	defer server.Close()
	renewed := false
	translator := ChatTranslator{Credential: func(_ context.Context, renew bool) (Endpoint, error) {
		key := "stale"
		if renew {
			renewed, key = true, "fresh"
		}
		return Endpoint{BaseURL: server.URL + "/v1/", APIKey: key}, nil
	}}
	models, err := translator.Models(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !renewed || !slices.Equal(models, []string{"alpha-chat", "zeta-chat"}) {
		t.Fatalf("renewed %v models %q auth %q", renewed, models, auth)
	}
	if _, err := (ChatTranslator{BaseURL: server.URL + "/v1", APIKey: "wrong"}).Models(context.Background()); err == nil || !strings.Contains(err.Error(), "401") {
		t.Fatalf("a rejected key: %v", err)
	}
	if _, err := (ChatTranslator{}).Models(context.Background()); err == nil {
		t.Fatal("no base URL gave no error")
	}
}

// An account out of credit fails every request the same way until it is topped up, so its answer is neither retried nor left behind as one untranslated batch: the translation stops at once and says so.
func TestChatTranslatorStopsAtOnceWhenOutOfCredit(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		body   string
	}{
		{name: "402", status: http.StatusPaymentRequired, body: `{"error":{"message":"Insufficient Balance"}}`},
		{name: "429 insufficient_quota", status: http.StatusTooManyRequests, body: `{"error":{"message":"You exceeded your current quota, please check your plan and billing details.","type":"insufficient_quota"}}`},
		{name: "403 credit", status: http.StatusForbidden, body: `{"error":{"message":"Your credit balance is too low"}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			old := retryBaseDelay
			retryBaseDelay = time.Millisecond
			t.Cleanup(func() { retryBaseDelay = old })
			calls := 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				http.Error(w, tc.body, tc.status)
			}))
			t.Cleanup(srv.Close)
			tr := ChatTranslator{BaseURL: srv.URL, Model: "m"}
			segments := make([]core.Segment, translateBatch*2)
			_, err := tr.Translate(context.Background(), segments, "English")
			var partial *UntranslatedError
			if err == nil || errors.As(err, &partial) || calls != 1 || ClassifyTranslate("translate: "+err.Error()) != TranslateQuota {
				t.Fatalf("calls = %d, err = %v", calls, err)
			}
		})
	}
}

// A rate limit that does not name the account's credit is still a rate limit: retried, and busy once the retries are spent.
func TestRateLimitIsNotOutOfCredit(t *testing.T) {
	if got := ClassifyTranslate("translate: translation API returned 429 Too Many Requests: Rate limit reached for requests per min"); got != TranslateBusy {
		t.Fatalf("rate limit classified %q", got)
	}
}

// A custom prompt that does not write {{language}} still names the target language, so a prompt that only asks for a tone does not leave the lines in the language they are in.
func TestCustomPromptWithoutTheLanguageStillNamesIt(t *testing.T) {
	prompt := subtitlePrompt("Use a casual tone.", "日本語", "", nil, nil, false)
	if !strings.HasPrefix(prompt, "Use a casual tone.") || !strings.Contains(prompt, "日本語") || !strings.HasSuffix(prompt, replyRule("日本語", false)) {
		t.Fatalf("prompt = %q", prompt)
	}
	// The reply rule names it once more, last.
	if prompt := subtitlePrompt("Translate into {{language}}, casually.", "日本語", "", nil, nil, false); strings.Count(prompt, "日本語") != 2 {
		t.Fatalf("a prompt naming the language named it again: %q", prompt)
	}
	if prompt := subtitlePrompt("", "日本語", "", nil, nil, false); strings.Count(prompt, "日本語") != 2 {
		t.Fatalf("the default prompt: %q", prompt)
	}
}

// Ping says which setting is missing with an error a caller can tell apart.
func TestPingNamesWhatIsMissing(t *testing.T) {
	if err := (ChatTranslator{BaseURL: "https://example.com/v1"}).Ping(context.Background()); !errors.Is(err, ErrNoModel) {
		t.Fatalf("no model: %v", err)
	}
	if err := (ChatTranslator{Model: "m"}).Ping(context.Background()); !errors.Is(err, ErrNoBaseURL) {
		t.Fatalf("no base URL: %v", err)
	}
}

func TestChatTranslatorSendsTheBatchSizeAsked(t *testing.T) {
	srv, seen := fakeChat(t, upper)
	segments := make([]core.Segment, 25)
	for i := range segments {
		segments[i] = core.Segment{Text: fmt.Sprintf("line %d", i)}
	}
	tr := ChatTranslator{BaseURL: srv.URL + "/v1", APIKey: "secret", Model: "m", BatchSize: 10}
	got, err := tr.Translate(context.Background(), segments, "English")
	if err != nil {
		t.Fatal(err)
	}
	if len(*seen) != 3 || len(got) != 25 || got[24].Text != "LINE 24" {
		t.Fatalf("requests = %d, got %d lines", len(*seen), len(got))
	}
	for i, want := range []int{10, 10, 5} {
		var lines []string
		if err := json.Unmarshal([]byte((*seen)[i].Messages[1].Content), &lines); err != nil || len(lines) != want {
			t.Fatalf("batch %d has %d lines, want %d (%v)", i+1, len(lines), want, err)
		}
	}
}

func TestChatTranslatorRetriesAsManyTimesAsAsked(t *testing.T) {
	for _, attempts := range []int{1, 5} {
		srv, calls := flakyChat(t, http.StatusTooManyRequests, http.StatusTooManyRequests, http.StatusTooManyRequests, http.StatusTooManyRequests, http.StatusTooManyRequests, http.StatusTooManyRequests)
		tr := ChatTranslator{BaseURL: srv.URL, Model: "m", Attempts: attempts}
		if _, err := tr.Translate(context.Background(), []core.Segment{{Text: "hello"}}, "English"); err == nil || *calls != attempts {
			t.Fatalf("attempts %d: calls = %d, err = %v", attempts, *calls, err)
		}
	}
}

func TestChatTranslatorSendsTheContextLinesAsked(t *testing.T) {
	srv, seen := fakeChat(t, upper)
	segments := make([]core.Segment, 30)
	for i := range segments {
		segments[i] = core.Segment{Text: fmt.Sprintf("line %d", i)}
	}
	tr := ChatTranslator{BaseURL: srv.URL + "/v1", APIKey: "secret", Model: "m", BatchSize: 10, Context: true, ContextLines: 5}
	if _, err := tr.Translate(context.Background(), segments, "English"); err != nil {
		t.Fatal(err)
	}
	last := (*seen)[2].Messages[0].Content
	if !strings.Contains(last, `[["line 15","LINE 15"],["line 16","LINE 16"],["line 17","LINE 17"],["line 18","LINE 18"],["line 19","LINE 19"]]`) || strings.Contains(last, `"line 14"`) {
		t.Fatalf("the third batch's context is not the five lines before it with their translations:\n%s", last)
	}
	tr.Context = false
	*seen = nil
	if _, err := tr.Translate(context.Background(), segments, "English"); err != nil {
		t.Fatal(err)
	}
	if strings.Contains((*seen)[2].Messages[0].Content, "Earlier lines") {
		t.Fatal("context off still sends earlier lines")
	}
}

// A batch goes with the video's title and the lines said before it, each with its translation so far, the glossary before them, so a name is written as the film wrote it, or as the glossary says.
func TestChatTranslatorSendsTheEarlierTranslationsAndTheTitle(t *testing.T) {
	srv, seen := fakeChat(t, upper)
	tr := ChatTranslator{BaseURL: srv.URL + "/v1", APIKey: "secret", Model: "m", Context: true}
	ctx := WithTitle(WithEarlier(context.Background(), []Earlier{{Line: "Mira waved.", Translation: "米拉挥了挥手。"}, {Line: "Not translated yet."}}), "Night Walk")
	ctx = WithGlossary(ctx, []core.Term{{Source: "Mira", Target: "米菈"}})
	if _, err := tr.Translate(ctx, []core.Segment{{Text: "Mira laughs."}}, "简体中文"); err != nil {
		t.Fatal(err)
	}
	system := (*seen)[0].Messages[0].Content
	title := strings.Index(system, `The video is titled "Night Walk"`)
	glossary := strings.Index(system, "米菈")
	earlier := strings.Index(system, `[["Mira waved.","米拉挥了挥手。"],["Not translated yet."]]`)
	if title < 0 || glossary < 0 || earlier < 0 || !(title < glossary && glossary < earlier) || !strings.Contains(system, "unless the glossary says otherwise") {
		t.Fatalf("system prompt:\n%s", system)
	}
	// Without context the title still goes, and no earlier line.
	tr.Context = false
	*seen = nil
	if _, err := tr.Translate(ctx, []core.Segment{{Text: "Mira laughs."}}, "简体中文"); err != nil {
		t.Fatal(err)
	}
	if system := (*seen)[0].Messages[0].Content; !strings.Contains(system, "Night Walk") || strings.Contains(system, "Mira waved.") {
		t.Fatalf("system prompt without context:\n%s", system)
	}
}

// A batch sent again in halves gives the second half the first half's translations, as the batches before it would.
func TestChatTranslatorGivesTheSecondHalfTheFirstHalfsTranslations(t *testing.T) {
	srv, seen := fakeChat(t, func(lines []string) string {
		if len(lines) == 8 {
			return upper(lines[:7])
		}
		return upper(lines)
	})
	segments := make([]core.Segment, 8)
	for i := range segments {
		segments[i] = core.Segment{Text: fmt.Sprintf("line %d", i)}
	}
	tr := ChatTranslator{BaseURL: srv.URL + "/v1", APIKey: "secret", Model: "m", Context: true}
	if _, err := tr.Translate(context.Background(), segments, "English"); err != nil {
		t.Fatal(err)
	}
	last := (*seen)[len(*seen)-1].Messages[0].Content
	if !strings.Contains(last, `[["line 0","LINE 0"],["line 1","LINE 1"],["line 2","LINE 2"],["line 3","LINE 3"]]`) {
		t.Fatalf("the second half's context:\n%s", last)
	}
}

// A reply that copies the [line, translation] shape of the earlier lines is not the batch's translation: joined, it would put the line itself in its translation.
func TestChatTranslatorDoesNotTakeACopiedPairForATranslation(t *testing.T) {
	sends := 0
	srv, _ := fakeChat(t, func(lines []string) string {
		sends++
		if sends == 1 {
			out, _ := json.Marshal([][]string{{lines[0], "米拉笑了。"}})
			return string(out)
		}
		return `["米拉笑了。"]`
	})
	tr := ChatTranslator{BaseURL: srv.URL + "/v1", APIKey: "secret", Model: "m"}
	got, err := tr.Translate(context.Background(), []core.Segment{{Text: "Mira laughs."}}, "简体中文")
	if err != nil || sends != 2 || got[0].Text != "米拉笑了。" {
		t.Fatalf("got %+v, %v after %d sends", got, err, sends)
	}
}

// A reply that sends a batch's lines back in the script only their language writes is sent again, saying so; the last reply is taken as it is. Lines two scripts write alike, as Simplified and Traditional Chinese, or a name kept in kana, are not taken for lines sent back.
func TestChatTranslatorSendsAgainLinesSentBackUntranslated(t *testing.T) {
	lines := []string{"おはようございます", "ちょっと待ってください", "ありがとう"}
	for _, c := range []struct {
		name     string
		texts    []string
		reply    func(sends int, lines []string) string
		language string
		sends    int
		want     string
	}{
		{"sent back, then translated", lines, func(sends int, lines []string) string {
			if sends == 1 {
				out, _ := json.Marshal([]string{"おはようございます。", "ちょっと待って下さい", "ありがとう"})
				return string(out)
			}
			return `["早上好","请稍等","谢谢"]`
		}, "简体中文", 2, "早上好"},
		{"sent back every time", lines, func(int, []string) string {
			out, _ := json.Marshal(lines)
			return string(out)
		}, "简体中文", maxBatchSends, "おはようございます"},
		{"a name kept in kana", []string{"ねえ、てる子！", "てる子が来た"}, func(int, []string) string {
			return `["喂，てる子！","てる子来了"]`
		}, "简体中文", 1, "喂，てる子！"},
		{"two scripts writing a line alike", []string{"好的。", "我知道了。"}, func(int, []string) string {
			return `["好的。","我知道了。"]`
		}, "繁體中文", 1, "好的。"},
		{"into Japanese", lines, func(int, []string) string {
			out, _ := json.Marshal(lines)
			return string(out)
		}, "日本語", 1, "おはようございます"},
	} {
		sends := 0
		var systems []string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			sends++
			var req chatRequest
			json.NewDecoder(r.Body).Decode(&req)
			systems = append(systems, req.Messages[0].Content)
			var got []string
			json.Unmarshal([]byte(req.Messages[1].Content), &got)
			json.NewEncoder(w).Encode(map[string]any{"choices": []map[string]any{{"message": map[string]string{"role": "assistant", "content": c.reply(sends, got)}}}})
		}))
		segments := make([]core.Segment, len(c.texts))
		for i, text := range c.texts {
			segments[i] = core.Segment{Text: text}
		}
		got, err := ChatTranslator{BaseURL: srv.URL, Model: "m"}.Translate(context.Background(), segments, c.language)
		srv.Close()
		if err != nil || sends != c.sends || got[0].Text != c.want {
			t.Fatalf("%s: %d sends, got %+v, %v", c.name, sends, got, err)
		}
		if sends > 1 && !strings.Contains(systems[1], "sent these lines back in their own language") {
			t.Fatalf("%s: sent again without saying why:\n%s", c.name, systems[1])
		}
	}
}

// A request that failed as a service does for a while is transient; lines left untranslated while the rest came back, a rejected request and a source of the user's own are not.
func TestTransientFailures(t *testing.T) {
	busy := &statusError{code: 503, status: "503 Service Unavailable"}
	for _, c := range []struct {
		err  error
		want bool
	}{
		{busy, true},
		{&statusError{code: 429, status: "429 Too Many Requests"}, true},
		{&statusError{code: 429, status: "429 Too Many Requests", detail: "insufficient_quota"}, false},
		{&statusError{code: 400, status: "400 Bad Request", detail: "content_filter"}, false},
		{&url.Error{Op: "Post", URL: "https://example.com", Err: errors.New("connection refused")}, true},
		{&UntranslatedError{Lines: 3, Total: 40, Err: busy}, false},
		{&lineCountError{got: 1, want: 3}, false},
		{ErrOffline, false},
		{&engineError{name: "plugin", err: busy}, false},
		{nil, false},
	} {
		if got := transient(c.err); got != c.want {
			t.Fatalf("transient(%v) = %v", c.err, got)
		}
	}
}

// A reply cut off before its end, where a gateway ended it or at the model's token limit, is the batch sent again in halves at once, rather than whole again: each half's reply is half as long.
func TestChatTranslatorSplitsABatchWhoseReplyWasCutOff(t *testing.T) {
	for _, c := range []struct {
		name string
		cut  func(full string) (string, string)
	}{
		{"ended early", func(full string) (string, string) { return full[:len(full)/2], "stop" }},
		{"at the token limit", func(full string) (string, string) { return "```json\n" + full[:len(full)-5], "length" }},
	} {
		sends := map[int]int{}
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var req chatRequest
			json.NewDecoder(r.Body).Decode(&req)
			var lines []string
			json.Unmarshal([]byte(req.Messages[1].Content), &lines)
			sends[len(lines)]++
			content, finish := upper(lines), "stop"
			if len(lines) == 8 {
				content, finish = c.cut(content)
			}
			json.NewEncoder(w).Encode(map[string]any{"choices": []map[string]any{{"message": map[string]string{"role": "assistant", "content": content}, "finish_reason": finish}}})
		}))
		segments := make([]core.Segment, 8)
		for i := range segments {
			segments[i] = core.Segment{Text: fmt.Sprintf("line %d", i)}
		}
		got, err := ChatTranslator{BaseURL: srv.URL, Model: "m"}.Translate(context.Background(), segments, "English")
		srv.Close()
		if err != nil || got[7].Text != "LINE 7" || sends[8] != 1 || sends[4] != 2 {
			t.Fatalf("%s: got %+v, %v after sends %v", c.name, got, err, sends)
		}
	}
	// A reply that is not an array at all is no cut-off: it is sent again whole, as before.
	if cutOff(chatResponse{Choices: []struct {
		Message      chatMessage `json:"message"`
		FinishReason string      `json:"finish_reason"`
	}{{Message: chatMessage{Content: "Sorry, I can't help with that."}}}}) {
		t.Fatal("prose taken for a cut-off reply")
	}
}

// A batch sent again in halves keeps the half that came back when the other fails every time, as a model that merges two lines into one does: those lines alone are left untranslated.
func TestChatTranslatorKeepsTheHalfThatCameBack(t *testing.T) {
	srv, _ := fakeChat(t, func(lines []string) string {
		switch {
		case len(lines) == 8:
			return upper(lines[:7])
		case lines[0] == "line 4":
			return `["LINE 4 AND 5 AND 6 AND 7"]`
		}
		return upper(lines)
	})
	segments := make([]core.Segment, 8)
	for i := range segments {
		segments[i] = core.Segment{Text: fmt.Sprintf("line %d", i)}
	}
	got, err := ChatTranslator{BaseURL: srv.URL + "/v1", APIKey: "secret", Model: "m"}.Translate(context.Background(), segments, "English")
	var partial *UntranslatedError
	if !errors.As(err, &partial) || partial.Lines != 4 || len(got) != 8 || got[3].Text != "LINE 3" || got[4].Text != "" {
		t.Fatalf("got %+v, %v", got, err)
	}
}

// A model whose every reply stops at its token limit before it writes a line, as a reasoning model that spends its whole budget thinking, is not sent every line of a batch alone: a batch is sent as any reply not its lines is, and the translation stops after maxFailedBatches of them.
func TestChatTranslatorBoundsAModelAlwaysCutOffBeforeALine(t *testing.T) {
	for _, c := range []struct {
		content string
		sends   int
	}{
		{"", maxFailedBatches * maxBatchSends},
		// A reply that began its array, which may be the batch's lines written wrong, is sent once more in halves.
		{"```json\n[", maxFailedBatches * 3 * maxBatchSends},
	} {
		calls := 0
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls++
			json.NewEncoder(w).Encode(map[string]any{"choices": []map[string]any{{"message": map[string]string{"role": "assistant", "content": c.content}, "finish_reason": "length"}}})
		}))
		segments := make([]core.Segment, translateBatch*(maxFailedBatches+2))
		for i := range segments {
			segments[i] = core.Segment{Text: fmt.Sprintf("line %d", i)}
		}
		_, err := ChatTranslator{BaseURL: srv.URL, Model: "m"}.Translate(context.Background(), segments, "English")
		srv.Close()
		if err == nil || calls != c.sends {
			t.Fatalf("%q: %v after %d requests, want %d", c.content, err, calls, c.sends)
		}
	}
}
