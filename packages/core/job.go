package core

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/url"
	"path/filepath"
	"strings"
	"time"
)

var ErrEmptySource = errors.New("video source is empty")

// ErrLibrarySwitched is the error of a job that was stopped because another library was opened while it ran. Kando no longer stops a job then; the error stays so library.json rows written by versions that did read back as the same error.
var ErrLibrarySwitched = errors.New("stopped because another library was opened")

// ErrLibraryGone is the error of a job, or of a write to a film, of a video kept outside its library whose files go into a folder of the library's (Job.Home) while the library's folder is not there, as on a disk taken out, or is locked: nothing of the film is written, and its library's folder is not made again.
var ErrLibraryGone = errors.New("the library's folder is not there")

type Stage string

const (
	StageQueued       Stage = "queued"
	StageDownloading  Stage = "downloading"
	StageTranscribing Stage = "transcribing"
	StageTranslating  Stage = "translating"
	StageExporting    Stage = "exporting"
	StageComplete     Stage = "complete"
	StageFailed       Stage = "failed"
)

// Done reports whether a job in this stage will not change again.
func (s Stage) Done() bool {
	return s == StageComplete || s == StageFailed
}

// Segment is one timed line of speech or its translation.
type Segment struct {
	Start time.Duration
	End   time.Duration
	Text  string
	// Language is the language a line heard is said in, as whisper's code, where that is not the film's (Job.SpokenLanguage); "" for any other line.
	Language string `json:",omitempty"`
}

// Progress is how far a job has gone in the stage it is in, as the tool doing the work reports it. The zero value is a stage that has reported nothing yet.
type Progress struct {
	// Fraction is how much of the stage is done, from 0 to 1. Known is false until the tool has said; a stage can report the other fields before it knows the fraction.
	Fraction float64
	Known    bool
	// Speed is bytes a second and ETA the time yt-dlp expects the download still needs; both are 0 when it has not said.
	Speed float64
	ETA   time.Duration
	// Batch is the translation or proofreading batch being sent, from 1, of Batches, each of up to BatchSize lines.
	Batch, Batches, BatchSize int
	// Lines is how many of the Of lines being translated, or proofread (Proofreading), are done; both are 0 outside the translation stage.
	Lines, Of int
	// Started is when the stage first said how far it had gone, at From, which media.Make keeps through the stage's later reports, so the time it has left can be told from how fast it has gone since; zero until it has said.
	Started time.Time
	From    float64
	// RetryIn is how long the translation waits before trying a rate-limited or failed request again, as the API's Retry-After asked or the backoff chose; Attempt is the retry about to be made, of Attempts. RetryIn is 0 while no retry is waiting.
	RetryIn           time.Duration
	Attempt, Attempts int
	// Proofreading is true while the translation stage proofreads the transcript before it translates it (media.Proofreader): Batch and Lines then count the lines being proofread.
	Proofreading bool
	// Reviewing is true while the translation stage proofreads the translation as a whole once it is made (media.Reviewer, the final proofread): Batch and Lines then count the translated lines being read.
	Reviewing bool
	// Unanswered is true while the translation waits to try again a request that got no usable answer, as one that timed out, lost its connection or came back cut off; false while it waits out a rate limit or a server error.
	Unanswered bool
}

// Fraction reports f as a known fraction, clamped to [0, 1].
func Fraction(f float64) Progress {
	return Progress{Fraction: min(max(f, 0), 1), Known: true}
}

type Job struct {
	ID       string
	Source   string
	Language string
	Stage    Stage
	// Progress is how far the job has gone in Stage. It is not saved: a job read back after a restart starts its stage again.
	Progress Progress
	// Title and Thumbnail are the video's title and the address of its thumbnail as the site gives them, known once the download has looked the video up; both stay empty for a local video and for a link whose site said nothing.
	Title        string
	Thumbnail    string
	VideoPath    string
	SubtitlePath string
	// LibraryDir is the library that owns this job. Empty means it was saved before libraries were separate.
	LibraryDir string
	// Home is the folder in the job's library, a .kando bundle, that Kando writes the film's own files in (its subtitles, its document's logs, the files kept beside them, its cover) for a video kept outside the library where the user picked it, which Kando never writes beside: they are named there after video.<ext> as a film the bundle holds is (FileBase). It is "" for every other film, whose files are beside its video, and for one whose files were written beside its video by a Kando before this one until they are taken into the folder (the app's libraryAdopt), which then sets it. The video's path stays the film's key whatever Home is.
	Home string
	// CompletedAt is when the job reached StageComplete; zero until then. A job processing or translating a done film again (Redo) keeps the film's until it completes again.
	CompletedAt time.Time
	Err         error
	// FailKind is why the download failed, when yt-dlp said why; empty otherwise.
	FailKind FailKind
	// Untranslated is how many lines of a completed job's subtitles the translation left untranslated after trying them again; 0 when every line was translated. A job processing or translating a done film again (Redo) keeps the film's count until it completes again.
	Untranslated int
	// TranslationErr is why a completed job translated none of its lines: its translation failed as a whole, or no AI service was set up to do it. Its subtitles are then the original lines alone, and Untranslated counts every line, so translating its missing lines (RedoMissing) translates the film once the service works. Empty for a job that translated, or has not completed; a job translating a done film again keeps the film's until it completes again.
	TranslationErr string
	// TranslationSource is the name of the translation source other than the AI service whose failure TranslationErr says (media.Tools.Engine), "" when the AI service's or none.
	TranslationSource string
	// Transcribed is true once this job's transcription has saved the speech it heard beside VideoPath, so running the job again, as a retry after a failed translation or after the app quit in the middle, reads it back instead of transcribing the video again. Processing a done film again clears it, so its speech is transcribed anew.
	Transcribed bool
	// Proofread is true once the transcript beside VideoPath has been proofread (media.Proofreader): a job making a film for the first time sets it as it saves the proofread transcript, so running it again does not proofread it again, and a done film's says whether its transcript was, so translating it again proofreads one that was not. Transcribing the video anew clears it; a job processing a done film again keeps the film's until it completes.
	Proofread bool
	// SameLanguage is true for a completed film heard in the language its subtitles are for (Language), as a Mandarin film for 简体中文 (core.SameLanguage): its lines are not translated, nor count as untranslated, but those said in another language (track.Line.Language). It is decided by the job that made the subtitles, from the language that job heard, so naming another speech language later (SpeechLanguage) does not change it until the film is processed again.
	SameLanguage bool
	// GapsHeard is true once the parts of the film no line was heard in were heard again (media.HearGaps), as the film was made or by a RedoGaps job.
	GapsHeard bool
	// Cookies is the browser whose login the download borrows (yt-dlp's --cookies-from-browser name, such as chrome); empty borrows none.
	Cookies string
	// Redo is what a job processing a done film again does: RedoAll, RedoTranslation or RedoMissing. Empty is a job that has not completed yet, which runs every stage. It stays set while the job waits, runs or has failed, so a restart does the same part again, and is cleared once the job is complete. Until then Language, Untranslated, CompletedAt and SubtitlePath still describe the film's subtitles on disk, which the job only rewrites as its last step, so a redo that fails or is stopped leaves the film done as it was.
	Redo Redo
	// RedoLanguage is the language a RedoAll or RedoTranslation job translates into; it becomes Language once the job completes. Empty for any other job.
	RedoLanguage string
	// RedoGen is the generation of the film's subtitle document a RedoAll or RedoTranslation job makes, once its run has begun one (media.Make), which the player shows where it is made while the job runs (track.Doc.Redoing), though the film's files keep the subtitles it had until the job is done. Like Progress it is not saved: a job read back after a restart shows the film as it was until it runs again. Empty for any other job, and cleared with Redo.
	RedoGen string
	// SpokenLanguage is the language the speech recognition heard in the video, as its code (ja, en, zh), once the job transcribed it; empty before then and for a job whose transcript was read back from a run that did not keep it. A job that transcribes the video again hears it anew; one processing a done film again entirely (RedoAll) keeps the film's until it completes, so one that fails or is stopped leaves the film heard as it was.
	SpokenLanguage string
	// SpeechLanguage is the language the user said is spoken in this job's video, as whisper's code (ja, en), which the speech recognition is told to hear each time the job transcribes it, in place of the one the settings name for every video; empty hears the settings' language. Unlike SpokenLanguage it is the user's choice, so it stays when a run fails or the film is processed again.
	SpeechLanguage string
	// Quality is how good a picture the download of a link asks the site for, as the user chose it; empty until the queue gives the job the one Settings › 通用 › 在线视频 names, as it first runs. Like SpeechLanguage it is the user's choice, so it stays when a run fails or the film is processed again. A video already downloaded is not downloaded again for another quality.
	Quality Quality
	// SoundPath is the sound a link's job downloaded alone, first, and makes the subtitles from while its video downloads beside (media.Make), as long as VideoPath is not set yet: the film plays it until its video comes, named as the video will be (media.SoundVideo). It is "" for a film whose video came, a local video, a link to sound alone and one that keeps no video (SubtitlesOnly).
	SoundPath string
	// SubtitlesOnly is true for a link's film that keeps no video (QualitySubtitles): its download fetched the sound alone, which was removed once the subtitles were exported. VideoPath still names where that sound was, as the subtitles and the files kept beside them are named after it, and the film is watched by streaming Source. Downloading its video (RedoVideo) clears it.
	SubtitlesOnly bool
	// Linked is true for a film of a media source that was indexed rather than copied into the library (Source is its kando-source:// address, SourceScheme): its video stays on the source and is read from there, through the loopback stream server, to play it and to hear its speech, and VideoPath is a placeholder in the library's folder that no video is at, which the subtitles and the files kept beside them are named after.
	Linked bool
	// SubtitleSource is where the job takes the original lines of a link's film from, as the user chose it: the subtitles the uploader put on the site, checked against the speech (SubtitlesPlatform), the speech recognition alone (SubtitlesLocal), or the speech recognition with the site's own captions kept as a reference layer (SubtitlesAuto). Empty until the queue gives the job the one Settings › 通用 › 在线视频 names, as it first runs; a local video is always heard.
	SubtitleSource SubtitleSource
	// PlatformSubtitles is true once the film's original lines are the subtitles its site carries, which matched the speech the job heard (media.Make); LocalLines then counts the lines of those subtitles that lines the speech recognition heard replaced, where the speech did not match them. A job transcribing the video again finds them anew; one processing a done film again entirely (RedoAll) keeps the film's until it completes.
	PlatformSubtitles bool
	LocalLines        int
	// FromFolder is true for a job made to process a video found in the library's folder that no job held. Until the job completes, that video is still the film the folder shows, with the subtitles found beside it, so a job that fails or is stopped is taken off the shelf, leaving the film as it was, rather than kept as a failed card. It is cleared once the job completes.
	FromFolder bool
	// Device is the name of the paired phone that sent the job's link (phone sync), as its card says 来自 <device>; empty for a job added on the desktop. It stays when the job is run again.
	Device string
	// PausedBy is the name of the paired phone that paused the job where it was (phone sync), as its card says 在 <device> 上暂停了 and offers 在这台电脑上继续; empty for a job that is not paused. A paused job waits, its stage StageQueued, without being started, and keeps its place until it is let go on, which clears it, as running it again or cancelling it does.
	PausedBy string
	// Series is the ID of the series the user said the film is part of, whose glossary its translation uses with its own (Term, ScopeSeries); empty for a film of no series. It stays when the job is run again.
	Series string
	// List is the playlist or channel the film was added from, as the key of its link the queue matches links by, and ListIndex its place in it from 1, in the order it is watched: a playlist's own, a channel's from its oldest video. Playing goes on from a film to the next of its list. Both are empty for a film added from no list; they stay when the job is run again.
	List      string
	ListIndex int
	// ListTitle is the name of the list, as its site or its subscription calls it, for a list that is one work, a playlist or a subscription the user said is a series, whose films the library shows as one card; "" for a channel's videos, and for a film added from no list.
	ListTitle string
	// ResumeAt is where the user was in the video in the browser the link came from (the extension's or the bookmarklet's playback time, or the link's own t=, StartAt), so the film opens there once it is done: the app keeps it as the film's resume position as the job completes, unless the film has one already, and clears it then. 0 for none.
	ResumeAt time.Duration
	// ChapterUse is whether the film is cut at its site's chapters or evenly by time, as the user chose it on the Add sheet before it was downloaded; the download keeps it beside the video with the chapters it finds (media.FilmChapters.Use), where the player reads it. Empty follows the setting 导入平台章节.
	ChapterUse ChapterUse
	// PluginSite is the id of the site pack, a plugin, whose site the built-in browser's 下载视频 added the link from; empty for any other job. Its download borrows no browser's sign-in and none of the browser pages' cookies, whatever Cookies says, as which sites a site pack names is a third party's word, not Kando's. It stays when the job is run again.
	PluginSite string
}

// FileBase is the path the files of the film whose video is at video are named after, as its subtitles <base>.bilingual.srt and its logs .<base>.track.<device>.jsonl beside it: the video itself, or video.<ext> in home, the folder Kando keeps them in for a video outside the library (Job.Home), when home is not "". No video is at that path.
func FileBase(video, home string) string {
	if home == "" {
		return video
	}
	return filepath.Join(home, "video"+filepath.Ext(video))
}

// FileBase is the path the job's film's own files are named after (FileBase): its video, or video.<ext> in its Home.
func (j Job) FileBase() string { return FileBase(j.VideoPath, j.Home) }

// CookiesNone is Job.Cookies for a download the user chose to borrow no browser's sign-in for, as the Add sheet's 未登录 does, so the queue does not give it the one Settings › 通用 › 浏览器登录 names as it first runs.
const CookiesNone = "none"

// Browser is the browser whose sign-in the job's download borrows, yt-dlp's --cookies-from-browser name, "" for none (an empty Cookies, or CookiesNone).
func (j Job) Browser() string {
	if j.Cookies == CookiesNone {
		return ""
	}
	return j.Cookies
}

// Quality is how good a picture the download of a link asks for (Job.Quality).
type Quality string

const (
	// QualityBest asks for the best picture and sound the site has.
	QualityBest Quality = "best"
	// Quality720 asks for the best picture no taller than 720 lines, or the best there is when the site has none that small.
	Quality720 Quality = "720"
	// QualitySubtitles (仅字幕) keeps no video: the download asks for the sound alone, which is removed once the film's subtitles are made, and the film is streamed from its site when it is watched (Job.SubtitlesOnly).
	QualitySubtitles Quality = "subtitles"
)

// Known reports whether q is one of the qualities Kando downloads; empty is not.
func (q Quality) Known() bool {
	return q == QualityBest || q == Quality720 || q == QualitySubtitles
}

// KeepsVideo reports whether a download at q keeps the film's video: every quality but QualitySubtitles.
func (q Quality) KeepsVideo() bool {
	return q != QualitySubtitles
}

// SubtitleSource is where a job takes the original lines of a link's film from (Job.SubtitleSource).
type SubtitleSource string

const (
	// SubtitlesPlatform takes the subtitles the uploader put on the site, in the language the speech is in, where they match the speech: the lines they do not match are the ones the speech recognition heard, and a film whose subtitles do not match it at all is heard alone. Subtitles the site made itself (YouTube's automatic captions, bilibili's AI subtitles) are never taken.
	SubtitlesPlatform SubtitleSource = "platform"
	// SubtitlesLocal hears the speech with the speech recognition alone.
	SubtitlesLocal SubtitleSource = "local"
	// SubtitlesAuto hears the speech with the speech recognition alone, as SubtitlesLocal does, and keeps the captions the site made itself in the language heard (YouTube's automatic captions, bilibili's AI subtitles) beside the video as a reference layer the player can show over the film's own lines; they never become its original lines.
	SubtitlesAuto SubtitleSource = "auto"
)

// Known reports whether s is one of the sources Kando knows; empty is not.
func (s SubtitleSource) Known() bool {
	return s == SubtitlesPlatform || s == SubtitlesLocal || s == SubtitlesAuto
}

// Redo is what a job made to process a done film again does. RedoTranslation and RedoMissing read the subtitles the film's job exported beside its video and neither download nor transcribe it again; RedoAll runs every stage.
type Redo string

const (
	// RedoAll processes the film again entirely, transcribing its speech anew, but for a download still beside the job.
	RedoAll Redo = "all"
	// RedoTranslation translates every line of the film's transcript again.
	RedoTranslation Redo = "translation"
	// RedoMissing translates only the lines the film's subtitles left untranslated and keeps the others as they are.
	RedoMissing Redo = "missing"
	// RedoGaps hears again the parts of the film its subtitles hold no line over, adds the lines heard there, and translates those and any other left untranslated, keeping every line it had as it is.
	RedoGaps Redo = "gaps"
	// RedoVideo downloads the video of a film that keeps none (Job.SubtitlesOnly), at Job.Quality, beside its subtitles, which it neither transcribes nor translates again.
	RedoVideo Redo = "video"
)

// TranslatesOnly reports whether a job redoing r only translates the film's exported transcript again, without downloading or transcribing it.
func (r Redo) TranslatesOnly() bool {
	return r == RedoTranslation || r == RedoMissing
}

// NeedsNoDownload reports whether a job redoing r works on what a done film has, its subtitles or its video, and downloads nothing.
func (r Redo) NeedsNoDownload() bool {
	return r.TranslatesOnly() || r == RedoGaps
}

// MayHoldMissedLines reports whether j is a done film whose gaps RedoGaps can hear and no job has: one heard from its video, which it keeps, in a language that is known, rather than read from the subtitles of its site or its media source.
func (j Job) MayHoldMissedLines() bool {
	return j.Stage == StageComplete && !j.GapsHeard && j.Transcribed && !j.PlatformSubtitles && !j.SubtitlesOnly && !j.Linked && j.VideoPath != "" && (j.SpokenLanguage != "" || j.SpeechLanguage != "")
}

// NewJob is a queued job for source: an http or https link, a web address typed without a scheme, which the job keeps with https:// before it (WithScheme), or a local video's file:// URL. A link is kept as ParseLink writes it (Link.URL), so a bilibili video under a reader's language downloads from its canonical link.
func NewJob(source string) (Job, error) {
	source = WithScheme(strings.TrimSpace(source))
	if source == "" {
		return Job{}, ErrEmptySource
	}

	parsed, err := url.ParseRequestURI(source)
	if err != nil || parsed.Scheme == "" {
		return Job{}, errors.New("video source must be a valid URL")
	}
	if parsed.Scheme == "file" {
		if parsed.Path == "" {
			return Job{}, errors.New("video source must be a valid URL")
		}
	} else if parsed.Host == "" {
		return Job{}, errors.New("video source must be a valid URL")
	}

	if link, ok := ParseLink(source); ok && link.Platform != PlatformLocal {
		source = link.URL
	}
	return Job{ID: newID(), Source: source, Stage: StageQueued}, nil
}

func newID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return hex.EncodeToString([]byte(time.Now().Format(time.RFC3339Nano)))
	}
	return hex.EncodeToString(b[:])
}

// FailKind is why a download failed, as yt-dlp's errors say, so the card can offer what fixes it. The empty kind is a failure no remedy is known for.
type FailKind string

const (
	// FailOutdated is an extractor that no longer understands the site: yt-dlp needs an update.
	FailOutdated FailKind = "ytdlp"
	// FailLoginExpired is a video that wants a login although the browser's login was used: it has run out.
	FailLoginExpired FailKind = "cookie"
	FailMembers      FailKind = "members"
	FailAge          FailKind = "age"
	FailRegion       FailKind = "region"
	FailPrivate      FailKind = "private"
	FailDRM          FailKind = "drm"
	FailUnsupported  FailKind = "unsupported"
	FailLogin        FailKind = "login"
	FailRateLimit    FailKind = "ratelimit"
	FailNetwork      FailKind = "network"
	// FailHost is a site whose name did not resolve: the link names a host that does not exist, or the network is down.
	FailHost FailKind = "host"
	// FailCookies is a browser whose login yt-dlp could not read: the system did not allow it, or the browser has no data here.
	FailCookies FailKind = "cookies"
	// FailBadLink is a link the site says is cut short or wrong, as a YouTube watch link whose video id lost its last characters: no retry can work, only the whole link.
	FailBadLink FailKind = "badlink"
	// FailHiddenVideo is a post on X that showed yt-dlp no video: X leaves the video out of a sensitive post, or a protected account's, for a viewer who is signed out, or signed in to an account that does not show sensitive media or does not follow the protected one. Whether the job borrowed a browser's sign-in (Job.Cookies) tells which; it is not a sign-in that ran out (FailLoginExpired).
	FailHiddenVideo FailKind = "hiddenvideo"
	// FailNoJSRuntime is a site, as YouTube, that serves its videos only to a client that solves a challenge in JavaScript, while yt-dlp found no JavaScript runtime to solve it with: a Deno on the computer, or Kando's own, mends it; an update of yt-dlp does not.
	FailNoJSRuntime FailKind = "jsruntime"
)
