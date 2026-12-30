package prov

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
)

// The newest pass of a series that is a pipe cannot be read, and no older pass is stamped in its place; a plain one is
// stamped from.
func TestPlainListedSeriesPass(t *testing.T) {
	w, c := distWorld(t)
	put(t, w.Root, "work/s1-adv-p1.md", passOf(native().block()))
	story := put(t, w.Root, "work/story-1.md", tBody)
	pipe := filepath.Join(w.Root, "work/s1-adv-p2.md")
	basetest.Pipe(t, pipe)
	w, opened := basetest.PlainOnly(w)
	args := []string{"--series", "work/s1-adv", "work/story-1.md"}

	wantExit(t, "a pipe", Stamp(w, args), 2)
	if !strings.Contains(c.Stderr(), "terminal pass file work/s1-adv-p2.md cannot be read: it is no plain file") || slurp(t, story) != tBody {
		t.Errorf("a pipe: %s\n%s", c.Stderr(), slurp(t, story))
	}
	if err := os.Remove(pipe); err != nil {
		t.Fatal(err)
	}
	put(t, w.Root, "work/s1-adv-p2.md", passOf(native().block()))
	wantExit(t, "a plain file", Stamp(w, args), 0)
	if !strings.Contains(c.Stdout(), "stamped 1 of 1 story file(s) from work/s1-adv-p2.md") {
		t.Errorf("a plain file: %s", c.Stdout())
	}
	if got := opened(); len(got) != 0 {
		t.Errorf("opened %q", got)
	}
}

// A pass or a story that the caller names is opened, whatever it is.
func TestPlainTypedStamp(t *testing.T) {
	w, _ := distWorld(t)
	put(t, w.Root, "work/pass.md", passOf(native().block()))
	put(t, w.Root, "work/story.md", tBody)
	pipe := filepath.Join(w.Root, "work/pipe.md")
	basetest.Pipe(t, pipe)
	for name, args := range map[string][]string{
		"the pass":  {"--terminal", "work/pipe.md", "work/story.md"},
		"the story": {"--terminal", "work/pass.md", "work/pipe.md"},
	} {
		w, opened := basetest.PlainOnly(w)
		wantExit(t, name, Stamp(w, args), 2)
		if got := opened(); !reflect.DeepEqual(got, []string{pipe}) {
			t.Errorf("%s: opened %q, want the pipe that was named", name, got)
		}
	}
}
