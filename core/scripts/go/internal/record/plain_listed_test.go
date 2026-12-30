package record

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/basetest"
)

// plainListedNone: nothing that is no plain file was opened.
func plainListedNone(t *testing.T, opened func() []string) {
	t.Helper()
	if got := opened(); len(got) != 0 {
		t.Errorf("opened %q", got)
	}
}

// A pipe among the layers, or a link to one, is a layer that cannot be read: there is no plan.
func TestGateslicePipeLayer(t *testing.T) {
	const layer = "---\nhooks: steps/gate-validation.md\ngate_types: [planning]\n---\n"
	for _, c := range []struct {
		name, at string
		make     func(t *testing.T, p string) // nil: a plain file
	}{
		{"a plain file", "extensions/p.md", nil},
		{"a pipe", "extensions/p.md", basetest.Pipe},
		{"a link to a pipe", "overrides/p.md", func(t *testing.T, p string) {
			basetest.Pipe(t, p+".pipe")
			if err := os.Symlink(p+".pipe", p); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		x := newWorld(t)
		skill := x.abs("core/skills/ai-dlc")
		x.put(skill+"/steps/gate-validation.md", gatesliceGate(gatesliceTestRows, "1", "2", "7", "9"))
		p := skill + "/" + c.at
		if c.make == nil {
			x.put(p, layer+gatesliceMark("Z")+"\n")
		} else {
			c.make(t, p)
		}
		var opened func() []string
		x.w, opened = basetest.PlainOnly(x.w)
		r, out, errOut := x.run(GatesliceVerb, "--root", x.w.Root, "--type", "planning")
		exit, says := 0, c.at+" -- checks Z\n"
		if c.make != nil {
			exit, says = 2, "gate-slice: FAIL -- "+p+" cannot be read: "
		}
		if r.Exit != exit || !strings.Contains(errOut, says) || (out == "") != (exit == 2) {
			t.Errorf("%s: exit %d, want %d and %q\n%s%s", c.name, r.Exit, exit, says, out, errOut)
		}
		plainListedNone(t, opened)
	}
}

// A pipe in the marker directory is no marker: alone it is no overlap, and a live marker after it still is one.
func TestPendingOverlapPipe(t *testing.T) {
	w, c := basetest.World(t)
	if err := os.MkdirAll(OutputDir(w), 0o755); err != nil {
		t.Fatal(err)
	}
	h, err := PendingMark(w, "recover", "s", "mine")
	if err != nil {
		t.Fatal(err)
	}
	c.SetAlive(501, w.Now().Add(-time.Hour))
	live := fmt.Sprintf("501 %d\n", w.Now().Unix())
	first, second := filepath.Join(PendingDir(w), "s.a.recover"), filepath.Join(PendingDir(w), "s.b.recover")

	transcriptWrite(t, first, live)
	watched, opened := basetest.PlainOnly(w)
	if !PendingOverlap(watched, h) {
		t.Error("a live marker is missed")
	}
	if err := os.Remove(first); err != nil {
		t.Fatal(err)
	}
	basetest.Pipe(t, first)
	if PendingOverlap(watched, h) {
		t.Error("a pipe counts as a marker")
	}
	transcriptWrite(t, second, live)
	if !PendingOverlap(watched, h) {
		t.Error("a live marker after a pipe is missed")
	}
	plainListedNone(t, opened)
}

// A pipe under a teammate's meta name is a meta file that cannot be read: the error for the whole set.
func TestTranscriptSubagentsPipe(t *testing.T) {
	for _, pipe := range []bool{false, true} {
		w, _ := basetest.World(t)
		tr := w.Root + "/s1.jsonl"
		first := TranscriptSubagentMetaPath(tr, "a1")
		if pipe {
			basetest.Pipe(t, first)
		} else {
			transcriptWrite(t, first, `{"toolUseId":"t1"}`)
		}
		transcriptWrite(t, TranscriptSubagentMetaPath(tr, "a2"), `{"toolUseId":"t2"}`)
		w, opened := basetest.PlainOnly(w)
		all, malformed, err := TranscriptSubagents(w, tr)
		switch {
		case !pipe && (err != nil || len(all) != 2 || all[0].ToolUseID != "t1" || len(malformed) != 0):
			t.Errorf("a plain file: %+v %v %v", all, malformed, err)
		case pipe && (err == nil || errors.Is(err, fs.ErrNotExist) || !strings.Contains(err.Error(), first+" is neither a plain file nor a directory") || all != nil || malformed != nil):
			t.Errorf("a pipe: %+v %v %v", all, malformed, err)
		}
		plainListedNone(t, opened)
	}
}

// A pipe under an authorization file's name could not be read, so what the decision releases is not known.
func TestDecReviewUsePipe(t *testing.T) {
	for _, pipe := range []bool{false, true} {
		x := newDec(t)
		x.seed(nil)
		f := filepath.Join(OutputPath(x.w, decAuthDir), "g"+decAuthSuffix)
		if pipe {
			basetest.Pipe(t, f)
		} else {
			x.put(f, "timed_decision: DP-7-1\n")
		}
		w, opened := basetest.PlainOnly(x.w)
		got, err := DecReviewUse(w, "DP-7-1")
		switch {
		case !pipe && (err != nil || !strings.Contains(got, "g"+decAuthSuffix)):
			t.Errorf("a plain file: %q %v", got, err)
		case pipe && (got != "" || err == nil || err.Error() != f+" could not be read"):
			t.Errorf("a pipe: %q %v", got, err)
		}
		plainListedNone(t, opened)
	}
}

// A pipe under a story file's name, or in the place of a view, cannot be read: the verbs name it and exit 2.
func TestSprintPipe(t *testing.T) {
	story := func(x *tw) string { return x.storyRel(3, "story-3-1-alpha.md") }
	view := func(*tw) string { return implView }
	for _, c := range []struct {
		name string
		tree func(t *testing.T) *tw
		verb string
		at   func(x *tw) string
		says string // what the verb prints while a plain file stands there
	}{
		{"edges, a story file", edgeTree, SprintEdgesVerb, story, "story-3-3\tstory-3-1\t"},
		{"check, a story file", func(t *testing.T) *tw { return storyTree(t) }, SprintCheckVerb, story, "PASS: 4 comparison(s) over 4 entries, 0 finding(s)"},
		{"edges, a view", edgeTree, SprintEdgesVerb, view, "story-3-3\tstory-3-1\t"},
		{"check, a view", func(t *testing.T) *tw { return storyTree(t) }, SprintCheckVerb, view, "PASS: 4 comparison(s) over 4 entries, 0 finding(s)"},
	} {
		x := c.tree(t)
		p := x.abs(c.at(x))
		var opened func() []string
		x.w, opened = basetest.PlainOnly(x.w)
		if r, out, errOut := x.run(c.verb); r.Exit != 0 || !strings.Contains(out, c.says) {
			t.Errorf("%s, plain: exit %d\n%s%s", c.name, r.Exit, out, errOut)
		}
		if err := os.Remove(p); err != nil {
			t.Fatal(err)
		}
		basetest.Pipe(t, p)
		if r, _, errOut := x.run(c.verb); r.Exit != 2 || !strings.Contains(errOut, c.verb+": cannot read "+p+": ") {
			t.Errorf("%s, a pipe: exit %d\n%s", c.name, r.Exit, errOut)
		}
		plainListedNone(t, opened)
	}
}

// sprintHeld is what every name under the output directory holds: a file its bytes, anything else its kind.
func sprintHeld(t *testing.T, x *tw) map[string]string {
	t.Helper()
	held := map[string]string{}
	err := filepath.WalkDir(x.abs(sprintOutput), func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if held[p] = d.Type().String(); d.Type().IsRegular() {
			held[p] = x.get(p)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return held
}

// A pipe in the place of any other file these verbs read by a fixed or a declared name cannot be read either: the verb
// names it, exits 2 and writes nothing. Each plain answer is one that only the file's own text gives.
func TestSprintPipeFixedFiles(t *testing.T) {
	const planner = "development_status:\n  epic-1: done\n"
	slot, moved, old := sprintSlotRel(SprintImplementation, 3), sprintBmadRel(SprintImplementation, 3), sprintLegacyRel(SprintImplementation, 3)
	const accepted = "ACCEPTED [story-3-2] status `parked-until-tuesday` counts as closed: " + sprintClosingFile + " declares it, and " + closingDefiner + " defines it"
	const declared = "fields status, title, points (--check: nothing will be written)"
	const contract = "/skills/ai-dlc/" + sprintContractName
	roll, check, derive := []string{SprintRollVerb, "--sprint", "4"}, []string{SprintCheckVerb, "--require-done"}, []string{SprintDeriveVerb, "--check"}
	closed := func(files ...string) func(t *testing.T) *tw { // a closed sprint 3 in one view, then path and text in turn
		return func(t *testing.T) *tw {
			x := newWorld(t)
			x.put(implView, viewText(3, "done"))
			for i := 0; i < len(files); i += 2 {
				x.put(files[i], files[i+1])
			}
			return x
		}
	}
	closing := func(t *testing.T) *tw {
		x := closingTree(t, "parked-until-tuesday")
		x.put(sprintClosingFile, closingOne)
		return x
	}
	fields := func(t *testing.T) *tw {
		x, _ := deriveTree(t)
		return x
	}
	for _, c := range []struct {
		name string
		tree func(t *testing.T) *tw
		run  []string
		at   string
		exit int    // with a plain file there
		says string // what the verb prints then, on either stream
	}{
		{"roll, the freeze slot", closed(slot, "sprint: 3\nstatus: done\n# edited\n"), roll, slot, 1, slot + " already exists and DIFFERS from the view it would freeze"},
		{"roll, the planner's moved file", closed(slot, planner, moved, planner+"# other\n"), roll, moved, 1, moved + ", already exists with DIFFERENT bytes"},
		{"roll, the freeze under the old spelling", closed(old, "sprint: 3\nstatus: other\n"), roll, old, 1, old + " already exists and DIFFERS from the view it would freeze"},
		{"check, the closing statuses", closing, check, sprintClosingFile, 0, accepted},
		{"check, the file that defines a closing status", closing, check, closingDefiner, 0, accepted},
		{"derive, the installed contract", fields, derive, ".claude" + contract, 1, declared},
		{"derive, the distribution's contract", func(t *testing.T) *tw {
			x := fields(t)
			x.put("core"+contract, x.get(".claude"+contract))
			if err := os.Remove(x.abs(".claude" + contract)); err != nil {
				t.Fatal(err)
			}
			return x
		}, derive, "core" + contract, 1, declared},
		{"derive, the declared story fields", fields, derive, "docs/fields.md", 1, declared},
	} {
		x := c.tree(t)
		p := x.abs(c.at)
		var opened func() []string
		x.w, opened = basetest.PlainOnly(x.w)
		if r, out, errOut := x.run(c.run[0], c.run[1:]...); r.Exit != c.exit || !strings.Contains(out+errOut, c.says) {
			t.Errorf("%s, plain: exit %d, want %d and %q\n%s%s", c.name, r.Exit, c.exit, c.says, out, errOut)
		}
		if err := os.Remove(p); err != nil {
			t.Fatal(err)
		}
		basetest.Pipe(t, p)
		before := sprintHeld(t, x)
		if r, out, errOut := x.run(c.run[0], c.run[1:]...); r.Exit != 2 || out != "" || !strings.HasPrefix(errOut, c.run[0]+": cannot read "+p+": ") {
			t.Errorf("%s, a pipe: exit %d\n%s%s", c.name, r.Exit, out, errOut)
		}
		if after := sprintHeld(t, x); !maps.Equal(after, before) {
			t.Errorf("%s, a pipe: the tree was written:\n%q\nbefore:\n%q", c.name, after, before)
		}
		plainListedNone(t, opened)
	}
}

// A pipe that carries a session's id is no transcript of it: this project's file, listed after it, is the one found.
func TestTranscriptLocatePipe(t *testing.T) {
	const id = "0a1b2c3d-aaaa-bbbb-cccc-000000000002"
	w, c := basetest.World(t)
	c.SetEnv("HOME", t.TempDir())
	first := filepath.Join(TranscriptProjectsDir(w), "-0", id+".jsonl")
	own := transcriptWrite(t, filepath.Join(TranscriptProjectsDir(w), TranscriptSlug(w.Root), id+".jsonl"), "{}\n")
	if first >= own {
		t.Fatalf("%s is not listed before %s", first, own)
	}
	transcriptWrite(t, first, "{}\n")
	var opened func() []string
	w, opened = basetest.PlainOnly(w)
	if _, err := TranscriptLocate(w, id); err == nil || !strings.HasPrefix(err.Error(), "2 transcripts") {
		t.Errorf("two plain files: %v", err)
	}
	if err := os.Remove(first); err != nil {
		t.Fatal(err)
	}
	basetest.Pipe(t, first)
	if got, err := TranscriptLocate(w, id); err != nil || got != own {
		t.Errorf("a pipe beside the file: %q %v, want %q", got, err, own)
	}
	plainListedNone(t, opened)
}
