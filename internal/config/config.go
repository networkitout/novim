// Package config loads and saves the user's optional config.toml.
package config

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/BurntSushi/toml"

	"novim/internal/fileio"
)

// Config holds the user's settings. Keys maps command names to key names.
type Config struct {
	LineNumbers    bool                `toml:"line_numbers"`
	SoftWrap       bool                `toml:"soft_wrap"`
	ShowWhitespace bool                `toml:"show_whitespace"`
	TabWidth       int                 `toml:"tab_width"`
	UseSpaces      bool                `toml:"use_spaces"`
	Keys           map[string][]string `toml:"keys"`
}

// Default returns the built-in settings.
func Default() Config {
	return Config{LineNumbers: true, SoftWrap: true, TabWidth: 4, UseSpaces: true}
}

// Path returns $XDG_CONFIG_HOME/novim/config.toml, else
// ~/.config/novim/config.toml.
func Path() string {
	if x := os.Getenv("XDG_CONFIG_HOME"); x != "" {
		return filepath.Join(x, "novim", "config.toml")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		home = "."
	}
	return filepath.Join(home, ".config", "novim", "config.toml")
}

// Load reads path onto Default(), so absent keys keep their defaults.
// A missing file yields Default(), nil; a syntax or type error yields
// Default() and the error. Unknown keys are ignored. A tab_width outside
// 1..16 becomes 4.
func Load(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return Default(), nil
		}
		return Default(), err
	}
	c := Default()
	if _, err := toml.Decode(string(data), &c); err != nil {
		return Default(), err
	}
	if c.TabWidth < 1 || c.TabWidth > 16 {
		c.TabWidth = 4
	}
	return c, nil
}

// Save writes c to path atomically, creating the directory first.
func Save(path string, c Config) error {
	var buf bytes.Buffer
	if err := toml.NewEncoder(&buf).Encode(c); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	_, _, err := fileio.Save(path, buf.String())
	return err
}
