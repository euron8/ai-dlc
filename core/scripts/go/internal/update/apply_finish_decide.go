package update

import (
	"bytes"
	"errors"
	"fmt"
	"strings"

	"ai-dlc/internal/base"
)

// applyUnverified is the note on a file of which the finish cannot tell what became.
const applyUnverified = "finish-unverified"

// applyNow is a recorded file as it stands at the finish.
type applyNow struct {
	Gone  bool
	Fault string // why it could not be read
	Side  applySide
}

// applyOwed says whether a file handed back for a merge is still as the pull found it. A file that is gone was dealt
// with here; whether the release needs it is another check's to say.
func applyOwed(f applyMarkerFile, now applyNow) (untouched, unknown bool) {
	switch {
	case now.Gone:
		return false, false
	case now.Fault != "" || f.Blob == "-" || now.Side.Blob == "-":
		return false, true
	}
	return now.Side.Blob == f.Blob && (f.Mode == "" || f.Mode == now.Side.Mode), false
}

// applyKeepAsItIs is the way to keep a recorded file without the merge. word is the marker's word for the record.
func applyKeepAsItIs(word string, refs applyForms) string {
	return fmt.Sprintf("To keep the file as it is, take its `%s:` line out of %s and lower the number on the `%s-hashes:` line by one. Then run %s", word, applyMarkerRel, word, refs.next(applyNextFinish))
}

// applyRetiredSaid is each use of something retired, with its line where it has one: a retired place is a matter of the
// whole file.
func applyRetiredSaid(rows []ClassifyFinding) (out []string) {
	for _, r := range rows {
		said := r.Detail
		if r.Line > 0 {
			said = fmt.Sprintf("line %d, %s", r.Line, r.Detail)
		}
		out = append(out, said)
	}
	return out
}

// applyKeptUsed is the row of a recorded kept copy that the release did not change and that still uses something retired.
func applyKeptUsed(f applyMarkerFile, used []string, refs applyForms) ApplyRow {
	return applyRowOf(ApplyWorklist, "finish-classify-unmerged", f.Path, "the pull handed it back for what it uses, and it is still as the pull found it (%s): it uses %s, which a release retired, and the release did not change the file in this pull, so there is nothing to merge: change it so that it names none of these and run %s. %s",
		f.Blob, strings.Join(used, "; "), refs.next(applyNextFinish), applyKeepAsItIs(applyMarkerClassify, refs))
}

// applyMergesLeft is a row for each merge the pull handed back and nobody made. word is the marker's word for the
// record. A record an older engine never made is a note; one whose scan was refused is work.
func applyMergesLeft(word string, set applyMarkerSet, now map[string]applyNow, refs applyForms) (rows []ApplyRow) {
	code := "finish-" + word
	switch set.State {
	case applyMarkerUnrecorded:
		return []ApplyRow{applyRowOf(ApplyNote, code+"-unrecorded", applyMarkerRel, "the marker has no `%s-hashes:` line, for an older engine wrote it: whether each file it handed back was merged is not checked here. Look at each by hand", word)}
	case applyMarkerRefused:
		return []ApplyRow{applyRowOf(ApplyWorklist, code+"-unscanned", applyMarkerRel, "the pull could not find out which files owe a merge (`%s-hashes: %s`): run %s again, which finds out, then %s",
			word, applyMarkerNoScan, refs.next(applyNextApply), refs.next(applyNextFinish))}
	}
	for _, f := range set.Files {
		at := now[f.Path]
		untouched, unknown := applyOwed(f, at)
		keep := applyKeepAsItIs(word, refs)
		switch {
		case unknown:
			why := at.Fault
			if why == "" {
				why = "it was no readable plain file when the pull recorded it, or is none now"
			}
			rows = append(rows, applyRowOf(ApplyWorklist, code+"-unverified", f.Path, "whether its merge was made is not known: %s. Make it readable. %s", base.ShownName(why), keep))
		case untouched && word == applyMarkerTemplate && f.Path == settingsPath: // the settings are judged by a merge
		case untouched && word == applyMarkerTemplate:
			rows = append(rows, applyRowOf(ApplyWorklist, code+"-unmerged", f.Path, "the pull handed it back for the change in its template, and it is still as the pull found it (%s): merge that change in, as %s says. %s", f.Blob, applyMaskRel, keep))
		case untouched && word == applyMarkerFilled:
			rows = append(rows, applyRowOf(ApplyWorklist, code+"-unmerged", f.Path, "the pull handed it back for a merge, and it is still as the pull found it (%s): outside the values filled in at setup it is not the release's, or it uses something that a release retired. Take the release's text and put those values back in, as %s says, with no name of a retired thing. %s", f.Blob, applyMaskRel, keep))
		case untouched:
			rows = append(rows, applyRowOf(ApplyWorklist, code+"-unmerged", f.Path, "the pull handed it back for a merge, and it is still as the pull found it (%s): merge the release's change into it, its mode too. %s", f.Blob, keep))
		}
	}
	return rows
}

// applyFilledUnrecorded is a row for each file with values filled in at setup that owes a merge, where an older engine wrote the
// marker and named none of them. The way to keep one is a line of the marker and not the apply again, which stops at a file merged by hand.
func applyFilledUnrecorded(owed []string, refs applyForms) (rows []ApplyRow) {
	for _, path := range owed {
		rows = append(rows, applyRowOf(ApplyWorklist, "finish-filled-unrecorded", path, "both the release and the project changed it, and it does not read as merged: outside the values filled in at setup it is not the release's, or it uses something that a release retired. An older engine wrote %s, which does not name it. Take the release's text and put those values back in, as %s says. When every file of these rows is merged or is to stay as it is, and a row still names one, put the line `%s-hashes: 0` into %s, before its first `%s` line or, with none, at its end: it lets all of them through. Then run %s",
			applyMarkerRel, applyMaskRel, applyMarkerFilled, applyMarkerRel, strings.TrimSuffix(applyMarkerOpens, " "), refs.next(applyNextFinish)))
	}
	return rows
}

// applySitedAt is the core file that stands at a path of the project and carries values filled in at setup, "" where none does.
func applySitedAt(rel string) string {
	for _, core := range ClassifySited() {
		if at, ok := base.MapToInstalled(core); ok && at == rel {
			return core
		}
	}
	return ""
}

// applyUnapplied is a row for each file of the pull that a finish can still see undone, by the classifier's words.
func applyUnapplied(files []applyFile, refs applyForms, restore func(applyFile) string) (rows []ApplyRow) {
	for _, f := range files {
		switch applyActOf(f.Core, f.Bucket) {
		case applyActWrite, applyActTokens:
			rows = append(rows, applyRowOf(ApplyWorklist, "finish-unapplied", f.Project, "it is missing, still as it was before the pull, or not in the release's mode (%s). %s, or run %s again. Then run %s",
				f.Bucket, restore(f), refs.next(applyNextApply), refs.next(applyNextFinish)))
		case applyActUnplaced, applyActUnknown:
			rows = append(rows, applyRowOf(ApplyNote, applyUnverified, f.Core, "the pull could not say what to do with this file (%s), and the finish cannot tell what became of it", base.ShownName(f.Bucket)))
		}
	}
	return rows
}

// applyOpenLeft is a row for each thing the apply left open that holds the stamp. A dropped file that stands holds none.
func applyOpenLeft(open []applyMarkerOpen, refs applyForms) (rows []ApplyRow) {
	apply, finish := refs.next(applyNextApply), refs.next(applyNextFinish)
	drop := func(line string) string {
		return fmt.Sprintf("take the line `%s%s` out of %s", applyMarkerOpens, line, applyMarkerRel)
	}
	for _, o := range open {
		switch {
		case o.Word == applyOpenApply:
			rows = append(rows, applyRowOf(ApplyWorklist, "finish-apply-stopped", applyMarkerRel, "the apply that wrote this project did not reach its end, so some of its work is not done. Run %s again, which goes on from there. Then run %s", apply, finish))
		case o.Word == applyOpenDerive:
			rows = append(rows, applyRowOf(ApplyWorklist, "finish-derivations-unmeasured", applyMarkerRel, "whether this pull broke a recorded derivation was not measured. Put right what the apply named and run %s again, which measures them; where that cannot be done, judge them by hand and %s. Then run %s",
				apply, drop(o.Word), finish))
		}
	}
	return rows
}

// applyLabelsLeft is a note for each extension heading that shares a number with the release and has no label yet. It
// holds nothing: a project must be able to take a release before it relabels its own entries (LC-N4).
func applyLabelsLeft(hits []ClassifyHit, label string) (rows []ApplyRow) {
	edits, byHand := applyRelabelEdits(applyNewHits(hits))
	for _, e := range edits {
		rows = append(rows, applyRowOf(ApplyNote, "finish-label-owed", fmt.Sprintf("%s:%d", e.Entry, e.Line), "this heading has a number of core's and no label: run `%s`", label))
	}
	for _, r := range byHand {
		r.Code, r.Kind, r.Advisory = "finish-label-owed", ApplyNote, false
		rows = append(rows, r)
	}
	return rows
}

// applyAway is how the operator takes a file away. No command that deletes is printed for what no commit holds.
func applyAway(rel string, unsaved bool) string {
	if unsaved {
		return "What stands there now is not the last commit's copy of it, so deleting it could lose work: to give the file up, move it out of the project"
	}
	return "Delete it: `rm -- " + nextQuote(rel) + "`"
}

// applyUnfilled is the lines of a project's copy of core that still are a line of the release's with a token for setup
// to fill, the white space of either locale at its end aside. The lines are those of the sites in the release's copy: the project's text is
// not searched for sites, and a token elsewhere in it is no hit. ours is nil where the project has no copy. An error
// means that it cannot be told.
func applyUnfilled(core string, theirs, ours []byte) (hits []applyTokenHit, err error) {
	places, lost := classifySitePlaces(core, theirs)
	if len(lost) > 0 {
		return nil, fmt.Errorf("the release's %s: the place setup fills in (%s) cannot be found: %s", base.ShownName(core), lost[0].Site, lost[0].Detail)
	}
	if bytes.IndexByte(ours, 0) >= 0 {
		return nil, errors.New("the project's copy holds a NUL, so its lines cannot be told")
	}
	release := classifySiteText(theirs)
	unfilled := map[string]bool{}
	for _, p := range places {
		for _, l := range release[p.first-1 : p.last] {
			// In a block, a line that opens a comment explains a token.
			if classifySiteToken.MatchString(l) && (p.line() || !strings.Contains(l, "<!--")) {
				unfilled[strings.TrimRightFunc(l, base.IsSpaceEither)] = true
			}
		}
	}
	for i, l := range classifySiteText(ours) {
		if l = strings.TrimRightFunc(l, base.IsSpaceEither); unfilled[l] {
			hits = append(hits, applyTokenHit{i + 1, classifySiteToken.FindAllString(l, -1)})
		}
	}
	return hits, nil
}
