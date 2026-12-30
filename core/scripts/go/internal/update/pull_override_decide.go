package update

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
)

// What an override that was resolved for this pull, on a file the operator had edited too, gives the update. The
// answer rests on the pull's record of its resolutions (OvrRow) and on what was seen of each before the first apply,
// the overrides sidecar of the dirty snapshot.

// The states of a pullOverride. Taken: the resolution could be told from the operator's edit. Left: it could not.
// Late: it was resolved after the first apply, and a deliver put it in its commit.
const (
	pullTaken = "taken"
	pullLeft  = "left"
	pullLate  = "late"
)

// pullOverride is a row of the sidecar: an override, its state, and HEAD's blob then, "-" for none.
type pullOverride struct{ Path, State, Head string }

// pullOverridesRecord is the sidecar. It counts only beside the snapshot of the same theirs and run.
type pullOverridesRecord struct {
	Theirs, Run string
	Rows        []pullOverride
}

func pullOverridesParse(text []byte) (pullOverridesRecord, error) {
	h, lines, err := pullRecordSplit(text, pullOverridesWord)
	if err != nil {
		return pullOverridesRecord{}, err
	}
	if h.Version != "1" || len(h.Rest) != 2 || !pullIsID(h.Rest[0]) {
		return pullOverridesRecord{}, fmt.Errorf("the first line of the %s record is not one this program knows", pullOverridesWord)
	}
	r := pullOverridesRecord{Theirs: h.Rest[0], Run: h.Rest[1]}
	for i, l := range lines {
		f := strings.Split(l, "\t")
		if len(f) != 3 || (f[1] != pullTaken && f[1] != pullLeft && f[1] != pullLate) || (f[2] != "-" && !pullIsID(f[2])) {
			return pullOverridesRecord{}, fmt.Errorf("line %d is not a row of an override", i+2)
		}
		p, err := pullPathIn(f[0])
		if err != nil {
			return pullOverridesRecord{}, fmt.Errorf("line %d: %w", i+2, err)
		}
		r.Rows = append(r.Rows, pullOverride{Path: p, State: f[1], Head: f[2]})
	}
	return r, nil
}

func pullOverridesFormat(r pullOverridesRecord) []byte {
	var b strings.Builder
	fmt.Fprintf(&b, "%s 1 %s %s\n", pullOverridesWord, r.Theirs, r.Run)
	for _, o := range r.Rows {
		fmt.Fprintf(&b, "%s\t%s\t%s\n", pullPathOut(o.Path), o.State, o.Head)
	}
	return []byte(b.String())
}

// pullOverrideCase is one override to judge. A State of "-" is one with no live row: HEAD moved since, so what a
// commit could take is in HEAD. Side is the sidecar's word for it, "-" for none.
type pullOverrideCase struct {
	OvrRow
	Side string
}

// pullOverrideCases: each taken or left row of the sidecar; each other file changed at the snapshot and now whose
// live row says stamped or unsure; and each late row that has neither.
func pullOverrideCases(before []pullStatusRow, side []pullOverride, now []pullStatusRow, live []OvrRow) []pullOverrideCase {
	was, is := pullPaths(before), pullPaths(now)
	known, late, seen := map[string]string{}, map[string]bool{}, map[string]bool{}
	for _, o := range side {
		if o.State == pullLate {
			late[o.Path] = true
		} else {
			known[o.Path] = o.State
		}
	}
	var out []pullOverrideCase
	for _, r := range live {
		switch {
		case known[r.Path] != "":
			out = append(out, pullOverrideCase{r, known[r.Path]})
			seen[r.Path] = true
		case was[r.Path] && is[r.Path] && (r.State == OvrStamped || r.State == OvrUnsure):
			out = append(out, pullOverrideCase{r, "-"})
			seen[r.Path] = true
		case r.State == OvrRetired:
			seen[r.Path] = true
		}
	}
	for _, o := range side {
		if seen[o.Path] {
			continue
		}
		seen[o.Path] = true
		s := known[o.Path]
		if s == "" {
			s = pullLate
		}
		out = append(out, pullOverrideCase{OvrRow{Path: o.Path, Ours: "-", Resolved: "-", Head: "-", State: "-", Index: "-"}, s})
	}
	return out
}

// pullOverrideFacts is what the disk says of a case. How is the merge that takes the recorded change out of the file.
type pullOverrideFacts struct {
	Gone      bool // nothing is at the path
	How       pullMergeHow
	InFile    bool // How is clean and the file moved: the recorded change is in it
	Unstamped bool // the file went back to before the stamp
}

// pullOverrideTakes: the pull's resolution can be committed. based: what is left of the file without the resolution
// is the operator's side, and the merge base.
func pullOverrideTakes(c pullOverrideCase, f pullOverrideFacts) (take, based bool) {
	switch {
	case c.State == OvrRetired:
		return c.Side == pullTaken && f.Gone, false
	case c.State != OvrStamped || c.Head == "-" || c.Ours == "?":
		return false, false
	case f.How == pullMergeClean && f.InFile:
		return true, c.Side == pullLeft
	}
	return f.How == pullMergeConflict && c.Side != pullLeft && !f.Unstamped, false
}

// pullOverrideNotesIn is what the notes on overrides are made from. Base and Theirs are the pull's own arguments.
type pullOverrideNotesIn struct {
	Base, Theirs string
	Snapshot     pullSnapshot
	Overrides    pullOverridden
	NewOverrides []string // pullSelected's
	Merged       []pullEntry
	Now, Take    []pullStatusRow
	Whole        []string // the files the deliver was told to take whole
}

// pullOverrideLine is one override a note may name. Blob is what the commit will hold of it, else what HEAD holds.
type pullOverrideLine struct {
	pullOverride
	Live    string // the live row's state, "-" for none
	Blob    string
	From    string // "blob", or where Blob is still to be read: "worktree" or "head"
	Changed bool   // git shows a change of it now
}

func pullOverrideLines(in pullOverrideNotesIn) []pullOverrideLine {
	live, blob, now, take := map[string]string{}, map[string]string{}, pullPaths(in.Now), pullPaths(in.Take)
	for _, r := range in.Overrides.Live {
		live[r.Path] = r.State
	}
	for _, e := range in.Merged {
		blob[e.Path] = e.Blob
	}
	var order []string
	rows := map[string]pullOverride{}
	add := func(o pullOverride) {
		if rows[o.Path].Path == "" {
			order = append(order, o.Path)
		}
		rows[o.Path] = o
	}
	for _, o := range in.Overrides.Side {
		add(o)
	}
	for _, o := range in.Overrides.Late {
		add(o)
	}
	for _, p := range in.NewOverrides {
		if rows[p].Path == "" {
			add(pullOverride{Path: p, State: pullLeft, Head: "-"})
		}
	}
	var out []pullOverrideLine
	for _, p := range order {
		l := pullOverrideLine{pullOverride: rows[p], Live: "-", Blob: blob[p], From: "blob", Changed: now[p]}
		if live[p] != "" {
			l.Live = live[p]
		}
		if l.Blob == "" {
			l.From = "head"
			if take[p] {
				l.From = "worktree"
			}
		}
		out = append(out, l)
	}
	return out
}

// pullOverrideNoted is the notes' answer.
type pullOverrideNoted struct {
	Notes  []string
	Noted  map[string]bool
	Before int            // the overrides resolved before the first apply that the commit or this branch holds
	Join   []pullOverride // rows the sidecar still lacks: with them a deliver run again notes the same overrides
}

// pullOverrideNote is the note on one override, "" for none. resolved: the commit, or this branch since the snapshot,
// holds something of it.
func pullOverrideNote(l pullOverrideLine, base3, theirs, again string) (note string, resolved bool) {
	p := base.ShownName(l.Path)
	left := "NOTE deliver-override-uncommitted " + p + " "
	stamp := applyRun(ApplyReadoptStampVerb, "--theirs", theirs, l.Path, "readopt")
	record := applyRun(PullRecordVerb, base3, theirs, "--", l.Path)
	switch {
	case l.Blob != l.Head:
		edit := "An edit you made before the pull began is left uncommitted; one you made between the first apply and this commit is in it, so read its diff"
		if l.State == pullLeft {
			edit = "Any edit of yours still in the file is left uncommitted"
		}
		return "NOTE deliver-override-resolved " + p + " was resolved for this pull and is in this update; it had uncommitted changes when the pull began. " + edit, true
	case !l.Changed && l.State == pullLate:
		return "", false
	case !l.Changed:
		return left + "was resolved for this pull, but the file holds no change now, so nothing of it is in this update", false
	case l.Head == "-":
		return left + "was not in any commit when the pull began, so nothing of it is in this update; commit it yourself if it belongs (`git --literal-pathspecs add -- " + nextQuote(l.Path) + "`); deliver --whole does not take it", false
	case l.Live == OvrMerged:
		return left + "was merged for this pull and never stamped, so nothing of it is in this update; stamp it (" + stamp + "), name it (" + record + "), and run " + again + "; deliver --whole does not take it", false
	}
	return left + "has changes the pull cannot tell from an edit of your own, so nothing of it is in this update; review it (`git --literal-pathspecs diff -- " + nextQuote(l.Path) +
		"`) and commit what belongs in the update yourself, or restore the file, merge and stamp it again (" + applyRun(PullMergeVerb, base3, theirs, l.Path) + ", then " + stamp +
		"), name it (" + record + ") and run " + again + "; deliver --whole does not take it", false
}

// pullOverrideSay makes the notes of lines whose Blob is known.
func pullOverrideSay(lines []pullOverrideLine, in pullOverrideNotesIn) pullOverrideNoted {
	out := pullOverrideNoted{Noted: map[string]bool{}}
	have := map[pullOverride]bool{}
	for _, o := range in.Overrides.Side {
		have[o] = true
	}
	for _, l := range lines {
		note, resolved := pullOverrideNote(l, in.Base, in.Theirs, pullDeliverAgain(pullPair{from: in.Base, theirs: in.Theirs}, in.Whole))
		if note == "" {
			continue
		}
		if resolved && l.State == pullTaken {
			out.Before++
		}
		if resolved && l.State == pullLate && !have[l.pullOverride] && in.Snapshot.Run != "" {
			out.Join = append(out.Join, l.pullOverride)
		}
		out.Notes, out.Noted[l.Path] = append(out.Notes, note), true
	}
	return out
}

// pullAskedNotes: one note for each file this pull decided about that was changed when the pull began and
// of which the commit takes nothing. same is pullMerge's Same; noted are the overrides a note names already.
func pullAskedNotes(asks []KeyLedgerRow, same, noted map[string]bool) []string {
	var out []string
	said := map[string]bool{}
	for _, a := range asks {
		p := a.Path
		if a.Family == applyDropFamily {
			if to, ok := base.MapToInstalled("core/" + p); ok {
				p = to
			}
		}
		if a.Theirs == "" || !same[p] || noted[p] || said[p] {
			continue
		}
		said[p] = true
		out = append(out, "NOTE deliver-asked-uncommitted "+base.ShownName(p)+" was already dirty at this pull's first apply, so its uncommitted content is not in this commit, the resolution of a conflict included; review it (`git --literal-pathspecs diff -- "+nextQuote(p)+"`) and commit what belongs in the update")
	}
	return out
}

// pullPaths is the set of the rows' paths.
func pullPaths(rows []pullStatusRow) map[string]bool {
	m := make(map[string]bool, len(rows))
	for _, r := range rows {
		m[r.Path] = true
	}
	return m
}
