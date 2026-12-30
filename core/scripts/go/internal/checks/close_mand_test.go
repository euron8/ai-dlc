package checks

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

const (
	closeMandSchemaRel = "core/schemas/sprint-status.json"
	closeMandClosed    = "sprint: 7\nstatus: done\nsprint_7_housekeeping:\n  envelope_status: done\n  closure_evidence: \"PR 12\"\nstories:\n"
	closeMandAtRetro   = "## " + record.SnapshotSectionPosition + "\n- current_step_file: retro.md\n"
	closeMandConfirmed = "# Gate Log\n\n## Gate Log: Sprint 7 — deploy\n\n## Notes\nUSER-CONFIRMED\n"
)

// closeMandProject is a project in which every check passes, and the stand-ins the verb asks.
type closeMandProject struct {
	t    *testing.T
	w    base.World
	c    *basetest.Control
	base string // the commit the sprint before left
	own  closeMandOwn
	got  map[string][]string // what each stand-in was given
	ans  map[string]base.Result
}

func (p *closeMandProject) git(dir string, args ...string) string {
	p.t.Helper()
	out := closeGit(p.w, dir, append([]string{"-c", "user.name=t", "-c", "user.email=t@example.invalid"}, args...)...)
	if out.Err != nil || out.Exit != 0 {
		p.t.Fatalf("git %v: %v %d %s", args, out.Err, out.Exit, out.Stderr)
	}
	return strings.TrimSuffix(string(out.Stdout), "\n")
}

func (p *closeMandProject) put(path, text string) {
	p.t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		p.t.Fatal(err)
	}
	if err := closeWriteAlone(path, []byte(text), 0o644); err != nil {
		p.t.Fatal(err)
	}
}

func (p *closeMandProject) drop(path string) {
	p.t.Helper()
	if err := os.RemoveAll(path); err != nil {
		p.t.Fatal(err)
	}
}

// commit records everything in the tree and answers the new commit.
func (p *closeMandProject) commit() string {
	p.t.Helper()
	p.git(p.w.Root, "add", "-A")
	p.git(p.w.Root, "commit", "-q", "--allow-empty", "-m", "c")
	return closeHead(p.t, p.w.Root)
}

func (p *closeMandProject) stories() string {
	return record.OutputPath(p.w, "planning-artifacts/s7/stories")
}
func (p *closeMandProject) status() string {
	return record.SprintViewPath(p.w.Root, record.SprintImplementation)
}
func (p *closeMandProject) cycleLog() string {
	return record.OutputPath(p.w, "validation-"+"cycle-log.md")
}
func (p *closeMandProject) anchors() string { return record.OutputPath(p.w, "audit-"+"anchors.md") }
func (p *closeMandProject) prereq() string {
	return p.w.Root + "/scripts/ai-dlc/" + "validate-retro-prereq" + closeShell
}
func (p *closeMandProject) pending() string {
	return p.w.Root + "/" + "docs" + "/" + "escalations/pending.md"
}

func (p *closeMandProject) setPrereq(text string, mode os.FileMode) {
	p.t.Helper()
	p.put(p.prereq(), text)
	if err := os.Chmod(p.prereq(), mode); err != nil {
		p.t.Fatal(err)
	}
}

func closeMandNew(t *testing.T, opts ...basetest.Option) *closeMandProject {
	t.Helper()
	return closeMandMade(t, closeMandPlain, nil, opts...)
}

// closeMandNewToChange is closeMandNew for a test that then changes the repository with git itself.
func closeMandNewToChange(t *testing.T, why basetest.WhyChange, opts ...basetest.Option) *closeMandProject {
	t.Helper()
	return closeMandMadeToChange(t, why, closeMandPlain, nil, opts...)
}

const closeMandPlain = "mandatory rules"

// closeMandMade is that project with what more adds to it, made once for each name and layout. The
// project's own check is written for each root, so in every copy it differs from the committed one: a test
// that needs a clean tree commits first.
func closeMandMade(t *testing.T, name string, more func(*closeMandProject), opts ...basetest.Option) *closeMandProject {
	t.Helper()
	w, c := basetest.World(t, opts...)
	return closeMandLaid(t, w, c, name, more)
}

// closeMandMadeToChange is closeMandMade for a test that then changes the repository with git itself.
func closeMandMadeToChange(t *testing.T, why basetest.WhyChange, name string, more func(*closeMandProject), opts ...basetest.Option) *closeMandProject {
	t.Helper()
	w, c := basetest.WorldToChange(t, why, opts...)
	return closeMandLaid(t, w, c, name, more)
}

func closeMandLaid(t *testing.T, w base.World, c *basetest.Control, name string, more func(*closeMandProject)) *closeMandProject {
	t.Helper()
	trunk := filepath.Join(t.TempDir(), "trunk.git")
	said := closeSeeded(t, w, name, []string{trunk}, func(w base.World, beside []string) []string {
		basetest.EmptyBareAtToChange(t, w, beside[0], closeSeedWhy)
		m := making{w: w}
		first := m.closeMandFill(beside[0])
		if m.err != nil {
			t.Fatal(m.err)
		}
		if more != nil {
			more(&closeMandProject{t: t, w: w, base: first})
		}
		return []string{first}
	})
	return closeMandOver(t, w, c, said[0])
}

// closeMandOver is the project whose files stand in w's root, with the check and the stand-ins of its own.
func closeMandOver(t *testing.T, w base.World, c *basetest.Control, first string) *closeMandProject {
	t.Helper()
	p := &closeMandProject{t: t, w: w, c: c, base: first, got: map[string][]string{}, ans: map[string]base.Result{}}
	p.setPrereq("#!/bin/sh\ncat\n[ \"$1\" = 7 ] && [ \"$PWD\" = \""+w.Root+"\" ]\n", 0o755)
	p.ans["prior"] = base.Result{Values: map[string]string{"sha": first}}
	stand := func(name string) func(base.World, []string) base.Result {
		return func(w base.World, args []string) base.Result {
			p.got[name] = args
			fmt.Fprintln(w.Stdout, name+" printed")
			return p.ans[name]
		}
	}
	p.own = closeMandOwn{evidence: stand("evidence"), cycle: stand("cycle"), prior: stand("prior")}
	return p
}

// closeMandFill writes and commits the project's files and pushes them as the trunk to bare, an empty repository. It
// answers the first commit. The check it commits refuses: one that names its root is written into each copy.
func (m *making) closeMandFill(bare string) string {
	w := m.w
	p := &closeMandProject{w: w}
	schema, err := os.ReadFile("../../../../" + strings.TrimPrefix(closeMandSchemaRel, "core/"))
	if err != nil {
		// An installed tree keeps the schema where its layout puts it.
		rel, _ := base.InLayout(base.Installed, closeMandSchemaRel)
		schema, err = os.ReadFile("../../../../../" + rel)
	}
	if m.err == nil {
		m.err = err
	}
	rel, _ := base.InLayout(w.Layout, closeMandSchemaRel)
	marker := "core/skills/ai-dlc/SKILL.md"
	if w.Layout == base.Installed {
		marker = ".claude/skills/ai-dlc/SKILL.md"
	}
	first := m.commit(rel, string(schema), marker, "x\n")

	m.files("",
		record.GatelogPath(w), closeMandConfirmed,
		p.status(), closeMandClosed,
		p.stories()+"/story-1.md", "## Dev Agent Record\n- dev\n",
		record.SnapshotPath(w), closeMandAtRetro,
		p.cycleLog(), "x\n",
		p.anchors(), "x\n",
		p.prereq(), "#!/bin/sh\nexit 1\n")
	if m.err == nil {
		m.err = os.Chmod(p.prereq(), 0o755)
	}
	m.commit("web/App.jsx", "x\n")

	m.git(w.Root, "remote", "add", "origin", bare)
	m.git(w.Root, "push", "-q", "origin", "HEAD:refs/heads/main")
	return first
}

const closeMandFirst = "first" // the place of a file that holds the first commit

// closeMandLinked is the project of closeMandNew, its trunk, and a linked worktree, detached at the tip.
var closeMandLinked = basetest.Prepare(func(k *basetest.Making) error {
	m := making{w: k.World}
	bare := k.Place("trunk.git")
	m.git(m.w.Root, "-c", "init.defaultBranch=main", "init", "-q", "--bare", bare)
	m.files("", k.Place(closeMandFirst), m.closeMandFill(bare))
	m.git(m.w.Root, "worktree", "add", "-q", "--detach", k.Place(linkedName))
	return m.err
})

// want runs the verb and holds it to an exit, the skipped checks and one line it prints.
func (p *closeMandProject) want(label string, exit int, skipped, line string) base.Result {
	p.t.Helper()
	before := len(p.c.Stdout())
	res := closeMandRun(p.w, []string{"7"}, p.own)
	out := p.c.Stdout()[before:]
	if res.Exit != exit || res.Values["examined"] != "8" || res.Values["skipped"] != skipped || res.Status != "" {
		p.t.Errorf("%s: exit %d status %q values %v, want %d, 8 examined, skipped %q\n%s%v", label, res.Exit, res.Status, res.Values, exit, skipped, out, res.Findings)
	}
	if n := strings.Count(out, "\n[Check "); n != 8 {
		p.t.Errorf("%s: %d check lines", label, n)
	}
	if n := strings.Count(out, "\n  CHECK "); n != 8 {
		p.t.Errorf("%s: %d verdict lines", label, n)
	}
	if n := strings.Count(out, ": SKIP ("); n != len(base.FieldsAwk(skipped)) {
		p.t.Errorf("%s: %d SKIP lines beside skipped %q", label, n, skipped)
	}
	if !strings.Contains(out, line) {
		p.t.Errorf("%s: %q is not printed:\n%s", label, line, out)
	}
	if (exit != 0) != (len(res.Findings) > 0) {
		p.t.Errorf("%s: exit %d with findings %v", label, exit, res.Findings)
	}
	return res
}

func TestCloseMandatoryRulesAllPass(t *testing.T) {
	basetest.Beside(t)
	for label, opts := range map[string][]basetest.Option{
		"distribution":              nil,
		"from a subdirectory":       {basetest.In("sub/dir")},
		"installed, from a subtree": {basetest.Installed(), basetest.In("web/src")},
	} {
		p := closeMandNew(t, opts...)
		p.want(label, 0, "", "all 8 checks passed")
		for name, args := range map[string][]string{
			"evidence": {"ai-dlc/retro/sprint-7", "7"},
			"cycle":    {"ai-dlc/retro/sprint-7"},
			"prior":    {p.anchors(), "7"},
		} {
			if !reflect.DeepEqual(p.got[name], args) {
				t.Errorf("%s: %s was given %q, want %q", label, name, p.got[name], args)
			}
		}
	}
}

func TestCloseMandatoryRulesUsage(t *testing.T) {
	basetest.Beside(t)
	w, c := basetest.World(t)
	for _, args := range [][]string{nil, {""}, {"x"}, {"07"}, {"0"}, {"7", "8"}} {
		if res := CloseMandatoryRules(w, args); res.Exit != 2 || c.Stdout() != "" {
			t.Errorf("%q: exit %d, printed %q", args, res.Exit, c.Stdout())
		}
	}
	if !strings.Contains(c.Stderr(), CloseMandatoryRulesVerb+" <sprint>") {
		t.Errorf("no usage line: %q", c.Stderr())
	}
}

// Nothing of a project but its schema: what cannot be there is skipped by name, what must be there fails.
func TestCloseMandatoryRulesBareProject(t *testing.T) {
	basetest.Beside(t)
	p := closeMandNewToChange(t, basetest.OnlyThisTest)
	for _, path := range []string{record.OutputDir(p.w), p.prereq()} {
		p.drop(path)
	}
	p.git(p.w.Root, "remote", "remove", "origin")
	res := p.want("bare", 1, "2 4 5 6 7 8", "CHECK 3: FAIL")
	if len(res.Findings) != 1 || res.Findings[0].Rule != "Check3_ENVELOPE" {
		t.Errorf("findings %v", res.Findings)
	}
}

func TestCloseMandatoryRulesInputs(t *testing.T) {
	basetest.Beside(t)
	p := closeMandNew(t)
	keep := func(path string, f func()) {
		t.Helper()
		old, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		f()
		p.drop(path)
		p.put(path, string(old))
	}
	answer := func(name string, r base.Result, f func()) {
		old := p.ans[name]
		p.ans[name] = r
		f()
		p.ans[name] = old
	}

	answer("evidence", base.Result{Exit: 1, Findings: []base.Finding{{Rule: "R", Path: "f", Line: 3, Text: "found"}}}, func() {
		res := p.want("evidence finds", 1, "", "CHECK 1: FAIL")
		if !strings.Contains(res.Findings[0].Text, "exited 1. Findings: R: f:3: found") {
			t.Errorf("the callee's words are lost: %v", res.Findings)
		}
	})
	answer("evidence", base.Result{Exit: 2}, func() { p.want("evidence could not run", 1, "", "CHECK 1: FAIL") })
	answer("cycle", base.Result{Exit: 1, Values: map[string]string{"outcome": "nothing-measured"}}, func() {
		res := p.want("cycles measured nothing", 1, "", "CHECK 2: FAIL")
		if !strings.Contains(res.Findings[0].Text, "nothing-measured") {
			t.Errorf("the outcome is lost: %v", res.Findings)
		}
	})
	keep(p.cycleLog(), func() {
		p.drop(p.cycleLog())
		p.want("no cycle log", 0, "2", "CHECK 2: SKIP")
	})
	answer("prior", base.Result{Exit: 1}, func() { p.want("no anchor", 0, "5", "CHECK 5: SKIP (cannot resolve diff base: prior printed)") })
	answer("prior", base.Result{Exit: 2}, func() { p.want("anchor could not run", 2, "", "CHECK 5: FAIL") })
	answer("prior", base.Result{Values: map[string]string{"sha": strings.Repeat("0", 40)}}, func() {
		p.want("an anchor git does not have", 2, "", "CHECK 5: FAIL")
	})
	answer("prior", base.Result{Values: map[string]string{"sha": p.git(p.w.Root, "rev-parse", "HEAD")}}, func() {
		p.want("nothing changed", 0, "5", "no web/** file changes")
	})
	keep(p.anchors(), func() {
		p.drop(p.anchors())
		p.want("no anchors file", 0, "5", "not found")
	})
	log := record.GatelogPath(p.w)
	keep(log, func() {
		p.drop(log)
		p.want("no gate log", 1, "", "CHECK 5: FAIL")
		p.put(log, "# Gate Log\n\n## Gate Log: Sprint 70\nUSER-CONFIRMED\n")
		p.want("another sprint's section", 0, "5", "could not isolate")
		p.put(log, "## Gate Log: Sprint 7\nx\n## Gate Log: Sprint 8\nUSER-CONFIRMED\n")
		p.want("the evidence is the next sprint's", 1, "", "CHECK 5: FAIL")
	})
	head := "## Gate Log: Sprint 7"
	for label, text := range map[string]string{
		"a NUL before the evidence":     head + "\nx\x00USER-CONFIRMED\n",
		"an invalid byte before it":     head + "\n\xffUSER-CONFIRMED\n",
		"a wide blank after the number": head + "\u00a0title\n",
		"a NUL after the number":        head + "\x00title\n",
	} {
		keep(log, func() {
			p.put(log, text)
			p.want(label, 2, "", "CHECK 5: FAIL")
		})
	}
	snap := record.SnapshotPath(p.w)
	keep(snap, func() {
		p.drop(snap)
		p.want("no snapshot", 0, "8", "CHECK 8: SKIP")
		p.put(snap, strings.ReplaceAll(closeMandAtRetro, "retro.md", "deploy-validate.md"))
		p.want("position not advanced", 1, "", "CHECK 8: FAIL")
	})
	p.drop(p.prereq())
	p.want("no prereq", 0, "4", "CHECK 4: SKIP")
	p.setPrereq("#!/bin/sh\necho no row >&2\nexit 1\n", 0o755)
	if res := p.want("prereq fails", 1, "", "CHECK 4: FAIL"); !strings.Contains(res.Findings[0].Text, "no row") {
		t.Errorf("the project's own words are lost: %v", res.Findings)
	}
	// The shell read both streams as one: what came first stands first, whichever stream it came on.
	// What its child prints after its end is heard only by a call that reads to the output's end.
	p.setPrereq("#!/bin/sh\necho the reason >&2\n(while kill -0 $$ 2>/dev/null; do sleep 0.05; done; echo a late row) &\nexit 1\n", 0o755)
	run, calls := p.w.Run, 0
	p.w.Run = func(c base.Cmd) base.Out {
		if c.Argv[0] == p.prereq() {
			if calls++; !c.ToOutputEnd {
				t.Errorf("%q is not read to its output's end", c.Argv)
			}
		}
		return run(c)
	}
	res := p.want("what it left prints late", 1, "", "CHECK 4: FAIL")
	if p.w.Run = run; calls != 1 {
		t.Errorf("its call was seen %d times", calls)
	}
	if why, late, _ := strings.Cut(res.Findings[0].Text, "the reason"); why == res.Findings[0].Text || !strings.Contains(late, "a late row") {
		t.Errorf("the late words are lost, or stand first: %v", res.Findings)
	}
	p.setPrereq("#!/bin/sh\nexit 0\n", 0o644)
	p.want("prereq not executable", 1, "", "CHECK 4: FAIL")
}

func TestCloseMandatoryRulesUnreadable(t *testing.T) {
	basetest.Beside(t)
	if os.Getuid() == 0 {
		t.Skip("every file can be read")
	}
	p := closeMandNew(t)
	p.put(p.pending(), "x\n")
	for label, r := range map[string]struct{ path, line string }{
		"status":    {p.status(), "CHECK 3: FAIL"},
		"gate log":  {record.GatelogPath(p.w), "CHECK 5: FAIL"},
		"a story":   {p.stories() + "/story-1.md", "CHECK 6: FAIL"},
		"the slot":  {p.stories(), "CHECK 6: FAIL"},
		"snapshot":  {record.SnapshotPath(p.w), "CHECK 8: FAIL"},
		"cycle log": {filepath.Dir(p.cycleLog()), "CHECK 2: FAIL"},
	} {
		st, err := os.Stat(r.path)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(r.path, 0); err != nil {
			t.Fatal(err)
		}
		if label == "cycle log" { // nothing under the state directory can be reached
			if res := closeMandRun(p.w, []string{"7"}, p.own); res.Exit != 2 || strings.Contains(res.Values["skipped"], "2") {
				t.Errorf("%s: exit %d %v", label, res.Exit, res.Values)
			}
		} else {
			p.want(label, 2, "", r.line)
		}
		if err := os.Chmod(r.path, st.Mode().Perm()); err != nil {
			t.Fatal(err)
		}
	}
	rel, _ := base.InLayout(p.w.Layout, closeMandSchemaRel)
	p.drop(p.w.Root + "/" + rel)
	p.want("no schema", 2, "", "CHECK 6: FAIL — the corpus location did not resolve")
}

func TestCloseMandatoryRulesStatus(t *testing.T) {
	basetest.Beside(t)
	p := closeMandNew(t)
	house := "sprint_7_housekeeping:\n  envelope_status: done\n  closure_evidence: x\n"
	for _, r := range []struct {
		label, text string
		pass        bool
	}{
		{"closed", "status: done\n" + house, true},
		{"quoted fields", "status: done\nsprint_7_housekeeping:\n  envelope_status: \"done\"\n  closure_evidence: \"x\"\n", true},
		{"a tab", "status:\tdone\n" + house, true},
		{"in progress", "status: in_progress\n" + house, false},
		{"no status", house, false},
		{"an indented status", "x:\n  status: done\n" + house, false},
		{"a remark after it", "status: done # by hand\n" + house, false},
		{"nothing between", "status:done\n" + house, false},
		{"a blank after it", "status: done \n" + house, false},
		{"a carriage return", "status: done\r\n" + house, false},
		{"another separator", "status:\u00a0done\n" + house, false},
		{"another separator after it", "status: done\u3000\n" + house, false},
		{"another letter", "status: d\u00f6ne\n" + house, false},
		{"another case", "status: Done\n" + house, false},
		{"a first line that says otherwise", "status: in progress\nstatus: done\n" + house, false},
		{"a first line that holds only a carriage return", "status:\r\nstatus: done\n" + house, false},
		{"an envelope line that holds only a carriage return", "status: done\n" + strings.ReplaceAll(house, "  envelope", "  envelope_status:\r\n  envelope"), false},
		{"another sprint's block", "status: done\n" + strings.ReplaceAll(house, "_7_", "_70_"), false},
		{"a sprint written with a zero", "status: done\n" + strings.ReplaceAll(house, "_7_", "_07_"), false},
		{"no block", "status: done\n", false},
		{"text on the block's own line", "status: done\n" + strings.ReplaceAll(house, "keeping:", "keeping: x"), false},
		{"envelope open", "status: done\n" + strings.ReplaceAll(house, ": done", ": open"), false},
		{"envelope with a remark", "status: done\n" + strings.ReplaceAll(house, ": done", ": done # x"), false},
		{"no envelope", "status: done\nsprint_7_housekeeping:\n  closure_evidence: x\n", false},
		{"evidence empty", "status: done\n" + strings.ReplaceAll(house, ": x", ": \"\""), false},
		{"evidence empty beside a remark", "status: done\n" + strings.ReplaceAll(house, ": x", ": \"\" # later"), false},
		{"evidence named again with nothing after it", "status: done\n" + strings.ReplaceAll(house, ": x", ": see closure_evidence:"), false},
		{"evidence named again with empty quotes after it", "status: done\n" + strings.ReplaceAll(house, ": x", ": x closure_evidence:\"\""), false},
		{"evidence named again with a carriage return after it", "status: done\n" + strings.ReplaceAll(house, ": x", ": x closure_evidence: \r\"\""), false},
		{"evidence named again with a form feed after it", "status: done\n" + strings.ReplaceAll(house, ": x", ": x closure_evidence: \f\"\""), false},
		{"evidence named again with a wide separator after it", "status: done\n" + strings.ReplaceAll(house, ": x", ": x closure_evidence: \u00a0\"\""), false},
		{"evidence after a wide separator and no plain line", "status: done\n" + strings.ReplaceAll(house, ": x", ":\u2003x"), false},
		{"an empty evidence line with a wide separator above the plain one", "status: done\n" + strings.ReplaceAll(house, "  closure", "  closure_evidence:\u2003\n  closure"), false},
		{"an open envelope line with a wide separator above the plain one", "status: done\n" + strings.ReplaceAll(house, "  envelope", "  envelope_status:\u2003open\n  envelope"), false},
		{"a status line with a wide separator above the plain one", "status:\u2003open\nstatus: done\n" + house, false},
		{"evidence named inside a line above, a wide separator and nothing after it", "status: done\n" + strings.ReplaceAll(house, "  closure", "  see closure_evidence:\u2003\n  closure"), false},
		{"the envelope named inside a line above, a wide separator and open after it", "status: done\n" + strings.ReplaceAll(house, "  envelope", "  see envelope_status:\u2003open\n  envelope"), false},
		{"three status lines, the middle one open after a wide separator", "status:\x1cdone\nstatus:\u2003open\nstatus: done\n" + house, false},
		{"three status lines, the first after a next-line character", "status:\u0085done\nstatus:\u2003open\nstatus: done\n" + house, false},
		{"three envelope lines, the middle one open after a wide separator", "status: done\n" + strings.ReplaceAll(house, "  envelope", "  see envelope_status:\x1cdone\n  see envelope_status:\u2003open\n  envelope"), false},
		{"three evidence lines, the middle one empty after a wide separator", "status: done\n" + strings.ReplaceAll(house, "  closure", "  see closure_evidence:\x1cx\n  see closure_evidence:\u2003\n  closure"), false},
		{"a status line with nothing after its colon above a quoted one", "status:done\nstatus: \"done\"\n" + house, false},
		{"a status line done after a wide separator above the plain one", "status:\u2003done\nstatus: done\n" + house, false},
		{"a status line done after a wide separator and a file separator", "status:\u2003\x1cdone\n" + house, false},
		{"evidence named again with a value after it", "status: done\n" + strings.ReplaceAll(house, ": x", ": see closure_evidence: x"), true},
		{"envelope named again with nothing after it", "status: done\n" + strings.ReplaceAll(house, ": done", ": done envelope_status:"), false},
		{"envelope named again, done after it", "status: done\n" + strings.ReplaceAll(house, ": done", ": open envelope_status: done"), false},
		{"status named again with nothing after it", "status: done status:\n" + house, false},
		{"status named again, done after it", "status: open status: done\n" + house, false},
		{"no evidence", "status: done\nsprint_7_housekeeping:\n  envelope_status: done\n", false},
		{"evidence in the next block", "status: done\nsprint_7_housekeeping:\n  envelope_status: done\nsprint_6_housekeeping:\n  closure_evidence: x\n", false},
	} {
		p.put(p.status(), r.text)
		c := closeMandEnvelope(7, closeMandReadStatus(p.w))
		want := closeMandPass
		if !r.pass {
			want = closeMandFail
		}
		closeMandWantState(t, r.label, c, want, false)
	}

	// A status file that is not text is not judged.
	for label, text := range map[string]string{
		"evidence that ends in a byte that is not text": "status: done\n" + strings.ReplaceAll(house, ": x", ": x\xff"),
		"evidence that is a NUL byte":                   "status: done\n" + strings.ReplaceAll(house, ": x", ": \x00"),
		"a NUL byte after the evidence":                 "status: done\n" + strings.ReplaceAll(house, ": x", ": x\x00"),
		"a NUL byte on a line of its own":               "status: done\n" + house + "\x00\n",
	} {
		p.put(p.status(), text)
		c := closeMandEnvelope(7, closeMandReadStatus(p.w))
		closeMandWantState(t, label, c, closeMandFail, true)
		// The path stands in the finding's own field, so the reason does not say it again.
		if i := strings.IndexByte(text, 0); i >= 0 {
			want := fmt.Sprintf("cannot be read: it holds a NUL byte at line %d", strings.Count(text[:i], "\n")+1)
			if len(c.Whys) != 1 || c.Whys[0].Text != want {
				t.Errorf("%s: %+v, want %q", label, c.Whys, want)
			}
		}
	}
	p.put(p.status(), "status: done\nsprint_7_housekeeping:\n  envelope_status: done\n") // read, and without its evidence

	// The planning view answers only when there is no implementation view.
	other := record.SprintViewPath(p.w.Root, record.SprintPlanning)
	p.put(other, closeMandClosed)
	p.want("the implementation view is read first", 1, "", "CHECK 3: FAIL")
	p.drop(p.status())
	p.want("the planning view", 0, "", "CHECK 3: PASS")
	p.drop(other)
	if res := p.want("no view", 1, "", "CHECK 3: FAIL"); len(res.Findings) != 1 || res.Findings[0].Text != "not found" {
		t.Errorf("findings %v", res.Findings)
	}
}

func TestCloseMandatoryRulesStories(t *testing.T) {
	basetest.Beside(t)
	p := closeMandNew(t)
	self := "## Dev Agent Record\nlead (self-executed)\n"
	area := record.OutputPath(p.w, "planning-artifacts")
	p.put(p.stories()+"/story-2-login.md", self)
	res := p.want("no waiver", 1, "", "CHECK 6: FAIL")
	if f := res.Findings[0]; f.Path != closeMandRel(p.w, p.stories())+"/story-2-login.md" || f.Line != 2 {
		t.Errorf("the finding is %v", f)
	}
	p.put(p.pending(), "## [Story 7-20]\nHARD_BLOCK\n")
	p.want("a longer id's waiver", 1, "", "CHECK 6: FAIL")
	p.put(p.pending(), "## [Story 7-2]\nHARD_BLOCK\n")
	p.want("waived", 0, "", "2 story file(s) verified")
	for _, bad := range []string{"\x00", "\xff"} {
		p.put(p.pending(), "x"+bad+"\n## [Story 7-2]\nHARD_BLOCK\n")
		p.want("a waiver in a file that is not text", 2, "", "CHECK 6: FAIL")
	}
	p.put(p.pending(), "## [Story 7-2\u2014 login]\nHARD_BLOCK\n")
	p.want("a dash outside ASCII straight after the id", 1, "", "CHECK 6: FAIL")

	p.drop(p.stories())
	p.want("no story", 0, "6", "CHECK 6: SKIP")
	p.put(p.stories()+"/.story-1.md", self)
	p.put(p.stories()+"/notes.txt", self)
	p.put(area+"/s6/stories/story-1.md", self)
	p.put(area+"/story-1.md", self)
	p.put(area+"/other/story-1.md", self)
	p.want("another sprint's stories, and files that are none", 0, "6", "CHECK 6: SKIP")
	p.put(area+"/stories/story-S7-1.md", "x\n")
	p.want("the flat layout", 1, "", "CHECK 6: FAIL — 0 of 1 story file(s)")
	p.drop(area)
	p.want("no planning directory", 0, "6", "CHECK 6: SKIP")
}

func TestCloseMandatoryRulesTrunk(t *testing.T) {
	basetest.Beside(t)
	p := closeMandNewToChange(t, basetest.BetweenRuns)
	head := p.git(p.w.Root, "rev-parse", "HEAD")
	remote := p.git(p.w.Root, "remote", "get-url", "origin")
	local := "refs/remotes/origin/main"
	p.want("level", 0, "", "CHECK 7: PASS — HEAD contains origin/main (origin/main refreshed)")

	// The remote moves on; this checkout has not heard of it.
	ahead := p.git(p.w.Root, "commit-tree", "-p", head, "-m", "a", "HEAD^{tree}")
	p.git(p.w.Root, "push", "-q", remote, ahead+":refs/heads/main")
	p.git(p.w.Root, "update-ref", local, head) // a push to the same address moves it
	if got := p.git(p.w.Root, "rev-parse", local); got != head {
		t.Fatalf("the local ref is not stale: %s", got)
	}
	p.want("the remote is ahead", 1, "", "CHECK 7: FAIL — HEAD is 1 commit(s) behind origin/main (origin/main refreshed)")

	// The same with a remote whose own fetch lines leave the trunk's name alone.
	p.git(p.w.Root, "update-ref", local, head)
	p.git(p.w.Root, "remote", "set-branches", "origin", "other")
	p.want("the fetch lines name another branch", 1, "", "CHECK 7: FAIL — HEAD is 1 commit(s) behind")

	// The network is down.
	p.git(p.w.Root, "remote", "set-url", "origin", filepath.Join(t.TempDir(), "gone"))
	p.want("unreachable, behind", 1, "", "origin/main NOT refreshed")
	p.git(p.w.Root, "update-ref", local, head)
	p.want("unreachable, level", 0, "", "CHECK 7: PASS — HEAD contains origin/main (origin/main NOT refreshed")
	p.git(p.w.Root, "update-ref", "-d", local)
	p.want("unreachable, no ref", 0, "7", "CHECK 7: SKIP (no origin/main ref")
	p.git(p.w.Root, "remote", "remove", "origin")
	p.want("no remote", 0, "7", "no remote named origin")
	p.git(p.w.Root, "update-ref", local, ahead)
	p.want("no remote, behind", 1, "", "CHECK 7: FAIL")
}

func TestCloseMandatoryRulesTrunkName(t *testing.T) {
	basetest.Beside(t)
	p := closeMandNewToChange(t, basetest.BetweenRuns)
	p.c.SetEnv("AI_DLC_TRUNK", "develop")
	p.want("the remote has no such branch", 0, "7", "CHECK 7: SKIP (no origin/develop ref")
	ahead := p.git(p.w.Root, "commit-tree", "-p", "HEAD", "-m", "a", "HEAD^{tree}")
	p.git(p.w.Root, "push", "-q", p.git(p.w.Root, "remote", "get-url", "origin"), ahead+":refs/heads/develop")
	p.want("behind the named trunk", 1, "", "behind origin/develop (origin/develop refreshed)")
}

// What the fetch is started with: no password is ever asked for, and it is bounded.
func TestCloseMandatoryRulesFetch(t *testing.T) {
	basetest.Beside(t)
	p := closeMandNew(t)
	var seen []base.Cmd
	run := p.w.Run
	p.w.Run = func(c base.Cmd) base.Out {
		if strings.Contains(strings.Join(c.Argv, " "), " fetch ") {
			seen = append(seen, c)
			return base.Out{Err: base.ErrTimeout}
		}
		return run(c)
	}
	p.want("the fetch hangs", 0, "", "CHECK 7: PASS — HEAD contains origin/main (origin/main NOT refreshed")
	if len(seen) != 1 {
		t.Fatalf("%d fetches", len(seen))
	}
	c := seen[0]
	if c.Timeout <= 0 || c.Dir != p.w.Root || !reflect.DeepEqual(c.Env, []string{"GIT_TERMINAL_PROMPT=0"}) || !reflect.DeepEqual(c.Unset, closeGitUnset) {
		t.Errorf("the fetch is %+v", c)
	}
}

// What the project's own check is started with: the root, one argument, nothing to read, and none of the
// names a git hook exports.
func TestCloseMandatoryRulesPrereqStart(t *testing.T) {
	basetest.Beside(t)
	p := closeMandNew(t)
	var seen []base.Cmd
	run := p.w.Run
	p.w.Run = func(c base.Cmd) base.Out {
		if c.Argv[0] == p.prereq() {
			seen = append(seen, c)
		}
		return run(c)
	}
	p.want("started once", 0, "", "CHECK 4: PASS")
	if len(seen) != 1 {
		t.Fatalf("%d starts", len(seen))
	}
	c := seen[0]
	if !reflect.DeepEqual(c.Unset, base.GitVars()) || c.Dir != p.w.Root || !reflect.DeepEqual(c.Argv[1:], []string{"7"}) || len(c.Stdin) != 0 || c.Group != base.GroupSharedINT {
		t.Errorf("it is started with %+v", c)
	}
}

func TestCloseMandatoryRulesLinkedWorktree(t *testing.T) {
	basetest.Beside(t)
	w, c, places := closeMandLinked.Copy(t)
	first, err := os.ReadFile(places[closeMandFirst])
	if err != nil {
		t.Fatal(err)
	}
	p := closeMandOver(t, w, c, string(first))
	linked := places[linkedName]
	main := p.w
	p.w = closeWorldAt(p.w, linked)
	p.setPrereq("#!/bin/sh\n[ \"$(pwd -P)\" = \"$(cd '"+linked+"' && pwd -P)\" ]\n", 0o755)
	p.want("linked", 0, "", "all 8 checks passed")

	// Each tree is judged on its own files.
	p.put(record.SnapshotPath(p.w), strings.ReplaceAll(closeMandAtRetro, "retro.md", "deploy-validate.md"))
	p.want("linked, its own snapshot", 1, "", "CHECK 8: FAIL")
	p.w = main
	p.want("the main tree", 0, "", "CHECK 8: PASS")
}

// The checks write nothing in the project's tree.
func TestCloseMandatoryRulesWritesNothing(t *testing.T) {
	basetest.Beside(t)
	p := closeMandNewToChange(t, basetest.OnlyThisTest)
	p.commit()
	p.want("clean", 0, "", "PASS")
	if got := p.git(p.w.Root, "status", "--porcelain", "--ignored"); got != "" {
		t.Errorf("the tree changed: %s", got)
	}
}
