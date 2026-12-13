// Package radio discovers SomaFM stations and delivers ICY-free MP3 streams.
package radio

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Station.URL is a playlist or stream URL. ID is stable across title changes.
type Station struct {
	ID, Name, Description, Genre, URL string
}

// SomaFM returns channels with MP3 playlists in the broadcaster's order.
func SomaFM(ctx context.Context) ([]Station, error) {
	return catalog(ctx, http.DefaultClient)
}

func catalog(ctx context.Context, client *http.Client) ([]Station, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	// SomaFM also publishes the list on its API host. Reserve part of
	// the time budget for that host if the website is unavailable.
	first, stop := context.WithTimeout(ctx, 8*time.Second)
	list, err := stations(first, client, "https://somafm.com/channels.json")
	stop()
	if err == nil || ctx.Err() != nil {
		return list, err
	}
	return stations(ctx, client, "https://api.somafm.com/channels.json")
}

func stations(ctx context.Context, client *http.Client, address string) ([]Station, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("SomaFM: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("SomaFM: HTTP %d", resp.StatusCode)
	}
	var list struct {
		Channels []struct {
			ID, Title, Description, Genre string
			Playlists                     []struct{ Format, Quality, URL string }
		}
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&list); err != nil {
		return nil, fmt.Errorf("SomaFM channels: %w", err)
	}

	quality := map[string]int{"highest": 5, "high": 4, "fast": 4, "medium": 3, "low": 2, "slow": 1}
	var result []Station
	for _, c := range list.Channels {
		s := Station{ID: clean(c.ID), Name: clean(c.Title), Description: clean(c.Description), Genre: clean(c.Genre)}
		best := -1
		for _, p := range c.Playlists {
			if !strings.EqualFold(p.Format, "mp3") {
				continue
			}
			u, err := resp.Request.URL.Parse(strings.TrimSpace(p.URL))
			if err != nil || strings.TrimSpace(p.URL) == "" || !validURL(u) {
				continue
			}
			if q := quality[strings.ToLower(p.Quality)]; q > best {
				s.URL, best = u.String(), q
			}
		}
		if s.ID != "" && s.Name != "" && s.URL != "" {
			result = append(result, s)
		}
	}
	if len(result) == 0 {
		return nil, errors.New("SomaFM: no MP3 stations found")
	}
	return result, nil
}

// ValidateURL rejects non-HTTP sources before replacing a playing track.
func ValidateURL(address string) error {
	u, err := url.Parse(address)
	if err != nil || !validURL(u) {
		return errors.New("radio: expected an HTTP or HTTPS URL")
	}
	return nil
}

func validURL(u *url.URL) bool {
	return (u.Scheme == "https" || u.Scheme == "http") && u.Hostname() != ""
}
