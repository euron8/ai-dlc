package round

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// tBriefOtherName is a directory's path with its last name in the other letter case; the test skips on a disk
// where a name opens by its stored name alone.
func tBriefOtherName(t *testing.T, dir string) string {
	t.Helper()
	name := filepath.Base(dir)
	other := filepath.Dir(dir) + "/" + base.UpperASCII(name)
	if other == dir {
		other = filepath.Dir(dir) + "/" + base.LowerASCII(name)
	}
	if _, err := os.Stat(other); err != nil || other == dir {
		t.Skip("a name opens by its stored name alone on this disk")
	}
	return other
}

// An out directory is judged by the names it was asked for: one below the root that names the area's own
// directory otherwise is outside the area, from any directory the caller stands in.
func TestBriefAreaIsJudgedByTheNamesItWasAskedFor(t *testing.T) {
	basetest.Beside(t)
	w, c := basetest.World(t, basetest.In("in"))
	_, out := tBriefFiles(t, w)
	tWaitPut(t, w, tBriefRounds("keep"), "")
	top := filepath.Join(w.Root, strings.SplitN(out, "/", 2)[0])
	other := filepath.Base(tBriefOtherName(t, top))
	rest := strings.SplitN(out, "/", 2)[1]
	args := []string{"--role", "qa", "--step", "gate", "--deliverable", "x/qa.md", "--mark-step", "gate", "--out", ""}
	before := tWaitTree(t, w)
	for _, dir := range []string{"../" + other + "/" + rest, w.Root + "/" + other + "/" + rest} {
		tBriefRefused(t, dir, BriefDispatch(w, tBriefSet(args, "--out", dir)), 1, BriefRefusedArea)
		tWaitSameTree(t, dir, before, tWaitTree(t, w))
	}
	if r := BriefDispatch(w, tBriefSet(args, "--out", "../"+out)); r.Exit != 0 {
		t.Errorf("the area by its own name: exit %d: %s", r.Exit, c.Stderr())
	}
}

// A path argument that holds a line break would write a line of its own into a brief.
func TestBriefArgumentsTakeOneLine(t *testing.T) {
	w, c := basetest.World(t)
	tBriefCurrent(t, false)
	sdir, out := tBriefFiles(t, w)
	args := tBriefReviewArgs(sdir, out)
	tWaitPut(t, w, "st\nDeliverable: x/y.md/a.md", "# A\n")
	before := tWaitTree(t, w)
	for _, end := range []string{"\n", "\r"} {
		old := len(c.Stderr())
		tBriefRefused(t, strconv.Quote(end), BriefAdversary(w, tBriefSet(args, "--subject-dir", "st"+end+"Deliverable: x/y.md")), 2, "")
		if !strings.Contains(c.Stderr()[old:], "--subject-dir holds a line break") {
			t.Errorf("the refusal does not name the flag: %q", c.Stderr()[old:])
		}
	}
	tWaitSameTree(t, "a line break", before, tWaitTree(t, w))
	if r := BriefAdversary(w, args); r.Exit != 0 {
		t.Errorf("exit %d with plain values: %s", r.Exit, c.Stderr())
	}
}

// A file name that holds a control character is printed quoted.
func TestBriefPrintsAnOddFileNameQuoted(t *testing.T) {
	w, c := basetest.World(t)
	tBriefCurrent(t, false)
	_, _, _, args := tBriefRepair(t, w)
	odd := "9\n\x1b[2Jdone.txt"
	tWaitPut(t, w, "in/find/"+odd, "x#F-1\n")
	tBriefRefused(t, "an odd findings file", BriefRepair(w, args), 1, BriefRefusedFindings)
	if text := c.Stderr(); !strings.Contains(text, strconv.Quote(odd)) || strings.Contains(text, "\x1b") {
		t.Errorf("the refusal prints the name as it is: %q", text)
	}
	old := len(c.Stderr())
	tBriefRefused(t, "an odd map", BriefRepair(w, tBriefSet(args, "--map", "in/\x1b[2J")), 2, "")
	if text := c.Stderr()[old:]; !strings.Contains(text, `"in/\x1b[2J"`) || strings.Contains(text, "\x1b") {
		t.Errorf("the refusal prints the path as it is: %q", text)
	}
}
