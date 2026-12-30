package record

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"

	regexp "ai-dlc/internal/base/lazyre"
)

// MergeSnapshotDir is the directory, inside a sprint's directory, that holds the bytes each merged pass
// reviewed, one file per artifact, named by the sha256 of its bytes and nothing else.
const MergeSnapshotDir = "adversarial-snapshots"

// mergeSnapshotIgnore is the directory's own ignore file: it keeps everything in it, itself included, out of git.
const (
	mergeSnapshotIgnore     = ".gitignore"
	mergeSnapshotIgnoreText = "*\n"
)

var mergeSnapshotName = regexp.MustCompile(`^[0-9a-f]{64}$`)

// MergeSnapshotIs says whether data are the bytes the name sha stands for.
func MergeSnapshotIs(sha string, data []byte) bool {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]) == sha
}

// MergeSnapshotPath is where the snapshot named sha stands under a sprint directory; ok is false for a name
// that is no sha256.
func MergeSnapshotPath(sprintDir, sha string) (path string, ok bool) {
	return sprintDir + "/" + MergeSnapshotDir + "/" + sha, mergeSnapshotName.MatchString(sha)
}

// errMergeSnapshotBytes is what a publish answers for bytes that are not the ones the name stands for.
var errMergeSnapshotBytes = errors.New("the bytes do not hash to the snapshot's name")
