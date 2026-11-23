// Package ui turns key events into canonical key names and draws the editor
// screen from a Model. It holds no application logic.
package ui

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/gdamore/tcell/v2"

	"github.com/networkitout/novim/internal/buffer"
	"github.com/networkitout/novim/internal/keymap"
)

// namedKeys maps tcell key codes to canonical key names.
var namedKeys = map[tcell.Key]string{
	tcell.KeyBackspace:  "Backspace",
	tcell.KeyBackspace2: "Backspace",
	tcell.KeyTab:        "Tab",
	tcell.KeyEnter:      "Enter",
	tcell.KeyEsc:        "Esc",
	tcell.KeyDelete:     "Delete",
	tcell.KeyUp:         "Up",
	tcell.KeyDown:       "Down",
	tcell.KeyLeft:       "Left",
	tcell.KeyRight:      "Right",
	tcell.KeyHome:       "Home",
	tcell.KeyEnd:        "End",
	tcell.KeyPgUp:       "PageUp",
	tcell.KeyPgDn:       "PageDown",
	tcell.KeyF1:         "F1",
	tcell.KeyF2:         "F2",
	tcell.KeyF3:         "F3",
	tcell.KeyF4:         "F4",
	tcell.KeyF5:         "F5",
	tcell.KeyF6:         "F6",
	tcell.KeyF7:         "F7",
	tcell.KeyF8:         "F8",
	tcell.KeyF9:         "F9",
	tcell.KeyF10:        "F10",
	tcell.KeyF11:        "F11",
	tcell.KeyF12:        "F12",
}

// keyCodes is the inverse of namedKeys, for ParseKey.
var keyCodes = map[string]tcell.Key{}

func init() {
	for k, n := range namedKeys {
		if k != tcell.KeyBackspace2 {
			keyCodes[n] = k
		}
	}
}

// ctrlAliases are the Ctrl+letter codes that terminals send for keys with
// their own names; the Ctrl is part of the encoding, not a modifier.
var ctrlAliases = map[tcell.Key]string{
	tcell.KeyCtrlH:      "Backspace",
	tcell.KeyCtrlI:      "Tab",
	tcell.KeyCtrlM:      "Enter",
	tcell.KeyCtrlLeftSq: "Esc",
}

// modPrefix renders the Ctrl, Alt and Shift bits of mod in canonical order.
func modPrefix(mod tcell.ModMask) string {
	var sb strings.Builder
	if mod&tcell.ModCtrl != 0 {
		sb.WriteString("Ctrl+")
	}
	if mod&tcell.ModAlt != 0 {
		sb.WriteString("Alt+")
	}
	if mod&tcell.ModShift != 0 {
		sb.WriteString("Shift+")
	}
	return sb.String()
}

// unnamed gives keys without a canonical name a non-empty name that is never
// a valid key name, so they are neither typed nor bound.
func unnamed(ev *tcell.EventKey) string { return "?" + ev.Name() }

// KeyName returns the canonical name of ev, or "" for a printable rune typed
// with no modifier or only Shift (that is text, not a command). Keys with no
// canonical name give a non-empty name that keymap.ValidKey rejects.
func KeyName(ev *tcell.EventKey) string {
	mod, k := ev.Modifiers(), ev.Key()
	if mod&(tcell.ModMeta|tcell.ModHyper) != 0 {
		return unnamed(ev)
	}
	if n, ok := namedKeys[k]; ok {
		return modPrefix(mod) + n
	}
	if n, ok := ctrlAliases[k]; ok {
		return modPrefix(mod&^tcell.ModCtrl) + n
	}
	switch {
	case k == tcell.KeyRune:
		return runeName(ev)
	case k == tcell.KeyBacktab:
		return modPrefix(mod|tcell.ModShift) + "Tab"
	case k >= tcell.KeyCtrlA && k <= tcell.KeyCtrlZ:
		return modPrefix(mod|tcell.ModCtrl) + string(rune('A'+k-tcell.KeyCtrlA))
	case k >= tcell.KeySOH && k <= tcell.KeySUB:
		// A raw control byte delivered as its ASCII code (Ctrl+letter).
		return modPrefix(mod|tcell.ModCtrl) + string(rune('A'+k-tcell.KeySOH))
	case k >= tcell.KeyF13 && k <= tcell.KeyF24 && mod == tcell.ModNone:
		// Legacy terminals report Shift+F1..F12 as F13..F24.
		return "Shift+" + namedKeys[tcell.KeyF1+(k-tcell.KeyF13)]
	}
	return unnamed(ev)
}

func runeName(ev *tcell.EventKey) string {
	r, mod := ev.Rune(), ev.Modifiers()
	ctrl, alt := mod&tcell.ModCtrl != 0, mod&tcell.ModAlt != 0
	letter := r < utf8.RuneSelf && unicode.IsLetter(r)
	digit := r >= '0' && r <= '9'
	switch {
	case !ctrl && !alt:
		// Any non-control rune is text, including zero-width format runes
		// such as ZWJ that join the runes around them into one cluster.
		if !buffer.IsControl(r) {
			return ""
		}
	case ctrl && letter:
		return modPrefix(mod) + string(unicode.ToUpper(r))
	case alt && !ctrl && (letter || digit):
		return "Alt+" + string(unicode.ToUpper(r))
	}
	return unnamed(ev)
}

// ParseKey builds the key event that a terminal would deliver for a
// canonical key name, or for a single plain rune such as "a". It returns nil
// for anything else.
func ParseKey(name string) *tcell.EventKey {
	if utf8.RuneCountInString(name) == 1 {
		r, _ := utf8.DecodeRuneInString(name)
		return tcell.NewEventKey(tcell.KeyRune, r, tcell.ModNone)
	}
	if !keymap.ValidKey(name) {
		return nil
	}
	parts := strings.Split(name, "+")
	mod := tcell.ModNone
	for _, p := range parts[:len(parts)-1] {
		switch p {
		case "Ctrl":
			mod |= tcell.ModCtrl
		case "Alt":
			mod |= tcell.ModAlt
		case "Shift":
			mod |= tcell.ModShift
		}
	}
	key := parts[len(parts)-1]
	if k, ok := keyCodes[key]; ok {
		return tcell.NewEventKey(k, 0, mod)
	}
	return tcell.NewEventKey(tcell.KeyRune, unicode.ToLower(rune(key[0])), mod)
}
