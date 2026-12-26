package basetest

import (
	"os"
	"strings"
	"testing"

	"ai-dlc/internal/base"
)

// A command a test World starts sees a home and a temporary directory of the test's own, both there and both
// outside the project, and no two Worlds share them.
func TestCommandsHaveAHomeOfTheirOwn(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 2; i++ {
		w, _ := World(t)
		out := w.Run(base.Cmd{Argv: []string{"sh", "-c", `printf '%s\n%s\n' "$HOME" "$TMPDIR"`}})
		dirs := strings.Split(strings.TrimSuffix(string(out.Stdout), "\n"), "\n")
		if out.Err != nil || len(dirs) != 2 {
			t.Fatalf("%+v", out)
		}
		for j, name := range []string{"HOME", "TMPDIR"} {
			st, err := os.Stat(dirs[j])
			if err != nil || !st.IsDir() {
				t.Errorf("%s=%q is no directory: %v", name, dirs[j], err)
			}
			if dirs[j] == os.Getenv(name) || strings.HasPrefix(dirs[j], w.Root) || seen[dirs[j]] {
				t.Errorf("%s=%q is the caller's, in the project or another World's", name, dirs[j])
			}
			seen[dirs[j]] = true
		}
	}
}
