package main

import (
	"os"
	"path/filepath"
	"strings"

	"kando/apps/kando/analytics"
	"kando/packages/core/usage"
	"kando/packages/media"
)

// analyticsTraceAI has the pipeline's translator tell how each of its requests went (media.ChatTranslator.Trace), from whichever goroutine sent it, which is sent as an $ai_generation (analytics.Generation) from the engine's goroutine. Every change of the tools starts from the pipeline's, so they keep it. A process that may send nothing (usage.Allowed) traces nothing.
func (a *app) analyticsTraceAI() {
	tools, ok := a.pipeline.(media.Tools)
	if !ok || !usage.Allowed() {
		return
	}
	update := a.update
	tools.Translator.Trace = func(t media.ChatTrace) {
		update(func() {
			e := analytics.Generation(t)
			a.analyticsCapture(e.Name, e.Props)
		})
	}
	a.pipeline = tools
}

// analyticsLastCrash sends the crash that ended the last run, if one did, as an $exception (analytics.LastCrash): the runtime wrote it to the log file (feedback.LogFile), which logsHooks' ready, run before this one's, has opened again for this run. The log is read off the engine's goroutine, and nothing of it is read while nothing may be sent.
func (a *app) analyticsLastCrash() {
	if a.logs.file == nil || !a.analyticsSending() {
		return
	}
	path, update := a.logs.file.Path(), a.update
	go func() {
		e, crashed := analytics.LastCrash(readLogs(path))
		if crashed {
			update(func() { a.analyticsCapture(e.Name, e.Props) })
		}
	}()
}

// readLogs is the log file at path after the one before it, which holds the last run's end when this run started a new file (feedback.LogFile's rotation); what cannot be read is left out.
func readLogs(path string) string {
	older, _ := os.ReadFile(strings.TrimSuffix(path, filepath.Ext(path)) + ".1.log")
	now, _ := os.ReadFile(path)
	return string(older) + "\n" + string(now)
}
