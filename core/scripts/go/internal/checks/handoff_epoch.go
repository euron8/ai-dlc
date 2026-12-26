package checks

import (
	"fmt"
	"slices"
	"strings"
)

// Two of the rules bind only a story from after they came. Each came with the program that stated it before this
// module, or with this module, in either layout.
var (
	handoffOldPaths = []string{"scripts/ai-dlc/" + handoffOldName, "core/scripts/" + handoffOldName}
	handoffGoPaths  = []string{"scripts/ai-dlc/go/go.mod", "core/scripts/go/go.mod"}
)

const handoffStrictMark = "# HE_STRICT_TIER: 1"

// strict says whether a missing head line and a placeholder are refused: the story's base holds the older program
// with its mark, or this module.
func (r *handoffRun) strict(base handoffTree) (bool, error) {
	for _, p := range handoffGoPaths {
		if base.has(p) {
			return true, nil
		}
	}
	for _, p := range handoffOldPaths {
		if !base.has(p) {
			continue
		}
		text, err := r.text(base, p)
		if err != nil {
			return false, err
		}
		if slices.Contains(strings.Split(text, "\n"), handoffStrictMark) {
			return true, nil
		}
	}
	return false, nil
}

// blockDue says whether the capture-heads block is owed by a story: "" when the story was first added after the
// commit that brought the block, otherwise why it is let off. That commit is the one that added the render to the
// older program; only a history with none takes the one that added this module. Where a shallow history ends, a file
// counts as added there. An error means git does not say.
func (r *handoffRun) blockDue(sha, story string) (string, error) {
	at := handoffShort(sha)
	var failed error
	first := func(args ...string) string {
		out := r.git(append([]string{"log", "--reverse", "--format=%H"}, args...)...)
		if !carriedRan(out) {
			if failed == nil {
				failed = checksErrorf("whether %s owes a capture-heads block cannot be told: git does not read the history of %s", story, at)
			}
			return ""
		}
		return carriedFirst(out.Stdout)
	}
	rule := first(append([]string{"-S--render-dar", sha, "--"}, handoffOldPaths...)...)
	if rule == "" && failed == nil {
		rule = first(append([]string{"--diff-filter=A", sha, "--"}, handoffGoPaths...)...)
	}
	if failed != nil {
		return "", failed
	}
	if rule == "" {
		return fmt.Sprintf("undecidable: no commit on the history of %s brings the capture-heads block", at), nil
	}
	added := first("--diff-filter=A", sha, "--", ":(literal)"+story)
	if failed != nil {
		return "", failed
	}
	if added == "" {
		return fmt.Sprintf("undecidable: no commit on the history of %s adds %s", at, story), nil
	}
	older, err := r.ancestor(rule, added)
	if err != nil || older {
		return "", err
	}
	return fmt.Sprintf("legacy: the story's first commit %s predates %s, the commit that brought the block", handoffShort(added), handoffShort(rule)), nil
}

// ancestor says whether one commit is on the history of another. An error means git does not say.
func (r *handoffRun) ancestor(old, late string) (bool, error) {
	out := r.git("merge-base", "--is-ancestor", old, late)
	if out.Err != nil || out.Exit > 1 {
		return false, checksErrorf("git does not say whether %s is an ancestor of %s", handoffShort(old), handoffShort(late))
	}
	return out.Exit == 0, nil
}
