package editor

import (
	"novim/internal/buffer"
	"novim/internal/history"
)

func editOf(p buffer.Pos, removed, inserted string) history.Edit {
	return history.Edit{Pos: p, Removed: removed, Inserted: inserted}
}
