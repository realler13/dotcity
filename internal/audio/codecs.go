package audio

import (
	"fmt"
	"io"
	"strings"

	"github.com/jfreymuth/oggvorbis"
	flac "github.com/tphakala/go-flac/pcm"
	mp3 "github.com/tphakala/go-mp3/pcm"
)

func openFile(src io.ReadSeeker, ext string) (*decoder, error) {
	switch strings.ToLower(ext) {
	case ".mp3":
		return openMP3(src)
	case ".flac":
		r, err := flac.NewDecoder(src, flac.WithConvertTo(32))
		if err != nil {
			return nil, err
		}
		i := r.Info()
		d := &decoder{rate: i.SampleRate, channels: i.Channels, frames: int64(i.TotalSamples),
			read: pcmReader(r, 4, false), seek: r.SeekToSample}
		return d, d.validate()
	case ".ogg", ".oga":
		r, err := oggvorbis.NewReader(src)
		if err != nil {
			return nil, err
		}
		d := &decoder{rate: r.SampleRate(), channels: r.Channels(), frames: r.Length(),
			read: r.Read, seek: func(frame int64) (int64, error) {
				err := r.SetPosition(frame)
				return r.Position(), err
			}}
		return d, d.validate()
	case ".wav", ".wave":
		return openWAV(src)
	default:
		return nil, fmt.Errorf("audio: unsupported file extension %q", ext)
	}
}

func openMP3(src io.Reader) (*decoder, error) {
	r, err := mp3.NewDecoder(src, mp3.WithF32())
	if err != nil {
		return nil, err
	}
	i := r.Info()
	d := &decoder{rate: i.SampleRate, channels: i.Channels, frames: int64(i.TotalSamples),
		read: pcmReader(r, 4, true), seek: r.SeekToSample}
	if d.channels == 2 && d.rate == outputRate {
		d.native = r
	}
	return d, d.validate()
}
