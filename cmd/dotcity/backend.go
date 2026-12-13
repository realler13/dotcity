package main

import (
	"context"
	"errors"
	"math"
	"sync"
	"time"

	"dotcity/internal/audio"
	"dotcity/internal/radio"
	"dotcity/internal/ui"
)

// fetchSomaFM adapts internal/radio.SomaFM to ui.StationFetcher.
func fetchSomaFM(ctx context.Context) ([]ui.StationItem, error) {
	raw, err := radio.SomaFM(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]ui.StationItem, 0, len(raw))
	for _, st := range raw {
		out = append(out, ui.StationItem{
			ID:          st.ID,
			Name:        st.Name,
			Description: st.Description,
			Genre:       st.Genre,
			URL:         st.URL,
			IsSomaFM:    true,
		})
	}
	return out, nil
}

// audioBackend adapts *audio.Player to ui.Backend.
type audioBackend struct {
	p *audio.Player
}

func newBackend(noAudio bool) ui.Backend {
	if noAudio {
		return &silentBackend{volume: 0}
	}
	return &audioBackend{p: audio.New()}
}

// silentBackend implements ui.Backend without ever opening an audio output device.
// Used with --no-audio for silent testing, demos, and screen recordings.
type silentBackend struct {
	mu       sync.Mutex
	playing  bool
	paused   bool
	stream   bool
	volume   int
	started  time.Time
	position time.Duration
}

func (b *silentBackend) PlayFile(path string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.playing = true
	b.paused = false
	b.stream = false
	b.started = time.Now()
	b.position = 0
	return nil
}

func (b *silentBackend) PlayStream(url string, _ func(string)) error {
	if err := radio.ValidateURL(url); err != nil {
		return err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.playing = true
	b.paused = false
	b.stream = true
	b.started = time.Now()
	b.position = 0
	return nil
}

func (b *silentBackend) Pause() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.playing && !b.paused {
		b.position += time.Since(b.started)
		b.paused = true
	}
}

func (b *silentBackend) Resume() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.playing && b.paused {
		b.started = time.Now()
		b.paused = false
	}
}

func (b *silentBackend) Stop() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.playing = false
	b.paused = false
}

func (b *silentBackend) SetVolume(percent int) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.volume = max(0, min(100, percent))
}

func (b *silentBackend) Seek(delta time.Duration) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if !b.playing || b.stream {
		return errors.New("seek unavailable")
	}
	b.position = max(0, b.position+delta)
	return nil
}

func (b *silentBackend) Snapshot() ui.PlaybackSnapshot {
	b.mu.Lock()
	defer b.mu.Unlock()
	pos := b.position
	if b.playing && !b.paused {
		pos += time.Since(b.started)
	}
	snap := ui.PlaybackSnapshot{
		Playing:  b.playing,
		Paused:   b.paused,
		Stream:   b.stream,
		Position: pos,
		Volume:   b.volume,
	}
	if b.playing && !b.paused {
		t := pos.Seconds()
		snap.Level = 0.35 + 0.16*math.Sin(t*0.65)
		for i := range snap.Bands {
			snap.Bands[i] = max(0, min(1, 0.28+0.24*math.Sin(t*0.85+float64(i)*0.55)))
		}
	}
	return snap
}

func (b *audioBackend) PlayFile(path string) error {
	return b.p.PlayFile(path)
}

func (b *audioBackend) PlayStream(url string, onTitle func(string)) error {
	return b.p.PlayStream(url, onTitle)
}

func (b *audioBackend) Pause() {
	b.p.Pause()
}

func (b *audioBackend) Resume() {
	b.p.Resume()
}

func (b *audioBackend) Stop() {
	b.p.Stop()
}

func (b *audioBackend) SetVolume(percent int) {
	b.p.SetVolume(percent)
}

func (b *audioBackend) Seek(delta time.Duration) error {
	return b.p.Seek(delta)
}

func (b *audioBackend) Snapshot() ui.PlaybackSnapshot {
	s := b.p.Snapshot()
	return ui.PlaybackSnapshot{
		Playing:      s.Playing,
		Paused:       s.Paused,
		Stream:       s.Stream,
		Reconnecting: s.Reconnecting,
		Ended:        s.Ended,
		Position:     s.Position,
		Duration:     s.Duration,
		Volume:       s.Volume,
		Station:      s.Station,
		Title:        s.Title,
		Level:        s.Level,
		Bands:        s.Bands,
		Err:          s.Err,
	}
}
