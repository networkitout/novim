package editor

import (
	"github.com/networkitout/novim/internal/buffer"
	"github.com/networkitout/novim/internal/history"
)

func editOf(p buffer.Pos, removed, inserted string) history.Edit {
	return history.Edit{Pos: p, Removed: removed, Inserted: inserted}
}
