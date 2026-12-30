package record

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

func TestSprintIDAnswers(t *testing.T) {
	for _, tc := range []struct {
		name       string
		impl, plan string
		exit       int
		out        string
		outcome    string
		errHas     string
	}{
		{name: "no view at all is a new project", out: "1\n", outcome: SprintOutcomeOK},
		{name: "in flight keeps the number", impl: viewText(7, "in_progress"), out: "7\n", outcome: SprintOutcomeOK},
		{name: "done gives the next", impl: viewText(7, "done"), plan: viewText(7, "done"), out: "8\n", outcome: SprintOutcomeOK},
		{name: "the implementation view decides", impl: viewText(7, "done"), plan: viewText(7, "in_progress"), out: "8\n", outcome: SprintOutcomeOK},
		{name: "planning view alone", plan: viewText(4, "review"), out: "4\n", outcome: SprintOutcomeOK},
		{name: "views disagree", impl: viewText(7, "done"), plan: viewText(6, "done"), exit: 1, outcome: SprintOutcomeViewsDisagree, errHas: "implementation=7, planning=6"},
		{name: "no sprint key is refused, not 1", impl: "status: done\n", exit: 1, outcome: SprintOutcomeNoSprintKey, errHas: "no top-level `sprint:` key"},
		{name: "no sprint key beside one that has it", impl: viewText(7, "done"), plan: "name: x\n", exit: 1, outcome: SprintOutcomeNoSprintKey, errHas: planView},
		{name: "a close block key is not the sprint", impl: "sprint_6_housekeeping:\n  envelope_status: done\n  status: done\nsprint: 7 # live\nstatus: active # note\n", out: "7\n", outcome: SprintOutcomeOK},
	} {
		for _, layout := range []string{"distribution", "installed"} {
			t.Run(tc.name+"/"+layout, func(t *testing.T) {
				var opts []basetest.Option
				if layout == "installed" {
					opts = append(opts, basetest.Installed())
				}
				x := newWorld(t, opts...)
				if tc.impl != "" {
					x.put(implView, tc.impl)
				}
				if tc.plan != "" {
					x.put(planView, tc.plan)
				}
				r, out, errOut := x.run(SprintIDVerb)
				wantExit(t, r, tc.exit, out, errOut)
				if out != tc.out {
					t.Fatalf("stdout %q, want %q", out, tc.out)
				}
				if r.Values["outcome"] != tc.outcome {
					t.Fatalf("outcome %q, want %q", r.Values["outcome"], tc.outcome)
				}
				if tc.exit == 0 && r.Values["sprint"]+"\n" != tc.out {
					t.Fatalf("Values[sprint] %q", r.Values["sprint"])
				}
				if tc.errHas != "" {
					wantHas(t, "stderr", errOut, tc.errHas)
				}
			})
		}
	}
}

func TestSprintIDUsageAndSchema(t *testing.T) {
	x := newWorld(t)
	if r, out, errOut := x.run(SprintIDVerb, "extra"); r.Exit != 2 || out != "" {
		t.Fatalf("an unknown argument: exit %d stdout %q stderr %q", r.Exit, out, errOut)
	}
	// A view that is a directory is not a view.
	if err := os.MkdirAll(x.abs(implView), 0o755); err != nil {
		t.Fatal(err)
	}
	if r, out, _ := x.run(SprintIDVerb); r.Exit != 0 || out != "1\n" {
		t.Fatalf("a directory in the view's place: exit %d stdout %q", r.Exit, out)
	}
	rel, _ := base.InLayout(x.w.Layout, sprintSchemaDist)
	x.put(rel, "{not json")
	r, out, errOut := x.run(SprintIDVerb)
	if r.Exit != 2 || out != "" {
		t.Fatalf("an unparsable schema: exit %d stdout %q", r.Exit, out)
	}
	wantHas(t, "stderr", errOut, rel)
	if err := os.Remove(x.abs(rel)); err != nil {
		t.Fatal(err)
	}
	if r, out, errOut := x.run(SprintIDVerb); r.Exit != 2 || out != "" || !strings.Contains(errOut, "cannot read the schema") {
		t.Fatalf("a missing schema: exit %d stdout %q stderr %q", r.Exit, out, errOut)
	}
}

func TestSprintTree(t *testing.T) {
	x := newWorld(t, basetest.In("a/b"))
	x.put(implView, viewText(5, "in_progress"))
	// From a subdirectory: the walk finds the root's view.
	if r, out, _ := x.run(SprintIDVerb); r.Exit != 0 || out != "5\n" {
		t.Fatalf("from a subdirectory: exit %d %q", r.Exit, out)
	}
	// A worktree nested in the checkout, with its own .git and no view: the enclosing view is not taken;
	// the project root is, which here is the same checkout, so move the World's root to tell them apart.
	nested := x.abs("wt/nested")
	x.put("wt/nested/.git", "gitdir: elsewhere\n")
	x.put("wt/nested/sub/keep", "")
	w := x.w
	w.Cwd = filepath.Join(nested, "sub")
	w.FS = base.OSFS(w.Cwd)
	if got, _ := SprintTree(w, ""); got != w.Root {
		t.Fatalf("nested worktree with no view: tree %s, want the project root %s", got, w.Root)
	}
	other := x.abs("elsewhere")
	x.put("elsewhere/"+implView, viewText(9, "in_progress"))
	w.Root = other
	if got, _ := SprintTree(w, ""); got != other {
		t.Fatalf("nested worktree with no view: tree %s, want %s", got, other)
	}
	// A view of its own wins.
	x.put("wt/nested/"+planView, viewText(2, "in_progress"))
	if got, _ := SprintTree(w, ""); got != nested {
		t.Fatalf("nested worktree with a view: tree %s, want %s", got, nested)
	}
	// --root is taken against where the caller stands.
	if got, err := SprintTree(w, "../x"); err != nil || got != filepath.Join(nested, "x") {
		t.Fatalf("relative --root: %s %v", got, err)
	}
	// --root is the directory the system resolves: a ".." after a link climbs from where the link leads,
	// and a path that does not resolve is an error, never a tree.
	x.put("far/deep/keep", "")
	x.put("far/view/keep", "")
	if err := os.Symlink(x.abs("far/deep"), filepath.Join(nested, "lnk")); err != nil {
		t.Fatal(err)
	}
	if got, err := SprintTree(w, "../lnk/../view"); err != nil || got != x.abs("far/view") {
		t.Fatalf("--root through a link: %s %v", got, err)
	}
	// A tree not there yet is named where the system resolves it, a trailing slash or not: a verb that
	// makes it makes it there.
	for _, spelled := range []string{"../lnk/../new/deep", "../lnk/../new/deep/"} {
		if got, err := SprintTree(w, spelled); err != nil || got != x.abs("far/new/deep") {
			t.Fatalf("--root %s: %s %v", spelled, got, err)
		}
	}
	if got, err := SprintTree(w, "../absent/../x"); err == nil {
		t.Fatalf("--root through a directory that does not exist: %s", got)
	}
	w.Root = x.w.Root
	x.w = w
	if r, out, _ := x.run(SprintIDVerb, "--root", "../../../elsewhere"); r.Exit != 0 || out != "9\n" {
		t.Fatalf("--root relative to the caller: exit %d %q", r.Exit, out)
	}
}

func TestSprintRollEndToEnd(t *testing.T) {
	x := newWorld(t)
	// Creation seeds the implementation view only.
	r, out, errOut := x.run(SprintRollVerb, "--sprint", "3", "--name", `the "third" \ one`, "--variant", "full", "--intensity", "high")
	wantExit(t, r, 0, out, errOut)
	if x.exists(planView) {
		t.Fatal("creation wrote the planning view")
	}
	f, found, err := SprintRead(x.w, x.w.Root, SprintImplementation)
	if err != nil || !found {
		t.Fatalf("read back: %v %v", found, err)
	}
	if f.Sprint != 3 || f.Name != `the "third" \ one` || f.Variant != "full" || f.Intensity != "high" || f.Status != "in_progress" || f.StoriesState != SprintEmpty {
		t.Fatalf("the new file reads back as %+v", f)
	}
	// Not done: refused, nothing written.
	before := x.get(implView)
	r, out, errOut = x.run(SprintRollVerb, "--sprint", "4")
	wantExit(t, r, 1, out, errOut)
	wantHas(t, "stderr", errOut, "not closed")
	wantHas(t, "stderr", errOut, "NOTHING was written")
	if x.get(implView) != before || out != "" {
		t.Fatal("a refused roll wrote or printed")
	}
	// Close it (CRLF view, to see the freeze keep the bytes), add a planning view, roll.
	closed := "sprint: 3\r\nstatus: done\r\nstories:\r\n"
	x.put(implView, closed)
	x.put(planView, closed)
	r, out, errOut = x.run(SprintRollVerb, "--sprint", "4")
	wantExit(t, r, 0, out, errOut)
	wantHas(t, "stdout", out, "rolled forward to sprint 4")
	for _, v := range SprintViews {
		if got := x.get(sprintSlotRel(v, 3)); got != closed {
			t.Fatalf("%s freeze is %q, want the closed view's bytes", v, got)
		}
		if f, _, _ := SprintRead(x.w, x.w.Root, v); f.Sprint != 4 || f.Status != "in_progress" {
			t.Fatalf("%s view after the roll: %+v", v, f)
		}
		ff, at, found, err := SprintFrozen(x.w, x.w.Root, v, 3)
		if err != nil || !found || ff.Sprint != 3 || !strings.HasSuffix(at, sprintSlotRel(v, 3)) {
			t.Fatalf("SprintFrozen: %v %v %s %+v", err, found, at, ff)
		}
	}
	// A second roll is a no-op.
	after := x.get(implView)
	r, out, errOut = x.run(SprintRollVerb, "--sprint", "4")
	wantExit(t, r, 0, out, errOut)
	wantHas(t, "stdout", out, "already at sprint 4 (no-op)")
	if x.get(implView) != after {
		t.Fatal("a second roll rewrote the view")
	}
	// Backward is refused.
	r, _, errOut = x.run(SprintRollVerb, "--sprint", "2")
	if r.Exit != 1 || !strings.Contains(errOut, "AHEAD of the target") {
		t.Fatalf("a backward roll: exit %d %s", r.Exit, errOut)
	}
	if r, _, _ := x.run(SprintRollVerb, "--sprint", "x"); r.Exit != 2 {
		t.Fatalf("a sprint that is not a number: exit %d", r.Exit)
	}
}

func TestSprintRollFailedWriteThenRerun(t *testing.T) {
	x := newWorld(t)
	closed := viewText(3, "done")
	x.put(implView, closed)
	x.put(planView, closed)
	real := x.w.FS
	x.w.FS = &failFS{FS: real, fail: planView}
	r, out, errOut := x.run(SprintRollVerb, "--sprint", "4")
	wantExit(t, r, 2, out, errOut)
	wantHas(t, "stderr", errOut, "the earlier writes are in place")
	if got := x.get(planView); got != closed {
		t.Fatalf("the failed write changed the planning view: %q", got)
	}
	// Half-rolled: the id refuses (the views disagree); a re-run completes it.
	x.w.FS = real
	if r, _, _ := x.run(SprintIDVerb); r.Exit != 1 {
		t.Fatalf("half-rolled tree: sprint id exit %d", r.Exit)
	}
	r, out, errOut = x.run(SprintRollVerb, "--sprint", "4")
	wantExit(t, r, 0, out, errOut)
	if r, out, _ := x.run(SprintIDVerb); r.Exit != 0 || out != "4\n" {
		t.Fatalf("after the re-run: exit %d %q", r.Exit, out)
	}
	if x.get(sprintSlotRel(SprintPlanning, 3)) != closed {
		t.Fatal("the re-run did not freeze the planning view")
	}
}

func TestSprintRollRefusals(t *testing.T) {
	closed := viewText(3, "done")
	bmad := "development_status:\n  epic-1: done\n"
	for _, tc := range []struct {
		name   string
		seed   func(x *tw)
		exit   int
		errHas string
		check  func(t *testing.T, x *tw)
	}{
		{name: "a freeze that differs", seed: func(x *tw) { x.put(sprintSlotRel(SprintImplementation, 3), "sprint: 3\nstatus: done\n# edited\n") }, exit: 1, errHas: "DIFFERS from the view"},
		{name: "an equal freeze is honoured", seed: func(x *tw) { x.put(sprintSlotRel(SprintImplementation, 3), closed) }},
		{name: "an old-spelling freeze is honoured, no second archive", seed: func(x *tw) { x.put(sprintLegacyRel(SprintImplementation, 3), closed) },
			check: func(t *testing.T, x *tw) {
				if x.exists(sprintSlotRel(SprintImplementation, 3)) {
					t.Fatal("a second archive was written beside the old-spelling freeze")
				}
			}},
		{name: "an old-spelling freeze that differs", seed: func(x *tw) { x.put(sprintLegacyRel(SprintImplementation, 3), "sprint: 3\nstatus: other\n") }, exit: 1, errHas: "DIFFERS"},
		{name: "a planner's file in the slot is moved", seed: func(x *tw) { x.put(sprintSlotRel(SprintImplementation, 3), bmad) },
			check: func(t *testing.T, x *tw) {
				if x.get(sprintBmadRel(SprintImplementation, 3)) != bmad || x.get(sprintSlotRel(SprintImplementation, 3)) != closed {
					t.Fatal("the planner's file was not moved aside and the freeze written")
				}
			}},
		{name: "a planner's file equal to the moved one is removed", seed: func(x *tw) {
			x.put(sprintSlotRel(SprintImplementation, 3), bmad)
			x.put(sprintBmadRel(SprintImplementation, 3), bmad)
		}, check: func(t *testing.T, x *tw) {
			if x.get(sprintSlotRel(SprintImplementation, 3)) != closed {
				t.Fatal("the freeze was not written")
			}
		}},
		{name: "a planner's file with a differing target", seed: func(x *tw) {
			x.put(sprintSlotRel(SprintImplementation, 3), bmad)
			x.put(sprintBmadRel(SprintImplementation, 3), bmad+"# other\n")
		}, exit: 1, errHas: "DIFFERENT bytes"},
		{name: "the slot is a directory", seed: func(x *tw) { x.put(sprintSlotRel(SprintImplementation, 3)+"/x", "") }, exit: 1, errHas: "is not a file"},
		{name: "the slot's parent is a file", seed: func(x *tw) { x.put(filepath.Dir(sprintSlotRel(SprintImplementation, 3)), "") }, exit: 1, errHas: "is not a directory"},
		{name: "a view with no sprint key beside one behind", seed: func(x *tw) { x.put(planView, "status: done\n") }, exit: 1, errHas: "no top-level `sprint:` key"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			x := newWorld(t)
			x.put(implView, closed)
			tc.seed(x)
			planBefore := ""
			if x.exists(planView) {
				planBefore = x.get(planView)
			}
			r, out, errOut := x.run(SprintRollVerb, "--sprint", "4")
			wantExit(t, r, tc.exit, out, errOut)
			if tc.exit != 0 {
				wantHas(t, "stderr", errOut, tc.errHas)
				if !strings.Contains(errOut, "Remedy:") && !strings.Contains(errOut, "Restore `sprint: <N>`") {
					t.Fatalf("the refusal names no remedy:\n%s", errOut)
				}
				if x.get(implView) != closed || (planBefore != "" && x.get(planView) != planBefore) {
					t.Fatal("a refused roll wrote a view")
				}
				return
			}
			if f, _, _ := SprintRead(x.w, x.w.Root, SprintImplementation); f.Sprint != 4 {
				t.Fatalf("the view was not rolled: %+v", f)
			}
			if tc.check != nil {
				tc.check(t, x)
			}
		})
	}
}

func TestSprintClose(t *testing.T) {
	x := newWorld(t)
	if r, _, errOut := x.run(SprintCloseVerb, "--evidence", "e"); r.Exit != 1 || !strings.Contains(errOut, "no status file exists to close") {
		t.Fatalf("no view: exit %d %s", r.Exit, errOut)
	}
	if r, _, _ := x.run(SprintCloseVerb); r.Exit != 2 {
		t.Fatalf("no evidence: exit %d", r.Exit)
	}
	impl := viewText(3, "in_progress", entry("story-3-1", "done", "", "deferred_acs: []"))
	plan := viewText(3, "in_progress", entry("story-3-1", "done", "", "deferred_acs: [AC5]"))
	x.put(implView, impl)
	x.put(planView, plan)
	// An id owed in the planning view only: neither view is written.
	r, out, errOut := x.run(SprintCloseVerb, "--evidence", "e")
	wantExit(t, r, 1, out, errOut)
	wantHas(t, "stderr", errOut, "[planning/story-3-1] deferred_acs AC5")
	if x.get(implView) != impl || x.get(planView) != plan {
		t.Fatal("a refused close wrote a view")
	}
	// An unreadable value is owed too.
	x.put(planView, viewText(3, "in_progress", entry("story-3-1", "done", "", "deferred_acs:")))
	if r, _, errOut := x.run(SprintCloseVerb, "--evidence", "e"); r.Exit != 1 || !strings.Contains(errOut, "unreadable") {
		t.Fatalf("a block-list deferred_acs: exit %d %s", r.Exit, errOut)
	}
	// Another sprint than the one named.
	x.put(planView, impl)
	if r, _, errOut := x.run(SprintCloseVerb, "--evidence", "e", "--sprint", "4"); r.Exit != 1 || !strings.Contains(errOut, "asked for sprint 4") || x.get(implView) != impl {
		t.Fatalf("sprint mismatch: exit %d %s", r.Exit, errOut)
	}
	// No status line in one view: neither is written.
	x.put(planView, "sprint: 3\n  status: indented\n")
	if r, _, errOut := x.run(SprintCloseVerb, "--evidence", "e"); r.Exit != 1 || !strings.Contains(errOut, "No `status:` line with a value was found") || x.get(implView) != impl {
		t.Fatalf("no status line: exit %d %s", r.Exit, errOut)
	}
	// The close, on a CRLF view with no last newline in the other.
	crlf := strings.ReplaceAll(impl, "\n", "\r\n")
	x.put(implView, crlf)
	x.put(planView, impl)
	evidence := `gate "3" passed \ retro`
	r, out, errOut = x.run(SprintCloseVerb, "--evidence", evidence, "--sprint", "3", "--closed-at", "2030-01-02", "--retro-doc", "retro.md")
	wantExit(t, r, 0, out, errOut)
	got := x.get(implView)
	if strings.Contains(strings.ReplaceAll(got, "\r\n", ""), "\n") || !strings.Contains(got, "\r\n") {
		t.Fatalf("the CRLF view did not keep its line endings: %q", got)
	}
	for _, v := range SprintViews {
		f, _, _ := SprintRead(x.w, x.w.Root, v)
		if f.Status != "done" || len(f.Housekeeping) != 1 || f.Housekeeping[0].Sprint != 3 {
			t.Fatalf("%s after close: %+v", v, f)
		}
		hk := f.Housekeeping[0].Fields
		if hk["closure_evidence"] != evidence || hk["envelope_status"] != "done" || hk["closed_at"] != "2030-01-02" || hk["retro_doc"] != "retro.md" {
			t.Fatalf("%s close block reads back as %v", v, hk)
		}
		if len(f.Entries) != 1 || f.Entries[0].Fields["status"] != "done" {
			t.Fatalf("%s: the close changed an entry: %+v", v, f.Entries)
		}
	}
	// A second close with the same inputs writes nothing.
	a, b := x.get(implView), x.get(planView)
	r, out, errOut = x.run(SprintCloseVerb, "--evidence", evidence, "--sprint", "3", "--closed-at", "2030-01-02", "--retro-doc", "retro.md")
	wantExit(t, r, 0, out, errOut)
	wantHas(t, "stdout", out, "no-op")
	if x.get(implView) != a || x.get(planView) != b {
		t.Fatal("a second close rewrote a view")
	}
	// Other evidence replaces the block; never a second one.
	x.run(SprintCloseVerb, "--evidence", "other")
	if f, _, _ := SprintRead(x.w, x.w.Root, SprintImplementation); len(f.Housekeeping) != 1 || f.Housekeeping[0].Fields["closure_evidence"] != "other" {
		t.Fatalf("a re-close: %+v", f.Housekeeping)
	}
	if n, _ := SprintNext(x.w, x.w.Root); n != 4 {
		t.Fatalf("after close the next sprint is %d", n)
	}
	if n, has, _ := SprintOnDisk(x.w, x.w.Root); !has || n != 3 {
		t.Fatalf("after close the sprint on disk is %d %v", n, has)
	}
}

// storyTree seeds sprint 3 with two stories in both views.
func storyTree(t *testing.T, opts ...basetest.Option) *tw {
	x := newWorld(t, opts...)
	v := viewText(3, "in_progress",
		entry("story-3-1", "review", "story-3-1-alpha.md"),
		entry("story-3-2", "done", "story-3-2-beta.md", "deferred_acs: [AC2]"))
	x.put(implView, v)
	x.put(planView, v)
	x.put(x.storyRel(3, "story-3-1-alpha.md"), storyText("review"))
	x.put(x.storyRel(3, "story-3-2-beta.md"), storyText("done"))
	return x
}

func TestSprintCheck(t *testing.T) {
	x := storyTree(t)
	var asked []string
	basetest.Stub(t, sprintDefersVerb, func(w base.World, args []string) base.Result {
		asked = append(asked, strings.Join(args, " "))
		return base.Result{Values: map[string]string{"defer_ids": "AC2\nAC9"}}
	})
	r, out, errOut := x.run(SprintCheckVerb)
	wantExit(t, r, 0, out, errOut)
	if r.Values["outcome"] != SprintOutcomePass {
		t.Fatalf("outcome %q", r.Values["outcome"])
	}
	wantHas(t, "stdout", out, "PASS: 4 comparison(s) over 4 entries, 0 finding(s)")
	wantHas(t, "stdout", out, "DEFERRED [story-3-2] status `done`, 1 AC(s) still owed")
	wantHas(t, "stdout", out, "REPORT [story-3-2] `done` with 1 AC(s) carrying `defers_to` in story-3-2-beta.md that `deferred_acs` does not list: AC9")
	want := "--list-defers " + x.abs(x.storyRel(3, "story-3-2-beta.md"))
	if len(asked) != 2 || asked[0] != want {
		t.Fatalf("the upward call was made as %q, want %q twice", asked, want)
	}

	// --require-done: review is a finding with its remedy.
	r, out, _ = x.run(SprintCheckVerb, "--require-done")
	if r.Exit != 1 || r.Values["outcome"] != SprintOutcomeFindings || len(r.Findings) != 2 {
		t.Fatalf("--require-done: exit %d outcome %q findings %v", r.Exit, r.Values["outcome"], r.Findings)
	}
	if f := r.Findings[0]; f.Rule != SprintCheckRule || !strings.HasSuffix(f.Path, implView) || f.Line != 4 || !strings.Contains(f.Text, "NOT DONE") || !strings.Contains(f.Text, "closing writer") {
		t.Fatalf("the finding: %+v", f)
	}

	// A status mismatch.
	x.put(x.storyRel(3, "story-3-1-alpha.md"), "# Story\n\n**"+"Status"+":** done \u2014 after review\n")
	r, out, _ = x.run(SprintCheckVerb)
	if r.Exit != 1 || !strings.Contains(r.Findings[0].Text, "STATUS MISMATCH: story-3-1-alpha.md says `done`") {
		t.Fatalf("mismatch: exit %d %v\n%s", r.Exit, r.Findings, out)
	}

	// --story narrows: the sibling's mismatch does not leak in.
	r, out, errOut = x.run(SprintCheckVerb, "--story", "3-2")
	wantExit(t, r, 0, out, errOut)
	wantHas(t, "stdout", out, "--story 3-2 only (story-3-2)")
	wantHas(t, "stdout", out, "PASS: 2 comparison(s) over 2 entries")
	// An index is never matched against a key as written: story-3-2 is index 3-2, and "2" names no story file.
	r, out, _ = x.run(SprintCheckVerb, "--story", "2")
	if r.Exit != 1 || r.Values["outcome"] != SprintOutcomeComparedNothing {
		t.Fatalf("--story 2: exit %d outcome %q\n%s", r.Exit, r.Values["outcome"], out)
	}
	if r, _, _ := x.run(SprintCheckVerb, "--story", "a b"); r.Exit != 2 {
		t.Fatalf("an unreadable --story: exit %d", r.Exit)
	}
}

func TestSprintCheckUpwardFailureDoesNotMoveTheExit(t *testing.T) {
	for _, tc := range []struct {
		name string
		stub func(w base.World, args []string) base.Result
		has  string
	}{
		{name: "not built", has: "exit 2: " + sprintDefersVerb + ": not built"},
		{name: "exit 1", stub: func(w base.World, args []string) base.Result {
			w.Stderr.Write([]byte("an unclosed fence\nmore\n"))
			return base.Result{Exit: 1}
		}, has: "exit 1: an unclosed fence"},
		{name: "exit 2", stub: func(w base.World, args []string) base.Result { return base.Result{Exit: 2} }, has: "exit 2: no message"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			x := storyTree(t)
			if tc.stub != nil {
				basetest.Stub(t, sprintDefersVerb, tc.stub)
			}
			r, out, errOut := x.run(SprintCheckVerb)
			wantExit(t, r, 0, out, errOut)
			wantHas(t, "stdout", out, "REPORT [story-3-2] `done` and the `defers_to` listing of story-3-2-beta.md failed, so no id was compared: "+tc.has)
		})
	}
}

func TestSprintCheckOutcomes(t *testing.T) {
	// No view: compared nothing, never a pass.
	x := newWorld(t)
	r, out, _ := x.run(SprintCheckVerb)
	if r.Exit != 1 || r.Values["outcome"] != SprintOutcomeComparedNothing || len(r.Findings) != 1 {
		t.Fatalf("no view: exit %d outcome %q\n%s", r.Exit, r.Values["outcome"], out)
	}
	// A freshly rolled sprint: compared nothing, no finding about the block.
	x.run(SprintRollVerb, "--sprint", "3")
	r, out, _ = x.run(SprintCheckVerb)
	if r.Exit != 1 || r.Values["outcome"] != SprintOutcomeComparedNothing || !strings.Contains(out, "a freshly rolled sprint") {
		t.Fatalf("fresh roll: exit %d outcome %q\n%s", r.Exit, r.Values["outcome"], out)
	}
	// The list form is a finding, not "no stories".
	x.put(implView, "sprint: 3\nstatus: in_progress\nstories:\n  - id: story-3-1\n    status: done\n")
	r, out, _ = x.run(SprintCheckVerb)
	if r.Exit != 1 || r.Values["outcome"] != SprintOutcomeFindings || !strings.Contains(r.Findings[0].Text, "LIST form") {
		t.Fatalf("list form: exit %d outcome %q\n%s", r.Exit, r.Values["outcome"], out)
	}
	// Views that disagree on the sprint.
	x.put(implView, viewText(3, "in_progress"))
	x.put(planView, viewText(2, "in_progress"))
	r, out, _ = x.run(SprintCheckVerb)
	if r.Exit != 1 || r.Values["outcome"] != SprintOutcomeViewsDisagree || len(r.Findings) != 1 {
		t.Fatalf("views disagree: exit %d outcome %q\n%s", r.Exit, r.Values["outcome"], out)
	}
	// Named with --sprint, the view of that sprint is compared and the other is not.
	if r, out, _ = x.run(SprintCheckVerb, "--sprint", "3"); !strings.Contains(out, "holds sprint 2, not 3: not compared") {
		t.Fatalf("--sprint 3: exit %d\n%s", r.Exit, out)
	}

	// Findings per entry: duplicate key, no status, no file, ambiguous, misindented deferred_acs, views that disagree.
	y := newWorld(t)
	y.put(implView, viewText(3, "in_progress",
		entry("story-3-1", "review", ""),
		entry("story-3-1", "review", ""),
		"  story-3-2:\n    file: x.md\n",
		entry("story-3-9", "review", "gone.md"),
		entry("story-3-4", "done", "story-3-4-a.md", "deferred_acs:", "  - AC1"),
		entry("story-3-5", "done", "story-3-5-a.md")))
	y.put(planView, viewText(3, "in_progress", entry("story-3-5", "review", "story-3-5-a.md", "deferred_acs: [AC1]")))
	y.put(y.storyRel(3, "story-1-a.md"), storyText("review"))
	y.put(y.storyRel(3, "story-1-b.md"), storyText("review"))
	y.put(y.storyRel(3, "story-10-c.md"), storyText("review"))
	y.put(y.storyRel(3, "story-3-4-a.md"), storyText("done"))
	y.put(y.storyRel(3, "story-3-5-a.md"), storyText("done", "layered_ac_count: {unit: 2, live_ops: 1, manual_operator: 2}"))
	r, out, _ = y.run(SprintCheckVerb)
	if r.Exit != 1 {
		t.Fatalf("exit %d\n%s", r.Exit, out)
	}
	var all []string
	for _, f := range r.Findings {
		all = append(all, f.Text)
	}
	text := strings.Join(all, "\n")
	for _, want := range []string{
		"[implementation/story-3-1] resolves to 2 story files (story-1-a.md, story-1-b.md): ambiguous id.",
		"[implementation/story-3-1] duplicate story key (lines 4 and 6)",
		"[implementation/story-3-2] entry carries no `status:` field",
		"[implementation/story-3-9] names no readable story file (declared `file: gone.md`",
		"run `scripts/ai-dlc/go/ai-dlc sync artifact-paths`",
		"[implementation/story-3-4] `deferred_acs` is not one single-line inline list",
		"[planning/story-3-5] STATUS MISMATCH",
		"[story-3-5] the two views disagree: implementation=`done`, planning=`review`",
		"[story-3-5] the two views disagree on `deferred_acs`: implementation=`[]`, planning=`[AC1]`",
	} {
		wantHas(t, "findings", text, want)
	}
	wantHas(t, "stdout", out, "REPORT [story-3-5] `done` with 3 live_ops/manual_operator AC(s) in story-3-5-a.md and no `deferred_acs` field")
}

func TestSprintStoryAbsent(t *testing.T) {
	lead := storyTree(t)
	// A story worktree that branched before story-3-2 was added.
	wt := "wt"
	v := viewText(3, "in_progress", entry("story-3-1", "review", "story-3-1-alpha.md"))
	lead.put(wt+"/"+implView, v)
	lead.put(wt+"/"+lead.storyRel(3, "story-3-1-alpha.md"), storyText("review"))
	for _, verb := range []string{SprintCheckVerb, SprintDeriveVerb} {
		r, out, errOut := lead.run(verb, "--root", wt, "--story", "story-3-2-beta.md", "--lead-root", ".")
		wantExit(t, r, 0, out, errOut)
		if r.Status != "SKIP" || r.Reason != SprintOutcomeStoryAbsent || r.Values["outcome"] != SprintOutcomeStoryAbsent {
			t.Fatalf("%s: status %q reason %q outcome %q\n%s", verb, r.Status, r.Reason, r.Values["outcome"], out)
		}
		wantHas(t, "stdout", out, "SKIPPED reason=story-absent")
		// Absent from both: no skip.
		r, out, _ = lead.run(verb, "--root", wt, "--story", "story-3-9-none.md", "--lead-root", ".")
		if r.Status != "" || r.Exit != 1 || !strings.Contains(out, "absent from both, which is no SKIP") {
			t.Fatalf("%s absent from both: exit %d status %q\n%s", verb, r.Exit, r.Status, out)
		}
		// No lead checkout named: no skip.
		r, _, _ = lead.run(verb, "--root", wt, "--story", "story-3-2-beta.md")
		if r.Status != "" || r.Exit != 1 {
			t.Fatalf("%s with no lead root: exit %d status %q", verb, r.Exit, r.Status)
		}
		// Present here: compared, not skipped.
		r, out, _ = lead.run(verb, "--root", wt, "--story", "story-3-1-alpha.md", "--lead-root", ".")
		if r.Status != "" || r.Exit != 0 {
			t.Fatalf("%s present: exit %d status %q\n%s", verb, r.Exit, r.Status, out)
		}
	}
	if r, _, _ := lead.run(SprintCheckVerb, "--lead-root", "."); r.Exit != 2 {
		t.Fatalf("--lead-root with no --story: exit %d", r.Exit)
	}
	// Story files that cannot be listed: whether the story is there is not known, so it is not absent.
	if os.Getuid() == 0 {
		t.Skip("the superuser lists every directory")
	}
	dir := filepath.Dir(lead.abs(wt + "/" + lead.storyRel(3, "story-3-1-alpha.md")))
	if err := os.Chmod(dir, 0o111); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(dir, 0o755) })
	for _, verb := range []string{SprintCheckVerb, SprintDeriveVerb} {
		r, out, _ := lead.run(verb, "--root", wt, "--story", "story-3-2-beta.md", "--lead-root", ".")
		if r.Exit != 2 || r.Status != "" {
			t.Errorf("%s, story files that cannot be listed: exit %d status %q\n%s", verb, r.Exit, r.Status, out)
		}
	}
}

const fieldsDecl = "# Story fields\n\n```\nfield: title\nfield: points\n```\n"

func deriveTree(t *testing.T, opts ...basetest.Option) (*tw, string) {
	x := newWorld(t, opts...)
	view := "sprint: 3\r\nstatus: in_progress\r\nstories:\r\n" +
		"  story-3-1:\r\n    status: draft          # hand note\r\n    title: old\r\n    file: story-3-1-alpha.md\r\n" +
		"  story-3-2:\r\n    status: done\r\n    file: story-3-2-beta.md\r\n    notes: |\r\n      kept: as is\r\n"
	x.put(implView, view)
	x.put(planView, strings.ReplaceAll(view, "\r\n", "\n")+"# no last newline")
	x.put(x.storyRel(3, "story-3-1-alpha.md"), storyText("review", "title: \"Fix: the thing\"", "points: 3"))
	x.put(x.storyRel(3, "story-3-2-beta.md"), storyText("done"))
	x.put(".claude/skills/ai-dlc/"+sprintContractName, "x: 1\nconsumer_story_fields_file: docs/fields.md  \n")
	x.put("docs/fields.md", fieldsDecl)
	return x, view
}

func TestSprintDerive(t *testing.T) {
	x, view := deriveTree(t)
	plan := x.get(planView)
	// --check writes nothing.
	r, out, errOut := x.run(SprintDeriveVerb, "--check")
	wantExit(t, r, 1, out, errOut)
	if x.get(implView) != view || x.get(planView) != plan {
		t.Fatal("--check wrote")
	}
	if r.Values["outcome"] != SprintOutcomeFindings || len(r.Findings) != 4 || r.Findings[0].Rule != SprintDeriveRule {
		t.Fatalf("--check: outcome %q findings %v", r.Values["outcome"], r.Findings)
	}
	wantHas(t, "stdout", out, "fields status, title, points (--check: nothing will be written)")
	wantHas(t, "stdout", out, "4 drifted key(s) over 2 stories, 2 entries declared; NOTHING was written.")
	// The write: only the value tokens move.
	r, out, errOut = x.run(SprintDeriveVerb)
	wantExit(t, r, 0, out, errOut)
	wantHas(t, "stdout", out, "PASS: 4 value(s) written over 2 stories, 2 entries declared")
	want := strings.Replace(view, "status: draft          # hand note", "status: review          # hand note", 1)
	want = strings.Replace(want, "title: old", `title: "Fix: the thing"`, 1)
	if got := x.get(implView); got != want {
		t.Fatalf("the implementation view after the write:\n%q\nwant\n%q", got, want)
	}
	if got := x.get(planView); !strings.HasSuffix(got, "# no last newline") || strings.Contains(got, "\r") || !strings.Contains(got, "status: review          # hand note") {
		t.Fatalf("the planning view after the write: %q", got)
	}
	// A field the entry lacks (points) was not added; the value reads back as itself.
	f, _, _ := SprintRead(x.w, x.w.Root, SprintImplementation)
	if f.Entries[0].Fields["title"] != "Fix: the thing" || f.Entries[0].Fields["points"] != "" {
		t.Fatalf("read back: %v", f.Entries[0].Fields)
	}
	r, out, errOut = x.run(SprintDeriveVerb, "--check")
	wantExit(t, r, 0, out, errOut)
	wantHas(t, "stdout", out, "PASS: 0 drifted key(s) over 2 stories, 2 entries declared")
}

func TestSprintDeriveOneStoryAndDeclarations(t *testing.T) {
	x, view := deriveTree(t)
	x.put(x.storyRel(3, "story-3-2-beta.md"), storyText("review"))
	r, out, errOut := x.run(SprintDeriveVerb, "--story", "story-3-2")
	wantExit(t, r, 0, out, errOut)
	want := strings.Replace(view, "status: done", "status: review", 1)
	if got := x.get(implView); got != want {
		t.Fatalf("--story moved another entry:\n%q", got)
	}
	// A value that does not read back as itself is refused and nothing is written for that key.
	x.put(x.storyRel(3, "story-3-1-alpha.md"), storyText("draft", `title: 'Fix: say "hi"'`))
	x.put(x.storyRel(3, "story-3-2-beta.md"), storyText("done"))
	prior := x.get(implView)
	r, out, _ = x.run(SprintDeriveVerb)
	if r.Exit != 1 || len(r.Findings) != 2 || !strings.Contains(r.Findings[0].Text, "UNWRITABLE [implementation] story-3-1.title") {
		t.Fatalf("an unwritable value: exit %d %v\n%s", r.Exit, r.Findings, out)
	}
	if got := x.get(implView); !strings.Contains(got, "title: old") || got != strings.Replace(prior, "status: review", "status: done", 1) {
		t.Fatalf("the unwritable key was written, or the writable one was not:\n%q", got)
	}
	want = x.get(implView)
	// The literal none: the floor still runs.
	x.put(x.storyRel(3, "story-3-1-alpha.md"), storyText("review"))
	x.put("docs/fields.md", "```\nnone\n```\n")
	r, out, _ = x.run(SprintDeriveVerb, "--check")
	wantHas(t, "stdout", out, "declares the literal `none`")
	wantHas(t, "stdout", out, "fields status (--check")
	if r.Exit != 1 || len(r.Findings) != 2 {
		t.Fatalf("with none declared the status drift of story-3-1 is still found: exit %d %v", r.Exit, r.Findings)
	}
	// A declaration cannot remove status; a malformed one is not an empty one.
	x.put("docs/fields.md", "```\nfield: title\nnot a field\n```\n")
	r, out, _ = x.run(SprintDeriveVerb)
	if r.Exit != 1 || !strings.Contains(out, "cannot be read as a field list: not a field") || x.get(implView) != want {
		t.Fatalf("a malformed declaration: exit %d\n%s", r.Exit, out)
	}
	// No contract at all: no declaration, reported, and the floor runs.
	if err := os.RemoveAll(x.abs(".claude/skills")); err != nil {
		t.Fatal(err)
	}
	_, out, _ = x.run(SprintDeriveVerb, "--check")
	wantHas(t, "stdout", out, "<undeclared> declares no `consumer_story_fields_file:`")
	// No entry resolves: its own outcome, and never creates an entry.
	y := newWorld(t)
	y.run(SprintRollVerb, "--sprint", "3")
	before := y.get(implView)
	y.put(planView, before)
	r, out, _ = y.run(SprintDeriveVerb)
	if r.Exit != 1 || r.Values["outcome"] != SprintOutcomeNoStoryFiles || !strings.Contains(out, "DERIVE NEVER CREATES AN ENTRY") || y.get(implView) != before {
		t.Fatalf("no entries: exit %d outcome %q\n%s", r.Exit, r.Values["outcome"], out)
	}
	// A story file with no readable field: compared nothing.
	y.put(implView, viewText(3, "in_progress", entry("story-3-1", "review", "story-3-1-a.md")))
	y.put(y.storyRel(3, "story-3-1-a.md"), "# no status at all\n")
	r, out, _ = y.run(SprintDeriveVerb, "--check")
	if r.Exit != 1 || r.Values["outcome"] != SprintOutcomeComparedNothing {
		t.Fatalf("unreadable fields: exit %d outcome %q\n%s", r.Exit, r.Values["outcome"], out)
	}
}

func TestSprintDeriveRefusesAChangedView(t *testing.T) {
	x, view := deriveTree(t)
	plan := x.get(planView)
	hand := view + "# a hand edit made while derive ran\r\n"
	x.w.FS = &editFS{FS: x.w.FS, onRead: "story-3-2-beta.md", edit: x.abs(implView), with: hand}
	r, out, errOut := x.run(SprintDeriveVerb)
	wantExit(t, r, 2, out, errOut)
	wantHas(t, "stderr", errOut, implView+" changed while this ran; nothing was written")
	if x.get(implView) != hand || x.get(planView) != plan {
		t.Fatal("derive wrote over a view that changed under it")
	}
	// The nearest case: no edit, the same run writes.
	y, _ := deriveTree(t)
	if r, out, errOut := y.run(SprintDeriveVerb); r.Exit != 0 {
		t.Fatalf("with no edit: exit %d\n%s%s", r.Exit, out, errOut)
	}
}

func TestSprintCloseAndRollRefuseAChangedView(t *testing.T) {
	x := newWorld(t)
	v := viewText(3, "done")
	x.put(implView, v)
	x.put(planView, v)
	hand := v + "# hand\n"
	real := x.w.FS
	// The edit lands when the freeze slot's old spelling is looked at: after the views were read.
	x.w.FS = &lstatEdit{FS: real, on: sprintLegacyRel(SprintPlanning, 3), edit: x.abs(planView), with: hand}
	r, out, errOut := x.run(SprintRollVerb, "--sprint", "4")
	wantExit(t, r, 2, out, errOut)
	wantHas(t, "stderr", errOut, planView+" changed while this ran")
	if x.get(implView) != v || x.get(planView) != hand || x.exists(sprintSlotRel(SprintImplementation, 3)) {
		t.Fatal("roll wrote after a view changed under it")
	}
}

// lstatEdit makes a hand edit the first time a path is looked at.
type lstatEdit struct {
	base.FS
	on, edit, with string
	done, mkdir    bool
}

func (f *lstatEdit) Lstat(p string) (base.Info, error) {
	if !f.done && strings.HasSuffix(p, f.on) {
		f.done = true
		if f.mkdir {
			if err := os.MkdirAll(filepath.Dir(f.edit), 0o755); err != nil {
				return base.Info{}, err
			}
		}
		if err := os.WriteFile(f.edit, []byte(f.with), 0o644); err != nil {
			return base.Info{}, err
		}
	}
	return f.FS.Lstat(p)
}

func edgeTree(t *testing.T) *tw {
	x := newWorld(t)
	x.put(implView, viewText(3, "in_progress",
		entry("story-3-1", "review", "story-3-1-alpha.md"),
		entry("it's-two", "review", "story-3-2-beta.md"),
		entry("story-3-3", "review", "story-3-3-gamma.md")))
	x.put(x.storyRel(3, "story-3-1-alpha.md"), storyText("review"))
	x.put(x.storyRel(3, "story-3-2-beta.md"), storyText("review", "needs_tip: [3.1]"))
	x.put(x.storyRel(3, "story-3-3-gamma.md"), storyText("review", "needs_tip: [story-3-1, s3-3-2]"))
	return x
}

func TestSprintEdges(t *testing.T) {
	x := edgeTree(t)
	r, out, errOut := x.run(SprintEdgesVerb)
	wantExit(t, r, 0, out, errOut)
	want := "it's-two\tstory-3-1\tdev/sprint-3/story-3-1\n" +
		"story-3-3\tstory-3-1\tdev/sprint-3/story-3-1\n" +
		"story-3-3\tit's-two\tdev/sprint-3/story-3-2\n"
	if out != want {
		t.Fatalf("edges:\n%q\nwant\n%q", out, want)
	}
	x.c.SetNow(time.Unix(1900000000, 0))
	r, out, errOut = x.run(SprintEdgesVerb, "--holds")
	wantExit(t, r, 0, out, errOut)
	program := strings.Join([]string{"scripts", "ai-dlc", "go", "ai-dlc"}, "/")
	lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
	if len(lines) != 3 {
		t.Fatalf("--holds printed %d lines, want one per edge in the same order:\n%s", len(lines), out)
	}
	if want := program + " snapshot" + " update --open-item 'held: it'\\''s-two until dev/sprint-3/story-3-1 since 1900000000'"; lines[0] != want {
		t.Fatalf("the hold line:\n%s\nwant\n%s", lines[0], want)
	}
	if !strings.Contains(lines[2], "held: story-3-3 until dev/sprint-3/story-3-2 since 1900000000") {
		t.Fatalf("the third hold line is not the third edge: %s", lines[2])
	}
	// The line is runnable as printed: a shell reads one argument after the flag.
	sh := x.w.Run(base.Cmd{Dir: x.w.Root, Argv: []string{"sh", "-c", "set -- " + strings.TrimPrefix(lines[0], program) + `; printf '%s|%s' "$#" "$4"`}})
	if got := string(sh.Stdout); got != "4|held: it's-two until dev/sprint-3/story-3-1 since 1900000000" {
		t.Fatalf("a shell reads the hold line as %q", got)
	}

	stories, err := SprintStories(x.w, x.w.Root, true)
	if err != nil || len(stories) != 3 || stories[1].Key != "it's-two" || stories[1].Resolved != x.storyRel(3, "story-3-2-beta.md") || stories[1].Status != "review" {
		t.Fatalf("SprintStories: %v %+v", err, stories)
	}
}

func TestSprintEdgesRefusals(t *testing.T) {
	for _, tc := range []struct {
		name, needs, has string
	}{
		{"a self-edge", "needs_tip: [3.3]", "needs_tip names itself ('3.3')"},
		{"a cycle", "needs_tip: [3.2]", ""},
		{"a name of no story", "needs_tip: [story-9-9]", "resolves to no story of the sprint"},
		{"a block list", "needs_tip:", "is not one single-line `[..]` list"},
		{"a token that is no name", "needs_tip: [a b]", "not a bare story name"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			x := edgeTree(t)
			x.put(x.storyRel(3, "story-3-3-gamma.md"), storyText("review", tc.needs))
			if tc.name == "a cycle" {
				x.put(x.storyRel(3, "story-3-2-beta.md"), storyText("review", "needs_tip: [story-3-3]"))
				tc.has = "needs_tip edges form a cycle: it's-two -> story-3-3 -> it's-two"
			}
			r, out, errOut := x.run(SprintEdgesVerb)
			wantExit(t, r, 1, out, errOut)
			if out != "" {
				t.Fatalf("a refusal printed edges: %q", out)
			}
			wantHas(t, "stderr", errOut, tc.has)
		})
	}
	x := newWorld(t)
	if r, _, errOut := x.run(SprintEdgesVerb); r.Exit != 1 || !strings.Contains(errOut, "no implementation view") {
		t.Fatalf("no view: exit %d %s", r.Exit, errOut)
	}
	x.put(implView, "sprint: 3\nstatus: x\nstories:\n  - id: a\n")
	if r, _, errOut := x.run(SprintEdgesVerb); r.Exit != 1 || !strings.Contains(errOut, "yields no entry key") {
		t.Fatalf("list form: exit %d %s", r.Exit, errOut)
	}
	// No edge declared anywhere: empty and exit 0.
	x.put(implView, viewText(3, "x", entry("story-3-1", "review", "")))
	if r, out, _ := x.run(SprintEdgesVerb); r.Exit != 0 || out != "" {
		t.Fatalf("no edges: exit %d %q", r.Exit, out)
	}
}

func TestSprintIntensity(t *testing.T) {
	x := newWorld(t)
	slot := func(n int) string { return filepath.Dir(x.abs(sprintSlotRel(SprintPlanning, n))) }
	x.put(implView, "sprint: 4\nstatus: x\nvalidation_intensity: low\n")
	x.put(planView, "sprint: 4\nstatus: x\n")
	x.put(sprintSlotRel(SprintPlanning, 3), "sprint: 3\nstatus: done\nvalidation_intensity: high\n")
	x.put(sprintSlotRel(SprintImplementation, 3), "sprint: 3\nstatus: done\nvalidation_intensity: other\n")
	if got, from, _, err := SprintIntensity(x.w, slot(3), "3"); err != nil || got != "high" || !strings.HasSuffix(from, sprintSlotRel(SprintPlanning, 3)) {
		t.Fatalf("sprint 3: %q %s %v", got, from, err)
	}
	// The first file that holds the sprint answers, an empty value included.
	if got, from, _, _ := SprintIntensity(x.w, slot(4), "4"); got != "" || !strings.HasSuffix(from, planView) {
		t.Fatalf("sprint 4: %q %s", got, from)
	}
	if _, from, unread, err := SprintIntensity(x.w, slot(9), "9"); from+unread != "" || err != nil {
		t.Fatal("a sprint no file holds was found")
	}
}

func TestSprintReplacedRowsNameRegisteredVerbs(t *testing.T) {
	rows := sprintReplaced()
	verbs, notes := 0, 0
	for _, r := range rows {
		if r.Old != "core/scripts/"+"sprint-status"+".sh" {
			t.Fatalf("row %q names %q", r.Form, r.Old)
		}
		if r.Verb == "" {
			notes++
			continue
		}
		verbs++
		name, ok := strings.CutPrefix(r.Verb, "ai-dlc ")
		x := newWorld(t)
		if res, _, errOut := x.run(name, "--no-such-flag"); !ok || res.Exit != 2 || strings.Contains(errOut, "not built") || !strings.Contains(errOut, "usage: "+name) {
			t.Fatalf("row %q names %q, which is not a verb this package registers (exit %d: %s)", r.Form, r.Verb, res.Exit, errOut)
		}
	}
	if verbs != 6 || notes != 6 {
		t.Fatalf("%d rows with a verb and %d with a note, want 6 and 6", verbs, notes)
	}
	// The control: a name this package does not register is told apart.
	x := newWorld(t)
	if _, _, errOut := x.run("sprint status"); !strings.Contains(errOut, "not built") {
		t.Fatalf("an unregistered name was not refused as not built: %s", errOut)
	}
}

func TestSprintWritesThroughALinkAndRefusesAnUnreadableView(t *testing.T) {
	x := newWorld(t)
	x.put("real/view.yaml", viewText(3, "in_progress"))
	if err := os.MkdirAll(filepath.Dir(x.abs(implView)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(x.abs("real/view.yaml"), x.abs(implView)); err != nil {
		t.Fatal(err)
	}
	r, out, errOut := x.run(SprintCloseVerb, "--evidence", "e")
	wantExit(t, r, 0, out, errOut)
	if st, err := os.Lstat(x.abs(implView)); err != nil || st.Mode()&os.ModeSymlink == 0 {
		t.Fatal("the close replaced the link with a file")
	}
	if !strings.Contains(x.get("real/view.yaml"), "status: done") {
		t.Fatal("the close did not reach the file the link names")
	}
	// A link that leads nowhere is not a view.
	y := newWorld(t)
	if err := os.MkdirAll(filepath.Dir(y.abs(implView)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(y.abs("nowhere"), y.abs(implView)); err != nil {
		t.Fatal(err)
	}
	if r, out, _ := y.run(SprintIDVerb); r.Exit != 0 || out != "1\n" {
		t.Fatalf("a dangling link in the view's place: exit %d %q", r.Exit, out)
	}
	// A view that is there and cannot be read: exit 2, never read as absent.
	if os.Geteuid() == 0 {
		return
	}
	z := newWorld(t)
	z.put(implView, viewText(3, "done"))
	if err := os.Chmod(z.abs(implView), 0); err != nil {
		t.Fatal(err)
	}
	for _, verb := range [][]string{{SprintIDVerb}, {SprintCheckVerb}, {SprintDeriveVerb, "--check"}, {SprintEdgesVerb}, {SprintCloseVerb, "--evidence", "e"}, {SprintRollVerb, "--sprint", "4"}} {
		if r, out, errOut := z.run(verb[0], verb[1:]...); r.Exit != 2 || !strings.Contains(errOut, "cannot read") {
			t.Fatalf("%s on an unreadable view: exit %d\n%s%s", verb[0], r.Exit, out, errOut)
		}
	}
}

// A sprint number too large to hold is refused; read as the largest one it would name another sprint. A view may hold
// any number that has a next one.
func TestSprintStoryNumberTooLarge(t *testing.T) {
	const largest = "9223372036854775806"
	x := storyTree(t)
	view := "sprint: " + largest + "\nstatus: in_progress\n"
	x.put(implView, view)
	x.put(planView, view)
	for _, verb := range []string{SprintCheckVerb, SprintDeriveVerb} {
		if r, out, errOut := x.run(verb, "--sprint", largest); r.Exit == 2 {
			t.Errorf("%s, the largest number: exit 2, stdout %q stderr %q", verb, out, errOut)
		}
		for _, n := range []string{"9223372036854775808", "99999999999999999999"} {
			r, out, errOut := x.run(verb, "--sprint", n)
			if r.Exit != 2 || out != "" || !strings.Contains(errOut, "the sprint number "+n+" is too large") {
				t.Errorf("%s --sprint %s: exit %d, stdout %q stderr %q", verb, n, r.Exit, out, errOut)
			}
		}
	}
	if x.get(implView) != view {
		t.Error("the view changed")
	}
}

// --check --story refuses a view of the asked sprint that lacks the entry another view holds; sprint set --add mends each
// shape but those no entry can be written into.
func TestSprintDeriveLackingEntry(t *testing.T) {
	const name = "story-3-1-a.md"
	for _, c := range []struct {
		name  string
		plan  string // the planning view; "" for none
		finds string // "" for a passing check
		mends bool
	}{
		{"both hold it", "both", "", false},
		{"no planning view", "", "", false},
		{"a planning view of another sprint", "sprint: 2\nstatus: done\n", "", false},
		{"no entry for the story", "sprint: 3\nstatus: in_progress\nstories:\n  story-3-2:\n    status: done\n", "NO ENTRY [planning]", true},
		{"an empty block", "sprint: 3\nstatus: in_progress\nstories:\n", "NO ENTRY [planning]", true},
		{"no block", "sprint: 3\nstatus: in_progress\n", "NO ENTRY [planning]", true},
		{"a block that is a list", "sprint: 3\nstatus: in_progress\nstories:\n  - id: story-3-1\n", "NO ENTRY [planning]", false},
		{"a value on the stories line", "sprint: 3\nstatus: in_progress\nstories: [story-3-1]\n", "NO ENTRY [planning]", false},
		{"no sprint line", "status: in_progress\n", "NO ENTRY [planning]", false},
		{"two stories lines", "sprint: 3\nstatus: in_progress\nstories:\nstories:\n", "NO ENTRY [planning]", false},
		{"only a one-line entry", "sprint: 3\nstatus: in_progress\nstories:\n  story-3-2: done\n", "NO ENTRY [planning]", false},
		{"deferred_acs at the indent of the story keys", "sprint: 3\nstatus: in_progress\nstories:\n  deferred_acs:\n", "NO ENTRY [planning]", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			x := newWorld(t)
			x.put(x.storyRel(3, name), storyText("review"))
			x.put(implView, viewText(3, "in_progress", entry("story-3-1", "review", name)))
			switch c.plan {
			case "":
			case "both":
				x.put(planView, x.get(implView))
			default:
				x.put(planView, c.plan)
			}
			check := func(exit int) (base.Result, string) {
				t.Helper()
				r, out, errOut := x.run(SprintDeriveVerb, "--check", "--story", name, "--sprint", "3")
				wantExit(t, r, exit, out, errOut)
				return r, out
			}
			if c.finds == "" {
				_, out := check(0)
				wantHas(t, "stdout", out, "PASS: 0 drifted key(s) over 1 story")
				return
			}
			r, out := check(1)
			if r.Values["outcome"] != SprintOutcomeFindings || len(r.Findings) != 1 || !strings.Contains(r.Findings[0].Text, c.finds) || !strings.HasSuffix(r.Findings[0].Path, planView) {
				t.Fatalf("outcome %q findings %v\n%s", r.Values["outcome"], r.Findings, out)
			}
			wantHas(t, "stdout", out, c.finds)
			if strings.Contains(out, "PASS") {
				t.Fatalf("a PASS line beside the finding:\n%s", out)
			}
			// The derive with no --check keeps its exit.
			p, pout, perr := x.run(SprintDeriveVerb, "--story", name)
			wantExit(t, p, 0, pout, perr)
			if !c.mends {
				x.set(1, "--story", name, "--add")
				check(1)
				return
			}
			x.set(0, "--story", name, "--add")
			check(0)
		})
	}
	// A --story that names a file is held by an entry that leads to that file, not by one that only has its key.
	const mine, other = "story-1-a.md", "story-1-b.md"
	for _, c := range []struct {
		name, asked string
		impl, plan  string // the `file:` of each view's entry; "" for no `file:` line
		two         bool   // whether the second story file is there
		finds       int
		says        string // what the findings say; "" for a passing check
		set         string // what `sprint set --add` then prints; "" where it is not run
	}{
		{"the same file in both", mine, mine, mine, true, 0, "", ""},
		{"no file line, found by its name", mine, mine, "", false, 0, "", ""},
		{"by key, the two files", "story-3-1", mine, other, true, 0, "", ""},
		{"the key leads to another story", mine, mine, other, true, 1, "correct its `file:` line by hand", "No other key can be given"},
		{"the key leads to no one story", mine, mine, "gone.md", true, 1, "leads to 2 files", "--refile"},
		{"one view leads to neither, the other to another", mine, "", other, true, 2, "and no view of sprint 3 has", ""},
		{"the same name in another sprint", mine, mine, "elsewhere", false, 1, "correct its `file:` line by hand", "No other key can be given"},
		{"both lead to the same name in another sprint", mine, "elsewhere", "elsewhere", false, 2, "and no view of sprint 3 has", ""},
		{"a name in another letter case", mine, mine, "Story-1-a.md", false, 0, "", "nothing to write"},
		{"a path that is the entry's file", "legacy/story-1-a.md", "legacy/story-1-a.md", "legacy/story-1-a.md", false, 0, "", ""},
		{"a path that is not the entry's file of that name", "legacy/story-1-a.md", mine, mine, false, 2, "and no view of sprint 3 has", ""},
		{"another sprint's path, the entries in this one", "elsewhere", mine, mine, false, 2, "and no view of sprint 3 has", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			x := newWorld(t)
			x.put(x.storyRel(3, mine), storyText("review"))
			x.put(x.storyRel(2, mine), storyText("review"))
			x.put("legacy/story-1-a.md", storyText("review"))
			if c.two {
				x.put(x.storyRel(3, other), storyText("review"))
			}
			file := func(f string) string {
				if f == "elsewhere" {
					return x.storyRel(2, mine)
				}
				return f
			}
			if c.plan == "Story-1-a.md" {
				if _, err := os.Stat(x.abs(x.storyRel(3, c.plan))); err != nil {
					t.Skip("a name opens by its stored name alone on this disk")
				}
			}
			x.put(implView, viewText(3, "in_progress", entry("story-3-1", "review", file(c.impl))))
			x.put(planView, viewText(3, "in_progress", entry("story-3-1", "review", file(c.plan))))
			r, out, errOut := x.run(SprintDeriveVerb, "--check", "--story", file(c.asked))
			if c.says == "" {
				wantExit(t, r, 0, out, errOut)
				wantHas(t, "stdout", out, "PASS: 0 drifted key(s)")
				if c.set != "" {
					out, _ = x.set(0, "--story", mine, "--add")
					wantHas(t, "stdout", out, c.set)
				}
				return
			}
			wantExit(t, r, 1, out, errOut)
			if len(r.Findings) != c.finds || strings.Contains(out, "PASS") {
				t.Fatalf("findings %v\n%s", r.Findings, out)
			}
			for _, f := range r.Findings {
				if !strings.Contains(f.Text, "NO ENTRY [") {
					t.Fatalf("finding %q", f.Text)
				}
			}
			wantHas(t, "stdout", out, c.says)
			if c.set == "" {
				return
			}
			_, errOut = x.set(1, "--story", mine, "--add")
			wantHas(t, "stderr", errOut, c.set)
			if c.set == "--refile" {
				x.set(0, "--story", mine, "--add", "--refile")
				r, out, errOut = x.run(SprintDeriveVerb, "--check", "--story", mine)
				wantExit(t, r, 0, out, errOut)
			}
		})
	}
	// Where the file system cannot say whether two names are one file, there is no verdict; a key asks nothing of it.
	t.Run("one file or two cannot be told", func(t *testing.T) {
		x := newWorld(t)
		x.put(x.storyRel(3, mine), storyText("review"))
		x.put(implView, viewText(3, "in_progress", entry("story-3-1", "review", mine)))
		x.w.FS = sameFS{x.w.FS}
		r, out, errOut := x.run(SprintDeriveVerb, "--check", "--story", mine)
		wantExit(t, r, 2, out, errOut)
		wantHas(t, "stderr", errOut, "cannot tell whether")
		if out != "" {
			t.Fatalf("a verdict beside it:\n%s", out)
		}
		r, out, errOut = x.run(SprintDeriveVerb, "--check", "--story", "story-3-1")
		wantExit(t, r, 0, out, errOut)
	})
	// Beside a drift, beside an entry nothing was compared in, and beside no story file at all.
	for _, c := range []struct{ name, impl, story, also string }{
		{"drift", entry("story-3-1", "dev", name), storyText("review"), "DRIFT"},
		{"compared nothing", entry("story-3-1", "review", name), "# no status\n", "COMPARED NOTHING"},
		{"no story file", entry("story-3-1", "review", "gone.md"), "", "MATCHED NO STORY FILES"},
	} {
		t.Run(c.name, func(t *testing.T) {
			x := newWorld(t)
			story, asked := c.story, name
			if story == "" {
				asked, story = "story-3-1", ""
			} else {
				x.put(x.storyRel(3, name), story)
			}
			x.put(implView, viewText(3, "in_progress", c.impl))
			x.put(planView, viewText(3, "in_progress"))
			r, out, errOut := x.run(SprintDeriveVerb, "--check", "--story", asked)
			wantExit(t, r, 1, out, errOut)
			all := ""
			for _, f := range r.Findings {
				all += f.Text + "\n"
			}
			wantHas(t, "findings", all, c.also)
			wantHas(t, "findings", all, "NO ENTRY [planning]")
		})
	}
}

// sameFS is a disk that cannot say whether two names are one file.
type sameFS struct{ base.FS }

func (sameFS) SameFile(string, string) (bool, error) { return false, os.ErrPermission }
