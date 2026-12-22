package session

import (
	"sync/atomic"

	"kando/packages/core/usage"

	"github.com/nsgo-dev/nsgo/core"
)

// stats are the anonymous usage statistics the phone sends (package usage, which the desktop app shares): app_started as the store has been read, film_imported as a computer takes a link the phone sent, and review_completed as a review is answered to its end. An event says what kind of thing was done, the app's version, the platform and language codes; never what film, link, line or word it was done to. The computer that takes a link counts its own film_imported too, under the desktop's $lib.
//
// Nothing is sent while the user turned 使用情况统计 off in Settings (store.Prefs.NoAnalytics), when KANDO_ANALYTICS is off or from a test binary (usage.Allowed): an event is not even queued then, and one queued before the switch went off is dropped as it would be sent (stop, which the client's goroutine reads).
type stats struct {
	client *usage.Client
	stop   atomic.Bool
}

// Analytics reports whether the usage statistics are on, as Settings' switch shows them. Read it in a binding.
func (s *Session) Analytics() bool { return !s.prefs.Get().NoAnalytics }

// SetAnalytics turns the usage statistics on or off and keeps that. Off, nothing more is sent from now on, not even what was queued.
func (s *Session) SetAnalytics(on bool) {
	p := s.prefs.GetUntracked()
	p.NoAnalytics = !on
	s.stats.stop.Store(!on)
	s.SetPrefs(p)
}

// statsLoaded takes the switch the store kept and sends app_started.
func (s *Session) statsLoaded() {
	s.stats.stop.Store(s.prefs.GetUntracked().NoAnalytics)
	s.capture("app_started", nil)
}

// statsImported sends film_imported as a computer took link from the phone: the kind of place it is, never the link.
func (s *Session) statsImported(link string) {
	s.capture("film_imported", map[string]any{"source_type": usage.SourceKind(link), "target_language": s.Target()})
}

// Reviewed sends review_completed as a review is answered to its end, after answers answers.
func (s *Session) Reviewed(answers int) {
	s.capture("review_completed", map[string]any{"cards": answers})
}

// capture sends the event name with props and the properties every event has, unless the statistics are off. The first event makes the id and keeps it with the preferences.
func (s *Session) capture(name string, props map[string]any) {
	p := s.prefs.GetUntracked()
	if p.NoAnalytics || !usage.Allowed() {
		return
	}
	if p.AnalyticsID == "" || !usage.ValidID(p.AnalyticsID) {
		p.AnalyticsID = usage.NewID()
		s.SetPrefs(p)
	}
	if s.stats.client == nil {
		s.stats.client = usage.New(usage.Endpoint, usage.Key, usage.LibMobile, s.stats.stop.Load)
	}
	all := map[string]any{
		"app_version":  core.App().Version,
		"os":           s.cfg.Platform,
		"app_language": p.Language,
	}
	for k, v := range props {
		all[k] = v
	}
	s.stats.client.Capture(p.AnalyticsID, name, all)
}
