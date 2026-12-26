package record

import (
	"bytes"
	"errors"

	"ai-dlc/internal/base"
)

// ErrRetroCrossed: another writer changed the file at every attempt, so nothing was written.
var ErrRetroCrossed = errors.New("the file changed under every attempt to write it")

// RetroRewrite replaces a file that other programs write too, without a lock. decided is the file's bytes the
// caller decided on; next gives the new bytes for the bytes the file holds now, or an error when they no longer
// allow the change. The file is read again immediately before the write and written only when it still holds the
// bytes next was given; three attempts. An edit that lands between that last read and the rename is lost.
func RetroRewrite(w base.World, file string, decided []byte, next func(now []byte) ([]byte, error)) error {
	mode := uint32(0o644)
	if st, err := w.FS.Stat(file); err == nil && st.Mode&0o777 != 0 {
		mode = st.Mode & 0o777
	}
	on := decided
	for attempt := 0; attempt < 3; attempt++ {
		out, err := next(on)
		if err != nil {
			return err
		}
		now, err := w.FS.ReadFile(file)
		if err != nil {
			return err
		}
		if bytes.Equal(now, on) {
			// The write is a rename: made at the path the file really is, so a linked file stays a link.
			target, err := base.PhysicalPath(w.FS, w.Cwd, file)
			if err != nil {
				return err
			}
			return w.FS.WriteFile(target, out, mode)
		}
		on = now
	}
	return ErrRetroCrossed
}
