package gate

import (
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// Shared by every test of the package. A test that needs more keeps it in its own file.

// setRules puts a stand-in in place of rules until the test ends.
func setRules(t *testing.T, f func(w base.World, verb string, args []string) base.Result, verbs ...string) {
	t.Helper()
	was := ruleFuncs
	ruleFuncs = maps.Clone(was)
	for _, verb := range verbs {
		if was[verb] == nil {
			t.Fatalf("no rule %s", verb)
		}
		ruleFuncs[verb] = func(w base.World, args []string) base.Result { return f(w, verb, args) }
	}
	basetest.Alone(t)
	t.Cleanup(func() { ruleFuncs = was })
}

// projectRules are the rules that judge more of a project than a test of the gate builds.
var projectRules = []string{ruleEscalations, ruleEscalationSet, ruleDraftStamps, ruleSpecAdoption, ruleSpecShape, ruleRequests, ruleScope,
	ruleLockedAnchor, ruleSpecJoin, ruleFalsifiable, ruleInvocations, ruleTrunkAudit, ruleRetroEvidence, ruleAuditEntries,
	ruleConservation, ruleConverge, ruleBudget, ruleLogEvidence, ruleRetroGate, ruleSeatsOwed}

// everyRulePasses makes each of them answer a pass that names its rule.
func everyRulePasses(t *testing.T) {
	t.Helper()
	pass := func(w base.World, verb string, args []string) base.Result {
		_, _ = w.Stdout.Write([]byte("PASS " + verb + "\n"))
		return base.Result{}
	}
	setRules(t, pass, projectRules...)
}

// put writes a file under the root, its directories included.
func put(t *testing.T, w base.World, rel, text string) {
	t.Helper()
	path := filepath.Join(w.Root, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// get is a file's text, "" when it is not there.
func get(t *testing.T, w base.World, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(w.Root, rel))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return string(b)
}

// tree is every file under the root outside git's directory, one line each: its name and its bytes. Two equal
// trees say that nothing was written, moved or removed between them.
func tree(t *testing.T, w base.World) string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(w.Root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(w.Root, p)
		if d.IsDir() {
			if rel == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		out = append(out, rel+" "+strings.ReplaceAll(string(b), "\n", `\n`))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(out)
	return strings.Join(out, "\n")
}

// git runs git in a directory of the test and fails the test when git does.
func git(t *testing.T, w base.World, dir string, args ...string) string {
	t.Helper()
	out := base.Git(w, dir, append([]string{"-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "maintenance.auto=false"}, args...)...)
	if out.Err != nil || out.Exit != 0 {
		t.Fatalf("git %v: %v %s", args, out.Err, out.Stderr)
	}
	return strings.TrimRight(string(out.Stdout), "\n")
}
