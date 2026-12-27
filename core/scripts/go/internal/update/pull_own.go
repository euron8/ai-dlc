package update

import (
	"fmt"

	"ai-dlc/internal/base"
)

// pullOwn takes what this pull resolved in an override before its first apply out of the snapshot's rows: the operator's side
// is the file without it. side is the record of these overrides.
func pullOwn(p Proj, rows []pullStatusRow) (out []pullStatusRow, side []pullOverride, err error) {
	live, err := OvrLive(p)
	if err != nil {
		return nil, nil, err
	}
	out = append(out, rows...)
	at := map[string]int{}
	for i, r := range out {
		at[r.Path] = i
	}
	for _, r := range live {
		i, dirty := at[r.Path]
		if !dirty {
			continue
		}
		f := pullOwnFacts{Row: r, Snap: out[i]}
		if pullOwnAsked(r, f.Snap) {
			there, err := pullBlobsThere(p, f.Snap.Work, r.Resolved, r.Ours)
			if err == nil && there {
				f.Without, f.How, err = pullMerge3(p, f.Snap.Work, r.Resolved, r.Ours)
			}
			if err == nil && f.How == pullMergeConflict {
				f.Restored, err = OvrRestored(p, r)
			}
			if err != nil {
				return nil, nil, fmt.Errorf("%s: %w", base.ShownName(r.Path), err)
			}
		}
		state, work := pullOwnState(f)
		if state == "" {
			continue
		}
		if work != "" {
			out[i].Work = work
		}
		side = append(side, pullOverride{Path: r.Path, State: state, Head: r.Head})
	}
	return out, side, nil
}
