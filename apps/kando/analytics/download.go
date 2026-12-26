package analytics

import (
	"regexp"
	"strings"

	"kando/packages/core"
	"kando/packages/core/usage"
)

// downloadCauses are the phrases that tell why a download failed where media.ClassifyDownload, which knows only the failures a card has a remedy for, says nothing: what yt-dlp prints and what the system says to Kando, in lower case, in the order they are tried. report is set for one that may be Kando's or yt-dlp's to mend, which Sentry is told of (reported).
var downloadCauses = []struct {
	name    string
	report  bool
	phrases []string
}{
	{"tool_not_started", true, []string{"fork/exec"}},
	{"tool_killed", true, []string{": signal: "}},
	{"tool_missing", false, []string{"ffmpeg not found. please install"}},
	{"disk_full", false, []string{"no space left on device", "disk quota exceeded", "not enough space on the disk"}},
	{"no_permission", true, []string{"permission denied", "access is denied", "read-only file system", "operation not permitted"}},
	{"no_format", true, []string{"requested format is not available"}},
	{"empty_file", true, []string{"downloaded file is empty", "did not get any data blocks"}},
	{"postprocessing", true, []string{"error: postprocessing:"}},
	{"no_file_reported", true, []string{"did not report the downloaded file"}},
}

// Words for the failures no phrase alone tells.
const (
	// causeNetwork is the word of core.FailNetwork, for a media source that could not be reached.
	causeNetwork = string(core.FailNetwork)
	// causeFileMissing is a local video, or one on a media source, that is no longer there.
	causeFileMissing = "file_missing"
	// causeMediaSource is any other failure of copying a video from a media source.
	causeMediaSource = "media_source"
	// causeToolCrashed is a tool that ended with an error it did not say in yt-dlp's way, as one that could not load a library.
	causeToolCrashed = "tool_crashed"
	// causeHTTP is followed by the status a site refused the download with, as http_403.
	causeHTTP = "http_"
)

var (
	// httpStatus is how yt-dlp says the status a site answered with.
	httpStatus = regexp.MustCompile(`http error ([45]\d\d)\b`)
	// exitStatus is how Go says the code a tool ended with, in hexadecimal for Windows' large ones.
	exitStatus = regexp.MustCompile(`: exit status (\d{1,10}|0x[0-9a-f]{1,8})\b`)
	// unreachable are Go's words for a server that could not be reached.
	unreachable = []string{"connection refused", "connection reset", "no such host", "no route to host", "network is unreachable", "host is down", "i/o timeout"}
	// notThere are the system's words for a file that is not there.
	notThere = []string{"no such file or directory", "file does not exist", "cannot find the file", "cannot find the path"}
)

// downloadCause names why the download of source failed with detail, an error media.ClassifyDownload does not recognize, in one of a fixed set of words that say nothing of the video; "" when nothing in detail tells.
func downloadCause(source, detail string) string {
	text := strings.ToLower(detail)
	if m := httpStatus.FindStringSubmatch(text); m != nil {
		return causeHTTP + m[1]
	}
	for _, c := range downloadCauses {
		if containsAny(text, c.phrases) {
			return c.name
		}
	}
	switch kind := usage.SourceKind(source); kind {
	case string(core.PlatformLocal), string(core.PlatformSource):
		if containsAny(text, notThere) {
			return causeFileMissing
		}
		if kind == string(core.PlatformSource) {
			if containsAny(text, unreachable) {
				return causeNetwork
			}
			return causeMediaSource
		}
	}
	if exitStatus.MatchString(text) && !strings.Contains(detail, "ERROR:") {
		return causeToolCrashed
	}
	return ""
}

// exitCode is the code the tool that failed a job with detail ended with, "" when detail names none.
func exitCode(detail string) string {
	if m := exitStatus.FindStringSubmatch(detail); m != nil {
		return m[1]
	}
	return ""
}

// reported reports whether a job that failed for reason is one Sentry is told of: no reason is known, or it may be Kando's or yt-dlp's to mend. A site that is down (an HTTP 5xx) mends itself, and the other known reasons are the user's to settle.
func reported(reason string) bool {
	switch reason {
	case "", unknown, causeMediaSource, causeToolCrashed:
		return true
	}
	if status, ok := strings.CutPrefix(reason, causeHTTP); ok {
		return !strings.HasPrefix(status, "5")
	}
	for _, c := range downloadCauses {
		if c.name == reason {
			return c.report
		}
	}
	return false
}

func containsAny(text string, phrases []string) bool {
	for _, phrase := range phrases {
		if strings.Contains(text, phrase) {
			return true
		}
	}
	return false
}
