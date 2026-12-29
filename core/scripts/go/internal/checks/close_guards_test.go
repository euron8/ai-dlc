package checks

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/iotest"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// closeFailFS is a file system on which one operation fails for the paths fails names, and no other does.
type closeFailFS struct {
	base.FS
	op    string
	fails func(path string) bool
}

func (f closeFailFS) hit(op, p string) bool { return f.op == op && f.fails(p) }

func (f closeFailFS) Stat(p string) (base.Info, error) {
	if f.hit("Stat", p) {
		return base.Info{}, errCloseDark
	}
	return f.FS.Stat(p)
}

func (f closeFailFS) Lstat(p string) (base.Info, error) {
	if f.hit("Lstat", p) {
		return base.Info{}, errCloseDark
	}
	return f.FS.Lstat(p)
}

func (f closeFailFS) ReadFile(p string) ([]byte, error) {
	if f.hit("ReadFile", p) {
		return nil, errCloseDark
	}
	return f.FS.ReadFile(p)
}

func (f closeFailFS) ReadDir(p string) ([]string, error) {
	if f.hit("ReadDir", p) {
		return nil, errCloseDark
	}
	return f.FS.ReadDir(p)
}

func (f closeFailFS) WriteFile(p string, data []byte, mode uint32) error {
	if f.hit("WriteFile", p) {
		return errCloseDark
	}
	return f.FS.WriteFile(p, data, mode)
}

func (f closeFailFS) Append(p string, data []byte, mode uint32) error {
	if f.hit("Append", p) {
		return errCloseDark
	}
	return f.FS.Append(p, data, mode)
}

// closeFail is the World with one operation failing on every path that ends as at does.
func closeFail(w base.World, op, at string) base.World {
	w.FS = closeFailFS{w.FS, op, func(p string) bool { return strings.HasSuffix(p, at) }}
	return w
}

var closeErrStopped = base.Out{Err: base.ErrTimeout}

func TestCloseGuardsAnchors(t *testing.T) {
	basetest.Beside(t)
	w, _ := closeAnchorsTestWorld(t)
	first := closeTestCommit(t, w, "one", "f.txt", "1")
	second := closeTestCommit(t, w, "two", "f.txt", "2")
	live := w.Root + "/live.md"
	text := "- sprint: 4\n  sha: " + first + "\n"
	closeTestPut(t, live, text)
	closeTestPut(t, w.Root+"/live-archive.md", "- sprint: 3\n  sha: "+first+"\n")
	closeErrWant(t, "control, the archive", closeCallOwn(w, ClosePriorAnchor, live, "5"), 0, first)
	closeErrWant(t, "the archive", closeCallOwn(closeFail(w, "ReadFile", "/live-archive.md"), ClosePriorAnchor, live, "5"), 2, "archive")
	closeErrWant(t, "looking at the archive", closeCallOwn(closeFail(w, "Stat", "/live-archive.md"), ClosePriorAnchor, live, "5"), 2, "cannot be looked at")
	res := closeCallOwn(closeFail(w, "Append", "/live.md"), CloseAuditClose, live, "5", "reset", first)
	closeErrWant(t, "the close record", res, 2, "could not be written")
	if res.Values["sha"] != "" || closeTestRead(t, live) != text {
		t.Errorf("a record that was not written is reported: %v", res.Values)
	}
	closeErrWant(t, "control, the close record", closeCallOwn(w, CloseAuditClose, live, "5", "reset", first), 0, "added sprint 5")

	push := func(w base.World, local string) base.Result {
		w.Stdin = strings.NewReader("refs/heads/main " + local + " refs/heads/main " + first + "\n")
		return closeCallOwn(w, CloseAuditBackfill)
	}
	closeErrWant(t, "control, the push", push(w, second), 0, "PASS: 1 commit(s) judged")
	closeErrWant(t, "a local tip that is not held", push(w, strings.Repeat("a", 40)), 2, "cannot walk the range")
	dark := w
	dark.Stdin = iotest.ErrReader(errCloseDark)
	closeErrWant(t, "the push lines", closeCallOwn(dark, CloseAuditBackfill), 2, "push lines could not be read")
	for _, c := range []struct {
		name  string
		out   base.Out
		words []string
		says  string
	}{
		{"the remote tip", closeErrStopped, []string{"cat-file"}, "could not be started"},
		{"the remote tip, failed", closeErrFatal, []string{"cat-file"}, "did not say whether the remote tip"},
		{"the walk, not started", closeErrStopped, []string{"log", "--format=%H"}, "could not be started"},
		{"the walk, failed", closeErrFatal, []string{"log", "--format=%H"}, "cannot walk the range"},
		{"the walk, no commit id", base.Out{Stdout: []byte("abc\n")}, []string{"log", "--format=%H"}, "not a commit id"},
		{"the subject", closeErrFatal, []string{"log", "-1"}, "could not describe"},
		{"the paths", closeErrFatal, []string{"diff-tree"}, "could not describe"},
		{"a subject that is not text", base.Out{Stdout: []byte("\xff\n")}, []string{"log", "-1"}, "not valid text"},
		{"a path that is not text", base.Out{Stdout: []byte("\xff\n")}, []string{"diff-tree"}, "not valid text"},
	} {
		closeErrWant(t, c.name, push(closeErrGit(w, c.out, c.words...), second), 2, c.says)
	}
}

func TestCloseGuardsBmad(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.World(t, basetest.Installed())
	skills := w.Root + "/.claude/skills"
	closeBmadPut(t, w, skills+"/ai-dlc/a.md", "/bmad-review\n")
	closeBmadPut(t, w, skills+"/bmad-review/SKILL.md", "x")
	closeBmadPut(t, w, skills+"/bmad-review/"+closeBmadLensFile, "code = \"adversarial\"\n")
	named := []string{"--skills-root", skills}
	closeErrWant(t, "control", closeCallOwn(w, CloseBmadInvocations), 0, "")
	closeErrWant(t, "control, a named root", closeCallOwn(w, CloseBmadInvocations, named...), 0, "")
	closeErrWant(t, "the project", closeCallOwn(closeFail(w, "Lstat", "/.claude/skills"), CloseBmadInvocations, named...), 2, "cannot be told")
	closeErrWant(t, "a rulebook file", closeCallOwn(closeFail(w, "ReadFile", "/ai-dlc/a.md"), CloseBmadInvocations), 2, "a file of the rulebook cannot be read")
	closeErrWant(t, "the lens file", closeCallOwn(closeFail(w, "ReadFile", "/"+closeBmadLensFile), CloseBmadInvocations), 2, "a skill's file cannot be read")
	for _, c := range [][3]string{{"ReadDir", "/skills/ai-dlc", "cannot be walked"}, {"ReadFile", "/ai-dlc/a.md", "a file of the rulebook cannot be read"}} {
		for nth := 1; nth <= 2; nth++ { // once for the files without the links, once for all
			n, broken := 0, w
			broken.FS = closeFailFS{w.FS, c[0], func(p string) bool {
				if strings.HasSuffix(p, c[1]) {
					n++
					return n == nth
				}
				return false
			}}
			closeErrWant(t, c[0], closeCallOwn(broken, CloseBmadInvocations), 2, c[2])
			if n < nth {
				t.Errorf("%s: %d time(s)", c[0], n)
			}
		}
	}
}

func TestCloseGuardsCI(t *testing.T) {
	basetest.Beside(t)
	w, ctl := basetest.World(t)
	closeBmadPut(t, w, closeCIRetro(w.Root), "CI gate `b`\n")
	closeBmadPut(t, w, w.Root+"/.github/workflows/ci.yml", "b\n")
	closeBmadPut(t, w, w.Root+"/t.txt", "")
	ctl.SetEnv(closeCIAliasEnv, w.Root+"/t.txt")
	closeErrWant(t, "control", closeCallOwn(w, CloseCIGates), 0, "")
	closeErrWant(t, "the surface", closeCallOwn(closeFail(w, "Stat", "/workflows"), CloseCIGates), 2, "the enforcement surface")
	closeErrWant(t, "the alias table", closeCallOwn(closeFail(w, "Stat", "/t.txt"), CloseCIGates), 2, "the alias table")
	closeErrWant(t, "the list of the surface", closeCallOwn(closeFail(w, "ReadDir", "/workflows"), CloseCIGates), 2, "the enforcement surface")
	closeErrWant(t, "a file of the surface", closeCallOwn(closeFail(w, "ReadFile", "/ci.yml"), CloseCIGates), 2, "a file of the enforcement surface")
	closeErrWant(t, "the alias table's text", closeCallOwn(closeFail(w, "ReadFile", "/t.txt"), CloseCIGates), 2, "the alias table")
}

func TestCloseGuardsRetro(t *testing.T) {
	basetest.Beside(t)
	w, _ := closeRetroTestWorld(t)
	args := []string{closeRetroTestBranch, "7"}
	doc := "/" + closeRetroDocName("7")
	closeErrWant(t, "control", closeCallOwn(w, CloseRetroEvidence, args...), 0, "PASS")
	closeErrWant(t, "looking at the document", closeCallOwn(closeFail(w, "Stat", doc), CloseRetroEvidence, args...), 2, errCloseDark.Error())
	closeErrWant(t, "reading the document", closeCallOwn(closeFail(w, "ReadFile", doc), CloseRetroEvidence, args...), 2, errCloseDark.Error())
	closeErrWant(t, "git", closeCallOwn(closeErrGit(w, closeErrStopped, "merge-base"), CloseRetroEvidence, args...), 2, "git could not be run")
}

func TestCloseGuardsCycle(t *testing.T) {
	basetest.Beside(t)
	x := closeCycleWorld(t, "work")
	x.schema()
	x.commit(closeCycleThree("Sprint 3 brief")...)
	x.log(closeCycleSec("3", "Brief", 3, ""))
	x.want(0, "", "RESULT: PASS")
	w := x.w
	// The root goes dark once git has named the branch, which is after the repository was judged.
	asked := false
	x.w.FS = closeFailFS{w.FS, "Lstat", func(p string) bool { return asked && strings.HasSuffix(p, filepath.Base(w.Root)) }}
	x.w.Run = func(c base.Cmd) base.Out {
		asked = asked || slices.Contains(c.Argv, "--abbrev-ref")
		return w.Run(c)
	}
	x.want(2, "", "cannot tell which sprint")
	x.w = closeFail(w, "Stat", record.CloseCycleLogPath(w))
	x.want(2, "", errCloseDark.Error())
	x.w = w
	x.log(closeCycleSec(strings.Repeat("3", closeCycleDigitsMax+1), "Brief", 3, ""))
	x.want(2, "", "names a sprint of more than")
}

func TestCloseGuardsRegister(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.World(t)
	closeDebtTestWrite(t, w.Root+"/reg.jsonl", closeDebtTestRow("a", "x")+"\n")
	closeErrWant(t, "control", closeCallOwn(w, CloseLayerDebt, "--register", w.Root+"/reg.jsonl"), 0, "rows=1")
	closeErrWant(t, "the register", closeCallOwn(closeFail(w, "ReadFile", "/reg.jsonl"), CloseLayerDebt, "--register", w.Root+"/reg.jsonl"), 2, "")
}

func TestCloseGuardsStories(t *testing.T) {
	basetest.Beside(t)
	p := closeMandNew(t)
	w := p.w
	area := record.OutputPath(w, "planning-artifacts")
	p.drop(p.stories())
	p.put(area+"/other/notes.txt", "x\n")
	p.want("control", 0, "6", "CHECK 6: SKIP")
	for _, c := range [][2]string{{"ReadDir", "/planning-artifacts"}, {"Lstat", "/planning-artifacts/other"}, {"ReadDir", "/planning-artifacts/other"}} {
		p.w = closeFail(w, c[0], c[1])
		p.want(c[0]+" "+c[1], 2, "", "CHECK 6: FAIL")
	}
}

func TestCloseGuardsTrunk(t *testing.T) {
	basetest.Beside(t)
	r, seed := closeTrunkNewRepo(t)
	r.classes("class: a", "paths: .", "validator: ./d/v")
	last := r.commit("d/v", "#!/bin/sh\nexit 0\n")
	w := r.w
	call := func(name string, broken base.World, says string) {
		t.Helper()
		closeErrWant(t, name, closeCallOwn(broken, CloseTrunkCommits, seed), 2, says)
		if got := r.mark(); got != "absent" {
			t.Errorf("%s: a watermark %s was recorded", name, got)
		}
	}
	call("the checkout", closeErrGit(w, closeErrFatal, "rev-parse", "--show-toplevel"), "is not a git repository")
	call("the contract", closeFail(w, "ReadFile", "/"+closeTrunkTestContract), "the layer contract")
	call("git's own directory", closeErrGit(w, closeErrFatal, "rev-parse", "--path-format=absolute"), "own directory cannot be found")
	call("the commits", closeErrGit(w, closeErrFatal, "rev-list", "--first-parent"), "cannot be listed")
	call("the change", closeErrGit(w, closeErrFatal, "diff"), "its change cannot be read")
	call("the worktree is not gone", closeFail(w, "Lstat", "/1"), "its worktree")
	kept := w
	kept.Run = func(c base.Cmd) base.Out {
		if c.Argv[0] == "rm" {
			return base.Out{Exit: 1}
		}
		return w.Run(c)
	}
	call("the directory is not gone", kept, "Nothing was recorded")

	r.classes("class: a", "paths: .", "validator: "+closeTrunkEntryFiles()[0]+" check x")
	call("the commit's tree", closeErrGit(w, closeErrFatal, "ls-tree"), "its tree cannot be listed")
	r.classes("class: a", "paths: .", "capture: n ^d/([[:alpha:]]+)$", "validator: ./d/v {n}")
	named := base.Out{Stdout: []byte("d/\u00e9\n")}
	call("a capture asked about text outside ASCII", closeErrGit(w, named, "diff", last+"^1", last, "--name-only"), "a named character class")

	r.classes("class: a", "paths: .", "validator: ./d/v")
	res := closeCallOwn(closeFail(w, "WriteFile", record.CloseWatermarkPath(w)), CloseTrunkCommits, seed)
	closeErrWant(t, "a watermark that cannot be written", res, 0, "was not written")
	if got := r.mark(); got != "absent" || res.Values["outcome"] != closeTrunkPass {
		t.Errorf("mark %s, %v", got, res.Values)
	}
	if wrote, err := record.CloseWatermarkWrite(closeFail(w, "Stat", record.OutputDir(w)), last); wrote || err == nil {
		t.Errorf("a state directory that cannot be looked at: wrote %v, err %v", wrote, err)
	}
	if res := closeCallOwn(w, CloseTrunkCommits, seed); res.Exit != 0 || r.mark() != last {
		t.Errorf("control: %+v, mark %s", res, r.mark())
	}

	snap := record.SnapshotPath(w)
	if err := os.WriteFile(snap, []byte(closeTrunkSnapshot("carry-over")), 0o644); err != nil {
		t.Fatal(err)
	}
	closeErrWant(t, "control, the gate", closeCallOwn(w, CloseTrunkAudit), 0, "PASS")
	closeErrWant(t, "the gate's watermark", closeCallOwn(closeFail(w, "ReadFile", record.CloseWatermarkPath(w)), CloseTrunkAudit), 2, "verdict  : FAIL -- the watermark")
}
