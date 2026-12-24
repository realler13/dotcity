package main

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"dotcity/internal/city"
	"dotcity/internal/ui"
)

type snapshotOpts struct {
	W, H        int
	T           float64
	Clock       string
	Level       float64
	Theme       city.ThemeID
	Mode        city.Mode
	ColorMode   ui.ColorMode
	View        ui.ViewMode
	StationName string
	NowPlaying  string
	OutDir      string
	Prefix      string
}

func writeSnapshot(opts snapshotOpts) error {
	hour, err := parseClockHHMM(opts.Clock)
	if err != nil {
		return err
	}
	if opts.W < 1 || opts.H < 1 || opts.W*opts.H > 2_000_000 {
		return fmt.Errorf("invalid snapshot dimensions %dx%d", opts.W, opts.H)
	}

	var bands [16]float64
	for i := range bands {
		bands[i] = opts.Level * (0.63 + 0.37*math.Cos(float64(i)*1.4+opts.T))
	}
	levels := city.Levels{
		RMS:      opts.Level,
		Peak:     math.Min(1, opts.Level*1.4),
		Bands:    bands,
		Beat:     opts.Mode == city.ModeReact && opts.Level > 0.5 && math.Mod(opts.T, 0.5) < 0.1,
		River:    opts.T * (1 + 2*opts.Level),
		HasRiver: true,
	}

	stationName := opts.StationName
	if stationName == "" {
		stationName = "Groove Salad"
	}
	nowPlaying := opts.NowPlaying
	if nowPlaying == "" {
		nowPlaying = "Boards of Canada - Dayvan Cowboy"
	}

	state := ui.State{
		View:        opts.View,
		Mode:        opts.Mode,
		Theme:       opts.Theme,
		Clock:       hour,
		Seed:        city.DefaultSeed,
		T:           opts.T,
		Playing:     true,
		Stream:      true,
		IsSomaFM:    true,
		StationID:   "groovesalad",
		StationName: stationName,
		StreamURL:   "https://somafm.com/groovesalad256.pls",
		NowPlaying:  nowPlaying,
		Volume:      70,
		Position:    time.Duration(opts.T * float64(time.Second)),
		Levels:      levels,
		Favourites:  []string{"groovesalad", "dronezone"},
		LibTab:      ui.TabFolders,
		BrowserDir:  "~/Music",
		BrowserEntries: []ui.BrowserEntry{
			{Kind: ui.EntryPlayFolder, Name: "Play this folder", Path: "~/Music", TrackCount: 14},
			{Kind: ui.EntryDir, Name: "Ambient Nights", Path: "~/Music/Ambient Nights", TrackCount: 8},
			{Kind: ui.EntryDir, Name: "Field Recordings", Path: "~/Music/Field Recordings", TrackCount: 6},
			{Kind: ui.EntryPlaylist, Name: "late-night-mix.m3u8", Path: "~/Music/late-night-mix.m3u8"},
			{Kind: ui.EntryAudio, Name: "01 Rain Over Neon.flac", Path: "~/Music/01 Rain Over Neon.flac"},
		},
		HasMusicFolder: true,
		Stations: []ui.StationItem{
			{ID: "groovesalad", Name: "Groove Salad", Genre: "ambient/chill", Description: "A nicely chilled plate of ambient/downtempo beats and grooves.", URL: "https://somafm.com/groovesalad256.pls", IsSomaFM: true},
			{ID: "dronezone", Name: "Drone Zone", Genre: "ambient/space", Description: "Served best chilled, safe with most medications. Atmospheric textures.", URL: "https://somafm.com/dronezone256.pls", IsSomaFM: true},
			{ID: "defcon", Name: "DEF CON Radio", Genre: "electronic/special", Description: "Music for Hacking. The DEF CON Year-Round Channel.", URL: "https://somafm.com/defcon256.pls", IsSomaFM: true},
			{ID: "spacestation", Name: "Space Station Soma", Genre: "electronica", Description: "Tune in, turn on, space out. Spaced-out ambient and mid-tempo electronica.", URL: "https://somafm.com/spacestation130.pls", IsSomaFM: true},
			{ID: "lush", Name: "Lush", Genre: "electronica/mellow", Description: "Sensuous and mellow female vocals, many with an electronic influence.", URL: "https://somafm.com/lush130.pls", IsSomaFM: true},
		},
	}

	grid := ui.Render(opts.W, opts.H, state)

	outDir := opts.OutDir
	if outDir == "" {
		outDir = "snapshots"
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return err
	}

	clockClean := strings.ReplaceAll(opts.Clock, ":", "")
	baseName := fmt.Sprintf("%dx%d-%s-%s-%s", opts.W, opts.H, clockClean, opts.Theme, opts.Mode.String())
	switch opts.View {
	case ui.ViewStations:
		baseName += "-stations"
	case ui.ViewLibrary:
		baseName += "-library"
	}
	if opts.Prefix != "" {
		baseName = opts.Prefix + "-" + baseName
	}
	baseName = strings.ReplaceAll(baseName, " ", "-")

	txtPath := filepath.Join(outDir, baseName+".txt")
	ansPath := filepath.Join(outDir, baseName+".ans")
	if err := os.WriteFile(txtPath, []byte(ui.Lines(grid, false, opts.ColorMode)), 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(ansPath, []byte(ui.Lines(grid, true, opts.ColorMode)), 0o644); err != nil {
		return err
	}
	fmt.Println(txtPath)
	fmt.Println(ansPath)
	return nil
}

func parseClockHHMM(s string) (float64, error) {
	parts := strings.Split(s, ":")
	if len(parts) != 2 {
		return 0, fmt.Errorf("invalid clock %q (expected HH:MM)", s)
	}
	h, err1 := strconv.Atoi(parts[0])
	m, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil || h < 0 || h > 23 || m < 0 || m > 59 {
		return 0, fmt.Errorf("invalid clock %q (expected HH:MM)", s)
	}
	return float64(h) + float64(m)/60.0, nil
}
