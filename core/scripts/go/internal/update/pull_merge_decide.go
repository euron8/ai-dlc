package update

import (
	"fmt"
	"slices"
	"strings"

	"ai-dlc/internal/base"
)

// The pull's change to a file the operator had edited before the pull, alone. Every version is in the repository's
// form: the operator's side is the content before the pull, the pull's side is the file now, and their difference is
// put on HEAD's version.

// pullMergeHow is how a three-way merge ended.
type pullMergeHow int

const (
	pullMergeNone     pullMergeHow = iota // it was not made
	pullMergeClean                        //
	pullMergeConflict                     // both sides changed the same lines
	pullMergeBinary                       // a version holds a NUL byte: it is not taken for text
)

// pullEntry is what a tree or the index holds at a path. No Mode: nothing.
type pullEntry struct{ Path, Mode, Blob string }

func (e pullEntry) plain() bool { return e.Mode == "100644" || e.Mode == "100755" }

// pullEntries reads `git ls-files -s -z`, or with tree `git ls-tree -r -z`. unmerged are the paths of an index that
// hold more than one version.
func pullEntries(list []byte, tree bool) (at map[string]pullEntry, unmerged map[string]bool, err error) {
	lines, err := pullZeroSplit(list)
	if err != nil {
		return nil, nil, err
	}
	at, unmerged = map[string]pullEntry{}, map[string]bool{}
	for _, l := range lines {
		meta, path, ok := strings.Cut(l, "\t")
		f := strings.Split(meta, " ")
		if ok = ok && path != "" && len(f) == 3; !ok {
			return nil, nil, fmt.Errorf("it holds a line that is not an entry")
		}
		e := pullEntry{Path: path, Mode: f[0], Blob: f[1]}
		if tree {
			e.Blob = f[2]
		}
		if !pullIsID(e.Blob) {
			return nil, nil, fmt.Errorf("it holds a line that is not an entry")
		}
		if !tree && f[2] != "0" {
			unmerged[path] = true
			continue
		}
		at[path] = e
	}
	return at, unmerged, nil
}

// pullIndexInfo is the entries as `git update-index -z --index-info` takes them, those that remove a path first.
func pullIndexInfo(entries []pullEntry) []byte {
	var gone, set strings.Builder
	for _, e := range entries {
		if e.Mode == "" {
			gone.WriteString("0 " + strings.Repeat("0", 40) + "\t" + e.Path + "\x00")
		} else {
			set.WriteString(e.Mode + " " + e.Blob + "\t" + e.Path + "\x00")
		}
	}
	return []byte(gone.String() + set.String())
}

// pullMergeIn is what pullMerge is asked.
type pullMergeIn struct {
	Snapshot  *pullSnapshot   // nil: none is recorded for this pull, and nothing can be taken apart
	Take      []pullStatusRow // pullSelected's
	Keep      map[string]bool // as given to pullSelect
	Always    map[string]bool // committed whole: the report, the decisions, the stamp and their like
	Overrides pullOverridden
	Whole     []string        // the paths the operator named with --whole
	Writes    *pullWrites     // nil: no record
	State     []string        // as given to pullSelect; nil: not known
	Unlisted  map[string]bool // what the writes record leaves out by rule, beside Always: the schema's ledgers
}

// pullApartNot is a file whose pull change cannot be told from the operator's: "overlap" when both changed the same
// lines, "unrecorded" when what the operator had is not known.
type pullApartNot struct{ Path, Why string }

// pullMerged is pullMerge's answer. With a Refused row nothing may be committed.
type pullMerged struct {
	Entries []pullEntry     // what the commit holds of each file taken apart
	Same    map[string]bool // those of which the commit takes nothing, and the held overrides
	Refused []pullApartNot
	Notes   []string // one for each file --whole commits with the operator's edit in it
}

// pullMergeCase is a selected file that the operator had changed before the pull.
type pullMergeCase struct {
	Path   string
	Before string // the blob before the pull in the work tree's form, "-" when it is not recorded
	Absent bool   // the file was already gone before the pull
	Paired bool   // git shows it as half of a rename or copy
	Joined bool   // nothing records that the pull wrote it: it joined the selection after the pull's last write
}

// pullMergeCases: the selected files that were changed at the snapshot, that a record of the pull names, that HEAD
// holds or git shows as renamed, and that are not committed whole by rule.
func pullMergeCases(in pullMergeIn, head map[string]pullEntry) []pullMergeCase {
	if in.Snapshot == nil {
		return nil
	}
	type seen struct {
		work      string
		gone, new bool
	}
	before := map[string]seen{}
	for _, r := range in.Snapshot.Rows { // a file taken out of the index and still there has two rows
		s := before[r.Path]
		if r.Work != "-" && in.Snapshot.Version == "2" {
			s.work = r.Work
		}
		s.gone = s.gone || strings.IndexByte(r.XY, 'D') >= 0
		s.new = s.new || r.XY == "??"
		before[r.Path] = s
	}
	wrote := map[string]bool{}
	judged := in.Writes != nil && in.Writes.Theirs == in.Snapshot.Theirs && len(in.State) > 0
	if judged {
		for _, r := range in.Writes.Rows {
			wrote[r.Path] = true
		}
	}
	var out []pullMergeCase
	done := map[string]bool{}
	for _, r := range in.Take {
		s, was := before[r.Path]
		paired := r.Pair != "-"
		if !was || done[r.Path] || in.Always[r.Path] || !(in.Keep[r.Path] || in.Overrides.Take[r.Path]) || (!paired && head[r.Path].Mode == "") {
			continue
		}
		done[r.Path] = true
		c := pullMergeCase{Path: r.Path, Before: "-", Absent: s.gone && !s.new && s.work == "", Paired: paired}
		if s.work != "" {
			c.Before = s.work
		}
		if b := in.Overrides.Base[r.Path]; b != "" {
			c.Before = b
		}
		c.Joined = judged && !wrote[r.Path] && !in.Unlisted[r.Path] && !pullUnder(r.Path, in.State)
		out = append(out, c)
	}
	return out
}

// pullMergeAct is what to do with a case.
type pullMergeAct int

const (
	pullActWhole   pullMergeAct = iota // the pull's: committed as it is
	pullActNothing                     // the operator's: the commit takes nothing of it
	pullActRefuse                      // cannot be told
	pullActMerge
)

// pullMergeFirst decides a case before any blob is compared. retired: the pull deleted this override before its first
// apply. known: what was there before the pull can be read. moved: the file is no longer what it was then.
func pullMergeFirst(c pullMergeCase, there, regular, retired, known, moved bool) (act pullMergeAct, why string) {
	switch {
	case retired && !there:
		return pullActWhole, ""
	case c.Paired:
		return pullActRefuse, "overlap" // one name's content went to the other
	case !there && c.Absent:
		return pullActNothing, ""
	case !there && !c.Joined: // the pull's record holds the deletion, or there is none to ask
		return pullActWhole, ""
	case !regular, !known, c.Joined && moved:
		return pullActRefuse, "unrecorded"
	}
	return pullActMerge, ""
}

// pullWholeNote is the note on a file that --whole commits as the work tree holds it.
func pullWholeNote(path string) string {
	return "NOTE deliver-dirty-whole " + base.ShownName(path) + " delivered whole at the operator's request; your uncommitted edits in it, or its removal, are in this commit"
}

// pullSettle is what the index holds of a path once the commit is made. old and now are HEAD's entry before and
// after; apart says that the file was taken apart, so what the operator had staged stays. merge: the blob is still to
// be merged from staged, old and now. kept: the staged version overlaps the commit and stays as it is.
func pullSettle(apart bool, staged, old, now pullEntry) (want pullEntry, merge, kept bool) {
	switch {
	case !apart || staged == old || staged == now:
		return now, false, false
	case staged.Mode == "" || old == now: // a staged removal; or nothing was committed
		return staged, false, false
	}
	want = staged
	if staged.Mode == old.Mode {
		want.Mode = now.Mode
	}
	switch {
	case now.Blob == old.Blob:
		return want, false, false
	case !staged.plain() || !old.plain() || !now.plain():
		return staged, false, true
	case staged.Blob == old.Blob:
		want.Blob = now.Blob
		return want, false, false
	}
	return want, true, false
}

// pullStagedRenamed: the staged text of a path that HEAD has nothing at is what HEAD has under a name that the commit takes away, as a
// `git mv` leaves it: nothing of it is lost. old is HEAD's files and gone those of them that the commit takes away.
func pullStagedRenamed(path, blob string, old map[string]pullEntry, gone []string) bool {
	if _, had := old[path]; had {
		return false
	}
	return slices.ContainsFunc(gone, func(name string) bool { return old[name].Blob == blob })
}

// pullReplacedNote: what was staged of a file that the update commits as it is on disk is not kept.
func pullReplacedNote(path, blob string) string {
	return "NOTE deliver-staged-replaced " + base.ShownName(path) + " had a version staged that was not what the update committed; the index now holds the update's, and `git show " + blob + "` prints the staged one"
}

// pullKeptNote is the note on a staged version that overlaps the commit.
func pullKeptNote(path string) string {
	return "NOTE deliver-staged-kept " + base.ShownName(path) + " had a version staged that overlaps what this update committed, so your staged version is kept as it was; committing it would undo the update's change to this file, so unstage it (`git --literal-pathspecs restore --staged -- " + nextQuote(path) + "`) or merge the two first"
}
