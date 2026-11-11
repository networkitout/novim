package app

import (
	"path/filepath"
	"testing"
)

// roundTripContents are files with consistent line endings that saving,
// unmodified, must write back byte for byte.
var roundTripContents = []string{
	"",
	"\n",
	"\r\n",
	"a",
	"a\n",
	"a\n\n",
	"a\n\n\n",
	"\n\n",
	"\r\n\r\n",
	"a\r\n\r\n",
	"a\r\nb",
	"a\r\nb\r\n",
	"a\n   ",
	"a\n   \n",
	"\tx\n",
	"héllo wörld\n日本語\n👍🏽\n",
	"日本語\r\n\r\n",
}

func TestSaveRoundTrip(t *testing.T) {
	for _, content := range roundTripContents {
		a, _ := newTestApp(t, 80, 8)
		p := writeFile(t, "f.txt", content)
		mustOpen(t, a, p)
		if got := a.Active().Ed.Text(); got != content {
			t.Errorf("%q: Text() = %q", content, got)
		}
		press(a, "Ctrl+S")
		wantFile(t, p, content)
	}
}

func TestRecoveryRoundTrip(t *testing.T) {
	for _, content := range roundTripContents {
		a, _ := newTestApp(t, 80, 8)
		p := writeFile(t, "f.txt", "on disk\n")
		withRecovery(t, a, p, content)
		mustOpen(t, a, p)
		wantDialog(t, a, recoveryMessage+"f.txt.")
		press(a, "r")
		if got := a.Active().Ed.Text(); got != content {
			t.Errorf("%q: Text() after Recover = %q", content, got)
		}
		a.FlushRecovery()
		if got := recovered(t, a, p); got != content {
			t.Errorf("%q: recovery file rewritten as %q", content, got)
		}
		press(a, "Ctrl+S")
		wantFile(t, p, content)
	}
}

func TestStdinRoundTrip(t *testing.T) {
	for _, content := range roundTripContents {
		a, _ := newTestApp(t, 80, 8)
		a.OpenStdin([]byte(content))
		if got := a.Active().Ed.Text(); got != content {
			t.Errorf("%q: Text() = %q", content, got)
		}
	}
}

func TestLoneLineEndingSurvivesSaveAs(t *testing.T) {
	a, _ := newTestApp(t, 200, 8)
	p := writeFile(t, "f.txt", "\r\n")
	mustOpen(t, a, p)
	target := filepath.Join(t.TempDir(), "copy.txt")
	press(a, "Alt+S")
	replaceField(a, target)
	press(a, "Enter")
	wantFile(t, target, "\r\n")
}

func TestEmptiedFileSavesEmpty(t *testing.T) {
	a, _ := newTestApp(t, 80, 8)
	p := writeFile(t, "f.txt", "a\n")
	mustOpen(t, a, p)
	press(a, "Ctrl+A", "Delete", "Ctrl+S")
	wantFile(t, p, "")
	press(a, "Ctrl+N", "Alt+S")
	target := filepath.Join(t.TempDir(), "new.txt")
	replaceField(a, target)
	press(a, "Enter")
	wantFile(t, target, "")
}
