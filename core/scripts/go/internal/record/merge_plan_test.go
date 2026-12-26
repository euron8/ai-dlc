package record_test

import (
	"os"
	"path/filepath"
	"testing"

	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// Must-not 39
func TestMergePlanGet(t *testing.T) {
	const text = "gate: 2\nsha: a\nsha: b\nstory-file: st/a b.md\nsha-x: n\nempty: \nnonce: cut"
	for key, want := range map[string]string{
		record.MergePlanGate: "2", record.MergePlanSha: "a", record.MergePlanStoryFile: "st/a b.md",
		"empty": "", record.MergePlanBase: "",
		record.MergePlanNonce: "", // its line is still being written
	} {
		if got := record.MergePlanGet([]byte(text), key); got != want {
			t.Errorf("%s: %q, want %q", key, got, want)
		}
	}
	if got := record.MergePlanGet([]byte(text+"\n"), record.MergePlanNonce); got != "cut" {
		t.Errorf("the whole line: %q", got)
	}
}

// Must-not 38, 39
func TestMergePlanList(t *testing.T) {
	w, _ := basetest.World(t)
	if got, err := record.MergePlanList(w, "7"); len(got) != 0 || err != nil {
		t.Errorf("no directory: %v %v", got, err)
	}
	dir := record.MergePlanDir(w, "7")
	if err := os.MkdirAll(filepath.Join(dir, "1-1-g2-p77.plan"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"1-1-g2-p2.plan", "1-1-g2-p10.plan", "1-1-g2-p011.plan", "1-1-g2-p12.plan.old", "1-1-g3-p40.plan",
		"11-1-g2-p50.plan", ".1-1-g2-p60.plan", "loose.plan", "a-g1-b-gclose-p3.plan"} {
		if err := os.WriteFile(filepath.Join(dir, n), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	plans, err := record.MergePlanList(w, "7")
	if err != nil {
		t.Fatal(err)
	}
	want := []record.MergePlan{
		{dir + "/1-1-g2-p011.plan", "1-1", "2", 0}, {dir + "/1-1-g2-p10.plan", "1-1", "2", 10}, {dir + "/1-1-g2-p2.plan", "1-1", "2", 2},
		{dir + "/1-1-g3-p40.plan", "1-1", "3", 40}, {dir + "/11-1-g2-p50.plan", "11-1", "2", 50},
		{dir + "/a-g1-b-gclose-p3.plan", "a-g1-b", "close", 3}, {dir + "/loose.plan", "", "", 0},
	}
	if len(plans) != len(want) {
		t.Fatalf("%v", plans)
	}
	for i := range want {
		if plans[i] != want[i] {
			t.Errorf("%v, want %v", plans[i], want[i])
		}
	}
	if p, ok := record.MergePlanNewest(plans, "1-1", "2"); !ok || p.Pass != 10 {
		t.Errorf("newest: %v %v", p, ok)
	}
	if p, ok := record.MergePlanNewest(plans, "1-1", "1"); ok {
		t.Errorf("newest of none: %v", p)
	}
	if p, ok := record.MergePlanNewest(plans[:1], "1-1", "2"); ok {
		t.Errorf("a pass with a leading zero is the newest: %v", p)
	}

	two := filepath.Join(dir, "1-1-g2-p1-g3-p2.plan")
	if err := os.WriteFile(two, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if got, err := record.MergePlanList(w, "7"); err == nil {
		t.Errorf("a list with a name of two gates: %v", got)
	}
	if err := os.Remove(two); err != nil {
		t.Fatal(err)
	}
	// A directory that can be listed and not entered: the plans' kinds cannot be told, so there is no list.
	if os.Getuid() == 0 {
		return
	}
	if err := os.Chmod(dir, 0o444); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(dir, 0o755) })
	if got, err := record.MergePlanList(w, "7"); err == nil {
		t.Errorf("a list from a directory that cannot be entered: %v", got)
	}
}

func TestMergeGate3Lock(t *testing.T) {
	if l := record.MergeGate3Lock("/l"); l.Dir != "/l/gate3-start.lockdir" || l.Wait != 0 {
		t.Errorf("%v", l)
	}
}
