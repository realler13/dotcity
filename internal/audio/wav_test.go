package audio

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"slices"
	"testing"
	"testing/iotest"
)

func waveBytes(rate, channels, format, width int, data []byte) []byte {
	var b bytes.Buffer
	b.WriteString("RIFF")
	le := binary.LittleEndian
	put16 := func(n int) { binary.Write(&b, le, uint16(n)) }
	put32 := func(n int) { binary.Write(&b, le, uint32(n)) }
	put32(0)
	b.WriteString("WAVEJUNK")
	put32(3)
	b.WriteString("odd\x00fmt ")
	put32(16)
	put16(format)
	put16(channels)
	put32(rate)
	put32(rate * channels * width)
	put16(channels * width)
	put16(width * 8)
	b.WriteString("data")
	put32(len(data))
	b.Write(data)
	le.PutUint32(b.Bytes()[4:], uint32(b.Len()-8))
	return b.Bytes()
}

func TestWaveSeek(t *testing.T) {
	b := waveBytes(48000, 2, 1, 2, []byte{0, 128, 0, 64, 0, 32, 0, 192})
	d, err := openWAV(bytes.NewReader(b))
	if err != nil || d.channels != 2 || d.frames != 2 || d.rate != 48000 {
		t.Fatalf("got %+v, %v", d, err)
	}
	out := make([]float32, 4)
	if n, err := d.read(out); n != 4 || err != nil || !slices.Equal(out, []float32{-1, 0.5, 0.25, -0.5}) {
		t.Fatalf("got %v, n=%d err=%v", out, n, err)
	}
	if pos, err := d.seek(1); pos != 1 || err != nil {
		t.Fatal(pos, err)
	}
	if n, err := d.read(out); n != 2 || err != io.EOF || out[0] != 0.25 || out[1] != -0.5 {
		t.Fatalf("after seek: %v, n=%d err=%v", out, n, err)
	}
}

func TestWaveRejectsTruncationAndInvalidHeaders(t *testing.T) {
	b := waveBytes(8000, 1, 1, 1, []byte{0, 128, 255})
	for i := range len(b) {
		if _, err := openWAV(bytes.NewReader(b[:i])); err == nil {
			t.Errorf("accepted %d of %d bytes", i, len(b))
		}
	}
	for _, bad := range [][]byte{
		waveBytes(0, 1, 1, 1, []byte{0}),
		waveBytes(44100, 2, 1, 2, []byte{0, 0}),
		waveBytes(44100, 1, 3, 2, []byte{0, 0}),
		waveBytes(44100, 1, 6, 1, []byte{0}),
	} {
		if _, err := openWAV(bytes.NewReader(bad)); !errors.Is(err, errWAV) {
			t.Errorf("got %v", err)
		}
	}
}

func TestPCMSampleWidths(t *testing.T) {
	for _, tt := range []struct {
		width    int
		floating bool
		data     []byte
	}{
		{1, false, []byte{0, 192}}, {2, false, []byte{0, 128, 0, 64}},
		{3, false, []byte{0, 0, 128, 0, 0, 64}},
		{4, false, []byte{0, 0, 0, 128, 0, 0, 0, 64}},
		{4, true, []byte{0, 0, 128, 191, 0, 0, 0, 63}},
		{8, true, []byte{0, 0, 0, 0, 0, 0, 240, 191, 0, 0, 0, 0, 0, 0, 224, 63}},
	} {
		read := pcmReader(iotest.OneByteReader(bytes.NewReader(tt.data)), tt.width, tt.floating)
		values := make([]float32, 3)
		if n, err := read(values); n != 2 || err != io.EOF || values[0] != -1 || values[1] != .5 {
			t.Errorf("%+v: %v n=%d err=%v", tt, values, n, err)
		}
	}
}

// Same signal as testdata/tone.* before compression.
func toneWAV(rate, frames int) []byte {
	samples := make([]byte, 2*frames)
	for i := range frames {
		v := math.Round(15000 * math.Sin(2*math.Pi*440*float64(i)/float64(rate)))
		binary.LittleEndian.PutUint16(samples[2*i:], uint16(int16(v)))
	}
	return waveBytes(rate, 1, 1, 2, samples)
}
