package update

import (
	"reflect"
	"testing"

	"ai-dlc/internal/basetest"
)

const pullTestSha = "0123456789abcdef0123456789abcdef01234567"

var pullOddPaths = []string{"a b", "-", ":x", "é", "it's", `"q"`, "a\tb", "a\nb", `"open`, `back\slash`, " lead", "cr\r", "\xff"}

func TestPullRecordsReadBack(t *testing.T) {
	basetest.Beside(t)
	snap := pullSnapshot{Version: "2", Theirs: pullTestSha, Run: "run-20261226T000000Z-7"}
	w := pullWrites{Theirs: pullTestSha}
	hard := pullHard{Known: true, Run: snap.Run, Head: pullTestSha}
	var re []pullRerecorded
	for _, p := range pullOddPaths {
		snap.Rows = append(snap.Rows, pullStatusRow{" M", pullTestSha, "-", p, "-"})
		w.Rows = append(w.Rows, pullWrite{p, "L:" + p}, pullWrite{p + "2", pullTestSha}, pullWrite{p + "3", "-"})
		hard.Paths = append(hard.Paths, p)
		re = append(re, pullRerecorded{p, ""}, pullRerecorded{p, "merge"})
	}
	if got, err := pullSnapshotParse(pullSnapshotFormat(snap)); err != nil || !reflect.DeepEqual(got, snap) {
		t.Errorf("snapshot: %v\n%+v", err, got)
	}
	if got, err := pullWritesParse(pullWritesFormat(w)); err != nil || !reflect.DeepEqual(got, w) {
		t.Errorf("writes: %v\n%+v", err, got)
	}
	if got, err := pullHardParse(pullHardFormat(hard)); err != nil || !reflect.DeepEqual(got, hard) {
		t.Errorf("hard remedies: %v\n%+v", err, got)
	}
	if th, got, err := pullRerecordedParse(pullRerecordedFormat(pullTestSha, append(re, re...))); err != nil || th != pullTestSha || !reflect.DeepEqual(got, re) {
		t.Errorf("rerecorded: %v\n%+v", err, got)
	}
}

// The lines are the ones pull.sh's printf calls write (:683, :792-795, :911-918, :705, :997).
func TestPullRecordsAsTheShellWroteThem(t *testing.T) {
	basetest.Beside(t)
	text := "ai-dlc-pull-writes 1 " + pullTestSha + "\n.claude/a b.md\t" + pullTestSha + "\ngone\t-\nln\tL:to here\ndir\t?\n"
	w, err := pullWritesParse([]byte(text))
	if err != nil || len(w.Rows) != 4 || w.Rows[2] != (pullWrite{"ln", "L:to here"}) || string(pullWritesFormat(w)) != text {
		t.Errorf("writes: %v %+v", err, w)
	}
	text = "ai-dlc-dirty-snapshot 2 " + pullTestSha + " run-1\n?? \t-\t-\tx\t-\n"
	if _, err := pullSnapshotParse([]byte(text)); err == nil {
		t.Error("a status of three letters was taken")
	}
	text = "ai-dlc-dirty-snapshot 2 " + pullTestSha + " run-1\nR \t" + pullTestSha + "\t-\tnew\t1\nR \t-\t-\told\t1o\n"
	s, err := pullSnapshotParse([]byte(text))
	if err != nil || string(pullSnapshotFormat(s)) != text {
		t.Errorf("snapshot: %v %+v", err, s)
	}
	if s, err := pullSnapshotParse([]byte("ai-dlc-dirty-snapshot 1 " + pullTestSha + "\n")); err != nil || s.Version != "1" || s.Run != "" {
		t.Errorf("an old snapshot: %v %+v", err, s)
	}
	h, err := pullHardParse([]byte("ai-dlc-hard-remedies 2 run-1 \nx\n"))
	if err != nil || !h.Known || h.Head != "" || len(h.Paths) != 1 {
		t.Errorf("no commit: %v %+v", err, h)
	}
	if h, err := pullHardParse([]byte("ai-dlc-hard-remedies 1 run-1\nx\n")); err != nil || h.Known {
		t.Errorf("another version: %v %+v", err, h)
	}
}

// The answers are what pull.sh's own functions wrote for a project with a blank, a non-ASCII letter, a double quote, a colon and a
// tab in its names; testdata/answers/record/pull_records.txt says how they were taken.
func TestPullRecordsTheShellLeft(t *testing.T) {
	basetest.Beside(t)
	calls := basetest.Kept(t, 6).Calls(t)
	read := func(by string) []byte { return []byte(calls.Answer(by).Out) }
	b := read("pl_dirty_snapshot")
	if s, err := pullSnapshotParse(b); err != nil || len(s.Rows) == 0 || string(pullSnapshotFormat(s)) != string(b) {
		t.Errorf("snapshot: %v\n%+v", err, s)
	}
	if s, err := pullSnapshotParse(read("pl_dirty_snapshot, a tab in a name")); err == nil {
		t.Errorf("a name the shell split at its tab was read as %+v", s.Rows)
	}
	b = read("pl_hr_add")
	if h, err := pullHardParse(b); err != nil || !reflect.DeepEqual(h.Paths, []string{`"q"`, "a b"}) || string(pullHardFormat(h)) != string(b) {
		t.Errorf("hard remedies: %v\n%+v", err, h)
	}
	for _, name := range []string{"pl_writes_record", "pl_writes_record, quotes in names"} {
		b = read(name)
		if w, err := pullWritesParse(b); err != nil || len(w.Rows) == 0 || string(pullWritesFormat(w)) != string(b) {
			t.Errorf("%s: %v\n%+v", name, err, w)
		}
	}
	b = read("pl_rerecorded_add")
	if th, r, err := pullRerecordedParse(b); err != nil || len(r) != 2 || r[0].Path != `"q"` || string(pullRerecordedFormat(th, r)) != string(b) {
		t.Errorf("rerecorded: %v\n%+v", err, r)
	}
}

func TestPullRecordsDamaged(t *testing.T) {
	basetest.Beside(t)
	head := "ai-dlc-pull-writes 1 " + pullTestSha + "\n"
	for name, text := range map[string]string{
		"empty": "", "no line end": head + "a\t-", "cut first line": "ai-dlc-pull-wri\n", "no theirs": "ai-dlc-pull-writes 1\n",
		"two theirs": "ai-dlc-pull-writes 1 a b\n", "version 2": "ai-dlc-pull-writes 2 a\n", "NUL": head + "a\x00\t-\n",
		"carriage return": "ai-dlc-pull-writes 1 a\r\n", "wide blank": "ai-dlc-pull-writes\u00a01 a\n", "mark": "\ufeff" + head,
		"no content": head + "a\n", "empty content": head + "a\t\n", "no path": head + "\t-\n", "blank line": head + "\n",
		"a tab in a shell path": head + "a\tb\t" + pullTestSha + "\n", "word for content": head + "a\tx\n",
		"short id": head + "a\t0123\n", "empty link": head + "a\tL:\n", "outside the project": head + "/etc/x\t-\n",
		"open quote": head + "/\"a\t-\n", "quoted for nothing": head + "/\"a\"\t-\n", "short theirs": "ai-dlc-pull-writes 1 0123\n",
	} {
		if w, err := pullWritesParse([]byte(text)); err == nil {
			t.Errorf("%s: read as %+v", name, w)
		}
	}
	if _, err := pullWritesParse([]byte(head)); err != nil {
		t.Errorf("a record of no files: %v", err)
	}
	if _, _, err := pullRerecordedParse([]byte("ai-dlc-pull-rerecorded 1 a\nx\tdeliver\n")); err == nil {
		t.Error("a step that takes nothing was read")
	}
}
