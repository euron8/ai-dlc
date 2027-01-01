package record

// This test binary does not link unit state, so the queue is the default one.

import (
	"strings"
	"testing"
)

func TestSuiteQueueDefaultRefusesPreAct(t *testing.T) {
	x := newDec(t)
	x.session()
	x.seed(decAct("touch ran"))
	x.c.SetEnv(SuiteAdmittedEnv, "")
	x.c.SetEnv(SuiteProbeEnv, "exit 0")
	before := x.get(x.pending)
	r, _, errOut := x.run(DecPreActVerb, "DP-7-1", "--", "touch ran")
	if r.Exit != 2 || x.exists("ran") || x.get(x.pending) != before || !strings.Contains(errOut, "ai-dlc/internal/state") {
		t.Fatalf("exit %d %v\n%s", r.Exit, r.Values, errOut)
	}
}
