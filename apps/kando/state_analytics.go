package main

import (
	"runtime"

	"kando/apps/kando/analytics"
)

// analyticsUI is the product analytics (package analytics): the random id the events go under, kept in settings.json and made with the first event, the client that sends them, and what the events follow between two looks: the shelf's jobs by id (jobs, of the shelf at shelf, once seen), the plan whose checkout was being asked for, and whether the review was done.
//
// Nothing is sent while offline mode is on (privacyUI): an event is not even queued then, and one queued before offline mode came on is dropped as it would be sent (analytics.New's off). KANDO_ANALYTICS=off and a test binary send nothing (analytics.Allowed). An event says what kind of thing was done, never what film, line or word it was done to.
type analyticsUI struct {
	id     string
	client *analytics.Client

	jobs   map[string]analytics.Job
	shelf  string
	seen   bool
	buying string
	review bool
}

func newAnalyticsUI() analyticsUI { return analyticsUI{} }

// savedAnalytics is the analytics' part of settings.json: the id the events go under, which says nothing of the user or their Kando account.
type savedAnalytics struct {
	AnalyticsID string `json:"analyticsId,omitempty"`
}

func (s *savedAnalytics) clean() {
	if !analytics.ValidID(s.AnalyticsID) {
		s.AnalyticsID = ""
	}
}

// analyticsHooks: app_started once the window is ready; film_imported, transcription_completed and translation_completed as the shelf's jobs change (analytics.JobEvents); plus_checkout_started and review_completed as the app's state changes.
func (a *app) analyticsHooks() areaHooks {
	return areaHooks{
		save:         func(saved *savedSettings) { saved.savedAnalytics = savedAnalytics{AnalyticsID: a.analytics.id} },
		restore:      func(saved savedSettings) { a.analytics.id = saved.AnalyticsID },
		ready:        func() { a.analyticsCapture("app_started", nil) },
		shelfChanged: a.analyticsFollowShelf,
		afterChange:  a.analyticsFollow,
	}
}

// analyticsCapture sends the event name with props and the properties every event has, unless offline mode is on or analytics is off. The first event makes the id and saves it with the settings.
func (a *app) analyticsCapture(name string, props map[string]any) {
	if a.privacy.offline || !analytics.Allowed() {
		return
	}
	s := &a.analytics
	if s.id == "" {
		s.id = analytics.NewID()
		_ = a.saveSettingsChanged()
	}
	if s.client == nil {
		// The client asks offline mode's switch from its own goroutine; privacyApply keeps the one switch for the app's life.
		now := a.privacy.now
		s.client = analytics.New(analytics.Endpoint, analytics.Key, func() bool { return now != nil && now.Load() })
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
