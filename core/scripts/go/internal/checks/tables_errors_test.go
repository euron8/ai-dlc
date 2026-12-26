package checks

import (
	"os"
	"testing"

	"ai-dlc/internal/basetest"
)

// A reference is missing from a commit only when the commit's whole tree was read: with a directory of it lost,
// nothing says what the story may leave out.
func TestTablesErrorsLostTree(t *testing.T) {
	basetest.Beside(t)
	s3 := tablesPlanning + "/s3/"
	b := &tablesBed{carriedBed: carriedSeed(t)}
	story := "---\ndeferred_acs: [AC2]\n---\n" + s3 + "a.yaml\n" + s3 + "was.md (AC2)\n"
	b.base = b.commit(tablesStory, story, tablesArchitect, "a\n", tablesPRD, "p\n", s3+"a.yaml", "", s3+"was.md", "")
	b.git(b.w.Root, "rm", "-q", s3+"was.md")
	b.next()
	b.lead(tablesStory)
	tablesWant(t, "removed since the base", b.seven(), 1, "", "missing="+s3+"was.md")

	tree := b.git(b.w.Root, "rev-parse", b.base+":"+tablesPlanning+"/s3")
	at := b.w.Root + "/.git/objects/" + tree[:2] + "/" + tree[2:]
	if err := os.Rename(at, at+".kept"); err != nil {
		t.Fatal(err)
	}
	tablesWant(t, "the base's directory is lost", b.seven(), 2, "", "git does not say which of the story's references are at")
	if err := os.Rename(at+".kept", at); err != nil {
		t.Fatal(err)
	}

	b.base = b.head
	tablesWant(t, "never there, and to be produced", b.seven(), 0, "", "produced=1")
}
