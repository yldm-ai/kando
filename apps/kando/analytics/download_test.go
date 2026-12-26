package analytics

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"kando/packages/core"
	"kando/packages/media"
)

// The texts of yt-dlp are what yt-dlp 2026.11.23 printed on 2026-12-27 for a server on this computer that failed so, with the paths and names replaced.
func TestJobFailureNamesWhyADownloadFailed(t *testing.T) {
	const (
		link  = "https://example.com/secret-title"
		local = "file:///Users/me/secret-title.mp4"
		nas   = "kando-source://nas/secret-title.mp4"
	)
	for _, c := range []struct {
		source, detail, reason, code string
		reported                     bool
	}{
		{link, "yt-dlp: exit status 1: ERROR: unable to download video data: HTTP Error 403: Forbidden", "http_403", "1", true},
		{link, "yt-dlp: exit status 1: ERROR: [generic] secret-title: Unable to download webpage: HTTP Error 503: Service Unavailable (caused by <HTTPError 503: Service Unavailable>)", "http_503", "1", false},
		{link, "yt-dlp: exit status 101: ERROR: \r[download] Got error: 2000 bytes read, 771476 more expected. Giving up after 10 retries", "network", "101", false},
		{link, "yt-dlp: exit status 101: ERROR: unable to write data: [Errno 28] No space left on device", "disk_full", "101", false},
		{link, "yt-dlp: exit status 1: ERROR: Unable to create directory: [Errno 13] Permission denied: '/Users/me/secret-title'", "no_permission", "1", true},
		{link, "yt-dlp: exit status 1: ERROR: [generic] secret-title: Requested format is not available. Use --list-formats for a list of available formats", "no_format", "1", true},
		{link, "yt-dlp: exit status 101: ERROR: The downloaded file is empty", "empty_file", "101", true},
		{link, "yt-dlp: exit status 1: ERROR: Postprocessing: Error muxing: Invalid data found", "postprocessing", "1", true},
		{link, "yt-dlp: exit status 1: ERROR: something nobody has seen: secret-title", "unknown", "1", true},
		{link, "yt-dlp: exit status 2: Usage: yt-dlp [OPTIONS] URL [URL...]\n\nyt-dlp: error: no such option: --js-runtimes", "ytdlp", "2", false},
		{link, "yt-dlp: exit status 127: yt-dlp: error while loading shared libraries: secret.so", "tool_crashed", "127", true},
		{link, "yt-dlp: exit status 0xc0000135: ", "tool_crashed", "0xc0000135", true},
		{link, "yt-dlp: signal: killed: ", "tool_killed", "", true},
		{link, "yt-dlp: fork/exec /Users/me/secret/yt-dlp: no such file or directory", "tool_not_started", "", true},
		{link, "yt-dlp did not report the downloaded file", "no_file_reported", "", true},
		{link, "rename /Users/me/secret-title: no such file or directory", "unknown", "", true},
		{local, "stat /Users/me/secret-title.mp4: no such file or directory", "file_missing", "", false},
		{nas, "secret-title.mp4: storage: file does not exist", "file_missing", "", false},
		{nas, "dial tcp 192.168.1.9:445: connect: connection refused", "network", "", false},
		{nas, "secret-title.mp4: the share answered with something else", "media_source", "", true},
	} {
		job := core.Job{ID: "1", Source: c.source, Stage: core.StageFailed, Err: &media.StageError{Stage: media.StageDownload, Err: errors.New(c.detail)}}
		e, ok := JobFailure(Job{Stage: core.StageDownloading}, true, job)
		code, _ := e.Props["exit_code"].(string)
		if !ok || e.Props["reason"] != c.reason || code != c.code {
			t.Errorf("%q: %v, reason %v, exit code %q, want %s, %q", c.detail, ok, e.Props["reason"], code, c.reason, c.code)
		}
		if got := reported(c.reason); got != c.reported {
			t.Errorf("%s: reported %v, want %v", c.reason, got, c.reported)
		}
		if sent, _ := json.Marshal(e.Props); strings.Contains(string(sent), "secret") || strings.Contains(string(sent), "/Users") || strings.Contains(string(sent), "192.168") {
			t.Errorf("%q: sent %s", c.detail, sent)
		}
	}
}
