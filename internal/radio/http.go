package radio

import (
	"bufio"
	"context"
	"crypto/tls"
	"io"
	"net"
	"net/http"
	"strings"
	"time"
)

const userAgent = "dotcity/0.2"

// Bound each read instead of timing out a healthy, hours-long stream.
// A fresh connection per request also gives us exactly one status line
// to normalize on older Shoutcast servers.
func streamClient() *http.Client {
	dial := &net.Dialer{Timeout: 10 * time.Second}
	secure := &tls.Dialer{NetDialer: dial}
	return &http.Client{Transport: &http.Transport{
		DialContext:           streamDial(dial),
		DialTLSContext:        streamDial(secure),
		ResponseHeaderTimeout: 12 * time.Second,
		DisableKeepAlives:     true,
		DisableCompression:    true,
	}}
}

type dialer interface {
	DialContext(context.Context, string, string) (net.Conn, error)
}

func streamDial(d dialer) func(context.Context, string, string) (net.Conn, error) {
	return func(ctx context.Context, network, address string) (net.Conn, error) {
		conn, err := d.DialContext(ctx, network, address)
		if err != nil {
			return nil, err
		}
		return &streamConn{Conn: conn}, nil
	}
}

type streamConn struct {
	net.Conn
	reader io.Reader
}

func (c *streamConn) Read(p []byte) (int, error) {
	// A peer may close immediately after its last write. In that case a
	// deadline can fail while the buffered status line or body is still valid.
	_ = c.SetReadDeadline(time.Now().Add(20 * time.Second))
	if c.reader == nil {
		r := bufio.NewReader(c.Conn)
		c.reader = r
		if prefix, _ := r.Peek(4); string(prefix) == "ICY " {
			r.Discard(4)
			c.reader = io.MultiReader(strings.NewReader("HTTP/1.0 "), r)
		}
	}
	return c.reader.Read(p)
}
