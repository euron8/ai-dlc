package update

import (
	"errors"
	"fmt"
	"os"
	"reflect"
	"sort"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// pullFailFS fails the write or the removal of one file.
type pullFailFS struct {
	base.FS
	name string
}

func (f pullFailFS) WriteFile(path string, data []byte, mode uint32) error {
	if strings.HasSuffix(path, "/ai-dlc-pull/"+f.name) {
		return errors.New("no room")
	}
	return f.FS.WriteFile(path, data, mode)
}

func (f pullFailFS) Remove(path string) error {
	if strings.HasSuffix(path, "/ai-dlc-pull/"+f.name) {
		return errors.New("held")
	}
	return f.FS.Remove(path)
}

func TestPullSnapshotTake(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.WorldToChange(t, basetest.BetweenRuns)
	id := func(c string) string { return strings.Repeat(c, 40) }
	t1, t2, t3 := id("1"), id("2"), id("3")
	state := w.Root + "/.git/ai-dlc-pull"
	read := func(name string) string {
		b, err := os.ReadFile(state + "/" + name)
		if err != nil {
			return "none"
		}
		return string(b)
	}
	// take runs one step's snapshot; fail names the file whose write or removal fails.
	take := func(theirs, fail string) (pullSnapTaken, error) {
		t.Helper()
		in := w
		in.FS = pullFailFS{w.FS, fail}
		r, err := pullStart(in, false)
		if err != nil {
			t.Fatal(err)
		}
		k, err := pullKeptRead(in, r.GitDir)
		if err != nil {
			t.Fatal(err)
		}
		took, err := pullSnapshotTake(r, k, theirs, "`again`", "`deliver`", false, []string{"always"}, func(rows []pullStatusRow) ([]pullStatusRow, []byte, error) {
			return rows, []byte("own\n"), nil
		})
		if err == nil {
			err = pullDeliveredGone(r, took)
		}
		return took, err
	}
	// snap is the snapshot's theirs and the paths it holds.
	snap := func() (string, string, []string) {
		t.Helper()
		s, err := pullSnapshotParse([]byte(read("dirty-snapshot")))
		if err != nil {
			t.Fatal(err)
		}
		var paths []string
		for _, r := range s.Rows {
			paths = append(paths, r.Path)
		}
		sort.Strings(paths)
		return s.Theirs, s.Run, paths
	}
	holds := func(theirs string, paths ...string) string {
		t.Helper()
		got, run, have := snap()
		if got != theirs || !reflect.DeepEqual(have, paths) {
			t.Errorf("the snapshot is of %.4s with %q, not of %.4s with %q", got, have, theirs, paths)
		}
		return run
	}

	pullTestFiles(t, w, w.Root, map[string]string{"mine": "1\n", "remedy": "1\n", ".gitignore": "*.o\n"})
	pullTestGit(t, w, "add", "-A")
	pullTestGit(t, w, "commit", "-q", "-m", "one")
	head := strings.TrimSpace(pullTestGit(t, w, "rev-parse", "HEAD"))
	pullTestFiles(t, w, w.Root, map[string]string{"mine": "2\n", "x.o": ""})
	if got, err := take(t1, ""); err != nil || got.Step != pullSnapFresh || got.Carried {
		t.Fatalf("the first: %+v %v", got, err)
	}
	run := holds(t1, "mine")
	if ig, err := pullIgnoredRecord([]byte(read("dirty-snapshot.ignored"))); err != nil || ig.Run != run || !reflect.DeepEqual(ig.Paths, []string{"x.o"}) {
		t.Errorf("ignored: %+v %v", ig, err)
	}
	if read("dirty-snapshot.overrides") != "own\n" {
		t.Error("the overrides' record was not written")
	}
	pullTestFiles(t, w, w.Root, map[string]string{"later": "x\n"})
	if got, err := take(t1, ""); err != nil || got.Step != pullSnapFresh {
		t.Errorf("the same theirs again, and nothing written yet: %+v %v", got, err)
	}
	run = holds(t1, "later", "mine")

	// A remedy written for t1 stays the pull's at t2. Whatever write fails, the snapshot is still t1's and the
	// next try does the whole step.
	pullTestFiles(t, w, w.Root, map[string]string{"remedy": "2\n"})
	pullTestFiles(t, w, state, map[string]string{"hard-remedies": string(pullHardFormat(pullHard{Run: run, Head: head, Paths: []string{"remedy"}})),
		"decisions-theirs": t1 + "\n"})
	// So it does at t1 again, also when the project committed something meanwhile.
	pullTestGit(t, w, "commit", "-q", "--allow-empty", "-m", "own")
	if got, err := take(t1, ""); err != nil || !got.Carried {
		t.Errorf("the same theirs again, a remedy written: %+v %v", got, err)
	}
	run = holds(t1, "later", "mine")
	for _, name := range []string{"dirty-snapshot.ignored", "dirty-snapshot.overrides", "decisions-theirs", "dirty-snapshot"} {
		if _, err := take(t2, name); err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("%s could not be written: %v", name, err)
		}
		holds(t1, "later", "mine")
	}
	got, err := take(t2, "")
	if err != nil || !got.Carried {
		t.Fatalf("the carry: %+v %v", got, err)
	}
	run = holds(t2, "later", "mine")
	if h, err := pullHardParse([]byte(read("hard-remedies"))); err != nil || h.Run != run || h.Head != head || read("decisions-theirs") != t2+"\n" {
		t.Errorf("after the carry: %+v %v, decisions of %q", h, err, read("decisions-theirs"))
	}
	if got, err := take(t3, "hard-remedies"); err != nil || len(got.Told) != 1 {
		t.Errorf("a record that keeps the old run is told: %+v %v", got, err)
	}

	// The project committed work of its own since: the remedy is a change like any other, and deliver is told.
	run = holds(t3, "later", "mine")
	pullTestFiles(t, w, state, map[string]string{"hard-remedies": string(pullHardFormat(pullHard{Run: run, Head: head, Paths: []string{"remedy", "core/remedy"}}))})
	pullTestGit(t, w, "commit", "-q", "-m", "own", "mine")
	if _, err := take(t2, "hard-remedies.dropped"); err == nil {
		t.Error("remedies that were dropped unrecorded were passed over")
	}
	if got, err := take(t2, ""); err != nil || got.Carried {
		t.Errorf("own work since: %+v %v", got, err)
	}
	holds(t2, "later", "remedy")
	// No manifest in this project names the update's files.
	if _, rows, err := pullDroppedParse([]byte(read("hard-remedies.dropped"))); err != nil || !reflect.DeepEqual(rows, []pullDropped{{"remedy", pullHardCannotTell}}) {
		t.Errorf("dropped: %+v %v", rows, err)
	}

	// Another theirs's pull is unfinished while a file it wrote is as it wrote it.
	pullTestFiles(t, w, state, map[string]string{"pull-writes": string(pullWritesFormat(pullWrites{Theirs: t2, Rows: []pullWrite{{Path: "remedy", Blob: projBlobID([]byte("2\n"))}}}))})
	_, err = take(t3, "")
	var stop *pullRefused
	if !errors.As(err, &stop) || stop.What != "apply-pull-unfinished" || stop.Exit != 1 || !reflect.DeepEqual(stop.Rows, []string{"NOTE pull-writes-unfinished remedy theirs " + t2}) ||
		!strings.Contains(stop.Told, "holds no record of its base") || !strings.Contains(stop.Told, applyRun(PullFinishVerb)+" and then "+applyRun(PullDeliverVerb)+", with its base and its theirs after it") {
		t.Errorf("unfinished: %+v %v", stop, err)
	}
	pullTestFiles(t, w, w.Root, map[string]string{".git/" + reportRecordName: reportRecordText(ReportRecord{BaseCommit: t1, TheirsCommit: t2, Region: "r"})})
	if _, err = take(t3, ""); !errors.As(err, &stop) || !strings.Contains(stop.Told, applyRun(PullFinishVerb, t1, t2)+applyCarriedHint+", then "+applyRun(PullDeliverVerb, t1, t2)) {
		t.Errorf("unfinished, its base known: %v", err)
	}
	pullTestFiles(t, w, w.Root, map[string]string{".git/" + reportRecordName: reportRecordText(ReportRecord{BaseCommit: t1, TheirsCommit: t1, Region: "r"})})
	if _, err = take(t3, ""); !errors.As(err, &stop) || !strings.Contains(stop.Told, applyRun(PullFinishVerb)+" and then "+applyRun(PullDeliverVerb)+", with") {
		t.Errorf("unfinished, and the record is another pull's: %v", err)
	}
	holds(t2, "later", "remedy")

	// Delivered, then the same theirs again: a new snapshot, and only then do the old records go, the mark last.
	pullTestFiles(t, w, state, map[string]string{"pull-writes.delivered": t2 + "\n"})
	if _, err := take(t2, "dirty-snapshot"); err == nil || read("pull-writes") == "none" || read("pull-writes.delivered") == "none" {
		t.Errorf("no new snapshot, and the records: %v", err)
	}
	if _, err := take(t2, "pull-writes"); err == nil || read("pull-writes.delivered") == "none" {
		t.Errorf("the record of the writes is held: %v", err)
	}
	if got, err := take(t2, ""); err != nil || got.Step != pullSnapAgain || len(got.Rows) != 1 || read("pull-writes") != "none" || read("pull-writes.delivered") != "none" {
		t.Errorf("delivered, again: %+v %v", got, err)
	}

	pullTestGit(t, w, "checkout", "-q", "-b", "ai-dlc-update/x")
	// On that branch the update recorded there comes first, unless it wrote nothing or was delivered.
	recorded := func(rows ...pullWrite) {
		pullTestFiles(t, w, state, map[string]string{"pull-writes": string(pullWritesFormat(pullWrites{Theirs: t2, Rows: rows}))})
	}
	recorded(pullWrite{Path: "committed", Blob: "-"})
	if _, err := take(t3, ""); !errors.As(err, &stop) || stop.What != "apply-pull-unfinished" || stop.Exit != 1 || !strings.Contains(stop.Told, "branch ai-dlc-update/x, and the update to "+t2) {
		t.Errorf("on the branch of an update not delivered: %v", err)
	}
	holds(t2, "later", "remedy")
	// There a new theirs has a snapshot of its own: what the project changed since the last one is its own.
	for i, prepare := range []func(){
		func() { recorded() },
		func() {
			recorded(pullWrite{Path: "committed", Blob: "-"})
			pullTestFiles(t, w, state, map[string]string{"pull-writes.delivered": t2 + "\n"})
		},
		func() { must(t, os.Remove(state+"/dirty-snapshot")) },
	} {
		prepare()
		since := fmt.Sprintf("since-%d", i)
		pullTestFiles(t, w, w.Root, map[string]string{since: "mine\n"})
		if got, err := take(t3, ""); err != nil || got.Step != pullSnapFresh || !got.OnBranch {
			t.Errorf("a new theirs on an update branch, %d: %+v %v", i, got, err)
		}
		pullTestFiles(t, w, state, map[string]string{holds(t3, "later", "remedy", since) + "/" + pullApplyOut: ""})
		if got, err := take(t3, ""); err != nil || got.Step != pullSnapKeep {
			t.Errorf("the same theirs there again, an apply has run, %d: %+v %v", i, got, err)
		}
		must(t, os.Remove(w.Root+"/"+since))
		pullTestFiles(t, w, state, map[string]string{"dirty-snapshot": string(pullSnapshotFormat(pullSnapshot{Theirs: t2, Run: "run-1-1"}))})
	}

	// The record of a commit made for this theirs before goes with a new snapshot; another's stays.
	pullTestGit(t, w, "checkout", "-q", "--detach")
	for _, of := range []string{t1, t2} {
		pullTestFiles(t, w, state, map[string]string{"pull-writes.delivered": t2 + "\n", "deliver-commit." + of: string(pullCommitFormat(pullCommitRecord{Theirs: of, Head: t1, Tree: t1}))})
		if _, err := take(t2, ""); err != nil || (read("deliver-commit."+of) == "none") != (of == t2) {
			t.Errorf("the record of a commit for %s: %q %v", of, read("deliver-commit."+of), err)
		}
	}

	pullTestFiles(t, w, state, map[string]string{"decisions-theirs": "abc\n"})
	if _, err := pullKeptRead(w, w.Root+"/.git"); err == nil || !strings.Contains(err.Error(), "decisions-theirs") {
		t.Errorf("a damaged record: %v", err)
	}
}

// What decides whether a remedy goes over to the next theirs, one fact changed at a time.
func TestPullSnapshotCarry(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.WorldToChange(t, basetest.BetweenRuns)
	t1, t2 := strings.Repeat("1", 40), strings.Repeat("2", 40)
	pullTestFiles(t, w, w.Root, map[string]string{"remedy": "1\n"})
	pullTestGit(t, w, "add", "-A")
	pullTestGit(t, w, "commit", "-q", "-m", "one")
	head := strings.TrimSpace(pullTestGit(t, w, "rev-parse", "HEAD"))
	pullTestGit(t, w, "commit", "-q", "--allow-empty", "-m", "two")
	pullTestGit(t, w, "branch", "side", strings.TrimSpace(pullTestGit(t, w, "commit-tree", "-m", "side", "HEAD^{tree}")))
	pullTestFiles(t, w, w.Root, map[string]string{"remedy": "2\n"})
	state := w.Root + "/.git/ai-dlc-pull"
	hard := string(pullHardFormat(pullHard{Run: "run-20260101T000000Z-1", Head: head, Paths: []string{"remedy"}}))
	for _, c := range []struct {
		name    string
		files   map[string]string
		gone    string // a record that is not there
		remedy  bool   // the remedy is the project's own change in the new snapshot
		carried bool
		decided string
		line    string // the project goes on from here
		dropped []pullDropped
	}{
		{name: "the record stands", carried: true, decided: t2 + "\n"},
		{name: "nobody's decisions", gone: "decisions-theirs", decided: "none"},
		{name: "writes not delivered", files: map[string]string{"pull-writes": "ai-dlc-pull-writes 1 " + t1 + "\n"}, remedy: true, decided: t1 + "\n"},
		{name: "writes delivered", files: map[string]string{"pull-writes": "ai-dlc-pull-writes 1 " + t1 + "\n", "pull-writes.delivered": t1 + "\n"}, carried: true, decided: t2 + "\n"},
		{name: "an apply has run", files: map[string]string{"run-20260101T000000Z-1/apply.out": ""}, remedy: true, decided: t1 + "\n"},
		{name: "another line of history", line: "side", remedy: true, decided: t1 + "\n", dropped: []pullDropped{{"remedy", pullHardOtherLine}}},
	} {
		if c.line != "" {
			pullTestGit(t, w, "checkout", "-q", c.line)
		}
		if err := os.RemoveAll(state); err != nil {
			t.Fatal(err)
		}
		files := map[string]string{"dirty-snapshot": string(pullSnapshotFormat(pullSnapshot{Theirs: t1, Run: "run-20260101T000000Z-1"})),
			"hard-remedies": hard, "decisions-theirs": t1 + "\n"}
		for name, text := range c.files {
			files[name] = text
		}
		delete(files, c.gone)
		pullTestFiles(t, w, state, files)
		r, err := pullStart(w, false)
		if err != nil {
			t.Fatal(err)
		}
		k, err := pullKeptRead(w, r.GitDir)
		if err != nil {
			t.Fatal(err)
		}
		got, err := pullSnapshotTake(r, k, t2, "`again`", "`deliver`", false, nil, func(rows []pullStatusRow) ([]pullStatusRow, []byte, error) { return rows, nil, nil })
		if err != nil || got.Carried != c.carried {
			t.Errorf("%s: %+v %v", c.name, got, err)
		}
		text, _ := os.ReadFile(state + "/dirty-snapshot")
		if has := strings.Contains(string(text), "\tremedy\t"); has != c.remedy {
			t.Errorf("%s: the snapshot is\n%s", c.name, text)
		}
		decided, err := os.ReadFile(state + "/decisions-theirs")
		if err != nil {
			decided = []byte("none")
		}
		if string(decided) != c.decided {
			t.Errorf("%s: decisions of %q", c.name, decided)
		}
		var dropped []pullDropped
		if text, err := os.ReadFile(state + "/hard-remedies.dropped"); err == nil {
			if _, dropped, err = pullDroppedParse(text); err != nil {
				t.Error(err)
			}
		}
		if !reflect.DeepEqual(dropped, c.dropped) {
			t.Errorf("%s: dropped %+v", c.name, dropped)
		}
	}

	// A delivered pull tried again takes away its own record of a restarted report, and leaves a newer one.
	for text, stays := range map[string]bool{"ai-dlc-report-restarted 1 " + t2 + " delivered\n": false, "ai-dlc-report-restarted 1 " + t2 + "\n": true} {
		pullTestFiles(t, w, state, map[string]string{"pull-writes.delivered": t2 + "\n", "report-restarted": text})
		r, err := pullStart(w, false)
		if err != nil {
			t.Fatal(err)
		}
		k, err := pullKeptRead(w, r.GitDir)
		if err != nil {
			t.Fatal(err)
		}
		if got, err := pullSnapshotTake(r, k, t2, "`again`", "`deliver`", false, nil, func(rows []pullStatusRow) ([]pullStatusRow, []byte, error) { return rows, nil, nil }); err != nil || got.Step != pullSnapAgain {
			t.Errorf("%q: %+v %v", text, got, err)
		} else {
			must(t, pullDeliveredGone(r, got))
		}
		if _, err := os.Stat(state + "/report-restarted"); (err == nil) != stays {
			t.Errorf("%q: %v", text, err)
		}
	}
}
