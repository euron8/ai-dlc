package jointest

import (
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// pushProject is an installed project with one commit, a bare remote, and the project push hook under its
// real name.
type pushProject struct {
	t          *testing.T
	dir        string // the project
	remote     string
	hooks      string // the hooks directory, absolute: git is told of it on each call
	home       string // the home directory of everything started here
	env        []string
	goTree     string
	entry      string // the program's entry file
	recordFile string
}

func pushHookText(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(repoRoot(t), "core", "git-hooks", "pre-push"))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func newPushProject(t *testing.T, more ...string) *pushProject {
	t.Helper()
	return pushProjectIn(t, false, more...)
}

// pushProjectIn is newPushProject; linked starts it from linkedShape, with that worktree beside the project.
func pushProjectIn(t *testing.T, linked bool, more ...string) *pushProject {
	t.Helper()
	at, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	p := &pushProject{t: t, dir: filepath.Join(at, "project"), remote: filepath.Join(at, "remote"), home: filepath.Join(at, "home")}
	for _, kv := range basetest.CleanEnv() {
		switch k, _, _ := strings.Cut(kv, "="); {
		case strings.HasPrefix(k, "AI_DLC_"), strings.HasPrefix(k, "CLAUDE_"):
		case k == "HOME", k == "TMPDIR", k == "GOCACHE", k == "GOFLAGS", k == "PREPUSH_POOL_DEPTH":
		default:
			p.env = append(p.env, kv)
		}
	}
	p.env = append(append(p.env, "HOME="+p.home, "TMPDIR="+filepath.Join(at, "tmp")), more...)
	p.hooks = filepath.Join(p.dir, ".githooks")
	p.goTree = filepath.Join(p.dir, "scripts", "ai-"+"dlc", "go")
	p.entry = filepath.Join(p.goTree, "ai-"+"dlc-push")
	p.recordFile = filepath.Join(p.dir, ".git", "ai-dlc-prepush-refusals")
	if linked { // before the first write: a copy goes where nothing is
		linkedShape.CopyToChange(t, basetest.OtherChange("the project whose hook this test runs by real pushes, and its linked worktree"),
			basetest.At("repo", p.dir), basetest.At("linked", filepath.Join(at, "linked")))
	}
	for _, d := range []string{p.hooks, filepath.Dir(p.goTree), filepath.Join(p.dir, ".claude"), p.home, filepath.Join(at, "tmp")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	p.write(filepath.Join(p.hooks, "pre-push"), string(pushHookText(t)))
	p.write(filepath.Join(p.dir, ".claude", "keep"), "")
	w, _ := basetest.World(t)
	basetest.EmptyBareAtToChange(t, w, p.remote, basetest.OtherChange("the remote this test pushes to"))
	if !linked {
		basetest.EmptyAtToChange(t, w, p.dir, basetest.OtherChange("the project whose hook this test runs by real pushes"))
	}
	return p
}

func (p *pushProject) write(at, text string) {
	p.t.Helper()
	if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
		p.t.Fatal(err)
	}
	if err := os.WriteFile(at, []byte(text), 0o755); err != nil {
		p.t.Fatal(err)
	}
}

// standIn puts a shell script in the program's place. It runs under no home but this project's.
func (p *pushProject) standIn(body string) {
	p.t.Helper()
	p.write(p.entry, "#!/bin/sh\n[ \"$HOME\" = '"+p.home+"' ] || exit 99\n"+body)
}

func (p *pushProject) git(dir string, args ...string) (string, int) {
	p.t.Helper()
	// Nothing here outlives the test, so git need not wait for the disk after each file it writes.
	cmd := exec.Command("git", append([]string{"-c", "core.fsync=none", "-c", "user.name=t", "-c", "user.email=t@example.invalid"}, args...)...)
	cmd.Dir, cmd.Env = dir, p.env
	if refusal := basetest.MakeRefusal(cmd.Args); refusal != "" {
		p.t.Fatal(refusal)
	}
	out := newCapture(p.t)
	cmd.Stdout, cmd.Stderr = out.File, out.File
	if err := cmd.Run(); err != nil {
		if _, ok := err.(*exec.ExitError); !ok {
			p.t.Fatal(err)
		}
	}
	return out.String(), cmd.ProcessState.ExitCode()
}

func (p *pushProject) must(dir string, args ...string) string {
	p.t.Helper()
	out, exit := p.git(dir, args...)
	if exit != 0 {
		p.t.Fatalf("git %v: exit %d: %s", args, exit, out)
	}
	return strings.TrimSpace(out)
}

func (p *pushProject) commit(dir string) string {
	// One pack, not one file for each file added: an installed project is some thousands of them.
	p.must(dir, "-c", "core.bigFileThreshold=1", "add", "-A")
	p.must(dir, "commit", "-q", "--allow-empty", "-m", "a commit")
	return p.must(dir, "rev-parse", "HEAD")
}

// push is a real push of what is checked out at dir, to the branch named.
func (p *pushProject) push(dir, hooks, branch string) (string, int) {
	return p.git(dir, "-c", "core.hooksPath="+hooks, "push", p.remote, "HEAD:refs/heads/"+branch)
}

func (p *pushProject) arrived(branch string) bool {
	_, exit := p.git(p.remote, "rev-parse", "--verify", "-q", "refs/heads/"+branch)
	return exit == 0
}

// lines is the record so far. The file is then removed, so that each case reads its own.
func (p *pushProject) lines() []string {
	b, err := os.ReadFile(p.recordFile)
	if err != nil {
		return nil
	}
	os.Remove(p.recordFile)
	return strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
}

// wantBlocked holds the record to one BLOCKED line for sha, and asks the record's own reader about it.
func (p *pushProject) wantBlocked(label, dir, sha string) {
	p.t.Helper()
	w := base.World{Root: dir, Cwd: dir, FS: base.OSFS(dir), Run: base.OSRunEnv(dir, func() []string { return p.env })}
	answer := record.PrepushStateFor(w, dir, "")
	got := p.lines()
	if len(got) != 1 || !regexp.MustCompile(`^[0-9]{10,} BLOCKED `+sha+`$`).MatchString(got[0]) {
		p.t.Errorf("%s: the record is %q, for %s", label, got, sha)
		return
	}
	if answer.State != record.PrepushBlocked || answer.Head != sha || answer.Line != got[0] {
		p.t.Errorf("%s: the reader answers %+v", label, answer)
	}
}

// The hook file alone, with a stand-in for the program.
func TestPushHookFile(t *testing.T) {
	basetest.Beside(t)
	p := pushProjectIn(t, true)
	sha := p.commit(p.dir)

	out, exit := p.push(p.dir, p.hooks, "none")
	if exit == 0 || p.arrived("none") || !strings.Contains(out, "pre-push: BLOCKED. The push program gave no answer (exit 12") {
		t.Errorf("no program: exit %d: %s", exit, out)
	}
	p.wantBlocked("no program", p.dir, sha)
	linked := filepath.Join(filepath.Dir(p.dir), "linked")
	p.must(linked, "checkout", "-q", "--detach", sha)
	second := p.commit(linked)
	if out, exit := p.push(linked, p.hooks, "none"); exit == 0 || second == sha {
		t.Errorf("no program, from a linked worktree: exit %d: %s", exit, out)
	}
	p.wantBlocked("no program, from a linked worktree", linked, second)

	for _, c := range []struct {
		end   string
		exit  string
		lines int
	}{{"exit 0", "0", 0}, {"exit 1", "1", 0}, {"exit 2", "2", 1}, {"exit 126", "126", 1}, {"kill -KILL $$", "137", 1}, {"exit 141", "141", 1}, {"kill -HUP $$", "129", 0}, {"kill -TERM $$", "143", 0}, {"exit 130", "130", 0}} {
		p.standIn("{ pwd -P; echo \"$AI_DLC_PROJECT_ROOT\"; echo \"$@\"; cat; } > '" + p.dir + "/.git/given'\n" + c.end + "\n")
		branch := "b" + c.exit
		out, exit := p.push(p.dir, p.hooks, branch)
		if (exit == 0) != (c.exit == "0") || p.arrived(branch) != (c.exit == "0") {
			t.Errorf("%s: exit %d: %s", c.end, exit, out)
		}
		given, _ := os.ReadFile(p.dir + "/.git/given")
		want := p.dir + "\n" + p.dir + "\n" + p.remote + " " + p.remote + "\nHEAD " + sha + " refs/heads/" + branch + " " + strings.Repeat("0", 40) + "\n"
		if string(given) != want {
			t.Errorf("%s: the program was given %q, want %q", c.end, given, want)
		}
		if c.lines == 1 {
			p.wantBlocked(c.end, p.dir, sha)
		} else if got := p.lines(); got != nil {
			t.Errorf("%s: the record is %q", c.end, got)
		}
	}

	// Each tree has a program of its own: a push from the linked worktree is answered by that tree's.
	p.standIn("exit 0\n")
	p.write(filepath.Join(linked, "scripts", "ai-"+"dlc", "go", "ai-"+"dlc-push"), "#!/bin/sh\n[ \"$HOME\" = '"+p.home+"' ] || exit 99\necho the linked one\nexit 1\n")
	if out, exit := p.push(linked, p.hooks, "theirs"); exit == 0 || p.arrived("theirs") || !strings.Contains(out, "the linked one\n") {
		t.Errorf("a program in each tree, from the linked worktree: exit %d: %s", exit, out)
	}

	// With nobody left to read what the hook prints, the record still holds its one line and nothing else.
	p.standIn("exit 2\n")
	closed := exec.Command("bash", "-c", `exec "$1" a b < /dev/null >&-`, "x", p.hooks+"/pre-push")
	closed.Dir, closed.Env = p.dir, p.env
	if err := closed.Run(); err == nil {
		t.Error("with its output closed the hook let the push through")
	}
	p.wantBlocked("output closed", p.dir, sha)
	// The same when a project's own hook that has printed something sources the file.
	chatty := filepath.Join(p.dir, "chatty")
	p.write(filepath.Join(chatty, "pre-push"), "#!/usr/bin/env bash\necho linting\n. '"+p.hooks+"/pre-push'\n")
	closed = exec.Command("bash", "-c", `exec "$1" a b < /dev/null >&-`, "x", chatty+"/pre-push")
	closed.Dir, closed.Env = p.dir, p.env
	if err := closed.Run(); err == nil || closed.ProcessState.ExitCode() != 2 {
		t.Errorf("sourced with its output closed: %v", err)
	}
	p.wantBlocked("sourced, output closed", p.dir, sha)

	// A working tree that git names and nobody can enter is no answer of the program's.
	bin := filepath.Join(filepath.Dir(p.dir), "bin")
	p.write(filepath.Join(bin, "git"), "#!/bin/sh\n[ \"$HOME\" = '"+p.home+"' ] || exit 99\necho '"+p.dir+"/none'\n")
	lost := exec.Command("bash", p.hooks+"/pre-push")
	lost.Dir, lost.Env = p.dir, append([]string{}, p.env...)
	lost.Env = append(lost.Env, "PATH="+bin+":/usr/bin:/bin")
	said := newCapture(t)
	lost.Stdout, lost.Stderr = said.File, said.File
	lost.Run()
	if b := said.String(); lost.ProcessState.ExitCode() != 2 || !strings.Contains(b, "gave no answer (exit 2)") {
		t.Errorf("a tree nobody can enter: exit %d: %s", lost.ProcessState.ExitCode(), b)
	}

	p.standIn("{ pwd -P; echo \"$AI_DLC_PROJECT_ROOT\"; } > '" + p.dir + "/.git/given'\nexit 1\n")
	// A root of another tree in the environment changes nothing, and neither does where the caller stands.
	p.env = append(p.env, "AI_DLC_PROJECT_ROOT="+p.remote)
	if out, exit := p.push(filepath.Join(p.dir, ".claude"), p.hooks, "sub"); exit != 1 {
		t.Errorf("from below: exit %d: %s", exit, out)
	}
	if given, _ := os.ReadFile(p.dir + "/.git/given"); !strings.HasPrefix(string(given), p.dir+"\n"+p.dir+"\n") {
		t.Errorf("from below: %q", given)
	}
	p.lines()

	// A project's own hook that sources the file: a red push ends it, a green one comes back to it, where it
	// stood. A file of another name that sources it only gets the function.
	own, after := filepath.Join(p.dir, "own"), filepath.Join(p.dir, ".git", "after")
	p.write(filepath.Join(own, "pre-push"), "#!/usr/bin/env bash\ncd .claude\n. '"+p.hooks+"/pre-push'\npwd -P > '"+after+"'\n")
	for _, end := range []string{"1", "0"} {
		p.standIn("exit " + end + "\n")
		if out, exit := p.push(p.dir, own, "shim"+end); (exit == 0) != (end == "0") {
			t.Errorf("sourced, program exit %s: exit %d: %s", end, exit, out)
		}
		b, _ := os.ReadFile(after)
		if want := map[string]string{"1": "", "0": p.dir + "/.claude\n"}[end]; string(b) != want {
			t.Errorf("sourced, program exit %s: after it %q, want %q", end, b, want)
		}
	}
	cmd := exec.Command("bash", "-c", `. "$1"; type -t pph_main`, "other", p.hooks+"/pre-push")
	cmd.Dir, cmd.Env = p.dir, p.env
	said = newCapture(t)
	cmd.Stdout, cmd.Stderr = said.File, said.File
	if err := cmd.Run(); err != nil || said.String() != "function\n" {
		t.Errorf("sourced under another name: %v %q", err, said.String())
	}

	// A push typed outside the project, with the git directory and the working tree named from there: the program is
	// given both whole, the record is written, and a hook that sources the file keeps the names git gave it.
	outside := func(hooks, branch string) (string, int) {
		at := filepath.Base(p.dir)
		return p.git(filepath.Dir(p.dir), "--git-dir="+at+"/.git", "--work-tree="+at, "-c", "core.hooksPath="+hooks, "push", p.remote, "HEAD:refs/heads/"+branch)
	}
	p.standIn("{ echo \"$GIT_DIR\"; echo \"$GIT_WORK_TREE\"; } > '" + p.dir + "/.git/given'\n")
	p.write(filepath.Join(own, "pre-push"), "#!/usr/bin/env bash\nwas=\"$GIT_DIR $GIT_WORK_TREE\"\n. '"+p.hooks+"/pre-push'\n[ \"$was\" = \"$GIT_DIR $GIT_WORK_TREE\" ] && echo \"$was\" > '"+after+"'\n")
	for branch, hooks := range map[string]string{"outside": p.hooks, "outside-sourced": own} {
		os.Remove(p.dir + "/.git/given")
		if out, exit := outside(hooks, branch); exit != 0 || !p.arrived(branch) {
			t.Errorf("%s: exit %d: %s", branch, exit, out)
		}
		if given, _ := os.ReadFile(p.dir + "/.git/given"); string(given) != p.dir+"/.git\n"+p.dir+"\n" {
			t.Errorf("%s: the program was given %q", branch, given)
		}
	}
	if b, _ := os.ReadFile(after); !strings.HasPrefix(string(b), filepath.Base(p.dir)+"/.git ") {
		t.Errorf("sourced from outside: after it %q", b)
	}
	p.standIn("exit 2\n")
	if out, exit := outside(p.hooks, "outside-none"); exit == 0 {
		t.Errorf("from outside, no answer: %s", out)
	}
	p.wantBlocked("from outside, no answer", p.dir, sha)

	// The update engine reads every such name in a push hook's text as a step of it.
	text := string(pushHookText(t))
	if m := regexp.MustCompile(`[A-Za-z0-9_/-]+\.`+`sh\b`).FindAllString(text, -1); len(m) != 0 {
		t.Errorf("the file names %q", m)
	}
	if !strings.HasPrefix(text, "#!/usr/bin/env bash\n") {
		t.Error("the file does not say what runs it")
	}
}

// The hook file with the real program, in a project as the installer leaves it. The program is built once, by the
// first push. Every rule passes there, so what the project's own test answers is what decides each push.
func TestPushHookWithTheProgram(t *testing.T) {
	basetest.Beside(t)
	dist := installDistRoot(t)
	gocache, err := exec.Command("go", "env", "GOCACHE").Output()
	if err != nil {
		t.Fatal(err)
	}
	cache := t.TempDir()
	p := pushProjectIn(t, true, "AI_DLC_GO_CACHE="+cache, "GOCACHE="+strings.TrimSpace(string(gocache)))
	for _, at := range []string{"Library/Application Support", ".config"} {
		p.write(filepath.Join(p.home, at, "go", "telemetry", "mode"), "off\n")
	}
	if err := os.Mkdir(filepath.Join(p.dir, "_bmad"), 0o755); err != nil {
		t.Fatal(err)
	}
	p.env = installInto(t, p.env, dist, p.dir)
	// The project's own test writes down each tree it ran in.
	ran := filepath.Join(filepath.Dir(p.dir), "ran")
	mine := func(exit string) {
		p.write(filepath.Join(p.dir, "tests", "fixtures", "mine", "run"+".sh"), "[ \"$HOME\" = '"+p.home+"' ] || exit 1\npwd -P >> '"+ran+"'\nexit "+exit+"\n")
	}
	ranIn := func(label, want string) {
		b, _ := os.ReadFile(ran)
		os.Remove(ran)
		if string(b) != want+"\n" {
			t.Errorf("%s: the project's test ran in %q, want %q", label, b, want)
		}
	}

	// A push that nothing refuses arrives and leaves the one GREEN line the program writes.
	mine("0")
	sha := p.commit(p.dir)
	out, exit := p.push(p.dir, p.hooks, "through")
	if exit != 0 || !p.arrived("through") || !strings.Contains(out, "\npre-push: every check of ai-"+"dlc-push passed.\n") || !strings.Contains(out, "   ok    mine\n") {
		t.Fatalf("exit %d: %s", exit, out)
	}
	ranIn("a push that goes through", p.dir)
	if got := p.lines(); len(got) != 1 || !regexp.MustCompile(`^[0-9]{10,} GREEN `+sha+`$`).MatchString(got[0]) {
		t.Errorf("the record is %q, for %s", got, sha)
	}
	// A push that only deletes goes through and records nothing.
	out, exit = p.git(p.dir, "-c", "core.hooksPath="+p.hooks, "push", p.remote, ":refs/heads/through")
	if exit != 0 || p.arrived("through") || !strings.Contains(out, "every ref in this push is a delete") {
		t.Errorf("the delete: exit %d: %s", exit, out)
	}
	if got := p.lines(); len(got) != 0 {
		t.Errorf("the delete recorded %q", got)
	}

	// The project's own test fails: that alone stops the push.
	mine("1")
	sha = p.commit(p.dir)
	out, exit = p.push(p.dir, p.hooks, "refused")
	if exit == 0 || p.arrived("refused") || !strings.Contains(out, "\npre-push: BLOCKED. Fix the above.") || !strings.Contains(out, "   FAIL  mine\n") {
		t.Errorf("a failing test: exit %d: %s", exit, out)
	}
	ranIn("a failing test", p.dir)
	p.wantBlocked("a failing test", p.dir, sha)

	// The same hook file, for a commit checked out in a linked worktree: that tree is judged, not this one. Its
	// source is the same, so it is given the program already built.
	linked := filepath.Join(filepath.Dir(p.dir), "linked")
	p.must(linked, "checkout", "-q", "--detach", sha)
	p.write(filepath.Join(linked, "file"), "")
	second := p.commit(linked)
	built := func(goTree string) string {
		return filepath.Join(cache, fmt.Sprintf("%x", sha256.Sum256([]byte(goTree))))
	}
	linkedTree := filepath.Join(linked, "scripts", "ai-"+"dlc", "go")
	program, err := os.ReadFile(filepath.Join(built(p.goTree), "ai-"+"dlc-push"))
	if err != nil {
		t.Fatal(err)
	}
	p.write(filepath.Join(built(linkedTree), "source"), linkedTree+"\n")
	p.write(filepath.Join(built(linkedTree), "ai-"+"dlc-push"), string(program))
	out, exit = p.push(linked, p.hooks, "linked")
	if exit == 0 || second == sha || !strings.Contains(out, "   FAIL  mine\n") {
		t.Errorf("from a linked worktree: exit %d: %s", exit, out)
	}
	ranIn("from a linked worktree", linked)
	p.wantBlocked("from a linked worktree", linked, second)

	// Source that does not compile: launch says so, and the hook file writes the record's one line.
	p.write(filepath.Join(p.goTree, "internal", "push", "zz_broken.go"), "package push\n\nfunc {\n")
	out, exit = p.push(p.dir, p.hooks, "broken")
	if exit == 0 || p.arrived("broken") || !strings.Contains(out, "cannot be built") || !strings.Contains(out, "gave no answer (exit 2)") {
		t.Errorf("source that does not compile: exit %d: %s", exit, out)
	}
	p.wantBlocked("source that does not compile", p.dir, sha)
}
