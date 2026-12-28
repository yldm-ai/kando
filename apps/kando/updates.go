package main

import (
	"kando/apps/kando/locales"
	"kando/apps/kando/settings/sectionid"

	"github.com/nsgo-dev/nsgo/core"
)

// Kando updates itself from the signed releases of yldm-tech/Kando (updates in nsgo.yaml), through NSGo's updater (package updater): nsgo.Run reads the latest release's signed manifest, nsgo-update.yaml, at most once a day, and asks when it lists a newer version, with its release notes (the version's section of CHANGELOG.md, which the Package workflow gives nsgo build -release-notes) as text; it installs the verified package and restarts, asking the areas first (quitRequested), and offers the version's page where it cannot. The words of NSGo's alerts follow the interface's language, as Settings › 通用 sets the app's locale.

// updatesKeys is the app menu's 检查更新… row, which checks at once and shows what it finds. It has no key, so on Linux and Windows, which have no menu bar, the command palette is the way in, besides the button in Settings › 通用.
func (a *app) updatesKeys(cx *core.Scope) []shortcut {
	return []shortcut{
		{Group: groupApp, Label: locales.UpdatesCheck(cx), Run: a.CheckForUpdates},
	}
}

// CheckForUpdates checks for a newer version at once, under the app's scope, and shows what it finds in an alert. It is settings.App's, for 通用's 检查更新….
//
// Offline mode refuses it and says so in the library's message bar; 通用's button is off meanwhile.
// TODO(nsgo#32): turn the updater's own daily check, which nsgo.Run makes, off and on with offline mode (updater.SetAutomaticChecks, which upstream has now); until then offline mode stops only the check the user starts, and Settings › 隐私 says the daily one goes on https://github.com/nsgo-dev/nsgo/issues/32
func (a *app) CheckForUpdates() {
	if a.privacy.offline {
		a.warn(a.messages().PrivacyNoUpdate(), sectionid.Privacy)
		return
	}
	a.updates.check(a.cx)
}
