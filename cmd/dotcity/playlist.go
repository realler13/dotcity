package main

import (
	"fmt"
	"path/filepath"
	"strings"

	"dotcity/internal/ui"
)

// resolveLaunchSources resolves explicit CLI flags (--folder, --playlist, --url)
// and positional arguments into either a direct stream URL or an ordered TrackItem queue,
// plus an optional RecentItem to persist.
func resolveLaunchSources(folderFlag, playlistFlag, urlFlag string, args []string) (tracks []ui.TrackItem, initialURL string, recent *ui.RecentItem, err error) {
	var sources []string

	if urlFlag != "" {
		if !ui.IsStreamURL(urlFlag) {
			return nil, "", nil, fmt.Errorf("--url expects an http:// or https:// stream URL, got %q", urlFlag)
		}
		sources = append(sources, urlFlag)
		label := ui.NewStreamTrack(urlFlag, "").Title
		recent = &ui.RecentItem{Kind: "url", Path: strings.TrimSpace(urlFlag), Label: label}
	}

	if folderFlag != "" {
		abs, absErr := filepath.Abs(folderFlag)
		if absErr != nil {
			abs = filepath.Clean(folderFlag)
		}
		folderTracks, fErr := ui.CollectFolder(abs)
		if fErr != nil {
			return nil, "", nil, fErr
		}
		tracks = append(tracks, folderTracks...)
		recent = &ui.RecentItem{Kind: "folder", Path: abs, Label: filepath.Base(abs)}
	}

	if playlistFlag != "" {
		if ui.IsStreamURL(playlistFlag) {
			sources = append(sources, playlistFlag)
			label := ui.NewStreamTrack(playlistFlag, "").Title
			recent = &ui.RecentItem{Kind: "url", Path: strings.TrimSpace(playlistFlag), Label: label}
		} else {
			abs, absErr := filepath.Abs(playlistFlag)
			if absErr != nil {
				abs = filepath.Clean(playlistFlag)
			}
			plTracks, pErr := ui.ParseLocalPlaylist(abs)
			if pErr != nil {
				return nil, "", nil, pErr
			}
			tracks = append(tracks, plTracks...)
			recent = &ui.RecentItem{Kind: "playlist", Path: abs, Label: filepath.Base(abs)}
		}
	}

	if len(args) > 0 {
		// Record single positional folder/playlist/URL in Recent automatically.
		if len(args) == 1 && recent == nil {
			a := args[0]
			if ui.IsStreamURL(a) {
				label := ui.NewStreamTrack(a, "").Title
				recent = &ui.RecentItem{Kind: "url", Path: strings.TrimSpace(a), Label: label}
			} else if ui.IsPlaylistFile(a) {
				abs, _ := filepath.Abs(a)
				recent = &ui.RecentItem{Kind: "playlist", Path: abs, Label: filepath.Base(abs)}
			} else {
				abs, _ := filepath.Abs(a)
				if _, fErr := ui.CollectFolder(abs); fErr == nil {
					recent = &ui.RecentItem{Kind: "folder", Path: abs, Label: filepath.Base(abs)}
				}
			}
		}
		sources = append(sources, args...)
	}

	// Single stream URL with no local tracks uses direct radio stream mode.
	if len(tracks) == 0 && len(sources) == 1 && ui.IsStreamURL(sources[0]) {
		return nil, strings.TrimSpace(sources[0]), recent, nil
	}

	if len(sources) > 0 {
		extra, cErr := ui.CollectSources(sources)
		if cErr != nil {
			return nil, "", nil, cErr
		}
		tracks = append(tracks, extra...)
	}
	return tracks, "", recent, nil
}
