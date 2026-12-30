package update

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// A write that a test hands to selfupGit is the test's, not the program's, so it owes a word. The test needs only an empty World, which writes
// the start down (docs/go-unit-standards.md 5.10, degree 3).
func TestSelfupGitWritesAreTheTests(t *testing.T) {
	list := filepath.Join(t.TempDir(), "list")
	t.Setenv(base.ListMakersEnv, list) // before World, which reads it
	w, _ := basetest.World(t)
	// The answer is ignored: there is nothing to commit, and the line is written before git starts.
	selfupGit(w.Run, base.Cmd{Dir: w.Root}, "commit", "--dry-run")
	text, err := os.ReadFile(list)
	for _, line := range strings.Split(string(text), "\n") {
		if strings.HasPrefix(line, "writes\t") && strings.Contains(line, "\tTestSelfupGitWritesAreTheTests\tcommit\t") {
			return
		}
	}
	t.Errorf("the write is not listed as the test's: %q, %v", text, err)
}
