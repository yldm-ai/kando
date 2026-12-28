package look

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

// Switch is an on and off switch as the platform draws one: the system's own (ui.SystemOn), NSSwitch on macOS, UISwitch on iOS and Material 3's on Android. Label is what assistive technology reads, read in a binding so it follows the interface language.
type Switch struct {
	Checked  func() bool
	OnChange func(bool)
	Disabled func() bool
	Label    func() string
	TestID   string
}

// Render implements core.Node.
func (s Switch) Render(cx *core.Scope) core.Node {
	adapt := ui.AdaptOf(cx)
	adapt.System = ui.SystemOn
	ui.SetAdapt(cx, adapt)
	return ui.Switch{Checked: s.Checked, OnChange: s.OnChange, Disabled: s.Disabled, LabelFunc: s.Label, TestID: s.TestID}
}
