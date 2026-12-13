package radio

import (
	"errors"
	"io"
	"net/url"
	"path"
	"sort"
	"strconv"
	"strings"
)

func playlistType(u *url.URL, mime string) string {
	switch mime {
	case "audio/x-scpls", "application/pls+xml", "application/x-scpls":
		return "pls"
	case "audio/mpegurl", "audio/x-mpegurl", "application/x-mpegurl", "application/vnd.apple.mpegurl":
		return "m3u"
	}
	switch strings.ToLower(path.Ext(u.Path)) {
	case ".pls":
		return "pls"
	case ".m3u", ".m3u8":
		return "m3u"
	}
	return ""
}

// Playlists describe alternative live servers. Resolve relative references
// against the final URL after redirects, never against the local filesystem.
func playlist(r io.Reader, base *url.URL, kind string) ([]string, error) {
	const limit = 256 << 10
	b, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, err
	}
	if len(b) > limit {
		return nil, errors.New("radio: playlist too large")
	}
	type entry struct {
		order int
		url   string
	}
	var entries []entry
	lines := strings.Split(strings.TrimPrefix(string(b), "\uFEFF"), "\n")
	for i, raw := range lines {
		line := strings.TrimSpace(raw)
		if strings.HasPrefix(line, "#EXT-X-") {
			return nil, errors.New("radio: HLS playlists are unsupported")
		}
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		order := i
		if kind == "pls" {
			key, val, ok := strings.Cut(line, "=")
			key = strings.ToLower(strings.TrimSpace(key))
			if !ok || !strings.HasPrefix(key, "file") {
				continue
			}
			order, err = strconv.Atoi(key[4:])
			if err != nil || order < 1 {
				continue
			}
			line = strings.TrimSpace(val)
		}
		ref, err := url.Parse(line)
		if err != nil || line == "" || strings.ContainsAny(line, " \t") {
			continue
		}
		u := base.ResolveReference(ref)
		if validURL(u) {
			entries = append(entries, entry{order, u.String()})
		}
	}
	if len(entries) == 0 {
		return nil, errors.New("radio: no playable playlist entries")
	}
	sort.SliceStable(entries, func(i, j int) bool { return entries[i].order < entries[j].order })
	urls := make([]string, len(entries))
	for i, e := range entries {
		urls[i] = e.url
	}
	return urls, nil
}
