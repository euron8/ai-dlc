package base_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// corePut writes a file under the root, its directories included.
func corePut(t *testing.T, w base.World, path, text string) {
	t.Helper()
	p := filepath.Join(w.Root, path)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

const coreTestList = "# Core\n\n```\ncore_manifest:\n  - SKILL.md\n  - steps/*.md\n  - core-manifest.md\n  - hooks/*\n  - scripts/ai-dlc/*\n```\n"

var coreLayouts = map[string]struct {
	opts     []basetest.Option
	manifest string
	update   string
}{
	"distribution": {nil, "core/skills/ai-dlc/core-manifest.md", "core/skills/ai-dlc-update/"},
	"installed":    {[]basetest.Option{basetest.Installed()}, ".claude/skills/ai-dlc/core-manifest.md", ".claude/skills/ai-dlc-update/"},
}

func TestPathsCore(t *testing.T) {
	for name, l := range coreLayouts {
		t.Run(name, func(t *testing.T) {
			w, c := basetest.World(t, append(l.opts, basetest.In("some/subdir"))...)
			corePut(t, w, l.manifest, coreTestList)
			for path, want := range map[string]int{
				".claude/skills/ai-dlc/steps/retro.md":   0,
				"./.claude/skills/ai-dlc/steps/retro.md": 0,
				"src/app.txt":                            1,
			} {
				if got := base.PathsCore(w, []string{path}); got.Exit != want {
					t.Errorf("%s: exit %d, want %d", path, got.Exit, want)
				}
			}
			if out := c.Stdout(); strings.Count(out, "\n") != 3 || strings.Count(out, l.manifest) != 3 {
				t.Errorf("not one line a path, naming the manifest:\n%s", out)
			}
			for _, args := range [][]string{nil, {""}, {"./"}, {"a", "b"}} {
				if got := base.PathsCore(w, args); got.Exit != 2 {
					t.Errorf("%q: exit %d", args, got.Exit)
				}
			}
		})
	}
}

func TestPathsCoreList(t *testing.T) {
	const want = ".claude/skills/ai-dlc/SKILL.md\n.claude/skills/ai-dlc/steps/*.md\n.claude/skills/ai-dlc/core-manifest.md\n.claude/hooks/*\nscripts/ai-dlc/*\n"
	for name, l := range coreLayouts {
		t.Run(name, func(t *testing.T) {
			w, c := basetest.World(t, l.opts...)
			corePut(t, w, l.manifest, coreTestList)
			if got := base.PathsCoreList(w, nil); got.Exit != 0 || c.Stdout() != want {
				t.Errorf("exit %d:\n%s", got.Exit, c.Stdout())
			}
			if got := base.PathsCoreList(w, []string{"x"}); got.Exit != 2 {
				t.Errorf("an argument: exit %d", got.Exit)
			}
		})
	}
}

// Without a manifest that lists something, no verb answers that a path is, or is not, core.
func TestPathsCoreCannotTell(t *testing.T) {
	for name, l := range coreLayouts {
		for state, put := range map[string]func(t *testing.T, w base.World){
			"missing":        func(t *testing.T, w base.World) {},
			"empty":          func(t *testing.T, w base.World) { corePut(t, w, l.manifest, "") },
			"without a list": func(t *testing.T, w base.World) { corePut(t, w, l.manifest, "core_manifest:\n```\n") },
			"unreadable":     func(t *testing.T, w base.World) { corePut(t, w, l.manifest+"/in/the/way", "") },
			"no fixture list": func(t *testing.T, w base.World) {
				corePut(t, w, l.update+"reconcile/setup-sites.md", "core_manifest:\n  - core/hooks/*\n")
				corePut(t, w, l.update+"fixture-manifest.md/in/the/way", "")
			},
		} {
			t.Run(name+" "+state, func(t *testing.T) {
				w, c := basetest.World(t, l.opts...)
				put(t, w)
				if got := base.PathsCore(w, []string{"src/app.txt"}); got.Exit != 2 {
					t.Errorf("paths core: exit %d", got.Exit)
				}
				if got := base.PathsCoreList(w, nil); got.Exit != 2 {
					t.Errorf("paths core-list: exit %d", got.Exit)
				}
				if c.Stdout() != "" || c.Stderr() == "" {
					t.Errorf("printed %q, said why %q", c.Stdout(), c.Stderr())
				}
			})
		}
	}
}

func TestPathsCoreSetupSites(t *testing.T) {
	for name, l := range coreLayouts {
		t.Run(name, func(t *testing.T) {
			w, c := basetest.World(t, l.opts...)
			corePut(t, w, l.update+"reconcile/setup-sites.md", "core_manifest:\n  - core/hooks/*\n")
			corePut(t, w, l.update+"fixture-manifest.md", "core_manifest:\n  - core/fixtures/one/**\n")
			if got := base.PathsCoreList(w, nil); got.Exit != 0 || c.Stdout() != ".claude/hooks/*\ntests/fixtures/one/**\n" {
				t.Errorf("exit %d:\n%s", got.Exit, c.Stdout())
			}
		})
	}
}

// paths map needs no manifest in either layout.
func TestPathsMap(t *testing.T) {
	for name, l := range coreLayouts {
		t.Run(name, func(t *testing.T) {
			for _, c := range []struct {
				in, out, says string
				exit          int
			}{
				{"", "", "", 0},
				{"core/hooks/a\nREADME.md\n", ".claude/hooks/a\nREADME.md\n", "", 0},
				{"core/hooks/a\ncore/nowhere/b\ncore/hooks/c\n", ".claude/hooks/a\n", "core/nowhere/b", 2},
			} {
				w, ctl := basetest.World(t, l.opts...)
				ctl.SetStdin([]byte(c.in))
				got := base.PathsMap(w, nil)
				if got.Exit != c.exit || ctl.Stdout() != c.out || !strings.Contains(ctl.Stderr(), c.says) {
					t.Errorf("%q: exit %d, %q, %q", c.in, got.Exit, ctl.Stdout(), ctl.Stderr())
				}
				if got := base.PathsMap(w, []string{"x"}); got.Exit != 2 {
					t.Errorf("an argument: exit %d", got.Exit)
				}
			}
		})
	}
}
