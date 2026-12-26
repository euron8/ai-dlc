package round

import "ai-dlc/internal/base"

// JoinLaneCopiesKept says whether a shard directory is a lane round's whose lanes edit section copies: round
// one's directory beside it still holds a split manifest and a numbered section copy. It is false as well when
// that cannot be looked at: a caller that must tell the two apart asks JoinLaneCopiesAt.
func JoinLaneCopiesKept(w base.World, dir string) bool {
	_, kept := JoinLaneCopiesDir(w, dir)
	return kept
}

// JoinLaneCopiesDir is JoinLaneCopiesKept with the place: sections is the directory of round one's section
// copies, whose split manifest names the document; it is "" when kept is false. It too is false for a place that
// cannot be looked at, which JoinLaneCopiesAt tells.
func JoinLaneCopiesDir(w base.World, dir string) (sections string, kept bool) {
	sections, err := JoinLaneCopiesAt(w, dir)
	return sections, err == nil && sections != ""
}

// JoinLaneCopiesAt is the directory of round one's section copies, "" when none are kept for a lane round in dir.
// The error is a place that cannot be looked at.
func JoinLaneCopiesAt(w base.World, dir string) (at string, err error) {
	sections, ok := joinNameCopies(dir)
	if !ok {
		return "", nil
	}
	if is, err := joinIsFile(w, sections+"/.manifest"); err != nil || !is {
		return "", err
	}
	names, err := w.FS.ReadDir(sections)
	if err != nil {
		return "", err
	}
	for _, n := range names {
		if !joinNameSection(n) {
			continue
		}
		if is, err := joinIsFile(w, sections+"/"+n); err != nil {
			return "", err
		} else if is {
			return sections, nil
		}
	}
	return "", nil
}
