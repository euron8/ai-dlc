package checks

import (
	"os"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

func closeBmadNames(calls []closeBmadCall) string {
	var out []string
	for _, c := range calls {
		out = append(out, c.Name)
	}
	return strings.Join(out, " ")
}

func TestCloseBmadCalls(t *testing.T) {
	for _, c := range []struct{ line, want string }{
		{"/bmad-a at the line's start", "bmad-a"},
		{"run `/bmad-a` now", "bmad-a"},
		{"(/bmad-a) [/bmad-b] \"/bmad-c\"", "bmad-a bmad-b bmad-c"},
		{"/bmad-a /bmad-b", "bmad-a bmad-b"},
		{"/bmad-a, /bmad-b", "bmad-a bmad-b"},
		{"a tab\t/bmad-a\tand a return /bmad-b\r", "bmad-a bmad-b"},
		{"no-break\u00a0/bmad-a\u00a0wide\u3000/bmad-b\u3000", "bmad-a bmad-b"},
		{"é/bmad-a", "bmad-a"},
		{"/bmad-aを実行", "bmad-a"},
		{"\xe9/bmad-a\xe9", "bmad-a"},
		{"/bmad-a-", "bmad-a"},
		// A path segment.
		{"fixtures/bmad-a", ""},
		{"x9/bmad-a", ""},
		{"_/bmad-a", ""},
		{"./bmad-a", ""},
		{"x-/bmad-a", ""},
		{"/bmad-a/SKILL.md", ""},
		{"/bmad-a/bmad-b", ""},
		{"x /bmad-a-/bmad-b", ""},
		{"/bmad-a_b/c", ""},
		// A file name, and the full stop that is none.
		{"s<N>/bmad-a.yaml", ""},
		{"/bmad-a.Yaml", ""},
		{"/bmad-a.7", ""},
		{"/bmad-a._x", ""},
		{"/bmad-a_b.yaml", ""},
		{"Run /bmad-a.", "bmad-a"},
		{"Run /bmad-a. Then", "bmad-a"},
		{"/bmad-a. /bmad-b", "bmad-a bmad-b"},
		{"/bmad-a.é", "bmad-a"},
		// One longer name.
		{"/bmad-a_b", "bmad-a_b"},
		{"/bmad-aBc-d", "bmad-aBc-d"},
		// No name.
		{"/bmad-", ""},
		{"/bmad-*", ""},
		{"/bmad-NAME", ""},
		{"bmad-a", ""},
		{"/Bmad-a", ""},
	} {
		if got := closeBmadNames(closeBmadCalls("f", c.line)); got != c.want {
			t.Errorf("%q: %q, want %q", c.line, got, c.want)
		}
	}
	first := closeBmadFirst(closeBmadCalls("f", "/bmad-b\n\n/bmad-a /bmad-b\n/bmad-a"))
	if len(first) != 2 || first[0] != (closeBmadCall{"bmad-a", "f", 3}) || first[1] != (closeBmadCall{"bmad-b", "f", 1}) {
		t.Errorf("first calls: %v", first)
	}
}

func TestCloseBmadTargets(t *testing.T) {
	for _, c := range []struct{ text, want string }{
		{"1. LOAD the FULL agent file from {project-root}/_x/a.md", "root:_x/a.md"},
		{"LOAD the FULL {project-root}/_x/a.md, READ it", "root:_x/a.md"},
		{"LOAD the FULL {project-root}/_x/dir", "root:_x/dir"},
		{"LOAD the FULL {project-root}/é/a.md", "root:é/a.md"},
		{"LOAD the FULL {project-root}/a.md\u00a0x", "root:a.md\u00a0x"},
		{"LOAD the FULL {project-root}/a.md\tx", "root:a.md\tx"},
		{"LOAD the FULL steps/one.md now", "steps/one.md"},
		{"LOAD the FULL one.yaml.", "one.yaml"},
		{"LOAD the FULL _one.xml", "_one.xml"},
		{"LOAD the FULL one.toml", "one.toml"},
		{"LOAD the FULL x.md.bak", "x.md.bak x.md"},
		{"LOAD the FULL x.xml/y.mdz", "x.xml/y.mdz x.xml/y.md"},
		{"LOAD the FULL x.mdé", "x.md"},
		{"LOAD the FULL LOAD the FULL a.md", "a.md"},
		{"LOAD the FULL @{project-root}/a.xml", "root:a.xml"},
		{"LOAD the FULL `{project-root}/a.md`.", "root:a.md"},
		{"LOAD the FULL \"steps/one.md\"", "steps/one.md"},
		{"LOAD the FULL a.md, LOAD the FULL b.md", "a.md b.md"},
		{"LOAD the FULL a.md\nLOAD the FULL a.md", "a.md"},
		{"LOAD the FULL document before you begin", ""},
		{"LOAD the FULL {project-root}/", ""},
		{"LOAD the a.md", ""},
		{"load the full a.md", ""},
		{"LOAD the FULL\u00a0a.md", ""},
	} {
		var got []string
		for _, x := range closeBmadTargets(c.text) {
			if x.FromRoot {
				x.Path = "root:" + x.Path
			}
			got = append(got, x.Path)
		}
		if g := strings.Join(got, " "); g != c.want {
			t.Errorf("%q: %q, want %q", c.text, g, c.want)
		}
	}
}

func TestCloseBmadHasLens(t *testing.T) {
	for text, want := range map[string]bool{
		"[[lens]]\ncode = \"adversarial\"\n":  true,
		"\t code=\"adversarial\" \t\r\nx":     true,
		"#   code = \"adversarial\"":          false,
		"code = \"adversarial-x\"":            false,
		"code = \"adversarial\" # the lens":   false,
		"xcode = \"adversarial\"":             false,
		"code\u00a0= \"adversarial\"":         false,
		"\u3000code = \"adversarial\"":        false,
		"code = \"adversariál\"":              false,
		"code = 'adversarial'":                false,
		"code =\n":                            false,
		"":                                    false,
		"code = \"Adversarial\"":              false,
		"code = \"other\"\ncode = \"advers\"": false,
	} {
		if got := closeBmadHasLens(text); got != want {
			t.Errorf("%q: %v, want %v", text, got, want)
		}
	}
}

func TestCloseBmadDeprecated(t *testing.T) {
	long := strings.Repeat("é", 130)
	for _, c := range []struct {
		text, note string
		yes        bool
	}{
		{"---\nname: x\ndescription: \tDEPRECATED, use y\n", "DEPRECATED, use y", true},
		{"1\n2\n3\n4\nDEPRECATED", "", true},
		{"1\n2\n3\n4\n5\nDEPRECATED", "", false},
		{"deprecated", "", false},
		{"DEPRECATED\ndescription:" + long, long[:240], true},
		{"", "", false},
	} {
		if note, yes := closeBmadDeprecated(c.text); note != c.note || yes != c.yes {
			t.Errorf("%q: %q %v", c.text, note, yes)
		}
	}
}

func TestCloseBmadJudge(t *testing.T) {
	call := func(name string) closeBmadCall { return closeBmadCall{Name: name, Path: "steps/a.md", Line: 7} }
	for _, c := range []struct {
		name string
		s    closeBmadSkill
		want []string
	}{
		{"bmad-x", closeBmadSkill{Exists: true}, nil},
		{"bmad-x", closeBmadSkill{Dir: "S/bmad-x"}, []string{"no such skill exists at S/bmad-x"}},
		{"bmad-x", closeBmadSkill{Exists: true, Missing: []closeBmadTarget{{Path: "a.md"}, {Path: "b.md"}}}, []string{"loader for 'a.md'", "loader for 'b.md'"}},
		{closeBmadPlanning, closeBmadSkill{Exists: true, Gate: true}, nil},
		{closeBmadPlanning, closeBmadSkill{Exists: true, Lens: true}, []string{"no readiness gate"}},
		{closeBmadReview, closeBmadSkill{Exists: true, Lens: true}, nil},
		{closeBmadReview, closeBmadSkill{Exists: true, Gate: true}, []string{"no adversarial lens"}},
	} {
		got := closeBmadJudge(call(c.name), c.s)
		if len(got) != len(c.want) {
			t.Errorf("%s %+v: %v", c.name, c.s, got)
			continue
		}
		for i, f := range got {
			if f.Path != "steps/a.md" || f.Line != 7 || !strings.Contains(f.Text, c.want[i]) ||
				!strings.Contains(f.Text, "'/"+c.name+"'") || !strings.Contains(f.Text, "6.11.0") {
				t.Errorf("%s: %+v, want %q", c.name, f, c.want[i])
			}
		}
	}
}

func TestCloseBmadFlags(t *testing.T) {
	if s, r, ok := closeBmadFlags([]string{"--rules-root", "r", "--skills-root", "s"}); s != "s" || r != "r" || !ok {
		t.Errorf("both flags: %q %q %v", s, r, ok)
	}
	if _, _, ok := closeBmadFlags(nil); !ok {
		t.Error("no flag is refused")
	}
	for _, args := range [][]string{{"x"}, {"--skills-root"}, {"--rules-root", ""}, {"--help"},
		{"--rules-root", "a", "--rules-root", "b"}, {"--skills-root=s"}} {
		if _, _, ok := closeBmadFlags(args); ok {
			t.Errorf("%q is taken", args)
		}
	}
}

func closeBmadPut(t *testing.T, w base.World, p, text string) {
	t.Helper()
	if err := w.FS.Mkdir(p[:strings.LastIndex(p, "/")], 0o755); err != nil {
		t.Fatal(err)
	}
	if err := w.FS.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func closeBmadWant(t *testing.T, res base.Result, exit int, findings ...string) {
	t.Helper()
	if res.Exit != exit || res.Status != "" || len(res.Findings) != len(findings) {
		t.Fatalf("exit %d status %q findings %v, want exit %d and %q", res.Exit, res.Status, res.Findings, exit, findings)
	}
	for i, f := range findings {
		if !strings.Contains(res.Findings[i].Text, f) {
			t.Errorf("finding %d: %q, want %q", i, res.Findings[i].Text, f)
		}
	}
}

func TestCloseBmadInvocationsLayouts(t *testing.T) {
	basetest.Beside(t)
	for name, c := range map[string]struct {
		rules string
		opts  []basetest.Option
	}{
		"installed":             {"/.claude/skills/ai-dlc", []basetest.Option{basetest.Installed()}},
		"distribution":          {"/core/skills/ai-dlc", nil},
		"distribution, a below": {"/core/skills/ai-dlc", []basetest.Option{basetest.In("sub")}},
	} {
		t.Run(name, func(t *testing.T) {
			w, ctl := basetest.World(t, c.opts...)
			rules, skills := w.Root+c.rules, w.Root+"/.claude/skills"
			closeBmadPut(t, w, rules+"/steps/a.md", "See fixtures/bmad-seg and s<N>/bmad-file.yaml.\nRun `/bmad-live`.\n")
			closeBmadPut(t, w, skills+"/bmad-live/SKILL.md", "LOAD the FULL {project-root}/_x/a.md\n")
			closeBmadWant(t, CloseBmadInvocations(w, nil), 1, "loader for '_x/a.md'")
			// Beside the skill is not under the project's root.
			closeBmadPut(t, w, skills+"/bmad-live/_x/a.md", "")
			closeBmadWant(t, CloseBmadInvocations(w, nil), 1, "loader for '_x/a.md'")
			closeBmadPut(t, w, w.Root+"/_x/a.md", "")
			closeBmadWant(t, CloseBmadInvocations(w, nil), 0)
			if !strings.Contains(ctl.Stdout(), "PASS (1 invoked name(s), 0 self-contained, 0 deprecated)") {
				t.Errorf("stdout: %s", ctl.Stdout())
			}
			closeBmadPut(t, w, rules+"/z.txt", "\x00\xe9\nRun /bmad-gone.\n") // judged, though no text
			res := CloseBmadInvocations(w, nil)
			closeBmadWant(t, res, 1, "'/bmad-gone' and no such skill exists")
			if f := res.Findings[0]; f.Path != c.rules[1:]+"/z.txt" || f.Line != 2 {
				t.Errorf("at %s:%d", f.Path, f.Line)
			}
		})
	}
}

func TestCloseBmadInvocationsProbes(t *testing.T) {
	basetest.Beside(t)
	w, ctl := basetest.World(t, basetest.Installed())
	skills := w.Root + "/.claude/skills"
	closeBmadPut(t, w, skills+"/ai-dlc/a.md", "/bmad-review /bmad-sprint-planning /bmad-old /bmad-dir\n")
	closeBmadPut(t, w, skills+"/bmad-review/SKILL.md", "x")
	closeBmadPut(t, w, skills+"/bmad-sprint-planning/SKILL.md", "LOAD the FULL steps/one.md")
	closeBmadPut(t, w, skills+"/bmad-old/SKILL.md", "---\ndescription: DEPRECATED, use new\n")
	if err := w.FS.Mkdir(skills+"/bmad-dir/SKILL.md", 0o755); err != nil {
		t.Fatal(err)
	}
	closeBmadWant(t, CloseBmadInvocations(w, nil), 1, "'/bmad-dir' and no such skill", "no adversarial lens", "loader for 'steps/one.md'", "no readiness gate")
	closeBmadPut(t, w, skills+"/bmad-review/customize.toml", "# code = \"adversarial\"\n")
	closeBmadPut(t, w, skills+"/bmad-sprint-planning/steps/one.md", "")
	closeBmadPut(t, w, skills+"/bmad-sprint-planning/references/readiness-gate.md", "")
	closeBmadPut(t, w, skills+"/bmad-dir/x", "")
	if err := w.FS.Remove(skills + "/bmad-dir/SKILL.md"); err != nil {
		t.Fatal(err)
	}
	closeBmadPut(t, w, skills+"/bmad-dir/SKILL.md", "")
	closeBmadWant(t, CloseBmadInvocations(w, nil), 1, "no adversarial lens")
	closeBmadPut(t, w, skills+"/bmad-review/customize.toml", "code = \"adversarial\"\n")
	closeBmadWant(t, CloseBmadInvocations(w, nil), 0)
	if out := ctl.Stdout(); !strings.Contains(out, "'/bmad-old' resolves but is DEPRECATED") || !strings.Contains(out, "DEPRECATED, use new") {
		t.Errorf("stdout: %s", out)
	}
}

func TestCloseBmadInvocationsNothingToResolve(t *testing.T) {
	basetest.Beside(t)
	w, ctl := basetest.World(t, basetest.Installed())
	closeBmadWant(t, CloseBmadInvocations(w, nil), 2)
	rules := w.Root + "/.claude/skills/ai-dlc"
	closeBmadPut(t, w, rules+"/a.md", "fixtures/bmad-seg/**\n")
	closeBmadWant(t, CloseBmadInvocations(w, nil), 2)
	if !strings.Contains(ctl.Stderr(), "EXAMINED NOTHING") {
		t.Errorf("stderr: %s", ctl.Stderr())
	}
	closeBmadPut(t, w, rules+"/a.md", "/bmad-x\n")
	closeBmadWant(t, CloseBmadInvocations(w, nil), 1, "no such skill")
	closeBmadWant(t, CloseBmadInvocations(w, []string{"--skills-root", "none"}), 2)
	closeBmadWant(t, CloseBmadInvocations(w, []string{"--rules-root", "none"}), 2)
	closeBmadWant(t, CloseBmadInvocations(w, []string{"--rules-root", ".claude/skills/ai-dlc/a.md"}), 2)
	closeBmadWant(t, CloseBmadInvocations(w, []string{"--rules-root"}), 2)

	d, _ := basetest.World(t) // a rulebook under core/, no skills directory
	closeBmadPut(t, d, d.Root+"/core/skills/ai-dlc/a.md", "/bmad-x\n")
	closeBmadWant(t, CloseBmadInvocations(d, nil), 2)
}

func TestCloseBmadInvocationsRelativeRoots(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.World(t, basetest.In("sub"))
	closeBmadPut(t, w, w.Root+"/rules/a.md", "/bmad-atroot\n")
	closeBmadPut(t, w, w.Cwd+"/rules/a.md", "/bmad-x\n")
	closeBmadPut(t, w, w.Cwd+"/p/.claude/skills/bmad-x/SKILL.md", "LOAD the FULL {project-root}/_x/a.md")
	args := []string{"--rules-root", "rules", "--skills-root", "p/.claude/skills"}
	closeBmadPut(t, w, w.Root+"/_x/a.md", "")
	closeBmadWant(t, CloseBmadInvocations(w, args), 1, "'/bmad-x' and the skill is a loader")
	closeBmadPut(t, w, w.Cwd+"/p/_x/a.md", "")
	closeBmadWant(t, CloseBmadInvocations(w, args), 0)
}

func TestCloseBmadUp(t *testing.T) {
	for p, want := range map[string]string{
		"/a/b/skills/../..": "/a", "/a//b/./s/../..": "/a", "/a/../..": "/", "/é/b/s/../..": "/é", "/a/b": "/a/b", "/a/..x/s/..": "/a/..x",
	} {
		if got := closeBmadUp(p); got != want {
			t.Errorf("%s: %s, want %s", p, got, want)
		}
	}
}

// A root that is a link is refused; a link above it is not, unless ".." climbs out of where it leads.
func TestCloseBmadInvocationsLinkedRoots(t *testing.T) {
	basetest.Beside(t)
	w, ctl := basetest.World(t)
	closeBmadPut(t, w, w.Root+"/real/rules/a.md", "/bmad-x\n")
	closeBmadPut(t, w, w.Root+"/real/p/skills/bmad-x/SKILL.md", "")
	closeBmadPut(t, w, w.Root+"/other/q/keep", "")
	for at, to := range map[string]string{"/rules": "real/rules", "/up": "real", "/other/q/skills": "../../real/p/skills"} {
		if err := os.Symlink(to, w.Root+at); err != nil {
			t.Fatal(err)
		}
	}
	run := func(rules, skills string) base.Result {
		return CloseBmadInvocations(w, []string{"--rules-root", rules, "--skills-root", skills})
	}
	closeBmadWant(t, run("real/rules", "real/p/skills"), 0)
	closeBmadWant(t, run("up/rules", "up/p/skills"), 0)
	closeBmadWant(t, run("rules", "real/p/skills"), 2)
	if !strings.Contains(ctl.Stderr(), w.Root+"/rules is a link") {
		t.Errorf("stderr: %s", ctl.Stderr())
	}
	closeBmadWant(t, run("real/rules", "other/q/skills"), 2)
	if e := ctl.Stderr(); !strings.Contains(e, w.Root+"/real as the system resolves it") || !strings.Contains(e, w.Root+"/other as it is written") {
		t.Errorf("stderr: %s", e)
	}
}

// One directory by another name: the project two up from the skills directory is not the one written, and a
// directory a link names in other letters is read once. Where the disk tells the two names apart, neither is there.
func TestCloseBmadOtherNames(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.World(t)
	closeBmadPut(t, w, w.Root+"/proj/.claude/skills/bmad-x/SKILL.md", "x\n")
	closeBmadPut(t, w, w.Root+"/rules/sub/a.md", "/bmad-x\n")
	for at, to := range map[string]string{"/proj/same": w.Root + "/proj/.claude", "/proj/other": w.Root + "/PROJ/.claude", "/rules/again": "SUB"} {
		if err := os.Symlink(to, w.Root+at); err != nil {
			t.Fatal(err)
		}
	}
	if res := closeCallOwn(w, CloseBmadInvocations, []string{"--skills-root", w.Root + "/proj/same/skills", "--rules-root", w.Root + "/rules"}...); res.Exit != 0 {
		t.Errorf("the project by its own name: exit %d: %s", res.Exit, res.PrintedErr)
	}
	if res := CloseBmadInvocations(w, []string{"--skills-root", w.Root + "/proj/other/skills", "--rules-root", w.Root + "/rules"}); res.Exit != 2 {
		t.Errorf("the project by another name: exit %d", res.Exit)
	}
	if got, err := closeBmadFiles(w, w.Root+"/rules", true); err != nil || len(got) != 1 {
		t.Errorf("read %q, %v", got, err)
	}
}

func TestCloseBmadInvocationsBothNames(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.World(t, basetest.Installed())
	skills := w.Root + "/.claude/skills"
	closeBmadPut(t, w, skills+"/ai-dlc/a.md", "/bmad-x\n")
	closeBmadPut(t, w, skills+"/bmad-x/SKILL.md", "LOAD the FULL x.md.bak")
	closeBmadPut(t, w, skills+"/bmad-x/x.md.bak", "")
	closeBmadWant(t, CloseBmadInvocations(w, nil), 1, "loader for 'x.md',")
	closeBmadPut(t, w, w.Root+"/x.md", "")
	closeBmadWant(t, CloseBmadInvocations(w, nil), 0)
	if err := w.FS.Remove(skills + "/bmad-x/x.md.bak"); err != nil {
		t.Fatal(err)
	}
	closeBmadWant(t, CloseBmadInvocations(w, nil), 1, "loader for 'x.md.bak'")
}

// Calls that only a binary file or a linked one holds are no rulebook that was examined.
func TestCloseBmadInvocationsExamined(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.World(t, basetest.Installed())
	skills := w.Root + "/.claude/skills"
	closeBmadPut(t, w, skills+"/bmad-x/SKILL.md", "")
	closeBmadPut(t, w, skills+"/ai-dlc/bin", "\x00\n/bmad-x\n")
	closeBmadPut(t, w, w.Root+"/more.md", "/bmad-x\n")
	closeBmadWant(t, CloseBmadInvocations(w, nil), 2)
	if err := os.Symlink(w.Root+"/more.md", skills+"/ai-dlc/l.md"); err != nil {
		t.Fatal(err)
	}
	closeBmadWant(t, CloseBmadInvocations(w, nil), 2)
	closeBmadPut(t, w, skills+"/ai-dlc/a.md", "caf\xe9\n/bmad-x\n")
	closeBmadWant(t, CloseBmadInvocations(w, nil), 0)
	closeBmadPut(t, w, skills+"/ai-dlc/a\nb.md", "")
	closeBmadWant(t, CloseBmadInvocations(w, nil), 2)
}

// A link that comes before the directory it leads to does not make the rulebook read as empty.
func TestCloseBmadInvocationsLinkBeforeItsDirectory(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.World(t)
	closeBmadPut(t, w, w.Root+"/rules/sub/a.md", "/bmad-x\n")
	closeBmadPut(t, w, w.Root+"/p/skills/bmad-x/SKILL.md", "")
	if err := os.Symlink("sub", w.Root+"/rules/again"); err != nil {
		t.Fatal(err)
	}
	closeBmadWant(t, CloseBmadInvocations(w, []string{"--rules-root", "rules", "--skills-root", "p/skills"}), 0)
}

func TestCloseBmadInvocationsUnreadable(t *testing.T) {
	basetest.Beside(t)
	if os.Getuid() == 0 {
		t.Skip("this user may read every file")
	}
	w, _ := basetest.World(t, basetest.Installed())
	skills := w.Root + "/.claude/skills"
	closeBmadPut(t, w, skills+"/ai-dlc/a.md", "/bmad-x\n")
	closeBmadPut(t, w, skills+"/ai-dlc/sub/b.md", "")
	closeBmadPut(t, w, skills+"/bmad-x/SKILL.md", "")
	closeBmadWant(t, CloseBmadInvocations(w, nil), 0)
	for _, p := range []string{"/ai-dlc/a.md", "/ai-dlc/sub", "/bmad-x/SKILL.md"} {
		if err := os.Chmod(skills+p, 0); err != nil {
			t.Fatal(err)
		}
		res := CloseBmadInvocations(w, nil)
		if err := os.Chmod(skills+p, 0o755); err != nil {
			t.Fatal(err)
		}
		closeBmadWant(t, res, 2)
	}
}

func TestCloseBmadInvocationsLinks(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.World(t, basetest.Installed())
	skills := w.Root + "/.claude/skills"
	closeBmadPut(t, w, skills+"/ai-dlc/a.md", "/bmad-x\n")
	closeBmadPut(t, w, skills+"/bmad-x/SKILL.md", "")
	closeBmadPut(t, w, w.Root+"/other/b.md", "/bmad-gone\n")
	for _, l := range [][2]string{{"nowhere", "/ai-dlc/n.md"}, {"..", "/ai-dlc/loop/up"}} {
		if err := w.FS.Mkdir(skills+"/ai-dlc/loop", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(l[0], skills+l[1]); err != nil {
			t.Fatal(err)
		}
	}
	closeBmadWant(t, CloseBmadInvocations(w, nil), 0)
	if err := os.Symlink(w.Root+"/other", skills+"/ai-dlc/more"); err != nil {
		t.Fatal(err)
	}
	closeBmadWant(t, CloseBmadInvocations(w, nil), 1, "/bmad-gone")
}
