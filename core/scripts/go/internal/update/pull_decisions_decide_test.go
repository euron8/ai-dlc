package update

import (
	"strings"
	"testing"
)

// A block written anew has one row, whatever of it changed; the rows of other files, and those of no block, stay.
func TestPullDecisionsOfABlock(t *testing.T) {
	block := func(kind, path, digest, verdict string) ApplyDecision {
		return ApplyDecision{Kind: kind, Path: path, Digest: digest, Decider: "model", Verdict: verdict, Evidence: pullBlockSay + "b1. x"}
	}
	hunk := ApplyDecision{Kind: keyConflictHunk, Path: "a", Digest: "h", Decider: "model", Verdict: "ours", Evidence: "x"}
	text, err := pullDecisionsAdd(nil, []ApplyDecision{hunk, block(keyBlend, "a", "1", "blend"), block(pullJudgment, "a", "-", "decided"), block(keyBlend, "b", "2", "blend")})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name string
		add  []ApplyDecision
		want string
	}{
		{"another kind", []ApplyDecision{block(keyClassifyConflict, "a", "3", "take-theirs")}, "a ours, b blend, a take-theirs"},
		{"the same block, another side", []ApplyDecision{block(keyBlend, "a", "1", "keep-ours")}, "a ours, a keep-ours, b blend"},
		{"two blocks of one file", []ApplyDecision{block(keyBlend, "a", "1", "blend"), block(keyBlend, "a", "4", "blend")}, "a ours, a blend, b blend, a blend"},
		{"a judgment decided anew", []ApplyDecision{block(pullJudgment, "a", "-", "take-theirs"), block(keyBlend, "a", "1", "blend")}, "a ours, a blend, b blend, a take-theirs"},
		{"a judgment that stands", []ApplyDecision{block(pullJudgment, "a", "-", "decided")}, "a ours, a decided, b blend"},
		{"a row of no block", []ApplyDecision{{Kind: "register", Path: "a", Digest: "-", Decider: "model", Verdict: "y", Evidence: "x"}}, "a ours, a blend, a decided, b blend, a y"},
	} {
		got, err := pullDecisionsAdd(text, c.add)
		if err != nil {
			t.Fatal(err)
		}
		var rows []string
		for _, l := range strings.Split(string(got), "\n")[1:] {
			if d, ok := ApplyDecisionParse(l); ok {
				rows = append(rows, d.Path+" "+d.Verdict)
			}
		}
		if have := strings.Join(rows, ", "); have != c.want {
			t.Errorf("%s: %q, want %q", c.name, have, c.want)
		}
	}
}
