package main

// The usage statistics' part of settings.App, the 隐私 page's 使用情况统计 switch (state_analytics.go).

func (a *app) Analytics() bool      { return !a.analytics.off }
func (a *app) SetAnalytics(on bool) { a.analyticsSetOn(on) }
