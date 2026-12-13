package audio

import (
	"io"
	"math"
)

// Oto has one sample rate per process. Use the common music rate directly,
// and a short windowed sinc filter for other rates, including 48 kHz radio.
const (
	outputRate = 44100
	frameBytes = 8 // two float32 samples
	radius     = 16
	phases     = 256
)

type stereo struct{ left, right float32 }
type filter [phases][2 * radius]float32

func newFilter(rate int) *filter {
	var f filter
	cutoff := .95 * min(1, float64(outputRate)/float64(rate))
	for i := range f {
		var sum float64
		for j := range f[i] {
			x := math.Pi * (float64(j-radius+1) - float64(i)/phases)
			k := cutoff
			if x != 0 {
				k = math.Sin(cutoff*x) / x
			}
			k *= .5 + .5*math.Cos(x/radius)
			f[i][j] = float32(k)
			sum += k
		}
		for j := range f[i] {
			f[i][j] /= float32(sum)
		}
	}
	return &f
}

type resampler struct {
	d                       *decoder
	raw                     [2048]float32
	pos, n                  int
	err                     error
	filter                  *filter
	window                  [2 * radius]stereo
	phase, advance, padding int
}

func newResampler(d *decoder) *resampler {
	r := &resampler{d: d}
	if d.rate != outputRate {
		r.filter = newFilter(d.rate)
		r.advance = radius + 1
	}
	return r
}

// Clamp corrupt floating-point values before they reach the speakers or FFT.
func sample(v float32) float32 {
	if v != v {
		return 0
	}
	return min(1, max(-1, v))
}

func (r *resampler) input() (stereo, error) {
	if r.pos >= r.n && r.err == nil {
		r.pos = 0
		r.n, r.err = r.d.read(r.raw[:1024*r.d.channels])
		if r.n%r.d.channels != 0 {
			r.n--
			r.err = io.ErrUnexpectedEOF
		}
		if r.n == 0 && r.err == nil {
			r.err = io.ErrNoProgress
		}
	}
	if r.pos >= r.n {
		return stereo{}, r.err
	}
	left := sample(r.raw[r.pos])
	r.pos += r.d.channels
	return stereo{left, sample(r.raw[r.pos-1])}, nil
}

func (r *resampler) next() (stereo, error) {
	if r.filter == nil {
		return r.input()
	}
	for ; r.advance > 0; r.advance-- {
		v, err := r.input()
		if err != nil {
			// Zero-pad the right edge until the centre passes the final frame.
			r.padding++
			if r.padding > radius {
				return stereo{}, err
			}
		}
		copy(r.window[:], r.window[1:])
		r.window[len(r.window)-1] = v
	}
	row := &r.filter[r.phase*phases/outputRate]
	var v stereo
	for i, x := range r.window {
		v.left += row[i] * x.left
		v.right += row[i] * x.right
	}
	// Integer phase keeps long streams and the seek clock on the same timeline.
	r.phase += r.d.rate
	r.advance, r.phase = r.phase/outputRate, r.phase%outputRate
	return stereo{sample(v.left), sample(v.right)}, nil
}
