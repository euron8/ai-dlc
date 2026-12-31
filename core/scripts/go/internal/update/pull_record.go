package update

import (
	"errors"
	"fmt"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// PullRecord is `pull record <base> <theirs> [-- <path>...]`: files the session changed by hand on a finished pull are
// taken as the pull's. Each must be named, and deliver tells of each. It writes the record and nothing in the project.
func PullRecord(w base.World, args []string) base.Result { return pullRecord(w, args, SelfupArtifacts) }

func pullRecord(w base.World, args []string, artifacts pullArtifacts) base.Result {
	if len(args) < 2 || len(args) == 3 || (len(args) > 3 && args[2] != "--") {
		return pullUsage(w, PullRecordVerb, "<base> <theirs> [-- <path>...]")
	}
	from, theirs, named := args[0], args[1], map[string]bool{}
	if len(args) > 2 {
		named = pullSet(args[3:])
	}
	pair, word, err := pullCommits(w, from, theirs)
	if word != "" {
		return pullRefuse(w, "record "+word, 2, err)
	}
	r, err := pullBegin(w, pair, true)
	if err != nil {
		return pullStop(w, "record begin", err)
	}
	unfinished, err := record.StatefileApplying(w)
	if err != nil {
		return pullRefuse(w, "record marker", 2, err)
	}
	if unfinished {
		return pullRefuse(w, "record-pull-unfinished", 1, errors.New("this pull has not finished: "+applyRun(PullFinishVerb, pair.from, pair.theirs)+applyCarriedHint+" comes first. Nothing was written."))
	}
	kept, err := pullKeptRead(w, r.GitDir)
	if err != nil {
		return pullRefuse(w, "record records", 2, err)
	}
	if kept.Writes.Theirs != pair.theirs || kept.closed(pair.theirs) {
		return pullRefuse(w, "record-no-record", 1, errors.New("no step of a pull to "+pair.theirs+" has recorded what it wrote in this project, or that pull is delivered and another has begun since. Nothing was written."))
	}
	listed, err := artifacts(w, r.GitDir, pair.theirs)
	if err != nil {
		return pullRefuse(w, "record records", 2, err)
	}
	g, err := pullGather(w, r.Proj, r.GitDir, kept.Snapshot, pair, pullAlwaysOf(listed))
	var moved []pullAbsorbed
	if err == nil {
		moved, err = pullMoved(r.Proj, g, kept.Snapshot, kept.Writes.Rows, pullEditsFor{Late: true, Added: true})
	}
	if err != nil {
		return pullRefuse(w, "record-read", 2, err)
	}
	if g.StateWhy != nil {
		fmt.Fprintf(w.Stderr, "pull: the pipeline's own files cannot be told from the project's (%v), so a file edited since the pull's last step is named only when the pull wrote it\n", shownErr(g.StateWhy))
	}
	command := []string{pair.from, pair.theirs, "--"}
	left := 0
	for _, m := range moved {
		command = append(command, m.Path)
		if !named[m.Path] {
			left++
			fmt.Fprintln(w.Stdout, pullMovedNote(m))
		}
	}
	if left > 0 {
		return pullRefuse(w, "record-path-unnamed", 1, fmt.Errorf("%d file(s) above changed since the pull's last step and were not named. Nothing was written. Move your own edit out of each file named above that does not belong in the update, and name every one whose new content does; deliver tells of each in the pull request. With all of them: %s", left, applyRun(PullRecordVerb, command...)))
	}
	// What was taken is told before it is taken: after a failure between the two, a second try still tells it.
	if err := pullRetake(w, r.GitDir, kept, pair.theirs, "", moved); err != nil {
		return pullRefuse(w, "record-write", 2, err)
	}
	n, err := pullWritesSave(w, r.Proj, r.GitDir, g, kept.Snapshot, named)
	if err != nil {
		return pullRefuse(w, "record-write", 2, err)
	}
	fmt.Fprintf(w.Stdout, "NOTE pull-writes-recorded %d %s\n", n, pair.theirs)
	return base.Result{Values: map[string]string{"outcome": "recorded"}}
}

// pullStop prints a refusal of a shared part of the steps; any other error stops the step what.
func pullStop(w base.World, what string, err error) base.Result {
	var stop *pullRefused
	if !errors.As(err, &stop) {
		return pullRefuse(w, what, 2, err)
	}
	for _, row := range stop.Rows {
		fmt.Fprintln(w.Stdout, row)
	}
	return pullRefuse(w, stop.What, stop.Exit, err)
}
