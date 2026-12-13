package ui

import (
	"bufio"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

var supportedAudioExts = map[string]bool{
	".mp3":  true,
	".flac": true,
	".ogg":  true,
	".wav":  true,
}

var supportedPlaylistExts = map[string]bool{
	".m3u":  true,
	".m3u8": true,
	".pls":  true,
}

// IsStreamURL reports whether s is an HTTP or HTTPS URL.
func IsStreamURL(s string) bool {
	low := strings.ToLower(strings.TrimSpace(s))
	return strings.HasPrefix(low, "http://") || strings.HasPrefix(low, "https://")
}

// IsAudioFile reports whether path has a supported audio extension.
func IsAudioFile(path string) bool {
	return supportedAudioExts[strings.ToLower(filepath.Ext(path))]
}

// IsPlaylistFile reports whether path has a supported local playlist extension.
func IsPlaylistFile(path string) bool {
	return supportedPlaylistExts[strings.ToLower(filepath.Ext(path))]
}

// NewStreamTrack creates a TrackItem representing an HTTP(S) stream URL.
func NewStreamTrack(rawURL, title string) TrackItem {
	t := CleanText(title)
	if t == "" {
		if u, err := url.Parse(rawURL); err == nil && u.Host != "" {
			p := strings.Trim(u.Path, "/")
			if p != "" {
				t = CleanText(u.Host + "/" + filepath.Base(p))
			} else {
				t = CleanText(u.Host)
			}
		} else {
			t = CleanText(rawURL)
		}
	}
	return TrackItem{
		Path:     strings.TrimSpace(rawURL),
		Title:    t,
		Ext:      "URL",
		IsStream: true,
	}
}

// ParseLocalPlaylist reads a local .m3u, .m3u8, or .pls playlist whose entries
// may be local audio paths (resolved relative to the playlist file) or HTTP(S) URLs, mixed.
func ParseLocalPlaylist(playlistPath string) ([]TrackItem, error) {
	absPl, err := filepath.Abs(playlistPath)
	if err != nil {
		absPl = filepath.Clean(playlistPath)
	}
	f, err := os.Open(absPl)
	if err != nil {
		return nil, fmt.Errorf("open playlist %q: %w", playlistPath, err)
	}
	defer f.Close()

	baseDir := filepath.Dir(absPl)
	ext := strings.ToLower(filepath.Ext(absPl))

	var tracks []TrackItem
	if ext == ".pls" {
		tracks, err = parsePLS(f, baseDir)
	} else {
		tracks, err = parseM3U(f, baseDir)
	}
	if err != nil {
		return nil, err
	}
	if len(tracks) == 0 {
		return nil, fmt.Errorf("playlist %q contains no playable local files or stream URLs", filepath.Base(playlistPath))
	}
	return tracks, nil
}

func parseM3U(f *os.File, baseDir string) ([]TrackItem, error) {
	var tracks []TrackItem
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 16*1024), 1024*1024)

	pendingTitle := ""
	firstLine := true
	for scanner.Scan() {
		line := scanner.Text()
		if firstLine {
			line = strings.TrimPrefix(line, "\ufeff")
			firstLine = false
		}
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "#") {
			if strings.HasPrefix(strings.ToUpper(line), "#EXTINF:") {
				if idx := strings.IndexByte(line, ','); idx >= 0 {
					pendingTitle = strings.TrimSpace(line[idx+1:])
				}
			}
			continue
		}
		if item, ok := resolvePlaylistEntry(line, pendingTitle, baseDir); ok {
			tracks = append(tracks, item)
		}
		pendingTitle = ""
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return tracks, nil
}

func parsePLS(f *os.File, baseDir string) ([]TrackItem, error) {
	files := make(map[int]string)
	titles := make(map[int]string)

	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 16*1024), 1024*1024)
	firstLine := true
	for scanner.Scan() {
		line := scanner.Text()
		if firstLine {
			line = strings.TrimPrefix(line, "\ufeff")
			firstLine = false
		}
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") || strings.HasPrefix(line, "[") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.ToLower(strings.TrimSpace(k))
		v = strings.TrimSpace(v)
		if strings.HasPrefix(k, "file") {
			if n, err := strconv.Atoi(strings.TrimPrefix(k, "file")); err == nil && n > 0 {
				files[n] = v
			}
		} else if strings.HasPrefix(k, "title") {
			if n, err := strconv.Atoi(strings.TrimPrefix(k, "title")); err == nil && n > 0 {
				titles[n] = v
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}

	keys := make([]int, 0, len(files))
	for k := range files {
		keys = append(keys, k)
	}
	sort.Ints(keys)

	var tracks []TrackItem
	for _, k := range keys {
		if item, ok := resolvePlaylistEntry(files[k], titles[k], baseDir); ok {
			tracks = append(tracks, item)
		}
	}
	return tracks, nil
}

func resolvePlaylistEntry(raw, title, baseDir string) (TrackItem, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return TrackItem{}, false
	}
	if IsStreamURL(raw) {
		return NewStreamTrack(raw, title), true
	}

	localPath := raw
	if strings.HasPrefix(strings.ToLower(raw), "file://") {
		if u, err := url.Parse(raw); err == nil {
			if decoded, err := url.PathUnescape(u.Path); err == nil && decoded != "" {
				localPath = decoded
			}
		}
	} else {
		// Normalize Windows-style relative separators in playlists created on other OSes.
		localPath = strings.ReplaceAll(localPath, "\\", string(filepath.Separator))
		if !filepath.IsAbs(localPath) {
			localPath = filepath.Join(baseDir, localPath)
		}
	}
	localPath = filepath.Clean(localPath)

	info, err := os.Stat(localPath)
	if err != nil || info.IsDir() || !IsAudioFile(localPath) {
		return TrackItem{}, false
	}
	item := NewTrackItem(localPath)
	if clean := CleanText(title); clean != "" {
		item.Title = clean
	}
	return item, true
}

// CollectFolder walks a directory recursively (ignoring symlinked directories)
// and returns naturally sorted supported audio TrackItems.
func CollectFolder(dir string) ([]TrackItem, error) {
	absDir, err := filepath.Abs(dir)
	if err != nil {
		absDir = filepath.Clean(dir)
	}
	info, err := os.Stat(absDir)
	if err != nil {
		return nil, fmt.Errorf("cannot open folder %q: %w", dir, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%q is not a folder", dir)
	}

	var paths []string
	err = filepath.WalkDir(absDir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			if targetInfo, statErr := os.Stat(path); statErr == nil && targetInfo.IsDir() {
				return filepath.SkipDir
			}
		}
		if d.IsDir() {
			return nil
		}
		if IsAudioFile(path) {
			paths = append(paths, path)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(paths, func(i, j int) bool {
		return NaturalLess(paths[i], paths[j])
	})
	tracks := make([]TrackItem, 0, len(paths))
	for _, p := range paths {
		tracks = append(tracks, NewTrackItem(p))
	}
	if len(tracks) == 0 {
		return nil, fmt.Errorf("no supported audio files in %q (mp3, flac, ogg, wav)", filepath.Base(absDir))
	}
	return tracks, nil
}

// CollectSources resolves a mix of local folders, audio files, local playlists (.m3u/.m3u8/.pls),
// and HTTP(S) URLs into a deduplicated ordered queue.
func CollectSources(args []string) ([]TrackItem, error) {
	seen := make(map[string]struct{})
	var tracks []TrackItem

	add := func(item TrackItem) {
		key := item.Path
		if !item.IsStream {
			if abs, err := filepath.Abs(item.Path); err == nil {
				key = abs
				item.Path = abs
			}
		}
		if _, ok := seen[key]; ok {
			return
		}
		seen[key] = struct{}{}
		tracks = append(tracks, item)
	}

	for _, arg := range args {
		if IsStreamURL(arg) {
			add(NewStreamTrack(arg, ""))
			continue
		}
		info, err := os.Stat(arg)
		if err != nil {
			return nil, fmt.Errorf("cannot open %q: %w", arg, err)
		}
		if info.IsDir() {
			folderTracks, err := CollectFolder(arg)
			if err != nil {
				return nil, err
			}
			for _, t := range folderTracks {
				add(t)
			}
			continue
		}
		if IsPlaylistFile(arg) {
			plTracks, err := ParseLocalPlaylist(arg)
			if err != nil {
				return nil, err
			}
			for _, t := range plTracks {
				add(t)
			}
			continue
		}
		if IsAudioFile(arg) {
			add(NewTrackItem(arg))
			continue
		}
		return nil, fmt.Errorf("unsupported file %q (supported: mp3, flac, ogg, wav, m3u, m3u8, pls)", arg)
	}

	if len(tracks) == 0 {
		return nil, fmt.Errorf("no playable audio files, playlists, or URLs found")
	}
	return tracks, nil
}

// BrowserEntryKind distinguishes entries in the in-app folder browser.
type BrowserEntryKind int

const (
	EntryPlayFolder BrowserEntryKind = iota // Top action: play all audio in current folder
	EntryDir                                // Subdirectory
	EntryPlaylist                           // .m3u / .m3u8 / .pls file
	EntryAudio                              // .mp3 / .flac / .ogg / .wav file
)

// BrowserEntry is one row in the Library folder browser.
type BrowserEntry struct {
	Kind        BrowserEntryKind
	Name        string
	Path        string
	TrackCount  int  // For EntryPlayFolder or leaf folders
	HasSubdirs  bool // For EntryDir: whether it contains nested folders
}

// ReadFolderEntries lists visible directories, playlists, and audio files in dir.
// Hidden dotfiles/folders (starting with '.') are skipped to keep browsing clean.
func ReadFolderEntries(dir string) ([]BrowserEntry, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}

	var dirs, playlists, audios []BrowserEntry
	for _, de := range entries {
		name := de.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		full := filepath.Join(dir, name)
		isDir := de.IsDir()
		if de.Type()&os.ModeSymlink != 0 {
			if info, statErr := os.Stat(full); statErr == nil {
				isDir = info.IsDir()
			}
		}
		switch {
		case isDir:
			hasSub, trackCnt := peekDir(full)
			dirs = append(dirs, BrowserEntry{
				Kind:       EntryDir,
				Name:       name,
				Path:       full,
				TrackCount: trackCnt,
				HasSubdirs: hasSub,
			})
		case IsPlaylistFile(name):
			playlists = append(playlists, BrowserEntry{
				Kind: EntryPlaylist,
				Name: name,
				Path: full,
			})
		case IsAudioFile(name):
			audios = append(audios, BrowserEntry{
				Kind: EntryAudio,
				Name: name,
				Path: full,
			})
		}
	}

	sort.Slice(dirs, func(i, j int) bool { return NaturalLess(dirs[i].Name, dirs[j].Name) })
	sort.Slice(playlists, func(i, j int) bool { return NaturalLess(playlists[i].Name, playlists[j].Name) })
	sort.Slice(audios, func(i, j int) bool { return NaturalLess(audios[i].Name, audios[j].Name) })

	var out []BrowserEntry
	if len(audios) > 0 {
		out = append(out, BrowserEntry{
			Kind:       EntryPlayFolder,
			Name:       "Play this folder",
			Path:       dir,
			TrackCount: len(audios),
		})
	} else {
		// If subfolders contain tracks, still offer playing the whole folder tree.
		totalChildTracks := 0
		for _, d := range dirs {
			totalChildTracks += d.TrackCount
		}
		if totalChildTracks > 0 {
			out = append(out, BrowserEntry{
				Kind:       EntryPlayFolder,
				Name:       "Play this folder (recursive)",
				Path:       dir,
				TrackCount: totalChildTracks,
			})
		}
	}
	out = append(out, dirs...)
	out = append(out, playlists...)
	out = append(out, audios...)
	return out, nil
}

// peekDir checks direct children of dir (fast, non-recursive) to tell if it is a
// leaf album folder (audio files, no subdirs) vs a container folder.
func peekDir(dir string) (hasSubdirs bool, directAudio int) {
	items, err := os.ReadDir(dir)
	if err != nil {
		return false, 0
	}
	for _, it := range items {
		name := it.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		if it.IsDir() {
			hasSubdirs = true
		} else if IsAudioFile(name) {
			directAudio++
		}
	}
	return hasSubdirs, directAudio
}

// PlaylistEntry describes a discovered local playlist in the Library Playlists tab.
type PlaylistEntry struct {
	Name string
	Path string
	Dir  string
}

// ScanLocalPlaylists finds .m3u/.m3u8/.pls files under rootDir (up to depth 3)
// plus any recent playlists from cfg.
func ScanLocalPlaylists(rootDir string, recent []RecentItem) []PlaylistEntry {
	seen := make(map[string]struct{})
	var out []PlaylistEntry

	add := func(p string) {
		abs, err := filepath.Abs(p)
		if err != nil {
			abs = filepath.Clean(p)
		}
		if _, dup := seen[abs]; dup {
			return
		}
		info, err := os.Stat(abs)
		if err != nil || info.IsDir() || !IsPlaylistFile(abs) {
			return
		}
		seen[abs] = struct{}{}
		out = append(out, PlaylistEntry{
			Name: filepath.Base(abs),
			Path: abs,
			Dir:  filepath.Base(filepath.Dir(abs)),
		})
	}

	for _, r := range recent {
		if r.Kind == "playlist" {
			add(r.Path)
		}
	}

	if rootDir != "" {
		baseDepth := strings.Count(filepath.Clean(rootDir), string(filepath.Separator))
		_ = filepath.WalkDir(rootDir, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if d.IsDir() {
				if path != rootDir && strings.HasPrefix(d.Name(), ".") {
					return filepath.SkipDir
				}
				depth := strings.Count(filepath.Clean(path), string(filepath.Separator)) - baseDepth
				if depth > 3 {
					return filepath.SkipDir
				}
				return nil
			}
			if IsPlaylistFile(d.Name()) {
				add(path)
			}
			return nil
		})
	}

	sort.Slice(out, func(i, j int) bool { return NaturalLess(out[i].Name, out[j].Name) })
	return out
}

// ShortenHome replaces the user's home directory prefix with "~" for compact display.
func ShortenHome(p string) string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return p
	}
	clean := filepath.Clean(p)
	if clean == home {
		return "~"
	}
	if strings.HasPrefix(clean, home+string(filepath.Separator)) {
		return "~" + clean[len(home):]
	}
	return clean
}

// NaturalLess compares strings so "track 2.mp3" comes before "track 10.mp3".
func NaturalLess(a, b string) bool {
	ra, rb := []rune(strings.ToLower(a)), []rune(strings.ToLower(b))
	i, j := 0, 0
	for i < len(ra) && j < len(rb) {
		da, db := unicode.IsDigit(ra[i]), unicode.IsDigit(rb[j])
		if da && db {
			i0, j0 := i, j
			for i < len(ra) && unicode.IsDigit(ra[i]) {
				i++
			}
			for j < len(rb) && unicode.IsDigit(rb[j]) {
				j++
			}
			na, errA := strconv.ParseUint(string(ra[i0:i]), 10, 64)
			nb, errB := strconv.ParseUint(string(rb[j0:j]), 10, 64)
			if errA == nil && errB == nil && na != nb {
				return na < nb
			}
			if (i - i0) != (j - j0) {
				return (i - i0) < (j - j0)
			}
			continue
		}
		if ra[i] != rb[j] {
			return ra[i] < rb[j]
		}
		i++
		j++
	}
	return len(ra) < len(rb)
}
