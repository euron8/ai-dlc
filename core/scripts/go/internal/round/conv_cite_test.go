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
		s := convTimedRefused("DP-7-2", tok+" v", "x-p2.md", "CUT_SCOPE", "talk", false)
		_, why, _ := strings.Cut(s, "searched in talk): ")
		if seen[why] || why == "" || strings.Count(s, "Fix: ") != 1 {
			t.Errorf("%s: %q", tok, s)
		}
		seen[why] = true
	}
}

// After a later pass has run the fix is the operator's answer, never a new block; a decision that is wrong in its entry alone is
// mended there. For the last pass the fix stays the new block.
func TestConvTimedRefusedPast(t *testing.T) {
	for token, block := range map[string]bool{steer.TimedNoHeading: true, steer.TimedNoRecommendation: true, steer.TimedUnbound: true, steer.TimedEarly: true,
		steer.TimedActedEarly: true, steer.TimedOperatorSpoke: true, steer.TimedPruned: true, "": true, steer.TimedEntry: false} {
		say := func(past bool) string {
			return convTimedRefused("DP-7-2", token+" v", "x-p2.md", "CUT_SCOPE", "talk", past)
		}
		last, past := say(false), say(true)
		if strings.Contains(last, convFixAnswer) || (last == past) == block {
			t.Errorf("%q, the last pass: %s\npast: %s", token, last, past)
		}
		if block && (!strings.Contains(last, "block") || !strings.HasSuffix(past, convFixAnswer) || strings.Count(past, "Fix: ") != 1 || strings.Contains(past, "new block") || strings.Contains(past, "new DECISION")) {
			t.Errorf("%q, past: %s", token, past)
		}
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

	// A damaged line in the window: the gate refuses and says which line. The transcripts were given, so it asks for no
	// directory, as it does when they cannot be read. Another verb takes the record as it stands and says it was not checked.
	s.says(posted("CHANGE_APPROACH"), wrote("2026-05-01T02:41:00Z"))
	talk := s.talk + "/one.jsonl"
	sound, err := os.ReadFile(talk)
	if err != nil {
		t.Fatal(err)
	}
	s.put(talk, strings.Replace(string(sound), "\n", "\n{\"type\":\"user\",\"message\":{\"content\":\"no, ta\n", 1))
	gate := func() (bool, string) {
		said := len(s.c.Stdout())
		took := s.gate().core.Resolved
		return took, s.c.Stdout()[said:]
	}
	const cannot = "its timed_decision " + id + " cannot be verified: "
	if took, e := gate(); took || !strings.Contains(e, cannot+"line 2 of "+talk+" is damaged") || strings.Contains(e, "--transcript-dir") {
		t.Errorf("a damaged line in the window: the gate took it %v\n%s", took, e)
	}
	said := len(s.c.Stderr())
	if r := s.want("a damaged line in the window, for the work", "RESOLVED"); !strings.Contains(r.Values[ConvValueUnverifiable], "line 2 of "+talk) || !strings.Contains(s.c.Stderr()[said:], "NOT VERIFIED: "+s.recAt(2)) {
		t.Errorf("unverifiable %q\n%s", r.Values[ConvValueUnverifiable], s.c.Stderr()[said:])
	}
	s.put(talk, string(sound))
	if err := os.Symlink(s.talk+"/gone", s.talk+"/two.jsonl"); err != nil {
		t.Fatal(err)
	}
	if took, e := gate(); took || !strings.Contains(e, cannot+"the transcripts could not be asked: ") || !strings.Contains(e, "--transcript-dir") {
		t.Errorf("a transcript that cannot be read: the gate took it %v\n%s", took, e)
	}
	os.Remove(s.talk + "/two.jsonl")
	if took, e := gate(); !took {
		t.Errorf("the damaged line is gone and the gate refuses\n%s", e)
	}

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

	// An entry cut off before its closing fence holds the operator's answer after it.
	answer := func(decision string) string {
		return record.DecHistFormat(record.DecHistEntry{Heading: "2026-05-01T02:50:00Z -- UserPromptSubmit", Before: []string{"- Session: s", "- Pending decision: " + decision}, Body: "no"})
	}
	s.put(requests, "# Requests\n\n## 2026-05-01T02:00:00Z -- UserPromptSubmit\n- Bytes: 40\n\n```text\nshort\n"+answer(id))
	if s.gate().core.Resolved {
		t.Errorf("an answer after a cut-off entry leaves the gate's release standing")
	}
	s.put(requests, "# Requests\n\n"+record.DecHistFormat(record.DecHistEntry{Heading: "2026-05-01T02:00:00Z -- UserPromptSubmit", Body: "short"})+answer("DP-7-3"))
	if !s.gate().core.Resolved {
		t.Errorf("an answer to another decision behind a whole entry ended the release\n%s", s.c.Stderr())
	}

	// Two entries under one heading, alike up to a NUL: the reading that ends a line there takes the second for a quote of
	// the first, and only the reading of whole lines finds its tag.
	tagged := func(decision string) string {
		return record.DecHistFormat(record.DecHistEntry{Heading: "2026-05-01T02:50:00Z -- UserPromptSubmit", Before: []string{"- Session: s", "- Pending decision: \x00" + decision}, Body: "no"})
	}
	s.put(requests, "# Requests\n\n"+tagged("DP-7-3")+tagged(id))
	if s.gate().core.Resolved {
		t.Errorf("a tag only the reading of whole lines finds leaves the gate's release standing")
	}

	// The same tag inside a message, under a heading typed there.
	quoted := "## 2026-05-01T02:55:00Z -- UserPromptSubmit\n- Pending decision: " + id
	s.put(requests, "# Requests\n\n"+record.DecHistFormat(record.DecHistEntry{Heading: "2026-05-01T02:50:00Z -- UserPromptSubmit", Before: []string{"- Session: s"}, Body: "see\n" + quoted}))
	if !s.gate().core.Resolved {
		t.Errorf("a tag inside a message ended the gate's release\n%s", s.c.Stderr())
	}
	s.put(requests, "# Requests\n\n"+record.DecHistFormat(record.DecHistEntry{Heading: "2026-05-01T02:50:00Z -- UserPromptSubmit", Before: []string{"- Session: s", "- Pending decision: " + id}, Body: "see\n" + quoted}))
	if s.gate().core.Resolved {
		t.Errorf("a tag on a real entry's own field line leaves the gate's release standing")
	}
	s.put(requests, "# Requests\n\n"+record.DecHistFormat(record.DecHistEntry{Heading: "2026-05-01T02:50:00Z -- UserPromptSubmit", Before: []string{"```text", "- Session: s", "- Pending decision: " + id}, Body: "see\n```\nafter it"}))
	if s.gate().core.Resolved {
		t.Errorf("a tagged entry with fence lines above its tag and in its body leaves the gate's release standing")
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

	// What `decision verify` refuses, whatever the transcript shows, beside what it takes. The entry has none of the lines
	// `decision proceed` asks for: a record written before that verb released reviews stands.
	entry := func(more string) {
		s.put(pending, "## ESC one\n**Status:** DECIDED_AUTONOMOUSLY\n**Decision/Question:** source: recommendation, option A\n**Veto window:** "+id+
			" posted to the operator\n**Proceeds at:** 2026-05-01T02:40Z\n"+more+"\n")
	}
	next := func() {
		s.put(s.passAt(3), string(convCoreBlock("verdict: EXIT_CONDITION_MET", "findings_critical: 0", "findings_major: 0", "invoked_at: 2026-05-01T02:41:30Z", "resolves_divergence: x-resolution-p2.md")))
	}
	for _, c := range []struct{ name, more, want, after string }{
		{"proceeded by hand", "**Proceeded:** 2026-05-01T02:41:00Z\n", "RESOLVED", "CONVERGED"},
		{"proceeded for no record", "**Unbound:** no program reads this decision\n**Proceeded:** 2026-05-01T02:41:00Z\n", "DIVERGENT", "CONVERGED"},
		{"released an entry already", "\n## Story 4\n**Status:** RESOLVED\n**Timed decision:** " + id + "\n", "DIVERGENT", "CONVERGED"},
		{"an entry of another decision", "\n## Story 4\n**Status:** RESOLVED\n**Timed decision:** " + id + "1\n", "RESOLVED", "CONVERGED"},
	} {
		build()
		pending = record.DecPendingPaths(s.w)[0]
		s.says(posted("CHANGE_APPROACH"), wrote("2026-05-01T02:41:00Z"))
		entry(c.more)
		s.want(c.name, c.want)
		// A later pass ran on the release it was given: no new decision can come before that pass.
		next()
		s.want(c.name+", a later pass has run", c.after)
	}

	// The record's project is not the World's root: a quote is known by that project's histories.
	build()
	project := s.w
	project.Root = s.dir
	rootHeld, err := os.ReadFile(record.DecPendingPaths(s.w)[0])
	if err != nil {
		t.Fatal(err)
	}
	s.put(record.DecPendingPaths(project)[0], string(rootHeld))
	onRecord := record.DecHistFormat(record.DecHistEntry{Heading: "2026-05-01T00:00:00Z -- UserPromptSubmit", Before: []string{"- Session: s", "- Pending decision: DP-7-3"}, Body: "keep it"})
	s.put(record.HistoryRequestsPath(project), onRecord)
	s.says(posted("CHANGE_APPROACH"), wrote("2026-05-01T02:41:00Z"))
	s.want("two roots, no message", "RESOLVED")
	if !s.gate().core.Resolved {
		t.Errorf("two roots, no message: the gate refused the timer\n%s", s.c.Stderr())
	}
	s.says(posted("CHANGE_APPROACH"), convSceneTyped("2026-05-01T02:20:00Z", "no, stop that\n"+onRecord), wrote("2026-05-01T02:41:00Z"))
	s.want("two roots, the operator's no over a quote the project has on record", "DIVERGENT")
	if s.gate().core.Resolved {
		t.Errorf("two roots: the gate took a timer the operator answered")
	}

	// The operator picked an answer on a menu after the work proceeded: only the answers history holds it.
	build()
	s.says(posted("CHANGE_APPROACH"), wrote("2026-05-01T02:41:00Z"))
	for _, c := range []struct {
		name, at, question, words string
		stands                    bool
	}{
		{"after", "2026-05-01T02:50:00Z", id + ": which way?", "hold it back", false},
		{"one letter too short to quote", "2026-05-01T02:50:00Z", id + ": which way?", "hold it bac", true},
		{"a letter no quote may hold before a long span", "2026-05-01T02:50:00Z", id + ": which way?", "\u00c9tendre la port\u00e9e", false},
		{"such a letter between two short spans", "2026-05-01T02:50:00Z", id + ": which way?", "la port\u00e9e \u00c9 la port\u00e9e", true},
		{"before", "2026-05-01T02:40:30Z", id + ": which way?", "hold it back", true},
		{"another decision", "2026-05-01T02:50:00Z", id + "1: which way?", "hold it back", true},
	} {
		s.put(record.HistoryAnswersPath(s.w), "# Answers\n\n"+record.DecHistFormat(record.DecHistEntry{Heading: c.at + " -- AskUserQuestion", Before: []string{"- Session: s", "- Question (lead-authored, NOT covered by the hash): " + c.question}, Body: c.words}))
		s.want("a picked answer, "+c.name+", for the work", "RESOLVED")
		if s.gate().core.Resolved != c.stands {
			t.Errorf("a picked answer, %s: the gate's release stands %v\n%s", c.name, !c.stands, s.c.Stderr())
		}
	}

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

// Every resolution kind, with a pass under the name its series gives it, is a release that the decision verbs take.
func TestConvKindsRelease(t *testing.T) {
	basetest.Beside(t)
	s := convSceneNew(t)
	s.put(record.DecPendingPaths(s.w)[0], "## ESC one\n**Status:** DECIDED_AUTONOMOUSLY\n**Decision/Question:** source: recommendation, option A\n**Veto window:** open \u2014 DP-7-2\n"+
		"**Filed at step:** requirements.md\n**Proceeds at:** 2026-05-01T02:40Z\n")
	refused := func(kind string) bool {
		said := len(s.c.Stderr())
		record.DecVerify(s.w, []string{"DP-7-2", "--release", record.DecReleaseReview, kind, s.passAt(2)})
		return strings.Contains(s.c.Stderr()[said:], record.DecReleaseReview+" takes <KIND>")
	}
	if len(convKinds) == 0 {
		t.Fatal("no kind")
	}
	for _, kind := range convKinds {
		if refused(kind) {
			t.Errorf("%s is refused as no kind", kind)
		}
	}
	if !refused("change_approach") {
		t.Error("a word that is no kind is taken")
	}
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

// An operator message after a timer's decision is noted with the record it is about. A revert refused for its sha is never held against the
// transcript, so the attempt in the earlier pass's form leaves no such note; one that stands does.
func TestConvRevertAttemptLate(t *testing.T) {
	basetest.Beside(t)
	const id = "DP-7-2"
	turn := func(at, stop string, block convSceneJSON) convSceneJSON {
		return convSceneJSON{"type": "assistant", "timestamp": at, "entrypoint": "cli",
			"message": convSceneJSON{"id": "m" + at, "role": "assistant", "stop_reason": stop, "content": []any{block}}}
	}
	for _, c := range []struct {
		name, disk, state string
		late              bool
	}{
		{"not made", convFormWas, ConvStateDivergent, false},
		{"made", convFormOne, ConvStateResolved, true},
	} {
		s, rel, at := convFormScene(t)
		s.put(at("7-1-a.md"), c.disk)
		art, was := "artifact: "+rel+"/7-1-a.md", convFormSha("7-1-a", convFormWas)
		s.pass(1, convVerdictNotMet, 1, 0, "", art, "artifact_sha: "+convFormSha("7-1-a", convFormOne))
		s.pass(2, convVerdictDivergent, 2, 0, "", art, "artifact_sha: "+was)
		s.rec("REVERT_REPAIR", 2, "a", "b", art, "artifact_sha_before: "+was, "artifact_sha_after: "+convFormSha("", convFormOne), "operator_authorization:", "timed_decision: "+id)
		s.put(record.DecPendingPaths(s.w)[0], "## ESC one\n**Status:** DECIDED_AUTONOMOUSLY\n**Decision/Question:** source: recommendation, option A\n**Veto window:** "+id+
			" posted to the operator\n**Proceeds at:** 2026-05-01T02:40Z\n\n")
		s.says(turn("2026-05-01T02:05:00Z", "end_turn", convSceneJSON{"type": "text", "text": "x-adversarial-p2.md stopped the series.\n\nDECISION PENDING \u2014 " + id +
			" \u2014 proceeding on (Recommended) at 02:40Z unless you answer\n- A: REVERT_REPAIR " + steer.DecisionRecommended + "\n- B: hold it back"}),
			turn("2026-05-01T02:41:00Z", "tool_use", convSceneJSON{"type": "tool_use", "id": "w1", "name": "Write", "input": convSceneJSON{"file_path": s.recAt(2), "content": "x"}}),
			convSceneTyped("2026-05-01T02:50:00Z", "take B instead, please"))
		r := s.want(c.name, c.state)
		if got := r.Values[ConvValueLate]; strings.HasPrefix(got, s.recAt(2)+"\t2026-05-01T02:50:00") != c.late || (got != "") != c.late {
			t.Errorf("%s: late %q", c.name, got)
		}
		if said := s.c.Stderr(); strings.Contains(said, "LATE ANSWER") != c.late {
			t.Errorf("%s: %s", c.name, said)
		}
	}
}
