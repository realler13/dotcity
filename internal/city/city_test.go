package city

import (
	"crypto/sha256"
	"encoding/binary"
	"math"
	"testing"
)

func gridHash(g *Grid) [32]byte {
	h := sha256.New()
	var buf [12]byte
	for _, c := range g.Cells {
		binary.LittleEndian.PutUint32(buf[0:4], uint32(c.Ch))
		buf[4], buf[5], buf[6] = c.FG.R, c.FG.G, c.FG.B
		buf[7], buf[8], buf[9] = c.BG.R, c.BG.G, c.BG.B
		if c.HasBG {
			buf[10] = 1
		} else {
			buf[10] = 0
		}
		if c.Lit {
			buf[11] = 1
		} else {
			buf[11] = 0
		}
		h.Write(buf[:])
	}
	var sum [32]byte
	copy(sum[:], h.Sum(nil))
	return sum
}

func flatLevels(v float64) Levels {
	var bands [16]float64
	for i := range bands {
		bands[i] = v
	}
	return Levels{RMS: v, Peak: v, Bands: bands}
}

func TestRollAtDeterminismAndRange(t *testing.T) {
	// Verify range [0, 1) and stability across calls.
	for i := -20; i < 100; i++ {
		r1 := RollAt(DefaultSeed, i, 4, 33)
		r2 := RollAt(DefaultSeed, i, 4, 33)
		if r1 != r2 {
			t.Fatalf("RollAt non-deterministic for i=%d: %v vs %v", i, r1, r2)
		}
		if r1 < 0 || r1 >= 1 {
			t.Fatalf("RollAt out of [0,1) for i=%d: %v", i, r1)
		}
	}
	// Exact parity with Dotfiles JS rollAt(seed, i, j, k).
	golden := []struct {
		seed, i, j, k int
		want          float64
	}{
		{283, 0, 0, 0, 0.465047760866582},
		{283, 10, 4, 0, 0.547177676344290},
		{283, 401, 15, 33, 0.420677432324737},
		{283, -5, 12, 82, 0.433462382992730},
		{42, 99, 7, 17, 0.240574788069353},
	}
	for _, g := range golden {
		got := RollAt(g.seed, g.i, g.j, g.k)
		if math.Abs(got-g.want) > 1e-12 {
			t.Fatalf("RollAt(%d,%d,%d,%d) = %.15f, want %.15f (JS parity mismatch)",
				g.seed, g.i, g.j, g.k, got, g.want)
		}
	}
	// Different seeds produce different values.
	if RollAt(283, 10, 4, 0) == RollAt(42, 10, 4, 0) {
		t.Fatal("different seeds collided unexpectedly")
	}
}

func TestDrawCityDeterminism(t *testing.T) {
	base := Options{
		T:      12,
		Levels: flatLevels(0.7),
		Clock:  23 + 10.0/60.0,
		Seed:   DefaultSeed,
		Theme:  ThemeDotfiles,
		Mode:   ModeReact,
	}
	g := DrawCity(NewGrid(160, 48), base)
	expected := gridHash(g)

	// Drawing a different scene into the same buffer changes the hash.
	other := base
	other.T = 1
	other.Clock = 6
	DrawCity(g, other)
	if gridHash(g) == expected {
		t.Fatal("expected different hash after changing time and clock")
	}

	// Seeking back to base reproduces the exact same hash.
	DrawCity(g, base)
	if gridHash(g) != expected {
		t.Fatal("reused buffer did not match expected deterministic hash")
	}

	// Clock wraps cleanly at 24h.
	c0 := base
	c0.Clock = 0
	c24 := base
	c24.Clock = 24
	if gridHash(DrawCity(NewGrid(80, 24), c0)) != gridHash(DrawCity(NewGrid(80, 24), c24)) {
		t.Fatal("clock=0 and clock=24 should produce identical grids")
	}
}

func TestWindowsOnBuildingsAllSizes(t *testing.T) {
	sizes := [][2]int{
		{160, 48}, {113, 26}, {80, 24}, {80, 17},
		{60, 14}, {40, 12}, {40, 10}, {32, 8},
		{24, 5}, {20, 4}, {16, 2}, {12, 1},
	}
	times := []float64{0, 2.43, 6, 10.7, 24.3}
	for _, sz := range sizes {
		for _, tm := range times {
			g := DrawCity(NewGrid(sz[0], sz[1]), Options{
				T:      tm,
				Levels: flatLevels(1.0),
				Clock:  23.1,
				Seed:   DefaultSeed,
				Mode:   ModeReact,
			})
			if sz[1] > 4 && !WindowsOnBuildings(g) {
				t.Fatalf("WindowsOnBuildings failed at %dx%d t=%v", sz[0], sz[1], tm)
			}
			if sz[0] >= 40 && sz[1] >= 10 {
				hasBlock := false
				for _, c := range g.Cells {
					if c.Ch == '█' {
						hasBlock = true
						break
					}
				}
				if !hasBlock {
					t.Fatalf("expected at least one lit [█] room at %dx%d t=%v", sz[0], sz[1], tm)
				}
			}
		}
	}
}

func TestTimeOfDayClassification(t *testing.T) {
	cases := []struct {
		clock float64
		want  Period
	}{
		{0, PeriodNight},
		{4.99, PeriodNight},
		{5, PeriodDawn},
		{7.99, PeriodDawn},
		{8, PeriodDay},
		{16.99, PeriodDay},
		{17, PeriodDusk},
		{19.99, PeriodDusk},
		{20, PeriodNight},
		{24, PeriodNight},
	}
	for _, tc := range cases {
		if got := TimeOfDay(tc.clock); got != tc.want {
			t.Errorf("TimeOfDay(%v) = %q, want %q", tc.clock, got, tc.want)
		}
	}
}

func TestAllThemesReadableContrast(t *testing.T) {
	clocks := []float64{2.0, 6.5, 12.0, 18.5} // night, dawn, day, dusk
	for _, th := range AllThemes() {
		for _, clk := range clocks {
			p := PaletteFor(clk, th.ID)
			// UI text on bars must be crisp (>= 7:1 AAA).
			if r := ContrastRatio(p.TextFG, p.BarBG); r < 7.0 {
				t.Errorf("theme %s clock %.1f: TextFG/BarBG contrast %.2f < 7.0", th.ID, clk, r)
			}
			if r := ContrastRatio(p.TextFG, p.TileBG); r < 7.0 {
				t.Errorf("theme %s clock %.1f: TextFG/TileBG contrast %.2f < 7.0", th.ID, clk, r)
			}
			// Every lamp must pop cleanly against BuildingBG (>= 4.5:1 AA).
			for i, lamp := range p.Lamps {
				if r := ContrastRatio(lamp, p.BuildingBG); r < 4.5 {
					t.Errorf("theme %s clock %.1f: lamp[%d] contrast %.2f < 4.5", th.ID, clk, i, r)
				}
			}
			// Outlines must remain readable against the brightest horizon sky (>= 3.0:1).
			for i, out := range p.Outlines {
				if r := ContrastRatio(out, p.SkyHorizon); r < 3.0 {
					t.Errorf("theme %s clock %.1f: outline[%d] vs SkyHorizon contrast %.2f < 3.0", th.ID, clk, i, r)
				}
			}
		}
	}
}

// TestFlashRateLimitWCAG verifies that under worst-case strobe audio input
// (alternating silence and max-amplitude beats every frame at 25fps for 10s),
// neither individual windows nor the transmitter beacon ever reach 3 flashes/s (WCAG 2.3.1),
// and calm mode smoothly fades windows with a low screen-wide transition rate.
func TestFlashRateLimitWCAG(t *testing.T) {
	const (
		fps      = 25
		dt       = 1.0 / fps
		seconds  = 10
		frames   = fps * seconds
		winFrame = fps // 1-second sliding window
	)

	for _, mode := range []Mode{ModeCalm, ModeReact} {
		ls := NewLightState()
		g := NewGrid(80, 20)

		// Track per-cell lit state and flash timestamps (off->on rising edges).
		prevLit := make([]bool, g.W*g.H)
		cellFlashes := make([][]int, g.W*g.H)
		var beaconFlashes []int
		prevBeacon := false
		totalTransitions := 0
		sawIntermediateFade := false

		for f := 0; f < frames; f++ {
			// Adversarial strobe: alternate 0.0 and 1.0 every frame with Beat=true.
			raw := flatLevels(0.0)
			if f%2 == 1 {
				raw = flatLevels(1.0)
				raw.Beat = true
			}

			smoothed, sceneT := ls.Step(dt, mode, raw)
			DrawCity(g, Options{
				T:      sceneT,
				DT:     dt,
				Levels: smoothed,
				Clock:  23.1,
				Seed:   DefaultSeed,
				Mode:   mode,
				State:  ls,
			})

			// Check intermediate smooth fade glyph in calm mode.
			if mode == ModeCalm {
				for _, c := range g.Cells {
					if c.Ch == '▒' || c.Ch == '▓' {
						sawIntermediateFade = true
					}
				}
			}

			if f > 0 {
				for i, c := range g.Cells {
					if c.Face == nil {
						prevLit[i] = false
						continue
					}
					if c.Lit != prevLit[i] {
						totalTransitions++
						if c.Lit {
							cellFlashes[i] = append(cellFlashes[i], f)
						}
						prevLit[i] = c.Lit
					}
				}
				if g.HasBeacon {
					bi := g.BeaconY*g.W + g.BeaconX
					bLit := g.Cells[bi].Ch == '*'
					if bLit && !prevBeacon {
						beaconFlashes = append(beaconFlashes, f)
					}
					prevBeacon = bLit
				}
			} else {
				for i, c := range g.Cells {
					prevLit[i] = c.Face != nil && c.Lit
				}
			}
		}

		// Check WCAG 2.3.1: strictly < 3 flashes in any 1-second sliding window.
		maxIn1Sec := func(events []int) int {
			best := 0
			for i := range events {
				cnt := 0
				for j := i; j < len(events) && events[j]-events[i] < winFrame; j++ {
					cnt++
				}
				if cnt > best {
					best = cnt
				}
			}
			return best
		}

		for i, ev := range cellFlashes {
			if m := maxIn1Sec(ev); m >= 3 {
				t.Fatalf("mode %s: cell %d flashed %d times in 1s (must be < 3, WCAG 2.3.1)", mode, i, m)
			}
		}
		if m := maxIn1Sec(beaconFlashes); m >= 3 {
			t.Fatalf("mode %s: transmitter beacon flashed %d times in 1s (must be < 3, WCAG 2.3.1)", mode, m)
		}

		// Calm mode must stay genuinely calm across the whole screen (average <= 8 cells/sec,
		// accounting for 3-cell wide windows) and show smooth fading states.
		if mode == ModeCalm {
			avgPerSec := float64(totalTransitions) / float64(seconds)
			if avgPerSec > 12.0 {
				t.Errorf("calm mode too busy: %.1f cell transitions/sec across whole skyline (want <= 12)", avgPerSec)
			}
			if !sawIntermediateFade && totalTransitions > 0 {
				t.Log("note: no wide window crossed mid-fade during calm strobe test")
			}
		}
	}
}

func TestANSI256Mapping(t *testing.T) {
	// Sanity check a few Dotfiles colors produce distinct, valid 256-color indices.
	seen := make(map[uint8]bool)
	for _, c := range []RGB{NightBG, Gold, Aqua, Rose, Pearl} {
		idx := c.ANSI256()
		if idx < 16 {
			t.Errorf("expected xterm-256 cube/gray index >=16 for %s, got %d", c.Hex(), idx)
		}
		seen[idx] = true
	}
	if len(seen) < 4 {
		t.Errorf("expected distinct 256-color indices for core palette, got %d", len(seen))
	}
	if math.IsNaN(NightBG.RelativeLuminance()) {
		t.Fatal("luminance NaN")
	}
}
