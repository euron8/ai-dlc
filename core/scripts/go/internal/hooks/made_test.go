package hooks

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// The states several tests begin from, each made once by git and copied for every test (docs/go-unit-standards.md 5.10).

// madeGit runs git in the preparation's project, one command after the other.
func madeGit(w base.World, runs ...[]string) error {
	for _, args := range runs {
		out := base.Git(w, w.Root, append([]string{"-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "maintenance.auto=false"}, args...)...)
		if out.Err != nil || out.Exit != 0 {
			return fmt.Errorf("git %q: exit %d, %v: %s", args, out.Exit, out.Err, out.Stderr)
		}
	}
	return nil
}

func madeFile(path, text string) error {
	return errors.Join(os.MkdirAll(filepath.Dir(path), 0o755), os.WriteFile(path, []byte(text), 0o644))
}

const madeTree = "tree" // the place of a linked worktree

var (
	// shcmdCommitMade is an empty commit, and a linked worktree at it.
	shcmdCommitMade = basetest.Prepare(func(m *basetest.Making) error {
		return madeGit(m.World, []string{"commit", "-q", "--allow-empty", "-m", "base"}, []string{"worktree", "add", "-q", "--detach", m.Place(madeTree)})
	})

	// writeDerivMade is, by the project's place in its repository, a project AI/DLC is installed into, whose data.txt holds two
	// lines, and a second checkout where it holds three.
	writeDerivMade = map[string]*basetest.Prepared{"": writeDerivMake(""), "/app": writeDerivMake("/app")}

	// tAdvUpdateMade is a commit, and a linked worktree on an update branch.
	tAdvUpdateMade = basetest.Prepare(func(m *basetest.Making) error {
		return errors.Join(madeFile(m.World.Root+"/core.txt", "core\n"), madeGit(m.World, []string{"add", "-f", "core.txt"}, []string{"commit", "-q", "-m", "core.txt"},
			[]string{"worktree", "add", "-q", "-b", shcmdAdvUpdate + "x", m.Place(madeTree)}))
	}, basetest.Installed())

	// tAdvPublishedMade is branch main, tracked at the one commit it holds, and a linked worktree on the branch "second".
	tAdvPublishedMade = basetest.Prepare(func(m *basetest.Making) error {
		return errors.Join(madeFile(m.World.Root+"/core.txt", "core\n"), madeGit(m.World, []string{"add", "-f", "core.txt"}, []string{"commit", "-q", "-m", "core.txt"},
			[]string{"config", "--local", "remote.origin.url", "/nowhere"},
			[]string{"config", "--local", "remote.origin.fetch", "+refs/heads/*:refs/remotes/origin/*"},
			[]string{"config", "--local", "branch.main.remote", "origin"},
			[]string{"config", "--local", "branch.main.merge", "refs/heads/main"},
			[]string{"update-ref", "refs/remotes/origin/main", "HEAD"},
			[]string{"symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/main"},
			[]string{"worktree", "add", "-q", "-b", "second", m.Place(madeTree)}))
	}, basetest.Installed())

	// operCappedMade is a rulebook that holds the cap's sentence, committed before the passes of a series.
	operCappedMade = basetest.Prepare(func(m *basetest.Making) error { return operRulebook(m.World, "00:30:00") })

	// operOwesMade is an install of a release that asks a pass for its artifact_sha, committed before the passes of a series.
	operOwesMade = basetest.Prepare(func(m *basetest.Making) error {
		return operCommitted(m.World, ".claude/.ai-dlc"+"-version", "version: 9999.0.0\n", "2026-04-01T00:00:00Z", "install")
	})

	// remedCommitMade is one empty commit, in the distribution's layout and in an installed one.
	remedCommitMade = [2]*basetest.Prepared{remedMade(nil), remedMade([]basetest.Option{basetest.Installed()})}
	remedSideMade   = remedMade(nil, "side")
	remedThirdMade  = remedMade(nil, "side", "third")
	remedInMade     = remedMade(nil, "/.claude/worktrees/in")
	remedAroundMade = remedMade(nil, "side", "/.claude/worktrees/in", "/src/w1")
)

// remedMade is a commit and a linked worktree at each path: one that begins with a slash lies in the project, any other is a place.
func remedMade(opts []basetest.Option, trees ...string) *basetest.Prepared {
	return basetest.Prepare(func(m *basetest.Making) error {
		runs := [][]string{{"commit", "-q", "--allow-empty", "-m", "x"}}
		for _, at := range trees {
			if at[0] == '/' {
				at = m.World.Root + at
			} else {
				at = m.Place(at)
			}
			runs = append(runs, []string{"worktree", "add", "-q", "--detach", at})
		}
		return madeGit(m.World, runs...)
	}, opts...)
}

func writeDerivMake(sub string) *basetest.Prepared {
	return basetest.Prepare(func(m *basetest.Making) error {
		at := m.World.Root + sub
		return errors.Join(madeFile(at+"/.claude/skills/ai-dlc/SKILL.md", "s\n"), madeFile(at+"/data.txt", "a\nb\n"),
			madeGit(m.World, []string{"add", "-A"}, []string{"commit", "-q", "-m", "x"}, []string{"worktree", "add", "-q", "--detach", m.Place(madeTree)}),
			madeFile(m.Place(madeTree)+sub+"/data.txt", "a\nb\nc\n"))
	}, basetest.Installed())
}
