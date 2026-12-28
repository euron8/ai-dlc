package round

import (
	"os"
	"strings"
	"testing"

	"ai-dlc/internal/record"
	"ai-dlc/internal/steer"

	"ai-dlc/internal/basetest"
)

func TestConvCiteMeans(t *testing.T) {
	for _, c := range []struct {
		exit   int
		answer string
		want   convCiteHow
	}{
		{0, steer.CiteMatch + " x", convCiteYes}, {0, "", convCiteNo}, {1, steer.CiteMatch + " x", convCiteNo},
		{1, steer.CiteNoMatch, convCiteNo}, {1, steer.CiteShort, convCiteNo}, {1, steer.CitePruned, convCiteNo}, {1, "", convCiteNo},
		{1, steer.CiteNoRecords, convCiteBlind}, {2, "", convCiteBlind}, {2, steer.CiteNoMatch, convCiteBlind}, {-1, "", convCiteBlind},
		{1, steer.CiteUnparseableAt, convCiteBadTime}, {0, steer.CiteNoRecords, convCiteNo},
	} {
		if got := convCiteMeans(c.exit, c.answer); got != c.want {
			t.Errorf("cite %+v: %d", c, got)
		}
	}
	for _, c := range []struct {
		exit   int
		answer string
		want   convCiteHow
	}{
		{0, steer.TimedMatch + " x", convCiteYes}, {0, "", convCiteNo}, {1, steer.TimedMatch + " x", convCiteNo}, {1, steer.TimedNoRecords, convCiteBlind},
		{1, steer.TimedPruned, convCiteNo}, {1, steer.TimedOperatorSpoke + " t", convCiteNo}, {1, "NOMATCH-UNPARSEABLE-AT", convCiteNo}, {2, "", convCiteBlind},
	} {
		if got := convTimedMeans(c.exit, c.answer); got != c.want {
			t.Errorf("timed %+v: %d", c, got)
		}
	}
	seen := map[string]bool{}
	for _, tok := range []string{steer.TimedNoHeading, steer.TimedNoRecommendation, steer.TimedUnbound, steer.TimedEarly, steer.TimedActedEarly, steer.TimedOperatorSpoke, steer.TimedEntry, steer.TimedPruned, "OTHER"} {
		s := convTimedRefused("DP-7-2", tok+" v", "x-p2.md", "CUT_SCOPE", "talk")
		_, why, _ := strings.Cut(s, "searched in talk): ")
		if seen[why] || why == "" || strings.Count(s, "Fix: ") != 1 {
			t.Errorf("%s: %q", tok, s)
		}
		seen[why] = true
	}
}

func TestConvTimedSound(t *testing.T) {
	p := convPass{File: "d/x-p2.md", At: "2026-05-01T02:00:00Z", Verdict: "DIVERGENT_HARD_BLOCK"}
	at := func(id string) convRecordFacts { return convRecordFacts{Timed: id, Kind: "CHANGE_APPROACH"} }
	for id, ok := range map[string]bool{"DP-7-2": true, "DP-7-2x": false, "XDP-7-2": false, "dp-7-2": false, "DP-7": false, "DP-7-\u00e9": false, "DP-7-2\n": false} {
		if got := convTimedSound(at(id), p); (got == "") != ok {
			t.Errorf("%q: %q", id, got)
		}
	}
	if got := convTimedID([]byte("<!-- " + convRecordOpen + "\ntimed_decision: `DP-7-2` \t\n" + convRecordClose + " -->\n")); got != "DP-7-2" {
		t.Errorf("id %q", got)
	}
	none := p
	none.At = ""
	if convTimedSound(at("DP-7-2"), none) == "" {
		t.Errorf("a pass with no time")
	}
	reopen := convRecordFacts{Timed: "DP-7-2", Kind: "REOPEN_AFTER_MET"}
	if convTimedSound(reopen, p) == "" {
		t.Errorf("a re-open of a pass that did not close")
	}
	p.Verdict = "EXIT_CONDITION_MET"
	if s := convTimedSound(reopen, p); s != "" {
		t.Errorf("a re-open: %q", s)
	}
}

func TestConvAnsweredAfter(t *testing.T) {
	entry := func(at string, fields ...string) []record.DecHistEntry {
		return []record.DecHistEntry{{Heading: at + " -- UserPromptSubmit", Fields: fields}}
	}
	const act, tag = "2026-05-01T02:45:00.500Z", "- Pending decision: DP-7-2"
	for _, c := range []struct {
		name string
		in   []record.DecHistEntry
		want string
	}{
		{"after", entry("2026-05-01T02:45:01Z", "- Session: x", tag), "2026-05-01T02:45:01Z"},
		{"in the same second", entry("2026-05-01T02:45:00Z", tag), ""},
		{"before", entry("2026-05-01T02:44:59Z", tag), ""},
		{"another decision", entry("2026-05-01T02:45:01Z", tag+"1"), ""},
		{"no tag", entry("2026-05-01T02:45:01Z"), ""},
		{"none", nil, ""},
	} {
		if got := convAnsweredAfter(c.in, "DP-7-2", act); got != c.want {
			t.Errorf("%s: %q", c.name, got)
		}
	}
}

// A record released by a decision that proceeded on its timer, from real transcripts.
func TestConvCiteTimed(t *testing.T) {
	basetest.Beside(t)
	const id = "DP-7-2"
	turn := func(at, stop string, block convSceneJSON) convSceneJSON {
		return convSceneJSON{"type": "assistant", "timestamp": at, "entrypoint": "cli",
			"message": convSceneJSON{"id": "m" + at, "role": "assistant", "stop_reason": stop, "content": []any{block}}}
	}
	posted := func(kind string) convSceneJSON {
		return turn("2026-05-01T02:05:00Z", "end_turn", convSceneJSON{"type": "text", "text": "x-adversarial-p2.md stopped the series.\n\nDECISION PENDING \u2014 " + id +
			" \u2014 proceeding on (Recommended) at 02:40Z unless you answer\n- A: " + kind + " " + steer.DecisionRecommended + "\n- B: hold it back"})
	}
	var s *convScene
	wrote := func(at string) convSceneJSON {
		return turn(at, "tool_use", convSceneJSON{"type": "tool_use", "id": "w1", "name": "Write", "input": convSceneJSON{"file_path": s.recAt(2), "content": "x"}})
	}
	build := func() {
		s = convSceneNew(t)
		s.pass(1, "EXIT_CONDITION_NOT_MET", 1, 0, "a")
		s.pass(2, "DIVERGENT_HARD_BLOCK", 2, 0, "b")
		s.rec("CHANGE_APPROACH", 2, "b", "c", "operator_authorization:", "timed_decision: `"+id+"`")
		in := s.w
		s.put(record.DecPendingPaths(in)[0], "## ESC one\n**Status:** DECIDED_AUTONOMOUSLY\n**Decision/Question:** source: recommendation, option A\n**Veto window:** "+id+
			" posted to the operator\n**Proceeds at:** 2026-05-01T02:40Z\n\n")
	}
	build()
	s.want("no transcript", "RESOLVED")
	if r := s.state(); !strings.HasPrefix(r.Values[ConvValueUnverifiable], s.recAt(2)+"\t") {
		t.Errorf("unverifiable: %+v", r)
	}
	if s.gate().core.Resolved {
		t.Errorf("the gate took a timer nothing could check")
	}
	s.says(posted("CHANGE_APPROACH"), wrote("2026-05-01T02:41:00Z"))
	if r := s.want("on the timer", "RESOLVED"); r.Values[ConvValueUnverifiable] != "" || r.Values[ConvValueLate] != "" {
		t.Errorf("%+v", r)
	}
	if !s.gate().core.Resolved {
		t.Errorf("the gate refused the timer\n%s", s.c.Stderr())
	}
	// A pass whose time cannot be read, or that has none, is released by no timer a transcript is there to check.
	for _, when := range []string{"yesterday", "2026-13-45T99:99:99Z", ""} {
		s.put(s.passAt(2), string(convCoreBlock("verdict: "+convVerdictDivergent, "findings_critical: 2", "findings_major: 0", "invoked_at: "+when, "artifact_sha: "+convSceneSha("b"))))
		s.want("a pass at "+when, "DIVERGENT")
		// With no transcript a time nobody can read is one nothing could check.
		want, unchecked := ConvStateResolved, true
		if when == "" {
			want, unchecked = ConvStateDivergent, false
		}
		if r := ConvergeState(s.w, s.args()[:2]); r.Values[ConvValueState] != want || (r.Values[ConvValueUnverifiable] != "") != unchecked {
			t.Errorf("a pass at %q, no transcript: %+v", when, r)
		}
	}
	s.pass(2, convVerdictDivergent, 2, 0, "b")
	// The menu is still asked of a verified timer.
	s.rec("CHANGE_APPROACH", 2, "b", "c", "operator_authorization:", "timed_decision: "+id, "options_presented: 1")
	s.want("one option", "DIVERGENT")
	s.rec("CUT_SCOPE", 2, "b", "c", "operator_authorization:", "timed_decision: "+id)
	s.want("a kind the block did not recommend", "DIVERGENT")
	if e := s.c.Stderr(); !strings.Contains(e, "NOTE (RESOLUTION): "+s.recAt(2)) {
		t.Errorf("the refusal is not said: %s", e)
	}
	build()
	s.says(posted("CHANGE_APPROACH"), wrote("2026-05-01T02:39:00Z"))
	s.want("written before its time", "DIVERGENT")
	s.says(posted("CHANGE_APPROACH"), convSceneTyped("2026-05-01T02:20:00Z", "wait, not that one"), wrote("2026-05-01T02:41:00Z"))
	s.want("the operator spoke first", "DIVERGENT")

	// The operator writes after the work proceeded.
	s.says(posted("CHANGE_APPROACH"), wrote("2026-05-01T02:41:00Z"), convSceneTyped("2026-05-01T02:50:00Z", "take B instead, please"))
	r := s.want("late", "RESOLVED")
	if !strings.HasPrefix(r.Values[ConvValueLate], s.recAt(2)+"\t2026-05-01T02:50:00") {
		t.Errorf("late %q", r.Values[ConvValueLate])
	}
	requests := record.HistoryRequestsPath(s.w)
	s.put(requests, "# Requests\n\n## 2026-05-01T02:50:00Z -- UserPromptSubmit\n\n- Session: s\n- Pending decision: "+id+"\n")
	s.want("an answer tagged to it, for the work", "RESOLVED")
	if s.gate().core.Resolved {
		t.Errorf("an answer tagged to it leaves the gate's release standing")
	}
	s.put(requests, "# Requests\n\n## 2026-05-01T02:50:00Z -- UserPromptSubmit\n\n- Session: s\n- Pending decision: DP-7-3\n")
	if !s.gate().core.Resolved {
		t.Errorf("an answer to another decision ended it\n%s", s.c.Stderr())
	}
	s.put(requests, "# Requests\n\n## 2026-05-01T02:50:00Z -- UserPromptSubmit\n\n- Session: s\n- Pending decision: \x00"+id+"\n")
	if s.gate().core.Resolved {
		t.Errorf("an answer with a NUL before the id leaves the gate's release standing")
	}

	// The same tag inside a message, under a heading typed there.
	quoted := "## 2026-05-01T02:55:00Z -- UserPromptSubmit\n- Pending decision: " + id
	s.put(requests, "# Requests\n\n"+record.DecHistFormat(record.DecHistEntry{Heading: "2026-05-01T02:50:00Z -- UserPromptSubmit", Before: []string{"- Session: s"}, Body: "see\n" + quoted}))
	if s.gate().core.Resolved {
		t.Errorf("a tag inside a message leaves the gate's release standing")
	}
	os.Remove(requests)

	// The escalation entry is read from the project the record is in.
	pending := record.DecPendingPaths(s.w)[0]
	held, err := os.ReadFile(pending)
	if err != nil {
		t.Fatal(err)
	}
	s.put(pending, "nothing here\n")
	s.want("no escalation entry", "DIVERGENT")
	for line, state := range map[string]string{"\x00**Note:** no\n": "RESOLVED", "\x00**Reversed:** no\n": "DIVERGENT"} {
		s.put(pending, strings.TrimSuffix(string(held), "\n")+line)
		s.want(line, state)
	}
	s.put(pending, string(held))
	s.put(s.dir+"/"+record.OutputName+"/keep", "")
	s.want("a nearer project with no entry", "DIVERGENT")
	os.RemoveAll(s.dir + "/" + record.OutputName)
	s.want("the entry is back", "RESOLVED")

	// One decision releases one record.
	s.put(s.dir+"/a-resolution-p1.md", convSceneRecord("CHANGE_APPROACH", 1, "a", "b", "operator_authorization:", "timed_decision: "+id))
	s.want("cited by an earlier record", "DIVERGENT")
	s.put(s.dir+"/a-resolution-p1.md", convSceneRecord("CHANGE_APPROACH", 1, "a", "b", "operator_authorization:", "timed_decision: "+id+"\xff"))
	// Both count as releases: the earlier one for its byte, this one because only a looser reading frees it.
	s.want("cited by an earlier record, a stray byte beside it", "CEILING")
	for name, id := range map[string]string{"a no-break space after it": id + "\u00a0", "an em space after it": id + "\u2003", "a no-break space before it": "\u00a0" + id} {
		s.put(s.dir+"/a-resolution-p1.md", convSceneRecord("CHANGE_APPROACH", 1, "a", "b", "operator_authorization:", "timed_decision: "+id))
		s.want("cited by an earlier record, "+name, "CEILING")
	}
	s.put(s.dir+"/a-resolution-p1.md", convSceneRecord("CHANGE_APPROACH", 1, "a", "b", "operator_authorization:", "timed_decision: DP-7-1"))
	s.want("an earlier record on its own decision", "RESOLVED")
	// A later record on the same decision takes nothing from this one.
	s.put(s.dir+"/x-resolution-p3.md", convSceneRecord("CHANGE_APPROACH", 1, "a", "b", "operator_authorization:", "timed_decision: "+id))
	s.want("cited by a later record", "RESOLVED")

	// The block must follow the pass and name it, and the next pass must follow the block's time.
	at := func(n int, when, verdict string, more ...string) {
		s.put(s.passAt(n), string(convCoreBlock(append([]string{"verdict: " + verdict, "findings_critical: 0", "findings_major: 0", "invoked_at: " + when}, more...)...)))
	}
	build()
	s.says(posted("CHANGE_APPROACH"), wrote("2026-05-01T02:41:00Z"))
	at(2, "2026-05-01T02:04:00Z", "DIVERGENT_HARD_BLOCK", "artifact_sha: "+convSceneSha("b"))
	s.want("the block after the pass", "RESOLVED")
	at(2, "2026-05-01T02:06:00Z", "DIVERGENT_HARD_BLOCK", "artifact_sha: "+convSceneSha("b"))
	s.want("the block before the pass", "DIVERGENT")
	build()
	s.says(posted("CHANGE_APPROACH"), wrote("2026-05-01T02:41:00Z"))
	at(3, "2026-05-01T02:41:30Z", "EXIT_CONDITION_MET", "resolves_divergence: x-resolution-p2.md")
	s.want("the next pass after its time", "CONVERGED")
	at(3, "2026-05-01T02:39:00Z", "EXIT_CONDITION_MET", "resolves_divergence: x-resolution-p2.md")
	s.want("the next pass before its time", "DIVERGENT")
	build()
	other := posted("CHANGE_APPROACH")
	text := other["message"].(convSceneJSON)["content"].([]any)[0].(convSceneJSON)
	text["text"] = strings.ReplaceAll(text["text"].(string), "x-adversarial-p2.md", "x-adversarial-p1.md")
	s.says(other, wrote("2026-05-01T02:41:00Z"))
	s.want("a block that names another pass", "DIVERGENT")
}

// The operator's quote is asked once however many arms read the record.
func TestConvCiteOnce(t *testing.T) {
	basetest.Beside(t)
	s := convSceneNew(t)
	s.approves(2)
	s.pass(1, "EXIT_CONDITION_NOT_MET", 1, 0, "a")
	s.pass(2, "EXIT_CONDITION_NOT_MET", 3, 0, "b")
	s.rec("CHANGE_APPROACH", 2, "b", "c")
	s.put(s.dir+"/z-resolution-p2.md", convSceneRecord("CHANGE_APPROACH", 2, "b", "d"))
	if r := s.gate(); len(r.core.cites) != 1 || len(r.core.records) != 2 || !r.core.Resolved {
		t.Errorf("%d citations, %d records", len(r.core.cites), len(r.core.records))
	}
	s.rec("CHANGE_APPROACH", 2, "b", "c", "operator_authorization: | \"too short\"")
	s.want("a short quote, beside a sound record", "RESOLVED")
	s.put(s.dir+"/z-resolution-p2.md", convSceneRecord("CUT_SCOPE", 2, "b", "d", "operator_authorization:"))
	s.want("a short quote and no word at all", "DIVERGENT")
}
