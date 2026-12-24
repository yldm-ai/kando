package media

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"kando/packages/core"
	"kando/packages/track"
)

// Length is how long the video at videoPath is, as ffmpeg reads it, with or without a picture, as the sound a link is made from first has none; 0 when it cannot tell. A file whose header does not say, as a webm a browser recorded, is decoded once through its sound, which takes seconds for a film, and is as long as the last time the decoding reached.
func (t Tools) Length(ctx context.Context, videoPath string) time.Duration {
	if d := parseDuration(ffmpegStderr(ctx, t.FFmpeg, "-hide_banner", "-nostdin", "-i", videoPath)); d > 0 {
		return d
	}
	return lastDecoded(ffmpegStderr(ctx, t.FFmpeg, "-hide_banner", "-nostdin", "-vn", "-i", videoPath, "-f", "null", "-"))
}

// ffmpegStderr is what ffmpeg run with args writes to stderr, where it tells what a file holds and how far it has decoded, whether it succeeds or not.
func ffmpegStderr(ctx context.Context, ffmpeg string, args ...string) string {
	cmd := Command(ctx, ffmpeg, args...)
	var stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = io.Discard, &stderr
	_ = cmd.Run()
	return stderr.String()
}

// decodedPattern is how far ffmpeg says it has decoded, as "time=00:01:05.00".
var decodedPattern = regexp.MustCompile(`time=(\d+):(\d+):(\d+(?:\.\d+)?)`)

// lastDecoded is the last time ffmpeg's stderr says it decoded to, 0 when it says none.
func lastDecoded(text string) time.Duration {
	all := decodedPattern.FindAllStringSubmatch(text, -1)
	if len(all) == 0 {
		return 0
	}
	m := all[len(all)-1]
	return parseDuration("Duration: " + m[1] + ":" + m[2] + ":" + m[3])
}

// Watcher says where a film is watched while it is made (Make).
type Watcher interface {
	// Playhead is where the film is watched now, or will be once it is opened: the lines nearest it after it are made first.
	Playhead() time.Duration
	// Jumped receives when the playhead jumped, so the work far from it gives way to the work near it.
	Jumped() <-chan struct{}
}

// From is a Watcher of a film not watched yet, which will be watched from at.
type From time.Duration

func (f From) Playhead() time.Duration { return time.Duration(f) }
func (From) Jumped() <-chan struct{}   { return nil }

// Making a film a part at a time: how much of it one run of the speech recognition hears, and how much sound before and after that run hears too, so a line cut by the run's ends is heard whole by one of the runs on either side, which keeps it where its middle falls (track.Cell).
const (
	runPad = 15 * time.Second
	// draftContext is how many lines said before a cell go with its draft at most: as many as the translation may send before a batch (MaxContextLines), which sends as many of them as its settings ask (ChatTranslator.ContextLines).
	draftContext = MaxContextLines
	// projectEvery is how often the subtitle files beside the video are written out while the film is made, at most.
	projectEvery = 3 * time.Second
)

// runCellsMax is how many cells one run of the speech recognition hears at most; tests shorten it.
var runCellsMax = 10

// minRun is how long a run of the speech recognition goes before a jump may stop it, so jumping back and forth does not stop every run before it hears anything; tests shorten it.
var minRun = 10 * time.Second

// errGivenUp is why a film made again failed that gave up a part of it, tried as many times as a part is (track.Attempts).
var errGivenUp = errors.New("a part of the film failed every time it was tried")

// ErrNoLength is why a film failed whose length cannot be told, as a file that is not a video, so its parts cannot be told either.
var ErrNoLength = errors.New("the video's length cannot be told")

// Make makes the subtitles of a film a part at a time, as its job asks, into the film's subtitle document (track), device's log, and writes them out beside the video as they come (the transcript and "<video>.bilingual.srt"), so the film can be watched while it is made. The film's cells are heard and drafted nearest the playhead watch says first (track.Doc.Plan): the speech recognition hears a run of cells at a time, and the translation drafts each cell once heard, the two at once. A job run again, after it was stopped, failed or the app quit, goes on with what its document lacks.
//
// A link that keeps no video (core.QualitySubtitles) is made from its sound alone, which goes once its subtitles are written (core.Job.SubtitlesOnly), but for a link to sound alone, as a podcast's episode, whose sound is the film at every quality (Info.Sound); a job downloading the video of such a film (core.RedoVideo) does only that (downloadVideo).
//
// A film made again entirely (core.RedoAll) is made in a generation of its own, which the film shows once it is done; one translated again (core.RedoTranslation) copies the lines the film shows into one (translateAgain); one whose missing lines are translated is filled in where it is (fillMissing). A link that takes its site's subtitles (core.SubtitlesPlatform) takes them where they match the speech (making.siteHeard). A film whose document a newer Kando wrote is not written to, and fails with track.ErrNewer.
func Make(ctx context.Context, p Pipeline, job core.Job, language, device string, watch Watcher, report func(core.Job)) core.Job {
	if watch == nil {
		watch = From(job.ResumeAt)
	}
	ctx = withLogJob(ctx, job.ID)
	if device == "" && job.Redo != core.RedoVideo {
		job.Err, job.Stage = failedAt(StageCheck, track.ErrDevice), core.StageFailed
		report(job)
		return job
	}
	enter := func(stage core.Stage) {
		job.Stage = stage
		job.Progress = core.Progress{}
		report(job)
	}
	fail := func(step Stage, err error) core.Job {
		job.Err = failedAt(step, err)
		enter(core.StageFailed)
		return job
	}
	var chapters []core.Chapter
	// sound is set once the download says the link is to sound alone (Info.Sound).
	var sound bool
	ctx = WithTrace(ctx, &Trace{
		// How far a download has gone, while the job downloads: once the film is made, the making tells how far it is (making.progress).
		Progress: func(progress core.Progress) {
			if job.Stage != core.StageDownloading {
				return
			}
			progress.Started, progress.From = job.Progress.Started, job.Progress.From
			if progress.Known && progress.Started.IsZero() {
				progress.Started, progress.From = time.Now(), progress.Fraction
			}
			job.Progress = progress
			report(job)
		},
		Info: func(info Info) {
			sound = sound || info.Sound
			if info.Title == "" || (info.Title == job.Title && info.Thumbnail == job.Thumbnail) {
				return
			}
			job.Title, job.Thumbnail = info.Title, info.Thumbnail
			report(job)
		},
		Chapters: func(list []core.Chapter) { chapters = list },
	})
	if code := strings.TrimSpace(job.SpeechLanguage); code != "" {
		ctx = withOneLanguage(withSpeechLanguage(ctx, code))
	}
	ctx = withQuality(ctx, job.Quality)
	if job.Redo == core.RedoVideo {
		return downloadVideo(ctx, p, &job, report)
	}
	if job.Redo == core.RedoTranslation {
		return translateAgain(ctx, p, &job, language, device, watch, report)
	}
	if job.Redo == core.RedoMissing || job.Redo == core.RedoGaps {
		return fillMissing(ctx, p, &job, language, device, watch, report)
	}
	// A redo needs the translator as well as the tools that hear the film, as it would otherwise replace the film's translated subtitles with fewer.
	check := p.Check
	if tc, ok := p.(TranslateChecker); ok && job.Redo != "" {
		check = func() error { return errors.Join(p.Check(), tc.CheckTranslate()) }
	}
	if err := check(); err != nil {
		return fail(StageCheck, err)
	}
	_, onDisk := localVideoPath(job.Source)
	// A media source's video is copied whole into the library first, and is a local film from then on.
	fromSource := IsSourceRef(job.Source)
	local := onDisk || fromSource
	// A film indexed from a media source is not copied: its speech is heard from the source, through the address the app serves it at (SourceStreamer), and its files are named after its placeholder path (core.Job.Linked).
	streamed := fromSource && job.Linked
	// soundOnly is a link at core.QualitySubtitles, which keeps no video: it is made from its sound alone, which goes once its subtitles are written.
	soundOnly := !local && job.Quality == core.QualitySubtitles
	video := job.VideoPath
	// A link not downloaded yet is heard from its sound, downloaded alone first, which is soon there, while its video downloads beside the making (coming); the film is shown once its video is.
	var coming chan downloaded
	stopVideo := func() {}
	// hearFrom is what the speech is heard from: the video, or a link's sound until its video comes.
	hearFrom := job.VideoPath
	switch {
	case streamed:
		s, ok := p.(SourceStreamer)
		if !ok {
			return fail(StageCheck, ErrNoSourceReader)
		}
		if hc, ok := p.(HTTPChecker); ok {
			if err := hc.CheckHTTP(ctx); err != nil {
				return fail(StageCheck, err)
			}
		}
		url, err := s.StreamSource(ctx, job.Source)
		if err != nil {
			job.FailKind = downloadFailKind(job, err)
			return fail(StageDownload, err)
		}
		hearFrom = url
	case local || Downloaded(video):
		// A media source's video copied by an earlier try is not copied again.
		if onDisk || (fromSource && !Downloaded(video)) {
			if fromSource {
				enter(core.StageDownloading)
			}
			var err error
			if video, err = p.Download(ctx, job.Source); err != nil {
				job.FailKind = downloadFailKind(job, err)
				return fail(StageDownload, err)
			}
		}
		job.VideoPath, hearFrom = video, video
	default:
		enter(core.StageDownloading)
		downloadedSound, err := p.Download(withQuality(ctx, core.QualitySubtitles), job.Source)
		if err != nil {
			job.FailKind = downloadFailKind(job, err)
			return fail(StageDownload, err)
		}
		// A link to sound alone, as a podcast's episode, has no video to come: its sound is the film, kept as it is at every quality and shown at once, as a video downloaded first is.
		if sound {
			video, hearFrom, soundOnly = downloadedSound, downloadedSound, false
			job.VideoPath = video
			break
		}
		// The sound is kept hidden beside where the video comes (soundPath), so the library does not take a sound saved as .webm for a video of its own; the film's document is the video's from the start, as the video is named as the sound was but for its extension.
		video, hearFrom = downloadedSound, soundPath(downloadedSound)
		if os.Rename(downloadedSound, hearFrom) != nil {
			hearFrom = downloadedSound
		}
		if soundOnly {
			break
		}
		// The film plays its sound until its video comes (core.Job.SoundPath), named as the video will be (SoundVideo); a sound left at its own name, which the library would list as a film of its own until it goes, is not played.
		if hearFrom != downloadedSound {
			job.SoundPath = hearFrom
		}
		coming = make(chan downloaded, 1)
		videoCtx, cancelVideo := context.WithCancel(WithTrace(ctx, &Trace{}))
		videoDone := make(chan struct{})
		// Stopping the video's download waits for it to end, so nothing of the job still runs once Make returns.
		stopVideo = func() {
			cancelVideo()
			<-videoDone
		}
		go func() {
			defer close(videoDone)
			path, err := p.Download(videoCtx, job.Source)
			coming <- downloaded{path: path, err: err}
		}()
	}
	// A video a folder of the user's opened as a library holds keeps its film's files in its folder beside it (FolderHome), not beside it: one downloaded into such a library is given it as it comes, as the app gives a video already there its folder before its job runs. The job keeps it (core.Job.Home).
	if job.Home == "" && device != "" {
		if home := FolderHomeFor(job.LibraryDir, video); home != "" {
			if _, _, err := AdoptInto(video, home, device); err != nil {
				return fail(StageCheck, err)
			}
			job.Home = home
			report(job)
		}
	}
	// base is what the film's own files are named after: its video, or video.<ext> in the folder Kando keeps them in for a video outside the library (core.Job.Home), which is never written beside.
	base := core.FileBase(video, job.Home)
	// A local film marks its chapters in its file, if anywhere, as an audiobook does; its titles are translated as a site's are.
	if ec, ok := p.(EmbeddedChapterer); ok && local && len(chapters) == 0 {
		chapters = ec.EmbeddedChapters(ctx, hearFrom)
	}
	if len(chapters) > 0 {
		keepChapters(base, chapters, job.ChapterUse)
	}
	length := p.Length(ctx, hearFrom)
	doc, err := track.Read(base)
	switch {
	case err == nil && doc.Newer:
		err = track.ErrNewer
	case err == nil && length <= 0:
		err = ErrNoLength
	}
	if err != nil {
		// The video is downloaded all the same, as a job that fails after its download keeps it, so one run again does not download it again; a job stopped stops it at once.
		if coming != nil {
			if d := <-coming; d.err == nil {
				job.VideoPath = d.path
			}
		}
		stopVideo()
		if hearFrom != video && !streamed {
			_ = os.Remove(hearFrom)
		}
		return fail(StageTranscribe, err)
	}
	// A redo keeps showing the film as its files hold it until it is done: what they hold that the document does not is taken in first, as the film it redoes.
	if job.Redo != "" {
		if events, err := trackFiles(doc, job.SubtitlePath, TranscriptOf(base)); err == nil && len(events) > 0 {
			written, _ := track.Append(base, device, events...)
			doc.Events = append(doc.Events, written...)
		}
	}
	m := &making{ctx: ctx, p: p, job: &job, video: video, base: base, hearFrom: hearFrom, streamed: streamed, soundOnly: soundOnly, redo: job.Redo != "", device: device, doc: doc, report: report, coming: coming}
	if _, fetches := p.(PlatformSubtitler); !fetches || local || job.SubtitleSource != core.SubtitlesPlatform {
		m.siteState = siteNone
	}
	if _, fetches := p.(AutoCaptioner); !fetches || local || job.SubtitleSource != core.SubtitlesAuto {
		m.reference = referenceKept
	}
	defer stopVideo()
	return m.run(length, language, watch)
}

// chatter is a Pipeline that says whether its AI service does the work Make asks of it apart from translating, proofreading, the final proofread and term suggestions, as Tools does when its translation goes to a source of its own (Tools.chats).
type chatter interface {
	chats() bool
}

// chats reports whether p's AI service does the work apart from translating: always, unless p says it does not (chatter). Make leaves that work out when it does not, rather than fail at it.
func chats(p Pipeline) bool {
	c, ok := p.(chatter)
	return !ok || c.chats()
}

// soundPath is where the sound of the link whose video is to be at video is kept while it is made from it: a hidden file beside it, as ".video.sound", which moves with the video (Companions) and goes once the video is there.
func soundPath(video string) string { return hiddenBeside(video, soundSuffix) + filepath.Ext(video) }

// soundSuffix ends the hidden name of a link's sound (soundPath) before the sound's own extension, which the system's player opens it by.
const soundSuffix = ".sound"

// SoundVideo is the path the film whose sound is at sound (core.Job.SoundPath) goes by until its video comes: its documents, its subtitles and the files kept beside it are named after it, as the video will be but for its extension, and the player keeps the film's place by it. It is "" for a path no sound of a film is at (soundPath).
func SoundVideo(sound string) string {
	base := filepath.Base(sound)
	ext := filepath.Ext(base)
	stem, suffixed := strings.CutSuffix(strings.TrimSuffix(base, ext), soundSuffix)
	name, hidden := strings.CutPrefix(stem, ".")
	if ext == "" || !suffixed || !hidden || name == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(sound), name+ext)
}

// soundPaths are the sounds of the film at video beside it, those that exist: the one soundPath names after the extension its sound had, whatever the video's is, and one an older version named without it.
func soundPaths(video string) []string {
	prefix := filepath.Base(hiddenBeside(video, soundSuffix))
	entries, err := os.ReadDir(filepath.Dir(video))
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		name := e.Name()
		if !e.Type().IsRegular() || !strings.HasPrefix(name, prefix) {
			continue
		}
		if rest := strings.TrimPrefix(name, prefix); rest == "" || (filepath.Ext(rest) == rest && len(rest) > 1) {
			out = append(out, filepath.Join(filepath.Dir(video), name))
		}
	}
	return out
}

// MakesAPartAtATime reports whether Make makes job a part at a time, so stopping it loses no more than the work it was doing: any job but one downloading the video of a film that keeps none (core.RedoVideo), which stopping sets back to the start of its download.
func MakesAPartAtATime(job core.Job) bool {
	return job.Redo != core.RedoVideo
}

// downloadVideo downloads the video of a film that keeps none (core.RedoVideo) at job.Quality, puts it under the name its subtitles go by (placeVideo) and completes, neither hearing nor translating the film; one that fails leaves the film as it was.
func downloadVideo(ctx context.Context, p Pipeline, job *core.Job, report func(core.Job)) core.Job {
	job.Stage, job.Progress = core.StageDownloading, core.Progress{}
	report(*job)
	video, err := p.Download(ctx, job.Source)
	if err == nil {
		video, err = placeVideo(job.VideoPath, video)
	}
	if err != nil {
		job.FailKind = downloadFailKind(*job, err)
		job.Err, job.Stage = failedAt(StageDownload, err), core.StageFailed
	} else {
		job.VideoPath, job.SubtitlesOnly = video, false
		job.Redo, job.RedoLanguage, job.RedoGen = "", "", ""
		job.Stage = core.StageComplete
	}
	job.Progress = core.Progress{}
	report(*job)
	return *job
}

// downloaded is how the download of a film's video beside its making ended: where the video is, or why it failed.
type downloaded struct {
	path string
	err  error
}

// making is a film being made by Make.
type making struct {
	ctx context.Context
	// served is whether the AI service has answered a draft or a final proofread of this making, after which one that fails as a service does for a while is tried again patiently (patiently): a service that never answered is more likely set up wrong than gone for a moment.
	served atomic.Bool
	// workers is the work run beside the making, a run of the speech recognition, a draft, a fetch, which it waits for before it returns (spawn).
	workers sync.WaitGroup
	p       Pipeline
	job     *core.Job
	video   string
	// base is what the film's own files are named after (core.FileBase): video, or video.<ext> in the job's Home for a video kept outside the library, which Kando does not write beside.
	base string
	// hearFrom is the file the speech is heard from: the video, or the sound of a link whose video is still coming, or that keeps none (soundOnly).
	hearFrom string
	// streamed is a film indexed from a media source, whose hearFrom is the address the app serves its video at, which is no file to remove.
	streamed  bool
	soundOnly bool
	// redo is a film made again (core.RedoAll, core.RedoTranslation) into a generation of its own, which the film shows only once it is done: until then nothing of it is written out, and the job keeps describing the film as it was.
	redo bool
	// siteCh brings the subtitles the link's site carries (core.SubtitlesPlatform), fetched beside the making once the language is known (fetchSite); site holds them, and siteState says what is known of them.
	siteCh    chan []core.Segment
	site      []core.Segment
	siteState siteState
	// referenceCh brings the captions the link's site made itself (core.SubtitlesAuto), fetched beside the making once the language is known (fetchReference), which are kept beside the video as the film's reference layer; reference says how far that is.
	referenceCh chan struct{}
	reference   referenceState
	// copied is a film translated again (core.RedoTranslation), whose generation holds the lines the film shows as they read, heard already (copyGeneration): they are translated again, and not proofread again.
	copied bool
	device string
	doc    track.Doc
	report func(core.Job)
	// transcript and bilingual are the files the film's lines are written out to (project), and projected when they last were.
	transcript, bilingual string
	projected             time.Time
	// redrafts are lines near the playhead drafted before a term was found in them, made again with it before the next draft (commitDraft).
	redrafts []draftInput
	// coming is the video of a link downloading beside the making, which is made from its sound (video) until it is there; nil once it is, or for a film whose video was there from the start.
	coming <-chan downloaded
	// videoErr is why the video failed to download, which fails the job once its subtitles are made.
	videoErr error
	// writeErr is why the film's log could not be written, which fails the job at once: what is not written is not made, and would be made again and again.
	writeErr error
	// waiting are the lines a run heard beside its cells whose cell no run had heard yet, kept until one does (commitHeard).
	waiting []waitingLine
}

// waitingLine is a line a run heard beside its cells, in a cell not heard yet, of generation gen heard as hearing.
type waitingLine struct {
	gen, hearing string
	line         core.Segment
}

// heardCell is a cell a run of the speech recognition heard, with its lines, and edges, the lines the run heard outside its cells, which it hands on with its first and last cell for the making to keep where no run has them (commitHeard).
type heardCell struct {
	cell  int
	lines []core.Segment
	edges []core.Segment
}

// hearDone is how a run of the speech recognition ended: the language it heard, and why it failed, with whether it had heard any line when it did.
type hearDone struct {
	language string
	err      error
	heard    bool
}

// drafted is how a draft or a final proofread ended: what it was given, its lines proofread and their translations line for line, the corrections the proofreading made, the changes the final proofread suggested, and why it failed.
type drafted struct {
	in draftInput
	// language is what the draft translated into, "" for one that only proofread (track.Making.Proofread).
	language   string
	original   []core.Segment
	translated []core.Segment
	fixes      []Fix
	proofs     []core.Proof
	err        error
}

func (m *making) run(length time.Duration, language string, watch Watcher) core.Job {
	job := m.job
	// Whatever is still running when the making ends, a run of the speech recognition, a draft or a fetch, stops with it, and the making returns once it has: nothing of a job stopped or failed still asks a service or writes beside the video after it.
	var stop context.CancelFunc
	m.ctx, stop = context.WithCancel(m.ctx)
	defer func() {
		stop()
		m.workers.Wait()
	}()
	model := ""
	if h, ok := m.p.(hearer); ok {
		model, _ = h.hearing(m.ctx)
	}
	var gen string
	var err error
	if m.copied {
		gen, err = m.copyGeneration(length)
	} else {
		gen, err = m.generation(model)
	}
	if err != nil {
		return m.fail(StageTranscribe, err)
	}
	// A redo says which generation it makes, with its next report, so the player shows its lines as they come while the film's files stay as they were.
	if m.redo {
		job.RedoGen = gen
	}
	m.transcript = TranscriptOf(m.base)
	if _, onDisk := localVideoPath(job.Source); (onDisk || IsSourceRef(job.Source)) && !job.Transcribed && foreignTranscript(m.base) {
		m.transcript = asideTranscriptPath(m.base)
	}
	m.bilingual = BilingualPath(m.base)

	// spoken is the language the film is heard in, which a redo keeps to itself until it is done, so a redo that fails leaves the film's as it was.
	spoken := job.SpokenLanguage
	if m.redo && !m.copied {
		spoken = ""
	}
	setSpoken := func(language string) {
		spoken = language
		if !m.redo {
			job.SpokenLanguage = language
		}
	}
	// The language the speech is heard in: the one the user named for the film, else the one Tools names, else the one an earlier run heard: a first making's, or a redo's own, as a redo hears the film anew. Without one, the first run hears a cell alone to find it, and every cell after is heard in it.
	hearing := strings.TrimSpace(job.SpeechLanguage)
	if h, ok := m.p.(hearer); ok && hearing == "" {
		_, hearing = h.hearing(m.ctx)
	}
	// method is how the cells are heard, as their records name it after the language: speechHearing when only the speech is heard (Tools.hearSpeech). A film whose cells were heard the other way is heard again, and its language told again, as the language told that way may be its music's.
	method := ""
	if s, ok := m.p.(speechHearer); ok && !m.copied && s.hearsSpeech(m.ctx) {
		method = speechHearing
	}
	hearKey := func(language string) string {
		if language == copyHearing {
			return language
		}
		return language + method
	}
	prior := m.heardIn(gen)
	told := method == "" || strings.HasSuffix(prior, method)
	if !told && !m.redo {
		spoken = ""
	}
	switch {
	case m.copied:
		hearing = copyHearing
	case hearing != "":
	case !told:
	case m.redo:
		hearing = strings.TrimSuffix(prior, speechHearing)
	default:
		hearing = cmpOr(job.SpokenLanguage, strings.TrimSuffix(prior, speechHearing))
	}
	if hearing != "" && hearing != "auto" && !m.copied {
		m.ctx = withSpeechLanguage(m.ctx, hearing)
		setSpoken(cmpOr(spoken, hearing))
	}
	plan := track.Making{Gen: gen, Length: length, Playhead: watch.Playhead(), Hearing: hearKey(cmpOr(hearing, "auto"))}

	// notTranslated is why the film is not translated, once it is not: no translator set up, the service gone, or failing cell after cell.
	var notTranslated string
	// notTranslatedBy is the translation source whose failure notTranslated is, "" for the AI service's (EngineOf).
	var notTranslatedBy string
	if tc, ok := m.p.(TranslateChecker); ok {
		if err := tc.CheckTranslate(); err != nil {
			notTranslated = err.Error()
			notTranslatedBy, _ = EngineOf(err)
		}
	}
	// translates is the language the film's lines are drafted in, "" while they are not: a film heard in the language its subtitles are for is not translated, which for Chinese is told by the script of the lines heard so far.
	ownLanguage := func() bool { return core.SameLanguage(spoken, language, track.Originals(m.doc.Lines(gen))) }
	translates := func() string {
		if notTranslated != "" || hearing == "" || ownLanguage() {
			return ""
		}
		return language
	}
	// A film heard in the language its subtitles are for shows its lines as heard, so they are drafted all the same, the draft only proofreading them (track.Making.Proofread), when the AI service can: not when the check before the making found the service itself not set up, as a translation source of its own failing it does not tell, nor once proofreading failed cell after cell. A film translated again keeps its lines as they read and is not proofread again (copied).
	_, proofreader := m.p.(Proofreader)
	proofreadOff := !proofreader || !chats(m.p) || m.copied || notTranslated != "" && notTranslatedBy == ""
	proofreadsOwn := func() bool { return !proofreadOff && hearing != "" && ownLanguage() }
	// foreign is the language the lines of such a film said in another language are translated into (track.WorkForeign), "" while they are not.
	foreign := func() string {
		if notTranslated != "" || hearing == "" || !ownLanguage() {
			return ""
		}
		return language
	}
	// The final proofread, when the job asks for it and the pipeline can: each block of the film proofread as a whole once drafted, its inputs the film's terms found in it.
	auto, reviewAsked := reviewOf(m.ctx)
	_, canReview := m.p.(Reviewer)
	finals := reviewAsked && canReview && chats(m.p)
	relanguage := func() {
		plan.Language, plan.Final = translates(), nil
		plan.Proofread = plan.Language == "" && proofreadsOwn()
		plan.Foreign = foreign()
		if finals && plan.Language != "" {
			plan.Final = m.finalKey(gen)
		}
	}
	relanguage()

	// What the film holds no line over is heard again once every cell is heard (HearGaps), where the pipeline can and the language it is heard in is known; a film translated again keeps the lines it had.
	gapsFailed := false
	gapsHeard := func() bool { return false }
	if g, ok := m.p.(gapHearer); ok && !m.copied && g.hearsGaps(m.ctx) {
		// Nor has one that takes the uploader's lines, which say what is said and what they leave out is left out.
		gapsHeard = func() bool { return !gapsFailed && hearing != "" && hearing != "auto" && m.siteState != siteTaken }
	}
	gapCh := make(chan heardGaps, 1)
	hearingGaps := false

	heardCh := make(chan heardCell)
	doneCh := make(chan hearDone, 1)
	draftCh := make(chan drafted, 1)
	var hearStop context.CancelFunc
	var hearCells []int
	var hearStarted time.Time
	// pending are the cells the first run heard while the language was not known yet, kept until it is, so they are kept as heard in it.
	var pending []heardCell
	drafting := false
	// failing are the units of the translation's line of work that failed one after another, none made since, and failures how many times they failed. The next draft or final proofread passes over them while another is needed: a cell that fails whatever is sent is then given up on its own (track.Attempts), while a service that fails whatever cell is sent fails maxFailedBatches different ones, or as many times the only ones left, and the film is made without it.
	failing := map[track.Unit]bool{}
	failures := 0
	// refusing is whether the last of those failures was the service refusing the account (a key it rejects, or no credit left, TranslateAuth and TranslateQuota), which no cell mends: those are counted one after another whatever was sent, and the next draft does not wait for another cell to send.
	refusing := false
	// last is the work left when the making last looked, which once it is done says which blocks' final proofread holds (keepProofs).
	var last track.Plan
	defer func() {
		if hearStop != nil {
			hearStop()
		}
	}()
	for {
		// A making stopped starts nothing more, though what it waited for came at once with the stop and was taken first.
		if err := m.ctx.Err(); err != nil {
			return m.fail(StageTranscribe, err)
		}
		plan.Playhead = watch.Playhead()
		if m.reference == referenceUnasked && hearing != "" && hearing != "auto" {
			m.fetchReference(hearing)
		}
		switch {
		case m.siteState == siteUnasked && hearing != "" && hearing != "auto":
			m.fetchSite(hearing)
		case m.siteState == siteUndecided:
			// A run that ended, as one that failed, may have left nothing more to hear.
			m.siteHeard(gen, plan)
		}
		plan.Gaps = gapsHeard()
		p := m.doc.Plan(plan)
		last = p
		m.progress(gen, p, plan.Proofread)
		siteWaits := m.siteState == siteFetching || m.siteState == siteUndecided
		if p.Done() && hearStop == nil && !hearingGaps && !drafting && !siteWaits && m.reference != referenceFetching && (len(m.redrafts) == 0 || plan.Language == "") {
			break
		}
		// A run hearing far from where the film is now watched gives way, once it has gone long enough to have heard something; what it heard is kept.
		if hearStop != nil && len(p.Hear) > 0 && !containsCell(hearCells, p.Hear[0].Cell) && time.Since(hearStarted) >= minRun {
			hearStop()
		}
		if hearStop == nil && len(p.Hear) > 0 {
			hearCells = runOf(p.Hear, hearing != "")
			var runCtx context.Context
			runCtx, hearStop = context.WithCancel(m.ctx)
			hearStarted = time.Now()
			cells := hearCells
			m.spawn(func() { m.hear(runCtx, cells, heardCh, doneCh) })
		}
		// The gaps are heard after every cell, by the one run of the speech recognition there is at a time, and once the site's subtitles are taken or not, as those fill some.
		if hearStop == nil && !hearingGaps && len(p.Gaps) > 0 && !siteWaits {
			hearingGaps = true
			ctx, unit, gaps := m.ctx, p.Gaps[0], m.gapsOf(gen, p.Gaps[0], length)
			m.spawn(func() { gapCh <- m.hearGaps(ctx, unit, gaps) })
		}
		// The translation's one line of work: lines to draft again for a new term first, then drafts, then, while no draft is ready, the final proofread. While the site's subtitles are fetched, or in hand and not yet found to match the speech or not, nothing is drafted, as the lines they replace would be drafted for nothing; the fetch gives up after platformFetchTimeout.
		if !drafting && (plan.Language != "" || plan.Proofread || plan.Foreign != "") && !siteWaits {
			switch {
			case len(m.redrafts) > 0:
				drafting = true
				in := m.redrafts[0]
				m.redrafts = m.redrafts[1:]
				ctx, language := m.ctx, plan.Language
				m.spawn(func() { m.draft(ctx, in, language, draftCh) })
			case len(p.Draft) > 0:
				p.Draft = failingLast(p.Draft, failing)
				// Every cell to draft failing, while a run hears the cells after them, the next draft waits for one of those, so a cell that fails whatever is sent is not tried again at once, its attempts gone before the service had another cell to answer.
				if failing[p.Draft[0]] && !refusing && hearStop != nil && len(p.Hear) > 0 {
					break
				}
				if group, ready := m.draftGroup(gen, p, plan.Playhead); ready {
					drafting = true
					ctx, in, language := m.ctx, m.draftOf(gen, group), plan.Language
					if group[0].Work == track.WorkForeign {
						language = plan.Foreign
						m.spawn(func() { m.draftForeign(ctx, in, language, draftCh) })
						break
					}
					m.spawn(func() { m.draft(ctx, in, language, draftCh) })
				}
			}
			if !drafting && len(p.Final) > 0 {
				drafting = true
				ctx, in, language := m.ctx, m.finalOf(gen, failingLast(p.Final, failing)[0]), plan.Language
				m.spawn(func() { m.final(ctx, in, language, auto, draftCh) })
			}
		}
		if hearStop == nil && !hearingGaps && !drafting && m.siteState != siteFetching && m.reference != referenceFetching {
			// Nothing runs and nothing can start, yet the film is not done. Plan says no such state exists, and a draft waits for more cells only while a run hears them; stop rather than wait for ever.
			return m.fail(StageTranscribe, errors.New("subtitles: work is left that nothing can do"))
		}
		select {
		case <-m.ctx.Done():
			return m.fail(StageTranscribe, m.ctx.Err())
		case d := <-m.coming:
			m.videoCame(d)
		case subtitles := <-m.siteCh:
			m.siteCame(gen, plan, subtitles)
		case <-m.referenceCh:
			m.referenceCh, m.reference = nil, referenceKept
		case <-watch.Jumped():
		case c := <-heardCh:
			if hearing == "" {
				pending = append(pending, c)
				continue
			}
			m.commitHeard(gen, plan.Hearing, c)
			m.siteHeard(gen, plan)
		case d := <-doneCh:
			hearStop()
			hearStop = nil
			switch {
			case d.err != nil && m.ctx.Err() != nil:
			case errors.Is(d.err, context.Canceled):
				// Stopped for a jump: the cells it did not hear are heard again.
			case d.err != nil && !d.heard:
				// A run that failed before it heard anything, as one whose model cannot load, fails every run: the job fails, as the transcription failing does.
				return m.fail(StageTranscribe, d.err)
			case d.err != nil:
				unit := track.Unit{Work: track.WorkHear, Gen: gen, Cell: m.firstUnheard(gen, plan.Hearing, hearCells), Key: plan.Hearing}
				logf(m.ctx, "hear: the run hearing %s failed at %s: %v", cellsText(hearCells), unitsText([]track.Unit{unit}), d.err)
				m.append(unit.Failed(d.err.Error()))
			case hearing == "":
				// The first run heard the language: the cells it heard are kept as heard in it, and every cell after is heard in it.
				hearing = cmpOr(d.language, "auto")
				setSpoken(d.language)
				if d.language != "" {
					m.ctx = withSpeechLanguage(m.ctx, d.language)
				}
				plan.Hearing = hearKey(hearing)
				for _, c := range pending {
					m.commitHeard(gen, plan.Hearing, c)
				}
				pending = nil
				m.siteHeard(gen, plan)
				relanguage()
			}
			if hearing == "" {
				pending = nil
			}
		case g := <-gapCh:
			hearingGaps = false
			switch {
			case m.ctx.Err() != nil:
			case g.err != nil:
				// The film is whole without what its gaps may hold, and what fails one block's fails the next's: they are left as they are.
				logf(m.ctx, "hear: the gaps from %s on are not heard: %v", unitsText([]track.Unit{g.unit}), g.err)
				gapsFailed = true
			default:
				m.commitGaps(gen, g)
			}
		case d := <-draftCh:
			drafting = false
			// given is whether the service is given up on with this failure: maxFailedBatches different units failed one after another, or as many failures of the only units left to send. Cells still to hear are units left to send too, as their drafts come once they are heard.
			given := false
			if d.err != nil && len(d.in.units) > 0 {
				failed := maps.Clone(failing)
				failed[d.in.units[0]] = true
				others := len(p.Hear) > 0 || slices.ContainsFunc(append(slices.Clone(p.Draft), p.Final...), func(u track.Unit) bool { return !failed[u] })
				refused := refusesAccount(d.err)
				given = len(failed) >= maxFailedBatches || failures+1 >= maxFailedBatches && (!others || refused)
			}
			if d.err == nil {
				clear(failing)
				failures = 0
				refusing = false
				m.served.Store(true)
			}
			work := "draft"
			if d.in.final {
				work = "final proofread"
			}
			if d.err != nil && m.ctx.Err() == nil {
				logf(m.ctx, "%s of %s failed: %v", work, unitsText(d.in.units), d.err)
			}
			switch {
			case d.err == nil && d.in.final:
				m.commitFinal(d)
			case d.err == nil:
				m.commitDraft(gen, d, plan.Playhead)
			case d.in.redraft:
				// A line made again for a term keeps its draft when that fails; the final proofread makes it with the term.
			case m.ctx.Err() != nil:
			case d.in.final && (refusedUnsent(d.err) || given):
				// The service is gone, or fails block after block: the film stays a draft where it is not proofread yet, as one done with blocks the final proofread did not get to.
				logf(m.ctx, "final proofread: given up for the blocks left")
				finals = false
				relanguage()
			case (refusedUnsent(d.err) || given) && m.redo:
				// A redo without its translation, or its proofreading, would replace the film's subtitles with lesser ones: it fails, leaving the film as it was.
				return m.fail(StageTranslate, d.err)
			case (refusedUnsent(d.err) || given) && !d.in.final && d.language == "":
				// The service is not there, or fails cell after cell: the film, in its own language, is made with the lines of the cells left as heard. It is not translated, so it has no translation that failed (TranslationErr).
				logf(m.ctx, "draft: proofreading given up for the cells left, their lines stay as heard")
				proofreadOff = true
				relanguage()
			case refusedUnsent(d.err) || given:
				// The service is not there, or fails cell after cell: the film is made without the translation of the cells left, as it is without a translator.
				logf(m.ctx, "draft: translation given up for the cells left, %d to draft and %d to hear, which stay untranslated", len(p.Draft), len(p.Hear))
				notTranslated = d.err.Error()
				notTranslatedBy, _ = EngineOf(d.err)
				relanguage()
			default:
				failing[d.in.units[0]] = true
				failures++
				refusing = refusesAccount(d.err)
				for _, u := range d.in.units {
					m.append(u.Failed(d.err.Error()))
				}
			}
		}
		m.project(gen)
		if m.writeErr != nil {
			return m.fail(StageExport, m.writeErr)
		}
	}

	// A making stopped as its last work ended, as the fetch of the site's captions, is stopped, not done.
	if err := m.ctx.Err(); err != nil {
		return m.fail(StageTranscribe, err)
	}
	for _, u := range last.GivenUp {
		logf(m.ctx, "%s of %s given up after %d attempts", u.Work, unitsText([]track.Unit{u}), track.Attempts)
	}
	// A redo that gave up hearing or drafting a part of the film would replace the film with one that lacks it: it fails, leaving the film as it was.
	if m.redo {
		for _, u := range last.GivenUp {
			switch u.Work {
			case track.WorkHear:
				return m.fail(StageTranscribe, errGivenUp)
			case track.WorkDraft, track.WorkForeign:
				return m.fail(StageTranslate, errGivenUp)
			}
		}
	}
	lines := m.doc.Lines(gen)
	if len(lines) == 0 {
		return m.fail(StageTranscribe, ErrNoSpeech)
	}
	same := core.SameLanguage(cmpOr(spoken, job.SpokenLanguage), language, track.Originals(lines))
	// Terms are suggested for the film's glossary once it is translated, when the job asks for them (WithTermSuggestions), and kept before its subtitles are written whole, whose change has the window read them again (state_glossary_suggest.go), so it reads these with them. A film not translated, or whose missing lines alone are translated (fillMissing), keeps the suggestions it had, and so does one whose request failed; a making stopped while it asks stops.
	if notTranslated == "" && !same {
		if terms, ok := suggest(m.ctx, m.p, track.Originals(lines), track.Translations(lines), filmTitle(*job), language); ok {
			_ = KeepSuggestions(m.base, terms)
		}
		if err := m.ctx.Err(); err != nil {
			return m.fail(StageTranslate, err)
		}
	}
	// A link made from its sound waits for its video, then keeps it in the sound's place: a video already there is taken at once, without saying the job downloads again.
	if m.coming != nil {
		select {
		case d := <-m.coming:
			m.videoCame(d)
		default:
		}
	}
	if m.coming != nil {
		job.Stage, job.Progress = core.StageDownloading, core.Progress{}
		m.report(*job)
		select {
		case d := <-m.coming:
			m.videoCame(d)
		case <-m.ctx.Done():
			return m.fail(StageDownload, m.ctx.Err())
		}
	}
	if m.videoErr != nil {
		job.FailKind = downloadFailKind(*job, m.videoErr)
		return m.fail(StageDownload, m.videoErr)
	}
	if err := m.finish(gen); err != nil {
		return m.fail(StageExport, err)
	}
	if m.redo {
		m.keepProofs(gen, last)
	}
	// The sound a film was made from goes once its subtitles are written: a film that keeps no video is named by where its sound was, which its subtitles are named after.
	subtitlesOnly := false
	if m.soundOnly {
		job.VideoPath, subtitlesOnly = m.video, removeSound(m.hearFrom)
	} else if m.hearFrom != job.VideoPath && !m.streamed {
		_ = os.Remove(m.hearFrom)
	}
	if spoken != "" {
		job.SpokenLanguage = spoken
	}
	untranslated := 0
	for _, l := range lines {
		if owesTranslation(l, same) {
			untranslated++
		}
	}
	if untranslated > 0 {
		givenUp := ""
		if notTranslated != "" {
			givenUp = ", the translation given up: " + notTranslated
		}
		logf(m.ctx, "made with %d of %d lines untranslated%s: %s", untranslated, len(lines), givenUp, gapsText(track.Originals(lines), func(i int) bool { return owesTranslation(lines[i], same) }))
	}
	// The chapters' titles are translated as the lines are; a film not translated has their earlier translations cleared (translateChapters).
	if notTranslated == "" {
		if err := translateChapters(m.ctx, m.p, m.base, language, same); err != nil {
			return m.fail(StageTranslate, err)
		}
	}
	job.SameLanguage = same
	// A film translated again keeps the lines it had, and what they were heard from.
	if !m.copied {
		job.Transcribed, job.Proofread = true, false
		job.PlatformSubtitles, job.LocalLines = m.siteCounts(gen)
		job.SubtitlesOnly = subtitlesOnly
		job.GapsHeard = last.GapsOf > 0
	}
	job.SubtitlePath = m.bilingual
	job.CompletedAt = time.Now()
	job.Language, job.Untranslated, job.TranslationErr, job.TranslationSource = language, untranslated, notTranslated, notTranslatedBy
	job.Redo, job.RedoLanguage, job.RedoGen = "", "", ""
	job.Progress = core.Progress{}
	job.Stage = core.StageComplete
	m.report(*job)
	return *job
}

func (m *making) fail(step Stage, err error) core.Job {
	// A link made from its sound keeps its video once it comes, as a job that fails after its download does, so one run again does not download it again; a job stopped stops the download at once.
	if m.coming != nil {
		m.videoCame(<-m.coming)
		if m.videoErr == nil && m.hearFrom != m.job.VideoPath {
			_ = os.Remove(m.hearFrom)
		}
	}
	m.job.Err = failedAt(step, err)
	m.job.Stage = core.StageFailed
	m.job.Progress = core.Progress{}
	m.report(*m.job)
	return *m.job
}

// generation is the generation the making makes, which names the speech model it is heard by (Key): the one an earlier run began and did not finish, or a new one. A redo goes on with one only when it was heard by the same model, as a redo is the film heard anew by the model set now; a first making goes on with whatever its earlier run heard, but never with the copy a film translated again made of its lines (copyGeneration), whose cells were not heard at all. Neither goes on with one another device began while that device may still be making it (mayResume).
func (m *making) generation(model string) (string, error) {
	var open track.Event
	for _, e := range m.doc.Events {
		if e.Kind != track.KindGen || e.Source != makeSource || m.doc.Done(e.Gen) || strings.HasPrefix(e.Key, copyHearing+" ") || !m.mayResume(e) {
			continue
		}
		// A redo that gave up a part of the film failed for it (run), and is begun again rather than gone on with, which would fail at once.
		if !m.redo || e.Key == model && !m.doc.GivenUp(e.Gen, track.WorkHear, track.WorkDraft, track.WorkForeign) {
			open = e
		}
	}
	if open.Gen != "" {
		return open.Gen, nil
	}
	gen := track.NewID()
	return gen, m.append(track.Event{Kind: track.KindGen, Gen: gen, Source: makeSource, Key: model})
}

// referenceState is how far the making is with the captions the link's site made itself (core.SubtitlesAuto).
type referenceState int

const (
	// referenceUnasked: not fetched yet, as the language they are to be in is not known yet.
	referenceUnasked referenceState = iota
	referenceFetching
	// referenceKept: kept beside the video, or none to keep, as a site without them or a job that does not keep them.
	referenceKept
)

// fetchReference fetches the captions the link's site made itself in language, the code of the language the speech is heard in, beside the making, and keeps them beside the video as the film's reference layer (keepReference); referenceCh says when that is done. The film's lines stay those heard. A job stopped meanwhile stops the fetch with it.
func (m *making) fetchReference(language string) {
	m.reference = referenceFetching
	done := make(chan struct{})
	m.referenceCh = done
	ctx, p, job := m.ctx, m.p, *m.job
	job.VideoPath = m.video
	m.spawn(func() {
		_ = keepReference(ctx, p, job, language)
		close(done)
	})
}

// heardOnly are the lines of lines that are not the uploader's (site), copied, and where each is among lines.
func heardOnly(lines []core.Segment, site []bool) ([]core.Segment, []int) {
	var out []core.Segment
	var at []int
	for i, l := range lines {
		if i >= len(site) || !site[i] {
			out, at = append(out, l), append(at, i)
		}
	}
	return out, at
}

// heardOnlyOf are the lines of lines at at.
func heardOnlyOf(lines []core.Segment, at []int) []core.Segment {
	out := make([]core.Segment, len(at))
	for k, i := range at {
		out[k] = lines[i]
	}
	return out
}

// siteState is what the making knows of the subtitles a link's site carries (core.SubtitlesPlatform).
type siteState int

const (
	// siteUnasked: not fetched yet, as the language they are to be in is not known yet.
	siteUnasked siteState = iota
	siteFetching
	// siteUndecided: in hand, with too few of their lines heard yet to tell whether they say what is said (siteCheck).
	siteUndecided
	// siteTaken: they say what is said, and each cell heard takes them where they match it (siteCell).
	siteTaken
	// siteNone: the film is heard alone, as a job that does not take them, a site that has none, or subtitles that do not match the speech.
	siteNone
)

// siteSource is the Source of the revisions that hold the uploader's lines, and the Work of the record that a cell took them (siteCell).
const siteSource = "site"

// siteChecked is how many of the site's lines with words are checked against the speech before the film decides whether it takes them: enough that a few short words that happen to match do not decide it, as matchPlatform decides by every line of the film.
const siteChecked = 20

// fetchSite fetches the site's subtitles in language, the code of the language the speech is heard in, beside the making (siteCh).
func (m *making) fetchSite(language string) {
	m.siteState = siteFetching
	m.siteCh = make(chan []core.Segment, 1)
	fetcher, source, ctx := m.p.(PlatformSubtitler), m.job.Source, m.ctx
	siteCh := m.siteCh
	m.spawn(func() {
		subtitles, err := fetcher.PlatformSubtitles(ctx, source, language)
		if err != nil {
			subtitles = nil
		}
		siteCh <- subtitles
	})
}

// siteCame takes in the site's subtitles once fetched: none, and the film is heard alone; else the cells heard so far decide whether it takes them, if they can yet.
func (m *making) siteCame(gen string, plan track.Making, subtitles []core.Segment) {
	m.siteCh = nil
	if len(subtitles) == 0 {
		m.siteState = siteNone
		return
	}
	m.site, m.siteState = subtitles, siteUndecided
	// A film that took them before, as one stopped and run again, takes them still: the lines they replaced are gone.
	for _, e := range m.doc.Events {
		if e.Kind == track.KindUnit && e.Gen == gen && e.Source == siteSource {
			m.siteState = siteTaken
		}
	}
	m.siteHeard(gen, plan)
}

// siteHeard decides, once enough of the site's lines are heard (siteChecked) or the whole film is, whether the film takes them: when at least half of those checked match the speech, as matchPlatform decides; and each cell heard of a film that takes them takes them where they match (siteCell).
func (m *making) siteHeard(gen string, plan track.Making) {
	if m.siteState == siteUndecided {
		heard := m.heardCells(gen, plan)
		var subtitles []core.Segment
		for _, s := range m.site {
			if heard[int((s.Start+s.End)/2/track.Cell)] {
				subtitles = append(subtitles, s)
			}
		}
		_, _, checked, hits := platformCheck(subtitles, m.heardLines(gen, heard))
		// Every cell heard, or given up, is as much as the film will tell.
		if p := m.doc.Plan(plan); checked < siteChecked && len(p.Hear) > 0 {
			return
		}
		m.siteState = siteNone
		if checked > 0 && hits*2 >= checked {
			m.siteState = siteTaken
		}
	}
	if m.siteState != siteTaken {
		return
	}
	taken := map[int]bool{}
	for _, e := range m.doc.Events {
		if e.Kind == track.KindUnit && e.Gen == gen && e.Source == siteSource {
			taken[int(e.Start/track.Cell.Milliseconds())] = true
		}
	}
	for c := range m.heardCells(gen, plan) {
		if !taken[c] {
			m.siteCell(gen, plan, c)
		}
	}
}

// heardCells are the cells of gen heard as plan hears them.
func (m *making) heardCells(gen string, plan track.Making) map[int]bool {
	out := map[int]bool{}
	for _, e := range m.doc.Events {
		if e.Kind == track.KindUnit && e.Gen == gen && track.Work(e.Source) == track.WorkHear && e.Key == plan.Hearing {
			out[int(e.Start/track.Cell.Milliseconds())] = true
		}
	}
	return out
}

// heardLines are the lines of gen in cells, as they were heard.
func (m *making) heardLines(gen string, cells map[int]bool) []core.Segment {
	var out []core.Segment
	for _, l := range m.siteHeardLines(gen, cells) {
		out = append(out, l.seg)
	}
	return out
}

type heardLine struct {
	id  string
	seg core.Segment
}

// siteHeardLines are the lines of gen in cells that were heard, not the uploader's, with their text as heard.
func (m *making) siteHeardLines(gen string, cells map[int]bool) []heardLine {
	heard := map[string]string{}
	for _, e := range m.doc.Events {
		if e.Kind == track.KindRev && e.Side == track.Original && e.Layer == track.LayerHeard {
			heard[e.Line] = e.Text
		}
	}
	var out []heardLine
	for _, l := range m.doc.Lines(gen) {
		if cells[int((l.Start+l.End)/2/track.Cell)] && l.Original.Source != siteSource {
			out = append(out, heardLine{id: l.ID, seg: core.Segment{Start: l.Start, End: l.End, Text: heard[l.ID], Language: l.Language}})
		}
	}
	return out
}

// siteCell makes cell c of gen take the site's lines where they match what was heard there (platformMerge), the cells on either side looked at too, as a line heard often spans two of the site's: the lines heard there are replaced by the lines the merge keeps whose middle is in the cell, the uploader's revisions marked siteSource, and a record that the cell took them counts the site's lines with words that lines heard replaced (Count), which the job's LocalLines adds up (siteCounts).
func (m *making) siteCell(gen string, plan track.Making, c int) {
	in := func(s core.Segment, cells ...int) bool {
		cell := int((s.Start + s.End) / 2 / track.Cell)
		return slices.Contains(cells, cell)
	}
	var subtitles []core.Segment
	for _, s := range m.site {
		if in(s, c-1, c, c+1) {
			subtitles = append(subtitles, s)
		}
	}
	around := map[int]bool{}
	heardCells := m.heardCells(gen, plan)
	for _, n := range []int{c - 1, c, c + 1} {
		around[n] = heardCells[n]
	}
	near := m.siteHeardLines(gen, around)
	var heard []core.Segment
	for _, l := range near {
		heard = append(heard, l.seg)
	}
	matched, words, _, _ := platformCheck(subtitles, heard)
	merged, site, _ := platformMerge(subtitles, heard, matched, words)
	var events []track.Event
	for _, l := range m.doc.Lines(gen) {
		if in(core.Segment{Start: l.Start, End: l.End}, c) {
			events = append(events, track.Event{Kind: track.KindGone, Line: l.ID})
		}
	}
	local := 0
	for i, s := range subtitles {
		if in(s, c) && words[i] && !slices.ContainsFunc(merged, func(m core.Segment) bool { return m == s }) {
			local++
		}
	}
	for i, s := range merged {
		if !in(s, c) {
			continue
		}
		source := makeSource
		if site[i] {
			source = siteSource
		}
		id := track.NewID()
		events = append(events,
			track.Event{Kind: track.KindLine, Gen: gen, Line: id, Start: s.Start.Milliseconds(), End: s.End.Milliseconds(), Language: s.Language},
			track.Event{Kind: track.KindRev, Line: id, Side: track.Original, Layer: track.LayerHeard, Text: s.Text, Source: source},
		)
	}
	made := track.Unit{Work: siteSource, Gen: gen, Cell: c}.Made()
	made.Count = local
	_ = m.append(append(events, made)...)
}

// siteCounts are whether gen holds the uploader's lines and how many of the site's lines with words the speech replaced, as the job keeps them (core.Job.PlatformSubtitles, core.Job.LocalLines).
func (m *making) siteCounts(gen string) (bool, int) {
	taken, local := false, 0
	for _, e := range m.doc.Events {
		if e.Kind == track.KindUnit && e.Gen == gen && e.Source == siteSource {
			local += e.Count
		}
	}
	for _, l := range m.doc.Lines(gen) {
		taken = taken || l.Original.Source == siteSource
	}
	return taken, local
}

// translateAgain translates job's film again (core.RedoTranslation), every line of it, into language, a part at a time nearest where it is watched first, as Make makes a film: its lines as the film shows them, its files taken in first, are copied into a generation of their own (copyGeneration), which the film shows once it is done, so one that fails or is stopped leaves the film as it was. It neither downloads nor hears the film, so it checks only what translating needs, and a film whose lines are gone fails with ErrNoTranscript.
func translateAgain(ctx context.Context, p Pipeline, job *core.Job, language, device string, watch Watcher, report func(core.Job)) core.Job {
	failed := func(step Stage, err error) core.Job {
		job.Err, job.Stage, job.Progress = failedAt(step, err), core.StageFailed, core.Progress{}
		report(*job)
		return *job
	}
	if tc, ok := p.(TranslateChecker); ok {
		if err := tc.CheckTranslate(); err != nil {
			return failed(StageCheck, err)
		}
	}
	if device == "" {
		return failed(StageCheck, track.ErrDevice)
	}
	base := job.FileBase()
	doc, err := track.Read(base)
	if err == nil && doc.Newer {
		err = track.ErrNewer
	}
	if err != nil {
		return failed(StageTranslate, err)
	}
	// A film whose document holds no line is read from its files, which need the transcript: the bilingual subtitles alone cannot tell a translation from an original line of two rows.
	transcript := TranscriptOf(base)
	if len(doc.View()) == 0 && !fileExists(transcript) {
		return failed(StageTranslate, ErrNoTranscript)
	}
	if events, err := trackFiles(doc, job.SubtitlePath, transcript); err != nil {
		return failed(StageTranslate, err)
	} else if len(events) > 0 {
		written, err := track.Append(base, device, events...)
		doc.Events = append(doc.Events, written...)
		if err != nil {
			return failed(StageExport, err)
		}
	}
	lines := doc.View()
	if len(lines) == 0 {
		return failed(StageTranslate, ErrNoTranscript)
	}
	if watch == nil {
		watch = From(job.ResumeAt)
	}
	m := &making{ctx: ctx, p: p, job: job, video: job.VideoPath, base: base, hearFrom: job.VideoPath, redo: true, copied: true, siteState: siteNone, reference: referenceKept, device: device, doc: doc, report: report}
	// The film is as long as its lines reach: the line that ends last, which need not be the one that starts last.
	var length time.Duration
	for _, l := range lines {
		length = max(length, l.End)
	}
	return m.run(length, language, watch)
}

// fillMissing translates the lines of job's film that the film shows without a translation (core.RedoMissing) into language, a batch at a time nearest where watch says the film is watched first (nextBatch), with the lines said before each, and their translations, as context, and keeps the rest as they are. It writes each batch into the lines the film shows and out beside the video as it is translated, as filling in what is missing cannot make the film worse: a batch that fails is left untranslated and the batches after it are translated, until maxFailedBatches fail in a row or the service refuses one as it would every one, as a key or an account out of credit; one that fails or is stopped keeps the lines it filled, and job.Untranslated says how many are left. It neither downloads nor hears the film. A film whose subtitles were edited outside Kando so they no longer match its transcript line for line fails with ErrSubtitlesChanged, sending nothing, as which lines are missing cannot be told; one whose bilingual subtitles are gone has every line its document does not translate translated.
func fillMissing(ctx context.Context, p Pipeline, job *core.Job, language, device string, watch Watcher, report func(core.Job)) core.Job {
	failed := func(step Stage, err error) core.Job {
		job.Err, job.Stage, job.Progress = failedAt(step, err), core.StageFailed, core.Progress{}
		report(*job)
		return *job
	}
	if job.Redo == core.RedoGaps {
		if err := p.Check(); err != nil {
			return failed(StageCheck, err)
		}
	}
	// A film in its own language has the lines it is missing heard, and none translated.
	if tc, ok := p.(TranslateChecker); ok && !(job.Redo == core.RedoGaps && job.SameLanguage) {
		if err := tc.CheckTranslate(); err != nil {
			return failed(StageCheck, err)
		}
	}
	if device == "" {
		return failed(StageCheck, track.ErrDevice)
	}
	// video is what the film's files are named after (core.Job.FileBase): this neither reads nor hears the video.
	video := job.FileBase()
	doc, err := track.Read(video)
	if err == nil && doc.Newer {
		err = track.ErrNewer
	}
	if err != nil {
		return failed(StageTranslate, err)
	}
	transcript := TranscriptOf(video)
	subtitles := job.SubtitlePath
	if !fileExists(subtitles) {
		// The bilingual subtitles are gone: the film is its transcript, untranslated, unless its document has its lines.
		subtitles = transcript
	}
	events, err := trackFiles(doc, subtitles, transcript)
	if err != nil {
		return failed(StageTranslate, err)
	}
	if len(events) > 0 {
		// The files hold what the document did not write: they are taken in only when they still match the transcript line for line.
		if _, _, err := readExported(video, subtitles != transcript); err != nil {
			return failed(StageTranslate, err)
		}
		written, err := track.Append(video, device, events...)
		doc.Events = append(doc.Events, written...)
		if err != nil {
			return failed(StageExport, err)
		}
	}
	gen := doc.Shown()
	lines := doc.Lines(gen)
	if len(lines) == 0 {
		return failed(StageTranslate, ErrNoTranscript)
	}
	if job.Redo == core.RedoGaps {
		if doc, err = fillGaps(ctx, p, job, doc, gen, device, watch, report); err != nil {
			return failed(StageTranscribe, err)
		}
		lines = doc.Lines(gen)
	}
	job.Stage, job.Progress = core.StageTranslating, core.Progress{}
	report(*job)
	same := core.SameLanguage(job.SpokenLanguage, language, track.Originals(lines))
	var missing []int
	for i, l := range lines {
		if owesTranslation(l, same) {
			missing = append(missing, i)
		}
	}
	bilingual := BilingualPath(video)
	project := func() error {
		files, err := projectTrack(doc, doc.Lines(gen), transcript, bilingual)
		if err != nil {
			return err
		}
		written, err := track.Append(video, device, files...)
		doc.Events = append(doc.Events, written...)
		return err
	}
	left := len(missing)
	started := time.Now()
	// failedRun is how many batches in a row failed, and lastErr why the last of them did: a batch that fails is left untranslated and the batches after it go on, as one batch failing is more often its reply than the service, until maxFailedBatches fail in a row.
	failedRun := 0
	var lastErr error
	// untried is the missing lines not sent yet. A line is sent once: a batch that failed, or a reply that left a line of it empty, is not sent again, as the next batch is taken from what is left.
	untried := slices.Clone(missing)
	if same && job.Redo == core.RedoGaps {
		// It asked for the lines the film left out, whose translations a film in its own language has none of: those left before stay for 补译未译的句子.
		untried = nil
	}
	// filled is the translations this run wrote, by line: they go as context with the batches after, as they translate the lines as they read now, though a line taken in from a file holds its original at a layer above a draft (earlierOfLine).
	filled := map[int]string{}
	for len(untried) > 0 {
		from := nextBatch(lines, untried, watch.Playhead())
		batch := slices.Clone(untried[from:min(from+DefaultBatchSize, len(untried))])
		asked := ctx
		if same {
			// The lines of one language at a time, which a translation source of its own is told (SpeechLanguageOf).
			in := lines[batch[0]].Language
			if n := slices.IndexFunc(batch, func(i int) bool { return lines[i].Language != in }); n > 0 {
				batch = batch[:n]
			}
			asked = withSpeechLanguage(ctx, in)
		}
		untried = slices.Delete(untried, from, from+len(batch))
		segments := make([]core.Segment, len(batch))
		for k, i := range batch {
			segments[k] = core.Segment{Start: lines[i].Start, End: lines[i].End, Text: lines[i].Original.Text}
		}
		var earlier []Earlier
		for i := max(batch[0]-draftContext, 0); i < batch[0]; i++ {
			e := earlierOfLine(lines[i])
			if text, ok := filled[i]; ok {
				e.Translation = text
			}
			earlier = append(earlier, e)
		}
		translated, err := p.Translate(WithApart(WithTitle(WithEarlier(asked, earlier), filmTitle(*job)), skips(batch)), segments, language)
		var partial *UntranslatedError
		if errors.As(err, &partial) && len(translated) == len(segments) {
			err = nil
		}
		if err == nil && len(translated) != len(segments) {
			err = fmt.Errorf("%d translated lines for %d untranslated lines", len(translated), len(segments))
		}
		if err != nil {
			if ctx.Err() != nil || refusedUnsent(err) || !skippableBatch(err) || failedRun+1 >= maxFailedBatches {
				return failed(StageTranslate, err)
			}
			logf(withLogSpan(ctx, segments), "fill missing: batch left untranslated: %v", err)
			failedRun, lastErr = failedRun+1, err
			continue
		}
		failedRun = 0
		var revs []track.Event
		for k, i := range batch {
			text := strings.TrimSpace(translated[k].Text)
			if text == "" {
				continue
			}
			// A line taken in from a file may hold an empty translation at the final layer, which a draft would not show over.
			revs = append(revs, track.Event{Kind: track.KindRev, Line: lines[i].ID, Side: track.Translation, Layer: max(lines[i].Translation.Layer, track.LayerDraft), Text: text, Source: makeSource})
			filled[i] = text
			left--
		}
		written, err := track.Append(video, device, revs...)
		doc.Events = append(doc.Events, written...)
		if err == nil {
			err = project()
		}
		if err != nil {
			return failed(StageExport, err)
		}
		job.Untranslated = left
		progress := core.Fraction(float64(len(missing)-len(untried)) / float64(len(missing)))
		progress.Started = started
		job.Progress = progress
		report(*job)
	}
	if left > 0 {
		now := doc.Lines(gen)
		logf(ctx, "fill missing: %d of %d untranslated lines are still untranslated%s: %s", left, len(missing), because(lastErr), gapsText(track.Originals(now), func(i int) bool { return owesTranslation(now[i], same) }))
	}
	// Lines left only by batches that failed, every one of them, are a translation that failed.
	if lastErr != nil && left == len(missing) {
		return failed(StageTranslate, lastErr)
	}
	if len(missing) == 0 || job.Redo == core.RedoGaps {
		if err := project(); err != nil {
			return failed(StageExport, err)
		}
	}
	if err := translateChapters(ctx, p, video, language, same); err != nil {
		return failed(StageTranslate, err)
	}
	job.SubtitlePath, job.SameLanguage = bilingual, same
	job.GapsHeard = job.GapsHeard || job.Redo == core.RedoGaps
	job.CompletedAt = time.Now()
	job.Language, job.Untranslated, job.TranslationErr, job.TranslationSource = language, left, "", ""
	job.Redo, job.RedoLanguage, job.RedoGen = "", "", ""
	job.Stage, job.Progress = core.StageComplete, core.Progress{}
	report(*job)
	return *job
}

// nextBatch is where in untried, the missing lines of lines not sent yet in the film's order, the next batch of them begins: at the first one not over by playhead, the line on screen among them, so the lines about to be watched are translated first, as Make makes a film; with none left after it, at the film's start, before the playhead.
func nextBatch(lines []track.Line, untried []int, playhead time.Duration) int {
	if at := slices.IndexFunc(untried, func(i int) bool { return lines[i].End > playhead }); at >= 0 {
		return at
	}
	return 0
}

// copyHearing is how the cells of a film translated again are heard (track.Making.Hearing): not at all, their lines copied from the film as it shows them.
const copyHearing = "copy"

// copyGeneration is the generation a film translated again makes, of length: the one an earlier run began from the lines the film shows now and did not finish, unless it gave up a part of the film, as a redo that does fails for it (run) and would fail again at once without sending anything, or a new one holding a copy of each of them, as it reads, heard already in every cell, so only their translation and the final proofread are left to make.
func (m *making) copyGeneration(length time.Duration) (string, error) {
	from := m.doc.Shown()
	key := copyHearing + " " + from
	for _, e := range m.doc.Events {
		if e.Kind == track.KindGen && e.Source == makeSource && e.Key == key && !m.doc.Done(e.Gen) && m.mayResume(e) && !m.doc.GivenUp(e.Gen, track.WorkDraft, track.WorkForeign) {
			return e.Gen, nil
		}
	}
	gen := track.NewID()
	events := []track.Event{{Kind: track.KindGen, Gen: gen, Source: makeSource, Key: key}}
	for _, l := range m.doc.Lines(from) {
		id := track.NewID()
		events = append(events,
			track.Event{Kind: track.KindLine, Gen: gen, Line: id, Start: l.Start.Milliseconds(), End: l.End.Milliseconds(), Language: l.Language},
			track.Event{Kind: track.KindRev, Line: id, Side: track.Original, Layer: track.LayerHeard, Text: l.Original.Text, Source: copyHearing},
		)
	}
	for c := 0; time.Duration(c)*track.Cell < length; c++ {
		events = append(events, track.Unit{Work: track.WorkHear, Gen: gen, Cell: c, Key: copyHearing}.Made())
	}
	return gen, m.append(events...)
}

// mayResume reports whether the making may go on with gen, a generation begun and not done: one this device began, or one another device began whose log has had no record for track.Lease, so two computers sharing a library do not make one generation at once, each writing its own lines into it.
func (m *making) mayResume(gen track.Event) bool {
	return gen.Device == m.device || m.doc.Idle(gen.Device, track.Now())
}

// heardIn is how generation gen's cells were heard, as their records name it (track.Making.Hearing): the language, or "auto" for a film whose language the speech recognition did not say, followed by speechHearing when only their speech was heard; "" when no cell is heard yet.
func (m *making) heardIn(gen string) string {
	hearing := ""
	for _, e := range m.doc.Events {
		if e.Kind == track.KindUnit && e.Gen == gen && track.Work(e.Source) == track.WorkHear {
			hearing = e.Key
		}
	}
	return hearing
}

// makeSource is the Source of what Make writes.
const makeSource = "make"

// append writes events to the device's log and keeps them in the document.
func (m *making) append(events ...track.Event) error {
	written, err := track.Append(m.base, m.device, events...)
	m.doc.Events = append(m.doc.Events, written...)
	if err != nil && m.writeErr == nil {
		m.writeErr = err
	}
	return err
}

// hear hears cells, a run of consecutive cells, handing each on with its lines once a line past it is heard, or the run ends, then how the run ended.
func (m *making) hear(ctx context.Context, cells []int, heardCh chan<- heardCell, doneCh chan<- hearDone) {
	first, last := cells[0], cells[len(cells)-1]
	from := time.Duration(first) * track.Cell
	to := time.Duration(last+1) * track.Cell
	buffers := map[int][]core.Segment{}
	// before and after are the lines heard in the sound before and after the run's cells; late are lines heard in a cell already handed on, which go with the next cell handed on.
	var before, after, late []core.Segment
	next := first
	heard := false
	send := func(upTo int) {
		for ; next <= last && next < upTo; next++ {
			c := heardCell{cell: next, lines: buffers[next], edges: late}
			late = nil
			if next == first {
				c.edges = append(c.edges, before...)
			}
			if next == last {
				c.edges = append(c.edges, after...)
			}
			select {
			case heardCh <- c:
			case <-ctx.Done():
				return
			}
		}
	}
	language, err := m.p.Hear(ctx, m.hearFrom, max(from-runPad, 0), to+runPad, func(s core.Segment) {
		// A line heard, wherever it is, says the speech recognition runs: a run that fails after it fails a cell, not every run.
		heard = true
		mid := (s.Start + s.End) / 2
		switch {
		case mid < from:
			before = append(before, s)
			return
		case mid >= to:
			after = append(after, s)
			return
		}
		cell := int(mid / track.Cell)
		if cell < next {
			// A line heard after a line of a later cell, as the speech recognition may place one a little out of order, belongs to a cell handed on already: it goes with the next one as an edge, kept where that cell has no line of its own over it (commitHeard).
			late = append(late, s)
			return
		}
		buffers[cell] = append(buffers[cell], s)
		// Lines come in the order they are said: a line in this cell means every cell before it is heard whole.
		send(cell)
	})
	if err == nil {
		send(last + 1)
	}
	doneCh <- hearDone{language: language, err: err, heard: heard}
}

// commitHeard writes a cell's lines, then that it is heard, at once, so a run stopped never leaves part of a cell. With them go the lines the run heard beside its cells (heardCell.edges) that no run has: a line said across two cells can be placed in one by one run and in the other by the next, as each hears it cut differently, and kept by neither. One whose cell is heard and that shows over no line heard there for at least half its time is kept; one whose cell is not heard yet waits for the run that hears it (making.waiting), and is kept with that cell's lines the same way, as that run may hear it as part of the line before, placed in the cell before.
func (m *making) commitHeard(gen, hearing string, c heardCell) {
	var events []track.Event
	// A cell heard again another way, as in another language, holds the lines it is heard as now in place of those it was heard as before.
	for _, l := range m.doc.Lines(gen) {
		if int((l.Start+l.End)/2/track.Cell) == c.cell {
			events = append(events, track.Event{Kind: track.KindGone, Line: l.ID})
		}
	}
	lines := c.lines
	edges := c.edges
	waiting := m.waiting[:0]
	for _, w := range m.waiting {
		switch {
		case w.gen != gen || w.hearing != hearing:
		case int((w.line.Start+w.line.End)/2/track.Cell) == c.cell:
			edges = append(edges, w.line)
		default:
			waiting = append(waiting, w)
		}
	}
	m.waiting = waiting
	if len(edges) > 0 {
		// The lines kept: those of the other cells, and those this cell is heard as now.
		var have []track.Line
		for _, l := range m.doc.Lines(gen) {
			if int((l.Start+l.End)/2/track.Cell) != c.cell {
				have = append(have, l)
			}
		}
		for _, s := range c.lines {
			have = append(have, track.Line{Start: s.Start, End: s.End})
		}
		for _, s := range edges {
			cell := int((s.Start + s.End) / 2 / track.Cell)
			switch {
			case cell != c.cell && !m.heard(gen, hearing, cell):
				m.waiting = append(m.waiting, waitingLine{gen: gen, hearing: hearing, line: s})
			case !overlapsAny(s, have):
				lines = append(lines, s)
				have = append(have, track.Line{Start: s.Start, End: s.End})
			}
		}
	}
	for _, s := range lines {
		id := track.NewID()
		events = append(events,
			track.Event{Kind: track.KindLine, Gen: gen, Line: id, Start: s.Start.Milliseconds(), End: s.End.Milliseconds(), Language: s.Language},
			track.Event{Kind: track.KindRev, Line: id, Side: track.Original, Layer: track.LayerHeard, Text: s.Text, Source: makeSource},
		)
	}
	events = append(events, track.Unit{Work: track.WorkHear, Gen: gen, Cell: c.cell, Key: hearing}.Made())
	_ = m.append(events...)
}

// heard reports whether cell of generation gen is heard, as hearing hears it.
func (m *making) heard(gen, hearing string, cell int) bool {
	want := track.Unit{Work: track.WorkHear, Gen: gen, Cell: cell, Key: hearing}.Made()
	for _, e := range m.doc.Events {
		if e.Kind == track.KindUnit && e.Source == want.Source && e.Gen == gen && e.Start == want.Start && e.Key == hearing {
			return true
		}
	}
	return false
}

// overlapsAny reports whether s shows with one of lines for at least half of the shorter of the two: the same line, heard by another run.
func overlapsAny(s core.Segment, lines []track.Line) bool {
	for _, l := range lines {
		overlap := min(s.End, l.End) - max(s.Start, l.Start)
		if overlap > 0 && 2*overlap >= min(s.End-s.Start, l.End-l.Start) {
			return true
		}
	}
	return false
}

// firstUnheard is the first of cells not heard yet, the one a run that failed was hearing.
func (m *making) firstUnheard(gen, hearing string, cells []int) int {
	p := m.doc.Plan(track.Making{Gen: gen, Length: time.Duration(cells[len(cells)-1]+1) * track.Cell, Hearing: hearing})
	for _, c := range cells {
		for _, u := range p.Hear {
			if u.Cell == c {
				return c
			}
		}
	}
	return cells[0]
}

// draftInput is what a draft makes: the cells it drafts (none for a redraft), its lines by id as they read now, the lines said before them, and the film's terms.
type draftInput struct {
	units []track.Unit
	ids   []string
	lines []core.Segment
	// earlier are the lines said before them, with their translations as the film shows them (WithEarlier).
	earlier []Earlier
	// apart says other lines of the film are said between them (WithApart).
	apart bool
	terms []Fix
	// site says, line for line, which lines are the uploader's (siteSource), which neither terms nor the proofreading change.
	site []bool
	// redraft is a draft of lines drafted before a term was found in them: they take the term and are translated again, not proofread again.
	redraft bool
	// title names the film for the proofreading, read before the draft starts, as the making goes on changing the job beside it.
	title string
	// final is the final proofread of a block (its one unit), its lines' translations as they are now in translations.
	final        bool
	translations []core.Segment
}

// refusedUnsent reports whether err is a request Kando refused itself before sending it, which every request is until the user changes a setting: offline mode for a service off this computer (ErrOffline), or the monthly limit of tokens reached (ErrMonthlyCap).
func refusedUnsent(err error) bool {
	return errors.Is(err, ErrOffline) || errors.Is(err, ErrMonthlyCap)
}

// refusesAccount reports whether err is the AI service refusing the account rather than the request: a key it rejects, or an account out of credit (TranslateAuth, TranslateQuota), which fails whatever is sent.
func refusesAccount(err error) bool {
	kind := ClassifyTranslate(err.Error())
	return kind == TranslateAuth || kind == TranslateQuota
}

// failingLast is units, the work of one kind the plan needs, with those failing one after another (making.run) moved after the others, so the next to send is one not failing while there is one.
func failingLast(units []track.Unit, failing map[track.Unit]bool) []track.Unit {
	out := slices.Clone(units)
	slices.SortStableFunc(out, func(a, b track.Unit) int {
		switch {
		case failing[a] == failing[b]:
			return 0
		case failing[b]:
			return -1
		}
		return 1
	})
	return out
}

// draftGroup is the cells the next draft makes, from the plan's cells needing one, and whether to make it now: the first alone while it is near the playhead, so its lines come at once; past that, as many of the cells after it as fit in a batch, so a draft far from where the film is watched sends the lines before it once for a batch rather than for every cell. A batch that is not full waits while the cell after it is still to be heard, as the run hearing it hands it on soon.
func (m *making) draftGroup(gen string, p track.Plan, playhead time.Duration) ([]track.Unit, bool) {
	needed := p.Draft
	group := needed[:1]
	start, end := needed[0].Span()
	if end > playhead-track.Behind && start < playhead+track.Ahead {
		return group, true
	}
	count := map[int]int{}
	inGap := m.gapLineIDs()
	for _, l := range m.doc.Lines(gen) {
		if inGap[l.ID] != (needed[0].Work == track.WorkGapDraft) || needed[0].Work == track.WorkForeign && l.Language == "" {
			continue
		}
		count[int((l.Start+l.End)/2/track.Cell)]++
	}
	lines := count[needed[0].Cell]
	for _, u := range needed[1:] {
		if u.Work != needed[0].Work || u.Cell != group[len(group)-1].Cell+1 {
			break
		}
		if lines+count[u.Cell] > DefaultBatchSize {
			return group, true
		}
		lines += count[u.Cell]
		group = needed[:len(group)+1]
	}
	next := group[len(group)-1].Cell + 1
	for _, u := range p.Hear {
		if u.Cell == next {
			return group, false
		}
	}
	return group, true
}

// draftOf is what the draft of units makes, read from the document by the making's own goroutine, so the draft running beside it never reads the document while the making writes it.
func (m *making) draftOf(gen string, units []track.Unit) draftInput {
	start, _ := units[0].Span()
	_, end := units[len(units)-1].Span()
	in := draftInput{units: units, terms: m.terms(gen), title: filmTitle(*m.job)}
	inGap, gaps, foreign := m.gapLineIDs(), units[0].Work == track.WorkGapDraft, units[0].Work == track.WorkForeign
	between := false
	for _, l := range m.doc.Lines(gen) {
		mid := (l.Start + l.End) / 2
		switch {
		case mid < start, mid < end && len(in.ids) == 0 && (gaps && !inGap[l.ID] || foreign && l.Language == ""):
			// The lines of the cell before the first one heard in a gap, or said in another language, are said before it too.
			in.earlier = append(in.earlier, earlierOfLine(l))
		case mid < end && inGap[l.ID] == gaps && (!foreign || l.Language != ""):
			in.ids = append(in.ids, l.ID)
			in.lines = append(in.lines, core.Segment{Start: l.Start, End: l.End, Text: l.Original.Text, Language: l.Language})
			in.site = append(in.site, l.Original.Source == siteSource)
			in.apart = in.apart || between
		case mid < end && len(in.ids) > 0:
			between = true
		}
	}
	in.earlier = in.earlier[max(len(in.earlier)-draftContext, 0):]
	return in
}

// earlierOfLine is l as a line said before those a translation is given (Earlier): its original, and its translation unless the original was rewritten above it since, as by an editor outside Kando, which leaves the translation of what the line said before.
func earlierOfLine(l track.Line) Earlier {
	e := Earlier{Line: l.Original.Text}
	if l.Translation.Layer >= l.Original.Layer {
		e.Translation = strings.TrimSpace(l.Translation.Text)
	}
	return e
}

// terms are the film's terms as the proofreading makes them.
func (m *making) terms(gen string) []Fix {
	var out []Fix
	for _, t := range m.doc.Terms(gen) {
		out = append(out, Fix{From: t.From, To: t.To})
	}
	return out
}

// draft makes a draft of in's lines in language: the film's terms put in them, then, for lines not drafted before, what the speech recognition misheard corrected by the proofreading, then each translated with the lines said before as context. A draft in no language (track.Making.Proofread) is the proofreading alone, which fails when the proofreading does, even in part, so its cells are proofread again rather than kept as heard; a draft that translates goes on with what the proofreading corrected, the lines as heard where it failed.
func (m *making) draft(ctx context.Context, in draftInput, language string, out chan<- drafted) {
	lines := slices.Clone(in.lines)
	// The uploader's lines (in.site) are taken as they are written: only the lines heard take the terms and are proofread.
	heard, at := heardOnly(lines, in.site)
	ApplyRecurring(heard, in.terms)
	var fixes []Fix
	if pr, ok := m.p.(Proofreader); ok && chats(m.p) && !in.redraft && !m.copied && len(heard) > 0 {
		var fixed []core.Segment
		err := m.patiently(ctx, func() (err error) {
			fixed, err = pr.Proofread(ctx, heard, in.title)
			return err
		})
		var partly *UnproofreadError
		if err == nil && len(fixed) != len(heard) {
			err = fmt.Errorf("%d proofread lines for %d lines", len(fixed), len(heard))
		}
		switch {
		case ctx.Err() != nil:
			out <- drafted{in: in, language: language, err: ctx.Err()}
			return
		case language == "" && err != nil:
			out <- drafted{in: in, language: language, err: err}
			return
		case err == nil, errors.As(err, &partly) && len(fixed) == len(heard):
			heard = fixed
		}
		if err != nil {
			logf(withLogSpan(ctx, in.lines), "draft: proofreading failed, its translation goes on with the lines it left as heard: %v", err)
		}
		fixes = ObservedFixes(heardOnlyOf(in.lines, at), heard)
	}
	for k, i := range at {
		lines[i] = heard[k]
	}
	if language == "" {
		out <- drafted{in: in, language: language, original: lines, translated: make([]core.Segment, len(lines)), fixes: fixes}
		return
	}
	var translated []core.Segment
	err := m.patiently(ctx, func() (err error) {
		translated, err = m.p.Translate(WithApart(WithTitle(WithEarlier(ctx, in.earlier), in.title), in.apart), lines, language)
		return err
	})
	var partial *UntranslatedError
	if errors.As(err, &partial) && len(translated) == len(lines) {
		m.translateLeft(ctx, in, lines, translated, language)
		err = nil
	} else if err == nil && len(translated) == len(lines) {
		if gaps := gapsText(lines, func(i int) bool { return untranslatedLine(lines[i], translated[i]) }); gaps != "" {
			logf(withLogSpan(ctx, in.lines), "draft: the translation left lines empty without an error (%s)", gaps)
		}
	}
	if err == nil && len(translated) != len(lines) {
		err = fmt.Errorf("%d translated lines for %d lines", len(translated), len(lines))
	}
	out <- drafted{in: in, language: language, original: lines, translated: translated, fixes: fixes, err: err}
}

// draftForeign translates in's lines, each said in another language than the film's (track.WorkForeign), into language: those of one language at a time, which a translation source of its own is told (SpeechLanguageOf). Their originals are as their cell's draft left them.
func (m *making) draftForeign(ctx context.Context, in draftInput, language string, out chan<- drafted) {
	translated := make([]core.Segment, len(in.lines))
	d := drafted{in: in, language: language, original: in.lines, translated: translated}
	asked := map[string]bool{}
	for _, l := range in.lines {
		if asked[l.Language] {
			continue
		}
		asked[l.Language] = true
		var at []int
		var lines []core.Segment
		for i, s := range in.lines {
			if s.Language == l.Language {
				at, lines = append(at, i), append(lines, s)
			}
		}
		var got []core.Segment
		if d.err = m.patiently(ctx, func() (err error) {
			said := withSpeechLanguage(ctx, l.Language)
			got, err = m.p.Translate(WithApart(WithTitle(WithEarlier(said, in.earlier), in.title), in.apart || skips(at)), lines, language)
			return err
		}); d.err != nil {
			var partial *UntranslatedError
			if !errors.As(d.err, &partial) || len(got) != len(lines) {
				break
			}
			// The lines a batch of them left are counted as untranslated, which the user can translate (core.RedoMissing).
			d.err = nil
		}
		if len(got) != len(lines) {
			d.err = fmt.Errorf("%d translated lines for %d lines", len(got), len(lines))
			break
		}
		for k, i := range at {
			translated[i] = got[k]
		}
	}
	out <- d
}

// owesTranslation reports whether l has no translation where it is to have one: in a film heard in the language its subtitles are for (same), only a line said in another is to.
func owesTranslation(l track.Line, same bool) bool {
	return strings.TrimSpace(l.Translation.Text) == "" && (!same || l.Language != "")
}

// untranslatedLine reports whether translation, of line, is empty where line is not.
func untranslatedLine(line, translation core.Segment) bool {
	return strings.TrimSpace(translation.Text) == "" && strings.TrimSpace(line.Text) != ""
}

// translateLeft translates again, once, the lines of a draft its translation left untranslated, translated (a batch of them failed after its retries, UntranslatedError), with the lines of the draft before the first of them and their translations as context, as one batch failing alone is more often the reply than the service; what it translates goes into translated. Lines it leaves untranslated again stay so: the draft is made with them, as the user can translate the lines left (core.RedoMissing).
func (m *making) translateLeft(ctx context.Context, in draftInput, lines, translated []core.Segment, language string) {
	var left []int
	for i := range translated {
		if strings.TrimSpace(translated[i].Text) == "" {
			left = append(left, i)
		}
	}
	if len(left) == 0 {
		return
	}
	earlier := slices.Clone(in.earlier)
	for i := range left[0] {
		earlier = append(earlier, Earlier{Line: lines[i].Text, Translation: strings.TrimSpace(translated[i].Text)})
	}
	segments := make([]core.Segment, len(left))
	for k, i := range left {
		segments[k] = lines[i]
	}
	logCtx := withLogSpan(ctx, in.lines)
	logf(logCtx, "draft: %d lines left untranslated (%s), translating them again", len(left), gapsText(lines, func(i int) bool { return strings.TrimSpace(translated[i].Text) == "" }))
	again, err := m.p.Translate(WithApart(WithTitle(WithEarlier(ctx, earlier), in.title), in.apart || skips(left)), segments, language)
	var partial *UntranslatedError
	if (err != nil && !errors.As(err, &partial)) || len(again) != len(segments) {
		logf(logCtx, "draft: translating the %d lines left again failed, they stay untranslated: %v", len(left), err)
		return
	}
	for k, i := range left {
		if text := strings.TrimSpace(again[k].Text); text != "" {
			translated[i].Text = text
		}
	}
	if still := gapsText(lines, func(i int) bool { return strings.TrimSpace(translated[i].Text) == "" }); still != "" {
		logf(logCtx, "draft: lines stay untranslated after they were translated again (%s)%s", still, because(err))
	}
}

// patience is how long a draft or a final proofread goes on trying the AI service again while it fails as a service does for a while (transient), once it has answered this making (making.served): a network gone for some minutes, or a service over its capacity, so the film goes on being translated once it is back rather than without it. patienceFirst is the first wait, which doubles up to patienceMost.
var (
	patience      = 10 * time.Minute
	patienceFirst = 10 * time.Second
	patienceMost  = 2 * time.Minute
)

// patiently calls ask, and again after a wait while it fails as a service does for a while (transient) and the service has answered this making, until patience has passed since it first failed or ctx is done. It returns ask's last error. It waits in the draft's own goroutine, so the making's loop goes on hearing the film meanwhile and sends the service nothing else.
func (m *making) patiently(ctx context.Context, ask func() error) error {
	err := ask()
	start, wait := time.Now(), patienceFirst
	for transient(err) && m.served.Load() && time.Since(start)+wait <= patience {
		logf(ctx, "AI service failing for %v, trying again in %v: %v", time.Since(start).Round(time.Second), wait, err)
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return err
		case <-timer.C:
		}
		wait = min(wait*2, patienceMost)
		err = ask()
	}
	if transient(err) && m.served.Load() {
		logf(ctx, "AI service still failing after %v, given up waiting: %v", time.Since(start).Round(time.Second), err)
	}
	return err
}

// commitDraft writes a draft: each line it corrected and each translation, the corrections it made, then that its cells are drafted. A correction that becomes a term with it is put at once in the lines near the playhead drafted before (redrafts); the rest of the film takes it in the final proofread. A film in its own language takes it in all its lines at once (spreadTerms).
func (m *making) commitDraft(gen string, d drafted, playhead time.Duration) {
	before := map[track.Term]bool{}
	for _, t := range m.doc.Terms(gen) {
		before[t] = true
	}
	// A line drafted again for a term may be of a block proofread already: its new texts are written at the layer they replace, so the final proofread's do not hide them, and a text the user wrote is left as it is.
	layer := func(id string, side track.Side) (track.Layer, bool) {
		if !d.in.redraft {
			return track.LayerDraft, true
		}
		for _, l := range m.doc.Lines(gen) {
			if l.ID != id {
				continue
			}
			was := l.Original.Layer
			if side == track.Translation {
				was = l.Translation.Layer
			}
			return max(was, track.LayerDraft), was != track.LayerUser
		}
		return track.LayerDraft, true
	}
	var events []track.Event
	for i, id := range d.in.ids {
		if text := d.original[i].Text; text != d.in.lines[i].Text {
			if at, ok := layer(id, track.Original); ok {
				events = append(events, track.Event{Kind: track.KindRev, Line: id, Side: track.Original, Layer: at, Text: text, Source: makeSource})
			}
		}
		if text := strings.TrimSpace(d.translated[i].Text); text != "" {
			if at, ok := layer(id, track.Translation); ok {
				events = append(events, track.Event{Kind: track.KindRev, Line: id, Side: track.Translation, Layer: at, Text: text, Source: makeSource})
			}
		}
	}
	for _, f := range d.fixes {
		events = append(events, track.Event{Kind: track.KindFix, Gen: gen, Text: f.From, To: f.To, Count: f.Lines})
	}
	for _, u := range d.in.units {
		events = append(events, u.Made())
	}
	_ = m.append(events...)
	// The lines near the playhead already drafted that the new terms change are drafted again with them.
	var fresh []Fix
	for _, t := range m.doc.Terms(gen) {
		if !before[t] {
			fresh = append(fresh, Fix{From: t.From, To: t.To})
		}
	}
	if len(fresh) == 0 || d.in.redraft {
		return
	}
	drafted := map[string]bool{}
	for _, id := range d.in.ids {
		drafted[id] = true
	}
	if d.language == "" {
		m.spreadTerms(gen, fresh, drafted)
		return
	}
	in := draftInput{redraft: true, terms: fresh, title: filmTitle(*m.job)}
	var earlier []Earlier
	var at []int
	for i, l := range m.doc.Lines(gen) {
		mid := (l.Start + l.End) / 2
		near := mid >= playhead-track.Behind && mid < playhead+track.Ahead
		if near && !drafted[l.ID] && l.Translation.Text != "" && l.Original.Source != siteSource {
			line := []core.Segment{{Start: l.Start, End: l.End, Text: l.Original.Text}}
			if ApplyRecurring(line, fresh)[0] {
				at = append(at, i)
				in.ids = append(in.ids, l.ID)
				in.lines = append(in.lines, core.Segment{Start: l.Start, End: l.End, Text: l.Original.Text})
				if in.earlier == nil {
					in.earlier = slices.Clone(earlier[max(len(earlier)-draftContext, 0):])
				}
			}
		}
		earlier = append(earlier, earlierOfLine(l))
	}
	if len(in.ids) > 0 {
		in.apart = skips(at)
		m.redrafts = append(m.redrafts, in)
	}
}

// spreadTerms puts terms in the lines of gen other than skip, all through the film, as a film in its own language takes a term it found: its drafts only proofread, and have no translation to make again (redrafts) nor a final proofread to make the rest of the film with it, so a term is put in its lines at once, which needs no request. Lines said in another language are left as they are, as their translations are of what they say now. The uploader's lines are left as they are written, and so is a line someone rewrote, as its text is above the drafts' (the user's, or one edited outside Kando while the film is made).
func (m *making) spreadTerms(gen string, terms []Fix, skip map[string]bool) {
	var events []track.Event
	for _, l := range m.doc.Lines(gen) {
		if skip[l.ID] || l.Language != "" || l.Original.Source == siteSource || l.Original.Layer > track.LayerDraft {
			continue
		}
		line := []core.Segment{{Start: l.Start, End: l.End, Text: l.Original.Text}}
		if ApplyRecurring(line, terms)[0] {
			events = append(events, track.Event{Kind: track.KindRev, Line: l.ID, Side: track.Original, Layer: track.LayerDraft, Text: line[0].Text, Source: makeSource})
		}
	}
	_ = m.append(events...)
}

// finalKey is what a block's final proofread is made from besides its lines as heard (track.Making.Final): the film's terms found in them, so a term found later proofreads again only the blocks it is in.
func (m *making) finalKey(gen string) func([]string) string {
	return finalKeyOf(func() []Fix { return m.terms(gen) })
}

// finalKeyOf is finalKey with terms giving the film's terms as they are now. What it finds for a block's lines is kept until the film has more terms.
func finalKeyOf(terms func() []Fix) func([]string) string {
	type memo struct {
		terms int
		key   string
	}
	seen := map[string]memo{}
	return func(heard []string) string {
		terms := terms()
		id := strings.Join(heard, "\x00")
		if was, ok := seen[id]; ok && was.terms == len(terms) {
			return was.key
		}
		lines := make([]core.Segment, len(heard))
		var found []string
		for _, t := range terms {
			for i, h := range heard {
				lines[i].Text = h
			}
			if slices.Contains(ApplyRecurring(lines, []Fix{t}), true) {
				found = append(found, t.From+"\x01"+t.To)
			}
		}
		key := strings.Join(found, "\x02")
		seen[id] = memo{terms: len(terms), key: key}
		return key
	}
}

// DraftSpans are the spans of the lines doc shows that are drafts (track.Doc.Final), of a film made a part at a time (Make) into language: not proofread as a whole yet, or proofread before what their block holds now. A film not made so, as one whose subtitles were taken in from its files, has none.
func DraftSpans(doc track.Doc, language string) map[core.Span]bool {
	gen := doc.Shown()
	made := slices.ContainsFunc(doc.Events, func(e track.Event) bool { return e.Kind == track.KindGen && e.Gen == gen && e.Source == makeSource })
	if !made {
		return nil
	}
	var terms []Fix
	for _, t := range doc.Terms(gen) {
		terms = append(terms, Fix{From: t.From, To: t.To})
	}
	final := doc.Final(gen, language, finalKeyOf(func() []Fix { return terms }))
	out := map[core.Span]bool{}
	for _, l := range doc.View() {
		if !final[l.ID] {
			out[core.Span{Start: l.Start, End: l.End}] = true
		}
	}
	return out
}

// finalOf is what the final proofread of unit's block reads: its lines as they read now, their translations, the lines said before them and the film's terms.
func (m *making) finalOf(gen string, unit track.Unit) draftInput {
	start, _ := unit.Span()
	end := start + track.Block*track.Cell
	in := draftInput{units: []track.Unit{unit}, terms: m.terms(gen), title: filmTitle(*m.job), final: true}
	for _, l := range m.doc.Lines(gen) {
		mid := (l.Start + l.End) / 2
		switch {
		case mid < start:
			in.earlier = append(in.earlier, earlierOfLine(l))
		case mid < end:
			in.ids = append(in.ids, l.ID)
			in.lines = append(in.lines, core.Segment{Start: l.Start, End: l.End, Text: l.Original.Text})
			in.translations = append(in.translations, core.Segment{Start: l.Start, End: l.End, Text: l.Translation.Text})
			in.site = append(in.site, l.Original.Source == siteSource)
		}
	}
	in.earlier = in.earlier[max(len(in.earlier)-draftContext, 0):]
	return in
}

// final proofreads a block as a whole: the film's terms found since it was drafted are put in its lines, those they change are translated again, then the final proofread reads the block, its changes of the kinds auto names made at once and the rest kept for the user to review.
func (m *making) final(ctx context.Context, in draftInput, language string, auto core.ProofAuto, out chan<- drafted) {
	lines := slices.Clone(in.lines)
	translated := slices.Clone(in.translations)
	heard, at := heardOnly(lines, in.site)
	changed := make([]bool, len(lines))
	for k, c := range ApplyRecurring(heard, in.terms) {
		lines[at[k]], changed[at[k]] = heard[k], c
	}
	var again []int
	for i, c := range changed {
		if c && strings.TrimSpace(translated[i].Text) != "" {
			again = append(again, i)
		}
	}
	if len(again) > 0 {
		segments := make([]core.Segment, len(again))
		for k, i := range again {
			segments[k] = lines[i]
		}
		var redone []core.Segment
		err := m.patiently(ctx, func() (err error) {
			redone, err = m.p.Translate(WithApart(WithTitle(WithEarlier(ctx, in.earlier), in.title), skips(again)), segments, language)
			return err
		})
		var partial *UntranslatedError
		if errors.As(err, &partial) && len(redone) == len(segments) {
			err = nil
		}
		if err == nil && len(redone) != len(segments) {
			err = fmt.Errorf("%d translated lines for %d lines", len(redone), len(segments))
		}
		if err != nil {
			out <- drafted{in: in, err: err}
			return
		}
		for k, i := range again {
			if text := strings.TrimSpace(redone[k].Text); text != "" {
				translated[i].Text = text
			}
		}
	}
	var found []core.Proof
	err := m.patiently(ctx, func() (err error) {
		found, err = m.p.(Reviewer).Review(ctx, lines, translated, in.title, language)
		return err
	})
	if err != nil {
		out <- drafted{in: in, err: err}
		return
	}
	var proofs []core.Proof
	for _, f := range found {
		f.Status = core.ProofPending
		if auto.Applies(f.Kind) {
			for i := range translated {
				if translated[i].Start == f.Span.Start && translated[i].End == f.Span.End && strings.TrimSpace(translated[i].Text) == f.Old {
					translated[i].Text, f.Status = f.New, core.ProofApplied
					break
				}
			}
		}
		proofs = append(proofs, f)
	}
	out <- drafted{in: in, original: lines, translated: translated, proofs: proofs}
}

// commitFinal writes a block's final proofread: each text it changed, as final, then that the block is proofread, which makes its lines final; and its changes, in place of those an earlier proofread of the block suggested, beside the video for the user to review (ProofsPath).
func (m *making) commitFinal(d drafted) {
	made := d.in.units[0].Made()
	// A redo's changes are kept with its block's record until it is done, as the film shows what it redoes until then (keepProofs).
	if m.redo {
		data, _ := json.Marshal(d.proofs)
		made.Text = string(data)
	}
	var events []track.Event
	for i, id := range d.in.ids {
		if text := d.original[i].Text; text != d.in.lines[i].Text {
			events = append(events, track.Event{Kind: track.KindRev, Line: id, Side: track.Original, Layer: track.LayerFinal, Text: text, Source: makeSource})
		}
		if text := strings.TrimSpace(d.translated[i].Text); text != "" && text != d.in.translations[i].Text {
			events = append(events, track.Event{Kind: track.KindRev, Line: id, Side: track.Translation, Layer: track.LayerFinal, Text: text, Source: makeSource})
		}
	}
	_ = m.append(append(events, made)...)
	if m.redo {
		return
	}
	start, _ := d.in.units[0].Span()
	end := start + track.Block*track.Cell
	path := ProofsPath(m.base)
	kept, err := LoadProofs(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return
	}
	proofs := slices.DeleteFunc(kept, func(p core.Proof) bool {
		mid := (p.Span.Start + p.Span.End) / 2
		return mid >= start && mid < end
	})
	_ = SaveProofs(path, append(proofs, d.proofs...))
}

// keepProofs writes the changes the final proofread of a redo suggested beside the video for the user to review (ProofsPath), once the redo is done and its lines are the film's: those of each block whose final proofread holds for what it has now (track.Plan.Finished), the latest made, in place of every earlier change. A redo whose final proofread was not made keeps none.
func (m *making) keepProofs(gen string, last track.Plan) {
	latest := map[int]string{}
	for _, e := range m.doc.Events {
		if e.Kind == track.KindUnit && e.Gen == gen && track.Work(e.Source) == track.WorkFinal {
			latest[int(e.Start/(track.Cell*track.Block).Milliseconds())] = e.Text
		}
	}
	var proofs []core.Proof
	for block, data := range latest {
		var found []core.Proof
		if last.Finished[block] && json.Unmarshal([]byte(data), &found) == nil {
			proofs = append(proofs, found...)
		}
	}
	slices.SortFunc(proofs, func(a, b core.Proof) int { return int(a.Span.Start - b.Span.Start) })
	_ = SaveProofs(ProofsPath(m.base), proofs)
}

// progress reports how far the film is made: hearing while cells are left to hear, then translating, or, for a film whose drafts only proofread (proofreads, track.Making.Proofread), proofreading, which says how many of its lines are drafted.
func (m *making) progress(gen string, p track.Plan, proofreads bool) {
	stage := core.StageTranscribing
	if len(p.Hear) == 0 && len(p.Gaps) == 0 {
		stage = core.StageTranslating
	}
	done := float64(p.Heard+p.Drafted+p.GapCells) / float64(max(2*p.Cells+p.GapsOf, 1))
	if m.job.Stage != stage {
		m.job.Stage, m.job.Progress = stage, core.Progress{}
	}
	progress := core.Fraction(done)
	if stage == core.StageTranslating && proofreads {
		progress.Proofreading = true
		left := map[int]bool{}
		for _, u := range p.Draft {
			left[u.Cell] = true
		}
		for _, l := range m.doc.Lines(gen) {
			progress.Of++
			if !left[int((l.Start+l.End)/2/track.Cell)] {
				progress.Lines++
			}
		}
	}
	progress.Started, progress.From = m.job.Progress.Started, m.job.Progress.From
	if progress.Started.IsZero() {
		progress.Started, progress.From = time.Now(), done
	}
	m.job.Progress = progress
	m.report(*m.job)
}

// videoCame takes in how the download of the film's video ended: the film is its video from now on, or the job fails for it once its subtitles are made.
func (m *making) videoCame(d downloaded) {
	m.coming = nil
	if d.err != nil {
		m.videoErr = d.err
		return
	}
	m.job.VideoPath, m.job.SoundPath = d.path, ""
	m.report(*m.job)
}

// project writes the lines of gen out beside the video, as they are now, at most every projectEvery (projectTrack): a redo, whose lines show once it is done, writes nothing until then (finish). It reads the film's logs again first (reread), and takes in what was edited in the film's subtitles outside Kando (takeEdits). The film shows its bilingual subtitles from the first lines written out.
func (m *making) project(gen string) {
	if time.Since(m.projected) < projectEvery {
		return
	}
	if m.redo {
		return
	}
	m.reread()
	m.takeEdits(gen)
	lines := m.doc.Lines(gen)
	events, err := projectTrack(m.doc, lines, m.transcript, m.bilingual)
	if err != nil || len(lines) == 0 {
		return
	}
	m.projected = time.Now()
	_ = m.append(events...)
	// A film is shown with its subtitles once there is a video to show them on.
	if (m.job.VideoPath != "" || m.job.SoundPath != "") && m.job.SubtitlePath != m.bilingual {
		m.job.SubtitlePath = m.bilingual
		m.report(*m.job)
	}
}

// spawn runs work beside the making, which waits for it before it returns (workers).
func (m *making) spawn(work func()) {
	m.workers.Add(1)
	go func() {
		defer m.workers.Done()
		work()
	}()
}

// reread reads the film's logs again, so what was written beside the making, as the user's decision on a change of the final proofread (DecideProofs), is written out too and not lost.
func (m *making) reread() {
	if doc, err := track.Read(m.base); err == nil && len(doc.Events) >= len(m.doc.Events) {
		m.doc = doc
	}
}

// takeEdits takes into gen, as the final layer, the texts the film's subtitles hold that the document did not write out, as edited in another editor while the film is made, which writing its lines out again would otherwise put back. A film made again writes nothing out until it is done, and took its files in as it began (Make). Only texts are taken in, on the lines of gen shown at the times the file shows them: a file whose lines show at other times, as one with lines added, taken out or moved, is written over as before, as which of the lines still to come it stands for cannot be told.
func (m *making) takeEdits(gen string) {
	if m.redo {
		return
	}
	shown := m.bilingual
	if !fileExists(shown) {
		shown = m.transcript
	}
	paired, file, err := trackFileLines(m.doc, shown, m.transcript)
	if err != nil || file.Kind == "" {
		return
	}
	at := map[core.Span][]track.Line{}
	for _, l := range m.doc.Lines(gen) {
		span := core.Span{Start: l.Start, End: l.End}
		at[span] = append(at[span], l)
	}
	matched := make([]track.Line, len(paired))
	for i, p := range paired {
		span := core.Span{Start: p.Start, End: p.End}
		if len(at[span]) == 0 {
			return
		}
		matched[i], at[span] = at[span][0], at[span][1:]
	}
	_ = m.append(append(trackTakeIn(matched, paired), file)...)
}

// finish writes the lines of gen out beside the video whole, then records that gen holds every line of the film, which makes it the one the film shows: a film whose subtitles cannot be written stays as it was, a redo the film it redoes.
func (m *making) finish(gen string) error {
	m.reread()
	m.takeEdits(gen)
	if m.writeErr != nil {
		return m.writeErr
	}
	files, err := projectTrack(m.doc, m.doc.Lines(gen), m.transcript, m.bilingual)
	if err != nil {
		return err
	}
	return m.append(append([]track.Event{{Kind: track.KindDone, Gen: gen}}, files...)...)
}

// projectTrack writes lines out to transcript, the film's .srt of the speech alone, and bilingual, its bilingual subtitles, each written whole or not at all, and returns the records of what it wrote for the caller to keep in the film's log, so a read does not take the files back in as written by something else (ReadTrack). No lines write nothing, and neither do lines doc last wrote out as they read, to files that still hold them: a film made a part at a time is written out every few seconds, and its log and every reader of its files would otherwise take each write in again.
func projectTrack(doc track.Doc, lines []track.Line, transcript, bilingual string) ([]track.Event, error) {
	if len(lines) == 0 {
		return nil, nil
	}
	speech := []byte(formatSRT(track.Originals(lines)))
	both := []byte(formatSRT(track.Bilingual(lines)))
	files := []track.Event{
		{Kind: track.KindFile, Source: filepath.Base(transcript), Key: trackFileHash(speech, nil)},
		{Kind: track.KindFile, Source: filepath.Base(bilingual), Key: trackFileHash(both, speech)},
	}
	if projected(doc, transcript, speech, files[0]) && projected(doc, bilingual, both, files[1]) {
		return nil, nil
	}
	if err := writeFileAtomic(transcript, speech); err != nil {
		return nil, err
	}
	if err := writeFileAtomic(bilingual, both); err != nil {
		return nil, err
	}
	return files, nil
}

// projected reports whether the file at path holds data and doc's last record of it is file, the record of data: it was written out as it would be now, and is still as written.
func projected(doc track.Doc, path string, data []byte, file track.Event) bool {
	last, ok := doc.File(file.Source)
	if !ok || last.Key != file.Key {
		return false
	}
	held, err := os.ReadFile(path)
	return err == nil && bytes.Equal(held, data)
}

// runOf is the cells the next run of the speech recognition hears: from the first cell needed, those after it that are needed too, as many as a run hears, or the first alone when the language is not known yet, so it is found before the rest are heard.
func runOf(needed []track.Unit, known bool) []int {
	cells := []int{needed[0].Cell}
	if !known {
		return cells
	}
	for _, u := range needed[1:] {
		if u.Cell != cells[len(cells)-1]+1 || len(cells) == runCellsMax {
			break
		}
		cells = append(cells, u.Cell)
	}
	return cells
}

func containsCell(cells []int, cell int) bool {
	for _, c := range cells {
		if c == cell {
			return true
		}
	}
	return false
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
