package update

import (
	"bytes"
	"errors"
	"fmt"
	"path/filepath"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// applyMarkerRead reads the marker of the pull in flight. Only a marker that is not there is absent: one that
// cannot be read, is no plain file, or does not parse is an error naming it.
func applyMarkerRead(w base.World) (m applyMarker, present bool, err error) {
	at := record.StatefileApplyingPath(w)
	data, present, err := applyMarkerBytes(w, at)
	if err != nil || !present {
		return applyMarker{}, false, err
	}
	if m, err = applyMarkerParse(data); err != nil {
		return applyMarker{}, false, fmt.Errorf("the marker of the pull in flight, %s, cannot be taken: %w", base.ShownName(at), err)
	}
	return m, true, nil
}

func applyMarkerBytes(w base.World, at string) (data []byte, present bool, err error) {
	st, err := w.FS.Lstat(at)
	if base.NothingThere(err) {
		return nil, false, nil
	}
	if err == nil && !st.IsRegular {
		err = errors.New("it is not a plain file")
	}
	if err == nil {
		data, err = w.FS.ReadFile(at)
	}
	if err != nil {
		return nil, false, fmt.Errorf("the marker of the pull in flight, %s, cannot be read: %w", base.ShownName(at), err)
	}
	return data, true, nil
}

// applyMarkerWrite puts the marker in place whole, or leaves what was there, and reads it back. Where
// something that is no plain file stands at its path nothing is written.
func applyMarkerWrite(w base.World, m applyMarker) error {
	at := record.StatefileApplyingPath(w)
	data, err := applyMarkerPrint(m)
	if err != nil {
		return fmt.Errorf("the marker %s was not written: %w", base.ShownName(at), err)
	}
	if _, _, err := applyMarkerBytes(w, at); err != nil {
		return err
	}
	if err = w.FS.Mkdir(filepath.Dir(at), 0o755); err == nil {
		err = w.FS.WriteFile(at, data, 0o644)
	}
	if err != nil {
		return fmt.Errorf("the marker %s was not written: %w", base.ShownName(at), err)
	}
	if back, there, err := applyMarkerBytes(w, at); err != nil || !there || !bytes.Equal(back, data) {
		return fmt.Errorf("the marker %s does not read back as it was written", base.ShownName(at))
	}
	return nil
}
