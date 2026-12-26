package round

import (
	"os"
	"path/filepath"
	"testing"

	"ai-dlc/internal/base"
)

// convTestPut writes a file below the test world's root, directories included.
func convTestPut(t *testing.T, w base.World, rel, content string) string {
	t.Helper()
	p := filepath.Join(w.Root, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// convTestDoc is the path of a made-up document below a root.
func convTestDoc(name string) string { return "docs/" + name + ".md" }

// convTestPass is the text of a pass file: a block with the given lines, then a body.
func convTestPass(lines ...string) string {
	return string(convCoreBlock(lines...))
}

// convTestOpen opens a run over the arguments and fails the test when there is nothing to judge.
func convTestOpen(t *testing.T, w base.World, mode convMode, args ...string) *convRun {
	t.Helper()
	r, res := convOpen(w, ConvergeVerb, mode, args)
	if res != nil {
		t.Fatalf("the series did not open: %+v", *res)
	}
	return r
}

// convTestTold is a path that was looked for, or the error of looking.
func convTestTold(at string, err error) string {
	if err != nil {
		return "error: " + err.Error()
	}
	return at
}
