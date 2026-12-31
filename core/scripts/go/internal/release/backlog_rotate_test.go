package release

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

var (
	rotFiles = map[string]string{"VERSION": "1.5.0\n", "CHANGELOG" + backlogMD: "# Changes\n\n## [1.5.0]\n\n- x\n\n## [1.4.0] older\n"}
	rotSha   string // the commit of rotMade, once that is made
	rotMade  = basetest.Prepare(func(m *basetest.Making) (err error) {
		if err = layFiles(m.World.Root, rotFiles); err == nil {
			rotSha, err = gitRuns(m.World, []string{"add", "-A"},
				[]string{"-c", "user.name=t", "-c", "user.email=t@example.invalid", "commit", "-q", "-m", "base"}, []string{"rev-parse", "HEAD"})
		}
		return err
	})
)

// rotWorld is a test tree: a real git repository at version 1.5.0 with one commit, whose sha is returned. A test that changes it
// with git takes rotWorldToChange.
func rotWorld(t *testing.T) (base.World, *basetest.Control, string) {
	t.Helper()
	w, c, _ := rotMade.Copy(t)
	c.SetEnv("TMPDIR", t.TempDir())
	return w, c, rotSha
}

func rotWorldToChange(t *testing.T) (base.World, *basetest.Control, string) {
	t.Helper()
	w, c, _ := rotMade.CopyToChange(t, basetest.OtherChange("the test makes commits of its own, or moves the refs that its subject compares"))
	c.SetEnv("TMPDIR", t.TempDir())
	return w, c, rotSha
}

// layFiles writes files below root for a preparation, which is given no test.
func layFiles(root string, files map[string]string) error {
	for rel, text := range files {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			return err
		}
	}
	return nil
}

// gitRuns runs git in w once for each run, up to the first that fails, and gives what the last one printed.
func gitRuns(w base.World, runs ...[]string) (said string, err error) {
	for _, args := range runs {
		out := w.Run(base.Cmd{Argv: append([]string{"git"}, args...)})
		if out.Err != nil || out.Exit != 0 {
			return "", fmt.Errorf("git %q: exit %d, %v: %s", args, out.Exit, out.Err, out.Stderr)
		}
		said = strings.TrimSuffix(string(out.Stdout), "\n")
	}
	return said, nil
}

func git(t *testing.T, w base.World, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", w.Root}, args...)...)
	cmd.Dir = w.Root
	cmd.Env = basetest.CleanEnv()
	if refusal := basetest.MakeRefusal(cmd.Args); refusal != "" {
		t.Fatal(refusal)
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
	return string(out)
}

func put(t *testing.T, w base.World, rel, text string) {
	t.Helper()
	p := filepath.Join(w.Root, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func get(t *testing.T, w base.World, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(w.Root, rel))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

var (
	ledgerRel  = filepath.Join(backlogDocs, "backlog"+backlogMD)
	archiveRel = filepath.Join(backlogDocs, "backlog.archive"+backlogMD)
)

func entry(n, body string) string {
	return "## BL-" + n + " " + dash + " title " + n + "\n" + body + "\n"
}

const pre = "# Backlog\n\npreamble text\n\n"

func TestBacklogRotateMovesClosedEntries(t *testing.T) {
	w, c, sha := rotWorld(t)
	open := entry("1", "still open\nverify: manual\n")
	closedSha := entry("2", "done\nverify: sh test -f VERSION\n**LANDED (v1.4.0, verified "+sha[:9]+").** ok\n")
	section := "## Notes kept live\n\nprose\n\n"
	closedVer := entry("3", "done\nverify: has VERSION \"1.5\"\n**LANDED (v1.5.0).** ok\n")
	partial := entry("4", "half\nverify: manual\n**PARTIAL (v1.5.0).** half\n")
	ledger := pre + open + closedSha + section + closedVer + partial
	put(t, w, ledgerRel, ledger)

	r := BacklogRotate(w, []string{"report"})
	if r.Exit != 0 || r.Status != "" || r.Values["moved"] != "BL-2 BL-3" {
		t.Fatalf("report: %+v\n%s\n%s", r, c.Stdout(), c.Stderr())
	}
	if get(t, w, ledgerRel) != ledger {
		t.Fatal("a report changed the ledger")
	}
	if _, err := os.Stat(filepath.Join(w.Root, archiveRel)); err == nil {
		t.Fatal("a report wrote an archive")
	}

	r = BacklogRotate(w, []string{"apply"})
	if r.Exit != 0 || r.Values["moved"] != "BL-2 BL-3" || r.Values["outcome"] != "" {
		t.Fatalf("apply: %+v\n%s\n%s", r, c.Stdout(), c.Stderr())
	}
	if got, want := get(t, w, ledgerRel), pre+open+section+partial; got != want {
		t.Errorf("live file after the move:\n%q\nwant\n%q", got, want)
	}
	if got, want := get(t, w, archiveRel), backlogArchiveHead+closedSha+closedVer; got != want {
		t.Errorf("archive after the move:\n%q\nwant\n%q", got, want)
	}
	// A second run finds nothing closed.
	r = BacklogRotate(w, []string{"apply"})
	if r.Exit != 0 || r.Status != "SKIP" || r.Reason != "empty" {
		t.Errorf("second apply: %+v", r)
	}
}

func TestBacklogRotateArchiveJoin(t *testing.T) {
	w, _, _ := rotWorld(t)
	closed := entry("2", "verify: manual\n**LANDED (v1.5.0).**")
	put(t, w, ledgerRel, pre+entry("1", "verify: manual")+closed+"\n\n")
	put(t, w, archiveRel, "# old archive\n## BL-0 "+dash+" earlier") // no final newline
	if r := BacklogRotate(w, []string{"apply"}); r.Exit != 0 {
		t.Fatalf("apply: %+v", r)
	}
	if got, want := get(t, w, archiveRel), "# old archive\n## BL-0 "+dash+" earlier\n"+closed+"\n\n"; got != want {
		t.Errorf("archive:\n%q\nwant\n%q", got, want)
	}
	// The ledger ended in two empty lines and still does; the moved entry's own text went whole.
	if got, want := get(t, w, ledgerRel), pre+strings.TrimRight(entry("1", "verify: manual"), "\n")+"\n\n\n"; got != want {
		t.Errorf("live file:\n%q\nwant\n%q", got, want)
	}
}

func TestBacklogRotateLastEntryLeavesMarker(t *testing.T) {
	w, c, _ := rotWorld(t)
	closed := entry("2", "verify: manual\n**LANDED (v1.5.0).**")
	put(t, w, ledgerRel, "# Backlog\n\nlegend\n\n"+closed)
	r := BacklogRotate(w, []string{"apply"})
	if r.Exit != 0 {
		t.Fatalf("apply: %+v\n%s", r, c.Stderr())
	}
	live := get(t, w, ledgerRel)
	if live != "# Backlog\n\nlegend\n\n"+BacklogEmptyMarker+"\n" || !BacklogDeclaredEmpty([]byte(live)) {
		t.Errorf("live file: %q", live)
	}
}

func TestBacklogRotateRefusals(t *testing.T) {
	landed := "**LANDED (v1.5.0).**\n"
	cases := []struct {
		name, ledger, outcome string
	}{
		{"receipt fails", pre + entry("1", "verify: sh false\n"+landed), "receipt"},
		{"receipt exits 9", pre + entry("1", "verify: sh exit 9\n"+landed), "receipt"},
		{"receipt cannot run its command", pre + entry("1", "verify: sh no-such-command-zz9\n"+landed), "receipt"},
		{"no receipt", pre + entry("1", landed), "receipt"},
		{"unknown receipt word", pre + entry("1", "verify: theirs_has x y\n"+landed), "receipt"},
		{"receipt in a fence only", pre + entry("1", "```\nverify: manual\n```\n"+landed), "receipt"},
		{"fenced failing receipt before a passing one", pre + entry("1", "```\nverify: sh false\n```\nverify: manual\n"+landed), "receipt"},
		{"anchor missing", pre + entry("1", "verify: has VERSION \"9.9.9\"\n"+landed), "receipt"},
		{"anchor still there", pre + entry("1", "verify: lacks VERSION \"1.5\"\n"+landed), "receipt"},
		{"tab after the text of a lacks receipt", pre + entry("1", "verify: lacks VERSION \"1.5\"\t\n"+landed), "receipt"},
		{"tab inside a has receipt", pre + entry("1", "verify: has VERSION\t\"1.5\"\n"+landed), "receipt"},
		{"efficiency tag in the entry, its outcome only in a section under the close", pre + "### BL-1 " + dash + " t\n**DEFECT (efficiency).** slow\nverify: manual\n" + landed + "### Notes\nOutcome measured: s1 2 to 1\n" + entry("2", "verify: manual"), "no-outcome"},
		{"efficiency tag in the entry and in a section, the outcome only in the section", pre + "### BL-1 " + dash + " t\n**DEFECT (efficiency).** slow\nverify: manual\n" + landed + "### Notes\n**DEFECT (efficiency).** slow\nOutcome measured: s1 2 to 1\n", "no-outcome"},
		{"efficiency tag on the heading of the section under the close, no outcome", pre + "### BL-1 " + dash + " t\nverify: manual\n" + landed + "### Notes **DEFECT (efficiency).** slow\n", "no-outcome"},
		{"efficiency tag in a section under the close, no outcome", pre + "### BL-1 " + dash + " t\nverify: manual\n" + landed + "### Notes\n**DEFECT (efficiency).** slow\n", "no-outcome"},
		{"efficiency tag under a heading that quotes an id, no outcome", pre + entry("1", "verify: manual\n"+landed) + "## `BL-7` " + dash + " x\n**DEFECT (efficiency).** slow\n" + entry("2", "verify: manual"), "no-outcome"},
		{"sha does not resolve", pre + entry("1", "verify: manual\n**LANDED (v1.4.0, verified deadbeef00).**\n"), "sha"},
		{"close line in neither form", pre + entry("1", "verify: manual\n**LANDED (v1.4.0; batch 3).**\n"), "sha"},
		{"version with no changelog heading", pre + entry("1", "verify: manual\n**LANDED (v1.3.0).**\n"), "changelog"},
		{"efficiency close with no outcome", pre + entry("1", "**DEFECT (efficiency).** slow\nverify: manual\n"+landed), "no-outcome"},
		{"dropped efficiency close with no words", pre + entry("1", "**DEFECT (efficiency).** slow\nDropped, not met: operator 2026-12-29\nverify: manual\n"+landed), "no-outcome"},
		{"dropped efficiency close, the line in a fence", pre + entry("1", "**DEFECT (efficiency).** slow\n```\n"+effDrop+"\n```\nverify: manual\n"+landed), "no-outcome"},
		{"dropped efficiency close, the line only in a section under it", pre + "### BL-1 " + dash + " t\nverify: manual\n" + landed + "### Notes\n**DEFECT (efficiency).** slow\n" + effDrop + "\n", "no-outcome"},
		{"entry line inside a closed fence", pre + entry("1", "```\n## BL-9 quoted\n```\nverify: manual\n"+landed), "fence"},
		{"fence never closed", pre + entry("1", "verify: manual\n"+landed+"```\ntext\n"), "fence"},
		{"delimiter past column three", pre + entry("1", "verify: manual\n"+landed+"    ```\nx\n    ```\n"), "fence"},
		{"delimiter behind a quote mark", pre + entry("1", "verify: manual\n"+landed+"> ```\n"), "fence"},
		{"delimiter with a carriage return", pre + entry("1", "verify: manual\n"+landed+"```\r\nx\n```\r\n"), "fence"},
		{"last line with no newline", pre + entry("1", "verify: manual\n"+landed) + "## BL-2 " + dash + " open\nverify: manual", "conservation"},
		{"the same id twice in what moves", pre + entry("1", "verify: manual\n"+landed) + entry("1", "verify: manual\n"+landed) + entry("2", "verify: manual"), "conservation"},
		{"last entry leaves, an unseen entry in its body", pre + entry("1", "verify: manual\n"+landed+"# BL-7 "+dash+" a second entry the grammar does not read\n"), "marker"},
		{"last entry leaves, an id still in the preamble", "see BL-12\n" + entry("1", "verify: manual\n"+landed), "marker"},
		{"last entry leaves, a mis-spelled entry heading stays", pre + entry("1", "verify: manual\n"+landed) + "## `BL-7` " + dash + " x\nbody\n", "marker"},
	}
	for _, c := range cases {
		w, ctl, _ := rotWorld(t)
		put(t, w, ledgerRel, c.ledger)
		for _, mode := range []string{"report", "apply"} {
			r := BacklogRotate(w, []string{mode})
			if r.Exit != 1 || r.Values["outcome"] != c.outcome {
				t.Errorf("%s (%s): %+v, want Exit 1 outcome %s\n%s", c.name, mode, r, c.outcome, ctl.Stderr())
			}
		}
		if get(t, w, ledgerRel) != c.ledger {
			t.Errorf("%s: a refusal changed the ledger", c.name)
		}
		if _, err := os.Stat(filepath.Join(w.Root, archiveRel)); err == nil {
			t.Errorf("%s: a refusal wrote an archive", c.name)
		}
	}
}

func TestBacklogRotateQuietCases(t *testing.T) {
	landed := "**LANDED (v1.5.0).**\n"
	cases := []struct {
		name, ledger, moved, pending string
		skip                         bool
	}{
		{"efficiency close with an outcome", pre + entry("1", "**DEFECT (efficiency).** slow\nOutcome measured: s1 2 to 1\nverify: manual\n"+landed) + entry("2", "verify: manual"), "BL-1", "", false},
		{"efficiency close the operator dropped", pre + entry("1", "**DEFECT (efficiency).** slow\n"+effDrop+"\nverify: manual\n"+landed) + entry("2", "verify: manual"), "BL-1", "", false},
		{"efficiency tag and outcome in a section under the close", pre + "### BL-1 " + dash + " t\nverify: manual\n" + landed + "### Notes\n**DEFECT (efficiency).** slow\nOutcome measured: s1 2 to 1\n" + entry("2", "verify: manual"), "BL-1", "", false},
		{"fence that quotes a plain heading", pre + entry("1", "```\n## a quoted heading\n- **a quoted bullet**\n```\nverify: manual\n"+landed) + entry("2", "verify: manual"), "BL-1", "", false},
		{"delimiter at column three", pre + entry("1", "   ```\nx\n   ```\nverify: manual\n"+landed) + entry("2", "verify: manual"), "BL-1", "", false},
		{"close for a release not out", pre + entry("1", "verify: manual\n**LANDED (v1.6.0).**\n"), "", "BL-1", true},
		{"placeholder close", pre + entry("1", "verify: manual\n**LANDED (v"+backlogPlaceholder+").**\n"), "", "BL-1", true},
		{"close line inside a fence", pre + entry("1", "verify: manual\n```\n"+landed+"```\n"), "", "", true},
		{"partial only", pre + entry("1", "verify: manual\n**PARTIAL (v1.5.0).**\n"), "", "", true},
		{"close words quoted mid-line", pre + entry("1", "verify: manual\nwrite `**LANDED (v1.5.0).**` when done\n"), "", "", true},
	}
	for _, c := range cases {
		w, ctl, _ := rotWorld(t)
		put(t, w, ledgerRel, c.ledger)
		r := BacklogRotate(w, []string{"report"})
		if r.Exit != 0 || (r.Status == "SKIP") != c.skip || r.Values["moved"] != c.moved || r.Values["pending"] != c.pending {
			t.Errorf("%s: %+v\n%s", c.name, r, ctl.Stderr())
		}
	}
}

func TestBacklogRotateSectionAndTailStayLive(t *testing.T) {
	w, _, _ := rotWorld(t)
	closed := entry("1", "verify: manual\n**LANDED (v1.5.0).**\n### a deeper heading moves with it\n- **a plain bullet** moves too\n")
	rest := "## A section after the last entry\n\nprose that is nobody's entry\n"
	put(t, w, ledgerRel, pre+entry("2", "verify: manual")+closed+rest)
	if r := BacklogRotate(w, []string{"apply"}); r.Exit != 0 {
		t.Fatalf("apply: %+v", r)
	}
	if got, want := get(t, w, ledgerRel), pre+entry("2", "verify: manual")+rest; got != want {
		t.Errorf("live file:\n%q\nwant\n%q", got, want)
	}
	if got := get(t, w, archiveRel); !strings.HasSuffix(got, closed) {
		t.Errorf("archive: %q", got)
	}
}

func TestBacklogRotateFinishesAStoppedMove(t *testing.T) {
	w, _, _ := rotWorld(t)
	closed := entry("2", "verify: manual\n**LANDED (v1.5.0).**")
	ledger := pre + entry("1", "verify: manual") + closed
	put(t, w, ledgerRel, ledger)
	// The state a move leaves when it stops after its first write: the archive holds the entry, the
	// ledger still does too.
	put(t, w, archiveRel, backlogArchiveHead+closed)
	r := BacklogRotate(w, []string{"apply"})
	if r.Exit != 0 || r.Values["outcome"] != "completed" {
		t.Fatalf("apply: %+v", r)
	}
	if got := get(t, w, archiveRel); got != backlogArchiveHead+closed {
		t.Errorf("the entry is in the archive twice: %q", got)
	}
	if got, want := get(t, w, ledgerRel), pre+entry("1", "verify: manual"); got != want {
		t.Errorf("live file: %q, want %q", got, want)
	}
}

func TestBacklogRotateArchiveIsLedger(t *testing.T) {
	w, _, _ := rotWorld(t)
	ledger := pre + entry("1", "verify: manual\n**LANDED (v1.5.0).**")
	put(t, w, ledgerRel, ledger)
	if err := os.Symlink(filepath.Join(w.Root, ledgerRel), filepath.Join(w.Root, "alias"+backlogMD)); err != nil {
		t.Fatal(err)
	}
	for _, a := range []string{ledgerRel, "./" + ledgerRel, "alias" + backlogMD} {
		r := BacklogRotate(w, []string{"apply", "--archive", a})
		if r.Exit != 1 || r.Values["outcome"] != "archive-is-ledger" {
			t.Errorf("--archive %s: %+v", a, r)
		}
	}
	if get(t, w, ledgerRel) != ledger {
		t.Error("the ledger changed")
	}
}

func TestBacklogRotateCannotRun(t *testing.T) {
	good := pre + entry("1", "verify: manual\n**LANDED (v1.5.0).**")
	cases := []struct {
		name  string
		args  []string
		setup func(t *testing.T, w base.World)
	}{
		{"no mode word", nil, nil},
		{"unknown mode word", []string{"check"}, nil},
		{"unknown option", []string{"report", "--check"}, nil},
		{"archive option with no value", []string{"report", "--archive"}, nil},
		{"two ledgers", []string{"report", ledgerRel, ledgerRel}, nil},
		{"missing ledger", []string{"report", "nowhere" + backlogMD}, nil},
		{"ledger is a directory", []string{"report", backlogDocs}, nil},
		{"ledger with bytes that are not text", []string{"report"}, func(t *testing.T, w base.World) { put(t, w, ledgerRel, good+"\xff\xfe\n") }},
		{"ledger with a NUL byte", []string{"report"}, func(t *testing.T, w base.World) { put(t, w, ledgerRel, good+"a\x00b\n") }},
		{"no version file", []string{"report"}, func(t *testing.T, w base.World) { os.Remove(filepath.Join(w.Root, "VERSION")) }},
		{"version file that is no version", []string{"report"}, func(t *testing.T, w base.World) { put(t, w, "VERSION", "next\n") }},
		{"archive is a directory", []string{"report", "--archive", backlogDocs}, nil},
		{"ledger is a link", []string{"apply"}, func(t *testing.T, w base.World) {
			put(t, w, "real"+backlogMD, good)
			os.Remove(filepath.Join(w.Root, ledgerRel))
			if err := os.Symlink(filepath.Join(w.Root, "real"+backlogMD), filepath.Join(w.Root, ledgerRel)); err != nil {
				t.Fatal(err)
			}
		}},
		{"archive is a link", []string{"apply"}, func(t *testing.T, w base.World) {
			put(t, w, "real"+backlogMD, "# Archive\n")
			if err := os.Symlink(filepath.Join(w.Root, "real"+backlogMD), filepath.Join(w.Root, archiveRel)); err != nil {
				t.Fatal(err)
			}
		}},
	}
	for _, c := range cases {
		w, _, _ := rotWorld(t)
		put(t, w, ledgerRel, good)
		if c.setup != nil {
			c.setup(t, w)
		}
		if r := BacklogRotate(w, c.args); r.Exit != 2 {
			t.Errorf("%s: %+v, want Exit 2", c.name, r)
		}
		if got := get(t, w, ledgerRel); got != good && c.setup == nil {
			t.Errorf("%s: the ledger changed", c.name)
		}
		for _, rel := range []string{ledgerRel, archiveRel} {
			if strings.Contains(c.name, "is a link") && rel == map[bool]string{true: ledgerRel, false: archiveRel}[strings.HasPrefix(c.name, "ledger")] {
				if info, err := os.Lstat(filepath.Join(w.Root, rel)); err != nil || info.Mode()&os.ModeSymlink == 0 {
					t.Errorf("%s: %s is no longer a link", c.name, rel)
				}
				if got := get(t, w, "real"+backlogMD); strings.HasPrefix(c.name, "ledger") && got != good {
					t.Errorf("%s: the file behind the link changed", c.name)
				}
			}
		}
	}
	// Outside the distribution nothing is read.
	w, _ := basetest.World(t, basetest.Installed())
	for rel, text := range rotFiles { // so that no file is missing
		put(t, w, rel, text)
	}
	put(t, w, ledgerRel, good)
	for _, mode := range []string{"report", "apply"} {
		if r := BacklogRotate(w, []string{mode}); r.Exit != 2 {
			t.Errorf("installed layout (%s): %+v, want Exit 2", mode, r)
		}
	}
	if get(t, w, ledgerRel) != good {
		t.Error("installed layout: the ledger changed")
	}
}

func TestBacklogRotateTwoAtOnce(t *testing.T) {
	w, _, _ := rotWorld(t)
	closed := entry("2", "verify: sh sleep 0.2\n**LANDED (v1.5.0).**")
	put(t, w, ledgerRel, pre+entry("1", "verify: manual")+closed)
	var wg sync.WaitGroup
	res := make([]base.Result, 2)
	for i := range res {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			res[i] = BacklogRotate(w, []string{"apply"})
		}(i)
	}
	wg.Wait()
	moved := 0
	for _, r := range res {
		if r.Exit == 0 && r.Status == "" {
			moved++
		}
	}
	if moved < 1 {
		t.Fatalf("nobody moved: %+v", res)
	}
	if n := strings.Count(get(t, w, archiveRel), "## BL-2 "); n != 1 {
		t.Errorf("the entry is in the archive %d times", n)
	}
	if strings.Contains(get(t, w, ledgerRel), "## BL-2 ") {
		t.Error("the entry is still in the ledger")
	}
}

func TestBacklogRotateDecisions(t *testing.T) {
	if !backlogConserved([]int{0, 2}, []int{1, 3}, 4) || backlogConserved([]int{0, 2}, []int{1}, 4) || backlogConserved([]int{0, 1}, []int{1, 2}, 3) || backlogConserved([]int{0}, []int{2, 1}, 3) {
		t.Error("conservation")
	}
	out, marked := backlogRemainder([]string{"a", "", ""}, 1, 1)
	if marked || strings.Join(out, "|") != "a|" {
		t.Errorf("remainder with entries: %q %v", out, marked)
	}
	out, marked = backlogRemainder([]string{"a", ""}, 0, 0)
	if !marked || strings.Join(out, "|") != "a||"+BacklogEmptyMarker {
		t.Errorf("remainder with none: %q %v", out, marked)
	}
	out, marked = backlogRemainder([]string{"a", BacklogEmptyMarker, ""}, 2, 0)
	if marked || strings.Join(out, "|") != "a|"+BacklogEmptyMarker+"||" {
		t.Errorf("remainder already marked: %q %v", out, marked)
	}
	census := backlogCensus([]string{
		"## BL-1 " + dash + " the moved entry", "text BL-2", "  ### `BL-3 x", "-**BL-4** " + dash + " x", "- **BL-5**", "**BL-6** (x)", "**BL-7**: x",
		"```", "## BL-8", "```", "   ~~~", "# BL-9", "~~~", "#BL-10", "## BL\u00a0-11", "- **BL-12 " + dash + " in the span**",
	})
	if len(census) != 6 {
		t.Errorf("census: %d lines: %q", len(census), census)
	}
	got, done := backlogArchiveAfter([]byte("a\nmoved\n"), true, []byte("moved\n"))
	if !done || string(got) != "a\nmoved\n" {
		t.Errorf("archive already holding the block: %q %v", got, done)
	}
	got, done = backlogArchiveAfter([]byte("a\nXmoved\n"), true, []byte("moved\n"))
	if done || string(got) != "a\nXmoved\nmoved\n" {
		t.Errorf("archive ending in a longer line: %q %v", got, done)
	}
	if !backlogHeading([]byte("x\n## [1.2.0] - date\n"), "1.2.0") || backlogHeading([]byte(" ## [1.2.0]\n## [1.2.01]\n### [1.2.0]\n"), "1.2.0") {
		t.Error("changelog heading")
	}
}

// A move that stopped after its first write is finished only when the archive ends with the whole set to
// move. When the set has grown since, the entry already there is not written again.
func TestBacklogRotateStoppedMoveThenAnotherClose(t *testing.T) {
	w, _, _ := rotWorld(t)
	first := entry("1", "verify: manual\n**LANDED (v1.5.0).**")
	second := entry("2", "verify: manual\n**LANDED (v1.5.0).**")
	ledger := pre + first + second + entry("3", "verify: manual")
	put(t, w, ledgerRel, ledger)
	// The second archive is the first with no newline at its end.
	for _, archive := range []string{backlogArchiveHead + first, strings.TrimRight(backlogArchiveHead+first, "\n")} {
		put(t, w, archiveRel, archive)
		for _, mode := range []string{"report", "apply"} {
			if r := BacklogRotate(w, []string{mode}); r.Exit != 1 || r.Values["outcome"] != "conservation" {
				t.Errorf("%s: %+v, want Exit 1 conservation", mode, r)
			}
		}
		if get(t, w, archiveRel) != archive || get(t, w, ledgerRel) != ledger {
			t.Error("a refusal wrote a file")
		}
	}
	// An archive that holds other entries, none of them one to move, takes the set.
	put(t, w, archiveRel, backlogArchiveHead+entry("9", "verify: manual\n**LANDED (v1.4.0).**"))
	if r := BacklogRotate(w, []string{"apply"}); r.Exit != 0 || r.Values["moved"] != "BL-1 BL-2" {
		t.Errorf("an archive of other entries: %+v", r)
	}
}

// A stopped move whose archive lost the newline of its last line is still finished, and nothing is doubled.
func TestBacklogRotateStoppedMoveArchiveNoNewline(t *testing.T) {
	w, _, _ := rotWorld(t)
	first := entry("1", "verify: manual\n**LANDED (v1.5.0).**")
	put(t, w, ledgerRel, pre+first+entry("3", "verify: manual"))
	archive := backlogArchiveHead + first
	put(t, w, archiveRel, archive[:len(archive)-1])
	if r := BacklogRotate(w, []string{"apply"}); r.Exit != 0 || r.Values["moved"] != "BL-1" {
		t.Fatalf("%+v", r)
	}
	if got := get(t, w, archiveRel); strings.Count(got, "BL-1 ") != 1 {
		t.Errorf("the archive holds the entry %d time(s):\n%s", strings.Count(got, "BL-1 "), got)
	}
	if got := get(t, w, ledgerRel); strings.Contains(got, "BL-1 ") {
		t.Errorf("the entry stays in the ledger:\n%s", got)
	}
}

// A tab in a close line's version, or straight after its sha, is in neither accepted form.
func TestBacklogLandedFormTab(t *testing.T) {
	for line, want := range map[string]bool{
		"**LANDED (v1.4.0, verified abcdef1).** ok":   true,
		"**LANDED (v1\t.4.0, verified abcdef1).** ok": false,
		"**LANDED (v1.4.0\t, verified abcdef1).** ok": false,
		"**LANDED (v1.4.0, verified abcdef1\t).** ok": false,
		"**LANDED (v1.4.0, verified abcdef1).**\tok":  true,
	} {
		if _, _, ok := BacklogLandedForm(line); ok != want {
			t.Errorf("%q: ok %v, want %v", line, ok, want)
		}
	}
}

// A file that is not UTF-8 text is not searched: neither word closes on it.
func TestBacklogReceiptFileNotText(t *testing.T) {
	w, _, _ := rotWorld(t)
	put(t, w, "src/bad.txt", "caf\xe9 alpha\n")
	put(t, w, "src/good.txt", "cafe alpha\n")
	for receipt, want := range map[string]string{
		"has src/bad.txt \"alpha\"":   BacklogNeedsReview,
		"lacks src/bad.txt \"beta\"":  BacklogNeedsReview,
		"has src/good.txt \"alpha\"":  BacklogCloseCandidate,
		"lacks src/good.txt \"beta\"": BacklogCloseCandidate,
	} {
		put(t, w, ledgerRel, pre+entry("1", "verify: "+receipt))
		rows, err := BacklogReverify(w, "", false)
		if err != nil || len(rows) != 1 || rows[0].Class != want {
			t.Errorf("%s: %+v %v, want %s", receipt, rows, err, want)
		}
	}
}

// A move asks for the rotation lock, and writes nothing before it is given.
func TestBacklogRotateWritesUnderTheLock(t *testing.T) {
	w, ctl, _ := rotWorld(t)
	ledger := pre + entry("1", "verify: manual") + entry("2", "verify: manual\n**LANDED (v1.5.0).**")
	put(t, w, ledgerRel, ledger)
	dir := filepath.Join(w.Root, ".git", "ai-dlc-backlog-rotate.lock")
	real := w.Lock
	asked, gate := make(chan string, 1), make(chan struct{})
	unlock := func() { close(gate) }
	w.Lock = func(s base.LockSpec) (func(), error) {
		asked <- s.Dir
		<-gate
		return real(s)
	}
	done := make(chan base.Result, 1)
	go func() { done <- BacklogRotate(w, []string{"apply"}) }()
	select {
	case got := <-asked:
		if got != dir {
			t.Errorf("the lock asked for is %s, want %s", got, dir)
		}
	case r := <-done:
		unlock()
		t.Fatalf("the move ended without asking for the lock: %+v", r)
	}
	if _, err := os.Stat(filepath.Join(w.Root, archiveRel)); err == nil || get(t, w, ledgerRel) != ledger {
		t.Error("a file was written before the lock was held")
	}
	unlock()
	if r := <-done; r.Exit != 0 || r.Values["moved"] != "BL-2" {
		t.Fatalf("after the lock was given: %+v\n%s", r, ctl.Stderr())
	}
	if get(t, w, ledgerRel) == ledger {
		t.Error("the entry is still in the ledger")
	}
}
