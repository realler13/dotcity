package audio

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
)

var errWAV = errors.New("audio: invalid or unsupported WAV")

// Walk RIFF chunks instead of assuming a 44-byte header. Artwork and
// unrelated metadata can be large, so skip them without allocating.
func openWAV(src io.ReadSeeker) (*decoder, error) {
	var header [12]byte
	if _, err := io.ReadFull(src, header[:]); err != nil || string(header[:4]) != "RIFF" || string(header[8:]) != "WAVE" {
		return nil, errWAV
	}
	le := binary.LittleEndian
	end := int64(le.Uint32(header[4:])) + 8
	var d decoder
	var width, stride int
	var floating bool
	for off := int64(12); off+8 <= end; {
		if _, err := src.Seek(off, io.SeekStart); err != nil {
			return nil, err
		}
		var tag [8]byte
		if _, err := io.ReadFull(src, tag[:]); err != nil {
			return nil, errWAV
		}
		off += 8
		size := int64(le.Uint32(tag[4:]))
		if size > end-off {
			return nil, errWAV
		}
		switch string(tag[:4]) {
		case "fmt ":
			var fmt [40]byte
			if size < 16 {
				return nil, errWAV
			}
			if _, err := io.ReadFull(src, fmt[:min(size, 40)]); err != nil {
				return nil, errWAV
			}
			format := le.Uint16(fmt[:])
			if format == 0xfffe { // WAVE_FORMAT_EXTENSIBLE
				if size < 40 || le.Uint16(fmt[16:]) < 22 || !bytes.Equal(fmt[26:], []byte{0, 0, 0, 0, 16, 0, 128, 0, 0, 170, 0, 56, 155, 113}) {
					return nil, errWAV
				}
				format = le.Uint16(fmt[24:])
			}
			d.channels = int(le.Uint16(fmt[2:]))
			d.rate = int(le.Uint32(fmt[4:]))
			stride = int(le.Uint16(fmt[12:]))
			bits := int(le.Uint16(fmt[14:]))
			width, floating = bits/8, format == 3
			if d.validate() != nil || bits%8 != 0 || stride != d.channels*width ||
				!(format == 1 && width >= 1 && width <= 4 || floating && (width == 4 || width == 8)) {
				return nil, errWAV
			}
		case "data":
			if stride == 0 || size == 0 || size%int64(stride) != 0 {
				return nil, errWAV
			}
			actual, err := src.Seek(0, io.SeekEnd)
			if err != nil || actual < off+size {
				return nil, errWAV
			}
			d.frames = size / int64(stride)
			data := &io.LimitedReader{R: src}
			d.read = pcmReader(data, width, floating)
			d.seek = func(frame int64) (int64, error) {
				frame = min(max(0, frame), d.frames)
				start := frame * int64(stride)
				data.N = size - start
				_, err := src.Seek(off+start, io.SeekStart)
				return frame, err
			}
			_, err = d.seek(0)
			return &d, err
		}
		off += size + size%2
	}
	return nil, errWAV
}
