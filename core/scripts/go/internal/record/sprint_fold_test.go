package record

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// writeEdit makes a hand edit to one file just before another file is written: a writer between this
// program's first write and its second.
type writeEdit struct {
	base.FS
	onWrite, edit, with string
	done, after         bool // after: the edit lands once that write is done, not before it
}

func (f *writeEdit) WriteFile(p string, data []byte, mode uint32) error {
	if !f.done && strings.HasSuffix(p, f.onWrite) {
		f.done = true
		if f.after {
			if err := f.FS.WriteFile(p, data, mode); err != nil {
				return err
			}
			return os.WriteFile(f.edit, []byte(f.with), 0o644)
		}
		if err := os.MkdirAll(filepath.Dir(f.edit), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(f.edit, []byte(f.with), 0o644); err != nil {
			return err
		}
	}
	return f.FS.WriteFile(p, data, mode)
}

func TestSprintEmptyFrontmatterIsAFindingNotACrash(t *testing.T) {
	s := schemaOf(t)
	for _, text := range []string{"---\n---\n", "---\r\n---\r\n", "---\n---"} {
		if _, how, ok := s.StoryFileStatus(text); ok || !strings.Contains(how, "carries no `status:`") {
			t.Errorf("%q: %q %v", text, how, ok)
		}
	}
	x := storyTree(t)
	x.put(x.storyRel(3, "story-3-1-alpha.md"), "---\n---\n# empty block\n")
	r, out, _ := x.run(SprintCheckVerb)
	if r.Exit != 1 || len(r.Findings) != 2 || !strings.Contains(r.Findings[0].Text, "story-3-1-alpha.md: frontmatter block carries no `status:`") {
		t.Fatalf("check: exit %d %v\n%s", r.Exit, r.Findings, out)
	}
	wantHas(t, "stdout", out, "2 comparison(s) over 4 entries")
	if r, _, errOut := x.run(SprintDeriveVerb, "--check"); r.Exit != 0 && r.Exit != 1 {
		t.Fatalf("derive: exit %d %s", r.Exit, errOut)
	}
	if r, _, errOut := x.run(SprintEdgesVerb); r.Exit != 0 {
		t.Fatalf("edges: exit %d %s", r.Exit, errOut)
	}
}

// An edit to the second view, made while the first is being written, is not overwritten by any writer.
func TestSprintSecondViewEditedDuringTheFirstWrite(t *testing.T) {
	for _, tc := range []struct {
		name string
		seed func(t *testing.T) *tw
		args []string
	}{
		{"close", func(t *testing.T) *tw {
			x := newWorld(t)
			x.put(implView, viewText(3, "in_progress"))
			x.put(planView, viewText(3, "in_progress"))
			return x
		}, []string{SprintCloseVerb, "--evidence", "e"}},
		{"roll", func(t *testing.T) *tw {
			x := newWorld(t)
			x.put(implView, viewText(3, "done"))
			x.put(planView, viewText(3, "done"))
			return x
		}, []string{SprintRollVerb, "--sprint", "4"}},
		{"derive", func(t *testing.T) *tw { x, _ := deriveTree(t); return x }, []string{SprintDeriveVerb}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			x := tc.seed(t)
			hand := x.get(planView) + "\n# a hand edit\n"
			x.w.FS = &writeEdit{FS: x.w.FS, onWrite: implView, edit: x.abs(planView), with: hand}
			r, out, errOut := x.run(tc.args[0], tc.args[1:]...)
			wantExit(t, r, 2, out, errOut)
			wantHas(t, "stderr", errOut, planView+" changed while this ran; it was not written")
			wantHas(t, "stderr", errOut, "the earlier writes are in place")
			if x.get(planView) != hand {
				t.Fatalf("the hand edit was overwritten:\n%q", x.get(planView))
			}
			// Roll freezes every view before it writes any: a freeze that is there holds the view as decided.
			if slot := sprintSlotRel(SprintPlanning, 3); x.exists(slot) && strings.Contains(x.get(slot), "a hand edit") {
				t.Fatal("the planning view was frozen after it changed")
			}
		})
	}
}

func TestSprintCloseRefusesAChangedViewAndAViewWithNoSprint(t *testing.T) {
	x := newWorld(t)
	v := viewText(3, "in_progress")
	x.put(implView, v)
	x.put(planView, v)
	hand := v + "# hand\n"
	// The edit lands when the planning view is read: after the implementation view was.
	x.w.FS = &editFS{FS: x.w.FS, onRead: planView, edit: x.abs(implView), with: hand}
	r, out, errOut := x.run(SprintCloseVerb, "--evidence", "e")
	wantExit(t, r, 2, out, errOut)
	wantHas(t, "stderr", errOut, implView+" changed while this ran; nothing was written")
	if x.get(implView) != hand || x.get(planView) != v {
		t.Fatal("close wrote after a view changed under it")
	}
	y := newWorld(t)
	y.put(implView, v)
	y.put(planView, "status: in_progress\n")
	if r, _, errOut := y.run(SprintCloseVerb, "--evidence", "e"); r.Exit != 1 || !strings.Contains(errOut, "No `sprint:` line with a number was found") || y.get(implView) != v {
		t.Fatalf("a view with no sprint key: exit %d %s", r.Exit, errOut)
	}
	if r, _, errOut := y.run(SprintCloseVerb, "--evidence", "a\nb"); r.Exit != 2 || !strings.Contains(errOut, "--evidence holds a line break") {
		t.Fatalf("a line break in the evidence: exit %d %s", r.Exit, errOut)
	}
	// An existing view keeps its mode.
	z := newWorld(t)
	z.put(implView, v)
	if err := os.Chmod(z.abs(implView), 0o600); err != nil {
		t.Fatal(err)
	}
	if r, _, errOut := z.run(SprintCloseVerb, "--evidence", "e"); r.Exit != 0 {
		t.Fatalf("close: %s", errOut)
	}
	if st, _ := os.Stat(z.abs(implView)); st.Mode().Perm() != 0o600 {
		t.Fatalf("the view's mode after the write: %o", st.Mode().Perm())
	}
}

func TestSprintRollLooksAgainAtWhatWasAbsent(t *testing.T) {
	// Creation: a view appears while roll runs.
	x := newWorld(t)
	x.w.FS = &lstatEdit{FS: x.w.FS, on: planView, edit: x.abs(implView), with: "sprint: 9\nstatus: x\n"}
	if err := os.MkdirAll(filepath.Dir(x.abs(implView)), 0o755); err != nil {
		t.Fatal(err)
	}
	r, out, errOut := x.run(SprintRollVerb, "--sprint", "1")
	wantExit(t, r, 2, out, errOut)
	if x.get(implView) != "sprint: 9\nstatus: x\n" {
		t.Fatal("creation wrote over a view that appeared while it ran")
	}
	// The freeze slot's directory was absent when roll looked; a planner writes the slot before roll does.
	y := newWorld(t)
	y.put(implView, viewText(3, "done"))
	planner := "development_status:\n  epic-1: done\n"
	y.w.FS = &lstatEdit{FS: y.w.FS, on: planView, edit: y.abs(sprintSlotRel(SprintImplementation, 3)), with: planner}
	// lstatEdit writes with os.WriteFile: make the directory first, as the planner would.
	y.w.FS.(*lstatEdit).mkdir = true
	r, out, errOut = y.run(SprintRollVerb, "--sprint", "4")
	wantExit(t, r, 2, out, errOut)
	if y.get(sprintSlotRel(SprintImplementation, 3)) != planner || y.get(implView) != viewText(3, "done") {
		t.Fatal("roll replaced a file that appeared in the freeze slot, or wrote the view")
	}
}

func TestSprintDeriveLooksAgainAtTheStoryFiles(t *testing.T) {
	x, view := deriveTree(t)
	alpha := x.abs(x.storyRel(3, "story-3-1-alpha.md"))
	// The edit lands when the second story is read: after the first was.
	x.w.FS = &editFS{FS: x.w.FS, onRead: "story-3-2-beta.md", edit: alpha, with: storyText("done")}
	r, out, errOut := x.run(SprintDeriveVerb)
	wantExit(t, r, 2, out, errOut)
	wantHas(t, "stderr", errOut, "story-3-1-alpha.md changed while this ran; nothing was written")
	if x.get(implView) != view {
		t.Fatal("derive wrote a status the story file no longer holds")
	}
}

func TestSprintAViewThatCannotBeExaminedIsNotAbsent(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads through any mode")
	}
	x := newWorld(t)
	x.put(implView, viewText(41, "in_progress"))
	dir := filepath.Dir(x.abs(implView))
	if err := os.Chmod(dir, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(dir, 0o755) })
	if r, out, errOut := x.run(SprintIDVerb); r.Exit != 2 || out != "" || !strings.Contains(errOut, "cannot look at") {
		t.Fatalf("sprint id: exit %d stdout %q stderr %q", r.Exit, out, errOut)
	}
	if r, _, errOut := x.run(SprintEdgesVerb); r.Exit != 2 {
		t.Fatalf("sprint edges: exit %d %s", r.Exit, errOut)
	}
	if _, _, err := SprintRead(x.w, x.w.Root, SprintImplementation); err == nil {
		t.Fatal("SprintRead gave no error")
	}
}

func TestSprintLeadCheckoutErrorIsNotAbsentFromBoth(t *testing.T) {
	lead := storyTree(t)
	lead.put("wt/"+implView, viewText(3, "in_progress", entry("story-3-9", "review", "")))
	// The argument names two story files on the lead checkout.
	lead.put(lead.storyRel(3, "story-1-a.md"), storyText("x"))
	lead.put(lead.storyRel(3, "story-1-b.md"), storyText("x"))
	for _, verb := range []string{SprintCheckVerb, SprintDeriveVerb} {
		r, out, errOut := lead.run(verb, "--root", "wt", "--story", "1", "--lead-root", ".")
		if r.Exit != 2 || strings.Contains(out, "absent from both") || !strings.Contains(errOut, "the lead checkout") || !strings.Contains(errOut, "names 2 story files") {
			t.Fatalf("%s: exit %d\n%s%s", verb, r.Exit, out, errOut)
		}
	}
	if r, _, _ := lead.run(SprintCheckVerb, "--root", "wt", "--story", "story-3-2", "--lead-root", ""); r.Exit != 2 {
		t.Fatalf("an empty --lead-root: exit %d", r.Exit)
	}
	// The lead checkout is the directory the system resolves: through a link and a ".." it answers as it
	// does named plainly, and one that does not resolve is an error naming it, never "absent from both".
	lead.put("far/deep/keep", "")
	if err := os.Symlink(lead.abs("far/deep"), lead.abs("lnk")); err != nil {
		t.Fatal(err)
	}
	plain, plainOut, _ := lead.run(SprintCheckVerb, "--root", "wt", "--story", "story-3-2", "--lead-root", ".")
	via, viaOut, _ := lead.run(SprintCheckVerb, "--root", "wt", "--story", "story-3-2", "--lead-root", "lnk/../..")
	if via.Exit != plain.Exit || viaOut != plainOut || strings.Contains(viaOut, "absent from both") {
		t.Fatalf("the lead checkout through a link: exit %d %q, named plainly exit %d %q", via.Exit, viaOut, plain.Exit, plainOut)
	}
	if r, out, errOut := lead.run(SprintCheckVerb, "--root", "wt", "--story", "story-3-2", "--lead-root", "nope/../."); r.Exit != 2 ||
		strings.Contains(out, "absent from both") || !strings.Contains(errOut, "does not resolve") {
		t.Fatalf("a lead checkout that does not resolve: exit %d\n%s%s", r.Exit, out, errOut)
	}
	// A lead checkout that is not there is not one to be made: it does not resolve either.
	if r, out, errOut := lead.run(SprintCheckVerb, "--root", "wt", "--story", "story-3-2", "--lead-root", "gone/deeper"); r.Exit != 2 ||
		strings.Contains(out, "absent from both") || !strings.Contains(errOut, "does not resolve") {
		t.Fatalf("a lead checkout under a missing directory: exit %d\n%s%s", r.Exit, out, errOut)
	}
	if os.Geteuid() == 0 {
		return
	}
	// The lead's view carries the entry and cannot be read.
	if err := os.Chmod(lead.abs(implView), 0); err != nil {
		t.Fatal(err)
	}
	r, out, errOut := lead.run(SprintCheckVerb, "--root", "wt", "--story", "story-3-2", "--lead-root", ".")
	if r.Exit != 2 || strings.Contains(out, "absent from both") || !strings.Contains(errOut, "cannot read") {
		t.Fatalf("an unreadable lead view: exit %d\n%s%s", r.Exit, out, errOut)
	}
}

func TestSprintAbsoluteDeclaredFile(t *testing.T) {
	s := schemaOf(t)
	view := sprintViewRel(SprintImplementation)
	in := sprintCandidates(s, "/tree", view, "k", "/tree/docs/odd.md", 3)
	out := sprintCandidates(s, "/tree", view, "k", "/elsewhere/odd.md", 3)
	if in.Paths[0] != "docs/odd.md" || out.Paths[0] != "/elsewhere/odd.md" {
		t.Fatalf("an absolute file inside the tree %q, outside %q", in.Paths[0], out.Paths[0])
	}
	x := newWorldToChange(t, basetest.OnlyThisTest)
	odd := x.storyRel(3, "odd-name.md")
	x.put(implView, viewText(3, "in_progress", entry("story-3-1", "review", x.abs(odd))))
	x.put(odd, storyText("review"))
	sha := x.commit("an absolute file")
	stories, err := SprintStories(x.w, x.w.Root, true)
	if err != nil || len(stories) != 1 || stories[0].Resolved != odd {
		t.Fatalf("in the working tree: %v %+v", err, stories)
	}
	if stories, err = SprintStoriesAt(x.w, x.w.Root, sha); err != nil || stories[0].Resolved != odd {
		t.Fatalf("at the commit: %v %+v", err, stories)
	}
	at, err := SprintStoryStatusAt(x.w, x.w.Root, sha, odd)
	if err != nil || at.RowStatus != "review" || at.RowKey != "story-3-1" {
		t.Fatalf("the row at the commit: %v %+v", err, at)
	}
	if r, out, errOut := x.run(SprintCheckVerb); r.Exit != 0 {
		t.Fatalf("check: exit %d\n%s%s", r.Exit, out, errOut)
	}
}

func TestSprintLayeredCountBlockFormAndCRLF(t *testing.T) {
	block := "---\nstatus: done\nlayered_ac_count:\n  unit: 4\n  live_ops: 1   # prod\n  manual_operator: 2\ntitle: x\n---\n"
	for _, text := range []string{block, strings.ReplaceAll(block, "\n", "\r\n")} {
		x := newWorld(t)
		x.put(implView, viewText(3, "in_progress", entry("story-3-1", "done", "story-3-1-a.md")))
		x.put(x.storyRel(3, "story-3-1-a.md"), text)
		r, out, errOut := x.run(SprintCheckVerb)
		wantExit(t, r, 0, out, errOut)
		wantHas(t, "stdout", out, "REPORT [story-3-1] `done` with 3 live_ops/manual_operator AC(s)")
	}
	// CRLF story files declare edges too.
	x := edgeTree(t)
	x.put(x.storyRel(3, "story-3-2-beta.md"), strings.ReplaceAll(storyText("review", "needs_tip: [3.1]"), "\n", "\r\n"))
	if r, out, _ := x.run(SprintEdgesVerb); r.Exit != 0 || !strings.Contains(out, "it's-two\tstory-3-1\t") {
		t.Fatalf("edges from a CRLF story file: exit %d %q", r.Exit, out)
	}
}

func TestSprintSmallBranches(t *testing.T) {
	// --require-done on a status with no remedy of its own.
	x := newWorld(t)
	x.put(implView, viewText(3, "in_progress", entry("story-3-1", "blocked", "story-3-1-a.md")))
	x.put(x.storyRel(3, "story-3-1-a.md"), storyText("blocked"))
	r, _, _ := x.run(SprintCheckVerb, "--require-done")
	if r.Exit != 1 || !strings.Contains(r.Findings[0].Text, "prescribes no remedy for `blocked`") || strings.Contains(r.Findings[0].Text, "closing writer") {
		t.Fatalf("--require-done on blocked: %v", r.Findings)
	}
	// Derive leaves a view of another sprint alone.
	other := viewText(2, "done", entry("story-3-1", "stale", "story-3-1-a.md"))
	x.put(planView, other)
	x.put(x.storyRel(3, "story-3-1-a.md"), storyText("review"))
	r, out, errOut := x.run(SprintDeriveVerb, "--sprint", "3")
	wantExit(t, r, 0, out, errOut)
	wantHas(t, "stdout", out, "holds sprint 2, not 3: not derived")
	if x.get(planView) != other || !strings.Contains(x.get(implView), "status: review") {
		t.Fatal("derive wrote the other sprint's view, or did not write its own")
	}
	// The row answers.
	for _, tc := range []struct {
		hits []sprintRowHit
		why  string
	}{
		{nil, "no entry of v (sprint 3) names s at abc"},
		{[]sprintRowHit{{Key: "a", Status: "x", HasStatus: true}, {Key: "b", Status: "y", HasStatus: true}}, "2 entries of v name s (a, b)"},
		{[]sprintRowHit{{Key: "a", Line: 7}}, "entry a carries no `status:` (line 7)"},
		{[]sprintRowHit{{Key: "a", Status: "x", HasStatus: true, Line: 7}}, ""},
	} {
		var at SprintStoryAt
		sprintRowDecide(&at, tc.hits, "v", "s", "abc", 3)
		if at.RowWhy != tc.why || (tc.why == "") != (at.RowStatus == "x" && at.RowKey == "a" && at.RowLine == 7) {
			t.Errorf("%d hits: %+v, want %q", len(tc.hits), at, tc.why)
		}
	}
}

func TestSprintRollPlannerTargetAndFoldedFreeze(t *testing.T) {
	bmad := "development_status:\n  epic-1: done\n"
	x := newWorld(t)
	x.put(implView, viewText(3, "done"))
	x.put(sprintSlotRel(SprintImplementation, 3), bmad)
	x.put(sprintBmadRel(SprintImplementation, 3)+"/x", "")
	if r, _, errOut := x.run(SprintRollVerb, "--sprint", "4"); r.Exit != 1 || !strings.Contains(errOut, "the place it would be moved to") || !strings.Contains(errOut, "is not a file") {
		t.Fatalf("a planner's file whose target is a directory: exit %d %s", r.Exit, errOut)
	}
	// A freeze that differs from the view only in its line endings is the same freeze.
	y := newWorld(t)
	y.put(implView, viewText(3, "done"))
	y.put(sprintSlotRel(SprintImplementation, 3), strings.ReplaceAll(viewText(3, "done"), "\n", "\r\n"))
	if r, out, errOut := y.run(SprintRollVerb, "--sprint", "4"); r.Exit != 0 {
		t.Fatalf("a CRLF freeze of an LF view: exit %d\n%s%s", r.Exit, out, errOut)
	}
	// A file where the old-spelling freezes' directory would be is no freeze.
	z := newWorld(t)
	z.put(implView, viewText(3, "done"))
	z.put(filepath.Dir(sprintLegacyRel(SprintImplementation, 3)), "a file\n")
	if r, out, errOut := z.run(SprintRollVerb, "--sprint", "4"); r.Exit != 0 {
		t.Fatalf("a file named like the old freeze directory: exit %d\n%s%s", r.Exit, out, errOut)
	}
}

func TestSprintRefReadsTheTreesOwnRepository(t *testing.T) {
	w, _, _ := refShared.ReadOnly(t)
	x := struct {
		w base.World
		refShas
	}{w, refSharedShas}
	// The caller's environment names another repository, as a git hook's does.
	elsewhere := t.TempDir()
	x.w.Run = base.OSRunEnv(x.w.Cwd, func() []string {
		return append(basetest.CleanEnv(), "GIT_DIR="+elsewhere, "GIT_WORK_TREE="+elsewhere)
	})
	// The control: a plain git through this World now fails.
	if out := x.w.Run(base.Cmd{Dir: x.w.Root, Argv: []string{"git", "rev-parse", "HEAD"}}); out.Exit == 0 {
		t.Fatal("the environment does not misdirect git; the test would prove nothing")
	}
	f, found, err := SprintReadAt(x.w, x.w.Root, x.second)
	if err != nil || !found || len(f.Entries) != 2 {
		t.Fatalf("the view at the second commit: %v %v", err, found)
	}
}

func TestSprintViewHistoryUnknownCreation(t *testing.T) {
	// No commit ever added a file under the sprint's stories directory.
	x := newWorldToChange(t, basetest.BetweenRuns)
	x.put(implView, viewText(5, "in_progress"))
	sha := x.commit("a view, no stories")
	var se *SprintError
	if _, err := SprintViewHistory(x.w, x.w.Root, sha, "", 5, x.storyRel(5, "story-5-1-a.md"), false); !errors.As(err, &se) || !strings.Contains(se.Msg, "no commit reachable from") {
		t.Fatalf("no creating commit: %v", err)
	}
	// Two branches each created the directory; neither is an ancestor of the other.
	x.git("checkout", "-q", "-b", "left")
	x.put(x.storyRel(5, "story-5-1-a.md"), storyText("x"))
	x.commit("left creates")
	x.git("checkout", "-q", "-b", "right", sha)
	x.put(x.storyRel(5, "story-5-2-b.md"), storyText("x"))
	x.commit("right creates")
	x.git("merge", "-q", "--no-edit", "left")
	merged := x.git("rev-parse", "HEAD")
	if _, err := SprintViewHistory(x.w, x.w.Root, merged, "", 5, x.storyRel(5, "story-5-1-a.md"), false); !errors.As(err, &se) || !strings.Contains(se.Msg, "none is an ancestor of the others") {
		t.Fatalf("two unrelated creations: %v", err)
	}
	// The control: one branch alone has one creation.
	if h, err := SprintViewHistory(x.w, x.w.Root, "left", "", 5, x.storyRel(5, "story-5-1-a.md"), false); err != nil || h.Since == "" {
		t.Fatalf("one creation: %v %+v", err, h)
	}
}

// A link that makes two of a writer's paths one file on disk: every writer refuses before it writes, in each
// shape. A link to a file that is none of those paths is written through.
func TestSprintWritersRefuseLinkedPaths(t *testing.T) {
	link := func(t *testing.T, target, at string) {
		t.Helper()
		if err := os.RemoveAll(at); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, at); err != nil {
			t.Fatal(err)
		}
	}
	closed := viewText(3, "done")
	planner := "development_status:\n  epic-1: done\n"
	implSlot, planSlot := sprintSlotRel(SprintImplementation, 3), sprintSlotRel(SprintPlanning, 3)
	shapes := []struct {
		name string
		make func(t *testing.T, x *tw)
		all  bool // close and derive refuse too: the two views are one file
	}{
		{"the planning view is a link to the implementation view", func(t *testing.T, x *tw) {
			link(t, x.abs(implView), x.abs(planView))
		}, true},
		{"the planning directory is a link to the implementation directory", func(t *testing.T, x *tw) {
			link(t, filepath.Dir(x.abs(implView)), filepath.Dir(x.abs(planView)))
		}, true},
		{"two equal views share one slot directory", func(t *testing.T, x *tw) {
			x.put(planView, closed)
			if err := os.MkdirAll(filepath.Dir(x.abs(implSlot)), 0o755); err != nil {
				t.Fatal(err)
			}
			link(t, filepath.Dir(x.abs(implSlot)), filepath.Dir(x.abs(planSlot)))
		}, false},
		{"the freeze slot is a link back to the view", func(t *testing.T, x *tw) {
			link(t, x.abs(implView), x.abs(implSlot))
		}, false},
		{"the old-spelling freeze is a link back to the view", func(t *testing.T, x *tw) {
			link(t, x.abs(implView), x.abs(sprintLegacyRel(SprintImplementation, 3)))
		}, false},
		{"the planner copy's target is a link to the planner's file", func(t *testing.T, x *tw) {
			x.put(implSlot, planner)
			link(t, x.abs(implSlot), x.abs(sprintBmadRel(SprintImplementation, 3)))
		}, false},
		{"both slots are links to one planner file", func(t *testing.T, x *tw) {
			x.put(planView, closed)
			x.put("planner.yaml", planner)
			link(t, x.abs("planner.yaml"), x.abs(implSlot))
			link(t, x.abs("planner.yaml"), x.abs(planSlot))
		}, false},
	}
	for _, shape := range shapes {
		t.Run(shape.name, func(t *testing.T) {
			x := newWorld(t)
			x.put(implView, closed)
			shape.make(t, x)
			before := x.get(implView)
			r, out, errOut := x.run(SprintRollVerb, "--sprint", "4")
			if r.Exit != 1 || !strings.Contains(errOut, "are one file on disk") || !strings.Contains(errOut, "NOTHING was written") || x.get(implView) != before {
				t.Fatalf("roll: exit %d\n%s%s", r.Exit, out, errOut)
			}
			if !shape.all {
				return
			}
			open := viewText(3, "in_progress", entry("story-3-1", "draft", "story-3-1-a.md"))
			x.put(implView, open)
			x.put(x.storyRel(3, "story-3-1-a.md"), storyText("review"))
			for _, args := range [][]string{{SprintCloseVerb, "--evidence", "e"}, {SprintDeriveVerb}} {
				r, out, errOut := x.run(args[0], args[1:]...)
				if r.Exit != 1 || !strings.Contains(errOut, "are one file on disk") || x.get(implView) != open {
					t.Fatalf("%s: exit %d\n%s%s", args[0], r.Exit, out, errOut)
				}
			}
			// With nothing to write, each writer answers as on any tree: a second run is a no-op.
			done := viewText(4, "in_progress")
			x.put(implView, done)
			if r, out, errOut := x.run(SprintRollVerb, "--sprint", "4"); r.Exit != 0 || !strings.Contains(out, "no-op") {
				t.Fatalf("roll with nothing to do: exit %d\n%s%s", r.Exit, out, errOut)
			}
			x.put(implView, open)
			x.put(x.storyRel(3, "story-3-1-a.md"), storyText("draft"))
			if r, out, errOut := x.run(SprintDeriveVerb); r.Exit != 0 {
				t.Fatalf("derive with nothing to write: exit %d\n%s%s", r.Exit, out, errOut)
			}
			x.put(x.storyRel(3, "story-3-1-a.md"), storyText("review"))
			// The readers and derive's check write nothing and answer.
			if r, out, _ := x.run(SprintIDVerb); r.Exit != 0 || out != "3\n" {
				t.Fatalf("sprint id: exit %d %q", r.Exit, out)
			}
			if r, _, errOut := x.run(SprintDeriveVerb, "--check"); r.Exit != 1 || strings.Contains(errOut, "one file on disk") {
				t.Fatalf("derive --check: exit %d %s", r.Exit, errOut)
			}
		})
	}
	// Creation: with no view yet and the two view paths one file on disk, roll does not seed it. A link to a
	// missing file that is neither view is created through.
	for _, dangling := range []bool{true, false} {
		n := newWorld(t)
		if dangling {
			if err := os.MkdirAll(filepath.Dir(n.abs(planView)), 0o755); err != nil {
				t.Fatal(err)
			}
			link(t, n.abs(planView), n.abs(implView)) // leads to the planning view, which is not there
		} else {
			if err := os.MkdirAll(filepath.Dir(n.abs(implView)), 0o755); err != nil {
				t.Fatal(err)
			}
			link(t, filepath.Dir(n.abs(implView)), filepath.Dir(n.abs(planView)))
		}
		r, out, errOut := n.run(SprintRollVerb, "--sprint", "4")
		if r.Exit != 1 || !strings.Contains(errOut, "are one file on disk") || n.exists(planView) {
			t.Fatalf("creation on linked views (dangling %v): exit %d\n%s%s", dangling, r.Exit, out, errOut)
		}
	}
	// The same with the implementation directory not there yet (a fresh clone keeps a link and no empty
	// directory): the write would make it, and the two views would be one file.
	for _, whole := range []bool{true, false} {
		n := newWorld(t)
		if whole {
			link(t, "implementation-artifacts", filepath.Dir(n.abs(planView)))
		} else {
			if err := os.MkdirAll(filepath.Dir(n.abs(planView)), 0o755); err != nil {
				t.Fatal(err)
			}
			link(t, "../implementation-artifacts/"+filepath.Base(implView), n.abs(planView))
		}
		r, out, errOut := n.run(SprintRollVerb, "--sprint", "4")
		if r.Exit != 1 || !strings.Contains(errOut, "are one file on disk") || n.exists(implView) {
			t.Fatalf("creation on linked views, no implementation directory (whole %v): exit %d\n%s%s", whole, r.Exit, out, errOut)
		}
	}
	n := newWorld(t)
	if err := os.MkdirAll(n.abs("elsewhere"), 0o755); err != nil {
		t.Fatal(err)
	}
	link(t, n.abs("elsewhere/new.yaml"), n.abs(implView))
	if r, out, errOut := n.run(SprintRollVerb, "--sprint", "4"); r.Exit != 0 || !strings.Contains(n.get("elsewhere/new.yaml"), "sprint: 4") {
		t.Fatalf("creation through a link to a file of its own: exit %d\n%s%s", r.Exit, out, errOut)
	}
	// A sprint closed before the views were linked: a second close has nothing to write and says so.
	c := newWorld(t)
	c.put(implView, viewText(3, "in_progress"))
	if r, out, errOut := c.run(SprintCloseVerb, "--evidence", "e", "--closed-at", "2026-01-01"); r.Exit != 0 {
		t.Fatalf("close: exit %d\n%s%s", r.Exit, out, errOut)
	}
	link(t, c.abs(implView), c.abs(planView))
	if r, out, errOut := c.run(SprintCloseVerb, "--evidence", "e", "--closed-at", "2026-01-01"); r.Exit != 0 || !strings.Contains(out, "no-op") {
		t.Fatalf("a second close on a linked tree: exit %d\n%s%s", r.Exit, out, errOut)
	}
	// The nearest case that is written: one view is a link to a file that is no other path of the writer.
	x := newWorld(t)
	x.put("elsewhere/status.yaml", closed)
	link(t, x.abs("elsewhere/status.yaml"), x.abs(implView))
	r, out, errOut := x.run(SprintRollVerb, "--sprint", "4")
	wantExit(t, r, 0, out, errOut)
	if !strings.Contains(x.get("elsewhere/status.yaml"), "sprint: 4") || x.get(implSlot) != closed {
		t.Fatal("a view linked to a file of its own was not rolled through the link")
	}
}

// Roll writes every freeze before any view: a freeze that cannot be written leaves both views at the closed
// sprint, and the re-run completes the roll.
func TestSprintRollFailedFreezeIsCompletedByARerun(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root writes through any mode")
	}
	x := newWorld(t)
	closed := viewText(3, "done")
	x.put(implView, closed)
	x.put(planView, closed)
	planDir := filepath.Dir(x.abs(sprintSlotRel(SprintPlanning, 3)))
	if err := os.MkdirAll(planDir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(planDir, 0o755) })
	r, out, errOut := x.run(SprintRollVerb, "--sprint", "4")
	wantExit(t, r, 2, out, errOut)
	wantHas(t, "stderr", errOut, "re-run to complete the roll")
	if x.get(implView) != closed || x.get(planView) != closed || x.get(sprintSlotRel(SprintImplementation, 3)) != closed {
		t.Fatal("a view was written before every freeze was, or the first freeze is missing")
	}
	if err := os.Chmod(planDir, 0o755); err != nil {
		t.Fatal(err)
	}
	r, out, errOut = x.run(SprintRollVerb, "--sprint", "4")
	wantExit(t, r, 0, out, errOut)
	if x.get(sprintSlotRel(SprintPlanning, 3)) != closed || !strings.Contains(x.get(implView), "sprint: 4") || !strings.Contains(x.get(planView), "sprint: 4") {
		t.Fatal("the re-run did not complete the roll")
	}
}

// A view edited while an earlier view's freeze is written is not frozen as it was decided.
func TestSprintRollViewEditedBeforeItsFreeze(t *testing.T) {
	x := newWorld(t)
	closed := viewText(3, "done")
	x.put(implView, closed)
	x.put(planView, closed)
	hand := closed + "# a hand edit\n"
	x.w.FS = &writeEdit{FS: x.w.FS, onWrite: sprintSlotRel(SprintImplementation, 3), edit: x.abs(planView), with: hand}
	r, out, errOut := x.run(SprintRollVerb, "--sprint", "4")
	wantExit(t, r, 2, out, errOut)
	if x.exists(sprintSlotRel(SprintPlanning, 3)) || x.get(planView) != hand || x.get(implView) != closed {
		t.Fatal("the planning view was frozen or a view written after the planning view changed")
	}
}

// A hand edit to the view that lands while roll writes that view's freeze is not overwritten.
func TestSprintRollViewEditedDuringItsFreeze(t *testing.T) {
	x := newWorld(t)
	closed := viewText(3, "done")
	x.put(implView, closed)
	hand := closed + "# a hand edit\n"
	x.w.FS = &writeEdit{FS: x.w.FS, onWrite: sprintSlotRel(SprintImplementation, 3), edit: x.abs(implView), with: hand, after: true}
	r, out, errOut := x.run(SprintRollVerb, "--sprint", "4")
	wantExit(t, r, 2, out, errOut)
	wantHas(t, "stderr", errOut, implView+" changed while this ran; it was not written")
	wantHas(t, "stderr", errOut, "the earlier writes are in place")
	if x.get(implView) != hand || x.get(sprintSlotRel(SprintImplementation, 3)) != closed {
		t.Fatalf("the view %q, the freeze %q", x.get(implView), x.get(sprintSlotRel(SprintImplementation, 3)))
	}
}

// Nothing can be under a file: every reader answers "not there", as it does for a missing directory, and
// the verbs agree with one another on the tree.
func TestSprintAFileWhereADirectoryWouldBe(t *testing.T) {
	x := newWorld(t)
	x.put(implView, viewText(4, "done"))
	x.put(filepath.Dir(planView), "a file\n")
	if r, out, errOut := x.run(SprintIDVerb); r.Exit != 0 || out != "5\n" {
		t.Fatalf("sprint id: exit %d %q %s", r.Exit, out, errOut)
	}
	if _, found, err := SprintRead(x.w, x.w.Root, SprintPlanning); err != nil || found {
		t.Fatalf("the planning view: %v %v", found, err)
	}
	if r, out, errOut := x.run(SprintCheckVerb); r.Exit == 2 {
		t.Fatalf("sprint check: exit 2\n%s%s", out, errOut)
	}
	if r, out, errOut := x.run(SprintRollVerb, "--sprint", "5"); r.Exit != 0 {
		t.Fatalf("sprint roll: exit %d\n%s%s", r.Exit, out, errOut)
	}
	// The frozen-slot readers: the slot's directory is a file and the old spelling holds the freeze.
	y := newWorld(t)
	y.put(implView, viewText(4, "in_progress")+"validation_intensity: full\n")
	old := viewText(3, "done")
	y.put(sprintLegacyRel(SprintImplementation, 3), old)
	y.put(filepath.Dir(sprintSlotRel(SprintImplementation, 3)), "a file\n")
	y.put(filepath.Dir(sprintSlotRel(SprintPlanning, 4)), "a file\n")
	f, at, found, err := SprintFrozen(y.w, y.w.Root, SprintImplementation, 3)
	if err != nil || !found || f.Sprint != 3 || !strings.HasSuffix(at, sprintLegacyRel(SprintImplementation, 3)) {
		t.Fatalf("the old-spelling freeze beside a file in the slot's place: %v %v %q", err, found, at)
	}
	if got, from, _, err := SprintIntensity(y.w, filepath.Dir(y.abs(sprintSlotRel(SprintPlanning, 4))), "4"); err != nil || from == "" || got != "full" {
		t.Fatalf("the intensity: %q %q %v", got, from, err)
	}
}
