package gate

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
	"ai-dlc/internal/state"
)

// The states several tests begin from, each made once by git and copied for every test (docs/go-unit-standards.md 5.10).

// madeGit runs git in the preparation's project, one command after the other.
func madeGit(w base.World, runs ...[]string) (said string, err error) {
	for _, args := range runs {
		out := base.Git(w, w.Root, append([]string{"-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "maintenance.auto=false"}, args...)...)
		if out.Err != nil || out.Exit != 0 {
			return "", fmt.Errorf("git %q: exit %d, %v: %s", args, out.Exit, out.Err, out.Stderr)
		}
		said = string(out.Stdout)
	}
	return said, nil
}

func madeFiles(w base.World, files map[string]string) error {
	for rel, text := range files {
		path := filepath.Join(w.Root, rel)
		if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o755), os.WriteFile(path, []byte(text), 0o644)); err != nil {
			return err
		}
	}
	return nil
}

// madeOurs puts our own files where the World's layout has them; from gives each one's text.
func madeOurs(w base.World, from func(dist string) (string, error), dists ...string) error {
	for _, dist := range dists {
		at, ok := record.OursPath(w, dist)
		if !ok {
			return fmt.Errorf("%s has no place in this layout", dist)
		}
		text, err := from(dist)
		if err == nil {
			err = errors.Join(os.MkdirAll(filepath.Dir(at), 0o755), os.WriteFile(at, []byte(text), 0o644))
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// shippedDir is the directory of our own files above this package: core of the repository, or .claude of an installed tree.
func shippedDir() (string, error) {
	d, err := os.Getwd()
	for ; err == nil && filepath.Dir(d) != d; d = filepath.Dir(d) {
		for _, top := range []string{"core", ".claude"} {
			if _, there := os.Stat(filepath.Join(d, top, "skills/ai-dlc")); there == nil {
				return filepath.Join(d, top), nil
			}
		}
	}
	return "", errors.Join(err, errors.New("our own files are in neither layout above the test"))
}

// shipped is the text of one of our files, by its place in the repository, under core/.
func shipped(dist string) (string, error) {
	dir, err := shippedDir()
	if err != nil {
		return "", err
	}
	data, err := os.ReadFile(filepath.Join(dir, strings.TrimPrefix(dist, "core/")))
	return string(data), err
}

const madeTree = "tree" // the place of a linked worktree

var (
	// rotateMade is a committed verdict with its sidecar.
	rotateMade = basetest.Prepare(func(m *basetest.Making) error {
		err := madeFiles(m.World, map[string]string{rotateMadeStem + ".verdict.json": rotateDoc("p-s3-x", "FAIL"), rotateMadeStem + ".repair.md": "r"})
		if err == nil {
			_, err = madeGit(m.World, []string{"add", "-A"}, []string{"commit", "-qm", "x"})
		}
		return err
	})

	// rotateLinkedMade is a committed verdict, and a linked worktree on a branch of its own.
	rotateLinkedMade = basetest.Prepare(func(m *basetest.Making) error {
		err := madeFiles(m.World, map[string]string{rotateMadeStem + ".verdict.json": rotateDoc("p-s3-x", "PASS")})
		if err == nil {
			_, err = madeGit(m.World, []string{"add", "-A"}, []string{"commit", "-qm", "x"}, []string{"worktree", "add", "-q", m.Place(madeTree)})
		}
		return err
	})

	// otherMade is another repository, with the one commit "other".
	otherMade = basetest.Prepare(func(m *basetest.Making) error {
		_, err := madeGit(m.World, []string{"commit", "-q", "--allow-empty", "-m", "other"})
		return err
	})

	// armsTreeMade is armsProject with a transcript, committed as "theirs", and a linked worktree at that commit.
	armsTreeMade = basetest.Prepare(func(m *basetest.Making) error {
		err := errors.Join(armsLay(m.World), madeFiles(m.World, map[string]string{"t.jsonl": ""}))
		if err == nil {
			_, err = madeGit(m.World, []string{"add", "-A"}, []string{"commit", "-q", "-m", "theirs"}, []string{"worktree", "add", "-q", "--detach", m.Place(madeTree)})
		}
		return err
	})

	joinRowsSha string // the commit of joinRowsMade, once that is made
	// joinRowsMade is armsProject with a little of everything the rows of a gate look at, committed.
	joinRowsMade = basetest.Prepare(func(m *basetest.Making) error {
		err := errors.Join(armsLay(m.World),
			madeOurs(m.World, shipped, "core/skills/ai-dlc/artifact-path-grammar"+".md", "core/skills/ai-dlc/layer-contract"+".yaml"),
			madeFiles(m.World, map[string]string{planDir + "/s7/stories/a.md": "---\nstatus: review\n---\n# A\n", pendingFile: "", "talk/t.jsonl": "",
				planDir + "/s7/r.md": "# R\n", outDir + "/specs/s7/one/SPEC.md": "# S\n", "docs/retro/s7/retro" + ".md": "# Retro\n"}))
		if err == nil {
			joinRowsSha, err = madeGit(m.World, []string{"add", "-A"}, []string{"commit", "-q", "-m", "one"}, []string{"rev-parse", "HEAD"})
		}
		if len(joinRowsSha) > 40 {
			joinRowsSha = joinRowsSha[:40]
		}
		return err
	})

	// joinFinishedMade is a project whose retro of sprint 3 is merged and pushed, with verdicts of sprints 3 and 4 live.
	joinFinishedMade = basetest.Prepare(func(m *basetest.Making) error {
		w := joinNamed(m.World)
		err := errors.Join(madeOurs(w, shipped, "core/schemas/pipeline-state-paths.json", "core/schemas/audit-anchors.json"), madeFiles(w, map[string]string{outDir + "/keep": ""}))
		if err != nil {
			return err
		}
		for _, run := range []struct {
			f    ruleFunc
			args []string
		}{{record.SnapshotUpdate, []string{"--init", "retro" + ".md", "3"}}, {state.RetroAnchor, []string{"3"}}} {
			if res, said := joinSaid(w, run.f, run.args...); res.Exit != 0 {
				return fmt.Errorf("%v: %+v\n%s", run.args, res, said)
			}
		}
		if err := madeFiles(w, map[string]string{joinMine + ".verdict.json": rotateDoc("p-s3-x", "FAIL"), joinOther + ".verdict.json": rotateDoc("q-s4-x", "FAIL")}); err != nil {
			return err
		}
		bare := m.Place("origin.git")
		_, err = madeGit(w, []string{"add", "-A"}, []string{"commit", "-q", "-m", "merged"}, []string{"init", "-q", "--bare", "-b", "main", bare},
			[]string{"remote", "add", "origin", bare}, []string{"push", "-q", "origin", "main"})
		return err
	})
)

var (
	rotateMadeStem = outDir + rotateLive1 + "a-" + rotateT1
	joinMine       = outDir + rotateLive1 + "p-" + rotateT1
	joinOther      = outDir + rotateLive1 + "q-" + rotateT1
)
