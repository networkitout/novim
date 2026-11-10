package keymap

import (
	"reflect"
	"testing"
)

func TestDefaultLookups(t *testing.T) {
	m := Defaults()
	cases := map[string]Command{
		"Ctrl+S":    "file.save",
		"F3":        "search.next",
		"Ctrl+G":    "search.next",
		"Alt+Left":  "move.wordleft",
		"Shift+Tab": "edit.outdent",
		"Alt+1":     "tab.1",
		"Alt+9":     "tab.9",
		"Esc":       "cancel",
	}
	for k, want := range cases {
		if got, ok := m.Lookup(k); !ok || got != want {
			t.Errorf("Lookup(%q) = %q,%v; want %q", k, got, ok, want)
		}
	}
	if c, ok := m.Lookup("Ctrl+H"); ok {
		t.Errorf("Ctrl+H bound to %q", c)
	}
}

// Terminals often keep F1 and F10 for themselves, so help and the menu have
// a second key each; F1 and F10 stay first.
func TestHelpAndMenuAltKeys(t *testing.T) {
	m := Defaults()
	for k, want := range map[string]Command{"Alt+H": "help.keys", "Alt+M": "menu.open"} {
		if got, ok := m.Lookup(k); !ok || got != want {
			t.Errorf("Lookup(%q) = %q,%v; want %q", k, got, ok, want)
		}
	}
	if k := m.Keys("help.keys"); !reflect.DeepEqual(k, []string{"F1", "Alt+H"}) {
		t.Errorf("help.keys keys = %v", k)
	}
	if k := m.Keys("menu.open"); !reflect.DeepEqual(k, []string{"F10", "Alt+M"}) {
		t.Errorf("menu.open keys = %v", k)
	}
}

func TestNoDuplicateKeys(t *testing.T) {
	seen := map[string]Command{}
	for _, e := range Defaults().Entries() {
		for _, k := range e.Keys {
			if !ValidKey(k) {
				t.Errorf("default key %q for %s invalid", k, e.Cmd)
			}
			if prev, dup := seen[k]; dup {
				t.Errorf("key %q bound to both %s and %s", k, prev, e.Cmd)
			}
			seen[k] = e.Cmd
		}
	}
}

func TestOverrideMovesKey(t *testing.T) {
	m := Defaults()
	if err := m.Override("search.replace", []string{"Ctrl+S"}); err != nil {
		t.Fatal(err)
	}
	if c, _ := m.Lookup("Ctrl+S"); c != "search.replace" {
		t.Errorf("Ctrl+S -> %q", c)
	}
	if k := m.Keys("file.save"); len(k) != 0 {
		t.Errorf("file.save keys = %v", k)
	}
	if c, ok := m.Lookup("Ctrl+R"); ok {
		t.Errorf("Ctrl+R still bound to %q", c)
	}
	if k := m.Keys("search.replace"); !reflect.DeepEqual(k, []string{"Ctrl+S"}) {
		t.Errorf("replace keys = %v", k)
	}
}

func TestOverrideRejects(t *testing.T) {
	bad := []struct {
		cmd  Command
		keys []string
	}{
		{"no.such", []string{"Ctrl+Q"}},
		{"file.save", []string{"ctrl+s"}},
		{"file.save", []string{"Shift+Ctrl+S"}},
		{"file.save", []string{"Ctrl+"}},
		{"file.save", []string{"Ctrl+R", "Ctrl+"}},  // good key then bad key
		{"file.save", []string{"Ctrl+R", "Ctrl+R"}}, // duplicate in one call
	}
	for _, b := range bad {
		m := Defaults()
		before := m.Entries()
		if err := m.Override(b.cmd, b.keys); err == nil {
			t.Errorf("Override(%q,%v) accepted", b.cmd, b.keys)
		}
		if !reflect.DeepEqual(before, m.Entries()) {
			t.Errorf("Override(%q,%v) changed the map", b.cmd, b.keys)
		}
		if c, _ := m.Lookup("Ctrl+R"); c != "search.replace" {
			t.Errorf("lookup index changed after failed override: %q", c)
		}
	}
}

func TestOverrideEmptyUnbinds(t *testing.T) {
	m := Defaults()
	if err := m.Override("file.save", nil); err != nil {
		t.Fatal(err)
	}
	if _, ok := m.Lookup("Ctrl+S"); ok {
		t.Error("Ctrl+S still bound")
	}
	if len(m.Keys("file.save")) != 0 {
		t.Error("keys remain")
	}
}

func TestEntriesAreCopies(t *testing.T) {
	m := Defaults()
	es := m.Entries()
	es[0].Keys[0] = "Ctrl+Z"
	es[0].Title = "x"
	if c, _ := m.Lookup("Ctrl+N"); c != "file.new" {
		t.Error("map mutated through Entries")
	}
	if m.Entries()[0].Title != "New" || m.Entries()[0].Keys[0] != "Ctrl+N" {
		t.Error("entries mutated")
	}
	k := m.Keys("file.new")
	k[0] = "Ctrl+Z"
	if m.Keys("file.new")[0] != "Ctrl+N" {
		t.Error("map mutated through Keys")
	}
}

func TestValidKey(t *testing.T) {
	good := []string{
		"Ctrl+Alt+Shift+F12", "Alt+1", "Esc", "Ctrl+S", "Alt+S", "Ctrl+Alt+S",
		"Left", "Shift+Tab", "Ctrl+Left", "Alt+Backspace", "F1", "Alt+H", "Ctrl+Shift+Left",
		"Shift+F3", "Ctrl+Alt+Delete", "Alt+PageDown", "Alt+0",
		"Ctrl+Shift+Z", "Ctrl+Alt+Shift+Z",
	}
	bad := []string{
		"", "Cmd+S", "A+Ctrl", "ctrl+s", "Shift+Ctrl+S", "Ctrl+", "Ctrl", "Ctrl+Ctrl+S",
		"Ctrl+Shift+H", "Ctrl+Shift+I", "Ctrl+Shift+M", "Ctrl+Shift+1", "Shift+A", "A", "Alt+Shift+S", "Ctrl+H", "Ctrl+I", "Ctrl+M", "Ctrl+Alt+H",
		"Ctrl+1", "Alt+Shift+1", "1", "Ctrl+Alt+1", "s", "Ctrl+s", "F0", "F13", "Alt+F0",
		"Ctrl+SS", "Ctrl+Alt+", "+S", "Ctrl++S", "Ctrl+Esc+S", "Escape", "Ctrl+Alt+Alt+S", " Ctrl+S",
	}
	for _, k := range good {
		if !ValidKey(k) {
			t.Errorf("ValidKey(%q) = false", k)
		}
	}
	for _, k := range bad {
		if ValidKey(k) {
			t.Errorf("ValidKey(%q) = true", k)
		}
	}
}

func TestAmendedDefaults(t *testing.T) {
	m := Defaults()
	for key, want := range map[string]Command{
		"Ctrl+Shift+Z": "edit.redo", "Alt+B": "move.wordleft",
		"Alt+F": "move.wordright", "Ctrl+E": "move.lineend",
	} {
		if c, ok := m.Lookup(key); !ok || c != want {
			t.Errorf("Lookup(%q) = %q, %v; want %s", key, c, ok, want)
		}
	}
	if k := m.Keys("edit.redo"); !reflect.DeepEqual(k, []string{"Ctrl+Y", "Ctrl+Shift+Z"}) {
		t.Errorf("redo keys = %v", k)
	}
	if k := m.Keys("move.wordleft"); !reflect.DeepEqual(k, []string{"Ctrl+Left", "Alt+Left", "Alt+B"}) {
		t.Errorf("wordleft keys = %v", k)
	}
	if k := m.Keys("move.wordright"); !reflect.DeepEqual(k, []string{"Ctrl+Right", "Alt+Right", "Alt+F"}) {
		t.Errorf("wordright keys = %v", k)
	}
	if k := m.Keys("move.lineend"); !reflect.DeepEqual(k, []string{"End", "Ctrl+E"}) {
		t.Errorf("lineend keys = %v", k)
	}
}

func TestMenuOrder(t *testing.T) {
	m := Defaults()
	var titles []string
	var menus []string
	for _, e := range m.Entries() {
		if e.Menu == "File" {
			titles = append(titles, e.Title)
		}
		if len(menus) == 0 || menus[len(menus)-1] != e.Menu {
			menus = append(menus, e.Menu)
		}
	}
	want := []string{"New", "Open…", "Save", "Save as…", "Close tab", "Quit"}
	if !reflect.DeepEqual(titles, want) {
		t.Errorf("File titles = %v", titles)
	}
	if !reflect.DeepEqual(menus, []string{"File", "Edit", "Search", "View", "Help", ""}) {
		t.Errorf("menu grouping = %q", menus)
	}
}

func TestTitles(t *testing.T) {
	byCmd := map[Command]Entry{}
	for _, e := range Defaults().Entries() {
		byCmd[e.Cmd] = e
	}
	if e := byCmd["tab.3"]; e.Title != "Tab 3" || e.Menu != "" {
		t.Errorf("tab.3 = %+v", e)
	}
	if e := byCmd["menu.open"]; e.Title != "Open menu" {
		t.Errorf("menu.open = %+v", e)
	}
	if e := byCmd["tab.prev"]; e.Title != "Previous tab" {
		t.Errorf("tab.prev = %+v", e)
	}
	if e := byCmd["move.left"]; e.Title != "" || e.Menu != "" {
		t.Errorf("move.left = %+v", e)
	}
	if e := byCmd["view.softwrap"]; len(e.Keys) != 0 || e.Menu != "View" {
		t.Errorf("view.softwrap = %+v", e)
	}
	if k := byCmd["move.wordleft"].Keys; !reflect.DeepEqual(k, []string{"Ctrl+Left", "Alt+Left", "Alt+B"}) {
		t.Errorf("wordleft keys = %v", k)
	}
}
