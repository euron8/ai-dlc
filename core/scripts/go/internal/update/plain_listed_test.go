package update

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// A mark that is a pipe is never opened: whether its process lives is not known, so the sweep is an error and nothing goes. With a
// plain mark under that name the sweep takes away what no living process uses.
func TestIncomingSweepPipe(t *testing.T) {
	basetest.Beside(t)
	w, c := basetest.World(t)
	w, opened := basetest.PlainOnly(w)
	c.SetAlive(501, time.Unix(1000, 0))
	home := filepath.Join(w.Root, "incoming")
	used, ended, unmarked := strings.Repeat("a", 40), strings.Repeat("b", 40), strings.Repeat("c", 40)
	mark, old := incomingMarkName(used, 501), incomingMarkName(ended, 502)
	for _, tree := range []string{used, ended, unmarked} {
		put(t, home, tree+"/in", "x")
	}
	put(t, home, old, "1000\n")
	there := func() (names string) {
		all, err := os.ReadDir(home)
		must(t, err)
		for _, e := range all {
			names += e.Name() + "\n"
		}
		return names
	}

	basetest.Pipe(t, filepath.Join(home, mark))
	before := there()
	_, err := incomingSweep(w, home)
	if err == nil || base.NothingThere(err) || !strings.Contains(err.Error(), mark+" is neither a plain file nor a directory") {
		t.Errorf("a pipe as a mark: %v", err)
	}
	if after := there(); after != before {
		t.Errorf("a pipe as a mark: there were\n%sand now\n%s", before, after)
	}

	must(t, os.Remove(filepath.Join(home, mark)))
	put(t, home, mark, "1000\n")
	others, err := incomingSweep(w, home)
	if err != nil || len(others) != 1 || !others[used] {
		t.Errorf("a plain mark: %v %v", others, err)
	}
	if after := there(); after != used+"\n"+mark+"\n" {
		t.Errorf("a plain mark: there is now\n%s", after)
	}
	if at := opened(); len(at) != 0 {
		t.Errorf("opened %q", at)
	}
}
