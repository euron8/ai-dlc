package gate

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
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
