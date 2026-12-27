package update

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// selfupKilled is the panic that stands for a kill.
type selfupKilled struct{}

// stopped is a push that is killed when git is to move the project's files: at stands for what git had done by then.
func (x *selfupPushWorld) stopped(at func()) {
	x.t.Helper()
	x.stoppedOnTheWayTo(selfupBranchHead, at)
}

func (x *selfupPushWorld) stoppedOnTheWayTo(branch string, at func()) {
	x.t.Helper()
	whole, killed := x.w, false
	x.w.Run = func(c base.Cmd) base.Out {
		if c.Dir == x.w.Root && len(c.Argv) > 4 && c.Argv[1] == "checkout" && strings.HasPrefix(c.Argv[4], branch) {
			at()
			killed = true
			panic(selfupKilled{})
		}
		return whole.Run(c)
	}
	func() {
		defer func() {
			if e := recover(); e != nil && e != any(selfupKilled{}) {
				panic(e)
			}
		}()
		x.push()
	}()
	x.w = whole
	if !killed {
		x.t.Fatal("the push never came to the checkout")
	}
	os.RemoveAll(filepath.Join(x.w.Root, ".git/ai-dlc-pull", selfupLockName))
}

// pushOn is a push after one that was cut short. The first call puts the Go files back and asks for a second, which is
// then a program built from whole files.
func (x *selfupPushWorld) pushOn() (base.Result, string) {
	x.t.Helper()
	if r, out := x.push(); r.Exit != 2 || !strings.Contains(out, "\x60"+NextStep(SelfupPushVerb, "--dist", x.dist.w.Root, x.v[0], x.v[1], x.w.Root, "origin")+"\x60 once more") {
		x.t.Errorf("a program built from two releases went on: %+v\n%s", r, out)
	}
	return x.push()
}

// whole runs the note's git commands as a shell does: the second whatever the first answered.
func (x *selfupPushWorld) whole(note selfupNote) error {
	one, two, ok := strings.Cut(note.Whole, "; git ")
	if !ok {
		x.t.Fatalf("not two commands: %s", note.Whole)
	}
	selfupGit(x.run, base.Cmd{}, strings.Fields(one)[1:]...)
	_, err := selfupGit(x.run, base.Cmd{}, strings.Fields(two)...)
	return err
}

// Git stopped half way through the project's files: the gate names the way out, and the push takes it.
func TestSelfupPushMendsAHalfWrittenProject(t *testing.T) {
	basetest.Beside(t)
	x := selfupPushWorldMake(t)
	x.ready()
	again := x.save()
	goAt := x.place(incomingGo)
	half := func() {
		x.put(x.place(selfupTool), "1.2.0\n")
		x.put(x.place(selfupHookFile), selfupHookText[:20])
		x.put(goAt+"/b/new.go", "package b\n")
		os.Remove(filepath.Join(x.w.Root, goAt, "a/gone.go"))
		os.Remove(filepath.Join(x.w.Root, StampRel))
	}
	x.stopped(half)
	if a := x.gate(); a.Outcome != SelfupUndecided || a.Record != "" || !strings.Contains(selfupShown(a), "`"+NextStep(SelfupPushVerb, "--dist", x.dist.w.Root, x.v[0], x.v[1], x.w.Root, "origin")+"`") {
		t.Errorf("the gate: %+v\n%s", a, selfupShown(a))
	}
	r, out := x.pushOn()
	if r.Exit != 0 || !strings.HasPrefix(out, "PUSHED\n") || x.git("status", "--porcelain") != "" || x.git("rev-parse", "HEAD^") != x.head {
		t.Errorf("%+v\n%s\n%s", r, out, x.git("status", "--porcelain"))
	}

	again()
	work := goAt + "/a/f.go"
	x.stopped(func() { half(); x.put(work, "mine\n"); x.put(StampRel, "version: 1") })
	r, out = x.pushOn()
	if r.Exit != 1 || !strings.HasPrefix(out, "PATH-UNCOMMITTED 1\n") || !strings.Contains(out, "\npath: "+work+"\n") || x.read(work) != "mine\n" {
		t.Errorf("with somebody's work: %+v\n%s", r, out)
	}
	x.git("checkout", "-q", "--", work)
	x.asBefore("with somebody's work")

	// After the kill the project went on: a file staged with what the commit under the self-update had is its own work.
	again()
	tool := x.place(selfupTool)
	x.stopped(func() {})
	x.put(tool, "mine\n")
	x.git("commit", "-qm", "mine", "--", tool)
	x.put(tool, "1.1.0\n")
	x.git("add", tool)
	x.put(tool, "mine\n")
	x.push()
	if got := x.git("show", ":"+tool); got != "1.1.0" {
		t.Errorf("work that was staged after the kill was put back: %q", got)
	}

	// The branch is gone, and git has dropped the commit since.
	again()
	record := x.gate().Record
	text, err := selfupNoteText(selfupNote{Old: x.old, Branch: selfupBranchHead + "1.2.0-x", Commit: strings.Repeat("a", 40), Record: record, Again: "again", Whole: "whole", Marker: selfupNoMarker})
	if err != nil {
		t.Fatal(err)
	}
	x.put(".git/ai-dlc-pull/"+selfupNoteName, string(text))
	if r, out = x.push(); r.Exit != 0 || !strings.HasPrefix(out, "PUSHED\n") {
		t.Errorf("a note of nothing: %+v\n%s", r, out)
	}
}

// The program that mends is built from the Go tree that is half written. When it does not build, one git command from
// the note makes that tree whole, and the push goes on.
func TestSelfupPushWholeWithGitAlone(t *testing.T) {
	basetest.Beside(t)
	x := selfupPushWorldMake(t)
	x.ready()
	goAt := x.place(incomingGo)
	x.stopped(func() {
		x.put(goAt+"/a/f.go", "package a // n")
		x.put(goAt+"/b/new.go", "package b\n")
		os.Remove(filepath.Join(x.w.Root, goAt, "a/gone.go"))
		os.Remove(filepath.Join(x.w.Root, goAt, "launch"))
	})
	note, err := selfupNoteParse([]byte(x.read(".git/ai-dlc-pull/" + selfupNoteName)))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(x.c.Stderr(), "run `"+note.Whole+"`") {
		t.Errorf("not said before git began:\n%s", x.c.Stderr())
	}
	lock := filepath.Join(x.w.Root, ".git/index.lock")
	x.put(".git/index.lock", "") // a git that is killed leaves it
	if err := x.whole(note); err == nil || !strings.Contains(x.c.Stderr(), "/.git/index.lock or another lock file exists") {
		t.Errorf("git ran beside its own lock (%v), or the push did not speak of it:\n%s", err, x.c.Stderr())
	}
	os.Remove(lock)
	for _, name := range []string{"the checkout was stopped", "and then a mending too"} {
		if err := x.whole(note); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		if got := x.git("diff", "--name-only", note.Commit, "--", goAt) + x.git("ls-files", "--others", "--", goAt); got != "" {
			t.Errorf("%s: the Go tree is not the release's: %s", name, got)
		}
		if name == "the checkout was stopped" {
			x.put(goAt+"/a/gone.go", "package a // gone\n") // git's index is the release's now
		}
	}
	if r, out := x.pushOn(); r.Exit != 0 || !strings.HasPrefix(out, "PUSHED\n") || x.git("status", "--porcelain") != "" || x.git("rev-parse", "HEAD^") != x.head {
		t.Errorf("%+v\n%s\n%s", r, out, x.git("status", "--porcelain"))
	}
}

// Git can move the project, answer 0 and have failed to write a file.
func TestSelfupPushCheckoutThatFellShort(t *testing.T) {
	basetest.Beside(t)
	x := selfupPushWorldMake(t)
	x.ready()
	dir := filepath.Join(x.w.Root, x.place(incomingGo), "a")
	t.Cleanup(func() { os.Chmod(dir, 0o755) })
	whole := x.w
	x.w.Run = func(c base.Cmd) base.Out {
		if c.Dir == x.w.Root && len(c.Argv) > 1 && c.Argv[1] == "checkout" {
			os.Chmod(dir, 0o555)
		}
		return whole.Run(c)
	}
	r, out := x.push()
	if r.Exit != 2 || !strings.HasPrefix(out, selfupRowUndecided+"\t") || x.remote() != "" {
		t.Errorf("%+v\n%s", r, out)
	}
	x.w = whole
	os.Chmod(dir, 0o755)
	if r, out = x.pushOn(); r.Exit != 0 || !strings.HasPrefix(out, "PUSHED\n") || x.git("status", "--porcelain") != "" {
		t.Errorf("once it can be written: %+v\n%s\n%s", r, out, x.git("status", "--porcelain"))
	}
}

// Git writes and stages every file before it moves HEAD, and can fail or be killed there.
func TestSelfupPushStoppedBeforeHead(t *testing.T) {
	basetest.Beside(t)
	x := selfupPushWorldMake(t)
	x.ready()
	x.put(".git/HEAD.lock", "")
	if r, out := x.push(); r.Exit != 2 || !strings.HasPrefix(out, selfupRowUndecided+"\t") {
		t.Errorf("HEAD cannot be moved: %+v\n%s", r, out)
	}
	x.asBefore("HEAD cannot be moved")

	whole := x.w
	x.stopped(func() {
		whole.Run(base.Cmd{Dir: x.w.Root, Argv: []string{"git", "checkout", "-q", strings.TrimPrefix(x.git("for-each-ref", "--format=%(refname)", "refs/heads/"+selfupBranchHead+"*"), "refs/heads/")}})
	})
	os.Remove(filepath.Join(x.w.Root, ".git/HEAD.lock"))
	if x.git("diff", "--cached", "--name-only") == "" {
		t.Fatal("git staged nothing, so this is not the state meant")
	}
	x.put(".git/index.lock", "")
	if a := x.gate(); a.Outcome != SelfupUndecided || !strings.Contains(selfupShown(a), "index.lock") {
		t.Errorf("the gate beside git's own lock:\n%s", selfupShown(a))
	}
	if r, out := x.push(); r.Exit != 2 || !strings.Contains(out, "index.lock") {
		t.Errorf("beside git's own lock: %+v\n%s", r, out)
	}
	os.Remove(filepath.Join(x.w.Root, ".git/index.lock"))
	if r, out := x.pushOn(); r.Exit != 0 || !strings.HasPrefix(out, "PUSHED\n") || x.git("status", "--porcelain") != "" {
		t.Errorf("after: %+v\n%s\n%s", r, out, x.git("status", "--porcelain"))
	}
}

// On the way back too: every file is the old branch's by then, and staged, on the self-update's branch.
func TestSelfupPushStoppedBeforeHeadOnTheWayBack(t *testing.T) {
	basetest.Beside(t)
	x := selfupPushWorldMake(t)
	x.ready()
	x.hook("#!/bin/sh\n: >.git/HEAD.lock\nexit 4\n")
	r, out := x.push()
	if on := x.read(".git/HEAD"); r.Exit != 1 || !strings.HasPrefix(out, "HOOK-REFUSED 4 ") || !strings.HasPrefix(on, "ref: refs/heads/"+selfupBranchHead) || x.git("diff", "--cached", "--name-only") == "" {
		t.Fatalf("on %s: %+v\n%s", on, r, out)
	}
	os.Remove(filepath.Join(x.w.Root, ".git/HEAD.lock"))
	x.hook(selfupHookText)
	// The record of the push that was refused stays, for the operator.
	if r, out = x.pushOn(); r.Exit != 0 || !strings.HasPrefix(out, "PUSHED\n") || x.git("status", "--porcelain") != "?? "+selfupReports+"/self-update-push-20300102T030405Z.md" {
		t.Errorf("after: %+v\n%s\n%s", r, out, x.git("status", "--porcelain"))
	}
}

// A checkout back that was killed before git wrote its index: a file only the old branch has is then untracked, and one
// git restore would leave it, in a Go tree that may no longer build.
func TestSelfupPushKilledOnTheWayBack(t *testing.T) {
	basetest.Beside(t)
	x := selfupPushWorldMake(t)
	x.ready()
	again := x.save()
	goAt := x.place(incomingGo)
	x.hook("#!/bin/sh\nexit 4\n")
	x.stoppedOnTheWayTo(x.old, func() { x.put(goAt+"/a/gone.go", "package a // gone\n") })
	note, err := selfupNoteParse([]byte(x.read(".git/ai-dlc-pull/" + selfupNoteName)))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(x.c.Stderr(), "run `"+note.Whole+"`") {
		t.Errorf("not said before git began:\n%s", x.c.Stderr())
	}
	for _, name := range []string{"the checkout was stopped", "and then a mending too"} {
		if err := x.whole(note); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		if got := x.git("diff", "--name-only", x.old, "--", goAt) + x.git("ls-files", "--others", "--", goAt); got != "" {
			t.Errorf("%s: the Go tree is not the old branch's: %s", name, got)
		}
		if name == "the checkout was stopped" {
			x.put(goAt+"/b/new.go", "package b\n") // git's index is the old branch's now
		}
	}
	x.hook(selfupHookText)
	if r, out := x.pushOn(); r.Exit != 0 || !strings.HasPrefix(out, "PUSHED\n") || x.git("status", "--porcelain") != "" {
		t.Errorf("after: %+v\n%s\n%s", r, out, x.git("status", "--porcelain"))
	}

	// Git moves HEAD and answers 0 when a full disk cut a file short, so the project can stand on the branch whose file
	// was not written to its end.
	again()
	x.hook("#!/bin/sh\nexit 4\n")
	x.stoppedOnTheWayTo(x.old, func() { x.put(x.place(selfupHookFile), selfupHookText[:20]) })
	x.hook(selfupHookText)
	if r, out := x.push(); r.Exit != 0 || !strings.HasPrefix(out, "PUSHED\n") || x.git("status", "--porcelain") != "" {
		t.Errorf("a file cut short: %+v\n%s\n%s", r, out, x.git("status", "--porcelain"))
	}
}

// applied stands for an apply of the same release: it writes the bytes the self-update's commit has, and moves the
// stamp only at its end.
func (x *selfupPushWorld) applied(commit string, finished bool) {
	x.t.Helper()
	x.git("restore", "--source="+commit, "--worktree", "--", ".", ":(exclude)"+StampRel, ":(exclude)"+selfupReports)
	os.Remove(filepath.Join(x.w.Root, x.place(incomingGo), "a/gone.go"))
	if !finished {
		x.put(KeyApplyingRel, "this pull\n")
		return
	}
	proj, err := ProjOpen(x.w, x.w.Root)
	must(x.t, err)
	pair := StampPair{Version: "1.2.0", Commit: x.v[1]}
	must(x.t, StampWrite(proj, &pair, &pair))
}

// unfinished is what an apply is told before it starts.
func (x *selfupPushWorld) unfinished(name string, want bool) {
	x.t.Helper()
	remedy, got, err := SelfupPushUnfinished(x.w, x.w.Root)
	if err != nil || got != want || got && remedy != NextStep(SelfupPushVerb, "--dist", x.dist.w.Root, x.v[0], x.v[1], x.w.Root, "origin") {
		x.t.Errorf("%s: unfinished %v, %q, %v; want %v", name, got, remedy, err, want)
	}
}

// An apply that comes between a push that was killed and the next one writes the very bytes a checkout does. They are
// its work, and the push must not take them back.
func TestSelfupPushAfterAnApply(t *testing.T) {
	basetest.Beside(t)
	x := selfupPushWorldMake(t)
	x.unfinished("no push", false)
	x.put(".git/info/exclude", KeyApplyingRel+"\n")
	clean := x.save()
	for _, c := range []struct {
		name             string
		finished, before bool // before: the marker of an older pull stood when the push began
	}{{"an apply that is not finished", false, false}, {"one over an older marker", false, true}, {"a finished one", true, false}} {
		clean()
		if c.before {
			x.put(KeyApplyingRel, "an older pull\n")
		}
		x.ready()
		x.stopped(func() {})
		x.unfinished(c.name+", before it", true)
		note, err := selfupNoteParse([]byte(x.read(".git/ai-dlc-pull/" + selfupNoteName)))
		must(t, err)
		x.applied(note.Commit, c.finished)
		x.unfinished(c.name, false)
		if _, open, err := SelfupPushUnfinished(inheriting(x.w, "GIT_DIR="+x.dist.w.Root+"/.git"), x.w.Root); err != nil || open {
			t.Errorf("%s, with another repository's GIT_DIR: %v, %v", c.name, open, err)
		}
		was := x.git("status", "--porcelain", "-uall") + x.git("diff")
		if a := x.gate(); a.Outcome != SelfupUndecided || a.Record != "" || !strings.Contains(selfupShown(a), "Finish that pull and commit it") || strings.Contains(selfupShown(a), "`") {
			t.Errorf("%s: the gate: %+v\n%s", c.name, a, selfupShown(a))
		}
		if r, out := x.push(); r.Exit != 2 || !strings.Contains(out, "Finish that pull and commit it") {
			t.Errorf("%s: %+v\n%s", c.name, r, out)
		}
		if now := x.git("status", "--porcelain", "-uall") + x.git("diff"); now != was {
			t.Errorf("%s: the push changed the apply's work\nwas %s\nnow %s", c.name, was, now)
		}
	}
	// The pull is committed: the next push has nothing to put back, and drops what the stopped one left.
	x.git("add", "-A")
	x.git("commit", "-qm", "the pull")
	x.head = x.git("rev-parse", "HEAD")
	x.unfinished("committed", false)
	x.push()
	x.asBefore("once the pull is committed")
	if got := x.read(x.place(selfupTool)); got != "1.2.0\n" {
		t.Errorf("the pull's tool file was taken back: %q", got)
	}

	// Another repository's GIT_DIR in the environment changes nothing: the answer is the project's own.
	clean()
	x.ready()
	x.stopped(func() {})
	if _, open, err := SelfupPushUnfinished(inheriting(x.w, "GIT_DIR="+x.dist.w.Root+"/.git"), x.w.Root); err != nil || !open {
		t.Errorf("with another repository's GIT_DIR: %v, %v", open, err)
	}

	// An older pull's marker that did not move is no apply since: the push mends as ever.
	clean()
	x.put(KeyApplyingRel, "an older pull\n")
	x.ready()
	x.stopped(func() { x.put(x.place(selfupTool), "1.2.0\n") })
	x.unfinished("half written beside an older marker", true)
	if r, out := x.push(); r.Exit == 2 || strings.Contains(out, "Finish that pull") || !strings.Contains(x.c.Stderr(), "putting back "+x.place(selfupTool)) {
		t.Errorf("half written beside an older marker: %+v\n%s", r, out)
	}

	// That older pull is given up after the kill, and its marker removed: still no apply since.
	clean()
	x.put(KeyApplyingRel, "an older pull\n")
	x.ready()
	x.stopped(func() { x.put(x.place(selfupTool), "1.2.0\n") })
	must(t, os.Remove(filepath.Join(x.w.Root, KeyApplyingRel)))
	x.unfinished("an older marker removed", true)
	x.push()
	x.asBefore("an older marker removed")

	// The kill came before the gate record stepped aside, and an update came in as a commit: nothing is in the way.
	clean()
	record := x.ready()
	text := x.read(record)
	x.stopped(func() {})
	x.put(record, text)
	proj, err := ProjOpen(x.w, x.w.Root)
	must(t, err)
	must(t, StampWrite(proj, &StampPair{Version: "1.2.0", Commit: x.v[1]}, nil))
	x.git("commit", "-qm", "an update", "--", StampRel)
	if r, out := x.push(); r.Exit != 0 || !strings.HasPrefix(out, "PUSHED\n") {
		t.Errorf("only the gate record was left: %+v\n%s", r, out)
	}

	x.put(".git/ai-dlc-pull/"+selfupNoteName, "not a note\n")
	if _, _, err := SelfupPushUnfinished(x.w, x.w.Root); err == nil {
		t.Error("a note that cannot be read is no answer")
	}
}

// On the self-update's own branch an apply finds the machinery in place, so nothing it does there shows on the commit's
// files. The project must not be moved away under it.
func TestSelfupPushAnApplyOnItsBranch(t *testing.T) {
	basetest.Beside(t)
	x := selfupPushWorldMake(t)
	x.put(".git/info/exclude", KeyApplyingRel+"\n")
	x.ready()
	again := x.save()
	stays := func(name string) {
		t.Helper()
		if on := x.git("symbolic-ref", "--short", "HEAD"); !strings.HasPrefix(on, selfupBranchHead) || x.read(x.place(selfupTool)) != "1.2.0\n" || x.read(KeyApplyingRel) != "this pull\n" {
			t.Errorf("%s: the project was moved to %s under the apply", name, on)
		}
		if _, err := os.Stat(filepath.Join(x.w.Root, ".git/ai-dlc-pull", selfupNoteName)); err != nil {
			t.Errorf("%s: the note: %v", name, err)
		}
	}

	// It begins while the pre-push file runs, and that file refuses.
	x.hook("#!/bin/sh\nprintf 'this pull\\n' >" + KeyApplyingRel + "\nexit 1\n")
	if r, out := x.push(); r.Exit != 1 || !strings.HasPrefix(out, "HOOK-REFUSED 1 ") || !strings.Contains(x.c.Stderr(), "Finish that pull and commit it") {
		t.Errorf("an apply beside the pre-push file: %+v\n%s", r, out)
	}
	stays("beside the pre-push file")

	// The push was killed there, and the apply came after.
	again()
	whole := x.w
	x.w.Run = func(c base.Cmd) base.Out {
		if strings.HasSuffix(c.Argv[0], "hooks/pre-push") {
			panic(selfupKilled{})
		}
		return whole.Run(c)
	}
	func() {
		defer func() {
			if e := recover(); e != any(selfupKilled{}) {
				t.Fatalf("not killed at the pre-push file: %v", e)
			}
		}()
		x.push()
	}()
	x.w = whole
	os.RemoveAll(filepath.Join(x.w.Root, ".git/ai-dlc-pull", selfupLockName))
	x.unfinished("killed at the pre-push file", true)
	x.put(KeyApplyingRel, "this pull\n")
	x.unfinished("and an apply after it", false)
	if a := x.gate(); a.Outcome != SelfupUndecided || !strings.Contains(selfupShown(a), "Finish that pull and commit it") {
		t.Errorf("the gate: %s\n%s", a.Outcome, selfupShown(a))
	}
	if r, out := x.push(); r.Exit != 2 || !strings.Contains(out, "Finish that pull and commit it") {
		t.Errorf("the push: %+v\n%s", r, out)
	}
	stays("after a kill")
	must(t, os.Remove(filepath.Join(x.w.Root, KeyApplyingRel))) // given up: the push goes on
	x.hook(selfupHookText)
	if r, out := x.push(); r.Exit != 0 || !strings.HasPrefix(out, "PUSHED\n") {
		t.Errorf("once that pull is given up: %+v\n%s", r, out)
	}
}
