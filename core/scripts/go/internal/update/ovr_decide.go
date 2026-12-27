package update

import (
	"strings"

	"ai-dlc/internal/base"
)

// OvrKind is what was done to an override.
type OvrKind int

const (
	OvrMerge OvrKind = iota
	OvrStamp
	OvrRetire
)

// The states of an OvrRow. Unsure: the pull's change and the operator's cannot be told apart.
const (
	OvrMerged  = "merged"
	OvrStamped = "stamped"
	OvrRetired = "retired"
	OvrUnsure  = "unsure"
)

// OvrRow is one live row of the pull's record of the overrides it resolved: the blob before, the blob after,
// HEAD's, the state and the index entry then. "-" is no file and "?" is a side that is not known.
type OvrRow struct{ Path, Ours, Resolved, Head, State, Index string }

// ovrFacts is what is known when a write of an override is recorded.
type ovrFacts struct {
	kind      OvrKind
	before    string // the blob ahead of the write
	untouched bool   // before the write the file was HEAD's
	prior     *OvrRow
	// Taking the prior row's change out of the file as it was: the blob that leaves; a conflict; or neither, when a
	// blob is gone or a side is not known.
	without   string
	conflict  bool
	isHead    bool // without is HEAD's content
	unstamped bool // the file had gone back to before the prior row's stamp
	restored  bool // git wrote the file again after the prior row
	staged    bool // the index holds a version that is neither HEAD's nor the file's
}

// ovrNext is the operator's side and the state to record.
func ovrNext(f ovrFacts) (ours, state string) {
	state = map[OvrKind]string{OvrMerge: OvrMerged, OvrStamp: OvrStamped, OvrRetire: OvrRetired}[f.kind]
	switch {
	case f.untouched:
		ours = f.before
	case f.prior == nil:
		// The file already differed from HEAD and nothing says why. Ahead of a merge that is the operator's
		// side; ahead of a stamp it may hold a resolution made by hand.
		if ours = f.before; f.kind != OvrMerge {
			ours, state = "?", OvrUnsure
		}
	default:
		ours = f.prior.Ours
		switch {
		case f.kind == OvrRetire:
			if f.without == "" || !f.isHead {
				state = OvrUnsure
			}
		case f.without != "" && f.without == f.before:
			ours = f.before // the recorded change is not in the file
		case f.without != "":
			if f.kind == OvrMerge {
				ours = f.without
			}
			if f.prior.State == OvrUnsure {
				state = OvrUnsure
			}
		case !f.conflict || f.kind == OvrMerge:
			state = OvrUnsure
		case f.prior.State == OvrStamped && f.unstamped:
			ours = f.before // put back after that stamp, then edited on the resolved lines
		case f.prior.State == OvrUnsure || f.prior.State == OvrMerged && f.restored:
			state = OvrUnsure
		}
	}
	if state == OvrRetired && f.staged {
		state = OvrUnsure
	}
	return ours, state
}

// ovrBaseSHA is what the first base_sha line of an override says; "" for none.
func ovrBaseSHA(body []byte) string {
	for _, line := range sectLines(body) {
		if v, ok := strings.CutPrefix(sectSeen(string(line)), "base_sha:"); ok {
			return base.TrimLeftSpaceC(v)
		}
	}
	return ""
}

// ovrIndexEntry reads what `git ls-files -s --debug` says of one path: the blob and a stamp of when git last wrote
// the entry. No entry is "-" twice.
func ovrIndexEntry(out string) (blob, stamp string, ok bool) {
	if out == "" {
		return "-", "-", true
	}
	ctime, inode := "", ""
	for i, line := range strings.Split(out, "\n") {
		f := base.FieldsBlank(line)
		if i == 0 {
			if len(f) < 4 {
				return "", "", false
			}
			blob = f[1]
			continue
		}
		for j := 0; j+1 < len(f); j++ {
			switch {
			case j == 0 && f[j] == "ctime:":
				ctime = f[j+1]
			case f[j] == "ino:":
				inode = f[j+1]
			}
		}
	}
	return blob, ctime + "/" + inode, distIsID(blob) && ctime != "" && inode != ""
}
