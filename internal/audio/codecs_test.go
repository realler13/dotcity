package audio

import (
	"bytes"
	"io"
	"math"
	"os"
	"testing"
)

// 400 ms of a synthetic mono 440 Hz sine at 44.1 kHz, generated with
// toneWAV's formula. The checked-in encodings use LAME 64k, FLAC and
// libVorbis. No external program or sound device is needed for the tests.
func TestDecodeAndSeek(t *testing.T) {
	for _, ext := range []string{".wav", ".flac", ".ogg", ".mp3"} {
		t.Run(ext, func(t *testing.T) {
			b := toneWAV(44100, 17640)
			if ext != ".wav" {
				var err error
				b, err = os.ReadFile("testdata/tone" + ext)
				if err != nil {
					t.Fatal(err)
				}
			}
			d, err := openFile(bytes.NewReader(b), ext)
			if err != nil {
				t.Fatal(err)
			}
			if d.rate != 44100 || d.channels != 1 || d.frames < 17000 || d.frames > 20000 {
				t.Fatalf("unexpected format: %+v", d)
			}
			samples := make([]float32, 1024)
			var n, crossings int
			var power float64
			var last float32
			for {
				read, err := d.read(samples)
				for _, v := range samples[:read] {
					power += float64(v * v)
					if last <= 0 && v > 0 {
						crossings++
					}
					last = v
				}
				n += read
				if err == io.EOF {
					break
				}
				if err != nil || read == 0 || n > 21000 {
					t.Fatalf("read %d, total %d, %v", read, n, err)
				}
			}
			rms := math.Sqrt(power / float64(n))
			if n < 17000 || n > 20000 || rms < .24 || rms > .38 || crossings < 165 || crossings > 210 {
				t.Fatalf("samples %d, RMS %f, rising crossings %d", n, rms, crossings)
			}
			pos, err := d.seek(8820)
			if err != nil || pos != 8820 {
				t.Fatalf("seek: %d %v", pos, err)
			}
			read, err := d.read(samples)
			if err != nil || read == 0 {
				t.Fatalf("read after seek: %d %v", read, err)
			}
			peak := float32(0)
			for _, v := range samples[:read] {
				peak = max(peak, v)
			}
			if peak < .25 {
				t.Fatalf("silent after seek: %f", peak)
			}
		})
	}
}

func TestDecodeStream(t *testing.T) {
	b, err := os.ReadFile("testdata/tone.mp3")
	if err != nil {
		t.Fatal(err)
	}
	d, err := openMP3(struct{ io.Reader }{bytes.NewReader(b)})
	if err != nil {
		t.Fatal(err)
	}
	if n, err := d.read(make([]float32, 1024)); n == 0 || err != nil {
		t.Fatalf("read %d %v", n, err)
	}
}
