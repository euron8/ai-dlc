package state

import (
	"fmt"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// RetroMergeVerb merges the retro's pull request.
const RetroMergeVerb = "retro merge"

func init() {
	base.Register(base.Verb{Name: RetroMergeVerb, Usage: "<pr>", Run: RetroMerge})
}

// RetroMerge merges a pull request and says what GitHub made of it. It merges nothing while this sprint's
// checkpoint decision to go to the retro is open or cannot be read.
func RetroMerge(w base.World, args []string) base.Result {
	if len(args) != 1 || !retroDigits(args[0]) {
		return base.Usage(w, RetroMergeVerb)
	}
	w, no := retroOwn(w, RetroMergeVerb)
	if no != nil {
		return *no
	}
	block := func(exit int, outcome, why string) base.Result {
		fmt.Fprintf(w.Stdout, "MERGE: HARD_BLOCK %s — %s; nothing was merged\n", outcome, why)
		return retroAnswer(exit, outcome)
	}
	routing, err := deployRoutingRead(w)
	if err != nil {
		return block(2, "checkpoint", retroSaid(err))
	}
	snap, _, err := retroReadText(w, record.SnapshotPath(w))
	if err != nil {
		return block(2, "sprint", retroSaid(err))
	}
	sprint, named := record.SnapshotSprintID(record.SnapshotParse(snap))
	if !named || !retroSprintOK(sprint) {
		sprint = ""
	}
	switch retroMergeGuard(routing, sprint) {
	case retroMergeNoName:
		return block(1, "sprint", record.OutputName+"/"+record.SnapshotName+" names no sprint_id, so this sprint's checkpoint decision cannot be found")
	case retroMergeAsk:
		if r := RetroRouted(w, sprint); r.Exit != 0 {
			return block(r.Exit, "checkpoint", "sprint "+sprint+"'s checkpoint decision is open")
		}
	}
	merge := w.Run(base.Cmd{Dir: w.Root, Argv: []string{"gh", "pr", "merge", args[0], "--squash", "--delete-branch"}})
	w.Stdout.Write(merge.Stdout)
	w.Stderr.Write(merge.Stderr)
	exit := merge.Exit
	if merge.Err != nil {
		fmt.Fprintf(w.Stderr, "%s: gh pr merge: %v\n", RetroMergeVerb, retroSaid(merge.Err))
		exit = 2
	}
	view := w.Run(base.Cmd{Dir: w.Root, Argv: []string{"gh", "pr", "view", args[0], "--json", "state", "--jq", ".state"}})
	state := ""
	if view.Err == nil && view.Exit == 0 {
		state = base.TrimSpaceC(string(view.Stdout))
	} else {
		w.Stderr.Write(view.Stderr)
		if view.Err != nil {
			fmt.Fprintf(w.Stderr, "%s: gh pr view: %v\n", RetroMergeVerb, retroSaid(view.Err))
		}
	}
	line, merged := retroMergeSays(state, exit)
	fmt.Fprintln(w.Stdout, line)
	switch {
	case merged:
		return retroAnswer(0, "merged")
	case state == "":
		// Whether it was merged is not known: that is no answer about the pull request.
		return retroAnswer(2, "failed")
	}
	return retroAnswer(1, "failed")
}
