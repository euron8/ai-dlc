package jointest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The release program's one word `check`, which runs every push rule, is a command a file may write; the
// same word for a program with no push rule, and a longer word that only starts like it, are not.
func TestAFileMayNameThePushGroup(t *testing.T) {
	reg := builtRegistry(t)
	dir := t.TempDir()
	for _, c := range []struct {
		name, line string
		problems   int
	}{
		{"group.md", seeded("ai-dlc-release", "check"), 0},
		{"rule.md", seeded("ai-dlc-release", "check", "release-version"), 0},
		{"longer.md", seeded("ai-dlc-release", "checks"), 1},
		{"other.md", seeded("ai-dlc-update", "check"), 1},
	} {
		if err := os.WriteFile(filepath.Join(dir, c.name), []byte("# step\n\n"+c.line+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		problems, read := checkFiles(dir, []string{c.name}, reg)
		if read != 1 || len(problems) != c.problems {
			t.Errorf("%s: read %d, problems %v, want %d", c.name, read, problems, c.problems)
		}
		if c.problems == 1 && len(problems) == 1 && !strings.Contains(problems[0], c.name+":3:") {
			t.Errorf("%s: the problem names another line: %s", c.name, problems[0])
		}
	}
}
