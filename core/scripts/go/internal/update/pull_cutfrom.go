package update

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
)

// PullCutFrom is `pull cut-from <branch>`. No move to the branch in the reflog prints nothing and is exit 0.
func PullCutFrom(w base.World, args []string) base.Result {
	if len(args) != 1 || args[0] == "" {
		fmt.Fprintf(w.Stderr, "usage: %s <branch>\n", NextStep(PullCutFromVerb))
		return base.Result{Exit: 2}
	}
	from, found := "", false
	p, _, err := pullProject(w)
	if err == nil {
		from, found, err = pullCutFrom(p, args[0])
	}
	if err != nil {
		fmt.Fprintf(w.Stderr, "%s: %v\n", PullCutFromVerb, err)
		return base.Result{Exit: 2}
	}
	if !found {
		return base.Result{Values: map[string]string{"outcome": "none"}}
	}
	fmt.Fprintln(w.Stdout, from)
	return base.Result{Values: map[string]string{"outcome": "printed"}}
}

func pullCutFrom(p Proj, branch string) (from string, found bool, err error) {
	out := p.Git(nil, "reflog", "--format=%gs")
	if out.Err != nil || out.Exit != 0 {
		return "", false, pullGitFailed("reflog", out)
	}
	from, found = pullCutFromPick(out.Stdout, branch)
	return from, found, nil
}

func pullGitFailed(what string, out base.Out) error {
	if out.Err != nil {
		return fmt.Errorf("git %s did not run: %w", what, shownErr(out.Err))
	}
	// The first line of what git said: the whole goes into an answer of one line.
	said, _, _ := strings.Cut(base.TrimSpaceC(string(out.Stderr)), "\n")
	return fmt.Errorf("git %s failed with exit %d: %s", what, out.Exit, base.ShownName(said))
}
