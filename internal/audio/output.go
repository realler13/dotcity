package audio

import (
	"io"
	"sync"
	"time"

	"github.com/ebitengine/oto/v3"
)

type output interface {
	Play()
	Pause()
	PauseAndStopReading()
	IsPlaying() bool
	SetVolume(float64)
	BufferedSize() int
	Err() error
}

// Oto supports a single context per process. Creating a library Player is
// cheap and does not touch the audio device until a decoder has opened.
var deviceContext = sync.OnceValues(func() (*oto.Context, error) {
	device, ready, err := oto.NewContext(&oto.NewContextOptions{
		SampleRate: outputRate, ChannelCount: 2, Format: oto.FormatFloat32LE,
		BufferSize: 40 * time.Millisecond, ApplicationName: "dotcity",
	})
	if err != nil {
		return nil, err
	}
	<-ready
	return device, device.Err()
})

type speaker struct {
	*oto.Player
	device *oto.Context
}

func (s speaker) Err() error {
	if err := s.device.Err(); err != nil {
		return err
	}
	return s.Player.Err()
}

func newOutput(r io.Reader) (output, error) {
	device, err := deviceContext()
	if err != nil {
		return nil, err
	}
	out := device.NewPlayer(r)
	out.SetBufferSize(2 * hop * frameBytes)
	return speaker{out, device}, nil
}
