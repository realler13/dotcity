package audio

import (
	"context"
	"errors"
	"io"
	"os"
	"testing"
	"time"

	"dotcity/internal/radio"
)

// Opt-in smoke checks exercise the real device and service independently.
// Default tests need neither a socket nor a sound card.
func TestOutputDevice(t *testing.T) {
	if os.Getenv("DOTCITY_TEST_DEVICE") != "1" {
		t.Skip("set DOTCITY_TEST_DEVICE=1 for the muted Oto check")
	}
	p := New()
	defer p.Stop()
	p.SetVolume(0)
	for _, ext := range []string{".mp3", ".ogg", ".flac"} {
		if err := p.PlayFile("testdata/tone" + ext); err != nil {
			t.Fatal(err)
		}
		until := time.Now().Add(5 * time.Second)
		for {
			s := p.Snapshot()
			if s.Err != nil || time.Now().After(until) {
				t.Fatalf("%s: %+v", ext, s)
			}
			if s.Ended {
				if s.Position < 350*time.Millisecond {
					t.Fatalf("ended too early: %+v", s)
				}
				break
			}
			time.Sleep(5 * time.Millisecond)
		}
	}
}

func TestLiveSomaFM(t *testing.T) {
	if os.Getenv("DOTCITY_TEST_LIVE") != "1" {
		t.Skip("set DOTCITY_TEST_LIVE=1 to check the live service")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	stations, err := radio.SomaFM(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%d MP3 stations", len(stations))
	station := stations[0]
	for _, s := range stations {
		if s.ID == "groovesalad" {
			station = s
			break
		}
	}
	var title string
	done := errors.New("received live audio and ICY")
	err = (radio.Client{}).Listen(ctx, station.URL, radio.Handler{
		Title: func(s string) { title = s },
		Retry: func(e error) { t.Logf("retry: %v", e) },
		Play: func(name string, src io.Reader) error {
			d, err := openMP3(src)
			if err != nil {
				return err
			}
			f := newFeed(d)
			buf := make([]byte, hop*frameBytes)
			for {
				if _, err := f.Read(buf); err != nil {
					return err
				}
				pos, levels := f.progress(0)
				if name != "" && title != "" && pos >= time.Second && levels.level > 0 {
					t.Logf("%s: %d Hz, ICY station and title, RMS %.3f", station.Name, d.rate, levels.level)
					return done
				}
			}
		},
	})
	if !errors.Is(err, done) {
		t.Fatalf("live %s: %v", station.Name, err)
	}
}
