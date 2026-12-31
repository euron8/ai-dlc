package gate

import (
	"strings"
	"testing"

	"ai-dlc/internal/base"
)

// The spec rule answering pre-adoption skips no seats row: the row declares no such skip, so it runs and fails on a
// round with no seat file.
func TestArmsSeatsOwedRunsBeforeAdoption(t *testing.T) {
	w, _ := armsProject(t)
	w = atRoot(w, w.Root)
	put(t, w, outDir+"/pipeline-snapshot.md", "## Sprint Context\n- sprint_id: 7\n- validation_intensity: standard\n")
	early := func(w base.World, _ []string) base.Result {
		_, _ = w.Stdout.Write([]byte("before adoption\n"))
		return base.Result{Status: resSkip, Reason: skipPreAdoption}
	}
	ask := armsToyAsk
	ask.Step = closeStep
	o := armsWith(w, ask, armsToy(rowSeatsOwed()...), map[string]ruleFunc{ruleSeatsOwed: ruleFuncs[ruleSeatsOwed], ruleSpecAdoption: early})
	row, _ := o.row("20a")
	if row.Result != resFail || !strings.Contains(row.Message, "no seat file") {
		t.Errorf("%+v %s", row, o.Why)
	}
}
