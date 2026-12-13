package ui

import (
	"fmt"
	"math"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"

	"dotcity/internal/city"
)

// ViewMode selects which top-level screen is displayed.
type ViewMode int

const (
	ViewStations ViewMode = iota // Start screen when launched with no arguments
	ViewCity                     // Main Dotfiles skyline screen
	ViewLibrary                  // In-app Library screen (key 'o'): Stations, Favourites, Folders, Playlists, Recent
)

// LibraryTab selects the active tab inside ViewLibrary.
type LibraryTab int

const (
	TabStations LibraryTab = iota
	TabFavourites
	TabFolders
	TabPlaylists
	TabRecent
	libraryTabCount
)

// StationItem is a radio station displayed in the station list.
type StationItem struct {
	ID          string
	Name        string
	Description string
	Genre       string
	URL         string
	IsSomaFM    bool
}

// TrackItem is a local audio file or stream URL in a queue/playlist.
type TrackItem struct {
	Path     string
	Title    string
	Ext      string
	IsStream bool
}

// NewTrackItem creates a sanitized TrackItem from a file path.
func NewTrackItem(path string) TrackItem {
	ext := filepath.Ext(path)
	base := strings.TrimSuffix(filepath.Base(path), ext)
	return TrackItem{
		Path:  path,
		Title: CleanText(base),
		Ext:   strings.ToUpper(strings.TrimPrefix(ext, ".")),
	}
}

// State holds everything needed to render one frame of the UI.
type State struct {
	View       ViewMode
	Mode       city.Mode
	Theme      city.ThemeID
	Clock      float64
	Seed       int
	T          float64
	DT         float64
	LightState *city.LightState

	// Playback state
	Playing      bool
	Paused       bool
	Stream       bool
	Reconnecting bool
	Position     time.Duration
	Duration     time.Duration
	Volume       int
	StationID    string
	StationName  string
	StreamURL    string
	NowPlaying   string
	IsSomaFM     bool
	Levels       city.Levels

	// Local files playlist
	Tracks       []TrackItem
	TrackIndex   int
	ShowPlaylist bool

	// Station list state
	Stations        []StationItem
	StationsLoading bool
	StationsErr     string
	SelectedIdx     int
	ScrollOffset    int
	Favourites      []string
	Searching       bool
	SearchQuery     string

	// In-app Library state (key 'o')
	LibTab          LibraryTab
	LibSelected     int
	LibScroll       int
	BrowserDir      string
	BrowserEntries  []BrowserEntry
	BrowserErr      string
	HasMusicFolder  bool
	LocalPlaylists  []PlaylistEntry
	Recent          []RecentItem

	// Stream URL paste modal (key 'u')
	URLPrompt bool
	URLInput  string

	// Temporary/reusable city buffer (optional, avoids per-frame allocation)
	CityBuf *city.Grid

	// Transient toast / error
	Notice string
	ErrMsg string
}

// FilteredStations returns stations matching SearchQuery, with favourites sorted first
// while preserving broadcaster order within each group.
func (s State) FilteredStations() []StationItem {
	q := strings.ToLower(strings.TrimSpace(s.SearchQuery))
	var favs, rest []StationItem
	for _, st := range s.Stations {
		if q != "" {
			hay := strings.ToLower(st.Name + " " + st.Genre + " " + st.Description + " " + st.ID)
			if !strings.Contains(hay, q) {
				continue
			}
		}
		if slices.Contains(s.Favourites, st.ID) {
			favs = append(favs, st)
		} else {
			rest = append(rest, st)
		}
	}
	return append(favs, rest...)
}

// CleanText strips ANSI escape codes, control characters, and wide/ambiguous runes
// so external metadata (ICY titles, filenames) can never break terminal alignment.
func CleanText(raw string) string {
	if raw == "" {
		return ""
	}
	var b strings.Builder
	b.Grow(len(raw))
	runes := []rune(raw)
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		// Strip CSI escape sequences (\x1b[...letter)
		if r == 0x1b {
			if i+1 < len(runes) && runes[i+1] == '[' {
				i += 2
				for i < len(runes) && !(runes[i] >= 0x40 && runes[i] <= 0x7e) {
					i++
				}
			}
			continue
		}
		if r == '\t' || r == '\n' || r == '\r' {
			b.WriteByte(' ')
			continue
		}
		if isSafeSingleWidth(r) {
			b.WriteRune(r)
		} else if unicode.IsControl(r) {
			b.WriteByte('?')
		} else {
			b.WriteByte('?')
		}
	}
	return strings.TrimSpace(b.String())
}

func isSafeSingleWidth(r rune) bool {
	if r >= 0x20 && r <= 0x7e {
		return true
	}
	if (r >= 0x00a0 && r <= 0x024f) || (r >= 0x0370 && r <= 0x052f) {
		return true
	}
	switch r {
	case '–', '—', '…', '·', '•', '‘', '’', '“', '”', '★', '▶', '●', '◌', '←', '→', '↑', '↓', '▸', '≡', '♪':
		return true
	}
	return false
}

// Fit truncates text to at most n runes, appending '…' if needed.
func Fit(text string, n int) string {
	if n <= 0 {
		return ""
	}
	runes := []rune(text)
	if len(runes) <= n {
		return text
	}
	if n == 1 {
		return "…"
	}
	return string(runes[:n-1]) + "…"
}

func pad2(n int) string {
	return fmt.Sprintf("%02d", n)
}

func formatDur(d time.Duration) string {
	sec := int(d.Seconds())
	if sec < 0 {
		sec = 0
	}
	return pad2(sec/60) + ":" + pad2(sec%60)
}

func formatClock(clock float64) string {
	hour := math.Mod(math.Mod(clock, 24)+24, 24)
	mins := int(math.Round(hour*60)) % 1440
	return pad2(mins/60) + ":" + pad2(mins%60)
}

func fillStrip(g *city.Grid, y int, fg, bg city.RGB) {
	if y < 0 || y >= g.H {
		return
	}
	for x := 0; x < g.W; x++ {
		g.Cells[y*g.W+x] = city.Cell{Ch: ' ', FG: fg, BG: bg, HasBG: true}
	}
}

func writeText(g *city.Grid, x, y int, text string, fg city.RGB) int {
	if y < 0 || y >= g.H {
		return x
	}
	for _, r := range text {
		if x >= g.W {
			break
		}
		if x >= 0 {
			i := y*g.W + x
			c := g.Cells[i]
			c.Ch = r
			c.FG = fg
			g.Cells[i] = c
		}
		x++
	}
	return x
}

// RenderInto draws the complete UI into target (reusing its backing slice when dimensions match).
func RenderInto(target *city.Grid, w, h int, s State) *city.Grid {
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	if target == nil || target.W != w || target.H != h {
		target = city.NewGrid(w, h)
	}
	p := city.PaletteFor(s.Clock, s.Theme)
	target.DefaultBG = p.SkyZenith
	target.Clear()

	switch s.View {
	case ViewStations:
		renderStations(target, s, p)
	case ViewLibrary:
		renderLibrary(target, s, p)
	default:
		renderCityView(target, s, p)
	}
	if s.URLPrompt {
		renderURLModal(target, s, p)
	}
	return target
}

// Render allocates a Grid of size w x h and renders the UI into it.
func Render(w, h int, s State) *city.Grid {
	return RenderInto(nil, w, h, s)
}

func reuseCityGrid(buf *city.Grid, w, h int) *city.Grid {
	if buf != nil && buf.W == w && buf.H == h {
		return buf
	}
	return city.NewGrid(w, h)
}

func renderCityView(g *city.Grid, s State, p city.Palette) {
	w, h := g.W, g.H

	// Ultra-tiny terminals (<36 cols or <10 rows): 1-line header + tiny skyline, no error wall.
	if w < 36 || h < 10 {
		renderTinyCity(g, s, p)
		return
	}

	// Compact terminals (36..79 cols or 10..19 rows, including 40x12):
	// 1-line header + scaled city + 1-line footer.
	if w < 80 || h < 20 {
		renderCompactCity(g, s, p)
		return
	}

	// Full Dotfiles layout (>=80x20, including 80x24 and 160x48).
	drawerRows := 0
	if s.ShowPlaylist && len(s.Tracks) > 0 {
		drawerRows = min(len(s.Tracks), min(8, h/5))
	}
	// 2 header rows + 1 info/seek row + optional drawer (1 title + rows) + 1 footer row
	chrome := 4
	if drawerRows > 0 {
		chrome += drawerRows + 1
	}
	cityH := max(4, h-chrome)

	cg := reuseCityGrid(s.CityBuf, w, cityH)
	city.DrawCity(cg, city.Options{
		T:      s.T,
		DT:     s.DT,
		Levels: s.Levels,
		Clock:  s.Clock,
		Seed:   s.Seed,
		Theme:  s.Theme,
		Mode:   s.Mode,
		State:  s.LightState,
	})
	g.Paste(cg, 0, 2)

	renderFullHeader(g, s, p)
	renderMidBar(g, s, p, cityH+2)
	if drawerRows > 0 {
		renderPlaylistDrawer(g, s, p, cityH+3, drawerRows)
	}
	renderFullFooter(g, s, p)
}

func renderFullHeader(g *city.Grid, s State, p city.Palette) {
	w := g.W
	fillStrip(g, 0, p.TextFG, p.BarBG)
	fillStrip(g, 1, p.TextFG, p.TileBG)

	// Row 0 left: brand + source badge
	writeText(g, 1, 0, ">_", p.Accent)
	writeText(g, 4, 0, "DOTCITY", p.TextFG)
	writeText(g, 12, 0, "//", p.FrontEdge)

	vol := max(0, min(100, s.Volume))
	volN := int(math.Round(float64(vol) / 10.0))
	volBar := strings.Repeat("#", volN) + strings.Repeat("-", 10-volN)
	volText := fmt.Sprintf("vol %3d", vol)
	if vol == 0 {
		volText = "  MUTE "
	}

	// Right side layout (computed from right edge leftward so columns never collide)
	rightCursor := w - 1
	if w >= 106 {
		themeTag := "[sky: " + city.ThemeLabel(s.Theme) + "]"
		rightCursor -= len([]rune(themeTag))
		writeText(g, rightCursor, 0, themeTag, p.Outlines[2])
		rightCursor -= 2
	}
	rightCursor -= len(volText)
	writeText(g, rightCursor, 0, volText, p.TextFG)
	rightCursor -= len(volBar) + 1
	writeText(g, rightCursor, 0, volBar, p.Accent)
	rightCursor -= 2

	// Time or LIVE indicator
	var timeStr string
	timeColor := p.Active
	switch {
	case s.Stream && s.Reconnecting:
		timeStr = "RECONNECTING"
		timeColor = city.Rose
	case s.Stream && s.Playing:
		timeStr = "● LIVE"
		timeColor = p.Accent
	case s.Stream:
		timeStr = "RADIO"
		timeColor = p.MutedFG
	default:
		timeStr = formatDur(s.Position) + " / " + formatDur(s.Duration)
	}
	rightCursor -= len([]rune(timeStr))
	writeText(g, rightCursor, 0, timeStr, timeColor)

	// Source label (station name or [track xx/yy])
	var sourceLabel string
	if len(s.Tracks) > 0 && s.Stream {
		name := CleanText(s.StationName)
		if name == "" {
			name = CleanText(s.StreamURL)
		}
		sourceLabel = fmt.Sprintf("[%s/%s] %s", pad2(s.TrackIndex+1), pad2(len(s.Tracks)), name)
	} else if s.Stream {
		name := CleanText(s.StationName)
		if name == "" {
			name = CleanText(s.StreamURL)
		}
		if name == "" {
			name = "Radio"
		}
		if s.StationID != "" && slices.Contains(s.Favourites, s.StationID) {
			sourceLabel = "★ " + name
		} else {
			sourceLabel = name
		}
	} else if len(s.Tracks) > 0 {
		sourceLabel = fmt.Sprintf("[track %s/%s]", pad2(s.TrackIndex+1), pad2(len(s.Tracks)))
	} else {
		sourceLabel = "[idle · o library · s stations]"
	}
	availSource := max(0, rightCursor-17)
	writeText(g, 15, 0, Fit(sourceLabel, availSource), p.Outlines[2])

	// Row 1: status icon + now playing / notice + [mode] + 16-band meter + period HH:MM
	status := "[>]"
	statusFG := p.Accent
	if !s.Playing {
		status = "[·]"
		statusFG = p.MutedFG
	} else if s.Paused {
		status = "[||]"
		statusFG = p.Active
	} else if s.Reconnecting {
		status = "[..]"
		statusFG = city.Rose
	}
	writeText(g, 1, 1, status, statusFG)

	// Row 1 right side: [mode]  bands(16)  night 23:10
	clockStr := formatClock(s.Clock)
	periodStr := string(city.TimeOfDay(s.Clock))
	clockX := w - 6
	periodX := clockX - len(periodStr) - 1
	bandsX := periodX - 18
	modeStr := "[" + s.Mode.String() + "]"
	modeX := bandsX - len(modeStr) - 2

	writeText(g, modeX, 1, modeStr, p.Glow)
	bars := []rune("▁▂▃▄▅▆▇█")
	var bandStr strings.Builder
	for _, b := range s.Levels.Bands {
		idx := int(math.Round(clamp(b) * 7.0))
		bandStr.WriteRune(bars[idx])
	}
	bandFG := p.Accent
	if s.Levels.Beat {
		bandFG = p.Active
	}
	writeText(g, bandsX, 1, bandStr.String(), bandFG)
	writeText(g, periodX, 1, periodStr, p.Outlines[1])
	writeText(g, clockX, 1, clockStr, p.StarMid)

	// Row 1 left: now playing title or transient notice/error
	var titleText string
	titleFG := p.TextFG
	switch {
	case s.ErrMsg != "":
		titleText = CleanText(s.ErrMsg)
		titleFG = city.Rose
	case s.Notice != "":
		titleText = CleanText(s.Notice)
		titleFG = p.Active
	case s.NowPlaying != "":
		titleText = CleanText(s.NowPlaying)
	case !s.Stream && s.TrackIndex >= 0 && s.TrackIndex < len(s.Tracks):
		titleText = s.Tracks[s.TrackIndex].Title
	case s.Stream && s.Reconnecting:
		titleText = "Reconnecting to stream…"
		titleFG = city.Rose
	case s.Stream && s.Playing:
		titleText = "Tuning in…"
		titleFG = p.MutedFG
	case s.StationsLoading:
		titleText = "Loading SomaFM stations…"
		titleFG = p.MutedFG
	default:
		titleText = "Press o for library, u for URL, or s for SomaFM"
		titleFG = p.MutedFG
	}
	availTitle := max(0, modeX-8)
	writeText(g, 6, 1, Fit(titleText, availTitle), titleFG)
}

func renderMidBar(g *city.Grid, s State, p city.Palette, y int) {
	w := g.W
	fillStrip(g, y, p.TextFG, p.TileBG)

	if !s.Stream && s.Duration > 0 {
		frac := clamp(float64(s.Position) / float64(s.Duration))
		barW := max(4, w-11)
		pos := int(math.Round(float64(barW-1) * frac))
		writeText(g, 2, y, strings.Repeat("━", pos), p.Accent)
		writeText(g, 2+pos, y, "◆", p.Active)
		writeText(g, 3+pos, y, strings.Repeat("─", max(0, barW-pos-1)), p.FrontDark)
		writeText(g, w-6, y, fmt.Sprintf("%3d%%", int(math.Floor(100*frac))), p.Active)
		return
	}

	// Radio / idle info strip: credit SomaFM clearly & show active sky theme
	rightLabel := "sky: " + city.ThemeLabel(s.Theme) + " (c)"
	rightX := w - len([]rune(rightLabel)) - 2
	if rightX > 20 {
		writeText(g, rightX, y, rightLabel, p.Outlines[2])
	}

	var credit string
	if s.IsSomaFM || (s.Stream && strings.Contains(strings.ToLower(s.StreamURL), "somafm")) {
		if w >= 92 {
			credit = "SomaFM, listener-supported  ·  https://somafm.com/support/"
		} else {
			credit = "SomaFM, listener-supported · somafm.com/support"
		}
	} else if s.Stream && s.StreamURL != "" {
		credit = "Stream  ·  " + CleanText(s.StreamURL)
	} else if w >= 92 {
		credit = "SomaFM, listener-supported  ·  https://somafm.com/support/"
	} else {
		credit = "SomaFM, listener-supported · somafm.com/support"
	}
	avail := max(0, rightX-4)
	writeText(g, 2, y, Fit(credit, avail), p.MutedFG)
}

func renderPlaylistDrawer(g *city.Grid, s State, p city.Palette, y, rows int) {
	w := g.W
	start := max(0, min(s.TrackIndex-rows/2, len(s.Tracks)-rows))
	fillStrip(g, y, p.TextFG, p.BarBG)
	writeText(g, 2, y, "PLAYLIST", p.Accent)
	writeText(g, 12, y, fmt.Sprintf("//  %d–%d of %d", start+1, start+rows, len(s.Tracks)), p.MutedFG)
	writeText(g, w-19, y, "b prev  /  n next", p.Outlines[1])

	for i := 0; i < rows; i++ {
		k := start + i
		row := y + 1 + i
		selected := k == s.TrackIndex
		bg := p.TileBG
		ink := p.TextFG
		numFG := p.MutedFG
		extFG := p.Accent
		if selected {
			bg = p.Active
			ink = p.TileBG
			numFG = p.TileBG
			extFG = p.TileBG
		}
		fillStrip(g, row, ink, bg)
		prefix := "  "
		if selected {
			prefix = "> "
		}
		writeText(g, 2, row, prefix+pad2(k+1), numFG)
		writeText(g, 11, row, Fit(s.Tracks[k].Title, max(0, w-23)), ink)
		writeText(g, w-8, row, s.Tracks[k].Ext, extFG)
	}
}

func renderFullFooter(g *city.Grid, s State, p city.Palette) {
	y := g.H - 1
	fillStrip(g, y, p.TextFG, p.BarBG)

	type hint struct{ key, label string }
	pauseLbl := "pause"
	if s.Paused {
		pauseLbl = "play"
	}
	var hints []hint
	if s.Stream && len(s.Tracks) == 0 {
		hints = []hint{
			{"space", pauseLbl},
			{"o", "library"},
			{"s", "stations"},
			{"u", "url"},
			{"n/b", "next"},
			{"↑/↓", "vol"},
			{"f", "fav"},
			{"v", "mode"},
			{"c", "sky"},
			{"q", "quit"},
		}
	} else if len(s.Tracks) > 0 {
		listLbl := "list"
		if s.ShowPlaylist {
			listLbl = "hide"
		}
		hints = []hint{
			{"space", pauseLbl},
			{"o", "library"},
			{"n/b", "track"},
			{"←/→", "5s"},
			{"↑/↓", "vol"},
			{"p", listLbl},
			{"u", "url"},
			{"v", "mode"},
			{"c", "sky"},
			{"q", "quit"},
		}
	} else {
		hints = []hint{
			{"o", "library"},
			{"s", "stations"},
			{"u", "url"},
			{"v", "mode"},
			{"c", "sky"},
			{"q", "quit"},
		}
	}

	// Trim lower-priority hints first when width is tight (~80 cols), preserving o library, c sky & q quit.
	calcWidth := func(hs []hint) int {
		tot := 0
		for _, h := range hs {
			tot += len([]rune(h.key)) + 1 + len([]rune(h.label))
		}
		return tot
	}
	dropOrder := []string{"u", "f", "p", "←/→", "s", "n/b"}
	for _, dropKey := range dropOrder {
		if calcWidth(hints)+2*(len(hints)-1) <= g.W-2 {
			break
		}
		for i, h := range hints {
			if h.key == dropKey {
				hints = append(hints[:i], hints[i+1:]...)
				break
			}
		}
	}
	for len(hints) > 4 && calcWidth(hints)+2*(len(hints)-1) > g.W-2 {
		hints = append(hints[:len(hints)-2], hints[len(hints)-1])
	}

	total := calcWidth(hints)
	gap := 2
	if len(hints) > 1 {
		gap = max(1, (g.W-4-total)/(len(hints)-1))
		if gap > 8 {
			gap = 8
		}
	}
	x := max(1, (g.W-total-gap*(len(hints)-1))/2)
	for _, h := range hints {
		x = writeText(g, x, y, h.key, p.Active)
		x = writeText(g, x, y, " "+h.label, p.StarMid) + gap
	}
}

func renderCompactCity(g *city.Grid, s State, p city.Palette) {
	w, h := g.W, g.H
	// 1-row header + (h-2) city + 1-row footer (e.g. 40x12 -> 1 + 10 + 1)
	cityH := max(1, h-2)
	cg := reuseCityGrid(s.CityBuf, w, cityH)
	city.DrawCity(cg, city.Options{
		T:      s.T,
		DT:     s.DT,
		Levels: s.Levels,
		Clock:  s.Clock,
		Seed:   s.Seed,
		Theme:  s.Theme,
		Mode:   s.Mode,
		State:  s.LightState,
	})
	g.Paste(cg, 0, 1)

	// Top bar (row 0)
	fillStrip(g, 0, p.TextFG, p.BarBG)
	icon := "▶"
	iconFG := p.Accent
	if !s.Playing {
		icon = "·"
		iconFG = p.MutedFG
	} else if s.Paused {
		icon = "‖"
		iconFG = p.Active
	} else if s.Reconnecting {
		icon = "◌"
		iconFG = city.Rose
	}
	writeText(g, 1, 0, icon, iconFG)

	clockStr := formatClock(s.Clock)
	writeText(g, w-len(clockStr)-1, 0, clockStr, p.StarMid)

	label := compactHeaderLabel(s)
	writeText(g, 3, 0, Fit(label, max(0, w-len(clockStr)-5)), p.TextFG)

	// Bottom bar (row h-1)
	y := h - 1
	fillStrip(g, y, p.TextFG, p.BarBG)
	if s.ErrMsg != "" {
		writeText(g, 1, y, Fit(CleanText(s.ErrMsg), w-2), city.Rose)
		return
	}
	if s.Notice != "" {
		writeText(g, 1, y, Fit(CleanText(s.Notice), w-2), p.Active)
		return
	}
	if w >= 52 {
		footerText := "o:lib  s:radio  v:" + s.Mode.String() + "  c:" + city.ThemeLabel(s.Theme) + "  q:quit"
		if s.IsSomaFM {
			footerText = "SomaFM · " + footerText
		}
		writeText(g, 1, y, Fit(footerText, w-2), p.StarMid)
		return
	}
	// 40-column tailored compact footer: dynamic spacing + SomaFM credit
	x := 1
	x = writeText(g, x, y, "o", p.Active)
	x = writeText(g, x, y, ":lib ", p.StarMid)
	x = writeText(g, x, y, "s", p.Active)
	x = writeText(g, x, y, ":rad ", p.StarMid)
	x = writeText(g, x, y, "v", p.Active)
	x = writeText(g, x, y, ":"+Fit(s.Mode.String(), 4)+" ", p.StarMid)
	x = writeText(g, x, y, "c", p.Active)
	x = writeText(g, x, y, ":sky ", p.StarMid)
	x = writeText(g, x, y, "q", p.Active)
	x = writeText(g, x, y, ":q", p.StarMid)
	if s.IsSomaFM && w-7 > x {
		writeText(g, w-7, y, "SomaFM", p.Accent)
	}
}

func renderTinyCity(g *city.Grid, s State, p city.Palette) {
	w, h := g.W, g.H
	fillStrip(g, 0, p.TextFG, p.BarBG)
	icon := "▶"
	if !s.Playing {
		icon = "·"
	} else if s.Paused {
		icon = "‖"
	}
	label := compactHeaderLabel(s)
	writeText(g, 0, 0, icon+" ", p.Accent)
	writeText(g, 2, 0, Fit(label, max(0, w-2)), p.TextFG)

	if h <= 1 {
		return
	}
	cg := reuseCityGrid(s.CityBuf, w, h-1)
	city.DrawCity(cg, city.Options{
		T:      s.T,
		DT:     s.DT,
		Levels: s.Levels,
		Clock:  s.Clock,
		Seed:   s.Seed,
		Theme:  s.Theme,
		Mode:   s.Mode,
		State:  s.LightState,
	})
	g.Paste(cg, 0, 1)
}

func compactHeaderLabel(s State) string {
	if s.Stream {
		st := CleanText(s.StationName)
		np := CleanText(s.NowPlaying)
		if st != "" && np != "" {
			return st + " · " + np
		}
		if np != "" {
			return np
		}
		if st != "" {
			return st
		}
		return "Radio"
	}
	if s.TrackIndex >= 0 && s.TrackIndex < len(s.Tracks) {
		return s.Tracks[s.TrackIndex].Title
	}
	return "DOTCITY"
}

func renderStations(g *city.Grid, s State, p city.Palette) {
	w, h := g.W, g.H
	filtered := s.FilteredStations()

	// Ultra-tiny station list fallback
	if h < 5 {
		fillStrip(g, 0, p.TextFG, p.BarBG)
		if s.Searching {
			writeText(g, 0, 0, Fit("/"+s.SearchQuery+"_", w), p.Active)
		} else {
			writeText(g, 0, 0, Fit("DOTCITY RADIO", w), p.Accent)
		}
		for r := 1; r < h; r++ {
			idx := s.ScrollOffset + r - 1
			if idx >= 0 && idx < len(filtered) {
				sel := idx == s.SelectedIdx
				bg := p.TileBG
				fg := p.TextFG
				if sel {
					bg = p.Active
					fg = p.TileBG
				}
				fillStrip(g, r, fg, bg)
				writeText(g, 1, r, Fit(CleanText(filtered[idx].Name), max(0, w-2)), fg)
			}
		}
		return
	}

	compact := w < 72 || h < 14
	headerRows := 2
	footerRows := 2
	if compact {
		headerRows = 1
		if h < 8 {
			footerRows = 1
		}
	}

	// Row 0: Header
	fillStrip(g, 0, p.TextFG, p.BarBG)
	if compact {
		if s.Searching {
			writeText(g, 1, 0, Fit("/"+s.SearchQuery+"_", w-2), p.Active)
		} else {
			writeText(g, 1, 0, ">_", p.Accent)
			writeText(g, 4, 0, "DOTCITY", p.TextFG)
			cnt := fmt.Sprintf("(%d)", len(filtered))
			writeText(g, w-len(cnt)-1, 0, cnt, p.MutedFG)
			if w >= 30 {
				writeText(g, 12, 0, "RADIO", p.Outlines[2])
			}
		}
	} else {
		writeText(g, 1, 0, ">_", p.Accent)
		writeText(g, 4, 0, "DOTCITY", p.TextFG)
		writeText(g, 12, 0, "//", p.FrontEdge)
		writeText(g, 15, 0, "SOMAFM RADIO", p.Outlines[2])

		clockStr := formatClock(s.Clock)
		themeTag := "[sky: " + city.ThemeLabel(s.Theme) + "]"
		cntTag := fmt.Sprintf("[%d stations]", len(filtered))
		rx := w - len(clockStr) - 2
		writeText(g, rx, 0, clockStr, p.StarMid)
		rx -= len([]rune(themeTag)) + 2
		if rx > 32 {
			writeText(g, rx, 0, themeTag, p.Outlines[2])
			rx -= len(cntTag) + 2
		}
		if rx > 32 {
			writeText(g, rx, 0, cntTag, p.MutedFG)
		}

		// Row 1: Search bar or now-playing banner
		fillStrip(g, 1, p.TextFG, p.TileBG)
		if s.Searching {
			prompt := "/ " + CleanText(s.SearchQuery) + "_"
			writeText(g, 2, 1, Fit(prompt, w-26), p.Active)
			writeText(g, max(2, w-23), 1, "Enter play · Esc clear", p.MutedFG)
		} else if s.SearchQuery != "" {
			writeText(g, 2, 1, Fit("Filter: /"+CleanText(s.SearchQuery)+"  (Esc clear)", w-4), p.Active)
		} else if s.Playing && s.StationName != "" {
			np := CleanText(s.StationName)
			if s.NowPlaying != "" {
				np += " — " + CleanText(s.NowPlaying)
			}
			writeText(g, 2, 1, "[>]", p.Accent)
			writeText(g, 6, 1, Fit(np, w-26), p.TextFG)
			writeText(g, max(6, w-19), 1, "s: back to city", p.Outlines[1])
		} else if s.Notice != "" {
			writeText(g, 2, 1, Fit(CleanText(s.Notice), w-4), p.Active)
		} else {
			writeText(g, 2, 1, Fit("Choose a station and press Enter to watch the skyline come on", w-4), p.MutedFG)
		}
	}

	// Body: Station list
	listTop := headerRows
	listRows := max(1, h-headerRows-footerRows)
	for r := 0; r < listRows; r++ {
		fillStrip(g, listTop+r, p.TextFG, p.SkyZenith)
	}

	switch {
	case s.StationsLoading && len(s.Stations) == 0:
		msg := "Loading SomaFM stations…"
		midY := listTop + listRows/2
		writeText(g, max(1, (w-len([]rune(msg)))/2), midY, Fit(msg, w-2), p.Accent)
	case s.StationsErr != "" && len(s.Stations) == 0:
		midY := listTop + max(0, listRows/2-1)
		writeText(g, 2, midY, Fit("Could not load SomaFM: "+CleanText(s.StationsErr), w-4), city.Rose)
		if midY+1 < listTop+listRows {
			writeText(g, 2, midY+1, Fit("Press r to retry, or launch with dotcity <url|file>", w-4), p.MutedFG)
		}
	case len(filtered) == 0:
		midY := listTop + listRows/2
		writeText(g, 2, midY, Fit("No stations match \""+CleanText(s.SearchQuery)+"\"  (Esc to clear)", w-4), p.MutedFG)
	default:
		sel := clampInt(s.SelectedIdx, 0, len(filtered)-1)
		scroll := s.ScrollOffset
		if sel < scroll {
			scroll = sel
		}
		if sel >= scroll+listRows {
			scroll = sel - listRows + 1
		}
		if scroll < 0 {
			scroll = 0
		}

		for r := 0; r < listRows; r++ {
			idx := scroll + r
			if idx >= len(filtered) {
				break
			}
			st := filtered[idx]
			rowY := listTop + r
			isSel := idx == sel
			isFav := slices.Contains(s.Favourites, st.ID)
			isPlaying := s.Playing && s.Stream && (s.StationID == st.ID || (s.StationURLMatch(st)))

			bg := p.SkyZenith
			if r%2 == 1 {
				bg = p.TileBG
			}
			fg := p.TextFG
			genreFG := p.Outlines[1]
			descFG := p.MutedFG
			starFG := p.Active
			playFG := p.Accent
			if isSel {
				bg = p.Active
				fg = p.TileBG
				genreFG = p.TileBG
				descFG = p.TileBG
				starFG = p.TileBG
				playFG = p.TileBG
			}
			fillStrip(g, rowY, fg, bg)

			playGlyph := " "
			if isPlaying {
				playGlyph = "▶"
			}
			starGlyph := " "
			if isFav {
				starGlyph = "★"
			}

			if compact {
				writeText(g, 1, rowY, playGlyph, playFG)
				writeText(g, 2, rowY, starGlyph, starFG)
				writeText(g, 4, rowY, Fit(CleanText(st.Name), max(0, w-5)), fg)
			} else {
				writeText(g, 2, rowY, playGlyph, playFG)
				writeText(g, 4, rowY, starGlyph, starFG)

				nameW := 24
				if w < 100 {
					nameW = 22
				}
				writeText(g, 6, rowY, Fit(CleanText(st.Name), nameW), fg)

				genreX := 6 + nameW + 2
				genreW := 18
				if w < 100 {
					genreW = max(0, w-genreX-2)
				}
				if genreW > 4 && st.Genre != "" {
					writeText(g, genreX, rowY, Fit("["+CleanText(st.Genre)+"]", genreW), genreFG)
				}
				descX := genreX + genreW + 2
				if w >= 100 && descX < w-4 {
					writeText(g, descX, rowY, Fit(CleanText(st.Description), w-descX-2), descFG)
				}
			}
		}
	}

	// Credit bar (row h-2 when footerRows == 2)
	if footerRows == 2 {
		creditY := h - 2
		fillStrip(g, creditY, p.TextFG, p.TileBG)
		if w >= 62 {
			writeText(g, 2, creditY, "SomaFM, listener-supported  ·  https://somafm.com/support/", p.MutedFG)
		} else {
			writeText(g, 1, creditY, Fit("SomaFM · somafm.com/support", w-2), p.MutedFG)
		}
	}

	// Footer key bar (row h-1)
	footY := h - 1
	fillStrip(g, footY, p.TextFG, p.BarBG)
	if compact {
		if s.Notice != "" {
			writeText(g, 1, footY, Fit(CleanText(s.Notice), w-2), p.Active)
		} else {
			writeText(g, 1, footY, Fit("Enter:play o:lib /:find u:url q:quit", w-2), p.StarMid)
		}
		return
	}
	hints := [][2]string{
		{"↑/↓", "select"},
		{"Enter", "play"},
		{"/", "search"},
		{"f", "fav"},
		{"o", "library"},
		{"u", "url"},
		{"c", "sky"},
		{"q", "quit"},
	}
	total := 0
	for _, hh := range hints {
		total += len([]rune(hh[0])) + 1 + len([]rune(hh[1]))
	}
	gap := max(2, min(6, (w-4-total)/(len(hints)-1)))
	x := max(2, (w-total-gap*(len(hints)-1))/2)
	for _, hh := range hints {
		x = writeText(g, x, footY, hh[0], p.Active)
		x = writeText(g, x, footY, " "+hh[1], p.StarMid) + gap
	}
}

// StationURLMatch checks if the currently playing stream URL matches st.
func (s State) StationURLMatch(st StationItem) bool {
	return s.StreamURL != "" && st.URL != "" && s.StreamURL == st.URL
}

func clamp(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
