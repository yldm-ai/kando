package analytics

import (
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/getsentry/sentry-go"
)

// SentryDSN is the Sentry project Errors reports to, set as a release is built (-ldflags -X, from the SENTRY_DSN secret of package.yml). Empty, as in every other build, reports nothing.
var SentryDSN string

// maxErrors bounds how many errors one run reports.
const maxErrors = 20

// errStopped is what a report is refused with once nothing may be sent.
var errStopped = errors.New("usage statistics are off")

// Errors reports to Sentry, of the $exception events, those that say something is wrong with Kando: a crash, and a job that failed for no reason JobFailure knows or for one that may be Kando's or yt-dlp's to mend (reported). The other reasons (no key, no credit, no speech, no network, a site that limits downloads) are the user's to settle, or pass by themselves, and stay in PostHog. A report is made of the event, which holds nothing of the user's, and goes under no id at all. A nil Errors reports nothing.
type Errors struct {
	sentry *sentry.Client
	// sent are the errors this run has reported, each once.
	sent map[string]bool
}

// NewErrors is an Errors of the project at dsn, or nil, which reports nothing, when dsn is empty or no DSN. off is asked before each report is sent, from the SDK's goroutine, so that one waiting when the user turned the statistics off, or offline mode came on, is dropped.
func NewErrors(dsn string, off func() bool) *Errors {
	if dsn == "" {
		return nil
	}
	c, err := sentry.NewClient(sentry.ClientOptions{
		Dsn:         dsn,
		Environment: "production",
		// The SDK would otherwise send the computer's name, which often holds its owner's.
		ServerName: "kando-desktop",
		// Every error is reported; no trace, profile, log or breadcrumb is.
		SampleRate:       1,
		EnableTracing:    false,
		TracesSampleRate: 0,
		MaxBreadcrumbs:   -1,
		DataCollection:   nothing(),
		// The default integrations add the computer, the module list and the SENTRY_TAGS_* environment.
		Integrations:  func([]sentry.Integration) []sentry.Integration { return nil },
		BeforeSend:    scrub,
		HTTPTransport: gate{off: off, next: http.DefaultTransport},
	})
	if err != nil {
		return nil
	}
	return &Errors{sentry: c, sent: map[string]bool{}}
}

// gate sends a request only while off says no.
type gate struct {
	off  func() bool
	next http.RoundTripper
}

func (g gate) RoundTrip(r *http.Request) (*http.Response, error) {
	if g.off != nil && g.off() {
		if r.Body != nil {
			_ = r.Body.Close()
		}
		return nil, errStopped
	}
	return g.next.RoundTrip(r)
}

// Send reports e, an $exception with the properties every event has (app_version, os, arch), in the background, unless it is one Sentry is not for or this run has reported it.
func (s *Errors) Send(e Event) {
	if s == nil || e.Name != Exception {
		return
	}
	items, _ := e.Props["$exception_list"].([]map[string]any)
	if len(items) != 1 {
		return
	}
	text := func(m map[string]any, key string) string { v, _ := m[key].(string); return v }
	kind, value, reason := text(items[0], "type"), text(items[0], "value"), text(e.Props, "reason")
	if !reported(reason) {
		return
	}
	if key := kind + "|" + value; s.sent[key] || len(s.sent) >= maxErrors {
		return
	} else {
		s.sent[key] = true
	}

	level := sentry.LevelError
	handled := text(e.Props, "$exception_level") != "fatal"
	if !handled {
		level = sentry.LevelFatal
	}
	event := sentry.NewEvent()
	event.Level = level
	event.Release = "kando@" + text(e.Props, "app_version")
	event.Tags = map[string]string{}
	for _, key := range []string{"os", "arch", "stage", "exit_code"} {
		if v := text(e.Props, key); v != "" {
			event.Tags[key] = v
		}
	}
	exception := sentry.Exception{Type: kind, Value: value, Mechanism: &sentry.Mechanism{Type: "generic", Handled: &handled}}
	stack, _ := items[0]["stacktrace"].(map[string]any)
	if frames, _ := stack["frames"].([]map[string]any); len(frames) > 0 {
		trace := &sentry.Stacktrace{}
		// Sentry takes the outermost first.
		for _, f := range slices.Backward(frames) {
			line, _ := f["lineno"].(int)
			inApp, _ := f["in_app"].(bool)
			trace.Frames = append(trace.Frames, sentry.Frame{Function: text(f, "function"), Filename: text(f, "filename"), Lineno: line, InApp: inApp})
		}
		exception.Stacktrace = trace
	}
	event.Exception = []sentry.Exception{exception}
	if fingerprint := text(e.Props, "$exception_fingerprint"); fingerprint != "" {
		event.Fingerprint = strings.Split(fingerprint, ":")
	}
	s.sentry.CaptureEvent(event, nil, nil)
}

// nothing has the SDK collect no personal data by itself: what SendDefaultPII false, which DataCollection replaces, stood for, and the headers, cookies, query and bodies too.
func nothing() *sentry.DataCollection {
	off := &sentry.KeyValueCollectionBehavior{Mode: sentry.CollectionOff}
	return &sentry.DataCollection{
		UserInfo:    sentry.Set(false),
		Cookies:     off,
		HTTPHeaders: &sentry.HeaderCollectionConfig{Request: off, Response: off},
		HTTPBodies:  []sentry.BodyType{},
		QueryParams: off,
	}
}

// scrub is the last look at a report before it is sent. Send puts none of this in one; should a later change or a new version of the SDK, it still does not leave the computer.
func scrub(event *sentry.Event, _ *sentry.EventHint) *sentry.Event {
	event.User = sentry.User{}
	event.Request = nil
	event.Breadcrumbs = nil
	event.Contexts = nil
	event.Modules = nil
	event.Attachments = nil
	event.Message = ""
	return event
}
