package subtitle

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
)

// TestInk checks that a face is drawn in its own color, and in white when settings.json holds none it can be drawn in, currentColor included.
func TestInk(t *testing.T) {
	white := core.RGB(0xFFFFFF)
	for text, want := range map[string]core.Color{"#FFD60A": core.RGB(0xFFD60A), "": white, "nonsense": white, "currentColor": white, "color-mix(in srgb, currentColor 50%, red)": white} {
		if got := (Face{Color: text}).Ink(); got != want {
			t.Errorf("%q is drawn in %v, want %v", text, got, want)
		}
	}
}
