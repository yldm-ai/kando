package main

import (
	"testing"
)

// The usage statistics are on by default; 使用情况统计 turned off is saved, restored, and stops the client's goroutine too.
func TestUsageStatisticsSwitchIsSavedAndRestored(t *testing.T) {
	a, _, _ := newTestApp(t, cloudTools())
	if !a.Analytics() || a.settingsFile().AnalyticsOff {
		t.Fatal("the usage statistics are not on by default")
	}
	a.SetAnalytics(false)
	if a.Analytics() || !a.analytics.stop.Load() || a.analyticsSending() {
		t.Fatalf("off: on %v, stop %v, sending %v", a.Analytics(), a.analytics.stop.Load(), a.analyticsSending())
	}
	saved := a.settingsFile()
	if !saved.AnalyticsOff {
		t.Fatal("the switch is not saved")
	}
	b := newApp(cloudTools(), func(fn func()) { fn() })
	b.restoreSettings(saved)
	if b.Analytics() || !b.analytics.stop.Load() {
		t.Fatal("the switch is not restored")
	}
	b.SetAnalytics(true)
	if !b.Analytics() || b.analytics.stop.Load() || b.settingsFile().AnalyticsOff {
		t.Fatal("the switch does not turn back on")
	}
}
