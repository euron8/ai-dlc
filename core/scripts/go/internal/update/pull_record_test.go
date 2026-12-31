package update

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

func TestPullRecord(t *testing.T) {
	basetest.Beside(t)
	w, c := basetest.WorldToChange(t, basetest.BetweenRuns, basetest.Installed())
	u := newPullUp(t)
	_, err := CloneFetch(w, CloneSpec{Project: w.Root, Upstream: u.dir})
	must(t, err)
	put(t, w.Root, ".claude/schemas/pipeline-state-paths.json", pullTestSchema)
	for _, f := range []string{"clean.md", "dirty.md", "named dirty.md", "pulled.md", "asked.md", "same.md", classifyOut + "private/s", "_bmad-output/specs/led", "_bmad-output/specs/x"} {
		put(t, w.Root, f, "head\n")
	}
	must(t, os.Symlink("pulled.md", filepath.Join(w.Root, "link")))
	git(t, w, w.Root, "add", "-A")
	git(t, w, w.Root, "commit", "-qm", "project")
	put(t, w.Root, "dirty.md", "mine\n")
	put(t, w.Root, "named dirty.md", "mine\n")
	put(t, w.Root, "asked.md", "mine\n")
	put(t, w.Root, "same.md", "mine\n")
	put(t, w.Root, "untracked before", "mine\n")
	p, gitDir, err := pullProject(w)
	must(t, err)
	before, err := pullStatusNow(p, true)
	must(t, err)
	file := func(name string) string { return filepath.Join(gitDir, "ai-dlc-pull", name) }
	keep := func(name string, text []byte) { put(t, gitDir, "ai-dlc-pull/"+name, string(text)) }
	keep("dirty-snapshot", pullSnapshotFormat(pullSnapshot{Theirs: u.ships, Run: "run-1-1", Rows: before}))
	keep("run-1-1/apply.out", []byte("WORKLIST\tx\tnamed dirty.md\tdetail\nWORKLIST\tx\tsame.md\tdetail\n"))
	// An ignore list of another run says nothing of this pull.
	keep("dirty-snapshot.ignored", pullIgnoredFormat(pullIgnored{Theirs: u.ships, Run: "run-0-9", Paths: []string{"new.md"}}))
	_, err = KeyLedgerAdd(p, KeyLedgerRow{Family: "kept", Path: "asked.md", Digest: strings.Repeat("a", 64), State: strings.Repeat("b", 40), Theirs: u.ships})
	must(t, err)
	put(t, w.Root, "pulled.md", "theirs\n")
	blob := func(path string) string { id, err := pullHeld(p, path); must(t, err); return id }
	keep("pull-writes", pullWritesFormat(pullWrites{Theirs: u.ships, Rows: []pullWrite{{"pulled.md", blob("pulled.md")}, {"named dirty.md", blob("named dirty.md")}}}))
	keep("pull-writes.delivered", []byte(u.ships+"\n"))
	var listed []string
	record := func(args ...string) (base.Result, string, string) {
		t.Helper()
		return pullProgram(w, c, func(w base.World) base.Result {
			return pullRecord(w, append([]string{u.base, u.ships}, args...), func(base.World, string, string) ([]string, error) { return listed, nil })
		})
	}
	read := func(name string) string {
		t.Helper()
		b, err := os.ReadFile(file(name))
		if err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		return string(b)
	}

	// Edits since the last step. Only the pull's files and those that were clean before are asked about: not an own edit that was
	// there before, a state file or a ledger.
	put(t, w.Root, "pulled.md", "by hand\n")
	put(t, w.Root, "clean.md", "by hand\n")
	put(t, w.Root, "dirty.md", "mine again\n")
	put(t, w.Root, "named dirty.md", "by hand\n")
	put(t, w.Root, classifyOut+"private/s", "state\n")
	put(t, w.Root, "_bmad-output/specs/led", "a ledger\n")
	put(t, w.Root, "_bmad-output/specs/x", "a repair\n")
	put(t, w.Root, "asked.md", "by hand\n")
	put(t, w.Root, "new.md", "new\n")
	put(t, w.Root, "staged new", "new\n")
	git(t, w, w.Root, "add", "--", "staged new")
	must(t, os.Remove(filepath.Join(w.Root, "link")))
	must(t, os.Symlink("clean.md", filepath.Join(w.Root, "link")))
	for _, d := range ApplyGoSiblings() {
		put(t, w.Root, d+"/x", "left behind\n")
	}
	put(t, w.Root, "made/by-the-gate", "report\n")
	listed = []string{"made/by-the-gate"}
	was := read("pull-writes")
	r, out, errOut := record("--", "clean.md")
	for _, part := range []string{"NOTE pull-writes-moved pulled.md recorded ", "NOTE pull-writes-moved named dirty.md recorded ", "NOTE pull-writes-moved asked.md recorded none now ", "NOTE pull-writes-moved _bmad-output/specs/x recorded none now "} {
		if !strings.Contains(out, part) {
			t.Errorf("no %q in %q", part, out)
		}
	}
	if r.Exit != 1 || r.Values["outcome"] != "refused" || strings.Count(out, "NOTE ") != 7 || !strings.Contains(out, "NOTE pull-writes-moved link recorded none now L:clean.md\n") || !strings.Contains(out, "NOTE pull-writes-moved new.md recorded none now ") || !strings.Contains(out, "NOTE pull-writes-moved staged new recorded none now ") || !strings.HasSuffix(out, "REFUSED record-path-unnamed rc=1\n") {
		t.Errorf("not all named: %+v %q", r, out)
	}
	if command := NextStep(PullRecordVerb, u.base, u.ships, "--", "pulled.md", "named dirty.md", "_bmad-output/specs/x", "asked.md", "clean.md"); !strings.Contains(errOut, command) {
		t.Errorf("no whole command %q in %q", command, errOut)
	}
	if read("pull-writes") != was || read("pull-writes.rerecorded") != "" || read("pull-writes.delivered") == "" {
		t.Error("a refusal wrote a record")
	}

	// All named: the record holds what is there now, and the files taken are kept for deliver to tell of.
	r, out, _ = record("--", "clean.md", "pulled.md", "named dirty.md", "_bmad-output/specs/x", "asked.md", "new.md", "staged new", "link", "never touched")
	if r.Exit != 0 || r.Values["outcome"] != "recorded" || out != "NOTE pull-writes-recorded 9 "+u.ships+"\n" {
		t.Fatalf("named: %+v %q", r, out)
	}
	k, err := pullKeptRead(w, gitDir)
	must(t, err)
	got := map[string]string{}
	for _, row := range k.Writes.Rows {
		got[row.Path] = row.Blob
	}
	for _, path := range []string{"clean.md", "pulled.md", "named dirty.md", "_bmad-output/specs/x", "new.md", "asked.md", "same.md", "link", "staged new"} {
		if got[path] != blob(path) {
			t.Errorf("%s: %q", path, got[path])
		}
	}
	if len(got) != 9 || len(k.Retaken) != 8 || k.RetakenFor != u.ships || k.Delivered != "" {
		t.Errorf("records: %v %v %q %q", got, k.Retaken, k.RetakenFor, k.Delivered)
	}

	// Nothing moved: the same record, and nothing more to tell.
	if r, _, _ := record(); r.Exit != 0 || strings.Count(read("pull-writes.rerecorded"), "\n") != 9 {
		t.Errorf("again: %+v %q", r, read("pull-writes.rerecorded"))
	}

	// What stops it.
	stops := func(name string, exit int, line string) {
		t.Helper()
		if r, out, _ := record(); r.Exit != exit || out != line+"\n" {
			t.Errorf("%s: %+v %q", name, r, out)
		}
	}
	put(t, w.Root, "clean.md", "again\n")
	put(t, w.Root, ".claude/schemas/pipeline-state-paths.json", "{}")
	if r, out, errOut := record("--", ".claude/schemas/pipeline-state-paths.json", "clean.md"); r.Exit != 0 || !strings.Contains(errOut, "cannot be told from the project") {
		t.Errorf("no declaration of the state: %+v %q %q", r, out, errOut)
	}
	put(t, w.Root, ".claude/schemas/pipeline-state-paths.json", pullTestSchema)
	if r, out, _ := record("--", "clean.md", ".claude/schemas/pipeline-state-paths.json"); r.Exit != 0 {
		t.Fatalf("the declaration is back: %+v %q", r, out)
	}
	if told := read("pull-writes.rerecorded"); !strings.Contains(told, "\npulled.md\n") {
		t.Errorf("what was taken first is told no more: %q", told)
	}
	was = read("pull-writes")
	put(t, w.Root, KeyDecisionsRel, "junk\n")
	stops("a damaged decisions file", 2, "REFUSED record-read rc=2")
	must(t, os.Remove(filepath.Join(w.Root, KeyDecisionsRel)))
	keep("pull-writes", []byte("junk\n"))
	stops("a damaged record", 2, "REFUSED record records rc=2")
	keep("pull-writes", pullWritesFormat(pullWrites{Theirs: u.docs}))
	stops("another pull's record", 1, "REFUSED record-no-record rc=1")
	keep("pull-writes", []byte(was))
	put(t, w.Root, applyMarkerRel, "junk\n")
	stops("a damaged mark of an apply", 1, "REFUSED record-pull-unfinished rc=1")
	must(t, applyMarkerWrite(w, applyMarker{Base: u.base, Theirs: u.ships}))
	stops("an apply without a finish", 1, "REFUSED record-pull-unfinished rc=1")
	if r, _, errOut := record("--"); r.Exit != 2 || !strings.Contains(errOut, PullRecordVerb) {
		t.Errorf("no path after --: %d %q", r.Exit, errOut)
	}
}

const pullTestSchema = `{"root":"_bmad-output","block_begin":"# b","block_end":"# e","out_of_root":[],"paths":[
{"name":".run","transient":true,"ignore":"` + classifyOut + `.run/","producer":"core/a","reason":"r"},
{"name":"operator-requests-history.md","transient":false,"producer":"core/a","reason":"r"},
{"name":"private","transient":false,"producer":"core/a","reason":"r"},
{"name":"specs","transient":false,"producer":"core/a","reason":"r","ledgers":[{"name":"led","producer":"core/a","reason":"r"}]}]}`

// pullProgram runs a step as one program does: what it holds is given back when it ends.
func pullProgram(w base.World, c *basetest.Control, step func(base.World) base.Result) (base.Result, string, string) {
	exits := base.NewExits()
	w = w.WithExits(exits)
	w.Lock = base.OSLockExits(w.Pid, w.Alive, exits)
	return pullRan(c, func() base.Result { defer exits.Run(); return step(w) })
}
