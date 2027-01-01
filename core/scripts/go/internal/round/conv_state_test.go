package round

import (
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
	"ai-dlc/internal/seal"
)

func TestConvStateDecide(t *testing.T) {
	type f = convStateFlags
	for _, c := range []struct {
		name  string
		flags f
		want  string
	}{
		{"nothing", f{}, "CONTINUE"},
		{"a walked after-state outranks all", f{AfterWalked: true, Reopened: true, Ceiling: true, AfterTerminal: true, Divergent: true, EarlierStop: true, Stalled: true, Capped: true, CapUnresolved: true, Met: true, Resolved: true}, "UNFILLED"},
		{"a re-open next", f{Reopened: true, Ceiling: true, AfterTerminal: true, Divergent: true, EarlierStop: true, Stalled: true, Capped: true, CapUnresolved: true, Met: true, Resolved: true}, "REOPENED"},
		{"the ceiling next", f{Ceiling: true, AfterTerminal: true, Divergent: true, EarlierStop: true, Stalled: true, Capped: true, CapUnresolved: true, Met: true, Resolved: true}, "CEILING"},
		{"a terminal after-state", f{AfterTerminal: true, Divergent: true, Stalled: true, Capped: true}, "UNFILLED"},
		{"a terminal after-state beside a valid record", f{AfterTerminal: true, Divergent: true, Resolved: true}, "RESOLVED"},
		{"a terminal after-state past a walked cap", f{AfterTerminal: true, Capped: true, CapUnresolved: true}, "CAPPED"},
		{"a terminal after-state past a walked cap, divergent", f{AfterTerminal: true, Divergent: true, CapUnresolved: true}, "DIVERGENT"},
		{"an earlier stop though the last pass is resolved", f{EarlierStop: true, Divergent: true, Resolved: true}, "DIVERGENT"},
		{"an earlier stop though the last pass closes", f{EarlierStop: true, Met: true}, "DIVERGENT"},
		{"an earlier stop past a terminal after-state", f{EarlierStop: true, AfterTerminal: true, Divergent: true}, "DIVERGENT"},
		{"an earlier stop before a stall and a walked cap", f{EarlierStop: true, Stalled: true, Capped: true, CapUnresolved: true, Resolved: true}, "DIVERGENT"},
		{"divergent before stalled", f{Divergent: true, Stalled: true, Capped: true, Met: true}, "DIVERGENT"},
		{"divergent, resolved", f{Divergent: true, Resolved: true}, "RESOLVED"},
		{"stalled before capped", f{Stalled: true, Capped: true, CapUnresolved: true}, "STALLED"},
		{"stalled, resolved", f{Stalled: true, Resolved: true}, "RESOLVED"},
		{"capped", f{Capped: true}, "CAPPED"},
		{"capped, resolved", f{Capped: true, Resolved: true}, "RESOLVED"},
		{"a walked cap though the last pass is resolved", f{Capped: true, CapUnresolved: true, Resolved: true}, "CAPPED"},
		{"a walked cap though the last pass closes", f{CapUnresolved: true, Met: true}, "CAPPED"},
		{"divergent and resolved past a walked cap", f{Divergent: true, Resolved: true, CapUnresolved: true}, "CAPPED"},
		{"closed", f{Met: true}, "CONVERGED"},
		{"closed outranks resolved", f{Met: true, Divergent: true, Resolved: true}, "CONVERGED"},
		{"a stop unresolved outranks closed", f{Met: true, Divergent: true}, "DIVERGENT"},
		{"resolved with nothing to resolve", f{Resolved: true}, "CONTINUE"},
	} {
		got, exit := convStateDecide(c.flags)
		if got != c.want || (exit == 1) != ConvStateIsStop(c.want) {
			t.Errorf("%s: %s exit %d, want %s", c.name, got, exit, c.want)
		}
	}
}

func TestConvStateRunning(t *testing.T) {
	basetest.Beside(t)
	for _, opts := range [][]basetest.Option{nil, {basetest.Installed()}} {
		s := convSceneNew(t, opts...)
		s.pass(1, "EXIT_CONDITION_NOT_MET", 2, 5, "a")
		before := s.tree()
		r := s.want("one open pass", "CONTINUE")
		if out := s.c.Stdout(); out != "CONTINUE\t"+s.passAt(1)+"\n" || r.Values[ConvValuePass] != s.passAt(1) || len(r.Findings) != 0 || len(r.Values) != 2 {
			t.Errorf("stdout %q, %+v", out, r)
		}
		s.pass(2, "EXIT_CONDITION_MET", 0, 3, "b")
		s.want("closed", "CONVERGED")
		s.pass(3, "DIVERGENT_HARD_BLOCK", 1, 0, "b")
		s.want("a pass after closing, on the same bytes", "DIVERGENT")
		os.Remove(s.passAt(2))
		os.Remove(s.passAt(3))
		s.want("again", "CONTINUE")
		if k := ConvergeKinds(s.w, s.args()); k.Exit != 0 {
			t.Errorf("kinds %+v", k)
		}
		s.gate()
		if s.tree() != before {
			t.Errorf("a verb changed the tree")
		}
	}
}

// A terminal hard block and a record for it, against each thing the operator's words can be read from.
func TestConvStateCitationTiers(t *testing.T) {
	basetest.Beside(t)
	build := func() *convScene {
		s := convSceneNew(t)
		s.pass(1, "EXIT_CONDITION_NOT_MET", 1, 0, "a")
		s.pass(2, "DIVERGENT_HARD_BLOCK", 2, 0, "b")
		s.want("no record", "DIVERGENT")
		s.rec("CHANGE_APPROACH", 2, "b", "c")
		return s
	}
	refused := func(name string, s *convScene) {
		t.Helper()
		if g := s.gate(); g.core.Resolved {
			t.Errorf("%s: the gate took it", name)
		}
	}

	s := build()
	r := s.want("no transcript", "RESOLVED")
	if want := s.recAt(2) + "\t" + convNoCorpus; r.Values[ConvValueUnverifiable] != want {
		t.Errorf("unverifiable %q, want %q", r.Values[ConvValueUnverifiable], want)
	}
	refused("no transcript", s)

	s = build()
	s.says(convSceneJSON{"type": "user", "isSidechain": true, "timestamp": "2026-05-01T02:30:10Z", "message": convSceneJSON{"role": "user", "content": convSceneWords}})
	if r = s.want("a corpus with no record of the lead", "RESOLVED"); !strings.HasPrefix(r.Values[ConvValueUnverifiable], s.recAt(2)+"\tthe transcripts in ") {
		t.Errorf("unverifiable %q", r.Values[ConvValueUnverifiable])
	}
	refused("an empty corpus", s)

	s = build()
	s.says(convSceneTyped("2026-05-01T02:30:10Z", "I have not looked at it yet, thanks"))
	if r = s.want("a corpus that answers no", "DIVERGENT"); r.Values[ConvValueUnverifiable] != "" {
		t.Errorf("unverifiable %q", r.Values[ConvValueUnverifiable])
	}
	refused("a refuting corpus", s)

	s = build()
	s.approves(2)
	if r = s.want("the operator said it", "RESOLVED"); r.Values[ConvValueUnverifiable] != "" {
		t.Errorf("unverifiable %q", r.Values[ConvValueUnverifiable])
	}
	if g := s.gate(); !g.core.Resolved || g.core.Unbounded != 0 || g.core.Releases != 1 || g.core.ReleaseTop != 1 {
		t.Errorf("the gate: %+v", g.core)
	}
	// The words before the pass, and outside the stated time.
	s.approves(1)
	s.want("said before the pass", "DIVERGENT")
	s.approves(9)
	s.want("said hours later", "DIVERGENT")
	// No time in the citation: verified, and counted.
	s.rec("CHANGE_APPROACH", 2, "b", "c", "operator_authorization: that day | \""+convSceneWords+"\"")
	s.want("no time in the citation", "RESOLVED")
	if g := s.gate(); !g.core.Resolved || g.core.Unbounded == 0 {
		t.Errorf("unbounded: %+v", g.core)
	}
	// One file instead of the directory.
	args := []string{"--series", s.dir + "/x-adversarial-", "--transcript", s.talk + "/one.jsonl"}
	if r := ConvergeState(s.w, args); r.Values[ConvValueState] != "RESOLVED" || r.Values[ConvValueUnverifiable] != "" {
		t.Errorf("one transcript file: %+v", r)
	}
	s.rec("CHANGE_APPROACH", 2, "b", "c", "operator_authorization: 2026-13-99T99:99:99Z | \""+convSceneWords+"\"")
	s.want("a time that cannot be read", "DIVERGENT")
	refused("a time that cannot be read", s)
}

func TestConvStateStops(t *testing.T) {
	basetest.Beside(t)
	// A rise nobody stamped.
	s := convSceneNew(t)
	s.approves(2, 3)
	s.pass(1, "EXIT_CONDITION_NOT_MET", 1, 0, "a")
	s.pass(2, "EXIT_CONDITION_NOT_MET", 2, 0, "b")
	if r := s.want("a rise", "DIVERGENT"); convSceneArms(r.Findings) != "c" {
		t.Errorf("findings %+v", r.Findings)
	}
	s.pass(2, "EXIT_CONDITION_NOT_MET", 2, 0, "b", "findings_critical_prior_scope: 1")
	s.want("the rise is in added scope", "CONTINUE")
	if g := s.gate(); g.core.ScopeGrew != 1 {
		t.Errorf("scope grew %d", g.core.ScopeGrew)
	}
	s.pass(2, "EXIT_CONDITION_NOT_MET", 2, 0, "b")
	s.rec("CHANGE_APPROACH", 2, "b", "c")
	s.want("a rise, resolved", "RESOLVED")
	s.pass(3, "EXIT_CONDITION_NOT_MET", 1, 0, "c", "resolves_divergence: x-resolution-p2.md")
	s.want("a rise walked past on its record", "CONTINUE")
	s.pass(3, "EXIT_CONDITION_NOT_MET", 1, 0, "c")
	if r := s.want("a rise walked past on nothing", "DIVERGENT"); convSceneArms(r.Findings) != "c" {
		t.Errorf("findings %+v", r.Findings)
	}
	s.pass(3, "EXIT_CONDITION_NOT_MET", 1, 0, "c", "resolves_divergence: x-resolution-p9.md")
	if r := s.want("a rise walked past on a record that is not there", "DIVERGENT"); convSceneArms(r.Findings) != "f c" {
		t.Errorf("findings %+v", r.Findings)
	}

	// A stamped hard block walked past, then closed.
	s.pass(2, "DIVERGENT_HARD_BLOCK", 2, 0, "b")
	s.pass(3, "EXIT_CONDITION_MET", 0, 0, "c")
	if r := s.want("a hard block walked past on nothing", "DIVERGENT"); convSceneArms(r.Findings) != "f" {
		t.Errorf("findings %+v", r.Findings)
	}
	s.pass(3, "EXIT_CONDITION_MET", 0, 0, "c", "resolves_divergence: x-resolution-p2.md")
	s.want("a hard block walked past on its record", "CONVERGED")
	s.says(convSceneTyped("2026-05-01T02:30:10Z", "no idea what you are asking"))
	s.want("walked past on words nobody said", "DIVERGENT")

	// The stall is the series' peak.
	s = convSceneNew(t)
	for n, major := range []int{4, 4, 5} {
		s.pass(n+1, "EXIT_CONDITION_NOT_MET", 0, major, "a")
	}
	if r := s.want("three passes over the ceiling", "STALLED"); convSceneArms(r.Findings) != "e" || r.Findings[0].Path != s.passAt(3) {
		t.Errorf("findings %+v", r.Findings)
	}
	s.pass(4, "EXIT_CONDITION_NOT_MET", 0, 2, "a")
	s.want("the peak outlives the run", "STALLED")
	s.pass(5, "EXIT_CONDITION_MET", 0, 2, "a")
	s.want("it closed after all", "CONVERGED")
	os.Remove(s.passAt(5))
	os.Remove(s.passAt(4))
	s.pass(3, "EXIT_CONDITION_NOT_MET", 0, 3, "a")
	s.want("the last at the ceiling", "CONTINUE")
	s.madePass(1, "EXIT_CONDITION_NOT_MET", 0, convMadeOne, "findings_major: 4")
	s.pass(3, "EXIT_CONDITION_NOT_MET", 0, 4, "a")
	s.madeDisk(convMadeTwo)
	s.madeRec("REVERT_REPAIR", 3, convMadeTwo, convMadeOne, "artifact_sha_before: "+convSceneSha("a"))
	s.approves(3)
	s.want("a stall, its revert not made", "UNFILLED")
	s.madeDisk(convMadeOne)
	s.want("a stall resolved by a revert", "RESOLVED")
	if k := ConvergeKinds(s.w, s.args()); k.Exit != 0 {
		t.Errorf("kinds %+v", k)
	}
}

func TestConvStateReopen(t *testing.T) {
	basetest.Beside(t)
	s := convSceneNew(t)
	s.approves(1, 3)
	s.pass(1, "EXIT_CONDITION_MET", 0, 0, "a")
	s.pass(2, "EXIT_CONDITION_MET", 0, 0, "a")
	s.want("the same bytes again", "CONVERGED")
	s.pass(2, "EXIT_CONDITION_MET", 0, 0, "")
	s.want("no sha to compare", "CONVERGED")
	s.pass(2, "EXIT_CONDITION_MET", 0, 0, "b")
	if r := s.want("other bytes", "REOPENED"); convSceneArms(r.Findings) != "j" || r.Values[ConvValueEarlier] != s.passAt(1) || r.Values[ConvValuePass] != s.passAt(2) {
		t.Errorf("findings %+v", r.Findings)
	}
	s.rec("REOPEN_AFTER_MET", 1, "a", "b")
	s.pass(2, "EXIT_CONDITION_MET", 0, 0, "b", "resolves_divergence: x-resolution-p1.md")
	if r := s.want("other bytes, on the record", "CONVERGED"); r.Values[ConvValueEarlier] != "" {
		t.Errorf("a re-open that is resolved is named: %q", r.Values[ConvValueEarlier])
	}
	s.pass(2, "EXIT_CONDITION_MET", 0, 0, "b", "resolves_divergence: gone.md")
	if r := s.want("on a record that is not there", "REOPENED"); convSceneArms(r.Findings) != "j" {
		t.Errorf("findings %+v", r.Findings)
	}
	// A later re-open on a valid record does not answer for an earlier one.
	s.pass(2, "EXIT_CONDITION_MET", 0, 0, "b")
	s.pass(3, "EXIT_CONDITION_MET", 0, 0, "b")
	s.pass(4, "EXIT_CONDITION_MET", 0, 0, "c", "resolves_divergence: x-resolution-p3.md")
	s.rec("REOPEN_AFTER_MET", 3, "b", "c")
	s.want("two re-opens, the later one on the record", "REOPENED")
	s.pass(4, "EXIT_CONDITION_MET", 0, 0, "c")
	if r := s.want("two re-opens", "REOPENED"); r.Values[ConvValueEarlier] != s.passAt(1) {
		t.Errorf("two re-opens: %q", r.Values[ConvValueEarlier])
	}
}

func TestConvStateCeiling(t *testing.T) {
	basetest.Beside(t)
	s := convSceneNew(t)
	s.approves(1, 2)
	s.pass(1, "DIVERGENT_HARD_BLOCK", 2, 0, "a")
	s.pass(2, "DIVERGENT_HARD_BLOCK", 2, 0, "b", "resolves_divergence: x-resolution-p1.md")
	s.rec("CHANGE_APPROACH", 1, "a", "b")
	s.rec("CHANGE_APPROACH", 2, "b", "c")
	if r := s.want("two releases no bytes check", "CEILING"); convSceneArms(r.Findings) != "i" || r.Findings[0].Path != s.recAt(2) {
		t.Errorf("findings %+v", r.Findings)
	}
	s.c.SetEnv(ConvReleaseCeilingEnv, "2")
	s.want("a ceiling of two", "RESOLVED")
	s.c.SetEnv(ConvReleaseCeilingEnv, "two")
	if r := s.state(); r.Exit != 2 || r.Values[ConvValueState] != "" {
		t.Errorf("a ceiling that is no number: %+v", r)
	}
	s.c.SetEnv(ConvReleaseCeilingEnv, "")
	s.cut(2, "b")
	s.want("the latest is a cut", "RESOLVED")
	s.rec("CHANGE_APPROACH", 2, "b", "PENDING-")
	s.rec("CHANGE_APPROACH", 2, "b", "c", "artifact_sha_after: PENDING soon")
	s.want("an unfilled release counts", "CEILING")
	s.rec("CHANGE_APPROACH", 2, "b", "c")
	s.pass(3, "EXIT_CONDITION_MET", 0, 0, "c", "resolves_divergence: x-resolution-p2.md")
	s.want("the series closed", "CONVERGED")
	// Another series' record is not counted.
	os.Remove(s.passAt(3))
	os.Remove(s.recAt(1))
	s.pass(2, "DIVERGENT_HARD_BLOCK", 2, 0, "b")
	s.pass(1, "EXIT_CONDITION_NOT_MET", 2, 0, "a")
	s.put(s.dir+"/y-resolution-p1.md", convSceneRecord("CHANGE_APPROACH", 1, "a", "b", "resolves: y-adversarial-p1.md"))
	s.want("another series' release", "RESOLVED")
}

func TestConvStateCap(t *testing.T) {
	basetest.Beside(t)
	s := convSceneNewToChange(t, basetest.BetweenRuns)
	s.approves(3)
	for n := 1; n <= 3; n++ {
		s.pass(n, "EXIT_CONDITION_NOT_MET", 1, 0, "a")
	}
	s.want("no rulebook", "CONTINUE")
	if g := s.gate(); !g.core.CapAny || g.core.Era.State != ConvEraNoToken || len(g.unjudged) != 0 {
		t.Errorf("no rulebook: %+v %v", g.core.Era, g.unjudged)
	}
	s.rulebook("2026-05-01T00:30:00Z")
	if r := s.want("p3 open under the rule", "CAPPED"); len(r.Findings) != 0 {
		t.Errorf("findings %+v", r.Findings)
	}
	s.rec("CHANGE_APPROACH", 3, "a", "b")
	s.want("the cap resolved", "RESOLVED")
	s.pass(4, "EXIT_CONDITION_MET", 0, 0, "b", "resolves_divergence: x-resolution-p3.md")
	s.want("walked on the record", "CONVERGED")
	s.pass(4, "EXIT_CONDITION_MET", 0, 0, "b")
	if r := s.want("walked on nothing", "CAPPED"); convSceneArms(r.Findings) != "m" {
		t.Errorf("findings %+v", r.Findings)
	}
	os.Remove(s.passAt(4))
	os.Remove(s.recAt(3))
	s.pass(3, "EXIT_CONDITION_MET", 0, 0, "a")
	s.want("p3 closes", "CONVERGED")
	os.Remove(s.passAt(3))
	s.want("p2 open", "CONTINUE")
	if g := s.gate(); g.core.CapAny || g.core.Era.State != "" {
		t.Errorf("the era was asked with nothing capped: %+v", g.core.Era)
	}

	// Opened before the rule was committed.
	s = convSceneNewToChange(t, basetest.OnlyThisTest, basetest.Installed())
	for n := 1; n <= 3; n++ {
		s.pass(n, "EXIT_CONDITION_NOT_MET", 1, 0, "a")
	}
	s.rulebook("2026-05-01T01:00:01Z")
	// The state verb and the hooks name the arm that did not judge, as the gate does; the answer stands.
	last := s.passAt(3)
	for name, r := range map[string]base.Result{"state": s.want("opened before the rule", "CONTINUE"), "hooks": ConvHookState(s.w, s.args())} {
		if r.Exit != 0 || r.Values[ConvValueState] != "CONTINUE" || r.Values[ConvValuePass] != last || r.Values[ConvValueUnjudged] != "M\t"+convWhyLegacy {
			t.Errorf("%s: %+v", name, r)
		}
	}
	if g := s.gate(); !reflect.DeepEqual(g.unjudged, []string{"M\t" + convWhyLegacy}) || len(g.findings) != 0 {
		t.Errorf("the gate: %v %+v", g.unjudged, g.findings)
	}
}

func TestConvStateUnfilled(t *testing.T) {
	basetest.Beside(t)
	s := convSceneNew(t)
	s.approves(2)
	s.pass(1, "EXIT_CONDITION_NOT_MET", 1, 0, "a")
	s.pass(2, "DIVERGENT_HARD_BLOCK", 2, 0, "b")
	unfilled := []string{"artifact_sha_after: PENDING", "artifact_bytes_after: PENDING"}
	s.rec("CHANGE_APPROACH", 2, "b", "", unfilled...)
	s.want("a repair not made yet", "RESOLVED")
	if g := s.gate(); g.core.Resolved || g.core.AfterTerminal == "" {
		t.Errorf("the gate takes PENDING: %+v", g.core)
	}
	s.rec("CHANGE_APPROACH", 2, "b", "", "artifact_sha_after: PENDING\t(repair)", "artifact_bytes_after: PENDING")
	r := s.want("a word beside PENDING", "UNFILLED")
	fix := r.Values[ConvValueFix]
	if !strings.HasPrefix(fix, s.recAt(2)+": artifact_sha_after reads 'PENDING (repair)'") || strings.Count(fix, "Fix: ") != 1 || strings.ContainsAny(fix, "\t\n") ||
		!strings.HasSuffix(s.c.Stdout(), "UNFILLED\t"+s.passAt(2)+"\t"+fix+"\n") {
		t.Errorf("fix %q\n%s", fix, s.c.Stdout())
	}
	s.rec("REOPEN_AFTER_MET", 2, "b", "", unfilled...)
	s.want("PENDING on a kind that does not take it", "UNFILLED")
	// A pass followed the record.
	s.rec("CHANGE_APPROACH", 2, "b", "", unfilled...)
	s.pass(3, "EXIT_CONDITION_MET", 0, 0, "c", "resolves_divergence: x-resolution-p2.md")
	if r := s.want("walked unfilled", "UNFILLED"); !strings.Contains(r.Values[ConvValueFix], "write artifact_sha_after: "+convSceneSha("c")) {
		t.Errorf("fix %q", r.Values[ConvValueFix])
	}
	s.rec("CHANGE_APPROACH", 2, "b", "d")
	s.want("filled with other bytes", "UNFILLED")
	s.rec("CHANGE_APPROACH", 2, "b", "c")
	s.want("filled", "CONVERGED")

	// A record no pass declares: the gate names it once, and only when nothing else did.
	s.pass(3, "EXIT_CONDITION_MET", 0, 0, "c", "resolves_divergence: x-resolution-p2.md")
	s.rec("CHANGE_APPROACH", 2, "b", "", unfilled...)
	if g := s.gate(); convSceneArms(g.findings) != "f" {
		t.Errorf("said by the arm that reads it: %+v", g.findings)
	}
	s.rec("CHANGE_APPROACH", 2, "b", "c")
	s.put(s.dir+"/z-resolution-p2.md", convSceneRecord("CHANGE_APPROACH", 2, "b", "", unfilled...))
	if g := s.gate(); convSceneArms(g.findings) != "f" || g.findings[0].Path != s.dir+"/z-resolution-p2.md" {
		t.Errorf("said by nobody else: %+v", g.findings)
	}
}

func TestConvStateNoAnswer(t *testing.T) {
	basetest.Beside(t)
	s := convSceneNew(t)
	for name, r := range map[string]base.Result{"state": s.state(), "hooks": ConvHookState(s.w, s.args())} {
		if r.Exit != 0 || r.Status != "SKIP" || r.Reason != "empty" || len(r.Values) != 1 || r.Values[ConvValueOutcome] != ConvOutcomeNoSeries {
			t.Errorf("no series, %s: %+v", name, r)
		}
	}
	for name, lines := range map[string][]string{
		"no verdict":            {"findings_critical: 0", "findings_major: 0"},
		"a word of its own":     {"verdict: CONVERGED", "findings_critical: 0", "findings_major: 0"},
		"an accented verdict":   {"verdict: \u00c9XIT_CONDITION_MET", "findings_critical: 0", "findings_major: 0"},
		"no count":              {"verdict: EXIT_CONDITION_MET", "findings_critical: 0"},
		"a count read two ways": {"verdict: EXIT_CONDITION_MET", "findings_critical: 0", "findings_major: 010"},
	} {
		s.put(s.passAt(1), string(convCoreBlock(lines...)))
		state := ""
		if name == "a count read two ways" || name == "an accented verdict" {
			state = ConvStateUnfilled
		}
		if r := s.want(name, state); r.Values[ConvValueOutcome] != ConvOutcomeUnadjudicable || convSceneArms(r.Findings) != "a" {
			t.Errorf("%s: %+v", name, r)
		}
		if g := s.gate(); !g.unadjudicable || convSceneArms(g.findings) != "a" {
			t.Errorf("%s: the gate runs on: %+v", name, g.findings)
		}
		if k := ConvergeKinds(s.w, s.args()); k.Exit != 0 || strings.Count(k.Values[ConvValueKinds], "\tREFUSED\tSERIES\t") != len(convKinds) {
			t.Errorf("%s: kinds %+v", name, k)
		}
	}
	// A file that is there and cannot be read: a pass leaves no answer, a record leaves the stop it would lift.
	s.pass(1, "DIVERGENT_HARD_BLOCK", 1, 0, "a")
	s.rec("CUT_SCOPE", 1, "a", "b")
	for p, want := range map[string]base.Result{s.recAt(1): {Exit: 1, Values: map[string]string{ConvValueState: ConvStateDivergent}},
		s.passAt(1): {Exit: 2, Values: map[string]string{ConvValueOutcome: ConvOutcomeCouldNotRun}}} {
		if err := os.Chmod(p, 0); err != nil {
			t.Fatal(err)
		}
		if r := s.state(); r.Exit != want.Exit || r.Values[ConvValueState] != want.Values[ConvValueState] || r.Values[ConvValueOutcome] != want.Values[ConvValueOutcome] || len(r.Findings) != 0 {
			t.Errorf("%s: %+v", p, r)
		}
		if k := ConvergeKinds(s.w, s.args()); k.Exit != 0 || !strings.Contains(k.Values[ConvValueKinds], "CUT_SCOPE\tREFUSED\tSERIES") {
			t.Errorf("%s: kinds %+v", p, k)
		}
		os.Chmod(p, 0o644)
	}
}

// Every arm that is the gate's alone would fail this series; the state verb does not reach them.
func TestConvStateNeverAsksTheGate(t *testing.T) {
	basetest.Beside(t)
	s := convSceneNew(t)
	art := s.w.Root + "/" + record.OutputName + "/planning-artifacts/s7/stories"
	s.put(art+"/a.md", "a\n")
	s.put(art+"/b.md", "b\n")
	name := s.dir + "/stories-adversarial-p"
	for n, sha := range []string{"a", "b"} {
		s.put(name+string(rune('1'+n))+".md", string(convCoreBlock("verdict: EXIT_CONDITION_NOT_MET", "findings_critical: 1", "findings_major: 9",
			"artifact: "+art, "artifact_sha: a="+convSceneSha(sha), "invoked_at: 2029-05-01T0"+string(rune('1'+n))+":00:00Z", "shard_tool_use_ids: 01=made-up")))
	}
	r := ConvergeState(s.w, []string{"--series", name})
	if r.Values[ConvValueState] != "CONTINUE" || r.Exit != 0 || len(r.Findings) != 0 {
		t.Errorf("%+v\n%s", r, s.c.Stderr())
	}
}

func TestConvStateTwice(t *testing.T) {
	basetest.Beside(t)
	s := convSceneNew(t)
	s.pass(1, "EXIT_CONDITION_NOT_MET", 1, 0, "a")
	s.pass(2, "DIVERGENT_HARD_BLOCK", 2, 0, "b")
	for _, n := range []string{"a", "b", "c", "d"} {
		s.put(s.dir+"/"+n+"-resolution-p2.md", convSceneRecord("CHANGE_APPROACH", 2, "b", "c"))
	}
	before := s.tree()
	one := s.state()
	s.c.Advance(1e12)
	if two := s.state(); !reflect.DeepEqual(one, two) {
		t.Errorf("two answers on one tree\n%+v\n%+v", one, two)
	}
	if strings.Count(one.Values[ConvValueUnverifiable], "\n") != 3 {
		t.Errorf("four records nothing could check: %q", one.Values[ConvValueUnverifiable])
	}
	if s.tree() != before {
		t.Errorf("the tree changed")
	}
}

// Relative paths are read from where the caller stands.
func TestConvStateFromBelow(t *testing.T) {
	basetest.Beside(t)
	for _, opts := range [][]basetest.Option{{basetest.In("deep/er")}, {basetest.In("deep/er"), basetest.Installed()}} {
		s := convSceneNew(t, opts...)
		s.pass(1, "EXIT_CONDITION_NOT_MET", 1, 0, "a")
		s.pass(2, "DIVERGENT_HARD_BLOCK", 2, 0, "b", "artifact: "+record.OutputName+"/planning-artifacts/doc.md")
		s.put(s.w.Root+"/"+record.OutputName+"/planning-artifacts/doc.md", "text\n")
		rel := "../../" + record.OutputName + "/planning-artifacts/s7/x-adversarial-p"
		files := []string{rel + "2.md", rel + "1.md", "--transcript-dir", s.talk}
		ask := func(want string) {
			t.Helper()
			for _, args := range [][]string{files, {"--series", rel, "--transcript-dir", s.talk}} {
				if r := ConvergeState(s.w, args); r.Values[ConvValueState] != want || r.Values[ConvValuePass] != rel+"2.md" {
					t.Errorf("%v: %+v, want %s", args, r, want)
				}
			}
		}
		ask("DIVERGENT")
		s.approves(2)
		s.rec("CHANGE_APPROACH", 2, "b", "c")
		ask("RESOLVED")
		if k := ConvergeKinds(s.w, files); !strings.Contains(k.Values[ConvValueKinds], "REVERT_REPAIR\tRUNNABLE") {
			t.Errorf("kinds %+v", k)
		}
	}
}

func TestConvStateAttestation(t *testing.T) {
	basetest.Beside(t)
	merged := []string{"shard_tool_use_ids: 01=toolu_x", "repair_share_measure: words 1/9", "findings_major_repair_introduced: 2"}
	build := func(commit bool) (*convScene, string) {
		var s *convScene
		if commit {
			s = convSceneNewToChange(t, basetest.OnlyThisTest)
		} else {
			s = convSceneNew(t)
		}
		s.pass(1, "EXIT_CONDITION_NOT_MET", 0, 5, "a")
		s.pass(2, "EXIT_CONDITION_NOT_MET", 0, 5, "b", merged...)
		data, err := os.ReadFile(s.passAt(2))
		if err != nil {
			t.Fatal(err)
		}
		if commit {
			convTestGit(t, s.w, s.w.Root, "2026-05-01T00:00:00Z", "add", "-f", s.passAt(2))
			convTestGit(t, s.w, s.w.Root, "2026-05-01T00:00:00Z", "-c", "maintenance.auto=false", "-c", "gc.auto=0", "commit", "-q", "-m", "p2")
		}
		return s, string(data)
	}
	row := func(s *convScene) {
		t.Helper()
		data, _ := os.ReadFile(s.passAt(2))
		if got, err := seal.Record(s.w, s.w.Root+"/"+record.OutputName, mergeAdvOutProgram, seal.Sha(data), s.passAt(2)); err != nil || got.Status != seal.RecordAppended {
			t.Fatalf("row: %+v %v", got, err)
		}
	}
	at := func(s *convScene, i int) convPass { t.Helper(); return s.gate().passes[i] }

	s, _ := build(false)
	if p := at(s, 1); p.Att != seal.AttestNone || p.Blocking != "3" || p.Prov || !p.ProvShape {
		t.Errorf("no ledger: %+v", p)
	}
	row(s)
	if p := at(s, 1); p.Att != seal.AttestAttested || p.Blocking != "3" || !p.Prov {
		t.Errorf("attested: %+v", p)
	}
	// The confirming pass may close on the discount after a provisional one, and after nothing else.
	s.pass(3, "EXIT_CONDITION_MET", 0, 5, "b", merged...)
	if r := s.want("the confirming pass", "CONVERGED"); convSceneArms(r.Findings) != "" {
		t.Errorf("findings %+v", r.Findings)
	}
	s.pass(2, "EXIT_CONDITION_NOT_MET", 0, 4, "b")
	if r := s.want("after a pass that is not provisional", "CONVERGED"); !strings.Contains(convSceneArms(r.Findings), "b") {
		t.Errorf("findings %+v", r.Findings)
	}

	for _, commit := range []bool{false, true} {
		s, text := build(commit)
		row(s)
		s.put(s.passAt(2), strings.Replace(text, "findings_major: 5", "findings_major: 4", 1))
		p := at(s, 1)
		wantMajor, wantBlocking := "4", "4"
		if commit {
			wantMajor, wantBlocking = "5", "3"
		}
		if p.Att != seal.AttestDiffers || p.Major != wantMajor || p.Blocking != wantBlocking || p.Prov {
			t.Errorf("bytes moved, in history %v: %+v", commit, p)
		}
	}

	// A pass whose bytes moved never says which of its CRITICALs are in added scope.
	s, _ = build(false)
	s.pass(2, "EXIT_CONDITION_NOT_MET", 2, 5, "b", append(merged, "findings_critical_prior_scope: 0")...)
	s.want("added scope", "CONTINUE")
	row(s)
	f, _ := os.ReadFile(s.passAt(2))
	s.put(s.passAt(2), string(f)+"\nmore\n")
	s.want("added scope, bytes moved", "DIVERGENT")
}

func TestConvStateLinkedCorpusAndUsage(t *testing.T) {
	basetest.Beside(t)
	s := convSceneNew(t)
	for _, run := range []func(base.World, []string) base.Result{ConvergeState, ConvergeKinds} {
		if r := run(s.w, []string{"--arms", "K"}); r.Exit != 2 || r.Values[ConvValueState] != "" {
			t.Errorf("an option it does not have: %+v", r)
		}
	}
	// A directory that holds no transcript is no corpus, and the one file named beside it is read.
	s.pass(1, "DIVERGENT_HARD_BLOCK", 1, 0, "a")
	s.rec("CHANGE_APPROACH", 1, "a", "b")
	s.put(s.talk+"/notes.txt", "x")
	one := t.TempDir() + "/one.jsonl"
	s.put(one, `{"type":"user","timestamp":"2026-05-01T01:30:00Z","message":{"role":"user","content":"never heard of it, sorry"}}`+"\n")
	if r := ConvergeState(s.w, append(s.args(), "--transcript", one)); r.Values[ConvValueState] != "DIVERGENT" {
		t.Errorf("the named file answers no: %+v", r)
	}
}

// A capped pass that also diverges is the earlier arms' to name; the cap does not name it again.
func TestConvStateCapBesideDivergence(t *testing.T) {
	basetest.Beside(t)
	for verdict, arm := range map[string]string{"DIVERGENT_HARD_BLOCK": "f", "EXIT_CONDITION_NOT_MET": "c"} {
		s := convSceneRuled(t)
		s.pass(1, "EXIT_CONDITION_NOT_MET", 1, 0, "a")
		s.pass(2, "EXIT_CONDITION_NOT_MET", 1, 0, "a")
		s.pass(3, verdict, 2, 0, "a")
		s.want(verdict, "DIVERGENT")
		if g := s.gate(); g.core.CapLive != (arm == "c") {
			t.Errorf("%s: the cap is live: %v", verdict, g.core.CapLive)
		}
		s.pass(4, "EXIT_CONDITION_NOT_MET", 1, 0, "a")
		s.pass(4, "EXIT_CONDITION_MET", 0, 0, "a")
		if r := s.want(verdict+", walked", "DIVERGENT"); convSceneArms(r.Findings) != arm {
			t.Errorf("%s: %+v", verdict, r.Findings)
		}
		if g := s.gate(); g.core.EarlierCap >= 0 {
			t.Errorf("%s: named by the cap too", verdict)
		}
	}
}

func TestConvStateRecordChoice(t *testing.T) {
	basetest.Beside(t)
	s := convSceneNew(t)
	s.pass(1, "EXIT_CONDITION_NOT_MET", 1, 0, "a")
	s.pass(2, "DIVERGENT_HARD_BLOCK", 2, 0, "b")
	s.rec("CHANGE_APPROACH", 2, "b", "c", "options_presented: 1")
	s.want("unverified: the options are not asked", "RESOLVED")
	s.approves(2)
	s.want("verified: they are", "DIVERGENT")
	s.rec("CHANGE_APPROACH", 2, "b", "c", "timed_decision: no id at all")
	s.want("the operator's words before a timer", "RESOLVED")
	// A second record the next pass does not declare is not held to that pass's bytes.
	s.pass(3, "EXIT_CONDITION_MET", 0, 0, "c", "resolves_divergence: x-resolution-p2.md")
	s.put(s.dir+"/z-resolution-p2.md", convSceneRecord("CUT_SCOPE", 2, "b", "d"))
	s.want("a record beside the declared one", "CONVERGED")
}

// convLedgerScene is a series of n merged passes, each open with five MAJORs of which three are underived. The
// newest row of each in the write ledger records the pass's own bytes, or other bytes.
func convLedgerScene(t *testing.T, n int, sound bool, more ...string) *convScene {
	t.Helper()
	s := convSceneNew(t)
	for i := 1; i <= n; i++ {
		s.pass(i, convVerdictNotMet, 0, 5, convItoa(i), append([]string{"shard_tool_use_ids: 01=toolu_x", "findings_major_underived: 3"}, more...)...)
		data, err := os.ReadFile(s.passAt(i))
		if err != nil {
			t.Fatal(err)
		}
		wrote := data
		if !sound {
			wrote = append(append([]byte(nil), data...), 'x')
		}
		s.put(s.passAt(i), string(wrote))
		if got, err := seal.Record(s.w, s.w.Root+"/"+record.OutputName, mergeAdvOutProgram, seal.Sha(wrote), s.passAt(i)); err != nil || got.Status != seal.RecordAppended {
			t.Fatalf("row: %+v %v", got, err)
		}
		s.put(s.passAt(i), string(data))
	}
	return s
}

func (s *convScene) ledger() string { return convLedger(s.w.Root + "/" + record.OutputName) }

// spoil adds a line to the write ledger that is not one JSON object.
func (s *convScene) spoil(line string) {
	s.t.Helper()
	data, err := os.ReadFile(s.ledger())
	if err != nil {
		s.t.Fatal(err)
	}
	s.put(s.ledger(), string(data)+line+"\n")
}

// A ledger no answer can be read from leaves no merged pass its discount.
func TestConvStateLedgerUnread(t *testing.T) {
	basetest.Beside(t)
	convLedgerScene(t, 3, true).want("every pass attested", "CONTINUE")
	convLedgerScene(t, 3, false).want("other bytes recorded", "STALLED")
	for name, line := range map[string]string{"a number": "5", "two objects": "{} {}", "a cut line": `{"ts":`} {
		for _, sound := range []bool{true, false} {
			s := convLedgerScene(t, 3, sound)
			s.spoil(line)
			att, note := seal.AttestNone, "cannot be held against the write ledger"
			if !sound {
				att, note = seal.AttestDiffers, "or restore the bytes the merge wrote"
			}
			if r := s.want(name, "STALLED"); !strings.Contains(r.Values[ConvValueUnjudged], "ATTESTATION\t"+convWhyUnreadable) || strings.Count(s.c.Stderr(), note) != 3 {
				t.Errorf("%s: %+v\n%s", name, r, s.c.Stderr())
			}
			for _, p := range s.gate().passes {
				if p.Att != att || p.Underived != "0" || p.Repair != "0" || p.Blocking != "5" {
					t.Errorf("%s: %+v", name, p)
				}
			}
		}
	}

	// The gate's exit: a closing pass with more MAJORs than the ceiling once nothing is taken off.
	closes := func(spoil bool) base.Result {
		s := convLedgerScene(t, 1, true)
		s.pass(2, convVerdictMet, 0, 5, "2", "shard_tool_use_ids: 01=toolu_x", "findings_major_repair_introduced: 0", "findings_major_underived: 3")
		if spoil {
			s.spoil("5")
		}
		return Converge(s.w, s.args())
	}
	if r := closes(false); strings.Contains(" "+convSceneArms(r.Findings)+" ", " b ") {
		t.Errorf("a ledger that is read: %+v", r)
	}
	if r := closes(true); r.Exit != 1 || !strings.Contains(" "+convSceneArms(r.Findings)+" ", " b ") {
		t.Errorf("a ledger that is not read: %+v", r)
	}

	// A discount above the whole is seen whether or not the ledger is read.
	for _, field := range []string{"findings_major_underived: 3", "findings_major_repair_introduced: 3"} {
		for _, line := range []string{"", "5", `{"n":.5}`, `{"ts":`} {
			s := convLedgerScene(t, 1, true)
			s.pass(2, convVerdictMet, 0, 0, "2", "shard_tool_use_ids: 01=toolu_x", field)
			if line != "" {
				s.spoil(line)
			}
			found := false
			r := Converge(s.w, s.args())
			for _, f := range r.Findings {
				found = found || strings.Contains(f.Text, "a part cannot exceed the whole") &&
					(strings.Contains(field, "underived") || strings.Contains(f.Text, "Fix: merge the pass again from its shards with `scripts/ai-dlc/go/ai-dlc round merge adversarial <the arguments of this round's merge>`."))
			}
			if r.Exit != 1 || !found {
				t.Errorf("%s, line %q: %+v", field, line, r)
			}
		}
	}

	// The repair class goes the same way, from the first pass on.
	s := convSceneNew(t)
	s.pass(1, convVerdictNotMet, 0, 5, "1", "shard_tool_use_ids: 01=toolu_x", "findings_major_repair_introduced: 3")
	s.put(s.ledger(), "5\n")
	if p := s.gate().passes[0]; p.Blocking != "5" || p.Repair != "0" || p.Prov || p.ProvShape {
		t.Errorf("the repair class: %+v", p)
	}
	// So does the pair count: a later pass is held to the CRITICALs its predecessor's header counts.
	s = convSceneNew(t)
	s.pass(1, convVerdictNotMet, 1, 0, "1", "shard_tool_use_ids: 01=toolu_x", "findings_critical_paired: 1")
	s.pass(2, convVerdictNotMet, 2, 0, "2")
	s.want("the pair believed", "CONTINUE")
	s.put(s.ledger(), "5\n")
	s.want("the pair not believed", "DIVERGENT")

	// A pass no merge wrote keeps its own counts, and any pass its count of CRITICALs in earlier scope.
	s = convSceneNew(t)
	s.put(s.ledger(), "5\n")
	for i := 1; i <= 3; i++ {
		s.pass(i, convVerdictNotMet, 0, 5, convItoa(i), "findings_major_underived: 3")
	}
	s.want("passes no merge wrote", "CONTINUE")
	s.pass(3, convVerdictNotMet, 2, 5, "3", "shard_tool_use_ids: 01=toolu_x", "findings_critical_prior_scope: 0")
	s.want("CRITICALs in added scope", "CONTINUE")

	// One that cannot be opened is no answer at all.
	s = convLedgerScene(t, 3, true)
	if err := os.Chmod(s.ledger(), 0); err != nil {
		t.Fatal(err)
	}
	for _, v := range []func(base.World, []string) base.Result{Converge, ConvergeState} {
		if r := v(s.w, s.args()); r.Exit != 2 || r.Values[ConvValueOutcome] != ConvOutcomeCouldNotRun || r.Values[ConvValueState] != "" {
			t.Errorf("a ledger that cannot be opened: %+v", r)
		}
	}
	if k := ConvergeKinds(s.w, s.args()); strings.Count(k.Values[ConvValueKinds], "\tREFUSED\tSERIES\t") != len(convKinds) {
		t.Errorf("kinds: %+v", k)
	}
	os.Chmod(s.ledger(), 0o644)
	s.want("opened again", "CONTINUE")
}

// convLinkedScene is a series whose directory is reached through a link: proj/out leads to real/in.
func convLinkedScene(t *testing.T, passes int) *convScene {
	t.Helper()
	return convLinkedOver(t, convSceneNew(t), passes)
}

// convLinkedSceneToChange is convLinkedScene for a test that then commits to it.
func convLinkedSceneToChange(t *testing.T, why basetest.WhyChange, passes int) *convScene {
	t.Helper()
	return convLinkedOver(t, convSceneNewToChange(t, why), passes)
}

func convLinkedOver(t *testing.T, s *convScene, passes int) *convScene {
	t.Helper()
	s.put(s.w.Root+"/real/in/s1/keep", "")
	s.put(s.w.Root+"/proj/keep", "")
	if err := os.Symlink("../real/in", s.w.Root+"/proj/out"); err != nil {
		t.Fatal(err)
	}
	s.dir = s.w.Root + "/proj/out/s1"
	for n := 1; n <= passes; n++ {
		s.pass(n, convVerdictNotMet, 1, 0, "a")
	}
	return s
}

// The cap's rule is the one of the rulebook nearest above the series as its path is spelled.
func TestConvStateLinkedRulebook(t *testing.T) {
	basetest.Beside(t)
	const token, none = "rule: " + ConvEraToken + " caps.\n", "no such rule\n"
	book := func(s *convScene, below, text string) string {
		at := s.w.Root + below + "/" + convEraRulebook
		s.put(at, text)
		convTestGit(t, s.w, s.w.Root, "2026-05-01T00:30:00Z", "add", "-f", at)
		convTestGit(t, s.w, s.w.Root, "2026-05-01T00:30:00Z", "-c", "maintenance.auto=false", "-c", "gc.auto=0", "commit", "-q", "-m", "x")
		return at
	}
	s := convLinkedSceneToChange(t, basetest.BetweenRuns, 3)
	s.want("no rulebook", "CONTINUE")
	at := book(s, "/proj", token)
	s.want("above the link", "CAPPED")
	s.pass(4, convVerdictMet, 0, 0, "a")
	if r := s.want("walked on nothing", "CAPPED"); convSceneArms(r.Findings) != "m" {
		t.Errorf("findings %+v", r.Findings)
	}
	if r := Converge(s.w, s.args()); r.Exit != 1 || !strings.Contains(" "+convSceneArms(r.Findings)+" ", " m ") {
		t.Errorf("the gate: %+v", r)
	}
	for _, shut := range []string{at, s.w.Root + "/proj/" + strings.SplitN(convEraRulebook, "/", 2)[0]} {
		was, err := os.Stat(shut)
		if err != nil {
			t.Fatal(err)
		}
		os.Chmod(shut, 0)
		if r := s.state(); r.Exit != 2 || r.Values[ConvValueState] != "" {
			t.Errorf("%s cannot be read: %+v", shut, r)
		}
		os.Chmod(shut, was.Mode())
	}
	s.want("read again", "CAPPED")

	s = convLinkedSceneToChange(t, basetest.BetweenRuns, 3)
	book(s, "/real", token)
	s.want("above the link's target only", "CONTINUE")
	book(s, "/real/in", token)
	s.want("in the link's target", "CAPPED")
	book(s, "/real/in/s1", none)
	s.want("a nearer one without the rule", "CONTINUE")

	// A `..` after a link: taken where the link leads while no directory stands at the path read as text; refused
	// by every verb once one does, since the files and the rules would come from two directories.
	s = convLinkedSceneToChange(t, basetest.BetweenRuns, 0)
	s.dir = s.w.Root + "/real/s1"
	for n := 1; n <= 3; n++ {
		s.pass(n, convVerdictNotMet, 1, 0, "a")
	}
	book(s, "/proj", token)
	s.dir = s.w.Root + "/proj/out/../s1"
	s.want("no directory as spelled", "CONTINUE")
	book(s, "/real", token)
	s.want("no directory as spelled, above where the link leads", "CAPPED")
	os.Remove(s.w.Root + "/real/" + convEraRulebook)
	s.put(s.w.Root+"/proj/s1/keep", "")
	for _, v := range convJoinedVerbs {
		r := v.Run(s.w, s.args())
		if kinds := r.Values[ConvValueKinds]; v.Name == ConvergeKindsVerb {
			if r.Exit != 0 || strings.Contains(kinds, "RUNNABLE") || !strings.Contains(kinds, "REFUSED") {
				t.Errorf("%s, a directory as spelled that is not the one opened: %+v", v.Name, r)
			}
		} else if r.Exit != 2 || r.Values[ConvValueOutcome] != ConvOutcomeCouldNotRun || r.Values[ConvValueState] != "" {
			t.Errorf("%s, a directory as spelled that is not the one opened: %+v", v.Name, r)
		}
	}
	// The nearest miss: a `..` that crosses no link names one directory, and the series is judged.
	s.dir = s.w.Root + "/real/s1/../s1"
	s.put(s.w.Root+"/real/"+convEraRulebook, token)
	s.want("a parent step over no link", "CAPPED")
}

// Only a directory that is not there holds no series; no verb answers for one it cannot list.
func TestConvSeriesDirectoryUnread(t *testing.T) {
	basetest.Beside(t)
	s := convSceneNew(t)
	s.pass(1, convVerdictMet, 0, 0, "a")
	all := func(name string, args []string, full, state, kinds int) {
		t.Helper()
		for i, v := range convJoinedVerbs {
			r := v.Run(s.w, args)
			if r.Exit != []int{full, state, kinds}[i] || (r.Exit == 2) != (r.Values[ConvValueOutcome] == ConvOutcomeCouldNotRun) || (r.Exit == 2 && r.Values[ConvValueKinds] != "") {
				t.Errorf("%s, %s: %+v", name, v.Name, r)
			}
		}
	}
	for _, mode := range []os.FileMode{0, 0o100, 0o400} { // 0o400 lists the names and lets none be looked at
		os.Chmod(s.dir, mode)
		all("mode "+mode.String(), s.args(), 2, 2, 2)
	}
	os.Chmod(s.dir, 0o755)
	all("listed", s.args(), 0, 0, 0)
	all("a file for a directory", []string{"--series", s.passAt(1) + "/x-"}, 2, 2, 2)
	all("not there", []string{"--series", s.dir + "/gone/x-"}, 1, 0, 0)
	if err := os.Symlink("gone", s.dir+"/y-adversarial-p1.md"); err != nil {
		t.Fatal(err)
	}
	all("a link that leads nowhere", []string{"--series", s.dir + "/y-"}, 1, 0, 0)
	if r := ConvergeState(s.w, []string{s.passAt(1), s.dir + "/x-adversarial-p2.md"}); r.Exit != 2 || r.Values[ConvValueState] != "" {
		t.Errorf("a listed file that is not there: %+v", r)
	}
	s.c.SetEnv(ConvReleaseCeilingEnv, "two")
	all("a ceiling that is no number", s.args(), 2, 2, 2)
	s.c.SetEnv(ConvReleaseCeilingEnv, "2")
	all("a ceiling of two", s.args(), 0, 0, 0)

	for name, args := range map[string][]string{"by prefix": {"--series", s.dir + "/z-"}, "with nothing named": nil} {
		r := Converge(s.w, args)
		if len(r.Findings) != 1 || strings.Count(r.Findings[0].Text, "Fix: ") != 1 || !strings.HasSuffix(r.Findings[0].Text, ".") {
			t.Errorf("no series %s: %+v", name, r.Findings)
		}
	}
}

// A line a pass is judged by that is not text is no line that can be read.
func TestConvStateBadBytes(t *testing.T) {
	basetest.Beside(t)
	s := convSceneNew(t)
	base := []string{"verdict: EXIT_CONDITION_MET", "findings_critical: 0", "findings_major: 0", "artifact_sha: " + convSceneSha("a"), "shard_tool_use_ids: 01=toolu_x",
		"findings_major_underived: 0", "findings_major_repair_introduced: 0", "findings_critical_paired: 0", "findings_critical_prior_scope: 0"}
	put := func(lines ...string) { s.put(s.passAt(1), string(convCoreBlock(lines...))) }
	put(base...)
	s.want("sound", "CONVERGED")
	for i, l := range base {
		key, value, _ := strings.Cut(l, ": ")
		lines := append([]string(nil), base...)
		lines[i] = key + ": \xff" + value
		put(lines...)
		if r := s.want(key, "UNFILLED"); r.Values[ConvValueOutcome] != ConvOutcomeUnadjudicable || convSceneArms(r.Findings) != "a" || !strings.Contains(r.Findings[0].Text, "`"+key+"`") {
			t.Errorf("%s: %+v", key, r)
		}
		lines[i] = key + ": \u00e9" + value
		put(lines...)
		if r := s.state(); strings.Contains(s.c.Stderr(), "\u00e9") && len(r.Findings) > 0 && strings.Contains(r.Findings[0].Text, "UTF-8") {
			t.Errorf("%s: a letter with a mark is text: %+v", key, r)
		}
	}
	put("verdict: EXIT_CONDITION_MET", "findings: 0 CRITICAL, 0 MAJOR")
	s.want("the summary read", "CONVERGED")
	// A line nothing is judged by, the lines that open and close the block, and one above it are held to the same;
	// a line below the block only by the gate.
	whole := string(convCoreBlock(base...))
	n := strings.Count(whole, "\n")
	last, next := convItoa(1+strings.Count(whole[:strings.Index(whole, mergeAdvBlockClose)], "\n")), convItoa(n+1)
	for name, c := range map[string]struct{ text, at string }{
		"another field":       {string(convCoreBlock(append(base, "tool: \xff")...)), "`tool`"},
		"a line that goes on": {string(convCoreBlock(append(base, "tool: x", " \xff")...)), "`tool`"},
		"the opening line":    {strings.Replace(whole, mergeAdvBlockOpen, mergeAdvBlockOpen+" \xff", 1), "line 2"},
		"the closing line":    {strings.Replace(whole, mergeAdvBlockClose, mergeAdvBlockClose+" \xff", 1), "line " + last},
		"above the block":     {"# x \xff\n" + whole, "line 1"},
		"between two blocks":  {whole + "\xff\n" + whole, "line " + next},
		"a line between two blocks that reads as a field": {whole + "tool: \xff\n" + whole, "line " + next},
		"a block that is not closed":                      {strings.Split(whole, mergeAdvBlockClose)[0] + "\nx\n\xff\n", "`"},
	} {
		s.put(s.passAt(1), c.text)
		if r := s.want(name, "UNFILLED"); r.Values[ConvValueOutcome] != ConvOutcomeUnadjudicable || !strings.Contains(r.Findings[0].Text, "the pass's "+c.at+" ") && !strings.HasSuffix(c.at, "`") {
			t.Errorf("%s: %+v", name, r)
		}
	}
	for text, arms := range map[string]string{"## Findings \u00e9\n": "", "## Findings\n\xff\n": "a"} {
		s.put(s.passAt(1), whole+text)
		if r := s.want("below the block", "CONVERGED"); len(r.Findings) != 0 {
			t.Errorf("%q: %+v", text, r)
		}
		r := s.full()
		if got := convSceneArms(r.Findings); got != arms || r.Values[ConvValueOutcome] != "" || arms != "" && !strings.Contains(r.Findings[0].Text, "below its provenance block") {
			t.Errorf("%q at the gate: %q %+v", text, got, r)
		}
	}

	// The bytes the merge wrote, read back from history, are held to the same; of their other values none is read.
	for _, value := range []string{"5", "\xff5", "5\nartifact_sha: \u00e9"} {
		s := convSceneNewToChange(t, basetest.OnlyThisTest)
		s.put(s.passAt(1), string(convCoreBlock("verdict: EXIT_CONDITION_NOT_MET", "findings_critical: 0", "findings_major: "+value, "shard_tool_use_ids: 01=toolu_x")))
		data, _ := os.ReadFile(s.passAt(1))
		convTestGit(t, s.w, s.w.Root, "", "add", "-f", s.passAt(1))
		convTestGit(t, s.w, s.w.Root, "", "-c", "maintenance.auto=false", "-c", "gc.auto=0", "commit", "-q", "-m", "p1")
		if _, err := seal.Record(s.w, s.w.Root+"/"+record.OutputName, mergeAdvOutProgram, seal.Sha(data), s.passAt(1)); err != nil {
			t.Fatal(err)
		}
		s.pass(1, convVerdictNotMet, 0, 4, "")
		want := ConvStateContinue
		if value == "\xff5" {
			want = ConvStateUnfilled
		}
		if r := s.want("recovered "+value, want); want == ConvStateUnfilled && !strings.Contains(r.Findings[0].Text, "the pass's `findings_major`"+convNotUTF8+",") {
			t.Errorf("%+v", r)
		}
	}
}

// A record whose letters cannot be compared, or whose bytes are not text, lifts nothing and says why.
func TestConvStateRecordLetters(t *testing.T) {
	basetest.Beside(t)
	s := convSceneNew(t)
	s.pass(1, convVerdictNotMet, 1, 0, "a")
	s.pass(2, convVerdictDivergent, 2, 0, "b")
	said := func(text string) { s.says(convSceneTyped("2026-05-01T02:30:10Z", text)) }
	auth := func(quote string) string { return "operator_authorization: 2026-05-01T02:30:00Z | \"" + quote + "\"" }
	const words, plain = "go with the \u00e9lan option please", "the export path is gone"
	for _, c := range []struct{ name, said, line, want, why string }{
		{"a letter with a mark", words, auth(words), "RESOLVED", ""},
		{"capitals of the alphabet", words, auth("Go WITH the \u00e9lan option please"), "RESOLVED", ""},
		{"a capital with a mark", words, auth("go with the \u00c9lan option please"), "DIVERGENT", "exactly as typed"},
		{"a capital with a mark on both sides", "go with the \u00c9lan option please", auth("go with the \u00c9lan option please"), "DIVERGENT", "exactly as typed"},
		{"twelve bytes that are not text", words, auth(strings.Repeat("\xff", 14)), "DIVERGENT", "UTF-8"},
		{"one byte in a quote", words, auth("go with the \xffoption please"), "DIVERGENT", "UTF-8"},
		{"a byte in another field", words, auth(words) + "\nscope_delta: " + plain + "\xff", "DIVERGENT", "`scope_delta` holds"},
		{"a byte on the line after a field", words, auth(words) + "\nscope_delta: " + plain + "\nand \xff", "DIVERGENT", "`scope_delta` holds"},
		{"a mark in another field", words, auth(words) + "\nscope_delta: " + plain + " \u00c9", "RESOLVED", ""},
	} {
		said(c.said)
		line, more, both := strings.Cut(c.line, "\n")
		fields := []string{line}
		if both {
			fields = append(fields, more)
		}
		s.rec("CHANGE_APPROACH", 2, "b", "c", fields...)
		before := len(s.c.Stderr())
		s.want(c.name, c.want)
		if e := s.c.Stderr()[before:]; c.why != "" && (!strings.Contains(e, "NOTE (RESOLUTION): "+s.recAt(2)) || !strings.Contains(e, c.why)) {
			t.Errorf("%s: the reason is not said: %s", c.name, e)
		}
	}
	said(words)
	sound := convSceneRecord("CHANGE_APPROACH", 2, "b", "c", auth(words))
	for name, c := range map[string][2]string{
		"below the block":  {sound + "\xff\n", "RESOLVED"},
		"above the block":  {"\xff\n" + sound, "DIVERGENT"},
		"the opening line": {strings.Replace(sound, convRecordOpen, convRecordOpen+" \xff", 1), "DIVERGENT"},
		"the closing line": {strings.Replace(sound, convRecordClose, convRecordClose+" \xff", 1), "DIVERGENT"},
	} {
		s.put(s.recAt(2), c[0])
		s.want(name, c[1])
	}
}

// A release refused though a looser reading takes it is still counted against the ceiling; one refused for what it
// lacks is not.
func TestConvStateCeilingCountsLetters(t *testing.T) {
	basetest.Beside(t)
	s := convSceneNew(t)
	s.approves(1, 2)
	s.pass(1, convVerdictNotMet, 2, 0, "a")
	s.pass(2, convVerdictDivergent, 2, 0, "b")
	s.rec("CHANGE_APPROACH", 2, "b", "c")
	for _, c := range []struct {
		name, kind, line, want string
	}{
		{"nothing said about the change", "CHANGE_APPROACH", "scope_delta:", "RESOLVED"},
		{"bytes that are not text", "CHANGE_APPROACH", "scope_delta: \xff", "CEILING"},
		{"a capital with a mark", "CHANGE_APPROACH", "operator_authorization: | \"" + convSceneWords + " \u00c9\"", "CEILING"},
		{"the operator's time to the minute", "CHANGE_APPROACH", "operator_authorization: 2026-05-01T02:30Z | \"" + convSceneWords + "\"", "CEILING"},
		{"a time to the minute, hours from the words", "CHANGE_APPROACH", "operator_authorization: 2026-05-01T09:30Z | \"" + convSceneWords + "\"", "RESOLVED"},
		{"a slash after the pass", "CHANGE_APPROACH", "resolves: x-adversarial-p1.md/", "CEILING"},
		{"two slashes after it", "CHANGE_APPROACH", "resolves: x-adversarial-p1.md//", "CEILING"},
		{"slashes alone", "CHANGE_APPROACH", "resolves: //", "RESOLVED"},
		{"a carriage return for the change", "CHANGE_APPROACH", "scope_delta: \r", "CEILING"},
		{"a vertical tab for the cut", "CUT_SCOPE", "scope_delta: \v\f", "CEILING"},
		{"two digits apart", "CHANGE_APPROACH", "options_presented: 1, 1", "CEILING"},
		{"one of one", "CHANGE_APPROACH", "options_presented: 1 of 1", "CEILING"},
		{"one option", "CHANGE_APPROACH", "options_presented: 1", "RESOLVED"},
		{"nought and one", "CHANGE_APPROACH", "options_presented: 0, 1", "RESOLVED"},
		{"none in brackets", "CHANGE_APPROACH", "recommended_option: [none]", "CEILING"},
		{"none with stars", "CHANGE_APPROACH", "recommended_option: *none*", "CEILING"},
		{"none in curled marks", "CHANGE_APPROACH", "recommended_option: \u201cnone\u201d", "CEILING"},
		{"none in parentheses", "CHANGE_APPROACH", "recommended_option: (none)", "RESOLVED"},
		{"none in plain marks", "CHANGE_APPROACH", "recommended_option: \"none\"", "RESOLVED"},
		{"empty brackets", "CHANGE_APPROACH", "recommended_option: []", "RESOLVED"},
		{"a kind that is a pattern", "CUT_SCOP.", "", "CEILING"},
		{"a pattern of any letters", "C.*H", "", "CEILING"},
		{"a pattern with a set", "CUT_SCOP[E]", "", "CEILING"},
		{"a pattern of no kind", "CUT_SCOPE.", "", "RESOLVED"},
		{"a word of no kind", "CUT", "", "RESOLVED"},
		{"unfilled, and a loose word", "CHANGE_APPROACH", "scope_delta: \r\nartifact_sha_after: PENDING", "UNFILLED"},
		{"unfilled, and a byte that is no text", "CHANGE_APPROACH", "scope_delta: \xff\nartifact_sha_after: PENDING", "UNFILLED"},
		{"unfilled, and one option", "CHANGE_APPROACH", "options_presented: 1\nartifact_sha_after: PENDING", "RESOLVED"},
	} {
		var fields []string
		for _, l := range strings.Split(c.line, "\n") {
			if l != "" {
				fields = append(fields, l)
			}
		}
		s.rec(c.kind, 1, "a", "b", fields...)
		s.want(c.name, c.want)
	}
	// It is the latest release, and never one that counts as made.
	s.rec("CHANGE_APPROACH", 1, "a", "b")
	s.cut(2, "b")
	if g := s.gate(); g.core.CeilingLive || g.core.Releases != 2 {
		t.Errorf("a sound cut: %+v", g.core)
	}
	s.cut(2, "b", "scope_delta: \xff")
	if g := s.gate(); !g.core.CeilingLive || g.core.Releases != 2 || g.core.ReleaseTop != 1 {
		t.Errorf("a cut refused for its letters: %+v", g.core)
	}
	s.rec("CHANGE_APPROACH", 2, "b", "c", "scope_delta: \xff")
	if g := s.gate(); !g.core.CeilingLive || g.core.ReleaseTop != 1 {
		t.Errorf("a change refused for its letters: %+v", g.core)
	}
}

// convChangedScene is an open first pass with one CRITICAL and a merged second one: the ledger's row for it
// records the bytes wrote, and disk stands there now.
func convChangedScene(t *testing.T, wrote, disk string, keep bool) *convScene {
	t.Helper()
	var s *convScene
	if keep {
		s = convSceneNewToChange(t, basetest.OtherChange("the scene commits the merged pass for each caller that keeps it"))
	} else {
		s = convSceneNew(t)
	}
	s.pass(1, convVerdictNotMet, 1, 0, "a")
	s.put(s.passAt(2), wrote)
	if keep {
		convTestGit(t, s.w, s.w.Root, "", "add", "-f", s.passAt(2))
		convTestGit(t, s.w, s.w.Root, "", "-c", "maintenance.auto=false", "-c", "gc.auto=0", "commit", "-q", "-m", "p2")
	}
	if got, err := seal.Record(s.w, s.w.Root+"/"+record.OutputName, mergeAdvOutProgram, seal.Sha([]byte(wrote)), s.passAt(2)); err != nil || got.Status != seal.RecordAppended {
		t.Fatalf("row: %+v %v", got, err)
	}
	s.put(s.passAt(2), disk)
	return s
}

// A pass whose bytes are not the ones the merge wrote is read the same way whether or not the ledger holds a
// value that is no object beside its row.
func TestConvStateLedgerUnreadChanged(t *testing.T) {
	basetest.Beside(t)
	block := func(crit, major string, more ...string) string {
		return string(convCoreBlock(append([]string{"verdict: " + convVerdictNotMet, "findings_critical: " + crit, "findings_major: " + major,
			"artifact_sha: " + convSceneSha("b"), "invoked_at: 2026-05-01T02:00:00Z", "shard_tool_use_ids: 01=toolu_x"}, more...)...))
	}
	const two, five = "## Findings\n### F-1 CRITICAL\n### F-2 CRITICAL\n", "## Findings\n### F-1 MAJOR\n### F-2 MAJOR\n### F-3 MAJOR\n### F-4 MAJOR\n### F-5 MAJOR\n"
	added := block("2", "0", "findings_critical_prior_scope: 0")
	hidden := block("1", "0") + two
	for _, c := range []struct {
		name, wrote, disk string
		keep              bool
		line, want        string
	}{
		{"added scope", added, added, false, "", ConvStateContinue},
		{"added scope, the same bytes", added, added, false, "5", ConvStateContinue},
		{"added scope, other bytes", added, added + "more\n", false, "5", ConvStateDivergent},
		{"added scope, other bytes, two objects on a line", added, added + "more\n", false, "{} {}", ConvStateDivergent},
		{"added scope, other bytes, a sound ledger", added, added + "more\n", false, "", ConvStateDivergent},
		{"added scope, other bytes, a cut line", added, added + "more\n", false, `{"ts":`, ConvStateDivergent},
		{"added scope, the same bytes, a cut line", added, added, false, `{"ts":`, ConvStateContinue},
		{"more headed than counted, other bytes, a number the reader refuses", hidden, hidden + "more\n", false, `{"n":.5}`, ConvStateDivergent},
		{"counted higher in history, a number the reader refuses", block("2", "0"), block("1", "0"), true, `{"n":.5}`, ConvStateDivergent},
		{"added scope, other bytes, a number the reader refuses", added, added + "more\n", false, `{"n":.5}`, ConvStateDivergent},
		{"more headed than counted", hidden, hidden, false, "", ConvStateContinue},
		{"more headed than counted, the same bytes", hidden, hidden, false, "5", ConvStateContinue},
		{"more headed than counted, other bytes", hidden, hidden + "more\n", false, "5", ConvStateDivergent},
		{"counted higher in history", block("2", "0"), block("1", "0"), true, "5", ConvStateDivergent},
		{"counted higher, history without it", block("2", "0"), block("1", "0"), false, "5", ConvStateContinue},
	} {
		s := convChangedScene(t, c.wrote, c.disk, c.keep)
		if c.line != "" {
			s.spoil(c.line)
		}
		r := s.want(c.name, c.want)
		if u := strings.Contains(r.Values[ConvValueUnjudged], "ATTESTATION\t"+convWhyUnreadable); u != (c.line != "") {
			t.Errorf("%s: unjudged %q", c.name, r.Values[ConvValueUnjudged])
		}
	}

	// A part above the whole is seen under every ledger: bytes the same or other, a cut line or a refused number.
	over := block("1", "0", "findings_critical_prior_scope: 5")
	for _, disk := range []string{over, over + "more\n"} {
		for _, line := range []string{"", `{"ts":`, `{"n":.5}`, "5"} {
			s := convChangedScene(t, over, disk, false)
			if line != "" {
				s.spoil(line)
			}
			want := ConvStateDivergent
			if disk != over && line == "" {
				want = ConvStateContinue // the declared number of a pass with other bytes is not read at all
			}
			s.want("a part above the whole, "+map[bool]string{false: "the same bytes", true: "other bytes"}[disk != over]+", line "+line, want)
		}
	}

	// A line that cannot be read and names a pass is a ledger that cannot be read for it: no verb answers.
	for line, refused := range map[string]bool{
		`{"n":.5,"path":"s7/x-adversarial-p2.md"}`:   true,
		`{"n":.5,"path":"s7\/x-adversarial-p2.md"}`:  true,
		`{"n":.5,"path":"x-adversarial-p2.md"}`:      true,
		`{"n":.5,"path":"s7/x\u002dadversarial"}`:    true,
		`{"kind":"x","path":"s7/x-adversarial-p2.md`: true,
		`{"n":.5,"path":"s7/xx-adversarial-p2.md"}`:  false,
		`{"n":.5,"path":"s7/x-adversarial-p20.md"}`:  false,
		`{"n":.5,"path":"s7/x-adversarial-p2.mdx"}`:  true,
	} {
		s := convChangedScene(t, added, added, false)
		s.spoil(line)
		state, gate, kinds := s.state(), Converge(s.w, s.args()), ConvergeKinds(s.w, s.args())
		if (state.Exit == 2) != refused || (gate.Exit == 2) != refused || kinds.Exit != 0 || strings.Contains(kinds.Values[ConvValueKinds], "RUNNABLE") != !refused {
			t.Errorf("%s: state %d gate %d kinds %q", line, state.Exit, gate.Exit, kinds.Values[ConvValueKinds])
		}
	}

	// A line that cannot be read above the pass's row hides no row below it.
	for name, wrote := range map[string]string{"added scope": added, "more headed than counted": hidden} {
		s := convChangedScene(t, wrote, wrote+"more\n", false)
		data, err := os.ReadFile(s.ledger())
		if err != nil {
			t.Fatal(err)
		}
		s.put(s.ledger(), "{\"n\":.5}\n"+string(data))
		s.want(name+", other bytes, the refused line first", ConvStateDivergent)
	}

	// MAJORs: the discount goes, and the count is the body's when that is larger.
	less := block("1", "4", "findings_major_underived: 3") + five
	for _, c := range []struct{ disk, major, blocking string }{{less, "4", "4"}, {less + "more\n", "5", "5"}} {
		s := convChangedScene(t, less, c.disk, false)
		s.spoil("5")
		if p := s.gate().passes[1]; p.Major != c.major || p.Blocking != c.blocking || p.Underived != "0" || p.Prov {
			t.Errorf("MAJORs: %+v", p)
		}
	}
	// Reached through a link, by a relative path.
	s := convChangedScene(t, added, added+"more\n", false)
	s.spoil("5")
	if err := os.Symlink("s7", s.w.Root+"/"+record.OutputName+"/planning-artifacts/in"); err != nil {
		t.Fatal(err)
	}
	for _, prefix := range []string{s.dir, s.w.Root + "/" + record.OutputName + "/planning-artifacts/in", record.OutputName + "/planning-artifacts/in"} {
		if r := ConvergeState(s.w, []string{"--series", prefix + "/x-adversarial-p"}); r.Values[ConvValueState] != ConvStateDivergent {
			t.Errorf("%s: %+v", prefix, r)
		}
	}
}

// A record is refused like a pass when its directory is named through a `..` after a link and a directory also
// stands at the path read as text; the nearest misses name one directory.
func TestConvParentStep(t *testing.T) {
	s := convLinkedScene(t, 0)
	root := s.w.Root
	s.put(root+"/proj/s1/keep", "")
	s.put(root+"/real/s1/keep", "")
	for _, c := range []struct {
		name, file string
		refused    bool
	}{
		{"after a link, two directories", root + "/proj/out/../s1/x-resolution-p1.md", true},
		{"after a link, no directory as spelled", root + "/proj/out/../none/x-resolution-p1.md", false},
		{"over no link", root + "/real/in/../s1/x-resolution-p1.md", false},
		{"a link and no parent step", root + "/proj/out/s1/x-resolution-p1.md", false},
	} {
		if err := convParentStep(s.w, c.file); (err != nil) != c.refused {
			t.Errorf("%s: %v, want refused %v", c.name, err, c.refused)
		}
		r := &convRun{w: s.w}
		if _, err := r.convRecordProject(c.file); (err != nil) != c.refused {
			t.Errorf("%s, the record's project: %v, want refused %v", c.name, err, c.refused)
		}
	}
}

// A hook stops a dispatch when either reading of a series named through `..` after a link stops it: the cap's
// rulebook above the path as spelled only, above the directory opened only, and above neither.
func TestConvHookState(t *testing.T) {
	basetest.Beside(t)
	const token = "rule: " + ConvEraToken + " caps.\n"
	scene := func(books ...string) *convScene {
		var s *convScene
		if len(books) > 0 {
			s = convLinkedSceneToChange(t, basetest.OnlyThisTest, 0)
		} else {
			s = convLinkedScene(t, 0)
		}
		s.dir = s.w.Root + "/real/s1"
		for n := 1; n <= 3; n++ {
			s.pass(n, convVerdictNotMet, 1, 0, "a")
		}
		s.put(s.w.Root+"/proj/s1/keep", "")
		for _, below := range books {
			at := s.w.Root + below + "/" + convEraRulebook
			s.put(at, token)
			convTestGit(t, s.w, s.w.Root, "2026-05-01T00:30:00Z", "add", "-f", at)
		}
		if len(books) > 0 {
			convTestGit(t, s.w, s.w.Root, "2026-05-01T00:30:00Z", "-c", "maintenance.auto=false", "-c", "gc.auto=0", "commit", "-q", "-m", "x")
		}
		s.dir = s.w.Root + "/proj/out/../s1"
		return s
	}
	for _, c := range []struct {
		name  string
		books []string
		exit  int
		state string
	}{
		{"above the path as spelled only", []string{"/proj"}, 1, ConvStateCapped},
		{"above the directory opened only", []string{"/real"}, 1, ConvStateCapped},
		{"above both", []string{"/proj", "/real"}, 1, ConvStateCapped},
		{"above neither", nil, 0, ConvStateContinue},
	} {
		s := scene(c.books...)
		if r := ConvergeState(s.w, s.args()); r.Exit != 2 || r.Values[ConvValueState] != "" {
			t.Errorf("%s, the verb: %+v", c.name, r)
		}
		if r := ConvHookState(s.w, s.args()); r.Exit != c.exit || r.Values[ConvValueState] != c.state {
			t.Errorf("%s, the hook's answer: exit %d state %q, want %d %q", c.name, r.Exit, r.Values[ConvValueState], c.exit, c.state)
		}
		// The rule stops first at a ceiling that is no number: both readings are judged all the same, for a stop alone.
		s.c.SetEnv("AI_DLC_RESOLUTION_CEILING", "abc")
		if r := ConvHookState(s.w, s.args()); c.exit == 1 && (r.Exit != 1 || r.Values[ConvValueState] != c.state) || c.exit == 0 && r.Exit != 2 {
			t.Errorf("%s, no ceiling: exit %d state %q", c.name, r.Exit, r.Values[ConvValueState])
		}
		s.c.SetEnv("AI_DLC_RESOLUTION_CEILING", "")
		// The nearest miss: the same series named with no parent step has one reading, and the hook's answer
		// is the verb's.
		s.dir = s.w.Root + "/real/s1"
		verb, hook := ConvergeState(s.w, s.args()), ConvHookState(s.w, s.args())
		if verb.Exit == 2 || hook.Exit != verb.Exit || hook.Values[ConvValueState] != verb.Values[ConvValueState] {
			t.Errorf("%s, one reading: verb %+v hook %+v", c.name, verb, hook)
		}
	}
}

func TestConvHookEither(t *testing.T) {
	say := func(exit int, state string) base.Result {
		return base.Result{Exit: exit, Values: map[string]string{ConvValueState: state}}
	}
	stop, go1, fault, lost := say(1, ConvStateCapped), say(0, ConvStateContinue), say(2, ""), say(1, "")
	for _, c := range []struct {
		name         string
		text, opened base.Result
		exit         int
		state        string
	}{
		{"a stop as spelled", stop, go1, 1, ConvStateCapped},
		{"a stop as opened", go1, stop, 1, ConvStateCapped},
		{"a stop beside a fault", fault, stop, 1, ConvStateCapped},
		{"a fault as spelled", fault, go1, 2, ""},
		{"a fault as opened", go1, fault, 2, ""},
		{"unadjudicable as opened", go1, lost, 1, ""},
		{"a fault as spelled beside no state", fault, lost, 2, ""},
		{"both permit", go1, go1, 0, ConvStateContinue},
	} {
		if r := convHookEither(c.text, c.opened); r.Exit != c.exit || r.Values[ConvValueState] != c.state {
			t.Errorf("%s: exit %d state %q, want %d %q", c.name, r.Exit, r.Values[ConvValueState], c.exit, c.state)
		}
	}
}

// A record's project under each reading of a directory named through `..` after a link.
func TestConvRecordProjectReadings(t *testing.T) {
	basetest.Beside(t)
	s := convLinkedScene(t, 0)
	root := s.w.Root
	s.put(root+"/proj/s1/keep", "")
	s.put(root+"/real/s1/keep", "")
	s.put(root+"/proj/"+record.OutputName+"/keep", "")
	s.put(root+"/real/"+record.OutputName+"/keep", "")
	rec := root + "/proj/out/../s1/x-resolution-p1.md"
	for _, c := range []struct {
		reading convReading
		home    string
		refused bool
	}{
		{convReadOne, "", true},
		{convReadText, root + "/proj", false},
		{convReadOpened, root + "/real", false},
	} {
		r := &convRun{w: s.w, reading: c.reading}
		home, err := r.convRecordProject(rec)
		if (err != nil) != c.refused || r.two != c.refused || !strings.HasSuffix(home, strings.TrimPrefix(c.home, root)) || (c.home == "") != (home == "") {
			t.Errorf("reading %d: home %q err %v two %v, want %q refused %v", c.reading, home, err, r.two, c.home, c.refused)
		}
	}
}

// A pass that declares its record through `..` after a link, where the path as spelled is another directory:
// the verb refuses, and the hook's answer is taken under both readings.
func TestConvHookStateDeclaredRecord(t *testing.T) {
	basetest.Beside(t)
	s := convLinkedScene(t, 0)
	root := s.w.Root
	s.put(root+"/proj/s1/keep", "")
	s.dir = root + "/main"
	rec := root + "/proj/out/../s1/x-resolution-p2.md"
	s.pass(1, "EXIT_CONDITION_NOT_MET", 1, 0, "a")
	s.pass(2, "DIVERGENT_HARD_BLOCK", 2, 0, "b")
	s.pass(3, "EXIT_CONDITION_NOT_MET", 1, 0, "c", "resolves_divergence: "+rec)
	s.put(root+"/real/s1/x-resolution-p2.md", convSceneRecord("CHANGE_APPROACH", 2, "b", "c", "operator_authorization:", "timed_decision: DP-7-2"))
	s.says(convSceneTyped("2026-05-01T02:00:00Z", "carry on"))
	res, two := convStateRead(s.w, s.args(), convReadOne)
	if res.Exit != 2 || !two {
		t.Fatalf("the verb: two %v, %+v\n%s", two, res, s.c.Stderr())
	}
	if r := ConvHookState(s.w, s.args()); r.Exit == 2 {
		t.Errorf("the hook's answer: %+v", r)
	}
	// The nearest miss: the same record declared by the path it is opened at.
	s.pass(3, "EXIT_CONDITION_NOT_MET", 1, 0, "c", "resolves_divergence: "+root+"/real/s1/x-resolution-p2.md")
	if res, two := convStateRead(s.w, s.args(), convReadOne); res.Exit == 2 || two {
		t.Errorf("one reading: two %v, %+v", two, res)
	}
}

// A declared record that rests on the operator's words is refused by the verb too when its path has two
// readings; the hook's answer is taken under both.
func TestConvDeclaredRecordParentStep(t *testing.T) {
	basetest.Beside(t)
	s := convLinkedScene(t, 0)
	root := s.w.Root
	s.put(root+"/proj/s1/keep", "")
	s.dir = root + "/main"
	s.approves(2)
	s.pass(1, "EXIT_CONDITION_NOT_MET", 1, 0, "a")
	s.pass(2, "DIVERGENT_HARD_BLOCK", 2, 0, "b")
	s.pass(3, "EXIT_CONDITION_NOT_MET", 1, 0, "c", "resolves_divergence: "+root+"/proj/out/../s1/x-resolution-p2.md")
	s.put(root+"/real/s1/x-resolution-p2.md", convSceneRecord("CUT_SCOPE", 2, "b", "c"))
	if res, two := convStateRead(s.w, s.args(), convReadOne); res.Exit != 2 || !two {
		t.Errorf("the verb: two %v, %+v", two, res)
	}
	if r := ConvHookState(s.w, s.args()); r.Exit != 0 || r.Values[ConvValueState] != ConvStateContinue {
		t.Errorf("the hook's answer: %+v", r)
	}
	// The nearest miss: the same record declared by the path it is opened at.
	s.pass(3, "EXIT_CONDITION_NOT_MET", 1, 0, "c", "resolves_divergence: "+root+"/real/s1/x-resolution-p2.md")
	if res, two := convStateRead(s.w, s.args(), convReadOne); res.Exit != 0 || two || res.Values[ConvValueState] != ConvStateContinue {
		t.Errorf("one reading: two %v, %+v", two, res)
	}
}

// The path as spelled is walked alone when a directory stands there: an output directory above the directory
// opened only is no project of the spelled reading.
func TestConvRecordProjectSpelledOnly(t *testing.T) {
	basetest.Beside(t)
	s := convLinkedScene(t, 0)
	root := s.w.Root
	s.put(root+"/proj/s1/keep", "")
	s.put(root+"/real/s1/keep", "")
	s.put(root+"/real/"+record.OutputName+"/keep", "")
	for rec, readings := range map[string]map[convReading]string{
		root + "/proj/out/../s1/x-resolution-p1.md": {convReadText: "", convReadOpened: "/real"},
		root + "/proj/out/s1/x-resolution-p1.md":    {convReadOne: "", convReadOpened: "/real"},
		root + "/real/s1/x-resolution-p1.md":        {convReadOne: "/real", convReadText: "/real"},
	} {
		for reading, want := range readings {
			r := &convRun{w: s.w, reading: reading}
			if home, err := r.convRecordProject(rec); err != nil || (want == "") != (home == "") || !strings.HasSuffix(home, want) {
				t.Errorf("%s, reading %d: %q %v, want %q", rec, reading, home, err, want)
			}
		}
	}
}

// convSameTestFS answers that any two names are one file.
type convSameTestFS struct{ base.FS }

func (convSameTestFS) SameFile(a, b string) (bool, error) { return true, nil }

// Two spellings of one directory are one reading, whatever their text.
func TestConvParentStepOneDirectory(t *testing.T) {
	basetest.Beside(t)
	s := convLinkedScene(t, 0)
	s.put(s.w.Root+"/proj/s1/keep", "")
	file := s.w.Root + "/proj/out/../s1/x-resolution-p1.md"
	if convParentStep(s.w, file) == nil {
		t.Fatalf("two directories were not refused")
	}
	w := s.w
	w.FS = convSameTestFS{s.w.FS}
	if err := convParentStep(w, file); err != nil {
		t.Errorf("one directory under two spellings: %v", err)
	}
}

// convLstatTestFS cannot look at one name; every other name is looked at as it is.
type convLstatTestFS struct {
	base.FS
	shut string
}

func (f convLstatTestFS) Lstat(p string) (base.Info, error) {
	if p == f.shut {
		return base.Info{}, os.ErrInvalid
	}
	return f.FS.Lstat(p)
}

// A rulebook whose directory cannot be resolved is never answered as holding no rule, whatever it holds.
func TestConvStateRulebookUnresolved(t *testing.T) {
	basetest.Beside(t)
	const token, none = "rule: " + ConvEraToken + " caps.\n", "no such rule\n"
	for _, text := range []string{token, none} {
		var s *convScene
		if text == token {
			s = convSceneRuled(t) // holds that rulebook, committed at 2026-05-01T00:30:00Z
		} else {
			s = convSceneNewToChange(t, basetest.OnlyThisTest)
			at := s.w.Root + "/" + convEraRulebook
			s.put(at, text)
			convTestGit(t, s.w, s.w.Root, "2026-05-01T00:30:00Z", "add", "-f", at)
			convTestGit(t, s.w, s.w.Root, "2026-05-01T00:30:00Z", "-c", "maintenance.auto=false", "-c", "gc.auto=0", "commit", "-q", "-m", "x")
		}
		for n := 1; n <= 3; n++ {
			s.pass(n, convVerdictNotMet, 1, 0, "a")
		}
		open := map[bool]string{true: "CAPPED", false: "CONTINUE"}[text == token]
		s.want("resolved", open)
		w := s.w
		w.FS = convLstatTestFS{s.w.FS, s.w.Root}
		for _, v := range convJoinedVerbs {
			r := v.Run(w, s.args())
			switch kinds := r.Values[ConvValueKinds]; {
			case v.Name == ConvergeKindsVerb:
				if r.Exit != 0 || strings.Contains(kinds, "RUNNABLE") || !strings.Contains(kinds, "REFUSED") {
					t.Errorf("%s, unresolved: %+v", v.Name, r)
				}
			case r.Exit != 2 || r.Values[ConvValueOutcome] != ConvOutcomeCouldNotRun || r.Values[ConvValueState] != "":
				t.Errorf("%s, unresolved: %+v", v.Name, r)
			}
		}
		if r := ConvHookState(w, s.args()); r.Exit != 2 || r.Values[ConvValueState] != "" {
			t.Errorf("the hooks, unresolved: %+v", r)
		}
	}
}

// Only a name that is not there, or a link that leads nowhere, is no rulebook: one that cannot be looked at stops
// the verbs.
func TestConvStateRulebookUnseen(t *testing.T) {
	basetest.Beside(t)
	s := convSceneNew(t)
	for n := 1; n <= 3; n++ {
		s.pass(n, convVerdictNotMet, 1, 0, "a")
	}
	top := s.w.Root + "/" + strings.SplitN(convEraRulebook, "/", 2)[0]
	if err := os.RemoveAll(top); err != nil {
		t.Fatal(err)
	}
	s.want("no such name", "CONTINUE")
	s.put(top, "a file, not a directory")
	s.want("a file where the directory would be", "CONTINUE")
	os.Remove(top)
	if err := os.Symlink(top, top); err != nil {
		t.Fatal(err)
	}
	s.want("a link that leads to itself", "CONTINUE")
	if err := errors.Join(os.Remove(top), os.Mkdir(top, 0)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(top, 0o755) })
	if r := s.state(); r.Exit != 2 || r.Values[ConvValueState] != "" {
		t.Errorf("a name that cannot be looked at: %+v", r)
	}
	if r := ConvHookState(s.w, s.args()); r.Exit != 2 || r.Values[ConvValueState] != "" {
		t.Errorf("the hooks, a name that cannot be looked at: %+v", r)
	}
}

// A git that did not answer is no answer about when the rule came, and the gate does not run: only a project outside
// a work tree, a history cut short and a history without the rule's commit are. The state verb takes a git that
// cannot say there is a repository as none, where the rule binds.
func TestConvStateRulebookGit(t *testing.T) {
	basetest.Beside(t)
	s := convSceneRuled(t)
	for n := 1; n <= 3; n++ {
		s.pass(n, convVerdictNotMet, 1, 0, "a")
	}
	s.want("git answers", "CAPPED")
	has := func(c base.Cmd, word string) bool {
		for _, a := range c.Argv {
			if a == word {
				return true
			}
		}
		return false
	}
	for _, c := range []struct {
		name, word string
		out        base.Out
		want       string // the state; "" for exit 2
		gate       bool   // the gate runs
	}{
		{"git cannot be started", "git", base.Out{Err: os.ErrNotExist}, ConvStateCapped, false},
		{"git fails over the repository", "--is-inside-work-tree", base.Out{Exit: 128}, ConvStateCapped, false},
		{"no work tree", "--is-inside-work-tree", base.Out{Stdout: []byte("false\n")}, "CAPPED", true},
		{"the cut of the history cannot be asked", "--is-shallow-repository", base.Out{Exit: 128}, "", false},
		{"a history cut short", "--is-shallow-repository", base.Out{Stdout: []byte("true\n")}, "CONTINUE", true},
		{"the history cannot be read", "-S" + ConvEraToken, base.Out{Exit: 128}, "", false},
		{"the history cannot be started", "-S" + ConvEraToken, base.Out{Err: os.ErrPermission}, "", false},
		{"a history without the rule's commit", "-S" + ConvEraToken, base.Out{}, "CONTINUE", true},
	} {
		w := s.w
		w.Run = func(cmd base.Cmd) base.Out {
			if has(cmd, c.word) {
				return c.out
			}
			return s.w.Run(cmd)
		}
		for name, r := range map[string]base.Result{"state": ConvergeState(w, s.args()), "hooks": ConvHookState(w, s.args())} {
			if c.want == "" && (r.Exit != 2 || r.Values[ConvValueOutcome] != ConvOutcomeCouldNotRun || r.Values[ConvValueState] != "") {
				t.Errorf("%s, %s: %+v", c.name, name, r)
			}
			if c.want != "" && r.Values[ConvValueState] != c.want {
				t.Errorf("%s, %s: state %q, want %s", c.name, name, r.Values[ConvValueState], c.want)
			}
		}
		if r := Converge(w, s.args()); (r.Exit == 2) == c.gate {
			t.Errorf("%s, the gate: exit %d", c.name, r.Exit)
		}
	}
}

// A series so deep that the rulebook's name beside it is longer than the system takes: what is there cannot be
// told, so the gate does not run, and the state verb names the stop by the rulebook above it.
func TestConvStateRulebookLongPath(t *testing.T) {
	basetest.Beside(t)
	s := convSceneRuled(t)
	for len(s.dir) < 985 {
		n := 985 - len(s.dir) - 1
		if n > 200 {
			n = 200
		}
		s.dir += "/" + strings.Repeat("d", n)
	}
	for n := 1; n <= 3; n++ {
		s.pass(n, convVerdictNotMet, 1, 0, "a")
	}
	if _, err := os.Stat(s.dir + "/" + convEraRulebook); err == nil || os.IsNotExist(err) {
		t.Skipf("this system takes a name of that length: %v", err)
	}
	if r, g := s.state(), s.full(); g.Exit != 2 || r.Values[ConvValueState] != ConvStateCapped || !strings.Contains(r.Values[ConvValueUnjudged], "READ") {
		t.Errorf("the rulebook beside a deep series: %+v %+v", r, g)
	}
}

// A branch with no commit yet has no history, which is an answer; a history that dates the rule only when it is
// read again leaves the gate none, and the state verb, which then judges once more, the stop.
func TestConvStateRulebookGitHistory(t *testing.T) {
	basetest.Beside(t)
	s := convSceneRuledToChange(t, basetest.BetweenRuns)
	for n := 1; n <= 3; n++ {
		s.pass(n, convVerdictNotMet, 1, 0, "a")
	}
	s.want("git answers", "CAPPED")
	w, asked := s.w, 0
	w.Run = func(cmd base.Cmd) base.Out {
		for _, a := range cmd.Argv {
			if a == "-S"+ConvEraToken {
				if asked++; asked == 1 {
					return base.Out{Exit: 128}
				}
			}
		}
		return s.w.Run(cmd)
	}
	if r := Converge(w, s.args()); r.Exit != 2 || asked != 1 {
		t.Errorf("a history read that fails once, the gate: %+v", r)
	}
	asked = 0
	if r := ConvergeState(w, s.args()); r.Values[ConvValueState] != ConvStateCapped || !strings.Contains(r.Values[ConvValueUnjudged], "READ") {
		t.Errorf("a history read that fails once: %+v", r)
	}
	convTestGit(t, s.w, s.w.Root, "", "checkout", "-q", "--orphan", "bare")
	s.want("a branch with no commit yet", "CONTINUE")
	if r := ConvHookState(s.w, s.args()); r.Values[ConvValueState] != "CONTINUE" {
		t.Errorf("the hooks, a branch with no commit yet: %+v", r)
	}
}

// The gate says why it refuses the record of the last pass, one that cites words nobody said included. A record beside
// it that resolves another pass says nothing there.
func TestConvStateRefusedRecordSaysWhy(t *testing.T) {
	basetest.Beside(t)
	s := convSceneNew(t)
	s.pass(1, convVerdictNotMet, 1, 0, "a")
	s.pass(2, convVerdictDivergent, 2, 0, "b")
	s.says(convSceneTyped("2026-05-01T02:30:10Z", "the export path is gone"))
	unsaid := "operator_authorization: 2026-05-01T02:30:00Z | \"words that nobody ever typed here\""
	s.rec("CHANGE_APPROACH", 1, "a", "b", unsaid)
	before := len(s.c.Stderr())
	s.want("a record of another pass alone", "DIVERGENT")
	if e := s.c.Stderr()[before:]; strings.Contains(e, "NOTE (RESOLUTION): ") {
		t.Errorf("a record of another pass is said: %s", e)
	}
	s.rec("CHANGE_APPROACH", 2, "b", "c", unsaid)
	before = len(s.c.Stderr())
	s.want("an unsaid quote for the last pass", "DIVERGENT")
	if e := s.c.Stderr()[before:]; strings.Count(e, "NOTE (RESOLUTION): ") != 1 || !strings.Contains(e, "NOTE (RESOLUTION): "+s.recAt(2)+": it quotes \"words that nobody ever typed here\", which no operator message") {
		t.Errorf("the reason: %s", e)
	}
}
