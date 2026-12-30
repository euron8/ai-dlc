package update

import (
	"fmt"
	"slices"
	"strings"

	"ai-dlc/internal/base"
)

// The words of a delivery that finds no record of its update.

// pullNotIn is a file of the release that is not in the project as the update leaves it.
type pullNotIn struct{ Path, Why string }

// pullOther is another worktree whose records are of the update, At "" for none.
type pullOther struct {
	At     string
	Ready  bool     // the update can be delivered from there as it stands
	Unread []string // what kept one from being looked at
}

const pullNoRecord = "no record of this update is in this project's git directory"

// said is what the text ends in about the other worktrees.
func (o pullOther) said(pair pullPair) (out string) {
	switch {
	case o.Ready:
		out = " Its records are in the worktree " + nextQuote(o.At) + ": to deliver it from there, go there and run " + applyRun(PullDeliverVerb, pair.from, pair.theirs) + " in it."
	case o.At != "":
		out = " The worktree " + nextQuote(o.At) + " holds records of it as well, and it cannot be delivered from there as it stands."
	}
	if len(o.Unread) > 0 {
		out += " Another worktree could not be looked at, and may hold it: " + strings.Join(o.Unread, "; ") + "."
	}
	return out
}

// pullOnce is the steps that make the update here.
func pullOnce(pair pullPair, whole []string, staged bool, first string) string {
	reset := ""
	if staged {
		reset = "first take the update's files out of the index, or the delivery leaves them out: `git reset -q -- .` (it unstages everything, and a staged version that is not the file on the disk is lost, so save such a one before); then "
	}
	return reset + first + "run " + applyRun(PullApplyVerb, pair.from, pair.theirs) + ", then " + applyRun(PullFinishVerb, pair.from, pair.theirs) + ", and then run " + pullDeliverAgain(pair, whole) + "."
}

func pullUnrecordedWords(pair pullPair, whole []string, other pullOther, staged bool) string {
	out := pullNoRecord + ", and its stamp does not name the release, so no update to it was finished here. Nothing was written."
	if other.Ready {
		return out + other.said(pair)
	}
	return out + other.said(pair) + " If the update was made in another copy of the project, deliver it from there. If none was made, " + pullOnce(pair, whole, staged, "")
}

// pullAbort holds for every operation; what each of them takes is not said.
const pullAbort = "An abort is git's own: it can discard uncommitted and staged changes and the commits that the operation has made. Save what you want to keep first."

// pullSeries is what .git/sequencer alone stands for: a series whose stopped commit was made by hand or thrown away, lately or long ago.
const pullSeries = "series of cherry-picks or reverts"

func pullSeriesEnd() string {
	return "If it is left over from earlier, `git cherry-pick --quit` forgets it, for reverts too, and changes nothing else. If you want what is left of it, finish it."
}

// pullOpenState is what a refusal says of the open operation what: its state, and the way out of it.
func pullOpenState(what string) (state, way string) {
	if what == pullSeries {
		return "not ended", pullSeriesEnd()
	}
	return "in progress", "Finish it or abort it first. " + pullAbort
}

// pullAnyStaged: a finish of the operation of git would commit a file. One that only its name is in the index for (`git add -N`) counts, and a
// status shows it in the second column: as added, or as the new name of a file that was moved or copied.
func pullAnyStaged(rows []pullStatusRow) bool {
	return slices.ContainsFunc(rows, func(r pullStatusRow) bool {
		return r.XY[0] != ' ' && r.XY[0] != '?' || strings.IndexByte("ARC", r.XY[1]) >= 0
	})
}

// pullMidwayWords: an abort takes back every staged file, and a finish commits it. Out of the index, all of them stay. How the user ends
// what the user began is said in words: no command of it is printed.
func pullMidwayWords(pair pullPair, whole []string, what string, staged bool) string {
	if what == pullSeries {
		return fmt.Sprintf("a %s is not ended in the project. Nothing was written. %s Commits of it on this branch go out with the update. Then run %s.", what, pullSeriesEnd(), pullDeliverAgain(pair, whole))
	}
	const stash = "stash that by name (a new file needs `-u`), and none of the update's files; a conflict that you have resolved is in that stash too"
	way, nothing := "", "git has nothing of it to go on with"
	if what == "merge" {
		way, nothing = "If you resolved it wholly to the project's own side, that is right, and you can finish the merge. Otherwise do this. ", "it would be recorded without its changes"
	}
	way = "Nothing is staged, so as it stands a finish would record none of its changes. " + way + "If what it had changed is still on the disk, " + stash + ". " + pullAbort + " Then abort it, and begin it again after the delivery. After the abort"
	if staged {
		way = fmt.Sprintf("Files are staged: a finish commits them. If none of them is the update's or one that you want to keep, finish it or abort it. Otherwise do this first, in this order, and abort it last. Save each staged version that is not the file on the disk. Take every file out of the index, `git reset -q -- :/`, which leaves the disk as it is. Do not finish the %s from there: %s. As for what it had changed, %s; in a file that both changed, undo its part by hand. %s Then abort it, and begin it again after the delivery. After the abort",
			what, nothing, stash, pullAbort)
	}
	return fmt.Sprintf("a %s is in progress in the project, and the commit of the update would end it or be made in the middle of it. Nothing was written. What you finish on this branch goes out with the update. %s run %s.", what, way, pullDeliverAgain(pair, whole))
}

func pullLeftRows(left []pullNotIn) (out []string) {
	for _, l := range left {
		out = append(out, "NOTE deliver-not-whole "+base.ShownName(l.Path)+" "+l.Why)
	}
	return out
}

// was is where the stamp of before the update stands: HEAD, an older commit when the update is committed already, or "" when it is in none.
func pullNotWholeWords(pair pullPair, whole []string, n int, other pullOther, was string, staged bool) string {
	back := "its commit is " + pair.from
	switch was {
	case "HEAD":
		back = "`git checkout HEAD -- " + StampRel + "`"
	case "":
	default:
		back = "`" + nextShowTo("git", was+":"+StampRel, StampRel) + "`"
	}
	return fmt.Sprintf("the stamp names this release, %s, and %d file(s) above are not as the update leaves them, so it is not whole here. Nothing was written.", pullNoRecord, n) +
		other.said(pair) + " To make it whole here, do first what a line above says of its file. Then " + pullOnce(pair, whole, staged, "put the stamp back ("+back+") and ")
}

func pullBothRows(both, marked []string) (out []string) {
	for _, p := range marked {
		out = append(out, "NOTE deliver-unmerged "+base.ShownName(p)+" the release changed it and so did the project, and it holds lines like the marks of a merge that was not ended: look whether they belong in it")
	}
	for _, p := range both {
		out = append(out, "NOTE deliver-unmerged "+base.ShownName(p)+" the release changed it and so did the project, and without a record it is not known whether the two were merged: look that the release's change is in it")
	}
	return out
}

func pullUnplaced(core string) string {
	return "NOTE deliver-unverified " + base.ShownName(core) + " the update has no place in a project for this file of the release, so what became of it is not told"
}

func pullTemplateLeft(path string) string {
	return "NOTE deliver-template-left " + base.ShownName(path) + " the release changed its template, and the file is as it was before the update, so what the update puts in it is not in this delivery"
}

// pullTakenBackWords: the records are of a finished update, and the tree is not.
func pullTakenBackWords(pair pullPair, whole []string, staged bool) string {
	return "the records here are of the update to " + pair.theirs + ", and the project's stamp does not name that release: the update was taken back, by an abort or by hand. Nothing was written. To make it again, " + pullOnce(pair, whole, staged, "")
}

// pullBaseUnsure: from is the release of before the update, where it was told.
func pullBaseUnsure(pair pullPair, from string) string {
	why := "no commit of the project tells the release it was at before this update"
	if from != "" {
		why = "the project was at " + from + " before this update, and this command names " + pair.from
	}
	return "NOTE deliver-files-unverified " + why + ", so of the release's files only those of " + applyGoTreeRel + " were looked for"
}

func pullBaseUnsaid(pair pullPair) string {
	return "NOTE deliver-base-unverified no commit of the project holds the stamp of before this update, so that it was at " + pair.from + " is taken from the command"
}

func pullForeignRows(paths, made []string) (out []string) {
	for _, p := range paths {
		row := "NOTE deliver-not-the-releases " + base.ShownName(p)
		if slices.Contains(made, p) {
			row += " the release changed its template: left out, the update is not whole; your own edits inside go in with it"
		}
		out = append(out, row)
	}
	return out
}

func pullForeignWords(pair pullPair, whole, paths []string, other pullOther) string {
	return fmt.Sprintf("%s, and the %d file(s) above are changed and are no core files of the release. Nothing was committed. Each may be your own work, or the update's: a rendered agent definition, the settings, "+
		"a file that you answered is to go, an old copy that the update took away, a label or a stamp in a file of yours. The records that tell are in the copy of the project that ran the update.%s "+
		"To commit them whole with the update, which is the operator's to decide, run %s, with your own left out of it. To leave one of your own out, stash it before: `git --literal-pathspecs stash push -u -- <path>`.",
		pullNoRecord, len(paths), other.said(pair), pullDeliverAgain(pair, whole, paths...))
}

func pullOwedRows(owed []pullNotIn) (out []string) {
	for _, o := range owed {
		out = append(out, "NOTE deliver-owed "+base.ShownName(o.Path)+" "+o.Why)
	}
	return out
}

func pullAsBeforeNote(path string) string {
	return "NOTE deliver-as-before " + base.ShownName(path) + " the release changed it and so did the project, and it is now as it was before the update, so nothing of the release's change is in it. A merge that was settled wholly to the project's own side looks the same: if this one was, nothing is to be done"
}
