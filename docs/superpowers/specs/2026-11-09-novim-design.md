# novim — design spec

Date: 2026-11-09
Status: awaiting review

## 1. Purpose

novim is a terminal text editor for Ubuntu 22.04 and later that replaces nano
and vim for someone whose muscle memory comes from GUI editors such as Apple
Notes and TextEdit. It is modeless. Selection, cut/copy/paste, undo and the
mouse behave the way they do in a GUI editor, as far as a terminal allows.

It must behave well wherever an Ubuntu shell is: a desktop terminal, an SSH
session from another machine (including a Mac), and inside tmux.

### Success criteria

- A GUI-editor user can open, edit, select, copy, paste, find, replace and save
  without reading any documentation.
- Every action is reachable three ways: a shortcut, the menu bar, and (where it
  makes sense) the mouse.
- A crash, a dropped SSH session or a failed save never loses or corrupts a
  file.
- It ships as one static binary with no runtime dependencies.

### Out of scope for version 1

Regex search, split panes, plugins, LSP or autocomplete, a file-browser
sidebar, saving through sudo, multiple cursors, editing non-UTF-8 files.

## 2. Technology

- Language: Go 1.25 or later (build-time only).
- Terminal library: `github.com/gdamore/tcell/v2` — key decoding, mouse,
  bracketed paste, simulation screen for tests.
- Syntax highlighting: `github.com/alecthomas/chroma/v2`.
- Display width and grapheme clustering: `github.com/rivo/uniseg`.
- Config parsing: `github.com/BurntSushi/toml`.
- Targets: static `linux/amd64` and `linux/arm64` binaries (`CGO_ENABLED=0`).
  It should also build and run on macOS for development, but macOS is not a
  supported target.

## 3. Interaction model

### 3.1 Principle

Modeless. Each Cmd shortcut from a Mac GUI editor maps to the same letter with
Ctrl, because Cmd never reaches a terminal program.

### 3.2 Default key bindings

| Command | Keys |
|---|---|
| Save | Ctrl+S |
| Save as | Alt+S |
| Quit | Ctrl+Q |
| New file | Ctrl+N |
| Open file | Ctrl+O |
| Close tab | Ctrl+W |
| Switch to tab N | Alt+1 … Alt+9 |
| Previous / next tab | Alt+PageUp / Alt+PageDown |
| Select all | Ctrl+A |
| Cut / Copy / Paste | Ctrl+X / Ctrl+C / Ctrl+V |
| Undo / Redo | Ctrl+Z / Ctrl+Y |
| Find | Ctrl+F |
| Find next / previous | Ctrl+G or F3 / Shift+F3 |
| Replace | Ctrl+R |
| Go to line | Ctrl+L |
| Move by character / line | Arrow keys |
| Move by word | Ctrl+Left/Right, Alt+Left/Right |
| Line start / end | Home / End |
| File start / end | Ctrl+Home / Ctrl+End |
| Page up / down | PageUp / PageDown |
| Extend selection | Shift + any movement key |
| Delete word backward | Alt+Backspace |
| Indent / outdent | Tab / Shift+Tab (on a selection: every selected line) |
| Open menu bar | F10 |
| Help | F1 |
| Cancel prompt, menu or selection | Esc |

Constraints that shaped the table:

- Ctrl+H is the same byte as Backspace in many terminals, so Replace is Ctrl+R.
- Ctrl+I is Tab and Ctrl+M is Enter; neither is bound separately.
- Ctrl+Shift+letter is indistinguishable from Ctrl+letter in most terminals, so
  Redo is Ctrl+Y.
- Ctrl+Tab never reaches terminal programs, so tab switching uses Alt.
- The terminal runs in raw mode: Ctrl+C, Ctrl+Z, Ctrl+S and Ctrl+Q do not
  interrupt, suspend or flow-control the process.

All bindings can be overridden in the config file (section 8).

### 3.3 Editing behaviour

- Typing or pasting while a selection exists replaces the selection.
- Backspace or Delete with a selection deletes the selection.
- Left / Right with a selection (no Shift) collapses to that end of the
  selection.
- Cut or Copy with no selection acts on the whole current line.
- Enter keeps the indentation of the current line.
- Tab inserts spaces or a tab character according to the file's detected
  indent style; default for new files is 4 spaces.
- Consecutive typing groups into one undo step; a pause over one second, a
  cursor movement, or a different kind of edit starts a new step.
- Replace all is one undo step.

### 3.4 Clipboard

- Copy and Cut write to (a) novim's internal clipboard, always; (b) the system
  clipboard through an OSC 52 escape sequence; (c) `wl-copy` or `xclip`, when
  `WAYLAND_DISPLAY` or `DISPLAY` is set and the tool is on `PATH`.
- Inside tmux, the OSC 52 sequence is sent as-is; tmux forwards it when
  `set-clipboard on` is configured. The help screen says so.
- Ctrl+V pastes the internal clipboard. When a local display is available and
  `wl-paste` or `xclip` is installed, Ctrl+V reads the system clipboard
  instead, falling back to the internal clipboard on any error.
- Text pasted by the terminal itself (Ctrl+Shift+V, Cmd+V, middle-click) arrives
  through bracketed paste and is inserted verbatim as one undo step, with no
  auto-indent applied.

### 3.5 Mouse

- Click: place cursor. Shift+click: extend selection to the click.
- Drag: select; dragging past the top or bottom edge auto-scrolls.
- Double-click: select word. Triple-click: select line.
- Wheel: scroll three lines per notch.
- Click on a tab: switch. Middle-click on a tab: close.
- Click on a menu title or item: open or run. Click on the scrollbar: jump;
  drag on it: scroll.
- Click on a dialog button or toggle: activate.

While novim captures the mouse, the terminal's own text selection requires
holding Shift (Option in Mac terminals). The help screen says so.

## 4. Screen layout

```
 File  Edit  Search  View  Help                              novim
 nginx.conf ● │ notes.txt │ deploy.sh
  1 │ server {                                                    ▲
  2 │     listen 80;                                              █
  3 │     server_name example.com;                                █
  4 │ }                                                           ░
  5 │                                                             ▼
 Find: listen▏            2 of 5    [Aa] [Word]    Enter=next  Esc
 nginx.conf ● modified      Ln 2, Col 12    UTF-8  LF  Spaces:4  nginx
```

Rows, top to bottom:

1. **Menu bar** — File, Edit, Search, View, Help. Each item shows its shortcut.
   Below 40 columns it collapses to a single `≡` menu.
2. **Tab bar** — one tab per open file; `●` marks unsaved changes. Hidden when
   only one file is open. Tabs that do not fit scroll horizontally, keeping the
   active tab visible.
3. **Text area** — line-number gutter on the left, one-column scrollbar on the
   right.
4. **Prompt row** — shown only while a prompt is active.
5. **Status bar** — file name and modified marker, `Ln, Col`, encoding, line
   ending, indent style, language. Transient messages replace the left part for
   three seconds. On narrow terminals fields drop from the right.

### 4.1 Menus

- File: New, Open, Save, Save as, Close tab, Quit.
- Edit: Undo, Redo, Cut, Copy, Paste, Select all.
- Search: Find, Find next, Find previous, Replace, Go to line.
- View: Line numbers, Soft wrap, Show whitespace (each a toggle).
- Help: Keyboard shortcuts, About.

In an open menu: arrows move, Enter runs, Esc closes, Left/Right move between
menus.

### 4.2 Prompts and dialogs

- **Find** — incremental; all matches are highlighted and the status shows
  "n of m". Enter: next. Shift+Enter: previous. Toggles: case-sensitive
  (default off), whole word (default off). Search wraps around. Esc closes and
  leaves the cursor at the current match.
- **Replace** — Find field plus a Replace field (Tab moves between them).
  Enter: replace current match and go to the next. Alt+A: replace all.
  Ctrl+G: skip. If a selection spanning more than one line exists when Replace
  opens, replacement is limited to the selection.
- **Go to line** — accepts `line` or `line:col`; out-of-range values clamp.
- **Open** and **Save as** — a path field with Tab completion; `~` expands.
  Opening a file that is already open switches to its tab. Opening a path that
  does not exist creates an empty, unsaved buffer with that name.
- **Unsaved changes** (on close tab or quit) — Save / Don't save / Cancel,
  answered with S, D, Esc or a click. On quit it is asked once per modified
  tab.
- **Changed on disk** (on save) — Overwrite / Reload / Cancel.
- **Help** — full-screen scrollable shortcut list generated from the keymap;
  Esc closes.

### 4.3 View options

- Line numbers: default on.
- Soft wrap: default on; wraps at word boundaries. Up/Down move by visual row.
- Show whitespace: default off.
- Colours: use the terminal's 16-colour palette and default foreground and
  background, so the editor matches light and dark terminals. Syntax styles map
  chroma token types onto those 16 colours.

## 5. Architecture

Go module `novim`, packages under `internal/`. Only `ui` and `app` import
tcell.

| Package | Responsibility | Depends on |
|---|---|---|
| `buffer` | Text as a slice of lines; positions; insert and delete of ranges; display-width helpers | — |
| `history` | Undo/redo stacks of reversible edits; grouping | `buffer` |
| `editor` | One document: buffer, history, cursor, selection anchor, scroll offset, modified flag, file metadata; every editing command | `buffer`, `history` |
| `search` | Find all matches, next/previous from a position, replace | `buffer` |
| `highlight` | Language detection by file name; styled spans per line; per-line cache invalidated from the first edited line down | chroma |
| `clipboard` | Internal store, OSC 52 encoder, external tool fallback | — |
| `fileio` | Load, atomic save, change detection, recovery files | — |
| `keymap` | Command names, default bindings, config overrides; single source for keys, menus and help | — |
| `config` | Load and save `config.toml` | toml |
| `ui` | Rendering of each screen region and mouse hit-testing | tcell, `editor`, `highlight` |
| `app` | Event loop, tab list, dialog state, command dispatch | all |

`cmd/novim/main.go` parses arguments and starts `app`.

### 5.1 Core types

- `buffer.Pos{Line, Col}` — `Col` is a byte offset into the line; helpers
  convert to and from display columns and step by grapheme cluster.
- `buffer.Buffer` — `Insert(pos, text) Pos`, `Delete(from, to) string`,
  `Line(i)`, `LineCount()`, `Text(from, to)`.
- `history.Edit{Pos, Removed, Inserted, CursorBefore, CursorAfter}` — applying
  and inverting an edit is symmetric.
- `editor.Editor` — exposes commands as methods (`MoveWordLeft(extend bool)`,
  `InsertText(s)`, `Cut()`, `IndentSelection()`, …). No terminal knowledge.
- `keymap.Command` — a string identifier such as `file.save`; `app` holds the
  table from command to handler.

### 5.2 Data flow

tcell event → `keymap` resolves it to a command (or `ui` hit-testing resolves a
mouse event to a command plus position) → `app` routes it to the active dialog
if one is open, otherwise to the active `editor` → the editor mutates the
buffer through `history` → `app` asks `ui` to redraw.

### 5.3 Deliberate simplifications

- Slice of lines rather than a rope or piece table.
- Files larger than 5 MB open with highlighting off; the status bar says so.
- Files larger than 200 MB are refused with a message.
- Non-UTF-8 files (invalid UTF-8 or NUL bytes) open read-only with a warning.

## 6. File safety

- **Atomic save** — write to a temporary file in the same directory, `fsync`,
  copy mode (and owner when permitted) from the original, then `rename` over
  it. If the directory is not writable but the file is, fall back to writing in
  place and say so in the status bar.
- **Symlinks** — save writes to the link's target, leaving the link intact.
- **Read-only files** — indicated in the status bar on open; Save offers
  Save as.
- **External change** — modification time and size are recorded on load and
  save and checked before each save.
- **Recovery** — while a buffer is modified, its content is written every five
  seconds (when changed) to
  `$XDG_STATE_HOME/novim/recovery/` (default `~/.local/state/novim/recovery/`),
  named by a hash of the absolute path. It is deleted on save or on a clean
  close. On open, if a recovery file exists and differs from the file on disk,
  novim asks Recover / Discard.
- **Line endings** — LF or CRLF is detected on load and preserved. A missing
  final newline is preserved; new files end with a newline.
- **Terminal restore** — on normal exit, panic, SIGTERM and SIGHUP, novim
  disables mouse capture and bracketed paste and leaves the alternate screen.
  On SIGHUP and SIGTERM it writes recovery files first.

## 7. Command line

```
novim [options] [file[:line[:col]] ...]
novim -            read standard input into an unnamed buffer
novim --version
novim --help
```

Each file opens in its own tab. With no arguments, novim opens one empty
unnamed buffer. If a literal file named `file:42` exists, it is opened rather
than parsed as a line reference.

## 8. Configuration

Optional file at `$XDG_CONFIG_HOME/novim/config.toml` (default
`~/.config/novim/config.toml`):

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

Toggling a View option writes it back to this file. A malformed file produces a
status-bar warning and defaults are used; novim never refuses to start because
of it.

## 9. Error handling

- All file errors appear in the status bar or a dialog with the operating
  system's message; none exits the editor.
- A failed save leaves the buffer marked modified and the original file
  untouched.
- Clipboard tool failures are silent; the internal clipboard always works.
- A panic is recovered at the top of the event loop: recovery files are written,
  the terminal is restored, and the stack trace is printed afterwards.

## 10. Testing

- `buffer`, `history`, `editor`, `search`, `keymap`, `config`: unit tests,
  written test-first. Include multi-byte, wide and combining characters, CRLF
  files, and empty files.
- `fileio`: tests against a temporary directory covering atomic save,
  read-only files, symlinks, external change and recovery.
- `clipboard`: OSC 52 encoding tested against known output; external tools
  tested through an injectable command runner.
- `ui` and `app`: tcell `SimulationScreen` tests that inject key and mouse
  events and assert on rendered cells and resulting buffer state.
- Manual checklist (kept in `docs/manual-test.md`) run before a release in
  GNOME Terminal, over SSH from a Mac terminal, and inside tmux: Shift+arrow
  selection, Ctrl+arrow movement, mouse selection, OSC 52 copy, bracketed
  paste, resize, terminal restore after `kill`.

## 11. Build and distribution

- `make build` produces `dist/novim-linux-amd64` and `dist/novim-linux-arm64`.
- `make test` runs `go test ./...` and `go vet ./...`.
- Install is copying the binary to `/usr/local/bin/novim`. A `.deb` package is
  a later addition.

## 12. Suggested build order

Each stage leaves a usable program.

1. `buffer`, `history`, `editor` with tests.
2. Minimal `app` and `ui`: open, type, move, save, quit; terminal restore.
3. Selection, clipboard, undo/redo, mouse.
4. Prompts: find, replace, go to line, open, save as, unsaved-changes dialog.
5. Tabs and command-line arguments.
6. Menu bar and help screen.
7. Syntax highlighting, soft wrap, view options, config file.
8. File-safety hardening: external change, recovery files, signals.
9. Build targets and manual test pass.

## 13. Changes made during implementation

- Go 1.25 is required, and the dependencies are tcell v2.13.10, chroma v2.27.0,
  uniseg v0.4.7 and BurntSushi/toml v1.6.0; go-runewidth was dropped.
- Extra default keys: Alt+B and Alt+F (word movement), Ctrl+E (end of line),
  Ctrl+Shift+Z (redo), Alt+H (help) and Alt+M (menu).
- Control characters are shown as glyphs.
- The line-number gutter is as wide as the digits of the highest line number plus 4 columns.
- Save falls back to writing in place for hard-linked files and when the rename
  fails, and reports when the file on disk may be incomplete.
- A file that is not UTF-8 opens read-only and cannot be saved.
- Save as refuses a path that is open in another tab.
- A missing file is recreated on save without a prompt.
- Highlighting runs in the background (synchronously up to 16 KB).
- `-` with no pipe opens an empty tab.
- An unknown TERM falls back to xterm-256color.
- The recovery dialog has no Cancel: Esc does nothing, so the recovery file is
  kept until Recover or Discard is chosen.
- SIGINT is handled like SIGTERM.
- A config file that cannot be parsed is never rewritten (the status bar warns and
  defaults are used); an invalid entry in `[keys]` is reported at startup and only
  that binding keeps its default.
