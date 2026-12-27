package round

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"

	"ai-dlc/internal/base"
)

// A command that is no shell reads the directory it runs in from PWD, spelled as the manifest spells the worktree.
// Must-not 34
func TestMergeRecordRunPWD(t *testing.T) {
	basetest.Beside(t)
	f := newMergeRecordFx(t, "")
	link := filepath.Join(filepath.Dir(f.tree), "by-link")
	if err := os.Symlink(f.tree, link); err != nil {
		t.Fatal(err)
	}
	dir := f.shards("worktree\t" + link + "\nbase\t" + f.sha + "\nsha\t" + f.sha + "\n")
	mergeRecordPut(t, f.tree+"/pytest", "#!/usr/bin/awk -f\nBEGIN { print ENVIRON[\"PWD\"]; print \"3 passed\" }\n")
	mergeRecordPut(t, f.tree+"/sub/keep", "")
	for _, c := range [][2]string{{"", ""}, {"sub", "/sub"}, {"sub//", "/sub"}, {"./sub/.", "/sub"}, {".", ""}} {
		args := []string{dir, "--", f.tree + "/pytest"}
		if c[0] != "" {
			args = []string{dir, "--dir", c[0], "--", f.tree + "/pytest"}
		}
		res, out := f.run(MergeRecordRun, args...)
		b, _ := os.ReadFile(res.Values["capture"])
		if res.Exit != 0 || string(b) != link+c[1]+"\n3 passed\n" {
			t.Errorf("--dir %q: %q %q", c[0], out, b)
		}
	}
	for path, want := range map[string]string{"/": "/", "//a/./b/": "/a/b", "/a/../b": "-", "a": "-", "": "-"} {
		got, plain := mergeRecordRunPWD(path)
		if !plain {
			got = "-"
		}
		if got != want {
			t.Errorf("%q: %q, want %q", path, got, want)
		}
	}
}

// What a child left behind writes after the command ended is in neither the summary nor the capture that is kept.
// The child writes once the test says so; one that still holds a pipe writes as soon as the command is gone.
// Must-not 34
func TestMergeRecordRunLateChild(t *testing.T) {
	const child = `me=$$
(while [ ! -f go ] && { [ ! -p /dev/fd/1 ] || kill -0 $me 2>/dev/null; }; do sleep 0.02; done
echo '9 failed'; echo '=== 9 failed in 1s ===' >&2; : > done) &
`
	for _, c := range []struct{ name, own, summary string }{
		{"after a summary", "echo '3 passed'\n", "3 passed"},
		{"after no summary", "echo starting\n", ""},
	} {
		f := newMergeRecordFx(t, "")
		dir := f.shards(f.manifest())
		f.script("pytest", child+c.own)
		run, group := f.w.Run, base.GroupApart
		f.w.Run = func(k base.Cmd) base.Out {
			if k.Argv[0] == "./pytest" {
				group = k.Group
			}
			return run(k)
		}
		res, out := f.run(MergeRecordRun, dir, "--", "./pytest")
		if group != base.GroupShared {
			t.Errorf("%s: the command shares its group's signals as %d", c.name, group)
		}
		mergeRecordPut(t, f.tree+"/go", "")
		for end := time.Now().Add(time.Minute); ; time.Sleep(5 * time.Millisecond) {
			if _, err := os.Stat(f.tree + "/done"); err == nil {
				break
			}
			if time.Now().After(end) {
				t.Fatalf("%s: the child never wrote", c.name)
			}
		}
		if ok := c.summary != ""; res.Exit == 0 != ok || res.Values["summary"] != c.summary || (f.text() != "") != ok {
			t.Errorf("%s: %+v %q, record %q", c.name, res, out, f.text())
		}
		kept, err := filepath.Glob(filepath.Dir(f.tree) + "/record-run.*/capture.txt")
		if err != nil || len(kept) != 1 {
			t.Fatalf("%s: captures %q %v", c.name, kept, err)
		}
		if b, _ := os.ReadFile(kept[0]); "echo "+strings.ReplaceAll(string(b), "3 passed", "'3 passed'") != c.own {
			t.Errorf("%s: the capture kept is %q", c.name, b)
		}
	}
}

// A command file with no interpreter line that is no compiled program is not started, nor is one whose interpreter is
// not there. Must-not 34
func TestMergeRecordRunInterpreter(t *testing.T) {
	basetest.Beside(t)
	f := newMergeRecordFx(t, "")
	dir := f.shards(f.manifest())
	mergeRecordPut(t, f.tree+"/pytest", "echo ran > ran\necho 3 passed\n")
	f.refused("no interpreter line", 1, "the run exited 127 ", MergeRecordRun, dir, "--", "./pytest")
	if _, err := os.Stat(f.tree + "/ran"); err == nil {
		t.Error("the command was run")
	}
	f.refused("no such file, its name a count", 1, "", MergeRecordRun, dir, "--", "./3 passed")
	mergeRecordPut(t, f.tree+"/4 passed", "#!/nowhere/interpreter\n")
	f.refused("no such interpreter, its name a count", 1, "the run exited 127 ", MergeRecordRun, dir, "--", "./4 passed")
	if err := os.Symlink("/bin/echo", f.tree+"/run-all"); err != nil {
		t.Fatal(err)
	}
	if res, out := f.run(MergeRecordRun, dir, "--", "./run-all", "--x=3 passed"); res.Exit != 0 || res.Values["summary"] != "--x=3 passed" {
		t.Errorf("a compiled program: %+v %q", res, out)
	}
}

// A name that is no path is started from PATH, and not where an entry of PATH finds it below the run's directory.
// Must-not 34
func TestMergeRecordRunPlace(t *testing.T) {
	basetest.Beside(t)
	f := newMergeRecordFx(t, "")
	dir := f.shards(f.manifest())
	f.script("echo", ": > ran\necho 9 failed\n")
	for _, path := range []string{"", ":/bin", ".:/bin", "/nowhere::/bin", "../dev:/bin"} {
		f.c.SetEnv("PATH", path)
		f.refused("PATH "+path, 1, "the run exited 127 ", MergeRecordRun, dir, "--", "echo", "3 passed")
	}
	if _, err := os.Stat(f.tree + "/ran"); err == nil {
		t.Error("the command was run")
	}
	for _, path := range []string{"/bin", "/bin:", "none:/bin:."} {
		f.c.SetEnv("PATH", path)
		if res, out := f.run(MergeRecordRun, dir, "--", "echo", "3 passed"); res.Exit != 0 || res.Values["summary"] != "3 passed" {
			t.Errorf("PATH %s: %+v %q", path, res, out)
		}
	}
}

// Each line of the output ends at its first zero byte, in every shape a summary has. Must-not 34
func TestMergeRecordRunZeroByte(t *testing.T) {
	basetest.Beside(t)
	for output, want := range map[string]string{
		"\x003 passed\n": "", "3\x00 passed\n": "", "3 pas\x00sed\n": "", "3 passed\x00\n": "3 passed", "3 passed\x00 9 failed\n": "3 passed",
		"1 passed\n\x003 failed\n":                  "1 passed",
		"\x00=== 3 passed in 1.2s ===\n":            "",
		"=== 3 passed\x00 in 1.2s ===\n":            "3 passed",
		"=== 3 passed in 1.2s\x00 ===\n":            "3 passed in 1.2s",
		"\x1b[3\x002m3 passed\n":                    "",
		"3 passed \x1b[3\x002m9 failed\n":           "3 passed \x1b[3",
		"\x00Test Files 1 passed\nTests 2 passed\n": "Tests 2 passed",
		"Test Files 1\x00 passed\nTests 2 passed\n": "Test Files 1; Tests 2 passed",
		"Test Files 1 passed\n\x00Tests 2 passed\n": "Test Files 1 passed",
		"Test Files 1 passed\nTests 2\x00 passed\n": "Test Files 1 passed; Tests 2",
	} {
		if got, ok := mergeRecordRunSummary([]byte(output)); got != want || ok != (want != "") {
			t.Errorf("%q: %q %v, want %q", output, got, ok, want)
		}
	}
	f := newMergeRecordFx(t, "")
	dir := f.shards(f.manifest())
	f.script("pytest", "printf '4 passed\\000 x\\n'\n")
	res, out := f.run(MergeRecordRun, dir, "--", "./pytest")
	if b, _ := os.ReadFile(res.Values["capture"]); res.Exit != 0 || res.Values["summary"] != "4 passed" || string(b) != "4 passed\x00 x\n" || strings.Contains(f.text(), "\x00") {
		t.Errorf("%+v %q, capture %q, record %q", res, out, b, f.text())
	}
	f.script("pytest", "printf '4\\000 passed\\n'\n")
	f.refused("a count cut by a zero byte", 1, "carries no summary line", MergeRecordRun, dir, "--", "./pytest")
}

// A zero byte in a manifest's value names no worktree and no commit. Must-not 32, 34
func TestMergeRecordManifestZeroByte(t *testing.T) {
	basetest.Beside(t)
	f := newMergeRecordFx(t, "")
	dir := f.shards(f.manifest())
	f.script("pytest", "echo ran >> ran\necho 1 passed\n")
	good := f.manifest()
	for _, k := range []string{"worktree\t" + f.tree, "sha\t" + f.sha} {
		mergeRecordPut(t, record.PartDiffManifestPath(dir), strings.Replace(good, k+"\n", k+"\x00\n", 1))
		f.refused("run, "+k, 1, "", MergeRecordRun, dir, "--", "./pytest")
		f.refused("partition, "+k, 1, "", MergeRecordPartition, dir)
	}
	if _, err := os.Stat(f.tree + "/ran"); err == nil {
		t.Error("a refused command was run")
	}
}

// A stories directory that is a link leading nowhere is an error of the write, and is not made.
func TestMergeRecordStoriesNowhere(t *testing.T) {
	basetest.Beside(t)
	f := newMergeRecordFx(t, "")
	stories := filepath.Join(f.w.Root, ".git", "ai-dlc", "stories")
	if err := os.Mkdir(filepath.Dir(stories), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("nowhere", stories); err != nil {
		t.Fatal(err)
	}
	f.refused("dispatch", 2, "", MergeRecordDispatch, "s1-1-1", "HEAD")
	if _, err := os.Stat(stories); err == nil {
		t.Error("the directory the link names was made")
	}
}
