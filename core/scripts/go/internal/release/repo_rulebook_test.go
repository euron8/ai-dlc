package release

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

const (
	repoTestRule  = repoRulesDir + "/r" + repoMD
	repoTestFront = "---\npaths:\n  - \"core/**\"\n---\n"
)

func TestRepoTrackedClaude(t *testing.T) {
	for path, fires := range map[string]bool{
		repoRulesDir + "/a" + repoMD: false, repoRulesDir + "/sub/a-b_c.1" + repoMD: false, repoAgentsDir + "/a" + repoMD: false,
		"core/x": false, "x/.claude/settings.json": false, ".claudex/y": false,
		".claude/settings.json": true, ".Claude/settings.json": true, ".claude": true, ".Claude/rules/a" + repoMD: true,
		repoRulesDir + "/a.txt": true, repoAgentsDir + "/sub/a" + repoMD: true, repoAgentsDir + "/" + repoMD: true,
		repoRulesDir + "/é" + repoMD: true, repoRulesDir + "/a" + repoMD + "\n": true, repoRulesDir + "/a\xff" + repoMD: true,
		repoRulesDir + "/a\tb" + repoMD: true, repoRulesDir + "/a\u00a0b" + repoMD: true, ".claude/x/rules/a" + repoMD: true,
	} {
		if got, err := repoTrackedClaude([]string{"x", path}); (len(got) == 1) != fires || err != nil {
			t.Errorf("%q: %v %v", path, got, err)
		}
	}
	if _, err := repoTrackedClaude(nil); err == nil {
		t.Error("no tracked file was an answer")
	}
}

// repoAgentText is a right definition of a hand.
func repoAgentText(name string) string {
	return "---\nname: " + name + "\nmodel: m\n---\n\n" + strings.Join(repoAgentSentences, "\n") + "\n"
}

func TestRepoAgentRule(t *testing.T) {
	path := func(n string) string { return repoAgentsDir + "/" + n + repoMD }
	paths := repoAgentFiles([]string{path("ai-dlc-hand-writer"), path("ai-dlc-hand-reader"), path("h"), path("sub/x"), repoAgentsDir + "/x.txt", "h" + repoMD})
	if len(paths) != 3 {
		t.Fatalf("%q", paths)
	}
	right := repoAgentText("h")
	for _, c := range []struct {
		name, text string
		n          int
	}{
		{"right", right, 0},
		{"quoted", strings.Replace(right, ": h\n", ": \"h\"  \n", 1), 0},
		{"another name", strings.Replace(right, ": h\n", ": hh\n", 1), 1},
		{"a wide space after the name", strings.Replace(right, ": h\n", ": h\u00a0\n", 1), 1},
		{"no name", strings.Replace(right, "name: h\n", "", 1), 1},
		{"named twice", strings.Replace(right, "name: h\n", "name: h\nname: h\n", 1), 1},
		{"named below the front matter", strings.Replace(right, "name: h\nmodel: m\n---\n", "model: m\n---\nname: h\n", 1), 1},
		{"front matter not closed", strings.Replace(right, "m\n---\n", "m\n", 1), 1},
		{"no front matter", strings.TrimPrefix(right, "---\n"), 1},
		{"front matter that is not opened", strings.Replace(right, "---\n", "x\n", 1), 1},
		{"an empty name", strings.Replace(right, ": h\n", ": \n", 1), 1},
		{"a lone quote for a name", strings.Replace(right, ": h\n", ": \"\n", 1), 1},
		{"CRLF", strings.ReplaceAll(right, "\n", "\r\n"), 1},
		{"empty", "", 4},
		{"a sentence one letter off", strings.Replace(right, "Time matters", "time matters", 1), 1},
		{"a sentence cut by a line end", strings.Replace(right, "scratch root", "scratch\nroot", 1), 1},
		{"a sentence with a wide space", strings.Replace(right, "Put any", "Put\u00a0any", 1), 1},
	} {
		got := repoAgentRule(paths, []repoFile{{Path: path("h"), Text: c.text}})
		if len(got) != c.n || c.n > 0 && (got[0].Rule != "A8" || got[0].Path != path("h")) {
			t.Errorf("%s: %q", c.name, repoFound(got))
		}
	}
	if got := repoAgentRule(paths[1:], nil); repoFound(got) != "A8: "+path("ai-dlc-hand-writer")+":0" {
		t.Errorf("a definition that is not tracked: %q", repoFound(got))
	}
	if got := repoAgentRule(nil, nil); len(got) != 2 {
		t.Errorf("no definition at all: %q", repoFound(got))
	}
}

func TestRepoScopeRule(t *testing.T) {
	const uncond = "<!-- unconditional: why -->\n"
	for _, c := range []struct {
		name, text, lines, globs string
	}{
		{"scoped", repoTestFront + "x: y\n", "", "core/**"},
		{"scoped, blank line, comment, single quotes, no quotes", "---\n# c\n\npaths: \n- 'a'\n  # d\n- b\n---\n", "", "a b"},
		{"unconditional", uncond, "", ""},
		{"unconditional below a rule line", "a\n---\npaths:\n" + uncond, "", ""},
		{"unconditional, reason goes on", "<!--unconditional: a\n b -->", "", ""},
		{"neither", "# r\n", "1", ""},
		{"empty", "", "1", ""},
		{"both", repoTestFront + uncond, "5", "core/**"},
		{"both, no reason", repoTestFront + "<!-- unconditional: -->", "5", "core/**"},
		{"no reason", "\n<!-- unconditional: -->", "2", ""},
		{"no reason, no close", "<!-- unconditional:", "1", ""},
		{"a dash for a reason", "<!-- unconditional: - a -->", "1", ""},
		{"a mark for a reason", "<!-- unconditional:> a -->", "1", ""},
		{"a wide space for a reason", "<!-- unconditional:\u00a0-->", "1", ""},
		{"the reason on the next line alone", "<!-- unconditional:\t\r\nwhy -->", "1", ""},
		{"a second comment on the line", "<!-- a --> " + uncond, "", ""},
		{"the marker's word in prose", "unconditional: why", "1", ""},
		{"paths twice", "---\npaths:\n  - a\npaths:\n  - b\n---\n", "4", "a b"},
		{"paths with no glob", "---\npaths:\n---\n", "3", ""},
		{"a lone quote for a glob", "---\npaths:\n  - \"\n  - a\n---\n", "3", "a"},
		{"an empty glob", "---\npaths:\n  - \"\"\n  - a\n---\n", "3", "a"},
		{"globs on the key's line", "---\npaths: \"core/**\"\n---\n", "2 1", ""},
		{"a list with no key", "---\n- a\n---\n" + uncond, "2", ""},
		{"another tool's key", "---\nglobs:\n---\n" + uncond, "2", ""},
		{"another tool's key beside paths", "---\npaths:\n  - a\ndescription: d\n---\n", "4", "a"},
		{"a quoted key", "---\n\"paths\":\n---\n" + uncond, "2", ""},
		{"no space after the dash", "---\npaths:\n  -a\n  - b\n---\n", "3", "b"},
		{"not closed", "---\npaths:\n  - a\n", "1", "a"},
		{"CRLF", strings.ReplaceAll(repoTestFront, "\n", "\r\n"), "1 4 1", "core/**\"\r"},
		{"a wide space before the key", "---\n\u00a0paths:\n---\n" + uncond, "2", ""},
		{"a tab before the glob", "---\npaths:\n\t- \ta\n---\n", "", "a"},
	} {
		s := repoScopeOf(repoFile{Path: repoTestRule, Text: c.text})
		var lines, globs []string
		for _, f := range repoScopeRule([]repoScope{s}) {
			lines = append(lines, fmt.Sprint(f.Line))
			if f.Rule != "A3" || f.Path != repoTestRule {
				t.Errorf("%s: %+v", c.name, f)
			}
		}
		for _, g := range s.Globs {
			globs = append(globs, g.Glob)
		}
		if strings.Join(lines, " ") != c.lines || strings.Join(globs, " ") != c.globs {
			t.Errorf("%s: lines %q globs %q", c.name, lines, globs)
		}
	}
}

func TestRepoGlobRule(t *testing.T) {
	s := repoScopeOf(repoFile{Path: repoTestRule, Text: "---\npaths:\n  - a\n  - b\n---\n"})
	if got := repoGlobRule([]repoScope{s}, map[string]bool{"a": true, "b": false}); repoFound(got) != "A2: "+repoTestRule+":4" {
		t.Errorf("%q", repoFound(got))
	}
}

func TestRepoPointerRule(t *testing.T) {
	to := "see [r](" + repoTestRule + ")\n"
	for _, c := range []struct{ name, claude, rule, want string }{
		{"pointed at", to, "", ""},
		{"a reasoned marker", "", "<!-- no-stub: it loads\n  by itself. -->", ""},
		{"neither", "", "# r", "A4: " + repoTestRule + ":1"},
		{"a marker with no reason", "", "\n<!-- no-stub: -->", "A4: " + repoTestRule + ":2"},
		{"a pointer beside a marker with no reason", to, "<!-- no-stub: -->", ""},
		{"a dead pointer", to + "\n" + strings.Replace(to, "/r.", "/q.", 1), "", "A4: " + repoClaude + ":3"},
		{"a pointer in other letters", strings.Replace(to, "/r.", "/R.", 1), "", "A4: " + repoClaude + ":1; A4: " + repoTestRule + ":1"},
		{"a pointer through a dot", strings.Replace(to, "/r.", "/./r.", 1), "", "A4: " + repoClaude + ":1; A4: " + repoTestRule + ":1"},
		{"a glob is no pointer", repoRulesDir + "/*" + repoMD, "<!-- no-stub: a -->", ""},
		{"cut by a wide letter", strings.Replace(to, "/r.", "/ré.", 1), "", "A4: " + repoTestRule + ":1"},
		{"between a tab and a CR", "\t" + repoTestRule + "\r\n", "", ""},
	} {
		got := repoPointerRule(c.claude, []repoScope{{File: repoFile{Path: repoTestRule, Text: c.rule}}})
		if repoFound(got) != c.want {
			t.Errorf("%s: %q", c.name, repoFound(got))
		}
	}
}

func TestRepoCitationRule(t *testing.T) {
	const index = "# I\n\n| ID | What |\n|---|---|\n| I1 | see I7 |\n| I2b | x |\nI5 | I6 |\n| I8\n"
	for text, want := range map[string]string{
		"**I1** and **I2b**":     "",
		"x\n**I3**":              "A5: f:2",
		"**I1** **I2** **I2c**":  "A5: f:1; A5: f:1",
		"**I7** **I5** **I6**":   "A5: f:1; A5: f:1; A5: f:1",
		"**I8**":                 "A5: f:1",
		"**I17d**":               "A5: f:1",
		"`I3` I3 *I3* **I3 x**":  "",
		"\u00a0**I3**é\r\n":      "A5: f:1",
		"**I\t3** **I3\n** **i3": "",
	} {
		got, err := repoCitationRule(index, []repoFile{{Path: "f", Text: text}})
		if repoFound(got) != want || err != nil {
			t.Errorf("%q: %q %v", text, repoFound(got), err)
		}
	}
	for _, none := range []string{"", "| ID | What |\n|---|---|\n", "|\u00a0I1 | x |", "x | I1 | y |"} {
		if _, err := repoCitationRule(none, nil); err == nil {
			t.Errorf("the index %q was an answer", none)
		}
	}
}

func TestRepoDurableRule(t *testing.T) {
	rule := func(text string) repoScope { return repoScopeOf(repoFile{Path: repoTestRule, Text: text}) }
	free := rule("12345")
	for _, c := range []struct {
		name, ceiling string
		rules         []repoScope
		fires, bad    bool
	}{
		{"equal", "15", []repoScope{free}, false, false},
		{"one over", "14", []repoScope{free}, true, false},
		{"scoped is not counted", "10", []repoScope{rule(repoTestFront)}, false, false},
		{"a wrong scope is counted", "10", []repoScope{rule("---\npaths:\n---\n")}, true, false},
		{"zero", "0", nil, true, false},
		{"no variable, equal", "", []repoScope{rule(strings.Repeat("x", repoDurableMax-10))}, false, false},
		{"no variable, one over", "", []repoScope{rule(strings.Repeat("x", repoDurableMax-9))}, true, false},
		{"a word", "many", []repoScope{free}, false, true},
		{"a sign", "+15", nil, false, true},
		{"below nothing", "-1", nil, false, true},
		{"a space", " 15", nil, false, true},
		{"a unit", "15k", nil, false, true},
		{"too great", strings.Repeat("9", 30), nil, false, true},
		{"wide digits", "１５", nil, false, true},
	} {
		got, err := repoDurableRule(c.ceiling, "0123456789", c.rules)
		if (len(got) == 1) != c.fires || (err != nil) != c.bad || c.fires && (got[0].Rule != "A6" || got[0].Path != repoClaude) {
			t.Errorf("%s: %v %v", c.name, got, err)
		}
	}
	if _, err := repoDurableRule("", "", nil); err == nil {
		t.Error("an empty CLAUDE file was measured")
	}
}

// repoRuleFiles is the files of a tree that `check rulebook-joins` finds nothing in.
func repoRuleFiles() map[string]string {
	files := map[string]string{
		"VERSION": "1\n", "core/x": "", repoClaude: "see " + repoTestRule + ", **I1**\n", repoTestRule: repoTestFront,
		repoRulesDir + "/u" + repoMD: "<!-- unconditional: a -->\n<!-- no-stub: b -->\n", renderInvariantPath: "| I1 | x |\n",
	}
	for _, n := range repoAgentNames {
		files[repoAgentsDir+"/"+n+repoMD] = repoAgentText(n)
	}
	return files
}

// repoRuleStaged is the tree of repoRuleFiles, all of it tracked.
var repoRuleStaged = basetest.Prepare(func(m *basetest.Making) error {
	if err := layFiles(m.World.Root, repoRuleFiles()); err != nil {
		return err
	}
	_, err := gitRuns(m.World, []string{"add", "-A", "-f"})
	return err
})

// repoRuleLinked is that tree committed, with a detached linked worktree of the commit: a shape.
var repoRuleLinked = basetest.Prepare(func(m *basetest.Making) error {
	if err := layFiles(m.World.Root, repoRuleFiles()); err != nil {
		return err
	}
	_, err := gitRuns(m.World, []string{"add", "-A", "-f"}, []string{"-c", "user.name=t", "-c", "user.email=t@example.invalid", "commit", "-q", "-m", "x"},
		[]string{"worktree", "add", "-q", "--detach", m.Place("second")})
	return err
})

func TestRepoRulebookVerb(t *testing.T) {
	run := func(w base.World) base.Result { return repoVerb(t, RepoVerbRulebook).Run(w, nil) }
	right := func(what string, w base.World, c *basetest.Control) {
		t.Helper()
		if r := run(w); r.Exit != 0 || len(r.Findings) != 0 {
			t.Errorf("%s: %+v %s", what, r, c.Stderr())
		}
	}
	staged, sc, _ := repoRuleStaged.Copy(t)
	right("a right tree", staged, sc)

	// A second worktree is judged by its own files.
	w, c, places := repoRuleLinked.CopyToChange(t, basetest.OnlyThisTest)
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	second := w
	second.Root = places["second"]
	second.FS, second.Run = base.OSFS(second.Root), base.OSRunEnv(second.Root, basetest.CleanEnv)
	put(t, w, ".claude/settings.json", "{}")
	git(t, w, "add", "-f", ".claude/settings.json")
	right("a second worktree", second, c)
	put(t, second, ".claude/settings.json", "{}")
	right("a file that is not tracked", second, c)
	if r := run(w); r.Exit != 1 || repoFound(r.Findings) != "A1: .claude/settings.json:0" {
		t.Errorf("a tracked settings file: %+v", r)
	}

	// The worktree's own git directory in the environment, as a hook has it, is judged; so is a tree whose caller
	// has git read a path pattern as plain text.
	for _, env := range [][2]string{{"GIT_DIR", w.Root + "/.git"}, {"GIT_LITERAL_PATHSPECS", "1"}} {
		if r := run(basetest.Inherit(w, env[0], env[1])); r.Exit != 1 || repoFound(r.Findings) != "A1: .claude/settings.json:0" {
			t.Errorf("with %s: %+v", env, r)
		}
	}

	// Another repository, or none, in the environment is refused.
	other, _, _ := repoRuleStaged.Copy(t)
	hooked := w
	for name, value := range map[string]string{"GIT_DIR": "/.git", "GIT_WORK_TREE": "", "GIT_INDEX_FILE": "/.git/index", "GIT_COMMON_DIR": "/.git"} {
		hooked = basetest.Inherit(hooked, name, other.Root+value)
	}
	if r := run(hooked); r.Exit != 2 || len(r.Findings) != 0 || !strings.Contains(c.Stderr(), "GIT_DIR names ") {
		t.Errorf("with another repository in the environment: %+v %s", r, c.Stderr())
	}
	if r := run(basetest.Inherit(w, "GIT_DIR", root)); r.Exit != 2 || len(r.Findings) != 0 || !strings.Contains(c.Stderr(), "names no git repository") {
		t.Errorf("with a GIT_DIR that is no repository: %+v %s", r, c.Stderr())
	}

	// What the caller's index file holds is not what this tree tracks.
	w.Run = base.OSRunEnv(w.Root, func() []string { return append(basetest.CleanEnv(), "GIT_INDEX_FILE="+other.Root+"/.git/index") })
	if r := run(w); r.Exit != 1 || repoFound(r.Findings) != "A1: .claude/settings.json:0" {
		t.Errorf("with another index in the environment: %+v", r)
	}
	if out := w.Run(base.Cmd{Dir: w.Root, Argv: []string{"git", "ls-files", ".claude/settings.json"}}); len(out.Stdout) != 0 {
		t.Errorf("git was not given the other index: %s", out.Stdout)
	}
}

func TestRepoRulebookVerbRefusals(t *testing.T) {
	w, ctl, _ := repoRuleStaged.Copy(t)
	for _, c := range []struct {
		name, path, text string // no text: the path is removed
		exit             int
		says             string
	}{
		{"a glob that matches nothing", repoTestRule, "---\npaths:\n  - none/**\n---\n", 1, "A2: " + repoTestRule + ":3"},
		{"a glob git cannot take", repoTestRule, "---\npaths:\n  - ../x\nglobs:\n---\n", 2, "A3: " + repoTestRule + ":4"},
		{"a rule nobody points at", repoRulesDir + "/n" + repoMD, repoTestFront, 1, "A4: " + repoRulesDir + "/n" + repoMD + ":1"},
		{"a dead citation", repoRulesDir + "/u" + repoMD, "<!-- unconditional: a -->\n<!-- no-stub: b -->\n**I2**\n", 1, "A5: " + repoRulesDir + "/u" + repoMD + ":3"},
		{"a dead citation in the CLAUDE file", repoClaude, repoTestRule + "\n**I2**\n", 1, "A5: " + repoClaude + ":2"},
		{"over the ceiling", repoClaude, repoTestRule + strings.Repeat("x\n", repoDurableMax/2), 1, "A6: " + repoClaude + ":0"},
		{"a hand with no sentence", repoAgentsDir + "/ai-dlc-hand-reader" + repoMD, "---\nname: ai-dlc-hand-reader\n---\n", 1, "A8: " + repoAgentsDir + "/ai-dlc-hand-reader" + repoMD + ":0"},
		{"no CLAUDE file", repoClaude, "", 2, repoClaude + " cannot be read"},
		{"no index", renderInvariantPath, "", 2, renderInvariantPath + " cannot be read"},
		{"a tracked hand that is gone", repoAgentsDir + "/ai-dlc-hand-reader" + repoMD, "", 2, "ai-dlc-hand-reader" + repoMD + " cannot be read"},
		{"a rule with a NUL", repoTestRule, repoTestFront + "\x00", 2, "NUL on line 5"},
		{"a CLAUDE file that is not UTF-8", repoClaude, repoTestRule + "\xff", 2, "not UTF-8"},
	} {
		right, err := os.ReadFile(filepath.Join(w.Root, c.path))
		if isNew := errors.Is(err, os.ErrNotExist); err != nil && !isNew {
			t.Fatal(err)
		}
		before := len(ctl.Stderr())
		if c.text != "" {
			put(t, w, c.path, c.text)
		} else if err := os.Remove(filepath.Join(w.Root, c.path)); err != nil {
			t.Fatal(err)
		}
		r := repoVerb(t, RepoVerbRulebook).Run(w, nil)
		if said := ctl.Stderr()[before:] + repoFound(r.Findings); r.Exit != c.exit || !strings.Contains(said, c.says) {
			t.Errorf("%s: %d %q", c.name, r.Exit, said)
		}
		if err != nil {
			err = os.Remove(filepath.Join(w.Root, c.path))
		} else {
			put(t, w, c.path, string(right))
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if r := repoVerb(t, RepoVerbRulebook).Run(w, nil); r.Exit != 0 || len(r.Findings) != 0 {
		t.Fatalf("the tree put back: %+v", r)
	}
	ctl.SetEnv(repoDurableEnv, "x")
	if r := repoVerb(t, RepoVerbRulebook).Run(w, nil); r.Exit != 2 {
		t.Errorf("a ceiling that is no number: %+v", r)
	}
	ctl.SetEnv(repoDurableEnv, "10")
	if r := repoVerb(t, RepoVerbRulebook).Run(w, nil); r.Exit != 1 {
		t.Errorf("a lower ceiling: %+v", r)
	}
	ctl.SetEnv(repoDurableEnv, "")
	// The listing alone fails, with every name of this right tree in hand; or it is empty.
	for what, list := range map[string]func(base.Out) base.Out{
		"fails":         func(o base.Out) base.Out { return base.Out{Exit: 128, Stdout: o.Stdout} },
		"cannot start":  func(o base.Out) base.Out { return base.Out{Err: os.ErrNotExist, Stdout: o.Stdout} },
		"lists nothing": func(base.Out) base.Out { return base.Out{} },
	} {
		w, plain := w, w.Run
		w.Run = func(c base.Cmd) base.Out {
			if c.Argv[1] == "ls-files" {
				return list(plain(c))
			}
			return plain(c)
		}
		if r := repoVerb(t, RepoVerbRulebook).Run(w, nil); r.Exit != 2 {
			t.Errorf("git %s: %+v", what, r)
		}
	}
	if err := os.RemoveAll(filepath.Join(w.Root, repoRulesDir)); err != nil {
		t.Fatal(err)
	}
	if r := repoVerb(t, RepoVerbRulebook).Run(w, nil); r.Exit != 2 {
		t.Errorf("no rule file: %+v", r)
	}
}
