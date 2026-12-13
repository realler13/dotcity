package audio

import (
	"encoding/binary"
	"io"
	"math"
	"sync"
	"time"
)

// feed is read by the output device. The playhead can trail the decoder
// by the size of the player's buffer. Keep just enough history for that
// gap and discard it completely on a seek or a new connection.
type feed struct {
	source   *resampler
	meter    meter
	mu       sync.Mutex
	rendered int64
	history  [8]struct {
		at int64
		levels
	}
	cursor int
}

func newFeed(d *decoder) *feed { return &feed{source: newResampler(d)} }

func (f *feed) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if len(p) < frameBytes {
		return 0, io.ErrShortBuffer
	}
	n := 0
	var err error
	limit := min(hop-f.meter.frames, len(p)/frameBytes)
	if native := f.source.d.native; native != nil {
		// Stereo MP3 at the output rate is already in the device's format.
		// Meter it in place, skipping the intermediate sample buffer.
		n, err = io.ReadFull(native, p[:limit*frameBytes])
		n /= frameBytes
		for i := range n {
			b := p[i*frameBytes:]
			l := math.Float32frombits(binary.LittleEndian.Uint32(b))
			r := math.Float32frombits(binary.LittleEndian.Uint32(b[4:]))
			v := stereo{sample(l), sample(r)}
			if l != v.left || r != v.right {
				binary.LittleEndian.PutUint32(b, math.Float32bits(v.left))
				binary.LittleEndian.PutUint32(b[4:], math.Float32bits(v.right))
			}
			f.meter.push(v)
		}
	} else {
		for n < limit {
			var v stereo
			v, err = f.source.next()
			if err != nil {
				break
			}
			f.meter.push(v)
			binary.LittleEndian.PutUint32(p[n*frameBytes:], math.Float32bits(v.left))
			binary.LittleEndian.PutUint32(p[n*frameBytes+4:], math.Float32bits(v.right))
			n++
		}
	}
	if n > 0 {
		update := f.meter.frames >= hop || err != nil
		var l levels
		if update {
			l = f.meter.measure()
		}
		f.mu.Lock()
		f.rendered += int64(n)
		if update {
			f.cursor = (f.cursor + 1) % len(f.history)
			f.history[f.cursor].at = f.rendered
			f.history[f.cursor].levels = l
		}
		f.mu.Unlock()
		// Some audio drivers discard bytes returned with a non-EOF error.
		// The source retains its error for the next read.
		return n * frameBytes, nil
	}
	return 0, err
}

func framesTime(n int64, rate int) time.Duration {
	return time.Duration(n/int64(rate))*time.Second + time.Duration(n%int64(rate))*time.Second/time.Duration(rate)
}

func (f *feed) progress(buffered int) (time.Duration, levels) {
	f.mu.Lock()
	defer f.mu.Unlock()
	played := max(0, f.rendered-int64(buffered/frameBytes))
	for i := range f.history {
		item := f.history[(f.cursor+len(f.history)-i)%len(f.history)]
		if item.at <= played {
			return framesTime(played, outputRate), item.levels
		}
	}
	return framesTime(played, outputRate), levels{}
}
