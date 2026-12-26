package jointest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
)

// TestInstallDiff: each difference the join refuses fires, and the nearest tree without it stays quiet.
func TestInstallDiff(t *testing.T) {
	want := map[string]installFact{
		"go.mod": {Sum: "a"},
		"launch": {Sum: "b", Exec: true},
	}
	same := func() map[string]installFact {
		return map[string]installFact{"go.mod": {Sum: "a"}, "launch": {Sum: "b", Exec: true}}
	}
	if d := installDiff(want, same()); d != nil {
		t.Fatalf("an identical tree: %v", d)
	}
	cases := []struct {
		name   string
		change func(m map[string]installFact)
		line   string
	}{
		{"a file did not arrive", func(m map[string]installFact) { delete(m, "go.mod") }, "missing: go.mod"},
		{"an entry file lost its executable bit", func(m map[string]installFact) { m["launch"] = installFact{Sum: "b"} }, "executable bit differs: launch"},
		{"a file arrived with other bytes", func(m map[string]installFact) { m["go.mod"] = installFact{Sum: "z"} }, "bytes differ: go.mod"},
		{"a built file sits in the source", func(m map[string]installFact) { m["ai-dlc.bin"] = installFact{Sum: "q", Exec: true} }, "not tracked in the distribution: ai-dlc.bin"},
	}
	for _, c := range cases {
		got := same()
		c.change(got)
		d := installDiff(want, got)
		if len(d) != 1 || d[0] != c.line {
			t.Errorf("%s: want [%s], got %v", c.name, c.line, d)
		}
	}
}

// TestInstallJoin: the installer puts the Go source into an empty project as tracked, the entry file builds
// and runs the program there, in a fresh clone of it and in a second worktree, nothing built lands in any
// source tree, and the uninstaller takes the Go tree away and leaves a neighbour's file alone.
func TestInstallJoin(t *testing.T) {
	dist := installDistRoot(t)
	const goDir = "core/scripts/go"
	goInstalled, ok := base.MapToInstalled(goDir)
	if !ok {
		t.Fatalf("no installed path for %s", goDir)
	}
	ours := strings.SplitN(goInstalled, "/", 3)
	oursDir := filepath.Join(ours[0], ours[1]) // the directory install fills with everything under core/scripts

	tmp, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	proj, home, cache := filepath.Join(tmp, "project"), filepath.Join(tmp, "home"), filepath.Join(tmp, "programs")
	for _, d := range []string{filepath.Join(proj, "_bmad"), home} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	env := installEnv(t, home, cache)
	git := []string{"git", "-c", "init.defaultBranch=main", "-c", "user.name=join", "-c", "user.email=join@example.invalid", "-c", "commit.gpgsign=false"}
	gitIn := func(dir string, args ...string) string {
		return installMust(t, env, dir, append(append([]string{}, git...), args...)...)
	}
	gitIn(tmp, "init", "-q", proj)

	// The installer asks python3 for its version and starts no other Python. No Go test starts Python: a stand-in
	// first on PATH keeps a line of each call, gives that one answer and refuses anything else.
	const pythonCallsPerInstall, installs = 1, 1
	const askVersion = `import sys; print("%d.%d.%d" % sys.version_info[:3]); sys.exit(sys.version_info[:2] < (3, 9))`
	standIn, asked := filepath.Join(tmp, "stand-in"), filepath.Join(tmp, "python-calls")
	if err := os.Mkdir(standIn, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(standIn, "python3"), []byte("#!/bin/sh\nprintf '%s\\n' \"$*\" >> '"+asked+"'\n"+
		"[ $# = 3 ] && [ \"$1 $2\" = '-I -c' ] && [ \"$3\" = '"+askVersion+"' ] && echo 3.9.0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	env = append(env, "PATH="+standIn+string(os.PathListSeparator)+os.Getenv("PATH"))

	installMust(t, env, dist, "bash", filepath.Join(dist, "scripts/install.sh"), proj)

	// What arrived is what the distribution tracks: every file, its bytes, its executable bit, nothing more.
	want := installTracked(t, env, dist, goDir)
	if len(want) == 0 {
		t.Fatalf("the distribution tracks no file under %s", goDir)
	}
	for _, name := range []string{"go.mod", "launch", "ai-dlc"} {
		if _, ok := want[name]; !ok {
			t.Fatalf("the distribution does not track %s/%s", goDir, name)
		}
	}
	for _, name := range []string{"launch", "ai-dlc"} {
		if !want[name].Exec {
			t.Errorf("%s/%s is not committed executable", goDir, name)
		}
	}
	src := filepath.Join(proj, goInstalled)
	if d := installDiff(want, installOnDisk(t, src)); d != nil {
		t.Fatalf("%s after install:\n%s", src, strings.Join(d, "\n"))
	}

	// The program answers with the version the installer stamped, built on first call, in three trees.
	stamped, err := os.ReadFile(filepath.Join(dist, "VERSION"))
	if err != nil {
		t.Fatal(err)
	}
	version := strings.TrimSpace(string(stamped))
	gitIn(proj, "add", "-A")
	gitIn(proj, "commit", "-q", "-m", "install")
	clone, second := filepath.Join(tmp, "clone"), filepath.Join(tmp, "second")
	gitIn(tmp, "clone", "-q", proj, clone)
	gitIn(proj, "worktree", "add", "-q", "--detach", second)
	trees := []string{proj, clone, second}
	for _, tree := range trees {
		before := installListing(t, tree)
		out, rc := installRun(t, env, tree, filepath.Join(tree, goInstalled, "ai-dlc"), "version")
		if rc != 0 || strings.TrimSpace(out) != version {
			t.Errorf("in %s: want %q and exit 0, got exit %d and %q", tree, version, rc, out)
		}
		if after := installListing(t, tree); after != before {
			t.Errorf("running the program changed the files of %s", tree)
		}
		if d := installDiff(want, installOnDisk(t, filepath.Join(tree, goInstalled))); d != nil {
			t.Errorf("%s after the program ran:\n%s", tree, strings.Join(d, "\n"))
		}
	}
	// One built program for each source tree, each naming its source, all inside the test's own cache.
	sources := map[string]bool{}
	built, _ := filepath.Glob(filepath.Join(cache, "*", "ai-dlc"))
	for _, b := range built {
		s, err := os.ReadFile(filepath.Join(filepath.Dir(b), "source"))
		if err != nil {
			t.Errorf("a built program with no source file beside it: %v", err)
		}
		sources[strings.TrimSpace(string(s))] = true
	}
	for _, tree := range trees {
		if s := filepath.Join(tree, goInstalled); !sources[s] {
			t.Errorf("no built program names the source %s (found %d built, sources %v)", s, len(built), sources)
		}
	}
	if len(built) != len(trees) {
		t.Errorf("want %d built programs under %s, found %d", len(trees), cache, len(built))
	}
	// The default place for built programs is under the home directory; the join's own cache took its place.
	// (The Go toolchain keeps its own counters under a home directory; those are not ours.)
	if _, err := os.Lstat(filepath.Join(home, ".cache")); !os.IsNotExist(err) {
		t.Errorf("a program was built under the home directory, not under %s:\n%s", cache, installListing(t, home))
	}

	// Uninstall: the directory that held our scripts was there and is gone; a neighbour's file is not ours.
	if st, err := os.Stat(filepath.Join(proj, oursDir)); err != nil || !st.IsDir() {
		t.Fatalf("%s is not there before uninstall, so its absence after would show nothing", oursDir)
	}
	neighbour := filepath.Join(proj, ours[0], "keep-me.txt")
	if err := os.WriteFile(neighbour, []byte("not ours\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	installMust(t, env, dist, "bash", filepath.Join(dist, "scripts/uninstall.sh"), proj, "--force")
	if _, err := os.Lstat(filepath.Join(proj, oursDir)); !os.IsNotExist(err) {
		t.Errorf("%s is still there after uninstall (%v)", oursDir, err)
	}
	if b, err := os.ReadFile(neighbour); err != nil || string(b) != "not ours\n" {
		t.Errorf("uninstall touched a file that is not ours: %v %q", err, b)
	}
	for name := range want {
		left, _ := filepath.Glob(filepath.Join(proj, "*", "*", "go", name))
		if len(left) != 0 {
			t.Errorf("uninstall left %v", left)
		}
	}
	calls, err := os.ReadFile(asked)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if want := strings.Repeat("-I -c "+askVersion+"\n", pythonCallsPerInstall*installs); string(calls) != want {
		t.Errorf("python3 was called\n%swant\n%s", calls, want)
	}
}
