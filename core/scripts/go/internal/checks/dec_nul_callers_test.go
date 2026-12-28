package checks

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// checksNulReply is the operator's "stop" as the capture hook tags it.
func checksNulReply(tag string) string {
	return record.DecHistFormat(record.DecHistEntry{Heading: "2030-01-02T02:30:00Z -- (none)", Before: []string{"- Session: s-1"}, After: []string{"- Pending decision: " + tag}, Body: "stop"})
}

// checksNulCase is a requests history and lines at the end of the decision's own entry, and whether the decision is released.
type checksNulCase struct {
	name, tag, line string
	released        bool
}

var checksNulReplies = []checksNulCase{
	{"a reply to another decision", "\x00DP-7-12", "", true},
	{"a reply with a NUL before the id", "\x00DP-7-1", "", false},
	{"the reply taken back", "DP-7-12", "", true},
}

var checksNulReversed = []checksNulCase{
	{"another line after a NUL", "DP-7-12", "\x00**Note:** 2030-01-02T03:02:00Z no\n", true},
	{"a Reversed line after a NUL", "DP-7-12", "\x00**Reversed:** 2030-01-02T03:02:00Z no\n", false},
}

// checksNulWhole are the rows of a check that refuses an escalation file with any NUL: its neighbour is the line without one.
var checksNulWhole = append(append([]checksNulCase{}, checksNulReplies...),
	checksNulCase{"another line", "DP-7-12", "**Note:** 2030-01-02T03:02:00Z no\n", true}, checksNulReversed[1])

// checksNulDecision is the timed decision alone, named by no other entry.
func checksNulDecision() string {
	return strings.Replace(escUpDecision("DP-7-1"), escTestEntry("## S50 the edit", "RESOLVED", escTimedLabel+" DP-7-1"), "", 1)
}

// checksNulMore is a text with a line after the decision's Proceeded line.
func checksNulMore(t *testing.T, text, line string) string {
	t.Helper()
	const at = "**Proceeded:** 2030-01-02T03:01:00Z\n"
	if strings.Count(text, at) != 1 {
		t.Fatalf("the decision is not in %q", text)
	}
	return strings.Replace(text, at, at+line, 1)
}

// Each check that asks whether a timed decision was released, over the real reader: a NUL hides neither the operator's
// reply nor the line that reversed the decision.
func TestTimedDecisionCallersSeePastANUL(t *testing.T) {
	const sha = "0123456789abcdef0123456789abcdef01234567"
	put := func(w base.World, tag string) { escTestPut(t, record.HistoryRequestsPath(w), checksNulReply(tag)) }

	up := escUpProject(t, escUpStep)
	escTestPut(t, escTestPending(up.Root), escUpDecision("DP-7-1"))
	escUpSteering(t, "CORE-EDIT "+escUpStep)
	for _, c := range checksNulWhole {
		put(up, c.tag)
		escTestPut(t, escTestPending(up.Root), checksNulMore(t, escUpDecision("DP-7-1"), c.line))
		if res := EscResolution(up, []string{"releases", "CORE-EDIT", escUpStep}); (res.Exit == 0) != c.released {
			t.Errorf("escalation-resolution releases, %s: exit %d %v", c.name, res.Exit, res.Values)
		}
	}

	w, ctl, _ := escTestWorld(t)
	escUpSession(t, w, ctl)
	p := escTestPending(w.Root)
	escTestPut(t, p, escUpDecision("DP-7-1"))
	escUpSteering(t, "RESOLVE S50 the edit")
	for _, c := range checksNulWhole {
		put(w, c.tag)
		escTestPut(t, p, checksNulMore(t, escUpDecision("DP-7-1"), c.line))
		if res := EscResolution(w, []string{"sprint", "50"}); (res.Exit == 0) != c.released {
			t.Errorf("escalation-resolution sprint, %s: exit %d %v", c.name, res.Exit, res.Values)
		}
	}
	escUpSteering(t, "AUDIT-PAST "+sha)
	selected := []byte(escTestEntry("## S50 the edit", "RESOLVED", escTimedLabel+" DP-7-1"))
	for _, c := range append(append([]checksNulCase{}, checksNulReplies...), checksNulReversed...) {
		put(w, c.tag)
		escTestPut(t, p, checksNulMore(t, escUpDecision("DP-7-1"), c.line))
		if ans := EscAuditPast(w, selected, []string{p, escArchiveBeside(p)}, sha); ans.Accepted != c.released {
			t.Errorf("the trunk audit, %s: %+v", c.name, ans)
		}
	}
}

// The adjudication's cover, over the real reader.
func TestAdjudDecisionSeesPastANUL(t *testing.T) {
	a := newAdjudTree(t)
	a.put(suppressLedger, "")
	esc := checksNulDecision() + "## S4 five\n" + suppressBold + "OVERRIDDEN\n**Suppresses:** 5 \u2014 why\n**Expires after:** 3\n**Timed decision:** DP-7-1\n\n"
	a.put(suppressEsc, esc)
	path := a.verdict(adjudNow, adjudVerdictText(adjudNow, adjudSeries4, map[string]string{"5": adjudRowText("5", "FAIL_WAIVED", "S4 five")}))
	dir := filepath.Join(t.TempDir(), record.TranscriptSlug(a.w.Root))
	if err := os.Rename(a.operator("2030-01-02T02:00:05Z", "other"), dir); err != nil {
		t.Fatal(err)
	}
	escUpSteering(t, "WAIVE S4 five")
	for _, c := range checksNulWhole {
		a.put(suppressEsc, checksNulMore(t, esc, c.line))
		escTestPut(t, record.HistoryRequestsPath(a.w), checksNulReply(c.tag))
		if r := a.run("verdict", "planning", path, "--transcript-dir", dir); (r.Values["outcome"] == "pass-waived") != c.released {
			t.Errorf("%s: %+v", c.name, r)
		}
	}
}

func TestHeldDecisionSeesPastANUL(t *testing.T) {
	escUpSteering(t, "HOLD login")
	x, pending := newHeldPopulation(t)
	x.c.SetNow(basetest.Start)
	home := t.TempDir()
	x.c.SetEnv("HOME", home)
	x.c.SetEnv("CLAUDE_CODE_SESSION_ID", "session-1")
	x.put(filepath.Join(home, ".claude", "projects", record.TranscriptSlug(x.w.Root), "session-1.jsonl"), "{}\n")
	x.snapshot(heldText("retro"+".md", []string{"- held: 1.3 until x since 1"}))
	for _, c := range checksNulWhole {
		x.put(pending[0], checksNulMore(t, strings.Replace(checksNulDecision(), "which way\n", "S7 which way\n", 1), c.line)+"\n## S7 hold\n**Timed decision:** DP-7-1\n")
		x.put(record.HistoryRequestsPath(x.w), checksNulReply(c.tag))
		if strings.Contains(c.line, "\x00") {
			if r := base.Call(x.w, HeldPopulationVerb); r.Exit != 2 || strings.Contains(string(r.Printed), "HELD login") {
				t.Errorf("%s: exit %d %q", c.name, r.Exit, r.Printed)
			}
		} else if c.released {
			x.population("HELD login (1.3)", "RESULT held=1 unruled=0 malformed=0")
		} else {
			x.population("HELD-UNRULED login (1.3)", "RESULT held=0 unruled=1 malformed=0")
		}
	}
}

func TestScopeDecisionSeesPastANUL(t *testing.T) {
	const damaged = "\x00DP-7-1"
	later := record.DecHistFormat(record.DecHistEntry{Heading: "2030-01-02T03:20:00Z -- (none)", Before: []string{"- Session: s-1"},
		After: []string{"- Pending decision: DP-7-1"}, Body: "Confirm scope S7"})
	for _, c := range append(append([]checksNulCase{}, checksNulWhole...), checksNulCase{"later words beside the damaged reply", damaged, later, false}) {
		more, line := c.line, "" // a later entry of the history, or a line of the decision
		if more != later {
			more, line = "", c.line
		}
		x := scopeNew(t)
		home := t.TempDir()
		x.ctl.SetEnv("HOME", home)
		x.ctl.SetEnv("CLAUDE_CODE_SESSION_ID", "s-1")
		x.put(filepath.Join(home, ".claude", "projects", record.TranscriptSlug(x.w.Root), "s-1.jsonl"), "{}\n")
		basetest.Stub(t, record.DecSteeringVerb, func(base.World, []string) base.Result {
			return base.Result{Values: map[string]string{"answer": "MATCH 2030-01-02T02:00:00Z 2030-01-02T03:00:00Z 2030-01-02T03:01:00Z"}}
		})
		x.record("scope_confirmed: timed", "scope_confirmed_cite: DP-7-1", "scope_deferred_items: none")
		x.put(record.DecPendingPaths(x.w)[0], checksNulMore(t, checksNulDecision(), line))
		x.put(record.HistoryRequestsPath(x.w), record.DecHistFormat(scopeAsk)+checksNulReply(c.tag)+more)
		switch {
		case strings.Contains(line, "\x00"):
			if x.want(c.name, 2, "", "", ""); strings.Contains(x.said, "PASS  scope_confirmed") {
				t.Errorf("%s: released: %s", c.name, x.said)
			}
		case !c.released:
			x.want(c.name, 1, ScopeRefused, "", "TIMED-ANSWERED")
		case strings.Contains(c.tag, "\x00"): // the decision is released, and a later step does not read such a file
			x.want(c.name, 2, "", "", "PASS  scope_confirmed: timed")
		default:
			x.want(c.name, 0, ScopeConfirmed, "", "PASS  scope_confirmed: timed")
		}
	}
}
