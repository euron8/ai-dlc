package release

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// This repository's pre-push hook, run under its real name by a real git push. The programs its
// stages start are stand-ins that keep what they were given and exit as the test says: fail.<program> makes every
// stage of one red, fail.<program>.<last word> the stage of that word (vet, pushed-tree), and fail.go-gate that of the tests.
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
	// The stand-in of ai-dlc-release goes by the name go-gate where it runs the tests.
	stage := func(name string) string {
		return testSh + "name='" + name + "'; [ \"$2\" != go-gate ] || name=go-gate\necho '" + name + "' \"$*\" >> '" + l.log + "/order'\nls \"$(git rev-parse --path-format=absolute --git-common-dir)\" | grep -c '^" + leadGateMarker + "' >> '" + l.log + "/marker'\n" +
			"cat > '" + l.log + "/lines.'$name\necho \"$GOPROXY $GOTOOLCHAIN ${AI_DLC_GO_CACHE:+cache} $GOFLAGS\" > '" + l.log + "/env.'$name\necho \"$AI_DLC_PROJECT_ROOT\" > '" + l.log + "/root'\n[ ! -f '" + l.log + "/hold.'$name ] || { rm '" + l.log + "/hold.'$name; echo x > '" + l.log + "/held'; exec sleep 600; }\n" +
			"[ ! -f '" + l.log + "/int.'$name ] || { trap 'exit 1' INT; rm '" + l.log + "/int.'$name; echo x > '" + l.log + "/held'; i=0; while [ $i -lt 6000 ]; do sleep 0.1; i=$((i+1)); done; }\n" +
			"[ ! -f '" + l.log + "/fail.'$name ] || exit 4\nw=\"${3:-${2:-}}\"\n[ ! -f '" + l.log + "/fail.'$name'.'\"${w##*/}\" ] || exit 4\n"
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
	if err := os.WriteFile(filepath.Join(bin, "go"), []byte(stage("go")), 0o755); err != nil {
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
	for _, f := range []string{"order", "marker", "env.go", "env.go-gate", "lines.go", "lines.go-gate", "lines.ai-dlc-push", "lines.ai-dlc-release"} {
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
	goes := "go -C core/scripts/go vet ./...\nai-dlc-release release go-gate\n"
	remote := " origin " + l.origin + "\n"
	put(t, l.leadLab.w, ".git/"+leadGateMarker+"4194002", "4194002 x\n") // of a process that is gone

	if !l.pushed("HEAD:refs/heads/one", ":refs/heads/old") {
		t.Fatalf("a push every stage passes: %s", l.said)
	}
	all := "ai-dlc-push" + remote + "ai-dlc-release check\n" + goes + "ai-dlc-release check pushed-tree\n"
	if got := l.kept("order"); got != all {
		t.Errorf("stages: %s", got)
	}
	names := []string{"ai-dlc-push", "ai-dlc-release check", "go vet", "go test", "ai-dlc-release check pushed-tree"}
	// ends reads, for each stage, whether its last line says that it passed, and that it gives the seconds, those of the processor too.
	ends := func() (is []string) {
		for _, n := range names {
			m := regexp.MustCompile(`(?m)pre-push: `+n+`: (passed|did not pass), [0-9]+ s, [0-9]+\.[0-9]{3} s user, [0-9]+\.[0-9]{3} s system\s*$`).FindAllStringSubmatch(l.said, -1)
			if len(m) != 1 {
				t.Errorf("%d end lines of %s: %s", len(m), n, l.said)
				return nil
			}
			is = append(is, m[0][1])
		}
		return is
	}
	if got := strings.Join(ends(), " "); got != "passed passed passed passed passed" {
		t.Errorf("the ends of the stages: %s", got)
	}
	lines := l.kept("lines.ai-dlc-push")
	if lines != l.kept("lines.ai-dlc-release") || !strings.Contains(lines, " "+head+" refs/heads/one "+zeros+"\n") || !strings.Contains(lines, "(delete) "+zeros+" refs/heads/old "+head+"\n") || strings.Count(lines, "\n") != 2 {
		t.Errorf("lines: %q and %q", lines, l.kept("lines.ai-dlc-release"))
	}
	for _, name := range []string{"go", "go-gate"} {
		if l.kept("env."+name) != "off local cache -trimpath\n" || l.kept("lines."+name) != "" {
			t.Errorf("the environment of %s %q, its input %q", name, l.kept("env."+name), l.kept("lines."+name))
		}
	}
	if l.kept("root") != l.w.Root+"\n" {
		t.Errorf("the root %q", l.kept("root"))
	}
	if l.kept("marker") != strings.Repeat("1\n", 5) || l.markers() != 0 {
		t.Errorf("markers while the stages ran %q, after %d", l.kept("marker"), l.markers())
	}
	if left, _ := filepath.Glob(l.log + "/go-tests.*"); len(left) != 0 {
		t.Errorf("the Go tests' directory stays: %v", left)
	}

	// Whatever is red, every stage starts, each says how it ended, and the refusal names the red ones and no other.
	for _, c := range []struct{ fail, red string }{
		{"ai-dlc-push", "0"}, {"ai-dlc-release", "1 4"}, {"go.vet", "2"}, {"go-gate", "3"}, {"ai-dlc-release.pushed-tree", "4"},
		{"ai-dlc-push go-gate", "0 3"},
	} {
		for _, f := range strings.Fields(c.fail) {
			if err := os.WriteFile(l.log+"/fail."+f, nil, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		out := l.pushed("HEAD:refs/heads/two")
		var red []string
		for i, end := range ends() {
			if isRed := strings.IndexByte(c.red, byte('0'+i)) >= 0; isRed != (end != "passed") {
				t.Errorf("%s: %s says %q", c.fail, names[i], end)
			} else if isRed {
				red = append(red, names[i])
			}
		}
		if want := "pre-push: REFUSED: did not pass: " + strings.Join(red, ", "); out || !regexp.MustCompile(`(?m)`+want+`\s*$`).MatchString(l.said) {
			t.Errorf("%s: pushed %v, want %q: %s", c.fail, out, want, l.said)
		}
		if l.kept("order") != all || l.markers() != 0 {
			t.Errorf("%s: stages %s; %d marker(s) stay", c.fail, l.kept("order"), l.markers())
		}
		for _, f := range strings.Fields(c.fail) {
			os.Remove(l.log + "/fail." + f)
		}
	}
	// The local name is given as it was typed, spaces and zeros included, and is no delete.
	l.git("commit", "-q", "--allow-empty", "-m", "fix 0 things, fix "+zeros+" things")
	if err := os.WriteFile(l.log+"/fail.go-gate", nil, 0o644); err != nil {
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
	os.Remove(l.log + "/fail.go-gate")
	l.git("reset", "-q", "--soft", head)
	for name, red := range map[string]string{"ai-dlc-push": "ai-dlc-push", "ai-dlc-release": "ai-dlc-release check, go test, ai-dlc-release check pushed-tree"} {
		file := l.w.Root + "/core/scripts/go/" + name
		os.Rename(file, file+".away")
		if l.pushed("HEAD:refs/heads/two") || !strings.Contains(l.said, name+" is not there") || !regexp.MustCompile(`(?m)did not pass: `+red+`\s*$`).MatchString(l.said) {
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
	// The verb gives its go tests the flags that this hook gives its go, but for a -trimpath that the hook repeats. Started by the hook, it
	// hands on what it got and adds none.
	if err := os.WriteFile(l.log+"/fail.go", nil, 0o644); err != nil {
		t.Fatal(err)
	}
	var given string
	w := base.World{Env: func(name string) string {
		return map[string]string{goTestCacheEnv: "/the/cache", "GOFLAGS": given}[name]
	}}
	for _, l.goflags = range []string{"", "-mod=mod -v", "-v -trimpath=false", "-trimpath"} {
		os.Remove(l.log + "/env.go")
		os.Remove(l.log + "/env.go-gate")
		given = l.goflags
		out, _ := hook(l.log + "/bin:" + os.Getenv("PATH"))
		got, found := strings.CutPrefix(l.kept("env.go"), "off local cache ")
		flags := strings.Join(slices.Compact(strings.Fields(got)), " ")
		if want := []string{goTestCacheEnv + "=/the/cache", "GOFLAGS=" + flags}; !found || !strings.HasSuffix(flags, "-trimpath") || !slices.Equal(goTestEnv(w), want) {
			t.Errorf("GOFLAGS %q: the hook gives %q, the verb %q: %s", l.goflags, got, goTestEnv(w), out)
		}
		given = strings.TrimSuffix(got, "\n")
		if l.kept("env.go-gate") != l.kept("env.go") || !slices.Equal(goTestEnv(w), []string{goTestCacheEnv + "=/the/cache", "GOFLAGS=" + given}) {
			t.Errorf("GOFLAGS %q: the hook gives go vet %q and the verb %q, which gives its go tests %q", l.goflags, l.kept("env.go"), l.kept("env.go-gate"), goTestEnv(w))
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
	if out, err := hook(bare); err != nil || !strings.Contains(out, "NOTHING TO RUN") || strings.Count(l.kept("order"), "\n") != 3 || l.kept("lines.ai-dlc-release") != "" {
		t.Errorf("by hand, no Go tree: %v %s, stages %q, lines %q", err, out, l.kept("order"), l.kept("lines.ai-dlc-release"))
	}
}

// The marker names the hook's own process while a stage runs, the window's check takes it for live, and it
// is gone when the hook was ended by a signal, with the directory of the Go stages. go, which answers an INT with an
// exit of its own, is not followed by the next stage.
func TestCutoverHookMarkerAndSignal(t *testing.T) {
	t.Parallel()
	// A shell cannot trap a signal that was ignored when it started: with a handler here, no child starts so.
	ints := make(chan os.Signal, 1)
	signal.Notify(ints, os.Interrupt)
	t.Cleanup(func() { signal.Stop(ints) })
	l := newHookLab(t)
	for _, c := range []struct {
		hold   string
		sig    syscall.Signal
		before int // stages that started
	}{{"hold.go", syscall.SIGTERM, 3}, {"int.go", syscall.SIGINT, 3}, {"hold.go-gate", syscall.SIGTERM, 4}, {"int.go-gate", syscall.SIGINT, 4}, {"hold.ai-dlc-push", syscall.SIGTERM, 1}} {
		l.ended(t, c.hold, c.sig, c.before)
		for _, f := range []string{c.hold, "held", "order"} {
			os.Remove(l.log + "/" + f)
		}
	}
}

// ended runs the hook until the stand-in that hold names holds a stage, looks at the marker, and ends the hook by sig.
func (l *hookLab) ended(t *testing.T, hold string, sig syscall.Signal, before int) {
	if err := os.WriteFile(l.log+"/"+hold, nil, 0o644); err != nil {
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
	ended, over := make(chan error, 1), false
	go func() { ended <- cmd.Wait() }()
	defer func() {
		if !over {
			syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		}
	}()
	for l.kept("held") == "" {
		select {
		case err := <-ended:
			over = true
			t.Fatalf("%s: the hook ended: %v %s", hold, err, out.String())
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
	caches := func() int { m, _ := filepath.Glob(l.log + "/go-tests.*"); return len(m) }
	if want := before / 3; caches() != want {
		t.Errorf("%s: %d directories of the Go stages, want %d", hold, caches(), want)
	}
	if err := syscall.Kill(-cmd.Process.Pid, sig); err != nil {
		t.Fatal(err)
	}
	err = <-ended
	over = true
	if err == nil {
		t.Errorf("%s: a hook that was ended passed", hold)
	}
	if l.markers() != 0 {
		t.Errorf("%s: the marker of an ended hook stays", hold)
	}
	if caches() != 0 {
		t.Errorf("%s: the Go stages' directory of an ended hook stays", hold)
	}
	if got := strings.Count(l.kept("order"), "\n"); got != before {
		t.Errorf("%s: %d stages started, want %d: %s", hold, got, before, out.String())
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
