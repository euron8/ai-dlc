package state

import (
	"errors"
	"maps"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

const (
	reviewVerdictsPrior = "Verdict: NEEDS_REWORK\nreviewed-sha: abc\n## Findings\n### Critical\n#### One\n#### Two\n"
	reviewVerdictsBoth  = "carried: One \u2014 resolved\ncarried: Two \u2014 resolved\n"
)

// Must-not 26: a later pass is held to the findings of the pass before it by the real check.
func TestReviewVerdictsCarriedReal(t *testing.T) {
	const yes, qa, verdicts = "Verdict: APPROVED\n", "Verdict: PASS\n", "## Verdict\nPASS | NEEDS_REWORK\n"
	one := map[string]string{"r/o.md": yes}
	for _, c := range []struct {
		name  string
		files map[string]string
		args  string
		exit  int
		out   string // the line of the review, whole, or up to a closing "..."
	}{
		{"every finding answered", map[string]string{"r/s.md": reviewVerdictsPrior, "r/s-p2.md": yes + reviewVerdictsBoth}, "r/s.md", 0,
			"PASS r/s.md -> r/s-p2.md APPROVED"},
		{"the later pass is the one named", map[string]string{"r/s.md": reviewVerdictsPrior, "r/s-p2.md": yes + reviewVerdictsBoth}, "r/s-p2.md", 0,
			"PASS r/s-p2.md APPROVED"},
		{"one finding not answered", map[string]string{"r/s.md": reviewVerdictsPrior, "r/s-p2.md": yes + "carried: One \u2014 resolved\n"}, "r/s.md", 1,
			"FAIL r/s.md -> r/s-p2.md carried findings: FAIL: prior Critical finding has no carried: line in r/s-p2.md: Two"},
		{"no finding answered", map[string]string{"r/s.md": reviewVerdictsPrior, "r/s-p2.md": yes}, "r/s-p2.md", 1,
			"FAIL r/s-p2.md carried findings: FAIL: prior Critical finding has no carried: line in r/s-p2.md: One"},
		{"open under an approval", map[string]string{"r/s.md": reviewVerdictsPrior, "r/s-p2.md": yes + "carried: One \u2014 open\ncarried: Two \u2014 resolved\n"}, "r/s.md", 1,
			"FAIL r/s.md -> r/s-p2.md carried findings: FAIL: r/s-p2.md carries 1 open carried finding(s) under verdict APPROVED..."},
		{"an answer with no state", map[string]string{"r/s.md": reviewVerdictsPrior, "r/s-p2.md": yes + reviewVerdictsBoth + "carried: One\n"}, "r/s.md", 1,
			"FAIL r/s.md -> r/s-p2.md carried findings: FAIL: r/s-p2.md:4 is a carried: line..."},
		{"only the pass just before counts", map[string]string{"r/s.md": reviewVerdictsPrior, "r/s-p2.md": "reviewed-sha: abc\n## Findings\n#### Three\n",
			"r/s-p3.md": yes + reviewVerdictsBoth}, "r/s.md", 1,
			"FAIL r/s.md -> r/s-p3.md carried findings: FAIL: prior Critical/Important finding has no carried: line in r/s-p3.md: Three"},
		{"two files hold the pass before", map[string]string{"r/s-p2.md": "x\n", "r/s-p02.md": reviewVerdictsPrior, "r/s-p3.md": yes}, "r/s-p3.md", 1,
			"FAIL r/s-p3.md carried findings: FAIL: prior Critical finding has no carried: line in r/s-p3.md: One"},
		{"two files hold the pass before, the other way round", map[string]string{"r/s-p2.md": reviewVerdictsPrior, "r/s-p02.md": "x\n", "r/s-p3.md": yes}, "r/s-p3.md", 1,
			"FAIL r/s-p3.md carried findings: FAIL: prior Critical finding has no carried: line in r/s-p3.md: One"},
		{"no file holds the pass before", map[string]string{"r/s.md": reviewVerdictsPrior, "r/s-p3.md": yes}, "r/s.md", 0,
			"PASS r/s.md -> r/s-p3.md APPROVED"},
		{"gate 2, asked for", map[string]string{"r/s-qa-validation.md": reviewVerdictsPrior, "r/s-qa-validation-p2.md": qa, "core/team-roles/qa.md": "## Carried Findings\n" + verdicts},
			"--gate 2 r/s-qa-validation.md", 1,
			"FAIL r/s-qa-validation.md -> r/s-qa-validation-p2.md carried findings: FAIL: prior Critical finding has no carried: line in r/s-qa-validation-p2.md: One"},
		{"gate 2, a role that does not ask for it", map[string]string{"r/s-qa-validation.md": reviewVerdictsPrior, "r/s-qa-validation-p2.md": qa, "core/team-roles/qa.md": verdicts},
			"--gate 2 r/s-qa-validation.md", 0, "PASS r/s-qa-validation.md -> r/s-qa-validation-p2.md PASS"},
		{"a pass number that opens with a zero", map[string]string{"r/s-p7.md": reviewVerdictsPrior, "r/s-p9.md": "x\n", "r/s-p010.md": yes}, "r/s-p010.md", 2,
			"r/s-p010.md: its name does not say clearly which pass it is"},
		{"a name that ends in -p after a number", map[string]string{"r/s-p2-p.md": reviewVerdictsPrior, "r/s-p2-p-p2.md": yes + reviewVerdictsBoth}, "r/s-p2-p.md", 2,
			"r/s-p2-p.md: its name does not say clearly which pass it is"},
		{"the same pass, not named itself", map[string]string{"r/s.md": "x\n", "r/s-p9.md": reviewVerdictsPrior, "r/s-p010.md": yes + reviewVerdictsBoth}, "r/s.md", 0,
			"PASS r/s.md -> r/s-p010.md APPROVED"},
		{"a prior that is not text", map[string]string{"r/s.md": reviewVerdictsPrior + "\x00", "r/s-p2.md": yes + reviewVerdictsBoth}, "r/s.md", 2,
			"r/s.md holds a NUL byte"},
	} {
		w, _ := reviewVerdictsWorld(t)
		reviewSeatsWrite(t, w, one)
		reviewSeatsWrite(t, w, c.files)
		args := strings.Fields(c.args)
		if len(args) == 1 {
			args = append([]string{"r/o.md"}, args...)
		}
		res := base.Call(w, ReviewVerdictsVerb, args...)
		if c.exit == 2 {
			if res.Exit != 2 || len(res.Printed) > 0 || !strings.Contains(string(res.PrintedErr), c.out) {
				t.Errorf("%s: %d %q %q", c.name, res.Exit, res.Printed, res.PrintedErr)
			}
			continue
		}
		got := strings.TrimPrefix(string(res.Printed), "PASS r/o.md APPROVED\n")
		want, open := strings.CutSuffix(c.out, "...")
		if res.Exit != c.exit || strings.Count(got, "\n") != 1 || !strings.HasPrefix(got, want) || !open && got != want+"\n" {
			t.Errorf("%s: %d %q %q", c.name, res.Exit, res.Printed, res.PrintedErr)
		}
	}
}

var (
	reviewVerdictsPassed = map[string]string{"r/s.md": reviewVerdictsPrior, "r/s-p2.md": "Verdict: APPROVED\n"}
	reviewVerdictsRuled  = map[string]string{"core/scripts/go/go.mod": "module x\n"}
	// reviewVerdictsCut has the rule and then the pass, and the place "cut" is a clone of the last commit alone.
	reviewVerdictsCut = basetest.Prepare(func(m *basetest.Making) error {
		files := maps.Clone(reviewVerdictsRuled)
		for _, name := range reviewVerdictsShipped {
			to, text, err := retroShipped(m.World.Layout, name)
			if err != nil {
				return err
			}
			files[to] = text
		}
		return errors.Join(sessionTestCommit(m.World, "x", files), sessionTestCommit(m.World, "x", reviewVerdictsPassed),
			sessionTestGits(m.World, []string{"clone", "-q", "--depth", "1", "file://" + m.World.Root, m.Place("cut")}))
	})
)

// A pass committed before the carried-findings rule came is not held to it; one committed after it is. A history cut
// short cannot say which, and then no line is printed.
func TestReviewVerdictsCarriedEpoch(t *testing.T) {
	ask := func(t *testing.T, w base.World, exit int, says string, args ...string) {
		t.Helper()
		res := base.Call(w, ReviewVerdictsVerb, args...)
		if res.Exit != exit || !strings.Contains(string(res.Printed)+string(res.PrintedErr), says) || exit == 2 && len(res.Printed) > 0 {
			t.Errorf("exit %d %q %q, want %d %q", res.Exit, res.Printed, res.PrintedErr, exit, says)
		}
	}
	commit := func(w base.World, files map[string]string) {
		reviewSeatsWrite(t, w, files)
		sessionTestGit(t, w, "add", "-A")
		sessionTestGit(t, w, "commit", "-q", "-m", "x")
	}

	w, _ := basetest.WorldToChange(t, basetest.BetweenRuns)
	reviewVerdictsShip(t, w)
	commit(w, reviewVerdictsPassed)
	ask(t, w, 0, "PASS r/s.md -> r/s-p2.md APPROVED\n", "r/s.md")
	commit(w, reviewVerdictsRuled)
	ask(t, w, 0, "PASS r/s.md -> r/s-p2.md APPROVED\n", "r/s.md")

	w, _, places := reviewVerdictsCut.Copy(t)
	ask(t, w, 1, "FAIL r/s.md -> r/s-p2.md carried findings: FAIL: prior Critical finding", "r/s.md")
	ask(t, w, 2, "is a shallow repository", places["cut"]+"/r/s.md")
}
