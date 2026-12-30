package base_test

import (
	"os"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// What undoes a verb's work asks the same repository as the verb.
func TestGitWorldAtExit(t *testing.T) {
	var got base.Cmd
	var undo func(base.World)
	plain := base.World{Run: func(c base.Cmd) base.Out { got = c; return base.Out{} }}
	verb := plain
	verb.AtExit = func(f func(base.World)) { undo = f }
	base.GitWorld(verb).AtExit(func(side base.World) { side.Run(base.Cmd{Argv: []string{"git", "reset"}}) })
	base.GitWorld(verb).AtExit(nil) // adds nothing, as without the wrap
	undo(plain)
	if !slices.Equal(got.Unset, base.GitVars()) {
		t.Errorf("the undoing's git drops %q", got.Unset)
	}
}

// Only a git loses the names; what it sets itself, and what its call already drops, stay as they were.
func TestGitWorldDropsForGitAlone(t *testing.T) {
	var got base.Cmd
	w := base.GitWorld(base.World{Run: func(c base.Cmd) base.Out { got = c; return base.Out{} }})
	own := append(make([]string, 0, 40), "MINE")
	w.Run(base.Cmd{Argv: []string{"git", "commit"}, Unset: own, Env: []string{"GIT_GRAFT_FILE=/x"}, Dir: "/d", OutputFile: "/o"})
	if !slices.Equal(got.Unset, append([]string{"MINE"}, base.GitVars()...)) || got.Env[0] != "GIT_GRAFT_FILE=/x" || got.Dir != "/d" || got.OutputFile != "/o" {
		t.Errorf("git: %+v", got)
	}
	if own[:2][1] != "" {
		t.Error("the caller's list was written to")
	}
	w.Run(base.Cmd{Argv: []string{"bash", "suite.sh"}})
	if len(got.Unset) != 0 {
		t.Errorf("a project's own command lost %q", got.Unset)
	}
	w.Run(base.Cmd{})
}

func init() { base.RunTests = basetest.RunShared }

// ownGitPlaces holds, beside the project, an empty repository and a directory in none. TestOwnGitWorld writes none of it.
var ownGitPlaces = basetest.Share(func(m *basetest.Making) error {
	if err := os.Mkdir(m.Place("no-repository"), 0o755); err != nil {
		return err
	}
	return auditMake(m, "init", "-q", m.Place("other"))
}, basetest.Installed())

// A root in no repository passes too, while GIT_DIR names none either.
func TestOwnGitWorld(t *testing.T) {
	basetest.Beside(t)
	w, _, places := ownGitPlaces.ReadOnly(t)
	other, bare := places["other"], places["no-repository"]
	for _, r := range []struct {
		name, root, gitDir string
		pass               bool
	}{
		{"own, unset", w.Root, "unset", true},
		{"own, empty", w.Root, "", false},
		{"own, named", w.Root, w.Root + "/.git", true},
		{"own, another's", w.Root, other + "/.git", false},
		{"own, nothing's", w.Root, other + "/nowhere", false},
		{"none, unset", bare, "unset", true},
		{"none, empty", bare, "", true},
		{"none, another's", bare, other + "/.git", false},
		{"none, nothing's", bare, other + "/nowhere", true},
		{"no root, another's", "", other + "/.git", false},
	} {
		in := w
		if r.gitDir != "unset" {
			in = basetest.Inherit(w, "GIT_DIR", r.gitDir)
			// The control: a plain git follows the variable.
			if out := base.Git(in, r.root, "rev-parse", "--absolute-git-dir"); (out.Exit == 0) != (r.gitDir != "" && !strings.HasSuffix(r.gitDir, "nowhere")) {
				t.Fatalf("%s: the control: %d %s", r.name, out.Exit, out.Stderr)
			}
		}
		{
			out, err := base.OwnGitWorld(in, r.root)
			if (err == nil) != r.pass {
				t.Errorf("%s: %v", r.name, err)
			}
			if err != nil || r.root == bare {
				continue
			}
			if said := base.Git(out, r.root, "rev-parse", "--absolute-git-dir"); strings.TrimSpace(string(said.Stdout)) != w.Root+"/.git" {
				t.Errorf("%s: git answers for %q", r.name, said.Stdout)
			}
		}
		// A World that drops the name already is judged by what git answers, not by the text of the variable.
		if _, err := base.OwnGitWorld(base.GitWorld(in), r.root); err != nil && r.root != "" {
			t.Errorf("%s, dropped before: %v", r.name, err)
		}
	}
}

// The program's own World tells an empty variable from one that is not there.
func TestRealWorldEnvSet(t *testing.T) {
	t.Setenv("AI_DLC_ENVSET_TEST", "")
	w := base.RealWorld()
	if !w.EnvSet("AI_DLC_ENVSET_TEST") || w.EnvSet("AI_DLC_ENVSET_TEST_NOT_THERE") {
		t.Error("an empty variable reads as one that is not there, or the other way round")
	}
}
