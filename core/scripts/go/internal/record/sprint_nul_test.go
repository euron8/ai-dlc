package record

import (
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
)

// `sprint check`, `roll`, `close`, `set` and SprintUnroll refuse a view with a NUL byte, exit 2, and write nothing.
func TestSprintNulViewIsRefused(t *testing.T) {
	x := newWorld(t)
	x.put(x.storyRel(3, "story-3-1-alpha.md"), storyText("done"))
	clean := viewText(3, "done", entry("story-3-1", "done", "story-3-1-alpha.md"))
	held := clean + "x: \x00\n"
	const why = "it holds a NUL byte at line 7"
	for _, at := range [][]string{{implView}, {planView}} {
		x.put(implView, clean)
		x.put(planView, clean)
		for _, p := range at {
			x.put(p, held)
		}
		for _, args := range [][]string{
			{SprintCheckVerb}, {SprintRollVerb, "--sprint", "4"}, {SprintCloseVerb, "--evidence", "e"}, {SprintSetVerb, "--variant", "bug"},
		} {
			r, out, errOut := x.run(args[0], args[1:]...)
			if r.Exit != 2 || !strings.Contains(out+errOut, why) {
				t.Errorf("%v with %v: exit %d\nstdout: %s\nstderr: %s", args, at, r.Exit, out, errOut)
			}
		}
		if _, err := SprintUnroll(x.w, x.w.Root, 3); err == nil || !strings.Contains(err.Error(), why) {
			t.Errorf("unroll with %v: %v", at, err)
		}
		for _, p := range []string{implView, planView} {
			want := clean
			if p == at[0] {
				want = held
			}
			x.holds(map[string]string{p: want, sprintSlotRel(SprintImplementation, 3): "", sprintSlotRel(SprintPlanning, 3): ""})
		}
	}
}

// At a commit: the frozen or handoff read refuses a NUL byte, on one line that says the way out, and a later commit
// that mends the view passes. A base and the parent of the creating commit, which nothing can mend, are read.
func TestSprintNulAtACommit(t *testing.T) {
	x := newWorldToChange(t, basetest.OnlyThisTest)
	root := x.w.Root
	old, alpha := x.storyRel(2, "story-2-1-old.md"), x.storyRel(3, "story-3-1-alpha.md")
	x.commit("empty")
	x.put(implView, viewText(2, "done", entry("story-2-1", "done", "story-2-1-old.md"))+"x: \x00\n")
	x.put(old, storyText("done"))
	x.commit("sprint 2, with a NUL")
	clean := viewText(3, "in_progress", entry("story-3-1", "review", "story-3-1-alpha.md"))
	x.put(implView, clean+"x: \x00\n")
	x.put(alpha, storyText("review"))
	bad := x.commit("roll to 3, with a NUL")
	x.put(implView, clean)
	mended := x.commit("mended")

	want := implView + " at " + sprintShort(bad) + ": it holds a NUL byte at line 7; mend the file, commit it, and run again at the new commit"
	_, storiesErr := SprintStoriesAt(x.w, root, bad)
	_, statusErr := SprintStoryStatusAt(x.w, root, bad, alpha)
	_, historyErr := SprintViewHistory(x.w, root, bad, "", 3, alpha, false)
	for what, err := range map[string]error{"stories": storiesErr, "story status": statusErr, "history": historyErr} {
		if err == nil || err.Error() != want {
			t.Errorf("%s at the commit with the NUL: %v, want %q", what, err, want)
		}
	}

	if got, err := SprintStoriesAt(x.w, root, mended); err != nil || len(got) != 1 {
		t.Errorf("stories at the mended commit: %v %+v", err, got)
	}
	if at, err := SprintStoryStatusAt(x.w, root, mended, alpha); err != nil || at.RowStatus != "review" {
		t.Errorf("story status at the mended commit: %v %+v", err, at)
	}
	// The base holds the NUL, and so does the parent of the commit that created the stories directory.
	if h, err := SprintViewHistory(x.w, root, mended, bad, 3, alpha, false); err != nil || h.Since != bad {
		t.Errorf("history from a base with a NUL: %v %+v", err, h)
	}
	if got, err := SprintStoriesAtBase(x.w, root, bad); err != nil || len(got) != 1 {
		t.Errorf("stories at a base with a NUL: %v %+v", err, got)
	}
	if f, found, err := SprintReadAt(x.w, root, bad); err != nil || !found || f.Sprint != 3 {
		t.Errorf("the view at the commit: %v %v %+v", err, found, f)
	}
}

// The lenient reading answers the number where the strict one refuses the view: a NUL byte read as text.
func TestSprintNextNulAsText(t *testing.T) {
	x := newWorld(t)
	for _, p := range []string{implView, planView} {
		x.put(p, viewText(3, "in_progress")+"x: \x00\n")
	}
	if n, err := SprintNextNulAsText(x.w, x.w.Root); err != nil || n != 3 {
		t.Errorf("the lenient reading: %d %v", n, err)
	}
	if _, err := SprintNext(x.w, x.w.Root); err == nil || !strings.Contains(err.Error(), "it holds a NUL byte at line 3") {
		t.Errorf("the strict reading: %v", err)
	}
}
