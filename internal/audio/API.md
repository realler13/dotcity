# dotcity audio and radio

Use one player for the lifetime of the app. Before playback the
snapshot has silent meters and volume 70. No audio device is opened
while browsing stations.

```go
// internal/audio
func New() *Player
func (p *Player) PlayFile(path string) error
func (p *Player) PlayStream(url string, onTitle func(string)) error
func (p *Player) Pause()
func (p *Player) Resume()
func (p *Player) Stop()
func (p *Player) SetVolume(percent int)
func (p *Player) Seek(delta time.Duration) error
func (p *Player) Snapshot() Snapshot

type Snapshot struct {
    Playing, Paused, Stream, Reconnecting, Ended bool
    Position, Duration time.Duration
    Volume int
    Station, Title string
    Level float64
    Bands [16]float64
    Err error
}

// internal/radio
type Station struct {
    ID, Name, Description, Genre, URL string
}
func SomaFM(ctx context.Context) ([]Station, error)
```

Fetch `radio.SomaFM(ctx)` off the UI thread. Use `ID` for favourites,
`Name` as the display name and pass `URL` straight to `PlayStream`.
Credit “SomaFM, listener-supported” and link to <https://somafm.com/support/>.
Streams accept HTTP(S) MP3, including .pls and .m3u playlist URLs.
The player resolves playlists and retries dropped connections automatically.

```go
p := audio.New()
defer p.Stop()
if err := p.PlayStream(station.URL, nil); err != nil {
    return err
}
// Each redraw
s := p.Snapshot()
// Space toggles p.Pause() / p.Resume(). For files use p.Seek(5*time.Second).
```

- Starting a source replaces the previous one. Invalid URLs and file open
  errors return immediately. Connection, decode and device errors surface
  in `Snapshot.Err`. A retry keeps `Playing` and `Reconnecting` true.
  A permanent error clears `Playing`. Natural file completion sets `Ended`
  until the next play or stop, so the app can advance its own queue.
- `Playing` means a source is active, including loading and pause. Pause
  holds a file's position. A paused radio rejoins live on resume.
  `Stop` cancels playback and retries and is safe to repeat. Volume is
  clamped to 0–100, starts at 70 and survives source changes.
- Seek is relative, clamps to file bounds, preserves pause and returns
  an error for streams or no active file. Zero duration means unknown.
- Poll the concurrency-safe snapshot at the app's frame rate. Level is RMS,
  bands run bass to treble, all in [0,1] before volume. Paused or stopped
  meters are silent. Station is the ICY station name when supplied.
  Title is the latest ICY StreamTitle. The optional callback runs on a
  background goroutine on title changes. Keep it short and hand UI work
  back to the event loop. Passing nil and reading Title is sufficient.

## Build dependencies

The app and both libraries share the root Go module. Run the checks there.
If rebuilding the module file, these are the tested direct dependencies.

```sh
go get github.com/ebitengine/oto/v3@v3.5.1 github.com/jfreymuth/oggvorbis@v1.0.5 github.com/tphakala/go-flac@v1.4.0 github.com/tphakala/go-mp3@v0.4.0
go test -race ./internal/audio ./internal/radio
```

| Library | API and license checked upstream |
| --- | --- |
| [Oto v3.5.1](https://github.com/ebitengine/oto) | Apache-2.0. One [context](https://github.com/ebitengine/oto/blob/v3.5.1/context.go) supplies [players](https://github.com/ebitengine/oto/blob/v3.5.1/player.go) that read interleaved stereo PCM. |
| [go-mp3 v0.4.0](https://github.com/tphakala/go-mp3) | MIT. The [PCM decoder](https://github.com/tphakala/go-mp3/tree/v0.4.0/pcm) accepts a streaming reader or seekable file. |
| [go-flac v1.4.0](https://github.com/tphakala/go-flac) | MIT. The [decoder](https://github.com/tphakala/go-flac/blob/v1.4.0/pcm/decoder.go) supplies sample seeking and integer depth conversion. The brief's example [mewkiz/flac](https://github.com/mewkiz/flac) uses the Unlicense, outside the allowed list. |
| [oggvorbis v1.0.5](https://github.com/jfreymuth/oggvorbis) | MIT. [Reader](https://github.com/jfreymuth/oggvorbis/blob/v1.0.5/reader.go) yields float samples and seeks with SetPosition. |

The supporting runtime modules are [simd](https://github.com/tphakala/simd),
[vorbis](https://github.com/jfreymuth/vorbis) and [pulse](https://github.com/jfreymuth/pulse)
under MIT, [purego](https://github.com/ebitengine/purego) under Apache-2.0
and [x/sys](https://github.com/golang/sys) under BSD-3-Clause.
Include the applicable notices when packaging the binary.
