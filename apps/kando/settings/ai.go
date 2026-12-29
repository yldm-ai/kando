package settings

import (
	"slices"
	"strings"

	"kando/apps/kando/live"
	"kando/apps/kando/locales"
	"kando/apps/kando/settings/form"
	"kando/apps/kando/theme"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

// ai is the AI 服务 page: the service that translates and how Kando reaches it, in one card as the prototype's, with where the key comes from in the footnote under it. The prototype's page starts 6 points lower than one that opens with a section label.
type ai struct{ s screen }

// Render implements core.Node.
func (p ai) Render(cx *core.Scope) core.Node {
	a := p.s.a
	return core.Show{When: live.Func(a, func() bool { _, known := a.Tools(); return known }),
		Then: func(cx *core.Scope) core.Node { return aiService(cx, a) },
		Else: func(cx *core.Scope) core.Node {
			card := form.Card(form.Row{Title: locales.SettingsAITranslationService(cx), Trailing: []core.Node{form.Value(static(locales.SettingsAINotConfigured(cx)), 13)}})
			card.Style.Margin = core.Edges{Top: 6}
			return card
		}}
}

// aiService is the page once there are tools to translate with.
func aiService(cx *core.Scope, a App) core.Node {
	// mark is the service's logo, built again only when the service changes.
	provider := core.NewMemo(cx, live.Func(a, func() string { preset, _ := a.CurrentPreset(); return preset.ID }))
	mark := core.Dynamic(func(cx *core.Scope) core.Node {
		if logo := providerMark(provider.Get()); logo != nil {
			// A mono mark is drawn in currentColor, which is black where nothing above it sets a color, so the mark takes the text's; a color mark ignores it.
			return core.SVGView{SVG: logo, TestID: "settings-llm-logo", Style: core.Style{Width: core.Pt(16), Height: core.Pt(16), FlexShrink: core.NoShrink, Color: core.ColorText}}
		}
		return core.Group(nil)
	})
	base := ui.Input{TestID: "settings-llm-base", Label: "Base URL",
		Value: live.Func(a, func() string { return *a.LLMBase() }),
		OnChange: live.On(a, func(text string) {
			*a.LLMBase() = text
			a.SetLLMProvider(a.ProviderID(text))
			a.ApplyLLM()
		}),
		Style: core.Style{Width: core.Pt(330), FontFamily: "monospace"}}
	key := ui.Input{TestID: "settings-llm-key", Label: "API Key", Masked: true,
		Value:           live.Func(a, func() string { return *a.LLMKey() }),
		PlaceholderFunc: keyPlaceholder(cx, a),
		OnChange: live.On(a, func(text string) {
			*a.LLMKey() = text
			a.ApplyLLM()
		}),
		Style: core.Style{Width: core.Pct(100)}}
	// keyPage is whether the service has a page where its key is made, which 获取 API Key opens; the field gives the button room, so the row ends where the others do.
	keyPage := live.Func(a, func() bool { preset, _ := a.CurrentPreset(); return preset.KeyURL != "" })
	keyField := core.View{Children: []core.Node{key}, StyleFunc: func() core.Style {
		if keyPage() {
			return core.Style{Width: core.Pt(230)}
		}
		return core.Style{Width: core.Pt(330)}
	}}
	getKey := core.Show{When: keyPage, Then: func(cx *core.Scope) core.Node {
		return form.Button{Text: locales.SettingsAIGetKey(cx), TestID: "settings-llm-get-key", OnPress: live.Do(a, a.OpenKeyPage)}
	}}
	// The account row signs in and out while Kando's own sign-in pays for EveryAPI, or would; while a key or the everyapi program's sign-in pays, it shows that account's balance, with 改为在看懂内登录 while signing in in Kando instead is offered.
	account := core.Show{When: live.Func(a, func() bool { x := a.EveryAPIAccount(); return x.Shown && x.KeyMode == KeyModeLogin }), Then: func(cx *core.Scope) core.Node {
		return core.Group([]core.Node{form.Separator(true), everyAPIAccountRow(cx, a, a.EveryAPIAccount)})
	}}
	keyAccount := core.Show{When: live.Func(a, func() bool { x := a.EveryAPIAccount(); return x.Shown && x.KeyMode != KeyModeLogin }), Then: func(cx *core.Scope) core.Node {
		return core.Group([]core.Node{form.Separator(true), everyAPIKeyRow(cx, a)})
	}}
	// The everyapi program's row shows while Kando is not signed in itself and the program has something to say: once it is on this computer, or once the user chose it (EveryAPI.Wanted); until then the account row offers it as the other way to sign in.
	everyAPI := core.Show{When: live.Func(a, func() bool {
		cli := a.EveryAPI()
		return !a.EveryAPIAccount().SignedIn && (cli.Checking || cli.SignedOut || cli.Failed != "" || cli.Missing && cli.Wanted)
	}), Then: func(cx *core.Scope) core.Node {
		return core.Group([]core.Node{form.Separator(true), everyAPIRow(cx, a)})
	}}
	testing := live.Func(a, a.TestingLLM)
	test := core.View{Style: core.Style{Direction: core.Row, FlexShrink: core.NoShrink, MinHeight: core.Pt(40), Padding: core.Symmetric(6, 14), Gap: 10, AlignItems: core.AlignCenter},
		Children: []core.Node{
			core.View{Style: core.Style{Direction: core.Row, FlexGrow: 1, MinWidth: core.Pt(0)}, Children: []core.Node{testStatus(cx, a)}},
			form.Button{Text: locales.SettingsAITest(cx), TestID: "settings-llm-test", Disabled: testing, OnPress: live.Do(a, func() {
				if !a.TestingLLM() {
					a.TestLLM()
				}
			})},
		}}
	card := form.Card(
		form.Row{Title: locales.SettingsAIService(cx), NoGroup: true, Trailing: []core.Node{mark, providerSelect(cx, a)}},
		form.Separator(true),
		form.Row{Title: "Base URL", NoGroup: true, Trailing: []core.Node{base}},
		form.Separator(true),
		form.Row{Title: "API Key", NoGroup: true, Trailing: []core.Node{keyField, getKey}},
		account,
		keyAccount,
		everyAPI,
		form.Separator(true),
		form.Row{Title: locales.SettingsAIModel(cx), NoGroup: true, SubtitleFunc: modelsFailure(a), Trailing: []core.Node{modelSelect(cx, a)}},
		test,
	)
	card.Style.Margin = core.Edges{Top: 6}
	return form.Page(card, form.Note(aiNote(cx, a), 0), requests(cx, a), aiUsage(cx, a), everyAPISwitchDialog{a})
}

// aiNote is the footnote under the card: what the service is for one on this computer, where the key comes from otherwise, and for a custom endpoint which ones work.
func aiNote(cx *core.Scope, a App) func() string {
	return live.Func(a, func() string {
		preset, _ := a.CurrentPreset()
		switch {
		case preset.Group == GroupLocal:
			return locales.SettingsAINoteWithBlurb(cx, preset.Blurb)
		case preset.Group == GroupOther:
			return locales.SettingsAINote(cx, locales.SettingsAIKeyStoredLocally(cx), locales.SettingsAICompatible(cx))
		case a.LLMProvider() == "everyapi" && strings.TrimSpace(*a.LLMKey()) == "":
			return locales.SettingsAIKeyEveryAPILogin(cx)
		}
		return locales.SettingsAIKeyStoredLocally(cx)
	})
}

// keyPlaceholder is what the empty API Key field says: that it may stay empty for EveryAPI, which signs in with an account instead, and for a service on this computer.
func keyPlaceholder(cx *core.Scope, a App) func() string {
	return live.Func(a, func() string {
		if preset, _ := a.CurrentPreset(); preset.ID == "everyapi" || preset.Group == GroupLocal {
			return locales.SettingsAIKeyOptional(cx)
		}
		return ""
	})
}

// everyAPIAccountRow is Kando's own EveryAPI sign-in as get gives it, the AI page's or the 会员 page's, with extra after its buttons: signed out, 登录, with the everyapi command-line program offered as the other way when it is not on this computer; while signing in, what to do in the browser or where to enter the code, with 改用验证码 and 取消; signed in, the account's name and balance, with 充值 and 退出. The line under the title says why a sign-in failed, or that the sign-in ended.
func everyAPIAccountRow(cx *core.Scope, a App, get func() EveryAPIAccount, extra ...core.Node) core.Node {
	acc := live.Func(a, get)
	note := func() string {
		x := acc()
		switch {
		case x.Loading:
			return locales.ReadinessCheckingSignIn(cx)
		case x.SigningIn && x.Code != "":
			return locales.EveryAPIDeviceCode(cx, x.CodeURL, x.Code)
		case x.SigningIn:
			return locales.EveryAPIWaitingBrowser(cx)
		case x.SignedIn && x.NotSaved:
			return locales.EveryAPINotSaved(cx)
		case x.SignedIn && x.Balance != "" && x.Low:
			return locales.EveryAPIAccountLow(cx, x.Name, x.Balance)
		case x.SignedIn && x.Balance != "":
			return locales.EveryAPIAccountLine(cx, x.Name, x.Balance)
		case x.SignedIn && x.BalanceFailed:
			return locales.EveryAPIBalanceFailed(cx, x.Name)
		case x.SignedIn:
			return locales.EveryAPIAccountChecking(cx, x.Name)
		case x.Offline:
			return locales.EveryAPIOffline(cx)
		}
		if why := everyAPIProblem(cx, x); why != "" {
			return why
		}
		if x.UsingCLI {
			return locales.EveryAPIUsingCLI(cx)
		}
		return locales.EveryAPISignedOutNote(cx)
	}
	signedOut := func() bool { x := acc(); return !x.SignedIn && !x.SigningIn }
	useCLI := core.Show{When: live.Func(a, func() bool { return signedOut() && !acc().CLI && !a.EveryAPI().Wanted }), Then: func(cx *core.Scope) core.Node {
		return ui.Button{Text: locales.EveryAPIUseCLI(cx), Variant: ui.ButtonGhost, Size: ui.SizeSmall, TestID: "settings-everyapi-get", OnPress: live.Do(a, a.GetEveryAPI)}
	}}
	signIn := core.Show{When: signedOut, Then: func(cx *core.Scope) core.Node {
		return ui.Button{Text: locales.EveryAPISignIn(cx), Size: ui.SizeSmall, TestID: "settings-everyapi-signin",
			Disabled: func() bool { x := acc(); return x.Offline || x.Loading },
			OnPress:  live.Do(a, a.EveryAPISignIn)}
	}}
	useCode := core.Show{When: func() bool { x := acc(); return x.SigningIn && x.Code == "" }, Then: func(cx *core.Scope) core.Node {
		return form.Button{Text: locales.EveryAPIUseCode(cx), TestID: "settings-everyapi-code", OnPress: live.Do(a, a.EveryAPIUseCode)}
	}}
	cancel := core.Show{When: func() bool { return acc().SigningIn }, Then: func(cx *core.Scope) core.Node {
		return form.Button{Text: locales.EveryAPICancel(cx), TestID: "settings-everyapi-cancel", OnPress: live.Do(a, a.EveryAPICancelSignIn)}
	}}
	signedIn := func() bool { return acc().SignedIn }
	topUp := core.Show{When: signedIn, Then: func(cx *core.Scope) core.Node {
		return form.Button{Text: locales.EveryAPITopUp(cx), TestID: "settings-everyapi-topup", OnPress: live.Do(a, a.EveryAPITopUp)}
	}}
	signOut := core.Show{When: signedIn, Then: func(cx *core.Scope) core.Node {
		return form.Button{Text: locales.EveryAPISignOut(cx), TestID: "settings-everyapi-signout", OnPress: live.Do(a, a.EveryAPISignOut)}
	}}
	return form.Row{Title: locales.EveryAPIAccount(cx), SubtitleFunc: note, TestID: "settings-everyapi-account", Trailing: append([]core.Node{useCLI, signIn, useCode, cancel, topUp, signOut}, extra...)}
}

// everyAPIKeyRow is the EveryAPI account an API Key, a key from the environment or the everyapi program's sign-in pays for the AI service with: its name and balance once EveryAPI said them, with 充值, and nothing to sign in or out with.
func everyAPIKeyRow(cx *core.Scope, a App) core.Node {
	acc := live.Func(a, a.EveryAPIAccount)
	note := func() string {
		x := acc()
		switch {
		case x.Offline:
			return locales.EveryAPIOffline(cx)
		case x.Balance != "" && x.Low:
			return locales.EveryAPIAccountLow(cx, x.Name, x.Balance)
		case x.Balance != "":
			return locales.EveryAPIAccountLine(cx, x.Name, x.Balance)
		case x.BalanceFailed:
			return locales.EveryAPIBalanceFailed(cx, x.Name)
		case x.KeyMode == KeyModeCLI:
			return locales.EveryAPIUsingCLI(cx)
		}
		return locales.EveryAPIAccountChecking(cx, x.Name)
	}
	topUp := core.Show{When: func() bool { return acc().Balance != "" }, Then: func(cx *core.Scope) core.Node {
		return form.Button{Text: locales.EveryAPITopUp(cx), TestID: "settings-everyapi-topup", OnPress: live.Do(a, a.EveryAPITopUp)}
	}}
	switchIn := core.Show{When: func() bool { return acc().Switchable }, Then: func(cx *core.Scope) core.Node {
		return form.Button{Text: locales.EveryAPISwitchToSignIn(cx), TestID: "settings-everyapi-switch", OnPress: live.Do(a, a.EveryAPISwitchToSignIn)}
	}}
	return form.Row{Title: locales.EveryAPIAccount(cx), SubtitleFunc: note, TestID: "settings-everyapi-key", Trailing: []core.Node{switchIn, topUp}}
}

// everyAPISwitchDialog confirms signing in in Kando in place of the AI service's EveryAPI key or the everyapi program's sign-in, saying what that does: the API Keys saved for EveryAPI are forgotten once the sign-in is held, the key itself stays valid at EveryAPI, where it is revoked, and the sign-in takes this computer's one key. 取消 is the default, so Return changes nothing.
type everyAPISwitchDialog struct{ a App }

// Render implements core.Node.
func (d everyAPISwitchDialog) Render(cx *core.Scope) core.Node {
	a := d.a
	acc := live.Func(a, a.EveryAPIAccount)
	yes := live.Do(a, func() { a.AnswerEveryAPISwitch(true) })
	no := live.Do(a, func() { a.AnswerEveryAPISwitch(false) })
	return core.Show{When: live.Func(a, a.EveryAPISwitching), Then: func(cx *core.Scope) core.Node {
		return ui.AlertDialog{
			TestID:    "settings-everyapi-switch-confirm",
			Open:      func() bool { return true },
			TitleFunc: func() string { return locales.EveryAPISwitchTitle(cx) },
			DescriptionFunc: func() string {
				x := acc()
				switch {
				case x.KeyMode == KeyModeCLI:
					return locales.EveryAPISwitchCLIMessage(cx)
				case x.SignInHeld:
					return locales.EveryAPISwitchSignedInMessage(cx)
				}
				return locales.EveryAPISwitchKeyMessage(cx)
			},
			Actions: []ui.AlertAction{
				{TextFunc: func() string { return locales.EveryAPISwitchCancel(cx) }, Variant: ui.ButtonSecondary, Role: core.AlertCancel, Default: true, OnPress: no, TestID: "settings-everyapi-switch-cancel"},
				{TextFunc: func() string { return locales.EveryAPISwitchContinue(cx) }, OnPress: yes, TestID: "settings-everyapi-switch-ok"},
			},
		}
	}}
}

// everyAPIProblem says why the last sign-in failed or the sign-in ended, "" when nothing went wrong.
func everyAPIProblem(cx *core.Scope, x EveryAPIAccount) string {
	switch x.Problem {
	case EveryAPILoginMissing:
		return locales.PrecheckEveryAPILoginMissing(cx)
	case EveryAPINeedsTopUp:
		return locales.EveryAPIFailedPaid(cx)
	case EveryAPISlotsFull:
		return locales.EveryAPIFailedSlots(cx)
	case EveryAPIDenied:
		return locales.EveryAPIFailedDenied(cx)
	case EveryAPIExpired:
		return locales.EveryAPIFailedExpired(cx)
	case EveryAPIUnavailable:
		return locales.EveryAPIFailedUnavailable(cx)
	case EveryAPIEnded:
		return locales.EveryAPIEnded(cx)
	case EveryAPIFailed:
		return locales.EveryAPIFailedOther(cx, x.Detail)
	}
	return ""
}

// everyAPIRow says what the everyapi command-line program, whose sign-in EveryAPI uses without an API Key, still needs: to be installed, with 获取 EveryAPI to open the website it is downloaded from, or to be signed in to in Terminal, or what it said when asking it failed otherwise; 重新检测 looks for it and asks it again afterwards. While Kando asks it whether someone is signed in, the row says so and 重新检测 waits.
func everyAPIRow(cx *core.Scope, a App) core.Node {
	note := live.Func(a, func() string {
		switch cli := a.EveryAPI(); {
		case cli.Missing && cli.OpenErr != "":
			return locales.SettingsAIEveryAPIOpenFailed(cx, cli.OpenErr)
		case cli.Missing:
			return locales.SettingsAIEveryAPIMissing(cx)
		case cli.SignedOut:
			return locales.SettingsAIEveryAPISignedOut(cx)
		case cli.Failed != "":
			return locales.SettingsAIEveryAPIFailed(cx, cli.Failed)
		}
		return locales.ReadinessCheckingSignIn(cx)
	})
	get := core.Show{When: live.Func(a, func() bool { return a.EveryAPI().Missing }), Then: func(cx *core.Scope) core.Node {
		return form.Button{Text: locales.SettingsAIGetEveryAPI(cx), OnPress: live.Do(a, a.GetEveryAPI), TestID: "settings-everyapi-get"}
	}}
	checking := live.Func(a, func() bool { return a.EveryAPI().Checking })
	redetect := form.Button{Text: locales.SettingsAIRedetect(cx), TestID: "settings-everyapi-redetect", Disabled: checking, OnPress: live.Do(a, func() {
		if !a.EveryAPI().Checking {
			a.Redetect()
		}
	})}
	return form.Row{Title: locales.SettingsAIEveryAPICLI(cx), SubtitleFunc: note, Trailing: []core.Node{get, redetect}}
}

// providerSelect chooses the service among the presets. The drop-down shows their names, the ones on this Mac after their group, as 本机 · Ollama, and those plugin packs add after Kando's own, under a heading of their own (插件), each with the host it talks to, as 插件 · Company gateway · llm.example.com; the setting keeps the id. The list follows the presets as packs are turned on, off, installed or removed.
func providerSelect(cx *core.Scope, a App) core.Node {
	// labels is the options, joined, each its id, its label and its group, so the drop-down is built again only when the list changes.
	labels := core.NewMemo(cx, live.Func(a, func() string {
		var out []string
		for _, preset := range a.Presets() {
			group := ""
			if preset.Plugin != "" {
				group = locales.SettingsAIPluginServices(cx)
			}
			out = append(out, preset.ID+"\x00"+presetLabel(cx, preset)+"\x00"+group)
		}
		return strings.Join(out, "\x01")
	}))
	return core.Dynamic(func(cx *core.Scope) core.Node {
		var options []ui.Option[string]
		for _, item := range strings.Split(labels.Get(), "\x01") {
			fields := strings.SplitN(item, "\x00", 3)
			options = append(options, ui.Option[string]{Value: fields[0], Label: fields[1], Group: fields[2]})
		}
		return ui.Select[string]{Options: options, Label: locales.SettingsAIChooseService(cx), TestID: "settings-llm-provider",
			Value: live.Func(a, a.LLMProvider), OnChange: live.On(a, a.SelectLLM), Style: core.Style{Width: core.Pt(220)}}
	})
}

// presetLabel is what the drop-down calls preset in the language shown under cx.
func presetLabel(cx *core.Scope, preset Preset) string {
	switch {
	case preset.Plugin != "":
		return locales.SettingsAIPluginService(cx, preset.Name, Host(preset.BaseURL))
	case preset.Group == GroupLocal:
		return locales.SettingsAILocalService(cx, preset.Name)
	}
	return preset.Name
}

// modelSelect chooses the model among those the service lists, which the app fetches once the service, its Base URL and its key are known (the endpoint's GET /models). A model chosen before stays on top of the list when the service no longer lists it, so it is not changed behind the user's back. The drop-down is searched by typing part of a model's ID, as a gateway such as OpenRouter lists hundreds. While the list loads the row says so; when it could not be fetched or the service lists none, as a proxy without GET /models, the model's ID is typed into a field instead, with 重试 to fetch the list again.
func modelSelect(cx *core.Scope, a App) core.Node {
	// typed is whether the model's ID is typed rather than chosen. It does not follow the model itself, so the field stays while it is typed into.
	typed := live.Func(a, func() bool { return !a.LoadingLLMModels() && len(a.LLMModels()) == 0 })
	field := func(cx *core.Scope) core.Node {
		return ui.Input{TestID: "settings-llm-model-id", Label: locales.SettingsAIModel(cx),
			Value: live.Func(a, func() string { return *a.LLMModel() }),
			OnChange: live.On(a, func(text string) {
				*a.LLMModel() = text
				a.ApplyLLM()
			}),
			Style: core.Style{Width: core.Pt(330), FontFamily: "monospace"}}
	}
	// options is the list, joined, so the drop-down is built again only when the list changes.
	options := core.NewMemo(cx, live.Func(a, func() string {
		list := a.LLMModels()
		if current := strings.TrimSpace(*a.LLMModel()); current != "" && !slices.Contains(list, current) {
			list = append([]string{current}, list...)
		}
		return strings.Join(list, "\n")
	}))
	list := func(cx *core.Scope) core.Node {
		return core.Dynamic(func(cx *core.Scope) core.Node {
			joined := options.Get()
			if joined == "" {
				return form.Value(static(locales.SettingsAILoadingModels(cx)), 13)
			}
			models := strings.Split(joined, "\n")
			opts := make([]ui.Option[string], len(models))
			for i, model := range models {
				opts[i] = ui.Option[string]{Value: model, Label: model}
			}
			return ui.Select[string]{Options: opts, Label: locales.SettingsAIModel(cx), TestID: "settings-llm-model",
				Searchable: true, SearchPlaceholder: locales.SettingsAISearchModels(cx),
				Value: live.Func(a, func() string { return strings.TrimSpace(*a.LLMModel()) }),
				OnChange: live.On(a, func(model string) {
					*a.LLMModel() = model
					a.ApplyLLM()
				}),
				Style: core.Style{Width: core.Pt(330)}}
		})
	}
	choose := core.Show{When: typed, Then: field, Else: list}
	retry := core.Show{When: live.Func(a, func() bool { return !a.LoadingLLMModels() && a.LLMModelsErr() != "" }), Then: func(cx *core.Scope) core.Node {
		// 重试 says why the list could not be fetched as the pointer rests on it, as does the line under the row's title.
		return ui.Tooltip{TextFunc: live.Func(a, a.LLMModelsErr),
			Trigger: form.Button{Text: locales.SettingsAIRetry(cx), OnPress: live.Do(a, a.RetryLLMModels), TestID: "settings-llm-models-retry"}}
	}}
	return core.Group([]core.Node{choose, retry})
}

// modelsFailure is why the service's model list could not be fetched, under the Model row's title, or "" while it could be or is being fetched.
func modelsFailure(a App) func() string {
	return live.Func(a, func() string {
		if a.LoadingLLMModels() {
			return ""
		}
		return a.LLMModelsErr()
	})
}

// testStatus is the connection test's state: a dot and a word, why it failed when it did, with what the service answered as the pointer rests on it.
func testStatus(cx *core.Scope, a App) core.Node {
	colors, k := ui.ColorsOf(cx), theme.Of(cx)
	failed := func() bool { return !a.TestingLLM() && !a.LLMConnected() && a.LLMResult() != "" }
	dot := live.Func(a, func() core.Color {
		switch {
		case a.TestingLLM():
			return k.Idle()
		case a.LLMConnected():
			return form.OK
		case failed():
			return colors.Danger()
		}
		return k.Idle()
	})
	color := live.Func(a, func() core.Color {
		switch {
		case a.TestingLLM():
			return colors.Muted()
		case a.LLMConnected():
			return k.SuccessInk()
		case failed():
			return colors.Danger()
		}
		return colors.Muted()
	})
	text := live.Func(a, func() string {
		switch {
		case a.TestingLLM():
			return locales.SettingsAITesting(cx)
		case a.LLMConnected():
			return locales.SettingsAIConnected(cx)
		case failed():
			return a.LLMResult()
		}
		return locales.SettingsAIUntested(cx)
	})
	status := form.Status(dot, color, text)
	return core.Show{When: live.Func(a, func() bool { return failed() && a.LLMResultDetail() != "" }),
		Then: func(*core.Scope) core.Node {
			return ui.Tooltip{TextFunc: live.Func(a, a.LLMResultDetail), Trigger: status, TestID: "settings-llm-test-detail",
				Style: core.Style{Direction: core.Row, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)}}
		},
		Else: func(*core.Scope) core.Node { return status }}
}
