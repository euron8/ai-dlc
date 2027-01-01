package gate

// What the gate's row says when the box's suite queue did not admit a line of the trunk audit. Unit state, which
// this test binary links, provides the queue.

import (
	"errors"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/checks"
	"ai-dlc/internal/record"
)

// trunkRefusedMade is a project of two commits.
var trunkRefusedMade = basetest.Prepare(func(m *basetest.Making) error {
	err := madeFiles(m.World, map[string]string{"s": "s\n"})
	if err == nil {
		_, err = madeGit(m.World, []string{"add", "-A"}, []string{"commit", "-qm", "one"})
	}
	if err == nil {
		err = madeFiles(m.World, map[string]string{"d/r": "x\n"})
	}
	if err == nil {
		_, err = madeGit(m.World, []string{"add", "-A"}, []string{"commit", "-qm", "two"})
	}
	return err
})

func TestTrunkRefusedAdmissionRow(t *testing.T) {
	for _, c := range []struct {
		label, probe string
		sleeps       int // 8 while another suite holds the lock, then one between two refused slices
		want         []string
	}{
		{"six refused slices", "exit 3", 13, []string{"Run the gate again.", "refused 6 slices"}},
		{"a probe error", "exit 1", 8, []string{"Fix what is named and run the gate again.", "PROBE-ERROR rc=1"}},
	} {
		t.Run(c.label, func(t *testing.T) { trunkRefusedRow(t, c.probe, c.sleeps, c.want) })
	}
}

func trunkRefusedRow(t *testing.T, probe string, sleeps int, want []string) {
	w, c, _ := trunkRefusedMade.Copy(t)
	state := t.TempDir()
	c.SetEnv(record.SuiteAdmittedEnv, "")
	c.SetEnv(record.SuiteProbeEnv, probe)
	c.SetEnv("AI_DLC_SUITE_ADMISSION_DIR", state)
	c.SetEnv("AI_DLC_SUITE_ADMISSION_SLICE", "0")
	c.SetEnv("TMPDIR", t.TempDir())
	c.SetEnv("AI_DLC_TRUNK", "HEAD")
	genesis := base.Git(w, w.Root, "rev-parse", "HEAD~1")
	if genesis.Err != nil || genesis.Exit != 0 {
		t.Fatalf("%v %s", genesis.Err, genesis.Stderr)
	}
	err := errors.Join(madeFiles(w, map[string]string{
		"core/skills/ai-dlc/layer-contract.yaml":               "consumer_pr_class_file: classes.md\n",
		"classes.md":                                           "```\nclass: a\npaths: ^d/\nvalidator: true\n```\n",
		strings.TrimPrefix(record.SnapshotPath(w), w.Root+"/"): "# S\n\n## " + record.SnapshotSectionPosition + "\n- pipeline_variant: carry-over\n",
	}), os.MkdirAll(record.OutputDir(w), 0o755))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := record.CloseWatermarkWrite(w, strings.TrimSpace(string(genesis.Stdout))); err != nil {
		t.Fatal(err)
	}
	// Another suite holds the lock through eight slices, each of which writes a line of its own, and then the probe
	// answers.
	unlock, err := w.Lock(base.LockSpec{Dir: state + "/lock"})
	if err != nil {
		t.Fatal(err)
	}
	sleep, slept := w.Sleep, 0
	w.Sleep = func(d time.Duration) {
		if slept++; slept == 8 {
			unlock()
		}
		if slept > 1000 {
			t.Fatal("the queue does not end")
		}
		sleep(d)
	}
	r := runRule(w, checks.CloseTrunkAudit, nil)
	a := judgeRun(r, nil)
	if a.Result != resFail || slept != sleeps {
		t.Fatalf("%+v after %s sleeps\n%s", a, strconv.Itoa(slept), strings.Join(r.Lines, "\n"))
	}
	if !strings.HasPrefix(a.Message, "rc=2 verdict  : FAIL -- admission refused, no finding about a commit. "+want[0]) || !strings.Contains(a.Message, want[1]) {
		t.Errorf("the row says %q\n%s", a.Message, strings.Join(r.Lines, "\n"))
	}
}
