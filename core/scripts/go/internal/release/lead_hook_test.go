package release

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// This repository's pre-push hook, run under its real name by a real git push. Its three stages are
// stand-ins that keep what they were given and exit as the test says.
type hookLab struct {
	*leadLab
	log, said string
	goflags   string // the caller's GOFLAGS
}

func newHookLab(t *testing.T) *hookLab {
	t.Helper()
	// In a project with AI/DLC installed the file at this place is the project's own hook.
	if _, err := os.Stat("../../../../../core/scripts/go/go.mod"); errors.Is(err, fs.ErrNotExist) {
		t.Skip("this repository's push hook is in the distribution only")
	}
	text, err := os.ReadFile("../../../../../." + "githooks/pre-push")
	if err != nil {
		t.Fatal(err)
	}
	l := &hookLab{leadLab: newLeadLab(t), log: t.TempDir()}
	stage := func(name string) string {
		return testSh + "echo '" + name + "' \"$*\" >> '" + l.log + "/order'\nls \"$(git rev-parse --path-format=absolute --git-common-dir)\" | grep -c '^" + leadGateMarker + "' >> '" + l.log + "/marker'\n" +
			"cat > '" + l.log + "/lines." + name + "'\necho \"$AI_DLC_PROJECT_ROOT\" > '" + l.log + "/root'\n[ ! -f '" + l.log + "/hold." + name + "' ] || exec sleep 600\n[ ! -f '" + l.log + "/fail." + name + "' ] || exit 4\n"
	}
	put(t, l.w, leadHook, string(text))
	put(t, l.w, "core/scripts/go/go.mod", "module x\n")
	for _, p := range []string{"ai-dlc-push", "ai-dlc-release"} {
		put(t, l.w, "core/scripts/go/"+p, stage(p))
		if err := os.Chmod(filepath.Join(l.w.Root, "core/scripts/go", p), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	bin := filepath.Join(l.log, "bin")
	if err := os.Mkdir(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "go"), []byte(strings.Replace(stage("go"), "cat > ", "echo \"$GOPROXY $GOTOOLCHAIN ${AI_DLC_GO_CACHE:+cache} $GOFLAGS\" > ", 1)), 0o755); err != nil {
		t.Fatal(err)
	}
	l.git("add", "-A")
	l.git("commit", "-q", "-m", "the hook")
	l.git("push", "-q", "--no-verify", "origin", "HEAD:refs/heads/old")
	return l
}

func (l *hookLab) env(path string) []string {
	return append(basetest.CleanEnv(), "PATH="+path, "TMPDIR="+l.log, "GOFLAGS="+l.goflags)
}

func (l *hookLab) pushed(args ...string) bool {
	l.t.Helper()
	for _, f := range []string{"order", "marker", "lines.go", "lines.ai-dlc-push", "lines.ai-dlc-release"} {
		os.Remove(l.log + "/" + f)
	}
	cmd := exec.Command("git", append([]string{"-C", l.w.Root, "push", "origin"}, args...)...)
	cmd.Dir = l.w.Root
	cmd.Env = l.env(l.log + "/bin:" + os.Getenv("PATH"))
	out, err := cmd.CombinedOutput()
	l.said = string(out)
	return err == nil
}

func (l *hookLab) kept(name string) string { b, _ := os.ReadFile(l.log + "/" + name); return string(b) }

func (l *hookLab) markers() int {
	m, _ := filepath.Glob(l.w.Root + "/.git/" + leadGateMarker + "*")
	return len(m)
}

func TestCutoverHook(t *testing.T) {
	t.Parallel()
	l := newHookLab(t)
	head, zeros := l.rev("HEAD"), strings.Repeat("0", 40)
	goes := "go -C core/scripts/go vet ./...\ngo -C core/scripts/go test -count=1 ./...\n"
	remote := " origin " + l.origin + "\n"
	put(t, l.leadLab.w, ".git/"+leadGateMarker+"4194002", "4194002 x\n") // of a process that is gone

	if !l.pushed("HEAD:refs/heads/one", ":refs/heads/old") {
		t.Fatalf("a push every stage passes: %s", l.said)
	}
	if got := l.kept("order"); got != goes+"ai-dlc-push"+remote+"ai-dlc-release check\n" {
		t.Errorf("stages: %s", got)
	}
	lines := l.kept("lines.ai-dlc-push")
	if lines != l.kept("lines.ai-dlc-release") || !strings.Contains(lines, " "+head+" refs/heads/one "+zeros+"\n") || !strings.Contains(lines, "(delete) "+zeros+" refs/heads/old "+head+"\n") || strings.Count(lines, "\n") != 2 {
		t.Errorf("lines: %q and %q", lines, l.kept("lines.ai-dlc-release"))
	}
	if l.kept("lines.go") != "off local cache -trimpath\n" || l.kept("root") != l.w.Root+"\n" {
		t.Errorf("the Go tests' environment %q, the root %q", l.kept("lines.go"), l.kept("root"))
	}
	if l.kept("marker") != strings.Repeat("1\n", 4) || l.markers() != 0 {
		t.Errorf("markers while the stages ran %q, after %d", l.kept("marker"), l.markers())
	}
	if left, _ := filepath.Glob(l.log + "/go-tests.*"); len(left) != 0 {
		t.Errorf("the Go tests' directory stays: %v", left)
	}

	for i, name := range []string{"go", "ai-dlc-push", "ai-dlc-release"} {
		if err := os.WriteFile(l.log+"/fail."+name, nil, 0o644); err != nil {
			t.Fatal(err)
		}
		if l.pushed("HEAD:refs/heads/two") || !strings.Contains(l.said, "pre-push: REFUSED: ") {
			t.Errorf("%s refused and the push went out: %s", name, l.said)
		}
		if got, want := strings.Count(l.kept("order"), "\n"), []int{1, 3, 4}[i]; got != want || l.markers() != 0 {
			t.Errorf("%s refused: %d stage(s) started, want %d; %d marker(s) stay", name, got, want, l.markers())
		}
		os.Remove(l.log + "/fail." + name)
	}
	// The local name is given as it was typed, spaces and zeros included, and is no delete.
	l.git("commit", "-q", "--allow-empty", "-m", "fix 0 things, fix "+zeros+" things")
	if err := os.WriteFile(l.log+"/fail.go", nil, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"HEAD^{/fix 0 things}", "HEAD^{/fix 0}", "HEAD^{/fix " + zeros + " things}"} {
		if l.pushed(name+":refs/heads/two") || l.kept("order") == "" {
			t.Errorf("%q was pushed with no stage run: %s", name, l.said)
		}
	}
	// A line that does not end in an object name, a ref and an object name is no delete either.
	for last, passes := range map[string]bool{head: true, head[1:]: false, strings.ToUpper(head[:39]) + "G": false, "": false} {
		os.Remove(l.log + "/order")
		cmd := exec.Command(l.w.Root+"/"+leadHook, "origin", l.origin)
		cmd.Dir, cmd.Env = l.w.Root, l.env(l.log+"/bin:"+os.Getenv("PATH"))
		cmd.Stdin = strings.NewReader("(delete) " + zeros + " refs/heads/old " + last + "\n")
		if out, err := cmd.CombinedOutput(); (err == nil) != passes || (l.kept("order") == "") != passes {
			t.Errorf("a line that ends in %q: %v, stages %q: %s", last, err, l.kept("order"), out)
		}
	}
	os.Remove(l.log + "/fail.go")
	l.git("reset", "-q", "--soft", head)
	for _, name := range []string{"ai-dlc-push", "ai-dlc-release"} {
		file := l.w.Root + "/core/scripts/go/" + name
		os.Rename(file, file+".away")
		if l.pushed("HEAD:refs/heads/two") || !strings.Contains(l.said, name+" is not there") {
			t.Errorf("no %s and the push went out: %s", name, l.said)
		}
		os.Rename(file+".away", file)
	}
	if !l.pushed(":refs/heads/one") || l.kept("order") != "" || !strings.Contains(l.said, "nothing runs") {
		t.Errorf("a push that only deletes: %s, stages %q", l.said, l.kept("order"))
	}

	// With go.mod and no go the push is refused; with neither there is nothing to test.
	hook := func(path string, args ...string) (string, error) {
		cmd := exec.Command(l.w.Root+"/"+leadHook, args...)
		cmd.Dir, cmd.Env = l.w.Root+"/core", l.env(path)
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	// The verb gives its go tests the flags that this hook gives its go, but for a -trimpath that the hook repeats.
	if err := os.WriteFile(l.log+"/fail.go", nil, 0o644); err != nil {
		t.Fatal(err)
	}
	w := base.World{Env: func(name string) string {
		return map[string]string{goTestCacheEnv: "/the/cache", "GOFLAGS": l.goflags}[name]
	}}
	for _, l.goflags = range []string{"", "-mod=mod -v", "-v -trimpath=false", "-trimpath"} {
		os.Remove(l.log + "/lines.go")
		out, _ := hook(l.log + "/bin:" + os.Getenv("PATH"))
		got, found := strings.CutPrefix(l.kept("lines.go"), "off local cache ")
		flags := strings.Join(slices.Compact(strings.Fields(got)), " ")
		if want := []string{goTestCacheEnv + "=/the/cache", "GOFLAGS=" + flags}; !found || !strings.HasSuffix(flags, "-trimpath") || !slices.Equal(goTestEnv(w), want) {
			t.Errorf("GOFLAGS %q: the hook gives %q, the verb %q: %s", l.goflags, got, goTestEnv(w), out)
		}
	}
	l.goflags = ""
	os.Remove(l.log + "/fail.go")

	bare := t.TempDir()
	for _, name := range []string{"bash", "git", "mktemp", "rm", "cat", "ps", "ls", "grep", "sh"} {
		if p, err := exec.LookPath(name); err != nil {
			t.Fatal(err)
		} else if err := os.Symlink(p, bare+"/"+name); err != nil {
			t.Fatal(err)
		}
	}
	if out, err := hook(bare); err == nil || !strings.Contains(out, "no go is on PATH") {
		t.Errorf("no go: %v %s", err, out)
	}
	os.Remove(l.w.Root + "/core/scripts/go/go.mod")
	os.Remove(l.log + "/order")
	if out, err := hook(bare); err != nil || !strings.Contains(out, "NOTHING TO RUN") || strings.Count(l.kept("order"), "\n") != 2 || l.kept("lines.ai-dlc-release") != "" {
		t.Errorf("by hand, no Go tree: %v %s, stages %q, lines %q", err, out, l.kept("order"), l.kept("lines.ai-dlc-release"))
	}
}

// The marker names the hook's own process while a stage runs, the window's check takes it for live, and it
// is gone when the hook was ended by a signal.
func TestCutoverHookMarkerAndSignal(t *testing.T) {
	t.Parallel()
	l := newHookLab(t)
	if err := os.WriteFile(l.log+"/hold.ai-dlc-push", nil, 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(l.w.Root+"/"+leadHook, "origin", "url")
	cmd.Dir, cmd.Env = l.w.Root, l.env(l.log+"/bin:"+os.Getenv("PATH"))
	cmd.Stdin = strings.NewReader("HEAD " + l.rev("HEAD") + " refs/heads/x " + strings.Repeat("0", 40) + "\n")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	ended := make(chan error, 1)
	go func() { ended <- cmd.Wait() }()
	for l.kept("root") == "" || l.kept("lines.ai-dlc-push") == "" {
		select {
		case err := <-ended:
			t.Fatalf("the hook ended: %v %s", err, out.String())
		case <-time.After(5 * time.Millisecond):
		}
	}
	d := &leadDesk{W: l.w, Common: l.w.Root + "/.git"}
	d.W.Alive = base.OSAlive
	live, dead, err := d.liveGates()
	if err != nil || dead != 0 || strings.Join(live, " ") != itoa(cmd.Process.Pid) {
		t.Errorf("live %v, dead %d, %v; the hook is %d", live, dead, err, cmd.Process.Pid)
	}
	// A marker that is made and not written yet is judged by the pid in its name.
	if err := os.Truncate(l.w.Root+"/.git/"+leadGateMarker+itoa(cmd.Process.Pid), 0); err != nil {
		t.Fatal(err)
	}
	if live, dead, err := d.liveGates(); err != nil || dead != 0 || len(live) != 1 {
		t.Errorf("an empty marker: live %v, dead %d, %v", live, dead, err)
	}
	if err := syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	if err := <-ended; err == nil {
		t.Error("a hook that was ended passed")
	}
	if l.markers() != 0 {
		t.Error("the marker of an ended hook stays")
	}
}

const leadContenders = 6

// Several processes open the window of one release home at once: one holds it, and its record is whole.
func TestLeadWindowManyProcesses(t *testing.T) {
	if root := os.Getenv("AI_DLC_LEAD_CONTENDER"); root != "" {
		leadContend(t, root)
		return
	}
	t.Parallel()
	l := newLeadLab(t)
	l.want(LeadStamp, 0, "", "--version", "1.6.0", "--branch", "r", l.member("First", "one text", "more", nil))
	goR, goW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	outs := make([]bytes.Buffer, leadContenders)
	cmds := make([]*exec.Cmd, leadContenders)
	for i := range cmds {
		cmds[i] = exec.Command(os.Args[0], "-test.run=^TestLeadWindowManyProcesses$", "-test.v")
		cmds[i].Dir = l.w.Root
		cmds[i].Env = append(basetest.CleanEnv(), "AI_DLC_LEAD_CONTENDER="+l.w.Root, leadHomeEnv+"="+l.home)
		cmds[i].Stdin, cmds[i].Stdout, cmds[i].Stderr = goR, &outs[i], &outs[i]
		if err := cmds[i].Start(); err != nil {
			t.Fatal(err)
		}
	}
	goR.Close()
	goW.Close()
	opened := 0
	for i, c := range cmds {
		if err := c.Wait(); err != nil {
			t.Errorf("a contender: %v %s", err, outs[i].String())
		}
		if strings.Contains(outs[i].String(), "contender: 0 ") {
			opened++
		} else if !strings.Contains(outs[i].String(), "contender: 1 W1") && !strings.Contains(outs[i].String(), "contender: 2 ") {
			t.Errorf("a contender that did not open it: %s", outs[i].String())
		}
	}
	if opened != 1 {
		t.Errorf("%d processes opened the window", opened)
	}
	if _, err := leadWindowOf([]byte(l.state(".window"))); err != nil {
		t.Errorf("the record: %v %q", err, l.state(".window"))
	}
}

func leadContend(t *testing.T, root string) {
	w, c := basetest.World(t)
	exits := base.NewExits()
	w.Root, w.Cwd, w.FS = root, root, base.OSFS(root)
	w.Run, w.Lock, w.Alive = base.OSRunExits(root, basetest.CleanEnv, exits), base.OSLockExits(os.Getpid(), base.OSAlive, exits), base.OSAlive
	c.SetEnv(leadHomeEnv, os.Getenv(leadHomeEnv))
	io.Copy(io.Discard, os.Stdin) // all start at its end
	r := LeadWindowOpen(w, []string{"--confirmed", "s"})
	t.Logf("contender: %d %s", r.Exit, r.Values["outcome"])
}

// An opening that meets another one's checkout in mid-move says that the window is held, not that the
// checkout is to be cleaned.
func TestLeadWindowMeetsAMove(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		held bool
		want string
	}{{true, "W1"}, {false, "W2"}} {
		l := newLeadLab(t)
		stamp := l.want(LeadStamp, 0, "", "--version", "1.6.0", "--branch", "r", l.member("First", "one text", "more", nil)).Values["stamp"]
		// The other one takes the window at the last moment it can: after the first look at the record, before the lock.
		run, met := l.w.Run, false
		l.w.Run = func(cmd base.Cmd) base.Out {
			if !met && cmd.Dir == l.home+"/r/tree" && strings.Contains(strings.Join(cmd.Argv, " "), " status ") {
				met = true
				if c.held {
					put(t, base.World{Root: l.home}, leadWindowFile, leadWindow{"r", stamp, l.base, "2030-01-02 03:04:05 UTC", "other"}.text())
				}
				put(t, l.w, "left", "half a move\n")
			}
			return run(cmd)
		}
		l.want(LeadWindowOpen, 1, c.want, "--confirmed", "s")
		if !met {
			t.Error("the release's worktree was not looked at")
		}
	}
}
