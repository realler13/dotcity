package city

import (
	"math"
)

// DefaultSeed is the canonical Dotfiles skyline seed.
const DefaultSeed = 283

// Options configures a single DrawCity render.
type Options struct {
	T      float64     // Scene animation time in seconds
	DT     float64     // Frame delta time for LightState fades (0 when stateless)
	Levels Levels      // Audio levels for this frame
	Clock  float64     // Local clock hour in [0, 24)
	Seed   int         // Deterministic layout seed (0 defaults to DefaultSeed)
	Theme  ThemeID     // Sky color theme ("" defaults to ThemeDotfiles)
	Mode   Mode        // ModeCalm, ModeReact, ModeClockOnly
	State  *LightState // Optional temporal smoother for calm fades & flash limiting
}

func frac(x float64) float64 {
	return x - math.Floor(x)
}

func roll(seed, i, j, k int) float64 {
	return RollAt(seed, i, j, k)
}

// DrawCity renders the Dotfiles skyline into grid.
// Every size works cleanly: full city at >=100x25, medium at 60-99x14-24,
// compact at 40x10 (40x12 terminal), and tiny skyline down to 1 row tall.
func DrawCity(g *Grid, opts Options) *Grid {
	if g.W <= 0 || g.H <= 0 {
		return g
	}
	seed := opts.Seed
	if seed == 0 {
		seed = DefaultSeed
	}
	hour := math.Mod(math.Mod(opts.Clock, 24)+24, 24)
	p := PaletteFor(hour, opts.Theme)

	g.DefaultBG = p.SkyZenith
	g.Clear()

	// Ultra-tiny height fallback (1..4 rows): mini skyline silhouette so any terminal works.
	if g.H <= 4 {
		drawTinySkyline(g, opts, seed, hour, p)
		return g
	}

	// Ground placement adapts smoothly so even a 10-row city (40x12 terminal) has
	// sky, buildings, embankment, and shimmering water.
	switch {
	case g.H >= 16:
		g.Ground = max(0, min(g.H-4, jsRound(float64(g.H)*0.765)))
	case g.H >= 9:
		g.Ground = g.H - 3
	default: // 5..8 rows
		g.Ground = g.H - 2
	}

	// Paint subtle sky gradient per row above ground, and soft horizon reflection on water.
	waterRows := max(1, g.H-g.Ground)
	for y := 0; y < g.H; y++ {
		if y < g.Ground {
			tSky := 0.0
			if g.Ground > 1 {
				tSky = float64(y) / float64(g.Ground-1)
			}
			// Concentrate horizon glow near the bottom half of the sky.
			g.RowBG[y] = p.SkyZenith.Lerp(p.SkyHorizon, tSky*tSky)
		} else {
			tWater := float64(y-g.Ground) / float64(waterRows)
			g.RowBG[y] = p.WaterBG.Lerp(p.SkyHorizon, 0.22*(1.0-tWater))
		}
	}

	low := (opts.Levels.Bands[0] + opts.Levels.Bands[1] + opts.Levels.Bands[2] + opts.Levels.Bands[3]) / 4.0
	phase := opts.Levels.River
	if !opts.Levels.HasRiver {
		phase = opts.T * (0.58 + 2.5*clamp01(low))
	}

	cx := drawSky(g, opts.T, hour, seed, p, opts.Mode)
	drawBuildings(g, opts.T, seed, p, opts.Mode)

	if g.W >= 100 && g.H >= 25 {
		drawWheel(g, g.Ground, opts.T, p)
	}
	if g.W >= 96 && g.H >= 22 {
		push := 0.0
		if opts.Levels.Beat {
			push = 1.0
		}
		drawViaduct(g, g.Ground, push, p)
	}

	drawTransmitter(g, opts.Levels.Beat, opts.State.BeaconGlow(), p)
	drawRiver(g, opts.T, phase, cx, seed, p)
	lightRooms(g, opts, seed, p)
	opts.State.Prune()
	return g
}

func drawSky(g *Grid, t, clock float64, seed int, p Palette, mode Mode) float64 {
	w, h := float64(g.W), float64(g.H)
	night := TimeOfDay(clock) == PeriodNight
	var phase float64
	if night {
		phase = math.Mod(clock+4, 24) / 9.0
	} else {
		phase = (clock - 5.0) / 15.0
	}
	cx := w * (0.15 + 0.7*phase)
	cy := h * (0.29 - 0.117*math.Sin(math.Pi*phase))
	if g.H < 12 {
		cy = math.Max(1, float64(g.Ground)*0.32)
	}
	r := math.Max(1.5, math.Min(h*0.148, w*0.064))
	if g.W < 55 || g.H < 12 {
		r = math.Min(r, 1.8)
	}

	starTime := t
	if mode == ModeCalm {
		starTime = t * 0.28 // calm stars twinkle very slowly
	}

	if night {
		density := 0.052
		if g.W < 55 || g.H < 14 {
			density = 0.038
		}
		DrawStars(g, seed, starTime, 47, density, p)
	} else {
		// Thin drifting bands of stippled cloud, with clear sky between them.
		maxJ := int(math.Ceil(h * 0.54))
		for j := 0; j < maxJ && j < g.Ground; j++ {
			for i := 0; i < g.W; i++ {
				v := math.Sin(float64(i)*0.063+float64(j)*0.68+t*0.05) +
					math.Cos(float64(j)*1.22-float64(i)*0.025)
				if v > 1.04 && roll(seed, i, j, 17) < 0.55 {
					ch := '.'
					if v > 1.8 {
						ch = '~'
					} else if v > 1.5 {
						ch = '-'
					}
					g.Put(float64(i), float64(j), ch, p.Haze)
				}
			}
		}
	}

	// Cut a crescent from a disk of stippled type. The sun uses the full disk.
	shades := []rune{':', '=', '+', '#', '%', '@'}
	for j := int(math.Floor(cy - r)); float64(j) <= cy+r; j++ {
		for i := int(math.Floor(cx - 1.83*r)); float64(i) <= cx+1.83*r; i++ {
			x := (float64(i) - cx) / (r * 1.83)
			y := (float64(j) - cy) / r
			outer := math.Hypot(x, y)
			inner := math.Hypot(x-0.475, y+0.26)
			if outer > 1 {
				continue
			}
			if night && inner < 0.9 {
				g.Put(float64(i), float64(j), ' ', p.Disc)
				continue
			}
			var v float64
			if night {
				v = clamp01(0.3 + 0.66*(inner-0.85) + roll(seed, i, j, 4)*0.2)
			} else {
				v = clamp01(0.3 + 0.58*(1-outer) + roll(seed, i, j, 4)*0.2)
			}
			var ch rune
			if outer > 0.91 {
				ch = '*'
			} else if night && inner < 1.03 {
				ch = '+'
			} else {
				ch = shades[int(math.Floor(v*5.99))]
			}
			fg := p.Disc
			if outer > 0.9 {
				fg = p.Rim
			} else if night && inner < 1.03 {
				fg = p.Glow
			}
			g.Put(float64(i), float64(j), ch, fg)
		}
	}

	// Drifting birds (skip when super narrow/short so sky stays airy).
	if g.W >= 50 && g.H >= 12 {
		birdFlap := t * 5
		if mode == ModeCalm {
			birdFlap = t * 2.2
		}
		for i := 0; i < 3; i++ {
			x := (w+10)*frac(0.72+t/33.0) + float64(3*i) - 10
			glyph := "v"
			if math.Cos(birdFlap+float64(i)) > 0 {
				glyph = `\/`
			}
			g.Type(x, h*0.112+math.Abs(float64(i-1)), glyph, p.Bird)
		}
	}
	return cx
}

func addFacade(g *Grid, id, left, right, roof, y, kind int, bg RGB) {
	if y <= roof || y < 0 || y >= g.Ground {
		return
	}
	face := &Face{ID: id, Left: left, Right: right, Roof: roof, Y: y, Kind: kind}
	g.Faces = append(g.Faces, face)
	startX := max(0, left+1)
	endX := min(right, g.W)
	for x := startX; x < endX; x++ {
		g.Cells[y*g.W+x] = Cell{
			Ch:    0,
			FG:    Dusk,
			BG:    bg,
			HasBG: true,
			Face:  face,
		}
	}
}

type towerLot struct {
	center float64
	width  float64
	rise   float64
	kind   int
}

var fullLots = []towerLot{
	{0.012, 0.072, 0.49, 1}, {0.097, 0.082, 0.58, 0}, {0.172, 0.061, 0.36, 2},
	{0.235, 0.059, 0.22, 3}, {0.318, 0.066, 0.32, 1}, {0.398, 0.079, 0.49, 2},
	{0.470, 0.064, 0.405, 0}, {0.655, 0.085, 0.44, 3}, {0.739, 0.067, 0.55, 1},
	{0.835, 0.105, 0.42, 0}, {0.925, 0.061, 0.63, 2}, {0.990, 0.059, 0.38, 1},
}

// Curated subset for narrow terminals (<60 cols) so towers stay distinct and readable.
var compactLots = []towerLot{
	{0.09, 0.14, 0.52, 0},
	{0.24, 0.14, 0.62, 2},
	{0.39, 0.13, 0.42, 1},
	{0.72, 0.14, 0.56, 3},
	{0.89, 0.15, 0.66, 0},
}

func drawBoxRow(g *Grid, x, y, span int, leftCh, midCh, rightCh rune, fg, bg RGB) {
	if span < 2 {
		return
	}
	g.PutBG(x, y, leftCh, fg, bg)
	for i := 1; i < span-1; i++ {
		g.PutBG(x+i, y, midCh, fg, bg)
	}
	g.PutBG(x+span-1, y, rightCh, fg, bg)
}

func drawBuildings(g *Grid, t float64, seed int, p Palette, mode Mode) {
	w, ground := g.W, g.Ground

	// Background low-rise skyline
	step := 4
	if w < 52 {
		step = 5
	}
	for x := 0; x < w; x += step {
		roof := ground - jsRound((0.108+0.245*roll(seed, x, 4, 0))*float64(ground))
		if roof >= ground-1 {
			roof = ground - 2
		}
		if roof < 1 {
			roof = 1
		}
		g.TypeWithBG(x, roof, "_--_", p.BackTower, p.BuildingBG)
		for j := roof + 1; j < ground; j++ {
			g.TypeWithBG(x, j, "|  |", p.BackTower, p.BuildingBG)
			addFacade(g, 100+x, x, x+3, roof, j, 4, p.BuildingBG)
		}
	}

	antennaPeriod := t
	if mode == ModeCalm {
		antennaPeriod = t * 0.35 // slow 2.8s pulse on rooftop beacons
	}

	drawTower := func(id int, lot towerLot, front bool) {
		minSpan := 5
		if w < 50 {
			minSpan = 4
		}
		span := max(minSpan, jsRound(float64(w)*lot.width))
		x := jsRound(float64(w)*lot.center - float64(span)*0.5)
		high := max(3, jsRound(float64(ground)*lot.rise))
		if high > ground-1 {
			high = max(2, ground-1)
		}
		y := ground - high
		edge := p.Outlines[id%4]
		if front {
			edge = p.FrontEdge
		}
		mid := x + span/2

		if !front && high > 4 && g.H >= 12 {
			switch id % 3 {
			case 0:
				g.Type(float64(mid-2), float64(y-1), "-#|#-", edge)
				g.Put(float64(mid), float64(y-2), '|', edge)
			case 1:
				g.Type(float64(mid-2), float64(y-1), "_-|_", edge)
				g.Type(float64(mid-2), float64(y-2), ` /\ `, edge)
			default:
				g.Put(float64(mid), float64(y-1), '|', edge)
				ch := '*'
				if frac(antennaPeriod) < 0.46 {
					ch = '+'
				}
				g.Put(float64(mid), float64(y-2), ch, p.Antenna)
			}
		}

		drawBoxRow(g, x, y, span, '┌', '─', '┐', edge, p.BuildingBG)
		for row := 1; row < high; row++ {
			j := y + row
			if lot.kind == 0 && row%4 == 0 {
				drawBoxRow(g, x, j, span, '├', '─', '┤', p.FrontEdge, p.BuildingBG)
				continue
			}
			drawBoxRow(g, x, j, span, '│', ' ', '│', edge, p.BuildingBG)
			addFacade(g, id, x, x+span-1, y, j, lot.kind, p.BuildingBG)
			if lot.kind == 1 && span >= 8 {
				g.TypeWithBG(x+1, j, "//│", p.FrontEdge, p.BuildingBG)
			}
		}
	}

	lots := fullLots
	if w < 58 {
		lots = compactLots
	}
	for i, lot := range lots {
		drawTower(i, lot, false)
	}

	if g.H >= 29 && w >= 72 {
		for i := 0; i < 10; i++ {
			lot := towerLot{
				center: 0.04 + float64(i)*0.103,
				width:  0.07 + roll(seed, i, 55, 0)*0.036,
				rise:   0.09 + 0.16*roll(seed, i, 5, 0),
				kind:   i % 4,
			}
			drawTower(20+i, lot, true)
		}
	}
}

func drawWheel(g *Grid, ground int, b float64, p Palette) {
	cx := jsRound(float64(g.W) * 0.795)
	r := int(math.Floor(math.Min(float64(g.W)*0.088, float64(ground)*0.29)))
	if r < 2 {
		return
	}
	cy := ground - r - 2
	rx := 1.77 * float64(r)
	irx := jsRound(rx)
	for y := -r; y <= r; y++ {
		for x := -irx; x <= irx; x++ {
			d := math.Hypot(float64(x)/rx, float64(y)/float64(r))
			if d <= 1.02 {
				if math.Abs(d-1) < 0.65/float64(r) {
					g.Put(float64(cx+x), float64(cy+y), '+', p.WheelRim)
				} else {
					g.Put(float64(cx+x), float64(cy+y), ' ', p.WheelRim)
				}
			}
		}
	}
	for i := 0; i < 8; i++ {
		a := math.Pi * (float64(i)/4.0 + b/24.0)
		dx := rx * math.Cos(a)
		dy := float64(r) * math.Sin(a)
		for j := 1; j < r; j++ {
			g.Put(float64(cx)+dx*float64(j)/float64(r), float64(cy)+dy*float64(j)/float64(r), '.', p.WheelSpoke)
		}
		cabin := p.CabinA
		if i%2 != 0 {
			cabin = p.CabinB
		}
		g.Put(float64(cx)+dx, float64(cy)+dy, 'o', cabin)
	}
	for y := 1; y <= r+1; y++ {
		g.Put(float64(cx)-float64(y)*0.66, float64(cy+y), '/', p.WheelLeg)
		g.Put(float64(cx)+float64(y)*0.66, float64(cy+y), '\\', p.WheelLeg)
	}
	g.Put(float64(cx), float64(cy), '@', p.WheelHub)
}

func drawViaduct(g *Grid, ground int, push float64, p Palette) {
	span := max(1, jsRound(float64(g.W)*0.123))
	cx := jsRound(float64(g.W) * 0.238)
	rise := max(2, jsRound(float64(ground)*0.24))
	deck := ground - 2
	for x := -span; x <= span; x++ {
		ratio := float64(x) / float64(span)
		top := deck - 1 - jsRound(float64(rise)*ratio*ratio)
		for y := top + 1; y < deck; y++ {
			ch := '│'
			if x%3 != 0 {
				ch = ' '
			}
			g.Put(float64(cx+x), float64(y), ch, p.ViaductWire)
		}
		g.Put(float64(cx+x), float64(deck), '═', p.ViaductDeck)
		topCh := '/'
		if x == 0 {
			topCh = '_'
		} else if x < 0 {
			topCh = '\\'
		}
		g.Put(float64(cx+x), float64(top), topCh, p.ViaductTop)
	}
	for _, x := range []int{cx - span, cx + span} {
		for j := deck - rise - 2; j <= deck; j++ {
			g.Put(float64(x), float64(j), '║', p.ViaductPost)
		}
		ch := '+'
		if push > 0.15 {
			ch = '*'
		}
		g.Put(float64(x), float64(deck-rise-3), ch, p.Beacon)
	}
}

func drawTransmitter(g *Grid, beat bool, beaconGlow float64, p Palette) {
	w, h, ground := g.W, g.H, g.Ground
	m := jsRound(float64(w) * 0.564)
	high := max(3, jsRound(float64(ground)*0.645))
	if high > ground-2 {
		high = max(2, ground-2)
	}
	half := max(2, int(math.Floor(float64(w)*0.054)))
	if w >= 60 {
		half = max(3, half)
	}
	top := ground - high
	spireH := 2
	if h >= 29 {
		spireH = 5
	} else if h >= 14 {
		spireH = 3
	}
	steeple := max(0, top-spireH)

	for j := steeple + 1; j < top; j++ {
		g.Put(float64(m), float64(j), '│', p.BrightLamp)
		if j > steeple+1 && h >= 29 {
			g.Put(float64(m-1), float64(j), '/', p.Disc)
			g.Put(float64(m+1), float64(j), '\\', p.Disc)
		}
	}

	beaconTint := p.Disc
	if beaconGlow > 0.15 && !beat {
		beaconTint = p.Disc.Lerp(p.BrightLamp, beaconGlow*0.7)
	}
	Glow(g, m, steeple, beaconTint, p.BrightLamp, beat)
	if beat && w >= 50 {
		g.Type(float64(m-4), float64(steeple), "((", p.Antenna)
		g.Type(float64(m+3), float64(steeple), "))", p.Antenna)
	}
	g.BeaconX = m
	g.BeaconY = steeple
	g.HasBeacon = true

	tierRoof := top
	tierStep := jsRound(float64(high) * 0.34)
	for j := top; j < ground; j++ {
		tier := j - top
		var d int
		if tier < 2 {
			d = min(2, half)
		} else if tier < tierStep {
			d = max(min(2, half), half-2)
		} else {
			d = half
		}
		if tier == 0 || (tier == 2 && high > 4) || (tier == tierStep && tierStep > 2) {
			tierRoof = j
			drawBoxRow(g, m-d, j, max(3, 2*d+1), '╔', '═', '╗', p.TowerAccent, p.BuildingBG)
		} else {
			drawBoxRow(g, m-d, j, max(3, 2*d+1), '║', ' ', '║', p.TowerAccent, p.BuildingBG)
			addFacade(g, 50, m-d, m+d, tierRoof, j, 5, p.BuildingBG)
			if d >= 3 {
				for x := 1 - d; x < d; x++ {
					if absInt(x)%3 == 2 {
						g.PutBG(m+x, j, '│', p.TowerFrame, p.BuildingBG)
					}
				}
			}
		}
	}
}

func drawRiver(g *Grid, t, phase, cx float64, seed int, p Palette) {
	w, h, ground := g.W, g.H, g.Ground
	var train string
	switch {
	case h >= 29 && w >= 80:
		car := "[o [] [] [] [] o]"
		train = "<" + car + "-" + car + "-" + car + ">"
	case w >= 55:
		car := "[o = = o]"
		train = "<" + car + "-" + car + "-" + car + ">"
	default:
		train = "<[o=o]-[o=o]>"
	}

	trainRunes := []rune(train)
	xx := jsRound(frac(0.25+t/12.0)*float64(w+len(trainRunes)) - float64(len(trainRunes)))
	if ground-1 >= 0 {
		for i, ch := range trainRunes {
			fg := p.TrainBody
			if ch == 'o' || ch == '>' {
				fg = p.TrainLamp
			}
			g.Put(float64(xx+i), float64(ground-1), ch, fg)
		}
	}

	if ground < h {
		for x := 0; x < w; x++ {
			g.Put(float64(x), float64(ground), '═', p.RiverBank)
		}
	}
	if ground+1 < h && h-ground >= 3 {
		for x := 0; x < w; x++ {
			ch := '╲'
			if x%2 == 1 {
				ch = '╱'
			}
			g.Put(float64(x), float64(ground+1), ch, p.RiverBrace)
		}
	}

	waterStart := ground + 2
	if h-ground < 3 {
		waterStart = ground + 1
	}
	ripples := []rune("._-~=-.")
	for j := waterStart; j < h; j++ {
		for i := 0; i < w; i++ {
			k := int(math.Floor(phase*5.0 + roll(seed, i, j, 91)))
			n := roll(seed, i, j, k)
			wave := math.Sin(float64(j)*3.72 + phase*2.4 + float64(i)*0.25)
			moonlight := math.Abs(float64(i)-cx+wave*2.0)/float64(w) < 0.084*n
			towerlight := math.Abs(float64(i)-float64(w)*0.56+wave*3.0)/float64(w) < 0.061*n
			if n < 0.47 && !moonlight && !towerlight {
				continue
			}
			var tint RGB
			switch {
			case moonlight:
				if n > 0.78 {
					tint = p.Disc
				} else {
					tint = p.Glow
				}
			case towerlight:
				tint = p.TowerAccent
			case n > 0.91:
				tint = p.River
			default:
				tint = p.RiverBase
			}
			if j == waterStart && i > xx && i < xx+len(trainRunes) && n > 0.74 {
				tint = p.TrainBody
			}
			ch := ripples[int(math.Floor(frac(wave*0.4+n)*7.0))]
			g.Put(float64(i), float64(j), ch, tint)
		}
	}
}

func lightRooms(g *Grid, opts Options, seed int, p Palette) {
	global := 0.52*math.Sqrt(clamp01(opts.Levels.RMS)) + 0.12*clamp01(opts.Levels.Peak)
	// Gentle musical breathing for already-lit windows in calm mode.
	breathe := 0.88 + 0.18*clamp01(opts.Levels.RMS)
	if opts.Mode != ModeCalm {
		breathe = 1.0
	}

	for _, face := range g.Faces {
		id, left, right, y, kind := face.ID, face.Left, face.Right, face.Y, face.Kind
		band := ((id * 5) + (y / 3)) % 16
		level := global + 0.36*math.Sqrt(clamp01(opts.Levels.Bands[band]))
		lamp := p.Lamps[id%len(p.Lamps)]
		dark := p.DarkWindow
		if id >= 20 && id < 30 {
			dark = p.FrontDark
		}
		row := y * g.W
		startX := max(0, left+1)
		endX := min(right, g.W)

		for x := startX; x < endX; x++ {
			i := row + x
			cell := &g.Cells[i]
			if cell.Face != face {
				continue
			}
			column := x - left
			wide := (kind == 5 || (kind < 4 && y%3 == 1)) &&
				x+2 < right && x+2 < g.W &&
				g.Cells[i+1].Face == face && g.Cells[i+2].Face == face

			threshold := roll(seed, id*401+column, y, 33)
			targetLevel := p.Base + 0.8*level

			var brightness float64
			var lit bool
			if opts.State != nil {
				brightness, lit = opts.State.EvalWindow(
					WindowKey{FaceID: id, Col: column, Row: y},
					threshold, targetLevel, opts.Mode, opts.DT,
				)
			} else {
				lit = threshold < targetLevel
				if lit {
					brightness = 1.0
				}
			}

			// Compute smooth RGB color from dark -> warm lamp (with gentle breathing).
			targetLamp := lamp
			if level > 0.78 && threshold > 0.6 {
				targetLamp = p.BrightLamp
			}
			if lit && breathe != 1.0 {
				targetLamp = dark.Lerp(targetLamp, clamp01(breathe))
			}
			fg := dark.Lerp(targetLamp, brightness)

			if wide {
				var runes [3]rune
				switch {
				case brightness >= 0.72:
					runes = [3]rune{'[', '█', ']'}
				case brightness >= 0.45:
					runes = [3]rune{'[', '▓', ']'}
				case brightness >= 0.22:
					runes = [3]rune{'[', '▒', ']'}
				default:
					runes = [3]rune{'[', '.', ']'}
				}
				// Ensure the WindowOnBuildings invariant: '█' always has lit==true and '[',']' flanking.
				if runes[1] == '█' {
					lit = true
				}
				for k := 0; k < 3; k++ {
					g.Cells[i+k].Ch = runes[k]
					g.Cells[i+k].FG = fg
					g.Cells[i+k].Lit = lit
					g.Cells[i+k].HasLit = true
				}
				x += 2
			} else if kind != 4 && column%3 == 0 {
				g.Cells[i] = Cell{Ch: ' ', FG: fg, BG: p.BuildingBG, HasBG: true}
			} else {
				var ch rune
				switch kind {
				case 0:
					if column%3 == 1 {
						ch = '['
					} else {
						ch = ']'
					}
				case 1:
					if column%2 != 0 {
						ch = ':'
					} else {
						ch = 'H'
					}
				case 2:
					ch = '='
				case 3:
					if y%2 != 0 {
						ch = '#'
					} else {
						ch = ':'
					}
				default:
					if y%2 != 0 {
						ch = ':'
					} else {
						ch = '.'
					}
				}
				cell.Ch = ch
				cell.FG = fg
				cell.Lit = lit
				cell.HasLit = true
			}
		}
	}
}

// drawTinySkyline renders a tasteful miniature skyline for ultra-small terminals (height 1..4).
func drawTinySkyline(g *Grid, opts Options, seed int, hour float64, p Palette) {
	g.Ground = g.H
	for y := 0; y < g.H; y++ {
		tSky := 0.0
		if g.H > 1 {
			tSky = float64(y) / float64(g.H-1)
		}
		g.RowBG[y] = p.SkyZenith.Lerp(p.SkyHorizon, tSky)
	}

	level := 0.5*math.Sqrt(clamp01(opts.Levels.RMS)) + 0.15*clamp01(opts.Levels.Peak)
	blocks := []rune{'▁', '▂', '▃', '▄', '▅', '▆', '▇', '█'}

	if g.H == 1 {
		// Single-row mini skyline bar with softly glowing buildings.
		for x := 0; x < g.W; x++ {
			bh := int(math.Floor(roll(seed, x, 7, 1) * float64(len(blocks))))
			band := (x * 16) / max(1, g.W)
			bl := clamp01(p.Base + 0.7*level + 0.3*opts.Levels.Bands[band%16])
			fg := p.BackTower.Lerp(p.Lamps[x%len(p.Lamps)], bl)
			g.Put(float64(x), 0, blocks[bh], fg)
		}
		return
	}

	// Height 2..4: tiny moon/stars on top row, compact skyline below, optional water line.
	skyRows := 1
	waterRow := -1
	if g.H == 4 {
		waterRow = 3
	}
	baseRow := g.H - 1
	if waterRow >= 0 {
		baseRow = waterRow - 1
		g.RowBG[waterRow] = p.WaterBG
	}

	// Moon/sun dot
	moonX := jsRound(float64(g.W) * 0.22)
	if TimeOfDay(hour) == PeriodNight {
		g.Put(float64(moonX), 0, '☾', p.Disc)
	} else {
		g.Put(float64(moonX), 0, '☀', p.Disc)
	}
	// Transmitter spire
	tx := jsRound(float64(g.W) * 0.56)
	g.Put(float64(tx), 0, '+', p.Disc.Lerp(p.BrightLamp, opts.State.BeaconGlow()))
	g.BeaconX = tx
	g.BeaconY = 0
	g.HasBeacon = true

	// Mini towers
	for x := 0; x < g.W; x++ {
		hFrac := roll(seed, x/2, 9, 2)
		topY := baseRow - int(math.Round(hFrac*float64(baseRow-skyRows)))
		if topY < skyRows {
			topY = skyRows
		}
		if x == tx {
			topY = 1
		}
		for y := topY; y <= baseRow; y++ {
			threshold := roll(seed, x*19+y, y, 33)
			lit := threshold < p.Base+0.75*level
			fg := p.DarkWindow
			ch := '▓'
			if lit {
				fg = p.Lamps[(x/2)%len(p.Lamps)]
				ch = '█'
			} else if y == topY {
				fg = p.Outlines[(x/2)%4]
				ch = '▄'
			}
			g.PutBG(x, y, ch, fg, p.BuildingBG)
		}
	}

	if waterRow >= 0 {
		for x := 0; x < g.W; x++ {
			ch := '~'
			if (x+int(opts.T*2))%3 == 0 {
				ch = '-'
			}
			fg := p.RiverBase
			if absInt(x-tx) <= 2 {
				fg = p.TowerAccent
			} else if absInt(x-moonX) <= 2 {
				fg = p.Glow
			}
			g.Put(float64(x), float64(waterRow), ch, fg)
		}
	}
}

// WindowsOnBuildings verifies that every lit window cell belongs to a valid surviving floor
// and every '█' cell is flanked by matching '[' and ']' on the same face.
func WindowsOnBuildings(g *Grid) bool {
	faceSet := make(map[*Face]struct{}, len(g.Faces))
	for _, f := range g.Faces {
		faceSet[f] = struct{}{}
	}
	for i, c := range g.Cells {
		if c.Ch == 0 {
			continue
		}
		if c.Face == nil {
			if c.HasLit || c.Ch == '█' {
				return false
			}
			continue
		}
		if _, ok := faceSet[c.Face]; !ok {
			return false
		}
		if !c.HasLit {
			return false
		}
		x := i % g.W
		y := i / g.W
		if x <= c.Face.Left || x >= c.Face.Right || y != c.Face.Y || y <= c.Face.Roof || y >= g.Ground {
			return false
		}
		if c.Ch == '█' {
			if x <= 0 || x+1 >= g.W {
				return false
			}
			prev := g.Cells[i-1]
			next := g.Cells[i+1]
			if !c.Lit || prev.Ch != '[' || next.Ch != ']' ||
				!prev.Lit || !next.Lit ||
				prev.Face != c.Face || next.Face != c.Face {
				return false
			}
		}
	}
	return true
}

func absInt(x int) int {
	if x < 0 {
		return -x
	}
	return x
}
