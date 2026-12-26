package round

import (
	"strings"
	"testing"
)

func TestConvTerminal(t *testing.T) {
	rows := []struct {
		name string
		f    convTerminalFacts
		want string // a part the finding holds; "" for no finding
	}{
		{"met", convTerminalFacts{File: "p3.md", Verdict: convVerdictMet}, ""},
		{"met with scope grown", convTerminalFacts{File: "p3.md", Verdict: convVerdictMet, ScopeGrew: 2}, ""},
		{"divergent", convTerminalFacts{File: "p3.md", Verdict: convVerdictDivergent}, "resolves_divergence"},
		{"divergent under a live stall", convTerminalFacts{File: "p3.md", Verdict: convVerdictDivergent, StallLive: true}, "resolves_divergence"},
		{"no verdict", convTerminalFacts{File: "p3.md"}, "no verdict at all"},
		{"no verdict under a live ceiling", convTerminalFacts{File: "p3.md", CeilingLive: true}, "no verdict at all"},
		{"not met", convTerminalFacts{File: "p3.md", Verdict: convVerdictNotMet}, "run another pass"},
		{"not met, stalled", convTerminalFacts{File: "p3.md", Verdict: convVerdictNotMet, StallLive: true}, ""},
		{"not met, ceiling", convTerminalFacts{File: "p3.md", Verdict: convVerdictNotMet, CeilingLive: true}, ""},
		{"not met, scope grew", convTerminalFacts{File: "p3.md", Verdict: convVerdictNotMet, ScopeGrew: 1}, "1 pass(es)"},
		{"not met, scope grew, stalled", convTerminalFacts{File: "p3.md", Verdict: convVerdictNotMet, ScopeGrew: 1, StallLive: true}, ""},
		{"a word outside the three", convTerminalFacts{File: "p3.md", Verdict: "ALMOST"}, "with ALMOST"},
	}
	for _, row := range rows {
		got := convTerminal(row.f)
		switch {
		case row.want == "" && got != "":
			t.Errorf("%s: finding %q, want none", row.name, got)
		case row.want != "" && !strings.Contains(got, row.want):
			t.Errorf("%s: finding %q, want one holding %q", row.name, got, row.want)
		case row.want != "" && !strings.Contains(got, "p3.md"):
			t.Errorf("%s: the finding does not name the pass: %q", row.name, got)
		case row.want != "" && !strings.Contains(got, "Fix: "):
			t.Errorf("%s: the finding carries no fix: %q", row.name, got)
		}
	}
}
