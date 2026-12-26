package round

import (
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

func (s *convScene) full() base.Result { return Converge(s.w, s.args()) }

func TestConvGateConvergedSeriesPasses(t *testing.T) {
	basetest.Beside(t)
	s := convSceneNew(t)
	s.pass(1, convVerdictMet, 0, 0, "")
	before := s.tree()
	r := s.full()
	if r.Exit != 0 || len(r.Findings) != 0 {
		t.Fatalf("exit %d findings %s, want a pass\n%s\n%s", r.Exit, convSceneArms(r.Findings), s.c.Stdout(), s.c.Stderr())
	}
	if !strings.Contains(s.c.Stdout(), "PASS: the cycle converged") {
		t.Errorf("the pass is not said:\n%s", s.c.Stdout())
	}
	if r.Values[ConvValuePass] != s.passAt(1) || r.Values[ConvValueUnbounded] != "0" || r.Values[ConvValueOutcome] != "" {
		t.Errorf("values %v", r.Values)
	}
	if s.tree() != before {
		t.Error("the gate's verb changed the tree")
	}
}

// The last pass not met is the gate's refusal and never the state verb's: a running cycle stands there.
func TestConvGateTerminalIsTheGatesAlone(t *testing.T) {
	basetest.Beside(t)
	s := convSceneNew(t)
	s.pass(1, convVerdictNotMet, 1, 0, "")
	before := s.tree()
	s.want("running cycle", ConvStateContinue)
	r := s.full()
	if r.Exit != 1 || !strings.Contains(" "+convSceneArms(r.Findings)+" ", " d ") {
		t.Fatalf("exit %d findings %q, want exit 1 with the terminal arm\n%s", r.Exit, convSceneArms(r.Findings), s.c.Stdout())
	}
	if !strings.Contains(s.c.Stdout(), "FAIL: ") {
		t.Errorf("the failure is not said:\n%s", s.c.Stdout())
	}
	if s.tree() != before {
		t.Error("a verb changed the tree")
	}
	// The nearest miss: the same pass met.
	s.pass(1, convVerdictMet, 0, 0, "")
	if r := s.full(); r.Exit != 0 {
		t.Errorf("met: exit %d findings %q", r.Exit, convSceneArms(r.Findings))
	}
}

func TestConvGateNoSeries(t *testing.T) {
	s := convSceneNew(t)
	r := s.full()
	if r.Exit != 1 || r.Values[ConvValueOutcome] != ConvOutcomeNoSeries || len(r.Findings) != 1 {
		t.Errorf("exit %d values %v findings %d, want exit 1 and no series", r.Exit, r.Values, len(r.Findings))
	}
	if st := s.state(); st.Exit != 0 || st.Status != "SKIP" || st.Reason != "empty" {
		t.Errorf("state verb: %+v, want a skip", st)
	}
}

// A series nothing can be said about fails at the gate with the outcome named, after every arm was asked.
func TestConvGateUnadjudicable(t *testing.T) {
	basetest.Beside(t)
	s := convSceneNew(t)
	s.put(s.passAt(1), string(convCoreBlock("findings_critical: 0", "findings_major: 0", "invoked_at: 2026-05-01T01:00:00Z")))
	r := s.full()
	if r.Exit != 1 || r.Values[ConvValueOutcome] != ConvOutcomeUnadjudicable || r.Values[ConvValueState] != "" {
		t.Errorf("exit %d values %v, want exit 1, unadjudicable, no state", r.Exit, r.Values)
	}
	if !strings.Contains(" "+convSceneArms(r.Findings)+" ", " d ") {
		t.Errorf("findings %q: the terminal arm was not asked", convSceneArms(r.Findings))
	}
}

// Every arm only the gate asks is asked once, and none of them by another verb's path.
func TestConvGateArmsAreElevenAndWired(t *testing.T) {
	basetest.Beside(t)
	s := convSceneNew(t)
	s.pass(1, convVerdictMet, 0, 0, "")
	r := s.gate()
	if n := len(r.convGateArms()); n != 11 {
		t.Fatalf("%d gate arms, want 11", n)
	}
	r.convWire()
	if r.h.stamp == nil || r.j2.stamp == nil || r.elic.stamp == nil {
		t.Fatal("an arm has no reader of the install history")
	}
	// No project carries an installed version above this series: every reader answers that, with no stamp.
	for name, read := range map[string]func(string) (string, string){"h": r.h.stamp, "j2": r.j2.stamp, "l": r.elic.stamp} {
		if stamp, state := read("0.1.0"); stamp != "" || state != convElicStampNoHistory {
			t.Errorf("%s: stamp %q state %q, want none and %q", name, stamp, state, convElicStampNoHistory)
		}
	}
}

// An arm that could not run ends the gate's verdict there: Exit 2 with the outcome named, no later arm asked,
// no terminal finding. The nearest miss: every arm answers, and the terminal arm speaks.
func TestConvGateArmThatCouldNotRun(t *testing.T) {
	s := convSceneNew(t)
	s.pass(1, convVerdictNotMet, 1, 0, "")
	asked := 0
	quiet := func() *base.Result { asked++; return nil }
	broken := func() *base.Result { asked++; return &base.Result{Exit: 2} }
	r := s.gate()
	got := r.convGateRun([]func() *base.Result{quiet, broken, quiet})
	if got.Exit != 2 || got.Values[ConvValueOutcome] != ConvOutcomeCouldNotRun || len(got.Findings) != 0 || asked != 2 {
		t.Errorf("exit %d values %v findings %d asked %d, want exit 2, could-not-run, none, 2", got.Exit, got.Values, len(got.Findings), asked)
	}
	asked = 0
	r = s.gate()
	got = r.convGateRun([]func() *base.Result{quiet, quiet, quiet})
	if got.Exit != 1 || got.Values[ConvValueOutcome] != "" || asked != 3 || !strings.Contains(" "+convSceneArms(got.Findings)+" ", " d ") {
		t.Errorf("exit %d values %v asked %d findings %q, want exit 1, no outcome, 3, the terminal arm", got.Exit, got.Values, asked, convSceneArms(got.Findings))
	}
}
