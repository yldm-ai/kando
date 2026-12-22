# Kando

[![CI](https://github.com/yldm-tech/Kando/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/yldm-tech/Kando/actions/workflows/ci.yml)
[![Release](https://github.com/yldm-tech/Kando/actions/workflows/release.yml/badge.svg)](https://github.com/yldm-tech/Kando/actions/workflows/release.yml)
[![Latest release](https://img.shields.io/github/v/release/yldm-tech/Kando)](https://github.com/yldm-tech/Kando/releases)
[![License](https://img.shields.io/badge/license-FSL--1.1--ALv2-blue)](LICENSE.md)
[![Go](https://img.shields.io/github/go-mod/go-version/yldm-tech/Kando?filename=apps%2Fkando%2Fgo.mod)](go.work)
[![Platforms](https://img.shields.io/badge/platform-macOS%20%7C%20Linux%20%7C%20Windows%20%7C%20iOS%20%7C%20Android-blue)](#install)
[![GitHub stars](https://img.shields.io/github/stars/yldm-tech/Kando)](https://github.com/yldm-tech/Kando/stargazers)
[![X](https://img.shields.io/badge/X-%40suzukaze__haduki-000000?logo=x&logoColor=white)](https://x.com/suzukaze_haduki)
[![GitHub Sponsors](https://img.shields.io/badge/GitHub%20Sponsors-ea4aaa?logo=githubsponsors&logoColor=white)](https://github.com/sponsors/houko)

English · [简体中文](README.zh-CN.md) · [日本語](README.ja.md) · [繁體中文](README.zh-TW.md) · [한국어](README.ko.md)

Kando is a desktop app for learning a language from videos in that language. Paste a YouTube or Bilibili link, or drop a video file or a folder of videos on the window: Kando downloads the video with yt-dlp, transcribes the speech on your own computer with whisper.cpp, translates each line through an OpenAI-compatible model, and plays the original video with the original line and its translation on screen together. It is written in Go and draws its native interface with [NSGo](https://github.com/nsgo-dev/nsgo); there is no web view.

![Kando in 20 seconds: paste a YouTube link, Kando transcribes and translates it, and the film plays with each line and its translation together](docs/assets/en/promo.webp)

![The library: the most recent film, the jobs in progress and the films in the library](docs/assets/en/library.png)

The interface is in English, Simplified Chinese, Traditional Chinese, Japanese and Korean. Kando starts in Simplified Chinese; choose another language in Settings › General › Interface language, and the window changes at once. The labels quoted below are those of the English interface.

## Features

- Add a video by pasting a link from YouTube, Bilibili or any other site yt-dlp supports (Help › Supported Websites… lists them, with their logos), or pick a local file (mp4, mov, mkv, webm and other video files, or mp3, m4a, m4b, flac and other audio files, as podcasts, listening practice and audiobooks) or drag it onto the window. Local files are transcribed where they are, not copied. An audio file plays with its cover art, or a picture of its sound, where the picture would be; an audio file named as a video beside it is that video's sound, not a film of its own. A folder dropped on the window, or picked with File › Add Folder…, adds the videos in it and in its folders however deep, in the order of their names, numbers by value (Episode 2 before Episode 10); files that are neither videos nor audio files are left out, and the message bar says how many. When more than 20 of them are new, Kando asks first: “Only add them, and make subtitles as I watch”, the default, puts them in the library where they are without making anything, and a film's Make Subtitles makes its subtitles as it plays; “Make subtitles for all of them” queues them all. For one folder it can also put them in a category named after it. Programs named like videos, as `Episode 05.mp4.exe`, are never added, and Kando says not to open them.
- Paste a playlist or a channel link and Kando lists its videos, says how many there are and how many the library already has, and adds each as a job of its own once you confirm; a channel gives its 50 most recent videos. A link to one video of a YouTube playlist adds that video, and the message bar then offers to add the whole playlist. Several links pasted at once, separated by spaces or line breaks, are added together.
- Browse, in the sidebar, is a built-in browser: open a site, sign in if it needs it, and click Download Video to add the page you are on, or Download Videos on a playlist's or a channel's page. On YouTube, Bilibili, Vimeo, TED, Niconico, Dailymotion and TikTok, the pages get Kando's own buttons too: Download Video under the video, and a + over each video thumbnail a page lists, which shows a clock while the video waits or is processed and a check once it is in the library; clicking a video the library has shows it there. Browse Sites, beside the link field and on the page of an empty library, opens the browser. The [browser extension](#browser-extension) puts the same buttons into your own browser. Settings › General › Browser Sign-In chooses the browser, such as Chrome, Edge, Firefox or Safari, whose sign-in Browse and downloads use: the pages of YouTube, Bilibili, TED, NHK, Niconico, BBC, Vimeo, Dailymotion, TikTok and X open signed in as you are there, and members-only and age-restricted videos download on the first try. Kando copies only those sites' cookies, and Google's for YouTube's sign-in, never another site's. yt-dlp does not say which of them the browser keeps from the pages' scripts (HttpOnly), so Kando marks the ones it has seen the sites set that way and leaves the rest readable, as the sites' own scripts read some of them. It copies them only when you choose the browser, when Browse first opens after a launch and when you click Refresh Sign-In on Browse's start page, so on a Mac the Keychain asks about Chrome's, Edge's or Brave's key then, never as Kando starts. Turning the setting off leaves the sign-in Browse's pages took. Safari's sign-in needs Full Disk Access for Kando, Chrome's on Windows can't be read yet, and Google may ask you to sign in again sooner than your browser does. A sign-in you make inside Browse goes with the downloads from that site too. Clear Sign-in Data…, at the foot of Browse's start page and in the File menu, signs you out of every site in Browse at once. Without either, a video that needs a signed-in account fails, and Kando offers to use the account you are signed in to in your browser instead.
- Jobs run one after another through download, transcription, translation and export. A failed job says why, links to the setting that fixes it, and can be retried or removed. A video can be watched from its card while the job goes on: a link plays its sound, downloaded first, with its site's thumbnail in place of the picture, which comes in where you are once the video is downloaded; its lines come, translated, a part at a time from where you watch. The film you open goes first in the queue, a film translated again or having its missing lines translated among them, and the job running gives way to it, going on where it was once that film is done.
- Speech is recognized on your computer with whisper.cpp. Kando first finds where people speak, with the Silero voice activity detector it carries, and has whisper hear only that, a stretch at a time, and tell the spoken language from it; so music, silence and background sound no longer turn into made-up lines such as "Thank you." repeated, and a film that opens with music is not taken for English. A voice the detector is less sure of, as one under loud music, is heard too, on its own; a line whisper writes there is dropped when no voice could have said it: a single syllable, only a sound named in brackets, more syllables a second than anyone speaks, or what whisper says in that language over sound with no voice in it, which Kando finds once for each model and language by having whisper hear generated noise and music. Each line starts and ends where its words are said, as whisper times each word (DTW), and a line longer than 7 seconds, or two people's lines heard as one, is cut where the speech pauses; whisper-cli's flash attention is off while it times words, which hears a third to a half slower, and a computer that then hears slower than three times the film's speed hears without word times. A whisper-cli without voice activity detection (`--vad`) hears the whole sound as before. Settings › Speech Recognition lists seven whisper models, from Tiny (77.7 MB) to Large v3 (3.1 GB), and downloads the one you choose from Hugging Face, or from its mirror hf-mirror.com when Download Source says so (useful where Hugging Face is hard to reach, as in mainland China). When a download from Hugging Face fails, Download from hf-mirror.com next to the error switches the source and downloads the model again. Every download is checked against the model's SHA-256 and size pinned in Kando, whichever source served it.
- Lines are translated by EveryAPI by default, or by any OpenAI-compatible chat API: Settings › AI Service has presets for OpenAI, OpenRouter, Groq, DeepSeek, xAI, Mistral, Qwen (DashScope), Kimi, Zhipu GLM, SiliconFlow, Ollama and LM Studio, plus a custom endpoint. The target language, a context-aware mode that lets the model read the preceding lines and their translations so far, and the prompt can be changed in Settings › Translation. Each request also names the video's title. A finished film that has no translation, as when no AI service was set up, has Translate, and once an AI service is set up, Translate N Films above the grid of films translates every such film it shows, as the message bar offers when you set the service up; Translate Again Into, in a film's menu and the player's ⋯ menu, translates it into another language without downloading or transcribing it again; and Translate Missing Lines translates only the lines that failed. A film left untranslated because the network or the AI service was down for a while has those lines translated by itself once the service answers again.
- Each finished video gets two SubRip files: `video.srt` with the original lines and `video.bilingual.srt` with each translation above its original line. A film inside a `.kando` library keeps them next to its video. Kando writes nothing next to a video of yours: one kept outside the library has them in a folder of its own inside the library, and one in a folder of yours opened as a library has them in a hidden `.kando-files` folder beside it, which Plex and Jellyfin skip. To put subtitles next to a video for another player, use Export Subtitles, or Export Library Subtitles for every film at once.
- Before a film is translated, the AI service proofreads its transcript: from the video's title and the other lines, it corrects the words speech recognition misheard, such as words that sound alike, names and the terms of the video's subject. Kando keeps only a word put in place of another, so a line is never reworded, and a correction made in two lines or more is made wherever else the same words are. A video spoken in the language its subtitles are for, such as a Mandarin video with Simplified Chinese as the target, is proofread and not translated: its subtitles are its own lines. A finished film whose transcript was not proofread is proofread when you use Process Entire Film Again.
- The player shows the subtitles as bilingual, original only, translation only or off, with a delay you can adjust in 0.1-second steps and a style you can change in the side panel or in Settings › Subtitle Style. You can move to the previous or next line (A, D), hear a line again (R), loop one line until you have caught it (L) and extend the loop over the next line for a whole sentence or exchange (Extend Loop to Next Line, Shift+L), have the film pause after each line, for shadowing it or writing it down (Pause After Each Line, P; Space plays on), and show the line playing in both languages whatever the subtitle mode (T). Its side panel lists every line with search (click a line to jump to it), splits the video into up to 12 clips that each start on a line, and shows the film's files and source. Each film resumes where you stopped watching.
- Study tools act on the line playing, or the one just heard. Save Line (B, or a line's right-click menu in the side panel) keeps it in the library's saved lines, which Study › Saved Lines… lists; a click on one plays its film from that line. Review Saved Lines (N) goes through the ones due, one at a time: the line's sound plays and its original shows, Show Translation (Space) reveals the translation, and Again (1) or Good (2) says whether you knew it. A line you knew comes back after 1 day, then after 3, 7, 14, 30 and 60 days, and every 60 days after that; one you did not comes back before the review ends. Export for Anki…, under the list and in the File menu, writes `Kando Saved Lines.txt`, a note per line for Anki's Basic note type (the original on the front; the translation, the line's sound and where it is in the film on the back), and a `Kando Saved Lines audio` folder with each line's sound, cut with ffmpeg: copy its files into Anki's `collection.media` folder, then import the notes with Anki's File › Import. Explain Line (I, or a line's right-click menu) has the AI service explain the line's meaning, key words and grammar in the side panel; with a line selected (E), I explains that one.
- Correct a line in the player: E selects the line playing; Return edits its translation and original, ⌃⌥← → and ⌃⌥⇧← → move its start and end, ⌘⌫ marks it as no speech, and Edit › Undo takes any of it back. This Line Is Wrong (⇧E) has the AI service translate the line again from the lines around it and the film's glossary, and you pick one of its translations or keep the line as it is. When an edit changes words other lines of the film hold too, Kando offers to change them all (⌘↩), to show them (⇧⌘↩) or to leave them (Esc); changing a word a glossary term translated also changes that term and locks it. Corrections are kept apart from the subtitle files, so translating the film again keeps them.
- The command palette (⌘K, or Ctrl+K on Windows and Linux) runs any command, opens a film by its title or a section of Settings, and finds subtitle lines across the library; in the player it searches the film's lines, and answers a question about the film with Ask this film. It lists and sends the AI service only the lines up to where you have watched, so it gives nothing away. On Windows and Linux, where Kando has no menu bar, the Commands button at the bottom of the sidebar opens it, and the menu bar's commands are in it.
- Libraries are `.kando` folders of ordinary files you can manage in Finder or a file manager. You can keep several and switch between them from the sidebar, which also filters a library by source: YouTube, Bilibili, other sites and local files; and, once its films are in more than one language, by the language heard in them, under Languages. The grid of films sorts by Recently Added, Recently Watched, Title, Source or Spoken Language. When speech recognition misheard a film's language, choose the right one under Spoken Language in the player's Info tab, then Transcribe Again in that language.
- Categories sort a library's films without moving a file: in a library for learning Japanese, Films and Anime, say. Make one with the + of Categories in the sidebar, then put films in it from the Category submenu of a film's menu, or of several selected; a film can be in several. Choosing a category in the sidebar shows its films, together with the source, language and watch filters; Uncategorized shows those in none. While a category shows, Move To takes a film from it into another. A category's menu in the sidebar renames or deletes it; deleting one keeps its films. The categories are kept in the library's folder, `categories.json`, so they go wherever the library goes.
- Optional upload of a film's video and bilingual subtitles to your own object storage (Cloudflare R2, Amazon S3, Alibaba Cloud OSS, Tencent Cloud COS or any S3-compatible store), from the player. See [Configuration](#configuration).
- Kando Plus is an optional membership of your Kando account, Kando's own account, which you sign in to with Google in Settings › Membership through Kando Cloud, run by YLDM; it has nothing to do with an EveryAPI account. It comes two ways, both bought on the [Kando account site](https://kando.yldm.ai/account/): monthly, 4.99 USD a month, with a $5 monthly AI allowance and 10 GB of Kando Hosted, where each month's renewal is an invoice you pay and nothing is charged automatically; or lifetime, 49.99 USD once, with 10 GB of Kando Hosted for good and no AI allowance, for which you add the monthly plan or use your own API key or a local model. Payments go through FluxA, YLDM's payment gateway, on Stripe, with Stripe as the merchant of record (Stripe Managed Payments). Kando Hosted is storage run by YLDM for Phone Sync, so a paired phone can reach the computer's films and jobs away from its network without a bucket of your own. Settings › Membership shows the membership, the allowance left and the hosted storage used. Everything else in Kando is free and works with your own API key or a local model. In Kando Hosted the messages between the phone and the computer are end-to-end encrypted, but films are not, so the phone's player can stream them. When a monthly plan ends, Kando Hosted is read-only for 7 days, then kept 30 more days and deleted; lifetime's is never deleted for a lapse. The [privacy policy](https://kando.yldm.ai/privacy/) says what is kept and for how long.
- Keyboard shortcuts for playback, subtitles, study and windows, listed in a cheat sheet (⌘/, or Ctrl+/ on Windows and Linux) and in Settings › Keyboard Shortcuts.
- The window follows the system's light or dark appearance; the player, the command palette and the cheat sheet are always dark.
- A log file for bug reports: Help › Show Log File (or the command palette) reveals it. It is `kando.log` in `~/Library/Logs/ai.yldm.kando` on macOS, in `%LOCALAPPDATA%\ai.yldm.kando\Logs` on Windows and in `~/.local/state/ai.yldm.kando` on Linux; it records why each failed job failed, without the keys Kando holds or the AI service's address, which parts of a film were left untranslated and why (the times and counts of their lines, never their words), and the end of what the tool that failed printed (its last 64 KB). Anything shaped like a key is written as `***`. Past 5 MB a new file starts, and the two before it are kept.

![The player with bilingual subtitles and the side panel's list of lines](docs/assets/en/player.png)

## Install

### Download

Builds for macOS (Apple silicon and Intel), Windows (x86-64 and ARM64) and Linux (x86-64 and ARM64) are on [GitHub Releases](https://github.com/yldm-tech/Kando/releases). Pick the file for your system, where `<version>` is the release's version, such as `0.5.0`:

- macOS: `kando-<version>-macos-arm64.dmg` for Apple silicon, `kando-<version>-macos-x64.dmg` for Intel. Open the disk image and drag Kando to Applications.
- Windows: `kando-<version>-windows-x64-setup.exe` for most PCs, `kando-<version>-windows-arm64-setup.exe` for a Windows on Arm PC. Run the installer. It is signed, but while its certificate is new to SmartScreen, SmartScreen may warn before it runs: choose More info, then Run anyway.
- Debian, Ubuntu and their derivatives: `kando-<version>-linux-x64.deb` for x86-64, `kando-<version>-linux-arm64.deb` for ARM64. Install it with `sudo apt install ./kando-<version>-linux-<arch>.deb` in the folder you downloaded it to.
- Arch Linux and its derivatives: `kando-<version>-linux-<arch>.pkg.tar.gz`, installed with `sudo pacman -U ./kando-<version>-linux-<arch>.pkg.tar.gz`.
- Other Linux distributions: `kando-<version>-linux-<arch>.AppImage` runs without installing: make it executable with `chmod +x` and open it. It takes GTK 4 from the system.

On Linux the player plays videos through GTK 4's GStreamer media backend, which the packages do not install yet ([nsgo-dev/nsgo#139](https://github.com/nsgo-dev/nsgo/issues/139)): on Debian and Ubuntu, install it with `sudo apt install libgtk-4-media-gstreamer gstreamer1.0-plugins-good gstreamer1.0-plugins-bad gstreamer1.0-libav`; on other distributions, install GTK 4's GStreamer backend and GStreamer's good, bad and libav plugins.

Or run the release's install script, which downloads the package for your machine, checks it against its `.sha256` and installs it: on macOS the app from the disk image into `/Applications` (or `~/Applications` when it cannot write there), on Linux the Arch package with `pacman`, else the Debian one with `apt`, through `sudo`:

```sh
curl -fsSL https://github.com/yldm-tech/Kando/releases/latest/download/install.sh | sh
```

On Windows, `irm https://github.com/yldm-tech/Kando/releases/latest/download/install.ps1 | iex` in PowerShell runs the installer silently. Running a script again installs the latest version over the one installed.

The other files of a release are not for installing: `checksums.txt` lists the SHA-256 of every file, the `.sha256` beside each file is what the install scripts check it against, and the `appcast-*.xml` feeds are what installed copies of Kando update from (see [Updates](#updates)).

The macOS disk images of releases newer than 0.5.1 are signed with YLDM's Developer ID and notarized by Apple, so macOS opens Kando without a warning.

### Updates

Kando updates itself from the signed releases on GitHub. On macOS and Windows the updater bundled with Kando, Sparkle on macOS and WinSparkle on Windows, checks in the background about once a day; when a new version is out, its window shows the new version's release notes, the version's section of [CHANGELOG.md](apps/kando/CHANGELOG.md), and offers Install Update, Remind Me Later and Skip This Version, and Install Update downloads the new version, checks its signature, installs it and relaunches Kando. On macOS the window also has Sparkle's "Automatically download and install updates in the future" checkbox.

To check now, choose Kando › Check for Updates… in the menu bar on macOS, or Check for Updates… in the command palette (Ctrl+K) on Linux and Windows, which have no menu bar; Settings › General also has a Check for Updates… button next to Version.

On Linux, Kando checks the same feed when it opens and when you come back to it, at most once a day. When a new version is out it asks; if Kando was installed from the `.deb`, Update downloads the new package, checks its signature and installs it with `dpkg` once you enter your password. The Arch package and the AppImage are not updated in place: Update opens the release's page, so install the new version the way you installed the first, or run the install script again.

### Build from source

With Go 1.27.5 or later:

```sh
git clone https://github.com/yldm-tech/Kando.git
cd Kando
make build
```

`make build` runs `go tool nsgo build` for the platform you are on (`TARGET=` builds others, such as `make build TARGET=windows_x64`) and writes the app under `apps/kando/build/` and what to hand out under `apps/kando/build/releases/`: on macOS an ad-hoc signed `Kando.app` and a `.dmg`; on Windows the program, and its NSIS installer when `makensis` is installed (otherwise the `.nsi` script, which compiles anywhere); on Linux the program, a `.deb`, an Arch `.pkg.tar.gz` and an `.AppImage`. It builds with the `nodra_nomygo` tag that `build.tags` in `apps/kando/nsgo.yaml` gives every build, dev run and test of the app, which leaves code the app does not use out of it, as releases do. Without `make`, as on a stock Windows, run `go tool nsgo build -target windows_x64 apps/kando` from the repository root.

## Requirements

Kando runs `yt-dlp`, `ffmpeg` and `whisper-cli` (whisper.cpp). There is nothing to install: when Kando opens and one of them is missing, it downloads it, and the Getting Started guide shows the progress. On macOS and Windows Kando runs its own copies even when you installed the programs yourself, such as with Homebrew or Scoop, so an upgrade of what those are built on cannot break it: until its own have arrived it uses yours, and Settings › General lets you choose yours instead. On Linux it runs its own yt-dlp, and your distribution's `ffmpeg` and `whisper-cli` when they work. Kando runs each program once to check that it starts; one that does not says so and why in Settings › General, the sidebar and the card of a video it stopped, which offer Kando's own copy. Kando keeps its own yt-dlp up to date, checking once a day.

| Program | Used for | What Kando downloads |
| --- | --- | --- |
| `yt-dlp` | Downloading online videos. Kando asks for it for every job, local files included. | The standalone build from the [yt-dlp release](https://github.com/yt-dlp/yt-dlp/releases). |
| `ffmpeg` | Extracting the audio and grabbing covers; cutting the sound of saved lines for the review and the Anki export; and, for a video the system's player cannot open as it is, making an MP4 copy for the player, kept in Kando's cache folder. | FFmpeg 9.0.2, with `ffplay` on macOS, from this repository's [tools release](https://github.com/yldm-tech/Kando/releases/tag/tools-1). |
| `whisper-cli` (whisper.cpp) | Speech recognition. | whisper.cpp 1.9.5, with Metal on macOS, from the same release. |
| A whisper.cpp ggml model | Download one in the Getting Started guide or Settings › Speech Recognition, or point `KANDO_WHISPER_MODEL` at a model file. | |

The tools release is built by the Tools workflow (`.github/workflows/tools.yml`) from the sources pinned in `.github/tools.env`, and Kando checks each download against a SHA-256 pinned in the app before using it. Downloads go to the `tools` folder beside `settings.json` (`~/Library/Application Support/Kando/tools` on macOS, `%AppData%\Kando\tools` on Windows, `~/.config/Kando/tools` on Linux). Kando looks there first, then on `PATH` and in `/opt/homebrew/bin`, `/usr/local/bin` and `/home/linuxbrew/.linuxbrew/bin`, because apps opened from Finder or a desktop launcher get a minimal `PATH`. Settings › General shows which program is used, offers Download or Retry for one that is missing, and Detect Again looks again. If a download fails because `yt-dlp` is out of date, Kando offers Update and Retry, which updates it the way it was installed and retries.

On Windows, besides `PATH`, Kando looks in the folders where winget (`%LocalAppData%\Microsoft\WinGet\Links`), Scoop (`~\scoop\shims`) and Chocolatey (`%ProgramData%\chocolatey\bin`) put the programs they install, so Detect Again finds one installed after Kando started.

## Getting started

1. Open Kando. With no library yet, it offers New Library… (named Film Library in `~/Movies` on macOS or `~/Videos` elsewhere unless you change it) and Open Existing Library….
2. The Getting Started guide downloads `ffmpeg`, `yt-dlp` and `whisper-cli` if they are missing. Open Settings (⌘,): General shows them with their versions, and has the interface language.
3. In Speech Recognition, click Download next to a whisper model; Kando selects it when the download finishes. The one marked Recommended is Large v3 Turbo (Compressed), 574 MB. Models that Vimpo or hyperframes already downloaded can be selected without copying.
4. In AI Service, set up translation:
   - EveryAPI (the default): sign in to [EveryAPI](https://everyapi.ai) with Sign In on the EveryAPI account row of Settings › AI Service, or in the Getting Started guide. It opens EveryAPI's sign-in page in your browser; when the browser can't come back to Kando, you enter a code on EveryAPI's website instead. Once you are signed in, the row shows the account name and balance, with Top Up, which opens EveryAPI's top-up page, and Sign Out. Kando keeps the key and refresh token in the system's secure store (Keychain on macOS, Credential Manager on Windows, Secret Service on Linux) and names this computer to EveryAPI by its host name, so EveryAPI keeps one key per computer. Signing in with the EveryAPI CLI, `everyapi auth login`, still works: when Kando is not signed in itself, it asks the CLI for the key (`everyapi auth credential`) and uses the same login, gateway region and key refresh as the CLI. You can also paste an EveryAPI key into API Key instead. The default model is `claude-haiku-5-5`; `everyapi models list` shows the others. EveryAPI is run by YLDM, the company that makes Kando: what Kando sends for translation, explanations and lookups goes to EveryAPI, which passes it on to the AI model providers it routes requests to, such as Anthropic, OpenAI and Google. With another provider or a local model, as below, nothing goes to EveryAPI.
   - Another provider: choose it under Service, or choose OpenAI Compatible and enter its Base URL, then fill in Model and API Key (local servers such as Ollama and LM Studio need no key). Test Connection sends a short request to check the settings. Get API Key next to the field opens the page where the service makes one. Kando remembers the model and key of each service you use, so choosing one again brings them back, and a key is sent only to the host it was entered for. The second step of the Getting Started guide offers the service, its API Key and Test Connection too.
5. In Translation, pick the default target language: Simplified Chinese (the default), Traditional Chinese, English, Japanese, Korean, Spanish, French or German.
6. Back in the window, paste a link into the top bar and click Start Processing, or click Local Files or drag a video or audio file onto the window. The status line at the bottom of the sidebar says Ready to process when everything a job needs is in place, and otherwise names what is missing.

When the translation provider answers with a rate limit or a server error, Kando sends the request again, up to three attempts in all.

![Settings › General: the open library, the interface language, the version and the programs Kando found](docs/assets/en/settings-general.png)

![Settings › AI Service with EveryAPI selected](docs/assets/en/settings-ai.png)

## Command line and MCP

The Kando program is also a command line, `kando`, and an MCP server for AI agents. Run with one of the commands below, it drives the Kando app; run with no command, it opens the window as usual.

To get the `kando` command:

- macOS: move Kando to Applications, then click Install next to Command-Line Tool in Settings › General. It links `kando` to the app in the first of `/usr/local/bin`, `/opt/homebrew/bin` and `~/.local/bin` it can write to, without asking for an administrator password, and never replaces a `kando` of another program. Kando opened from its disk image, or from where macOS translocated it after a download, runs from a path that goes away, so the card asks you to move it first instead of installing a link that would break. Or link it yourself: `sudo ln -s /Applications/Kando.app/Contents/MacOS/Kando /usr/local/bin/kando`.
- Linux: the `.deb` and the Arch package, which the install script (see [Download](#download)) installs too, put the app in `/opt/kando` and add `/usr/bin/kando`, a link to it.
- Windows: Kando cannot install the command, as making a link on Windows needs administrator rights or developer mode. Under Command-Line Tool, Settings › General names the folder that holds `Kando.exe`; add that folder to `PATH`, and `kando` in a terminal runs it, as Windows ignores the case of file names.

| Command | What it does |
| --- | --- |
| `kando status` | Shows the open library, the programs and models in use, and whether a job can start, or what is missing, and lists every library Kando knows with how many films it holds, the open one marked. |
| `kando list [--source S] [--language L] [query]` | Lists the library's films, newest first, with their ids. `--source` keeps one source (`youtube`, `bilibili`, `local` or another site's name); `--language` keeps the films heard in a language, by its code (`ja`, `en`), as the sidebar's languages do; the query keeps the films whose title contains it. |
| `kando show <film-id>` | Shows one film: its source, stage, the paths of its video and subtitles, the language heard in it, how many lines are untranslated and, for a film that was not translated at all, why, and how far you have watched it. A job's id names the film it makes, and a video's path names its film. |
| `kando subtitles <film-id> [--format srt\|text\|json] [--original\|--translation] [--from T] [--to T] [--until watched]` | Prints a film's subtitles, as SubRip (the default), one line per subtitle (`text`, `[hh:mm:ss] translation \| original`) or JSON, both languages or only one. `--from` and `--to` keep the lines that start between them (seconds, `mm:ss` or `hh:mm:ss`); `--until watched` keeps only the lines up to how far you have played the film. |
| `kando search <words> [--film ID] [--until watched] [--limit N]` | Finds the subtitle lines that contain the words, in the original or the translation, across the library or in one film, with each line's film and time. `--until watched` keeps only what you have watched. |
| `kando jobs [job-id]` | Lists the jobs: the running one, the waiting ones, then the finished ones; with an id, shows that job alone. |
| `kando add <link-or-file>... [--wait] [--yes]` | Queues links, local video files and folders, as Start Processing and dropping them on the window do, and prints each job's id. Relative paths are taken from the current directory. A playlist or channel link adds its videos (a channel's 50 most recent), and a folder the videos in it and in the folders directly in it, in their names' order, without those the library has, after saying what it holds and asking; `--yes` adds them without asking, and without a terminal to ask on it is needed. Without an AI service set up, it says the subtitles will be in the original language only. |
| `kando cancel <job-id>` | Stops a running job, or takes a waiting one out of the queue. |
| `kando retry <job-id> [--wait]` | Queues a failed, canceled or finished job again under the same id, as Retry and Process Again do, without changing what the window shows. A finished film is translated again into the language its subtitles are in, or into the target language set in Kando if it was not translated. A running or waiting job is refused. When processing a finished film again fails or is canceled, the film keeps the subtitles it had, and the job is reported as failed or canceled. |
| `kando translate <film-id> [--wait]` | Translates the lines a finished film's translation left untranslated, as Translate Missing Lines does, without downloading or transcribing it again: every line of a film that was not translated at all. A film with no untranslated line, or still being processed, is refused. |
| `kando remove <job-id>` | Takes a job off the library, as Remove does, stopping it first when it is running. Its files stay on disk. |
| `kando trash <film-id>` | Moves a film's video, subtitles and folder to the Trash and takes it off the library, as Remove from Library… does; its job, where it stopped and its saved lines go with it. A film whose video is kept outside the library only leaves the library, and its video stays where it is. A film still being processed is refused. |
| `kando rename <film-id> (<title> \| --reset)` | Gives a film the title Kando shows for it, as Rename… does; its files keep their names. `--reset` drops that title, so the film shows the one its site or its file gives. |
| `kando move <film-id> --to <library>` | Moves a finished film to another library Kando knows, named as `kando status` lists it or by its folder, as Move to Library does, and prints its id there and that library's folder. A film still being processed is refused. |
| `kando library [list \| open <name-or-folder>]` | Lists the libraries Kando knows, marking the open one, with how many films each holds; `open` opens one, named as it lists them or by its folder, as the library switcher does, and the other commands then work in it. A library locked with a password is opened only in the window, which asks for it; one whose drive is not connected is refused, and so is any switch while a dialog is open in the window. |
| `kando subscriptions [list \| add <link> \| check <id> \| pause <id> \| resume <id> \| remove <id>]` | Lists the library's subscriptions to channels, Bilibili spaces and collections, and playlists, with how many new videos wait in the window; `add` subscribes to one, the videos it holds now left out, `check` looks for new videos now, as Check Now does, `pause` and `resume` stop and start its checks, and `remove` unsubscribes, the videos it added staying in the library. A subscription that adds by itself queues at most 3 new videos a check; the rest wait on its page. |
| `kando sites [query] [--limit N]` | Searches the websites Kando downloads from, by name, domain or a video link. |
| `kando open [film-id] [--at T]` | Brings Kando to the front, showing a film, or the library without an id. `--at` plays the film from that time of its subtitles, such as a line `kando search` found. A film still being processed plays once its video is on disk, or a link's sound, which it plays until its video is, as its card's Watch does; one that cannot be watched yet shows the library instead, with a note. While a dialog is open in the window, it fails and changes nothing. |
| `kando plugin (validate <file-or-folder> \| list \| install <file>) [--json]` | Works without the app. `validate` checks a plugin pack, a `.zip` file or a folder, against the pack format and prints its id, kind, version, name and content hash, or why it is refused; for a script plugin it also verifies its signature against Kando's official key and prints where it comes from and who signed it (a plugin packed in developer mode is verified only in the app, which keeps the developer key). `list` lists the packs in the `plugins` folder beside `settings.json`, whether each is on, and the folders there that are not valid packs. `install` checks a pack file the same way and hands it to Kando, which shows what it is and installs it only once you confirm, the next time it starts or comes to the front. Packs are also installed from Settings › Plugins. |
| `kando plugin index <folder> --base <url> [--out <file>] [--json]` | Works without the app; for whoever publishes Kando's plugin directory. Checks every pack file in the folder (`.zip`, `.kandopack`, `.kandoplugin`) the way Kando installs it, verifies script plugins against Kando's official key, and writes the directory's index listing each with its size, SHA-256 and its address under `--base` (https only), signed with the index key whose secret is read from the `KANDO_PLUGINS_INDEX_KEY` environment variable, never from a flag or a file. One pack that does not pass stops it, naming the file. Kando shows the signed directory in Settings › Plugins › Browse Plugins. |
| `kando mcp` | Serves MCP on standard input and output (see below). |
| `kando version` | Prints the version. |
| `kando help [command]` | Lists the commands, or shows one command's usage and its flags. |

A command that needs the app connects to it through a socket, `kando.sock` in the folder that holds `settings.json` (`~/Library/Application Support/Kando/kando.sock` on macOS, `~/.config/Kando/kando.sock` on Linux, `%AppData%\Kando\kando.sock` on Windows); `KANDO_SOCKET` sets another path, which a second copy of Kando also needs, with its own `HOME` (see [Configuration](#configuration)). When Kando is not running, the command starts it in the background, prints `Starting Kando…` to standard error, and waits up to 30 seconds for it. Adding videos needs what Start Processing needs, such as an open library, the programs and a whisper model; when something is missing, `kando add` fails with the message the window shows for it.

Every command that talks to the app takes `--json`, which prints the app's answer as JSON instead of text, and an error as `{"error": {"code": ..., "message": ...}}` on standard output. The command line, the MCP server and the app's answers to them are in English whatever language the window shows; titles, target languages and other names stay as they are. `kando add` exits with 1 when a source could not be added; a video the library already has counts as added, so it prints that video's job, waits for it with `--wait`, and running the same command again succeeds. With `--wait` it stays until every added job is complete or failed, printing a line whenever one's stage or progress changes, and also exits with 1 when any of them failed, or completed without translating its film, as when the AI service refused its key: that job's line says `complete, not translated` and why, and `kando translate` translates it once that is fixed; with `--json` the progress goes to standard error and the jobs as they ended to standard output, each with `translation_error` and its count of `untranslated` lines. `kando retry --wait` and `kando translate --wait` wait for the job they queued in the same way. Exit codes are 0 for success, 1 for a failure, 2 for a command used wrongly, 3 when Kando is not ready (no library is open, or something a job needs is missing), 4 when no film or job has the id, and 5 when Kando is not running and could not be started.

`kando mcp` is an MCP server on standard input and output. Its tools start Kando the same way when it is not running:

| Tool | What it does |
| --- | --- |
| `kando_status` | The app's version, the open library, whether a job can start and what is missing, the programs, the speech and translation models, the target language, the running job and how many wait, and every library Kando knows with how many films it holds. The other tools see only the open library. |
| `kando_list_films` | The open library's films, newest first, filtered by `source`, by words of the title (`query`) or by the language heard in them (`spoken_language`). |
| `kando_get_film` | One film by its id, by the id of the job that makes it, or by its video's path: its stage, target language, the language heard in it (`spoken_language`) and the one the user named (`speech_language`), how many lines are `untranslated` and, for a film that was not translated at all, why (`translation_error`), the paths of its video and subtitles, and how far it was watched (`resume_ms`, `watched_ms`). |
| `kando_get_subtitles` | A finished film's subtitles with timestamps, both languages or one (`which`), as compact text or SRT (`format`). `from_ms` and `to_ms` read part of the film, `until: "watched"` only what the user has watched, and `max_cues` a page at a time, with `next_from_ms` to read on. |
| `kando_search_subtitles` | The subtitle lines that contain `query`, across the library or in one film (`film_id`), each with its film and `start_ms`, which `kando_open` takes as `at_ms` (50 lines unless `limit` is set; `until: "watched"` as above). |
| `kando_add_videos` | Queues links and local video files; returns the jobs, why each source that was not added was skipped, and a `note` when their subtitles will not be translated, as without an AI service. A video the library already has comes back under `skipped` with its `job_id`, `stage` and `film_id`, so asking again is safe. A playlist or channel link, or a folder, is skipped: list it with `kando_list_playlist` and add its videos. |
| `kando_list_playlist` | The videos of a playlist or channel link (a channel's 50 most recent), or of a local folder as dropping it adds them, with their links, titles, durations and whether the library has them, so the agent can say how many there are before adding them. |
| `kando_list_jobs` | The jobs, with their stage, progress, status, error, and once complete the film id, file paths, `untranslated` lines and `translation_error` for one that completed without translating its film. A job that processed a finished film again and failed or was canceled is `failed`, its film kept as it was. |
| `kando_get_job` | One job by its id, as `kando_list_jobs` lists it; poll it to follow a job. |
| `kando_cancel_job` | Stops a running job, or takes a waiting one out of the queue. |
| `kando_retry_job` | Queues a failed, canceled or finished job again under the same id; returns the job. |
| `kando_translate_film` | Translates the lines a finished film's translation left untranslated, every line of one that was not translated; returns its job. |
| `kando_remove_job` | Takes a job off the library, stopping it first when it is running; its files stay on disk. |
| `kando_move_film` | Moves a finished film to another library Kando knows (`to`, its name or its folder), with its files, its job, where it stopped, its subtitle delay and place, its title and its saved lines; returns its id there. |
| `kando_rename_film` | Gives a film the title Kando shows for it (`title`), or without one drops that title; its files keep their names. Returns the film. |
| `kando_trash_film` | Moves a film's files to the Trash and takes it off the library; `trashed` is false for a film whose video is kept outside the library, which only leaves it. A film still being processed is refused. |
| `kando_open_library` | Opens another library Kando knows (`library`, its name or its folder), which the window and every other tool then work in; returns it with how many films it holds. A locked library is refused, as only the window takes its password. |
| `kando_list_subscriptions` | The open library's subscriptions, with their rules, state, last check and the new videos waiting for the user. |
| `kando_subscribe` | Subscribes the open library to a channel, a Bilibili space or collection, or a playlist; the videos there now are left out. A list it follows already comes back with `already`. |
| `kando_check_subscription` | Checks a subscription for new videos now; returns how many were new, `queued` (at most `add_per_check` for one that adds by itself), `held` waiting for the user and `skipped` by its rules. |
| `kando_pause_subscription` | Pauses a subscription (`paused: true`) so it is not checked, or resumes it; returns it. |
| `kando_unsubscribe` | Removes a subscription; the videos it added stay in the library. Returns it as it was. |
| `kando_search_sites` | Searches the websites Kando downloads from, by name, domain or a video link (20 results unless `limit` is set). |
| `kando_open` | Brings the Kando window to the front, showing a film or the library, from a line of the film when `at_ms` is set. `shown` and `reason` say what it shows: a film still being processed plays once its video is on disk, or a link's sound, which it plays until its video is, and one that cannot be watched yet shows the library (`in_queue`). While a dialog is open in the window, it fails with `not_ready`. |

Add it to Claude Code with the path of the program, `kando` once it is on `PATH`:

```sh
claude mcp add kando -- /Applications/Kando.app/Contents/MacOS/Kando mcp
```

Other MCP clients take the same command in their `mcpServers` setting:

```json
{
  "mcpServers": {
    "kando": {
      "command": "/Applications/Kando.app/Contents/MacOS/Kando",
      "args": ["mcp"]
    }
  }
}
```

The landing page, [kando.yldm.ai](https://kando.yldm.ai), gives browser agents WebMCP tools in browsers that support WebMCP: `search_supported_sites` checks whether Kando downloads from a website, `get_download` gives the download link for a system, `get_started` returns the setup steps, and `list_features` lists what Kando does.

## Browser extension

Kando's extension puts the same Download Video and + buttons as Kando's own browser into the pages of YouTube, bilibili and the other video sites Kando's browser knows, in Chrome, Edge, Brave, Vivaldi, Arc, Chromium or Firefox, where you are signed in. The toolbar button adds the tab's video or shows it in Kando, and the menu on a link to a video has Add Video to Kando. The extension talks only to Kando on your computer, through native messaging, and opens Kando when it is not running.

1. In Settings › General › Browser Extension, click Connect. Kando registers itself with the browsers it finds (Disconnect undoes it).
2. Click Show Extension Folder, then load that folder: in Chrome and Edge, Extensions › Developer mode › Load unpacked; in Firefox, `about:debugging` › This Firefox › Load Temporary Add-on, picking its `manifest.json`. Firefox removes a temporary add-on when it quits.

Listings in the Chrome Web Store and on addons.mozilla.org are to come. Each release also attaches the extension zipped for Chromium browsers and for Firefox.

## Configuration

Everything below except the Google client id and secret and `KANDO_SOCKET` can also be set in the app (the library from the sidebar, the rest in Settings). An environment variable, when set, takes the place of the value saved in the app.

| Variable | Default | Meaning |
| --- | --- | --- |
| `KANDO_WHISPER_MODEL` | the model chosen in Settings › Speech Recognition | Path of a whisper.cpp ggml model file, such as `ggml-small.bin`. |
| `KANDO_LLM_BASE_URL` | EveryAPI, `https://api.everyapi.ai/v1` | Base URL of an OpenAI-compatible provider, such as `https://api.openai.com/v1`, or `http://localhost:11434/v1` for Ollama. When it is set, the signed-in EveryAPI account is not used. |
| `KANDO_LLM_MODEL` | `claude-haiku-5-5` on EveryAPI | Translation model. With a custom provider there is no default: set it here or in Settings › AI Service. |
| `KANDO_LLM_API_KEY` | none | Bearer token for the translation provider. It overrides `EVERYAPI_API_KEY`, the API Key in settings and any EveryAPI sign-in. |
| `EVERYAPI_API_KEY` | none | EveryAPI key, used when `KANDO_LLM_BASE_URL` is unset and `KANDO_LLM_API_KEY` is empty, instead of the API Key in settings or a sign-in. |
| `KANDO_OUTPUT_DIR` | the library opened last | Library folder to open at launch, where new videos and subtitles go. |
| `KANDO_SOCKET` | `kando.sock` beside `settings.json` | Path of the socket the app listens on and the `kando` command line and `kando mcp` connect to. Set it to the same path for the app and for the commands. Only one copy of Kando runs for a user, and launching another brings the first one forward. On macOS a copy started with `KANDO_SOCKET` set is a second copy on purpose, as for development, and needs its own `HOME` too, so that it keeps its own library and settings; on Windows and Linux such a copy is handed to the running one for now ([nsgo-dev/nsgo#332](https://github.com/nsgo-dev/nsgo/issues/332)), so quit your own Kando first. See [Command line and MCP](#command-line-and-mcp). |
| `KANDO_GOOGLE_CLIENT_ID` | none | Google OAuth client id for signing in on Settings › Account & Upload. Without it the account card is hidden. It is never saved to the settings file. |
| `KANDO_GOOGLE_CLIENT_SECRET` | none | Optional client secret for the same OAuth client. |
| `KANDO_STORAGE` | `r2` | Where uploads go: `r2`, `s3` (or `aws`), `oss` (or `aliyun`), `cos` (or `tencent`), `compat` (or `s3compat`). Any other value means R2. |
| `KANDO_R2_ENDPOINT` | none | Cloudflare R2: an account id or a full `https://` endpoint. |
| `KANDO_R2_BUCKET`, `KANDO_R2_ACCESS_KEY`, `KANDO_R2_SECRET` | none | Cloudflare R2 bucket and keys. |
| `KANDO_S3_REGION` | none | Amazon S3 region name, such as `ap-northeast-1`. |
| `KANDO_S3_BUCKET`, `KANDO_S3_ACCESS_KEY`, `KANDO_S3_SECRET` | none | Amazon S3 bucket and keys. |
| `KANDO_OSS_REGION` | none | Alibaba Cloud OSS region name, such as `cn-hangzhou` (`cn-hangzhou-internal` for the internal network). |
| `KANDO_OSS_BUCKET`, `KANDO_OSS_ACCESS_KEY`, `KANDO_OSS_SECRET` | none | Alibaba Cloud OSS bucket and keys. |
| `KANDO_COS_REGION` | none | Tencent Cloud COS region name, such as `ap-guangzhou`. |
| `KANDO_COS_BUCKET`, `KANDO_COS_ACCESS_KEY`, `KANDO_COS_SECRET` | none | Tencent Cloud COS bucket (its name includes the APPID, such as `video-1250000000`), SecretId and SecretKey. |
| `KANDO_S3COMPAT_ENDPOINT` | none | Full `https://` or `http://` endpoint of another S3-compatible store, such as a MinIO server on your network. |
| `KANDO_S3COMPAT_REGION` | none | Signing region of that store; MinIO usually uses `us-east-1`. |
| `KANDO_S3COMPAT_BUCKET`, `KANDO_S3COMPAT_ACCESS_KEY`, `KANDO_S3COMPAT_SECRET` | none | Bucket and keys of that store. |
| `KANDO_S3COMPAT_PATH_STYLE` | off | `1`, `true`, `yes` or `on` turns on path-style addressing, which MinIO needs; `0`, `false`, `no` or `off` turns it off. |

Uploading is manual: open a film and click Upload to R2 (or the store you chose) in the player. Kando uploads the video and its bilingual subtitles under `kando/<library>/<film folder>/<file>`, or under `<Google account email>/<library>/<film folder>/<file>` when signed in with Google; signing in is optional. Videos are never uploaded automatically. An upload has no time limit: it runs until it is sent or canceled, and gives up when the storage takes no data for a minute. A file over 5 GiB, more than one upload can store, fails before anything is sent. A failed upload says why, such as wrong keys, a missing bucket, a wrong region or no network, with Open Settings when a setting is the cause, and the log file gets the whole error.

## Libraries and settings

A library is a folder whose name ends in `.kando`. Each downloaded film gets its own folder inside it, `<title> [<video id>]/`, holding `video.mp4`, `cover.jpg`, `video.srt` and `video.bilingual.srt`. They are ordinary files: Kando watches the library folder, so videos added or removed in Finder or a file manager show up in the library. On macOS a `.kando` folder gets a folder icon with the Kando mark in Finder. The lines you save are kept in `saved-lines.json` at the top of the library folder, with when each is next due for review, so they move with the library.

Move to Library, in a film's ⋯ and in the File menu while it is open, moves the film to another library Kando knows: its folder, or its video, subtitles and the files Kando keeps beside them, moves into the other library's folder, renamed with a number when the name is taken there, and its job, where it stopped, its subtitle delay and place, the title given to it and its saved lines go with it. To a library on another drive it is copied first, with its progress in the message bar, and stays where it was if the copy fails or is canceled. A local video outside the library folder stays where it is and moves only in the list. A film still being processed cannot be moved. The message bar then opens the other library or undoes the move.

Removing a film from the library moves the film's folder to the Trash, or only its video and subtitles when that folder holds other videos or folders too; a local video outside the library folder stays where it is and only leaves the list. Removing a library from the list leaves its folder on disk.

Several films can be selected at once, in the posters or in the list, as in Finder: ⌘-click (Ctrl-click on Windows and Linux) adds a film or leaves it out, ⇧-click selects the films up to it, ⇧↑ and ⇧↓ grow or shrink the list's selection, ⌘A selects every film shown and Esc selects none. A plain click on a poster still opens its film. A right click or ⋯ on one of the selected films, and the File menu, then act on them all: Mark as Watched or Unwatched, Process Again, Translate Again Into, Move to Library and Remove from Library, confirmed once for them all with how many they are. Each film is done or queued as it would be alone, one after another; one that cannot be leaves the others to go on, and the message bar says once how many were done and why the first that was not. When the films selected are every video in a folder, they move or go to the Trash with that folder. Undo after moving several moves them all back.

Kando keeps its own files in the user config directory, `~/Library/Application Support/Kando` on macOS, `%AppData%\Kando` on Windows and `~/.config/Kando` on Linux:

- `library.json`: the jobs, finished and in progress, and where each video stopped playing.
- `settings.json`: the settings, including the API key of each AI service you used, the object storage keys and the Google refresh token, in plain text, and the windows' sizes and positions. The file is readable only by your user.
- `models/`: whisper models downloaded in Settings › Speech Recognition, and the Silero voice activity model Kando writes there the first time it hears a video, with, in `novoice/`, what whisper says over sound with no voice in it, by model and language.

Cover images of videos that are not named `video.*` are cached in `~/Library/Caches/Kando/posters` on macOS, `%LocalAppData%\Kando\posters` on Windows and `~/.cache/Kando/posters` on Linux.

### Private libraries

A library can have a password: Set Password… in the library switcher's menu gives it one, and Change Password… and Remove Password… there ask for it first. Kando asks for the password before it shows the library, when you switch to it and when it starts with that library open, and locks it again when you quit, when another library opens, and with File › Lock Now. While it is locked, nothing of its films shows: not in the window, notifications, the Dock badge or Now Playing, and the command line and the MCP server answer that it is locked. Paired phones do not see it, and moving a film into it asks for its password.

This is a lock in Kando, not encryption. The library's videos and subtitles stay ordinary files that Finder or any other app opens, and the lock is kept on this computer in `library.json` as a salted PBKDF2-SHA256 key of the password, never the password itself, so a copy of the library folder on another computer opens without it, and anyone who can edit `library.json` can remove it. A forgotten password cannot be recovered; with Kando closed, deleting the library's entry under `locks` in `library.json` removes the lock.

## Upgrading from LingoCut

Kando was called LingoCut, and nothing reads the old names. To keep your libraries and settings:

1. Quit the app.
2. Rename the config folder from `LingoCut` to `Kando`: `~/Library/Application Support/LingoCut` on macOS, `%AppData%\LingoCut` on Windows, `~/.config/LingoCut` on Linux. It holds `library.json`, `settings.json`, `window-state.json` and the downloaded models.
3. Rename each library from `X.lingocut` to `X.kando`, after renaming the config folder and before launching. On macOS and Linux the saved inodes let the app follow every renamed library. On Windows the app can only match one missing library to one new `.kando` folder in the same parent folder, so rename one library per folder at a time and launch the app once after each rename.
4. Rename each environment variable from `LINGOCUT_*` to `KANDO_*`.
5. Launch Kando and choose the speech model again in Settings › Speech Recognition: the model file moved with the folder and shows as downloaded, but the saved choice still points at the old path.
6. Delete what is left of the old name: `lingocut.app` and `lingocut Dev.app`; the poster cache `~/Library/Caches/LingoCut` (`%LocalAppData%\LingoCut` on Windows, `~/.cache/LingoCut` on Linux); on Linux the lowercase `~/.config/lingocut`; and, if you ran `make dev`, `~/Library/Application Support/lingocut Dev`.

## Development

Requires Go 1.27.5 or later.

```sh
make test   # go test for packages/core, packages/media and apps/kando
make dev    # run the app with live reload
make build  # build the app for this platform into apps/kando/build
```

`make dev` runs `go tool nsgo dev apps/kando`, which builds the app, opens it, and builds and restarts it each time you save a Go file.

The screenshot tests run the main scenes from a fixed demo library, in an empty fake home folder with fake `ffmpeg`, `yt-dlp` and `whisper-cli`, so they do not read your settings, libraries or tools. `go test` runs them headless, where they play each scene and check it but draw no pictures, as NSGo's headless tester renders no pixels; they are skipped unless `KANDO_SCREENSHOTS` is set:

```sh
KANDO_SCREENSHOTS=1 go test ./apps/kando/... -run TestScreenshots
```

The PNG files come from the same tests run in real windows on macOS, which saves them in `apps/kando/.nsgo/test/screenshots/macos/`:

```sh
go tool nsgo test -target macos -run TestScreenshots -env KANDO_SCREENSHOTS=1 apps/kando
```

`KANDO_SCREENSHOTS_LANG` (`en`, `zh-Hans`, `zh-Hant`, `ja` or `ko`, given with another `-env`) renders them in that interface language, with a demo library for its reader; `-run TestScreenshotsReadme` renders the four pictures of the READMEs, kept in `docs/assets/<language>/`. `KANDO_SCREENSHOTS_DARK=1` renders them in the dark appearance, each saved as `<scene>-dark.png`.

Repository layout:

- `apps/kando`: the app. Each screen has its own directory (`sidebar/`, `films/`, `film/`, `settings/`, `account/`, `cheatsheet/`); `view.go` connects the window to them. `shelf/` is the job record, `cloud/` is Google sign-in and object storage upload, and `brand/` is the Finder icon of a library.
- `packages/core`: platform-independent jobs, stages and link parsing.
- `packages/media`: the media pipeline: download, transcription, translation, subtitle export, covers and libraries.

[AGENTS.md](AGENTS.md) describes how the interface is split into components and the rules each area follows; read it before changing the UI.

## CI and releases

The [CI](https://github.com/yldm-tech/Kando/actions/workflows/ci.yml) workflow builds and tests pull requests and `main`. The [Release](https://github.com/yldm-tech/Kando/actions/workflows/release.yml) workflow runs after CI passes on `main`, or by hand: it picks the next version from the Conventional Commits since the last tag, commits it to `main` as `chore(release)`, tags it, builds packages for macOS, Windows and Linux, the macOS ones signed with a Developer ID and notarized by Apple and the Windows ones signed with a Certum code signing certificate, signs the updates that installed copies of Kando download, and publishes a GitHub release with the packages and their checksums.

## License

[FSL-1.1-ALv2](LICENSE.md): free to use, change and run for any purpose except a competing product; each version becomes Apache 2.0 two years after its release.
