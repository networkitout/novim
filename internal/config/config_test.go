package config

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func write(t *testing.T, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestDefault(t *testing.T) {
	want := Config{LineNumbers: true, SoftWrap: true, ShowWhitespace: false, TabWidth: 4, UseSpaces: true}
	if got := Default(); !reflect.DeepEqual(got, want) {
		t.Errorf("Default() = %+v", got)
	}
}

func TestLoadMissingIsDefault(t *testing.T) {
	c, err := Load(filepath.Join(t.TempDir(), "nope", "config.toml"))
	if err != nil || !reflect.DeepEqual(c, Default()) {
		t.Errorf("got %+v, %v", c, err)
	}
}

func TestLoadMalformed(t *testing.T) {
	for _, src := range []string{"line_numbers = maybe\n", "tab_width = \"wide\"\n", "[[[\n"} {
		c, err := Load(write(t, src))
		if err == nil {
			t.Errorf("%q: no error", src)
		}
		if !reflect.DeepEqual(c, Default()) {
			t.Errorf("%q: got %+v, want Default()", src, c)
		}
	}
}

func TestLoadPartial(t *testing.T) {
	c, err := Load(write(t, "soft_wrap = false\n"))
	if err != nil {
		t.Fatal(err)
	}
	want := Default()
	want.SoftWrap = false
	if !reflect.DeepEqual(c, want) {
		t.Errorf("got %+v", c)
	}
}

func TestLoadUnknownKeysIgnored(t *testing.T) {
	c, err := Load(write(t, "theme = \"x\"\ntab_width = 8\n[extra]\na = 1\n"))
	if err != nil {
		t.Fatal(err)
	}
	if c.TabWidth != 8 {
		t.Errorf("tab width %d", c.TabWidth)
	}
}

func TestTabWidthClamp(t *testing.T) {
	for _, src := range []string{"tab_width = 0\n", "tab_width = 99\n", "tab_width = -3\n"} {
		c, err := Load(write(t, src))
		if err != nil || c.TabWidth != 4 {
			t.Errorf("%q: %d, %v", src, c.TabWidth, err)
		}
	}
	for _, src := range []string{"tab_width = 1\n", "tab_width = 16\n"} {
		c, _ := Load(write(t, src))
		if c.TabWidth == 4 {
			t.Errorf("%q wrongly clamped", src)
		}
	}
}

func TestSaveLoadRoundTrip(t *testing.T) {
	p := filepath.Join(t.TempDir(), "sub", "dir", "config.toml")
	c := Config{
		LineNumbers: false, SoftWrap: false, ShowWhitespace: true, TabWidth: 2, UseSpaces: false,
		Keys: map[string][]string{"file.save": {"Ctrl+S", "F2"}, "search.replace": {"Alt+R"}},
	}
	if err := Save(p, c); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(filepath.Dir(p)); err != nil || fi.Mode().Perm() != 0o755 {
		t.Errorf("dir: %v %v", fi, err)
	}
	got, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, c) {
		t.Errorf("got %+v\nwant %+v", got, c)
	}
}

func TestSaveDefaultRoundTrip(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.toml")
	if err := Save(p, Default()); err != nil {
		t.Fatal(err)
	}
	got, err := Load(p)
	if err != nil || !reflect.DeepEqual(got, Default()) {
		t.Errorf("got %+v, %v", got, err)
	}
}

func TestUpdateChangesOnlyTheGivenField(t *testing.T) {
	p := write(t, "tab_width = 99\nuse_spaces = false\n\n[keys]\n\"file.save\" = [\"F2\"]\n")
	if err := Update(p, func(c *Config) { c.SoftWrap = false }); err != nil {
		t.Fatal(err)
	}
	got, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	want := Default()
	want.SoftWrap, want.UseSpaces = false, false
	want.Keys = map[string][]string{"file.save": {"F2"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
	data, _ := os.ReadFile(p)
	if !bytes.Contains(data, []byte("tab_width = 99")) { // kept as written, not reset
		t.Errorf("file = %q", data)
	}
}

func TestUpdateCreatesMissingFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "sub", "config.toml")
	if err := Update(p, func(c *Config) { c.LineNumbers = false }); err != nil {
		t.Fatal(err)
	}
	got, err := Load(p)
	want := Default()
	want.LineNumbers = false
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, %v", got, err)
	}
}

func TestUpdateNeverWritesUnloadableFile(t *testing.T) {
	const src = "line_numbers = maybe\n"
	p := write(t, src)
	called := false
	err := Update(p, func(c *Config) { called = true })
	if !errors.Is(err, ErrLoad) || called {
		t.Errorf("err = %v, set called %v", err, called)
	}
	if data, _ := os.ReadFile(p); string(data) != src {
		t.Errorf("file = %q", data)
	}
}

func TestPathXDG(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", "/x")
	if got := Path(); got != "/x/novim/config.toml" {
		t.Errorf("Path() = %q", got)
	}
}

func TestPathHomeFallback(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	for _, v := range []string{"", "unset"} {
		if v == "" {
			t.Setenv("XDG_CONFIG_HOME", "")
		} else {
			os.Unsetenv("XDG_CONFIG_HOME")
		}
		want := filepath.Join(home, ".config", "novim", "config.toml")
		if got := Path(); got != want {
			t.Errorf("%q: Path() = %q, want %q", v, got, want)
		}
	}
}
