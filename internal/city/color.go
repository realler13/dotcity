package city

import (
	"fmt"
	"math"
)

// RGB represents a 24-bit sRGB color.
type RGB struct {
	R, G, B uint8
}

// Dotfiles film palette constants (exact hex match to src/engine/characters.js).
var (
	Pearl      = RGB{0xff, 0xf3, 0xd9} // #fff3d9
	Gold       = RGB{0xff, 0xcf, 0x5b} // #ffcf5b
	Peach      = RGB{0xff, 0x9a, 0x61} // #ff9a61
	Red        = RGB{0xff, 0x65, 0x60} // #ff6560
	Rose       = RGB{0xff, 0x72, 0x9d} // #ff729d
	Aqua       = RGB{0x59, 0xf3, 0xdc} // #59f3dc
	Ice        = RGB{0xa7, 0xec, 0xff} // #a7ecff
	Sky        = RGB{0x59, 0xba, 0xff} // #59baff
	Periwinkle = RGB{0x8e, 0x9b, 0xff} // #8e9bff
	Lavender   = RGB{0xcb, 0xab, 0xff} // #cbabff
	Lilac      = RGB{0xb3, 0x78, 0xe8} // #b378e8
	Steel      = RGB{0x70, 0x7d, 0xaf} // #707daf
	Blue       = RGB{0x45, 0x6c, 0xc4} // #456cc4
	Indigo     = RGB{0x39, 0x4f, 0x91} // #394f91
	Slate      = RGB{0x31, 0x45, 0x71} // #314571
	Dusk       = RGB{0x22, 0x30, 0x57} // #223057

	// Core UI colors from v0.1 screen.js / ansi.js.
	NightBG = RGB{0x05, 0x09, 0x16} // #050916
	BarBG   = RGB{0x0e, 0x16, 0x29} // #0e1629
	TileBG  = RGB{0x0b, 0x10, 0x20} // #0b1020
	Active  = RGB{0xff, 0xcd, 0x52} // #ffcd52
	Teal    = RGB{0x53, 0xda, 0xcb} // #53dacb
)

// Hex returns the lowercase #rrggbb representation.
func (c RGB) Hex() string {
	return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
}

// Lerp linearly interpolates between c and other by t in [0, 1].
func (c RGB) Lerp(other RGB, t float64) RGB {
	if t <= 0 {
		return c
	}
	if t >= 1 {
		return other
	}
	return RGB{
		R: uint8(math.Round(float64(c.R) + (float64(other.R)-float64(c.R))*t)),
		G: uint8(math.Round(float64(c.G) + (float64(other.G)-float64(c.G))*t)),
		B: uint8(math.Round(float64(c.B) + (float64(other.B)-float64(c.B))*t)),
	}
}

// Scale multiplies each channel by factor, clamping to [0, 255].
func (c RGB) Scale(factor float64) RGB {
	if factor <= 0 {
		return RGB{}
	}
	clampByte := func(v float64) uint8 {
		if v >= 255 {
			return 255
		}
		if v <= 0 {
			return 0
		}
		return uint8(math.Round(v))
	}
	return RGB{
		R: clampByte(float64(c.R) * factor),
		G: clampByte(float64(c.G) * factor),
		B: clampByte(float64(c.B) * factor),
	}
}

// RelativeLuminance returns WCAG 2.1 relative luminance in [0, 1].
func (c RGB) RelativeLuminance() float64 {
	lin := func(u uint8) float64 {
		s := float64(u) / 255.0
		if s <= 0.03928 {
			return s / 12.92
		}
		return math.Pow((s+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(c.R) + 0.7152*lin(c.G) + 0.0722*lin(c.B)
}

// ContrastRatio returns the WCAG 2.1 contrast ratio between two colors (1..21).
func ContrastRatio(a, b RGB) float64 {
	la := a.RelativeLuminance()
	lb := b.RelativeLuminance()
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

// ANSI256 maps a 24-bit RGB color to the closest xterm-256 color index.
func (c RGB) ANSI256() uint8 {
	// Compare best match in the 6x6x6 cube (16..231) vs the 24-step grayscale ramp (232..255).
	levels := [6]int{0, 95, 135, 175, 215, 255}
	nearestCube := func(v uint8) int {
		bestIdx := 0
		bestDist := 1 << 30
		for i, lv := range levels {
			d := int(v) - lv
			if d < 0 {
				d = -d
			}
			if d < bestDist {
				bestDist = d
				bestIdx = i
			}
		}
		return bestIdx
	}
	ri, gi, bi := nearestCube(c.R), nearestCube(c.G), nearestCube(c.B)
	cr, cg, cb := levels[ri], levels[gi], levels[bi]
	cubeIdx := uint8(16 + 36*ri + 6*gi + bi)
	cubeDist := sq(int(c.R)-cr) + sq(int(c.G)-cg) + sq(int(c.B)-cb)

	// Grayscale ramp: 232..255 => 8 + 10*i
	grayAvg := (int(c.R) + int(c.G) + int(c.B)) / 3
	grayStep := (grayAvg - 8 + 5) / 10
	if grayStep < 0 {
		grayStep = 0
	}
	if grayStep > 23 {
		grayStep = 23
	}
	gv := 8 + 10*grayStep
	grayIdx := uint8(232 + grayStep)
	grayDist := sq(int(c.R)-gv) + sq(int(c.G)-gv) + sq(int(c.B)-gv)

	if grayDist < cubeDist {
		return grayIdx
	}
	return cubeIdx
}

func sq(x int) int { return x * x }
