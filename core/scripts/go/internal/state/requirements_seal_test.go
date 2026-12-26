package state

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
	"ai-dlc/internal/seal"
)

const requirementsSealDir = "planning" + "-artifacts"

func requirementsSealPut(t *testing.T, w base.World, name, content string) string {
	t.Helper()
	return requirementsRederivePut(t, w, record.OutputName+"/"+requirementsSealDir+"/"+name, content)
}

func requirementsSealRows(w base.World) []record.ArtifactSeal {
	var out []record.ArtifactSeal
	for _, r := range record.ArtifactWrites(w).Rows {
		out = append(out, r.Seal)
	}
	return out
}

// Must-not 32: each row holds the hash of the file's bytes, and a call after an edit records the new ones.
// Must-not 33: a relative name is the caller's, from below the root too.
func TestRequirementsSealRecords(t *testing.T) {
	for _, c := range []struct {
		name string
		opts []basetest.Option
		arg  string
	}{
		{"distribution", nil, record.OutputName + "/" + requirementsSealDir + "/a.md"},
		{"installed, below the root", []basetest.Option{basetest.Installed(), basetest.In(record.OutputName + "/" + requirementsSealDir)}, "a.md"},
	} {
		t.Run(c.name, func(t *testing.T) {
			w, ctl := basetest.World(t, c.opts...)
			for i, body := range []string{"one\n", "two\n"} {
				requirementsSealPut(t, w, "a.md", body)
				if exit := base.RunProgram(w, "p", []string{"requirements", "seal", c.arg}); exit != 0 {
					t.Fatalf("exit %d: %s", exit, ctl.Stderr())
				}
				rows := requirementsSealRows(w)
				if len(rows) != i+1 {
					t.Fatalf("%d rows after call %d", len(rows), i+1)
				}
				got := rows[i]
				if got.SHA256 != seal.Sha([]byte(body)) || got.Actor != "program:requirements-bookkeeping" || got.Path != record.OutputName+"/"+requirementsSealDir+"/a.md" {
					t.Errorf("row %+v", got)
				}
				if want := "SEALED " + c.arg + " " + seal.Sha([]byte(body)) + "\n"; !strings.HasSuffix(ctl.Stdout(), want) {
					t.Errorf("printed %q", ctl.Stdout())
				}
			}
		})
	}
}

// Must-not 34: no file, or one that is not there, records nothing for the others either.
func TestRequirementsSealUsage(t *testing.T) {
	w, ctl := basetest.World(t)
	a := requirementsSealPut(t, w, "a.md", "one\n")
	for _, args := range [][]string{nil, {a, a + "x"}, {a, filepath.Dir(a)}, {a, ""}} {
		if r := RequirementsSeal(w, args); r.Exit != 2 {
			t.Errorf("%q: exit %d", args, r.Exit)
		}
	}
	if len(requirementsSealRows(w)) != 0 || ctl.Stdout() != "" {
		t.Error("a row was recorded or reported")
	}
}

// requirementsSealEdit changes a file right after its first read.
type requirementsSealEdit struct {
	base.FS
	path string
	done *bool
}

func (e requirementsSealEdit) ReadFile(p string) ([]byte, error) {
	b, err := e.FS.ReadFile(p)
	if p == e.path && !*e.done {
		*e.done = true
		if err := os.WriteFile(p, []byte("moved\n"), 0o644); err != nil {
			return nil, err
		}
	}
	return b, err
}

// Must-not 32: no row, and no word that says so, when the bytes moved or the row could not be recorded; the
// other file of the call has its row.
func TestRequirementsSealNoRow(t *testing.T) {
	w, ctl := basetest.World(t)
	a, b := requirementsSealPut(t, w, "a.md", "one\n"), requirementsSealPut(t, w, "b.md", "two\n")
	moved := w
	moved.FS = requirementsSealEdit{w.FS, a, new(bool)}
	if r := RequirementsSeal(moved, []string{a, b}); r.Exit != 1 {
		t.Errorf("moved: exit %d", r.Exit)
	}
	if rows := requirementsSealRows(w); len(rows) != 1 || !strings.HasSuffix(rows[0].Path, "/b.md") {
		t.Errorf("rows %+v", rows)
	}
	if ctl.Stdout() != "SEALED "+b+" "+seal.Sha([]byte("two\n"))+"\n" || !strings.HasPrefix(ctl.Stderr(), "MOVED "+a+" ") {
		t.Errorf("printed %q %q", ctl.Stdout(), ctl.Stderr())
	}

	out := requirementsRederivePut(t, w, "elsewhere.md", "x\n")
	if r := RequirementsSeal(w, []string{out}); r.Exit != 2 || !strings.Contains(ctl.Stderr(), "NOT-SEALED "+out+" ") {
		t.Errorf("outside the state directory: exit %d, %q", r.Exit, ctl.Stderr())
	}
	if rows := requirementsSealRows(w); len(rows) != 1 {
		t.Errorf("rows %+v", rows)
	}
}

func TestRequirementsSealAnswer(t *testing.T) {
	for _, c := range []struct {
		rec  seal.Recorded
		err  error
		word string
		exit int
	}{
		{seal.Recorded{Status: seal.RecordAppended}, nil, "SEALED f ", 0},
		{seal.Recorded{Status: seal.RecordAppended}, errors.New("no"), "NOT-SEALED f ", 2},
		{seal.Recorded{}, errors.New("a\x1bb: no"), `NOT-SEALED f "a\x1bb: no"`, 2},
		{seal.Recorded{Status: seal.RecordMoved}, nil, "MOVED f was s when it was read and is no longer a file there; no row", 1},
		{seal.Recorded{Status: seal.RecordMoved, Have: "h"}, nil, "MOVED f was s when it was read and is h on disk; no row", 1},
		{seal.Recorded{Status: seal.RecordNotRecorded, Reason: "r"}, nil, "NOT-SEALED f r", 2},
		{seal.Recorded{}, nil, "NOT-SEALED f ", 2},
	} {
		if line, exit := requirementsSealAnswer("f", "s", c.rec, c.err); exit != c.exit || !strings.HasPrefix(line, c.word) {
			t.Errorf("%+v %v: %q, exit %d", c.rec, c.err, line, exit)
		}
	}
}
