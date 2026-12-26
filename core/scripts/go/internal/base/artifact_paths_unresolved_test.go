package base_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
)

// A grammar file whose name cannot be resolved is refused: it is not read under the path as given.
func TestPathsArtifactGrammarThatCannotBeResolved(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("the superuser lists every directory: no name can be made that cannot be resolved")
	}
	w, _ := basetest.World(t)
	artifactTree(t, w.Root, "core/skills/ai-dlc")
	g := artifactPut(t, w.Root, "shut/g.md", "```scan-roots\nz\n```\nareas:\n  z\n")
	shut := filepath.Dir(g)

	// The directory can be listed: the file is read, and answered as the system resolves it.
	artifactWant(t, w, 0, "z\n", "scan-roots", "--grammar", "shut/g.md")
	artifactWant(t, w, 0, g+"\n", "grammar-file", "--grammar", "shut/g.md")
	// A name that is not there is read as missing, as before.
	artifactWant(t, w, 2, "", "areas", "--grammar", "shut/none.md")

	if err := os.Chmod(shut, 0o111); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(shut, 0o755) })
	for _, what := range []string{"scan-roots", "areas", "grammar-file"} {
		got, r := artifactRun(w, what, "--grammar", "shut/g.md")
		if r.Exit != 2 || got != "" || !strings.Contains(string(r.PrintedErr), "does not resolve") {
			t.Errorf("%s with a grammar file whose name cannot be resolved: exit %d, printed %q, %q", what, r.Exit, got, r.PrintedErr)
		}
	}
	// A name that is not there, in the same directory: still read as missing.
	artifactWant(t, w, 2, "", "areas", "--grammar", "shut/none.md")
}
