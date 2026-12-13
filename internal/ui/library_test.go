package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type mockBackend struct {
	lastFile   string
	lastStream string
	paused     bool
	volume     int
	seeks      []time.Duration
}

func (m *mockBackend) PlayFile(path string) error {
	m.lastFile = path
	m.lastStream = ""
	return nil
}

func (m *mockBackend) PlayStream(url string, _ func(string)) error {
	m.lastStream = url
	m.lastFile = ""
	return nil
}

func (m *mockBackend) Pause()                { m.paused = true }
func (m *mockBackend) Resume()               { m.paused = false }
func (m *mockBackend) Stop()                 {}
func (m *mockBackend) SetVolume(percent int) { m.volume = percent }
func (m *mockBackend) Seek(d time.Duration) error {
	m.seeks = append(m.seeks, d)
	return nil
}
func (m *mockBackend) Snapshot() PlaybackSnapshot {
	return PlaybackSnapshot{
		Playing: m.lastFile != "" || m.lastStream != "",
		Paused:  m.paused,
		Stream:  m.lastStream != "",
		Volume:  m.volume,
	}
}

func TestParseLocalPlaylistM3UMixedAndRelative(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "album")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	f1 := filepath.Join(sub, "01-dawn.flac")
	f2 := filepath.Join(dir, "02-dusk.mp3")
	for _, p := range []string{f1, f2} {
		if err := os.WriteFile(p, []byte("audio"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	pl := filepath.Join(dir, "mixed.m3u8")
	content := "\ufeff#EXTM3U\n" +
		"#EXTINF:180,Dawn Over Water\n" +
		"album/01-dawn.flac\n" +
		"# Missing file should be skipped gracefully\n" +
		"does-not-exist.mp3\n" +
		"#EXTINF:-1,Groove Salad Live\n" +
		"https://somafm.com/groovesalad256.pls\n" +
		"file://" + f2 + "\n"
	if err := os.WriteFile(pl, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	tracks, err := ParseLocalPlaylist(pl)
	if err != nil {
		t.Fatalf("ParseLocalPlaylist failed: %v", err)
	}
	if len(tracks) != 3 {
		t.Fatalf("got %d tracks, want 3: %+v", len(tracks), tracks)
	}
	if tracks[0].IsStream || tracks[0].Path != f1 || tracks[0].Title != "Dawn Over Water" || tracks[0].Ext != "FLAC" {
		t.Errorf("track[0] mismatch: %+v", tracks[0])
	}
	if !tracks[1].IsStream || tracks[1].Path != "https://somafm.com/groovesalad256.pls" || tracks[1].Title != "Groove Salad Live" || tracks[1].Ext != "URL" {
		t.Errorf("track[1] mismatch: %+v", tracks[1])
	}
	if tracks[2].IsStream || tracks[2].Path != f2 || tracks[2].Ext != "MP3" {
		t.Errorf("track[2] mismatch: %+v", tracks[2])
	}
}

func TestParseLocalPlaylistPLSNumericOrderAndMixed(t *testing.T) {
	dir := t.TempDir()
	f1 := filepath.Join(dir, "a.ogg")
	f10 := filepath.Join(dir, "b.wav")
	for _, p := range []string{f1, f10} {
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	pl := filepath.Join(dir, "radio.pls")
	content := "[playlist]\n" +
		"File10=b.wav\nTitle10=Tenth\n" +
		"File2=https://somafm.com/dronezone256.pls\nTitle2=Drone Zone\n" +
		"File1=a.ogg\nTitle1=First\n" +
		"NumberOfEntries=3\n"
	if err := os.WriteFile(pl, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	tracks, err := ParseLocalPlaylist(pl)
	if err != nil {
		t.Fatalf("ParseLocalPlaylist(.pls) failed: %v", err)
	}
	if len(tracks) != 3 {
		t.Fatalf("got %d tracks, want 3: %+v", len(tracks), tracks)
	}
	if tracks[0].Title != "First" || tracks[1].Title != "Drone Zone" || !tracks[1].IsStream || tracks[2].Title != "Tenth" {
		t.Errorf("unexpected PLS order/items: %+v", tracks)
	}
}

func TestLibraryBrowserNavigationPlaylistAndURLModal(t *testing.T) {
	root := t.TempDir()
	album := filepath.Join(root, "Album One")
	if err := os.MkdirAll(album, 0o755); err != nil {
		t.Fatal(err)
	}
	song1 := filepath.Join(album, "01-rain.wav")
	song2 := filepath.Join(album, "02-neon.flac")
	for _, p := range []string{song1, song2} {
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	pl := filepath.Join(root, "night.m3u")
	if err := os.WriteFile(pl, []byte("Album One/01-rain.wav\nhttps://somafm.com/lush130.pls\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	cfgPath := filepath.Join(t.TempDir(), "dotcity", "config.json")
	if err := SaveConfig(cfgPath, Config{MusicFolder: root}); err != nil {
		t.Fatal(err)
	}
	be := &mockBackend{volume: 70}
	app := NewApp(RunOptions{
		Backend:    be,
		ConfigPath: cfgPath,
	})

	// Press 'o' to open Library (starts in Folders tab at root)
	app.handleKey(KeyEvent{Kind: KeyRune, Rune: 'o'})
	if app.state.View != ViewLibrary || app.state.LibTab != TabFolders {
		t.Fatalf("expected ViewLibrary/TabFolders, got view=%d tab=%d", app.state.View, app.state.LibTab)
	}
	if len(app.state.BrowserEntries) < 3 {
		t.Fatalf("expected play-folder + Album One + night.m3u, got %+v", app.state.BrowserEntries)
	}

	// Move to Album One (index 1, leaf album folder) and press Enter -> plays folder directly!
	app.handleKey(KeyEvent{Kind: KeyDown})
	app.handleKey(KeyEvent{Kind: KeyEnter})
	if app.state.View != ViewCity || be.lastFile != song1 {
		t.Fatalf("Enter on leaf album should play song1 in ViewCity: view=%d file=%q", app.state.View, be.lastFile)
	}

	// Open Library again, switch to Playlists tab ('4'), press Enter -> plays night.m3u (mixed!)
	app.handleKey(KeyEvent{Kind: KeyRune, Rune: 'o'})
	app.handleKey(KeyEvent{Kind: KeyRune, Rune: '4'})
	if app.state.LibTab != TabPlaylists || len(app.state.LocalPlaylists) != 1 {
		t.Fatalf("expected 1 local playlist, got tab=%d list=%+v", app.state.LibTab, app.state.LocalPlaylists)
	}
	app.handleKey(KeyEvent{Kind: KeyEnter})
	if app.state.View != ViewCity || len(app.state.Tracks) != 2 || be.lastFile != song1 {
		t.Fatalf("playing night.m3u failed: tracks=%+v file=%q", app.state.Tracks, be.lastFile)
	}

	// Press 'n' to advance from local WAV to HTTP stream URL inside the same playlist!
	app.handleKey(KeyEvent{Kind: KeyRune, Rune: 'n'})
	if be.lastStream != "https://somafm.com/lush130.pls" || !app.state.Stream {
		t.Fatalf("expected 'n' to switch to stream URL in mixed playlist, got stream=%q isStream=%v", be.lastStream, app.state.Stream)
	}

	// Press 'u' to paste a stream URL with bracketed paste escape wrappers
	app.handleKey(KeyEvent{Kind: KeyRune, Rune: 'u'})
	if !app.state.URLPrompt {
		t.Fatal("expected URLPrompt open after 'u'")
	}
	pasted := []byte("\x1b[200~https://somafm.com/defcon256.pls\x1b[201~\r")
	for len(pasted) > 0 {
		ev, n := ParseKey(pasted)
		pasted = pasted[n:]
		if ev.Kind == KeyRune && ev.Rune == 0 {
			continue
		}
		app.handleKey(ev)
	}
	if app.state.URLPrompt || be.lastStream != "https://somafm.com/defcon256.pls" {
		t.Fatalf("pasted URL failed: prompt=%v stream=%q", app.state.URLPrompt, be.lastStream)
	}

	// Verify Recent persisted folder, playlist, and URL in config.json
	saved := LoadConfig(cfgPath)
	if len(saved.Recent) < 3 {
		t.Fatalf("expected >=3 recent items persisted, got %+v", saved.Recent)
	}
	if saved.Recent[0].Kind != "url" || saved.Recent[0].Path != "https://somafm.com/defcon256.pls" {
		t.Errorf("expected newest recent to be pasted URL, got %+v", saved.Recent[0])
	}

	// Verify Backspace goes up in Folders tab and 'm' persists MusicFolder
	app.handleKey(KeyEvent{Kind: KeyRune, Rune: 'o'})
	app.handleKey(KeyEvent{Kind: KeyRune, Rune: '3'})
	app.loadBrowserDir(album)
	app.handleKey(KeyEvent{Kind: KeyBackspace})
	if app.state.BrowserDir != root {
		t.Fatalf("Backspace should navigate up to %q, got %q", root, app.state.BrowserDir)
	}
	app.handleKey(KeyEvent{Kind: KeyRune, Rune: 'm'})
	if LoadConfig(cfgPath).MusicFolder != root {
		t.Fatalf("pressing 'm' should save MusicFolder=%q", root)
	}
}

func TestNoAutoplayOnEmptyStartAndMuteVolumeFlags(t *testing.T) {
	cfgPath := filepath.Join(t.TempDir(), "dotcity", "config.json")

	// Starting with no arguments must stay on ViewStations and never auto-play.
	be := &mockBackend{volume: 70}
	app := NewApp(RunOptions{
		Backend:    be,
		ConfigPath: cfgPath,
	})
	if app.state.View != ViewStations || app.state.Playing || be.lastFile != "" || be.lastStream != "" {
		t.Fatalf("empty start should not play anything: view=%d playing=%v file=%q stream=%q",
			app.state.View, app.state.Playing, be.lastFile, be.lastStream)
	}

	// --mute forces initial volume 0 on the backend before any playback.
	beMute := &mockBackend{volume: 70}
	appMute := NewApp(RunOptions{
		Backend:          beMute,
		ConfigPath:       cfgPath,
		InitialVolume:    85,
		HasInitialVolume: true,
		Mute:             true,
	})
	if appMute.state.Volume != 0 || beMute.volume != 0 {
		t.Fatalf("--mute must force volume 0, got state=%d backend=%d", appMute.state.Volume, beMute.volume)
	}

	// --volume sets and clamps initial volume (0..100).
	beVol := &mockBackend{volume: 70}
	appVol := NewApp(RunOptions{
		Backend:          beVol,
		ConfigPath:       cfgPath,
		InitialVolume:    35,
		HasInitialVolume: true,
	})
	if appVol.state.Volume != 35 || beVol.volume != 35 {
		t.Fatalf("--volume 35 failed: state=%d backend=%d", appVol.state.Volume, beVol.volume)
	}
}

func TestLibraryAndURLModalRenderAtAllSizes(t *testing.T) {
	sizes := [][2]int{{160, 48}, {80, 24}, {40, 12}, {24, 6}, {16, 3}}
	for _, tab := range []LibraryTab{TabStations, TabFavourites, TabFolders, TabPlaylists, TabRecent} {
		for _, sz := range sizes {
			for _, modal := range []bool{false, true} {
				s := sampleState()
				s.View = ViewLibrary
				s.LibTab = tab
				s.BrowserDir = "/tmp/music"
				s.URLPrompt = modal
				s.URLInput = "https://somafm.com/groovesalad256.pls"
				g := Render(sz[0], sz[1], s)
				plain := Lines(g, false, ColorTruecolor)
				rows := strings.Split(strings.TrimSuffix(plain, "\n"), "\n")
				if len(rows) != sz[1] {
					t.Fatalf("tab=%d modal=%v %dx%d: got %d rows, want %d", tab, modal, sz[0], sz[1], len(rows), sz[1])
				}
				for i, row := range rows {
					if w := len([]rune(row)); w != sz[0] {
						t.Fatalf("tab=%d modal=%v %dx%d row %d: width %d != %d (%q)", tab, modal, sz[0], sz[1], i, w, sz[0], row)
					}
				}
			}
		}
	}
}
