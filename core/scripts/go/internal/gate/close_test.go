package gate

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

func TestClosePasses(t *testing.T) {
	for name, opts := range map[string][]basetest.Option{"distribution": nil, "installed": {basetest.Installed()}} {
		t.Run(name, func(t *testing.T) {
			f := closeWorld(t, "planning", opts...)
			text := f.want(0, "GATE-RUN planning close PASS nonce="+f.nonce+" pass=")
			lines := linesOf(text)
			if last := lines[len(lines)-1]; !strings.HasPrefix(last, "GATE-RUN ") || !strings.HasSuffix(last, " fail=0 skip=2 pending=0 waived=0") {
				t.Errorf("the last line: %s", last)
			}
			if strings.Contains(text, "GATE-RESULT failure") || !strings.Contains(text, "GATE-RESULT 12 PASS ") || strings.Contains(text, closeTokens) {
				t.Errorf("the lines:\n%s", text)
			}
			if f.open() || f.judged != 1 {
				t.Errorf("open %v, evidence judged %d times", f.open(), f.judged)
			}
			for _, id := range append([]string{"12", "14", "15", "26"}, f.run.Judgment...) {
				if f.ledger(id) != resPass {
					t.Errorf("ledger row %s is %q", id, f.ledger(id))
				}
			}
			data, _ := os.ReadFile(record.SnapshotPath(f.w))
			if !record.SnapshotGateRecorded(record.SnapshotParse(data), "planning", closeTS, f.nonce) {
				t.Error("the snapshot does not hold the gate")
			}
			// Run again on a gate that is over: nothing is written twice.
			f.wantNothing(0, "close PASS")
		})
	}
}

// Every write of a close, cut before it was made and after: the same close run again ends the gate, and every
// file is as an uncut close leaves it, but for the row of the step change when the cut falls between the snapshot and it.
func TestCloseCutAtAWrite(t *testing.T) {
	whole := closeWorld(t, "planning")
	whole.want(0, "close PASS")
	ends := whole.files()
	type cut struct {
		op, word string
		nth      int
	}
	cuts := []cut{{"write", record.SnapshotName, 1}, {"write", ".gate-log.candidate.", 1}, {"append", "gate-metrics.jsonl", 1},
		{"append", "gate-log.md", 1}, {"remove", "OPEN", 1}}
	rows := 4 + len(whole.run.Judgment)
	for n := 1; n <= rows; n++ {
		cuts = append(cuts, cut{"write", ".tsv", n})
	}
	for _, k := range cuts {
		for _, after := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s %s %d %v", k.op, k.word, k.nth, after), func(t *testing.T) {
				f := closeWorld(t, "planning")
				seen, restore := f.failing(k.op, k.word, k.nth, after)
				exit, text := f.close()
				restore()
				if *seen < k.nth || exit != 2 || strings.Contains(text, "close PASS") || !strings.Contains(text, Command(CloseVerb)) {
					t.Fatalf("the write failed %d times: exit %d\n%s", *seen, exit, text)
				}
				if f.candidate() {
					t.Error("a candidate was left")
				}
				if k.op != "remove" && !f.open() {
					t.Error("the gate is no longer open")
				}
				f.want(0, "close PASS")
				ends := ends
				if k.word == record.SnapshotName && after {
					// The snapshot was written and the call was cut before the row of its step change. The gate run again finds the
					// step there already, so that one row is missing, and nothing else.
					const row = `{"time":"2030-01-02T03:04:05Z","sprint":"4","from":"route.md","to":"discovery.md"}\n`
					if strings.Count(ends, row) != 1 {
						t.Fatalf("an uncut close records the step change once:\n%s", ends)
					}
					ends = strings.Replace(ends, row, "", 1)
				}
				if f.files() != ends {
					t.Errorf("the files differ from an uncut close's:\n%s", f.files())
				}
			})
		}
	}
}

// The row of a step change that cannot be written holds no gate: the gate closes, and says it.
func TestCloseStepNotRecorded(t *testing.T) {
	f := closeWorld(t, "planning")
	snap := f.at(record.SnapshotPath(f.w))
	text := get(t, f.w, snap)
	step := record.SnapshotStepFile(record.SnapshotParse([]byte(text))).Name
	if step == "" {
		t.Fatalf("the snapshot names no step: %s", text)
	}
	put(t, f.w, snap, strings.Replace(text, "current_step_file: "+step, "current_step_file: earlier.md", 1))
	seen, restore := f.failing("append", record.StepChangesName, 1, false)
	exit, said := f.close()
	restore()
	if *seen != 1 || exit != 0 || !strings.Contains(said, "close PASS") || !strings.Contains(said, "the step change is NOT RECORDED in ") {
		t.Errorf("the append failed %d times: exit %d\n%s", *seen, exit, said)
	}
}

// A process that ends between two steps.
func TestCloseCutAfterAStep(t *testing.T) {
	whole := closeWorld(t, "planning")
	whole.want(0, "close PASS")
	ends := whole.files()
	for n := 0; ; n++ {
		f := closeWorld(t, "planning")
		p, r := closeStart(f.w, f.args())
		if p == nil {
			t.Fatalf("%+v %s", r, f.c.Stderr())
		}
		steps := p.steps()
		for _, step := range steps[:n] {
			if stop := step(); stop != nil {
				t.Fatalf("%d: %+v", n, stop)
			}
		}
		f.want(0, "close PASS")
		if f.files() != ends {
			t.Errorf("cut after step %d: the files differ", n)
		}
		if n == len(steps) {
			break
		}
	}
}

// The log holds the gate and the metrics do not: the metrics are added, the log is not touched.
func TestCloseLogWithoutMetrics(t *testing.T) {
	f := closeWorld(t, "planning")
	f.want(0, "close PASS")
	ends := f.files()
	if err := os.Remove(record.GatelogMetricsPath(f.w)); err != nil {
		t.Fatal(err)
	}
	f.want(0, "close PASS")
	if f.files() != ends || f.judged != 1 {
		t.Errorf("the files differ, or the entry was judged again (%d)", f.judged)
	}
}

// A row is never joined to a last line that has no line end, and that line stays as it is.
func TestCloseMetricsLineEnd(t *testing.T) {
	const row = `{"v":1,"sprint":3,"gate":"story","ts":"2029-12-01T00:00:00Z","check":"1"}`
	for name, k := range map[string]struct {
		data, end string
	}{"no line end": {row, "\n"}, "half a row": {row + "\n" + row[:20], "\n"}, "a line end": {row + "\n", ""}, "empty": {"", ""}} {
		t.Run(name, func(t *testing.T) {
			f := closeWorld(t, "planning")
			path := f.at(record.GatelogMetricsPath(f.w))
			put(t, f.w, path, k.data)
			f.want(0, "close PASS")
			if !strings.HasPrefix(get(t, f.w, path), k.data+k.end+"{") {
				t.Error("the rows before are not as they were")
			}
			rows, skipped, err := record.GatelogMetricsRead(f.w)
			if half := name == "half a row"; err != nil || (skipped == 1) != half || !slices.ContainsFunc(rows, func(m record.GatelogMetric) bool { return m.TS == closeTS && m.Check == "1" }) {
				t.Errorf("%d rows, %d skipped, %v", len(rows), skipped, err)
			}
		})
	}
}

// Another gate passed since, and this one's activity entry was moved away: the position stays the later gate's.
func TestCloseRetryAfterALaterGate(t *testing.T) {
	f := closeWorld(t, "planning")
	f.want(0, "close PASS")
	path := f.at(record.SnapshotPath(f.w))
	later := strings.ReplaceAll(strings.ReplaceAll(get(t, f.w, path), closeTS, "2030-01-02T04:00:00Z"), "2030-01-02T03:00Z gate planning passed (nonce "+f.nonce+")", "2030-01-02T04:00Z gate story passed (nonce s)")
	later = strings.ReplaceAll(later, closeStep, "stories.md")
	put(t, f.w, path, later)
	f.wantNothing(0, "close PASS")
	if err := os.Remove(record.GatelogPath(f.w)); err != nil {
		t.Fatal(err)
	}
	f.want(0, "close PASS") // the metrics alone say it too
	if get(t, f.w, path) != later {
		t.Error("the snapshot was set back")
	}
	if err := os.Remove(record.GatelogMetricsPath(f.w)); err != nil {
		t.Fatal(err)
	}
	f.want(0, "close PASS") // and so does the log alone
	if get(t, f.w, path) != later {
		t.Error("the snapshot was set back")
	}
}

// TestCloseAfterALaterGateAlone: nothing says that this gate was closed, and the snapshot stands at a later one. A
// time in the future is no later gate.
func TestCloseAfterALaterGateAlone(t *testing.T) {
	for passed, kept := range map[string]bool{"2030-01-02T03:00:01Z": true, "2030-01-02T02:59:59Z": false, "2999-01-02T04:00:00Z": false} {
		f := closeWorld(t, "planning")
		path := f.at(record.SnapshotPath(f.w))
		if res := record.SnapshotUpdate(f.w, []string{"--snapshot", record.SnapshotPath(f.w), "--gate-passed", "story", "s", passed, "stories.md"}); res.Exit != 0 {
			t.Fatalf("%+v", res)
		}
		before := get(t, f.w, path)
		f.want(0, "close PASS")
		if strings.Contains(get(t, f.w, f.at(record.GatelogPath(f.w))), "stood at a later gate and was left as it is") != kept {
			t.Errorf("%s: the log does not say what became of the snapshot", passed)
		}
		if (get(t, f.w, path) == before) != kept {
			t.Errorf("%s: the snapshot is\n%s", passed, get(t, f.w, path))
		}
	}
}

func TestCloseSnapshotAndEvidenceRefuse(t *testing.T) {
	fails := func(exit int, says string) func(w base.World) base.Result {
		return func(w base.World) base.Result {
			_, _ = w.Stdout.Write([]byte(says + "\n"))
			return base.Result{Exit: exit}
		}
	}
	for _, k := range []struct {
		name  string
		set   func(f *closeFx)
		row   string
		exit  int
		says  string
		snaps bool // the snapshot was written before the refusal
	}{
		{"the snapshot's own rule", func(f *closeFx) {
			basetest.Stub(f.t, ruleBudget, func(base.World, []string) base.Result { return base.Result{Exit: 1} })
		}, "14", 1, "snapshot update refused", false},
		{"the snapshot's ceiling", func(f *closeFx) {
			basetest.Stub(f.t, ruleBudget, func(base.World, []string) base.Result {
				return base.Result{Values: map[string]string{"tokens": "900", "budget": "1", "ceiling": "2", "bytes_per_token": "4"}}
			})
		}, "14", 1, "--move-to-history", false},
		{"the budget", func(f *closeFx) { f.budget = fails(1, "OVER 9 tok") }, "14", 1, "budget rule: exit 1: OVER 9 tok", true},
		{"a budget that could not be judged", func(f *closeFx) { f.budget = fails(2, "cannot") }, "14", 2, "exit 2: cannot", true},
		{"a budget rule that panics", func(f *closeFx) { f.budget = func(base.World) base.Result { panic("boom") } }, "14", 2, "panicked: boom", true},
		{"a budget that judged nothing", func(f *closeFx) {
			f.budget = func(base.World) base.Result { return base.Result{Status: "SKIP", Reason: "empty"} }
		}, "14", 1, "judged nothing: empty", true},
		{"a budget that examined nothing", func(f *closeFx) {
			f.budget = func(base.World) base.Result { return base.Result{Values: map[string]string{"examined": "0"}} }
		}, "14", 1, "judged nothing", true},
		{"a budget that says no figure", func(f *closeFx) { f.budget = fails(0, "PASS") }, "15", 1, "no figure", true},
		{"the evidence", func(f *closeFx) { f.evidence = fails(1, "FAIL a tie") }, "15", 1, "a tie", true},
		{"an evidence rule that panics", func(f *closeFx) { f.evidence = func(base.World) base.Result { panic("boom") } }, "15", 2, "boom", true},
	} {
		t.Run(k.name, func(t *testing.T) {
			f := closeWorld(t, "planning")
			before := get(t, f.w, f.at(record.SnapshotPath(f.w)))
			k.set(f)
			text := f.want(k.exit, "GATE-RUN planning close FAIL nonce="+f.nonce+" pass=0 fail=1 ")
			if !strings.Contains(text, "GATE-RESULT "+k.row+" FAIL ") || !strings.Contains(text, "REMEDY "+k.row+" ") || !strings.Contains(text, k.says) || !strings.Contains(text, Command(CloseVerb)) {
				t.Errorf("the lines:\n%s", text)
			}
			if wrote := get(t, f.w, f.at(record.SnapshotPath(f.w))) != before; wrote != k.snaps {
				t.Errorf("the snapshot was written: %v", wrote)
			}
			if !f.open() || get(t, f.w, f.at(record.GatelogPath(f.w))) != "" || get(t, f.w, f.at(record.GatelogMetricsPath(f.w))) != "" || f.ledger("12") != "" {
				t.Error("something was written after the refusal, or the gate was closed")
			}
			if f.candidate() {
				t.Error("a candidate was left")
			}
			f.units() // and once it is repaired
			f.budget, f.evidence = nil, nil
			f.want(0, "close PASS")
		})
	}
}

// A signal while the candidate is judged removes it, and it is not written again.
func TestCloseCandidateAtExit(t *testing.T) {
	f := closeWorld(t, "planning")
	var gone func(w base.World)
	f.w.AtExit = func(fn func(w base.World)) { gone = fn }
	f.evidence = func(w base.World) base.Result {
		if !f.candidate() {
			t.Error("no candidate is there")
		}
		gone(f.w)
		if f.candidate() {
			t.Error("the candidate is still there")
		}
		return base.Result{}
	}
	f.close()
	temp := &closeTemp{path: f.w.Root + "/temp"}
	if err := temp.write(f.w, nil); err != nil || get(t, f.w, "temp") != "" {
		t.Error(err)
	}
	if err := temp.remove(f.w); err != nil || temp.write(f.w, nil) == nil {
		t.Error("written again after it was removed", err)
	}
}

// A conservation check that could not judge the close's snapshot holds no gate: the gate closes and says it, with the reason.
func TestCloseSaysNotJudged(t *testing.T) {
	for _, exit := range []int{0, 2} {
		f := closeWorld(t, "planning")
		asked := 0
		basetest.Stub(t, ruleConservation, func(w base.World, _ []string) base.Result {
			asked++
			fmt.Fprintln(w.Stderr, "the check's own words")
			return base.Result{Exit: exit}
		})
		r := base.Call(f.w, CloseVerb, f.args()...)
		if r.Exit != 0 || !strings.Contains(string(r.Printed), "close PASS") || asked != 1 {
			t.Fatalf("the check ends with %d: exit %d, asked %d times\n%s%s", exit, r.Exit, asked, r.Printed, r.PrintedErr)
		}
		if on := string(r.PrintedErr); strings.Contains(on, "NOT JUDGED by the conservation check (exit 2)") != (exit != 0) || strings.Contains(on, "the check's own words") != (exit != 0) {
			t.Errorf("the check ends with %d: stderr %q", exit, on)
		}
	}
}
