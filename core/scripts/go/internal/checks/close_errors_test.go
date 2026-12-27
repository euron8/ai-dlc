package checks

import (
	"errors"
	"os"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// closeErrFS is a file system on which looking at one path fails with an error that is not "not there".
type closeErrFS struct {
	base.FS
	at string
}

// closeErrSame, as the path that fails, makes every asking whether two names are one file fail.
const closeErrSame = "same"

var errCloseDark = errors.New("input/output error")

func (f closeErrFS) dark(p string) bool { return f.at != "" && strings.HasSuffix(p, f.at) }

func (f closeErrFS) Stat(p string) (base.Info, error) {
	if f.dark(p) {
		return base.Info{}, errCloseDark
	}
	return f.FS.Stat(p)
}

func (f closeErrFS) Lstat(p string) (base.Info, error) {
	if f.dark(p) {
		return base.Info{}, errCloseDark
	}
	return f.FS.Lstat(p)
}

func (f closeErrFS) ReadFile(p string) ([]byte, error) {
	if f.dark(p) {
		return nil, errCloseDark
	}
	return f.FS.ReadFile(p)
}

func (f closeErrFS) SameFile(a, b string) (bool, error) {
	if f.at == closeErrSame {
		return false, errCloseDark
	}
	return f.FS.SameFile(a, b)
}

func (f closeErrFS) ReadDir(p string) ([]string, error) {
	if strings.HasSuffix(p, strings.TrimSuffix(f.at, "/")) && strings.HasSuffix(f.at, "/") {
		return nil, errCloseDark
	}
	return f.FS.ReadDir(p)
}

// closeErrGit answers for the one git command whose words begin with these, and runs every other.
func closeErrGit(w base.World, out base.Out, words ...string) base.World {
	run := w.Run
	w.Run = func(c base.Cmd) base.Out {
		if len(c.Argv) > len(words) && c.Argv[0] == "git" && strings.Join(c.Argv[1:1+len(words)], " ") == strings.Join(words, " ") {
			return out
		}
		return run(c)
	}
	return w
}

var closeErrFatal = base.Out{Exit: 128, Stderr: []byte("fatal: unable to read\n")}

func closeErrWant(t *testing.T, name string, res base.Result, exit int, says string) {
	t.Helper()
	if res.Exit != exit || res.Status != "" || !strings.Contains(string(res.Printed)+string(res.PrintedErr), says) {
		t.Errorf("%s: exit %d status %q, want %d and %q\n%s%s", name, res.Exit, res.Status, exit, says, res.Printed, res.PrintedErr)
	}
}

func TestCloseLookThroughAFile(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.World(t)
	closeBmadPut(t, w, w.Root+"/d/file", "x")
	for p, want := range map[string]bool{"d/file": true, "d/none": false, "d/file/x": false, "d/file/x/y": false, "none/x": false} {
		look := &closeLook{w: w}
		if look.isFile(w.Root+"/"+p) != want || look.isThere(w.Root+"/"+p) != want || look.err != nil {
			t.Errorf("%s: want %v, err %v", p, want, look.err)
		}
	}
	w.FS = closeErrFS{w.FS, "/d/none"}
	look := &closeLook{w: w}
	if look.isFile(w.Root+"/d/none") || !errors.Is(look.err, errCloseDark) {
		t.Errorf("an error that is not absence is lost: %v", look.err)
	}
}

func TestCloseErrorsBmad(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.World(t, basetest.Installed())
	skills := w.Root + "/.claude/skills"
	closeBmadPut(t, w, skills+"/ai-dlc/a.md", "/bmad-review\n")
	closeBmadPut(t, w, skills+"/bmad-review/SKILL.md", "LOAD the FULL sub/x.md")
	closeBmadPut(t, w, skills+"/bmad-review/sub/x.md", "")
	closeBmadPut(t, w, skills+"/bmad-review/"+closeBmadLensFile, "x = 1\n")
	plain := w.FS
	for at, exit := range map[string]int{
		"": 1, "/skills/ai-dlc": 2, "/.claude/skills": 2, "/bmad-review": 2, "/bmad-review/SKILL.md": 2,
		"/bmad-review/sub/x.md": 2, "/" + closeBmadLensFile: 2,
	} {
		w.FS = closeErrFS{plain, at}
		closeErrWant(t, "bmad at "+at, closeCallOwn(w, CloseBmadInvocations), exit, "")
	}
	closeBmadPut(t, w, skills+"/ai-dlc/a.md", "/"+closeBmadPlanning+"\n")
	closeBmadPut(t, w, skills+"/"+closeBmadPlanning+"/SKILL.md", "")
	w.FS = closeErrFS{plain, closeBmadGateFile}
	closeErrWant(t, "the gate file", closeCallOwn(w, CloseBmadInvocations), 2, errCloseDark.Error())
}

func TestCloseErrorsCI(t *testing.T) {
	basetest.Beside(t)
	w, ctl := basetest.World(t)
	closeBmadPut(t, w, closeCIRetro(w.Root), "CI gate `b`\n")
	closeBmadPut(t, w, w.Root+"/.github/workflows/ci.yml", "a\n")
	closeBmadPut(t, w, w.Root+"/t.txt", "b|step|run.txt|x\n")
	ctl.SetEnv(closeCIAliasEnv, w.Root+"/t.txt")
	closeErrWant(t, "no enforcing file", closeCallOwn(w, CloseCIGates), 1, "")
	closeBmadPut(t, w, w.Root+"/run.txt", "step x\n")
	closeErrWant(t, "control", closeCallOwn(w, CloseCIGates), 0, "")
	plain := w.FS
	for _, at := range []string{"/run.txt", closeErrSame} {
		w.FS = closeErrFS{plain, at}
		closeErrWant(t, "an enforcing file, "+at, closeCallOwn(w, CloseCIGates), 2, errCloseDark.Error())
	}
}

func TestCloseErrorsRetro(t *testing.T) {
	basetest.Beside(t)
	w, _ := closeRetroTestWorld(t)
	args := []string{closeRetroTestBranch, "7"}
	closeErrWant(t, "control", closeCallOwn(w, CloseRetroEvidence, args...), 0, "PASS")
	for _, word := range []string{"ls-tree", "cat-file"} {
		closeErrWant(t, word, closeCallOwn(closeErrGit(w, closeErrFatal, word), CloseRetroEvidence, args...), 2, "unable to read")
	}
}

func TestCloseErrorsRoute(t *testing.T) {
	basetest.Beside(t)
	w := closeRouteTestWorld(t, true)
	p := record.CloseBacklogPath(w)
	closeDebtTestWrite(t, p, "### CO-1\n"+closeRouteTestStep+"a.md\n### CO-2\n"+closeRouteTestStep+"*.md\n")
	closeDebtTestWrite(t, w.Root+"/"+closeRouteTestStep+"b.md", "")
	plain := w.FS
	for at, exit := range map[string]int{
		"": 0, "/.ai-dlc-version": 2, "/ai-dlc/overrides": 2, "/ai-dlc/extensions": 2, "/steps/a.md": 2, "/steps/b.md": 2, "/ai-dlc/steps/": 2,
	} {
		w.FS = closeErrFS{plain, at}
		closeErrWant(t, "route at "+at, closeCallOwn(w, CloseUpstreamRouting), exit, "")
	}
	// A backlog named through its parent's name, in no tree with layers.
	w = closeRouteTestWorld(t, false)
	plain = w.FS
	closeDebtTestWrite(t, w.Root+"/other/deep/b.md", "### CO-1\n"+closeRouteTestStep+"a.md\n")
	for at, exit := range map[string]int{"": 0, closeErrSame: 2} {
		w.FS = closeErrFS{plain, at}
		closeErrWant(t, "route up, "+at, closeCallOwn(w, CloseUpstreamRouting, "--backlog", w.Root+"/other/deep/../../other/deep/b.md"), exit, "")
	}
}

func TestCloseErrorsPriorAnchor(t *testing.T) {
	basetest.Beside(t)
	w, _ := closeAnchorsTestWorld(t)
	first := closeTestCommit(t, w, "one", "f.txt", "1")
	closeTestPut(t, w.Root+"/live.md", "- sprint: 4\n  sha: "+first+"\n")
	closeErrWant(t, "control", closeCallOwn(w, ClosePriorAnchor, w.Root+"/live.md", "5"), 0, first)
	closeErrWant(t, "git", closeCallOwn(closeErrGit(w, closeErrFatal, "rev-parse", "--verify"), ClosePriorAnchor, w.Root+"/live.md", "5"), 2, "git could not answer")
	w.FS = closeErrFS{w.FS, "/live-archive.md"}
	closeErrWant(t, "the archive", closeCallOwn(w, ClosePriorAnchor, w.Root+"/live.md", "5"), 2, errCloseDark.Error())
}

func TestCloseErrorsCycle(t *testing.T) {
	basetest.Beside(t)
	x := closeCycleWorld(t, "ai-dlc/feature/sprint-3")
	sha := x.commit(closeCycleThree("Sprint 3 brief")...)
	x.log(closeCycleSec("3", "Brief", 3, sha[:8]))
	x.want(0, "", "RESULT: PASS")
	x.log(closeCycleSec("3", "PRD", 3, ""))
	x.git("checkout", "-q", "main")
	x.git("checkout", "-q", "-B", "ai-dlc/feature/sprint-3")
	x.want(1, "no-commits", "")
	x.w = closeErrGit(x.w, base.Out{Err: base.ErrTimeout}, "rev-list", "--count")
	x.want(2, "", "could not count")
}

func TestCloseErrorsTrunk(t *testing.T) {
	basetest.Beside(t)
	r, seed := closeTrunkNewRepo(t)
	r.classes("class: a", "paths: .", "validator: ./d/v")
	c1 := r.commit("d/v", "#!/bin/sh\nexit 0\n")
	w := r.w
	call := func(name string, broken base.World, exit int, says string, args ...string) {
		t.Helper()
		r.w = broken
		if res := r.want(exit, map[int]string{0: closeTrunkEmptyRange, 2: ""}[exit], "absent", args...); !strings.Contains(string(res.Printed)+string(res.PrintedErr), says) {
			t.Errorf("%s: %s%s", name, res.Printed, res.PrintedErr)
		}
		r.w = w
	}
	call("control", w, 0, "the trunk holds 2 commit(s)", "HEAD")
	call("the count", closeErrGit(w, closeErrFatal, "rev-list", "--count"), 2, "cannot be counted", "HEAD")
	call("the parent", closeErrGit(w, closeErrFatal, "rev-parse", "--verify", "-q", c1+"^1"), 2, "its parent cannot be asked for", seed)
	call("the worktree", closeErrGit(w, closeErrFatal, "worktree", "add"), 2, "unable to read", seed)
	dark := w
	dark.FS = closeErrFS{w.FS, "/d/v"}
	call("the line's file", dark, 2, errCloseDark.Error(), seed)
	stuck := w
	stuck.Run = func(c base.Cmd) base.Out {
		if c.Argv[0] == "bash" {
			return base.Out{Err: base.ErrTimeout}
		}
		return w.Run(c)
	}
	call("the line itself", stuck, 2, "could not be run", seed)
	if res := r.want(0, closeTrunkPass, r.git("rev-parse", "HEAD"), seed); res.Exit != 0 {
		t.Error("control: the same range passes")
	}
	if _, err := os.Stat(record.CloseWatermarkPath(w)); err != nil {
		t.Error(err)
	}
}

func TestCloseErrorsMandatoryRules(t *testing.T) {
	basetest.Beside(t)
	p := closeMandNew(t)
	w := p.w
	p.want("control", 0, "", "all 8 checks passed")
	p.w = closeErrGit(w, closeErrFatal, "remote", "get-url")
	p.want("the remote", 2, "", "CHECK 7: FAIL")
	p.w = closeErrGit(w, closeErrFatal, "rev-list", "--count")
	p.want("the count", 2, "", "CHECK 7: FAIL")
	p.w = w
	p.ans["prior"] = base.Result{Exit: 2}
	p.want("the base", 2, "", "CHECK 5: FAIL")
}
