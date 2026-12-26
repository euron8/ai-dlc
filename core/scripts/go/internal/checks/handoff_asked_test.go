package checks

import (
	"os"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
)

// A story named in another case is not the tracked one, and a path from the root in another case is in no part of
// the repository: neither as the story asked for nor as a capture the story cites.
func TestHandoffStoryCase(t *testing.T) {
	basetest.Beside(t)
	b := handoffSeed(t, handoffGoPaths[1], "module x\n")
	root := b.w.Root
	good := "$ x\nhead: " + b.base + "\n"
	b.write(root, "ev/a.txt", good)
	top := func(at string) string { return checksOtherCase(t, b.w, at, "TestHandoffStoryCase") }
	for _, c := range []struct{ name, capture, printed string }{
		{"as it is stored", root + "/ev/a.txt", "ev/a.txt\n"}, {"in another case", top(root + "/ev/a.txt"), ""},
	} {
		frozen := b.hand(handoffHanded{b.base, "RED " + c.capture + "\n", []string{"ev/a.txt", good}})[0]
		if r := b.want("a capture "+c.name, 0, nil, HandoffCapturesVerb, handoffAt, frozen); string(r.Printed) != c.printed {
			t.Errorf("a capture %s: %q, want %q", c.name, r.Printed, c.printed)
		}
	}
	frozen := b.hand(handoffHanded{b.base, "RED ev/a.txt\n", []string{"ev/a.txt", good}})[0]
	b.git(root, "checkout", "-q", "-f", "--detach", frozen)
	at := root + "/" + handoffAt
	other := checksOtherCase(t, b.w, at, "stories")
	b.want("as it is stored", 0, []string{"!story-untracked"}, HandoffEvidenceVerb, at, b.base, frozen)
	for _, story := range []string{other, strings.TrimPrefix(other, root+"/")} {
		b.want("the story in another case", 1, []string{"story-untracked STORIES/"}, HandoffEvidenceVerb, story, b.base, frozen)
	}
	b.want("the top level in another case", 2, []string{"outside the repository"}, HandoffCapturesVerb, top(at), frozen)
}

// A story that is a link is read when the link names its file by the root's own name; by the root's name in another
// case it leads out of the repository. -C in another case is not the top level by its own name, so a path that opens with ./ is refused.
func TestHandoffRootCase(t *testing.T) {
	b := handoffSeed(t, "t/a.py", "def one():\n")
	tracked := b.base
	b.write(b.w.Root, "real.md", handoffStatus+handoffDone, "stories/x", "")
	other := checksOtherCase(t, b.w, b.w.Root+"/real.md", "TestHandoffRootCase")
	for _, c := range []struct {
		link, to string
		exit     int
		words    []string
	}{{"stored.md", b.w.Root + "/real.md", 0, nil}, {"other.md", other, 2, []string{"the story is a link to a file outside"}}} {
		if err := os.Symlink(c.to, b.w.Root+"/stories/"+c.link); err != nil {
			t.Fatal(err)
		}
		b.want("a link to "+c.link, c.exit, c.words, HandoffCapturesVerb, "stories/"+c.link, "HEAD")
	}
	root := strings.TrimSuffix(other, "/real.md")
	b.write(b.w.Root, "s.md", handoffRows+"| S | c | test | ./t/a.py::one |\n")
	b.want("a story by the root in another case", 2, []string{"outside the repository"}, HandoffCapturesVerb, "-C", root, root+"/real.md", "HEAD")
	b.want("-C by its stored name", 0, nil, HandoffStrategyVerb, "-C", b.w.Root, tracked, "s.md")
	b.want("-C in another case", 1, []string{"node-missing", "read only from"}, HandoffStrategyVerb, "-C", root, tracked, "s.md")
}
