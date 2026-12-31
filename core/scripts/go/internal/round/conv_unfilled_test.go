package round

import (
	"os"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
)

// A pass that leaves the taught placeholder in resolves_divergence declares no record: arm H still asks for the
// repair record of the pass before it. One that names a record is not asked.
func TestConvArmHPlaceholder(t *testing.T) {
	const missing = "no repair record for pass 1"
	for _, c := range []struct {
		name, line string
		asks       bool
	}{
		{"no line", "note: x", true},
		{"the placeholder", "resolves_divergence: <path to the resolution record> # ONLY on the verification pass", true},
		{"a record", "resolves_divergence: docs/planning-artifacts/s5/prd-resolution-p1.md", false},
	} {
		w, _ := basetest.World(t)
		convHTestSeries(t, w, convHTestAfter)
		convTestPut(t, w, convHTestDir+"prd-adversarial-p2.md", convTestPass("verdict: EXIT_CONDITION_MET", "findings_critical: 0", "findings_major: 1", c.line))
		r := convTestOpen(t, w, convModeFull, "--series", convHTestDir+"prd-adversarial-")
		if len(r.passes) != 2 || r.passes[1].Major != "1" {
			t.Fatalf("%s: the series was not read: %+v", c.name, r.passes)
		}
		if res := r.convArmH(); res != nil {
			t.Fatalf("%s: %+v", c.name, *res)
		}
		if seen := convHTestSeen(r); strings.Contains(seen, missing) != c.asks {
			t.Errorf("%s: asked for the record: %v, want %v\n%s", c.name, !c.asks, c.asks, seen)
		}
	}
}

// The merge asks the same of each shard as the check of one shard does.
func TestMergeAdvLoopHeaderPlaceholder(t *testing.T) {
	for _, c := range []struct{ name, artifact, want string }{
		{"filled in", "docs/x.md", ""},
		{"the placeholder", "<path of the artifact you reviewed>", "s/1.md declares artifact '<path"},
	} {
		data := []byte(mergeAdvHdrTestShard(t, "artifact: ART", "artifact: "+c.artifact))
		s := mergeAdvLoopShard{Key: "1", Path: "s/1.md", ID: "toolu_x", Data: data, Parsed: mergeAdvHdrParse(data, "stories", "")}
		v, refusal := mergeAdvLoopHeader(&mergeAdvLoopSum{}, s, MergeAdvAxisConvergence, "the ledger")
		if v.Major.Text != "1" || c.want == "" && refusal != "" || !strings.HasPrefix(refusal, c.want) {
			t.Errorf("%s: %q, want %q (%+v)", c.name, refusal, c.want, v)
		}
	}
}

// Only arm H takes a placeholder for no record. A value that opens as one and ends in the name of a record still
// names it, so the after-state of that record is judged.
func TestConvStatePlaceholderNamesRecord(t *testing.T) {
	basetest.Beside(t)
	for _, c := range []struct{ line, state string }{
		{"x-resolution-p2.md", "UNFILLED"},
		{"<s7>/x-resolution-p2.md", "UNFILLED"},
		// p3 ran past the hard block p2 and declares no record: that is a stop, and no record is waiting to be filled in.
		{"<path to the resolution record>", "DIVERGENT"},
	} {
		s := convSceneNew(t)
		s.pass(1, "EXIT_CONDITION_NOT_MET", 1, 0, "a")
		s.pass(2, "DIVERGENT_HARD_BLOCK", 2, 0, "b")
		s.rec("CUT_SCOPE", 2, "b", "e")
		s.pass(3, "DIVERGENT_HARD_BLOCK", 1, 0, "c", "resolves_divergence: "+c.line)
		s.rec("CUT_SCOPE", 3, "c", "d")
		s.approves(2, 3)
		s.want(c.line, c.state)
		if c.state == "UNFILLED" {
			continue
		}
		const fix = "still holds the taught placeholder, so it names no record. Fix: write `resolves_divergence: x-resolution-p2.md` there, the record for x-adversarial-p2.md."
		if g := s.gate(); !strings.Contains(g.failText, fix) || !strings.Contains(" "+convSceneArms(g.findings)+" ", " f ") {
			t.Errorf("%s: the gate says %s", c.line, g.failText)
		}
		if err := os.Remove(s.recAt(2)); err != nil {
			t.Fatal(err)
		}
		if g := s.gate(); !strings.Contains(g.failText, "Fix: write the record for x-adversarial-p2.md, its name ending `-resolution-p2.md`, and its file name there.") {
			t.Errorf("%s, no record: the gate says %s", c.line, g.failText)
		}
	}
}
