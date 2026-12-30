package state

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// sessionTestSnapshot passes every check on the day basetest's clock starts.
func sessionTestSnapshot(position, activity string) string {
	return "# Pipeline Snapshot\n\n## Pipeline Position\n" + position + "\n## Sprint Context\n- sprint_id: 7\n\n## Recent Activity\n" + activity +
		"\n## Open Items\n\n## Locked Decisions\n\n## Context Reminders\n"
}

const (
	sessionTestStepLine = "- current_step" + "_file: implementation.md\n"
	sessionTestGateLine = "- last_gate_passed: gate 2 (2030-01-01T00:00:00Z)\n"
)

// The states of the preflight: a project on the branch work/seven with two step files and the shipped schemas, none of them committed.
var (
	sessionTestSeven          = basetest.Prepare(sessionTestOnSeven)
	sessionTestSevenInstalled = basetest.Prepare(sessionTestOnSeven, basetest.Installed())
)

func sessionTestOnSeven(m *basetest.Making) error {
	dir, schema := "core/skills/ai-dlc/steps/", "core/schemas/"
	if m.World.Layout == base.Installed {
		dir, schema = ".claude/skills/ai-dlc/steps/", ".claude/schemas/"
	}
	files := map[string]string{dir + "implementation.md": "x\n", dir + sessionStranded: "x\n"}
	names, err := os.ReadDir("../../../../schemas")
	if err != nil || len(names) == 0 {
		return fmt.Errorf("no schema to copy: %w", err)
	}
	for _, n := range names {
		if data, err := os.ReadFile("../../../../schemas/" + n.Name()); err == nil {
			files[schema+n.Name()] = string(data)
		}
	}
	return errors.Join(sessionTestFirst(m), sessionTestFiles(m.World, files), sessionTestGits(m.World, []string{"checkout", "-q", "-B", "work/seven"}))
}

func sessionTestPreflight(t *testing.T, made *basetest.Prepared, opts ...basetest.Option) (base.World, *basetest.Control) {
	t.Helper()
	sessionTestNoBudget(t)
	return sessionTestCopy(t, made, opts...)
}

// sessionTestNoBudget puts a budget rule that finds nothing in the place of the real one.
func sessionTestNoBudget(t *testing.T) {
	t.Helper()
	basetest.Alone(t)
	kept := sessionArtifactBudget
	sessionArtifactBudget = func(base.World, string) base.Result { return base.Result{} }
	t.Cleanup(func() { sessionArtifactBudget = kept })
}

func TestSessionPreflight(t *testing.T) {
	dist, distOut := sessionTestPreflight(t, sessionTestSeven)
	inst, instOut := sessionTestPreflight(t, sessionTestSevenInstalled)
	ok := sessionTestSnapshot(sessionTestStepLine+"- branch: work/seven\n"+sessionTestGateLine, "")
	for _, w := range []base.World{dist, inst} {
		syncTestPut(t, w, record.OutputName+"/"+record.SnapshotName, ok)
	}
	// The files are compared in every row. What git holds is compared once, over all rows: no row writes there.
	distGit, instGit := sessionTestGitState(t, dist), sessionTestGitState(t, inst)
	sub := func(old, new string) string {
		if !strings.Contains(ok, old) {
			t.Fatalf("%q is not in the snapshot", old)
		}
		return strings.Replace(ok, old, new, 1)
	}
	for name, c := range map[string]struct {
		text  string
		exit  int
		check string
		says  string
	}{
		"passes":                         {ok, 0, "", "PREFLIGHT OK checks 1,3,4,5,6,7 passed"},
		"empty":                          {"", 1, "3", "Pipeline Position, Sprint Context, Recent Activity, Open Items, Locked Decisions, Context Reminders"},
		"a section gone":                 {sub("## Open Items", "## Items"), 1, "3", "missing section(s): Open Items | replies: archive, edit, abort"},
		"a heading at level six":         {sub("## Open Items", "###### open ITEMS (3)"), 0, "", ""},
		"a decorated heading":            {sub("## Open Items", "# **`Open Items`**"), 0, "", ""},
		"a heading behind a tab":         {sub("## Open Items", "##\tOpen Items"), 0, "", ""},
		"a heading at level seven":       {sub("## Open Items", "####### Open Items"), 1, "3", "Open Items"},
		"a heading, wide space":          {sub("## Open Items", "##\u00a0Open Items"), 1, "3", "Open Items"},
		"a heading, long s":              {sub("## Open Items", "## Open Item\u017f"), 1, "3", "Open Items"},
		"no step file":                   {sub(sessionTestStepLine, ""), 1, "4", "references no step file"},
		"a step file that is not one":    {sub("implementation.md", "gone.md"), 1, "4", "gone.md does not exist"},
		"two step files":                 {sub(sessionTestStepLine, sessionTestStepLine+"- current step"+" file: retro.md\n"), 1, "4", "two different step files"},
		"a phase beside the step":        {sub(sessionTestStepLine, sessionTestStepLine+"- current_phase: build\n"), 0, "", ""},
		"not UTF-8":                      {ok + "\xff\n", 2, "", ""},
		"a NUL":                          {ok + "\x00\n", 2, "", ""},
		"another branch":                 {sub("work/seven", "work/eight"), 1, "5", "replies: switch (git checkout work/eight and resume)"},
		"only a branch line, wide space": {sub("- branch", "-\u00a0branch"), 1, "5", "reads differently under two locales"},
		"a branch in another case":       {sub("work/seven", "work/Seven"), 1, "5", ""},
		"a branch behind a wide space":   {sub("- branch: work/seven", "- branch:\u00a0work/seven"), 1, "5", ""},
		"no branch":                      {sub("- branch: work/seven\n", ""), 0, "", "PREFLIGHT INFO check 5"},
		"seven days":                     {sub("2030-01-01", "2029-12-26"), 0, "", ""},
		"eight days":                     {sub("2030-01-01", "2029-12-25"), 1, "6", "8 days ago"},
		"no gate":                        {sub(sessionTestGateLine, ""), 0, "", "PREFLIGHT INFO check 6"},
		"a gate that is no date":         {sub("2030-01-01", "2030-13-01"), 2, "", ""},
		"the first gate line decides":    {sub(sessionTestGateLine, sessionTestGateLine+"- last_gate_passed: (2001-01-01)\n"), 0, "", ""},
	} {
		for _, at := range []struct {
			w   base.World
			out *basetest.Control
		}{{dist, distOut}, {inst, instOut}} {
			w := at.w
			from, fromErr := len(at.out.Stdout()), len(at.out.Stderr())
			syncTestPut(t, w, record.OutputName+"/"+record.SnapshotName, c.text)
			before := syncTestTree(t, w, ".")
			r := SessionPreflight(w, nil)
			out, errs := at.out.Stdout()[from:], at.out.Stderr()[fromErr:]
			if r.Exit != c.exit || r.Values[sessionCheck] != c.check {
				t.Errorf("%s: %+v\n%s%s", name, r, out, errs)
			}
			sessionTestHas(t, name, out, c.says)
			if r.Exit == 1 {
				if l := strings.Split(strings.TrimSuffix(out, "\n"), "\n"); !strings.HasPrefix(l[len(l)-1], "PREFLIGHT FAIL check "+c.check+" ") || strings.Count(out, "FAIL") != 1 {
					t.Errorf("%s: %q", name, out)
				}
			}
			if (r.Exit == 0) != strings.Contains(out, "PREFLIGHT OK") {
				t.Errorf("%s: exit %d with %q", name, r.Exit, out)
			}
			if syncTestTree(t, w, ".") != before {
				t.Errorf("%s: it wrote something", name)
			}
		}
	}
	sessionTestSame(t, "git, the distribution", distGit, sessionTestGitState(t, dist))
	sessionTestSame(t, "git, installed", instGit, sessionTestGitState(t, inst))
}

// Check 7 needs both halves: the last step, and a sprint that is closed. The sprint is closed when package record
// reads its status as done, or when the first status line of the bytes says so.
func TestSessionPreflightStranded(t *testing.T) {
	w, out := sessionTestPreflight(t, sessionTestSeven)
	at := record.OutputName + "/implementation-artifacts/sprint-status.yaml"
	for name, c := range map[string]struct {
		step, state string
		exit        int
	}{
		"both":                   {sessionStranded, "done", 1},
		"another case on disk":   {"Deploy-Validate.md", "done", 1},
		"the sprint is open":     {sessionStranded, "in_progress", 0},
		"another step":           {"implementation.md", "done", 0},
		"no status file":         {sessionStranded, "", 0},
		"a done with a comment":  {sessionStranded, "\"done\" # closed", 1},
		"spaces in the quotes":   {sessionStranded, "\" done \"", 1},
		"a space in the word":    {sessionStranded, "do ne", 1},
		"a comment that touches": {sessionStranded, "done# closed", 1},
		"another word":           {sessionStranded, "done_with # done", 0},
		"quotes inside the word": {sessionStranded, "'do'ne", 1},
		"empty quotes before":    {sessionStranded, "\"\"done", 1},
		"a carriage return":      {sessionStranded, "\rdone", 1},
		"a wide space":           {sessionStranded, "done\u00a0# closed", 1},
		"a wider space":          {sessionStranded, "\u3000done", 1},
		"the first line decides": {sessionStranded, "open\nstatus: done", 0},
		"done, then another":     {sessionStranded, "done\nstatus: open", 1},
		"a NUL":                  {sessionStranded, "\x00done", 2},
		"not UTF-8":              {sessionStranded, "open\nx: \xff", 2},
		"a NUL, another step":    {"implementation.md", "\x00done", 0},
		"the largest number":     {sessionStranded, "done", 1},
		"a number too large":     {sessionStranded, "open", 2},

		"an empty line above":          {sessionStranded, "\nstatus: done", 1},
		"an empty line above, open":    {sessionStranded, "\nstatus: open", 0},
		"two words above":              {sessionStranded, "in progress\nstatus: done", 1},
		"two words above, open":        {sessionStranded, "in progress\nstatus: open", 0},
		"a lone carriage return":       {sessionStranded, "sprint: 7\nname: x\rstatus: done\n", 1},
		"a lone carriage return, open": {sessionStranded, "sprint: 7\nname: x\rstatus: open\n", 0},
		"one behind the word":          {sessionStranded, "done\rname: x", 1},
		"one behind the word, open":    {sessionStranded, "open\rname: x", 0},
	} {
		syncTestPut(t, w, record.OutputName+"/"+record.SnapshotName, sessionTestSnapshot("- current_step"+"_file: "+c.step+"\n"+sessionTestGateLine, ""))
		number := "7"
		switch name {
		case "the largest number":
			number = "9223372036854775806"
		case "a number too large":
			number = "9223372036854775807"
		}
		text := "sprint: " + number + "\n" + "status" + ": " + c.state + "\n"
		if strings.HasPrefix(c.state, "sprint:") { // the whole file
			text = c.state
		}
		if c.state != "" {
			syncTestPut(t, w, at, text)
		} else if err := os.RemoveAll(w.Root + "/" + at); err != nil {
			t.Fatal(err)
		}
		want := ""
		if c.exit == 1 {
			want = "7"
		}
		if name == "another case on disk" && !syncTestExists(w, "core/skills/ai-dlc/steps/Deploy-Validate.md") {
			want = "4" // a volume that tells letter case apart holds no such step
		}
		if r := SessionPreflight(w, nil); r.Exit != c.exit || r.Values[sessionCheck] != want {
			t.Errorf("%s: %+v %s%s", name, r, out.Stdout(), out.Stderr())
		}
	}
}

func TestSessionPreflightBudget(t *testing.T) {
	w, c := sessionTestPreflight(t, sessionTestSeven)
	syncTestPut(t, w, record.OutputName+"/"+record.SnapshotName, "")
	sessionArtifactBudget = func(w base.World, only string) base.Result {
		if only != record.SnapshotName {
			t.Errorf("asked for %q", only)
		}
		w.Stderr.Write([]byte("SKIP other\ntrim it so\n\nb\nc\nd\n"))
		return base.Result{Exit: 1, Findings: []base.Finding{{Rule: "budget", Path: "p", Line: 1, Text: "too long"}}}
	}
	r := SessionPreflight(w, nil)
	if r.Exit != 1 || r.Values[sessionCheck] != "1" {
		t.Errorf("%+v", r)
	}
	if want := "PREFLIGHT FAIL check 1 snapshot-budget: the artifact budget rule refuses: budget: p:1: too long trim it so b c | replies: apply the trim remedy"; !strings.HasPrefix(c.Stdout(), want) {
		t.Errorf("%q", c.Stdout())
	}
	sessionArtifactBudget = func(w base.World, _ string) base.Result { return base.Refuse(w, "no limits file") }
	before := c.Stdout()
	if r := SessionPreflight(w, nil); r.Exit != 2 || c.Stdout() != before || !strings.Contains(c.Stderr(), "no limits file") {
		t.Errorf("a budget rule that cannot run: %+v %q", r, c.Stderr())
	}
}

func TestSessionPreflightArguments(t *testing.T) {
	sessionTestNoBudget(t)
	w, c := sessionTestWorldToChange(t, sessionTestSeven, basetest.BetweenRuns, basetest.In("deep"))
	syncTestPut(t, w, record.OutputName+"/"+record.SnapshotName, sessionTestSnapshot(sessionTestStepLine+"- branch: work/seven\n"+sessionTestGateLine, ""))
	for _, c := range []struct {
		args []string
		exit int
	}{
		{nil, 0}, {[]string{"--root", ".."}, 0}, {[]string{"--root", w.Root}, 0}, {[]string{"--today", "2030-01-08"}, 0},
		{[]string{"--today", "2030-01-09"}, 1}, {[]string{"--today", "tomorrow"}, 2}, {[]string{"--today", "2030-01-08x"}, 2},
		{[]string{"--root", "."}, 2}, {[]string{"--root", "gone"}, 2}, {[]string{"--root"}, 2}, {[]string{"--root", ""}, 2},
		{[]string{"x"}, 2}, {[]string{"--other", "x"}, 2},
	} {
		if r := SessionPreflight(w, c.args); r.Exit != c.exit {
			t.Errorf("%v: %+v", c.args, r)
		}
	}
	sessionTestGit(t, w, "checkout", "-q", "--detach")
	if r := SessionPreflight(w, nil); r.Exit != 1 || !strings.Contains(c.Stdout(), "the current branch is <detached>") {
		t.Errorf("detached: %+v", r)
	}
	snapshot := record.SnapshotPath(w)
	if err := os.Remove(snapshot); err != nil {
		t.Fatal(err)
	}
	if r := SessionPreflight(w, nil); r.Exit != 2 {
		t.Errorf("no snapshot: %+v", r)
	}
	if err := os.Mkdir(snapshot, 0o755); err != nil {
		t.Fatal(err)
	}
	if r := SessionPreflight(w, nil); r.Exit != 2 {
		t.Errorf("a directory in its place: %+v", r)
	}
}
