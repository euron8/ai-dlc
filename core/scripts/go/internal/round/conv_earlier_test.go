package round

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
	"ai-dlc/internal/steer"
)

// A stop that a later pass ran past without a standing record stops the series though the last pass has a valid record of its
// own, and the answer names the first such pass. A record the pass after it declares, on the operator's words, lifts it.
func TestConvStateEarlier(t *testing.T) {
	basetest.Beside(t)
	const declares = "resolves_divergence: x-resolution-p"
	for _, c := range []struct {
		name, state string
		at, last    int
		build       func(s *convScene, more ...string) // the series, with more in the pass after the stop
	}{
		{"a hard block", ConvStateDivergent, 2, 3, func(s *convScene, more ...string) {
			s.pass(1, convVerdictNotMet, 1, 0, "a")
			s.pass(2, convVerdictDivergent, 2, 0, "b")
			s.pass(3, convVerdictDivergent, 3, 0, "c", more...)
		}},
		{"a rise", ConvStateDivergent, 2, 3, func(s *convScene, more ...string) {
			s.pass(1, convVerdictNotMet, 1, 0, "a")
			s.pass(2, convVerdictNotMet, 2, 0, "b")
			s.pass(3, convVerdictDivergent, 3, 0, "c", more...)
		}},
		{"a cap", ConvStateCapped, 3, 4, func(s *convScene, more ...string) {
			s.pass(1, convVerdictNotMet, 0, 9, "a")
			s.pass(2, convVerdictNotMet, 0, 8, "b")
			s.pass(3, convVerdictNotMet, 0, 7, "c")
			s.pass(4, convVerdictNotMet, 0, 6, "d", more...)
		}},
	} {
		s := convSceneRuled(t)
		sha := func(n int) string { return string(rune('a' + n - 1)) }
		stands := func(name, state, earlier string) {
			t.Helper()
			said := len(s.c.Stdout())
			r := s.want(c.name+", "+name, state)
			after := ""
			if earlier != "" {
				after = s.passAt(c.at + 1)
			}
			if r.Values[ConvValueEarlier] != earlier || r.Values[ConvValueAfter] != after || r.Values[ConvValuePass] != s.passAt(c.last) || s.c.Stdout()[said:] != state+"\t"+s.passAt(c.last)+"\n" {
				t.Errorf("%s, %s: earlier %q, want %q: %q", c.name, name, r.Values[ConvValueEarlier], earlier, s.c.Stdout()[said:])
			}
		}
		c.build(s)
		s.approves(c.at, c.last)
		stands("neither resolved", c.state, s.passAt(c.at))
		s.rec("CUT_SCOPE", c.last, sha(c.last), "e")
		stands("the last resolved", c.state, s.passAt(c.at))
		s.rec("CHANGE_APPROACH", c.last, sha(c.last), "e", "artifact_sha_after: PENDING soon")
		stands("the last record not filled in", c.state, s.passAt(c.at))
		s.rec("CHANGE_APPROACH", c.at, sha(c.at), sha(c.at+1))
		s.rec("CUT_SCOPE", c.last, sha(c.last), "e")
		stands("its record written and not declared", c.state, s.passAt(c.at))
		c.build(s, declares+convItoa(c.at)+".md")
		stands("its record declared", ConvStateResolved, "")
		s.rec("CHANGE_APPROACH", c.last, sha(c.last), "e")
		stands("released twice, the last by a kind no bytes can check", ConvStateCeiling, "")
		if err := os.Remove(s.recAt(c.last)); err != nil {
			t.Fatal(err)
		}
		stands("the last alone unresolved", c.state, "")
	}

	// Of two stops the first in the series is named, whichever arm finds it.
	s := convSceneNew(t)
	s.pass(1, convVerdictNotMet, 1, 0, "a")
	s.pass(2, convVerdictNotMet, 2, 0, "b")
	s.pass(3, convVerdictDivergent, 3, 0, "c")
	s.pass(4, convVerdictNotMet, 1, 0, "d")
	if r := s.want("a rise, then a hard block", ConvStateDivergent); r.Values[ConvValueEarlier] != s.passAt(2) {
		t.Errorf("a rise, then a hard block: %q", r.Values[ConvValueEarlier])
	}
}

// No new timed decision releases a stop once a later pass has run; one that had proceeded before that pass still does.
func TestConvStateEarlierTimer(t *testing.T) {
	basetest.Beside(t)
	for at, state := range map[string]string{"02:10": ConvStateDivergent, "03:00": ConvStateContinue} {
		s := convSceneNew(t)
		turn := func(when, stop string, block convSceneJSON) convSceneJSON {
			return convSceneJSON{"type": "assistant", "timestamp": when, "entrypoint": "cli",
				"message": convSceneJSON{"id": "m" + when, "role": "assistant", "stop_reason": stop, "content": []any{block}}}
		}
		s.pass(1, convVerdictNotMet, 1, 0, "a")
		s.pass(2, convVerdictDivergent, 2, 0, "b")
		s.put(s.passAt(3), string(convCoreBlock("verdict: "+convVerdictNotMet, "findings_critical: 1", "findings_major: 0", "invoked_at: 2026-05-01T"+at+":00Z",
			"artifact_sha: "+convSceneSha("c"), "resolves_divergence: x-resolution-p2.md")))
		s.rec("CHANGE_APPROACH", 2, "b", "c", "operator_authorization:", "timed_decision: DP-7-2")
		s.put(record.DecPendingPaths(s.w)[0], "## ESC one\n**Status:** DECIDED_AUTONOMOUSLY\n**Decision/Question:** source: recommendation, option A\n**Veto window:** DP-7-2"+
			" posted to the operator\n**Proceeds at:** 2026-05-01T02:40Z\n\n")
		s.says(turn("2026-05-01T02:05:00Z", "end_turn", convSceneJSON{"type": "text", "text": "x-adversarial-p2.md stopped the series.\n\nDECISION PENDING \u2014 DP-7-2" +
			" \u2014 proceeding on (Recommended) at 02:40Z unless you answer\n- A: CHANGE_APPROACH " + steer.DecisionRecommended + "\n- B: hold it back"}),
			turn("2026-05-01T02:41:00Z", "tool_use", convSceneJSON{"type": "tool_use", "id": "w1", "name": "Write", "input": convSceneJSON{"file_path": s.recAt(2), "content": "x"}}))
		if r := s.want("the later pass ran at "+at, state); strings.Contains(fmt.Sprint(r.Findings), steer.TimedActedEarly) != (state == ConvStateDivergent) || strings.Contains(fmt.Sprint(r.Findings), convFixAnswer) != (state == ConvStateDivergent) {
			t.Errorf("the later pass ran at %s: %+v", at, r.Findings)
		}
		if state == ConvStateDivergent {
			continue
		}
		// Not declared, the same record is named with the one thing it lacks.
		pass, err := os.ReadFile(s.passAt(3))
		if err != nil {
			t.Fatal(err)
		}
		s.put(s.passAt(3), strings.Replace(string(pass), "resolves_divergence: x-resolution-p2.md\n", "", 1))
		if r := s.want("not declared", ConvStateDivergent); r.Values[ConvValueWay] != ConvWayDeclare || r.Values[ConvValueRecord] != s.recAt(2) ||
			!strings.Contains(fmt.Sprint(r.Findings), "Fix: declare x-resolution-p2.md, its record, in which nothing is refused so far, in this pass's") {
			t.Errorf("not declared: %+v", r)
		}
		s.put(s.passAt(3), string(pass))
		// The decision releases another record already: past the later pass a new one is no way out, at the last pass it is.
		s.put(s.recAt(1), convSceneRecord("CHANGE_APPROACH", 1, "a", "b", "operator_authorization:", "timed_decision: DP-7-2"))
		if r := s.want("cited twice", ConvStateDivergent); !strings.Contains(fmt.Sprint(r.Findings), "already cites; one decision releases one record. "+convFixAnswer) {
			t.Errorf("cited twice: %+v", r.Findings)
		}
		if err := os.Remove(s.passAt(3)); err != nil {
			t.Fatal(err)
		}
		if s.want("cited twice, the last pass", ConvStateDivergent); !strings.Contains(s.c.Stderr(), "one decision releases one record. Fix: put this stop on a DECISION PENDING block") {
			t.Errorf("cited twice, the last pass: %s", s.c.Stderr())
		}
	}
}

// The finding for a stop that a later pass ran past names what is there already, on the F, C and J lines alike.
func TestConvPastFix(t *testing.T) {
	basetest.Beside(t)
	for _, c := range []struct {
		name, verdict string
		crit          int
		sha, rec      string // of p3, and the kind of p2's record; "" for none
		line          string // what p3 declares; "" for nothing
		way, says     string
	}{
		{"a hard block, no record", convVerdictDivergent, 2, "c", "", "", ConvWayWrite, "Fix: write the resolution record the adjudication authorized"},
		{"a hard block, a record that does not stand", convVerdictDivergent, 2, "c", "FREEZE", "", ConvWayMend, "Its record is there and does not stand: "},
		{"a hard block, a record that stands", convVerdictDivergent, 2, "c", "CHANGE_APPROACH", "", ConvWayDeclare, "Fix: declare x-resolution-p2.md, its record"},
		{"a hard block, the same bytes", convVerdictDivergent, 2, "b", "CHANGE_APPROACH", "", ConvWayAside, "Fix: move x-adversarial-p3.md out of "},
		{"a rise, no record", convVerdictNotMet, 2, "c", "", "", ConvWayWrite, "resolve it on the record before another pass"},
		{"a rise, a record that stands", convVerdictNotMet, 2, "c", "CHANGE_APPROACH", "", ConvWayDeclare, "Fix: declare x-resolution-p2.md, its record, in which nothing is refused so far, in x-adversarial-p3.md's"},
		{"a rise, the same bytes", convVerdictNotMet, 2, "b", "", "", ConvWayAside, "Fix: move x-adversarial-p3.md out of "},
		{"a re-open, no record", convVerdictMet, 0, "c", "", "", ConvWayWrite, "Fix: write a record with `resolution: REOPEN_AFTER_MET`"},
		{"a re-open, a record that stands", convVerdictMet, 0, "c", "REOPEN_AFTER_MET", "", ConvWayDeclare, "Fix: declare x-resolution-p2.md, its record"},
		{"p3 declares no record, none is there", convVerdictDivergent, 2, "c", "", "none", ConvWayWrite, "its `resolves_divergence:` names none, which is not there. Fix: write the record for x-adversarial-p2.md, its name ending `-resolution-p2.md`"},
		{"p3 names a missing file, a record stands", convVerdictDivergent, 2, "c", "CHANGE_APPROACH", "x-resolution-p2b.md", ConvWayDeclare, "names x-resolution-p2b.md, which is not there. Fix: write `resolves_divergence: x-resolution-p2.md` there"},
		{"p3 names a missing file, a record does not stand", convVerdictDivergent, 2, "c", "FREEZE", "x-resolution-p2b.md", ConvWayMend, "Fix: write `resolves_divergence: x-resolution-p2.md` there, the record for x-adversarial-p2.md. That record does not stand: "},
		{"p3 names a missing file, none is there", convVerdictDivergent, 2, "c", "", "x-resolution-p2b.md", ConvWayNamed, "the record does not exist. Fix: write it"},
	} {
		s := convSceneNew(t)
		s.approves(2)
		s.pass(1, convVerdictNotMet, 1, 0, "a")
		s.pass(2, c.verdict, c.crit, 0, "b")
		if c.line == "" {
			s.pass(3, convVerdictNotMet, 0, 5, c.sha)
		} else {
			s.pass(3, convVerdictNotMet, 0, 5, c.sha, "resolves_divergence: "+c.line)
		}
		if c.rec != "" {
			s.rec(c.rec, 2, "b", "c")
		}
		state := ConvStateDivergent
		if c.verdict == convVerdictMet {
			state = ConvStateReopened
		}
		if r := s.want(c.name, state); r.Values[ConvValueWay] != c.way || c.rec != "" && c.line != "" && r.Values[ConvValueRecord] != s.recAt(2) || !strings.Contains(fmt.Sprint(r.Findings), c.says) {
			t.Errorf("%s: %q, %+v", c.name, r.Values[ConvValueWay], r.Findings)
		}
	}

	// The newest of too many releases is for a pass a later one ran past: the answer names it, and a cut after the last pass lifts it.
	s := convSceneNew(t)
	s.approves(2, 3, 4)
	s.pass(1, convVerdictNotMet, 1, 0, "a")
	s.pass(2, convVerdictDivergent, 2, 0, "b")
	s.pass(3, convVerdictDivergent, 3, 0, "c", "resolves_divergence: x-resolution-p2.md")
	s.pass(4, convVerdictNotMet, 1, 0, "d", "resolves_divergence: x-resolution-p3.md")
	s.rec("CHANGE_APPROACH", 2, "b", "c")
	s.rec("CHANGE_APPROACH", 3, "c", "d")
	if r := s.want("released twice", ConvStateCeiling); r.Values[ConvValueEarlier] != s.passAt(3) || r.Values[ConvValueAfter] != s.passAt(4) || r.Values[ConvValueRecord] != s.recAt(3) {
		t.Errorf("released twice: %+v", r.Values)
	}
	s.rec("CUT_SCOPE", 4, "d", "e")
	s.want("cut after the last pass", ConvStateContinue)
}
