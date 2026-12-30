package checks

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// making lays a prepared state. The first thing that fails is kept, and nothing is done after it.
type making struct {
	w   base.World
	err error
}

// files writes files, a path and a text by turns, below dir.
func (m *making) files(dir string, files ...string) {
	for i := 0; i < len(files) && m.err == nil; i += 2 {
		p := filepath.Join(dir, files[i])
		if m.err = os.MkdirAll(filepath.Dir(p), 0o755); m.err == nil {
			m.err = os.WriteFile(p, []byte(files[i+1]), 0o644)
		}
	}
}

func (m *making) git(dir string, args ...string) string {
	if m.err != nil {
		return ""
	}
	out := m.w.Run(base.Cmd{Dir: dir, Argv: append([]string{"git", "-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "commit.gpgsign=false"}, args...)})
	if out.Err != nil || out.Exit != 0 {
		m.err = fmt.Errorf("git %q: exit %d, %v: %s", args, out.Exit, out.Err, out.Stderr)
	}
	return strings.TrimSuffix(string(out.Stdout), "\n")
}

// commit writes the files into the project, commits all of it and returns the commit.
func (m *making) commit(files ...string) string {
	m.files(m.w.Root, files...)
	m.git(m.w.Root, "add", "-A")
	m.git(m.w.Root, "commit", "-q", "--allow-empty", "-m", "seed")
	return m.git(m.w.Root, "rev-parse", "HEAD")
}

// committed prepares a project of one commit with the files.
func committed(files ...string) *basetest.Prepared {
	return basetest.Prepare(func(k *basetest.Making) error {
		m := making{w: k.World}
		m.commit(files...)
		return m.err
	})
}

const linkedName = "linked" // the place of a linked worktree

// linked prepares a project of two commits and a linked worktree, detached at the first.
func linked(first, second []string) *basetest.Prepared {
	return basetest.Prepare(func(k *basetest.Making) error {
		m := making{w: k.World}
		at := m.commit(first...)
		m.commit(second...)
		m.git(m.w.Root, "worktree", "add", "-q", "--detach", k.Place(linkedName), at)
		return m.err
	})
}
