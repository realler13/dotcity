package radio

import (
	"bytes"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"
	"testing/iotest"
)

func metadata(s string) string {
	n := (len(s) + 15) / 16
	return string([]byte{byte(n)}) + s + strings.Repeat("\x00", n*16-len(s))
}

func TestICYFragmented(t *testing.T) {
	raw := "abc" + metadata("StreamUrl='';StreamTitle='I'm here; at last';") +
		"def" + metadata("") + "ghi" + metadata("unknown=1;") +
		"jkl" + metadata("sTREamTitle = \"Caf\xe9\";") + "mno" +
		metadata("StreamTitle='';") + "p"
	for _, src := range []io.Reader{strings.NewReader(raw), iotest.OneByteReader(strings.NewReader(raw))} {
		var titles []string
		r := &icyReader{src: src, interval: 3, left: 3, title: func(s string) { titles = append(titles, s) }}
		audio, err := io.ReadAll(r)
		if err != nil || string(audio) != "abcdefghijklmnop" {
			t.Fatalf("audio %q, err %v", audio, err)
		}
		if !slices.Equal(titles, []string{"I'm here; at last", "Café", ""}) {
			t.Errorf("titles %q", titles)
		}
	}
}

func TestICYTruncated(t *testing.T) {
	r := &icyReader{src: bytes.NewBufferString("ab\x02short"), interval: 2, left: 2}
	b, err := io.ReadAll(r)
	if !errors.Is(err, io.ErrUnexpectedEOF) || string(b) != "ab" {
		t.Fatalf("audio %q, err %v", b, err)
	}
}

func TestTitleSafety(t *testing.T) {
	if s, ok := streamTitle([]byte("StreamTitle='🎵\x1b[2J\nhey';")); !ok || s != "🎵 [2J hey" {
		t.Fatalf("title %q, ok %v", s, ok)
	}
}
