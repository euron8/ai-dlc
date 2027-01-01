package checks

// This test binary does not link unit state, so the queue is the default one.

import (
	"strings"
	"testing"

	"ai-dlc/internal/record"
)

func TestSuiteQueueDefaultRefusesTrunkLines(t *testing.T) {
	r, made := closeTrunkWith(t, []string{"d/r", "x\n"})
	r.classes("class: a", "paths: ^d/", "validator: true")
	r.c.SetEnv(record.SuiteAdmittedEnv, "")
	r.c.SetEnv(record.SuiteProbeEnv, "exit 0")
	res := CloseTrunkCommits(r.w, []string{made[0]})
	if res.Exit != 2 || res.Values["outcome"] != closeTrunkNotAdmitted || !strings.Contains(res.Values[closeTrunkRefusalValue], "ai-dlc/internal/state") || r.mark() != "absent" {
		t.Fatalf("exit %d %v\n%s", res.Exit, res.Values, r.c.Stderr())
	}
}
