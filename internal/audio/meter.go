package audio

import (
	"math"
	"math/bits"
	"math/cmplx"
)

const (
	fftBits    = 10 // two real samples per complex value
	windowSize = 2 << fftBits
	hop        = outputRate / 30
)

// Preserve the original city's frequency edges. The FFT works at half the
// output rate to resolve the low bands without needing a 4096-point transform.
var edges = [...]int{30, 55, 85, 125, 180, 250, 350, 490, 700, 980, 1400, 1960, 2800, 3900, 5600, 7900, 11025}
var hann [windowSize]float64
var roots [windowSize / 2]complex128

func init() {
	for i := range hann {
		hann[i] = .5 - .5*math.Cos(2*math.Pi*float64(i)/windowSize)
	}
	for i := range roots {
		s, c := math.Sincos(-2 * math.Pi * float64(i) / windowSize)
		roots[i] = complex(c, s)
	}
}

type levels struct {
	level float64
	bands [16]float64
}

type meter struct {
	window        [windowSize]float64
	spectrum      [windowSize / 2]complex128
	write, frames int
	power, pair   float64
}

func (m *meter) push(v stereo) {
	l, r := float64(v.left), float64(v.right)
	m.power += (l*l + r*r) * .5
	m.pair += (l + r) * .25
	m.frames++
	if m.frames%2 == 0 {
		m.window[m.write] = m.pair
		m.write = (m.write + 1) % windowSize
		m.pair = 0
	}
}

func (m *meter) measure() levels {
	if m.frames == 0 {
		return levels{}
	}
	result := levels{level: math.Sqrt(m.power / float64(m.frames))}
	m.power, m.frames, m.pair = 0, 0, 0
	// Pack even and odd real samples into one half-length complex FFT.
	// Both transforms use the same roots and bit-reversed ordering.
	x := &m.spectrum
	for i := range x {
		j := bits.Reverse16(uint16(i)) >> (16 - fftBits)
		a := hann[2*i] * m.window[(m.write+2*i)%windowSize]
		b := hann[2*i+1] * m.window[(m.write+2*i+1)%windowSize]
		x[j] = complex(a, b)
	}
	for half := 1; half < len(x); half *= 2 {
		stride := windowSize / (2 * half)
		for base := 0; base < len(x); base += 2 * half {
			for j := range half {
				a := x[base+j]
				b := x[base+j+half] * roots[j*stride]
				x[base+j], x[base+j+half] = a+b, a-b
			}
		}
	}
	bin := func(hz int) int { return (hz*2*windowSize + outputRate/2) / outputRate }
	for i := range result.bands {
		var energy float64
		for k, end := bin(edges[i]), bin(edges[i+1]); k < end; k++ {
			// Recover the positive-frequency bins. A real signal has
			// conjugate symmetry, so no negative-frequency FFT is needed.
			a, b := x[k], cmplx.Conj(x[len(x)-k])
			v := .5 * (a + b - 1i*roots[k]*(a-b))
			energy += real(v)*real(v) + imag(v)*imag(v)
		}
		// Normalize a full-scale sine, then compress for quiet instruments.
		result.bands[i] = min(1, math.Sqrt(math.Sqrt(energy*32/3)/windowSize))
	}
	return result
}
