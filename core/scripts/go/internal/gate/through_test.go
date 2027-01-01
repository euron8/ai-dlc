package gate

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/derive"
	"ai-dlc/internal/record"
	"ai-dlc/internal/round"
	"ai-dlc/internal/steer"
)

// TestThroughPassedGates: what follows a story's real gates 1 and 2, with the review and the QA record that follow
// each. The two gates run once. Their plans name the worktree by its path, so every row, the first one too, finds
// the project and the worktree as the gates left them at the same paths, with a bed of its own that knows no answer
// of git's.
func TestThroughPassedGates(t *testing.T) {
	b := newTransitionBed(t)
	w := b.w // before ready wraps it
	b.ready()
	b.w.Lock = w.Lock
	b.pass(b.args("1", "1")...)
	b.review("1-1-code-review", b.sha, "APPROVED", "")
	b.pass(b.args("2", "1")...)
	b.review("1-1-qa-validation", b.sha, "PASS", "")

	aside := t.TempDir()
	kept := map[string]string{w.Root: aside + "/project", filepath.Dir(b.tree): aside + "/beside"} // the second holds the worktree and the transcripts
	for dir, at := range kept {
		copyTree(t, dir, at)
	}
	for name, row := range map[string]func(*testing.T, *transitionBed){
		"TheStartOfGateThree": throughTheStartOfGateThree,
		"ARefusedStart":       throughARefusedStart,
		"APlansReaders":       throughAPlansReaders,
	} {
		t.Run(name, func(t *testing.T) {
			for dir, at := range kept {
				if err := os.RemoveAll(dir); err != nil {
					t.Fatal(err)
				}
				copyTree(t, at, dir)
			}
			b.c.SetEnv("TMPDIR", t.TempDir())
			own := &transitionBed{t: t, w: w, c: b.c, asks: b.asks, tree: b.tree, base: b.base, sha: b.sha}
			own.w.Run = rememberFixed(b.asks)
			own.ready()
			own.w.Lock = w.Lock
			row(t, own)
		})
	}
}

// throughTheStartOfGateThree: the round's own start of a gate 3 runs the real gate transition while it holds
// the start lock, and the transition, through the real run of a gate's table, takes no locks but the two of the
// gate's checkpoint, never one inside the other, waits for no clock and starts no gate 3.
func throughTheStartOfGateThree(t *testing.T, b *transitionBed) {
	files, err := filepath.Glob("../../../../schemas/*.json")
	if err != nil || len(files) == 0 {
		t.Skipf("not in the distribution: %v", err)
	}
	for i, f := range files {
		files[i] = "schemas/" + filepath.Base(f)
	}
	for _, f := range append(files, "skills/ai-dlc/enforcement-map"+".yaml") {
		armsPutOurs(t, b.w, "core/"+f, transitionShipped(t, f))
	}
	g, _ := Table(GateImplementation3)
	g.Rows = joinRows(judgment("1", "2", "3", "5j", "6", "8", "9", "10", "11", "11a", "22r"), rowsLead(), lead("H1"),
		[]Row{{ID: "x1", Kind: KindScript, Rule: "r"}})
	b.nonce = "implementation-" + b.w.Now().UTC().Format("20060102T150405Z")
	start, held, inside := record.MergeGate3Lock(record.CheckpointDir(b.w)).Dir, false, 0
	ledger, markers := record.CheckpointLedgerLock(b.w, b.nonce).Dir, record.CheckpointMarkersLock(b.w).Dir
	took := map[string]int{}
	take := b.w.Lock
	b.w.Lock = func(l base.LockSpec) (func(), error) {
		if held && (l.Dir != ledger && l.Dir != markers || inside > 0) {
			t.Errorf("under the start lock, with %d more held, a lock is taken: %s", inside, l.Dir)
		}
		unlock, err := take(l)
		if err != nil {
			return unlock, err
		}
		if l.Dir != start {
			inside++
			took[l.Dir]++
			return func() { inside--; unlock() }, nil
		}
		held = true
		return func() { held = false; unlock() }, nil
	}
	underLock := false
	transitionArms = func(w base.World, ask armsAsk) armsOutcome {
		b.asked, underLock = append(b.asked, ask), held
		return armsWith(w, ask, g, map[string]ruleFunc{"r": armsPass("PASS")})
	}

	var out bytes.Buffer
	w := b.w
	w.Stdout, w.Stderr = &out, io.Discard
	res := round.MergeNextGate3(w, []string{"7", "--transcript-dir", b.tree + "/../talk"})
	path := b.path("1-1-g3-p1")
	if res.Exit != 0 || res.Values["gate3"] != "started" || !strings.Contains(out.String(), "GATE3-STARTED: 1-1\n"+path+"\nlead rows owed at "+b.nonce+": 13 H1 ") {
		t.Fatalf("%+v\n%s", res, out.String())
	}
	if took[ledger] == 0 || took[markers] == 0 {
		t.Errorf("the locks taken: %v", took)
	}
	if open, err := record.CheckpointOpenNonce(b.w); err != nil || open.Nonce != b.nonce {
		t.Errorf("open: %+v %v", open, err)
	}
	if !underLock || held || len(b.asked) != 1 || strings.Contains(strings.Join(b.calls, "\n"), "next ") {
		t.Errorf("under the lock %v, held after it %v, table asked %d times, calls %q", underLock, held, len(b.asked), b.calls)
	}
	if p, there, err := record.GatePlanRead(b.w, path); err != nil || !there || p.Nonce != b.nonce {
		t.Errorf("%+v %v %v", p, there, err)
	}
}

// throughARefusedStart: what the transition refuses, and says, comes back through the start.
func throughARefusedStart(t *testing.T, b *transitionBed) {
	b.arms = armsOutcome{Exit: 1, Rows: []armsRow{{ID: "9", answer: answer{Result: resFail, Evidence: "f:1", Message: "it is wrong"}}}}
	var out bytes.Buffer
	w := b.w
	w.Stdout, w.Stderr = &out, io.Discard
	res := round.MergeNextGate3(w, []string{"7", "--transcript-dir", b.tree + "/../talk"})
	if res.Exit != 0 || res.Values["gate3"] != "refused" || !strings.Contains(out.String(), "GATE3-REFUSED: 1-1 rc=1\n") || !strings.Contains(out.String(), "it is wrong") {
		t.Errorf("%+v\n%s", res, out.String())
	}
	if _, err := os.Lstat(b.path("1-1-g3-p1")); !os.IsNotExist(err) {
		t.Errorf("a plan stands: %v", err)
	}
}

// throughAPlansReaders: every plan a gate wrote is read by the round's reader and by the look-up's keys as the
// plan's own reader reads it.
func throughAPlansReaders(t *testing.T, b *transitionBed) {
	b.arms = armsOutcome{LeadRows: []string{"13"}}
	b.pass(b.threeArgs("1")...)
	plans, err := record.MergePlanList(b.w, "7")
	if err != nil || len(plans) != 3 {
		t.Fatalf("%+v %v", plans, err)
	}
	for _, m := range plans {
		text, err := os.ReadFile(m.Path)
		if err != nil {
			t.Fatal(err)
		}
		p, _, err := record.GatePlanRead(b.w, m.Path)
		if err != nil || m.Index != p.Story || m.Gate != p.Gate || m.Pass != 1 {
			t.Errorf("%+v read as %+v: %v", m, p, err)
		}
		want := map[string]string{"story": p.Story, "gate": p.Gate, "pass": "1", "sha": b.sha, "worktree": b.tree, "manifest": p.Manifest,
			"route": p.Route, "nonce": p.Nonce, "lead-rows": p.LeadRows, "base": b.base, "story-file": transitionStory}
		for _, key := range []string{"story", "gate", "pass", "sha", "base", "route", "worktree", "story-file", "captures", "prior", "shard-dir", "manifest", "lead-rows", record.MergePlanNonce} {
			w, known := want[key]
			if all := p.All(key); !known && len(all) > 0 {
				w = all[0]
			}
			if got := record.MergePlanGet(text, key); got != w {
				t.Errorf("%s: %s is %q, want %q", m.Path, key, got, w)
			}
		}
	}
}

// TestThroughTheWorklistOfAGate: the worklist a gate run leaves reads back row for row.
func TestThroughTheWorklistOfAGate(t *testing.T) {
	w, _ := armsProject(t)
	w = atRoot(w, w.Root)
	g := armsToy(Row{ID: "x1", Kind: KindScript, Rule: "r"}, Row{ID: "x2", Kind: KindScript, Rule: "bad"})
	known := map[string]ruleFunc{"r": armsPass("PASS"), "bad": armsPass("PASS")}
	o := armsWith(w, armsToyAsk, g, known)
	list, there, err := record.LookWorklistRead(w, o.Nonce)
	if err != nil || !there || len(list) != 2 || list[0].Check != "1" || list[1].Check != "2" {
		t.Errorf("%+v %v %v", list, there, err)
	}
}

// TestThroughTheSteeringAudit: row 25's message, which the plan and the gate log quote, is the audit's count.
func TestThroughTheSteeringAudit(t *testing.T) {
	w, _ := armsProject(t)
	put(t, w, "t.jsonl", `{"type":"user","timestamp":"2030-01-02T03:04:05Z","message":{"role":"user","content":"go on"}}`+"\n")
	a := judgeRun(runRule(w, steer.AuditVerb, []string{"--transcript", w.Root + "/t.jsonl", "--count"}), nil)
	if a.Result != resPass || a.Message != "0" {
		t.Errorf("%+v", a)
	}
	// Damaged lines are named behind the count, and the gate log still records the count.
	put(t, w, "t.jsonl", "{\"type\":\"user\",\"mess\n{\"type\":\"us\n{}\n")
	a = judgeRun(runRule(w, steer.AuditVerb, []string{"--transcript", w.Root + "/t.jsonl", "--count"}), nil)
	if n := closeSteering([]closeRow{{ID: "25", answer: a}}); a.Result != resPass || a.Message != "0 (2 damaged line(s) left out, the count can be too low or too high)" || n != "0" {
		t.Errorf("%+v, recorded %q", a, n)
	}
}

// Check 37 over a command that takes all of the gate's limit. Only exit 0 passes a script row, so an OPEN line's exit 1 and a
// refusal's exit 2 both fail it. A command of a living document that reads the project's own files alone fails nothing.
func TestOwedCommandAtTheGatesLimit(t *testing.T) {
	const slow, core = "grep -c alpha slow.txt", "scripts/ai-dlc/tool.txt"
	dir := record.OutputName + "/planning-artifacts/"
	fence := func(cmd string) string { return "# Doc\n\n```derived\n$ " + cmd + "\n1\n```\n" }
	row := record.OwedRow{Kind: record.OwedKindOwed, Key: dir + "s7/f.md:4", Command: slow, Recorded: "9", Actual: "2", Range: "a..b", Log: "l.md"}
	for name, c := range map[string]struct {
		files map[string]string
		slow  string
		exit  int
	}{
		"an owed row's":                {map[string]string{dir + "s7/f.md": fence(slow), record.OutputName + "/ai-dlc-update/owed-derivations.tsv": row.Text() + "\n"}, slow, 2},
		"a living document's, of core": {map[string]string{dir + "prd.md": fence("grep -c alpha " + core)}, "grep -c alpha " + core, 2},
		"a living document's, its own": {map[string]string{dir + "prd.md": fence(slow)}, slow, 0},
		// The last is stale and reads core. Behind the limit in its own file it was not run, so nothing may read as clear; in a
		// file of its own it is run, and is open.
		"its own, before one of core":   {map[string]string{dir + "prd.md": fence(slow) + fence("grep -c beta "+core)}, slow, 2},
		"its own, a file before core":   {map[string]string{dir + "prd.md": fence(slow), dir + "ux.md": fence("grep -c beta " + core)}, slow, 1},
		"none: a derivation that holds": {map[string]string{dir + "prd.md": fence("grep -c alpha " + core)}, "", 0},
	} {
		w, _ := basetest.World(t)
		schema, err := os.ReadFile("../../../../schemas/sprint-status.json")
		if err != nil {
			t.Fatal(err)
		}
		put(t, w, "core/schemas/sprint-status.json", string(schema))
		put(t, w, "core/skills/ai-dlc/core-manifest.md", "# Core\n\n```\ncore_manifest:\n  - SKILL.md\n  - scripts/ai-dlc/*\n```\n")
		put(t, w, record.OutputName+"/implementation-artifacts/sprint-status.yaml", "sprint: 7\nstatus: in_progress\n")
		put(t, w, core, "alpha\n")
		for f, text := range c.files {
			put(t, w, f, text)
		}
		real, met := w.Run, 0
		w.Run = func(cmd base.Cmd) base.Out {
			// The start that runs the command has it as its last word and the marked line on its standard input.
			if c.slow == "" || cmd.Argv[len(cmd.Argv)-1] != c.slow || len(cmd.Stdin) == 0 {
				return real(cmd)
			}
			if met++; cmd.Timeout != armsLimit {
				t.Errorf("%s: the command was given %s, want the gate's %s", name, cmd.Timeout, armsLimit)
			}
			return base.Out{Exit: -1, Err: base.ErrTimeout}
		}
		r := runRule(w, ruleFuncs[derive.OwedVerb], nil)
		a := judgeRun(r, nil)
		if (c.slow != "") != (met == 1) || r.Result.Exit != c.exit || (a.Result == resPass) != (c.exit == 0) {
			t.Errorf("%s: met %d times, exit %d, want %d, row %+v\n%s", name, met, r.Result.Exit, c.exit, a, strings.Join(r.Lines, "\n"))
		}
		if c.exit == 2 && !strings.Contains(strings.Join(r.Lines, "\n"), "did not return within 30m0s, the limit for one command") {
			t.Errorf("%s: no cure is named: %q", name, r.Lines)
		}
	}
}

// Check 37 when git does not return from the question whose repository GIT_DIR names: a refusal, and its cure stands in the
// row's message, which the gate cuts short. With GIT_DIR unset the same row passes and git is not asked.
func TestOwedOwnershipAtTheGate(t *testing.T) {
	w, _ := basetest.World(t)
	schema, err := os.ReadFile("../../../../schemas/sprint-status.json")
	if err != nil {
		t.Fatal(err)
	}
	f, cmd := record.OutputName+"/planning-artifacts/s7/f.md", "grep -c alpha data.txt"
	row := record.OwedRow{Kind: record.OwedKindOwed, Key: f + ":4", Command: cmd, Recorded: "9", Actual: "1", Range: "a..b", Log: "l.md"}
	put(t, w, "core/schemas/sprint-status.json", string(schema))
	put(t, w, record.OutputName+"/implementation-artifacts/sprint-status.yaml", "sprint: 7\nstatus: in_progress\n")
	put(t, w, "data.txt", "alpha\n")
	put(t, w, f, "# Doc\n\n```derived\n$ "+cmd+"\n1\n```\n")
	put(t, w, record.OutputName+"/ai-dlc-update/owed-derivations.tsv", row.Text()+"\n")
	real, asked := w.Run, 0
	w.Run = func(c base.Cmd) base.Out {
		if c.Argv[len(c.Argv)-1] != "--absolute-git-dir" {
			return real(c)
		}
		asked++
		return base.Out{Exit: -1, Err: base.ErrTimeout}
	}
	r := runRule(base.GitWorld(basetest.Inherit(w, "GIT_DIR", w.Root+"/.git")), ruleFuncs[derive.OwedVerb], nil)
	a := judgeRun(r, nil)
	if r.Result.Exit != 2 || a.Result != resFail || asked != 1 || !strings.Contains(a.Message, "REFUSED: git did not return within 30m0s. Run this again with GIT_DIR unset: put `env -u GIT_DIR` before the command, at a gate before `gate arms`.") {
		t.Errorf("exit %d, %d questions, row %+v", r.Result.Exit, asked, a)
	}
	asked = 0
	r = runRule(w, ruleFuncs[derive.OwedVerb], nil)
	if r.Result.Exit != 0 || asked != 0 {
		t.Errorf("GIT_DIR unset: exit %d, %d questions: %q", r.Result.Exit, asked, r.Lines)
	}
}

// The two step files state the limit of one owed command once each, as the constant holds it.
func TestOwedLimitInTheSteps(t *testing.T) {
	if armsLimit%time.Minute != 0 {
		t.Fatalf("the limit is %s, which no count of minutes states", armsLimit)
	}
	want := strconv.Itoa(int(armsLimit/time.Minute)) + " minutes"
	for file, mark := range map[string]string{
		"gate-validation.md": "Exit 2 also means one recorded command did not return within ",
		"route.md":           "`derivation owed` gives one recorded command ",
	} {
		b, err := os.ReadFile("../../../../skills/ai-dlc/steps/" + file)
		if err != nil {
			t.Fatal(err)
		}
		at := 0
		for _, line := range strings.Split(string(b), "\n") {
			if !strings.Contains(line, mark) {
				continue
			}
			if at++; !strings.Contains(line, mark+want) || strings.Count(line, " minutes") != 1 {
				t.Errorf("%s does not state %q once: %s", file, want, line)
			}
		}
		if at != 1 {
			t.Errorf("%s: %d lines state the limit, want 1", file, at)
		}
	}
}
