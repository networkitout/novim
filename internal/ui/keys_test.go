package ui

import (
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/networkitout/novim/internal/keymap"
)

func TestKeyNameRoundTrip(t *testing.T) {
	m := keymap.Defaults()
	n := 0
	for _, e := range m.Entries() {
		for _, k := range e.Keys {
			n++
			ev := ParseKey(k)
			if ev == nil {
				t.Errorf("ParseKey(%q) = nil", k)
				continue
			}
			if got := KeyName(ev); got != k {
				t.Errorf("KeyName(ParseKey(%q)) = %q", k, got)
			}
		}
	}
	for _, k := range []string{"Ctrl+Shift+Z", "Alt+B", "Alt+F", "Ctrl+E", "Shift+F3"} {
		if _, ok := m.Lookup(k); !ok {
			t.Errorf("defaults lack %q", k)
		}
	}
	if n < 50 {
		t.Fatalf("only %d keys checked", n)
	}
}

func TestKeyNameRoundTripOtherValidNames(t *testing.T) {
	for _, k := range []string{
		"Ctrl+Alt+A", "Ctrl+Alt+Shift+K", "Ctrl+Shift+Left", "Alt+Shift+Down",
		"Ctrl+F5", "Alt+Shift+F12", "Ctrl+Backspace", "Alt+Enter", "Ctrl+Shift+Tab",
		"Alt+0", "Shift+Delete", "Ctrl+Alt+PageUp",
	} {
		if !keymap.ValidKey(k) {
			t.Fatalf("test name %q is not valid", k)
		}
		ev := ParseKey(k)
		if ev == nil {
			t.Errorf("ParseKey(%q) = nil", k)
			continue
		}
		if got := KeyName(ev); got != k {
			t.Errorf("KeyName(ParseKey(%q)) = %q", k, got)
		}
	}
}

func TestKeyNameSpecials(t *testing.T) {
	cases := []struct {
		name string
		ev   *tcell.EventKey
		want string
	}{
		{"KeyCtrlH", tcell.NewEventKey(tcell.KeyCtrlH, 0, tcell.ModCtrl), "Backspace"},
		{"rune ctrl h", tcell.NewEventKey(tcell.KeyRune, 'h', tcell.ModCtrl), "Backspace"},
		{"byte 0x08", tcell.NewEventKey(tcell.KeyRune, 0x08, tcell.ModNone), "Backspace"},
		{"Backspace2", tcell.NewEventKey(tcell.KeyBackspace2, 0, tcell.ModNone), "Backspace"},
		{"DEL rune", tcell.NewEventKey(tcell.KeyRune, 0x7f, tcell.ModNone), "Backspace"},
		{"KeyCtrlI", tcell.NewEventKey(tcell.KeyCtrlI, 0, tcell.ModCtrl), "Tab"},
		{"KeyCtrlM", tcell.NewEventKey(tcell.KeyCtrlM, 0, tcell.ModCtrl), "Enter"},
		{"KeyCtrlLeftSq", tcell.NewEventKey(tcell.KeyCtrlLeftSq, 0, tcell.ModCtrl), "Esc"},
		{"Backtab", tcell.NewEventKey(tcell.KeyBacktab, 0, tcell.ModNone), "Shift+Tab"},
		{"Enter", tcell.NewEventKey(tcell.KeyEnter, 0, tcell.ModNone), "Enter"},
		{"Tab", tcell.NewEventKey(tcell.KeyTab, 0, tcell.ModNone), "Tab"},
		{"plain a", tcell.NewEventKey(tcell.KeyRune, 'a', tcell.ModNone), ""},
		{"shift A", tcell.NewEventKey(tcell.KeyRune, 'A', tcell.ModShift), ""},
		{"space", tcell.NewEventKey(tcell.KeyRune, ' ', tcell.ModNone), ""},
		{"alt s", tcell.NewEventKey(tcell.KeyRune, 's', tcell.ModAlt), "Alt+S"},
		{"alt S", tcell.NewEventKey(tcell.KeyRune, 'S', tcell.ModAlt), "Alt+S"},
		{"alt 3", tcell.NewEventKey(tcell.KeyRune, '3', tcell.ModAlt), "Alt+3"},
		{"KeyCtrlS", tcell.NewEventKey(tcell.KeyCtrlS, 0, tcell.ModCtrl), "Ctrl+S"},
		{"legacy byte 0x13", tcell.NewEventKey(tcell.KeyRune, 0x13, tcell.ModNone), "Ctrl+S"},
		{"rune ctrl shift s", tcell.NewEventKey(tcell.KeyRune, 'S', tcell.ModCtrl|tcell.ModShift), "Ctrl+Shift+S"},
		{"rune ctrl alt q", tcell.NewEventKey(tcell.KeyRune, 'q', tcell.ModCtrl|tcell.ModAlt), "Ctrl+Alt+Q"},
		{"F15 bare", tcell.NewEventKey(tcell.KeyF15, 0, tcell.ModNone), "Shift+F3"},
		{"F24 bare", tcell.NewEventKey(tcell.KeyF24, 0, tcell.ModNone), "Shift+F12"},
		{"F5 ctrl", tcell.NewEventKey(tcell.KeyF5, 0, tcell.ModCtrl), "Ctrl+F5"},
		{"ctrl shift left", tcell.NewEventKey(tcell.KeyLeft, 0, tcell.ModCtrl|tcell.ModShift), "Ctrl+Shift+Left"},
		{"alt pgdn", tcell.NewEventKey(tcell.KeyPgDn, 0, tcell.ModAlt), "Alt+PageDown"},
		{"alt backspace", tcell.NewEventKey(tcell.KeyBackspace, 0, tcell.ModAlt), "Alt+Backspace"},
		{"ZWJ", tcell.NewEventKey(tcell.KeyRune, 0x200D, tcell.ModNone), ""},
		{"soft hyphen", tcell.NewEventKey(tcell.KeyRune, 0x00AD, tcell.ModNone), ""},
		{"LRM", tcell.NewEventKey(tcell.KeyRune, 0x200E, tcell.ModNone), ""},
	}
	for _, c := range cases {
		if got := KeyName(c.ev); got != c.want {
			t.Errorf("%s: KeyName = %q, want %q", c.name, got, c.want)
		}
	}
}

// Keys with no canonical name must still give a non-empty name (so they are
// not typed as text) that is not a valid canonical name (so nothing runs).
func TestKeyNameNonCanonical(t *testing.T) {
	cases := []struct {
		name string
		ev   *tcell.EventKey
	}{
		{"alt .", tcell.NewEventKey(tcell.KeyRune, '.', tcell.ModAlt)},
		{"meta s", tcell.NewEventKey(tcell.KeyRune, 's', tcell.ModMeta)},
		{"meta ZWJ", tcell.NewEventKey(tcell.KeyRune, 0x200D, tcell.ModMeta)},
		{"ctrl 1", tcell.NewEventKey(tcell.KeyRune, '1', tcell.ModCtrl)},
		{"ctrl é", tcell.NewEventKey(tcell.KeyRune, 'é', tcell.ModCtrl)},
		{"alt é", tcell.NewEventKey(tcell.KeyRune, 'é', tcell.ModAlt)},
		{"insert", tcell.NewEventKey(tcell.KeyInsert, 0, tcell.ModNone)},
		{"F25", tcell.NewEventKey(tcell.KeyF25, 0, tcell.ModNone)},
		{"F15 ctrl", tcell.NewEventKey(tcell.KeyF15, 0, tcell.ModCtrl)},
		{"ctrl space", tcell.NewEventKey(tcell.KeyCtrlSpace, 0, tcell.ModCtrl)},
		{"ctrl backslash", tcell.NewEventKey(tcell.KeyCtrlBackslash, 0, tcell.ModCtrl)},
		{"legacy 0x1c", tcell.NewEventKey(tcell.KeyRune, 0x1c, tcell.ModNone)},
		{"meta left", tcell.NewEventKey(tcell.KeyLeft, 0, tcell.ModMeta)},
		{"ctrl shift h", tcell.NewEventKey(tcell.KeyRune, 'H', tcell.ModCtrl|tcell.ModShift)},
	}
	for _, c := range cases {
		got := KeyName(c.ev)
		if got == "" || keymap.ValidKey(got) {
			t.Errorf("%s: KeyName = %q, want non-empty and not a valid key name", c.name, got)
		}
	}
}

func TestParseKeyPlainRunes(t *testing.T) {
	for _, s := range []string{"a", " ", "é", "Z", "+"} {
		ev := ParseKey(s)
		if ev == nil {
			t.Fatalf("ParseKey(%q) = nil", s)
		}
		if ev.Key() != tcell.KeyRune || string(ev.Rune()) != s || KeyName(ev) != "" {
			t.Errorf("ParseKey(%q) = key %v rune %q name %q", s, ev.Key(), ev.Rune(), KeyName(ev))
		}
	}
	if ParseKey("Bogus+Q") != nil || ParseKey("") != nil {
		t.Error("invalid names should give nil")
	}
}
