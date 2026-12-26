package release

import (
	"fmt"

	"ai-dlc/internal/base"
)

// repoMapRule is one rule of `check enforcement-map`: the ids it reports under, and what it finds in the
// tree. An error is why it could not judge; what it found before that still counts.
type repoMapRule struct {
	IDs   []string
	Judge func(t *repoTree) ([]base.Finding, error)
}

func repoMapRules() []repoMapRule {
	return append(append(repoMapRulesA(), repoMapRulesB()...), append(repoMapRulesC(), repoMapRulesD()...)...)
}

// repoMap runs every rule over one reading of the tree.
func repoMap(w base.World) base.Result { return repoMapRun(w, repoMapRules()) }

func repoMapRun(w base.World, rules []repoMapRule) base.Result {
	t := newRepoTree(w)
	var a repoAnswer
	for _, r := range rules {
		found, err := r.Judge(t)
		own := map[string]bool{}
		for _, id := range r.IDs {
			own[id] = true
		}
		for _, f := range found {
			if !own[f.Rule] {
				err = fmt.Errorf("a finding under %s came from the rule of %v: %s", f.Rule, r.IDs, base.FindingLine(f))
			}
		}
		a.add(found, err)
	}
	return a.result(w, RepoVerbMap)
}
