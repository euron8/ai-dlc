package round

import (
	"errors"
	"testing"

	"ai-dlc/internal/base"
)

// The texts that are matched keep matching when the name in them is quoted, and a text quoted whole does not.
func TestQuotedNamesStillMatch(t *testing.T) {
	name := "/d/" + pathlineName
	loop := "lstat " + base.ShownName(name) + ": " + mergePathLoopText
	if !mergePathGone(errors.New(loop)) {
		t.Errorf("a loop of links is not read as gone: %q", loop)
	}
	if whole := base.ShownName("lstat " + name + ": " + mergePathLoopText); mergePathGone(errors.New(whole)) {
		t.Errorf("a text quoted whole is read by how it ends: %q", whole)
	}
	held := "lock " + base.ShownName(name) + ": this process already holds it"
	if !mergeGate3Held(held) {
		t.Errorf("a held lock is not read as held: %q", held)
	}
	if whole := base.ShownName("lock " + name + ": this process already holds it"); mergeGate3Held(whole) {
		t.Errorf("a text quoted whole is read as a held lock: %q", whole)
	}
	next := "next: " + mergeCommand(MergeGateTransitionVerb, "1.1", "3") + " x"
	if !mergeGate3IsOf(next, "1.1") || mergeGate3IsOf(mergeReviewRefusedLine(base.ShownName(name), "lead"), "1.1") {
		t.Errorf("gate 3 of a story is misread: %q", next)
	}
}
