package update

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

func TestPullRegisterDrift(t *testing.T) {
	basetest.Beside(t)
	w, c := basetest.World(t, basetest.Installed())
	u := newPullUp(t, w)
	if _, err := CloneFetch(w, CloneSpec{Project: w.Root, Upstream: u.dir}); err != nil {
		t.Fatal(err)
	}
	commit := func(path string) string {
		put(t, w.Root, path, path)
		git(t, w, w.Root, "add", "--", path)
		git(t, w, w.Root, "commit", "-qm", path)
		return git(t, w, w.Root, "rev-parse", "HEAD")
	}
	first := commit("src/own")
	dir := filepath.Join(w.Root, ".git/ai-dlc-pull")
	record := filepath.Join(dir, "hard-remedies")
	read := func(path string) string {
		t.Helper()
		b, err := os.ReadFile(path)
		if err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		return string(b)
	}
	snapshot := func(run string) {
		put(t, w.Root, ".git/ai-dlc-pull/dirty-snapshot", string(pullSnapshotFormat(pullSnapshot{Version: "2", Theirs: u.ships, Run: run})))
	}
	done := ClassifyRegistered{Outcome: "registered", Override: "o.md", Reverted: "core.md", Lines: []string{"REGISTERED  o.md"}}
	var fails error
	calls := 0
	register := func(_ base.World, r ClassifyRefs, core string, write bool) (ClassifyRegistered, error) {
		calls++
		if r.Base != u.base || r.Theirs != u.ships || core != "core/team-roles/x.md" || !write {
			t.Errorf("asked %s %s %q %v", r.Base, r.Theirs, core, write)
		}
		return done, fails
	}
	var listed []string
	var unlisted error
	artifacts := func(base.World, string, string) ([]string, error) { return listed, unlisted }
	step := func() (base.Result, string, string) {
		return pullRan(c, func() base.Result {
			return pullDrift(w, []string{u.base, u.ships, "team-roles/x.md"}, register, artifacts)
		})
	}
	succeeds := func(name string) string {
		t.Helper()
		r, out, errOut := step()
		if r.Exit != 0 || r.Values["outcome"] != "registered" || out != "REGISTERED  o.md\n" {
			t.Fatalf("%s: %+v %q %q", name, r, out, errOut)
		}
		return errOut
	}
	want := func(name, text string) {
		t.Helper()
		if got := read(record); got != text {
			t.Errorf("%s: %q, want %q", name, got, text)
		}
	}
	head := func(run, id string) string { return "ai-dlc-hard-remedies 2 " + run + " " + id + "\n" }

	// No snapshot: the registration stands and the line says the record was not kept.
	must(t, os.MkdirAll(dir, 0o755))
	if errOut := succeeds("no snapshot"); !strings.Contains(errOut, "could not join the hard-remedies record") {
		t.Errorf("no snapshot: %q", errOut)
	}
	want("no snapshot", "")

	snapshot("run-2-1")
	succeeds("a new record")
	want("a new record", head("run-2-1", first)+"o.md\ncore.md\n")
	if got := read(record + ".dropped"); got != "" {
		t.Errorf("nothing was dropped: %q", got)
	}

	done.Extension = "e.md"
	succeeds("added to")
	want("added to", head("run-2-1", first)+"o.md\ncore.md\ne.md\n")

	// Only a file the pull stages was committed since: the record stands, its head kept.
	commit(KeyDecisionsRel)
	done = ClassifyRegistered{Outcome: "registered", Override: "o.md", Reverted: "z.md", Lines: done.Lines}
	succeeds("after the pull's own commit")
	want("after the pull's own commit", head("run-2-1", first)+"o.md\ncore.md\ne.md\nz.md\n")

	// So does one the pull's artifacts list names.
	commit("made/by-the-gate")
	listed = []string{"made/by-the-gate"}
	succeeds("a listed artifact")
	want("a listed artifact", head("run-2-1", first)+"o.md\ncore.md\ne.md\nz.md\n")

	// A list that cannot be read stops the step before anything is written.
	unlisted = errors.New("the list cannot be read")
	before := calls
	if r, out, _ := step(); r.Exit != 2 || out != "REFUSED register-drift records rc=2\n" || calls != before {
		t.Errorf("an unreadable list: %+v %q", r, out)
	}
	done.Reverted = "w.md"
	want("an unreadable list", head("run-2-1", first)+"o.md\ncore.md\ne.md\nz.md\n")
	unlisted, listed = nil, nil

	// A file of the project's own, with nothing to say what is core, drops the record.
	put(t, w.Root, "o.md", "o")
	succeeds("a commit of the project's own")
	own := git(t, w, w.Root, "rev-parse", "HEAD")
	want("a commit of the project's own", head("run-2-1", own)+"o.md\nw.md\n")
	if got := read(record + ".dropped"); !strings.HasSuffix(got, "\no.md classifier-unavailable\n") {
		t.Errorf("dropped, no classifier: %q", got)
	}
	must(t, os.Remove(record+".dropped"))
	done.Reverted = "z.md"

	// Another run's record is dropped without a word; an apply since the run drops it too.
	snapshot("run-3-1")
	now := git(t, w, w.Root, "rev-parse", "HEAD")
	succeeds("another run")
	want("another run", head("run-3-1", now)+"o.md\nz.md\n")
	put(t, w.Root, ".git/ai-dlc-pull/run-2-9/apply.out", "")
	done.Reverted = "y.md"
	succeeds("an earlier run's apply")
	want("an earlier run's apply", head("run-3-1", now)+"o.md\nz.md\ny.md\n")
	put(t, w.Root, ".git/ai-dlc-pull/run-3-2/apply.out", "")
	succeeds("an apply since")
	want("an apply since", head("run-3-1", now)+"o.md\ny.md\n")
	if got := read(record + ".dropped"); got != "" {
		t.Errorf("dropped without a reason: %q", got)
	}
	must(t, os.RemoveAll(filepath.Join(dir, "run-3-2")))

	// A record of another version is dropped and disclosed: each path that is still there.
	put(t, w.Root, "kept.md", "k")
	put(t, w.Root, ".git/ai-dlc-pull/hard-remedies", "ai-dlc-hard-remedies 1 run-3-1\nkept.md\ngone.md\n")
	succeeds("another version")
	want("another version", head("run-3-1", now)+"o.md\ny.md\n")
	if got := read(record + ".dropped"); got != "ai-dlc-hard-remedies-dropped 1 "+u.ships+"\nkept.md unknown-header\n" {
		t.Errorf("dropped: %q", got)
	}

	// A head that is no ancestor.
	put(t, w.Root, ".git/ai-dlc-pull/hard-remedies", head("run-3-1", strings.Repeat("1", 40))+"kept.md\n")
	succeeds("not a descendant")
	if got := read(record + ".dropped"); !strings.HasSuffix(got, "kept.md unknown-header\nkept.md not-descendant\n") {
		t.Errorf("not a descendant: %q", got)
	}

	// A damaged record or snapshot stops the step before anything is written.
	for _, damage := range []string{"hard-remedies", "dirty-snapshot"} {
		old := read(filepath.Join(dir, damage))
		put(t, w.Root, ".git/ai-dlc-pull/"+damage, "junk\n")
		before := calls
		if r, out, _ := step(); r.Exit != 2 || out != "REFUSED register-drift records rc=2\n" || calls != before {
			t.Errorf("a damaged %s: %+v %q", damage, r, out)
		}
		put(t, w.Root, ".git/ai-dlc-pull/"+damage, old)
	}

	// Refusals and failures record nothing.
	kept := read(record)
	done = ClassifyRegistered{Outcome: "layer-exists", Lines: []string{"why"}}
	if r, out, _ := step(); r.Exit != 1 || r.Values["outcome"] != "layer-exists" || out != "why\nPENDING register-drift layer-exists\n" {
		t.Errorf("a refusal: %+v %q", r, out)
	}
	done = ClassifyRegistered{Outcome: "registered", Override: "n.md", Reverted: "n2.md"}
	fails = errors.New("unreadable")
	if r, out, _ := step(); r.Exit != 2 || out != "REFUSED register-drift rc=2\n" {
		t.Errorf("a failure: %+v %q", r, out)
	}
	want("after a refusal and a failure", kept)
	if r, out, _ := pullRan(c, func() base.Result { return PullRegisterDrift(w, []string{u.base, "main", "x"}) }); r.Exit != 2 || out != "REFUSED register-drift theirs-not-full-id rc=2\n" {
		t.Errorf("a branch for theirs: %+v %q", r, out)
	}
}
