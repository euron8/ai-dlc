package update

import "fmt"

// pullUnrecordedNote is what a step prints when no step of a pull to this theirs has recorded what it wrote: nothing can be
// compared then, and nothing is refused for it.
const pullUnrecordedNote = "NOTE pull-writes-unrecorded no record of this pull's own writes for this theirs (a pull begun under an earlier engine), so an edit made since its last driver step is not checked"

// pullMovedWords says why files that moved since the pull's last step stop the step form, and the way on. again is
// the whole command the step was called by.
func pullMovedWords(form, from, theirs, again string, paths []string) string {
	what := fmt.Sprintf("%d file(s) above changed after the last step of this pull (%s, %s, %s or %s): ", len(paths), PullApplyVerb, PullFinishVerb, PullMergeVerb, PullRecordVerb)
	const state = " The pipeline's own state files are never named here; do not revert them."
	if form == "apply" {
		// The pull is not finished, so neither finish nor merge is the way on: only the apply writes its files again.
		return what + "your own edit since then, or an edit made after an apply that is not finished. Nothing was written. This apply is unfinished, so " + PullFinishVerb +
			" is not the way on (it answers that the pull is not applied) and " + PullMergeVerb + " is not either (it takes every such file as the pull's own). For each file: copy it out of the tree; undo the edit by hand until `git hash-object --no-filters <path>` prints the `recorded` blob of its line, or run `git checkout -- <path>` where the line says `recorded none`. Then run " +
			again + ", redo the edit on the file it wrote, and run " + NextStep(PullFinishVerb, from, theirs) + " only after that apply prints its NEXT line. An edit of your own, as against one the pull sent you to make, is made again after the pull request merges, not before the finish." + state
	}
	return what + "your own edit since then, a merge the pull sent you to make after its last step, or what a commit hook of this project rewrote. Nothing was written. Move your own edits to the files above aside (stash them, or commit them on the working branch) and make them again after the pull request merges; a new file of yours is moved out of the project, and a file you had changed before the pull and staged since is unstaged with `git restore --staged -- <path>`. If the pull sent you to make the change, run this one command, which names every file above, so that the record takes it; the pull request tells of each: " +
		NextStep(PullRecordVerb, append([]string{from, theirs, "--"}, paths...)...) + " . Then run " + again + "." + state
}
