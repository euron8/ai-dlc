package round

import (
	"fmt"
	"sort"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// mergeAdvSnapStage reads the bytes of each artifact a pass notarized and keeps those that hash to the sha it
// notarized, by sha. source gives the path of a stem's file, "" for none. A file that is gone or has changed is
// left out: the pass after this one then joins nothing, which refuses no merge. The error is a file that is there
// and could not be asked for or read.
func mergeAdvSnapStage(w base.World, pairs []mergeAdvDerivePair, source func(stem string) string) (map[string][]byte, error) {
	staged := map[string][]byte{}
	for _, p := range pairs {
		path := source(p.Stem)
		if path == "" {
			continue
		}
		st, err := w.FS.Stat(path)
		if mergePathGone(err) || err == nil && !st.IsRegular {
			continue
		}
		var data []byte
		if err == nil {
			data, err = w.FS.ReadFile(path)
		}
		if err != nil {
			return nil, fmt.Errorf("the reviewed file %s cannot be read: %w", path, err)
		}
		if record.MergeSnapshotIs(p.Sha, data) {
			staged[p.Sha] = data
		}
	}
	return staged, nil
}

// mergeAdvSnapPublish puts the staged bytes in the sprint directory's snapshots and returns a note for each
// file it could not write. With nothing staged it makes nothing.
func mergeAdvSnapPublish(w base.World, sprintDir string, staged map[string][]byte) (notes []string) {
	shas := make([]string, 0, len(staged))
	for sha := range staged {
		shas = append(shas, sha)
	}
	sort.Strings(shas)
	for _, sha := range shas {
		ignoreErr, err := record.MergeSnapshotPublish(w, sprintDir, sha, staged[sha])
		if ignoreErr != nil {
			notes = append(notes, "NOTE: "+sprintDir+"/"+record.MergeSnapshotDir+"/.gitignore was not written")
		}
		if err != nil {
			notes = append(notes, "NOTE: snapshot "+sha+" was not written; the next pass of this series joins nothing")
		}
	}
	return notes
}
