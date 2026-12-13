package city

import "math"

// Face describes a single horizontal building floor strip that owns window cells.
type Face struct {
	ID    int
	Left  int
	Right int
	Roof  int
	Y     int
	Kind  int
}

// Cell is one terminal character cell in a Grid.
// Ch == 0 means an empty cell (renders as space over the row/default background).
type Cell struct {
	Ch     rune
	FG     RGB
	BG     RGB
	HasBG  bool
	Face   *Face
	Lit    bool
	HasLit bool
}

// Grid is a 2D terminal character buffer.
type Grid struct {
	W, H      int
	Cells     []Cell
	RowBG     []RGB
	DefaultBG RGB
	Faces     []*Face
	Ground    int
	BeaconX   int
	BeaconY   int
	HasBeacon bool
}

// NewGrid allocates a Grid of size w x h.
func NewGrid(w, h int) *Grid {
	if w < 0 {
		w = 0
	}
	if h < 0 {
		h = 0
	}
	return &Grid{
		W:         w,
		H:         h,
		Cells:     make([]Cell, w*h),
		RowBG:     make([]RGB, h),
		DefaultBG: NightBG,
	}
}

// Clear resets all cells and metadata without reallocating.
func (g *Grid) Clear() {
	clear(g.Cells)
	g.Faces = g.Faces[:0]
	g.HasBeacon = false
	for i := range g.RowBG {
		g.RowBG[i] = g.DefaultBG
	}
}

// jsRound matches JavaScript's Math.round (half toward +infinity).
func jsRound(x float64) int {
	return int(math.Floor(x + 0.5))
}

// Put writes a single character at rounded coordinates.
// Passing ch == 0 or ch == ' ' clears the cell (and any underlying facade owner).
func (g *Grid) Put(x, y float64, ch rune, fg RGB) {
	ix, iy := jsRound(x), jsRound(y)
	if ix < 0 || ix >= g.W || iy < 0 || iy >= g.H {
		return
	}
	idx := iy*g.W + ix
	if ch == 0 || ch == ' ' {
		g.Cells[idx] = Cell{}
		return
	}
	g.Cells[idx] = Cell{Ch: ch, FG: fg}
}

// PutBG writes a cell with an explicit background color (e.g. building interior or UI bar).
func (g *Grid) PutBG(x, y int, ch rune, fg, bg RGB) {
	if x < 0 || x >= g.W || y < 0 || y >= g.H {
		return
	}
	idx := y*g.W + x
	if ch == 0 || ch == ' ' {
		g.Cells[idx] = Cell{Ch: ' ', FG: fg, BG: bg, HasBG: true}
		return
	}
	g.Cells[idx] = Cell{Ch: ch, FG: fg, BG: bg, HasBG: true}
}

// Type writes a string horizontally starting at (x, y).
func (g *Grid) Type(x, y float64, text string, fg RGB) {
	i := 0
	for _, r := range text {
		g.Put(x+float64(i), y, r, fg)
		i++
	}
}

// TypeWithBG writes a string horizontally with an explicit background color.
func (g *Grid) TypeWithBG(x, y int, text string, fg, bg RGB) {
	i := 0
	for _, r := range text {
		g.PutBG(x+i, y, r, fg, bg)
		i++
	}
}

// Center writes text centered horizontally around mid.
func (g *Grid) Center(y float64, text string, fg RGB, mid float64) {
	n := len([]rune(text))
	g.Type(float64(jsRound(mid-float64(n)/2.0)), y, text, fg)
}

// Paste copies another grid into g at (ox, oy), preserving each cell's resolved background.
func (g *Grid) Paste(other *Grid, ox, oy int) {
	for j := 0; j < other.H; j++ {
		dy := oy + j
		if dy < 0 || dy >= g.H {
			continue
		}
		rowBG := other.DefaultBG
		if j < len(other.RowBG) {
			rowBG = other.RowBG[j]
		}
		for i := 0; i < other.W; i++ {
			dx := ox + i
			if dx < 0 || dx >= g.W {
				continue
			}
			c := other.Cells[j*other.W+i]
			if !c.HasBG {
				c.BG = rowBG
				c.HasBG = true
			}
			g.Cells[dy*g.W+dx] = c
		}
	}
}

// RollAt is a deterministic hash returning a float in [0, 1).
// Bit-for-bit equivalent to src/engine/characters.js rollAt(seed, i, j, k).
func RollAt(seed, i, j, k int) float64 {
	kk := uint32(int32(k) ^ int32(seed))
	z := (uint32(int32(i)+53) * 0x9e3779b1) ^
		(uint32(int32(j)+139) * 0x85ebca77) ^
		((kk + 7) * 0x1b873593)
	z = (z ^ (z >> 16)) * 0x7feb352d
	z = (z ^ (z >> 15)) * 0x846ca68b
	return float64(z^(z>>16)) / 4294967296.0
}

// DrawStars renders deterministic twinkling stars across the grid.
func DrawStars(g *Grid, seed int, b float64, starSeed int, density float64, p Palette) {
	count := int(math.Ceil(float64(g.W*g.H) * density))
	for i := 0; i < count; i++ {
		x := int(math.Floor(RollAt(seed, i, starSeed, 82) * float64(g.W)))
		y := int(math.Floor(RollAt(seed, i, starSeed, 56) * float64(g.H)))
		bright := i%13 == 0
		phase := math.Sin(b*2.35 + float64(i)*7)
		var ch rune
		if bright {
			if phase > 0.3 {
				ch = '*'
			} else {
				ch = '+'
			}
		} else if i%4 == 0 {
			ch = '+'
		} else {
			ch = '.'
		}
		var fg RGB
		if bright {
			if phase > 0.4 {
				fg = p.StarBright
			} else {
				fg = p.StarMid
			}
		} else if i%3 != 0 {
			fg = p.StarDeep
		} else {
			fg = p.StarDim
		}
		g.Put(float64(x), float64(y), ch, fg)
	}
}

// Glow draws the transmitter spire beacon.
func Glow(g *Grid, x, y int, tint, bright RGB, lit bool) {
	ch := '+'
	fg := tint
	if lit {
		ch = '*'
		fg = bright
	}
	g.Put(float64(x), float64(y), ch, fg)
	if lit && g.H > 27 {
		g.Put(float64(x-1), float64(y), '-', tint)
		g.Put(float64(x+1), float64(y), '-', tint)
		g.Put(float64(x), float64(y-1), '|', tint)
		g.Put(float64(x), float64(y+1), '|', tint)
	}
}
