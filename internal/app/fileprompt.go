package app

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/networkitout/novim/internal/buffer"
	"github.com/networkitout/novim/internal/fileio"
	"github.com/networkitout/novim/internal/keymap"
)

// maxCandidates is how many completion candidates are listed.
const maxCandidates = 8

// expandHome replaces a leading "~" or "~/" with the home directory. Other
// paths, and every path when the home directory is unknown, are returned
// unchanged.
func expandHome(p string) string {
	if p != "~" && !strings.HasPrefix(p, "~/") {
		return p
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return p
	}
	return home + p[1:]
}

// resolvePath is the absolute path that text typed in a path prompt names;
// relative paths are resolved against the working directory.
func resolvePath(text string) string {
	p := expandHome(text)
	if abs, err := filepath.Abs(p); err == nil {
		return abs
	}
	return p
}

// completePath completes the last element of input from the entries of
// the directory it names. The input is extended to the longest common
// prefix of the matching names, and to the whole name, plus "/" for a
// directory, when there is one match. candidates are the matching names,
// directories ending in "/", at most maxCandidates of them followed by "…"
// when there are more. Hidden entries match only a prefix starting with
// ".". A directory that does not exist is never read; listing errors give
// no candidates. Names that are not valid UTF-8 or hold control characters
// cannot be typed and never match.
func completePath(input string) (completed string, candidates []string) {
	if input == "~" {
		return "~/", nil
	}
	dirPart, base := "", input
	if i := strings.LastIndexByte(input, '/'); i >= 0 {
		dirPart, base = input[:i+1], input[i+1:]
	}
	dir := expandHome(dirPart)
	if dir == "" {
		dir = "."
	}
	if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
		return input, nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return input, nil
	}
	var names []string // directories end in "/"
	for _, e := range entries {
		n := e.Name()
		if !strings.HasPrefix(n, base) || (strings.HasPrefix(n, ".") && !strings.HasPrefix(base, ".")) {
			continue
		}
		if !utf8.ValidString(n) || strings.ContainsFunc(n, buffer.IsControl) {
			continue
		}
		if isDirEntry(dir, e) {
			n += "/"
		}
		names = append(names, n)
	}
	if len(names) == 0 {
		return input, nil
	}
	completed = input
	if len(names) == 1 {
		completed = dirPart + names[0]
	} else if p := commonPrefix(names); len(p) > len(base) {
		completed = dirPart + p
	}
	if len(names) > maxCandidates {
		names = append(names[:maxCandidates], "…")
	}
	return completed, names
}

// isDirEntry reports whether e, an entry of dir, is a directory or a
// symbolic link to one.
func isDirEntry(dir string, e fs.DirEntry) bool {
	if e.IsDir() {
		return true
	}
	if e.Type()&fs.ModeSymlink == 0 {
		return false
	}
	fi, err := os.Stat(filepath.Join(dir, e.Name()))
	return err == nil && fi.IsDir()
}

// commonPrefix is the longest common prefix of names, cut to whole runes.
func commonPrefix(names []string) string {
	p := names[0]
	for _, s := range names[1:] {
		n := 0
		for n < len(p) && n < len(s) && p[n] == s[n] {
			n++
		}
		p = p[:n]
	}
	for p != "" && !utf8.ValidString(p) {
		p = p[:len(p)-1]
	}
	return p
}

// startDir is the active file's directory, or the working directory for an
// unnamed buffer, ending in "/"; "" when it cannot be found.
func (a *App) startDir() string {
	var dir string
	if path := a.Active().Ed.Path; path != "" {
		dir = filepath.Dir(resolvePath(path))
	} else if wd, err := os.Getwd(); err == nil {
		dir = wd
	}
	if dir != "" && !strings.HasSuffix(dir, "/") {
		dir += "/"
	}
	return dir
}

// openPathPrompt opens a prompt with one path field holding text, the
// cursor at its end and nothing selected. Tab completes the path; Enter
// passes the text, unless empty, to submit, which closes the prompt when it
// succeeds. onKey, when not nil, gets the other keys first.
func (a *App) openPathPrompt(kind promptKind, label, text, hint string, submit func(text string),
	onKey func(name string, cmd keymap.Command) bool) {
	a.closePrompt()
	p := &prompt{
		kind:   kind,
		label:  label,
		fields: []*field{{text: text, cur: len(text)}},
		hint:   hint,
	}
	p.onChange = func(int) { p.info = "" }
	p.onKey = func(name string, cmd keymap.Command) bool {
		f := p.fields[0]
		switch {
		case name == "Tab":
			completed, cands := completePath(f.text)
			if completed != f.text {
				*f = field{text: completed, cur: len(completed)}
			}
			p.info = ""
			if len(cands) > 1 {
				p.info = strings.Join(cands, "  ")
			}
		case name == "Enter":
			if f.text != "" {
				submit(f.text)
			}
		case onKey != nil:
			return onKey(name, cmd)
		default:
			return false
		}
		return true
	}
	a.prompt = p
}

// openFile opens the Open prompt, starting in the active file's directory.
func (a *App) openFile() {
	a.openPathPrompt(promptOpen, "Open", a.startDir(), "Enter=open  Tab=complete  Esc", func(text string) {
		if err := a.Open(resolvePath(text), 0, 0); err != nil {
			a.SetStatus("Cannot open " + text + ": " + err.Error())
			return
		}
		a.closePrompt()
	}, nil)
}

// notUTF8Status is the message shown when saving a tab that was opened
// read-only because the file is not UTF-8: its text has replacement
// characters where the original bytes were, so it is never written.
func notUTF8Status(t *Tab) string {
	return "Cannot save: " + t.Name() + " is not UTF-8 (opened read-only)"
}

// saveAs opens the Save as prompt for the active tab, holding its full
// path, or the working directory for an unnamed buffer. done, when not
// nil, runs after the tab was saved; cancelling anywhere drops it.
func (a *App) saveAs(done func()) {
	t := a.Active()
	if t.NotUTF8 {
		a.SetStatus(notUTF8Status(t))
		return
	}
	text := a.startDir()
	if t.Ed.Path != "" {
		text = resolvePath(t.Ed.Path)
	}
	a.openPathPrompt(promptSaveAs, "Save as", text, "Enter=save  Tab=complete  Esc",
		func(text string) { a.submitSaveAs(t, resolvePath(text), done) },
		func(name string, cmd keymap.Command) bool {
			switch cmd {
			case "file.save": // saving from the Save as prompt means this path
				a.submitSaveAs(t, resolvePath(a.prompt.fields[0].text), done)
			case "file.saveas":
			default:
				return false
			}
			return true
		})
}

// submitSaveAs saves t to path from the Save as prompt. A path open in
// another tab, or that is not a regular file, is refused. Any other
// existing file is overwritten only after confirmation, except t's own
// writable file, which gets the changed-on-disk check of a plain save. The
// prompt stays open, with the typed path, when the save fails or is refused.
func (a *App) submitSaveAs(t *Tab, path string, done func()) {
	name := filepath.Base(path)
	for _, o := range a.tabs {
		if o != t && o.Ed.Path != "" && samePath(o.Ed.Path, path) {
			a.SetStatus(name + " is open in another tab")
			return
		}
	}
	write := func() {
		if a.write(t, path) {
			a.closePrompt()
			if done != nil {
				done()
			}
		}
	}
	fi, err := os.Stat(path)
	own := t.Ed.Path != "" && samePath(t.Ed.Path, path)
	switch {
	case err != nil: // missing (or unreadable: the save reports it)
		write()
	case !fi.Mode().IsRegular():
		a.SetStatus("Save failed: " + fileio.ErrNotRegular.Error())
	case own && !t.Ed.ReadOnly:
		a.checkDisk(t, write, a.closePrompt)
	default:
		a.ask(name+" exists. Overwrite?", []string{btnOverwrite, btnCancel}, map[string]func(){
			btnOverwrite: write,
			btnCancel:    a.closePrompt,
		})
	}
}

// samePath reports whether p and q name the same file: the same absolute
// path, or two existing paths to one file (a symbolic or hard link).
func samePath(p, q string) bool {
	if resolvePath(p) == resolvePath(q) {
		return true
	}
	fp, err := os.Stat(p)
	if err != nil {
		return false
	}
	fq, err := os.Stat(q)
	return err == nil && os.SameFile(fp, fq)
}

// writable reports whether path can be opened for writing.
func writable(path string) bool {
	f, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		return false
	}
	f.Close()
	return true
}
