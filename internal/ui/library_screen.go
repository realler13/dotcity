package ui

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"dotcity/internal/city"
)

var libraryTabLabels = [libraryTabCount]string{
	"Stations",
	"Favourites",
	"Folders",
	"Playlists",
	"Recent",
}

var libraryTabShort = [libraryTabCount]string{
	"Stations",
	"Favs",
	"Folders",
	"Lists",
	"Recent",
}

// FavouriteStations returns only the SomaFM stations currently starred by the user.
func (s State) FavouriteStations() []StationItem {
	q := strings.ToLower(strings.TrimSpace(s.SearchQuery))
	var out []StationItem
	for _, st := range s.Stations {
		if !slices.Contains(s.Favourites, st.ID) {
			continue
		}
		if q != "" {
			hay := strings.ToLower(st.Name + " " + st.Genre + " " + st.Description + " " + st.ID)
			if !strings.Contains(hay, q) {
				continue
			}
		}
		out = append(out, st)
	}
	return out
}

func renderLibrary(g *city.Grid, s State, p city.Palette) {
	w, h := g.W, g.H

	// Ultra-tiny fallback (<5 rows)
	if h < 5 {
		fillStrip(g, 0, p.TextFG, p.BarBG)
		writeText(g, 0, 0, Fit("LIB: "+libraryTabShort[s.LibTab], w), p.Accent)
		renderLibraryBody(g, s, p, 1, max(0, h-1), true)
		return
	}

	compact := w < 72 || h < 14
	if compact {
		renderLibraryCompact(g, s, p)
		return
	}

	// Row 0: Header bar
	fillStrip(g, 0, p.TextFG, p.BarBG)
	writeText(g, 1, 0, ">_", p.Accent)
	writeText(g, 4, 0, "DOTCITY", p.TextFG)
	writeText(g, 12, 0, "//", p.FrontEdge)
	writeText(g, 15, 0, "LIBRARY", p.Outlines[2])

	clockStr := formatClock(s.Clock)
	themeTag := "[sky: " + city.ThemeLabel(s.Theme) + "]"
	rx := w - len(clockStr) - 2
	writeText(g, rx, 0, clockStr, p.StarMid)
	rx -= len([]rune(themeTag)) + 2
	if rx > 28 {
		writeText(g, rx, 0, themeTag, p.Outlines[2])
	}

	// Row 1: Five tabs: Stations · Favourites · Folders · Playlists · Recent
	fillStrip(g, 1, p.TextFG, p.TileBG)
	tx := 2
	for tab := LibraryTab(0); tab < libraryTabCount; tab++ {
		lbl := fmt.Sprintf(" %d %s ", int(tab)+1, libraryTabLabels[tab])
		if tab == s.LibTab {
			for i, r := range lbl {
				if tx+i < w-1 {
					g.PutBG(tx+i, 1, r, p.TileBG, p.Active)
				}
			}
		} else {
			writeText(g, tx, 1, lbl, p.StarMid)
		}
		tx += len([]rune(lbl)) + 1
	}

	// Row 2: Contextual sub-header (search, folder breadcrumb, or notice)
	fillStrip(g, 2, p.TextFG, p.BarBG)
	switch {
	case s.Searching && (s.LibTab == TabStations || s.LibTab == TabFavourites):
		writeText(g, 2, 2, Fit("/ "+CleanText(s.SearchQuery)+"_", w-28), p.Active)
		writeText(g, max(2, w-25), 2, "Enter play · Esc clear", p.MutedFG)
	case s.Notice != "":
		writeText(g, 2, 2, Fit(CleanText(s.Notice), w-4), p.Active)
	case s.LibTab == TabFolders:
		dirLabel := ShortenHome(s.BrowserDir)
		hint := "Bksp up · → open · p play · m set default"
		if w < 90 {
			hint = "Bksp up · → open · m default"
		}
		hx := w - len([]rune(hint)) - 2
		writeText(g, 2, 2, Fit("Dir: "+CleanText(dirLabel), max(8, hx-4)), p.Accent)
		if hx > 24 {
			writeText(g, hx, 2, hint, p.MutedFG)
		}
	case s.LibTab == TabPlaylists:
		writeText(g, 2, 2, Fit("Local playlists (.m3u / .m3u8 / .pls) — Enter to play", w-4), p.MutedFG)
	case s.LibTab == TabRecent:
		writeText(g, 2, 2, Fit("Recent folders, playlists & stream URLs — Enter to replay", w-4), p.MutedFG)
	case s.LibTab == TabFavourites:
		writeText(g, 2, 2, Fit("Starred stations — f toggle · / search · Enter play", w-4), p.MutedFG)
	default:
		if s.Playing && s.StationName != "" {
			np := CleanText(s.StationName)
			if s.NowPlaying != "" {
				np += " — " + CleanText(s.NowPlaying)
			}
			writeText(g, 2, 2, "[>]", p.Accent)
			writeText(g, 6, 2, Fit(np, w-26), p.TextFG)
			writeText(g, max(6, w-19), 2, "o/Esc: city view", p.Outlines[1])
		} else {
			writeText(g, 2, 2, Fit("SomaFM channels — / search · f favourite · u stream URL", w-4), p.MutedFG)
		}
	}

	// Body rows (rows 3 .. h-3)
	listTop := 3
	listRows := max(1, h-5)
	renderLibraryBody(g, s, p, listTop, listRows, false)

	// Row h-2: Credit / music folder guidance bar
	creditY := h - 2
	fillStrip(g, creditY, p.TextFG, p.TileBG)
	if s.LibTab == TabStations || s.LibTab == TabFavourites {
		writeText(g, 2, creditY, Fit("SomaFM, listener-supported  ·  https://somafm.com/support/", w-4), p.MutedFG)
	} else if !s.HasMusicFolder && s.LibTab == TabFolders {
		writeText(g, 2, creditY, Fit("No ~/Music folder yet: browse above, press m to save default, or Tab for SomaFM", w-4), p.MutedFG)
	} else {
		writeText(g, 2, creditY, Fit("MP3, FLAC, Ogg, WAV, .m3u/.m3u8/.pls & HTTP(S) streams · u for URL", w-4), p.MutedFG)
	}

	// Row h-1: Footer key hints
	footY := h - 1
	fillStrip(g, footY, p.TextFG, p.BarBG)
	var hints [][2]string
	switch s.LibTab {
	case TabFolders:
		hints = [][2]string{
			{"Tab/1-5", "tabs"},
			{"↑/↓", "move"},
			{"Enter", "play/open"},
			{"Bksp", "up"},
			{"u", "url"},
			{"c", "sky"},
			{"Esc", "city"},
			{"q", "quit"},
		}
	default:
		hints = [][2]string{
			{"Tab/1-5", "tabs"},
			{"↑/↓", "move"},
			{"Enter", "play"},
			{"/", "search"},
			{"f", "fav"},
			{"u", "url"},
			{"Esc", "city"},
			{"q", "quit"},
		}
	}
	total := 0
	for _, hh := range hints {
		total += len([]rune(hh[0])) + 1 + len([]rune(hh[1]))
	}
	gap := max(1, min(5, (w-4-total)/max(1, len(hints)-1)))
	x := max(1, (w-total-gap*(len(hints)-1))/2)
	for _, hh := range hints {
		if x >= w-2 {
			break
		}
		x = writeText(g, x, footY, hh[0], p.Active)
		x = writeText(g, x, footY, " "+hh[1], p.StarMid) + gap
	}
}

func renderLibraryCompact(g *city.Grid, s State, p city.Palette) {
	w, h := g.W, g.H

	// Row 0: Compact header with tab indicator
	fillStrip(g, 0, p.TextFG, p.BarBG)
	if s.Searching && (s.LibTab == TabStations || s.LibTab == TabFavourites) {
		writeText(g, 1, 0, Fit("/"+s.SearchQuery+"_", w-2), p.Active)
	} else {
		writeText(g, 1, 0, ">_", p.Accent)
		writeText(g, 4, 0, "LIB", p.TextFG)
		tabStr := fmt.Sprintf("[%d:%s]", int(s.LibTab)+1, libraryTabShort[s.LibTab])
		writeText(g, 8, 0, Fit(tabStr, max(0, w-15)), p.Active)
		writeText(g, max(8, w-6), 0, "1-5", p.MutedFG)
	}

	listTop := 1
	footerRows := 1
	if h >= 9 && s.LibTab == TabFolders {
		fillStrip(g, 1, p.TextFG, p.TileBG)
		writeText(g, 1, 1, Fit(ShortenHome(s.BrowserDir), w-2), p.Accent)
		listTop = 2
	}
	if h >= 10 && (s.LibTab == TabStations || s.LibTab == TabFavourites) {
		footerRows = 2
		fillStrip(g, h-2, p.TextFG, p.TileBG)
		writeText(g, 1, h-2, Fit("SomaFM · somafm.com/support", w-2), p.MutedFG)
	}

	listRows := max(1, h-listTop-footerRows)
	renderLibraryBody(g, s, p, listTop, listRows, true)

	// Footer row
	footY := h - 1
	fillStrip(g, footY, p.TextFG, p.BarBG)
	if s.Notice != "" {
		writeText(g, 1, footY, Fit(CleanText(s.Notice), w-2), p.Active)
		return
	}
	if s.LibTab == TabFolders {
		writeText(g, 1, footY, Fit("Ent:go Bksp:up Tab:tab u:url q:q", w-2), p.StarMid)
	} else {
		writeText(g, 1, footY, Fit("Ent:play Tab:tab u:url o:city q:q", w-2), p.StarMid)
	}
}

func renderLibraryBody(g *city.Grid, s State, p city.Palette, top, rows int, compact bool) {
	for r := 0; r < rows; r++ {
		fillStrip(g, top+r, p.TextFG, p.SkyZenith)
	}
	if rows <= 0 {
		return
	}

	switch s.LibTab {
	case TabStations:
		renderLibStationRows(g, s, p, s.FilteredStations(), top, rows, compact,
			"No stations match \""+CleanText(s.SearchQuery)+"\" (Esc to clear)")
	case TabFavourites:
		empty := "No favourites yet — press f on any station to star it"
		if s.SearchQuery != "" {
			empty = "No starred stations match \"" + CleanText(s.SearchQuery) + "\""
		}
		renderLibStationRows(g, s, p, s.FavouriteStations(), top, rows, compact, empty)
	case TabFolders:
		renderLibFolderRows(g, s, p, top, rows, compact)
	case TabPlaylists:
		renderLibPlaylistRows(g, s, p, top, rows, compact)
	case TabRecent:
		renderLibRecentRows(g, s, p, top, rows, compact)
	}
}

func renderLibStationRows(g *city.Grid, s State, p city.Palette, list []StationItem, top, rows int, compact bool, emptyMsg string) {
	w := g.W
	if s.StationsLoading && len(s.Stations) == 0 {
		writeText(g, 2, top+rows/2, Fit("Loading SomaFM stations…", w-4), p.Accent)
		return
	}
	if s.StationsErr != "" && len(s.Stations) == 0 {
		writeText(g, 2, top+rows/2, Fit("SomaFM error: "+CleanText(s.StationsErr)+" (r retry)", w-4), city.Rose)
		return
	}
	if len(list) == 0 {
		writeText(g, 2, top+rows/2, Fit(emptyMsg, w-4), p.MutedFG)
		return
	}
	sel, scroll := clampWindow(s.LibSelected, s.LibScroll, len(list), rows)
	for r := 0; r < rows && scroll+r < len(list); r++ {
		idx := scroll + r
		st := list[idx]
		rowY := top + r
		isSel := idx == sel
		isFav := slices.Contains(s.Favourites, st.ID)
		isPlaying := s.Playing && s.Stream && (s.StationID == st.ID || s.StationURLMatch(st))

		bg, fg, accentFG, mutedFG := rowPalette(r, isSel, p)
		fillStrip(g, rowY, fg, bg)

		playCh := " "
		if isPlaying {
			playCh = "▶"
		}
		starCh := " "
		if isFav {
			starCh = "★"
		}
		if compact {
			writeText(g, 1, rowY, playCh, accentFG)
			writeText(g, 2, rowY, starCh, accentFG)
			writeText(g, 4, rowY, Fit(CleanText(st.Name), max(0, w-5)), fg)
		} else {
			writeText(g, 2, rowY, playCh, accentFG)
			writeText(g, 4, rowY, starCh, accentFG)
			nameW := 24
			writeText(g, 6, rowY, Fit(CleanText(st.Name), nameW), fg)
			genreX := 6 + nameW + 2
			genreW := 18
			if w < 100 {
				genreW = max(0, w-genreX-2)
			}
			if genreW > 4 && st.Genre != "" {
				writeText(g, genreX, rowY, Fit("["+CleanText(st.Genre)+"]", genreW), mutedFG)
			}
			descX := genreX + genreW + 2
			if w >= 100 && descX < w-4 {
				writeText(g, descX, rowY, Fit(CleanText(st.Description), w-descX-2), mutedFG)
			}
		}
	}
}

func renderLibFolderRows(g *city.Grid, s State, p city.Palette, top, rows int, compact bool) {
	w := g.W
	if s.BrowserErr != "" {
		writeText(g, 2, top+rows/2, Fit("Cannot read folder: "+CleanText(s.BrowserErr)+" (Bksp up)", w-4), city.Rose)
		return
	}
	list := s.BrowserEntries
	if len(list) == 0 {
		msg := "Empty folder — Backspace goes up, or Tab for SomaFM"
		if !s.HasMusicFolder {
			msg = "No music folder yet: press o to browse, or start with SomaFM"
		}
		writeText(g, 2, top+rows/2, Fit(msg, w-4), p.MutedFG)
		return
	}
	sel, scroll := clampWindow(s.LibSelected, s.LibScroll, len(list), rows)
	for r := 0; r < rows && scroll+r < len(list); r++ {
		idx := scroll + r
		e := list[idx]
		rowY := top + r
		isSel := idx == sel

		bg, fg, accentFG, mutedFG := rowPalette(r, isSel, p)
		fillStrip(g, rowY, fg, bg)

		var icon, label, badge string
		iconFG := accentFG
		switch e.Kind {
		case EntryPlayFolder:
			icon = "▶"
			label = fmt.Sprintf("%s (%d tracks)", e.Name, e.TrackCount)
			badge = "PLAY"
		case EntryDir:
			icon = "▸"
			label = CleanText(e.Name) + "/"
			if e.TrackCount > 0 {
				badge = fmt.Sprintf("%d trk", e.TrackCount)
			} else {
				badge = "DIR"
			}
		case EntryPlaylist:
			icon = "≡"
			label = CleanText(e.Name)
			badge = strings.ToUpper(strings.TrimPrefix(filepath.Ext(e.Name), "."))
		default:
			icon = "♪"
			label = CleanText(e.Name)
			badge = strings.ToUpper(strings.TrimPrefix(filepath.Ext(e.Name), "."))
			iconFG = mutedFG
		}

		if compact {
			writeText(g, 1, rowY, icon, iconFG)
			writeText(g, 3, rowY, Fit(label, max(0, w-4)), fg)
		} else {
			writeText(g, 2, rowY, icon, iconFG)
			badgeX := w - len(badge) - 2
			writeText(g, 5, rowY, Fit(label, max(0, badgeX-7)), fg)
			writeText(g, badgeX, rowY, badge, accentFG)
		}
	}
}

func renderLibPlaylistRows(g *city.Grid, s State, p city.Palette, top, rows int, compact bool) {
	w := g.W
	list := s.LocalPlaylists
	if len(list) == 0 {
		writeText(g, 2, top+rows/2, Fit("No local playlists found (.m3u/.m3u8/.pls) — browse Folders or start with SomaFM", w-4), p.MutedFG)
		return
	}
	sel, scroll := clampWindow(s.LibSelected, s.LibScroll, len(list), rows)
	for r := 0; r < rows && scroll+r < len(list); r++ {
		idx := scroll + r
		pl := list[idx]
		rowY := top + r
		isSel := idx == sel

		bg, fg, accentFG, mutedFG := rowPalette(r, isSel, p)
		fillStrip(g, rowY, fg, bg)

		ext := strings.ToUpper(strings.TrimPrefix(filepath.Ext(pl.Name), "."))
		if compact {
			writeText(g, 1, rowY, "≡", accentFG)
			writeText(g, 3, rowY, Fit(CleanText(pl.Name), max(0, w-4)), fg)
		} else {
			writeText(g, 2, rowY, "≡", accentFG)
			writeText(g, 5, rowY, Fit(CleanText(pl.Name), 30), fg)
			if w >= 72 {
				writeText(g, 37, rowY, Fit(CleanText(ShortenHome(filepath.Dir(pl.Path))), max(0, w-47)), mutedFG)
			}
			writeText(g, w-len(ext)-2, rowY, ext, accentFG)
		}
	}
}

func renderLibRecentRows(g *city.Grid, s State, p city.Palette, top, rows int, compact bool) {
	w := g.W
	list := s.Recent
	if len(list) == 0 {
		writeText(g, 2, top+rows/2, Fit("No recent folders, playlists, or URLs yet — press u for a URL or browse Folders", w-4), p.MutedFG)
		return
	}
	sel, scroll := clampWindow(s.LibSelected, s.LibScroll, len(list), rows)
	for r := 0; r < rows && scroll+r < len(list); r++ {
		idx := scroll + r
		rec := list[idx]
		rowY := top + r
		isSel := idx == sel

		bg, fg, accentFG, mutedFG := rowPalette(r, isSel, p)
		fillStrip(g, rowY, fg, bg)

		icon, badge := "▸", "FOLDER"
		switch rec.Kind {
		case "playlist":
			icon, badge = "≡", "LIST"
		case "url":
			icon, badge = "●", "URL"
		}
		if compact {
			writeText(g, 1, rowY, icon, accentFG)
			writeText(g, 3, rowY, Fit(CleanText(rec.Label), max(0, w-4)), fg)
		} else {
			writeText(g, 2, rowY, icon, accentFG)
			writeText(g, 5, rowY, Fit(CleanText(rec.Label), 28), fg)
			detail := rec.Path
			if rec.Kind != "url" {
				detail = ShortenHome(rec.Path)
			}
			writeText(g, 35, rowY, Fit(CleanText(detail), max(0, w-46)), mutedFG)
			writeText(g, w-len(badge)-2, rowY, badge, accentFG)
		}
	}
}

func renderURLModal(g *city.Grid, s State, p city.Palette) {
	w, h := g.W, g.H
	if w < 16 || h < 4 {
		// Ultra-tiny inline bar on row 0
		fillStrip(g, 0, p.TileBG, p.Active)
		writeText(g, 0, 0, Fit("URL: "+CleanText(s.URLInput)+"_", w), p.TileBG)
		return
	}

	boxW := min(w-4, 72)
	if w <= 42 {
		boxW = w - 2
	}
	boxH := 5
	if h < 7 {
		boxH = min(h, 4)
	}
	ox := (w - boxW) / 2
	oy := (h - boxH) / 2

	// Box frame
	for y := oy; y < oy+boxH; y++ {
		for x := ox; x < ox+boxW; x++ {
			g.PutBG(x, y, ' ', p.TextFG, p.BarBG)
		}
	}
	// Border
	g.PutBG(ox, oy, '┌', p.Accent, p.BarBG)
	g.PutBG(ox+boxW-1, oy, '┐', p.Accent, p.BarBG)
	g.PutBG(ox, oy+boxH-1, '└', p.Accent, p.BarBG)
	g.PutBG(ox+boxW-1, oy+boxH-1, '┘', p.Accent, p.BarBG)
	for x := ox + 1; x < ox+boxW-1; x++ {
		g.PutBG(x, oy, '─', p.Accent, p.BarBG)
		g.PutBG(x, oy+boxH-1, '─', p.Accent, p.BarBG)
	}
	for y := oy + 1; y < oy+boxH-1; y++ {
		g.PutBG(ox, y, '│', p.Accent, p.BarBG)
		g.PutBG(ox+boxW-1, y, '│', p.Accent, p.BarBG)
	}

	title := " OPEN STREAM URL "
	if boxW < 42 {
		title = " STREAM URL "
	}
	writeText(g, ox+2, oy, Fit(title, boxW-4), p.Active)

	// Input row
	inY := oy + 2
	if boxH == 4 {
		inY = oy + 1
	}
	for x := ox + 2; x < ox+boxW-2; x++ {
		g.PutBG(x, inY, ' ', p.TextFG, p.TileBG)
	}
	innerW := max(4, boxW-7)
	display := CleanText(s.URLInput)
	runes := []rune(display)
	if len(runes) > innerW-1 {
		display = "…" + string(runes[len(runes)-(innerW-2):])
	}
	writeText(g, ox+2, inY, "> ", p.Accent)
	writeText(g, ox+4, inY, display+"_", p.TextFG)

	// Hint row
	hintY := inY + 1
	if hintY < oy+boxH-1 {
		hint := "Enter play · Esc cancel · Ctrl+U clear  (MP3, .pls, .m3u)"
		if boxW < 60 {
			hint = "Enter:play  Esc:cancel  ^U:clear"
		}
		writeText(g, ox+2, hintY, Fit(hint, boxW-4), p.MutedFG)
	}
}

func clampWindow(sel, scroll, total, rows int) (int, int) {
	if total <= 0 {
		return 0, 0
	}
	sel = clampInt(sel, 0, total-1)
	if sel < scroll {
		scroll = sel
	}
	if sel >= scroll+rows {
		scroll = sel - rows + 1
	}
	if scroll < 0 {
		scroll = 0
	}
	return sel, scroll
}

func rowPalette(r int, selected bool, p city.Palette) (bg, fg, accentFG, mutedFG city.RGB) {
	if selected {
		return p.Active, p.TileBG, p.TileBG, p.TileBG
	}
	bg = p.SkyZenith
	if r%2 == 1 {
		bg = p.TileBG
	}
	return bg, p.TextFG, p.Accent, p.MutedFG
}
