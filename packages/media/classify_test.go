package media

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"kando/packages/core"
)

// The stderr files in testdata/ytdlp/errors were captured from the real yt-dlp (2026.08.19, and 2024.03.10 for outdated-youtube) run against real failing links on 2026-11-07, with the home folder in paths replaced. badlink-youtube-id and badlink-youtube-url were captured the same way with yt-dlp 2026.08.19 on 2026-11-07, from a watch link whose id lost its last two characters and one that lost its v= part. login-vimeo is what an extractor that also takes a password says when it wants a login (yt-dlp's _login_hint "any"). hidden-x was captured with yt-dlp 2026.08.19 on 2026-11-16 with --simulate, signed out, from an X post whose video X marks as sensitive. reload-youtube was captured with Homebrew's yt-dlp 2026.08.19 (yt-dlp-ejs 0.8.0) and Deno 2.9.7 on 2026-11-28, signed in, from https://youtu.be/jNQXAC9IVRw: its solver scripts no longer solved the challenge of YouTube's player, which 2026.11.23's did. network-dropped, network-cut, http-403 and http-503 were captured with yt-dlp 2026.11.23 on 2026-12-27 from a server on this computer that closed the connection before it answered, closed it partway through the file, or answered with that status; outdated-option with yt-dlp 2025.06.30, which has no --js-runtimes.
func TestClassifyRealYTDLPErrors(t *testing.T) {
	for file, want := range map[string]core.FailKind{
		"outdated-youtube.stderr":        core.FailOutdated,
		"private-youtube.stderr":         core.FailPrivate,
		"removed-youtube.stderr":         core.FailPrivate,
		"notfound-vimeo.stderr":          core.FailPrivate,
		"age-youtube.stderr":             core.FailAge,
		"region-bilibili.stderr":         core.FailRegion,
		"drm.stderr":                     core.FailDRM,
		"unsupported.stderr":             core.FailUnsupported,
		"login-instagram.stderr":         core.FailLogin,
		"login-vimeo.stderr":             core.FailLogin,
		"network-dns.stderr":             core.FailHost,
		"network-refused.stderr":         core.FailNetwork,
		"cookies-safari-denied.stderr":   core.FailCookies,
		"cookies-firefox-missing.stderr": core.FailCookies,
		"badlink-youtube-id.stderr":      core.FailBadLink,
		"badlink-youtube-url.stderr":     core.FailBadLink,
		"hidden-x.stderr":                core.FailHiddenVideo,
		"reload-youtube.stderr":          core.FailOutdated,
		"network-dropped.stderr":         core.FailNetwork,
		"network-cut.stderr":             core.FailNetwork,
		"outdated-option.stderr":         core.FailOutdated,
		// No card has a remedy for these.
		"http-403.stderr": "",
		"http-503.stderr": "",
	} {
		data, err := os.ReadFile(filepath.Join("testdata", "ytdlp", "errors", file))
		if err != nil {
			t.Fatal(err)
		}
		if got := ClassifyDownload(string(data)); got != want {
			t.Errorf("%s: %q, want %q", file, got, want)
		}
	}
}

// These messages could not be made to happen from this machine (no members-only video, no rate limit, no bot check), so they are the texts yt-dlp's own extractors raise, from extractor/bilibili.py and extractor/youtube/_video.py of 2026.08.19, and the reason YouTube gives in its player response.
func TestClassifyMessagesFromTheYTDLPSource(t *testing.T) {
	for msg, want := range map[string]core.FailKind{
		"ERROR: [BiliBili] BV1xx411c7mD: This video is for premium members only. Use --cookies-from-browser or --cookies for the authentication.": core.FailMembers,
		"ERROR: [youtube] abc: Join this channel to get access to members-only content like this video, and other exclusive perks.":               core.FailMembers,
		"ERROR: [youtube] abc: Video unavailable. The uploader has not made this video available in your country":                                 core.FailRegion,
		"ERROR: [youtube] abc: Sign in to confirm you’re not a bot. Use --cookies-from-browser or --cookies for the authentication.":              core.FailRateLimit,
		"ERROR: [youtube] abc: This content isn't available, try again later. The current session has been rate-limited by YouTube":               core.FailRateLimit,
		"ERROR: unable to download video data: HTTP Error 429: Too Many Requests":                                                                 core.FailRateLimit,
		// What Kando logged on 2026-11-24 from yt-dlp 2026.08.19 for a part of a Bilibili list: the CDN's own rate-limit status; the same part downloaded the next day.
		"ERROR: \r[download] Got error: HTTP Error 567: Unknown Status. Giving up after 10 retries":                                            core.FailRateLimit,
		"ERROR: [vimeo] 1: This video is only available for registered users. Use --cookies-from-browser or --cookies for the authentication.": core.FailLogin,
		// _login_hint's other wordings: "password" and "session_cookies", and a message of its own before the "cookies" one.
		"ERROR: [niconico] sm9: This video is only available for registered users. Use --username and --password, --netrc-cmd, or --netrc (niconico) to provide account credentials": core.FailLogin,
		"ERROR: [patreon] 1: You need to log in to access this content. Use --cookies for the authentication (--cookies-from-browser might not work).":                               core.FailLogin,
		"ERROR: [twitter] 1: Requested tweet may only be available when logged in. Use --cookies-from-browser or --cookies for the authentication.":                                  core.FailLogin,
		// On Linux a name that does not resolve for now is the network, not the site.
		"ERROR: [generic] 1: Unable to download webpage: <urlopen error [Errno -3] Temporary failure in name resolution>":            core.FailNetwork,
		"ERROR: [generic] 1: Unable to download webpage: Failed to resolve 'example.invalid' ([Errno -2] Name or service not known)": core.FailHost,
		// Only the twitter extractor's words are X's hidden video: Tumblr's and Bluesky's say "post", and nothing tells why.
		"ERROR: [tumblr] 1: No video could be found in this post":  "",
		"ERROR: [Bluesky] 1: No video could be found in this post": "",
		"ERROR: something nobody has seen":                         "",
	} {
		if got := ClassifyDownload(msg); got != want {
			t.Errorf("%q: %q, want %q", msg, got, want)
		}
	}
}

// A warning that asks to update yt-dlp does not make a failure for another reason an outdated one: only the ERROR lines count.
func TestClassifyReadsOnlyTheErrorLines(t *testing.T) {
	stderr := "WARNING: [youtube] unable to extract yt initial data; please report this issue on  https://github.com/yt-dlp/yt-dlp/issues?q= , filling out the appropriate issue template. Confirm you are on the latest version using  yt-dlp -U\nERROR: [youtube] yZIXLfi8CZQ: Private video\n"
	if got := ClassifyDownload(stderr); got != core.FailPrivate {
		t.Fatalf("got %q", got)
	}
}

// A download that wants a login while it borrows a browser's has let that login run out; one that borrows none, an empty Cookies or the Add sheet's core.CookiesNone, only wants one, and its card offers to borrow a browser's rather than naming a browser called "none".
func TestDownloadFailKindOfABorrowedLogin(t *testing.T) {
	err := errors.New("ERROR: [vimeo] 1: This video is only available for registered users. Use --cookies-from-browser or --cookies for the authentication.")
	for cookies, want := range map[string]core.FailKind{"": core.FailLogin, core.CookiesNone: core.FailLogin, "chrome": core.FailLoginExpired} {
		if got := downloadFailKind(core.Job{Cookies: cookies}, err); got != want {
			t.Errorf("Cookies %q: %q, want %q", cookies, got, want)
		}
	}
}
