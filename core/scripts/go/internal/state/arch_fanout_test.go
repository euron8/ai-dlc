package state

import (
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
	"ai-dlc/internal/round"
)

func TestArchPrenonceScan(t *testing.T) {
	basetest.Beside(t)
	text := "## S3 one\n**Status:** A\n## S30 other\n## none\n**Status:** A\n## two S3\n### sub\n**Status:** A\n**Status:** B\n## (S3)\n ** Status:** A\n## S30 S3x\n**Status:** A\n"
	n, bad := archPrenonceScan(text, "3")
	if n != 4 || !reflect.DeepEqual(bad, []string{"  line 6, 2 **Status:** line(s): ## two S3", "  line 10, 0 **Status:** line(s): ## (S3)"}) {
		t.Errorf("%d %q", n, bad)
	}
}

func TestArchPrenonce(t *testing.T) {
	basetest.Beside(t)
	k := retroNew(t)
	k.rules()
	args := []string{"--sprint", "3"}
	if r, out := k.run(ArchPrenonce, args...); r.Exit != 0 || r.Status != "SKIP" || r.Reason != "empty" || !strings.Contains(out, "E1 NOT-APPLICABLE: no ") || !strings.Contains(out, "E2 NOT-APPLICABLE: no ") || !strings.Contains(out, "E3 NOT-APPLICABLE: empty") {
		t.Errorf("nothing to judge: %+v\n%s", r, out)
	}
	pending := "docs/escalations/pending" + ".md"
	k.put(pending, "## [2026-01-02T03:04Z] S30\n**Status:** HARD_BLOCK\n")
	k.want("no entry of the sprint", 0, "passed", ArchPrenonce, args, "E1 NOT-APPLICABLE: examined 0 entries carrying S3\n", "E2 PASS: ")
	k.put(pending, "## [2026-01-02T03:04Z] S3\n**Status:** HARD_BLOCK\n")
	k.want("one entry", 0, "passed", ArchPrenonce, args, "E1 PASS: examined 1 S3 entries", "E2 PASS: ")
	k.put(pending, "## [2026-01-02T03:04Z] S3\n")
	k.want("no Status", 1, "failed", ArchPrenonce, args, "E1 FAIL: 1 of 1 S3 entries", "  line 1, 0 **Status:**", "E2 FAIL: ", "a dated entry with no status field: ")
	k.put(pending, "## [2026-01-02T03:04Z] S3\n**Status:** HARD_BLOCK\n\xff\n")
	k.want("no text", 2, "", ArchPrenonce, args, "E2 PENDING: it could not be evaluated", "a rule refused its input")
	k.put(pending, "## [2026-01-02T03:04Z] S3\ta\n**Status:** HARD_BLOCK\n")
	k.want("a heading with a tab", 2, "", ArchPrenonce, args, "E1 PASS: ", "E2 PENDING: ")
	k.put(pending, "## [2026-01-02T03:04Z] S3\n\xff\n")
	k.want("no text, and a failed arm", 1, "failed", ArchPrenonce, args, "E1 FAIL: 1 of 1", "E2 PENDING: ")
	k.put(pending, "## [2026-01-02T03:04Z] S3\n")
	k.want("another file", 0, "none", ArchPrenonce, append(args, "--pending", "none"), "E1 NOT-APPLICABLE: no ")

	k.put(pending, "## [2026-01-02T03:04Z] S3\n**Status:** HARD_BLOCK\n\xff\n")
	if err := os.Rename(k.w.Root+"/core/skills/ai-dlc/escalations"+".md", k.w.Root+"/away"); err != nil {
		t.Fatal(err)
	}
	k.want("no status set", 0, "passed", ArchPrenonce, args, "E1 PASS: ", "E2 PENDING: the project has no escalation rules file")
	env := k.w.Env
	k.w.Env = func(name string) string {
		if name == "AI_DLC_ESCALATIONS_MD" {
			return "/elsewhere"
		}
		return env(name)
	}
	k.want("a status set named elsewhere", 2, "", ArchPrenonce, args, "E1 PASS: ", "E2 PENDING: it could not be evaluated")
	k.w.Env = env
	if err := os.Rename(k.w.Root+"/away", k.w.Root+"/core/skills/ai-dlc/escalations"+".md"); err != nil {
		t.Fatal(err)
	}

	if err := os.Remove(k.w.Root + "/" + pending); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(k.w.Root+"/"+pending, 0o755); err != nil {
		t.Fatal(err)
	}
	k.want("a directory in its place", 0, "none", ArchPrenonce, args, "E1 PENDING: ", "E2 PENDING: ")

	rules := "core/skills/ai-dlc/escalations" + ".md"
	set := k.get(rules)
	k.put(rules, set+"\x7f\n")
	if err := os.Remove(k.w.Root + "/" + pending); err != nil {
		t.Fatal(err)
	}
	k.put(pending, "## [2026-01-02T03:04Z] S3\n**Status:** ODD\n")
	k.want("a status set with a control byte", 2, "", ArchPrenonce, args, "E1 PASS: ", "E2 PENDING: it could not be evaluated")
	k.put(rules, set)
	if err := os.Chmod(k.w.Root+"/"+rules, 0); err != nil {
		t.Fatal(err)
	}
	k.want("a status set that cannot be opened", 0, "passed", ArchPrenonce, args, "E1 PASS: ", "E2 PENDING: ")
	if err := os.Chmod(k.w.Root+"/"+rules, 0o644); err != nil {
		t.Fatal(err)
	}

	// The status set is the project's own, also for a tree that has none; the snapshot is the other tree's.
	other := t.TempDir()
	if err := os.MkdirAll(other+"/docs/escalations", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(other+"/"+pending, []byte("## [2026-01-02T03:04Z] S3\n**Status:** ODD\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	k.want("another root", 1, "failed", ArchPrenonce, append(args, "--root", other), "E1 PASS: examined 1 S3 entries", "E2 FAIL: ", "'ODD' is outside the status set", "E3 PENDING: there is no git repository")
	k.want("a root that is not there", 2, "", ArchPrenonce, append(args, "--root", "none"), "not a directory")
	k.want("no sprint", 2, "", ArchPrenonce, nil)
}

// What the last arm says of the snapshot: the counts its rule gives, and only those.
func TestArchPrenonceSnapshot(t *testing.T) {
	basetest.Beside(t)
	k := retroNewToChange(t, basetest.BetweenRuns)
	k.schema("pipeline-state-paths.json")
	text := "# Snapshot\n"
	for i := range 60 {
		text += "- record " + strconv.Itoa(100+i) + " of the closed work\n"
	}
	metrics, ok := strings.CutPrefix(record.GatelogMetricsPath(k.w), k.w.Root+"/")
	if !ok {
		t.Fatal("no metrics path")
	}
	k.put(retroStateRel(record.SnapshotName), text)
	k.put(metrics, `{"v":1,"sprint":3,"gate":"planning","sha":"`+k.commit("base")+`","check":"1"}`+"\n")
	args := []string{"--sprint", "3"}
	k.want("nothing left", 0, "passed", ArchPrenonce, args, "E3 PASS: lines_removed 0")
	k.put(retroStateRel(record.SnapshotName), "# Snapshot\n")
	k.want("lines lost", 1, "failed", ArchPrenonce, args, "E3 FAIL: ", "FAIL: 60 line(s) removed")
	k.put("notes.md", "a line\n")
	k.commit("notes")
	if err := os.Chmod(k.w.Root+"/notes.md", 0); err != nil {
		t.Fatal(err)
	}
	k.want("lines lost beside a file that cannot be read", 2, "", ArchPrenonce, args, "E3 PENDING: it could not be evaluated", "a rule refused its input")
	k.put(metrics, "{\"v\":1}\n")
	k.want("no commit in the metrics", 0, "none", ArchPrenonce, args, "E3 PENDING: the gate metrics name no commit")
	for _, name := range []string{metrics, retroStateRel(record.SnapshotName)} {
		if err := os.Chmod(k.w.Root+"/"+name, 0); err != nil {
			t.Fatal(err)
		}
		k.want("not to be opened: "+name, 0, "none", ArchPrenonce, args, "E3 PENDING: ")
		if err := os.Chmod(k.w.Root+"/"+name, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Remove(k.w.Root + "/" + metrics); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(k.w.Root+"/"+metrics, 0o755); err != nil {
		t.Fatal(err)
	}
	k.want("a directory in place of the metrics", 2, "", ArchPrenonce, args, "E3 PENDING: ", "gate-metrics.jsonl", "remove the directory that stands in its place")
	if err := os.Remove(k.w.Root + "/" + metrics); err != nil {
		t.Fatal(err)
	}
	k.put(metrics, `{"sha":"0123456789"}`+"\n")
	k.git("update-ref", "-d", "HEAD")
	k.want("no commit yet", 0, "none", ArchPrenonce, args, "E3 PENDING: the repository has no commit yet")
}

func TestArchShifts(t *testing.T) {
	basetest.Beside(t)
	diff := "diff --git a/a.md b/a.md\n--- a/a.md\n+++ b/a.md\n@@ -9 +9 @@\n-x\n+y\n@@ -20,0 +21,2 @@\n+++ b/fake.md\n+@@ -1,0 +1 @@\n@@ -30,2 +32 @@ f\n-a\n-b\n+c\n\\ No newline at end of file\n" +
		"diff --git a/b c.md b/b c.md\n--- a/b c.md\t\n+++ b/b c.md\t\n@@ -3 +2,0 @@\n-x\n" +
		"diff --git a/d.md b/d.md\n--- a/d.md\n+++ /dev/null\n@@ -1,2 +0,0 @@\n-x\n-y\n" +
		"diff --git \"a/\\303\\251\\t.md\" \"b/\\303\\251\\t.md\"\n--- \"a/\\303\\251\\t.md\"\n+++ \"b/\\303\\251\\t.md\"\n@@ -5,0 +6 @@\n+x\n" +
		"diff --git a/e.bin b/e.bin\n--- a/e.bin\n+++ b/e.bin\n@@ -1,0 +1 @@\n+x\n"
	got, err := archShifts(diff)
	if want := map[string]int{"a.md": 20, "b c.md": 3, "\u00e9\t.md": 5}; err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("%v %v", got, err)
	}
	for _, bad := range []string{"+++ b/a.md\n@@ -1 +1,2 @@\n-x\n", "@@ -1 +1 @@\n-x\n+y\n", "+++ c/a.md\n", "+++ \"b/\\9\"\n", "+++ b/a.md\n@@ -x @@\n"} {
		if got, err := archShifts(bad); err == nil {
			t.Errorf("%q: %v", bad, got)
		}
	}
}

func TestArchCorpus(t *testing.T) {
	basetest.Beside(t)
	const st = "state"
	files := []string{"docs/a" + ".md", "docs/a" + ".md", "docs/a.bin", "src/a.md", st + "/top.md", st + "/deep/a.md", st + "/planning-artifacts/s3/a.md", st + "/implementation-artifacts/s3/x/a.md",
		st + "/planning-artifacts/s30/a.md", "docs/reviews/a" + ".md", "docs/archive-1/a" + ".md", "docs/s2/a" + ".md", "docs/s3/a" + ".md", "docs/sprint-3/a" + ".md", "docs/x-adversarial-p1" + ".md", "docs/verdict-1" + ".md", "docs/a.pre.md",
		"docs/x-history" + ".md", "docs/history" + ".md", "docs/README"}
	got, own := archCorpus(files, st, "s3", false)
	if want := []string{"docs/a" + ".md", st + "/top.md", st + "/planning-artifacts/s3/a.md", st + "/implementation-artifacts/s3/x/a.md", "docs/s3/a" + ".md", "docs/history" + ".md"}; own != 2 || !reflect.DeepEqual(got, want) {
		t.Errorf("%d %q", own, got)
	}
	if got, own = archCorpus(files, st, "s3", true); own != 2 || len(got) != 14 {
		t.Errorf("%d %q", own, got)
	}
	if got, own = archCorpus(files, st, "", false); own != 0 || len(got) != 3 {
		t.Errorf("%d %q", own, got)
	}
}

func TestArchWorklist(t *testing.T) {
	basetest.Beside(t)
	shifts := map[string]int{"docs/a" + ".md": 5, "x/docs/a" + ".md": 9, "b.md": 1}
	got := archWorklist(append(archMoved("z", 2, []round.JoinCite{{Path: "docs/a" + ".md", Line: 9}, {Path: "a.md", Line: 5}, {Path: "a.md", Line: 5}, {Path: "ocs/a" + ".md", Line: 7}, {Path: "a.md", Line: 4}}, shifts), archMoved("y", 1, []round.JoinCite{{Path: "b.md", Line: 1}}, shifts)...))
	if want := []archStale{{"y", 1, "b.md", 1, 1}, {"z", 2, "docs/a" + ".md", 5, 5}, {"z", 2, "docs/a" + ".md", 9, 5}, {"z", 2, "x/docs/a" + ".md", 9, 9}}; !reflect.DeepEqual(got, want) {
		t.Errorf("%v", got)
	}
}

func TestArchFanout(t *testing.T) {
	basetest.Beside(t)
	k := retroNewToChange(t, basetest.BetweenRuns)
	k.schema("sprint-status.json")
	k.put("docs/a b.md", strings.Repeat("l\n", 20))
	k.put("docs/long"+".md", strings.Repeat("a line of the document\n", 1000))
	k.put("docs/cites"+".md", "x\n`a b.md:3` `long.md:900`\n`long.md:2`\n")
	k.put("docs/reviews/r"+".md", "`long.md:900`\n")
	base1 := k.commit("base")
	k.git("config", "diff.noprefix", "true")
	k.want("no sprint", 2, "scoping", ArchFanout, []string{"HEAD"}, "sprint:         UNDETECTED", "SCOPING FAILURE: no current sprint", "WORKLIST (0)")
	k.want("a sprint that is not here", 2, "scoping", ArchFanout, []string{"HEAD", "--sprint", "s4"}, "SCOPING FAILURE: sprint s4 was declared")
	k.put(retroStateRel(retroPlanning, "s3", "new.md"), "`docs/long"+".md:6`\n")
	k.put(retroStateRel(retroPlanning, "s12", "new.md"), "`docs/long"+".md:6`\n")
	k.want("nothing moved", 0, "listed", ArchFanout, []string{"HEAD", "--sprint", "s3"}, "shifting files: 0", "NOTE: the diff contains no line-shifting hunk")
	k.put("docs/long"+".md", strings.Repeat("a line of the document\n", 4)+"new\n"+strings.Repeat("a line of the document\n", 996)+strings.Repeat(strings.Repeat("y", 99)+"\n", 60000))
	out := k.want("the work tree", 0, "listed", ArchFanout, []string{base1}, "sprint:         s12", "of those, untracked (not yet git-added): 1\n", "WORKLIST (2)",
		"  docs/cites"+".md:2  ->  docs/long"+".md:900   (first shift 4)\n", retroStateRel(retroPlanning, "s12", "new.md")+":1  ->  docs/long"+".md:6")
	if strings.Contains(out, "reviews") || strings.Contains(out, "a b.md:") {
		t.Error(out)
	}
	k.want("the control run", 0, "listed", ArchFanout, []string{base1, "--no-frozen"}, "WORKLIST (3)", "docs/reviews/r"+".md:1", "[--no-frozen: this is the CONTROL run]")
	head := k.commit("moved")
	k.put("docs/a b.md", "one\n")
	k.want("two commits", 0, "listed", ArchFanout, []string{base1, head}, base1+".."+head, "shifting files: 3", "WORKLIST (2)")
	k.want("no such commit", 2, "", ArchFanout, []string{"nowhere"}, "does not lead to a commit")
	k.want("an option", 2, "", ArchFanout, []string{"--output=x"})
}

func TestArchFanoutUnread(t *testing.T) {
	basetest.Beside(t)
	k := retroNewToChange(t, basetest.OnlyThisTest)
	k.put("docs/a"+".md", "x\n")
	k.put(retroStateRel(retroPlanning, "s3", "new.md"), "x\n")
	k.commit("base")
	args := []string{"HEAD", "--sprint", "s3"}
	if err := k.w.FS.Remove(k.w.Root + "/docs/a" + ".md"); err != nil {
		t.Fatal(err)
	}
	k.want("a file the index still holds", 0, "listed", ArchFanout, args, "not on disk:    1 file(s)")
	k.put("docs/b"+".md", "x\n") // untracked: git itself never opens it
	syncTestChmod(t, k.w, "docs/b"+".md", 0)
	k.want("a file that cannot be read", 2, "", ArchFanout, args)
	syncTestChmod(t, k.w, "docs/b"+".md", 0o644)
}

// Every number of a citation counts, and a citation without backticks is one.
func TestArchMovedMore(t *testing.T) {
	basetest.Beside(t)
	shifts := map[string]int{"docs/a" + ".md": 5}
	for text, want := range map[string]int{"docs/a" + ".md:2": 0, "docs/a" + ".md:9": 9, "`docs/a" + ".md:2-7`": 7, "`docs/a" + ".md:1,6,8`": 6} {
		got := archMoved("z", 1, round.JoinCites(text), shifts)
		if want == 0 && len(got) != 0 || want != 0 && (len(got) != 1 || got[0].cited != want) {
			t.Errorf("%s: %v", text, got)
		}
	}
	for name, want := range map[string]bool{"docs/x y.md": true, "a.js": true, "a.go": false, "x.tar.gz": false, "README": false, "a.": false, "a.b c": false, "a.md:3": false} {
		if archCitable(name) != want {
			t.Errorf("%q", name)
		}
	}
}

// The arm on the snapshot goes by the repository the verb found at its start. With none found, git is asked again.
func TestArchPrenonceAsksForTheRepositoryOnce(t *testing.T) {
	basetest.Beside(t)
	k := retroNew(t)
	k.rules()
	asked, run := 0, k.w.Run
	k.w.Run = func(c base.Cmd) base.Out {
		if len(c.Argv) == 3 && c.Argv[2] == "--git-dir" {
			asked++
		}
		return run(c)
	}
	k.want("a repository", 0, "none", ArchPrenonce, []string{"--sprint", "3"}, "E3 NOT-APPLICABLE: empty")
	if asked != 1 {
		t.Errorf("git was asked %d times", asked)
	}
	asked = 0
	k.want("no repository", 0, "none", ArchPrenonce, []string{"--sprint", "3", "--root", t.TempDir()}, "E3 PENDING: there is no git repository")
	if asked != 2 {
		t.Errorf("with none there, git was asked %d times", asked)
	}
}
