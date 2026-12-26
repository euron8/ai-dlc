package round

import "strings"

// MergeAdvDirRow is what the merge would say to one shard directory's path.
type MergeAdvDirRow struct {
	Dir   string // as it was given
	State string // MergeAdvDirOK, MergeAdvDirSkip or MergeAdvDirRefused
	Text  string // with a refusal: the merge's own words, on one line
}

const (
	MergeAdvDirOK      = "OK"      // placement and name are ones the merge takes
	MergeAdvDirSkip    = "SKIP"    // no `-p<M>` at the end of the name: not a convergence pass's directory
	MergeAdvDirRefused = "REFUSED" // the merge refuses it
)

// Line is the row as printed, with no newline.
func (r MergeAdvDirRow) Line() string {
	if r.State == MergeAdvDirRefused {
		return r.State + "\t" + r.Dir + "\t" + r.Text
	}
	return r.State + "\t" + r.Dir
}

// mergeAdvDirRow judges one path as a string, before the directory need exist.
func mergeAdvDirRow(dir string) MergeAdvDirRow {
	refused := func(text string) MergeAdvDirRow {
		return MergeAdvDirRow{dir, MergeAdvDirRefused, strings.NewReplacer("\t", " ", "\n", " ").Replace(text)}
	}
	at, refusal := mergeAdvPlacePlace(strings.TrimSuffix(dir, "/"))
	if refusal != "" {
		return refused(refusal)
	}
	if _, refusal = mergeAdvPlaceRecPaths(at); refusal != "" {
		return refused(refusal)
	}
	if artifact, _ := mergeAdvPlaceDerive(at.Base); artifact == "" {
		return MergeAdvDirRow{Dir: dir, State: MergeAdvDirSkip}
	}
	if _, _, refusal = mergeAdvPlaceName(at.Base); refusal != "" {
		return refused(refusal)
	}
	return MergeAdvDirRow{Dir: dir, State: MergeAdvDirOK}
}
