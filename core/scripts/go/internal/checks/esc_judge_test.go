package checks

import (
	"strings"
	"testing"

	"ai-dlc/internal/record"
	"ai-dlc/internal/steer"
)

type escTestCall struct{ id, kind, target string }

// escTestAsk is a stand-in for the timed-decision check: it answers by kind and keeps what it was asked.
func escTestAsk(by map[string]escTimed, calls *[]escTestCall) escAsk {
	return func(id, kind string, targets ...string) escTimed {
		*calls = append(*calls, escTestCall{id, kind, strings.Join(targets, ",")})
		return by[kind]
	}
}

var (
	escTestReleased = escTimed{Outcome: record.DecReleased, Line: "TIMED-RELEASED shown stated"}
	escTestRefused  = escTimed{Outcome: record.DecRefused, Exit: 1, Line: "TIMED-OPEN the window has not passed"}
	escTestUnbound  = escTimed{Outcome: record.DecRefused, Exit: 1, Line: steer.TimedUnbound + " the block carries no such literal"}
	escTestCannot   = escTimed{Outcome: record.DecUnverifiable, Exit: 2, Line: "TIMED-UNVERIFIABLE no history"}
)

func escTestAnswered(reply ...string) escTimed {
	return escTimed{Outcome: record.DecAnswered, Exit: 1, Line: "TIMED-ANSWERED 2030-01-02T01:00:00Z -- AskUserQuestion", Reply: reply}
}

func TestEscTimedEntry(t *testing.T) {
	plain := escRecord{Header: "## S50 plain", Status: "RESOLVED", Timed: "DP-50-1"}
	confirm := escRecord{Header: "## S50 lr", Status: "RESOLVED", Timed: "DP-50-1", Question: "LR-S50-3 (lead interpretation) -- confirm, keep"}
	descope := escRecord{Header: "## S50 lr", Status: "RESOLVED", Timed: "DP-50-1", Question: "LR-S50-3 (lead interpretation) -- descope, drop"}
	neither := escRecord{Header: "## S50 lr", Status: "RESOLVED", Timed: "DP-50-1", Question: "LR-S50-3 (lead interpretation) -- later"}
	late := escTestReleased
	late.Late = []string{"LATE-OPERATOR-RECORD 2030 x"}
	cases := []struct {
		name     string
		rec      escRecord
		by       map[string]escTimed
		released bool
		rule     string
		calls    string
		notes    int
	}{
		{"released", plain, map[string]escTimed{"ENTRY": escTestReleased}, true, "", "ENTRY:## S50 plain", 0},
		{"released with a late record", plain, map[string]escTimed{"ENTRY": late}, true, "", "ENTRY:## S50 plain", 1},
		{"refused", plain, map[string]escTimed{"ENTRY": escTestRefused}, false, escRuleTimed, "ENTRY:## S50 plain", 0},
		{"answered inside the window", plain, map[string]escTimed{"ENTRY": escTestAnswered("no, stop")}, false, escRuleTimed, "ENTRY:## S50 plain", 0},
		{"could not be put", plain, map[string]escTimed{"ENTRY": escTestCannot}, false, escRuleUnverifiable, "ENTRY:## S50 plain", 0},
		{"confirm released", confirm, map[string]escTimed{"Confirm": escTestReleased}, true, "", "Confirm:LR-S50-3", 0},
		{"confirm refused", confirm, map[string]escTimed{"Confirm": escTestRefused}, false, escRuleTimed, "Confirm:LR-S50-3", 0},
		{"confirm unbound has no second option", confirm, map[string]escTimed{"Confirm": escTestUnbound}, false, escRuleTimed, "Confirm:LR-S50-3", 0},
		{"confirm answered with the exact line", confirm, map[string]escTimed{"Confirm": escTestAnswered("ok", "Confirm LR-S50-3 (Recommended)")}, true, "", "Confirm:LR-S50-3", 0},
		{"confirm answered with free text", confirm, map[string]escTimed{"Confirm": escTestAnswered("Confirm LR-S50-3, I think")}, false, escRuleTimed, "Confirm:LR-S50-3", 0},
		{"confirm answered with the other disposition", confirm, map[string]escTimed{"Confirm": escTestAnswered("Strike LR-S50-3")}, false, escRuleTimed, "Confirm:LR-S50-3", 0},
		{"descope released on strike", descope, map[string]escTimed{"Strike": escTestReleased, "Reword": escTestRefused}, true, "", "Strike:LR-S50-3", 0},
		{"descope: strike refused is the answer", descope, map[string]escTimed{"Strike": escTestRefused, "Reword": escTestReleased}, false, escRuleTimed, "Strike:LR-S50-3", 0},
		{"descope: strike could not be put is the answer", descope, map[string]escTimed{"Strike": escTestCannot, "Reword": escTestReleased}, false, escRuleUnverifiable, "Strike:LR-S50-3", 0},
		{"descope: strike unbound moves on to reword", descope, map[string]escTimed{"Strike": escTestUnbound, "Reword": escTestReleased}, true, "", "Strike:LR-S50-3 Reword:LR-S50-3", 0},
		{"descope: both unbound", descope, map[string]escTimed{"Strike": escTestUnbound, "Reword": escTestUnbound}, false, escRuleTimed, "Strike:LR-S50-3 Reword:LR-S50-3", 0},
		{"descope answered with reword", descope, map[string]escTimed{"Strike": escTestAnswered("Reword LR-S50-3")}, true, "", "Strike:LR-S50-3", 0},
		{"descope answered with confirm", descope, map[string]escTimed{"Strike": escTestAnswered("Confirm LR-S50-3")}, false, escRuleTimed, "Strike:LR-S50-3", 0},
		{"neither disposition asks nothing", neither, map[string]escTimed{"ENTRY": escTestReleased, "Confirm": escTestReleased}, false, escRuleInterpretation, "", 0},
	}
	for _, c := range cases {
		var calls []escTestCall
		released, rule, text, notes := escTimedEntry(c.rec, escTestAsk(c.by, &calls))
		var asked []string
		for _, k := range calls {
			if k.id != "DP-50-1" {
				t.Errorf("%s: asked about %q", c.name, k.id)
			}
			asked = append(asked, k.kind+":"+k.target)
		}
		if released != c.released || rule != c.rule || strings.Join(asked, " ") != c.calls || len(notes) != c.notes {
			t.Errorf("%s: got released=%v rule=%q calls=%q notes=%d; want %v %q %q %d", c.name, released, rule, strings.Join(asked, " "), len(notes), c.released, c.rule, c.calls, c.notes)
		}
		if !released && text == "" {
			t.Errorf("%s: a refusal with no words", c.name)
		}
	}
}

func TestEscFirst(t *testing.T) {
	never := func(id, kind string, targets ...string) escTimed {
		t.Errorf("the timed-decision check was asked about %s", id)
		return escTimed{}
	}
	good := "2030-01-02T01:00:05Z | \"ship the blue widget now\""
	cases := []struct {
		name   string
		rec    escRecord
		corpus bool
		rule   string
		cite   bool
		at     string
	}{
		{"no authorization", escRecord{Status: "RESOLVED"}, true, escRuleUncited, false, ""},
		{"a short quote", escRecord{Status: "RESOLVED", Auth: `"yes"`}, true, escRuleShort, false, ""},
		{"a short quote, padded", escRecord{Status: "RESOLVED", Auth: "\"   yes      \u00a0\""}, true, escRuleShort, false, ""},
		{"a citation with no corpus", escRecord{Status: "RESOLVED", Auth: good}, false, escRuleNoCorpus, false, ""},
		{"a citation to check", escRecord{Status: "RESOLVED", Auth: good}, true, "", true, "2030-01-02T01:00:05Z"},
		{"a citation with no readable time", escRecord{Status: "SUPPRESSED", Auth: "2030-01-02 01:00 | \"ship the blue widget now\""}, true, "", true, ""},
		{"interpretation, free text", escRecord{Status: "RESOLVED", Auth: good, Question: "LR-S50-3 (lead interpretation) -- confirm"}, true, escRuleInterpretation, false, ""},
		{"interpretation, neither disposition", escRecord{Status: "RESOLVED", Auth: `"Confirm LR-S50-3"`, Question: "LR-S50-3 (lead interpretation) -- later"}, true, escRuleInterpretation, false, ""},
		{"interpretation, the wrong disposition's option", escRecord{Status: "RESOLVED", Auth: `"Strike LR-S50-3"`, Question: "LR-S50-3 (lead interpretation) -- confirm"}, true, escRuleInterpretation, false, ""},
		{"interpretation, the exact option", escRecord{Status: "RESOLVED", Auth: `"Confirm LR-S50-3"`, Question: "LR-S50-3 (lead interpretation) -- confirm"}, true, "", true, ""},
		{"interpretation, the exact option with no corpus", escRecord{Status: "RESOLVED", Auth: `"Reword LR-S50-3 (Recommended)"`, Question: "LR-S50-3 (lead interpretation) -- descope"}, false, escRuleNoCorpus, false, ""},
	}
	for _, c := range cases {
		c.rec.Header = "## S50 entry"
		v := escFirst(c.rec, never, c.corpus)
		if v.Rule != c.rule || v.Cite != c.cite || v.At != c.at || v.Released {
			t.Errorf("%s: got %+v; want rule %q cite %v at %q", c.name, v, c.rule, c.cite, c.at)
		}
		if (v.Rule != "") == (v.Text == "") {
			t.Errorf("%s: rule %q with text %q", c.name, v.Rule, v.Text)
		}
	}
	// A timed entry goes to the timed-decision check and is never cited.
	var calls []escTestCall
	v := escFirst(escRecord{Header: "## S50 timed", Status: "RESOLVED", Timed: "DP-50-1"}, escTestAsk(map[string]escTimed{"ENTRY": escTestReleased}, &calls), false)
	if !v.Released || v.Rule != "" || v.Cite || len(calls) != 1 {
		t.Errorf("a released timed entry: %+v, %d call(s)", v, len(calls))
	}
}

func TestEscCited(t *testing.T) {
	rec := escRecord{Header: "## S50 entry", Status: "RESOLVED"}
	waiting := escVerdict{Cite: true, Quote: "ship the blue widget now", At: "2030-01-02T01:00:05Z"}
	cases := []struct {
		name   string
		ans    steer.CiteAnswer
		given  bool
		rule   string
		report string
	}{
		{"a match", steer.CiteAnswer{Answer: "MATCH x", Report: "cite: scanned 1"}, true, "", "cite: scanned 1"},
		{"no match", steer.CiteAnswer{Exit: 1, Answer: steer.CiteNoMatch, Report: "cite: scanned 2", Notes: []string{"cite: scanned 2"}}, true, escRuleUnsaid, "cite: scanned 2"},
		{"no records", steer.CiteAnswer{Exit: 1, Answer: steer.CiteNoRecords}, true, escRuleUnsaid, ""},
		{"pruned", steer.CiteAnswer{Exit: 1, Answer: steer.CitePruned}, true, escRuleUnsaid, ""},
		{"an unreadable time", steer.CiteAnswer{Exit: 1, Answer: steer.CiteUnparseableAt}, true, escRuleUnsaid, ""},
		{"under the floor", steer.CiteAnswer{Exit: 1, Answer: steer.CiteShort}, true, escRuleShort, ""},
		{"could not be put", steer.CiteAnswer{Exit: 2, Notes: []string{"a member cannot be read"}}, true, escRuleUnverifiable, ""},
		{"an exit nobody defined", steer.CiteAnswer{Exit: 7}, true, escRuleUnverifiable, ""},
		{"no answer for the pair", steer.CiteAnswer{}, false, escRuleUnverifiable, ""},
	}
	for _, c := range cases {
		v := escCited(rec, waiting, c.ans, c.given)
		if v.Rule != c.rule || v.Report != c.report || v.Cite {
			t.Errorf("%s: got rule %q report %q cite %v; want %q %q", c.name, v.Rule, v.Report, v.Cite, c.rule, c.report)
		}
	}
}

func TestEscGateExit(t *testing.T) {
	pass, unsaid, cannot := escVerdict{}, escVerdict{Rule: escRuleUnsaid}, escVerdict{Rule: escRuleUnverifiable}
	cases := []struct {
		name       string
		verdicts   []escVerdict
		relabelled int
		want       int
	}{
		{"nothing in scope", nil, 0, 0},
		{"all answered", []escVerdict{pass, pass}, 0, 0},
		{"one refused", []escVerdict{pass, unsaid}, 0, 1},
		{"one could not be checked", []escVerdict{pass, cannot}, 0, 2},
		{"one could not be checked beside a refusal", []escVerdict{cannot, unsaid}, 0, 1},
		{"a relabel alone", []escVerdict{pass}, 1, 1},
		{"a relabel beside one that could not be checked", []escVerdict{cannot}, 1, 1},
	}
	for _, c := range cases {
		if got := escGateExit(c.verdicts, c.relabelled); got != c.want {
			t.Errorf("%s: exit %d, want %d", c.name, got, c.want)
		}
	}
}

func TestEscCommittedHard(t *testing.T) {
	hardField := escTestStatus + "HARD_BLOCK"
	ownField := escTestStatus + "DECIDED_AUTONOMOUSLY"
	patch := func(lines ...string) []string {
		return append([]string{escPatchMark, "diff --git a/p b/p", "--- a/p", "+++ b/p", "@@ -1,3 +1,3 @@"}, lines...)
	}
	cases := []struct {
		name    string
		current []string
		history []string
		want    map[string]bool
	}{
		{"added as hard", []string{"## S50 a", ownField}, patch("+## S50 a", "+"+hardField), map[string]bool{"## S50 a": true}},
		{"hard in the unchanged lines of a later patch", []string{"## S50 a", ownField},
			append(patch(" ## S50 a", "-"+hardField, "+"+ownField), patch("+## S50 a", "+"+ownField)...), map[string]bool{"## S50 a": true}},
		{"never hard", []string{"## S50 a", ownField}, patch("+## S50 a", "+"+ownField), map[string]bool{}},
		{"hard with tabs before the token", []string{"## S50 a"}, patch("+## S50 a", "+**S"+"tatus:**\t HARD_BLOCK"), map[string]bool{"## S50 a": true}},
		{"a status behind a dash is no field", []string{"## S50 a"}, patch("+## S50 a", "+- "+hardField), map[string]bool{}},
		{"a hard status of another entry in the same patch", []string{"## S50 a", "## S50 b"}, patch("+## S50 a", "+"+ownField, "+## S50 b", "+"+hardField), map[string]bool{"## S50 b": true}},
		{"the heading is forgotten at a hunk", []string{"## S50 a"}, patch("+## S50 a", "@@ -9,2 +9,2 @@", "+"+hardField), map[string]bool{}},
		{"the heading is forgotten at a commit", []string{"## S50 a"}, append(patch("+## S50 a"), append([]string{escPatchMark}, "+"+hardField)...), map[string]bool{}},
		{"held twice now", []string{"## S50 a", "text", "## S50 a  "}, patch("+## S50 a", "+"+hardField), map[string]bool{"## S50 a": false}},
		{"added twice in one patch", []string{"## S50 a"}, patch("+## S50 a", "+"+hardField, "+## S50 a", "+"+ownField), map[string]bool{"## S50 a": false}},
		{"added once in each of two patches", []string{"## S50 a"}, append(patch("+## S50 a", "+"+hardField), patch("+## S50 a", "+"+ownField)...), map[string]bool{"## S50 a": true}},
		{"a level-three heading", []string{"### S50 a"}, patch("+### S50 a\r", "+"+hardField), map[string]bool{"### S50 a": true}},
		{"a level-four heading opens nothing", []string{"#### S50 a"}, patch("+#### S50 a", "+"+hardField), map[string]bool{}},
	}
	for _, c := range cases {
		got := escCommittedHard(c.current, c.history)
		if len(got) != len(c.want) {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
			continue
		}
		for h, single := range c.want {
			if v, ok := got[h]; !ok || v != single {
				t.Errorf("%s: got %v, want %v", c.name, got, c.want)
			}
		}
	}
	rows := []escAutonomousRow{{Header: "## S50 a \t", Line: 1}, {Header: "## S50 b", Line: 5}, {Header: "## S50 c", Line: 9}}
	got := escRelabelled(rows, map[string]bool{"## S50 a": true, "## S50 b": false})
	if len(got) != 1 || got[0].Line != 1 {
		t.Errorf("relabelled: %+v, want the one heading held once", got)
	}
}
