package update

import (
	"slices"
	"strings"
)

// What `pull resolve` answers from what was read.

const pullUpstreamAsk = "ASK upstream-url .claude/.ai-dlc-version - The stamp records no upstream: which URL or local path should the distribution be cloned from? (premise: .claude/.ai-dlc-version:1)"

const pullEmptySentence = "nothing in this range reaches this consumer; the stamp is unchanged and this pull ends here"

// pullRefFacts is what is known of the two commits a pull goes between.
type pullRefFacts struct {
	Base, Theirs   string
	BaseIsAncestor bool // of theirs
	OnDefault      bool // theirs is on the release's default branch
}

// pullSameCommit is the word for a pair of one commit.
const pullSameCommit = "not-equal-to-base"

// pullRefRefused is the word of the first check the two commits fail, "" for none.
func pullRefRefused(f pullRefFacts) string {
	switch {
	case !f.BaseIsAncestor:
		return "base-is-ancestor"
	case !f.OnDefault:
		return "reachable-from-default-branch"
	case f.Base == f.Theirs:
		return pullSameCommit
	}
	return ""
}

// pullRangePaths reads the paths a range changes. delivers is true when one of them reaches a project. A path in
// a fixture delivers only when the fixture ships, so those fixtures are named for the caller to ask after.
func pullRangePaths(paths []string) (fixtures []string, delivers bool) {
	for _, p := range paths {
		rest, inFixtures := strings.CutPrefix(p, "core/fixtures/")
		name, _, below := strings.Cut(rest, "/")
		switch {
		case inFixtures && below:
			if !slices.Contains(fixtures, name) {
				fixtures = append(fixtures, name)
			}
		case strings.HasPrefix(p, "core/") || strings.HasPrefix(p, "templates/"):
			return nil, true
		}
	}
	return fixtures, false
}

// pullBranchSettled says whether HEAD's full ref name is a branch that no unfinished pull left.
func pullBranchSettled(ref string) bool {
	name, ok := strings.CutPrefix(ref, "refs/heads/")
	return ok && name != "" && !strings.HasPrefix(name, "ai-dlc-update/")
}

// pullFlatName is the place an older layout gave a script: "" for a path that had none.
func pullFlatName(dest string) string {
	name, ok := strings.CutPrefix(dest, "scripts/ai-dlc/")
	if !ok || strings.Contains(name, "/") {
		return ""
	}
	return "scripts/" + name
}
