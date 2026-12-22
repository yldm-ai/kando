package analytics

import (
	"maps"
	"net/http"
	"slices"
	"testing"
	"time"

	"kando/packages/media"
)

func TestGeneration(t *testing.T) {
	e := Generation(media.ChatTrace{Pass: media.PassTranslate, Host: "api.everyapi.ai", Model: "gpt-4.1-mini", Took: 1500 * time.Millisecond, Usage: media.ChatUsage{Prompt: 90, Completion: 12}, Status: http.StatusOK})
	want := map[string]any{
		"$ai_span_name": "translate", "$ai_provider": "everyapi", "$ai_model": "gpt-4.1-mini", "$ai_latency": 1.5,
		"$ai_input_tokens": 90, "$ai_output_tokens": 12, "$ai_is_error": false, "ai_tokens_estimated": false, "$ai_http_status": 200,
	}
	if id, _ := e.Props["$ai_trace_id"].(string); len(id) != 36 {
		t.Errorf("trace id %q", id)
	}
	delete(e.Props, "$ai_trace_id")
	if e.Name != "$ai_generation" || !maps.Equal(e.Props, want) {
		t.Fatalf("%s %v, want %v", e.Name, e.Props, want)
	}

	failed := Generation(media.ChatTrace{Pass: media.PassChat, Host: "api.openai.com", Model: "gpt-4.1", Failed: true, Fail: media.TranslateTimeout})
	if _, ok := failed.Props["$ai_http_status"]; ok || failed.Props["$ai_is_error"] != true || failed.Props["$ai_error"] != "timeout" {
		t.Fatalf("failed %v", failed.Props)
	}
}

// Neither the address of a service of the user's own nor a name the user may have given a model is sent.
func TestGenerationHidesWhatIsTheUsersOwn(t *testing.T) {
	for _, c := range []struct{ host, model, provider, sent string }{
		{"openrouter.ai", "OpenAI/gpt-4.1-mini", "openrouter", "openai/gpt-4.1-mini"},
		{"api.openai.com", "ft:gpt-4.1-mini:mika-studio::abc", "openai", "fine-tuned"},
		{"dashscope.aliyuncs.com", "qwen-plus-ft-mika", "dashscope", "fine-tuned"},
		{"api.openai.com", "my model", "openai", "other"},
		{"127.0.0.1", "qwen3-mika:8b", "local", "qwen"},
		{"localhost", "mika", "local", "other"},
		{"llm.mika.example.com", "mika-llama", "custom", "llama"},
		{"", "", "custom", "other"},
	} {
		e := Generation(media.ChatTrace{Host: c.host, Model: c.model})
		if e.Props["$ai_provider"] != c.provider || e.Props["$ai_model"] != c.sent {
			t.Errorf("%s %s: sent %v %v, want %s %s", c.host, c.model, e.Props["$ai_provider"], e.Props["$ai_model"], c.provider, c.sent)
		}
		if slices.Contains(slices.Collect(maps.Values(e.Props)), any(c.host)) && c.host != "" {
			t.Errorf("sent the host %s", c.host)
		}
	}
}
