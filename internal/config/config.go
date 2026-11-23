// Package config loads and saves the user's optional config.toml.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/BurntSushi/toml"

	"github.com/networkitout/novim/internal/fileio"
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
	c, err := read(path)
	if err != nil {
		return Default(), err
	}
	if c.TabWidth < 1 || c.TabWidth > 16 {
		c.TabWidth = 4
	}
	return c, nil
}

// read decodes path onto Default(), keeping values as written. A missing
// file yields Default(), nil.
func read(path string) (Config, error) {
	c := Default()
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return c, nil
		}
		return c, err
	}
	_, err = toml.Decode(string(data), &c)
	return c, err
}

// ErrLoad marks an Update that wrote nothing because the file could not be
// read or parsed.
var ErrLoad = errors.New("cannot load config file")

// Update reads path as it is now, applies set and saves the result, so
// that only what set changes differs from the file (values are kept as
// written, an out-of-range tab_width included). A missing file starts from
// Default() and is created. When the file cannot be read or parsed nothing
// is written and the error wraps ErrLoad.
func Update(path string, set func(*Config)) error {
	c, err := read(path)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrLoad, err)
	}
	set(&c)
	return Save(path, c)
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
