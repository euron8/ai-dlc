package release

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"ai-dlc/internal/base"
)

// The ledger's refusals put every value they name on one line.
func TestBacklogRefusalsAreOnOneLine(t *testing.T) {
	var out bytes.Buffer
	w := base.World{Stdout: &out, Stderr: &out}
	backlogCannot(w, "backlog x", "%s is a symbolic link", "a\nforged 1")
	backlogRefuse(w, "fence", "the ledger a\nforged 2 cannot be cut", []string{"l\nforged 3"})
	if said := out.String(); strings.Contains(said, "\nforged") || strings.Count(said, `\nforged`) != 3 {
		t.Errorf("printed:\n%s", said)
	}
}

// The push checks print a removal's row with its fields parted by tabs as its record has it, and each error on a
// line, the rows of a list below its head. A path in any of them begins no line.
func TestBacklogJudgePrintsRowsAndErrors(t *testing.T) {
	plain := backlogTraceRow{Guarded: true, Label: "BL-1", Path: "docs/x.md", Exit: 9, Why: "-"}
	odd := backlogTraceRow{Label: "BL-2", Path: "a\nforged 1", Why: "w\nforged 2"}
	var out, errs bytes.Buffer
	res := backlogJudge(base.World{Stdout: &out, Stderr: &errs}, "v", func() backlogVerdict {
		return backlogVerdict{Notes: []string{plain.String(), odd.String(), "R10: a\nforged 3"}, Err: errors.Join(
			errors.New("the ledger a\nforged 4 is not there"), backlogListErr{"R13: 2 refused:", []string{"one", "two\nforged 5"}})}
	}, func() backlogVerdict { return backlogVerdict{Err: errors.New("last")} })
	if want := "R13-PASS\tBL-1\tdocs/x.md\texit=9\t-\n" + `UNGUARDED-READ	BL-2	"a\nforged 1"	exit=0	"w\nforged 2"` + "\n" + `"R10: a\nforged 3"` + "\n"; out.String() != want {
		t.Errorf("printed:\n%s", out.String())
	}
	if want := `v: could not judge: "the ledger a\nforged 4 is not there"` + "\nv: could not judge: R13: 2 refused:\n  one\n  " + `"two\nforged 5"` + "\nv: could not judge: last\n"; res.Exit != 2 || errs.String() != want {
		t.Errorf("exit %d, said:\n%s", res.Exit, errs.String())
	}
}
