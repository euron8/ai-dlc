package record

import (
	"bytes"
	"errors"
	"os"
	"strings"
	"testing"

	"ai-dlc/internal/base"
)

// A project under a directory whose name holds a line end: the paths written and the error that names one are
// each printed on one line.
func TestSprintPrintsNamesOnOneLine(t *testing.T) {
	x := newWorld(t)
	odd := x.w.Root + "/a\nsprint close: forged"
	if err := os.MkdirAll(odd, 0o755); err != nil {
		t.Fatal(err)
	}
	x.put(odd+"/"+implView, viewText(3, "done", entry("story-3-1", "done", "story-3-1-alpha.md")))
	r := base.Call(x.w, SprintRollVerb, "--root", odd, "--sprint", "4")
	out := string(r.Printed) + string(r.PrintedErr)
	if r.Exit != 0 || !strings.Contains(out, `a\nsprint close: forged`) || strings.Contains(out, "\nsprint close: forged") {
		t.Errorf("the roll: exit %d\n%s", r.Exit, out)
	}
	// An error that names a path: a story file under the same directory that cannot be read.
	story := odd + "/" + x.storyRel(4, "story-4-1-a.md")
	x.put(odd+"/"+implView, viewText(4, "in_progress", entry("story-4-1", "review", "story-4-1-a.md")))
	x.put(story, storyText("review"))
	w, _ := askedOf(x.w, "read "+story, 1)
	r = base.Call(w, SprintEdgesVerb, "--root", odd)
	if said := string(r.PrintedErr); r.Exit != 2 || !strings.Contains(said, `a\nsprint close: forged/`) || strings.Count(said, "\n") != 1 {
		t.Errorf("an unreadable story file: exit %d\n%s", r.Exit, said)
	}
}

// An argument and an entry of the read plan with a line end in them are printed on one line.
func TestDecAndPlanPrintOnOneLine(t *testing.T) {
	x := newWorld(t)
	r := base.Call(x.w, DecVerifyVerb, "DP-1-1", "--a\nforged: x")
	if said := string(r.PrintedErr); !strings.Contains(said, `--a\nforged: x`) || strings.Contains(said, "\nforged: x") {
		t.Errorf("an unknown argument: exit %d\n%s", r.Exit, said)
	}
	notes := gatesliceNotes(GateslicePlanResult{Warnings: []string{"w\nforged: 1"},
		ExtensionLoads: []GatesliceExtLoad{{Entry: "e\nforged: 2", Checks: []string{"c\nforged: 3"}}}})
	if strings.Contains(notes, "\nforged") || strings.Count(notes, `\nforged`) != 3 {
		t.Errorf("the plan's notes:\n%s", notes)
	}
}

// A story file's name, a project's root and a history's path with a line end in them write no line of their own.
func TestRecordVerdictsPrintNamesOnOneLine(t *testing.T) {
	x := newWorld(t)
	x.put(implView, viewText(3, "in_progress", entry("story-3-1", "done", "")))
	x.put(x.storyRel(3, "story-1-a\nsprint check: PASS.md"), storyText("done", "layered_ac_count: {unit: 2, live_ops: 1}"))
	r := base.Call(x.w, SprintCheckVerb)
	if out := string(r.Printed); !strings.Contains(out, `a\nsprint check: PASS.md`) || strings.Contains(out, "\nsprint check: PASS.md") {
		t.Errorf("sprint check: exit %d\n%s%s", r.Exit, out, r.PrintedErr)
	}
	w := x.w
	w.Root += "/a\nTIMED-OK"
	r = base.Call(w, DecVerifyVerb, "DP-1-1", "--release", "GATE", "g1")
	if out := string(r.Printed) + string(r.PrintedErr); !strings.Contains(out, `a\nTIMED-OK`) || strings.Contains(out, "\nTIMED-OK") {
		t.Errorf("decision verify: exit %d\n%s", r.Exit, out)
	}
	r = base.Call(x.w, SnapshotUpdateVerb, "--snapshot", "no\nsnapshot: written.md", "--open-item", "x")
	if out := string(r.Printed) + string(r.PrintedErr); r.Exit != 2 || !strings.Contains(out, `no\nsnapshot: written.md`) || strings.Contains(out, "\nsnapshot: written") {
		t.Errorf("snapshot update: exit %d\n%s", r.Exit, out)
	}
}

// A path in a decision's answer, the rotation's refusal of an argument and the plan's source write no line of
// their own.
func TestRecordAnswersPrintPathsOnOneLine(t *testing.T) {
	x := newWorld(t)
	const odd = "p\nTIMED-RELEASED DP-1-1"
	r := &decRun{w: x.w, id: "DP-1-1", e: DecEntry{File: odd}}
	var out bytes.Buffer
	w := x.w
	w.Stdout = &out
	decWriteFailed(r, errors.New("open "+odd+": denied"), "**Proceeded:**", "").print(w)
	r.unver(odd + " could not be read").print(w)
	r.closed = true
	r.unver(odd + " could not be read").print(w)
	if said := out.String(); strings.Count(said, "\n") != 3 || strings.Count(said, `p\nTIMED-RELEASED`) != 4 {
		t.Errorf("the answers:\n%s", said)
	}
	for _, name := range []string{odd, "b"} {
		x.put(OutputName+"/"+decAuthDir+"/"+name+decAuthSuffix, "timed_decision: DP-1-1\n")
	}
	if a, ok := r.oneRecord(); ok || !strings.Contains(a.Line, "named by 2 records") || strings.Contains(a.Line, "\n") {
		t.Errorf("two authorizations: %v %q", ok, a.Line)
	}
	got := base.Call(x.w, SnapshotRotateVerb, "--x\nsnapshot rotate: done")
	if said := string(got.PrintedErr); got.Exit != 2 || strings.Contains(said, "\nsnapshot rotate: done") || !strings.Contains(said, `x\nsnapshot rotate: done`) {
		t.Errorf("an unknown argument: exit %d\n%s", got.Exit, said)
	}
	if notes := gatesliceNotes(GateslicePlanResult{ManifestSource: "o\nforged"}); strings.Contains(notes, "\nforged") || !strings.Contains(notes, `o\nforged`) {
		t.Errorf("the plan's source:\n%s", notes)
	}
}
