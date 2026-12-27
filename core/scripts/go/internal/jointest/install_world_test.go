package jointest

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// installFact is what the install join compares about one file: its bytes and whether it may be executed.
type installFact struct {
	Sum  string
	Exec bool
}

// installDiff says how an installed tree differs from what the distribution tracks, one line a difference,
// sorted. Both maps are keyed by the path under the Go tree. No difference returns nil.
func installDiff(want, got map[string]installFact) []string {
	var out []string
	for p, w := range want {
		g, ok := got[p]
		switch {
		case !ok:
			out = append(out, "missing: "+p)
		case g.Sum != w.Sum:
			out = append(out, "bytes differ: "+p)
		case g.Exec != w.Exec:
			out = append(out, "executable bit differs: "+p)
		}
	}
	for p := range got {
		if _, ok := want[p]; !ok {
			out = append(out, "not tracked in the distribution: "+p)
		}
	}
	sort.Strings(out)
	return out
}

// installDistRoot finds the distribution this test file lives in. In a project with AI/DLC installed there
// is no installer to run and the test says so; in the distribution a missing installer fails it.
func installDistRoot(t *testing.T) string {
	t.Helper()
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	has := func(p string) (bool, bool) {
		st, err := os.Stat(p)
		if err != nil {
			return false, false
		}
		return true, st.IsDir()
	}
	root := base.ResolveRoot(base.RootInputs{Cwd: cwd, Has: has})
	if root == "" {
		t.Fatalf("no project root above %s", cwd)
	}
	if base.LayoutOf(root, has) != base.Distribution {
		t.Skipf("%s is a project with AI/DLC installed: the install join runs in the distribution only", root)
	}
	for _, p := range []string{"scripts/install.sh", "scripts/uninstall.sh"} {
		if e, _ := has(filepath.Join(root, p)); !e {
			t.Fatalf("the distribution at %s has no %s", root, p)
		}
	}
	return root
}

// installEnv is the environment every command of the join runs in: the caller's, without anything git or
// AI/DLC exported into it (a push exports both), with the home directory and the program cache inside the
// test's own directory. Go's own build cache stays where the test run keeps it.
func installEnv(t *testing.T, home, cache string) []string {
	t.Helper()
	gocache, err := exec.Command("go", "env", "GOCACHE").Output()
	if err != nil || strings.TrimSpace(string(gocache)) == "" {
		t.Fatalf("go env GOCACHE: %v", err)
	}
	var env []string
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		if strings.HasPrefix(name, "GIT_") || strings.HasPrefix(name, "AI_DLC_") || strings.HasPrefix(name, "CLAUDE_") ||
			name == "HOME" || name == "TMPDIR" || name == "GOCACHE" || name == "GOFLAGS" || name == "PREPUSH_POOL_DEPTH" {
			continue
		}
		env = append(env, kv)
	}
	return append(env,
		"HOME="+home,
		"TMPDIR="+t.TempDir(),
		"AI_DLC_GO_CACHE="+cache,
		"GOCACHE="+strings.TrimSpace(string(gocache)),
		"GIT_CONFIG_GLOBAL="+basetest.GitConfig(),
		"GIT_CONFIG_SYSTEM=/dev/null",
	)
}

// installRun starts one command in dir and returns what it printed and its exit. A command that cannot be
// started fails the test.
func installRun(t *testing.T, env []string, dir string, argv ...string) (string, int) {
	t.Helper()
	c := exec.Command(argv[0], argv[1:]...)
	c.Dir, c.Env = dir, env
	var out bytes.Buffer
	c.Stdout, c.Stderr = &out, &out
	err := c.Run()
	if err == nil {
		return out.String(), 0
	}
	if ee, ok := err.(*exec.ExitError); ok {
		return out.String(), ee.ExitCode()
	}
	t.Fatalf("%v could not be started in %s: %v", argv, dir, err)
	return "", -1
}

// installMust is installRun for a command whose exit must be 0.
func installMust(t *testing.T, env []string, dir string, argv ...string) string {
	t.Helper()
	out, rc := installRun(t, env, dir, argv...)
	if rc != 0 {
		t.Fatalf("%v in %s: exit %d\n%s", argv, dir, rc, out)
	}
	return out
}

// installTracked reads what the distribution tracks under its Go tree: bytes from the working tree, the
// executable bit as committed.
func installTracked(t *testing.T, env []string, dist, goDir string) map[string]installFact {
	t.Helper()
	out := installMust(t, env, dist, "git", "ls-files", "-s", "-z", "--", goDir)
	want := map[string]installFact{}
	for _, row := range strings.Split(out, "\x00") {
		if row == "" {
			continue
		}
		meta, p, ok := strings.Cut(row, "\t")
		if !ok {
			t.Fatalf("git ls-files row with no path: %q", row)
		}
		b, err := os.ReadFile(filepath.Join(dist, p))
		if err != nil {
			t.Fatalf("tracked and unreadable: %v", err)
		}
		want[strings.TrimPrefix(p, goDir+"/")] = installFact{Sum: installSum(b), Exec: strings.HasPrefix(meta, "100755 ")}
	}
	return want
}

// installOnDisk reads every file under dir.
func installOnDisk(t *testing.T, dir string) map[string]installFact {
	t.Helper()
	got := map[string]installFact{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		st, err := os.Stat(p)
		if err != nil {
			return err
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		got[filepath.ToSlash(rel)] = installFact{Sum: installSum(b), Exec: st.Mode()&0o111 != 0}
		return nil
	})
	if err != nil {
		t.Fatalf("reading %s: %v", dir, err)
	}
	return got
}

// installListing is every path under dir except a git directory's inside, sorted, one a line.
func installListing(t *testing.T, dir string) string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && d.Name() == ".git" {
			return filepath.SkipDir
		}
		out = append(out, p)
		return nil
	})
	if err != nil {
		t.Fatalf("listing %s: %v", dir, err)
	}
	sort.Strings(out)
	return strings.Join(out, "\n")
}

func installSum(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

// installInto runs the installer as it ships, and returns env with a stand-in for python3 first on PATH. A test
// that installs is to go through it. The installer asks python3 for its version once and starts no other Python: the
// stand-in keeps a line of each call, gives that one answer and refuses anything else. When the test ends, it fails
// unless that was the one call made, by the installer or by any command run in the returned env. A python3 started by
// its full path, or by the test itself and not by a command it runs, is not seen.
func installInto(t *testing.T, env []string, dist, proj string) []string {
	t.Helper()
	const askVersion = `import sys; print("%d.%d.%d" % sys.version_info[:3]); sys.exit(sys.version_info[:2] < (3, 9))`
	at := t.TempDir()
	standIn, asked := filepath.Join(at, "stand-in"), filepath.Join(at, "python-calls")
	if err := os.Mkdir(standIn, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(standIn, "python3"), []byte("#!/bin/sh\nprintf '%s\\n' \"$*\" >> '"+asked+"'\n"+
		"[ $# = 3 ] && [ \"$1 $2\" = '-I -c' ] && [ \"$3\" = '"+askVersion+"' ] && echo 3.9.0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		calls, err := os.ReadFile(asked)
		if err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		if want := "-I -c " + askVersion + "\n"; string(calls) != want {
			t.Errorf("python3 was called\n%swant\n%s", calls, want)
		}
	})
	env = append(append([]string{}, env...), "PATH="+standIn+string(os.PathListSeparator)+os.Getenv("PATH"))
	installMust(t, env, dist, "bash", filepath.Join(dist, "scripts/install.sh"), proj)
	return env
}
