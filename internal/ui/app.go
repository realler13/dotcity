package ui

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"dotcity/internal/city"
)

// PlaybackSnapshot decouples internal/ui from internal/audio's concrete struct.
type PlaybackSnapshot struct {
	Playing, Paused, Stream, Reconnecting, Ended bool
	Position, Duration                           time.Duration
	Volume                                       int
	Station, Title                               string
	Level                                        float64
	Bands                                        [16]float64
	Err                                          error
}

// Backend is the audio engine interface consumed by the UI.
// Matches internal/audio/API.md one-to-one.
type Backend interface {
	PlayFile(path string) error
	PlayStream(url string, onTitle func(string)) error
	Pause()
	Resume()
	Stop()
	SetVolume(percent int)
	Seek(delta time.Duration) error
	Snapshot() PlaybackSnapshot
}

// StationFetcher retrieves available radio stations off the UI thread.
type StationFetcher func(ctx context.Context) ([]StationItem, error)

// RunOptions configures an interactive App session.
type RunOptions struct {
	Backend          Backend
	FetchStations    StationFetcher
	Tracks           []TrackItem  // Optional local files / parsed playlist queue (mixed files + URLs)
	InitialURL       string       // Optional direct stream URL
	InitialStation   string       // Optional station ID/name to auto-select & play (e.g. --station)
	InitialRecent    *RecentItem  // Optional folder/playlist/url to record into Recent on startup
	ConfigPath       string       // Path to config.json (default ConfigPath())
	ThemeOverride    city.ThemeID // Optional startup sky theme override (does not overwrite config)
	ClockOverride    float64      // Optional fixed clock hour override when HasClockOverride is true
	HasClockOverride bool
	InitialVolume    int // Initial volume 0..100 when HasInitialVolume is true (default 70)
	HasInitialVolume bool
	Mute             bool // Start muted (volume 0, guarantees silent playback)
	ColorMode        ColorMode
	StartView        ViewMode
	Mode             city.Mode // Defaults to city.ModeCalm
	FPS              int       // Defaults to 20
}

// App manages the interactive terminal loop, live resize, and user commands.
type App struct {
	opts       RunOptions
	cfgPath    string
	cfg        Config
	state      State
	renderer   *Renderer
	prevGrid   *city.Grid
	currGrid   *city.Grid
	noticeEnd  time.Time
	stationCh  chan stationResult
	startFetch func()
}

type stationResult struct {
	stations []StationItem
	err      error
}

// NewApp initializes an interactive App.
func NewApp(opts RunOptions) *App {
	if opts.FPS <= 0 {
		opts.FPS = 20
	}
	cfgPath := opts.ConfigPath
	if cfgPath == "" {
		cfgPath = ConfigPath()
	}
	cfg := LoadConfig(cfgPath)

	if opts.InitialRecent != nil {
		cfg.AddRecent(opts.InitialRecent.Kind, opts.InitialRecent.Path, opts.InitialRecent.Label)
		_ = SaveConfig(cfgPath, cfg)
	}

	view := opts.StartView
	if len(opts.Tracks) > 0 || opts.InitialURL != "" {
		view = ViewCity
	}

	theme := cfg.Theme
	if opts.ThemeOverride != "" {
		theme = city.ParseTheme(string(opts.ThemeOverride))
	}

	startDir, hasMusicDir := cfg.DefaultMusicFolder()

	initVol := 70
	if opts.HasInitialVolume {
		initVol = clampInt(opts.InitialVolume, 0, 100)
	}
	if opts.Mute {
		initVol = 0
	}

	app := &App{
		opts:      opts,
		cfgPath:   cfgPath,
		cfg:       cfg,
		renderer:  NewRenderer(opts.ColorMode),
		stationCh: make(chan stationResult, 1),
		state: State{
			View:           view,
			Mode:           opts.Mode,
			Theme:          theme,
			Seed:           city.DefaultSeed,
			LightState:     city.NewLightState(),
			Volume:         initVol,
			Tracks:         opts.Tracks,
			Favourites:     cfg.Favourites,
			Recent:         cfg.Recent,
			LibTab:         TabFolders,
			BrowserDir:     startDir,
			HasMusicFolder: hasMusicDir,
		},
	}
	if opts.Backend != nil {
		opts.Backend.SetVolume(initVol)
	}
	return app
}

// Run starts the terminal loop and blocks until the user quits or ctx is canceled.
func (a *App) Run(ctx context.Context) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	inFD := int(os.Stdin.Fd())
	outFD := int(os.Stdout.Fd())

	var origTerm *TermState
	if IsTerminal(inFD) {
		var err error
		origTerm, err = MakeRaw(inFD)
		if err != nil {
			return fmt.Errorf("terminal raw mode: %w", err)
		}
	}

	restored := false
	restore := func() {
		if restored {
			return
		}
		restored = true
		_, _ = os.Stdout.WriteString(LeaveAltScreen)
		if origTerm != nil {
			_ = Restore(inFD, origTerm)
		}
	}
	defer restore()
	defer func() {
		if a.opts.Backend != nil {
			a.opts.Backend.Stop()
		}
	}()

	// Catch termination signals and resize events.
	sigTerm := make(chan os.Signal, 2)
	signal.Notify(sigTerm, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
	defer signal.Stop(sigTerm)

	sigWinch := make(chan os.Signal, 4)
	signal.Notify(sigWinch, syscall.SIGWINCH)
	defer signal.Stop(sigWinch)

	_, _ = os.Stdout.WriteString(EnterAltScreen)

	// Start async SomaFM station fetch if a fetcher is provided.
	a.startFetch = func() {
		if a.opts.FetchStations == nil {
			return
		}
		a.state.StationsLoading = true
		a.state.StationsErr = ""
		go func() {
			stations, err := a.opts.FetchStations(ctx)
			select {
			case a.stationCh <- stationResult{stations: stations, err: err}:
			case <-ctx.Done():
			}
		}()
	}
	if a.opts.FetchStations != nil {
		a.startFetch()
	}

	// Apply initial volume / mute BEFORE starting any playback so --mute is 100% silent from sample 0.
	if a.opts.Backend != nil {
		a.opts.Backend.SetVolume(a.state.Volume)
	}

	// Start initial playback if launched with files, playlists, or a stream URL.
	if a.opts.InitialURL != "" {
		a.playURL(a.opts.InitialURL, "", "", strings.Contains(strings.ToLower(a.opts.InitialURL), "somafm"))
	} else if len(a.state.Tracks) > 0 {
		a.playTrack(0)
	}

	keyCh := make(chan KeyEvent, 64)
	doneKeys := make(chan struct{})
	defer close(doneKeys)
	go ReadKeys(os.Stdin, keyCh, doneKeys)

	period := time.Second / time.Duration(a.opts.FPS)
	ticker := time.NewTicker(period)
	defer ticker.Stop()

	lastTick := time.Now()
	lastStaticDraw := time.Now()
	a.draw(outFD, 0)

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-sigTerm:
			return nil
		case <-sigWinch:
			a.prevGrid = nil // force full redraw on resize
			a.draw(outFD, 0)
			lastStaticDraw = time.Now()
		case res := <-a.stationCh:
			a.state.StationsLoading = false
			if res.err != nil {
				a.state.StationsErr = res.err.Error()
			} else {
				a.state.Stations = res.stations
				a.state.StationsErr = ""
				if a.opts.InitialStation != "" && !a.state.Playing {
					a.tryAutoSelectStation(a.opts.InitialStation)
				}
			}
			a.draw(outFD, 0)
			lastStaticDraw = time.Now()
		case ev := <-keyCh:
			if a.handleKey(ev) {
				return nil
			}
			a.draw(outFD, 0)
			lastStaticDraw = time.Now()
		case now := <-ticker.C:
			dt := now.Sub(lastTick).Seconds()
			lastTick = now
			// Static list screens (Stations / Library) only need 2 Hz refreshes for clock/ICY updates.
			if a.state.View != ViewCity && now.Sub(lastStaticDraw) < 500*time.Millisecond {
				continue
			}
			a.draw(outFD, dt)
			if a.state.View != ViewCity {
				lastStaticDraw = now
			}
		}
	}
}

func (a *App) tryAutoSelectStation(query string) {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return
	}
	for _, st := range a.state.Stations {
		if strings.EqualFold(st.ID, q) || strings.Contains(strings.ToLower(st.Name), q) {
			a.playStation(st)
			a.state.View = ViewCity
			return
		}
	}
}

func (a *App) setNotice(msg string) {
	a.state.Notice = msg
	a.noticeEnd = time.Now().Add(2000 * time.Millisecond)
}

func (a *App) saveConfig() {
	a.cfg.Theme = a.state.Theme
	a.cfg.Favourites = a.state.Favourites
	a.cfg.Recent = a.state.Recent
	_ = SaveConfig(a.cfgPath, a.cfg)
}

func (a *App) recordRecent(kind, path, label string) {
	a.cfg.AddRecent(kind, path, label)
	a.state.Recent = a.cfg.Recent
	a.saveConfig()
}

func (a *App) playStation(st StationItem) {
	a.state.Tracks = nil
	a.state.TrackIndex = 0
	a.state.ShowPlaylist = false
	a.playURL(st.URL, st.ID, st.Name, st.IsSomaFM)
}

func (a *App) playURL(urlStr, id, name string, isSoma bool) {
	a.state.Stream = true
	a.state.StreamURL = urlStr
	a.state.StationID = id
	a.state.StationName = name
	a.state.NowPlaying = ""
	a.state.IsSomaFM = isSoma
	a.state.ErrMsg = ""
	if a.opts.Backend == nil {
		return
	}
	if err := a.opts.Backend.PlayStream(urlStr, nil); err != nil {
		a.state.ErrMsg = err.Error()
		return
	}
	a.state.Playing = true
	a.state.Paused = false
}

func (a *App) playQueue(tracks []TrackItem, startIdx int) {
	if len(tracks) == 0 {
		return
	}
	a.state.Tracks = tracks
	a.state.ShowPlaylist = false
	a.playTrack(startIdx)
}

func (a *App) playTrack(idx int) {
	if len(a.state.Tracks) == 0 {
		return
	}
	n := len(a.state.Tracks)
	idx = ((idx % n) + n) % n
	tr := a.state.Tracks[idx]
	a.state.TrackIndex = idx
	a.state.ErrMsg = ""

	if tr.IsStream {
		isSoma := strings.Contains(strings.ToLower(tr.Path), "somafm")
		a.playURL(tr.Path, "", tr.Title, isSoma)
		return
	}

	a.state.Stream = false
	a.state.IsSomaFM = false
	a.state.StationID = ""
	a.state.StationName = ""
	a.state.StreamURL = ""
	a.state.NowPlaying = tr.Title
	if a.opts.Backend == nil {
		return
	}
	if err := a.opts.Backend.PlayFile(tr.Path); err != nil {
		a.state.ErrMsg = err.Error()
		return
	}
	a.state.Playing = true
	a.state.Paused = false
}

func (a *App) openLibrary(tab LibraryTab) {
	a.state.View = ViewLibrary
	a.state.LibTab = tab
	a.state.LibSelected = 0
	a.state.LibScroll = 0
	a.state.Searching = false
	a.refreshLibraryTab()
	a.prevGrid = nil
}

func (a *App) refreshLibraryTab() {
	switch a.state.LibTab {
	case TabStations, TabFavourites:
		if len(a.state.Stations) == 0 && !a.state.StationsLoading && a.startFetch != nil {
			a.startFetch()
		}
	case TabFolders:
		a.loadBrowserDir(a.state.BrowserDir)
	case TabPlaylists:
		root, _ := a.cfg.DefaultMusicFolder()
		a.state.LocalPlaylists = ScanLocalPlaylists(root, a.state.Recent)
	case TabRecent:
		a.state.Recent = a.cfg.Recent
	}
}

func (a *App) loadBrowserDir(dir string) {
	if dir == "" {
		dir, a.state.HasMusicFolder = a.cfg.DefaultMusicFolder()
	}
	entries, err := ReadFolderEntries(dir)
	a.state.BrowserDir = dir
	if err != nil {
		a.state.BrowserEntries = nil
		a.state.BrowserErr = err.Error()
		return
	}
	a.state.BrowserEntries = entries
	a.state.BrowserErr = ""
	a.state.LibSelected = 0
	a.state.LibScroll = 0
}

func (a *App) playFolderPath(dir string) bool {
	tracks, err := CollectFolder(dir)
	if err != nil {
		a.setNotice(err.Error())
		return false
	}
	a.recordRecent("folder", dir, filepath.Base(dir))
	a.playQueue(tracks, 0)
	a.state.View = ViewCity
	a.prevGrid = nil
	a.setNotice(fmt.Sprintf("Playing %s (%d tracks)", filepath.Base(dir), len(tracks)))
	return true
}

func (a *App) playPlaylistPath(path string) bool {
	tracks, err := ParseLocalPlaylist(path)
	if err != nil {
		a.setNotice(err.Error())
		return false
	}
	a.recordRecent("playlist", path, filepath.Base(path))
	a.playQueue(tracks, 0)
	a.state.View = ViewCity
	a.prevGrid = nil
	a.setNotice(fmt.Sprintf("Playlist %s (%d items)", filepath.Base(path), len(tracks)))
	return true
}

func (a *App) openStreamURL(raw string) bool {
	u := strings.TrimSpace(raw)
	if u == "" {
		return false
	}
	if !IsStreamURL(u) {
		a.setNotice("Expected an http:// or https:// URL")
		return false
	}
	a.state.Tracks = nil
	a.state.TrackIndex = 0
	a.state.ShowPlaylist = false
	label := NewStreamTrack(u, "").Title
	a.recordRecent("url", u, label)
	a.playURL(u, "", label, strings.Contains(strings.ToLower(u), "somafm"))
	a.state.View = ViewCity
	a.prevGrid = nil
	a.setNotice("Tuning stream: " + label)
	return true
}

func (a *App) adjustVolume(delta int) {
	if a.opts.Backend != nil {
		snap := a.opts.Backend.Snapshot()
		if snap.Volume > 0 || a.state.Volume == 0 {
			a.state.Volume = snap.Volume
		}
	}
	v := clampInt(a.state.Volume+delta, 0, 100)
	a.state.Volume = v
	if a.opts.Backend != nil {
		a.opts.Backend.SetVolume(v)
	}
	a.setNotice(fmt.Sprintf("Volume: %d%%", v))
}

func (a *App) stepStation(delta int) {
	filtered := a.state.FilteredStations()
	if len(filtered) == 0 {
		return
	}
	cur := -1
	for i, st := range filtered {
		if st.ID == a.state.StationID || a.state.StationURLMatch(st) {
			cur = i
			break
		}
	}
	next := 0
	if cur >= 0 {
		next = ((cur+delta)%len(filtered) + len(filtered)) % len(filtered)
	}
	a.state.SelectedIdx = next
	a.playStation(filtered[next])
	a.setNotice("Tuned: " + filtered[next].Name)
}

// handleKey processes one key event and returns true when the app should quit.
func (a *App) handleKey(ev KeyEvent) bool {
	if ev.Kind == KeyCtrlC {
		return true
	}

	// Stream URL paste modal (key 'u') captures all keys until Enter or Esc.
	if a.state.URLPrompt {
		a.handleURLModalKey(ev)
		return false
	}

	// Inline station search input mode (works in ViewStations and Library Stations/Favourites)
	inSearchableView := a.state.View == ViewStations ||
		(a.state.View == ViewLibrary && (a.state.LibTab == TabStations || a.state.LibTab == TabFavourites))
	if inSearchableView && a.state.Searching {
		a.handleSearchKey(ev)
		return false
	}

	// Global keys (available in every view)
	if ev.Kind == KeyRune {
		switch ev.Rune {
		case 'q', 'Q':
			return true
		case ' ':
			if a.opts.Backend != nil && a.state.Playing {
				if a.state.Paused {
					a.opts.Backend.Resume()
					a.state.Paused = false
					a.setNotice("Resumed")
				} else {
					a.opts.Backend.Pause()
					a.state.Paused = true
					a.setNotice("Paused")
				}
			}
			return false
		case 'v', 'V':
			a.state.Mode = a.state.Mode.Next()
			a.setNotice("Mode: " + a.state.Mode.String())
			return false
		case 'c', 'C':
			a.state.Theme = city.NextTheme(a.state.Theme)
			a.saveConfig()
			a.setNotice("Sky: " + city.ThemeLabel(a.state.Theme))
			return false
		case 'u', 'U':
			a.state.URLPrompt = true
			a.state.URLInput = ""
			return false
		case 'o', 'O':
			if a.state.View == ViewLibrary {
				a.state.View = ViewCity
				a.prevGrid = nil
			} else {
				a.openLibrary(a.state.LibTab)
			}
			return false
		case 's', 'S':
			if a.state.View == ViewStations {
				a.state.View = ViewCity
			} else {
				a.state.View = ViewStations
				if len(a.state.Stations) == 0 && !a.state.StationsLoading && a.startFetch != nil {
					a.startFetch()
				}
			}
			a.prevGrid = nil
			return false
		case '/':
			if a.state.View == ViewLibrary {
				if a.state.LibTab != TabStations && a.state.LibTab != TabFavourites {
					a.state.LibTab = TabStations
					a.refreshLibraryTab()
				}
				a.state.Searching = true
			} else {
				a.state.View = ViewStations
				a.state.Searching = true
				a.prevGrid = nil
			}
			return false
		case 'f', 'F':
			a.toggleCurrentFavourite()
			return false
		case '+', '=':
			a.adjustVolume(5)
			return false
		case '-':
			a.adjustVolume(-5)
			return false
		}
	}

	switch a.state.View {
	case ViewStations:
		a.handleStationsKey(ev)
	case ViewLibrary:
		a.handleLibraryKey(ev)
	default:
		a.handleCityKey(ev)
	}
	return false
}

func (a *App) handleURLModalKey(ev KeyEvent) {
	switch ev.Kind {
	case KeyEsc:
		a.state.URLPrompt = false
		a.state.URLInput = ""
		a.prevGrid = nil
	case KeyCtrlU:
		a.state.URLInput = ""
	case KeyBackspace:
		runes := []rune(a.state.URLInput)
		if len(runes) > 0 {
			a.state.URLInput = string(runes[:len(runes)-1])
		}
	case KeyEnter:
		raw := strings.TrimSpace(a.state.URLInput)
		a.state.URLPrompt = false
		a.state.URLInput = ""
		a.prevGrid = nil
		if raw != "" {
			a.openStreamURL(raw)
		}
	case KeyRune:
		if ev.Rune >= 0x20 && ev.Rune != 0x7f {
			a.state.URLInput += string(ev.Rune)
		}
	}
}

func (a *App) handleSearchKey(ev KeyEvent) {
	switch ev.Kind {
	case KeyEsc:
		a.state.Searching = false
		a.state.SearchQuery = ""
		a.state.SelectedIdx = 0
		a.state.ScrollOffset = 0
		a.state.LibSelected = 0
		a.state.LibScroll = 0
	case KeyCtrlU:
		a.state.SearchQuery = ""
		a.state.SelectedIdx = 0
		a.state.LibSelected = 0
	case KeyEnter:
		a.state.Searching = false
		if a.state.View == ViewLibrary {
			a.activateLibraryItem()
		} else {
			filtered := a.state.FilteredStations()
			if len(filtered) > 0 {
				idx := clampInt(a.state.SelectedIdx, 0, len(filtered)-1)
				a.playStation(filtered[idx])
				a.state.View = ViewCity
				a.prevGrid = nil
			}
		}
	case KeyBackspace:
		runes := []rune(a.state.SearchQuery)
		if len(runes) > 0 {
			a.state.SearchQuery = string(runes[:len(runes)-1])
			a.state.SelectedIdx = 0
			a.state.ScrollOffset = 0
			a.state.LibSelected = 0
			a.state.LibScroll = 0
		}
	case KeyUp:
		if a.state.View == ViewLibrary {
			a.moveLibrarySelection(-1)
		} else {
			a.moveSelection(-1)
		}
	case KeyDown:
		if a.state.View == ViewLibrary {
			a.moveLibrarySelection(1)
		} else {
			a.moveSelection(1)
		}
	case KeyRune:
		if ev.Rune >= 0x20 && ev.Rune != 0x7f {
			a.state.SearchQuery += string(ev.Rune)
			a.state.SelectedIdx = 0
			a.state.ScrollOffset = 0
			a.state.LibSelected = 0
			a.state.LibScroll = 0
		}
	}
}

func (a *App) handleStationsKey(ev KeyEvent) {
	switch ev.Kind {
	case KeyUp:
		a.moveSelection(-1)
	case KeyDown:
		a.moveSelection(1)
	case KeyPgUp:
		a.moveSelection(-8)
	case KeyPgDn:
		a.moveSelection(8)
	case KeyEnter:
		filtered := a.state.FilteredStations()
		if len(filtered) > 0 {
			idx := clampInt(a.state.SelectedIdx, 0, len(filtered)-1)
			a.playStation(filtered[idx])
			a.state.View = ViewCity
			a.prevGrid = nil
		}
	case KeyEsc:
		if a.state.SearchQuery != "" {
			a.state.SearchQuery = ""
			a.state.SelectedIdx = 0
			a.state.ScrollOffset = 0
		} else {
			a.state.View = ViewCity
			a.prevGrid = nil
		}
	case KeyRune:
		switch ev.Rune {
		case 'k':
			a.moveSelection(-1)
		case 'j':
			a.moveSelection(1)
		case 'r', 'R':
			if a.startFetch != nil && !a.state.StationsLoading {
				a.startFetch()
				a.setNotice("Refreshing SomaFM…")
			}
		}
	}
}

func (a *App) handleLibraryKey(ev KeyEvent) {
	switch ev.Kind {
	case KeyTab:
		a.switchLibraryTab((a.state.LibTab + 1) % libraryTabCount)
	case KeyShiftTab:
		a.switchLibraryTab((a.state.LibTab + libraryTabCount - 1) % libraryTabCount)
	case KeyLeft:
		if a.state.LibTab == TabFolders {
			a.browserGoUp()
		} else {
			a.switchLibraryTab((a.state.LibTab + libraryTabCount - 1) % libraryTabCount)
		}
	case KeyRight:
		if a.state.LibTab == TabFolders {
			a.browserEnterDir()
		} else {
			a.switchLibraryTab((a.state.LibTab + 1) % libraryTabCount)
		}
	case KeyBackspace:
		if a.state.LibTab == TabFolders {
			a.browserGoUp()
		}
	case KeyUp:
		a.moveLibrarySelection(-1)
	case KeyDown:
		a.moveLibrarySelection(1)
	case KeyPgUp:
		a.moveLibrarySelection(-8)
	case KeyPgDn:
		a.moveLibrarySelection(8)
	case KeyEnter:
		a.activateLibraryItem()
	case KeyEsc:
		if a.state.SearchQuery != "" && (a.state.LibTab == TabStations || a.state.LibTab == TabFavourites) {
			a.state.SearchQuery = ""
			a.state.LibSelected = 0
			a.state.LibScroll = 0
		} else {
			a.state.View = ViewCity
			a.prevGrid = nil
		}
	case KeyRune:
		switch ev.Rune {
		case '1':
			a.switchLibraryTab(TabStations)
		case '2':
			a.switchLibraryTab(TabFavourites)
		case '3':
			a.switchLibraryTab(TabFolders)
		case '4':
			a.switchLibraryTab(TabPlaylists)
		case '5':
			a.switchLibraryTab(TabRecent)
		case 'k':
			a.moveLibrarySelection(-1)
		case 'j':
			a.moveLibrarySelection(1)
		case 'h':
			if a.state.LibTab == TabFolders {
				a.browserGoUp()
			}
		case 'l':
			if a.state.LibTab == TabFolders {
				a.browserEnterDir()
			}
		case 'p', 'P':
			if a.state.LibTab == TabFolders {
				a.browserPlaySelectedFolder()
			}
		case 'm', 'M':
			if a.state.LibTab == TabFolders && a.state.BrowserDir != "" {
				a.cfg.MusicFolder = a.state.BrowserDir
				a.state.HasMusicFolder = true
				a.saveConfig()
				a.setNotice("Default music folder: " + ShortenHome(a.state.BrowserDir))
			}
		case 'r', 'R':
			if (a.state.LibTab == TabStations || a.state.LibTab == TabFavourites) && a.startFetch != nil && !a.state.StationsLoading {
				a.startFetch()
				a.setNotice("Refreshing SomaFM…")
			} else {
				a.refreshLibraryTab()
				a.setNotice("Refreshed")
			}
		}
	}
}

func (a *App) switchLibraryTab(tab LibraryTab) {
	a.state.LibTab = tab
	a.state.LibSelected = 0
	a.state.LibScroll = 0
	a.state.Searching = false
	a.refreshLibraryTab()
}

func (a *App) browserGoUp() {
	if a.state.BrowserDir == "" {
		return
	}
	parent := filepath.Dir(a.state.BrowserDir)
	if parent != "" && parent != a.state.BrowserDir {
		a.loadBrowserDir(parent)
	}
}

func (a *App) browserEnterDir() {
	if len(a.state.BrowserEntries) == 0 {
		return
	}
	idx := clampInt(a.state.LibSelected, 0, len(a.state.BrowserEntries)-1)
	e := a.state.BrowserEntries[idx]
	if e.Kind == EntryDir {
		a.loadBrowserDir(e.Path)
	}
}

func (a *App) browserPlaySelectedFolder() {
	if len(a.state.BrowserEntries) == 0 {
		a.playFolderPath(a.state.BrowserDir)
		return
	}
	idx := clampInt(a.state.LibSelected, 0, len(a.state.BrowserEntries)-1)
	e := a.state.BrowserEntries[idx]
	switch e.Kind {
	case EntryDir, EntryPlayFolder:
		a.playFolderPath(e.Path)
	case EntryPlaylist:
		a.playPlaylistPath(e.Path)
	default:
		a.playFolderPath(a.state.BrowserDir)
	}
}

func (a *App) activateLibraryItem() {
	switch a.state.LibTab {
	case TabStations:
		list := a.state.FilteredStations()
		if len(list) == 0 {
			return
		}
		idx := clampInt(a.state.LibSelected, 0, len(list)-1)
		a.playStation(list[idx])
		a.state.View = ViewCity
		a.prevGrid = nil

	case TabFavourites:
		list := a.state.FavouriteStations()
		if len(list) == 0 {
			return
		}
		idx := clampInt(a.state.LibSelected, 0, len(list)-1)
		a.playStation(list[idx])
		a.state.View = ViewCity
		a.prevGrid = nil

	case TabFolders:
		if len(a.state.BrowserEntries) == 0 {
			return
		}
		idx := clampInt(a.state.LibSelected, 0, len(a.state.BrowserEntries)-1)
		e := a.state.BrowserEntries[idx]
		switch e.Kind {
		case EntryPlayFolder:
			a.playFolderPath(e.Path)
		case EntryDir:
			// Leaf album folder (audio files, no nested folders) plays directly on Enter;
			// container folders open so the user can browse inside.
			if e.TrackCount > 0 && !e.HasSubdirs {
				a.playFolderPath(e.Path)
			} else {
				a.loadBrowserDir(e.Path)
			}
		case EntryPlaylist:
			a.playPlaylistPath(e.Path)
		case EntryAudio:
			// Play all audio files in current folder starting at the selected track.
			tracks, err := CollectFolder(a.state.BrowserDir)
			if err != nil {
				a.setNotice(err.Error())
				return
			}
			startIdx := 0
			absSel, _ := filepath.Abs(e.Path)
			for i, tr := range tracks {
				if tr.Path == absSel || tr.Path == e.Path {
					startIdx = i
					break
				}
			}
			a.recordRecent("folder", a.state.BrowserDir, filepath.Base(a.state.BrowserDir))
			a.playQueue(tracks, startIdx)
			a.state.View = ViewCity
			a.prevGrid = nil
		}

	case TabPlaylists:
		if len(a.state.LocalPlaylists) == 0 {
			return
		}
		idx := clampInt(a.state.LibSelected, 0, len(a.state.LocalPlaylists)-1)
		a.playPlaylistPath(a.state.LocalPlaylists[idx].Path)

	case TabRecent:
		if len(a.state.Recent) == 0 {
			return
		}
		idx := clampInt(a.state.LibSelected, 0, len(a.state.Recent)-1)
		rec := a.state.Recent[idx]
		switch rec.Kind {
		case "folder":
			a.playFolderPath(rec.Path)
		case "playlist":
			a.playPlaylistPath(rec.Path)
		case "url":
			a.openStreamURL(rec.Path)
		}
	}
}

func (a *App) libraryListLen() int {
	switch a.state.LibTab {
	case TabStations:
		return len(a.state.FilteredStations())
	case TabFavourites:
		return len(a.state.FavouriteStations())
	case TabFolders:
		return len(a.state.BrowserEntries)
	case TabPlaylists:
		return len(a.state.LocalPlaylists)
	case TabRecent:
		return len(a.state.Recent)
	default:
		return 0
	}
}

func (a *App) moveLibrarySelection(delta int) {
	n := a.libraryListLen()
	if n == 0 {
		a.state.LibSelected = 0
		a.state.LibScroll = 0
		return
	}
	a.state.LibSelected = clampInt(a.state.LibSelected+delta, 0, n-1)
}

func (a *App) handleCityKey(ev KeyEvent) {
	switch ev.Kind {
	case KeyUp:
		a.adjustVolume(5)
	case KeyDown:
		a.adjustVolume(-5)
	case KeyLeft:
		if a.opts.Backend != nil && !a.state.Stream {
			if err := a.opts.Backend.Seek(-5 * time.Second); err != nil {
				a.setNotice("Seek unavailable")
			}
		}
	case KeyRight:
		if a.opts.Backend != nil && !a.state.Stream {
			if err := a.opts.Backend.Seek(5 * time.Second); err != nil {
				a.setNotice("Seek unavailable")
			}
		}
	case KeyRune:
		switch ev.Rune {
		case 'p', 'P':
			a.state.ShowPlaylist = !a.state.ShowPlaylist
		case 'n', 'N':
			if len(a.state.Tracks) > 0 {
				a.playTrack(a.state.TrackIndex + 1)
			} else if a.state.Stream {
				a.stepStation(1)
			}
		case 'b', 'B':
			if len(a.state.Tracks) > 0 {
				a.playTrack(a.state.TrackIndex - 1)
			} else if a.state.Stream {
				a.stepStation(-1)
			}
		}
	}
}

func (a *App) moveSelection(delta int) {
	filtered := a.state.FilteredStations()
	if len(filtered) == 0 {
		a.state.SelectedIdx = 0
		a.state.ScrollOffset = 0
		return
	}
	a.state.SelectedIdx = clampInt(a.state.SelectedIdx+delta, 0, len(filtered)-1)
}

func (a *App) toggleCurrentFavourite() {
	var id, name string
	switch a.state.View {
	case ViewStations:
		filtered := a.state.FilteredStations()
		if len(filtered) == 0 {
			return
		}
		idx := clampInt(a.state.SelectedIdx, 0, len(filtered)-1)
		id = filtered[idx].ID
		name = filtered[idx].Name
	case ViewLibrary:
		if a.state.LibTab == TabStations {
			list := a.state.FilteredStations()
			if len(list) == 0 {
				return
			}
			idx := clampInt(a.state.LibSelected, 0, len(list)-1)
			id = list[idx].ID
			name = list[idx].Name
		} else if a.state.LibTab == TabFavourites {
			list := a.state.FavouriteStations()
			if len(list) == 0 {
				return
			}
			idx := clampInt(a.state.LibSelected, 0, len(list)-1)
			id = list[idx].ID
			name = list[idx].Name
		} else {
			return
		}
	default:
		id = a.state.StationID
		name = a.state.StationName
	}
	if id == "" {
		return
	}
	added := a.cfg.ToggleFavourite(id)
	a.state.Favourites = a.cfg.Favourites
	a.saveConfig()

	// Keep selection following the toggled station in favourites-first lists.
	if a.state.View == ViewStations {
		for i, st := range a.state.FilteredStations() {
			if st.ID == id {
				a.state.SelectedIdx = i
				break
			}
		}
	} else if a.state.View == ViewLibrary && a.state.LibTab == TabStations {
		for i, st := range a.state.FilteredStations() {
			if st.ID == id {
				a.state.LibSelected = i
				break
			}
		}
	}
	if added {
		a.setNotice("★ Saved favourite: " + name)
	} else {
		a.setNotice("Removed favourite: " + name)
	}
}

func localClock() float64 {
	now := time.Now()
	return float64(now.Hour()) + float64(now.Minute())/60.0 + float64(now.Second())/3600.0
}

func (a *App) draw(outFD int, dt float64) {
	w, h, err := GetSize(outFD)
	if err != nil || w <= 0 || h <= 0 {
		w, h = 80, 24
	}

	now := time.Now()
	if a.state.Notice != "" && now.After(a.noticeEnd) {
		a.state.Notice = ""
	}

	// Poll audio backend snapshot
	var raw city.Levels
	if a.opts.Backend != nil {
		snap := a.opts.Backend.Snapshot()
		a.state.Playing = snap.Playing
		a.state.Paused = snap.Paused
		a.state.Reconnecting = snap.Reconnecting
		a.state.Position = snap.Position
		a.state.Duration = snap.Duration
		if snap.Volume >= 0 {
			a.state.Volume = snap.Volume
		}
		if snap.Stream {
			a.state.Stream = true
			if snap.Station != "" && a.state.StationName == "" {
				a.state.StationName = snap.Station
			}
			if snap.Title != "" {
				a.state.NowPlaying = snap.Title
			}
		}
		if snap.Err != nil {
			a.state.ErrMsg = snap.Err.Error()
		} else {
			a.state.ErrMsg = ""
		}
		// Auto-advance queue when a local track finishes naturally.
		if snap.Ended && !snap.Stream && len(a.state.Tracks) > 0 {
			a.playTrack(a.state.TrackIndex + 1)
		}
		raw = city.Levels{
			RMS:   snap.Level,
			Peak:  snap.Level,
			Bands: snap.Bands,
		}
		for _, b := range snap.Bands {
			if b > raw.Peak {
				raw.Peak = b
			}
		}
	}

	// Advance calm/react light smoother deterministically
	smoothed, sceneT := a.state.LightState.Step(dt, a.state.Mode, raw)
	a.state.Levels = smoothed
	a.state.T = sceneT
	a.state.DT = dt
	if a.opts.HasClockOverride {
		a.state.Clock = a.opts.ClockOverride
	} else {
		a.state.Clock = localClock()
	}

	// Keep scroll offsets in sync with current window size
	switch a.state.View {
	case ViewStations:
		filtered := a.state.FilteredStations()
		if len(filtered) > 0 {
			listRows := max(1, h-4)
			if w < 72 || h < 14 {
				listRows = max(1, h-3)
			}
			a.state.SelectedIdx, a.state.ScrollOffset = clampWindow(a.state.SelectedIdx, a.state.ScrollOffset, len(filtered), listRows)
		}
	case ViewLibrary:
		n := a.libraryListLen()
		if n > 0 {
			listRows := max(1, h-5)
			if w < 72 || h < 14 {
				listRows = max(1, h-3)
			}
			a.state.LibSelected, a.state.LibScroll = clampWindow(a.state.LibSelected, a.state.LibScroll, n, listRows)
		}
	case ViewCity:
		cityH := max(1, h-4)
		if w < 80 || h < 20 {
			cityH = max(1, h-2)
		}
		if w < 36 || h < 10 {
			cityH = max(1, h-1)
		}
		if a.state.CityBuf == nil || a.state.CityBuf.W != w || a.state.CityBuf.H != cityH {
			a.state.CityBuf = city.NewGrid(w, cityH)
		}
	}

	a.currGrid = RenderInto(a.currGrid, w, h, a.state)
	out := a.renderer.Diff(a.currGrid, a.prevGrid)
	if len(out) > 0 {
		_, _ = os.Stdout.Write(out)
	}
	a.prevGrid, a.currGrid = a.currGrid, a.prevGrid
}
