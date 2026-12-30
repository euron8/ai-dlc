package state

import (
	"errors"
	"fmt"

	"ai-dlc/internal/base"
	"ai-dlc/internal/checks"
	"ai-dlc/internal/record"
)

// retroStage stages paths as they are on disk, a removal included, and gives those that then differ from HEAD. A
// path git was told to ignore is left out and said.
func retroStage(w base.World, paths ...string) ([]string, error) {
	for _, p := range paths {
		held, err := retroGitNames(w, "--literal-pathspecs", "ls-files", "-z", "--", p)
		if err != nil {
			return nil, err
		}
		if len(held) == 0 {
			if there, err := retroOnDisk(w, retroAt(w, p)); err != nil {
				return nil, err
			} else if !there {
				continue
			}
			if ignored, err := retroGitAsk(w, "check-ignore", "-q", "--", p); err != nil {
				return nil, err
			} else if ignored {
				fmt.Fprintf(w.Stderr, "%s is ignored by git: left out of the commit\n", base.ShownName(p))
				continue
			}
		}
		if _, err := retroGit(w, "--literal-pathspecs", "add", "-A", "--", p); err != nil {
			return nil, err
		}
	}
	return retroGitNames(w, append([]string{"--literal-pathspecs", "diff", "-z", "--cached", "--name-only", "--no-renames", "HEAD", "--"}, paths...)...)
}

// RetroCommitVerb makes the retro's one commit.
const RetroCommitVerb = "retro commit"

func init() {
	base.Register(base.Verb{Name: RetroCommitVerb, Usage: "<N>", Run: RetroCommit})
}

// retroCommitDocs is what the retro writes outside the state directory.
var retroCommitDocs = []string{"docs/retro", "docs/reviews", "docs/escalations", "docs/ai-dlc-feedback" + ".md"}

// RetroCommit commits every tracked change, the state paths the project keeps and the retro's documents, once
// the audit of the rule files has nothing against it. A refusal leaves the changes staged.
func RetroCommit(w base.World, args []string) base.Result {
	if len(args) != 1 || !retroSprintOK(args[0]) {
		return base.Usage(w, RetroCommitVerb)
	}
	w, no := retroOwn(w, RetroCommitVerb)
	if no != nil {
		return *no
	}
	fail := func(err error) base.Result {
		fmt.Fprintf(w.Stdout, "COMMIT: HARD_BLOCK %v; nothing committed\n", retroSaid(err))
		return retroCannot(w, RetroCommitVerb, err)
	}
	if err := retroTopIsRoot(w); err != nil {
		return fail(err)
	}
	schema, err := record.StatefileSchemaRead(w)
	if err != nil {
		return fail(err)
	}
	var paths []string
	for _, e := range schema.Entries {
		if e.Inside && e.Tracked {
			paths = append(paths, e.Path)
		}
	}
	if len(paths) == 0 {
		fmt.Fprintln(w.Stdout, "COMMIT: HARD_BLOCK the durable path set is empty")
		return retroAnswer(1, "no-durable-set")
	}
	if _, err := retroGit(w, "add", "-u", "--", ":/"); err != nil {
		return fail(err)
	}
	if _, err := retroStage(w, append(paths, retroCommitDocs...)...); err != nil {
		return fail(err)
	}
	if none, err := retroGitAsk(w, "diff", "--cached", "--quiet"); err != nil {
		return fail(err)
	} else if none {
		fmt.Fprintln(w.Stdout, "COMMIT: none — nothing to commit")
		return retroAnswer(0, "none")
	}
	audit := retroCall(w, checks.RuleFiles, "--fail-on=local-deterministic")
	switch audit.Exit {
	case 0:
	case 1:
		fmt.Fprintln(w.Stdout, "COMMIT: HARD_BLOCK rule-file audit — tier-1 finding(s) in locally-owned or unresolved rule files; nothing committed")
		for _, f := range audit.Findings { // the rest of what the audit prints does not hold the commit
			fmt.Fprintln(w.Stdout, "  "+base.FindingLine(f))
		}
		fmt.Fprintf(w.Stdout, "COMMIT: fix each finding in the working tree, then re-run `%s`\n", base.Command(RetroCommitVerb, args[0]))
		return retroAnswer(1, "rule-files")
	default:
		retroShow(w, audit)
		return fail(errors.New("rule-file audit unevaluable"))
	}
	if _, err := retroGit(w, "commit", "-q", "-m", "docs(retro): sprint "+args[0]+" retrospective, reviews, and process improvements"); err != nil {
		return fail(err)
	}
	sha, err := retroGitLine(w, "rev-parse", "HEAD")
	if err != nil {
		return retroCannot(w, RetroCommitVerb, err)
	}
	fmt.Fprintf(w.Stdout, "COMMIT: %s\n", sha)
	return retroAnswer(0, "committed")
}
