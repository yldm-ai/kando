package media

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"kando/packages/core"
)

// What Download asks yt-dlp to print on stdout, each line under a prefix of its own: the codec of the picture and the extension of each format the site offers, which tell a link to sound alone, as a podcast's episode (kando-pictures, printed first so the info line knows it), the video's title, thumbnail, length and chapters as soon as it has been looked up, before the formats are chosen, so a download that fails at choosing them still names the video (kando-info), the formats it will download, two for a video and its sound to be merged (kando-formats), a line for each step of each format's download (kando-progress), and, last, the path of the merged file, unprefixed (--print after_move:filepath).
const (
	ytdlpPicturesPrefix = "kando-pictures "
	ytdlpInfoPrefix     = "kando-info "
	ytdlpFormatsPrefix  = "kando-formats "
	ytdlpProgressPrefix = "kando-progress "

	ytdlpPicturesTemplate = "pre_process:" + ytdlpPicturesPrefix + "%(formats.:.{vcodec,ext})j"
	ytdlpInfoTemplate     = "pre_process:" + ytdlpInfoPrefix + "%(.{id,title,thumbnail,duration,chapters})j"
	ytdlpFormatsTemplate  = "before_dl:" + ytdlpFormatsPrefix + "%(requested_formats.:.format_id)j"
	ytdlpProgressTemplate = "download:" + ytdlpProgressPrefix + "%(progress.status)s %(progress.downloaded_bytes)s %(progress.total_bytes)s %(progress.total_bytes_estimate)s %(progress.speed)s %(progress.eta)s %(progress.fragment_index)s %(progress.fragment_count)s %(info.format_id)s"
)

// ytdlpReader follows yt-dlp's stdout as Download asks it to print, line by line, and reports what it reads. The fraction is the whole download's: with two formats, the video's counts for the first half and its sound's for the second. It never goes back, as yt-dlp's estimate of a fragmented download's size can.
type ytdlpReader struct {
	progress func(core.Progress)
	info     func(Info)
	// chapters hears the chapters the site marks in the video, when it marks any.
	chapters func([]core.Chapter)
	// sound is set once yt-dlp has said that every format the site offers is sound alone (soundFormats).
	sound bool
	// formats are the format IDs yt-dlp said it will download, in order; path is the last line that had no prefix.
	formats []string
	path    string
	best    float64
}

func (r *ytdlpReader) line(line string) {
	switch {
	case strings.HasPrefix(line, ytdlpPicturesPrefix):
		var formats []ytdlpFormat
		if json.Unmarshal([]byte(strings.TrimPrefix(line, ytdlpPicturesPrefix)), &formats) == nil {
			r.sound = soundFormats(formats)
		}
	case strings.HasPrefix(line, ytdlpInfoPrefix):
		var raw struct {
			Title     string         `json:"title"`
			Thumbnail string         `json:"thumbnail"`
			Duration  *float64       `json:"duration"`
			Chapters  []ytdlpChapter `json:"chapters"`
		}
		if json.Unmarshal([]byte(strings.TrimPrefix(line, ytdlpInfoPrefix)), &raw) != nil {
			return
		}
		info := Info{Title: strings.TrimSpace(raw.Title), Thumbnail: raw.Thumbnail, Sound: r.sound}
		if raw.Duration != nil && *raw.Duration > 0 {
			info.Duration = time.Duration(*raw.Duration * float64(time.Second))
		}
		if r.info != nil {
			r.info(info)
		}
		if list := chaptersOf(raw.Chapters); len(list) > 0 && r.chapters != nil {
			r.chapters(list)
		}
	case strings.HasPrefix(line, ytdlpFormatsPrefix):
		var ids []string
		if json.Unmarshal([]byte(strings.TrimPrefix(line, ytdlpFormatsPrefix)), &ids) == nil {
			r.formats = ids
		}
	case strings.HasPrefix(line, ytdlpProgressPrefix):
		if p, ok := r.step(strings.Fields(strings.TrimPrefix(line, ytdlpProgressPrefix))); ok && r.progress != nil {
			r.progress(p)
		}
	case strings.TrimSpace(line) != "":
		r.path = strings.TrimSpace(line)
	}
}

// ytdlpFormat is what kando-pictures says of one format: the codec of its picture, "none" for sound alone, and its extension.
type ytdlpFormat struct {
	VCodec *string `json:"vcodec"`
	Ext    string  `json:"ext"`
}

// soundFormats reports whether formats, those a site offers, are all of sound alone: a picture codec of "none", or none named in a sound's file, as a podcast's mp3 is, which yt-dlp's generic extractor does not look into. A site that names no codec for a video's file, or offers no format, is not taken for sound.
func soundFormats(formats []ytdlpFormat) bool {
	for _, f := range formats {
		switch {
		case f.VCodec != nil && *f.VCodec == "none":
		case f.VCodec == nil && IsSoundFile("x."+f.Ext):
		default:
			return false
		}
	}
	return len(formats) > 0
}

// step reads one kando-progress line: status, bytes downloaded, total bytes, estimated total bytes, speed, ETA in seconds, fragment index, fragment count and format ID, NA where yt-dlp does not know.
func (r *ytdlpReader) step(fields []string) (core.Progress, bool) {
	if len(fields) != 9 {
		return core.Progress{}, false
	}
	num := func(i int) float64 {
		v, err := strconv.ParseFloat(fields[i], 64)
		if err != nil || v < 0 {
			return 0
		}
		return v
	}
	status, done, total, estimate, fragment, fragments := fields[0], num(1), num(2), num(3), num(6), num(7)
	p := core.Progress{Speed: num(4), ETA: time.Duration(num(5) * float64(time.Second))}
	part, known := 0.0, true
	switch {
	case status == "finished":
		part = 1
	case total > 0:
		part = done / total
	case estimate > 0:
		part = done / estimate
	case fragments > 0:
		part = fragment / fragments
	default:
		known = false
	}
	if !known {
		return p, true
	}
	count, index := max(len(r.formats), 1), 0
	if i := slices.Index(r.formats, fields[8]); i >= 0 {
		index = i
	}
	whole := (float64(index) + min(part, 1)) / float64(count)
	r.best = max(r.best, whole)
	p.Fraction, p.Known = min(r.best, 1), true
	return p, true
}

// whisperProgress matches the line whisper-cli prints on stderr with -pp, such as "whisper_print_progress_callback: progress =  23%".
var whisperProgress = regexp.MustCompile(`progress =\s*(\d+)%`)

// whisperFraction reads a whisper-cli progress line as a fraction of the transcription.
func whisperFraction(line string) (float64, bool) {
	m := whisperProgress.FindStringSubmatch(line)
	if m == nil {
		return 0, false
	}
	percent, err := strconv.Atoi(m[1])
	if err != nil {
		return 0, false
	}
	return float64(percent) / 100, true
}

// runFollowing runs a tool and hands each line it prints on one stream, stdout or stderr as fromStderr says, to onLine on the calling goroutine as it comes, a carriage return ending a line as a newline does. It returns what the tool printed on each stream, the followed one's last 64 KiB, and, on failure, an error with what stderr says went wrong (toolError).
func runFollowing(ctx context.Context, fromStderr bool, onLine func(string), name string, args ...string) (stdout, stderr string, err error) {
	return runFollowingExits(ctx, fromStderr, onLine, nil, name, args...)
}

// runFollowingExits is runFollowing for a tool that may exit with a status other than 0 when it did what it was asked, as yt-dlp does once --max-downloads is reached: such an exit, one that succeeded says is a success, once the tool's lines are all handed to onLine, is not logged and returns no error. A nil succeeded takes only 0 as success.
func runFollowingExits(ctx context.Context, fromStderr bool, onLine func(string), succeeded func(*exec.ExitError) bool, name string, args ...string) (stdout, stderr string, err error) {
	var cmd *exec.Cmd
	var otherBuf, followed bytes.Buffer
	var pipe io.ReadCloser
	var piped error
	err = retryBusy(ctx, func() error {
		otherBuf.Reset()
		cmd = Command(ctx, name, args...)
		if fromStderr {
			cmd.Stdout = &otherBuf
			pipe, piped = cmd.StderrPipe()
		} else {
			cmd.Stderr = &otherBuf
			pipe, piped = cmd.StdoutPipe()
		}
		if piped != nil {
			return piped
		}
		return cmd.Start()
	})
	if piped != nil {
		return "", "", piped
	}
	if err != nil {
		return "", "", fmt.Errorf("%s: %w", filepath.Base(name), err)
	}
	scanner := bufio.NewScanner(io.TeeReader(pipe, &limitedBuffer{buf: &followed, max: 64 << 10}))
	scanner.Buffer(make([]byte, 0, 64<<10), 1<<20)
	scanner.Split(scanLinesOrReturns)
	for scanner.Scan() {
		onLine(scanner.Text())
	}
	// Whatever the tool still prints after a line too long to scan is read and dropped, so it does not block writing it.
	_, _ = io.Copy(io.Discard, pipe)
	waitErr := cmd.Wait()
	stdout, stderr = followed.String(), otherBuf.String()
	if fromStderr {
		stdout, stderr = otherBuf.String(), followed.String()
	}
	if waitErr != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return stdout, stderr, ctxErr
		}
		var exit *exec.ExitError
		if succeeded != nil && errors.As(waitErr, &exit) && succeeded(exit) {
			return stdout, stderr, nil
		}
		logToolFailure(name, waitErr, stderr)
		return stdout, stderr, fmt.Errorf("%s: %w: %s", filepath.Base(name), waitErr, toolError(stderr))
	}
	return stdout, stderr, nil
}

// limitedBuffer keeps the last max bytes written to it at most, dropping the oldest, so a tool's long output does not grow without end while its last lines, where the error is, are kept.
type limitedBuffer struct {
	buf *bytes.Buffer
	max int
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	b.buf.Write(p)
	if over := b.buf.Len() - b.max; over > 0 {
		b.buf.Next(over)
	}
	return len(p), nil
}

// scanLinesOrReturns is bufio.ScanLines that also ends a line at a carriage return.
func scanLinesOrReturns(data []byte, atEOF bool) (advance int, token []byte, err error) {
	if i := bytes.IndexAny(data, "\r\n"); i >= 0 {
		return i + 1, data[:i], nil
	}
	if atEOF && len(data) > 0 {
		return len(data), data, nil
	}
	return 0, nil, nil
}

// toolError is what a failed tool's stderr says: the lines yt-dlp starts with "ERROR:", whole, when there are any, since the reason is in them and a long one would lose its start to a plain tail; otherwise the end of stderr. Together they are at most maxToolError bytes: the oldest lines are left out, and the middle of a line longer than that, as one that repeats a long link, so that what is kept still starts with "ERROR:" (ClassifyDownload).
func toolError(stderr string) string {
	var errs []string
	for _, line := range strings.Split(stderr, "\n") {
		if line = strings.TrimSpace(line); strings.HasPrefix(line, "ERROR:") {
			errs = append(errs, line)
		}
	}
	if len(errs) > 0 {
		kept := ""
		for _, line := range slices.Backward(errs) {
			line = cutMiddle(line, maxToolError)
			if kept != "" {
				line += "\n" + kept
			}
			if len(line) > maxToolError {
				break
			}
			kept = line
		}
		return kept
	}
	return tail(stderr, 400)
}

// maxToolError caps how much of yt-dlp's ERROR lines a job's error keeps.
const maxToolError = 1200

// cutMiddle is s cut to at most n bytes by leaving out its middle, where "..." stands.
func cutMiddle(s string, n int) string {
	if len(s) <= n {
		return s
	}
	half := (n - len("...")) / 2
	return strings.ToValidUTF8(s[:half], "") + "..." + strings.ToValidUTF8(s[len(s)-half:], "")
}
