package round

import (
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
)

// mergeAdvHdrTestShard is a sound shard with one MAJOR finding; each edit is an old text and its new one.
func mergeAdvHdrTestShard(t *testing.T, edits ...string) string {
	t.Helper()
	s := strings.Join([]string{
		"# Shard",
		"<!-- " + mergeAdvBlockOpen,
		"skill: bmad-review",
		"mode: sharded",
		"lead_role: lead",
		"invoked_at: 2030-01-02T03:04:05Z",
		"findings_critical: 0",
		"findings_major: 1",
		"findings_minor: 0",
		"verdict: EXIT_CONDITION_MET",
		"artifact: ART",
		"artifact_sha: SHA",
		mergeAdvBlockClose + " -->",
		"",
		"## Findings",
		"",
		"### F-1 — MAJOR — a title",
		"stories: 1",
		"quote: some text",
		"",
		"## Notes",
		"text",
		"",
	}, "\n")
	for i := 0; i+1 < len(edits); i += 2 {
		if !strings.Contains(s, edits[i]) {
			t.Fatalf("the shard holds no %q", edits[i])
		}
		s = strings.Replace(s, edits[i], edits[i+1], 1)
	}
	return s
}

const mergeAdvHdrTestFinding = "### F-1 — MAJOR — a title\nstories: 1\n"

// Must-not 1, 4, 13: each header refusal, and the nearest shard that is let through.
func TestMergeAdvHdrCheck(t *testing.T) {
	verdict, major := "verdict: EXIT_CONDITION_MET", "findings_major: 1"
	at, end := "2030-01-02T03:04:05Z", "## Notes\ntext\n"
	for _, c := range []struct {
		name, axis string
		edits      []string
		want       string // "" passes
	}{
		{name: "sound"},
		{name: "no block", edits: []string{mergeAdvBlockOpen, "x"}, want: "carries 0 provenance block opening(s) and 1 closing(s); a shard carries exactly one block"},
		{name: "two openings", edits: []string{mergeAdvBlockOpen, mergeAdvBlockOpen + "\n" + mergeAdvBlockOpen}, want: "carries 2 provenance block opening(s) and 1 closing(s)"},
		{name: "count not a number", edits: []string{major, "findings_major: one"}, want: "does not declare integer findings_critical and findings_major"},
		{name: "count with a comment", edits: []string{major, major + " # one"}},
		{name: "comment with no blank before it", edits: []string{major, major + "#x"}, want: "does not declare integer"},
		{name: "critical with a leading zero", edits: []string{"findings_critical: 0", "findings_critical: 00"}, want: "declares findings_critical=00; a count is written without leading zeros"},
		{name: "major with a leading zero", edits: []string{major, "findings_major: 01"}, want: "declares findings_major=01; a count is written without leading zeros"},
		{name: "prior scope with a leading zero", edits: []string{major, major + "\nfindings_critical_prior_scope: 00"}, want: "declares findings_critical_prior_scope=00; a count is written without leading zeros"},
		{name: "underived with a leading zero", edits: []string{major, major + "\nfindings_major_underived: 01"}, want: "declares findings_major_underived=01; a count is written without leading zeros"},
		{name: "minor with a leading zero", edits: []string{"findings_minor: 0", "findings_minor: 010"}, want: "declares findings_minor=010; a count is written without leading zeros"},
		{name: "a zero inside and at the end of a count", edits: []string{"findings_minor: 0", "findings_minor: 100"}},
		{name: "count too long to be a number", edits: []string{major, "findings_major: 99999999999999999999"}, want: "declares findings_major_underived=0 above findings_major=99999999999999999999"},
		{name: "prior scope above", edits: []string{major, major + "\nfindings_critical_prior_scope: 1"}, want: "declares findings_critical_prior_scope=1 above findings_critical=0"},
		{name: "prior scope equal", edits: []string{major, major + "\nfindings_critical_prior_scope: 0"}},
		{name: "underived above", edits: []string{major, major + "\nfindings_major_underived: 2"}, want: "declares findings_major_underived=2 above findings_major=1"},
		{name: "underived equal", edits: []string{major, major + "\nfindings_major_underived: 1"}},
		{name: "no verdict", edits: []string{verdict, "x: y"}, want: "declares verdict '<none>', not one of"},
		{name: "a template's verdict", edits: []string{verdict, "verdict: <EXIT_CONDITION_MET|EXIT_CONDITION_NOT_MET>"}, want: "declares verdict 'EXIT_CONDITION_MET_EXIT_CONDITION_NOT_MET', not one of"},
		{name: "a verdict spelled loosely", edits: []string{verdict, "verdict: exit condition not met."}},
		{name: "a letter of another alphabet is no letter of a verdict", edits: []string{verdict, "verdict: exit_condition_met \u017f"}},
		{name: "elicitation with a verdict", axis: MergeAdvAxisElicitation, edits: []string{"bmad-review", "bmad-advanced-elicitation"}, want: "declares a verdict; an elicitation shard carries none"},
		{name: "elicitation", axis: MergeAdvAxisElicitation, edits: []string{"bmad-review", "bmad-advanced-elicitation", verdict, "x: y"}},
		{name: "elicitation of another skill", axis: MergeAdvAxisElicitation, edits: []string{verdict, "x: y"}, want: "declares skill 'bmad-review'; an elicitation shard runs bmad-advanced-elicitation"},
		{name: "a start with no seconds", edits: []string{at, "2030-01-02T03:04Z"}, want: "invoked_at '2030-01-02T03:04Z' is not ISO 8601 UTC"},
		{name: "a start with a fraction", edits: []string{at, "2030-01-02T03:04:05.123Z"}},
		{name: "no mode", edits: []string{"mode: sharded", "x: y"}, want: "declares no mode"},
		{name: "a placeholder role", edits: []string{"lead_role: lead", "lead_role: <role>"}, want: "declares lead_role '<role>', an unfilled template placeholder"},
		{name: "a placeholder artifact", edits: []string{"artifact: ART", "artifact: <path of the artifact you reviewed> # what"}, want: "declares artifact '<path of the artifact you reviewed>', an unfilled template placeholder; write the path of what the shard reviewed"},
		{name: "no artifact", edits: []string{"artifact: ART\n", ""}},
		{name: "a placeholder record", edits: []string{major, major + "\nresolves_divergence: <path to the resolution record>"}, want: "declares resolves_divergence '<path to the resolution record>', an unfilled template placeholder; write the path of the resolution record, or delete the line"},
		{name: "a record", edits: []string{major, major + "\nresolves_divergence: docs/r.md"}},
		{name: "fewer findings than declared", edits: []string{mergeAdvHdrTestFinding, ""}, want: "declares 0 CRITICAL / 1 MAJOR but its ## Findings section heads 0 CRITICAL / 0 MAJOR findings"},
		{name: "a finding outside the section", edits: []string{"## Notes\n", "## Notes\n### F-2 — MAJOR\n"}},
		{name: "a finding inside a fence", edits: []string{end, "```\n### F-2 — MAJOR\n```\n"}},
		{name: "a heading with no severity", edits: []string{"\n## Notes", "\n### F-2 (major)\n## Notes"}, want: ":21 is a `### ` heading under `## Findings` with no severity word"},
		{name: "a deeper heading with no severity", edits: []string{"\n## Notes", "\n#### F-2 (major)\n## Notes"}},
		{name: "a finding with no id", edits: []string{"### F-1 — MAJOR — a title", "### MAJOR — a title"}, want: ":17 is a MAJOR finding heading from which no finding id is derived"},
		{name: "a finding with no id, elicitation", axis: MergeAdvAxisElicitation, edits: []string{"bmad-review", "bmad-advanced-elicitation", verdict, "x: y", "### F-1 — MAJOR — a title", "### MAJOR — a title"}},
		{name: "a minor finding with no id", edits: []string{"\n## Notes", "\n### NIT: x\n## Notes"}},
		{name: "a repeated id", edits: []string{"\n## Notes", "\n### **F-1.** — MINOR\n## Notes"}, want: ":21 repeats finding id F-1 of the heading at line 17"},
		{name: "a second id", edits: []string{"\n## Notes", "\n### **F-2.** — MINOR\n## Notes"}},
		{name: "an open fence", edits: []string{end, "## Notes\n~~~\n```\n"}, want: ":22 opens a fence that is still open at end of file"},
		{name: "a closed fence", edits: []string{end, "## Notes\n~~~\n```\n~~~\n"}},
		{name: "another shard's heading", edits: []string{end, "## Shard: story 4\n## Shard: story 3\n"}, want: ":22 is a `## Shard: ` heading, which J3 (`round converge`) reads as shard file 3.md, not this shard's own 4.md"},
		{name: "its own heading", edits: []string{end, "## Shard: story 04\n"}},
		{name: "a marker with another count", edits: []string{end, "seat-complete: s findings=2\n"}, want: "ends in 'seat-complete: ... findings=2' but its ## Findings section heads 1 finding(s)"},
		{name: "a marker with no count", edits: []string{end, "seat-complete: s\n"}, want: "ends in 'seat-complete: ... findings=-'"},
		{name: "a marker's count is compared as written", edits: []string{end, "seat-complete: s findings=01\n"}, want: "findings=01'"},
		{name: "a marker", edits: []string{end, "seat-complete: s findings=1 \n \t\n"}},
		{name: "a marker that is not last", edits: []string{end, "seat-complete: s findings=2\ntext\n"}},
		{name: "a line ends at its first zero byte", edits: []string{"### F-1 — MAJOR", "### F-1 \x00MAJOR"}, want: "heads 0 CRITICAL / 0 MAJOR findings"},
	} {
		axis := mergeAdvHdrOr(c.axis, MergeAdvAxisConvergence)
		data := []byte(mergeAdvHdrTestShard(t, c.edits...))
		got := mergeAdvHdrCheck(mergeAdvHdrParse(data, "stories", ""), data, "d/04.md", axis)
		switch {
		case c.want == "" && got != "":
			t.Errorf("%s: refused: %s", c.name, got)
		case c.want != "" && !strings.HasPrefix(got, "d/04.md"), !strings.Contains(got, c.want):
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

// Must-not 13: of two defects the one the merge names first is printed.
func TestMergeAdvHdrOrder(t *testing.T) {
	steps := []string{"verdict: EXIT_CONDITION_MET", "x: y", "mode: sharded", "z: y", "findings_major: 1", "findings_major: 2",
		"\n## Notes", "\n### x\n## Notes", "### F-1 — MAJOR", "### MAJOR"}
	want := []string{"declares verdict", "declares no mode", "but its ## Findings section", "no severity word", "no finding id is derived"}
	for i, w := range want {
		data := []byte(mergeAdvHdrTestShard(t, steps[2*i:]...))
		if got := mergeAdvHdrCheck(mergeAdvHdrParse(data, "stories", ""), data, "4.md", MergeAdvAxisConvergence); !strings.Contains(got, w) {
			t.Errorf("step %d: %q, want %q", i, got, w)
		}
	}
}

// Must-not 1: the values a merge sums, with the defaults filled in.
func TestMergeAdvHdrCore(t *testing.T) {
	v, refusal := mergeAdvHdrCore(mergeAdvHdrParse([]byte(mergeAdvHdrTestShard(t, "findings_critical: 0", "findings_critical: 2", "EXIT_CONDITION_MET", "divergent-hard-block", "findings_minor: 0\n", "")), "stories", ""), "4.md", MergeAdvAxisConvergence)
	if refusal != "" || v.Critical.N != 2 || v.Critical.Text != "2" || v.PriorScope.N != 2 || v.Major.N != 1 || v.Underived.N != 0 || !v.Underived.Fits ||
		v.Minor.N != 0 || !v.Minor.Fits || !v.Divergent || v.Verdict != "DIVERGENT_HARD_BLOCK" || v.InvokedAt != "2030-01-02T03:04:05Z" {
		t.Errorf("%+v %q", v, refusal)
	}
}

// Must-not 13: the three answers as a caller reads them, in both layouts.
func TestMergeAdvCheckHeader(t *testing.T) {
	for _, opts := range [][]basetest.Option{nil, {basetest.Installed()}} {
		w, c := basetest.World(t, opts...)
		sound := []byte(mergeAdvHdrTestShard(t))
		if r := MergeAdvCheckHeader(w, "4.md", sound, MergeAdvAxisConvergence); r.Exit != 0 || c.Stdout() != "" {
			t.Errorf("sound: %+v %q", r, c.Stdout())
		}
		r := MergeAdvCheckHeader(w, "4.md", sound, MergeAdvAxisElicitation)
		want := "4.md declares a verdict; an elicitation shard carries none"
		if r.Exit != 1 || r.Values["refused"] != want || c.Stdout() != "REFUSED: "+want+"\n" {
			t.Errorf("refused: %+v %q", r, c.Stdout())
		}
		if r := MergeAdvCheckHeader(w, "4.md", []byte{}, MergeAdvAxisConvergence); r.Exit != 1 {
			t.Errorf("an empty file: %+v", r)
		}
		for _, r := range []int{MergeAdvCheckHeader(w, "4.md", sound, "both").Exit, MergeAdvCheckHeader(w, "", sound, MergeAdvAxisConvergence).Exit,
			MergeAdvCheckHeader(w, "4.md", nil, MergeAdvAxisConvergence).Exit} {
			if r != 2 {
				t.Errorf("a question that cannot be asked: exit %d", r)
			}
		}
	}
}
