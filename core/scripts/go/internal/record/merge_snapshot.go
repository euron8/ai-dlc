package record

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"

	"ai-dlc/internal/base"
)

// MergeSnapshotRead returns the snapshot named sha under a sprint directory; ok is false when there is none,
// when no regular file stands there, and when the bytes there do not hash to the name. The error is a file that
// is there and could not be asked for or read.
func MergeSnapshotRead(w base.World, sprintDir, sha string) (data []byte, ok bool, err error) {
	p, ok := MergeSnapshotPath(sprintDir, sha)
	if !ok {
		return nil, false, nil
	}
	st, err := w.FS.Stat(p)
	if base.NothingThere(err) || err == nil && !st.IsRegular {
		return nil, false, nil
	}
	if err == nil {
		data, err = w.FS.ReadFile(p)
	}
	if err != nil {
		return nil, false, fmt.Errorf("the snapshot %s cannot be read: %w", base.ShownName(p), err)
	}
	if !MergeSnapshotIs(sha, data) {
		return nil, false, nil
	}
	return data, true, nil
}

// MergeSnapshotPublish puts data under its name in the sprint directory's snapshot directory, which it makes
// when absent. A file already there with the same bytes is left alone and one with other bytes is
// replaced, as is one that cannot be read. The ignore file is written only when there is none. ignoreErr: the
// ignore file was not written; err: the snapshot was not. Neither undoes the other.
func MergeSnapshotPublish(w base.World, sprintDir, sha string, data []byte) (ignoreErr, err error) {
	p, ok := MergeSnapshotPath(sprintDir, sha)
	if !ok || !MergeSnapshotIs(sha, data) {
		return nil, errMergeSnapshotBytes
	}
	dir := sprintDir + "/" + MergeSnapshotDir
	mkErr := w.FS.Mkdir(dir, 0o755)
	ignore := dir + "/" + mergeSnapshotIgnore
	if _, serr := w.FS.Stat(ignore); errors.Is(serr, fs.ErrNotExist) {
		ignoreErr = w.FS.WriteFile(ignore, []byte(mergeSnapshotIgnoreText), 0o644)
	} else if serr != nil {
		ignoreErr = serr
	}
	if mkErr != nil {
		return ignoreErr, mkErr
	}
	if have, ok, _ := MergeSnapshotRead(w, sprintDir, sha); ok && bytes.Equal(have, data) {
		return ignoreErr, nil
	}
	return ignoreErr, w.FS.WriteFile(p, data, 0o644)
}
