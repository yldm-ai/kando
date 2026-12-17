// Package usage is Kando's anonymous usage statistics, which the desktop app (apps/kando/analytics) and the phone's (apps/mobile/session) both send to PostHog (project 825101, US): a few events that say what kind of thing was done. An event carries only its name and coarse properties, such as the app's version, the system, the kind of source a film came from (youtube, local) and language codes; never a title, link, file name, subtitle, word, note or email. The id an event is sent under is a random one the app keeps with its settings, not the account's. No session is recorded and no person profile is made.
//
// The app decides whether an event is sent: never while the user turned 使用情况统计 off in Settings › 隐私, nor while the desktop's offline mode is on, nor when KANDO_ANALYTICS is off, nor from a test binary (Allowed). A Client sends in the background, drops what it cannot send, and never makes the caller wait.
package usage

import (
	"crypto/rand"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"kando/packages/core"
)

const (
	// Host is PostHog's US ingestion host.
	Host = "https://us.i.posthog.com"
	// Endpoint is where an event is posted.
	Endpoint = Host + "/i/v0/e/"
	// Key is the project's API key, which PostHog makes public to be embedded in clients: it can only send events.
	Key = "phc_vWXJtDbPynT23xoh2jLiAPbUcjjzW3yEuzw2QoxHfboK"
)

// The libraries an app's events say they came from ($lib).
const (
	LibDesktop = "kando-desktop"
	LibMobile  = "kando-mobile"
)

// Allowed reports whether this process may send events at all: not when KANDO_ANALYTICS is off (off, 0, false, no), and not in a test binary, whose apps would otherwise report to the real project.
func Allowed() bool {
	if testing.Testing() {
		return false
	}
	return !Off(os.Getenv("KANDO_ANALYTICS"))
}

// Off reports whether v, KANDO_ANALYTICS's value, turns analytics off.
func Off(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "off", "0", "false", "no":
		return true
	}
	return false
}

// NewID is a random id to send events under: a version 4 UUID.
func NewID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// ValidID reports whether id looks like one NewID made, so that the settings can hold nothing else there.
func ValidID(id string) bool {
	if len(id) != 36 {
		return false
	}
	for i, c := range id {
		switch i {
		case 8, 13, 18, 23:
			if c != '-' {
				return false
			}
		default:
			if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
				return false
			}
		}
	}
	return true
}

// SourceKind is the kind of place source, a film's link or path, is: youtube, bilibili, web, local or source (a media source), or other for one Kando cannot read. The link itself is never sent.
func SourceKind(source string) string {
	link, ok := core.ParseLink(source)
	if !ok && filepath.IsAbs(source) {
		return string(core.PlatformLocal)
	}
	if !ok || link.Platform == "" {
		return "other"
	}
	return string(link.Platform)
}
