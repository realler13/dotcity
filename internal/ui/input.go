package ui

import (
	"io"
	"unicode/utf8"
)

// KeyKind identifies special non-rune keys.
type KeyKind int

const (
	KeyRune KeyKind = iota
	KeyEnter
	KeyEsc
	KeyBackspace
	KeyUp
	KeyDown
	KeyLeft
	KeyRight
	KeyPgUp
	KeyPgDn
	KeyTab
	KeyShiftTab
	KeyCtrlC
	KeyCtrlU
)

// KeyEvent represents one decoded terminal keypress.
type KeyEvent struct {
	Kind KeyKind
	Rune rune
}

// ParseKey decodes the next KeyEvent from raw terminal bytes, returning the event
// and the number of bytes consumed.
func ParseKey(b []byte) (KeyEvent, int) {
	if len(b) == 0 {
		return KeyEvent{}, 0
	}
	switch b[0] {
	case 0x03: // Ctrl+C
		return KeyEvent{Kind: KeyCtrlC}, 1
	case 0x15: // Ctrl+U
		return KeyEvent{Kind: KeyCtrlU}, 1
	case '\t':
		return KeyEvent{Kind: KeyTab}, 1
	case '\r', '\n':
		return KeyEvent{Kind: KeyEnter}, 1
	case 0x7f, 0x08:
		return KeyEvent{Kind: KeyBackspace}, 1
	case 0x1b:
		if len(b) == 1 {
			return KeyEvent{Kind: KeyEsc}, 1
		}
		if b[1] == '[' && len(b) >= 3 {
			switch b[2] {
			case 'A':
				return KeyEvent{Kind: KeyUp}, 3
			case 'B':
				return KeyEvent{Kind: KeyDown}, 3
			case 'C':
				return KeyEvent{Kind: KeyRight}, 3
			case 'D':
				return KeyEvent{Kind: KeyLeft}, 3
			case 'Z':
				return KeyEvent{Kind: KeyShiftTab}, 3
			case '5':
				if len(b) >= 4 && b[3] == '~' {
					return KeyEvent{Kind: KeyPgUp}, 4
				}
			case '6':
				if len(b) >= 4 && b[3] == '~' {
					return KeyEvent{Kind: KeyPgDn}, 4
				}
			}
			// Skip unrecognized CSI sequence up to final byte (0x40..0x7e).
			for i := 2; i < len(b); i++ {
				if b[i] >= 0x40 && b[i] <= 0x7e {
					return KeyEvent{}, i + 1
				}
			}
			return KeyEvent{Kind: KeyEsc}, 1
		}
		if b[1] == 'O' && len(b) >= 3 {
			switch b[2] {
			case 'A':
				return KeyEvent{Kind: KeyUp}, 3
			case 'B':
				return KeyEvent{Kind: KeyDown}, 3
			case 'C':
				return KeyEvent{Kind: KeyRight}, 3
			case 'D':
				return KeyEvent{Kind: KeyLeft}, 3
			}
			return KeyEvent{}, 3
		}
		return KeyEvent{Kind: KeyEsc}, 1
	default:
		r, n := utf8.DecodeRune(b)
		if r == utf8.RuneError && n == 1 {
			return KeyEvent{}, 1
		}
		return KeyEvent{Kind: KeyRune, Rune: r}, n
	}
}

// ReadKeys continuously decodes keystrokes from r into out until EOF or error.
func ReadKeys(r io.Reader, out chan<- KeyEvent, done <-chan struct{}) {
	buf := make([]byte, 64)
	for {
		n, err := r.Read(buf)
		if n > 0 {
			data := buf[:n]
			for len(data) > 0 {
				ev, consumed := ParseKey(data)
				if consumed <= 0 {
					break
				}
				data = data[consumed:]
				if ev.Kind == KeyRune && ev.Rune == 0 {
					continue
				}
				select {
				case out <- ev:
				case <-done:
					return
				}
			}
		}
		if err != nil {
			return
		}
	}
}
