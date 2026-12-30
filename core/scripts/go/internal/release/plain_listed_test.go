package release

import (
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// A pipe among a package's records is no pass and is never opened. It is listed as the newest record, under the name of a pass of
// these inputs: a good record after it still counts, and alone it leaves the package without a pass. A plain record under that name is a pass.
func TestPassRecordPipe(t *testing.T) {
	t.Parallel()
	l := newPassLab(t)
	var opened func() []string
	l.w, opened = basetest.PlainOnly(l.w)
	l.tests()
	dir := l.w.Root + "/.git/ai-dlc-go-passes/ai-dlc-internal-a/"
	good := l.records("a")[0].Name()
	text, err := os.ReadFile(dir + good)
	l.do(err)
	digest, _, _ := strings.Cut(good, "-")
	name := digest + "-0.1"
	want := func(label, says string, ran ...string) {
		t.Helper()
		if got, said := l.tests(); !slices.Equal(got, ran) || !strings.Contains(said, says) {
			t.Errorf("%s: ran %v, want %v and %q: %s", label, got, ran, says, said)
		}
		if at := opened(); len(at) != 0 {
			t.Errorf("%s: opened %q", label, at)
		}
	}
	const holds = "does not run ai-dlc/internal/a: it passed on "

	basetest.Pipe(t, dir+name)
	newest := time.Unix(4e9, 0)
	l.do(os.Chtimes(dir+name, newest, newest))
	want("a pipe before a good record", holds)
	l.do(os.Remove(dir + good))
	want("a pipe alone", "runs ai-dlc/internal/a: no pass", "a")

	for _, e := range l.records("a") {
		l.do(os.Remove(dir + e.Name()))
	}
	l.do(os.WriteFile(dir+name, text, 0o644))
	want("a plain record alone", holds)
}

// A script of a receipt that is a tracked link to a pipe is never opened: it is a script that could not be read, so the receipt is
// refused. With a plain script behind the same link the receipt is judged.
func TestBacklogTracePipe(t *testing.T) {
	const script = "src/run" + scoreExt
	w := traceRepo(t, "[ -r src/a.txt ] || exit 9; bash "+script+" && grep -qx 'needle' src/a.txt")
	far := t.TempDir() + "/far"
	if err := os.Symlink(far, w.Root+"/"+script); err != nil {
		t.Fatal(err)
	}
	save(t, w)
	w, opened := basetest.PlainOnly(w)

	basetest.Pipe(t, far)
	if v := backlogTraceRule(scoreRunOf(t, w)); v.Err == nil || !strings.Contains(v.Err.Error(), "R13-REFUSED BL-1 closure-unread-script(1)") {
		t.Errorf("a pipe behind the link: %+v", v)
	}
	if err := os.Remove(far); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(far, []byte("true\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if v := backlogTraceRule(scoreRunOf(t, w)); v.Err != nil || !traceNote(v, "R13-PASS\tBL-1\tsrc/a.txt\texit=9") {
		t.Errorf("a plain script behind the link: %+v", v)
	}
	if at := opened(); len(at) != 0 {
		t.Errorf("opened %q", at)
	}
}

// A push gate's marker that is a pipe is never opened: whether that gate runs is not known, so no window opens. A plain marker under
// that name counts as a live gate.
func TestLeadGateMarkerPipe(t *testing.T) {
	t.Parallel()
	l := newLeadLab(t)
	l.plainStamp("a")
	var opened func() []string
	l.w, opened = basetest.PlainOnly(l.w)
	const pid = 4194001
	l.c.SetAlive(pid, basetest.Start)
	git, name := base.World{Root: l.w.Root + "/.git"}, leadGateMarker+itoa(pid)

	basetest.Pipe(t, git.Root+"/"+name)
	l.want(LeadWindowOpen, 2, "", "--confirmed", "s")
	if said := l.c.Stderr(); !strings.Contains(said, name+" cannot be read: ") {
		t.Errorf("a pipe as a marker: %s", said)
	}
	plainGone(t, git.Root+"/"+name)
	put(t, git, name, itoa(pid)+"\n")
	l.want(LeadWindowOpen, 1, "W3", "--confirmed", "s")
	if said := l.c.Stderr(); !strings.Contains(said, "a push gate is live (pid "+itoa(pid)+")") {
		t.Errorf("a plain marker: %s", said)
	}
	if l.state(leadWindowFile) != "no file" || l.rev("HEAD") != l.base {
		t.Error("a window was opened")
	}
	if at := opened(); len(at) != 0 {
		t.Errorf("opened %q", at)
	}
}

// A release's stamp, branch, push log or push exit file that is a pipe is an error and is never opened. With the plain file back the
// release is listed with its push. A pipe that the caller names as the subject file is opened, as any file the caller names is.
func TestLeadReleasePipe(t *testing.T) {
	t.Parallel()
	l := newLeadLab(t)
	stamp := l.plainStamp("a")
	var opened func() []string
	l.w, opened = basetest.PlainOnly(l.w)
	home := base.World{Root: l.home}
	put(t, home, "a/"+leadPushLog, "words\n")
	put(t, home, "a/"+leadPushRC, "0\n")
	for _, name := range []string{leadStampFile, "branch", leadPushLog, leadPushRC} {
		file := "a/" + name
		text := l.state(file)
		plainGone(t, l.home+"/"+file)
		basetest.Pipe(t, l.home+"/"+file)
		from := len(l.c.Stderr())
		l.want(LeadStatus, 2, "")
		if said := l.c.Stderr()[from:]; !strings.Contains(said, file+" cannot be read: ") {
			t.Errorf("a pipe as %s: %s", file, said)
		}
		plainGone(t, l.home+"/"+file)
		put(t, home, file, text)
		from = len(l.c.Stdout())
		l.want(LeadStatus, 0, "")
		if said := l.c.Stdout()[from:]; !strings.Contains(said, "a: stamp "+stamp+",") || !strings.Contains(said, "  push: exit 0, and the branch is not on origin\n") {
			t.Errorf("a plain %s: %s", file, said)
		}
	}
	if at := opened(); len(at) != 0 {
		t.Errorf("opened %q", at)
	}

	typed := t.TempDir() + "/subject"
	basetest.Pipe(t, typed)
	l.want(LeadStamp, 2, "", "--branch", "b", "--subject-file", typed, l.base)
	if at := opened(); !slices.Equal(at, []string{typed}) {
		t.Errorf("a pipe as the subject file: opened %q", at)
	}
}

func plainGone(t *testing.T, path string) {
	t.Helper()
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
}

// The steps that go on from a stamp read its files only when they are plain: the members and the candidates for a restack that stamps
// again, the push's exit file for the look at the push, the body for the merge. A pipe there ends the step with an error, never
// opened; with the plain file back the step goes through.
func TestLeadReleasePipeInSteps(t *testing.T) {
	t.Parallel()
	l := newLeadLab(t)
	l.plainStamp("a")
	l.moveMain(l.commit(l.base, "a file of its own\n", map[string]string{"z": "z\n"}))
	var opened func() []string
	l.w, opened = basetest.PlainOnly(l.w)
	piped := func(file string, run func(base.World, []string) base.Result, args ...string) {
		t.Helper()
		at, aside := l.home+"/"+file, l.home+"/aside"
		if err := os.Rename(at, aside); err != nil {
			t.Fatal(err)
		}
		basetest.Pipe(t, at)
		from := len(l.c.Stderr())
		l.want(run, 2, "", args...)
		if said := l.c.Stderr()[from:]; !strings.Contains(said, file+" cannot be read: ") {
			t.Errorf("a pipe as %s: %s", file, said)
		}
		if got := opened(); len(got) != 0 {
			t.Errorf("a pipe as %s: opened %q", file, got)
		}
		if err := os.Rename(aside, at); err != nil { // over the pipe
			t.Fatal(err)
		}
	}

	piped("a/members", LeadRestack, "--branch", "b")
	piped("a/candidates", LeadRestack, "--branch", "b")
	again := l.want(LeadRestack, 0, "", "--branch", "b").Values
	if again["moved"] != "no" || l.state("b/stamp") != again["stamp"]+"\n" {
		t.Fatalf("a restack that stamps again: %v", again)
	}

	l.git("push", "-q", "--no-verify", "origin", again["stamp"]+":refs/heads/b")
	put(t, base.World{Root: l.home}, "b/"+leadPushRC, "0\n")
	piped("b/"+leadPushRC, LeadVerifyPush)
	l.want(LeadVerifyPush, 0, "")
	piped("b/body", LeadMerge)
	if len(l.pulls) != 0 {
		t.Errorf("a pull request was opened: %+v", l.pulls)
	}
	if merged := l.want(LeadMerge, 0, "").Values; merged["pull"] != "41" {
		t.Errorf("the merge: %v", merged)
	}
}
