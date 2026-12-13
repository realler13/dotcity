package city

import "math"

// Mode controls how audio drives the skyline.
type Mode int

const (
	ModeCalm      Mode = iota // Default: slow fades over seconds, gentle music swells
	ModeReact                 // Livelier response, still strictly < 3 flashes/s
	ModeClockOnly             // Local clock only, independent of audio
)

// String returns the short UI label for the mode.
func (m Mode) String() string {
	switch m {
	case ModeCalm:
		return "calm"
	case ModeReact:
		return "react"
	case ModeClockOnly:
		return "clock only"
	default:
		return "calm"
	}
}

// Next cycles calm -> react -> clock only -> calm.
func (m Mode) Next() Mode {
	return (m + 1) % 3
}

// Levels represents instantaneous audio measurements for a frame.
type Levels struct {
	RMS      float64
	Peak     float64
	Bands    [16]float64
	Beat     bool
	River    float64
	HasRiver bool
}

// WindowKey uniquely identifies one room slot on a building facade.
type WindowKey struct {
	FaceID int
	Col    int
	Row    int
}

type windowState struct {
	brightness float64 // continuous [0..1]
	target     float64 // 0 or 1
	lastFlip   float64 // elapsed seconds when target last changed
	lastSeen   uint64  // frame counter for pruning stale windows after resize
}

// LightState maintains temporally smooth envelopes, per-window fades, and strict
// flash-rate limits (< 3 flashes/s per WCAG 2.3.1 in every mode).
// All time advancement is driven by explicit dt seconds (deterministic, no wall clock).
type LightState struct {
	elapsed   float64
	frame     uint64
	sceneTime float64
	river     float64

	// Smoothed audio envelopes
	rms       float64
	peak      float64
	bands     [16]float64
	lowAvg    float64
	prevLow   float64
	lastBeat  float64
	beaconOn  float64 // continuous glow [0..1]
	beaconLit bool

	// Per-window fade states and global transition budget
	windows       map[WindowKey]*windowState
	changeCredits float64
	initialized   bool
}

// NewLightState returns a fresh smoother ready for playback.
func NewLightState() *LightState {
	return &LightState{
		lastBeat:      -10,
		windows:       make(map[WindowKey]*windowState, 512),
		changeCredits: 4,
	}
}

// Reset clears temporal state (e.g. when changing tracks or seeking).
func (ls *LightState) Reset() {
	ls.elapsed = 0
	ls.frame = 0
	ls.sceneTime = 0
	ls.river = 0
	ls.rms = 0
	ls.peak = 0
	ls.bands = [16]float64{}
	ls.lowAvg = 0
	ls.prevLow = 0
	ls.lastBeat = -10
	ls.beaconOn = 0
	ls.beaconLit = false
	clear(ls.windows)
	ls.changeCredits = 4
	ls.initialized = false
}

// Step advances the smoother by dt seconds with the latest raw audio snapshot.
// Returns the smoothed Levels and effective scene time t to feed into DrawCity.
func (ls *LightState) Step(dt float64, mode Mode, raw Levels) (Levels, float64) {
	if dt < 0 {
		dt = 0
	}
	if dt > 0.25 {
		dt = 0.25
	}
	ls.elapsed += dt
	ls.frame++

	if mode == ModeClockOnly {
		ls.sceneTime += dt * 0.35
		ls.river += dt * 0.25
		ls.rms = approach(ls.rms, 0, dt, 1.5, 1.5)
		ls.peak = approach(ls.peak, 0, dt, 1.5, 1.5)
		for i := range ls.bands {
			ls.bands[i] = approach(ls.bands[i], 0, dt, 1.5, 1.5)
		}
		ls.beaconLit = false
		ls.beaconOn = approach(ls.beaconOn, 0, dt, 1.0, 1.0)
		ls.changeCredits = math.Min(3.0, ls.changeCredits+dt*2.0)
		return Levels{River: ls.river, HasRiver: true}, ls.sceneTime
	}

	rawRMS := clamp01(raw.RMS)
	rawPeak := clamp01(raw.Peak)
	if rawPeak < rawRMS {
		rawPeak = rawRMS
	}

	// Time constants: calm glides over seconds; react is livelier but never jittery.
	var atk, rel float64
	var beatCooldown, beatHold float64
	var ratePerSec, maxCredits float64
	if mode == ModeCalm {
		atk = 1.25
		rel = 2.60
		beatCooldown = 1.40 // max ~0.7 nudges/sec
		beatHold = 0.45
		ratePerSec = 3.0 // at most ~3 window transitions/sec across the entire screen
		maxCredits = 4.0
	} else {
		atk = 0.20
		rel = 0.50
		beatCooldown = 0.50 // max 2.0/sec — strictly < 3 flashes/s (WCAG 2.3.1)
		beatHold = 0.16
		ratePerSec = 18.0
		maxCredits = 24.0
	}

	ls.rms = approach(ls.rms, rawRMS, dt, atk, rel)
	ls.peak = approach(ls.peak, rawPeak, dt, atk, rel)
	var rawLow float64
	for i := range ls.bands {
		b := clamp01(raw.Bands[i])
		ls.bands[i] = approach(ls.bands[i], b, dt, atk, rel)
		if i < 4 && b > rawLow {
			rawLow = b
		}
	}

	// Beat onset detection with strict cooldown so the transmitter never strobes.
	onset := raw.Beat || (rawLow > 0.14 && rawLow > ls.lowAvg*1.32 && rawLow-ls.prevLow > 0.04)
	if onset && ls.elapsed-ls.lastBeat >= beatCooldown {
		ls.lastBeat = ls.elapsed
	}
	ls.prevLow = rawLow
	ls.lowAvg = approach(ls.lowAvg, rawLow, dt, 0.8, 0.8)

	ls.beaconLit = (ls.elapsed - ls.lastBeat) < beatHold
	if ls.beaconLit {
		ls.beaconOn = approach(ls.beaconOn, 1.0, dt, 0.12, 0.5)
	} else {
		ls.beaconOn = approach(ls.beaconOn, 0.0, dt, 0.12, 0.8)
	}

	// Smooth scene time and river phase.
	smoothLow := (ls.bands[0] + ls.bands[1] + ls.bands[2] + ls.bands[3]) / 4.0
	if mode == ModeCalm {
		ls.sceneTime += dt * 0.42
		ls.river += dt * (0.34 + 0.55*smoothLow)
	} else {
		ls.sceneTime += dt * 0.95
		ls.river += dt * (0.65 + 1.80*smoothLow)
	}

	ls.changeCredits = math.Min(maxCredits, ls.changeCredits+dt*ratePerSec)

	out := Levels{
		RMS:      ls.rms,
		Peak:     ls.peak,
		Bands:    ls.bands,
		Beat:     ls.beaconLit,
		River:    ls.river,
		HasRiver: true,
	}
	if mode == ModeCalm {
		// In calm mode, beats gently nudge brightness rather than harsh strobe rings.
		out.Beat = false
	}
	return out, ls.sceneTime
}

// BeaconGlow returns the smooth [0..1] glow intensity of the transmitter beacon.
func (ls *LightState) BeaconGlow() float64 {
	if ls == nil {
		return 0
	}
	return ls.beaconOn
}

// EvalWindow updates and returns the smooth brightness [0..1] and lit state for a window.
// It enforces hysteresis, minimum dwell time, global change-rate budgeting, and slow fades.
func (ls *LightState) EvalWindow(key WindowKey, threshold, targetLevel float64, mode Mode, dt float64) (brightness float64, lit bool) {
	ws, ok := ls.windows[key]
	if !ok {
		initial := 0.0
		if threshold < targetLevel {
			initial = 1.0
		}
		ws = &windowState{
			brightness: initial,
			target:     initial,
			lastFlip:   ls.elapsed - 10, // allow initial population cleanly
			lastSeen:   ls.frame,
		}
		ls.windows[key] = ws
		return ws.brightness, ws.brightness >= 0.5
	}
	ws.lastSeen = ls.frame

	// Hysteresis & minimum dwell prevent oscillation and keep flashes strictly < 3/s.
	var hyst, minDwell, fadeSec float64
	if mode == ModeCalm || mode == ModeClockOnly {
		hyst = 0.09
		minDwell = 2.60 // at most ~0.19 full cycles/sec per window
		fadeSec = 2.20  // smooth 2.2-second crossfade
	} else {
		hyst = 0.06
		minDwell = 0.50 // at most 1.0 full cycle/sec per window (well below 3 flashes/s)
		fadeSec = 0.35
	}

	want := ws.target
	if ws.target < 0.5 {
		if threshold < targetLevel-hyst {
			want = 1.0
		}
	} else {
		if threshold > targetLevel+hyst {
			want = 0.0
		}
	}

	if want != ws.target && ls.elapsed-ws.lastFlip >= minDwell && ls.changeCredits >= 1.0 {
		ws.target = want
		ws.lastFlip = ls.elapsed
		ls.changeCredits -= 1.0
	}

	// Smooth linear fade toward target over fadeSec.
	if dt > 0 && fadeSec > 0 {
		step := dt / fadeSec
		if ws.brightness < ws.target {
			ws.brightness = math.Min(ws.target, ws.brightness+step)
		} else if ws.brightness > ws.target {
			ws.brightness = math.Max(ws.target, ws.brightness-step)
		}
	}

	return ws.brightness, ws.brightness >= 0.5
}

// Prune removes stale window entries that were not visited recently (e.g. after resize).
func (ls *LightState) Prune() {
	if ls == nil || ls.frame%120 != 0 {
		return
	}
	for k, ws := range ls.windows {
		if ls.frame-ws.lastSeen > 60 {
			delete(ls.windows, k)
		}
	}
}

func approach(cur, target, dt, attack, release float64) float64 {
	tau := release
	if target > cur {
		tau = attack
	}
	if tau <= 0 || dt <= 0 {
		return target
	}
	alpha := 1.0 - math.Exp(-dt/tau)
	return cur + (target-cur)*alpha
}

func clamp01(x float64) float64 {
	if x < 0 {
		return 0
	}
	if x > 1 {
		return 1
	}
	return x
}
