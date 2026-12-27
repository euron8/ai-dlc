package update

import (
	"reflect"
	"testing"

	"ai-dlc/internal/basetest"
)

func TestPullRunNames(t *testing.T) {
	basetest.Beside(t)
	names := []string{"dirty-snapshot", "run-20260101T000000Z-9", "run-20260102T000000Z-1", "run-20260102T000000Z-500",
		"run-20260102T000000Z-500.1", "run-20260103T000000Z-2", "runner"}
	// The run named is the second's, so a lower process id of that second counts; an earlier second does not.
	want := []string{"run-20260102T000000Z-1", "run-20260102T000000Z-500", "run-20260102T000000Z-500.1", "run-20260103T000000Z-2"}
	for _, from := range []string{"run-20260102T000000Z-500", "run-20260102T000000Z-500.1"} {
		if got := pullRunNames(names, from); !reflect.DeepEqual(got, want) {
			t.Errorf("from %s: %q", from, got)
		}
	}
	if got := pullRunNames(names, ""); !reflect.DeepEqual(got, names[1:6]) {
		t.Errorf("every run: %q", got)
	}
	if got := pullRunNames(names, "run-20260104T000000Z-1"); got != nil {
		t.Errorf("a later run: %q", got)
	}
	// A name with no "-" is compared whole.
	if pullRunKey("x") != "x" || pullRunKey("a-b-c") != "a-b" {
		t.Error("pullRunKey")
	}
}

func TestPullRowLines(t *testing.T) {
	basetest.Beside(t)
	text := "APPLY-STARTED x\nNOTE\tk\tp\tç | \xff\nNOTE report-restarted by the run\nRESOLVED\ta\tb\n\nWORKLIST\ta\t\nDECISION\ta\tb\tc"
	got, err := pullRowLines([]byte(text))
	want := []string{"NOTE\tk\tp\tç | \xff", "RESOLVED\ta\tb", "WORKLIST\ta\t", "DECISION\ta\tb\tc"}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("%q %v", got, err)
	}
	if got, err := pullRowLines(nil); got != nil || err != nil {
		t.Errorf("empty: %q %v", got, err)
	}
	for name, bad := range map[string]string{
		"bare kind": "NOTE\n", "two fields": "NOTE\tk\n", "five fields": "NOTE\tk\tp\ta\tb\n", "no code": "NOTE\t\tp\n",
		"carriage return": "NOTE\tk\tp\r\n", "NUL": "NOTE\tk\tp\x00\n", "NUL in prose": "a\x00\n",
	} {
		if got, err := pullRowLines([]byte(bad)); err == nil {
			t.Errorf("%s: taken as %q", name, got)
		}
	}
}

func TestPullNoteSet(t *testing.T) {
	basetest.Beside(t)
	got := pullNoteSet([]string{"NOTE\tb\t1", "RESOLVED\ta\t1", "NOTE\ta\t2", "NOTE\tb\t1"}, []string{"NOTE\ta\t2", "NOTE\tB\t1"})
	if want := []string{"NOTE\tB\t1", "NOTE\ta\t2", "NOTE\tb\t1"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("%q", got)
	}
}

func TestPullRestartedRecord(t *testing.T) {
	basetest.Beside(t)
	row := "NOTE\treport-restarted\tai-dlc-pull/run-x-1/report.previous.md\ta..b -> c..d\n"
	for _, head := range []string{"ai-dlc-report-restarted 1 " + pullTestSha + "\n", "ai-dlc-report-restarted 1 " + pullTestSha + " delivered\n"} {
		for _, text := range []string{head, head + row, head + row + row} {
			r, err := pullRestartedParse([]byte(text))
			if err != nil || r.Theirs != pullTestSha {
				t.Fatalf("%q: %v", text, err)
			}
			back, err := pullRestartedFormat(r)
			if err != nil || string(back) != text {
				t.Errorf("%q written back as %q %v", text, back, err)
			}
		}
	}
	head := "ai-dlc-report-restarted 1 " + pullTestSha + "\n"
	for name, bad := range map[string]string{
		"empty": "", "cut": head + "NOTE\ta\tb", "version 2": "ai-dlc-report-restarted 2 " + pullTestSha + "\n",
		"short theirs": "ai-dlc-report-restarted 1 abc\n", "no theirs": "ai-dlc-report-restarted 1\n",
		"other last word": "ai-dlc-report-restarted 1 " + pullTestSha + " sent\n",
		"a word too many": "ai-dlc-report-restarted 1 " + pullTestSha + " delivered x\n",
		"another record":  "ai-dlc-pull-writes 1 " + pullTestSha + "\n",
		"another kind":    head + "RESOLVED\ta\tb\n", "prose": head + "hello\n", "blank line": head + "\n",
		"trailing tab": head + "NOTE\ta\tb\t\n", "NUL": head + "NOTE\ta\tb\x00\n", "carriage return": head + "NOTE\ta\tb\r\n",
	} {
		if _, err := pullRestartedParse([]byte(bad)); err == nil {
			t.Errorf("%s: taken", name)
		}
	}
	if _, err := pullRestartedFormat(pullRestarted{Theirs: pullTestSha, Rows: []ApplyRow{{Kind: ApplyNote, Code: "a", Subject: "b\tc"}}}); err == nil {
		t.Error("a tab in a field was written")
	}
}
