package checks

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

const (
	escUpStep  = ".claude/skills/ai-dlc/steps/retro.md"
	escUpSkill = ".claude/skills/ai-dlc/SKILL.md"
	escUpList  = "# Core\n\n```\ncore_manifest:\n  - SKILL.md\n  - steps/*.md\n  - core-manifest.md\n```\n"
	escUpDash  = "\u2014"
)

// escUpDecision is a timed decision as the lead files it, and a resolved entry that names it.
func escUpDecision(id string) string {
	return "## E-1 2030-01-02T02:00:00Z which way\n" + escTestStatus + "DECIDED_AUTONOMOUSLY\n" +
		"**Decision/Question:** source: recommendation; which way\n**Veto window:** open " + escUpDash + " " + id + "\n" +
		"**Filed at step:** requirements.md\n**Proceeds at:** 2030-01-02T03:00:00Z\n**Proceeded:** 2030-01-02T03:01:00Z\n\n" +
		escTestEntry("## S50 the edit", "RESOLVED", escTimedLabel+" "+id)
}

// escUpSteering stands in for the steering check the timed-decision check asks: the decision block was
// shown and let pass, and it names only the literals given.
func escUpSteering(t *testing.T, literals ...string) {
	t.Helper()
	basetest.Stub(t, record.DecSteeringVerb, func(w base.World, args []string) base.Result {
		for _, a := range args {
			for _, l := range literals {
				if a == l {
					return base.Result{Values: map[string]string{"answer": "MATCH 2030-01-02T02:00:00Z 2030-01-02T03:00:00Z 2030-01-02T03:01:00Z"}}
				}
			}
		}
		return base.Result{Exit: 1, Values: map[string]string{"answer": "NOMATCH-UNBOUND the block carries no such literal"}}
	})
}

// escUpLay commits a layered project, tags it base, and commits an in-place edit of each core file named.
func escUpLay(m *making, edits ...string) {
	m.commit(".claude/.ai-dlc-version", "version: 1.0.0\n",
		".claude/skills/ai-dlc/overrides/README.md", "mine\n",
		".claude/skills/ai-dlc/extensions/README.md", "mine\n",
		".claude/skills/ai-dlc/core-manifest.md", escUpList,
		escUpStep, "one\n", escUpSkill, "one\n")
	m.git(m.w.Root, "tag", "base")
	var files []string
	for _, p := range edits {
		files = append(files, p, "edited in place\n")
	}
	m.commit(files...)
}

// escUpStepEdited is the project whose last commit edits the step file alone.
var escUpStepEdited = basetest.Prepare(func(k *basetest.Making) error {
	m := making{w: k.World}
	escUpLay(&m, escUpStep)
	return m.err
}, basetest.Installed())

// escUpProject is a layered project whose last commit edits core in place: one step file, or two files. The step file alone is
// prepared; one test begins from any other edit.
func escUpProject(t *testing.T, edits ...string) base.World {
	t.Helper()
	var w base.World
	var c *basetest.Control
	if slices.Equal(edits, []string{escUpStep}) {
		w, c, _ = escUpStepEdited.Copy(t)
	} else {
		w, c = basetest.WorldToChange(t, basetest.OnlyThisTest, basetest.Installed())
		m := making{w: w}
		if escUpLay(&m, edits...); m.err != nil {
			t.Fatal(m.err)
		}
	}
	escTestLay(t, w, c)
	escUpSession(t, w, c)
	return w
}

// The audit of in-place core edits asks this package's verb. Both are the real ones here, and so is the
// timed-decision check between them; only the steering check under that one is a stand-in.
func TestEscUpwardFromCoreAudit(t *testing.T) {
	registered := false
	for _, n := range base.Names() {
		registered = registered || n == base.EscalationResolutionVerb
	}
	if !registered {
		t.Fatal("the verb the audit calls is not registered")
	}
	run := func(w base.World) (base.Result, string) {
		res := base.Call(w, base.PathsCoreAuditVerb, "base")
		return res, string(res.Printed) + string(res.PrintedErr)
	}

	// No escalation file: the edit fails the audit.
	w := escUpProject(t, escUpStep)
	if res, out := run(w); res.Exit != 1 || !strings.Contains(out, "FAIL") {
		t.Errorf("no escalation file: exit %d\n%s", res.Exit, out)
	}
	// An entry with no citation and no decision: still a fail.
	escTestPut(t, escTestPending(w.Root), escTestEntry("## S50 the edit", "RESOLVED"))
	if res, out := run(w); res.Exit != 1 || !strings.Contains(out, "FAIL") {
		t.Errorf("no citation: exit %d\n%s", res.Exit, out)
	}
	// The operator's citation: accepted.
	escTestPut(t, escTestPending(w.Root), escTestEntry("## S50 the edit", "RESOLVED", escTestCite))
	if res, out := run(w); res.Exit != 0 || !strings.Contains(out, "PASS (with citation)") || !strings.Contains(out, "S50 the edit") {
		t.Errorf("a citation: exit %d\n%s", res.Exit, out)
	}
	// A file this rule cannot read: the audit has no answer, and says so.
	escTestPut(t, escTestPending(w.Root), "## S50 the edit\xff\n"+escTestStatus+"RESOLVED\n"+escTestCite+"\n")
	if res, out := run(w); res.Exit != 2 || strings.Contains(out, "PASS") {
		t.Errorf("an unreadable answer: exit %d\n%s", res.Exit, out)
	}

	// A timed decision that names the edited path, and no citation.
	w = escUpProject(t, escUpStep)
	escTestPut(t, escTestPending(w.Root), escUpDecision("DP-7-1"))
	escUpSteering(t, "CORE-EDIT "+escUpStep)
	if res, out := run(w); res.Exit != 0 || !strings.Contains(out, "PASS (timed decision)") {
		t.Errorf("a timed decision naming the path: exit %d\n%s", res.Exit, out)
	}
	// The same decision, and a second edited path it does not name.
	w = escUpProject(t, escUpStep, escUpSkill)
	escTestPut(t, escTestPending(w.Root), escUpDecision("DP-7-1"))
	res, out := run(w)
	if res.Exit != 1 || !strings.Contains(out, "cleared by a timed decision:\n  "+escUpStep) || !strings.Contains(out, "not cleared by a timed decision:\n  "+escUpSkill) {
		t.Errorf("a second path the decision does not name: exit %d\n%s", res.Exit, out)
	}
}

// The trunk audit's question, through the real timed-decision check.
func TestEscAuditPastTimedRelease(t *testing.T) {
	const sha, other = "0123456789abcdef0123456789abcdef01234567", "89abcdef0123456789abcdef0123456789abcdef"
	w, c, _ := escTestWorld(t)
	escUpSession(t, w, c)
	p := escTestPending(w.Root)
	text := escUpDecision("DP-7-1")
	escTestPut(t, p, text)
	escUpSteering(t, "AUDIT-PAST "+sha)
	selected := []byte(escTestEntry("## S50 the edit", "RESOLVED", escTimedLabel+" DP-7-1"))
	if ans := EscAuditPast(w, selected, []string{p, escArchiveBeside(p)}, sha); !ans.Accepted || ans.Exit != 0 || ans.First != "S50 the edit" {
		t.Errorf("the sha the decision names: %+v", ans)
	}
	if ans := EscAuditPast(w, selected, []string{p, escArchiveBeside(p)}, other); ans.Accepted || ans.Exit == 0 || ans.First != "" {
		t.Errorf("another sha: %+v", ans)
	}
	// The decision is read from the files, never from the selection: an entry outside it releases nothing.
	if ans := EscAuditPast(w, []byte(escTestEntry("## S50 another", "RESOLVED")), []string{p}, sha); ans.Accepted || ans.Exit != 1 {
		t.Errorf("an entry that names no decision: %+v", ans)
	}
	// The first of two candidates refuses and the second releases.
	two := []byte(escTestEntry("## S50 first", "RESOLVED", escTimedLabel+" DP-7-9") + string(selected))
	if ans := EscAuditPast(w, two, []string{p}, sha); !ans.Accepted || ans.First != "S50 the edit" {
		t.Errorf("the second candidate releases: %+v", ans)
	}
}

// escUpSession gives the World a session the harness would know: an id, and its transcript under the home
// directory, in the directory named for this project.
func escUpSession(t *testing.T, w base.World, c *basetest.Control) {
	t.Helper()
	c.SetEnv("CLAUDE_CODE_SESSION_ID", "s-1")
	escTestPut(t, filepath.Join(record.TranscriptProjectsDir(w), record.TranscriptSlug(w.Root), "s-1.jsonl"), "{}\n")
}

// A relabelled hard block that names a timed decision the operator let pass is cleared by it; one whose
// decision is not released stays a finding. A shallow clone leaves the relabel unjudged.
func TestEscRelabelTimedAndShallow(t *testing.T) {
	const head = "## S50 the block"
	decision := strings.Replace(escUpDecision("DP-7-1"), escTestEntry("## S50 the edit", "RESOLVED", escTimedLabel+" DP-7-1"), "", 1)
	hard := decision + escTestEntry(head, "HARD_BLOCK", "why")
	own := decision + escTestEntry(head, "DECIDED_AUTONOMOUSLY", "why", escTimedLabel+" DP-7-1")
	// The rows begin from one state, and only the operator's answer differs: neither the check nor a row writes there.
	w, ctl, _ := escTestWorldToChange(t, basetest.OnlyThisTest)
	escUpSession(t, w, ctl)
	p := escTestPending(w.Root)
	escTestPut(t, p, hard)
	stubCommit(t, w)
	escTestPut(t, p, own)
	for _, c := range []struct {
		name    string
		literal string
		exit    int
		rules   string
	}{
		{"released for this entry", "RESOLVE S50 the block", 0, ""},
		{"released for another entry", "RESOLVE S50 another", 1, escRuleRelabel},
	} {
		escUpSteering(t, c.literal)
		res := EscResolution(w, []string{"sprint", "50"})
		if res.Exit != c.exit || escTestRuleNames(res) != c.rules {
			t.Errorf("%s: exit %d rules %q; want %d %q\n%s%s", c.name, res.Exit, escTestRuleNames(res), c.exit, c.rules, ctl.Stdout(), ctl.Stderr())
		}
	}

	w, ctl, _ = escTestCopy(t, escTestHard)
	p = escTestPending(w.Root)
	sha := testTip(t, w.Root, "")
	escTestPut(t, p, escTestEntry(head, "DECIDED_AUTONOMOUSLY", "why"))
	if res := EscResolution(w, []string{"sprint", "50"}); res.Exit != 1 || res.Values["relabelled"] != "1" {
		t.Fatalf("the control, a full history: exit %d values %v", res.Exit, res.Values)
	}
	escTestPut(t, filepath.Join(w.Root, ".git", "shallow"), sha+"\n")
	res := EscResolution(w, []string{"sprint", "50"})
	if res.Exit != 0 || res.Values["relabelled"] != "0" || !strings.Contains(res.Values["unjudged"], "shallow") || !strings.Contains(ctl.Stderr(), "shallow") {
		t.Errorf("a shallow clone: exit %d values %v\n%s", res.Exit, res.Values, ctl.Stderr())
	}
}

// At the gate a resolved entry that names a released timed decision passes and is counted as timed; the
// same entry whose decision is not released is a finding.
func TestEscSprintTimedEntry(t *testing.T) {
	for _, c := range []struct {
		name    string
		literal string
		exit    int
		rules   string
		timed   string
	}{
		{"released", "RESOLVE S50 the edit", 0, "", "1"},
		{"not released", "RESOLVE S50 another", 1, escRuleTimed, "0"},
	} {
		w, ctl, _ := escTestWorld(t)
		escUpSession(t, w, ctl)
		escTestPut(t, escTestPending(w.Root), escUpDecision("DP-7-1"))
		escUpSteering(t, c.literal)
		res := EscResolution(w, []string{"sprint", "50"})
		if res.Exit != c.exit || escTestRuleNames(res) != c.rules || res.Values["timed"] != c.timed || res.Values["checked"] != "1" {
			t.Errorf("%s: exit %d rules %q values %v\n%s%s", c.name, res.Exit, escTestRuleNames(res), res.Values, ctl.Stdout(), ctl.Stderr())
		}
		if c.exit == 0 && !strings.Contains(ctl.Stdout(), "timed-decision: 1 of these") {
			t.Errorf("%s: the pass does not say one was timed:\n%s", c.name, ctl.Stdout())
		}
	}
}
