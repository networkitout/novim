package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadConfigReportsBadFile(t *testing.T) {
	dir := t.TempDir()
	bad := filepath.Join(dir, "bad.toml")
	good := filepath.Join(dir, "good.toml")
	if err := os.WriteFile(bad, []byte("line_numbers = maybe\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(good, []byte("line_numbers = false\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		path     string
		readOnly bool
	}{
		{bad, true},
		{good, false},
		{filepath.Join(dir, "missing.toml"), false},
	}
	for _, c := range cases {
		_, _, problems, readOnly := loadConfig(c.path)
		if readOnly != c.readOnly {
			t.Errorf("%s: readOnly = %v, want %v", filepath.Base(c.path), readOnly, c.readOnly)
		}
		if c.readOnly && len(problems) == 0 {
			t.Errorf("%s: no problem reported", filepath.Base(c.path))
		}
	}
}
