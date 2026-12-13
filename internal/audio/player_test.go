package audio

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// Tests choose how many frames the device consumes. No sleeps are needed
// to guess how far through a track a seek or a pause should land.
type manualOutput struct {
	src    io.Reader
	active atomic.Bool
	volume atomic.Int64
}

func (o *manualOutput) Play()                { o.active.Store(true) }
func (o *manualOutput) Pause()               { o.active.Store(false) }
func (o *manualOutput) PauseAndStopReading() { o.Pause() }
func (o *manualOutput) IsPlaying() bool      { return o.active.Load() }
func (o *manualOutput) SetVolume(v float64)  { o.volume.Store(int64(v*100 + .5)) }
func (o *manualOutput) BufferedSize() int    { return 0 }
func (o *manualOutput) Err() error           { return nil }

func manualPlayer(t *testing.T) *Player {
	p := New()
	p.output = func(r io.Reader) (output, error) { return &manualOutput{src: r}, nil }
	t.Cleanup(p.Stop)
	return p
}

func await(t *testing.T, ok func() bool) {
	t.Helper()
	until := time.Now().Add(3 * time.Second)
	for !ok() {
		if time.Now().After(until) {
			t.Fatal("timed out waiting for playback state")
		}
		time.Sleep(time.Millisecond)
	}
}

func device(t *testing.T, p *Player) *manualOutput {
	t.Helper()
	var out *manualOutput
	await(t, func() bool {
		p.mu.Lock()
		defer p.mu.Unlock()
		if p.current == nil {
			t.Fatalf("unexpected stop: %+v", p.state)
		}
		if p.current.out == nil {
			return false
		}
		out = p.current.out.(*manualOutput)
		return true
	})
	return out
}

func (o *manualOutput) consume(t *testing.T, frames int) {
	t.Helper()
	if !o.IsPlaying() {
		t.Fatal("output paused")
	}
	if _, err := io.CopyN(io.Discard, o.src, int64(frames*frameBytes)); err != nil {
		t.Fatal(err)
	}
}

func TestFileControls(t *testing.T) {
	p := manualPlayer(t)
	if p.Snapshot() != (Snapshot{Volume: 70}) || p.Seek(time.Second) == nil {
		t.Fatal("bad initial state")
	}
	p.SetVolume(120)
	if err := p.PlayFile("testdata/tone.flac"); err != nil {
		t.Fatal(err)
	}
	out := device(t, p)
	if out.volume.Load() != 100 {
		t.Fatal("volume not clamped")
	}
	out.consume(t, 3*hop)
	s := p.Snapshot()
	if !s.Playing || s.Position != 100*time.Millisecond || s.Duration != 400*time.Millisecond || s.Level < .3 || s.Bands[6] < .5 {
		t.Fatalf("playing: %+v", s)
	}
	p.Pause()
	p.Pause()
	p.SetVolume(-10)
	s = p.Snapshot()
	if !s.Paused || s.Position != 100*time.Millisecond || s.Level != 0 || s.Bands != [16]float64{} || out.IsPlaying() || out.volume.Load() != 0 {
		t.Fatalf("paused: %+v", s)
	}
	for _, delta := range []time.Duration{50 * time.Millisecond, 50 * time.Millisecond} {
		if err := p.Seek(delta); err != nil {
			t.Fatal(err)
		}
	}
	out = device(t, p)
	if out.IsPlaying() || p.Snapshot().Position != 200*time.Millisecond {
		t.Fatalf("paused seek: %+v", p.Snapshot())
	}
	p.Resume()
	out.consume(t, 3*hop)
	if got := p.Snapshot(); got.Position != 300*time.Millisecond || got.Level == 0 {
		t.Fatalf("resumed: %+v", got)
	}
	if err := p.Seek(-5 * time.Second); err != nil {
		t.Fatal(err)
	}
	out = device(t, p)
	if p.Snapshot().Position != 0 || p.Snapshot().Level != 0 {
		t.Fatal("stale data after rewind")
	}
	if err := p.Seek(5 * time.Second); err != nil {
		t.Fatal(err)
	}
	await(t, func() bool { return p.Snapshot().Ended })
	if out.IsPlaying() || p.Snapshot().Position != 400*time.Millisecond || p.Snapshot().Playing {
		t.Fatal(p.Snapshot())
	}
	p.Stop()
	p.Stop()
	if p.Snapshot() != (Snapshot{}) {
		t.Fatal(p.Snapshot())
	}
}

func TestEOFAndErrors(t *testing.T) {
	p := manualPlayer(t)
	if err := p.PlayFile("testdata/tone.ogg"); err != nil {
		t.Fatal(err)
	}
	out := device(t, p)
	if p.PlayFile("testdata") == nil || p.PlayStream("file:///tmp/track", nil) == nil || !out.IsPlaying() {
		t.Fatal("invalid source replaced active file")
	}
	if _, err := io.Copy(io.Discard, out.src); err != nil {
		t.Fatal(err)
	}
	out.Pause() // A drained Oto player reports IsPlaying false.
	await(t, func() bool { return p.Snapshot().Ended })
	if p.Snapshot().Err != nil {
		t.Fatal(p.Snapshot())
	}
	problem := errors.New("no audio device")
	p.output = func(io.Reader) (output, error) { return nil, problem }
	if err := p.PlayFile("testdata/tone.mp3"); err != nil {
		t.Fatal(err)
	}
	await(t, func() bool { return errors.Is(p.Snapshot().Err, problem) })
	if s := p.Snapshot(); s.Playing || s.Ended {
		t.Fatalf("error: %+v", s)
	}
}

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestPlaylistToPlayer(t *testing.T) {
	p := manualPlayer(t)
	file, err := os.ReadFile("testdata/tone.mp3")
	if err != nil {
		t.Fatal(err)
	}
	var data bytes.Buffer
	for len(file) >= 512 {
		data.Write(file[:512])
		file = file[512:]
		data.WriteByte(2)
		title := "StreamTitle='Artist - Track';"
		data.WriteString(title + strings.Repeat("\x00", 32-len(title)))
	}
	data.Write(file)
	var opens atomic.Int32
	p.radio.HTTP = &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		header := http.Header{}
		var body io.Reader
		switch r.URL.Path {
		case "/list.m3u":
			body = strings.NewReader("#EXTM3U\n/live")
		case "/live":
			opens.Add(1)
			header.Set("Icy-Metaint", "512")
			header.Set("Icy-Name", "FM")
			body = bytes.NewReader(data.Bytes())
		default:
			return nil, errors.New("unexpected URL")
		}
		return &http.Response{StatusCode: 200, Header: header, Request: r, Body: io.NopCloser(body)}, nil
	})}
	var titles atomic.Int32
	err = p.PlayStream("https://example.org/list.m3u", func(s string) {
		if s == "Artist - Track" && p.Snapshot().Title == s {
			titles.Add(1)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	out := device(t, p)
	out.consume(t, 3*hop)
	if s := p.Snapshot(); !s.Stream || s.Station != "FM" || s.Title != "Artist - Track" || titles.Load() != 1 || s.Level == 0 || s.Duration != 0 {
		t.Fatalf("radio: %+v, callbacks %d", s, titles.Load())
	}
	if p.Seek(time.Second) == nil {
		t.Fatal("live stream accepted seek")
	}
	p.Pause()
	if !p.Snapshot().Paused || out.IsPlaying() {
		t.Fatal("station not paused")
	}
	p.Resume()
	out = device(t, p)
	if opens.Load() != 2 || !out.IsPlaying() {
		t.Fatal("did not rejoin live")
	}
	out.Pause()
	await(t, func() bool { return p.Snapshot().Reconnecting })
	if !p.Snapshot().Playing || !errors.Is(p.Snapshot().Err, io.EOF) {
		t.Fatal(p.Snapshot())
	}
	p.Stop()
	if s := p.Snapshot(); s != (Snapshot{Volume: 70}) {
		t.Fatal(s)
	}
}

func TestRapidReplacement(t *testing.T) {
	p := manualPlayer(t)
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			for i := range 15 {
				if err := p.PlayFile("testdata/tone.flac"); err != nil {
					t.Error(err)
					return
				}
				p.Pause()
				p.Seek(time.Millisecond)
				p.SetVolume(i)
				p.Resume()
				p.Snapshot()
				p.Stop()
			}
		})
	}
	wg.Wait()
	if s := p.Snapshot(); s.Playing || s.Err != nil {
		t.Fatal(s)
	}
}

func TestPausedEndAndRewind(t *testing.T) {
	p := manualPlayer(t)
	if err := p.PlayFile("testdata/tone.flac"); err != nil {
		t.Fatal(err)
	}
	p.Pause()
	if err := p.Seek(2 * time.Second); err != nil {
		t.Fatal(err)
	}
	await(t, func() bool { return p.Snapshot().Duration > 0 && p.Snapshot().Position == p.Snapshot().Duration })
	if s := p.Snapshot(); !s.Playing || !s.Paused || s.Ended {
		t.Fatal(s)
	}
	if err := p.Seek(-100 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	out := device(t, p)
	if out.IsPlaying() || p.Snapshot().Position != 300*time.Millisecond {
		t.Fatal(p.Snapshot())
	}
	p.Resume()
	out.consume(t, hop)
}

func TestEmptyStreamRetries(t *testing.T) {
	p := manualPlayer(t)
	p.radio.HTTP = &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Header: http.Header{}, Request: r, Body: http.NoBody}, nil
	})}
	if err := p.PlayStream("https://example.org/live", nil); err != nil {
		t.Fatal(err)
	}
	await(t, func() bool { return p.Snapshot().Reconnecting })
	if !errors.Is(p.Snapshot().Err, io.EOF) {
		t.Fatal(p.Snapshot())
	}
}
