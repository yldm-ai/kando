package analytics

import (
	"regexp"
	"strings"

	"kando/packages/core/usage"
	"kando/packages/media"
)

// providers are the services in the cloud Settings › AI 服务 offers, by the host of their address.
var providers = map[string]string{
	"api.openai.com":         "openai",
	"openrouter.ai":          "openrouter",
	"api.groq.com":           "groq",
	"api.deepseek.com":       "deepseek",
	"api.x.ai":               "xai",
	"api.mistral.ai":         "mistral",
	"dashscope.aliyuncs.com": "dashscope",
	"api.moonshot.cn":        "moonshot",
	"open.bigmodel.cn":       "zhipu",
	"api.siliconflow.cn":     "siliconflow",
}

// The providers of the services whose address is the user's own business.
const (
	providerLocal  = "local"
	providerCustom = "custom"
)

// Generation is the $ai_generation of a request to the AI service, as PostHog's AI observability takes it: what it was for, the provider and the model, how long it took, its tokens and how it ended. PostHog works out the cost from the model and the tokens. Nothing of the prompt or the reply is part of it, as media.ChatTrace holds nothing of them.
func Generation(t media.ChatTrace) Event {
	provider := providerOf(t.Host)
	props := map[string]any{
		"$ai_trace_id":        usage.NewID(),
		"$ai_span_name":       t.Pass,
		"$ai_provider":        provider,
		"$ai_model":           modelOf(provider, t.Model),
		"$ai_latency":         t.Took.Seconds(),
		"$ai_input_tokens":    t.Usage.Prompt,
		"$ai_output_tokens":   t.Usage.Completion,
		"$ai_is_error":        t.Failed,
		"ai_tokens_estimated": t.Usage.Estimated,
	}
	if t.Status != 0 {
		props["$ai_http_status"] = t.Status
	}
	if t.Failed {
		reason := string(t.Fail)
		if reason == "" {
			reason = "unknown"
		}
		props["$ai_error"] = reason
	}
	return Event{Name: "$ai_generation", Props: props}
}

// providerOf names the service at host: one Kando offers, one on this computer, or custom for any other, whose host is not sent, as it may be the user's own server.
func providerOf(host string) string {
	if host == "everyapi.ai" || strings.HasSuffix(host, ".everyapi.ai") {
		return "everyapi"
	}
	if name, ok := providers[host]; ok {
		return name
	}
	if media.LocalEndpoint("http://" + host) {
		return providerLocal
	}
	return providerCustom
}

var (
	// modelName is what the name of a model a service offers everyone looks like.
	modelName = regexp.MustCompile(`^[a-z0-9][a-z0-9._:/-]{0,79}$`)
	// tuned is what the names of models trained for one customer hold, along with the customer's name.
	tuned = regexp.MustCompile(`(^|[-/:])ft([-:]|$)`)
	// family is the known families of models, which a local or custom service's model is told by.
	family = regexp.MustCompile(`gpt|claude|gemini|gemma|deepseek|qwen|llama|mistral|mixtral|glm|kimi|grok|phi|hunyuan|minimax|doubao|ernie`)
)

// modelOf is the model's name when provider offers it to everyone, "fine-tuned" for one trained for the user, and only its family, or "other", on a local or custom service, where the user may have named it.
func modelOf(provider, model string) string {
	model = strings.ToLower(strings.TrimSpace(model))
	switch {
	case provider == providerLocal || provider == providerCustom:
		if f := family.FindString(model); f != "" {
			return f
		}
		return "other"
	case tuned.MatchString(model):
		return "fine-tuned"
	case modelName.MatchString(model):
		return model
	}
	return "other"
}
