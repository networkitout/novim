package clipboard

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"
)

type call struct {
	name  string
	args  []string
	stdin string
}

// fake returns a Clipboard writing OSC 52 to a buffer, with the given
// environment, every tool found, and Run recorded and answered by out/err.
func fake(env map[string]string, out string, err error) (*Clipboard, *bytes.Buffer, *[]call) {
	var tty bytes.Buffer
	var calls []call
	c := &Clipboard{
		TTY:      &tty,
		Getenv:   func(k string) string { return env[k] },
		LookPath: func(name string) (string, error) { return "/usr/bin/" + name, nil },
		Run: func(name string, args []string, stdin string) (string, error) {
			calls = append(calls, call{name, args, stdin})
			return out, err
		},
	}
	return c, &tty, &calls
}

func TestOSC52(t *testing.T) {
	if got := OSC52("hi"); got != "\x1b]52;c;aGk=\x07" {
		t.Errorf("OSC52 = %q", got)
	}
}

func TestCopyWritesOSC52AndInternal(t *testing.T) {
	c, tty, calls := fake(nil, "", nil)
	c.Copy("héllo")
	if got := tty.String(); got != OSC52("héllo") {
		t.Errorf("tty = %q", got)
	}
	if len(*calls) != 0 {
		t.Errorf("no display: Run called %v", *calls)
	}
	if got := c.Paste(); got != "héllo" {
		t.Errorf("Paste = %q", got)
	}
}

func TestCopySkipsOSC52WhenHuge(t *testing.T) {
	c, tty, _ := fake(nil, "", nil)
	huge := strings.Repeat("x", 100001)
	c.Copy(huge)
	if tty.Len() != 0 {
		t.Errorf("wrote %d bytes to the tty", tty.Len())
	}
	if got := c.Paste(); got != huge {
		t.Errorf("Paste returned %d bytes", len(got))
	}
	tty.Reset()
	limit := strings.Repeat("x", 100000)
	c.Copy(limit)
	if got := tty.String(); got != OSC52(limit) {
		t.Error("100000 bytes should still go to the tty")
	}
}

func TestCopyUsesWlCopy(t *testing.T) {
	c, _, calls := fake(map[string]string{"WAYLAND_DISPLAY": "wayland-0", "DISPLAY": ":0"}, "", nil)
	c.Copy("text")
	want := []call{{"wl-copy", nil, "text"}}
	if !callsEqual(*calls, want) {
		t.Errorf("calls = %v, want %v", *calls, want)
	}
}

func TestCopyUsesXclip(t *testing.T) {
	c, _, calls := fake(map[string]string{"DISPLAY": ":0"}, "", nil)
	c.Copy("text")
	want := []call{{"xclip", []string{"-selection", "clipboard"}, "text"}}
	if !callsEqual(*calls, want) {
		t.Errorf("calls = %v, want %v", *calls, want)
	}
}

func TestCopyFallsBackToXclipWithoutWlCopy(t *testing.T) {
	c, _, calls := fake(map[string]string{"WAYLAND_DISPLAY": "wayland-0", "DISPLAY": ":0"}, "", nil)
	c.LookPath = func(name string) (string, error) {
		if name == "xclip" {
			return "/usr/bin/xclip", nil
		}
		return "", errors.New("not found")
	}
	c.Copy("text")
	if len(*calls) != 1 || (*calls)[0].name != "xclip" {
		t.Errorf("calls = %v", *calls)
	}
}

func TestCopyIgnoresToolErrors(t *testing.T) {
	c, _, _ := fake(map[string]string{"DISPLAY": ":0"}, "", errors.New("boom"))
	c.Copy("kept")
	c.Run = func(string, []string, string) (string, error) { return "", errors.New("boom") }
	if got := c.Paste(); got != "kept" {
		t.Errorf("Paste = %q", got)
	}
}

func TestPastePrefersSystem(t *testing.T) {
	for _, tc := range []struct {
		env  map[string]string
		want call
	}{
		{map[string]string{"WAYLAND_DISPLAY": "w"}, call{"wl-paste", []string{"--no-newline"}, ""}},
		{map[string]string{"DISPLAY": ":0"}, call{"xclip", []string{"-selection", "clipboard", "-o"}, ""}},
	} {
		c, _, calls := fake(tc.env, "sys", nil)
		c.Copy("mine")
		*calls = nil
		if got := c.Paste(); got != "sys" {
			t.Errorf("%v: Paste = %q", tc.env, got)
		}
		if !callsEqual(*calls, []call{tc.want}) {
			t.Errorf("%v: calls = %v", tc.env, *calls)
		}
	}
}

func TestPasteFallsBack(t *testing.T) {
	c, _, _ := fake(map[string]string{"DISPLAY": ":0"}, "", errors.New("no clipboard"))
	c.Copy("mine")
	if got := c.Paste(); got != "mine" {
		t.Errorf("error: Paste = %q", got)
	}
	c, _, _ = fake(map[string]string{"DISPLAY": ":0"}, "", nil)
	c.Copy("mine")
	if got := c.Paste(); got != "mine" {
		t.Errorf("empty output: Paste = %q", got)
	}
	c, _, calls := fake(nil, "sys", nil)
	c.Copy("mine")
	if got := c.Paste(); got != "mine" || len(*calls) != 0 {
		t.Errorf("no display: Paste = %q, calls = %v", got, *calls)
	}
}

func TestZeroValueIsInternalOnly(t *testing.T) {
	var c Clipboard
	c.Copy("x")
	if got := c.Paste(); got != "x" {
		t.Errorf("Paste = %q", got)
	}
}

func TestNewDefaults(t *testing.T) {
	c := New(nil)
	if c.TTY != nil || c.Getenv == nil || c.LookPath == nil || c.Run == nil {
		t.Errorf("New(nil) = %+v", c)
	}
}

func TestDefaultRunPassesStdin(t *testing.T) {
	out, err := New(nil).Run("cat", nil, "a\nb")
	if err != nil || out != "a\nb" {
		t.Errorf("Run(cat) = %q, %v", out, err)
	}
}

func callsEqual(a, b []call) bool {
	return slices.EqualFunc(a, b, func(x, y call) bool {
		return x.name == y.name && x.stdin == y.stdin && slices.Equal(x.args, y.args)
	})
}
