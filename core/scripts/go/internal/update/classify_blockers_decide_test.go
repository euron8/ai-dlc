package update

import (
	"strings"
	"testing"

	"ai-dlc/internal/base"
)

func TestClassifyBlockersText(t *testing.T) {
	ranL, ranC := ClassifyAnswer[ClassifyLayer]{State: ClassifyRan}, ClassifyAnswer[ClassifyDrift]{State: ClassifyRan}
	missing := ClassifyLayer{Status: ClassifyVerdictMissing, Entry: ".claude/skills/ai-dlc/extensions/a.md", Hard: true, Clause: "LC-E1", Digest: "ab12", Read: "unrecorded"}
	rows := ranL
	rows.Rows = []ClassifyLayer{missing, missing, {Status: "OVERRIDE-OK", Entry: "x"}, {Status: "HARD-OVERRIDE-DRIFT-SECTION", Entry: "o.md", Hard: true, Clause: "c", Digest: "d", Read: "r"}}
	drift := ranC
	drift.Rows = []ClassifyDrift{{Status: "HARD-CORE-BEHIND", Core: "core/rules/a.md", Hard: true}, {Status: "CORE-AT-THEIRS", Core: "core/rules/b.md"}}
	refused := ranL
	refused.Refusals = []ClassifyRefusal{{Detector: "layers", Cause: "unreadable", Text: "contract"}}
	refused.Rows = rows.Rows[3:]
	for _, c := range []struct {
		name       string
		l          ClassifyAnswer[ClassifyLayer]
		d          ClassifyAnswer[ClassifyDrift]
		after      bool
		same       bool
		want, none []string
		lines      int
	}{
		{"clean", ranL, ranC, false, false, []string{"0 HARD blockers.\n"}, nil, 1},
		{"rows", rows, drift, false, false, []string{
			"HARD-LAYER-ADJUDICATION-MISSING  .claude/skills/ai-dlc/extensions/a.md [adjudication-key clause=LC-E1 subject_digest=ab12 read=unrecorded]\n",
			"HARD-CORE-BEHIND                 rules/a.md\n", "HARD-OVERRIDE-DRIFT-SECTION      o.md\n", "\nCORE-AT-THEIRS "}, []string{"0 HARD", "OVERRIDE-OK"}, 4},
		{"at theirs after a write is no news", ranL, drift, true, false, nil, []string{"CORE-AT-THEIRS"}, 1},
		{"same commit", ranL, ranC, false, true, []string{"0 HARD blockers.\nDRIFT-RANGE-DEGENERATE "}, nil, 2},
		{"refused, with a row", refused, ranC, false, false, []string{"DETECTOR-REFUSED ", "layers could not finish (unreadable: contract)", "o.md\n"}, []string{"0 HARD"}, 2},
		{"never run, nothing said", ranL, ClassifyAnswer[ClassifyDrift]{}, false, false, []string{"DETECTOR-REFUSED ", "core-drift could not finish"}, []string{"0 HARD"}, 1},
	} {
		a := classifyBlockersOf(c.l, c.d, c.after, c.same)
		got := ClassifyBlockersText(a)
		for _, s := range c.want {
			if !strings.Contains(got, s) {
				t.Errorf("%s: no %q in\n%s", c.name, s, got)
			}
		}
		for _, s := range c.none {
			if strings.Contains(got, s) {
				t.Errorf("%s: %q in\n%s", c.name, s, got)
			}
		}
		if n := strings.Count(got, "\n"); n != c.lines {
			t.Errorf("%s: %d lines\n%s", c.name, n, got)
		}
	}
	if got := ClassifyBlockersText(ClassifyAnswer[ClassifyBlocker]{}); strings.Contains(got, "0 HARD") || !strings.Contains(got, "DETECTOR-REFUSED") {
		t.Errorf("an answer never made reads %q", got)
	}
}

func TestClassifyLayerKeyNeverNamesHalf(t *testing.T) {
	if got := (ClassifyLayer{Status: ClassifyVerdictMissing, Clause: "c", Read: "r"}).Key(); got != "[adjudication-key missing]" {
		t.Error(got)
	}
}

func TestClassifyBlockersPrintsARunnableCommand(t *testing.T) {
	r := ClassifyRefs{Dist: DistOpen(base.World{}, "/c lone"), Base: "aaaa", Theirs: "bbbb"}
	stopped := ClassifyAnswer[ClassifyLayer]{}
	ran := ClassifyAnswer[ClassifyDrift]{State: ClassifyRan}
	got := ClassifyBlockersText(ClassifyBlockers(base.World{}, r, ClassifyBlockersInput{Layers: &stopped, Core: &ran}))
	if !strings.Contains(got, "Ask it alone: `scripts/ai-dlc/go/ai-dlc-update classify --only layers --base aaaa --theirs bbbb --dist '/c lone'`\n") {
		t.Error(got)
	}
}
