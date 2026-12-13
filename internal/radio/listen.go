package radio

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Handler.Play consumes one connection synchronously. Start a fresh MP3
// decoder on each call. EOF, nil and network errors reconnect. Other errors
// (such as a failed output device) stop playback. Title and Retry are optional.
type Handler struct {
	Play  func(station string, audio io.Reader) error
	Title func(string)
	Retry func(error)
}

// Client can use a custom transport. The zero value handles HTTP(S),
// legacy ICY status lines and stalled servers.
type Client struct {
	HTTP *http.Client
}

// Listen resolves playlists and plays until cancellation or a permanent error.
// Each retry refreshes the playlist and rotates through its mirror URLs.
func (c Client) Listen(ctx context.Context, address string, h Handler) error {
	client := c.HTTP
	if client == nil {
		client = streamClient()
	}
	return listen(ctx, client, address, h, time.Second)
}

func listen(ctx context.Context, client *http.Client, address string, h Handler, initial time.Duration) error {
	if err := ValidateURL(address); err != nil {
		return err
	}
	if h.Play == nil {
		return errors.New("radio: missing audio consumer")
	}
	var lastTitle string
	if send := h.Title; send != nil {
		h.Title = func(title string) {
			if title != lastTitle && ctx.Err() == nil {
				lastTitle = title
				send(title)
			}
		}
	}

	delay := initial
	for attempt := 0; ; attempt++ {
		start := time.Now()
		retry, err := playOnce(ctx, client, address, h, attempt)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if !retry {
			return err
		}
		if h.Retry != nil {
			h.Retry(err)
		}
		if time.Since(start) > 30*time.Second {
			delay = initial
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(delay):
			delay = min(2*delay, 30*time.Second)
		}
	}
}

func playOnce(ctx context.Context, client *http.Client, address string, h Handler, attempt int) (bool, error) {
	mirrors := false
	for depth := 0; depth <= 4; depth++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
		if err != nil {
			return false, err
		}
		req.Header.Set("User-Agent", userAgent)
		req.Header.Set("Icy-MetaData", "1")
		resp, err := client.Do(req)
		if err != nil {
			return true, err
		}
		code := resp.StatusCode
		if code != http.StatusOK {
			resp.Body.Close()
			return mirrors || code == 408 || code == 429 || code >= 500, fmt.Errorf("radio: HTTP %d", code)
		}
		content, _, _ := strings.Cut(resp.Header.Get("Content-Type"), ";")
		mime := strings.ToLower(strings.TrimSpace(content))
		base := resp.Request.URL
		if kind := playlistType(base, mime); kind != "" {
			urls, err := playlist(resp.Body, base, kind)
			resp.Body.Close()
			if err != nil {
				return interrupted(err), err
			}
			mirrors = mirrors || len(urls) > 1
			address = urls[attempt%len(urls)]
			continue
		}

		defer resp.Body.Close()
		switch mime {
		case "text/html", "audio/aac", "audio/aacp", "audio/ogg", "application/ogg":
			return mirrors, fmt.Errorf("radio: expected MP3, got %s", mime)
		}
		var audio io.Reader = resp.Body
		if raw := resp.Header.Get("Icy-Metaint"); raw != "" {
			n, err := strconv.Atoi(raw)
			if err != nil || n < 0 {
				return mirrors, errors.New("radio: invalid ICY interval")
			}
			if n > 0 {
				audio = &icyReader{src: audio, interval: n, left: n, title: h.Title}
			}
		}
		err = h.Play(clean(resp.Header.Get("Icy-Name")), audio)
		if err == nil {
			err = io.EOF
		}
		return interrupted(err), err
	}
	return false, errors.New("radio: too many nested playlists")
}

func interrupted(err error) bool {
	var network net.Error
	return errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) || errors.As(err, &network)
}
