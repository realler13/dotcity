package ui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"

	"dotcity/internal/city"
)

const maxRecentItems = 20

// RecentItem records a recently opened folder, playlist, or custom stream URL.
type RecentItem struct {
	Kind  string `json:"kind"` // "folder", "playlist", "url"
	Path  string `json:"path"`
	Label string `json:"label"`
}

// Config holds persisted user preferences in ~/.config/dotcity/config.json.
type Config struct {
	Theme       city.ThemeID `json:"theme"`
	MusicFolder string       `json:"music_folder,omitempty"`
	Favourites  []string     `json:"favourites"`
	Recent      []RecentItem `json:"recent,omitempty"`
}

// ConfigPath returns the path to dotcity's config file.
func ConfigPath() string {
	dir := os.Getenv("XDG_CONFIG_HOME")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return ""
		}
		dir = filepath.Join(home, ".config")
	}
	return filepath.Join(dir, "dotcity", "config.json")
}

// DefaultMusicFolder returns the saved music folder if valid, else ~/Music if it
// exists, else $HOME. Second return value reports whether a dedicated music folder exists.
func (c Config) DefaultMusicFolder() (dir string, hasMusicDir bool) {
	if c.MusicFolder != "" {
		if info, err := os.Stat(c.MusicFolder); err == nil && info.IsDir() {
			return c.MusicFolder, true
		}
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ".", false
	}
	music := filepath.Join(home, "Music")
	if info, err := os.Stat(music); err == nil && info.IsDir() {
		return music, true
	}
	return home, false
}

// LoadConfig loads saved preferences or returns sensible defaults.
func LoadConfig(path string) Config {
	cfg := Config{
		Theme: city.ThemeDotfiles,
	}
	if path == "" {
		return cfg
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return cfg
	}
	var raw Config
	if err := json.Unmarshal(data, &raw); err != nil {
		return cfg
	}
	cfg.Theme = city.ParseTheme(string(raw.Theme))
	cfg.MusicFolder = raw.MusicFolder
	for _, id := range raw.Favourites {
		if id != "" && !slices.Contains(cfg.Favourites, id) {
			cfg.Favourites = append(cfg.Favourites, id)
		}
	}
	seenRecent := make(map[string]struct{}, len(raw.Recent))
	for _, rec := range raw.Recent {
		if rec.Path == "" || rec.Kind == "" {
			continue
		}
		key := rec.Kind + "\x00" + rec.Path
		if _, dup := seenRecent[key]; dup {
			continue
		}
		seenRecent[key] = struct{}{}
		if rec.Label == "" {
			rec.Label = filepath.Base(rec.Path)
		}
		cfg.Recent = append(cfg.Recent, rec)
		if len(cfg.Recent) >= maxRecentItems {
			break
		}
	}
	return cfg
}

// SaveConfig atomically writes the config file.
func SaveConfig(path string, cfg Config) error {
	if path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// IsFavourite checks whether an ID is starred.
func (c *Config) IsFavourite(id string) bool {
	return id != "" && slices.Contains(c.Favourites, id)
}

// ToggleFavourite adds or removes a station ID from favourites and returns the new state.
func (c *Config) ToggleFavourite(id string) bool {
	if id == "" {
		return false
	}
	for i, existing := range c.Favourites {
		if existing == id {
			c.Favourites = append(c.Favourites[:i], c.Favourites[i+1:]...)
			return false
		}
	}
	c.Favourites = append(c.Favourites, id)
	return true
}

// AddRecent records a folder, playlist, or stream URL at the top of Recent.
func (c *Config) AddRecent(kind, path, label string) {
	if kind == "" || path == "" {
		return
	}
	if label == "" {
		label = path
		if kind != "url" {
			label = filepath.Base(path)
		}
	}
	out := make([]RecentItem, 0, min(len(c.Recent)+1, maxRecentItems))
	out = append(out, RecentItem{Kind: kind, Path: path, Label: CleanText(label)})
	for _, r := range c.Recent {
		if r.Kind == kind && r.Path == path {
			continue
		}
		out = append(out, r)
		if len(out) >= maxRecentItems {
			break
		}
	}
	c.Recent = out
}
