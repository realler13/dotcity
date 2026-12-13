// Package audio plays one local track or live MP3 stream at a time.
// All Player methods are safe to call from the terminal event loop.
package audio

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"sync"
	"time"

	"dotcity/internal/radio"
)

// Snapshot is a copy of the current playback state. Level and Bands are
// pre-volume values between zero and one. Duration is zero for live radio.
type Snapshot struct {
	Playing, Paused, Stream, Reconnecting, Ended bool
	Position, Duration                           time.Duration
	Volume                                       int
	Station, Title                               string
	Level                                        float64
	Bands                                        [16]float64
	Err                                          error
}

// Player owns the selected source. Each seek, station switch or live
// resume gets a new session. A late result can only update its own session.
type Player struct {
	mu      sync.Mutex
	state   Snapshot
	current *session
	file    *os.File
	size    int64
	url     string
	onTitle func(string)
	output  func(io.Reader) (output, error)
	radio   radio.Client
}

type session struct {
	ctx    context.Context
	cancel context.CancelFunc
	out    output
	feed   *feed
	base   time.Duration
	atEnd  bool
}

func New() *Player {
	return &Player{state: Snapshot{Volume: 70}, output: newOutput}
}

// PlayFile opens a regular file before replacing the current source.
// Decode and device setup run asynchronously. Check Snapshot.Err for failures.
func (p *Player) PlayFile(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return errors.New("audio: expected a regular file")
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}

	p.mu.Lock()
	defer p.mu.Unlock()
	p.stopLocked()
	p.file, p.size = f, info.Size()
	p.state.Playing = true
	p.startFileLocked(0)
	return nil
}

// PlayStream accepts a live HTTP(S) MP3 URL or radio playlist.
// onTitle is optional and must return promptly.
func (p *Player) PlayStream(url string, onTitle func(string)) error {
	if err := radio.ValidateURL(url); err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.stopLocked()
	p.url, p.onTitle = url, onTitle
	p.state.Playing, p.state.Stream = true, true
	p.startStreamLocked()
	return nil
}

func (p *Player) Pause() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.state.Playing || p.state.Paused {
		return
	}
	if s := p.current; s != nil && s.out != nil {
		s.out.Pause()
	}
	p.state.Position = p.snapshotLocked().Position
	p.state.Paused = true
	if p.state.Stream {
		p.cancelLocked()
		p.state.Reconnecting = false
		p.state.Err = nil
	}
}

func (p *Player) Resume() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.state.Paused {
		return
	}
	p.state.Paused = false
	if p.state.Stream {
		p.startStreamLocked()
	} else if p.current.atEnd {
		p.endLocked(p.state.Duration)
	} else if s := p.current; s.out != nil {
		s.out.Play()
	}
}

// Stop releases the current file or connection. The volume is retained.
func (p *Player) Stop() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.stopLocked()
}

func (p *Player) cancelLocked() {
	if s := p.current; s != nil {
		s.cancel()
		if s.out != nil {
			s.out.Pause()
		}
		p.current = nil
	}
}

func (p *Player) stopLocked() {
	p.cancelLocked()
	if p.file != nil {
		p.file.Close()
		p.file = nil
	}
	p.url, p.onTitle = "", nil
	p.state = Snapshot{Volume: p.state.Volume}
}

func (p *Player) SetVolume(percent int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.state.Volume = min(100, max(0, percent))
	if s := p.current; s != nil && s.out != nil {
		s.out.SetVolume(float64(p.state.Volume) / 100)
	}
}

// Seek moves the file playhead by delta, preserving the pause state.
// Rapid seeks add to the latest requested position, even during indexing.
func (p *Player) Seek(delta time.Duration) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.file == nil {
		return errors.New("audio: seek requires an active file")
	}
	pos := p.snapshotLocked().Position
	target := pos + min(delta, time.Duration(math.MaxInt64)-pos)
	if p.state.Duration > 0 {
		target = min(target, p.state.Duration)
	}
	p.cancelLocked()
	p.startFileLocked(max(0, target))
	return nil
}

func (p *Player) Snapshot() Snapshot {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.snapshotLocked()
}

func (p *Player) snapshotLocked() Snapshot {
	state := p.state
	if s := p.current; s != nil && s.out != nil && !state.Paused {
		elapsed, meter := s.feed.progress(s.out.BufferedSize())
		state.Position = s.base + elapsed
		if state.Duration > 0 {
			state.Position = min(state.Position, state.Duration)
		}
		state.Level, state.Bands = meter.level, meter.bands
	}
	return state
}

func (p *Player) beginLocked() *session {
	ctx, cancel := context.WithCancel(context.Background())
	p.current = &session{ctx: ctx, cancel: cancel}
	return p.current
}

func (p *Player) startFileLocked(at time.Duration) {
	s := p.beginLocked()
	p.state.Position = at
	// ReadAt gives each decoder an independent cursor, including while
	// a previous seek's output is finishing its last read.
	src := io.NewSectionReader(p.file, 0, p.size)
	ext := filepath.Ext(p.file.Name())
	go func() {
		d, err := openFile(src, ext)
		if err != nil {
			p.finish(s, fmt.Errorf("audio: decode %s: %w", ext, err))
			return
		}
		duration := framesTime(d.frames, d.rate)
		if at > 0 && s.ctx.Err() == nil {
			if duration > 0 && at >= duration {
				p.finishFile(s, duration)
				return
			}
			frame := int64(at/time.Second)*int64(d.rate) + int64(at%time.Second)*int64(d.rate)/int64(time.Second)
			frame, err = d.seek(frame)
			if err != nil {
				p.finish(s, fmt.Errorf("audio: seek: %w", err))
				return
			}
			at = framesTime(frame, d.rate)
		}
		err = p.play(s, d, at, duration)
		if err == io.EOF {
			p.finishFile(s, duration)
		} else {
			p.finish(s, err)
		}
	}()
}

func (p *Player) startStreamLocked() {
	s := p.beginLocked()
	address, callback := p.url, p.onTitle
	go func() {
		err := p.radio.Listen(s.ctx, address, radio.Handler{
			Title: func(title string) {
				p.mu.Lock()
				changed := s == p.current && p.state.Title != title
				if changed {
					p.state.Title = title
				}
				p.mu.Unlock()
				if changed && callback != nil {
					callback(title)
				}
			},
			Retry: func(err error) {
				p.mu.Lock()
				defer p.mu.Unlock()
				if s == p.current {
					p.state.Err, p.state.Reconnecting = err, true
				}
			},
			Play: func(name string, r io.Reader) error {
				p.mu.Lock()
				if p.current == s {
					p.state.Station = name
				}
				p.mu.Unlock()
				// An early disconnect can happen before even one MPEG header
				// arrives. Keep EOF visible to radio's reconnect loop here.
				input := bufio.NewReader(r)
				if _, err := input.Peek(4); err != nil {
					return err
				}
				d, err := openMP3(input)
				if err != nil {
					return err
				}
				return p.play(s, d, 0, 0)
			},
		})
		p.finish(s, err)
	}()
}

func (p *Player) play(s *session, d *decoder, base, duration time.Duration) error {
	if err := s.ctx.Err(); err != nil {
		return err
	}
	f := newFeed(d)
	out, err := p.output(f)
	if err != nil {
		return fmt.Errorf("audio: output: %w", err)
	}
	// PauseAndStopReading waits for Read. Never hold the player mutex
	// during this wait, as Read may be delivering a title change.
	defer out.PauseAndStopReading()
	p.mu.Lock()
	if p.current != s {
		p.mu.Unlock()
		return context.Canceled
	}
	s.out, s.feed, s.base = out, f, base
	p.state.Position, p.state.Duration = base, duration
	p.state.Err, p.state.Reconnecting = nil, false
	out.SetVolume(float64(p.state.Volume) / 100)
	if !p.state.Paused {
		out.Play()
	}
	p.mu.Unlock()

	tick := time.NewTicker(40 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-s.ctx.Done():
			return s.ctx.Err()
		case <-tick.C:
			p.mu.Lock()
			err := out.Err()
			if err == nil && !p.state.Paused && !out.IsPlaying() {
				err = io.EOF
			}
			if err != nil {
				if p.current == s {
					p.state.Position = p.snapshotLocked().Position
				}
				s.out, s.feed = nil, nil
			}
			p.mu.Unlock()
			if err != nil {
				return err
			}
		}
	}
}

func (p *Player) finishFile(s *session, duration time.Duration) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.current != s {
		return
	}
	if p.state.Paused {
		s.atEnd = true
		p.state.Position, p.state.Duration = duration, duration
		return
	}
	p.endLocked(duration)
}

func (p *Player) endLocked(duration time.Duration) {
	pos := p.state.Position
	if duration > 0 {
		pos = duration
	}
	p.stopLocked()
	p.state.Position, p.state.Duration, p.state.Ended = pos, duration, true
}

func (p *Player) finish(s *session, err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.current != s {
		return
	}
	p.stopLocked()
	p.state.Err = err
}
