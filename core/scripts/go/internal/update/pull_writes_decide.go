package update

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
)

// Which files the record of a pull's own writes names, and which edits made since the last step it does not.

// pullOwnIn is what both questions are asked of.
type pullOwnIn struct {
	Take   []pullStatusRow // what deliver would commit now
	Except map[string]bool // files deliver always commits, the state's ledgers and the mark of an apply in flight: never recorded
	Begun  bool            // there is a snapshot of this pull; Before is what it holds
	Before []pullStatusRow // changed when the pull began
	Named  map[string]bool // the paths of the record so far
	Keep   map[string]bool // named by this pull's own rows
	State  []string        // the pipeline's state paths; nil: not known
}

// staged: the file was changed when the pull began, no row of the pull names it, and only an entry that someone staged since brings
// it into the selection. What it holds is the operator's.
func (in pullOwnIn) staged(r pullStatusRow, before map[string]pullStatusRow) bool {
	b, dirty := before[r.Path]
	return in.Begun && dirty && !in.Keep[r.Path] && r.Index != b.Index
}

func (in pullOwnIn) before() map[string]pullStatusRow {
	at := map[string]pullStatusRow{}
	for _, r := range in.Before {
		at[r.Path] = r
	}
	return at
}

// pullOwnPaths is the paths the record names, each once, in the order of the selection.
func pullOwnPaths(in pullOwnIn) []string {
	before := in.before()
	var out []string
	seen := map[string]bool{}
	for _, r := range in.Take {
		if !in.Except[r.Path] && !seen[r.Path] && (in.Named[r.Path] || !in.staged(r, before)) {
			seen[r.Path] = true
			out = append(out, r.Path)
		}
	}
	return out
}

// pullEdited is a file that may hold an edit made since the pull's last step. With Dirty it was changed when the pull began, and is
// edited when it no longer holds Was; without, when what a commit would hold of it is not what the project's commit holds.
type pullEdited struct {
	Path  string
	Dirty bool
	Was   string
	Sure  bool // no comparison can acquit it: it came, went or was staged since the last step
	Came  bool // of a clean file: it came or went
}

// pullEditsFor is which files are asked about beside the changed ones that were clean when the pull began. Late: those that were
// changed then and that the pull's own rows name. Added: every file that git calls new, gone or renamed and that no
// row of the pull and no --whole names, and one changed then that only its staging would bring into the commit. An apply that was
// killed leaves its own files so: the next one is told of them and does not stop.
// Told: less such a staged one, for the step takes none.
type pullEditsFor struct {
	Late, Added, Told bool
	Whole             map[string]bool // of those of Added, less the ones the operator named with --whole
}

// pullGone: the row takes the file away: deleted, or the old name of a rename.
func pullGone(r pullStatusRow) bool {
	return strings.Contains(r.XY, "D") || strings.Contains(r.XY, "R") && strings.HasSuffix(r.Pair, "o")
}

// pullWrote: the record names the file.
func pullWrote(r pullWrites, path string) bool {
	for _, row := range r.Rows {
		if row.Path == path {
			return true
		}
	}
	return false
}

// pullEditedOf lists them. Without a snapshot of this pull, and when the state paths
// are not known, none is: a file of the project or of the pipeline could not be told from an edit.
func pullEditedOf(in pullOwnIn, ask pullEditsFor) []pullEdited {
	if !in.Begun || in.State == nil {
		return nil
	}
	was, seen := in.before(), map[string]bool{}
	left, there := map[string]bool{}, map[string]bool{}
	for _, r := range in.Take {
		left[r.Path], there[r.Path] = left[r.Path] || pullGone(r), there[r.Path] || r.XY[0] == '?'
	}
	var out []pullEdited
	for _, r := range in.Take {
		if in.Named[r.Path] || in.Except[r.Path] || seen[r.Path] {
			continue
		}
		before, dirty := was[r.Path]
		e := pullEdited{Path: r.Path, Dirty: dirty, Was: before.Work}
		if e.Was == "-" && !pullGone(before) {
			e.Was = "" // it was there, and what it held is not known
		}
		var passed bool
		switch staged := in.staged(r, was); {
		case staged:
			// A state file too: nothing but its staging brings it into the commit.
			e.Sure, passed = true, !ask.Added || ask.Told || ask.Whole[r.Path]
		case dirty:
			passed = !(ask.Late && in.Keep[r.Path])
		default:
			// One taken out of the index and still on disk is neither gone nor new.
			e.Came = (r.Pair != "-" || strings.ContainsAny(r.XY, "?ADRC")) && !(left[r.Path] && there[r.Path])
			e.Sure = e.Came || r.XY[0] != ' '
			// The update's own directory: its log, its gate reports and its ledgers are written after the last step.
			// No row and no directory answers for one that is gone: a step recorded it, or a person names it.
			passed = e.Came && (!ask.Added || ask.Whole[r.Path] || !left[r.Path] && (in.Keep[r.Path] || strings.HasPrefix(r.Path, ledgerDir)))
		}
		if passed || !(e.Dirty && e.Sure) && pullUnder(r.Path, in.State) {
			continue
		}
		seen[r.Path] = true
		out = append(out, e)
	}
	return out
}

// pullAbsorbed is a file whose content step takes as the pull's own although an earlier step did not leave it so.
// Was is "" when the record did not name the file.
type pullAbsorbed struct{ Path, Was, Now string }

// pullMovedOf is the recorded files that no longer hold what the record says.
func pullMovedOf(rows []pullWrite, held func(string) (string, error)) ([]pullAbsorbed, error) {
	var out []pullAbsorbed
	for _, r := range rows {
		now, err := held(r.Path)
		if err != nil {
			return nil, err
		}
		if now != r.Blob {
			out = append(out, pullAbsorbed{Path: r.Path, Was: r.Blob, Now: now})
		}
	}
	return out, nil
}

func pullAbsorbedNote(a pullAbsorbed, step string) string {
	return "NOTE pull-writes-absorbed " + a.said() + " by " + step
}

// pullMovedNote is the same file where a step refuses to take it.
func pullMovedNote(a pullAbsorbed) string { return "NOTE pull-writes-moved " + a.said() }

// pullBackNote tells of files that an apply wrote and in which git shows no change when it is run again.
func pullBackNote(files []string, list string) string {
	return fmt.Sprintf("NOTE pull-writes-put-back git shows no change any more in %d file(s) that the earlier apply wrote (put back, taken away, committed or ignored since), and this apply decides about them anew: %s (full list: %s)", len(files), pullSomeNames(files), list)
}

func (a pullAbsorbed) said() string {
	was := a.Was
	if was == "" {
		was = "none"
	}
	return base.ShownName(a.Path) + " recorded " + base.ShownName(was) + " now " + base.ShownName(a.Now)
}
