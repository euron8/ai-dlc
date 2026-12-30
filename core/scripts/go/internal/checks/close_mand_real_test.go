package checks

import (
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// closeMandRealNew is a finished retro of sprint 7 on its own branch, every check of which passes with the
// verb's own callees: the transcript committed and cited, the retro's three review cycles committed and
// logged, and the sprint before anchored at a commit.
func closeMandRealNew(t *testing.T, opts ...basetest.Option) *closeMandProject {
	t.Helper()
	return closeMandMade(t, closeMandRealName, closeMandRealFinish, opts...)
}

// closeMandRealNewToChange is closeMandRealNew for a test that then changes the repository with git itself.
func closeMandRealNewToChange(t *testing.T, why basetest.WhyChange, opts ...basetest.Option) *closeMandProject {
	t.Helper()
	return closeMandMadeToChange(t, why, closeMandRealName, closeMandRealFinish, opts...)
}

const closeMandRealName = "a finished retro"

// closeMandRealFinish adds that retro to the project of closeMandNew.
func closeMandRealFinish(p *closeMandProject) {
	p.t.Helper()
	schema, err := record.CloseAnchorsSchemaPath(p.w)
	if err != nil {
		p.t.Fatal(err)
	}
	p.put(schema, closeAnchorsTestSchema)
	p.git(p.w.Root, "checkout", "-q", "-b", closeRetroTestBranch)
	closeMandRealAnchor(p, p.base)
	p.commit()
	closeRetroTestCommit(p.t, p.w, closeRetroTestText(closeRetroMinChars, closeRetroMinPersonas, closeRetroMinPhases))
	for _, subject := range closeCycleThree("Sprint 7 retro") {
		p.git(p.w.Root, "commit", "-q", "--allow-empty", "-m", subject)
	}
	closeMandRealCycles(p, 3)
}

// closeMandRealAnchor writes the anchor of sprint 6.
func closeMandRealAnchor(p *closeMandProject, sha string) {
	p.t.Helper()
	p.put(p.anchors(), "- sprint: 6\n  sha: "+sha+"\n")
}

// closeMandRealCycles logs the retro's review cycles, one row each.
func closeMandRealCycles(p *closeMandProject, rows int) {
	p.t.Helper()
	p.put(p.cycleLog(), closeCycleSec("7", "Retro", rows, closeHead(p.t, p.w.Root)))
}

// closeMandRealStates is the verdict of each check line, in the order printed.
func closeMandRealStates(out string) string {
	var states []string
	for _, l := range record.CloseTextLines(out) {
		if rest, ok := strings.CutPrefix(l, "  CHECK "); ok {
			states = append(states, base.FieldsAwk(rest)[1])
		}
	}
	return strings.Join(states, " ")
}

// closeMandRealWant runs the exported verb and holds it to its exit, its values, every check's verdict and
// the start of one line.
func closeMandRealWant(p *closeMandProject, exit int, skipped, states, line string) base.Result {
	p.t.Helper()
	before := len(p.c.Stdout())
	res := CloseMandatoryRules(p.w, []string{"7"})
	out := p.c.Stdout()[before:]
	if res.Exit != exit || res.Status != "" || res.Values["examined"] != "8" || res.Values["skipped"] != skipped {
		p.t.Errorf("exit %d status %q values %v, want %d, 8 examined, skipped %q", res.Exit, res.Status, res.Values, exit, skipped)
	}
	if got := closeMandRealStates(out); got != states {
		p.t.Errorf("the checks answer %q, want %q", got, states)
	}
	if !strings.Contains(out, "\n"+line) {
		p.t.Errorf("no line starts with %q", line)
	}
	if p.t.Failed() {
		p.t.Logf("%s%+v", out, res.Findings)
	}
	return res
}

func TestCloseMandatoryRulesRealCallees(t *testing.T) {
	basetest.Beside(t)
	const allPass = "PASS PASS PASS PASS PASS PASS PASS PASS"
	for _, c := range []struct {
		name string
		opts []basetest.Option
	}{
		{"every check passes", nil},
		{"every check passes, installed, from a subdirectory", []basetest.Option{basetest.Installed(), basetest.In("sub/dir")}},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := closeMandRealNew(t, c.opts...)
			if res := closeMandRealWant(p, 0, "", allPass, "VALIDATE-MANDATORY-RULES: PASS\n"); len(res.Findings) != 0 {
				t.Errorf("findings %+v", res.Findings)
			}
		})
	}

	// one is the one finding a failing case has.
	one := func(t *testing.T, res base.Result, rule, says string) {
		t.Helper()
		if len(res.Findings) != 1 || res.Findings[0].Rule != rule || !strings.Contains(res.Findings[0].Text, says) {
			t.Errorf("findings %+v, want one %s that says %q", res.Findings, rule, says)
		}
	}
	t.Run("the transcript is one character under the floor", func(t *testing.T) {
		p := closeMandRealNewToChange(t, basetest.OnlyThisTest)
		closeRetroTestCommit(t, p.w, closeRetroTestText(closeRetroMinChars-1, closeRetroMinPersonas, closeRetroMinPhases))
		res := closeMandRealWant(p, 1, "", "FAIL PASS PASS PASS PASS PASS PASS PASS", "  CHECK 1: FAIL\n")
		one(t, res, "Check1_PARTY_MODE", CloseRetroEvidenceVerb+" exited 1. Findings: FLOOR_CHARS: ")
	})
	t.Run("the retro's log lacks one review cycle", func(t *testing.T) {
		p := closeMandRealNew(t)
		closeMandRealCycles(p, 2)
		res := closeMandRealWant(p, 1, "", "PASS FAIL PASS PASS PASS PASS PASS PASS", "  CHECK 2: FAIL\n")
		one(t, res, "Check2_CYCLE_COMMITS", CloseCycleCommitsVerb+" exited 1")
	})
	t.Run("the anchor of the sprint before is a placeholder", func(t *testing.T) {
		p := closeMandRealNew(t)
		closeMandRealAnchor(p, "PENDING")
		res := closeMandRealWant(p, 0, "5", "PASS PASS PASS PASS SKIP PASS PASS PASS",
			"  CHECK 5: SKIP (cannot resolve diff base: "+ClosePriorAnchorVerb+": not resolved (")
		if len(res.Findings) != 0 || !strings.Contains(p.c.Stdout(), "placeholder") {
			t.Errorf("findings %+v; the skip does not say the anchor is a placeholder", res.Findings)
		}
	})
}
