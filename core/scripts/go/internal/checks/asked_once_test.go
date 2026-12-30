package checks

import (
	"os"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// askedCount makes w count the git commands that end in these words.
func askedCount(w *base.World, words ...string) *int {
	n, run := new(int), w.Run
	w.Run = func(c base.Cmd) base.Out {
		if at := len(c.Argv) - len(words); at > 0 && c.Argv[0] == "git" && slices.Equal(c.Argv[at:], words) {
			*n++
		}
		return run(c)
	}
	return n
}

// Where the lead records lie is asked of git once for all the stories of a run, and each story's own record is still
// looked for. A run that could not ask says so, and the next one asks again.
func TestHeldRecordPlaceIsAskedOnce(t *testing.T) {
	basetest.Beside(t)
	x := newHeld(t)
	var stories []heldTestStory
	for _, i := range []string{"1-1", "1-2", "1-3"} {
		stories = append(stories, heldTestStory{key: "st-" + i, status: heldReady, index: i})
	}
	x.sprint(stories...)
	x.snapshot(heldText(heldImplStep, nil))
	x.put(".git/ai-dlc/stories/s7-1-2", "dispatch: x\n")
	run := x.w.Run
	x.w.Run = func(c base.Cmd) base.Out {
		if slices.Contains(c.Argv, "--git-common-dir") {
			return base.Out{Exit: 128}
		}
		return run(c)
	}
	x.refused(HeldStoriesVerb, "is not in a git repository")
	x.w.Run = run
	n := askedCount(&x.w, "rev-parse", "--git-common-dir")
	x.want(1, "UNACCOUNTED st-1-1 (1.1)", "UNACCOUNTED st-1-3 (1.3)", heldPendingEdges)
	if *n != 1 {
		t.Errorf("git was asked %d times where the records lie, want 1", *n)
	}
}

// The search for the session's transcript asks git once for all the rows of a snapshot, and each row gets its own time.
func TestArtifactBudgetTranscriptPlaceIsAskedOnce(t *testing.T) {
	basetest.Beside(t)
	f := artifactBudgetWorld(t)
	f.session("a1", "a2", "a3")
	f.ledger(artifactBudgetSpawn(artifactBudgetAgo(60), "dev", "a1") + artifactBudgetSpawn(artifactBudgetAgo(50), "dev", "a2") + artifactBudgetSpawn(artifactBudgetAgo(40), "dev", "a3"))
	f.snap(artifactBudgetHead + artifactBudgetFlight("a1", "dev", artifactBudgetAgo(60), "in-flight") +
		artifactBudgetFlight("a2", "dev", artifactBudgetAgo(49), "in-flight") + artifactBudgetFlight("a3", "dev", artifactBudgetAgo(40), "in-flight"))
	n := askedCount(&f.w, "rev-parse", "--path-format=absolute", "--git-common-dir")
	_, o, e := f.run()
	if *n != 1 || strings.Count(o+e, "LATE  ") != 1 || !strings.Contains(o+e, artifactBudgetAgo(50)) {
		t.Errorf("git was asked %d times, want 1, and the second row alone is late\n%s%s", *n, o, e)
	}
}

// Table 4 reads the story once at the head and every other document beside it, and a commit named twice is resolved once.
func TestTablesReadTheStoryOnce(t *testing.T) {
	basetest.Beside(t)
	b := tablesSeed(t, "[TODO]\n")
	b.next("st/other.md", "[TODO]\n")
	story, other := askedCount(&b.w, "cat-file", "blob", b.head+":"+tablesStory), askedCount(&b.w, "cat-file", "blob", b.head+":st/other.md")
	commit := askedCount(&b.w, "rev-parse", "-q", "--verify", b.head+"^{commit}")
	tablesWant(t, "two documents", b.at("4"), 1, "", "placeholders=2 ", "examined=2")
	if *story != 1 || *other != 1 || *commit != 1 {
		t.Errorf("read the story %d times, the other document %d, the head %d; want 1 each", *story, *other, *commit)
	}
	*commit = 0
	tablesWant(t, "one commit for both", base.Call(b.w, TablesVerb, "4", "--story-file", tablesStory, "--base", b.head, "--sha", b.head), 1, "", "placeholders=2 ")
	if *commit != 1 {
		t.Errorf("a commit named twice was resolved %d times", *commit)
	}
	tablesWant(t, "a wrong name given twice", base.Call(b.w, TablesVerb, "4", "--story-file", tablesStory, "--base", "nope", "--sha", "nope"), 2, "", "nope names no commit")
}

// falsifySchema puts the real schema of the sprint-status file where the layout keeps it.
func falsifySchema(t *testing.T, w base.World) string {
	t.Helper()
	data, err := os.ReadFile("../../../../schemas/sprint-status" + ".json")
	if err != nil {
		t.Fatal(err)
	}
	rel, ok := base.InLayout(w.Layout, "core/schemas/sprint-status"+".json")
	if !ok {
		t.Fatal("no place for the schema")
	}
	mutatePut(t, w.Root+"/"+rel, string(data), 0o644)
	return w.Root + "/" + rel
}
