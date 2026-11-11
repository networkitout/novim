# Manual test checklist

Status: not yet run on Ubuntu.

Run every check on an Ubuntu 22.04 or later machine (or a container over SSH), with the
`dist/novim-linux-amd64` or `-arm64` binary from `make build`. Tick a box only after the check
passed; write what failed next to the box. Anything that fails becomes a follow-up task.

## GNOME Terminal on Ubuntu

- [ ] 1. Shift+arrows select; Ctrl+Shift+arrows select by word (note if the terminal drops them).
- [ ] 2. Ctrl+Left/Right and Alt+Left/Right move by word.
- [ ] 3. Ctrl+S, Ctrl+Q, Ctrl+C, Ctrl+Z do not freeze, kill or suspend the editor.
- [ ] 4. Mouse: click, drag, double-click, triple-click, wheel, tab click, menu click, scrollbar drag.
- [ ] 5. Copy in novim, paste into another application (OSC 52).
- [ ] 6. Terminal paste (Ctrl+Shift+V / Cmd+V) of a 200-line indented block arrives unchanged, as one undo step.
- [ ] 7. Resize the window continuously while editing a wrapped file.
- [ ] 8. Alt+1...9 and Alt+PageUp/PageDown switch tabs.
- [ ] 9. `kill <pid>`: prompt returns clean; reopening offers recovery.
- [ ] 10. Close the terminal window mid-edit (SIGHUP): reopening offers recovery.
- [ ] 11. Open a 4 MB source file and a 6 MB one: first highlighted, second not, both scroll smoothly.
- [ ] 12. Emoji, CJK and tab-indented lines: cursor, selection and mouse clicks line up.
- [ ] 13. Light and dark terminal themes: all text readable.
- [ ] 14. Option+Left / Option+Right (macOS Terminal.app and Ghostty send these as Alt+B / Alt+F) move by word.
- [ ] 15. Ctrl+Shift+Z redoes in a terminal with the kitty keyboard protocol; Ctrl+Y redoes everywhere.
- [ ] 16. F1 and F10, and Alt+H and Alt+M when the terminal keeps F1/F10 for itself.
- [ ] 17. `TERM=xterm-nosuchterm novim file` starts with the "Unknown terminal type" status message.
- [ ] 18. `printf 'a\nb\n' | novim -` shows the piped text and asks to save on quit.
- [ ] 19. A file containing escape sequences (`printf '\033[31mred\033[0m\n' > t; novim t`) shows `␛` glyphs and no colour change in the terminal.
- [ ] 20. A line longer than the window wraps; the cursor is visible at the right edge; the wheel scrolls through a one-line minified file.
- [ ] 21. Editing a file inside a Docker single-file bind mount saves ("written in place").
- [ ] 22. Edit a file, change it from another shell, press Ctrl+S: the dialog shows `[ Overwrite (Alt+O) ]  [ Reload (Alt+R) ]  [ Cancel ]`; typing letters does nothing; Enter cancels; Alt+R reloads and Ctrl+Z brings the edits back; Alt+O overwrites. In the recovery dialog (after `kill <pid>`, reopen), `d` does nothing and Alt+D discards.

## Saving byte for byte (any terminal on Ubuntu)

- [ ] 1. Create the files and keep copies:
  `printf 'a\n\n' > blank.txt; printf 'one\r\ntwo\r\n' > crlf.txt; printf 'no newline' > nofinal.txt; printf '\n' > lone.txt; for f in blank crlf nofinal lone; do cp $f.txt $f.orig; done`.
  Open each in novim and press Ctrl+S without changing anything, then quit. `for f in blank crlf nofinal lone; do cmp $f.txt $f.orig && echo $f same; done` prints "same" for all four.

## SSH from a Mac terminal

- [ ] 1. Shift+arrows select; Ctrl+Shift+arrows select by word (note if the terminal drops them).
- [ ] 2. Ctrl+Left/Right and Alt+Left/Right move by word.
- [ ] 3. Ctrl+S, Ctrl+Q, Ctrl+C, Ctrl+Z do not freeze, kill or suspend the editor.
- [ ] 4. Mouse: click, drag, double-click, triple-click, wheel, tab click, menu click, scrollbar drag.
- [ ] 5. Copy in novim, paste into another application (OSC 52).
- [ ] 6. Terminal paste (Ctrl+Shift+V / Cmd+V) of a 200-line indented block arrives unchanged, as one undo step.
- [ ] 7. Resize the window continuously while editing a wrapped file.
- [ ] 8. Alt+1...9 and Alt+PageUp/PageDown switch tabs.
- [ ] 9. `kill <pid>`: prompt returns clean; reopening offers recovery.
- [ ] 10. Close the terminal window mid-edit (SIGHUP): reopening offers recovery.
- [ ] 11. Open a 4 MB source file and a 6 MB one: first highlighted, second not, both scroll smoothly.
- [ ] 12. Emoji, CJK and tab-indented lines: cursor, selection and mouse clicks line up.
- [ ] 13. Light and dark terminal themes: all text readable.
- [ ] 14. Option+Left / Option+Right (macOS Terminal.app and Ghostty send these as Alt+B / Alt+F) move by word.
- [ ] 15. Ctrl+Shift+Z redoes in a terminal with the kitty keyboard protocol; Ctrl+Y redoes everywhere.
- [ ] 16. F1 and F10, and Alt+H and Alt+M when the terminal keeps F1/F10 for itself.
- [ ] 17. `TERM=xterm-nosuchterm novim file` starts with the "Unknown terminal type" status message.
- [ ] 18. `printf 'a\nb\n' | novim -` shows the piped text and asks to save on quit.
- [ ] 19. A file containing escape sequences (`printf '\033[31mred\033[0m\n' > t; novim t`) shows `␛` glyphs and no colour change in the terminal.
- [ ] 20. A line longer than the window wraps; the cursor is visible at the right edge; the wheel scrolls through a one-line minified file.
- [ ] 21. Editing a file inside a Docker single-file bind mount saves ("written in place").
- [ ] 22. Edit a file, change it from another shell, press Ctrl+S: the dialog shows `[ Overwrite (Alt+O) ]  [ Reload (Alt+R) ]  [ Cancel ]`; typing letters does nothing; Enter cancels; Alt+R reloads and Ctrl+Z brings the edits back; Alt+O overwrites. In the recovery dialog (after `kill <pid>`, reopen), `d` does nothing and Alt+D discards.
- [ ] 23. Dropped connection, without closing the window: edit a file over SSH and leave it unsaved. Then on the Mac kill the ssh client (`pkill -9 -f 'ssh .*<host>'` from another Mac terminal), or cut the network (turn Wi-Fi off) and wait for the server to drop the session (with `ClientAliveInterval` set, or up to the TCP timeout). Log in again: `ps -u $USER | grep novim` shows no novim left running, `ls ~/.local/state/novim/recovery/` shows a recovery file, and reopening the file offers recovery.

## Inside tmux

- [ ] 1. Shift+arrows select; Ctrl+Shift+arrows select by word (note if the terminal drops them).
- [ ] 2. Ctrl+Left/Right and Alt+Left/Right move by word.
- [ ] 3. Ctrl+S, Ctrl+Q, Ctrl+C, Ctrl+Z do not freeze, kill or suspend the editor.
- [ ] 4. Mouse: click, drag, double-click, triple-click, wheel, tab click, menu click, scrollbar drag.
- [ ] 5. Copy in novim, paste into another application (OSC 52).
- [ ] 6. Terminal paste (Ctrl+Shift+V / Cmd+V) of a 200-line indented block arrives unchanged, as one undo step.
- [ ] 7. Resize the window continuously while editing a wrapped file.
- [ ] 8. Alt+1...9 and Alt+PageUp/PageDown switch tabs.
- [ ] 9. `kill <pid>`: prompt returns clean; reopening offers recovery.
- [ ] 10. Close the terminal window mid-edit (SIGHUP): reopening offers recovery.
- [ ] 11. Open a 4 MB source file and a 6 MB one: first highlighted, second not, both scroll smoothly.
- [ ] 12. Emoji, CJK and tab-indented lines: cursor, selection and mouse clicks line up.
- [ ] 13. Light and dark terminal themes: all text readable.
- [ ] 14. Option+Left / Option+Right (macOS Terminal.app and Ghostty send these as Alt+B / Alt+F) move by word.
- [ ] 15. Ctrl+Shift+Z redoes in a terminal with the kitty keyboard protocol; Ctrl+Y redoes everywhere.
- [ ] 16. F1 and F10, and Alt+H and Alt+M when the terminal keeps F1/F10 for itself.
- [ ] 17. `TERM=xterm-nosuchterm novim file` starts with the "Unknown terminal type" status message.
- [ ] 18. `printf 'a\nb\n' | novim -` shows the piped text and asks to save on quit.
- [ ] 19. A file containing escape sequences (`printf '\033[31mred\033[0m\n' > t; novim t`) shows `␛` glyphs and no colour change in the terminal.
- [ ] 20. A line longer than the window wraps; the cursor is visible at the right edge; the wheel scrolls through a one-line minified file.
- [ ] 21. Editing a file inside a Docker single-file bind mount saves ("written in place").
- [ ] 22. Edit a file, change it from another shell, press Ctrl+S: the dialog shows `[ Overwrite (Alt+O) ]  [ Reload (Alt+R) ]  [ Cancel ]`; typing letters does nothing; Enter cancels; Alt+R reloads and Ctrl+Z brings the edits back; Alt+O overwrites. In the recovery dialog (after `kill <pid>`, reopen), `d` does nothing and Alt+D discards.
