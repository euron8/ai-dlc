package update

import (
	"fmt"

	"ai-dlc/internal/base"
)

// pullMergeRow is one merge of an override: the file, the digest of its decision, the blobs of the text before it and after it, the
// release, and the project's commit then. After is "-" for a conflict until the override is stamped, and Head for a project with no commit.
type pullMergeRow struct{ Path, Digest, Before, After, Theirs, Head string }

// pullCarriage says whether the update carries a merge. Not known: the caller goes by what it did without this answer.
type pullCarriage int

const (
	pullCarryUnknown pullCarriage = iota
	pullCarryYes
	pullCarryNo
)

func pullMergeRowsParse(name string, text []byte) (out []pullMergeRow, err error) {
	lines, err := keyFields(name, text, 6, 6)
	if err != nil {
		return nil, err
	}
	for i, f := range lines {
		if !distIsID(f[2]) || f[3] != "-" && !distIsID(f[3]) || !distIsID(f[4]) || f[5] != "-" && !distIsID(f[5]) {
			return nil, fmt.Errorf("line %d of %s names no version of an override", i+1, base.ShownName(name))
		}
		out = append(out, pullMergeRow{f[0], f[1], f[2], f[3], f[4], f[5]})
	}
	return out, nil
}

func pullMergeRowsText(rows []pullMergeRow) (string, error) {
	out := ""
	for _, r := range rows {
		line, err := keyLine(r.Path, r.Digest, r.Before, r.After, r.Theirs, r.Head)
		if err != nil {
			return "", err
		}
		out += line
	}
	return out, nil
}

// pullMergeRowsAdd puts a merge last. One made anew takes the place of the earlier one, unless it found that one's change there already.
func pullMergeRowsAdd(rows []pullMergeRow, r pullMergeRow) (out []pullMergeRow) {
	for _, o := range rows {
		if o.Path == r.Path && o.Digest == r.Digest && r.Before == r.After {
			return rows
		}
		if o.Path != r.Path || o.Digest != r.Digest {
			out = append(out, o)
		}
	}
	return append(out, r)
}

// pullMergeOpen is the last merge of a file, if it is a conflict that is not settled yet, and -1 otherwise.
func pullMergeOpen(rows []pullMergeRow, path string) int {
	for i := len(rows) - 1; i >= 0; i-- {
		if rows[i].Path == path {
			if rows[i].After == "-" {
				return i
			}
			break
		}
	}
	return -1
}

// pullCarryOf joins the two readings of a merge: whether the file has it now, and whether the project had it before this update.
func pullCarryOf(now, before pullCarriage) pullCarriage {
	switch {
	case now != pullCarryYes:
		return now
	case before == pullCarryYes:
		return pullCarryNo
	case before == pullCarryNo:
		return pullCarryYes
	}
	return pullCarryUnknown
}
