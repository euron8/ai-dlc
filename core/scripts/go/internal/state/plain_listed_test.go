package state

import (
	"errors"
	"os"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// A link that git lists and that leads to a pipe is never opened: the fan-out cannot run, whether git tracks the link or not. The
// same links to plain files are read.
func TestArchFanoutPipe(t *testing.T) {
	basetest.Beside(t)
	k := retroNewToChange(t, basetest.OnlyThisTest)
	far := t.TempDir()
	k.put("docs/plain"+".md", "x\n")
	k.put(retroStateRel(retroPlanning, "s3", "new.md"), "x\n")
	plain := func(name string) {
		t.Helper()
		if err := os.WriteFile(far+"/"+name, []byte("x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	link := func(name string) {
		t.Helper()
		plain(name)
		if err := os.Symlink(far+"/"+name, k.w.Root+"/docs/"+name+".md"); err != nil {
			t.Fatal(err)
		}
	}
	link("tracked")
	k.commit("base")
	link("untracked")
	w, opened := basetest.PlainOnly(k.w)
	k.w = w
	args := []string{"HEAD", "--sprint", "s3"}
	k.want("links to plain files", 0, "listed", ArchFanout, args, "mutable corpus: 4 files", "untracked (not yet git-added): 1\n")
	for _, name := range []string{"tracked", "untracked"} {
		if err := os.Remove(far + "/" + name); err != nil {
			t.Fatal(err)
		}
		basetest.Pipe(t, far+"/"+name)
		k.want(name+" link to a pipe", 2, "", ArchFanout, args, "docs/"+name+".md is neither a plain file nor a directory")
		if err := os.Remove(far + "/" + name); err != nil {
			t.Fatal(err)
		}
		plain(name)
	}
	if at := opened(); len(at) != 0 {
		t.Errorf("opened %q", at)
	}
}

// A remedy marker that is a pipe is one that cannot be read, and is never opened: another work tree's, which only the listing names,
// and this one's. A plain marker under that name says that the refusal of the commit below stands.
func TestSessionMarkerPipe(t *testing.T) {
	w, c := sessionTestCopy(t, sessionTestOneRemote)
	w, opened := basetest.PlainOnly(w)
	sessionTestRecord(t, w, record.PrepushKindBlocked)
	below := sessionTestGit(t, w, "rev-parse", "HEAD")
	syncTestPut(t, w, record.OutputName+"/log.md", "x\n")
	sessionTestWant(t, "the commit", SessionHandoffCommit(w, nil), 0, sessionCommitted)
	const other = sessionRemedyMarkerTree + "a"
	waiver := []string{"--unpublished", "offline"}
	said := func(run func()) string {
		out, errs := len(c.Stdout()), len(c.Stderr())
		run()
		return c.Stdout()[out:] + c.Stderr()[errs:]
	}

	basetest.Pipe(t, w.Root+"/.git/"+other)
	var unread sessionMarkerUnread
	if _, _, err := sessionRefusedBelow(w, record.PrepushStateFor(w, w.Root, "")); !errors.As(err, &unread) {
		t.Errorf("a pipe as another tree's marker: %v", err)
	}
	text := said(func() {
		if r := SessionHandoffFinish(w, waiver); r.Exit != 2 {
			t.Errorf("a pipe as another tree's marker: %+v", r)
		}
	})
	sessionTestHas(t, "a pipe as another tree's marker", text, "refused is unknown: ", other+" is neither a plain file nor a directory")

	if err := os.Remove(w.Root + "/.git/" + other); err != nil {
		t.Fatal(err)
	}
	syncTestPut(t, w, ".git/"+other, below+"\n")
	text = said(func() {
		sessionTestWant(t, "a plain marker", SessionHandoffFinish(w, waiver), 1, sessionHookRefused)
	})
	sessionTestHas(t, "a plain marker", text, "on top of "+below+", which the pre-push hook refused and the marker ", other+" names")

	if err := os.Remove(w.Root + "/.git/" + other); err != nil {
		t.Fatal(err)
	}
	basetest.Pipe(t, sessionTestMarker(w))
	text = said(func() {
		sessionTestWant(t, "a pipe as this tree's marker", SessionHandoffBlocked(w, nil), 1, sessionNotRefused)
	})
	sessionTestHas(t, "a pipe as this tree's marker", text, "stays and nothing was restored: it cannot be read (")
	if at := opened(); len(at) != 0 {
		t.Errorf("opened %q", at)
	}
}

// A remedy's log that is a pipe is never opened. Alone it leaves open whether the refused commit below was mended, which is an error;
// a second log, listed after it, that holds the moves settles the question. A plain log under the first name does so too.
func TestSessionLogPipe(t *testing.T) {
	w, _, _ := sessionTestRemedyWorld(t)
	w, opened := basetest.PlainOnly(w)
	refused := sessionTestGit(t, w, "rev-parse", "HEAD")
	sessionTestRecord(t, w, record.PrepushKindBlocked)
	sessionTestWant(t, "the remedy", SessionHandoffBlocked(w, nil), 1, sessionRemedied)
	own := w.Root + "/.git/" + sessionRemedyLogName
	log, err := os.ReadFile(own)
	if err != nil || len(sessionPairsRead(string(log), refused)) != 2 {
		t.Fatalf("the remedy's log: %q %v", log, err)
	}
	sessionTestWant(t, "the commit", SessionHandoffCommit(w, nil), 0, sessionCommitted)
	if err := os.Remove(own); err != nil {
		t.Fatal(err)
	}
	const first, second = sessionRemedyLogTree + "a", sessionRemedyLogTree + "b"
	sessionTestBelow(t, "no log", w, refused, true)

	basetest.Pipe(t, w.Root+"/.git/"+first)
	_, why, err := sessionRefusedBelow(w, record.PrepushStateFor(w, w.Root, ""))
	if err == nil || why != "" || !strings.Contains(err.Error(), first+" is neither a plain file nor a directory") {
		t.Errorf("a pipe alone: %q %v", why, err)
	}
	syncTestPut(t, w, ".git/"+second, string(log))
	sessionTestBelow(t, "a pipe, and a log that holds the moves", w, refused, false)

	for _, name := range []string{first, second} {
		if err := os.Remove(w.Root + "/.git/" + name); err != nil {
			t.Fatal(err)
		}
	}
	syncTestPut(t, w, ".git/"+first, string(log))
	sessionTestBelow(t, "a plain log alone", w, refused, false)
	if at := opened(); len(at) != 0 {
		t.Errorf("opened %q", at)
	}
}

// `sprint set --listed-in-error` rests on two files that a listing names: the story, and the QA verdict of its newest gate-2 plan. One
// that is a pipe cannot be read: the run ends with exit 2, writes no view and never opens it. The plain file proves the ground.
func TestSprintSetPipe(t *testing.T) {
	w := groundWorld(t)
	view := func(ids string) string {
		return "sprint: 3\nstatus: in_progress\nstories:\n  story-3-1:\n    status: done\n    deferred_acs: " + ids + "\n    file: " + groundStory + "\n"
	}
	files := map[string]string{groundStory: groundHead + groundACs, groundPlans + "3-1-g2-p1.plan": groundPlan(groundStory), groundQA + ".md": groundVerdict("PASS", "| AC5 | PASS |\n", "")}
	strategyPut(t, w, files)
	for _, v := range record.SprintViews {
		strategyPut(t, w, map[string]string{strings.TrimPrefix(record.SprintViewPath("", v), "/"): view("[AC5, AC9, AC1]")})
	}
	both := func(at, want string) {
		t.Helper()
		for _, v := range record.SprintViews {
			if data, err := os.ReadFile(record.SprintViewPath(w.Root, v)); err != nil || string(data) != want {
				t.Errorf("%s: %s: %v\n%s\nwant\n%s", at, v, err, data, want)
			}
		}
	}
	for _, tc := range []struct{ name, file, id, before, after string }{
		{"the story", groundStory, "AC9", "[AC5, AC9, AC1]", "[AC5, AC1]"},
		{"the verdict", groundQA + ".md", "AC5", "[AC5, AC1]", "[AC1]"},
	} {
		w, opened := basetest.PlainOnly(w)
		args := []string{"--story", "story-3-1", "--clear-ac", tc.id, "--listed-in-error"}
		if err := os.Remove(w.Root + "/" + tc.file); err != nil {
			t.Fatal(err)
		}
		basetest.Pipe(t, w.Root+"/"+tc.file)
		r := base.Call(w, record.SprintSetVerb, args...)
		if r.Exit != 2 || len(r.Printed) != 0 || !strings.Contains(string(r.PrintedErr), "/"+tc.file+" is neither a plain file nor a directory") {
			t.Errorf("%s is a pipe: exit %d\n%s%s", tc.name, r.Exit, r.Printed, r.PrintedErr)
		}
		both(tc.name+" is a pipe", view(tc.before))
		if at := opened(); len(at) != 0 {
			t.Errorf("%s is a pipe: opened %q", tc.name, at)
		}

		if err := os.Remove(w.Root + "/" + tc.file); err != nil {
			t.Fatal(err)
		}
		strategyPut(t, w, map[string]string{tc.file: files[tc.file]})
		r = base.Call(w, record.SprintSetVerb, args...)
		if r.Exit != 0 || !strings.Contains(string(r.Printed), "\nnot-deferred: story-3-1 "+tc.id+" "+tc.file+"\n") {
			t.Errorf("%s is plain: exit %d\n%s%s", tc.name, r.Exit, r.Printed, r.PrintedErr)
		}
		both(tc.name+" is plain", view(tc.after))
	}
}
