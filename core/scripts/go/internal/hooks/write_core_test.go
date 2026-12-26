package hooks

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

const writeCoreTestManifest = "```yaml\ncore_manifest:\n  - SKILL.md\n  - steps/*.md\n  - templates/*.md\n  - team-roles/*.md\n" +
	"  - hooks/ai-dlc-*\n  - scripts/" + "ai-dlc" + "/*\n  - fixtures/alpha/**\n  - git-hooks/pre-push\n\n" +
	"consumer_machinery_home: own/tools/\ntemplates_local_home: own/shapes/\n```\n"

const writeCoreTestDev = "# Dev\nrule\n## Ownership\n- src/\n## Next\nafter\n"

func writeCorePut(t *testing.T, root, rel, text string) {
	t.Helper()
	p := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// writeCoreProject is a project with AI/DLC installed and both layers.
func writeCoreProject(t *testing.T) base.World {
	t.Helper()
	w, _ := writeTestWorld(t, basetest.Installed())
	for rel, text := range map[string]string{
		writeCoreStamp:                        "1\n",
		writeCoreSkill + "/overrides/o.md":    "o\n",
		writeCoreSkill + "/extensions/e.md":   "e\n",
		writeCoreManifest:                     writeCoreTestManifest,
		writeCoreSetup:                        writeCoreTestSites,
		writeCoreSkill + "/SKILL.md":          "skill\n",
		writeCoreSkill + "/steps/bad.md":      "a\n",
		".claude/team-roles/dev.md":           writeCoreTestDev,
		".claude/hooks/ai-dlc-x":              "x\n",
		writeCoreScripts + "check":            "c\n",
		"tests/fixtures/alpha/seed":           "s\n",
		"src/a.go":                            "a\n",
		".githooks/pre-push":                  "h\n",
		writeCoreScripts + "lib/old":          "l\n",
		writeCoreSkill + "/templates/plan.md": "p\n",
	} {
		writeCorePut(t, w.Root, rel, text)
	}
	return w
}

func writeCoreCall(t *testing.T, w base.World, tool string, input map[string]any) Answer {
	t.Helper()
	raw, err := json.Marshal(map[string]any{"hook_event_name": evPre, "tool_name": tool, "cwd": w.Cwd, "tool_input": input})
	if err != nil {
		t.Fatal(err)
	}
	p, err := frameParse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return writeCoreGuard(w, p)
}

func writeCoreQuiet(a Answer) bool {
	return a.Deny == "" && a.Context == "" && a.Message == "" && a.Allow == "" && a.Rewrite == nil
}

// Every tool that writes a core file is refused, with the route for its kind and wrapped context.
func TestWriteCoreGuardRefuses(t *testing.T) {
	w := writeCoreProject(t)
	for rel, says := range map[string]string{
		".claude/hooks/ai-dlc-x":              "CORE hook",
		writeCoreScripts + "check":            "own/tools/",
		writeCoreSkill + "/templates/plan.md": "own/shapes/",
		"tests/fixtures/alpha/seed":           "CORE fixture",
		writeCoreSkill + "/SKILL.md":          "overrides/",
		".claude/team-roles/dev.md":           "overrides/",
		".githooks/pre-push":                  "overrides/",
		writeCoreSkill + "/steps/new.md":      "overrides/",
	} {
		for tool, input := range map[string]map[string]any{
			"Write":     {"file_path": w.Root + "/" + rel, "content": "- src/"},
			"Edit":      {"file_path": w.Root + "/" + rel, "old_string": "rule", "new_string": "- src/"},
			"MultiEdit": {"file_path": w.Root + "/" + rel, "edits": []any{map[string]any{"old_string": "- src/"}, map[string]any{"old_string": "rule"}}},
		} {
			a := writeCoreCall(t, w, tool, input)
			if !strings.HasPrefix(a.Deny, rel+" ") || !strings.Contains(a.Deny, says) {
				t.Errorf("%s %s: deny %q", tool, rel, a.Deny)
			}
			if !strings.Contains(a.Context, "ai-dlc-core-guard") || !strings.Contains(a.Context, "core-layer guard: ") {
				t.Errorf("%s %s: context %q", tool, rel, a.Context)
			}
		}
		for _, tool := range []string{"Read", "Bash", "write", "NotebookEdit"} {
			if a := writeCoreCall(t, w, tool, map[string]any{"file_path": w.Root + "/" + rel}); !writeCoreQuiet(a) {
				t.Errorf("%s %s: %+v", tool, rel, a)
			}
		}
	}
}

func TestWriteCoreGuardSetupFill(t *testing.T) {
	w := writeCoreProject(t)
	const dev = ".claude/team-roles/dev.md"
	for _, path := range []string{dev, "./" + dev, w.Root + "/" + dev, w.Root + "//" + dev, w.Root + "/./" + dev, w.Root + "/src/../" + dev} {
		for old, deny := range map[string]bool{"- src/": false, "## Ownership\n- src/\n": false, "": false, "- src/\nrule": true, "src/": true} {
			for tool, input := range map[string]map[string]any{
				"Edit":      {"file_path": path, "old_string": old, "new_string": "rule"},
				"MultiEdit": {"file_path": path, "edits": []any{map[string]any{"old_string": "- src/"}, map[string]any{"old_string": old}}},
			} {
				a := writeCoreCall(t, w, tool, input)
				if (a.Deny != "") != deny || !deny && !writeCoreQuiet(a) {
					t.Errorf("%s %s replacing %q: %+v", tool, path, old, a)
				}
			}
		}
	}
}

// Line ends after a value and NUL bytes in it hide neither the tool nor the file, nor a replaced line.
func TestWriteCoreGuardStrayBytes(t *testing.T) {
	w := writeCoreProject(t)
	const dev = ".claude/team-roles/dev.md"
	for _, tool := range []string{"Edit", "Edit\n", "Edit\n\n", "Ed\x00it", "Edit\x00\n"} {
		for _, path := range []string{dev, dev + "\n", dev + "\n\n", dev + "\x00", dev + "\n\x00", ".claude/team-\x00roles/dev.md", "\x00" + dev} {
			for old, deny := range map[string]bool{"- src/": false, "- src/\n\n": false, "rule": true, "rule\n": true, "rule\x00": true, "- src/\x00": true} {
				a := writeCoreCall(t, w, tool, map[string]any{"file_path": path, "old_string": old})
				if (a.Deny != "") != deny {
					t.Errorf("%q %q replacing %q: refused %v", tool, path, old, a.Deny != "")
				}
			}
		}
	}
	for _, tool := range []string{"\nEdit", "Edit ", "Edit\r"} {
		if a := writeCoreCall(t, w, tool, map[string]any{"file_path": dev, "old_string": "rule"}); !writeCoreQuiet(a) {
			t.Errorf("%q is no tool of ours: %+v", tool, a)
		}
	}
}

// The guard and base.IsCore give one answer for a file, whatever the path is spelled like.
func TestWriteCoreGuardPaths(t *testing.T) {
	w := writeCoreProject(t)
	globs, _, err := base.CoreGlobs(w)
	if err != nil {
		t.Fatal(err)
	}
	core := 0
	for _, rel := range []string{
		".claude/hooks/ai-dlc-x", ".claude/hooks/ai-dlc-\u00e9", ".claude/hooks/own", ".claude/hooks/\u00a0ai-dlc-x", writeCoreScripts + "check", writeCoreScripts + "lib/new",
		writeCoreScriptsHome + "check", writeCoreSkill + "/SKILL.md", writeCoreSkill + "/SKILL.md\t", writeCoreSkill + "/overrides/o.md",
		writeCoreSkill + "/extensions/e.md", writeCoreSkill + "/templates/plan.md", writeCoreSkill + "/templates-local/plan.md",
		writeCoreSkill + "/steps/new.md", writeCoreSkill + "/steps/new\uff0emd", ".claude/team-roles/dev.md", ".claude/team-roles/dev.md\r", ".claude/settings.json",
		"tests/fixtures/alpha/seed", "tests/fixtures/alpha/deep/er/seed", "tests/fixtures/beta/seed", ".githooks/pre-push", ".githooks/other", "src/a.go", "README.md",
	} {
		_, want := base.IsCore(globs, rel)
		if want {
			core++
		}
		for _, path := range []string{rel, "./" + rel, "././" + rel, ".//" + rel, "src/../" + rel, w.Root + "/" + rel, w.Root + "//" + rel, w.Root + "/./" + rel,
			w.Root + "/src/../" + rel, w.Root + "/.claude/../" + rel, "gone/../" + rel, w.Root + "/gone/../" + rel, w.Root + "/.claude/gone/there/../../../" + rel, w.Root + "/../" + filepath.Base(w.Root) + "/" + rel, "/." + w.Root + "/" + rel,
			filepath.Dir(w.Root+"/"+rel) + "//" + filepath.Base(rel), filepath.Dir(w.Root+"/"+rel) + "/./" + filepath.Base(rel), w.Root + "/" + rel + "\n", w.Root + "/" + rel + "\x00"} {
			if got := writeCoreCall(t, w, "Write", map[string]any{"file_path": path}).Deny != ""; got != want {
				t.Errorf("%q: refused %v, core %v", path, got, want)
			}
		}
	}
	if core != 11 {
		t.Errorf("%d core paths in the table", core)
	}
	in := w
	in.Cwd = w.Root + "/.claude/hooks"
	if a := writeCoreCall(t, in, "Write", map[string]any{"file_path": "ai-dlc-x"}); a.Deny == "" {
		t.Error("a relative path from where the session stands went through")
	}
	if a := writeCoreCall(t, w, "Write", map[string]any{"file_path": "ai-dlc-x"}); !writeCoreQuiet(a) {
		t.Errorf("the same name at the root: %+v", a)
	}
}

func TestWriteCoreGuardLinks(t *testing.T) {
	w := writeCoreProject(t)
	outside, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	link := func(to, at string) {
		if err := os.Symlink(to, at); err != nil {
			t.Fatal(err)
		}
	}
	link(w.Root+"/.claude/hooks/ai-dlc-x", w.Root+"/src/to-core")
	link(w.Root+"/.claude/hooks", w.Root+"/src/to-hooks")
	link(w.Root, outside+"/alias")
	link(w.Root+"/src/a.go", w.Root+"/.claude/hooks/ai-dlc-link")
	if err := os.Rename(w.Root+"/tests", outside+"/tests"); err != nil {
		t.Fatal(err)
	}
	link(outside+"/tests", w.Root+"/tests")
	writeCorePut(t, outside, ".claude/hooks/ai-dlc-x", "x\n")
	link(outside, w.Root+"/src/out")
	for path, deny := range map[string]bool{
		w.Root + "/src/to-core":                       true,
		w.Root + "/src/to-hooks/ai-dlc-new":           true,
		w.Root + "/src/to-hooks/own":                  false,
		w.Root + "/src/to-hooks/ai-dlc-link":          true,
		w.Root + "/src/to-hooks/ai-dlc-no/dir/yet":    true,
		outside + "/alias/.claude/hooks/ai-dlc-x":     true,
		outside + "/alias/src/a.go":                   false,
		w.Root + "/.claude/hooks/ai-dlc-link":         true,
		w.Root + "/tests/fixtures/alpha/seed":         true,
		outside + "/alias/tests/fixtures/alpha/seed":  true,
		outside + "/.claude/hooks/ai-dlc-x":           false,
		w.Root + "/src/out/.claude/hooks/ai-dlc-x":    false,
		"../elsewhere/.claude/hooks/ai-dlc-x":         false,
		w.Root + "-two/.claude/hooks/ai-dlc-x":        false,
		w.Root + "/" + writeCoreScripts + "../../src": true, // spelled through a core directory
	} {
		if a := writeCoreCall(t, w, "Write", map[string]any{"file_path": path}); (a.Deny != "") != deny {
			t.Errorf("%s: refused %v, want %v", path, a.Deny != "", deny)
		}
	}
}

// Where the check has nothing to guard, it says nothing.
func TestWriteCoreGuardSilent(t *testing.T) {
	const dev = ".claude/team-roles/dev.md"
	remove := func(rels ...string) func(*testing.T, base.World) {
		return func(t *testing.T, w base.World) {
			for _, rel := range rels {
				if err := os.RemoveAll(filepath.Join(w.Root, rel)); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	lock := func(rel string) func(*testing.T, base.World) {
		return func(t *testing.T, w base.World) {
			if os.Getuid() == 0 {
				t.Skip("root reads every file")
			}
			if err := os.Chmod(filepath.Join(w.Root, rel), 0); err != nil {
				t.Fatal(err)
			}
		}
	}
	both := []string{"Write", "Edit"}
	for _, c := range []struct {
		name  string
		spoil func(*testing.T, base.World)
		tools []string
	}{
		{"no version stamp", remove(writeCoreStamp), both},
		{"a directory for a stamp", func(t *testing.T, w base.World) {
			remove(writeCoreStamp)(t, w)
			writeCorePut(t, w.Root, writeCoreStamp+"/x", "")
		}, both},
		{"no overrides", remove(writeCoreSkill + "/overrides"), both},
		{"no extensions", remove(writeCoreSkill + "/extensions"), both},
		{"no manifest", remove(writeCoreManifest, writeCoreSetup), both},
		{"no sites file", remove(writeCoreSetup), both},
		{"no target", remove(dev), both[1:]},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := writeCoreProject(t)
			for _, tool := range c.tools {
				if a := writeCoreCall(t, w, tool, map[string]any{"file_path": dev, "old_string": "rule"}); a.Deny == "" {
					t.Fatalf("%s before the change went through", tool)
				}
			}
			c.spoil(t, w)
			for _, tool := range c.tools {
				if a := writeCoreCall(t, w, tool, map[string]any{"file_path": dev, "old_string": "rule"}); !writeCoreQuiet(a) {
					t.Errorf("%s: %+v", tool, a)
				}
			}
		})
	}

	// A manifest that is there and does not say what is core: every edit inside the project is refused, with
	// why; a file outside the project is not the guard's.
	for name, spoil := range map[string]func(*testing.T, base.World){
		"neither manifest can be read": func(t *testing.T, w base.World) {
			lock(writeCoreManifest)(t, w)
			lock(writeCoreSetup)(t, w)
		},
		"an entry the manifest reader refuses": func(t *testing.T, w base.World) {
			writeCorePut(t, w.Root, writeCoreManifest, strings.Replace(writeCoreTestManifest, "  - SKILL.md\n", "  - SKILL.md\n  - steps/[[:alpha:]]*.md\n", 1))
			remove(writeCoreSetup)(t, w)
		},
	} {
		t.Run(name, func(t *testing.T) {
			w := writeCoreProject(t)
			spoil(t, w)
			if _, _, err := base.CoreGlobs(w); err == nil {
				t.Fatal("the core set reads: this row tests nothing")
			}
			for _, path := range []string{dev, "src/a.go", "src/new.go"} {
				for _, tool := range both {
					a := writeCoreCall(t, w, tool, map[string]any{"file_path": path, "old_string": "a"})
					if !strings.Contains(a.Deny, "it cannot be told whether "+path+" is an upstream-owned CORE file") ||
						!strings.Contains(a.Deny, "does not read (") || !strings.Contains(a.Context, "hook=ai-dlc-core-guard") {
						t.Errorf("%s %s: %+v", tool, path, a)
					}
				}
			}
			outside := filepath.Join(t.TempDir(), "x.md")
			if a := writeCoreCall(t, w, "Write", map[string]any{"file_path": outside}); !writeCoreQuiet(a) {
				t.Errorf("a file outside the project: %+v", a)
			}
		})
	}
	t.Run("the distribution", func(t *testing.T) {
		w, _ := writeTestWorld(t)
		writeCorePut(t, w.Root, "core/skills/ai-dlc/core-manifest.md", writeCoreTestManifest)
		writeCorePut(t, w.Root, "core/team-roles/dev.md", writeCoreTestDev)
		for _, path := range []string{dev, "core/team-roles/dev.md", ".claude/hooks/ai-dlc-x"} {
			if a := writeCoreCall(t, w, "Write", map[string]any{"file_path": path}); !writeCoreQuiet(a) {
				t.Errorf("%s: %+v", path, a)
			}
		}
	})
	t.Run("input with no path", func(t *testing.T) {
		w := writeCoreProject(t)
		for _, input := range []map[string]any{nil, {}, {"file_path": ""}, {"file_path": nil}, {"file_path": "\n"}, {"file_path": []any{dev}}, {"path": dev}} {
			if a := writeCoreCall(t, w, "Write", input); !writeCoreQuiet(a) {
				t.Errorf("%v: %+v", input, a)
			}
		}
	})
}

// A site whose pattern does not compile declares no line: an edit that needs its lines is refused and the
// operator is told which site; a whole file written over it is refused too.
func TestWriteCoreGuardBadPattern(t *testing.T) {
	w := writeCoreProject(t)
	path := writeCoreSkill + "/steps/bad.md"
	a := writeCoreCall(t, w, "Edit", map[string]any{"file_path": path, "old_string": "a"})
	if a.Deny == "" || a.Context == "" || !strings.Contains(a.Message, "setup site bad ") {
		t.Errorf("edit: %+v", a)
	}
	// What is there and is no plain file declares nothing: the edit is refused, not passed over.
	for _, rel := range []string{writeCoreSetup, ".claude/team-roles/dev.md"} {
		w := writeCoreProject(t)
		if err := os.Remove(filepath.Join(w.Root, rel)); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(filepath.Join(w.Root, rel), 0o755); err != nil {
			t.Fatal(err)
		}
		if a := writeCoreCall(t, w, "Edit", map[string]any{"file_path": ".claude/team-roles/dev.md", "old_string": "- src/"}); a.Deny == "" {
			t.Errorf("a directory at %s: the edit went through: %+v", rel, a)
		}
	}
	if a := writeCoreCall(t, w, "Write", map[string]any{"file_path": path}); a.Deny == "" {
		t.Error("a whole-file write went through")
	}
}

// The guard judges the file the system opens and the path as the writing tool folds it. Either refuses, and
// the folded one never makes a refusal of the other quiet.
func TestWriteCoreGuardBothReadings(t *testing.T) {
	w := writeCoreProject(t)
	if err := os.Symlink("../.claude/hooks", filepath.Join(w.Root, "src/to-hooks")); err != nil {
		t.Fatal(err)
	}
	for _, x := range []struct {
		why, path string
		folded    string // where the folded reading puts it, from the root
		want      bool
	}{
		{"the system opens a core file, the folded path is no core file",
			"src/to-hooks/../hooks/ai-dlc-x", "src/hooks/ai-dlc-x", true},
		{"the folded path is a core file, the system cannot open it",
			".claude/gone/../hooks/ai-dlc-x", ".claude/hooks/ai-dlc-x", true},
		{"neither is a core file", "src/gone/../a.go", "src/a.go", false},
	} {
		for _, path := range []string{x.path, w.Root + "/" + x.path} {
			if got := writeFolded(w.Root + "/" + x.path); got != writeFolded(w.Root)+"/"+x.folded {
				t.Fatalf("%s: the folded reading is %q", x.why, got)
			}
			if a := writeCoreCall(t, w, "Write", map[string]any{"file_path": path}); (a.Deny != "") != x.want {
				t.Errorf("%s (%q): refused %v, want %v", x.why, path, a.Deny != "", x.want)
			}
		}
	}
}

// "./" names in front of a full path: the file a tool that drops them would write is judged too.
func TestWriteCoreGuardDotBeforeFullPath(t *testing.T) {
	w := writeCoreProject(t)
	for path, want := range map[string]bool{
		"./" + w.Root + "/.claude/hooks/ai-dlc-x":          true,
		"././" + w.Root + "/" + writeCoreScripts + "check": true,
		"./" + w.Root + "/src/a.go":                        false,
		"./src/a.go":                                       false,
	} {
		if a := writeCoreCall(t, w, "Write", map[string]any{"file_path": path}); (a.Deny != "") != want {
			t.Errorf("%q: refused %v, want %v", path, a.Deny != "", want)
		}
	}
}

// writeSameLetters says whether the disk takes a name in other letters for the same file.
func writeSameLetters(t *testing.T, w base.World, name, other string) bool {
	t.Helper()
	same, err := w.FS.SameFile(w.Root+"/"+name, w.Root+"/"+other)
	return err == nil && same
}

// A core file asked for in other letters is the core file where the disk says so, and only there.
func TestWriteCoreGuardOtherLetters(t *testing.T) {
	w := writeCoreProject(t)
	writeCorePut(t, w.Root, ".claude/hooks/own", "o\n")
	folds := writeSameLetters(t, w, ".claude/hooks/ai-dlc-x", ".claude/HOOKS/AI-DLC-X")
	for path, denied := range map[string]bool{
		".claude/HOOKS/AI-DLC-X": folds, ".claude/HOOKS/ai-dlc-new": folds, ".CLAUDE/Team-Roles/dev.md": folds,
		".claude/HOOKS/own": false, "SRC/a.go": false, ".claude/hooks/ai-dlc-x": true,
	} {
		if a := writeCoreCall(t, w, "Write", map[string]any{"file_path": path}); (a.Deny != "") != denied {
			t.Errorf("%s: refused %v, want %v (%s)", path, a.Deny != "", denied, a.Deny)
		}
	}
}

// writeRestore gives a file or directory of a project a name in other letters, as the disk is to hold it.
func writeRestore(t *testing.T, w base.World, name, other string) {
	t.Helper()
	for _, to := range [][2]string{{name, name + ".between"}, {name + ".between", other}} {
		if err := os.Rename(w.Root+"/"+to[0], w.Root+"/"+to[1]); err != nil {
			t.Fatal(err)
		}
	}
}

// A path is refused by the names it was asked for too, where the disk holds others and only a link says them.
func TestWriteCoreGuardAskedNames(t *testing.T) {
	w := writeCoreProject(t)
	writeRestore(t, w, ".claude/hooks", ".claude/HOOKS")
	if !writeSameLetters(t, w, ".claude/hooks", ".claude/HOOKS") {
		t.Skip("the disk tells letters apart")
	}
	os.Symlink(".claude/hooks", w.Root+"/alias")
	os.Symlink(".claude/hooks/ai-dlc-x", w.Root+"/one")
	for path, denied := range map[string]bool{
		"alias/ai-dlc-x": true, "alias/ai-dlc-new": true, "alias/ai-dlc-no/dir/yet": true, "one": true, "alias/own": false, "src/a.go": false,
	} {
		if a := writeCoreCall(t, w, "Write", map[string]any{"file_path": path}); (a.Deny != "") != denied {
			t.Errorf("%s: refused %v, want %v", path, a.Deny != "", denied)
		}
	}
}

// A layer that is no directory is no layer: the guard has nothing to guard.
func TestWriteCoreGuardLayerIsFile(t *testing.T) {
	for _, layer := range []string{"/overrides", "/extensions"} {
		w := writeCoreProject(t)
		core := map[string]any{"file_path": ".claude/hooks/ai-dlc-x"}
		if a := writeCoreCall(t, w, "Write", core); a.Deny == "" {
			t.Fatal("the control is not refused")
		}
		if err := os.RemoveAll(w.Root + "/" + writeCoreSkill + layer); err != nil {
			t.Fatal(err)
		}
		writeCorePut(t, w.Root, writeCoreSkill+layer, "x\n")
		if a := writeCoreCall(t, w, "Write", core); !writeCoreQuiet(a) {
			t.Errorf("%s: %+v", layer, a)
		}
	}
}

// A setup fill asked for by another name passes when every core name the target has declares its lines and is one it
// was asked for by; no other edit does.
func TestWriteCoreGuardFillOtherName(t *testing.T) {
	w := writeCoreProject(t)
	os.Symlink(".claude/team-roles", w.Root+"/alias")
	os.Symlink(".claude/Team-Roles", w.Root+"/other")
	os.Symlink("../hooks/ai-dlc-x", w.Root+"/.claude/team-roles/linked.md")
	call := func(path, old string, denied bool) {
		if a := writeCoreCall(t, w, "Edit", map[string]any{"file_path": path, "old_string": old}); (a.Deny != "") != denied {
			t.Errorf("%s, %q: refused %v, want %v", path, old, a.Deny != "", denied)
		}
	}
	call("alias/dev.md", "- src/", false)
	call("alias/dev.md", "rule", true)
	call("alias/linked.md", "- src/", true) // a core file with no site, by one of its names
	if !writeSameLetters(t, w, ".claude/team-roles/dev.md", ".claude/TEAM-ROLES/dev.md") {
		t.Skip("the disk tells letters apart")
	}
	call(".claude/TEAM-ROLES/dev.md", "- src/", true)
	call("other/dev.md", "- src/", true) // the link names it so
}
