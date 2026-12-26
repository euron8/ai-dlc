package round

import (
	"reflect"
	"strings"
	"testing"
)

func joinContractTestTell(text string, recordMode bool) joinContractReport {
	rows := joinContractCheck([]joinFile{joinContractTestFile("f.md", text)}, recordMode, joinContractTestKey)
	return joinContractTell(rows, recordMode, func(cite string) string { return "<" + cite + ">" })
}

func TestJoinContractTellRefusals(t *testing.T) {
	for _, c := range []struct{ label, text, want string }{
		{"set aside", "\n### F-1 — MAJOR\n- disposition: repaired\n- claim now asserted: not required\n",
			"f.md:2: the F-1 — MAJOR entry is dispositioned repaired while its claim sets part of the fix aside as outside the shard or not required, and names no hand-off; a fix that lies outside your files is a second entry, disposition escalated, carrying the same source: token"},
		{"no disposition", "### F-1\n- edit: n/a\n",
			"f.md: the F-1 entry carries an 'edit:' line and no 'disposition:' line, so no check reads it; every entry that edits is dispositioned (team-roles/remediator.md), and a renamed key ('outcome:', 'status:') is not the field"},
		{"another word", "### F-1\n- disposition: done\n",
			"f.md: the F-1 entry is dispositioned 'done', which is none of repaired|escalated|skipped|not-reproduced|operator-ruling; any other value is read by no check"},
		{"dangling", "### F-1\n- disposition: escalated\n- supersedes: 01.md F-9\n",
			"f.md: the F-1 entry's 'supersedes: 01.md F-9' names no earlier escalation in this record; copy it from the tail of that escalation's ESCALATED: line, which must precede it"},
	} {
		if r := joinContractTestTell(c.text, true); !reflect.DeepEqual(r.Refusals, []string{c.want}) {
			t.Errorf("%s: %q", c.label, r.Refusals)
		}
	}
}

// The report stands beside a refusal, and an open escalation or a gap fill refuses nothing.
func TestJoinContractTellReport(t *testing.T) {
	r := joinContractTestTell(joinContractTestSup, true)
	if len(r.Refusals) != 1 || r.EscN != 3 || r.EscX != 1 || r.Entries != 5 {
		t.Errorf("counts: %+v", r)
	}
	if want := []string{"ESCALATED: 01.md F-1", "ESCALATED: 01.md S-2", "ESCALATED: 01.md S-3"}; !reflect.DeepEqual(r.Escalated, want) {
		t.Errorf("open: %q", r.Escalated)
	}
	if want := []string{"CHAIN: 01.md S-1 supersedes 01.md F-1", "CHAIN-OPEN: closes: named 01.md S-1 and left 01.md F-1 open; one closes: line per chain member (team-roles/remediator.md)"}; !reflect.DeepEqual(r.Chains, want) {
		t.Errorf("chains: %q", r.Chains)
	}

	r = joinContractTestTell("### A\n- disposition: escalated\n### B\n- disposition: escalated\n- supersedes: f.md A\n### C\n- disposition: escalated\n### D\n- disposition: repaired\n- closes: f.md C\n", true)
	if len(r.Refusals) != 0 || r.EscN != 1 || !reflect.DeepEqual(r.Escalated, []string{"ESCALATED: f.md B"}) ||
		!reflect.DeepEqual(r.Superseded, []string{"ESCALATED-SUPERSEDED: f.md A"}) || !reflect.DeepEqual(r.Closed, []string{"ESCALATED-CLOSED: f.md C"}) ||
		!reflect.DeepEqual(r.Settled, []string{"ESCALATED-SUPERSEDED: f.md A", "ESCALATED-CLOSED: f.md C"}) {
		t.Errorf("a chain and a closed one: %+v", r)
	}

	// An escalation that restates one under the same heading is itself still counted.
	r = joinContractTestTell("### A\n- disposition: escalated\n### A\n- disposition: escalated\n- supersedes: f.md A\n", true)
	if r.EscN != 1 || len(r.Escalated) != 1 || len(r.Superseded) != 1 {
		t.Errorf("two under one heading: %+v", r)
	}

	r = joinContractTestTell("### F-4\n- disposition: repaired\n- edit: a.md:3\n- claim now asserted: a gap fill\n", false)
	want := `GAPFILL: f.md F-4 -- repaired while its claim calls the fix a gap fill or offers it for veto; a rule the decision's own words do not state is the operator's, so this entry should be escalated with options and the artifact keep the decision's words (team-roles/remediator.md, "Applying such a decision")<a.md:3>`
	if len(r.Refusals) != 0 || !reflect.DeepEqual(r.Gaps, []string{want}) {
		t.Errorf("gap fill: %+v", r)
	}

	r = joinContractTestTell("<!-- shard: 02.md -->\n### F-1 — x\n- disposition: operator-ruling\n- ruling: DP-7-1\n", true)
	if want := (joinRulingCite{File: "f.md", Part: "02.md", Entry: "F-1 — x", Cite: "DP-7-1", ID: "F-1", Record: true}); len(r.Refusals) != 0 || !reflect.DeepEqual(r.Rulings, []joinRulingCite{want}) {
		t.Errorf("ruling: %+v", r.Rulings)
	}
	if strings.Contains(strings.Join(r.Refusals, ""), "REFUSED") {
		t.Error("a refusal carries the word itself")
	}
}
