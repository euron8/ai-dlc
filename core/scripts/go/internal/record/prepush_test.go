package record_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

func prepushGit(t *testing.T, w base.World, args ...string) string {
	t.Helper()
	out := base.Git(w, "", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.invalid"}, args...)...)
	if out.Err != nil || out.Exit != 0 {
		t.Fatalf("git %v: %v %s", args, out.Err, out.Stderr)
	}
	return strings.TrimSpace(string(out.Stdout))
}

func prepushCommit(t *testing.T, w base.World) string {
	t.Helper()
	prepushGit(t, w, "commit", "-q", "--allow-empty", "-m", "c")
	return prepushGit(t, w, "rev-parse", "HEAD")
}

// prepushSame holds the Go's answer to the shell library's kept one, asked with the record file as it now stands.
func prepushSame(t *testing.T, w base.World, calls *basetest.KeptCalls, label, dir, head string) record.PrepushAnswer {
	t.Helper()
	a := record.PrepushStateFor(w, dir, head)
	rc := 1
	if a.Refused() {
		rc = 0
	} else if a.Unreadable() {
		rc = 2
	}
	got := fmt.Sprintf("%d|%s|%s|%s|%s", rc, a.State, a.Record, a.Head, a.Line)
	text, _ := os.ReadFile(filepath.Join(w.Root, ".git", "ai-dlc-prepush-refusals")) // none, or a directory: the label says
	if shell := calls.Answer(label, dir, head, string(text)).Out; shell != got {
		t.Errorf("%s: the shell answers %q, Go %q", label, shell, got)
	}
	return a
}

func TestPrepushStateAgainstTheShell(t *testing.T) {
	w, _ := basetest.World(t)
	file := filepath.Join(w.Root, ".git", "ai-dlc-prepush-refusals")
	outside, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	calls := basetest.Kept(t, 14).Calls(t, "{ROOT}", w.Root, "{OUTSIDE}", outside)

	if a := prepushSame(t, w, calls, "no commit", w.Root, ""); a.State != record.PrepushUnreadable || a.Record != file || a.Head != "" {
		t.Errorf("no commit: %+v", a)
	}
	if a := prepushSame(t, w, calls, "no repository", outside, "x"); a.State != record.PrepushUnreadable || a.Record != "" {
		t.Errorf("no repository: %+v", a)
	}

	head := prepushCommit(t, w)
	calls.Token("{HEAD}", head)
	if a := prepushSame(t, w, calls, "no record", w.Root, ""); a.State != record.PrepushNone || a.Record != file || a.Head != head || a.Line != "" {
		t.Errorf("no record: %+v", a)
	}
	other := strings.Repeat("b", 40)
	for _, c := range []struct {
		label, text string
		want        record.PrepushState
	}{
		{"empty", "", record.PrepushNone},
		{"another commit's", "1 BLOCKED " + other + "\n", record.PrepushNone},
		{"green", "1 BLOCKED " + head + "\n2 GREEN " + head + "\n", record.PrepushGreen},
		{"blocked", "1 GREEN " + head + "\n2 BLOCKED " + head, record.PrepushBlocked},
		{"refused once", "1 REFUSED " + head + "\n", record.PrepushRefusedOnce},
		{"blocked, then refused", "1 BLOCKED " + head + "\n2 REFUSED " + head + "\n", record.PrepushRefusedOnce},
		{"refused twice, another between", "1 REFUSED " + head + "\n2 GREEN " + other + "\n3 REFUSED " + head + "\n", record.PrepushRefusedTwice},
		{"an unknown word", "1 REFUSED " + head + "\n2 LATER " + head + "\n", record.PrepushRefusedOnce},
		{"more fields", "1\tBLOCKED  " + head + " tail \n", record.PrepushBlocked},
	} {
		protectedPut(t, file, c.text)
		if a := prepushSame(t, w, calls, c.label, w.Root, ""); a.State != c.want || a.Record != file || a.Head != head {
			t.Errorf("%s: %+v", c.label, a)
		}
	}
	if a := prepushSame(t, w, calls, "a commit that is named", w.Root, other); a.State != record.PrepushNone || a.Head != other {
		t.Errorf("a commit that is named: %+v", a)
	}

	os.Remove(file)
	os.Mkdir(file, 0o755)
	if a := prepushSame(t, w, calls, "a directory", w.Root, ""); a.State != record.PrepushUnreadable || a.Record != file || a.Head != head {
		t.Errorf("a directory: %+v", a)
	}
	if err := record.PrepushAppend(w, w.Root, record.PrepushKindGreen, ""); err == nil {
		t.Error("an append over a record that cannot be read must fail")
	}
}

func TestPrepushLinkedWorktree(t *testing.T) {
	w, c := basetest.World(t)
	head := prepushCommit(t, w)
	linked := filepath.Join(w.Root, "wt")
	prepushGit(t, w, "worktree", "add", "-q", "--detach", linked)
	c.SetNow(time.Unix(1900000000, 0))
	if err := record.PrepushAppend(w, linked, record.PrepushKindBlocked, ""); err != nil {
		t.Fatal(err)
	}
	want := record.PrepushAnswer{State: record.PrepushBlocked, Record: filepath.Join(w.Root, ".git", "ai-dlc-prepush-refusals"),
		Head: head, Line: "1900000000 BLOCKED " + head}
	for _, dir := range []string{w.Root, linked, "", "wt"} {
		if a := record.PrepushStateFor(w, dir, ""); a != want {
			t.Errorf("from %q: %+v", dir, a)
		}
	}
	calls := basetest.Kept(t, 1).Calls(t, "{ROOT}", w.Root, "{HEAD}", head)
	prepushSame(t, w, calls, "from the linked worktree", linked, "")
	for _, bad := range []struct{ kind, head string }{{"DONE", head}, {"GREEN", "HEAD"}} {
		if record.PrepushAppend(w, "", record.PrepushKind(bad.kind), bad.head) == nil {
			t.Errorf("%v was recorded", bad)
		}
	}
	if a := record.PrepushStateFor(w, "", ""); a != want {
		t.Errorf("a refused append changed the record: %+v", a)
	}
}

// prepushContend starts this test binary n times on one test, each with its number and the project's root.
func prepushContend(t *testing.T, w base.World, test, variable string, n int) {
	t.Helper()
	cmds := make([]*exec.Cmd, n)
	outs := make([]strings.Builder, n)
	for i := range cmds {
		cmds[i] = exec.Command(os.Args[0], "-test.run=^"+test+"$")
		cmds[i].Env = append(basetest.CleanEnv(), variable+"="+strconv.Itoa(i), "AI_DLC_PROJECT_ROOT="+w.Root)
		cmds[i].Dir = w.Root
		cmds[i].Stdout, cmds[i].Stderr = &outs[i], &outs[i]
		if err := cmds[i].Start(); err != nil {
			t.Fatal(err)
		}
	}
	for i, c := range cmds {
		if err := c.Wait(); err != nil {
			t.Errorf("contender %d: %v: %s", i, err, outs[i].String())
		}
	}
}

// prepushContenderWorld is the real World of a contender. It waits an hour for a lock, longer than a package may be silent, so that a busy machine
// does not decide the test.
func prepushContenderWorld() base.World {
	w := base.RealWorld()
	lock := w.Lock
	w.Lock = func(l base.LockSpec) (func(), error) {
		l.Wait = time.Hour
		return lock(l)
	}
	return w
}

func TestPrepushManyAppends(t *testing.T) {
	if n := os.Getenv("AI_DLC_PREPUSH_CONTENDER"); n != "" {
		i, _ := strconv.Atoi(n)
		if err := record.PrepushAppend(prepushContenderWorld(), "", record.PrepushKindRefused, fmt.Sprintf("%040x", i)); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	w, _ := basetest.World(t)
	file, err := record.PrepushRecordPath(w, "")
	if err != nil {
		t.Fatal(err)
	}
	protectedPut(t, file, strings.Repeat("1 GREEN "+strings.Repeat("f", 40)+"\n", 7))
	const n = 20
	prepushContend(t, w, "TestPrepushManyAppends", "AI_DLC_PREPUSH_CONTENDER", n)
	data, _ := os.ReadFile(file)
	lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	seen := map[string]bool{}
	for _, l := range lines {
		f := strings.Split(l, " ")
		if len(f) != 3 || len(f[2]) != 40 || f[1] != "REFUSED" {
			t.Errorf("line %q", l)
			continue
		}
		seen[f[2]] = true
	}
	if len(lines) != n || len(seen) != n {
		t.Errorf("%d lines, %d different, want %d:\n%s", len(lines), len(seen), n, data)
	}
	if _, err := os.Stat(record.PrepushLock(file).Dir); err == nil {
		t.Error("the lock directory was left behind")
	}
}
