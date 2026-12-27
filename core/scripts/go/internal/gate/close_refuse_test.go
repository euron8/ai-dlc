package gate

import (
	"os"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

func TestCloseRefusesBeforeAnyWrite(t *testing.T) {
	drop := func(path func(f *closeFx) string) func(f *closeFx) {
		return func(f *closeFx) {
			if err := os.Remove(path(f)); err != nil {
				f.t.Fatal(err)
			}
		}
	}
	open := func(text string) func(f *closeFx) {
		return func(f *closeFx) { put(f.t, f.w, f.at(record.CheckpointDir(f.w))+"/OPEN", text) }
	}
	worklist := func(f *closeFx) string {
		p, err := record.LookWorklistPath(f.w, f.nonce)
		if err != nil {
			f.t.Fatal(err)
		}
		return p
	}
	list := func(ids ...string) func(f *closeFx) {
		return func(f *closeFx) {
			var rows []record.LookWorklistRow
			for _, id := range ids {
				rows = append(rows, record.LookWorklistRow{Check: id})
			}
			if _, err := record.LookWorklistWrite(f.w, f.nonce, rows); err != nil {
				f.t.Fatal(err)
			}
		}
	}
	unreadable := func(path func(f *closeFx) string) func(f *closeFx) {
		return func(f *closeFx) {
			p := path(f)
			if err := os.RemoveAll(p); err != nil {
				f.t.Fatal(err)
			}
			if err := os.MkdirAll(p, 0o755); err != nil {
				f.t.Fatal(err)
			}
		}
	}
	verdict := func(f *closeFx) string { return record.AdjudVerdictPath(f.w, f.nonce) }
	for _, k := range []struct {
		name string
		set  func(f *closeFx)
		more []string
		exit int
		says string
	}{
		{"another gate is open", open("story-20300102T031500Z\n"), nil, 2, "is not the open gate"},
		{"the open marker is empty", open(""), nil, 2, "delete the file "},
		{"the open marker cannot be read", unreadable(func(f *closeFx) string { return record.CheckpointDir(f.w) + "/OPEN" }), nil, 2, "cannot be told"},
		{"no record", drop(func(f *closeFx) string { return record.AdjudRunPath(f.w, f.nonce) }), nil, 1, Command(ArmsVerb, "--gate", "planning")},
		{"a record cut short", func(f *closeFx) { put(f.t, f.w, f.at(record.AdjudRunPath(f.w, f.nonce)), "{") }, nil, 2, "cannot be read"},
		{"a record that lost its judgment list", func(f *closeFx) { f.run.Judgment = nil; f.record() }, nil, 2, "damaged"},
		{"other flags", func(f *closeFx) { f.run.Step = "other.md"; f.record() }, nil, 1, "differ from the record"},
		{"a lead row nobody recorded", func(f *closeFx) { f.lead("13", resPending, "") }, nil, 1, "GATE-RESULT 13 FAIL"},
		{"a lead row that failed", func(f *closeFx) { f.lead("H1", resFail, "") }, nil, 1, "GATE-RESULT H1 FAIL"},
		{"a failure that stands", func(f *closeFx) { f.lead("failure", resFail, "") }, nil, 1, "GATE-RESULT failure FAIL"},
		{"a ledger that cannot be read", unreadable(func(f *closeFx) string { return record.CheckpointLedgerPath(f.w, f.nonce) }), nil, 2, "the ledger cannot be read"},
		{"no worklist", drop(worklist), nil, 1, "worklist of"},
		{"a damaged worklist", func(f *closeFx) { put(f.t, f.w, f.at(worklist(f)), "1\n") }, nil, 2, "worklist cannot be read"},
		{"a shorter worklist", list("1", "2"), nil, 1, "differs from the judgment rows"},
		{"no verdict", drop(verdict), nil, 1, "no verdict at"},
		{"a verdict that is not JSON", func(f *closeFx) { put(f.t, f.w, f.at(verdict(f)), "{") }, nil, 2, "GATE-RESULT 26 FAIL"},
		{"a verdict of another pass under this one's name", func(f *closeFx) {
			put(f.t, f.w, f.at(verdict(f)), strings.Replace(get(f.t, f.w, f.at(verdict(f))), f.nonce, "planning-20300102T025900Z", 1))
		}, nil, 1, "GATE-RESULT 26 FAIL"},
		{"another pass's verdict", func(f *closeFx) {
			text := strings.ReplaceAll(get(f.t, f.w, f.at(verdict(f))), closeStamp, "20300102T025900Z")
			put(f.t, f.w, f.at(record.AdjudVerdictPath(f.w, "planning-20300102T025900Z")), text)
		}, []string{"--verdict", outDir + "/gate-adjudication/planning-20300102T025900Z.verdict.json"}, 1, "is of the pass"},
		{"a verdict without one row", func(f *closeFx) {
			put(f.t, f.w, f.at(verdict(f)), strings.Replace(get(f.t, f.w, f.at(verdict(f))), `"check_id": "2"`, `"check_id": "99"`, 1))
		}, nil, 1, "have no row"},
		{"no snapshot", drop(func(f *closeFx) string { return record.SnapshotPath(f.w) }), nil, 1, "GATE-RESULT 14 FAIL"},
		{"a snapshot that cannot be read", unreadable(func(f *closeFx) string { return record.SnapshotPath(f.w) }), nil, 2, "snapshot cannot be read"},
		{"a gate log that cannot be read", unreadable(func(f *closeFx) string { return record.GatelogPath(f.w) }), nil, 2, "gate log cannot be read"},
		{"metrics that cannot be read", unreadable(func(f *closeFx) string { return record.GatelogMetricsPath(f.w) }), nil, 2, "metrics cannot be read"},
		{"a sensor that cannot be read", unreadable(func(f *closeFx) string { return record.StatefileSensorPath(f.w) }), nil, 2, "sensor"},
		{"no step file of the gates", drop(func(f *closeFx) string { return f.w.Root + "/" + closeStepDist }), nil, 2, "step file"},
		{"a story that cannot be read", unreadable(func(f *closeFx) string { return f.w.Root + "/" + closeStory }), nil, 2, "the story"},
		{"no commit to read", drop(func(f *closeFx) string { return f.w.Root + "/.git/refs/heads/main" }), nil, 2, "commit cannot be read"},
		{"an unknown flag", nil, []string{"--story", "x"}, 2, "unknown argument"},
		{"a flag twice", nil, []string{"--gate", "planning"}, 2, "given twice"},
		{"a flag with no value", nil, []string{"--root"}, 2, "needs a value"},
		{"a value that is a flag", nil, []string{"--verdict", "--root"}, 2, "outside its form"},
		{"a root that is not there", nil, []string{"--root", "none"}, 2, "--root none"},
	} {
		t.Run(k.name, func(t *testing.T) {
			f := closeWorld(t, "planning")
			if k.set != nil {
				k.set(f)
			}
			text := f.wantNothing(k.exit, k.says, k.more...)
			if strings.Contains(text, "close PASS") {
				t.Error("it says PASS")
			}
		})
	}
	t.Run("an unknown gate", func(t *testing.T) {
		f := closeWorld(t, "planning")
		f.gate = "nothing"
		f.wantNothing(2, "there is no gate")
	})
	t.Run("no gate is open", func(t *testing.T) { // the nearest case that passes
		f := closeWorld(t, "planning")
		drop(func(f *closeFx) string { return record.CheckpointDir(f.w) + "/OPEN" })(f)
		f.want(0, "close PASS")
	})
	t.Run("every reason at once", func(t *testing.T) {
		f := closeWorld(t, "planning")
		f.lead("13", resPending, "")
		f.lead("H1", resPending, "")
		f.verdict(map[string]string{"1": resFail})
		text := f.wantNothing(1, "fail=3 ")
		for _, id := range []string{"13", "H1", "26"} {
			if !strings.Contains(text, "GATE-RESULT "+id+" FAIL ") || !strings.Contains(text, "REMEDY "+id+" ") {
				t.Errorf("%s is hidden:\n%s", id, text)
			}
		}
	})
	t.Run("--root names the project", func(t *testing.T) {
		f := closeWorld(t, "planning")
		root := f.w.Root
		f.w.Root, f.w.Cwd = t.TempDir(), t.TempDir()
		if exit, text := f.close("--root", root); exit != 0 {
			t.Errorf("%d %s", exit, text)
		}
		f.w.Root = root
		f.entry()
	})
}

// The adjudicator's own FAIL ends the nonce; whatever else holds the gate keeps it open.
func TestCloseSoleFailVerdict(t *testing.T) {
	for _, k := range []struct {
		name   string
		gate   string
		set    func(f *closeFx) []string
		closes bool
	}{
		{"one check failed", "planning", func(f *closeFx) []string { f.verdict(map[string]string{"1": resFail}); return nil }, true},
		{"two did, and the budget cannot be judged", "planning", func(f *closeFx) []string {
			f.verdict(map[string]string{"1": resFail, "4": resFail})
			setRules(f.t, func(base.World, string, []string) base.Result { return base.Result{Exit: 2} }, ruleBudget, ruleLogEvidence)
			return nil
		}, true},
		{"at gate 3", GateImplementation3, func(f *closeFx) []string { f.verdict(map[string]string{"1": resFail}); return nil }, true},
		{"and a lead row is owed", "planning", func(f *closeFx) []string {
			f.verdict(map[string]string{"1": resFail})
			f.lead("13", resPending, "")
			return nil
		}, false},
		{"no escalations could be read", "planning", func(f *closeFx) []string {
			f.verdict(map[string]string{"1": resFail})
			_ = os.Remove(f.w.Root + "/" + pendingFile)
			return nil
		}, false},
		{"a waiver that nobody opened", "planning", func(f *closeFx) []string {
			f.verdict(map[string]string{"1": resFailWaived + " S4 gone"})
			return nil
		}, false},
		{"one of two is suppressed", "planning", func(f *closeFx) []string {
			f.verdict(map[string]string{"1": resFail, "4": resFail})
			return f.covered("S4 one", "SUPPRESSED (operator)", "1")
		}, false},
		{"no gate is open", "planning", func(f *closeFx) []string {
			f.verdict(map[string]string{"1": resFail})
			_ = os.Remove(record.CheckpointDir(f.w) + "/OPEN")
			return nil
		}, false},
	} {
		t.Run(k.name, func(t *testing.T) {
			f := closeWorld(t, k.gate)
			more := k.set(f)
			before := f.files()
			was := f.open()
			text := f.want(1, "GATE-RESULT 26 FAIL ", more...)
			redo := Command(ArmsVerb, "--gate", "planning")
			if k.gate == GateImplementation3 {
				redo = Command(TransitionVerb, "<story>", "3", "<flags>")
			}
			if says := strings.Contains(text, redo); says != k.closes || says == strings.Contains(text, Command(CloseVerb)) {
				t.Errorf("the remedy:\n%s", text)
			}
			if f.open() == (k.closes || !was) {
				t.Errorf("open: %v", f.open())
			}
			if k.closes {
				put(t, f.w, f.at(record.CheckpointDir(f.w))+"/OPEN", f.nonce+"\n")
			}
			if f.files() != before {
				t.Error("something else was written")
			}
		})
	}
	t.Run("a checkpoint that cannot be closed", func(t *testing.T) {
		f := closeWorld(t, "planning")
		f.verdict(map[string]string{"1": resFail})
		_, restore := f.failing("remove", "OPEN", 1, false)
		defer restore()
		f.wantNothing(2, Command(CloseVerb))
	})
}
