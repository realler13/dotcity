package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolveLaunchSourcesNaturalSortAndFlags(t *testing.T) {
	dir := t.TempDir()
	names := []string{"10-outro.mp3", "2-bridge.flac", "1-intro.wav", "cover.jpg", "3-radio.ogg"}
	for _, n := range names {
		if err := os.WriteFile(filepath.Join(dir, n), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// Positional folder + duplicate file
	tracks, initURL, recent, err := resolveLaunchSources("", "", "", []string{dir, filepath.Join(dir, "2-bridge.flac")})
	if err != nil {
		t.Fatalf("resolveLaunchSources error: %v", err)
	}
	if initURL != "" {
		t.Fatalf("expected empty initURL, got %q", initURL)
	}
	if recent != nil {
		// Multiple positional args leave recent nil
		t.Logf("recent=%+v", recent)
	}
	want := []string{"1-intro.wav", "2-bridge.flac", "3-radio.ogg", "10-outro.mp3"}
	if len(tracks) != len(want) {
		t.Fatalf("got %d tracks (%v), want %d", len(tracks), tracks, len(want))
	}
	for i, w := range want {
		if filepath.Base(tracks[i].Path) != w {
			t.Errorf("track[%d] = %q, want %q", i, filepath.Base(tracks[i].Path), w)
		}
	}

	// --folder flag records RecentItem
	tracks, _, recent, err = resolveLaunchSources(dir, "", "", nil)
	if err != nil || len(tracks) != 4 || recent == nil || recent.Kind != "folder" {
		t.Fatalf("--folder failed: len=%d recent=%+v err=%v", len(tracks), recent, err)
	}

	// --playlist flag with mixed local relative path + stream URL
	plPath := filepath.Join(dir, "mix.m3u8")
	plContent := "#EXTM3U\n#EXTINF:120,Intro Tone\n1-intro.wav\n#EXTINF:-1,Groove Salad\nhttps://somafm.com/groovesalad256.pls\n"
	if err := os.WriteFile(plPath, []byte(plContent), 0o644); err != nil {
		t.Fatal(err)
	}
	tracks, _, recent, err = resolveLaunchSources("", plPath, "", nil)
	if err != nil {
		t.Fatalf("--playlist failed: %v", err)
	}
	if len(tracks) != 2 || tracks[0].IsStream || tracks[0].Title != "Intro Tone" || !tracks[1].IsStream || tracks[1].Title != "Groove Salad" {
		t.Fatalf("unexpected mixed playlist tracks: %+v", tracks)
	}
	if recent == nil || recent.Kind != "playlist" {
		t.Fatalf("expected playlist recent item, got %+v", recent)
	}

	// --url flag sets direct initialURL and records RecentItem
	tracks, initURL, recent, err = resolveLaunchSources("", "", "https://somafm.com/dronezone256.pls", nil)
	if err != nil || len(tracks) != 0 || initURL != "https://somafm.com/dronezone256.pls" || recent == nil || recent.Kind != "url" {
		t.Fatalf("--url failed: tracks=%d url=%q recent=%+v err=%v", len(tracks), initURL, recent, err)
	}
}
