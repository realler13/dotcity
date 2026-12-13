package radio

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"
)

// Scripted RoundTrippers keep normal tests offline, including in sandboxes
// that disallow binding even a loopback socket.
type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func response(req *http.Request, status int, mime, body string) *http.Response {
	return &http.Response{Request: req, StatusCode: status,
		Header: http.Header{"Content-Type": {mime}},
		Body:   io.NopCloser(strings.NewReader(body))}
}

func TestStations(t *testing.T) {
	const data = `{"channels":[
		{"id":"space","title":"Space","description":"ambient","genre":"electronic",
		 "playlists":[{"format":"aac","quality":"highest","url":"a.pls"},
		 {"format":"mp3","quality":"slow","url":"b.pls"},
		 {"format":"mp3","quality":"high","url":"c.pls"}]},
		{"id":"skip","title":"No MP3","playlists":[{"format":"aac","url":"d.pls"}]},
		{"id":"skip","title":"Bad URL","playlists":[{"format":"mp3","url":"file:///x"}]}
	]}`
	client := &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		return response(r, 200, "application/json", data), nil
	})}
	got, err := stations(t.Context(), client, "https://radio.test/channels.json")
	want := []Station{{"space", "Space", "ambient", "electronic", "https://radio.test/c.pls"}}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("got %+v, err %v", got, err)
	}
}

func TestPlaylists(t *testing.T) {
	base, _ := url.Parse("https://example.org/play/list")
	for _, tt := range []struct {
		kind, data string
		want       []string
	}{
		{"m3u", "\ufeff#EXTM3U\r\n#EXTINF:-1,A\r\n../a\r\nhttps://other.test/b\nfile:///tmp/song",
			[]string{"https://example.org/a", "https://other.test/b"}},
		{"pls", "[playlist]\nTitle1=Test\nFile2=https://other.test\nfILe1 = /live?q=x=y\nLength1=-1",
			[]string{"https://example.org/live?q=x=y", "https://other.test"}},
		{"m3u", "#EXT-X-TARGETDURATION:3\nfile.ts", nil},
		{"pls", "[playlist]\nFile1=javascript:unsupported", nil},
		{"m3u", strings.Repeat("x", 256<<10+1), nil},
	} {
		got, err := playlist(strings.NewReader(tt.data), base, tt.kind)
		if (err != nil) != (tt.want == nil) || !slices.Equal(got, tt.want) {
			t.Errorf("%s: %v, %v, want %v", tt.kind, got, err, tt.want)
		}
	}
}

func TestReconnect(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	var requests, titles, tracks []string
	retries := 0
	client := &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		if r.Header.Get("Icy-MetaData") != "1" {
			t.Error("missing ICY request")
		}
		requests = append(requests, r.URL.Path)
		switch r.URL.Path {
		case "/list":
			return response(r, 200, "audio/x-scpls; charset=utf-8", "File1=one\nFile2=two"), nil
		case "/one", "/two":
			resp := response(r, 200, "audio/mpeg", "ab"+metadata("StreamTitle='Track';")+"cd")
			resp.Header.Set("icy-metaint", "2")
			resp.Header.Set("icy-name", "FM")
			return resp, nil
		default:
			t.Fatalf("unexpected URL %s", r.URL)
			return nil, nil
		}
	})}
	err := listen(ctx, client, "https://example.org/list", Handler{
		Play: func(name string, r io.Reader) error {
			data, err := io.ReadAll(r)
			tracks = append(tracks, name+" "+string(data))
			if len(tracks) == 2 {
				cancel()
			}
			return err
		},
		Retry: func(err error) { retries++ },
		Title: func(s string) { titles = append(titles, s) },
	}, time.Millisecond)
	if !errors.Is(err, context.Canceled) || retries != 1 ||
		!slices.Equal(requests, []string{"/list", "/one", "/list", "/two"}) ||
		!slices.Equal(tracks, []string{"FM abcd", "FM abcd"}) || !slices.Equal(titles, []string{"Track"}) {
		t.Fatalf("requests %v, tracks %v, titles %v, retries %d, err %v", requests, tracks, titles, retries, err)
	}
}

func TestRetryAndCancel(t *testing.T) {
	for _, code := range []int{404, 429, 503} {
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		client := &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
			return response(r, code, "", ""), nil
		})}
		err := listen(ctx, client, "https://example.org/live", Handler{
			Play:  func(string, io.Reader) error { t.Fatal("unexpected playback"); return nil },
			Retry: func(error) { cancel() },
		}, time.Hour)
		cancel()
		if err == nil || errors.Is(err, context.Canceled) != (code != 404) {
			t.Errorf("HTTP %d: %v", code, err)
		}
	}
}

func TestLegacyShoutcast(t *testing.T) {
	for _, prefix := range []string{"ICY", "HTTP/1.1"} {
		a, b := net.Pipe()
		go func() {
			defer b.Close()
			fmt.Fprintf(b, "%s 200 OK\r\nicy-name: Station\r\nContent-Length: 5\r\n\r\naudio", prefix)
		}()
		r, err := http.ReadResponse(bufio.NewReader(&streamConn{Conn: a}), nil)
		if err != nil {
			t.Fatal(err)
		}
		got, err := io.ReadAll(r.Body)
		r.Body.Close()
		a.Close()
		if err != nil || string(got) != "audio" || r.Header.Get("Icy-Name") != "Station" {
			t.Fatalf("%s: %q, %v", prefix, got, err)
		}
	}
}

func TestCatalogFallback(t *testing.T) {
	client := &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		switch r.URL.Host {
		case "somafm.com":
			return response(r, 503, "text/html", "unavailable"), nil
		case "api.somafm.com":
			return response(r, 200, "application/json", `{"channels":[{"id":"x","title":"FM","playlists":[{"format":"mp3","quality":"highest","url":"x.pls"}]}]}`), nil
		default:
			t.Fatalf("unexpected host %q", r.URL.Host)
			return nil, nil
		}
	})}
	got, err := catalog(t.Context(), client)
	if err != nil || len(got) != 1 || got[0].URL != "https://api.somafm.com/x.pls" {
		t.Fatal(got, err)
	}
}

type pipeDialer struct{ conn net.Conn }

func (d pipeDialer) DialContext(context.Context, string, string) (net.Conn, error) {
	return d.conn, nil
}

func TestHTTPTransportAndICY(t *testing.T) {
	a, b := net.Pipe()
	defer a.Close()
	defer b.Close()
	client := streamClient()
	client.Transport.(*http.Transport).DialContext = streamDial(pipeDialer{a})
	sent := make(chan error, 1)
	go func() {
		defer b.Close()
		req, err := http.ReadRequest(bufio.NewReader(b))
		if err == nil && (req.Header.Get("icy-metadata") != "1" || req.URL.Path != "/fm") {
			err = errors.New("missing stream path or ICY header")
		}
		if err == nil {
			_, err = fmt.Fprintf(b, "ICY 200 OK\r\nicy-metaint: 3\r\nicy-name: FM\r\nContent-Type: audio/mpeg\r\n\r\nabc%sde", metadata("StreamTitle='Song';"))
		}
		sent <- err
	}()
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	var title, station, data string
	retry, err := playOnce(ctx, client, "http://radio.test/fm", Handler{
		Title: func(v string) { title = v },
		Play: func(name string, r io.Reader) error {
			b, e := io.ReadAll(r)
			station, data = name, string(b)
			return e
		},
	}, 0)
	if !retry || !errors.Is(err, io.EOF) || title != "Song" || data != "abcde" || station != "FM" {
		t.Fatalf("retry %v, error %v, station %q, title %q, audio %q", retry, err, station, title, data)
	}
	if err := <-sent; err != nil {
		t.Fatal(err)
	}
}
