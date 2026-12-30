package checks

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
	"ai-dlc/internal/steer"
)

// plainSeed puts a pipe, or a plain file with the text, at the path, in place of what is there.
func plainSeed(t *testing.T, path string, pipe bool, text string) {
	t.Helper()
	if err := os.RemoveAll(path); err != nil {
		t.Fatal(err)
	}
	if pipe {
		basetest.Pipe(t, path)
		return
	}
	artpathPut(t, filepath.Dir(path), filepath.Base(path), text)
}

// plainNone holds that nothing but plain files was opened.
func plainNone(t *testing.T, name string, opened func() []string) {
	t.Helper()
	if got := opened(); len(got) != 0 {
		t.Errorf("%s: opened %q", name, got)
	}
}

// A listed part that is a pipe is not sealed, and its checks are judged again; the plain part is carried from.
func TestPlainListedCarryPart(t *testing.T) {
	for _, pipe := range []bool{true, false} {
		a := newAdjudTree(t)
		a.judged()
		want := "ADJUDICATE 3 CARRY-REFUSED-CHECK\nCARRY 5 " + adjudPrior + "\nCARRY 6 " + adjudPrior + "\nADJUDICATE 7 NOT-DECLARED\nUNCARRIED-COUNT 2\n"
		if pipe {
			plainSeed(t, fmt.Sprintf("%s/%s.part-2of2.jsonl", record.AdjudDir(a.w), adjudPrior), true, "")
			want = adjudAllJudged("CARRY-PART-UNSEALED")
		}
		var opened func() []string
		a.w, opened = basetest.PlainOnly(a.w)
		a.plans(want)
		plainNone(t, fmt.Sprintf("a pipe %v", pipe), opened)
	}
}

// A listed transcript that is a pipe is an error, and no other place is read in its stead; beside a plain one the
// transcripts next to the one named are read.
func TestPlainListedCoverTranscript(t *testing.T) {
	w, _ := basetest.World(t)
	dir, beside := w.Root+"/given", w.Root+"/beside"
	plainSeed(t, beside+"/s.jsonl", false, "{}\n")
	w, opened := basetest.PlainOnly(w)
	c := &adjudCase{w: w}

	plainSeed(t, dir+"/.a.jsonl", true, "")
	want := "the transcript " + dir + "/.a.jsonl is there and is no plain file"
	if _, ok, err := c.corpus(beside+"/s.jsonl", dir); ok || err == nil || err.Error() != want {
		t.Errorf("a pipe: %v, %v; want %q", ok, err, want)
	}
	plainSeed(t, dir+"/.a.jsonl", false, "{}\n")
	if got, ok, err := c.corpus(beside+"/s.jsonl", dir); !ok || err != nil || got != (steer.Corpus{Dir: beside + "/"}) {
		t.Errorf("a plain file: %+v, %v, %v", got, ok, err)
	}
	plainNone(t, "both", opened)
}

// A listed transcript that is a pipe is passed over: the plain one after it is found, and alone it is no transcript.
func TestPlainListedEscTranscript(t *testing.T) {
	w, _ := basetest.World(t)
	dir := w.Root + "/talk"
	plainSeed(t, dir+"/a.jsonl", true, "")
	w, opened := basetest.PlainOnly(w)
	if escNamesTranscript(w, dir) {
		t.Error("a pipe alone counts as a transcript")
	}
	plainSeed(t, dir+"/b.jsonl", false, "{}\n")
	if !escNamesTranscript(w, dir) {
		t.Error("the plain transcript after the pipe is not found")
	}
	plainNone(t, "both", opened)
}

// A workflow file that is a pipe is refused as one that cannot be read; a plain one is judged.
func TestPlainListedWorkflow(t *testing.T) {
	w, _ := rulefileTreeOf(t, basetest.Installed())
	at := w.Root + "/.github/workflows/a.yml"
	w, opened := basetest.PlainOnly(w)

	plainSeed(t, at, true, "")
	r := base.Call(w, RulefileVerb)
	if r.Exit != 2 || !strings.Contains(string(r.PrintedErr), RulefileVerb+": cannot be read, so nothing is judged: ") || !strings.Contains(string(r.PrintedErr), at) {
		t.Errorf("a pipe: exit %d, %s%s", r.Exit, r.Printed, r.PrintedErr)
	}
	plainSeed(t, at, false, "on: push\n")
	if r := base.Call(w, RulefileVerb); r.Exit != 0 || !strings.Contains(string(r.Printed), "PATH_DORMANCY: CLEAN") {
		t.Errorf("a plain file: exit %d, %s%s", r.Exit, r.Printed, r.PrintedErr)
	}
	plainNone(t, "both", opened)
}

// The story file of an entry that is a pipe cannot be read, so the edges are not known; a plain one gives its edge.
func TestPlainListedHeldStory(t *testing.T) {
	x := newHeld(t)
	x.sprint(heldTestStory{key: "one", status: "done", index: "1-1"}, heldTestStory{key: "two", status: heldReady, index: "1-2", tip: "one"})
	at := x.abs(heldOutDir + "/planning-artifacts/s7/stories/story-1-2-x" + ".md")
	text, err := os.ReadFile(at)
	if err != nil {
		t.Fatal(err)
	}
	w, opened := basetest.PlainOnly(x.w)

	plainSeed(t, at, true, "")
	if edges, refused, err := heldEdges(w); err == nil || !strings.HasPrefix(err.Error(), "the story file of two cannot be read: ") {
		t.Errorf("a pipe: %+v, %q, %v", edges, refused, err)
	}
	plainSeed(t, at, false, string(text))
	if edges, refused, err := heldEdges(w); err != nil || refused != "" || len(edges) != 1 || edges[0].Key != "two" || edges[0].Pred != "one" {
		t.Errorf("a plain file: %+v, %q, %v", edges, refused, err)
	}
	plainNone(t, "both", opened)
}
