package update

import "ai-dlc/internal/base"

// pullNewerFacts is how the commit the stamp names, the release asked for, and the main of the release's repository lie.
type pullNewerFacts struct {
	Stamp, Theirs, Main string // commits
	Newer               bool   // the stamp's commit is in theirs' history
	Older               bool   // theirs is in the history of the stamp's commit
	StampOnMain         bool
	TheirsOnMain        bool
	MainOlder           bool // main is in the history of the stamp's commit
}

// pullNotNewer says why a pull to theirs would take the project off its line, and the way on; "" when it would not. A
// project stamped off main, as an install from a branch leaves it, may still be brought to main.
func pullNotNewer(f pullNewerFacts, flags ...string) string {
	if f.Newer || !f.Older && !f.StampOnMain && f.TheirsOnMain {
		return ""
	}
	why := "is no release after it: a pull there would take the project off the releases it follows"
	if f.Older {
		why = "is older: a pull there would take the project back"
	}
	on := "Run " + applyRun(PullResolveVerb) + ", which names the pull to make when there is one"
	switch {
	case f.StampOnMain:
	case f.MainOlder:
		on = "There is nothing to pull: upstream's main has nothing the project does not have"
	default:
		on = "The stamp's commit is not on upstream's main. To bring the project to main, run " + applyRun(PullApplyVerb, append(flags, f.Stamp, f.Main)...)
	}
	return "the stamp names " + f.Stamp + ", and " + base.ShownName(f.Theirs) + " " + why + ". " + on + "."
}
