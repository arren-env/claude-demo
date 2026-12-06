package ui

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// Config is what the launcher remembers between runs, saved as JSON in
// the user's config folder (macOS: ~/Library/Application Support/gift16).
type Config struct {
	Name      string         `json:"name"`
	SkipIntro bool           `json:"skip_intro"`
	LastGame  string         `json:"last_game"`
	Best      map[string]int `json:"best"` // program name → best score
}

// DefaultConfigPath is where the launcher keeps its settings.
func DefaultConfigPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = os.TempDir()
	}
	return filepath.Join(dir, "gift16", "config.json")
}

// loadConfig never fails: a missing or broken file just means a first run.
func loadConfig(path string) Config {
	var c Config
	if b, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(b, &c)
	}
	if c.Best == nil {
		c.Best = map[string]int{}
	}
	return c
}

// save writes the config; errors are ignored so a read-only home folder
// never stops anyone from playing.
func (c Config) save(path string) {
	if path == "" {
		return
	}
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return
	}
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	_ = os.WriteFile(path, b, 0o644)
}
