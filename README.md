# dotcity

A single-binary terminal music and internet radio player with the animated skyline from the film *Dotfiles*.

![dotcity night skyline playing SomaFM Groove Salad](media/dotcity-night.png)

Launch `dotcity` with no arguments to browse SomaFM stations, or point it at a stream URL, a local music folder, or a playlist. As the music plays, apartment lights warm up and fade down slowly over seconds while the moon or sun, drifting birds, passing train, transmitter spire, and river reflections follow your local clock and the sound.

No runtime or external tools are required. No Node.js, no mpv, no FFmpeg. Audio decoding, playback, and frequency metering all run inside one native binary.

## Install

### Download a prebuilt binary

Grab the latest archive for your platform (`linux/amd64`, `linux/arm64`, or `darwin/arm64`) from the [GitHub Releases](https://github.com/realler13/dotcity/releases) page, unpack it, and put `dotcity` on your `PATH`:

```bash
tar -xzf dotcity-v0.3.1-linux-amd64.tar.gz
cd dotcity-v0.3.1-linux-amd64
./dotcity
```

**On a Mac:** the program is not signed with an Apple developer certificate, so macOS stops a copy that was downloaded with a browser. After unpacking, clear the download mark once:

```bash
xattr -d com.apple.quarantine ./dotcity
```

Or build it yourself with Go, as below.

### Build or install with Go

Requires Go 1.27.4 or newer (no CGo needed on Linux or macOS):

```bash
git clone https://github.com/realler13/dotcity.git
cd dotcity
go install ./cmd/dotcity
```

Or build a binary right in the repository:

```bash
go build ./cmd/dotcity
./dotcity
```

Use a UTF-8 terminal with a monospace font that supports box-drawing and block characters (truecolor recommended; 256-color terminals are supported automatically). Any window size works, from wide monitors down to 40x12 and smaller, with live redraw on resize.

## Usage

### Internet radio (default)

Run `dotcity` with no arguments to open the SomaFM station list:

```bash
dotcity
```

Press `Enter` on any station to tune in and open the skyline. Press `/` to search stations, `f` to save favourites, or `u` at any time to paste an HTTP/HTTPS stream URL (MP3 Icecast/Shoutcast, `.pls`, or `.m3u`).

You can also start directly on a station or stream URL, or run silently with `--mute` / `--no-audio` or a custom `--volume <0-100>`:

```bash
dotcity --station groovesalad
dotcity --station groovesalad --volume 40
dotcity --station groovesalad --mute
dotcity --no-audio --clock 23:10
dotcity --url https://somafm.com/dronezone256.pls
dotcity https://somafm.com/defcon256.pls
```

### Local folders and playlists

Play local MP3, FLAC, Ogg Vorbis, and WAV files, folders (walked recursively in natural filename order), or local `.m3u`, `.m3u8`, and `.pls` playlists. Local playlists can freely mix relative or absolute file paths and HTTP(S) stream URLs in the same queue:

```bash
dotcity ~/Music
dotcity --folder ~/Music/Ambient
dotcity --playlist ~/Music/late-night.m3u8
dotcity ./album/01-intro.flac ./album/02-water.mp3
```

### In-app Library (`o`)

Press `o` from anywhere in the app to open the Library screen with five tabs (`Tab` / `Shift+Tab` or `1` through `5`):

1. **Stations**: live SomaFM channel list with `/` search.
2. **Favourites**: your starred stations.
3. **Folders**: simple folder browser starting at your configured music folder (default `~/Music`, then `$HOME`). Press `Enter` to play a leaf folder or playlist (or open a parent folder), `→` to browse inside any folder, `p` to play a highlighted folder recursively, `Backspace` to go up, and `m` to save the current folder as your default music folder.
4. **Playlists**: local `.m3u`, `.m3u8`, and `.pls` files found under your music folder or recent history.
5. **Recent**: recently opened folders, playlists, and stream URLs.

Settings, favourites, sky theme, default music folder, and recent items are stored in `~/.config/dotcity/config.json`.

### Keys

| Key | Action |
| --- | --- |
| `Space` | Pause or resume playback |
| `o` | Open or close the Library (Stations, Favourites, Folders, Playlists, Recent) |
| `s` | Toggle the SomaFM station list |
| `u` | Paste or type a stream URL |
| `/` | Search stations |
| `f` | Star or unstar the current or selected station |
| `n` / `b` | Next or previous track (or next/previous station in radio mode) |
| `←` / `→` | Seek 5 seconds back or forward (local files) |
| `↑` / `↓` | Volume up or down by 5% (or move selection in lists) |
| `p` | Show or hide the playlist drawer (or play highlighted folder in Library) |
| `v` | Cycle visual mode: `calm` (default), `react`, `clock only` |
| `c` | Cycle sky colour theme (saved to config) |
| `q` or `Ctrl+C` | Quit cleanly and restore the terminal |

### Calm mode and sky themes

`dotcity` starts in **calm** mode: window lights crossfade gently over roughly two seconds, global transitions are capped to a few changes per second, and the skyline swells softly with the music. **React** mode gives livelier movement while still staying well under 3 flashes per second (WCAG 2.3.1). **Clock only** drives the scene from local time alone.

The sky shifts naturally at `05:00` (dawn), `08:00` (day), `17:00` (dusk), and `20:00` (night) local time. Press `c` to cycle six sky themes, or pass `--theme` (and optional `--clock HH:MM`):

- `dotfiles` (default night film palette)
- `dusk-pink`
- `dawn`
- `deep-blue`
- `neon`
- `amber`

![dotcity dusk pink sky theme](media/dotcity-dusk-pink.png)

## SomaFM credit

Built-in internet radio channels are provided by [SomaFM](https://somafm.com/), listener-supported, commercial-free underground radio. If you enjoy listening, please support them directly at <https://somafm.com/support/>. `dotcity` connects directly to SomaFM's public channel directory and streams and never re-streams audio.

## Companion to *Dotfiles*

The skyline, character architecture, and default palette are adapted from the music video [*Dotfiles*](https://youtu.be/lS5REo_uIVk) by Slop Tape. More AI music videos: [sloptape.com](https://sloptape.com).

## Made with

Built with **agy** (Gemini) and **Codex**, directed by **Denis**.

## Development and tests

```bash
go test -race ./...
```

Tests cover MP3, FLAC, Ogg Vorbis, and WAV decoding, ICY metadata and playlist parsing, deterministic skyline seeds, WCAG contrast across all six sky themes, the WCAG 2.3.1 flash-rate limit (< 3 flashes/s), and responsive layouts at `160x48`, `80x24`, `40x12`, and smaller.

## License

Available under the [MIT License](LICENSE). Third-party Go module notices are listed in [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).
