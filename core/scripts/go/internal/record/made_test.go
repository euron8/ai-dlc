package record_test

import (
	"fmt"
	"path/filepath"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// The places of the states below: a linked worktree beside the project, a second repository, and a second
// worktree of a ledger's project.
const (
	madeLinked = "linked"
	madeOther  = "other"
	madeSecond = "second"
)

// madeGit runs git in the project of a preparation, one command after another, and stops at the first that fails.
func madeGit(m *basetest.Making, commands ...[]string) error {
	for _, args := range commands {
		out := base.Git(m.World, m.World.Root, append([]string{"-c", "user.name=t", "-c", "user.email=t@example.invalid"}, args...)...)
		if out.Err != nil || out.Exit != 0 {
			return fmt.Errorf("git %v: exit %d %v %s", args, out.Exit, out.Err, out.Stderr)
		}
	}
	return nil
}

var madeOneCommit = []string{"commit", "-q", "--allow-empty", "-m", "one"}

var (
	// readRepo is a project of one commit with a linked worktree beside it, another inside it at wt, and a
	// second repository. It is only read.
	readRepo = basetest.Share(func(m *basetest.Making) error {
		return madeGit(m, madeOneCommit,
			[]string{"worktree", "add", "-q", "--detach", m.Place(madeLinked)},
			[]string{"worktree", "add", "-q", "--detach", filepath.Join(m.World.Root, "wt")},
			[]string{"init", "-q", m.Place(madeOther)})
	})

	// secondMade is a project of one commit and a linked worktree outside it.
	secondMade = basetest.Prepare(func(m *basetest.Making) error {
		return madeGit(m, madeOneCommit, []string{"worktree", "add", "-q", "--detach", m.Place(madeSecond)})
	})

	// insideMade is a project of one commit and a linked worktree inside it, at wt.
	insideMade = basetest.Prepare(func(m *basetest.Making) error {
		return madeGit(m, madeOneCommit, []string{"worktree", "add", "-q", "--detach", filepath.Join(m.World.Root, "wt")})
	})
)
