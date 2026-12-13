package ui

import (
	"os"
	"strconv"
	"strings"
	"unicode/utf8"

	"dotcity/internal/city"
)

// ColorMode controls ANSI color emission.
type ColorMode int

const (
	ColorTruecolor ColorMode = iota
	Color256
)

// DetectColorMode checks environment variables for 24-bit color support,
// gracefully falling back to xterm-256 colors when truecolor is not advertised.
func DetectColorMode() ColorMode {
	ct := strings.ToLower(os.Getenv("COLORTERM"))
	if strings.Contains(ct, "truecolor") || strings.Contains(ct, "24bit") {
		return ColorTruecolor
	}
	term := strings.ToLower(os.Getenv("TERM"))
	if strings.Contains(term, "direct") ||
		strings.Contains(term, "ghostty") ||
		strings.Contains(term, "kitty") ||
		strings.Contains(term, "alacritty") ||
		strings.Contains(term, "wezterm") ||
		strings.Contains(term, "iterm") {
		return ColorTruecolor
	}
	return Color256
}

const (
	// EnterAltScreen switches to the alternate buffer, hides cursor, disables autowrap, clears.
	EnterAltScreen = "\x1b[?1049h\x1b[?25l\x1b[?7l\x1b[2J\x1b[H"
	// LeaveAltScreen resets attributes, re-enables autowrap, shows cursor, restores main buffer.
	LeaveAltScreen = "\x1b[0m\x1b[?7h\x1b[?25h\x1b[?1049l"
)

// Renderer performs low-allocation incremental ANSI diffing between frames.
type Renderer struct {
	Mode ColorMode
	buf  []byte
}

// NewRenderer creates a Renderer using the given color mode.
func NewRenderer(mode ColorMode) *Renderer {
	return &Renderer{
		Mode: mode,
		buf:  make([]byte, 0, 32*1024),
	}
}

func resolveCell(g *city.Grid, idx int) (ch rune, fg, bg city.RGB) {
	c := g.Cells[idx]
	bg = g.DefaultBG
	if c.HasBG {
		bg = c.BG
	} else {
		y := idx / g.W
		if y < len(g.RowBG) {
			bg = g.RowBG[y]
		}
	}
	if c.Ch == 0 {
		return ' ', city.Pearl, bg
	}
	return c.Ch, c.FG, bg
}

// Diff encodes only the cells changed between prev and curr.
// If prev is nil or has different dimensions, the entire screen is redrawn.
func (r *Renderer) Diff(curr, prev *city.Grid) []byte {
	r.buf = r.buf[:0]
	if curr == nil || curr.W <= 0 || curr.H <= 0 {
		return r.buf
	}
	hasPrev := prev != nil && prev.W == curr.W && prev.H == curr.H
	if !hasPrev {
		r.buf = append(r.buf, "\x1b[2J"...)
	}

	var lastFG, lastBG city.RGB
	var hasFG, hasBG bool
	contiguous := false

	total := curr.W * curr.H
	for i := 0; i < total; i++ {
		ch, fg, bg := resolveCell(curr, i)
		if hasPrev {
			pch, pfg, pbg := resolveCell(prev, i)
			if pch == ch && pbg == bg && (ch == ' ' || pfg == fg) {
				contiguous = false
				continue
			}
		}

		x := i % curr.W
		y := i / curr.W
		if !contiguous || x == 0 {
			r.buf = appendCursor(r.buf, x, y)
		}
		if !hasBG || bg != lastBG {
			r.buf = appendBG(r.buf, bg, r.Mode)
			lastBG = bg
			hasBG = true
		}
		if ch != ' ' && (!hasFG || fg != lastFG) {
			r.buf = appendFG(r.buf, fg, r.Mode)
			lastFG = fg
			hasFG = true
		}
		r.buf = utf8.AppendRune(r.buf, ch)
		contiguous = true
	}
	return r.buf
}

// Lines renders a Grid to portable plain text or ANSI-colored lines (no cursor or alt-screen codes).
// Matches the snapshot format in snapshots/*.txt and snapshots/*.ans.
func Lines(g *city.Grid, ansi bool, mode ColorMode) string {
	if g == nil || g.W <= 0 || g.H <= 0 {
		return ""
	}
	buf := make([]byte, 0, g.W*g.H*2)
	for y := 0; y < g.H; y++ {
		var lastFG, lastBG city.RGB
		var hasFG, hasBG bool
		for x := 0; x < g.W; x++ {
			ch, fg, bg := resolveCell(g, y*g.W+x)
			if ansi {
				if !hasBG || bg != lastBG {
					buf = appendBG(buf, bg, mode)
					lastBG = bg
					hasBG = true
				}
				if ch != ' ' && (!hasFG || fg != lastFG) {
					buf = appendFG(buf, fg, mode)
					lastFG = fg
					hasFG = true
				}
			}
			buf = utf8.AppendRune(buf, ch)
		}
		if ansi {
			buf = append(buf, "\x1b[0m"...)
		}
		buf = append(buf, '\n')
	}
	return string(buf)
}

func appendCursor(b []byte, x, y int) []byte {
	b = append(b, '\x1b', '[')
	b = strconv.AppendInt(b, int64(y+1), 10)
	b = append(b, ';')
	b = strconv.AppendInt(b, int64(x+1), 10)
	b = append(b, 'H')
	return b
}

func appendFG(b []byte, c city.RGB, mode ColorMode) []byte {
	if mode == Color256 {
		b = append(b, "\x1b[38;5;"...)
		b = strconv.AppendInt(b, int64(c.ANSI256()), 10)
		return append(b, 'm')
	}
	b = append(b, "\x1b[38;2;"...)
	b = strconv.AppendInt(b, int64(c.R), 10)
	b = append(b, ';')
	b = strconv.AppendInt(b, int64(c.G), 10)
	b = append(b, ';')
	b = strconv.AppendInt(b, int64(c.B), 10)
	return append(b, 'm')
}

func appendBG(b []byte, c city.RGB, mode ColorMode) []byte {
	if mode == Color256 {
		b = append(b, "\x1b[48;5;"...)
		b = strconv.AppendInt(b, int64(c.ANSI256()), 10)
		return append(b, 'm')
	}
	b = append(b, "\x1b[48;2;"...)
	b = strconv.AppendInt(b, int64(c.R), 10)
	b = append(b, ';')
	b = strconv.AppendInt(b, int64(c.G), 10)
	b = append(b, ';')
	b = strconv.AppendInt(b, int64(c.B), 10)
	return append(b, 'm')
}
