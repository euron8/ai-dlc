package checks

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// layerBadFS notes what is asked of it, and fails what bad names: "look <path>" fails every call on a path, and
// "read <path>" fails what reads its text or its names.
type layerBadFS struct {
	base.FS
	bad   string
	asked map[string]bool
}

var errLayerBad = errors.New("input/output error")

func (f layerBadFS) fails(p string, read bool) bool {
	f.asked["look "+p] = true
	if read {
		f.asked["read "+p] = true
	}
	return f.bad == "look "+p || read && f.bad == "read "+p
}

func (f layerBadFS) ReadFile(p string) ([]byte, error) {
	if f.fails(p, true) {
		return nil, errLayerBad
	}
	return f.FS.ReadFile(p)
}

func (f layerBadFS) ReadDir(p string) ([]string, error) {
	if f.fails(p, true) {
		return nil, errLayerBad
	}
	return f.FS.ReadDir(p)
}

func (f layerBadFS) Stat(p string) (base.Info, error) {
	if f.fails(p, false) {
		return base.Info{}, errLayerBad
	}
	return f.FS.Stat(p)
}

func (f layerBadFS) Lstat(p string) (base.Info, error) {
	if f.fails(p, false) {
		return base.Info{}, errLayerBad
	}
	return f.FS.Lstat(p)
}

// Whichever one file, directory or call of git fails, no rule here passes, skips or finds: each is exit 2.
func TestInstalledRulesOneFailure(t *testing.T) {
	t.Parallel()
	in := layerWorld(t)
	artpathPut(t, in.Root, ".claude/rules/sub/a.md", "Text.\n")
	artpathPut(t, in.Root, "tests/fixtures/a/README.md", DrivableMarker+"\n")
	artpathPut(t, in.Root, "tests/fixtures/b/"+drivableDriver, "")
	hook, _ := basetest.World(t, basetest.Installed())
	artpathPut(t, hook.Root, ".claude/settings.json", hookregText(t, hookregAll()))
	artpathPut(t, hook.Root, ".claude/settings.local.json", "{}")
	artpathPut(t, hook.Root, ".claude/hooks/"+base.FrameHookFile, "")
	if err := os.Chmod(filepath.Join(hook.Root, ".claude/hooks", base.FrameHookFile), 0o755); err != nil {
		t.Fatal(err)
	}
	art, _ := artpathWorld(t, []string{"box/one/s7/x.md", "log/rec/y.md"})
	artpathPut(t, art.Root, "declared/paths.txt", "areas:\n  box/two\n")
	dist, d := rulefileTreeOf(t)
	artpathPut(t, dist.Root, d.skill+"/steps/sub/a.md", "Text.\n")
	artpathPut(t, dist.Root, d.skills+"/ai-dlc-update/SKILL.md", "Text.\n")
	here, _ := basetest.World(t)
	here.Root = replacedRoot(t)
	here.Cwd = here.Root
	for _, c := range []struct {
		w    base.World
		verb string
		args []string
	}{
		{in, LayerVerb, nil}, {in, LayerVerb, []string{in.Root}}, {hook, HookregVerb, nil}, {hook, HookregVerb, []string{"--root", hook.Root}}, {in, DrivableVerb, nil},
		{in, RulefileVerb, nil}, {art, ArtpathVerb, nil}, {art, ArtpathVerb, []string{"--root", art.Root}}, {dist, RulefileVerb, nil}, {here, WritefmtVerb, nil},
	} {
		// Only git's reads are kept: the layer and artifact verbs ask rev-parse, ls-files and log alone, so nothing clears them, the other four verbs start no git, and gh is not reached, for no world has a file in .github/workflows.
		run, open, asked := layerAnswers(c.w.Run), c.w.FS, map[string]bool{}
		call := func(bad string, asked map[string]bool) base.Result {
			c.w.FS = layerBadFS{open, bad, asked}
			c.w.Run = func(cmd base.Cmd) base.Out {
				key := "git " + strings.Join(cmd.Argv, " ")
				if asked[key] = true; key == bad {
					return base.Out{Exit: 129, Stdout: []byte("true\n")}
				}
				return run(cmd)
			}
			return base.Call(c.w, c.verb, c.args...)
		}
		if r := call("", asked); len(asked) < 5 || r.Exit != 0 || r.Status != "" {
			t.Fatalf("%s: %d things asked, exit %d %s, %v\n%s", c.verb, len(asked), r.Exit, r.Status, r.Findings, r.PrintedErr)
		}
		// Whether there is a .git only says how git's own refusal is taken, and git does not refuse here.
		delete(asked, "look "+c.w.Root+"/.git")
		if c.verb == LayerVerb {
			// The scan roots are the installed grammar's alone: neither the distribution's place for it nor what the
			// project declares beside it says anything here.
			for _, p := range []string{"core/skills/ai-dlc/layer-contract.yaml", "core/skills/ai-dlc/artifact-path-grammar.md", layerSkill + "/artifact-paths.md"} {
				delete(asked, "look "+c.w.Root+"/"+p)
			}
		}
		for bad := range asked {
			if r := call(bad, map[string]bool{}); r.Exit != 2 {
				t.Errorf("%s %q, layout %v, with a failing %s: exit %d %s", c.verb, c.args, c.w.Layout, strings.ReplaceAll(bad, c.w.Root, "."), r.Exit, r.Status)
			}
		}
	}
}

// What no rule here can judge is exit 2, never a pass and never a skip.
func TestInstalledRulesRefuse(t *testing.T) {
	t.Parallel()
	w, _ := basetest.World(t, basetest.Installed())
	artpathPut(t, w.Root, "tests/fixtures/a/README.md", DrivableMarker+"\n")
	artpathPut(t, w.Root, "other/b/"+drivableDriver, "")
	artpathPut(t, w.Root, "loop/c/x", "")
	for at, to := range map[string]string{"tests/fixtures/a/" + drivableDriver: drivableDriver, "loop/c/README.md": "README.md"} {
		if err := os.Symlink(to, filepath.Join(w.Root, at)); err != nil {
			t.Fatal(err)
		}
	}
	artpathPut(t, w.Root, "CLAUDE.md", "Plain text.\n")
	art, _ := artpathWorld(t, []string{"box/one/s7/x.md"})
	none := w
	none.Root += "/none"
	for _, c := range []struct {
		w    base.World
		verb string
		args []string
	}{
		{w, HookregVerb, []string{"--bogus", w.Root}}, {w, HookregVerb, []string{"--root", "missing/dir"}},
		{w, DrivableVerb, []string{"--bogus", w.Root + "/other"}}, {w, DrivableVerb, nil}, {w, DrivableVerb, []string{"--dir", w.Root + "/loop"}},
		{w, RulefileVerb, []string{"--fail-on", "bogus"}}, {art, ArtpathVerb, []string{"--root", "missing/dir"}},
		{none, LayerVerb, nil}, {w, LayerVerb, []string{"missing/dir"}},
	} {
		if r := base.Call(c.w, c.verb, c.args...); r.Exit != 2 || r.Status != "" {
			t.Errorf("%s %q: exit %d %s", c.verb, c.args, r.Exit, r.Status)
		}
	}
}
