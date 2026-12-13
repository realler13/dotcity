package audio

import (
	"encoding/binary"
	"errors"
	"io"
	"math"
)

// read returns interleaved float samples. Length and seek count frames
// (one sample per channel), independent of the file's byte representation.
type decoder struct {
	native         io.Reader // Optional stereo float32 LE at outputRate, sharing the same cursor as read.
	rate, channels int
	frames         int64
	read           func([]float32) (int, error)
	seek           func(int64) (int64, error)
}

func (d *decoder) validate() error {
	if d.rate < 1000 || d.rate > 768000 || d.channels < 1 || d.channels > 2 || d.frames < 0 {
		return errors.New("audio: expected mono or stereo at a valid sample rate")
	}
	return nil
}

// PCM is little endian. Read whole sample groups even when the underlying
// stream splits a sample between packets. The scratch block is reused.
func pcmReader(src io.Reader, width int, floating bool) func([]float32) (int, error) {
	var buf []byte
	return func(out []float32) (int, error) {
		need := len(out) * width
		if cap(buf) < need {
			buf = make([]byte, need)
		}
		n, err := io.ReadFull(src, buf[:need])
		if err == io.ErrUnexpectedEOF && n%width == 0 {
			err = io.EOF
		}
		for i := range n / width {
			b := buf[i*width:]
			switch {
			case floating && width == 4:
				out[i] = math.Float32frombits(binary.LittleEndian.Uint32(b))
			case floating:
				out[i] = float32(math.Float64frombits(binary.LittleEndian.Uint64(b)))
			case width == 1:
				out[i] = (float32(b[0]) - 128) / 128
			case width == 2:
				out[i] = float32(int16(binary.LittleEndian.Uint16(b))) / 32768
			case width == 3:
				v := int32(b[0])<<8 | int32(b[1])<<16 | int32(b[2])<<24
				out[i] = float32(v) / 2147483648
			case width == 4:
				out[i] = float32(int32(binary.LittleEndian.Uint32(b))) / 2147483648
			}
		}
		return n / width, err
	}
}
