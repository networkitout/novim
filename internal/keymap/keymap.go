// Package keymap is the single table mapping canonical key names to named
// commands. Key names are plain strings such as "Ctrl+S" or "Alt+PageDown".
package keymap

import (
	"fmt"
	"strings"
)

// Command is a named editor command such as "file.save".
type Command string

// Entry describes one command: its menu/help text, menu and bound keys.
type Entry struct {
	Cmd   Command
	Title string   // menu and help text, e.g. "Save as…"
	Menu  string   // "File", "Edit", "Search", "View", "Help", or "" for commands not in a menu
	Keys  []string // canonical key names
}

// Map holds the entries in stable order and a key -> command index.
type Map struct {
	entries []Entry
	byKey   map[string]Command
}

var namedKeys = map[string]bool{
	"Left": true, "Right": true, "Up": true, "Down": true,
	"Home": true, "End": true, "PageUp": true, "PageDown": true,
	"Backspace": true, "Delete": true, "Enter": true, "Tab": true, "Esc": true,
	"F1": true, "F2": true, "F3": true, "F4": true, "F5": true, "F6": true,
	"F7": true, "F8": true, "F9": true, "F10": true, "F11": true, "F12": true,
}

// ValidKey reports whether name is a canonical key name: modifiers in the
// order Ctrl+, Alt+, Shift+ (each at most once), then exactly one key.
// Named keys take any modifiers; a letter A-Z needs Ctrl and/or Alt, takes
// Shift only together with Ctrl, and with Ctrl may not be H, I or M; a digit needs Alt alone.
func ValidKey(name string) bool {
	parts := strings.Split(name, "+")
	key := parts[len(parts)-1]
	var ctrl, alt, shift bool
	last := -1 // index of the last modifier seen, for ordering
	for _, p := range parts[:len(parts)-1] {
		var idx int
		switch p {
		case "Ctrl":
			idx = 0
		case "Alt":
			idx = 1
		case "Shift":
			idx = 2
		default:
			return false
		}
		if idx <= last {
			return false // wrong order or repeated
		}
		last = idx
		switch idx {
		case 0:
			ctrl = true
		case 1:
			alt = true
		case 2:
			shift = true
		}
	}
	if namedKeys[key] {
		return true
	}
	if len(key) != 1 {
		return false
	}
	c := key[0]
	switch {
	case c >= 'A' && c <= 'Z':
		if (shift && !ctrl) || !(ctrl || alt) {
			return false
		}
		if ctrl && (c == 'H' || c == 'I' || c == 'M') {
			return false
		}
		return true
	case c >= '0' && c <= '9':
		return alt && !ctrl && !shift
	}
	return false
}

func def(cmd Command, title, menu string, keys ...string) Entry {
	return Entry{Cmd: cmd, Title: title, Menu: menu, Keys: keys}
}

// Defaults returns the built-in keymap.
func Defaults() *Map {
	es := []Entry{
		def("file.new", "New", "File", "Ctrl+N"),
		def("file.open", "Open…", "File", "Ctrl+O"),
		def("file.save", "Save", "File", "Ctrl+S"),
		def("file.saveas", "Save as…", "File", "Alt+S"),
		def("file.close", "Close tab", "File", "Ctrl+W"),
		def("file.quit", "Quit", "File", "Ctrl+Q"),
		def("edit.undo", "Undo", "Edit", "Ctrl+Z"),
		def("edit.redo", "Redo", "Edit", "Ctrl+Y", "Ctrl+Shift+Z"),
		def("edit.cut", "Cut", "Edit", "Ctrl+X"),
		def("edit.copy", "Copy", "Edit", "Ctrl+C"),
		def("edit.paste", "Paste", "Edit", "Ctrl+V"),
		def("edit.selectall", "Select all", "Edit", "Ctrl+A"),
		def("search.find", "Find…", "Search", "Ctrl+F"),
		def("search.next", "Find next", "Search", "Ctrl+G", "F3"),
		def("search.prev", "Find previous", "Search", "Shift+F3"),
		def("search.replace", "Replace…", "Search", "Ctrl+R"),
		def("search.goto", "Go to line…", "Search", "Ctrl+L"),
		def("view.linenumbers", "Line numbers", "View"),
		def("view.softwrap", "Soft wrap", "View"),
		def("view.whitespace", "Show whitespace", "View"),
		def("help.keys", "Keyboard shortcuts", "Help", "F1", "Alt+H"),
		def("help.about", "About novim", "Help"),
		def("menu.open", "Open menu", "", "F10", "Alt+M"),
		def("tab.next", "Next tab", "", "Alt+PageDown"),
		def("tab.prev", "Previous tab", "", "Alt+PageUp"),
	}
	for i := 1; i <= 9; i++ {
		d := fmt.Sprint(i)
		es = append(es, def(Command("tab."+d), "Tab "+d, "", "Alt+"+d))
	}
	es = append(es,
		def("move.left", "", "", "Left"),
		def("move.right", "", "", "Right"),
		def("move.up", "", "", "Up"),
		def("move.down", "", "", "Down"),
		def("move.wordleft", "", "", "Ctrl+Left", "Alt+Left", "Alt+B"),
		def("move.wordright", "", "", "Ctrl+Right", "Alt+Right", "Alt+F"),
		def("move.linestart", "", "", "Home"),
		def("move.lineend", "", "", "End", "Ctrl+E"),
		def("move.filestart", "", "", "Ctrl+Home"),
		def("move.fileend", "", "", "Ctrl+End"),
		def("move.pageup", "", "", "PageUp"),
		def("move.pagedown", "", "", "PageDown"),
		def("edit.backspace", "", "", "Backspace"),
		def("edit.delete", "", "", "Delete"),
		def("edit.deletewordback", "", "", "Alt+Backspace"),
		def("edit.newline", "", "", "Enter"),
		def("edit.indent", "", "", "Tab"),
		def("edit.outdent", "", "", "Shift+Tab"),
		def("cancel", "", "", "Esc"),
	)
	m := &Map{entries: es, byKey: map[string]Command{}}
	for _, e := range es {
		for _, k := range e.Keys {
			m.byKey[k] = e.Cmd
		}
	}
	return m
}

// Lookup returns the command bound to key.
func (m *Map) Lookup(key string) (Command, bool) {
	c, ok := m.byKey[key]
	return c, ok
}

// Keys returns a copy of the keys bound to cmd (nil if none or unknown).
func (m *Map) Keys(cmd Command) []string {
	for _, e := range m.entries {
		if e.Cmd == cmd {
			return append([]string(nil), e.Keys...)
		}
	}
	return nil
}

// Entries returns copies of all entries: menu order first, then the rest.
func (m *Map) Entries() []Entry {
	out := make([]Entry, len(m.entries))
	for i, e := range m.entries {
		e.Keys = append([]string(nil), e.Keys...)
		out[i] = e
	}
	return out
}

// Override rebinds cmd to exactly keys (empty unbinds it), removing those
// keys from any other command. On any error the map is left unchanged.
func (m *Map) Override(cmd Command, keys []string) error {
	idx := -1
	for i, e := range m.entries {
		if e.Cmd == cmd {
			idx = i
			break
		}
	}
	if idx < 0 {
		return fmt.Errorf("keymap: unknown command %q", cmd)
	}
	seen := map[string]bool{}
	for _, k := range keys {
		if !ValidKey(k) {
			return fmt.Errorf("keymap: invalid key name %q for %s", k, cmd)
		}
		if seen[k] {
			return fmt.Errorf("keymap: duplicate key %q for %s", k, cmd)
		}
		seen[k] = true
	}
	for _, k := range m.entries[idx].Keys {
		delete(m.byKey, k)
	}
	for i := range m.entries {
		if i == idx {
			continue
		}
		kept := m.entries[i].Keys[:0:0]
		for _, k := range m.entries[i].Keys {
			if !seen[k] {
				kept = append(kept, k)
			}
		}
		m.entries[i].Keys = kept
	}
	m.entries[idx].Keys = append([]string(nil), keys...)
	for _, k := range keys {
		m.byKey[k] = cmd
	}
	return nil
}
