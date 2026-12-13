package radio

import (
	"bytes"
	"io"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// An ICY stream alternates exactly interval bytes of audio, a length
// byte, then length*16 bytes of metadata (possibly zero). Only audio
// bytes count toward the next interval.
type icyReader struct {
	src            io.Reader
	interval, left int
	title          func(string)
}

func (r *icyReader) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if r.left == 0 {
		var size [1]byte
		if _, err := io.ReadFull(r.src, size[:]); err != nil {
			return 0, err
		}
		if size[0] != 0 {
			b := make([]byte, int(size[0])*16)
			if _, err := io.ReadFull(r.src, b); err != nil {
				return 0, err
			}
			if t, ok := streamTitle(b); ok && r.title != nil {
				r.title(t)
			}
		}
		r.left = r.interval
	}
	n, err := r.src.Read(p[:min(len(p), r.left)])
	r.left -= n
	return n, err
}

// A quoted title may itself contain apostrophes and semicolons.
var titleField = regexp.MustCompile(`(?is)(?:^|;)\s*StreamTitle\s*=\s*(?:'(.*?)'|"(.*?)"|([^;]*?))\s*(?:;|$)`)

func streamTitle(b []byte) (string, bool) {
	b, _, _ = bytes.Cut(b, []byte{0})
	match := titleField.FindSubmatch(b)
	if match == nil {
		return "", false
	}
	for _, field := range match[1:] {
		if field != nil {
			return clean(string(field)), true
		}
	}
	return "", true
}

// Older stations send Latin-1. Never pass terminal controls through
// from untrusted station names or metadata.
func clean(s string) string {
	if !utf8.ValidString(s) {
		var b strings.Builder
		for i := 0; i < len(s); i++ {
			b.WriteRune(rune(s[i]))
		}
		s = b.String()
	}
	return strings.TrimSpace(strings.Map(func(c rune) rune {
		if unicode.IsControl(c) {
			return ' '
		}
		return c
	}, s))
}
