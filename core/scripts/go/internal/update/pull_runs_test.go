package update

import (
	"reflect"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// pullTestFiles writes each file under dir, its directories made.
func pullTestFiles(t *testing.T, w base.World, dir string, files map[string]string) {
	t.Helper()
	for name, text := range files {
		path := dir + "/" + name
		if err := w.FS.Mkdir(path[:strings.LastIndexByte(path, '/')], 0o755); err != nil {
			t.Fatal(err)
		}
		if err := w.FS.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// The rows of one state directory, changed step by step.
func TestPullRunRows(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.World(t)
	git := w.Root + "/.git"
	dir := git + "/ai-dlc-pull"
	rows := func() []ApplyRow {
		t.Helper()
		got, err := pullRunRows(w, git)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	notes := func() []ApplyRow {
		t.Helper()
		got, err := pullNoteRows(w, git)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	refused := func(what, names string) {
		t.Helper()
		if _, err := pullNoteRows(w, git); err == nil || !strings.Contains(err.Error(), names) {
			t.Errorf("%s: %v", what, err)
		}
	}
	if rows() != nil || notes() != nil {
		t.Fatal("rows with no state directory")
	}
	note := func(code string) ApplyRow { return ApplyRow{Kind: ApplyNote, Code: code, Subject: "p"} }
	done := ApplyRow{Kind: ApplyResolved, Code: "r", Subject: "p"}
	pullTestFiles(t, w, dir, map[string]string{
		"run-20260101T000000Z-1/apply.out":  "NOTE\told\tp\n",
		"run-20260102T000000Z-7/apply.out":  "NOTE\tz\tp\nRESOLVED\tr\tp\n",
		"run-20260102T000000Z-7/finish.out": "NOTE\ta\tp\nNOTE\tz\tp\n",
		"run-20260103T000000Z-2/apply.out":  "RESOLVED\tr\tp\n",
		"run-20260103T000000Z-3/other":      "",
		"run-20260104T000000Z-4":            "NOTE\tfile\tp\n", // a file, no run
		"report-restarted":                  "ai-dlc-report-restarted 1 " + pullTestSha + "\nNOTE\trs\tp\n",
	})
	// No snapshot: every run, and the restarted report names no theirs of this pull.
	if got := notes(); !reflect.DeepEqual(got, []ApplyRow{note("a"), note("old"), note("z")}) {
		t.Errorf("no snapshot: %v", got)
	}
	snap := func(head string) {
		pullTestFiles(t, w, dir, map[string]string{"dirty-snapshot": head + "\n"})
	}
	snap("ai-dlc-dirty-snapshot 2 " + pullTestSha + " run-20260102T000000Z-99")
	if got := rows(); !reflect.DeepEqual(got, []ApplyRow{note("z"), done, note("a"), note("z"), done}) {
		t.Errorf("runs from the snapshot's: %v", got)
	}
	if got := notes(); !reflect.DeepEqual(got, []ApplyRow{note("a"), note("rs"), note("z")}) {
		t.Errorf("notes: %v", got)
	}
	snap("ai-dlc-dirty-snapshot 1 " + pullTestSha) // names no run
	if got := notes(); !reflect.DeepEqual(got, []ApplyRow{note("a"), note("old"), note("rs"), note("z")}) {
		t.Errorf("a snapshot with no run: %v", got)
	}
	snap("ai-dlc-dirty-snapshot 2 " + strings.Repeat("1", 40) + " run-20260103T000000Z-2")
	if got := notes(); got != nil {
		t.Errorf("another theirs: %v", got)
	}
	snap("ai-dlc-dirty-snapshot 2 " + pullTestSha + " run-20260103T000000Z-2")
	if got := notes(); !reflect.DeepEqual(got, []ApplyRow{note("rs")}) {
		t.Errorf("this theirs, no run's notes: %v", got)
	}

	pullTestFiles(t, w, dir, map[string]string{"report-restarted": "ai-dlc-report-restarted 1 x\n"})
	refused("a damaged record", "report-restarted")
	if err := w.FS.Remove(dir + "/report-restarted"); err != nil {
		t.Fatal(err)
	}
	pullTestFiles(t, w, dir, map[string]string{"run-20260103T000000Z-2/finish.out": "NOTE\tshort\n"})
	refused("a damaged row", "run-20260103T000000Z-2/finish.out")
	if err := w.FS.Remove(dir + "/run-20260103T000000Z-2/finish.out"); err != nil {
		t.Fatal(err)
	}
	if err := w.FS.Mkdir(dir+"/run-20260103T000000Z-2/finish.out", 0o755); err != nil {
		t.Fatal(err)
	}
	refused("an output that cannot be read", "finish.out")
	snap("garbage")
	refused("a damaged snapshot", "dirty-snapshot")
	if _, err := pullRunRows(w, git); err == nil {
		t.Error("run rows with a damaged snapshot")
	}
}
