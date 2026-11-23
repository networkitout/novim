package app

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/networkitout/novim/internal/fileio"
)

// saveActive saves the active tab to its file, then runs done when not nil.
// An unnamed or read-only tab opens Save as instead; a tab that is not
// UTF-8 is never saved. When the file changed on disk since it was loaded or
// saved, the user is asked first.
func (a *App) saveActive(done func()) {
	t := a.Active()
	switch {
	case t.NotUTF8:
		a.SetStatus(notUTF8Status(t))
		return
	case t.Ed.Path == "" || t.Ed.ReadOnly:
		a.saveAs(done)
		return
	}
	a.checkDisk(t, func() {
		if a.write(t, t.Ed.Path) && done != nil {
			done()
		}
	}, nil)
}

// checkDisk runs write unless t's file exists and changed on disk since it
// was loaded or saved. Then it asks whether to overwrite the file (write),
// reload it (which also closes any prompt) or cancel (running cancel when
// not nil). A file that no longer exists is simply written again. The
// dialog can appear while the user is typing, so Overwrite and Reload
// answer only to Alt+O and Alt+R (and a click); Enter and Esc cancel.
func (a *App) checkDisk(t *Tab, write, cancel func()) {
	path := t.Ed.Path
	if _, err := os.Stat(path); err != nil || !fileio.Changed(path, t.Stamp) {
		write()
		return
	}
	keys := map[string]string{btnOverwrite: "Alt+O", btnReload: "Alt+R", btnCancel: ""}
	a.askKeys(t.Name()+" changed on disk.", []string{btnOverwrite, btnReload, btnCancel}, keys, map[string]func(){
		btnOverwrite: write,
		btnReload: func() {
			a.closePrompt()
			a.reload(t)
		},
		btnCancel: cancel,
	})
}

// write saves t's text to path and reports whether it succeeded, showing
// the outcome in the status bar. On success path becomes t's file: its
// stamp is updated, the buffer is unmodified, its recovery files (for the
// old path and the new one) are removed and, after a Save as or for a
// read-only tab, the read-only state is checked again and the language is
// detected again.
func (a *App) write(t *Tab, path string) bool {
	ed := t.Ed
	name := filepath.Base(path)
	st, inPlace, err := a.save(path, ed.Text())
	switch {
	case errors.Is(err, fileio.ErrDamaged):
		a.SetStatus("Save failed — " + name + " on disk may be incomplete, save again: " + err.Error())
		return false
	case err != nil:
		a.SetStatus("Save failed: " + err.Error())
		return false
	}
	a.dropRecovery(t, ed.Path, path)
	if path != ed.Path || ed.ReadOnly {
		ed.Path = path
		ed.ReadOnly = !writable(path)
		t.StatusNote = ""
		if ed.ReadOnly {
			t.StatusNote = "read-only"
		}
		a.attachHighlighter(t)
	}
	t.Stamp = st
	ed.MarkSaved()
	if inPlace {
		a.SetStatus("Saved " + name + " (written in place)")
	} else {
		a.SetStatus("Saved " + name)
	}
	return true
}
