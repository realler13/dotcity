package ui

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"dotcity/internal/city"
)

var ansiRe = regexp.MustCompile(`\x1b\[[0-9;]*m`)

func sampleState() State {
	var bands [16]float64
	for i := range bands {
		bands[i] = 0.45
	}
	return State{
		View:        ViewCity,
		Mode:        city.ModeCalm,
		Theme:       city.ThemeDotfiles,
		Clock:       23 + 10.0/60.0,
		Seed:        city.DefaultSeed,
		T:           12,
		Playing:     true,
		Stream:      true,
		IsSomaFM:    true,
		StationID:   "groovesalad",
		StationName: "Groove Salad",
		StreamURL:   "https://somafm.com/groovesalad256.pls",
		NowPlaying:  "Boards of Canada - Roygbiv",
		Volume:      70,
		Position:    12 * time.Second,
		Levels:      city.Levels{RMS: 0.5, Peak: 0.65, Bands: bands, River: 10, HasRiver: true},
		Favourites:  []string{"groovesalad"},
		Stations: []StationItem{
			{ID: "defcon", Name: "DEF CON Radio", Genre: "electronic", Description: "Music for Hacking.", URL: "https://somafm.com/defcon256.pls", IsSomaFM: true},
			{ID: "groovesalad", Name: "Groove Salad", Genre: "ambient/chill", Description: "Chilled beats.", URL: "https://somafm.com/groovesalad256.pls", IsSomaFM: true},
			{ID: "dronezone", Name: "Drone Zone", Genre: "ambient", Description: "Atmospheric textures.", URL: "https://somafm.com/dronezone256.pls", IsSomaFM: true},
		},
	}
}

func TestLayoutAllSizesNoMinimumWall(t *testing.T) {
	sizes := [][2]int{
		{160, 48}, {80, 24}, {40, 12},
		{35, 10}, {28, 7}, {20, 4}, {16, 2}, {12, 1},
	}
	for _, view := range []ViewMode{ViewCity, ViewStations} {
		for _, sz := range sizes {
			s := sampleState()
			s.View = view
			g := Render(sz[0], sz[1], s)
			plain := Lines(g, false, ColorTruecolor)
			rows := strings.Split(strings.TrimSuffix(plain, "\n"), "\n")
			if len(rows) != sz[1] {
				t.Fatalf("view=%d %dx%d: got %d rows, want %d", view, sz[0], sz[1], len(rows), sz[1])
			}
			for rIdx, row := range rows {
				if gotW := len([]rune(row)); gotW != sz[0] {
					t.Fatalf("view=%d %dx%d row %d: got width %d, want %d (%q)", view, sz[0], sz[1], rIdx, gotW, sz[0], row)
				}
			}
			if strings.Contains(strings.ToLower(plain), "needs 80x24") || strings.Contains(strings.ToLower(plain), "make the window larger") {
				t.Fatalf("view=%d %dx%d must never display a resize-larger error", view, sz[0], sz[1])
			}
			// ANSI output with codes stripped must equal plain output byte-for-byte.
			for _, cm := range []ColorMode{ColorTruecolor, Color256} {
				colored := Lines(g, true, cm)
				stripped := ansiRe.ReplaceAllString(colored, "")
				if stripped != plain {
					t.Fatalf("view=%d %dx%d color=%d: stripped ANSI != plain text", view, sz[0], sz[1], cm)
				}
			}
		}
	}
}

func TestSomaFMCreditVisibleAtKeySizes(t *testing.T) {
	for _, sz := range [][2]int{{160, 48}, {80, 24}, {40, 12}} {
		for _, view := range []ViewMode{ViewCity, ViewStations} {
			s := sampleState()
			s.View = view
			plain := Lines(Render(sz[0], sz[1], s), false, ColorTruecolor)
			if !strings.Contains(plain, "SomaFM") {
				t.Errorf("view=%d %dx%d missing SomaFM credit", view, sz[0], sz[1])
			}
			if sz[0] >= 80 && !strings.Contains(plain, "somafm.com/support") {
				t.Errorf("view=%d %dx%d missing support link", view, sz[0], sz[1])
			}
		}
	}
}

func TestCleanTextSanitizesEscapesAndWideRunes(t *testing.T) {
	s := sampleState()
	s.NowPlaying = "Artist \x1b[2J\x1b[H - Track\n日本語\tLive"
	plain := Lines(Render(80, 24, s), false, ColorTruecolor)
	if strings.Contains(plain, "\x1b") {
		t.Fatal("escape sequence leaked into plain text grid")
	}
	rows := strings.Split(strings.TrimSuffix(plain, "\n"), "\n")
	if len(rows) != 24 {
		t.Fatalf("expected 24 rows, got %d", len(rows))
	}
	for i, r := range rows {
		if len([]rune(r)) != 80 {
			t.Fatalf("row %d width broken by sanitized title: got %d", i, len([]rune(r)))
		}
	}
}

func TestRendererDiffAnd256ColorFallback(t *testing.T) {
	a := city.NewGrid(40, 12)
	b := city.NewGrid(40, 12)
	a.Put(3, 2, 'X', city.Aqua)

	for _, cm := range []ColorMode{ColorTruecolor, Color256} {
		r := NewRenderer(cm)
		if out := r.Diff(a, a); len(out) != 0 {
			t.Fatalf("mode=%d: identical grids should emit empty diff, got %q", cm, out)
		}
		if out := string(r.Diff(b, a)); !strings.HasPrefix(out, "\x1b[3;4H") || !strings.HasSuffix(out, " ") {
			t.Fatalf("mode=%d: erasure diff unexpected: %q", cm, out)
		}
		outDraw := string(r.Diff(a, b))
		if cm == ColorTruecolor && !strings.Contains(outDraw, "\x1b[38;2;89;243;220mX") {
			t.Fatalf("truecolor diff missing expected RGB escape: %q", outDraw)
		}
		if cm == Color256 && !strings.Contains(outDraw, "\x1b[38;5;") {
			t.Fatalf("256-color diff missing expected 38;5 escape: %q", outDraw)
		}
		if outResize := string(r.Diff(city.NewGrid(41, 12), b)); !strings.HasPrefix(outResize, "\x1b[2J") {
			t.Fatalf("mode=%d: resize must trigger full clear, got %q", cm, outResize)
		}
	}
}

func TestStationFilteringAndFavouritesFirst(t *testing.T) {
	s := sampleState()
	// groovesalad is starred even though it is index 1 in s.Stations
	list := s.FilteredStations()
	if len(list) != 3 || list[0].ID != "groovesalad" {
		t.Fatalf("expected favourited groovesalad first, got %+v", list)
	}
	s.SearchQuery = "hacking"
	filtered := s.FilteredStations()
	if len(filtered) != 1 || filtered[0].ID != "defcon" {
		t.Fatalf("expected search to match defcon by description, got %+v", filtered)
	}
}

func TestParseKeySequences(t *testing.T) {
	cases := []struct {
		in   []byte
		kind KeyKind
		r    rune
	}{
		{[]byte{' '}, KeyRune, ' '},
		{[]byte{'q'}, KeyRune, 'q'},
		{[]byte{'c'}, KeyRune, 'c'},
		{[]byte{'/'}, KeyRune, '/'},
		{[]byte{0x03}, KeyCtrlC, 0},
		{[]byte{'\r'}, KeyEnter, 0},
		{[]byte{0x1b}, KeyEsc, 0},
		{[]byte("\x1b[A"), KeyUp, 0},
		{[]byte("\x1b[B"), KeyDown, 0},
		{[]byte("\x1b[C"), KeyRight, 0},
		{[]byte("\x1b[D"), KeyLeft, 0},
		{[]byte("\x1b[5~"), KeyPgUp, 0},
		{[]byte("\x1b[6~"), KeyPgDn, 0},
	}
	for _, tc := range cases {
		ev, n := ParseKey(tc.in)
		if n != len(tc.in) || ev.Kind != tc.kind || ev.Rune != tc.r {
			t.Errorf("ParseKey(%q) = (%+v, %d), want (kind=%d, rune=%q, n=%d)",
				tc.in, ev, n, tc.kind, tc.r, len(tc.in))
		}
	}
}

func TestConfigRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "dotcity", "config.json")
	cfg := LoadConfig(path)
	if cfg.Theme != city.ThemeDotfiles {
		t.Fatalf("default theme = %q, want dotfiles", cfg.Theme)
	}
	cfg.Theme = city.ThemeDuskPink
	if !cfg.ToggleFavourite("groovesalad") {
		t.Fatal("expected ToggleFavourite to add")
	}
	if !cfg.ToggleFavourite("dronezone") {
		t.Fatal("expected ToggleFavourite to add second")
	}
	if err := SaveConfig(path, cfg); err != nil {
		t.Fatalf("SaveConfig failed: %v", err)
	}
	loaded := LoadConfig(path)
	if loaded.Theme != city.ThemeDuskPink {
		t.Fatalf("loaded theme = %q, want dusk-pink", loaded.Theme)
	}
	if !loaded.IsFavourite("groovesalad") || !loaded.IsFavourite("dronezone") {
		t.Fatalf("loaded favourites missing: %+v", loaded.Favourites)
	}
	if loaded.ToggleFavourite("groovesalad") {
		t.Fatal("expected second toggle to remove")
	}
	if loaded.IsFavourite("groovesalad") {
		t.Fatal("groovesalad should be removed")
	}
}

func BenchmarkFrame160x48(b *testing.B) {
	s := sampleState()
	s.LightState = city.NewLightState()
	s.CityBuf = city.NewGrid(160, 44)
	r := NewRenderer(ColorTruecolor)
	var prev, curr *city.Grid
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s.T += 0.04
		s.DT = 0.04
		curr = RenderInto(curr, 160, 48, s)
		_ = r.Diff(curr, prev)
		prev, curr = curr, prev
	}
}
