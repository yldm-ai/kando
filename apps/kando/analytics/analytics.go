// Package analytics is Kando's product analytics: a few events that say what kind of thing was done, sent to PostHog (project 825101, US). An event carries only its name and coarse properties, such as the app's version, the system, the kind of source a film came from (youtube, local) and language codes; never a title, link, file name, subtitle, word, note or email. The id an event is sent under is a random one Kando keeps in settings.json, not the account's.
//
// The app decides whether an event is sent (state_analytics.go): never while offline mode is on, nor when KANDO_ANALYTICS is off, nor from a test binary (Allowed). A Client sends in the background, drops what it cannot send, and never makes the caller wait.
package analytics

import (
	"crypto/rand"
	"fmt"
	"os"
	"strings"
	"testing"
)

const (
	// Host is PostHog's US ingestion host.
	Host = "https://us.i.posthog.com"
	// Endpoint is where an event is posted.
	Endpoint = Host + "/i/v0/e/"
	// Key is the project's API key, which PostHog makes public to be embedded in clients: it can only send events.
	Key = "phc_vWXJtDbPynT23xoh2jLiAPbUcjjzW3yEuzw2QoxHfboK"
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

// ValidID reports whether id looks like one NewID made, so that settings.json can hold nothing else there.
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
