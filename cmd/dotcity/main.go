package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"

	"dotcity/internal/city"
	"dotcity/internal/ui"
)

var version = "0.3.0"

func usage() {
	fmt.Fprintf(os.Stderr, `dotcity v%s — terminal music & radio player with the Dotfiles skyline

Usage:
  dotcity                                 Open SomaFM station list (default)
  dotcity <stream-url>                    Play an HTTP(S) MP3 stream or .pls/.m3u playlist
  dotcity <file|folder|playlist> [...]    Play local MP3, FLAC, Ogg, WAV, .m3u, .m3u8, or .pls

Flags:
  --station <id|name>   Auto-select and play a SomaFM station (e.g. groovesalad)
  --folder <dir>        Play all audio files in a local folder (recursive, natural sort)
  --playlist <file|url> Play a local .m3u/.m3u8/.pls (local paths or URLs) or remote playlist
  --url <stream>        Play an HTTP(S) MP3 stream or playlist URL
  --mode <mode>         Visual mode: calm (default), react, clock
  --theme <name>        Sky theme: dotfiles, dusk-pink, dawn, deep-blue, neon, amber
  --volume <0-100>      Initial volume percentage (default: 70)
  --mute                Start muted (volume 0, silent playback)
  --no-audio            Run without opening any audio device (silent test/demo mode)
  --clock <HH:MM>       Override local clock for sky lighting (e.g. 23:10, 07:30)
  --color <mode>        Color output: auto (default), truecolor, 256
  --snapshot            Render text & ANSI snapshots to snapshots/ and exit
  --version             Print version and exit

Keys:
  space   pause/resume     o       library (stations/favs/folders/playlists/recent)
  s       SomaFM stations  u       paste a stream URL     /  search    f  favourite
  n / b   next/previous    ← / →   seek 5s (files)        ↑ / ↓ volume / select
  p       playlist drawer  v       calm/react/clock       c  sky theme q  quit
`, version)
}

func main() {
	var (
		flagStation  = flag.String("station", "", "SomaFM station ID or name to tune immediately")
		flagFolder   = flag.String("folder", "", "local folder of audio files to play")
		flagPlaylist = flag.String("playlist", "", "local .m3u/.m3u8/.pls playlist or remote playlist URL")
		flagURL      = flag.String("url", "", "HTTP(S) stream URL to play")
		flagMode     = flag.String("mode", "calm", "visual mode: calm, react, clock")
		flagTheme    = flag.String("theme", "", "sky color theme override")
		flagVolume   = flag.Int("volume", -1, "initial volume 0-100 (default: 70)")
		flagMute     = flag.Bool("mute", false, "start muted (volume 0)")
		flagNoAudio  = flag.Bool("no-audio", false, "run without opening any audio device (silent mode)")
		flagColor    = flag.String("color", "auto", "color output: auto, truecolor, 256")
		flagVersion  = flag.Bool("version", false, "print version and exit")
		flagSnap     = flag.Bool("snapshot", false, "write snapshot .txt and .ans files and exit")
		flagSnapW    = flag.Int("w", 160, "snapshot width")
		flagSnapH    = flag.Int("h", 48, "snapshot height")
		flagSnapT    = flag.Float64("t", 12.0, "snapshot time in seconds")
		flagClock    = flag.String("clock", "", "clock override HH:MM (default: local time; snapshot defaults to 23:10)")
		flagSnapLvl  = flag.Float64("level", 0.55, "snapshot synthetic audio level 0..1")
		flagSnapView = flag.String("view", "city", "snapshot view: city, stations, library")
		flagSnapPfx  = flag.String("prefix", "", "snapshot filename prefix")
	)
	flag.Usage = usage
	flag.Parse()

	if *flagVersion {
		fmt.Printf("dotcity %s\n", version)
		return
	}

	mode := parseMode(*flagMode)
	colorMode := parseColorMode(*flagColor)

	if *flagSnap {
		theme := city.ThemeDotfiles
		if *flagTheme != "" {
			theme = city.ParseTheme(*flagTheme)
		}
		view := ui.ViewCity
		switch strings.ToLower(strings.TrimSpace(*flagSnapView)) {
		case "stations":
			view = ui.ViewStations
		case "library":
			view = ui.ViewLibrary
		}
		snapClock := *flagClock
		if snapClock == "" {
			snapClock = "23:10"
		}
		if err := writeSnapshot(snapshotOpts{
			W:         *flagSnapW,
			H:         *flagSnapH,
			T:         *flagSnapT,
			Clock:     snapClock,
			Level:     *flagSnapLvl,
			Theme:     theme,
			Mode:      mode,
			ColorMode: colorMode,
			View:      view,
			Prefix:    *flagSnapPfx,
		}); err != nil {
			fmt.Fprintf(os.Stderr, "dotcity: %v\n", err)
			os.Exit(1)
		}
		return
	}

	tracks, initialURL, initialRecent, err := resolveLaunchSources(*flagFolder, *flagPlaylist, *flagURL, flag.Args())
	if err != nil {
		fmt.Fprintf(os.Stderr, "dotcity: %v\n", err)
		os.Exit(1)
	}

	startView := ui.ViewStations
	if len(tracks) > 0 || initialURL != "" || *flagStation != "" {
		startView = ui.ViewCity
	}

	cfgPath := ui.ConfigPath()
	var themeOverride city.ThemeID
	if *flagTheme != "" {
		themeOverride = city.ParseTheme(*flagTheme)
	}

	var clockOverride float64
	var hasClockOverride bool
	if *flagClock != "" {
		clockOverride, err = parseClockHHMM(*flagClock)
		if err != nil {
			fmt.Fprintf(os.Stderr, "dotcity: %v\n", err)
			os.Exit(1)
		}
		hasClockOverride = true
	}

	app := ui.NewApp(ui.RunOptions{
		Backend:          newBackend(*flagNoAudio),
		FetchStations:    fetchSomaFM,
		Tracks:           tracks,
		InitialURL:       initialURL,
		InitialStation:   *flagStation,
		InitialRecent:    initialRecent,
		ConfigPath:       cfgPath,
		ThemeOverride:    themeOverride,
		ClockOverride:    clockOverride,
		HasClockOverride: hasClockOverride,
		InitialVolume:    *flagVolume,
		HasInitialVolume: *flagVolume >= 0,
		Mute:             *flagMute || *flagNoAudio,
		ColorMode:        colorMode,
		StartView:        startView,
		Mode:             mode,
		FPS:              20,
	})

	if err := app.Run(context.Background()); err != nil {
		fmt.Fprintf(os.Stderr, "dotcity: %v\n", err)
		os.Exit(1)
	}
}

func parseMode(s string) city.Mode {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "react":
		return city.ModeReact
	case "clock", "clock only", "clock-only":
		return city.ModeClockOnly
	default:
		return city.ModeCalm
	}
}

func parseColorMode(s string) ui.ColorMode {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "truecolor", "24bit":
		return ui.ColorTruecolor
	case "256":
		return ui.Color256
	default:
		return ui.DetectColorMode()
	}
}
