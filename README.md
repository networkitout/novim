# novim

novim is a modeless terminal text editor for Linux (Ubuntu 22.04 and later) with the shortcuts of a
graphical editor: Ctrl+S saves, Ctrl+Z undoes, Shift+arrows select, and the mouse works. It has
tabs, a menu bar, find and replace, soft wrap, undo history and syntax highlighting. It is one
static binary with no runtime dependencies.

## Build and install

Building needs Go 1.25 or later.

```
make build      # dist/novim-linux-{amd64,arm64} and dist/novim-windows-{amd64,arm64}.exe (Windows untested)
make install    # copies dist/novim-linux-amd64 to /usr/local/bin/novim
```

`make install ARCH=arm64` installs the arm64 binary instead, and `make build VERSION=1.2.3` sets
the version that `novim --version` prints (default 0.1.0). `make test` runs `go vet` and the tests.

## Usage

```
novim [options] [file[:line[:col]] ...]
novim -            read standard input into an unnamed buffer
novim --version
novim --help
```

Each file opens in its own tab. With no arguments, novim opens one empty unnamed buffer. If a
literal file named `file:42` exists, it is opened rather than parsed as a line reference.

## Keyboard shortcuts

F1 (or Alt+H) shows this list inside the editor; F10 (or Alt+M) opens the menu bar.

| Command | Keys |
| --- | --- |
| New | Ctrl+N |
| Open... | Ctrl+O |
| Save | Ctrl+S |
| Save as... | Alt+S |
| Close tab | Ctrl+W |
| Quit | Ctrl+Q |
| Undo | Ctrl+Z |
| Redo | Ctrl+Y, Ctrl+Shift+Z |
| Cut | Ctrl+X |
| Copy | Ctrl+C |
| Paste | Ctrl+V |
| Select all | Ctrl+A |
| Find... | Ctrl+F |
| Find next | Ctrl+G, F3 |
| Find previous | Shift+F3 |
| Replace... | Ctrl+R |
| Go to line... | Ctrl+L |
| Line numbers, Soft wrap, Show whitespace | View menu (no key) |
| Keyboard shortcuts | F1, Alt+H |
| About novim | Help menu (no key) |
| Open menu | F10, Alt+M |
| Move by word | Ctrl+Left / Ctrl+Right, Alt+Left / Alt+Right, Alt+B / Alt+F |
| Start / end of line | Home / End, Ctrl+E (end) |
| Start / end of file | Ctrl+Home / Ctrl+End |
| Page up / down | PageUp / PageDown |
| Extend selection | Shift + any movement key |
| Delete word backward | Alt+Backspace |
| Indent / outdent | Tab / Shift+Tab |
| Switch to tab 1...9 | Alt+1 ... Alt+9 |
| Next / previous tab | Alt+PageDown / Alt+PageUp |
| Cancel | Esc |

Keys can be rebound in the `[keys]` section of the configuration file.

## Mouse

- Click places the cursor; Shift+click extends the selection.
- Dragging in the text selects; dragging above or below the text area scrolls.
- Double-click selects a word, triple-click selects a line; clicking a line number selects that line.
- The wheel scrolls the text.
- Clicking a tab switches to it; middle-clicking a tab closes it.
- Clicking a title in the menu bar opens its menu.
- Clicking or dragging the scrollbar scrolls.

## Clipboard

Copy and Cut go to novim's own clipboard and also to the terminal's clipboard through OSC 52, for
copies up to 100,000 bytes and only when novim has a terminal to write to; larger copies stay in
novim's own clipboard (and go to `wl-copy`/`xclip` when available). Inside
tmux this needs `set -g set-clipboard on`. When a desktop session is running and `wl-copy`/`wl-paste`
(Wayland) or `xclip` (X11) is installed, novim also uses the system clipboard through them. Ctrl+V
pastes novim's clipboard (the system clipboard when `wl-paste` or `xclip` is available on a desktop
session). To paste text from other applications, use the terminal's own paste (Ctrl+Shift+V, or
Cmd+V on a Mac); a pasted block is inserted as a single undo step.

## Files and safety

- **Atomic save.** novim writes a temporary file next to the target and renames it over the
  target, keeping the file's permissions and ownership. Symbolic links are followed and kept.
- **Writing in place.** When the atomic route is not possible (the directory is not writable, the
  file has several hard links, the new file could not be given the original's owner and group, as
  for a file owned by another user, or the file cannot be replaced by a rename, such as a
  single-file Docker bind mount), novim rewrites the file in place instead, and the status bar says
  "written in place". If an in-place write fails part way, the status bar warns that the file on
  disk may be incomplete.
- **Changed on disk.** If a file changed on disk since novim loaded or last saved it, saving asks
  whether to overwrite it (Alt+O), reload it (Alt+R) or cancel (Enter or Esc); the buttons can also
  be clicked. Plain letters do nothing in this question, so text typed while it appears is not
  taken as an answer. Reloading is one undoable edit: Ctrl+Z brings your changes back.
- **Not UTF-8.** A file that is not valid UTF-8 opens read-only and cannot be saved.
- **Size limit.** Files over 200 MB are refused.
- **Recovery files.** For every named tab with unsaved changes (except files that are read-only or not UTF-8), novim writes the text to
  `~/.local/state/novim/recovery/` (`$XDG_STATE_HOME/novim/recovery/` when that is set to an
  absolute path). The directory has mode 0700 and the files mode 0600. They are written about
  every 5 seconds while the text changes, and when novim is stopped by a signal (SIGHUP, SIGTERM,
  SIGINT) or panics. A recovery file is removed when the file is saved or the tab is unmodified
  again, and when you choose Don't save on quit. When a recovery file is found as you open the
  file, novim asks whether to Recover (R) or Discard (Alt+D) the unsaved text; the choice must be
  made, Esc does not dismiss the question.

## Configuration

An optional file at `$XDG_CONFIG_HOME/novim/config.toml` (default `~/.config/novim/config.toml`):

```toml
line_numbers = true
soft_wrap = true
show_whitespace = false
tab_width = 4
use_spaces = true

[keys]
"file.save" = ["Ctrl+S"]
"search.replace" = ["Ctrl+R"]
```

Toggling a View option reads the file again and changes only that setting, so edits made to the
file while novim runs are kept; it writes the file back in normal form, so comments in it are not
kept. A file that cannot be parsed is never overwritten (at startup the status bar warns and defaults
are used; when toggling, the change applies to this session only and the status bar says why); an
invalid entry in `[keys]` is reported at startup and only that binding keeps its default. Other
edits to the file take effect the next time novim starts.

## Known limitations

- Ctrl+Shift+Z is seen as Ctrl+Z (undo) by terminals without the kitty keyboard protocol.
- Some Mac terminals send Ctrl+A for Cmd+Left, which is Select all in novim.
- On macOS terminals, Alt shortcuts need "Option as Meta/Alt" enabled.
- While novim captures the mouse, the terminal's own selection needs Shift (Option on Mac).
- Unnamed buffers have no crash recovery.
- A byte-order mark or other zero-width character is preserved but invisible.
- Syntax colours are off above 5 MB and may lag a moment behind typing in large files.
- Search is plain text (no regular expressions).
