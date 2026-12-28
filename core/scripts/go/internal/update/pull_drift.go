package update

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
)

// pullRegister is ClassifyRegister's shape.
type pullRegister func(base.World, ClassifyRefs, string, bool) (ClassifyRegistered, error)

// pullArtifacts is SelfupArtifacts's shape.
type pullArtifacts func(w base.World, gitDir, theirs string) ([]string, error)

// PullRegisterDrift is `pull register-drift <base> <theirs> <core-rel-path>`: the project's edit of one core file
// is moved into the layer system, and the files written are recorded as the pull's. It takes no lock.
func PullRegisterDrift(w base.World, args []string) base.Result {
	return pullDrift(w, args, ClassifyRegister, SelfupArtifacts)
}

func pullDrift(w base.World, args []string, register pullRegister, artifacts pullArtifacts) base.Result {
	if len(args) != 3 || args[2] == "" {
		return pullUsage(w, PullRegisterDriftVerb, "<base> <theirs> <core-rel-path>")
	}
	pair, word, err := pullCommits(w, args[0], args[1])
	if word != "" {
		return pullRefuse(w, "register-drift "+word, 2, err)
	}
	// A HARD row prints the path without the directory every core file is in.
	return pullDriftRun(w, pair, "core/"+strings.TrimPrefix(args[2], "core/"), register, artifacts)
}

// pullDriftRun is the work of the step on arguments that were taken. The records it needs are read first: a
// damaged one stops the step before anything is written.
func pullDriftRun(w base.World, pair pullPair, core string, register pullRegister, artifacts pullArtifacts) base.Result {
	p, gitDir, err := pullProject(w)
	var kept pullKept
	var listed []string
	if err == nil {
		kept, err = pullKeptRead(w, gitDir)
	}
	if err == nil {
		listed, err = artifacts(w, gitDir, pair.theirs)
	}
	if err != nil {
		return pullRefuse(w, "register-drift records", 2, err)
	}
	refs, err := classifyOpen(w, pair.rel, pair.dist, pair.from, pair.theirs, pair.root)
	if err != nil {
		return pullRefuse(w, "register-drift refs", 2, err)
	}
	done, err := register(w, refs, core, true)
	for _, line := range done.Lines {
		fmt.Fprintln(w.Stdout, line)
	}
	if err != nil {
		return pullRefuse(w, "register-drift", 2, err)
	}
	switch pullDriftExit(done) {
	case 1:
		fmt.Fprintf(w.Stdout, "PENDING register-drift %s\n", done.Outcome)
		return base.Result{Exit: 1, Values: map[string]string{"outcome": done.Outcome}}
	case 2:
		return pullRefuse(w, "register-drift", 2, fmt.Errorf("the registration did not say what it wrote (outcome %q)", done.Outcome))
	}
	var paths []string
	for _, p := range []string{done.Override, done.Extension, done.Reverted} {
		if p != "" {
			paths = append(paths, p)
		}
	}
	if err := pullHardAdd(w, p, gitDir, kept, pair.theirs, pullAlwaysOf(listed), paths); err != nil {
		pullHardLost(w, err, "pull: the files that register-drift wrote could not join the hard-remedies record; a theirs change before the next apply may leave them out of deliver's commit")
	}
	return base.Result{Values: map[string]string{"outcome": done.Outcome}}
}
