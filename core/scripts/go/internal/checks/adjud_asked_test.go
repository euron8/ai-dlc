package checks

import (
	"os"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// checksOtherCase is another name of what a path leads to: the part at the given text, in another case. On a disk
// that tells the two apart there is none, and the test is skipped.
func checksOtherCase(t *testing.T, w base.World, path, part string) string {
	t.Helper()
	other := []byte(part)
	for i, c := range other {
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' {
			other[i] = c ^ 0x20
		}
	}
	cut := strings.LastIndex(path, part)
	if cut < 0 {
		t.Fatalf("%s holds no %s", path, part)
	}
	to := path[:cut] + string(other) + path[cut+len(part):]
	if same, err := w.FS.SameFile(path, to); err != nil || !same {
		t.Skip("SKIP exact-names: this disk tells names in another case apart")
	}
	return to
}

// A write in the window counts by whatever name its row gives the file.
func TestAdjudCarryWrittenByAnotherName(t *testing.T) {
	basetest.Beside(t)
	const at = "notes/plan-4/a.md"
	for name, row := range map[string]func(a adjudTree) (root, path string){
		"as listed":        func(a adjudTree) (string, string) { return a.w.Root, at },
		"no root":          func(a adjudTree) (string, string) { return "", "./" + at },
		"the whole path":   func(a adjudTree) (string, string) { return "", a.w.Root + "/" + at },
		"another root":     func(a adjudTree) (string, string) { return a.w.Root + "/notes", "plan-4/a.md" },
		"by a linked name": func(a adjudTree) (string, string) { return a.w.Root + "/alias", at },
		"in another case": func(a adjudTree) (string, string) {
			return a.w.Root, strings.TrimPrefix(checksOtherCase(a.t, a.w, a.w.Root+"/"+at, "plan-4/a"), a.w.Root+"/")
		},
	} {
		t.Run(name, func(t *testing.T) {
			a := newAdjudTree(t)
			if err := os.Symlink(a.w.Root, a.w.Root+"/alias"); err != nil {
				t.Fatal(err)
			}
			a.judged()
			root, path := row(a)
			for _, w := range []record.ArtifactWrite{
				{TS: "2030-01-02T01:05:00Z", Path: "notes/none.md", AgentID: "a1", Tool: "Edit", Root: a.w.Root},
				{TS: "2030-01-02T01:10:01Z", Path: path, AgentID: "a1", Tool: "Edit", Root: root}} {
				if err := record.ArtifactWriteAppend(a.w, w); err != nil {
					t.Fatal(err)
				}
			}
			if r := a.run("carry-plan", "planning", adjudNow); r.Exit != 0 || strings.Contains(string(r.Printed), "CARRY-WRITTEN-IN-WINDOW") {
				t.Errorf("with no write in the window: %d %s", r.Exit, r.Printed)
			}
			if err := os.RemoveAll(record.AdjudCarryPath(a.w, adjudNow)); err != nil {
				t.Fatal(err)
			}
			if err := record.ArtifactWriteAppend(a.w, record.ArtifactWrite{TS: "2030-01-02T01:05:00Z", Path: path, AgentID: "a1", Tool: "Edit", Root: root}); err != nil {
				t.Fatal(err)
			}
			a.plans(adjudAllJudged("CARRY-WRITTEN-IN-WINDOW"))
		})
	}
}

// A verdict named by its directory in another case is in no project's directory; as it is stored, it is read.
func TestAdjudVerdictDirectoryCase(t *testing.T) {
	a := newAdjudTree(t)
	path := a.verdict(adjudNow, adjudVerdictText(adjudNow, "planning-s4-20300102T030000Z", nil))
	other := checksOtherCase(t, a.w, path, "gate-adjudication")
	a.want(a.run("verdict", "planning", other), 2, "not directly in")
	if r := a.run("verdict", "planning", path); strings.Contains(string(r.PrintedErr), "not directly in") {
		t.Errorf("as it is stored: %d %s", r.Exit, r.PrintedErr)
	}
}

// One verdict named twice, in two cases, is no series of two passes.
func TestAdjudSeriesFileCase(t *testing.T) {
	a := newAdjudTree(t)
	a.passes(adjudSeriesPass{1, adjudHour(1), ""})
	path := record.AdjudVerdictPath(a.w, adjudHour(1))
	other := checksOtherCase(t, a.w, path, "planning-2030")
	a.want(a.run("series", path), 0, "PASS")
	a.want(a.run("series", path, other), 1, "two spellings")
}

// A row whose file cannot be looked at may be about any subject, and so may any row when the subject cannot be; a file
// that is there and another one, or is not there, is not the subject.
func TestAdjudCarryWriteNotLookedAt(t *testing.T) {
	a := newAdjudTree(t)
	a.put("shut/x.md", "x\n")
	if err := os.Chmod(a.w.Root+"/shut", 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(a.w.Root+"/shut", 0o755) })
	if _, err := os.Stat(a.w.Root + "/shut/x.md"); err == nil {
		t.Skip("SKIP reads-all: this user looks into a directory of mode 0")
	}
	for _, c := range []struct {
		row, subject string
		want         bool
	}{
		{"notes/plan-4/a.md", "notes/plan-4/a.md", true},
		{"notes/run-4.md", "notes/plan-4/a.md", false},
		{"notes/none.md", "notes/plan-4/a.md", false},
		{"shut/x.md", "notes/plan-4/a.md", true},
		{"notes/run-4.md", "shut/x.md", true},
	} {
		rows, _, _ := record.ArtifactParse([]byte(`{"path":"` + c.row + `"}` + "\n"))
		if len(rows) != 1 {
			t.Fatalf("%d rows of one line", len(rows))
		}
		if got := (&adjudCase{w: a.w}).names(rows[0], []record.AdjudSubjectFile{{Path: c.subject}}); got != c.want {
			t.Errorf("a write of %s and the subject %s: %v, want %v", c.row, c.subject, got, c.want)
		}
	}
}
