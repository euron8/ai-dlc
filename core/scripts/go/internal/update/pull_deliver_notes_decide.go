package update

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// The notes deliver makes for the commit and the pull request, the commit's message, and the rows it adds to the decisions.

const pullNoSnapshotNote = "NOTE deliver-no-snapshot no dirty snapshot is recorded for this theirs (an apply begun under an earlier engine, or its records are gone); every changed file of the release is committed, and any other that --whole names"

// pullOwedLeft is the changed files left out of the commit that the project's record of owed derivations lists for this pull.
func pullOwedLeft(owed []record.OwedRow, now, take []pullStatusRow, theirs string) []string {
	is := map[string]bool{}
	for _, r := range owed {
		if r.Kind == record.OwedKindOwed && pullRangeEnds(r.Range, theirs) {
			is[r.Key[:strings.LastIndexByte(r.Key, ':')]] = true
		}
	}
	var out []string
	taken, seen := pullPaths(take), map[string]bool{}
	for _, r := range now {
		if is[r.Path] && !taken[r.Path] && !seen[r.Path] {
			seen[r.Path] = true
			out = append(out, r.Path)
		}
	}
	return out
}

// pullRangeEnds: the range ends in this commit, or in seven or more of the first digits of its id.
func pullRangeEnds(r, theirs string) bool {
	if i := strings.LastIndex(r, ".."); i >= 0 {
		r = r[i+2:]
	}
	r = base.LowerASCII(r)
	return len(r) >= 7 && strings.HasPrefix(theirs, r)
}

func pullOwedLeftNote(files []string, list string) string {
	return fmt.Sprintf("NOTE deliver-state-skipped %d changed path(s) listed as an owed derivation of this pull are left out of this commit; review each and commit what belongs in the update yourself (full list: %s)", len(files), list)
}

// pullAgentsLeft is the tracked agent definitions that were changed when the pull began and that the commit leaves out.
func pullAgentsLeft(snap pullSnapshot, now, take []pullStatusRow) []pullStatusRow {
	if snap.Version != "2" {
		return nil
	}
	was, taken, seen := map[string]pullStatusRow{}, pullPaths(take), map[string]bool{}
	for _, r := range snap.Rows {
		was[r.Path] = r
	}
	var out []pullStatusRow
	for _, r := range now {
		name, in := strings.CutPrefix(r.Path, ".claude/agents/")
		if before, there := was[r.Path]; in && there && len(name) > len(".md") && strings.HasSuffix(name, ".md") && !strings.Contains(name, "/") &&
			r.Index != "-" && !taken[r.Path] && !seen[r.Path] {
			seen[r.Path] = true
			out = append(out, before)
		}
	}
	return out
}

// again is the deliver that takes them whole: one that does not name them refuses a file changed since the last step.
func pullAgentsNote(files []string, again string) string {
	var shown, quoted []string
	for _, f := range files {
		shown, quoted = append(shown, base.ShownName(f)), append(quoted, nextQuote(f))
	}
	return "NOTE deliver-agents-uncommitted " + strings.Join(shown, " ") + " already modified when the pull began and changed since, so this commit leaves it out and the push can carry a stale definition. To commit them whole, your own earlier edit included, which is the operator's to decide: `git --literal-pathspecs add -- " +
		strings.Join(quoted, " ") + "` and then " + again + "."
}

// pullKeptUncommitted says whether a kept copy is one to tell of: it stands, this commit does not take it whole, and
// git lists it or the project's commit does not hold its path. One that was ignored when the pull began is told of by
// another note.
func pullKeptUncommitted(stands, taken, listed, inHead, wasIgnored bool) bool {
	return stands && !taken && !wasIgnored && (listed || !inHead)
}

// pullKeptCopyNote is the note for one of them. again is the deliver that takes it whole. partly says that the commit
// holds what the pull changed in it and not what was uncommitted before. changed says that the release changed its core
// file: only then is there a merge of the release's that no later step of this pull asks for. The add is forced, for an
// ignored file that git lists as removed from the index needs it too.
func pullKeptCopyNote(path string, partly, changed bool, again string) string {
	said := "which is uncommitted, or ignored and untracked: it is not in this update as it stands, and neither is anything changed in it during this pull."
	if partly {
		said = "which this update commits in part: what was changed in it during this pull is in the update, and what was not committed before the pull is not."
	} else if changed {
		said += " The merge of this release's change into it is not asked for again; a later release that changes the file asks again."
	}
	return "NOTE deliver-kept-uncommitted " + base.ShownName(path) + " a file of yours where the release has it no more, " + said +
		" To carry it: `git --literal-pathspecs add -f -- " + nextQuote(path) + "` and then " + again +
		", or, after the merge, go back to your working branch and commit it there."
}

// pullKeptUnread is the note for one that could not be judged.
func pullKeptUnread(path string, err error) string {
	return "NOTE deliver-kept-uncommitted " + base.ShownName(path) + " whether a commit holds this file of yours could not be told (" + base.ShownName(shownErr(err).Error()) + "): look that it is where you want it before the merge"
}

// pullNotesOfAKind is how many notes of one kind the pull request holds. One line counts the rest.
const pullNotesOfAKind = 20

// pullFewNotes is the notes for the pull request, and whether some were left out. list is the file that holds all of them.
func pullFewNotes(notes []string, list string) (few []string, more bool) {
	kind := func(note string) string {
		_, rest, _ := strings.Cut(note, " ")
		k, _, _ := strings.Cut(rest, " ")
		return k
	}
	all, seen := map[string]int{}, map[string]int{}
	for _, n := range notes {
		all[kind(n)]++
	}
	for _, n := range notes {
		k := kind(n)
		if seen[k]++; seen[k] <= pullNotesOfAKind {
			few = append(few, n)
		}
		if seen[k] == pullNotesOfAKind && all[k] > seen[k] {
			more = true
			few = append(few, fmt.Sprintf("NOTE %s +%d more of these, in %s in the project's git directory and, those told before the commit was made, in its message", k, all[k]-seen[k], list))
		}
	}
	return few, more
}

// pullSomeNames is the names one line has room for, and how many more there are.
func pullSomeNames(files []string) string {
	shown, n := "", 0
	for _, f := range files {
		if f = base.ShownName(f); len(shown)+len(f)+2 > pullPathsMax {
			continue
		}
		if n++; shown != "" {
			shown += ", "
		}
		shown += f
	}
	if n < len(files) {
		shown += fmt.Sprintf(" +%d more", len(files)-n)
	}
	return shown
}

func pullIgnoredLeftNote(files []string, list string) string {
	return fmt.Sprintf("NOTE deliver-ignored-untracked %d untracked path(s) ignored when the pull began and no longer ignored are left out of this commit as yours: %s (full list: %s)", len(files), pullSomeNames(files), list)
}

// pullAgainstRelease is where the commit tree, made on head, holds something else than the release ships. none: core files it does not hold.
// other: those it holds otherwise, which may be git's own form of the same file. modes: files that it gives a mode which is not the release's
// and not what head has; of a new file of the project nobody can tell.
func pullAgainstRelease(ships map[string]applySide, head, tree map[string]pullEntry) (none, other, modes []string) {
	for path, want := range ships {
		if is, there := tree[path]; !there {
			none = append(none, path)
		} else if is.Blob != want.Blob || is.Mode != "100"+want.Mode {
			other = append(other, path)
		}
	}
	for path, is := range tree {
		was, want := head[path].Mode, head[path].Mode
		if s, ok := ships[path]; ok {
			want = "100" + s.Mode
		}
		if is.plain() && want != "" && is.Mode != was && is.Mode != want {
			modes = append(modes, path)
		}
	}
	for _, l := range [][]string{none, other, modes} {
		sort.Strings(l)
	}
	return none, other, modes
}

// pullGoCut holds the commit's tree, made on old, against the Go tree that the release ships, where it holds a part of that: programs cut so
// cannot be built. cut: files of the release that it does not hold, or, of lacks, not as the disk has them. extra: files that are neither
// the release's nor were there before. What the disk holds does not count: it can have changed since deliver looked at it.
func pullGoCut(ships map[string]applySide, lacks []string, old, tree map[string]pullEntry) (cut, extra []string) {
	in, part, lacked := func(path string) bool { return strings.HasPrefix(path, applyGoTreeRel+"/") }, false, pullSet(lacks)
	for path := range tree {
		if in(path) {
			part = true
			if _, ok := ships[path]; !ok && old[path].Mode == "" {
				extra = append(extra, path)
			}
		}
	}
	if !part {
		return nil, nil
	}
	for path := range ships {
		if in(path) && (tree[path].Mode == "" || lacked[path]) {
			cut = append(cut, path)
		}
	}
	sort.Strings(cut)
	sort.Strings(extra)
	return cut, extra
}

func pullGoExtraWords(extra []string, again string) string {
	return fmt.Sprintf("the update's commit would hold %d file(s) in %s that are not the release's: %s. No commit was made. Move each out of %s, then run %s.", len(extra), applyGoTreeRel, pullSomeNames(extra), applyGoTreeRel, again)
}

func pullGoCutWords(cut []string, blind, sparse bool, again string) string {
	first, add := "", ignoreAdd(applyGoTreeRel)
	if sparse {
		add = strings.Replace(add, " add -f ", " add --sparse -f ", 1)
	}
	if blind {
		const list = "git --literal-pathspecs ls-files -z -- " + applyGoTreeRel + " | git update-index -z "
		first = "`" + list + "--no-assume-unchanged --stdin` and `" + list + "--no-skip-worktree --stdin`, for git was told not to look at a file of it, then "
	}
	return fmt.Sprintf("the update's commit would hold %s without %d of its files as the release ships them, because they were staged, taken out of git's index, ignored or hidden from it, so no other checkout could build the programs: %s. No commit was made. From the project's root run %s`%s`, then run %s.", applyGoTreeRel, len(cut), pullSomeNames(cut), first, add, again)
}

// pullSpelledNote: how the old name comes to stay is a directory that is spelled another way, or a version of the project's under it.
func pullSpelledNote(files []string, list, again string) string {
	return fmt.Sprintf("NOTE deliver-old-spelling the update's commit holds %d file(s) of the release under another spelling of the name, and this volume takes the two names for one: %s (full list: %s). "+
		"Where a volume tells them apart, the release's files are missing. Look that git has the text you want under the old names, rename them in git, by way of a third name, commit that on this branch, and run %s, which pushes it", len(files), pullSomeNames(files), list, again)
}

// pullComposedNote: git on a Mac takes a name of its command line and of the disk in the composed form alone.
func pullComposedNote(files []string, list, again string) string {
	return fmt.Sprintf("NOTE deliver-composed-mode git holds the names of %d file(s) of the release in the composed form, and not in the mode of the release that stands beside each: %s (full list: %s). Give git's entries those modes, commit that on this branch, and run %s, which pushes it", len(files), pullSomeNames(files), list, again)
}

func pullLacksNote(files []string, list, again string) string {
	return fmt.Sprintf("NOTE deliver-not-in-commit %d file(s) are on disk as the release ships them, and the update's commit does not hold them so, because they were staged, taken out of git's index or ignored: %s (full list: %s). `git --literal-pathspecs add -f -- <path>` and then `git --literal-pathspecs commit -- <path>` on this branch put one in; then run %s, which pushes it", len(files), pullSomeNames(files), list, again)
}

func pullKeepsNote(files []string, list, again string) string {
	return fmt.Sprintf("NOTE deliver-not-removed %d file(s) that the release takes away are not on disk, and the update's commit still holds them, because the update did not remove them: %s (full list: %s). `git --literal-pathspecs commit -- <path>` on this branch takes one out; then run %s, which pushes it", len(files), pullSomeNames(files), list, again)
}

// pullModeLeft is of a core file whose text is the release's, or the project's own by an answer, and whose mode is not the release's, which
// is mode. Git is told too: where core.fileMode is false it does not look at the disk's.
func pullModeLeft(pair pullPair, whole []string, path, mode string) string {
	sign, at := "+x", nextQuote(path)
	if mode != "755" {
		sign = "-x"
	}
	return "NOTE deliver-mode " + base.ShownName(path) + ": its mode is not the release's: run `chmod " + sign + " " + at + " && git update-index --chmod=" + sign + " -- " + at +
		"`, then run " + pullDeliverAgain(pair, whole)
}

func pullModeSetNote(path, mode string) string {
	return "NOTE deliver-mode-set " + base.ShownName(path) + ": the update's commit gives it the release's mode, " + mode + ", which the disk has"
}

func pullLinkNote(path string) string {
	return "NOTE deliver-link " + base.ShownName(path) + ": the release takes this file away, and the update's commit holds a link in its place that no release put there: look whether it belongs in it"
}

func pullMarksNote(path string, at []int) string {
	return fmt.Sprintf("NOTE deliver-conflict-marks %s: line(s) %s look like the marks of a conflict of git's, and the project's last commit did not have them. A text of the project's own that shows such marks is named here too: look whether they belong in it", base.ShownName(path), strings.Trim(fmt.Sprint(at), "[]"))
}

func pullModeNote(path string) string {
	return "NOTE deliver-mode " + base.ShownName(path) + ": the update's commit gives it a mode that no release asked for. The release has no such file, so which mode is right is the project's to say"
}

func pullDroppedNote(d pullDropped) string {
	return "NOTE hard-remedies-dropped " + base.ShownName(d.Path) + " " + d.Why
}

// pullRetakenIn is what the commit holds, for the notes on the files a step took as the pull's own.
type pullRetakenIn struct {
	Same, Take, Now, Changed map[string]bool
	Apart                    []pullEntry
}

// pullRetakenNotes: one note for each such file, by what the commit takes of it.
func pullRetakenNotes(rows []pullRerecorded, in pullRetakenIn) []string {
	split := map[string]bool{}
	for _, e := range in.Apart {
		split[e.Path] = true
	}
	var out []string
	for _, r := range rows {
		step := "pull " + r.Step
		if r.Step == "" {
			step = PullRecordVerb
		}
		start := "NOTE pull-writes-rerecorded " + base.ShownName(r.Path) + " "
		left := in.Same[r.Path] || !in.Take[r.Path] && in.Now[r.Path]
		switch {
		case left:
			out = append(out, start+"re-recorded by "+step+"; nothing of it is in this commit")
		case !in.Take[r.Path] || !split[r.Path] && !in.Changed[r.Path]:
			out = append(out, start+"re-recorded by "+step+"; nothing of it is in this commit, because git shows no change to it (a change made to it is in an earlier commit)")
		case r.Step == "":
			out = append(out, start+"re-recorded by "+step+" at the operator's request; your change to it is in this commit")
		default:
			out = append(out, start+"absorbed by "+step+", which re-recorded it as the pull's own; changed between driver steps (a WORKLIST or step-7 edit, or yours); that change is now in this commit")
		}
	}
	return out
}

// pullVersionSaid is a release's VERSION as the subject names it, or the commit when it holds no plain word.
func pullVersionSaid(text []byte, commit string) string {
	v := base.TrimSpaceC(string(text))
	if !pullPlainWord(v) {
		return commit
	}
	return v
}

func pullDeliverSubject(from, to string) string {
	return "chore(ai-dlc-update): reconcile distribution " + from + " → " + to
}

// pullDeliverMessage is the commit's message. Rows are the lines of the pull's runs, notes the NOTE lines of the runs and of deliver.
func pullDeliverMessage(subject string, rows []string, decisions []byte, before int, notes []string) ([]byte, error) {
	resolved := map[string]bool{}
	for _, l := range rows {
		if strings.HasPrefix(l, ApplyResolved+"\t") {
			resolved[l] = true
		}
	}
	settled := 0
	for _, l := range strings.Split(string(decisions), "\n") {
		if d, ok := ApplyDecisionParse(l); ok && (d.Kind == keyConflictHunk || d.Kind == keyClassifyConflict || d.Kind == keyBlend) {
			settled++
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n\nBuckets applied: %d. Conflicts settled without asking (each in %s): %d.\nOverrides resolved before the first apply: %d.\nLog: %s\n",
		subject, len(resolved), KeyDecisionsRel, settled, before, ReportRel)
	if len(notes) > 0 {
		b.WriteString("\nNOTE rows:\n")
		for _, n := range notes {
			b.WriteString(strings.ReplaceAll(n, "\t", " ") + "\n")
		}
	}
	if strings.IndexByte(b.String(), 0) >= 0 {
		return nil, fmt.Errorf("the commit's message would hold a NUL byte")
	}
	return []byte(b.String()), nil
}

const (
	pullAdjudication = "layer-adjudication"
	pullApproved     = "merge-preapproved"
)

// pullOwedIDs is the id of the work each line of the register leaves owed, "" for none, a line for each record that
// classifyLayerRegister gives.
func pullOwedIDs(register string) []string {
	var out []string
	for _, l := range strings.Split(register, "\n") {
		if base.TrimSpaceC(l) == "" {
			continue
		}
		var m, owed map[string]json.RawMessage
		id := ""
		if json.Unmarshal([]byte(l), &m) == nil && json.Unmarshal(m["owed"], &owed) == nil && json.Unmarshal(owed["id"], &id) != nil {
			id = string(owed["id"]) // a number
		}
		out = append(out, id)
	}
	return out
}

// pullAdjudications is a decision row for each line of the register that a verdict of this pull rests on.
func pullAdjudications(open []ClassifySubject, register []classifyLayerRecord, owed []string) []ApplyDecision {
	of := map[string]bool{}
	for _, s := range open {
		of[s.Digest] = s.Digest != ""
	}
	clean := strings.NewReplacer("\t", " ", "\n", " ", "\r", " ", "\x00", " ").Replace
	var out []ApplyDecision
	for i, r := range register {
		if !of[r.Digest] {
			continue
		}
		why := "register " + r.Clause + ": " + r.Reason + " [read entry_line: " + r.EntryLine + " | core_line: " + r.CoreLine + "]"
		if owed[i] != "" {
			why += " [owed " + owed[i] + "]"
		}
		out = append(out, ApplyDecision{Kind: pullAdjudication, Path: clean(r.Entry), Digest: r.Digest, Decider: "model", Verdict: clean(r.Verdict), Evidence: clean(why)})
	}
	return out
}

// pullDeliverDecisions is the decisions file with the rows rendered from the register, and one row of the operator's approval when there is
// one and none otherwise. A verdict the model wrote itself goes where the register gives that digest. The same
// facts give the same bytes again.
func pullDeliverDecisions(text []byte, rendered []ApplyDecision, approval *ApplyDecision) ([]byte, error) {
	if _, err := pullDecisionPaths(text); err != nil {
		return nil, err
	}
	is, of := map[string]bool{}, map[string]bool{}
	for _, d := range rendered {
		l, err := ApplyDecisionLine(d)
		if err != nil {
			return nil, err
		}
		is[l], of[d.Digest] = true, true
	}
	approved := ""
	if approval != nil {
		var err error
		if approved, err = ApplyDecisionLine(*approval); err != nil {
			return nil, err
		}
	}
	var out strings.Builder
	found := false
	for _, l := range strings.SplitAfter(string(text), "\n") {
		row := strings.TrimSuffix(l, "\n")
		d, _ := ApplyDecisionParse(row)
		switch {
		case d.Kind == pullApproved && (row != approved || found):
			continue
		case d.Kind == pullApproved:
			found = true
		case d.Kind == pullAdjudication && d.Decider == "model" && of[d.Digest] && !is[row]:
			continue
		}
		out.WriteString(l)
	}
	add := rendered
	if approval != nil {
		add = append(append([]ApplyDecision(nil), rendered...), *approval)
	}
	if len(add) == 0 {
		return []byte(out.String()), nil
	}
	return pullDecisionsAdd([]byte(out.String()), add)
}

// pullBmad is what deliver does about the project's BMAD manifest.
type pullBmad struct {
	Note              string
	Tell, Stop, Write bool // tell the findings; stop the step; record the manifest as checked
}

// pullBmadDecide: rec is the manifest of the last check, "" for none, now the one there; exit and said are the check's. The first check has
// nothing to compare with, so its findings are told and stop nothing.
func pullBmadDecide(rec, now string, exit int, said string) pullBmad {
	switch {
	case rec == now:
		return pullBmad{Note: "NOTE bmad-probe unchanged"}
	case exit != 0 && exit != 1:
		return pullBmad{Note: strings.TrimRight(fmt.Sprintf("NOTE bmad-probe SKIP rc=%d %s", exit, strings.ReplaceAll(said, "\t", " ")), " ")}
	case rec == "":
		return pullBmad{Note: fmt.Sprintf("NOTE bmad-probe no-baseline rc=%d", exit), Tell: exit == 1, Write: true}
	case exit == 1:
		return pullBmad{Tell: true, Stop: true}
	}
	return pullBmad{Note: "NOTE bmad-probe pass", Write: true}
}

func pullBmadWords(again string) string {
	return "the BMAD manifest changed and an invocation the rulebook makes no longer resolves (see the lines above). Run npx bmad-method install, or revert the BMAD change, then run " + again + "."
}

func pullBmadParse(text []byte) (string, error) {
	h, lines, err := pullRecordSplit(text, pullBmadWord)
	if err != nil {
		return "", err
	}
	if h.Version != "1" || len(h.Rest) != 1 || !pullIsID(h.Rest[0]) || len(lines) != 0 {
		return "", fmt.Errorf("it is not one %s line", pullBmadWord)
	}
	return h.Rest[0], nil
}
