package record

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// What a view of these tests holds. The last three are no text: nothing is there, or something that is no plain file.
const (
	besideWhole    = "sprint: 7\nstatus: in_progress\n"
	besideNul      = "sprint: 7\x00\nstatus: in_progress\n"
	besideLarge    = "sprint: " + numberLong + "\nstatus: in_progress\n"
	besideNulLarge = "sprint: 8\x00\n" + besideLarge
	besideLargeNul = "sprint: " + numberLong + "\nsprint: 8\x00\nstatus: in_progress\n"
	besideAbsent   = ""
	besidePipe     = "(a pipe)"
	besideDir      = "(a directory)"
	besideNowhere  = "(a link that leads nowhere)"
)

// beside puts one view in place of what stood there.
func (x *tw) beside(rel, holds string) {
	x.t.Helper()
	p := x.abs(rel)
	err := os.MkdirAll(filepath.Dir(p), 0o755)
	if err == nil {
		if err = os.Remove(p); errors.Is(err, os.ErrNotExist) {
			err = nil
		}
	}
	if err != nil {
		x.t.Fatal(err)
	}
	switch holds {
	case besideAbsent:
	case besidePipe:
		err = syscall.Mkfifo(p, 0o644)
	case besideDir:
		err = os.Mkdir(p, 0o755)
	case besideNowhere:
		err = os.Symlink(p+"-nowhere", p)
	default:
		err = os.WriteFile(p, []byte(holds), 0o644)
	}
	if err != nil {
		x.t.Fatal(err)
	}
}

// besideAnswer is one answer of a sprint reader, written out: the number, or the exit, the outcome and the words.
func besideAnswer(n int, err error) string {
	if err == nil {
		return sprintItoa(n)
	}
	var se *SprintError
	if !errors.As(err, &se) {
		return "no SprintError: " + err.Error()
	}
	return "exit " + sprintItoa(se.Exit) + " " + se.Outcome + ": " + se.Msg
}

func (x *tw) besideNulSaid(at ...string) string {
	for i, rel := range at {
		at[i] = x.abs(rel) + " at line 1"
	}
	return "exit 1 " + SprintOutcomeNulAtSprint + ": no sprint number is read past a NUL byte in " + strings.Join(at, " and in ") + ". Never guess the number."
}

func (x *tw) besideLargeSaid(rel string) string {
	return "exit 2 : " + x.abs(rel) + ": `sprint:`: the number " + numberLong + " is too large to read"
}

func (x *tw) besidePipeSaid(rel string) string {
	return "exit 2 : cannot read " + x.abs(rel) + ": it is no plain file"
}

// A view whose sprint a NUL byte leaves unread is refused as such by the lenient reading, also where another fault is
// read first. With no such view the first thing that is wrong is the answer, word for word.
func TestSprintNulBesideAnotherCause(t *testing.T) {
	x := newWorld(t)
	for _, c := range []struct{ name, impl, plan, want string }{
		{"a damaged view, then a number too large", besideNul, besideLarge, x.besideNulSaid(implView)},
		{"a number too large, then a damaged view", besideLarge, besideNul, x.besideNulSaid(planView)},
		{"one file, damaged above a number too large", besideNulLarge, besideAbsent, x.besideNulSaid(implView)},
		{"a whole view, then that file", besideWhole, besideNulLarge, x.besideNulSaid(planView)},
		{"that file, then a damaged view: both are named", besideNulLarge, besideNul, x.besideNulSaid(implView, planView)},
		{"a damaged view, then a pipe, which is never read", besideNul, besidePipe, x.besideNulSaid(implView)},
		{"a pipe, which is never read, then a damaged view", besidePipe, besideNul, x.besideNulSaid(planView)},
		{"a directory, which is no view, then a damaged view", besideDir, besideNul, x.besideNulSaid(planView)},
		{"a link that leads nowhere, then a damaged view", besideNowhere, besideNul, x.besideNulSaid(planView)},

		{"no damaged line: a pipe, then a number too large", besidePipe, besideLarge, x.besidePipeSaid(implView)},
		{"no damaged line: a number too large, then a pipe", besideLarge, besidePipe, x.besideLargeSaid(implView)},
		{"no damaged line: two numbers too large", besideLarge, besideLarge, x.besideLargeSaid(implView)},
		{"a whole view, then a number too large", besideWhole, besideLarge, x.besideLargeSaid(planView)},
		{"a whole view, then a pipe", besideWhole, besidePipe, x.besidePipeSaid(planView)},
		{"a pipe, then a whole view", besidePipe, besideWhole, x.besidePipeSaid(implView)},
		{"a pipe alone", besidePipe, besideAbsent, x.besidePipeSaid(implView)},
		{"a directory, which is no view, then a number too large", besideDir, besideLarge, x.besideLargeSaid(planView)},
		// The first line that is read is whole, so nothing of this file is marked.
		{"stated limit: one file, a number too large above the damaged line", besideLargeNul, besideAbsent, x.besideLargeSaid(implView)},

		{"two whole views", besideWhole, besideWhole, "7"},
		{"no view at all", besideAbsent, besideAbsent, "1"},
		{"a damaged view alone", besideNul, besideAbsent, x.besideNulSaid(implView)},
	} {
		x.beside(implView, c.impl)
		x.beside(planView, c.plan)
		if got := besideAnswer(SprintNextNulAsText(x.w, x.w.Root)); got != c.want {
			t.Errorf("%s:\n got %q\nwant %q", c.name, got, c.want)
		}
	}
}

// The three failures of a view that no tree lays for every user, each beside a damaged view and beside a whole one.
func TestSprintNulBesideAFailedRead(t *testing.T) {
	x := newWorld(t)
	x.beside(implView, besideWhole)
	for _, kind := range []string{"lstat", "stat", "read"} {
		fail := kind + " " + x.abs(implView)
		why := "exit 2 : cannot look at "
		if kind == "read" {
			why = "exit 2 : cannot read "
		}
		why += x.abs(implView) + ": " + (&os.PathError{Op: kind, Path: x.abs(implView), Err: syscall.EIO}).Error()
		for _, c := range []struct{ name, plan, want string }{
			{"a damaged view", besideNul, x.besideNulSaid(planView)},
			{"a whole view", besideWhole, why},
		} {
			x.beside(planView, c.plan)
			w, _ := askedOf(x.w, fail, 1)
			if got := besideAnswer(SprintNextNulAsText(w, w.Root)); got != c.want {
				t.Errorf("a failed %s beside %s:\n got %q\nwant %q", kind, c.name, got, c.want)
			}
		}
	}
}

// The strict reading ends at the first view that gives no answer, exit 2, and looks at no later one.
func TestSprintNulBesideStrictReading(t *testing.T) {
	x := newWorld(t)
	nul := "exit 2 : " + x.abs(implView) + ": it holds a NUL byte at line 1"
	for _, c := range []struct{ name, impl, plan, want string }{
		{"a damaged view alone", besideNul, besideAbsent, nul},
		{"a damaged view, then a number too large", besideNul, besideLarge, nul},
		{"a number too large, then a damaged view", besideLarge, besideNul, x.besideLargeSaid(implView)},
		{"one file, damaged above a number too large", besideNulLarge, besideAbsent, nul},
	} {
		x.beside(implView, c.impl)
		x.beside(planView, c.plan)
		w, a := askedOf(x.w, "", 0)
		if got := besideAnswer(SprintNext(w, w.Root)); got != c.want {
			t.Errorf("%s:\n got %q\nwant %q", c.name, got, c.want)
		}
		asked := strings.Join(a.asked, "\n")
		if !strings.Contains(asked, "read "+x.abs(implView)) || strings.Contains(asked, x.abs(planView)) {
			t.Errorf("%s: what was asked:\n%s", c.name, asked)
		}
	}
}

// A file that gives no answer hands out no reading of itself beside the error.
func TestSprintNulBesideHandsOutNoFile(t *testing.T) {
	for name, parsed := range map[string]sprintReader{"strict": sprintParsed, "lenient": sprintParsedNulAsText} {
		f, err := parsed(schemaOf(t), []byte(besideNulLarge), "v.yaml")
		if err == nil || f.HasSprint || f.Raw != nil || f.NulLine != 0 {
			t.Errorf("%s: %v %+v", name, err, f)
		}
	}
}

// `ruling lookup` names the damaged line as its reason and not the other cause. The exit is 2 either way.
func TestSprintNulBesideRulingLookup(t *testing.T) {
	g := decRulingReal(t)
	x := decRulingWorld(t, g, decRulingAnswerSeed(g))
	nul, large := "a NUL byte in ", "too large to read"
	for _, c := range []struct{ name, impl, plan, says, not string }{
		{"a damaged view, then a number too large", besideNul, besideLarge, nul + x.abs(implView) + " at line 1", large},
		{"a number too large, then a damaged view", besideLarge, besideNul, nul + x.abs(planView) + " at line 1", large},
		{"one file, damaged above a number too large", besideNulLarge, besideAbsent, nul + x.abs(implView) + " at line 1", large},
		{"stated limit: one file, a number too large above the damaged line", besideLargeNul, besideAbsent, large, nul},
		{"a whole view, then a number too large", besideWhole, besideLarge, large, nul},
	} {
		x.beside(implView, c.impl)
		x.beside(planView, c.plan)
		r, out, errOut := x.run(DecRulingLookupVerb, decRulingTestHeader)
		said := out + errOut
		if r.Exit != 2 || !strings.Contains(said, "cannot resolve the current sprint") || !strings.Contains(said, c.says) || strings.Contains(said, c.not) {
			t.Errorf("%s: exit %d, want the reason %q:\n%s", c.name, r.Exit, c.says, said)
		}
	}
	x.beside(implView, besideWhole)
	x.beside(planView, besideWhole)
	if r, out, _ := x.run(DecRulingLookupVerb, decRulingTestHeader); r.Exit != 0 || !strings.Contains(out, "SR-1") {
		t.Errorf("two whole views: exit %d %q", r.Exit, out)
	}
}

// At a commit such a file is answered in the words of its own reader: the frozen read names the NUL byte, the reads of
// what is already in history name the number.
func TestSprintNulBesideAtACommit(t *testing.T) {
	x := newWorldToChange(t, basetest.OnlyThisTest)
	root := x.w.Root
	old, alpha := x.storyRel(2, "story-2-1-old.md"), x.storyRel(3, "story-3-1-alpha.md")
	x.commit("empty")
	x.put(implView, besideNulLarge+"stories:\n"+entry("story-2-1", "done", "story-2-1-old.md"))
	x.put(old, storyText("done"))
	bad := x.commit("a view that is damaged above a number too large")
	x.put(implView, viewText(3, "in_progress", entry("story-3-1", "review", "story-3-1-alpha.md")))
	x.put(alpha, storyText("review"))
	roll := x.commit("roll to 3")

	at := "exit 2 : " + implView + " at "
	large := ": `sprint:`: the number " + numberLong + " is too large to read"
	frozen := at + sprintShort(bad) + ": it holds a NUL byte at line 1; mend the file, commit it, and run again at the new commit"
	for _, c := range []struct {
		name string
		ask  func(w base.World) error
		want string
	}{
		{"the view", func(w base.World) error { _, _, err := SprintReadAt(w, root, bad); return err }, at + sprintShort(bad) + large},
		{"the stories at a base", func(w base.World) error { _, err := SprintStoriesAtBase(w, root, bad); return err }, at + sprintShort(bad) + large},
		{"the stories", func(w base.World) error { _, err := SprintStoriesAt(w, root, bad); return err }, frozen},
		{"the story status", func(w base.World) error { _, err := SprintStoryStatusAt(w, root, bad, old); return err }, frozen},
		{"the history to it", func(w base.World) error { _, err := SprintViewHistory(w, root, bad, "", 2, old, false); return err }, frozen},
		{"the history from it", func(w base.World) error { _, err := SprintViewHistory(w, root, roll, bad, 3, alpha, false); return err }, at + "the base " + sprintShort(bad) + large},
		{"the history past it", func(w base.World) error { _, err := SprintViewHistory(w, root, roll, "", 3, alpha, false); return err }, at + "the parent of " + sprintShort(roll) + large},
	} {
		if got := besideAnswer(0, c.ask(x.w)); got != c.want {
			t.Errorf("%s:\n got %q\nwant %q", c.name, got, c.want)
		}
	}
	if got, err := SprintStoriesAt(x.w, root, roll); err != nil || len(got) != 1 {
		t.Errorf("the stories at the whole view: %v %+v", err, got)
	}
}
