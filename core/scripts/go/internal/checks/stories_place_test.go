package checks

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// storiesMoved is a stories directory other than the one the schema declares today.
const storiesMoved = record.OutputName + "/planning-artifacts/s{sprint}/tales"

// storiesDeclare writes the sprint schema of the tree this test is built from into a World's project, with its
// stories directory moved to declared; "" is where it lies today.
func storiesDeclare(t *testing.T, w base.World, declared string) {
	t.Helper()
	const schema = "core/schemas/sprint-status.json"
	root := replacedRoot(t)
	data, err := os.ReadFile(filepath.Join(root, schema))
	if err != nil {
		in, _ := base.InLayout(base.Installed, schema)
		if data, err = os.ReadFile(filepath.Join(root, in)); err != nil {
			t.Fatal(err)
		}
	}
	rel, _ := base.InLayout(w.Layout, schema)
	at := filepath.Join(w.Root, rel)
	mutatePut(t, at, string(data), 0o644)
	if declared == "" {
		return
	}
	s, err := record.SprintLoadSchema(w)
	if err != nil {
		t.Fatal(err)
	}
	mutatePut(t, at, strings.Replace(string(data), `"`+s.StoriesDirT+`"`, `"`+declared+`"`, 1), 0o644)
	if s, err = record.SprintLoadSchema(w); err != nil || s.StoriesDirT != declared {
		t.Fatalf("the schema was not moved to %s (%v)", declared, err)
	}
}

// A held story's lead record is looked for under the sprint its file's directory names.
func TestHeldStoriesPlace(t *testing.T) {
	basetest.Beside(t)
	for _, c := range []struct {
		name, declared, dir string
		known               bool // the directory gives the sprint
	}{
		{"today's", "", heldOutDir + "/planning-artifacts/s7/stories", true},
		{"beside today's", "", heldOutDir + "/planning-artifacts/s7/tales", false},
		{"a longer name", "", heldOutDir + "/planning-artifacts/xs7/stories", false},
		{"moved", storiesMoved, heldOutDir + "/planning-artifacts/s7/tales", true},
		{"moved, beside it", storiesMoved, heldOutDir + "/planning-artifacts/s7/stories", false},
		{"moved, the sprint last", "docs/tales/{sprint}", "docs/tales/7", true},
		{"moved, the sprint last, elsewhere", "docs/tales/{sprint}", "docs/7", false},
	} {
		x := newHeld(t)
		storiesDeclare(t, x.w, c.declared)
		x.sprint(heldTestStory{key: "a", status: heldReady, file: c.dir + "/story-1-1-x.md"})
		x.put(".git/ai-dlc/stories/s7-1-1", "dispatch: x\n")
		x.snapshot(heldText(heldImplStep, nil))
		exit, out, said := x.run(HeldStoriesVerb)
		if exit != map[bool]int{true: 0, false: 1}[c.known] || strings.Contains(out, "UNACCOUNTED a (1.1)") == c.known {
			t.Errorf("%s: exit %d\n%s%s", c.name, exit, out, said)
		}
	}
	x := newHeld(t)
	x.sprint(heldTestStory{key: "a", status: heldReady, index: "1-1"})
	x.snapshot(heldText(heldImplStep, nil))
	storiesDeclare(t, x.w, storiesMoved+"/")
	x.refused(HeldStoriesVerb, "where the stories lie cannot be told")
}

// The flat layout kept every sprint's stories in one directory named stories, before a sprint had one of its own. A
// tree not yet migrated from it is told so wherever stories are declared to lie today.
func TestFlatStoriesPlace(t *testing.T) {
	basetest.Beside(t)
	p := closeMandNew(t)
	area := record.OutputPath(p.w, "planning-artifacts")
	p.drop(p.stories())
	storiesDeclare(t, p.w, storiesMoved)
	p.want("moved: no story", 0, "6", "CHECK 6: SKIP")
	p.put(area+"/stories/story-1.md", "x\n")
	p.want("moved: the flat layout", 1, "", "CHECK 6: FAIL — 0 of 1 story file(s)")

	w, _ := artpathWorld(t, []string{"box/one/s7/tales/notes.md", "box/one/stories/notes.md"})
	storiesDeclare(t, w, storiesMoved)
	artpathWant(t, base.Call(w, ArtpathVerb), 0, "", "", "examined", "2", "story_no_sprint", "1")
}
