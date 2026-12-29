package update

import (
	"errors"
	"fmt"
	"strings"

	"ai-dlc/internal/base"
)

// pullGateRun is SelfupGate's shape.
type pullGateRun func(base.World, SelfupRange) (SelfupAnswer, error)

// PullGate is `pull gate <base> <theirs>`: may the engine update itself before the rest of the release. Exit 0
// OK, 1 DEFER, 2 UNDECIDED or could not run. The gate writes its own record and lists it as the pull's.
func PullGate(w base.World, args []string) base.Result { return pullGate(w, args, SelfupGate) }

func pullGate(w base.World, args []string, gate pullGateRun) base.Result {
	if len(args) != 2 {
		return pullUsage(w, PullGateVerb, "<base> <theirs>")
	}
	refs, word, err := pullCommits(w, args[0], args[1])
	if word != "" {
		return pullRefuse(w, "gate "+word, 2, err)
	}
	answer, err := gate(w, SelfupRange{Base: refs.from, Theirs: refs.theirs, Consumer: refs.root})
	if err != nil {
		r := pullRefuse(w, "self-update-gate", 2, err)
		r.Values["outcome"] = SelfupUndecided
		return r
	}
	v := pullGateVerdict(answer)
	fmt.Fprintln(w.Stdout, "GATE "+v.Word)
	for _, line := range pullGateRows(answer.Rows) {
		fmt.Fprintln(w.Stdout, line)
	}
	return base.Result{Exit: v.Exit, Values: map[string]string{"outcome": v.Outcome}}
}

// pullPair is the two commits of a later step, in the release the project's clone holds.
type pullPair struct {
	root, dist, from, theirs string
	rel                      *Dist // the step's one reader of dist
	proj                     Proj  // judged once, by pullProject
	gitDir                   string
}

func (p pullPair) release(w base.World) *Dist { return distShared(w, p.rel, p.dist) }

// pullCommits takes the <base> and <theirs> a later step was given. Nothing is fetched. theirs is the whole id of
// a commit, as `pull resolve` printed it, so that no step follows a branch that moved; base is any name of one.
// word is "" for a pair that can be used.
func pullCommits(w base.World, from, theirs string) (pair pullPair, word string, err error) {
	if !pullIsID(theirs) {
		return pair, "theirs-not-full-id", errors.New("<theirs> is the whole commit id " + applyRun(PullResolveVerb) + " prints")
	}
	p, gitDir, err := pullProject(w)
	if err != nil {
		return pair, "consumer-git-dir", err
	}
	dir, present, err := cloneFind(w, p, p.Root())
	if err == nil && !present {
		err = errors.New("the project keeps no release clone yet: run " + applyRun(PullResolveVerb))
	}
	if err != nil {
		return pair, "dist-clone", err
	}
	d := DistOpen(w, dir)
	id, err := d.Commit(theirs)
	if err == nil && id != theirs {
		err = errors.New(theirs + " is not itself a commit")
	}
	if err != nil {
		return pair, "ref-resolves-in-dist", err
	}
	pair = pullPair{root: p.Root(), dist: dir, theirs: theirs, rel: d, proj: p, gitDir: gitDir}
	if pair.from, err = d.Commit(from); err != nil {
		return pullPair{}, "base-resolves-in-dist", err
	}
	return pair, "", nil
}

// pullUsage prints how a step is called.
func pullUsage(w base.World, verb, usage string) base.Result {
	fmt.Fprintf(w.Stderr, "usage: %s %s\n", NextStep(verb), usage)
	return base.Result{Exit: 2}
}

// pullRefuse prints the line of a step that refused, what a form and a word, and why beside it.
func pullRefuse(w base.World, what string, exit int, cause error) base.Result {
	if cause != nil {
		fmt.Fprintf(w.Stderr, "pull: %v\n", cause)
	}
	fmt.Fprintf(w.Stdout, "REFUSED %s rc=%d\n", what, exit)
	// The word without its form, where the form is printed apart.
	_, word, apart := strings.Cut(what, " ")
	if !apart {
		word = what
	}
	values := map[string]string{"refused": word}
	if exit == 1 {
		values["outcome"] = "refused"
	}
	return base.Result{Exit: exit, Values: values}
}
