package checks

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

func conservePut(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// conserveFx is a project whose last gate committed a snapshot of n records, with the snapshot on disk as the
// test leaves it.
type conserveFx struct {
	t    *testing.T
	w    base.World
	c    *basetest.Control
	sha  string
	recs []string
}

func (f *conserveFx) git(args ...string) string {
	f.t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@localhost", "-c", "core.autocrlf=false"}, args...)...)
	cmd.Dir, cmd.Env = f.w.Root, basetest.CleanEnv()
	if refusal := basetest.MakeRefusal(cmd.Args); refusal != "" {
		f.t.Fatal(refusal)
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		f.t.Fatalf("git %v: %v: %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func (f *conserveFx) path(rel string) string { return filepath.Join(f.w.Root, rel) }

func (f *conserveFx) metrics(shas ...string) {
	var b strings.Builder
	for _, s := range shas {
		fmt.Fprintf(&b, `{"v":1,"sprint":3,"gate":"planning","sha":"%s","check":"1"}`+"\n", s)
	}
	conservePut(f.t, record.GatelogMetricsPath(f.w), b.String())
}

func (f *conserveFx) snap(recs []string) {
	conservePut(f.t, record.SnapshotPath(f.w), "# Snapshot\n"+strings.Join(recs, "\n")+"\n")
}

// files are tracked, but in no commit yet, and empty.
func conserveWorld(t *testing.T, n int, files ...string) *conserveFx {
	t.Helper()
	w, c := basetest.World(t)
	f := &conserveFx{t: t, w: w, c: c}
	for i := 0; i < n; i++ {
		f.recs = append(f.recs, fmt.Sprintf("- record %03d of the closed work", i))
	}
	f.snap(f.recs)
	conservePut(t, record.SnapshotHistoryPath(w), "# History\n")
	f.git("add", "-A")
	f.git("commit", "-qm", "gate")
	for _, rel := range files {
		conservePut(t, f.path(rel), "")
	}
	if len(files) > 0 {
		f.git("add", "-A")
	}
	f.sha = testTip(f.t, f.w.Root, "")
	f.metrics(f.sha)
	return f
}

func (f *conserveFx) want(label string, exit int, says string, args ...string) base.Result {
	f.t.Helper()
	before := len(f.c.Stdout() + f.c.Stderr())
	got := Conserve(f.w, args)
	if text := f.c.Stdout() + "\x01" + f.c.Stderr(); got.Exit != exit || !strings.Contains(text, says) {
		f.t.Errorf("%s: exit %d, want %d; no %q after byte %d of\n%s", label, got.Exit, exit, says, before, text)
	}
	return got
}

func TestConserveFloor(t *testing.T) {
	basetest.Beside(t)
	f := conserveWorld(t, 60)
	f.snap(f.recs[39:])
	got := f.want("39 gone", 0, "39 below the floor of 40")
	if got.Values["lines_destroyed"] != "39" || got.Values["lines_removed"] != "39" || got.Values["base_sha"] != f.sha {
		t.Errorf("values %v", got.Values)
	}
	f.snap(f.recs[40:])
	if got := f.want("40 gone", 1, "FAIL: 40 line(s) removed"); got.Values["lines_destroyed"] != "40" {
		t.Errorf("values %v", got.Values)
	}
	if !strings.Contains(f.c.Stderr(), "... and 28 more.") {
		t.Errorf("no count of the rest: %s", f.c.Stderr())
	}
	f.c.SetEnv("AI_DLC_SNAPSHOT_CONSERVATION_FLOOR", "41")
	f.want("floor 41", 0, "40 below the floor of 41")
	f.c.SetEnv("AI_DLC_SNAPSHOT_CONSERVATION_FLOOR", "4x")
	f.want("floor no number", 2, "whole number")
}

// The rows share one project and one gate commit. Each changes files on disk only, and what it changed is put back
// after it.
func TestConserveKept(t *testing.T) {
	basetest.Beside(t)
	tracked := []string{"dir.md", "notes.txt", "gone.md", "d.md", "shut.md", "pipe.md"}
	f := conserveWorld(t, 60, tracked...)
	for _, r := range []struct {
		label string
		exit  int
		do    func(t *testing.T)
	}{
		{"moved to the history", 0, func(t *testing.T) {
			conservePut(t, record.SnapshotHistoryPath(f.w), strings.Join(f.recs[:50], "\n")) // no last line end
		}},
		{"moved, indented again, CRLF", 0, func(t *testing.T) {
			conservePut(t, record.SnapshotHistoryPath(f.w), "\t  "+strings.Join(f.recs[:50], "  \r\n \t")+"\r\n")
		}},
		{"moved inside the snapshot", 0, func(t *testing.T) {
			var back []string
			for i := range f.recs {
				back = append(back, f.recs[len(f.recs)-1-i])
			}
			f.snap(back)
		}},
		{"a tracked link to a directory", 0, func(t *testing.T) {
			os.Remove(f.path("dir.md"))
			if err := os.Symlink(record.OutputName, f.path("dir.md")); err != nil {
				t.Fatal(err)
			}
			conservePut(t, record.SnapshotHistoryPath(f.w), strings.Join(f.recs[:50], "\n"))
		}},
		{"no tracked markdown holds a line", 2, func(t *testing.T) {
			conservePut(t, record.SnapshotPath(f.w), "")
			conservePut(t, record.SnapshotHistoryPath(f.w), "")
		}},
		{"moved behind a no-break space", 1, func(t *testing.T) {
			conservePut(t, record.SnapshotHistoryPath(f.w), "\u00a0"+strings.Join(f.recs[:50], "\n\u00a0")+"\n")
		}},
		{"moved to a file git does not track", 1, func(t *testing.T) {
			conservePut(t, f.path("notes.md"), strings.Join(f.recs[:50], "\n"))
		}},
		{"moved to a tracked file that is no markdown", 1, func(t *testing.T) {
			conservePut(t, f.path("notes.txt"), strings.Join(f.recs[:50], "\n"))
		}},
		{"one letter changed", 1, func(t *testing.T) {
			conservePut(t, record.SnapshotHistoryPath(f.w), strings.ToUpper(strings.Join(f.recs[:50], "\n")))
		}},
		{"a tracked file gone from disk", 0, func(t *testing.T) {
			conservePut(t, record.SnapshotHistoryPath(f.w), strings.Join(f.recs[:50], "\n"))
			os.Remove(f.path("gone.md"))
		}},
		{"a tracked file that is a directory now", 0, func(t *testing.T) {
			os.Remove(f.path("d.md"))
			os.Mkdir(f.path("d.md"), 0o755)
			conservePut(t, record.SnapshotHistoryPath(f.w), strings.Join(f.recs[:50], "\n"))
		}},
		{"a tracked file that cannot be read", 2, func(t *testing.T) {
			os.Chmod(f.path("shut.md"), 0)
			conservePut(t, record.SnapshotHistoryPath(f.w), strings.Join(f.recs[:50], "\n"))
		}},
		{"a tracked file that is a pipe now", 2, func(t *testing.T) {
			os.Remove(f.path("pipe.md"))
			if err := exec.Command("mkfifo", f.path("pipe.md")).Run(); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		t.Run(r.label, func(t *testing.T) {
			f.t = t
			f.snap(f.recs[50:])
			r.do(t)
			f.want(r.label, r.exit, "")
		})
		f.t = t
		conservePut(t, record.SnapshotHistoryPath(f.w), "# History\n")
		for _, rel := range append([]string{"notes.md"}, tracked...) {
			if err := os.RemoveAll(f.path(rel)); err != nil {
				t.Fatal(err)
			}
			if rel != "notes.md" {
				conservePut(t, f.path(rel), "")
			}
		}
	}
}

// Lines are compared as bytes: a NUL, a byte that is no UTF-8, and a line that looks like a diff header are
// lines like any other, whatever the repository's diff settings.
func TestConserveBytes(t *testing.T) {
	basetest.Beside(t)
	f := conserveWorld(t, 1)
	odd := []string{"NUL \x00 in the middle, one", "NUL \x00 in the middle, two", "\xff\xfe no UTF-8 in this one", "\xff\xfd no UTF-8 in this one", "-- a/looks like a header line", "@@ -1,2 +3,4 @@ like a hunk header"}
	f.snap(odd)
	conservePut(t, f.path(".gitattributes"), "*.md diff=blank\n")
	f.git("add", "-A")
	f.git("commit", "-qm", "gate 2")
	f.metrics(testTip(f.t, f.w.Root, ""))
	f.git("config", "--local", "diff.blank.textconv", "true")
	f.git("config", "--local", "color.diff", "always")
	f.c.SetEnv("AI_DLC_SNAPSHOT_CONSERVATION_FLOOR", "6")
	f.snap(nil)
	if got := f.want("all six gone", 1, "FAIL: 6 line(s)"); got.Values["lines_removed"] != "6" {
		t.Errorf("values %v", got.Values)
	}
	conservePut(t, record.SnapshotHistoryPath(f.w), odd[0]+"\n"+odd[2]+"\n")
	f.want("each kept line counts for itself alone", 0, "4 below the floor of 6")
}

func TestConserveLineLength(t *testing.T) {
	f := func(min int64, l string) bool { return len(conserveLines([]byte("  "+l+"\t\r\n"), min)) == 1 }
	nineteen := strings.Repeat("x", 19)
	if f(record.SnapshotConservationMinBytes, nineteen) || !f(record.SnapshotConservationMinBytes, nineteen+"x") {
		t.Error("the length is not taken from 20 bytes up")
	}
	if !f(record.SnapshotConservationMinBytes, strings.Repeat("é", 10)) {
		t.Error("the length is not counted in bytes")
	}
	if f(21, nineteen+"x") {
		t.Error("the setting does not move the length")
	}
}

func TestConserveBase(t *testing.T) {
	basetest.Beside(t)
	f := conserveWorld(t, 60)
	f.snap(f.recs[50:])
	f.git("commit", "-qam", "gate 2")
	second := testTip(f.t, f.w.Root, "")
	orphan := f.git("commit-tree", "-m", "elsewhere", "HEAD^{tree}")
	absent := strings.Repeat("ab", 20)

	f.metrics(f.sha, second, orphan, absent)
	f.want("the newest gate commit in HEAD's history", 0, "nothing substantive left")
	f.metrics(second, f.sha, second)
	f.want("a commit named twice counts at its newest place", 0, "nothing substantive left")
	f.metrics(second, f.sha)
	f.want("an older commit named last", 1, "FAIL: 50 line(s)")
	f.metrics(second[:7], f.sha[:7])
	f.want("short names", 1, "FAIL: 50 line(s)")

	whole := `{"sha":"` + second + `"}` + "\n"
	conservePut(t, record.GatelogMetricsPath(f.w), whole+`{"sha":"`+f.sha+`","gate":`+"\n")
	f.want("a line cut short still names its commit", 1, "FAIL: 50 line(s)")

	for _, row := range []string{
		`{"sha":"` + second + `","evidence":{"sha":"` + f.sha + `"}}`,
		`{"sha":"` + f.sha + `","SHA":"` + second + `"}`,
		`{"sha":"` + f.sha + `"}` + "\n" + `{"Sha":"` + second + `"}`,
		`{"sha":"` + f.sha + `"}` + "\n" + `{"sh\u0061":"` + second + `"}`,
	} {
		conservePut(t, record.GatelogMetricsPath(f.w), row+"\n")
		f.want("the last commit written under the plain name: "+row, 1, "FAIL: 50 line(s)")
	}

	skip := func(label string, args ...string) {
		t.Helper()
		if got := f.want(label, 0, "EXAMINED NOTHING", args...); got.Status != "SKIP" || got.Reason != "empty" || got.Values != nil {
			t.Errorf("%s: %+v", label, got)
		}
	}
	f.metrics(orphan, absent)
	skip("no gate commit in HEAD's history")
	conservePut(t, record.GatelogMetricsPath(f.w), `{"sha":"unknown"}`+"\n")
	f.want("metrics that name no commit", 2, "names no commit")
	os.Remove(record.GatelogMetricsPath(f.w))
	skip("no gate metrics")
	f.metrics(f.sha)
	skip("a snapshot that is not there", "--snapshot", "elsewhere.md")
	os.Remove(record.SnapshotPath(f.w))
	skip("no snapshot")
	os.Mkdir(record.SnapshotPath(f.w), 0o755)
	f.want("a directory in the snapshot's place", 2, "not a plain file")
}

// The other place an output directory may be is read too, the snapshot and the metrics each by itself.
func TestConserveUnderDocs(t *testing.T) {
	basetest.Beside(t)
	f := conserveWorld(t, 60)
	if err := os.MkdirAll(f.path("docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	f.git("mv", record.OutputName, "docs/"+record.OutputName)
	f.git("commit", "-qm", "move")
	os.RemoveAll(record.OutputDir(f.w))
	under := "docs/" + record.OutputName + "/"
	conservePut(t, f.path(under+record.GatelogMetricsRel), `{"sha":"`+testTip(f.t, f.w.Root, "")+`"}`+"\n")
	conservePut(t, f.path(under+record.SnapshotName), "# Snapshot\n")
	f.want("under docs", 1, "FAIL: 60 line(s)")
}

func TestConserveArguments(t *testing.T) {
	basetest.Beside(t)
	f := conserveWorld(t, 1)
	conservePut(t, f.path("c.md"), "x\n")
	for _, args := range [][]string{{"--quiet"}, {"--snapshot"}, {"--snapshot", ""}, {"--candidate", "c.md"}, {"--extra", "c.md"},
		{"--snapshot", "a", "--snapshot", "b"}, {"--root", "."}, {"--floor", "1"}} {
		f.want(strings.Join(args, " "), 2, "usage:", args...)
	}
	outside := t.TempDir() + "/s.md"
	conservePut(t, outside, "x\n")
	rel, err := filepath.Rel(f.w.Root, outside)
	if err != nil {
		t.Fatal(err)
	}
	f.want("a snapshot outside the project", 2, "outside the project", "--snapshot", rel)
}

// Git's own variables, as a git hook exports them, do not turn the rule to another repository.
func TestConserveIgnoresGitVariables(t *testing.T) {
	basetest.Beside(t)
	f := conserveWorld(t, 60)
	f.snap(f.recs[50:])
	run := f.w.Run
	f.w.Run = func(c base.Cmd) base.Out {
		c.Env = append(c.Env, "GIT_OPTIONAL_LOCKS=0")
		for _, n := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_COMMON_DIR"} {
			found := false
			for _, u := range c.Unset {
				found = found || u == n
			}
			if !found && !slices.Contains(c.Argv, "--absolute-git-dir") { // base.OwnGitDir asks what GIT_DIR names
				t.Errorf("%v starts with %s from its caller", c.Argv, n)
			}
		}
		return run(c)
	}
	f.want("real run", 1, "FAIL: 50 line(s)")

	for _, sub := range []string{"rev-parse", "cat-file", "merge-base", "ls-tree", "diff", "ls-files"} {
		f.w.Run = func(c base.Cmd) base.Out {
			for _, a := range c.Argv {
				if a == sub {
					return base.Out{Exit: 128}
				}
			}
			return run(c)
		}
		f.want("git "+sub+" fails", 2, "nothing was judged")
	}
	f.w.Run = func(c base.Cmd) base.Out {
		o := run(c)
		if c.Argv[len(c.Argv)-1] == "--batch-check" {
			o.Stdout = nil
		}
		return o
	}
	f.want("git answers fewer questions than it was asked", 2, "which gate commits exist")
}

// writeCase is a write judged before it is made.
func (f *conserveFx) write(label string, exit int, says string, cand, extra []string) base.Result {
	f.t.Helper()
	conservePut(f.t, f.path("cand.tmp"), "# Snapshot\n"+strings.Join(cand, "\n")+"\n")
	conservePut(f.t, f.path("extra.tmp"), strings.Join(extra, "\n"))
	return f.want(label, exit, says, "--snapshot", record.OutputName+"/"+record.SnapshotName, "--candidate", "cand.tmp", "--extra", "extra.tmp")
}

func TestConserveWrite(t *testing.T) {
	basetest.Beside(t)
	f := conserveWorld(t, 100)
	f.write("39 removed", 0, "39 line(s) of the base missing", f.recs[39:], nil)
	f.write("40 removed", 1, "FAIL: this write leaves 40", f.recs[40:], nil)
	f.write("40 removed, one moved by the write", 0, "39 in the candidate, 0 in the working copy", f.recs[40:], f.recs[:1])
	f.write("all moved by the write", 0, "0 in the candidate", nil, f.recs)

	f.snap(f.recs[60:]) // already past the floor
	f.write("a write that removes nothing more", 0, "0 of them removed by this write", f.recs[60:], nil)
	f.write("one more removed", 1, "61", f.recs[61:], nil)
	f.write("one more removed and moved", 0, "60 in the candidate, 60 in the working copy", f.recs[61:], f.recs[60:61])
	f.write("lines given back", 0, "0 of them removed", f.recs[30:], nil)

	conservePut(t, f.path("shut.md"), "x\n")
	f.git("add", "shut.md")
	os.Chmod(f.path("shut.md"), 0)
	if os.Geteuid() != 0 {
		f.write("nothing newly removed asks no other file", 0, "0 of them removed", f.recs[60:], nil)
		f.write("one more removed asks every file", 2, "shut.md cannot be read", f.recs[61:], nil)
		f.snap(f.recs)
		f.write("below the floor asks no other file", 0, "39 line(s) of the base missing", f.recs[39:], nil)
	}

	f.want("no candidate file", 2, "cannot be read", "--candidate", "none.tmp", "--extra", "extra.tmp")
	f.want("no extra file", 2, "cannot be read", "--candidate", "cand.tmp", "--extra", "none.tmp")
}

// The snapshot on disk still holds what the write takes out, so it is no place a line survives in: not by its
// own name, and not through a tracked link to it.
func TestConserveWriteLeavesOutTheSnapshot(t *testing.T) {
	basetest.Beside(t)
	f := conserveWorld(t, 60)
	if err := os.Symlink(record.OutputName+"/"+record.SnapshotName, f.path("latest.md")); err != nil {
		t.Fatal(err)
	}
	f.git("add", "latest.md")
	f.write("through a link", 1, "FAIL: this write leaves 50", f.recs[50:], nil)
	conservePut(t, f.path("copy.md"), strings.Join(f.recs[:50], "\n"))
	f.git("add", "copy.md")
	f.write("a tracked copy keeps them", 0, "0 in the candidate", f.recs[50:], nil)
}

// A snapshot that has become a link is held to what stood in its own place, not to the history of the file it
// leads to.
func TestConserveSnapshotBecameALink(t *testing.T) {
	basetest.Beside(t)
	f := conserveWorld(t, 60)
	conservePut(t, f.path("other.txt"), "x\n")
	f.git("add", "-A")
	f.git("commit", "-qm", "gate 2")
	f.metrics(testTip(f.t, f.w.Root, ""))
	if err := os.Remove(record.SnapshotPath(f.w)); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../other.txt", record.SnapshotPath(f.w)); err != nil {
		t.Fatal(err)
	}
	f.want("sweep", 1, "FAIL: 60 line(s)")
	conservePut(t, f.path("other.txt"), strings.Join(f.recs, "\n")+"\n")
	conservePut(t, f.path("cand.tmp"), "y\n")
	f.want("write", 1, "FAIL: this write leaves 60", "--snapshot", record.OutputName+"/"+record.SnapshotName, "--candidate", "cand.tmp", "--extra", "cand.tmp")
}

func TestConserveWriteNotInBase(t *testing.T) {
	basetest.Beside(t)
	f := conserveWorld(t, 60)
	conservePut(t, f.path("new.md"), "x\n")
	conservePut(t, f.path("cand.tmp"), "y\n")
	if got := f.want("not in the base", 0, "not in the base commit", "--snapshot", "new.md", "--candidate", "cand.tmp", "--extra", "cand.tmp"); got.Reason != "empty" {
		t.Errorf("%+v", got)
	}
}

// The snapshot asked for by another name than the directory holds is judged as the same snapshot, whichever of
// the two names git tracks it by.
func TestConserveAskedByAnotherName(t *testing.T) {
	basetest.Beside(t)
	f := conserveWorld(t, 60)
	stored := record.OutputName + "/" + record.SnapshotName
	other := record.OutputName + "/" + strings.ToUpper(record.SnapshotName)
	if same, err := f.w.FS.SameFile(f.path(stored), f.path(other)); err != nil || !same {
		t.Skip("on this disk a name opens by its stored name alone")
	}
	f.snap(f.recs[50:])
	f.want("another name", 1, "FAIL: 50 line(s)", "--snapshot", other)
	conservePut(t, f.path("cand.tmp"), "x\n")
	f.snap(f.recs)
	f.want("another name, a write", 1, "FAIL: this write leaves 60", "--snapshot", other, "--candidate", "cand.tmp", "--extra", "cand.tmp")

	if err := os.Rename(f.path(stored), f.path(other)); err != nil { // git still tracks the first name
		t.Fatal(err)
	}
	f.want("renamed on disk, asked by git's name", 1, "FAIL: this write leaves 60", "--snapshot", stored, "--candidate", "cand.tmp", "--extra", "cand.tmp")
}

// The snapshot's writer, real, reaches this rule while it holds the snapshot's lock.
func TestConserveFromTheWriter(t *testing.T) {
	f := conserveWorld(t, 60)
	basetest.Stub(t, "check artifact-budget", func(w base.World, args []string) base.Result {
		return base.Result{Values: map[string]string{"tokens": "1", "budget": "100000", "ceiling": "200000", "bytes_per_token": "4"}}
	})
	var held []bool
	basetest.Stub(t, ConserveVerb, func(w base.World, args []string) base.Result {
		_, err := w.FS.Stat(record.SnapshotLock(w).Dir)
		held = append(held, err == nil)
		return Conserve(w, args)
	})
	section := record.SnapshotSections()[0]
	body := func(n int) string { return "## " + section + "\n" + strings.Join(f.recs[:n], "\n") + "\n" }
	conservePut(t, record.SnapshotPath(f.w), body(60))
	f.git("commit", "-qam", "gate 2")
	f.metrics(testTip(f.t, f.w.Root, ""))
	f.c.SetEnv("AI_DLC_SNAPSHOT_CONSERVATION_FLOOR", "2")

	update := func(rec int, exit int) {
		t.Helper()
		got := record.SnapshotUpdate(f.w, []string{"--line-delete", section, f.recs[rec]})
		if got.Exit != exit {
			t.Errorf("deleting record %d: exit %d, want %d\n%s%s", rec, got.Exit, exit, f.c.Stdout(), f.c.Stderr())
		}
	}
	update(5, 0)
	before, _ := os.ReadFile(record.SnapshotPath(f.w))
	update(6, 1)
	if after, _ := os.ReadFile(record.SnapshotPath(f.w)); string(after) != string(before) || strings.Contains(string(before), f.recs[5]) {
		t.Error("the first deletion was not written, or the refused one was")
	}
	if len(held) != 2 || !held[0] || !held[1] {
		t.Errorf("the rule ran with the lock held: %v", held)
	}
}
