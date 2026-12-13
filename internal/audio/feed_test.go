package audio

import (
	"bytes"
	"encoding/binary"
	"io"
	"math"
	"os"
	"slices"
	"testing"
	"time"
)

func TestMeterBands(t *testing.T) {
	for i := range 16 {
		var m meter
		hz := (edges[i] + edges[i+1]) / 2
		var got levels
		for j := range 4 * hop {
			v := float32(.6 * math.Sin(2*math.Pi*float64(j*hz)/outputRate))
			m.push(stereo{v, v})
			if m.frames == hop {
				got = m.measure()
			}
		}
		band := slices.Index(got.bands[:], slices.Max(got.bands[:]))
		if band != i || math.Abs(got.level-.6/math.Sqrt2) > .04 || got.bands[i] < .5 || got.bands[i] > 1 {
			t.Errorf("%d Hz: peak band %d, level %.3f, bands %.3f", hz, band, got.level, got.bands)
		}
	}
}

func TestRateAndPlayhead(t *testing.T) {
	for _, rate := range []int{8000, 22050, 44100, 48000, 96000} {
		d, err := openWAV(bytes.NewReader(toneWAV(rate, rate/5)))
		if err != nil {
			t.Fatal(err)
		}
		f := newFeed(d)
		data, err := io.ReadAll(f)
		if err != nil || len(data) != frameBytes*outputRate/5 {
			t.Fatalf("%d Hz: %d bytes %v", rate, len(data), err)
		}
		pos, l := f.progress(frameBytes * 441)
		if pos != 190*time.Millisecond || l.level < .3 || l.level > .35 || l.bands[6] < .6 {
			t.Fatalf("%d Hz: position %v level %f bands %v", rate, pos, l.level, l.bands)
		}
		for i := 0; i < len(data); i += frameBytes {
			frame := data[i:]
			if binary.LittleEndian.Uint32(frame) != binary.LittleEndian.Uint32(frame[4:]) {
				t.Fatalf("did not duplicate mono sample %d", i/frameBytes)
			}
		}
	}
}

func TestSilenceAndNonFiniteSamples(t *testing.T) {
	m := meter{}
	for range hop {
		m.push(stereo{sample(float32(math.NaN())), 0})
	}
	if l := m.measure(); l != (levels{}) {
		t.Fatalf("expected silence, got %+v", l)
	}
	if sample(2) != 1 || sample(-2) != -1 {
		t.Fatal("unclamped sample")
	}
}

func BenchmarkPlayback(b *testing.B) {
	mp3, err := os.ReadFile("testdata/tone.mp3")
	if err != nil {
		b.Fatal(err)
	}
	for _, tc := range []struct {
		ext  string
		data []byte
	}{
		{".mp3", mp3}, {".wav", toneWAV(48000, 19200)},
	} {
		b.Run(tc.ext, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				d, err := openFile(bytes.NewReader(tc.data), tc.ext)
				if err != nil {
					b.Fatal(err)
				}
				if _, err = io.Copy(io.Discard, newFeed(d)); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func TestMeterNormalization(t *testing.T) {
	// A bin-centred sine under a Hann window occupies three bins within
	// band 8. The meter compresses amplitude .64 to sqrt(.64) = .8.
	var m meter
	for i := range m.window {
		m.window[i] = .64 * math.Sin(2*math.Pi*74*float64(i)/windowSize)
	}
	m.write, m.frames = 93, hop
	got := m.measure()
	for i, v := range got.bands {
		want := 0.0
		if i == 8 {
			want = .8
		}
		if math.Abs(v-want) > 1e-6 {
			t.Errorf("band %d: got %g want %g", i, v, want)
		}
	}
}

func TestNativeMP3MatchesConverted(t *testing.T) {
	// Independent tones in each stereo channel. A partial last block
	// exercises a clean EOF in the middle of a device read.
	data, err := os.ReadFile("testdata/stereo.mp3")
	if err != nil {
		t.Fatal(err)
	}
	render := func(native bool) ([]byte, levels) {
		d, err := openMP3(struct{ io.Reader }{bytes.NewReader(data)})
		if err != nil {
			t.Fatal(err)
		}
		if d.native == nil {
			t.Fatal("no direct path for stereo at 44.1 kHz")
		}
		if !native {
			d.native = nil
		}
		f := newFeed(d)
		b, err := io.ReadAll(f)
		if err != nil {
			t.Fatal(err)
		}
		_, meter := f.progress(0)
		return b, meter
	}
	direct, a := render(true)
	converted, b := render(false)
	if len(direct) < 16000*frameBytes || !bytes.Equal(direct, converted) || a != b || a.level < .1 {
		t.Fatalf("direct %d bytes, converted %d bytes, levels %v and %v", len(direct), len(converted), a, b)
	}
}

func BenchmarkMeter(b *testing.B) {
	m := new(meter)
	for i := range m.window {
		m.window[i] = float64(i%111) / 110
	}
	for b.Loop() {
		m.frames = hop
		m.measure()
	}
}
