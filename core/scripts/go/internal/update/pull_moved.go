package update

import (
	"fmt"

	"ai-dlc/internal/base"
)

// pullWritesCheck stops the step form ("apply", "deliver") when a file the pull wrote, or one it could take for its own, was
// edited since the pull's last step. note, when it is not "", is for the caller to print. A stop is a *pullRefused, for pullStop.
// again is the whole command the step was called by. apply asks this only when an apply has run since the snapshot.
func pullWritesCheck(p Proj, g pullGathered, k pullKept, pair pullPair, form, again string, whole ...string) (note string, err error) {
	if k.Writes.Theirs != pair.theirs {
		return pullUnrecordedNote, nil
	}
	moved, err := pullMoved(p, g, k.Snapshot, k.Writes.Rows, pullEditsFor{Added: form != "apply", Whole: pullSet(whole)})
	if err == nil && form == "apply" {
		moved, _, err = pullNotShipped(p, pair, g.Now, moved)
	}
	if err != nil {
		return "", &pullRefused{What: form + "-pull-writes-read", Exit: 2, Told: fmt.Sprintf("whether the pull's own files were edited could not be told: %v", err)}
	}
	if len(moved) == 0 {
		return "", nil
	}
	stop := &pullRefused{What: form + "-pull-writes-moved", Exit: 1}
	gone, listed := map[string]bool{}, map[string]bool{}
	for _, r := range g.Now {
		gone[r.Path] = gone[r.Path] || r.XY[0] == 'D'
		listed[r.Path] = listed[r.Path] || r.XY == "??"
	}
	var paths, back []string
	for _, m := range moved {
		stop.Rows = append(stop.Rows, pullMovedNote(m))
		if paths = append(paths, m.Path); form != "apply" && gone[m.Path] && m.Now != "-" && m.Now != "?" {
			back = append(back, m.Path)
		}
	}
	stop.Told = pullMovedWords(form, pair.from, pair.theirs, again, paths)
	was := pullPaths(k.Snapshot.Rows)
	for _, path := range back {
		commits := "its removal"
		switch {
		case was[path] && (g.Named.Keep[path] || g.Overrides.Take[path]):
			commits = "only what the update changed in it"
		case was[path] && listed[path]:
			commits = "it as it is on disk, with what you had changed in it before the update,"
		case listed[path]:
			commits = "it as it is on disk"
		}
		stop.Told += " " + base.ShownName(path) + " was taken out of git's index and is still on disk: the update commits " + commits + " once the record names it; `git --literal-pathspecs restore --staged -- <path>` puts it back as it was."
	}
	return "", stop
}
