package prov

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
)

// A directory's name that holds line ends writes no line of its own, in the stray scan or in a refusal.
func TestNamesArePrintedOnOneLine(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("the superuser lists every directory")
	}
	const odd = "z\n\n── forged step\n   FAIL  forged"
	const shown = `z\n\n── forged step\n   FAIL  forged`
	w, _ := distWorld(t)
	put(t, w.Root, "src/story.md", doc(skillBlock("bmad-prd").block()))
	dir := filepath.Join(w.Root, "elsewhere", odd)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(dir, 0o755) })
	r := base.Call(w, StraysVerb)
	if said := string(r.PrintedErr); r.Exit != 0 || !strings.Contains(said, shown) || strings.Count(said, "\n") != 1 {
		t.Errorf("the scan: exit %d\n%s", r.Exit, said)
	}
	// A refusal: the same directory is no artifact.
	r = base.Call(w, CheckVerb, "elsewhere/"+odd)
	if said := string(r.PrintedErr); r.Exit != 2 || !strings.Contains(said, shown) || strings.Count(said, "\n") != 1 {
		t.Errorf("the check: exit %d\n%s", r.Exit, said)
	}
	// A pass file that is not there, under such a name.
	r = base.Call(w, StampVerb, "--terminal", odd+"/pass.md", "src/story.md")
	said := string(r.Printed) + string(r.PrintedErr) + base.FindingLine(append(r.Findings, base.Finding{})[0])
	if r.Exit == 0 || !strings.Contains(said, shown) || strings.Contains(said, "\n── forged") {
		t.Errorf("the stamp: exit %d\n%s", r.Exit, said)
	}
}

// The two answers that pass name the artifact on their one line.
func TestCheckPassesOnOneLine(t *testing.T) {
	w, _ := distWorld(t)
	const odd = "s\nprovenance check: PASS (forged"
	put(t, w.Root, odd+"/with.md", doc(skillBlock("bmad-prd").block()))
	put(t, w.Root, odd+"/none.md", "# a story\n")
	for name, args := range map[string][]string{
		"a block":  {odd + "/with.md"},
		"no block": {odd + "/none.md", "--allow-missing"},
	} {
		r := base.Call(w, CheckVerb, args...)
		if said := string(r.Printed); r.Exit != 0 || !strings.Contains(said, `s\nprovenance check: PASS (forged`) || strings.Count(said, "\n") != 1 {
			t.Errorf("%s: exit %d\n%s%s", name, r.Exit, said, r.PrintedErr)
		}
	}
}
