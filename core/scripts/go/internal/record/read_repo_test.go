package record

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// The places of refShared: a shallow and a full clone of the project, and a linked worktree of it.
const (
	refShallow = "shallow"
	refFull    = "full"
	refLinked  = "wt"
)

// refSharedShas is the history of refShared, set once that is made.
var refSharedShas refShas

// refBuild writes the schema and the history of newRefRepoToChange into a preparation's project, and gives its commits.
func refBuild(m *basetest.Making) (refShas, error) {
	data, errText := readRealSchema()
	if errText != "" {
		return refShas{}, errors.New(errText)
	}
	s, err := sprintParseSchema(data)
	if err != nil {
		return refShas{}, err
	}
	var failed error
	git := func(args ...string) string {
		if failed != nil {
			return ""
		}
		argv := append([]string{"git", "-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "commit.gpgsign=false"}, args...)
		out := m.World.Run(base.Cmd{Dir: m.World.Root, Argv: argv})
		if out.Err != nil || out.Exit != 0 {
			failed = fmt.Errorf("git %v: exit %d %v\n%s%s", args, out.Exit, out.Err, out.Stdout, out.Stderr)
		}
		return strings.TrimSpace(string(out.Stdout))
	}
	put := func(rel, content string) {
		p := filepath.Join(m.World.Root, rel)
		failed = errors.Join(failed, os.MkdirAll(filepath.Dir(p), 0o755), os.WriteFile(p, []byte(content), 0o644))
	}
	rel, _ := base.InLayout(m.World.Layout, sprintSchemaDist)
	put(rel, string(data))
	x := refHistory(s, put, func(msg string) string {
		git("add", "-A")
		git("commit", "-q", "--allow-empty", "-m", msg)
		return git("rev-parse", "HEAD")
	})
	return x, failed
}

// refShared is the project of newRefRepoToChange with two clones of it and a linked worktree. It is only read.
var refShared = basetest.Share(func(m *basetest.Making) error {
	var err error
	if refSharedShas, err = refBuild(m); err != nil {
		return err
	}
	var failed error
	git := func(args ...string) {
		out := base.Git(m.World, m.World.Root, args...)
		if out.Err != nil || out.Exit != 0 {
			failed = errors.Join(failed, fmt.Errorf("git %v: exit %d %v %s", args, out.Exit, out.Err, out.Stderr))
		}
	}
	from := "file://" + m.World.Root
	git("clone", "-q", "--depth", "1", from, m.Place(refShallow))
	git("clone", "-q", from, m.Place(refFull))
	git("worktree", "add", "-q", "--detach", m.Place(refLinked))
	return failed
})
