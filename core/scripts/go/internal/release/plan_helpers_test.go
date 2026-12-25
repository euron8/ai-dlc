package release

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
)

// planGood is a live plan every rule accepts. Its lines are replaced one at a time by the tests.
var planGood = []string{
	"# Plan",
	"",
	"READ and FOLLOW " + planDir + "/p.md",
	"",
	"## Start here",
	"",
	"1. Read this. The other repository: never write it.",
	"2. Report to the operator on any question. Evidence: core/x.md:2.",
	"3. After the merge, re-derive the resume text of this file.",
	"4. Check it from a fresh checkout of origin/main as a stranger.",
	"",
	"### NEXT ACTIONS",
	"",
	"0. DESIGNATE THE LEAD. Survey with ListAgents; the lead never builds, owners build through hands and make",
	"   no edits: ai-dlc-hand-writer and ai-dlc-hand-reader. RELEASES BEFORE MEASUREMENTS. SHORTEST GATE FIRST.",
	"   NO IDLE SESSIONS. NO TIMING RUNS. RELEASE TEXT IS PREPARED IN ADVANCE. BUNDLE ONLY TO CUT WALL CLOCK.",
	"1. Build.",
	"2. ListAgents, then SendMessage it READ and FOLLOW " + planDir + "/p.md and stop.",
	"",
	"## Tail",
	"",
}

func planText(lines ...string) string { return strings.Join(lines, "\n") + "\n" }

// planWith is the good plan with one text replaced; old must be there.
func planWith(t *testing.T, old, new string) string {
	t.Helper()
	doc := planText(planGood...)
	if strings.Count(doc, old) == 0 {
		t.Fatalf("the good plan does not hold %q", old)
	}
	return strings.ReplaceAll(doc, old, new)
}

func planAnd(more ...string) string {
	return planText(append(append([]string{}, planGood...), more...)...)
}

func planPut(t *testing.T, w base.World, rel, text string) string {
	t.Helper()
	p := filepath.Join(w.Root, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func planGet(t *testing.T, w base.World, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(w.Root, rel))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func planGit(t *testing.T, w base.World, args ...string) {
	t.Helper()
	args = append([]string{"-c", "user.name=t", "-c", "user.email=t@example.invalid"}, args...)
	if out := base.Git(w, w.Root, args...); out.Err != nil || out.Exit != 0 {
		t.Fatalf("git %v: exit %d %v %s", args, out.Exit, out.Err, out.Stderr)
	}
}

func planRulesOf(fs []base.Finding) string {
	var out []string
	for _, f := range fs {
		if len(out) == 0 || out[len(out)-1] != f.Rule {
			out = append(out, f.Rule)
		}
	}
	return strings.Join(out, " ")
}
