package app

import (
	"strings"
	"unicode/utf8"

	"github.com/gdamore/tcell/v2"

	"github.com/networkitout/novim/internal/buffer"
	"github.com/networkitout/novim/internal/editor"
	"github.com/networkitout/novim/internal/keymap"
	"github.com/networkitout/novim/internal/ui"
)

// field is a single-line input: its text never contains a line break.
type field struct {
	text string
	cur  int  // byte offset in text, on a grapheme-cluster boundary
	all  bool // the whole text is selected, so typing replaces it
}

// newField returns a field holding text, fully selected, cursor at the end.
func newField(text string) *field {
	return &field{text: text, cur: len(text), all: text != ""}
}

// firstLine is the sanitised text of s up to its first line break.
func firstLine(s string) string {
	s = editor.Sanitize(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	return s
}

// insert replaces the selection, or inserts at the cursor, with s (which
// must hold no line break), leaving the cursor after it on a cluster boundary.
func (f *field) insert(s string) {
	if f.all {
		f.text, f.cur, f.all = "", 0, false
	}
	f.text = f.text[:f.cur] + s + f.text[f.cur:]
	end := f.cur + len(s)
	c := 0
	for c < end { // s may have joined the cluster after it
		c = buffer.NextCol(f.text, c)
	}
	f.cur = c
}

// isWordAt reports whether the cluster at col of s is a word character (a
// letter, digit or underscore), as the editor's word motions define it.
func isWordAt(s string, col int) bool {
	r, _ := utf8.DecodeRuneInString(s[col:])
	return buffer.IsWordRune(r)
}

// wordLeft is the start of the word before the cursor, skipping non-word
// characters first.
func (f *field) wordLeft() int {
	c := f.cur
	for c > 0 && !isWordAt(f.text, buffer.PrevCol(f.text, c)) {
		c = buffer.PrevCol(f.text, c)
	}
	for c > 0 && isWordAt(f.text, buffer.PrevCol(f.text, c)) {
		c = buffer.PrevCol(f.text, c)
	}
	return c
}

// wordRight is the end of the word after the cursor, skipping non-word
// characters first.
func (f *field) wordRight() int {
	c := f.cur
	for c < len(f.text) && !isWordAt(f.text, c) {
		c = buffer.NextCol(f.text, c)
	}
	for c < len(f.text) && isWordAt(f.text, c) {
		c = buffer.NextCol(f.text, c)
	}
	return c
}

// edit applies key name (ev for a typed rune, whose name is "") to the field.
// handled reports whether the key is a field key; changed whether the text
// changed. paste returns the clipboard text for Ctrl+V.
func (f *field) edit(name string, ev *tcell.EventKey, paste func() string) (handled, changed bool) {
	before := f.text
	all := f.all
	f.all = false
	switch name {
	case "":
		f.all = all
		f.insert(string(ev.Rune()))
	case "Left":
		if all {
			f.cur = 0
		} else {
			f.cur = buffer.PrevCol(f.text, f.cur)
		}
	case "Right":
		if !all {
			f.cur = buffer.NextCol(f.text, f.cur)
		}
	case "Home":
		f.cur = 0
	case "End":
		f.cur = len(f.text)
	case "Ctrl+Left":
		f.cur = f.wordLeft()
	case "Ctrl+Right":
		f.cur = f.wordRight()
	case "Backspace", "Delete":
		switch {
		case all:
			f.text, f.cur = "", 0
		case name == "Backspace" && f.cur > 0:
			p := buffer.PrevCol(f.text, f.cur)
			f.text, f.cur = f.text[:p]+f.text[f.cur:], p
		case name == "Delete" && f.cur < len(f.text):
			f.text = f.text[:f.cur] + f.text[buffer.NextCol(f.text, f.cur):]
		}
	case "Ctrl+A":
		f.all = f.text != ""
		f.cur = len(f.text)
	case "Ctrl+V":
		f.all = all
		if s := firstLine(paste()); s != "" {
			f.insert(s)
		}
	default:
		f.all = all
		return false, false
	}
	return true, f.text != before
}

// promptKind says which prompt is open.
type promptKind int

const (
	promptFind promptKind = iota
	promptReplace
	promptGoto
	promptOpen
	promptSaveAs
)

// prompt is an open prompt: its fields and the handlers of its kind.
type prompt struct {
	kind   promptKind
	label  string
	fields []*field
	focus  int
	info   string
	hint   string

	toggles  func() []ui.ToggleView // the option toggles; nil when there are none
	onChange func(i int)            // field i's text changed
	// onKey handles the keys specific to this prompt, given the key's name
	// and the command bound to it ("" when none); it reports whether it
	// handled the key.
	onKey    func(name string, cmd keymap.Command) bool
	onToggle func(i int) // toggle i was clicked
}

// view is the prompt as the ui draws it.
func (p *prompt) view() *ui.PromptView {
	pv := &ui.PromptView{Label: p.label, Focus: p.focus, Info: p.info, Hint: p.hint}
	labels := []string{p.label}
	if p.kind == promptReplace {
		labels = []string{"Find", "Replace"}
	}
	for i, f := range p.fields {
		fv := ui.FieldView{Text: f.text, Cursor: f.cur, Selected: f.all}
		if i < len(labels) {
			fv.Label = labels[i]
		}
		pv.Fields = append(pv.Fields, fv)
	}
	if p.toggles != nil {
		pv.Toggles = p.toggles()
	}
	return pv
}

// closePrompt closes the open prompt, if any.
func (a *App) closePrompt() {
	a.prompt = nil
	a.find = nil
}

// promptKey handles a key while a prompt is open: field editing first, then
// Esc, then the keys of the prompt's kind, then Tab. Of the other commands
// only switching prompts, saving, quitting and opening the menu (which
// closes the prompt) act; everything else is ignored, so nothing typed here
// can change the buffer.
func (a *App) promptKey(ev *tcell.EventKey) {
	p := a.prompt
	name := ui.KeyName(ev)
	if handled, changed := p.fields[p.focus].edit(name, ev, a.opts.Clipboard.Paste); handled {
		if changed && p.onChange != nil {
			p.onChange(p.focus)
		}
		return
	}
	cmd, _ := a.opts.Keys.Lookup(name)
	switch {
	case name == "Esc" || cmd == "cancel":
		a.closePrompt()
		return
	case p.onKey != nil && p.onKey(name, cmd):
		return
	case name == "Tab":
		p.focus = (p.focus + 1) % len(p.fields)
		return
	}
	switch cmd {
	case "search.find", "search.replace", "search.goto", "file.open", "file.saveas", "menu.open":
		a.Exec(cmd)
	case "file.save":
		a.saveActive(nil)
	case "file.quit":
		a.closePrompt()
		a.Exec(cmd)
	}
}

// promptPaste puts the first line of a bracketed paste into the focused
// field.
func (a *App) promptPaste(text string) {
	p := a.prompt
	f := p.fields[p.focus]
	if s := firstLine(text); s != "" {
		before := f.text
		f.insert(s)
		if f.text != before && p.onChange != nil {
			p.onChange(p.focus)
		}
	}
}

// promptClick handles a press on the prompt: a toggle flips, a field takes
// the focus.
func (a *App) promptClick(t ui.Target) {
	p := a.prompt
	if p == nil {
		return
	}
	switch {
	case t.Region == ui.InToggle && p.onToggle != nil:
		p.onToggle(t.Index)
	case t.Region == ui.InPrompt && t.Index >= 0 && t.Index < len(p.fields):
		p.focus = t.Index
	}
}
