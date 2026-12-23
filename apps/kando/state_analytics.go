package main

import (
	"runtime"
	"sync/atomic"

	"kando/apps/kando/analytics"
	"kando/packages/core/usage"
)

// analyticsUI is the usage statistics (packages usage and analytics): the random id the events go under, kept in settings.json and made with the first event, whether the user turned 使用情况统计 off in Settings › 隐私 (off, kept in settings.json, and stop, the same switch as the client's goroutine reads it), the client that sends them, and what the events follow between two looks: the shelf's jobs by id (jobs, of the shelf at shelf, once seen), the plan whose checkout was being asked for, and whether the review was done.
//
// Nothing is sent while any of these says no: the user's switch is off, offline mode is on (privacyUI), KANDO_ANALYTICS is off or the binary is a test's (usage.Allowed). An event is not even queued then, and one queued before the switch went off or offline mode came on is dropped as it would be sent (usage.New's off). An event says what kind of thing was done, never what film, line or word it was done to.
type analyticsUI struct {
	id     string
	off    bool
	stop   *atomic.Bool
	client *usage.Client
	// errors reports the errors among the events to Sentry too, nil in a build without its DSN; it is made with client and asks the same switches.
	errors *analytics.Errors

	jobs   map[string]analytics.Job
	shelf  string
	seen   bool
	buying string
	review bool
}

func newAnalyticsUI() analyticsUI { return analyticsUI{stop: new(atomic.Bool)} }

// savedAnalytics is the usage statistics' part of settings.json: the id the events go under, which says nothing of the user or their Kando account, and whether the user turned them off (on unless they did).
type savedAnalytics struct {
	AnalyticsID  string `json:"analyticsId,omitempty"`
	AnalyticsOff bool   `json:"analyticsOff,omitempty"`
}

func (s *savedAnalytics) clean() {
	if !usage.ValidID(s.AnalyticsID) {
		s.AnalyticsID = ""
	}
}

// analyticsHooks: app_started once the window is ready; film_imported, transcription_completed and translation_completed as the shelf's jobs change (analytics.JobEvents); plus_checkout_started and review_completed as the app's state changes. The errors and the AI service's requests are state_analytics_errors.go's.
func (a *app) analyticsHooks() areaHooks {
	return areaHooks{
		save: func(saved *savedSettings) {
			saved.savedAnalytics = savedAnalytics{AnalyticsID: a.analytics.id, AnalyticsOff: a.analytics.off}
		},
		restore: func(saved savedSettings) {
			a.analytics.id = saved.AnalyticsID
			a.analyticsSetOff(saved.AnalyticsOff)
			a.analyticsTraceAI()
		},
		ready: func() {
			a.analyticsCapture("app_started", nil)
			a.analyticsLastCrash()
		},
		shelfChanged: a.analyticsFollowShelf,
		afterChange:  a.analyticsFollow,
	}
}

// analyticsSending reports whether an event may be sent now: the user's switch is on, offline mode is off and usage.Allowed.
func (a *app) analyticsSending() bool {
	return !a.analytics.off && !a.privacy.offline && usage.Allowed()
}

// analyticsSetOff keeps whether the user turned the usage statistics off, for the app and for the client's goroutine.
func (a *app) analyticsSetOff(off bool) {
	s := &a.analytics
	if s.stop == nil {
		s.stop = new(atomic.Bool)
	}
	s.off = off
	s.stop.Store(off)
}

// analyticsSetOn turns the usage statistics on or off from Settings › 隐私 and saves that. Off, nothing more is sent from now on, not even what was queued.
func (a *app) analyticsSetOn(on bool) {
	if a.analytics.off == !on {
		return
	}
	a.analyticsSetOff(!on)
	if err := a.saveSettings(); err != nil {
		a.saveErr = a.messages().SettingsSaveFailed(err.Error())
	}
}

// analyticsCapture sends the event name with props and the properties every event has, unless analyticsSending says no. The first event makes the id and saves it with the settings.
func (a *app) analyticsCapture(name string, props map[string]any) {
	if !a.analyticsSending() {
		return
	}
	s := &a.analytics
	if s.id == "" {
		s.id = usage.NewID()
		_ = a.saveSettingsChanged()
	}
	if s.client == nil {
		// The client asks offline mode's switch and the user's from its own goroutine; privacyApply and analyticsSetOff keep the one switch each for the app's life.
		now, stop := a.privacy.now, s.stop
		off := func() bool { return now != nil && now.Load() || stop != nil && stop.Load() }
		s.client = usage.New(usage.Endpoint, usage.Key, usage.LibDesktop, off)
		s.errors = analytics.NewErrors(analytics.SentryDSN, off)
	}
	p := map[string]any{
		"app_version":  appVersion,
		"os":           runtime.GOOS,
		"arch":         runtime.GOARCH,
		"app_language": a.prefs.interfaceLanguage,
	}
	for k, v := range props {
		p[k] = v
	}
	s.client.Capture(s.id, name, p)
	s.errors.Send(analytics.Event{Name: name, Props: p})
}

// analyticsFollowShelf sends the events the shelf's jobs' changes since the last look say happened. The first look, and the first at another shelf, only notes them.
func (a *app) analyticsFollowShelf() {
	s := &a.analytics
	path := a.library.Path()
	fresh := !s.seen || s.shelf != path
	next := make(map[string]analytics.Job, len(a.library.Jobs))
	for _, job := range a.library.Jobs {
		next[job.ID] = analytics.JobOf(job)
		if fresh {
			continue
		}
		was, known := s.jobs[job.ID]
		for _, e := range analytics.JobEvents(was, known, job) {
			a.analyticsCapture(e.Name, e.Props)
		}
		if e, failed := analytics.JobFailure(was, known, job); failed {
			a.analyticsCapture(e.Name, e.Props)
		}
	}
	s.jobs, s.shelf, s.seen = next, path, true
}

// analyticsFollow sends plus_checkout_started as the checkout of Kando Plus that plusBuy asked for opens in the sheet, which a press of 订阅 or 买断 whose ask failed never reaches (funnelFollow's plus_buy_clicked counts the press), and review_completed as a review of the saved lines and words is answered to its end. It changes nothing a binding reads.
func (a *app) analyticsFollow() bool {
	s := &a.analytics
	if buying := a.plus.buying; buying != s.buying {
		if s.buying != "" && a.plus.checkout != "" {
			a.funnelSend(analytics.Event{Name: "plus_checkout_started", Props: map[string]any{"plan": s.buying}})
		}
		s.buying = buying
	}
	r := a.saved.review
	done := r.open && len(r.queue) == 0 && r.reviewed > 0
	if done && !s.review {
		a.analyticsCapture("review_completed", map[string]any{"cards": r.reviewed})
	}
	s.review = done
	return false
}
