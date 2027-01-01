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
		s.cut(c.last, sha(c.last))
		stands("the last resolved", c.state, s.passAt(c.at))
		s.rec("CHANGE_APPROACH", c.last, sha(c.last), "e", "artifact_sha_after: PENDING soon")
		stands("the last record not filled in", c.state, s.passAt(c.at))
		s.rec("CHANGE_APPROACH", c.at, sha(c.at), sha(c.at+1))
		s.cut(c.last, sha(c.last))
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
	s.cut(4, "d")
	s.want("cut after the last pass", ConvStateContinue)
}

// A pass that read the bytes of the stop in the other form is to be set aside too, whether a record is there or not. One that read other
// bytes, or the same bytes of another file, or that names no sha as the stop names none, is not.
func TestConvPastFixForms(t *testing.T) {
	basetest.Beside(t)
	for _, c := range []struct {
		name, stop, past string // the sha of p2 and of p3, "" for none
		rec, declared    bool
		way, says        string
	}{
		{"other bytes, a bare sha and a list", convFormSha("", convFormWas), convFormSha("7-1-a", convFormOne), false, false, ConvWayWrite, "Fix: write the resolution record the adjudication authorized"},
		{"a bare sha, then a list", convFormSha("", convFormWas), convFormSha("7-1-a", convFormWas), false, false, ConvWayAside, "Fix: move x-adversarial-p3.md out of "},
		{"other bytes, a list and a bare sha", convFormSha("7-1-a", convFormWas), convFormSha("", convFormOne), false, false, ConvWayWrite, "Fix: write the resolution record the adjudication authorized"},
		{"a list, then a bare sha", convFormSha("7-1-a", convFormWas), convFormSha("", convFormWas), false, false, ConvWayAside, "Fix: move x-adversarial-p3.md out of "},
		{"the same bytes of another file", convFormSha("", convFormWas), convFormSha("7-2-b", convFormWas), false, false, ConvWayWrite, "Fix: write the resolution record the adjudication authorized"},
		{"no sha in either", "", "", false, false, ConvWayWrite, "Fix: write the resolution record the adjudication authorized"},
		{"a record is there", convFormSha("", convFormWas), convFormSha("7-1-a", convFormWas), true, false, ConvWayAside, "Fix: move x-adversarial-p3.md out of "},
		{"a record is there and declared", convFormSha("", convFormWas), convFormSha("7-1-a", convFormWas), true, true, ConvWayAside, "Fix: move x-adversarial-p3.md, which reviewed those bytes too, out of "},
	} {
		s, rel, at := convFormScene(t)
		s.approves(2)
		s.put(at("7-1-a.md"), convFormWas)
		s.put(at("7-2-b.md"), convFormWas)
		art := "artifact: " + rel + "/7-1-a.md"
		lines := func(sha string) []string {
			if sha == "" {
				return []string{art}
			}
			return []string{art, "artifact_sha: " + sha}
		}
		past := lines(c.past)
		if c.declared {
			past = append(past, "resolves_divergence: x-resolution-p2.md")
		}
		s.pass(1, convVerdictNotMet, 1, 0, "a")
		s.pass(2, convVerdictDivergent, 2, 0, "", lines(c.stop)...)
		s.pass(3, convVerdictNotMet, 0, 5, "", past...)
		if c.rec {
			s.rec("CHANGE_APPROACH", 2, "a", "b", art, "artifact_sha_before: "+c.stop, "artifact_sha_after: "+c.past)
		}
		if r := s.want(c.name, ConvStateDivergent); r.Values[ConvValueWay] != c.way || !strings.Contains(fmt.Sprint(r.Findings), c.says) {
			t.Errorf("%s: %q, %+v", c.name, r.Values[ConvValueWay], r.Findings)
		}
		if c.way != ConvWayAside {
			continue
		}
		// The printed fix, followed once: the pass set aside, the artifact changed, the record for the stop.
		if err := os.Remove(s.passAt(3)); err != nil {
			t.Fatal(err)
		}
		s.put(at("7-1-a.md"), convFormOne)
		s.rec("CHANGE_APPROACH", 2, "a", "b", art, "artifact_sha_before: "+c.stop, "artifact_sha_after: "+convFormSha("7-1-a", convFormOne))
		s.want(c.name+", the fix followed", ConvStateResolved)
	}
}

// A record for an earlier pass is held by the file while its series is open. Once the last pass met its exit it keeps the answer it had: the
// series stays converged, and the gate passes it.
func TestConvStateFormsClosed(t *testing.T) {
	basetest.Beside(t)
	const span = "the export path that nobody asked for"
	one, two := "# one\n"+span+"\n", "# two\nthe second story\n"
	for _, c := range []struct {
		name, before, after string
		kind                string
	}{
		{"unchanged, a bare sha and a list", convFormSha("", one), convFormSha("7-1-a", one), "CHANGE_APPROACH"},
		{"unchanged, a list and a bare sha", convFormSha("7-1-a", one), convFormSha("", one), "CHANGE_APPROACH"},
		{"a cut that leaves out a story, from a bare sha", convFormSha("", one), convFormSha("7-2-b", two), "CUT_SCOPE"},
		{"a cut that leaves out a story, from a list", convFormSha("7-1-a", one) + " " + convFormSha("7-2-b", two), convFormSha("7-2-b", two), "CUT_SCOPE"},
	} {
		for _, closed := range []bool{false, true} {
			s, rel, at := convFormScene(t)
			s.approves(1)
			s.put(at("7-1-a.md"), one)
			s.put(at("7-2-b.md"), two)
			for _, text := range []string{one, two} {
				s.madeKept(convSha([]byte(text)), text)
			}
			verdict, crit, state := convVerdictNotMet, 1, ConvStateDivergent
			if closed {
				verdict, crit, state = convVerdictMet, 0, ConvStateConverged
			}
			art := "artifact: " + rel + "/7-1-a.md"
			s.pass(1, convVerdictDivergent, 2, 0, "", art, "artifact_sha: "+c.before)
			s.pass(2, verdict, crit, 0, "", art, "artifact_sha: "+c.after, "resolves_divergence: x-resolution-p1.md")
			s.pass(3, verdict, crit, 0, "", art, "artifact_sha: "+c.after)
			s.rec(c.kind, 1, "a", "b", art, "artifact_sha_before: "+c.before, "artifact_sha_after: "+c.after,
				"artifact_bytes_before: 10", "artifact_bytes_after: 20", "scope_delta: cut `"+span+"`")
			name := fmt.Sprintf("%s, closed %v", c.name, closed)
			s.want(name, state)
			r := Converge(s.w, s.args())
			if closed && (r.Exit != 0 || len(r.Findings) != 0 || r.Values[ConvValuePass] != s.passAt(3)) || !closed && !strings.Contains(" "+convSceneArms(r.Findings)+" ", " f ") {
				t.Errorf("%s, the gate: exit %d %+v", name, r.Exit, r.Findings)
			}
		}
	}
}

// In a closed series a cut for an earlier pass is judged by the text alone: a story that the record names with its ending is not taken for that
// story, and is refused when its span came back since (BL-1622).
func TestConvStateFormsClosedCut(t *testing.T) {
	basetest.Beside(t)
	const span = "the export path that nobody asked for"
	one, less, two := "# one\n"+span+"\n", "# one\nsomething else\n", "# two\nthe second story\n"
	back := one + "and a line\n"
	for _, c := range []struct {
		name, before, after, state string
	}{
		{"named with the ending", convFormSha("7-1-a", one), convFormSha("7-1-a.md", less), ConvStateDivergent},
		{"named without the ending", convFormSha("7-1-a.md", one), convFormSha("7-1-a", less), ConvStateConverged},
		{"left out and still there", convFormSha("7-1-a", one) + " " + convFormSha("7-2-b", two), convFormSha("7-2-b", two), ConvStateDivergent},
	} {
		s, rel, at := convFormScene(t)
		s.approves(1)
		s.put(at("7-1-a.md"), back)
		s.put(at("7-2-b.md"), two)
		for _, text := range []string{one, less, two} {
			s.madeKept(convSha([]byte(text)), text)
		}
		art := "artifact: " + rel
		s.pass(1, convVerdictDivergent, 2, 0, "", art, "artifact_sha: "+c.before)
		s.pass(2, convVerdictNotMet, 1, 0, "", art, "artifact_sha: "+c.after, "resolves_divergence: x-resolution-p1.md")
		s.put(s.dir+"/x-repair-p2.md", "disposition: fixed\nedit: the line is back\nderivation: read from the story\n")
		s.pass(3, convVerdictMet, 0, 0, "", art, "artifact_sha: "+convFormSha("7-1-a", back)+" "+convFormSha("7-2-b", two))
		s.rec("CUT_SCOPE", 1, "a", "b", art, "artifact_sha_before: "+c.before, "artifact_sha_after: "+c.after,
			"artifact_bytes_before: 10", "artifact_bytes_after: 20", "scope_delta: cut `"+span+"`")
		r := s.want(c.name, c.state)
		if c.state == ConvStateDivergent && !strings.Contains(fmt.Sprint(r.Findings), "is gone from the bytes artifact_sha_after names") {
			t.Errorf("%s: %+v", c.name, r.Findings)
		}
		if g := Converge(s.w, s.args()); (g.Exit == 0) != (c.state == ConvStateConverged) || strings.Contains(" "+convSceneArms(g.Findings)+" ", " f ") != (c.state == ConvStateDivergent) {
			t.Errorf("%s, the gate: exit %d %+v", c.name, g.Exit, g.Findings)
		}
	}
}
