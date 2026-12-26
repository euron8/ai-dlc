package round

import (
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// The tests of this package run over a stand-in for the convergence rule's reading: a label at the head of a list
// item. TestJoinRepairFieldNotBuilt puts the default back and asks for its answer.
func init() { joinRepairField = func() (joinHasField, error) { return joinTestField, nil } }

func joinTestField(label string, text []byte) bool {
	return strings.Contains("\n"+string(text), "\n- "+label+":")
}

func TestJoinRepairFieldNotBuilt(t *testing.T) {
	set := func(f func() (joinHasField, error)) {
		basetest.Alone(t)
		was := joinRepairField
		joinRepairField = f
		t.Cleanup(func() { joinRepairField = was })
	}
	const why = "unit D2, ConvRepairField) is not built"

	s := joinTestNew(t)
	if res, _, errs := s.join(); res.Exit != 0 {
		t.Fatalf("the scene joins with the reading in place: exit %d err %s", res.Exit, errs)
	}

	set(joinRepairFieldNone)
	s = joinTestNew(t)
	res, out, errs := s.join()
	if res.Exit != 2 || out != "" || !strings.Contains(errs, why) {
		t.Errorf("a join: exit %d out %s err %s", res.Exit, out, errs)
	}
	for _, p := range []string{s.slot + "/stories-repair-p1.md", record.JoinPlanPath(s.dir)} {
		if _, there, err := record.JoinLstat(s.w, p); there || err != nil {
			t.Errorf("%s was written (%v)", p, err)
		}
	}

	part := s.dir + "/1.md"
	a := JoinCheckPart(s.w, part, []byte(joinPartTestGood))
	if !strings.Contains(a.Fault, why) || len(a.Refusals) != 0 || strings.Contains(strings.Join(a.Lines, "\n"), "CHECK-PART:") {
		t.Errorf("a good part: %+v", a)
	}
	if res := JoinPart(s.w, []string{part}); res.Exit != 2 {
		t.Errorf("the part check: exit %d", res.Exit)
	}
	s.c.Stdout()
	s.c.Stderr()
	// A part refused on another ground stays refused, and is told what was not judged.
	joinPartTestPut(t, s.w, part, strings.Replace(joinPartTestGood, "disposition: repaired", "disposition: perhaps", 1))
	if res := JoinPart(s.w, []string{part}); res.Exit != 1 || !strings.Contains(s.c.Stderr(), why) {
		t.Errorf("a refused part: exit %d", res.Exit)
	}
}
