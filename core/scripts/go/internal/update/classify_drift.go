package update

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"strings"

	"ai-dlc/internal/base"
)

// ClassifyCoreDrift says of every installed core file that is not the base's what it is instead, in the order of
// the paths' bytes. files is the caller's own ClassifyBuckets answer; nil asks for one when a row needs it.
func ClassifyCoreDrift(w base.World, r ClassifyRefs, files *ClassifyAnswer[ClassifyFile]) ClassifyAnswer[ClassifyDrift] {
	l := classifyLook(r, "core-drift")
	if len(l.refusals) > 0 {
		return ClassifyAnswer[ClassifyDrift]{Refusals: l.refusals}
	}
	self, notes := l.selfRelease()
	all, err := r.Dist.Files(r.Base)
	if err != nil {
		l.refuse("release-unreadable", "%v", err)
	}
	var rows []ClassifyDrift
	scanned := 0
	for _, f := range all {
		at, placed := base.MapToInstalled(f.Path)
		if !placed || !classifyDriftScans(f.Path) {
			continue
		}
		scanned++
		ours, ok := l.ours(at)
		if !ok || ours.Blob == "" || ours.Blob == f.Blob {
			continue
		}
		row := ClassifyDrift{Core: f.Path, Project: at}
		switch ours.Blob {
		case l.theirs[f.Path].Blob:
			row.Status = ClassifyCoreAtTheirs
			row.Detail = "byte-identical to " + r.Theirs + ": already at the incoming core, not drift. If you expected drift here, the base " +
				"is stale: after an apply, ask again with the base equal to theirs."
		case self[f.Path].Blob:
			row.Status = ClassifyCoreAtSelf
			row.Detail = "byte-identical to the skill_commit in this project's own stamp: the self-update wrote it, so it is upstream " +
				"content at another release, not the project's drift. No action: apply carries it to " + r.Theirs + "."
		case l.rendered(f.Path, at):
			row.Status = ClassifyCoreAtSelf
			row.Detail = "the base's own text, but for the examples, which are as the schemas of the skill_commit in this project's stamp render them: " +
				"the self-update wrote them, not the project. No action: apply carries it to " + r.Theirs + "."
		default:
			more, err := classifyDrifted(w, l, &row, &files)
			notes = append(notes, more...)
			if err != nil {
				l.refuse("undecided", "%s: %v", base.ShownName(f.Path), err)
				continue
			}
		}
		rows = append(rows, row)
	}
	if scanned == 0 {
		l.refuse("nothing-listed", "the base holds no core file this looks at, so nothing was compared")
	}
	return classifyAnswered(l, rows, notes)
}

// classifyDrifted fills the row of a file that is no release's copy. The more particular answer wins.
func classifyDrifted(w base.World, l *classifyLooker, row *ClassifyDrift, files **ClassifyAnswer[ClassifyFile]) (notes []string, err error) {
	r, core := l.r, row.Core
	ours, there, err := r.Proj.Read(row.Project)
	if err != nil {
		return nil, err
	}
	if !there {
		return nil, errors.New("the project's copy went away while it was compared")
	}
	from, _, err := r.Dist.Show(r.Base, core)
	if err != nil {
		return nil, err
	}
	theirs, there, err := r.Dist.Show(r.Theirs, core)
	if err != nil {
		return nil, err
	}
	row.Hard = true
	if classifyNoText(ours, from, theirs) {
		row.Status = ClassifyCoreDrifted
		row.Detail = "NOT DECIDED: this file differs from core@" + r.Base + ", and one of its versions (yours, the base's or theirs) holds a " +
			"NUL byte or a byte that is no UTF-8, so its lines were not compared and it is reported as drift. Compare it by hand, then " +
			"refile your change as an overrides/ entry with base_sha " + r.Base + ", or revert the file." + classifyRevertCost(core)
		return nil, nil
	}
	blocks, err := ClassifyBlocks(w, from, ours)
	if err != nil {
		return nil, err
	}
	ranges, lost := classifySiteRanges(core, from)
	for _, site := range lost {
		notes = append(notes, core+": the setup site "+site+" has no end in the base's text, so nothing in it was let pass")
	}
	if classifyOnlySetup(blocks, ranges) {
		row.Status, row.Hard = ClassifyCoreSubstituted, false
		row.Detail = "differs only where setup fills in a value ({token} lines, or a sited heading block)" + classifyUnexplained(blocks, ranges)
		return notes, nil
	}
	if slices.Contains(ClassifySited(), core) { // a merge that is done is the release's text and setup's values
		blocks, err := ClassifyBlocks(w, theirs, ours)
		if err != nil {
			return notes, err
		}
		if classifySiteFilled(core, from, theirs, blocks) {
			row.Status, row.Hard = ClassifyCoreSubstituted, false
			row.Detail = "the text of " + r.Theirs + " but for the places setup fills in ({token} lines, or a sited heading block): the release's " +
				"changes outside them are merged already, and this is not drift"
			return notes, nil
		}
	}

	carried, err := classifyCarriedBucket(w, r, core, files)
	if err != nil { // the row stands without it, and blocks
		l.refuse("bucket-unknown", "%s: %v", base.ShownName(core), err)
	}
	if there {
		if hits, total, yes := classifyAbsorbed(ours, from, theirs, carried != ""); yes {
			row.Status, row.Detail = ClassifyCoreAbsorbed, classifyAbsorbedText(r, core, row.Project, hits, total)
			return notes, nil
		}
	}
	far := 0
	for _, b := range blocks {
		far += len(b.A) + len(b.B)
	}
	past, near, err := classifyNearest(r, core, ours, far)
	if err != nil {
		return notes, err
	}
	switch {
	case near < far:
		row.Status, row.Detail = ClassifyCoreBehind, classifyBehindText(r, core, row.Project, past, near, far, there)
	case carried != "":
		row.Status, row.Hard, row.Bucket = ClassifyCoreCarried, false, carried
		row.Detail = "ALREADY ON THE WORKLIST: apply hands this path over as a semantic merge (bucket " + carried + "), because you changed " +
			"a machinery file the pull moves too, so the self-update did not write over it. Act on that row, not on this one, and do not " +
			"refile it as an override."
	default:
		row.Status = ClassifyCoreDrifted
		row.Detail = fmt.Sprintf("core file edited IN PLACE (%d lines vs %s) with no overrides/ entry. Core is upstream-owned and apply "+
			"OVERWRITES it: this text is deleted on the next pull. Refile the delta as an overrides/ entry with base_sha %s, or revert the file.",
			bytes.Count(ours, []byte("\n"))-bytes.Count(from, []byte("\n")), r.Base, r.Base) + classifyRevertCost(core) + classifyTakeOut(core)
	}
	return notes, nil
}

// classifyCarriedBucket is the bucket of a machinery file the pull carries to the worklist; "" for any other.
func classifyCarriedBucket(w base.World, r ClassifyRefs, core string, files **ClassifyAnswer[ClassifyFile]) (string, error) {
	if !classifyIsMachinery(core) {
		return "", nil
	}
	if *files == nil {
		a := ClassifyBuckets(w, r)
		*files = &a
	}
	known := false
	for _, f := range (*files).Rows {
		if f.Core != core {
			continue
		}
		if known = true; ClassifyCarried(f, []string{core}) {
			return f.Bucket, nil
		}
	}
	if known {
		return "", nil
	}
	return "", (*files).Err()
}

// classifyNearest is the commit before the base whose copy of core is nearest to ours, and how many lines lie
// between; near is far, the distance to the base, when none is nearer than that. Of two as near, the later one.
func classifyNearest(r ClassifyRefs, core string, ours []byte, far int) (best classifyPast, near int, err error) {
	out := r.Dist.Git(nil, "--literal-pathspecs", "log", "--no-show-signature", "--no-follow", "--no-color", "--date=short",
		"--format=%H%x09%h%x09%ad", r.Base, "--", core)
	past, ok := classifyPastParse(string(out.Stdout))
	if out.Err != nil || out.Exit != 0 || !ok {
		return best, 0, fmt.Errorf("its earlier versions could not be listed%s", distSaid(out))
	}
	near = far
	mine := classifyLines(ours)
	const together = 64 // versions held in memory at once
	for len(past) > 0 {
		some := past[:min(together, len(past))]
		past = past[len(some):]
		var ask strings.Builder
		for _, p := range some {
			ask.WriteString(p.Commit + ":" + core + "\n")
		}
		out := r.Dist.Git([]byte(ask.String()), "cat-file", "--batch")
		texts, ok := classifyBatchParse(out.Stdout, len(some))
		if out.Err != nil || out.Exit != 0 || !ok {
			return best, 0, fmt.Errorf("its earlier versions could not be read%s", distSaid(out))
		}
		for i, p := range some {
			if texts[i] == nil {
				continue
			}
			if d := classifyDistance(classifyLines(texts[i]), mine, near); d < near {
				best, near = p, d
			}
		}
	}
	return best, near, nil
}
