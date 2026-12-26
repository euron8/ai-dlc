package state

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// strategyPut writes files under the World's root, each name with its text.
func strategyPut(t *testing.T, w base.World, files map[string]string) {
	t.Helper()
	for name, text := range files {
		p := filepath.Join(w.Root, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func strategyGet(t *testing.T, w base.World, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(w.Root, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// strategyProgram runs the program on a World of its own streams and answers with its exit and what it printed.
func strategyProgram(w base.World, args ...string) (exit int, out, errs string) {
	var o, e bytes.Buffer
	w.Stdout, w.Stderr = &o, &e
	exit = base.RunProgram(w, "ai-dlc", args)
	return exit, o.String(), e.String()
}

func strategyValues(w base.World, run strategyCall, args ...string) base.Result {
	w.Stdout, w.Stderr = &bytes.Buffer{}, &bytes.Buffer{}
	return run(w, args)
}

// strategyBase is a story with one criterion and an empty strategy section.
func strategyBase(id string) string {
	return string(strategyDoc(id, strategyHead+"\n"+strategyOneAC))
}

// strategySwap puts stand-ins behind the rules the self-check runs, until the test ends. seen gets every call.
func strategySwap(t *testing.T, seen *[]string, answer map[string]base.Result) {
	t.Helper()
	for name, at := range map[string]*strategyCall{
		"converge": &strategyConverge, "join": &strategySpecJoin, "anchor": &strategyLockedAnchor, "falsify": &strategyFalsify,
	} {
		old := *at
		t.Cleanup(func() { *at = old })
		*at = func(w base.World, args []string) base.Result {
			if seen != nil {
				*seen = append(*seen, name+" "+strings.Join(args, " "))
			}
			r := answer[name]
			if r.Exit != 0 {
				for _, l := range []string{"one", "two", "three", "four", "five", "six", "seven"} {
					w.Stdout.Write([]byte(name + " says " + l + "\n"))
				}
			}
			return r
		}
	}
}

func TestStrategyRowsVerb(t *testing.T) {
	for _, opt := range [][]basetest.Option{{basetest.In("sub dir")}, {basetest.In("sub dir"), basetest.Installed()}} {
		w, _ := basetest.World(t, opt...)
		strategyPut(t, w, map[string]string{
			"sub dir/my stories/b.md": strategyBase("S9-1.2"), "sub dir/my stories/a.md": strategyBase("S9-1.10"),
			"sub dir/my stories/notes.md": "# Notes\n", "sub dir/my stories/.c.md": strategyBase("S9-1.1"),
			"sub dir/my stories/d.txt": strategyBase("S9-1.1"), "sub dir/my stories/e.md/f.md": strategyBase("S9-1.1"),
		})
		exit, out, errs := strategyProgram(w, "strategy", "rows", "--sprint", "9", "--stories-dir", "my stories", "--letters", "S9-7.7:AC1=2")
		if exit != 0 || out != "| ST9-1.2-AC1 | - | S9-1.2 |\n| ST9-1.10-AC1 | - | S9-1.10 |\n" {
			t.Errorf("exit %d\n%s", exit, out)
		}
		if errs != "strategy rows: --letters S9-7.7:AC1: no story has this criterion; not used\n" {
			t.Errorf("on standard error: %q", errs)
		}
		// One refused story: every refusal and no row.
		strategyPut(t, w, map[string]string{"sub dir/my stories/z.md": string(strategyDoc("S9-3.1", "x\n")), "sub dir/my stories/y.md": string(strategyDoc("S9-3.2", "x\n"))})
		exit, out, _ = strategyProgram(w, "strategy", "rows", "--sprint", "9", "--stories-dir", "my stories")
		if exit != 1 || strings.Count(out, "\n") != 2 || strings.Count(out, "strategy: my stories/") != 2 || strings.Contains(out, "| ST9") {
			t.Errorf("exit %d\n%s", exit, out)
		}
		r := strategyValues(w, StrategyRows, "--sprint", "9", "--stories-dir", "my stories")
		if want := map[string]string{"outcome": "refused", "refused": "my stories/z.md\nmy stories/y.md"}; !reflect.DeepEqual(r.Values, want) {
			t.Errorf("%q", r.Values)
		}
	}
}

// What every row verb answers when it has no stories to work on.
func TestStrategyRowVerbsRefuse(t *testing.T) {
	w, _ := basetest.World(t)
	strategyPut(t, w, map[string]string{"none/notes.md": "x\n", "s/a.md": strategyBase("S9-1.1"), "file": "x\n", "d.md": "x\n",
		"open/a.md": strategyBase("S9-1.1") + "```\n", "bad/a.md": strategyBase("S9")})
	if err := os.Mkdir(filepath.Join(w.Root, "gone"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("nowhere", filepath.Join(w.Root, "gone", "a.md")); err != nil {
		t.Fatal(err)
	}
	for verb, run := range map[string]strategyCall{StrategyRowsVerb: StrategyRows, StrategyBindVerb: StrategyBind, StrategyCheckVerb: StrategyCheck} {
		for _, k := range []struct {
			args    string
			exit    int
			outcome string
		}{
			{"--sprint 9 --stories-dir none", 1, "no-story"},
			{"--sprint 9 --stories-dir open", 1, "refused"},
			{"--sprint 9 --stories-dir bad", 1, "refused"},
			{"--sprint 9 --stories-dir missing", 2, ""},
			{"--sprint 9 --stories-dir file", 2, ""},
			{"--sprint 9 --stories-dir gone", 2, ""},
			{"--sprint 9", 2, ""},
			{"--stories-dir s", 2, ""},
			{"--sprint x --stories-dir s", 2, ""},
			{"--sprint \u0669 --stories-dir s", 2, ""},
			{"--sprint 9 --sprint 9 --stories-dir s", 2, ""},
			{"--sprint 9 --stories-dir s --letters S9-1.1:AC1", 2, ""},
			{"--sprint 9 --stories-dir s --letters", 2, ""},
			{"--sprint 9 --stories-dir s --rows x", 2, ""},
		} {
			args := strings.Fields(k.args)
			if verb == StrategyCheckVerb {
				args = append([]string{"--strategy", "d.md"}, args...)
			}
			r := strategyValues(w, run, args...)
			if r.Exit != k.exit || r.Values["outcome"] != k.outcome || (len(r.Findings) > 0) != (k.exit == 1) {
				t.Errorf("%s %s: %+v, want exit %d %q", verb, k.args, r, k.exit, k.outcome)
			}
		}
	}
	if got := strategyGet(t, w, "s/a.md"); got != strategyBase("S9-1.1") {
		t.Errorf("a refused bind wrote\n%s", got)
	}
}

// A directory or a story that is there and cannot be read is no empty one.
func TestStrategyUnreadable(t *testing.T) {
	w, _ := basetest.World(t)
	strategyPut(t, w, map[string]string{"s/a.md": strategyBase("S9-1.1"), "s/b.md": strategyBase("S9-1.2"), "d.md": "x\n"})
	for _, name := range []string{"s", "s/b.md", "d.md"} {
		w := w
		w.FS = strategyNoRead{w.FS, name}
		for verb, run := range map[string]strategyCall{StrategyRowsVerb: StrategyRows, StrategyCheckVerb: StrategyCheck, StrategySelfCheckVerb: StrategySelfCheck} {
			args := []string{"--sprint", "9", "--stories-dir", "s"}
			if verb == StrategyCheckVerb {
				args = append(args, "--strategy", "d.md")
			} else if name == "d.md" {
				continue
			}
			if r := strategyValues(w, run, args...); r.Exit != 2 {
				t.Errorf("%s with %s unreadable: %+v", verb, name, r)
			}
		}
	}
	w.FS = strategyNoRead{w.FS, "s/a.md"}
	if r := strategyValues(w, StrategyHandoffCheck, "--story", "s/a.md"); r.Exit != 2 {
		t.Errorf("handoff-check: %+v", r)
	}
}

// strategyNoRead is a file system in which one name cannot be read or listed.
type strategyNoRead struct {
	base.FS
	name string
}

var errStrategy = errors.New("no permission")

func (f strategyNoRead) ReadFile(p string) ([]byte, error) {
	if p == f.name {
		return nil, errStrategy
	}
	return f.FS.ReadFile(p)
}

func (f strategyNoRead) ReadDir(p string) ([]string, error) {
	if p == f.name {
		return nil, errStrategy
	}
	return f.FS.ReadDir(p)
}

func TestStrategyBindVerb(t *testing.T) {
	w, _ := basetest.World(t, basetest.In("here"))
	filled := string(strategyDoc("S9-1.2", strategyHead+strategyHeader+"| ST9-1.2-AC1 | - | test | x |\n\n"+strategyOneAC))
	none := string(strategyDoc("S9-1.3", strategyOneAC))
	strategyPut(t, w, map[string]string{
		"here/my stories/a.md": strategyBase("S9-1.1"), "here/my stories/b.md": filled, "here/my stories/c.md": none,
		"elsewhere/d.md": strategyBase("S9-1.4"), "here/my stories/e.md": strategyBase("S9-1.5"),
	})
	dir := filepath.Join(w.Root, "here", "my stories")
	if err := os.Symlink("../../elsewhere/d.md", filepath.Join(dir, "d.md")); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(dir, "a.md"), 0o640); err != nil {
		t.Fatal(err)
	}
	args := []string{"--sprint", "9", "--stories-dir", "my stories", "--letters", "S9-1.5:AC1=2"}
	for pass := 1; pass <= 2; pass++ {
		r := strategyValues(w, StrategyBind, args...)
		if want := map[string]string{"outcome": "refused", "refused": "my stories/b.md\nmy stories/c.md"}; r.Exit != 1 || !reflect.DeepEqual(r.Values, want) {
			t.Fatalf("pass %d: %+v", pass, r)
		}
		for name, want := range map[string]string{
			"here/my stories/a.md": "| ST9-1.1-AC1 | - |  |  |\n", "elsewhere/d.md": "| ST9-1.4-AC1 | - |  |  |\n",
			"here/my stories/e.md": "| ST9-1.5-AC1 | a |  |  |\n| ST9-1.5-AC1 | b |  |  |\n",
		} {
			got := strategyGet(t, w, name)
			if strings.Count(got, base.EraToken+"\n\n"+strategyHeader+want+"\n## Acceptance") != 1 {
				t.Errorf("pass %d: %s:\n%s", pass, name, got)
			}
		}
	}
	if strategyGet(t, w, "here/my stories/b.md") != filled || strategyGet(t, w, "here/my stories/c.md") != none {
		t.Error("a refused story changed")
	}
	if in, err := os.Stat(filepath.Join(dir, "a.md")); err != nil || in.Mode().Perm() != 0o640 {
		t.Errorf("mode: %v %v", in, err)
	}
	if in, err := os.Lstat(filepath.Join(dir, "d.md")); err != nil || in.Mode()&os.ModeSymlink == 0 {
		t.Errorf("the link: %v %v", in, err)
	}
	if left, _ := filepath.Glob(filepath.Join(w.Root, "*", "*", ".*")); len(left) > 0 {
		t.Errorf("left behind: %v", left)
	}
}

// Nothing is written when a story cannot be read as one, when one cannot be written, or a second time.
func TestStrategyBindWritesNothing(t *testing.T) {
	w, _ := basetest.World(t)
	good := strategyBase("S9-1.1")
	wrote := 0
	w.FS = strategyCountWrites{w.FS, &wrote}
	for _, k := range []struct {
		name, other string
		mode        os.FileMode
		exit        int
	}{
		{"no criteria", string(strategyDoc("S9-1.2", strategyHead)), 0o644, 1},
		{"the same id", good, 0o644, 1},
		{"a fence never closed", strategyBase("S9-1.2") + "```\n", 0o644, 1},
		{"read-only", strategyBase("S9-1.2"), 0o444, 2},
	} {
		strategyPut(t, w, map[string]string{"s/a.md": good, "s/b.md": k.other})
		b := filepath.Join(w.Root, "s", "b.md")
		if err := os.Chmod(b, k.mode); err != nil {
			t.Fatal(err)
		}
		if r := strategyValues(w, StrategyBind, "--sprint", "9", "--stories-dir", "s"); r.Exit != k.exit || wrote != 0 {
			t.Errorf("%s: %+v, %d write(s)", k.name, r, wrote)
		}
		if err := os.Remove(b); err != nil {
			t.Fatal(err)
		}
	}
	for _, want := range []int{1, 1} {
		if r := strategyValues(w, StrategyBind, "--sprint", "9", "--stories-dir", "s"); r.Exit != 0 || wrote != want {
			t.Errorf("%+v, %d write(s), want %d", r, wrote, want)
		}
	}
}

type strategyCountWrites struct {
	base.FS
	n *int
}

func (f strategyCountWrites) WriteFile(p string, data []byte, mode uint32) error {
	*f.n++
	return f.FS.WriteFile(p, data, mode)
}

func TestStrategyCheckVerb(t *testing.T) {
	w, _ := basetest.World(t)
	const row = "| ST9-1.1-AC1 | - | S9-1.1 |\n"
	strategyPut(t, w, map[string]string{
		"s/a.md": strategyBase("S9-1.1"), "same.md": "x\n" + row, "other.md": row + "| ST9-1.1-AC2 | - | S9-1.1 |\n", "old.md": "x\n", "open.md": row + "```\n",
		// Past authoring in one story, and no criteria in the other.
		"filled/a.md": string(strategyDoc("S9-1.1", strategyHead+strategyHeader+"| x | - | test |  |\n")), "filled/b.md": string(strategyDoc("S9-1.2", "x\n")),
		"bad/b.md":     string(strategyDoc("S9-1.2", "x\n")),
		"both/a.md":    string(strategyDoc("S9-1.1", strategyHead+strategyHeader+"| x | - | test |  |\n")),
		"both/open.md": strategyBase("S9-1.2") + "~~~\n",
	})
	for _, k := range []struct {
		dir, doc string
		exit     int
		outcome  string
		has      string
	}{
		{"s", "same.md", 0, "match", "ok -- 1 mapping row(s) in same.md"},
		{"s", "old.md", 0, "pending", "PENDING -- old.md"},
		{"s", "other.md", 1, "different", "DIFFERENT"},
		{"s", "open.md", 1, "refused", "a fence opened at line 2"},
		{"s", "missing.md", 2, "", ""},
		{"s", "s", 2, "", ""},
		{"filled", "missing.md", 0, "pending", "PENDING -- a story's strategy table"},
		{"bad", "missing.md", 1, "refused", "no Acceptance Criteria"},
		{"both", "same.md", 1, "refused", "a fence opened"},
	} {
		args := []string{"--sprint", "9", "--stories-dir", k.dir, "--strategy", k.doc}
		if r := strategyValues(w, StrategyCheck, args...); r.Exit != k.exit || r.Values["outcome"] != k.outcome || (k.outcome == "match") != (r.Values["rows"] == "1") {
			t.Errorf("%s %s: %+v", k.dir, k.doc, r)
		}
		exit, out, _ := strategyProgram(w, append([]string{"strategy", "check"}, args...)...)
		if exit != k.exit || !strings.Contains(out, k.has) {
			t.Errorf("%s %s: exit %d\n%s", k.dir, k.doc, exit, out)
		}
	}
}

// strategySprint writes the status file of sprint 9 with its one story, the story, and the schema.
func strategySprint(t *testing.T, w base.World, status string) {
	t.Helper()
	strategyShipped(t, w, "core/schemas/sprint-"+"status.json")
	strategyPut(t, w, map[string]string{
		record.SprintViewPath("", record.SprintImplementation): "sprint: 9\nstories:\n  S9-1.1:\n    title: a\n    status: " + status + "\n    file: st/a.md\n",
		"st/a.md": "---\nid: S9-1.1\ntitle: a\nstatus: ready\n---\n\n" + strategyHead + "\n" + strategyOneAC,
	})
}

func strategyLast(out string) string {
	lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
	return lines[len(lines)-1]
}

func TestStrategySelfCheckVerb(t *testing.T) {
	w, _ := basetest.World(t)
	strategySprint(t, w, "ready")
	strategyPut(t, w, map[string]string{"rev/st-p1.md": "x\n", "empty/x.txt": "x\n", "bad/a.md": "x\n```\n"})
	exit1, exit2 := base.Result{Exit: 1, Findings: []base.Finding{{Rule: "r", Path: "p", Text: "why"}}}, base.Result{Exit: 2}
	skip := base.Result{Status: "SKIP", Reason: "empty"}
	all := "--spec sp --prd prd --spine sn --spine-lint sl --locked-requirements lr --series rev/st --transcript-dir td --transcript tf"
	for _, k := range []struct {
		name, args string
		answer     map[string]base.Result
		exit       int
		last, has  string
	}{
		{"every check passes", all, nil, 0, "PASS (6 checks)", "  SKIP pre-era  kind-vocabulary (1 story"},
		{"no spec", "--series rev/st", nil, 1, "INCOMPLETE -- not run: spec-join", "  SKIPPED spec-join (--spec and --prd not given)"},
		{"spec alone", "--spec sp --series rev/st", nil, 1, "INCOMPLETE -- not run: spec-join", ""},
		{"no series", "--spec sp --prd prd", nil, 1, "INCOMPLETE -- not run: convergence", "  SKIPPED convergence (--series not given)"},
		{"no pass yet", "--spec sp --prd prd --series rev/other", nil, 1, "INCOMPLETE -- not run: convergence", "no pass of rev/other exists yet"},
		{"no series directory yet", "--spec sp --prd prd --series new/st", nil, 1, "INCOMPLETE -- not run: convergence", "no pass of new/st exists yet"},
		{"the join fails", all, map[string]base.Result{"join": exit1}, 1, "FAIL -- spec-join", "  FAILED  spec-join (exit 1)\n            join says three\n"},
		{"its finding is shown", all, map[string]base.Result{"join": exit1}, 1, "FAIL -- spec-join", "            join says seven\n            r: p:0: why\n"},
		{"convergence fails", all, map[string]base.Result{"converge": exit1}, 1, "FAIL -- convergence", "  FAILED  convergence (exit 1)"},
		{"convergence cannot run", all, map[string]base.Result{"converge": exit2}, 1, "FAIL -- convergence", "  FAILED  convergence (could not run)"},
		{"falsifiability fails", all, map[string]base.Result{"falsify": exit1}, 1, "FAIL -- ac-falsifiability", ""},
		{"an anchor fails", all, map[string]base.Result{"anchor": exit1}, 1, "FAIL -- locked-anchor", "            anchor says six\n            anchor says seven\n            r: p:0: why\n  FAILED  locked-anchor: a.md\n"},
		{"an anchor cannot run", all, map[string]base.Result{"anchor": exit2}, 1, "FAIL -- locked-anchor", "  FAILED  locked-anchor (could not run): a.md\n"},
		{"rules that skip", all, map[string]base.Result{"join": skip, "anchor": skip}, 0, "PASS (6 checks)", "  ok      spec-join (skip empty)"},
		{"a pass with arms not judged", all, map[string]base.Result{"converge": {Values: map[string]string{"unjudged": "K2\tunreadable\nL\tno-record"}}}, 0, "PASS (6 checks)", "  ok      convergence (not judged: K2 unreadable, L no-record)\n"},
		{"a pass with every arm judged", all, nil, 0, "PASS (6 checks)", "  ok      convergence\n"},
		{"an arm that holds a control character", all, map[string]base.Result{"converge": {Values: map[string]string{"unjudged": "K2\tx\x1b"}}}, 0, "PASS (6 checks)", "  ok      convergence (not judged: " + base.ShownName("K2 x\x1b") + ")\n"},
		{"a failure before a check not run", "--series rev/st", map[string]base.Result{"falsify": exit1}, 1, "FAIL -- ac-falsifiability", "  SKIPPED spec-join"},
	} {
		var seen []string
		strategySwap(t, &seen, k.answer)
		args := append([]string{"strategy", "self-check", "--sprint", "9", "--stories-dir", "st"}, strings.Fields(k.args)...)
		exit, out, errs := strategyProgram(w, args...)
		if exit != k.exit || strategyLast(out) != "STRATEGY-SELF-CHECK: "+k.last || !strings.Contains(out, k.has) || errs != "" {
			t.Errorf("%s: exit %d %q\n%s", k.name, exit, errs, out)
		}
		if want := []string{
			"join --spec sp --prd prd --spine sn --spine-lint sl --locked-requirements lr --story st/a.md",
			"converge --series rev/st --transcript-dir td --transcript tf", "falsify st/a.md", "anchor st/a.md",
		}; k.args == all && !reflect.DeepEqual(seen, want) {
			t.Errorf("%s: called %q", k.name, seen)
		}
	}
	strategySwap(t, nil, nil)
	r := strategyValues(w, StrategySelfCheck, strings.Fields("--sprint 9 --stories-dir st")...)
	if want := map[string]string{"outcome": "incomplete", "failed": "", "not_run": "spec-join convergence"}; !reflect.DeepEqual(r.Values, want) || len(r.Findings) > 0 {
		t.Errorf("%+v", r)
	}
	exit, out, _ := strategyProgram(w, strings.Fields("strategy self-check --sprint 9 --stories-dir empty")...)
	if exit != 1 || strategyLast(out) != "STRATEGY-SELF-CHECK: FAIL -- no story file in empty" {
		t.Errorf("no story: exit %d\n%s", exit, out)
	}
	if r := strategyValues(w, StrategySelfCheck, strings.Fields("--sprint 9 --stories-dir empty")...); r.Values["outcome"] != "no-story" {
		t.Errorf("%+v", r)
	}
	if r := strategyValues(w, StrategySelfCheck, "--sprint", "9", "--stories-dir", "st", "--series", ""); r.Exit != 2 {
		t.Errorf("an empty value: %+v", r)
	}
	// A series directory that cannot be listed is not one with no pass in it.
	wn := w
	wn.FS = strategyNoRead{w.FS, "rev/"}
	if exit, out, errs := strategyProgram(wn, strings.Fields("strategy self-check --sprint 9 --stories-dir st --series rev/st")...); exit != 2 || out != "" || !strings.Contains(errs, "--series rev/st: no permission") {
		t.Errorf("exit %d\n%s%s", exit, out, errs)
	}
	// A series with no directory in its name is in the working directory.
	strategyPut(t, w, map[string]string{"here-p1.md": "x\n"})
	if _, out, _ := strategyProgram(w, strings.Fields("strategy self-check --sprint 9 --stories-dir st --series here")...); !strings.Contains(out, "  ok      convergence\n") {
		t.Errorf("%s", out)
	}
	for _, args := range []string{"--sprint 9", "--stories-dir st", "--sprint 9 --stories-dir st --handoff", "--sprint 9 --stories-dir st --series", "--sprint 9 --stories-dir st --story st/a.md", "--sprint 9 --stories-dir missing"} {
		if r := strategyValues(w, StrategySelfCheck, strings.Fields(args)...); r.Exit != 2 {
			t.Errorf("%s: %+v", args, r)
		}
	}
}

// The sprint check is the real one: a story whose status differs from its entry fails it, and so does a
// sprint with nothing to compare.
func TestStrategySelfCheckRunsTheSprintCheck(t *testing.T) {
	w, _ := basetest.World(t)
	strategySwap(t, nil, nil)
	args := strings.Fields("strategy self-check --stories-dir st --sprint")
	strategySprint(t, w, "done")
	if exit, out, _ := strategyProgram(w, append(args, "9")...); exit != 1 || !strings.Contains(out, "  FAILED  check-stories (exit 1)\n") || strategyLast(out) != "STRATEGY-SELF-CHECK: FAIL -- check-stories" {
		t.Errorf("exit %d\n%s", exit, out)
	}
	strategySprint(t, w, "ready")
	if exit, out, _ := strategyProgram(w, append(args, "9")...); exit != 1 || !strings.Contains(out, "  ok      check-stories\n") {
		t.Errorf("exit %d\n%s", exit, out)
	}
	if _, out, _ := strategyProgram(w, append(args, "8")...); !strings.Contains(out, "  FAILED  check-stories (exit 1)\n") {
		t.Errorf("%s", out)
	}
}

func TestStrategySelfCheckKinds(t *testing.T) {
	w, _ := basetest.World(t)
	strategySwap(t, nil, nil)
	stamped := strategyHead + base.EraToken + "\n" + strategyHeader
	files := map[string]string{"st/old.md": strategyHead + "| x | - | unit |  |\n", "st/new.md": stamped + "| x | - | test |  |\n"}
	strategyPut(t, w, files)
	args := strings.Fields("strategy self-check --sprint 9 --stories-dir st")
	if _, out, _ := strategyProgram(w, args...); !strings.Contains(out, "  ok      kind-vocabulary (1 judged, 1 SKIP pre-era)\n") {
		t.Errorf("%s", out)
	}
	strategyPut(t, w, map[string]string{"st/new.md": stamped + strings.Repeat("| x | - | unit |  |\n", 14)})
	_, out, _ := strategyProgram(w, args...)
	if strings.Count(out, "            new.md: x case -: Kind \"unit\"") != 12 || !strings.Contains(out, "  FAILED  kind-vocabulary\n") || !strings.Contains(out, "            and 2 more\n") {
		t.Errorf("%s", out)
	}
}

func TestStrategyHandoffCheckVerb(t *testing.T) {
	w, _ := basetest.World(t)
	stamped := strategyHead + base.EraToken + "\n" + strategyHeader
	strategyPut(t, w, map[string]string{"st/my story.md": stamped + "| x | - | test | y |\n", "st/b.md": stamped + "| x | - |  |  |\n"})
	var seen []string
	strategySwap(t, &seen, nil)
	exit, out, _ := strategyProgram(w, "strategy", "handoff-check", "--story", "st/my story.md")
	if exit != 0 || strategyLast(out) != "STRATEGY-SELF-CHECK: PASS (3 checks)" || !strings.Contains(out, "  not owed at handoff: spec-join, check-stories, convergence") {
		t.Errorf("exit %d\n%s", exit, out)
	}
	if want := []string{"falsify st/my story.md", "anchor st/my story.md"}; !reflect.DeepEqual(seen, want) {
		t.Errorf("called %q", seen)
	}
	exit, out, _ = strategyProgram(w, "strategy", "handoff-check", "--story", "st/b.md")
	if exit != 1 || strategyLast(out) != "STRATEGY-SELF-CHECK: FAIL -- kind-vocabulary" {
		t.Errorf("exit %d\n%s", exit, out)
	}
	if r := strategyValues(w, StrategyHandoffCheck, "--story", "st/b.md"); !reflect.DeepEqual(r.Values, map[string]string{"outcome": "fail", "failed": "kind-vocabulary", "not_run": ""}) {
		t.Errorf("%+v", r)
	}
	for _, args := range []string{"", "--story", "--story missing.md", "--story st", "--story st/b.md --sprint 9"} {
		if r := strategyValues(w, StrategyHandoffCheck, strings.Fields(args)...); r.Exit != 2 {
			t.Errorf("%q: %+v", args, r)
		}
	}
}

// A write that fails part way is exit 2, and names the story it failed on and those written before it.
func TestStrategyBindWriteFails(t *testing.T) {
	w, _ := basetest.World(t)
	strategyPut(t, w, map[string]string{"s/a.md": strategyBase("S9-1.1"), "s/b.md": strategyBase("S9-1.2"), "s/c.md": strategyBase("S9-1.3")})
	w.FS = strategyNoWrite{w.FS, "/b.md"}
	exit, out, errs := strategyProgram(w, strings.Fields("strategy bind --sprint 9 --stories-dir s")...)
	if exit != 2 || out != "" || !strings.Contains(errs, "s/b.md: no permission; written before it: s/a.md") {
		t.Errorf("exit %d %q %q", exit, out, errs)
	}
	if !strings.Contains(strategyGet(t, w, "s/a.md"), base.EraToken) || strategyGet(t, w, "s/c.md") != strategyBase("S9-1.3") {
		t.Error("written: not the first story alone")
	}
}

// strategyNoWrite is a file system in which a name with this ending cannot be written.
type strategyNoWrite struct {
	base.FS
	end string
}

func (f strategyNoWrite) WriteFile(p string, data []byte, mode uint32) error {
	if strings.HasSuffix(p, f.end) {
		return errStrategy
	}
	return f.FS.WriteFile(p, data, mode)
}

// A story in a directory its owner may not write stops bind before the first write.
func TestStrategyBindReadOnlyDirectory(t *testing.T) {
	w, _ := basetest.World(t)
	strategyPut(t, w, map[string]string{"s/a.md": strategyBase("S9-1.1"), "far/b.md": strategyBase("S9-1.2")})
	if err := os.Symlink("../far/b.md", filepath.Join(w.Root, "s", "b.md")); err != nil {
		t.Fatal(err)
	}
	far := filepath.Join(w.Root, "far")
	if err := os.Chmod(far, 0o555); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(far, 0o755)
	if r := strategyValues(w, StrategyBind, "--sprint", "9", "--stories-dir", "s"); r.Exit != 2 || strategyGet(t, w, "s/a.md") != strategyBase("S9-1.1") {
		t.Errorf("%+v", r)
	}
}

// What is not a plain file is never opened: a pipe would be waited on.
func TestStrategyOpensPlainFilesOnly(t *testing.T) {
	w, _ := basetest.World(t)
	strategyPut(t, w, map[string]string{"s/a.md": strategyBase("S9-1.1"), "d.md": "x\n"})
	w.FS = strategyPipe{w.FS, t, "d.md"}
	if r := strategyValues(w, StrategyCheck, "--sprint", "9", "--stories-dir", "s", "--strategy", "d.md"); r.Exit != 2 {
		t.Errorf("%+v", r)
	}
	if r := strategyValues(w, StrategyHandoffCheck, "--story", "d.md"); r.Exit != 2 {
		t.Errorf("%+v", r)
	}
}

// strategyPipe is a file system in which one name is no plain file, and must not be read.
type strategyPipe struct {
	base.FS
	t    *testing.T
	name string
}

func (f strategyPipe) Stat(p string) (base.Info, error) {
	in, err := f.FS.Stat(p)
	in.IsRegular = in.IsRegular && p != f.name
	return in, err
}

func (f strategyPipe) ReadFile(p string) ([]byte, error) {
	if p == f.name {
		f.t.Errorf("%s was opened", p)
	}
	return f.FS.ReadFile(p)
}

// Success has its outcome, every refusal is named at once, and a row with no strategy id is never what makes
// `check` answer pending.
func TestStrategyRowOutcomes(t *testing.T) {
	w, _ := basetest.World(t)
	const noID = "| - | - | test | y |\n"
	strategyPut(t, w, map[string]string{
		"s/a.md": strategyBase("S9-1.1"), "bad/a.md": string(strategyDoc("S9-1.1", "```\n"+strategyOneAC)), "bad/b.md": string(strategyDoc("S9-1.2", "x\n")),
		"dash/a.md": string(strategyDoc("S9-1.1", strategyHead+strategyHeader+noID+"\n"+strategyOneAC)), "d.md": "| ST9-7.7-AC1 | - | S9-7.7 |\n",
	})
	for verb, k := range map[string]struct {
		run  strategyCall
		want string
	}{StrategyRowsVerb: {StrategyRows, "listed"}, StrategyBindVerb: {StrategyBind, "bound"}} {
		if r := strategyValues(w, k.run, "--sprint", "9", "--stories-dir", "s"); r.Exit != 0 || r.Values["outcome"] != k.want {
			t.Errorf("%s: %+v", verb, r)
		}
		if r := strategyValues(w, k.run, "--sprint", "9", "--stories-dir", "bad"); r.Exit != 1 || len(r.Findings) != 2 || r.Values["refused"] != "bad/a.md\nbad/b.md" {
			t.Errorf("%s: %+v", verb, r)
		}
	}
	if r := strategyValues(w, StrategyCheck, "--sprint", "9", "--stories-dir", "dash", "--strategy", "d.md"); r.Values["outcome"] != "different" {
		t.Errorf("%+v", r)
	}
	judge := func(rows string) string {
		_, bad := strategyKindStory("s", []byte(strategyHead+base.EraToken+"\n"+strategyHeader+rows), true)
		return strings.Join(bad, "\n")
	}
	if got := judge("| x | - | test | y |\n| - | - | unit | y |\n"); !strings.Contains(got, `Kind "unit"`) {
		t.Errorf("%q", got)
	}
	if _, bad := strategyKindStory("s", []byte(strategyHead+base.EraToken+"\n| Strategy id | Case |\n|---|---|\n| x | - | test | y |\n"), true); len(bad) > 0 {
		t.Errorf("a short header and rule: %q", bad)
	}
	if got := judge(noID); !strings.Contains(got, "no row") {
		t.Errorf("%q", got)
	}
}
