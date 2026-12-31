package update

import (
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
)

// A WORK row names the file as a block's FILE line does, so the question it leads to is about the project's own file.
func TestPullWorkRowLeadsToTheFile(t *testing.T) {
	line := pullChecked([]ApplyCheck{{Core: "core/scripts/c.sh"}})[0]
	blocks, err := pullBlocks([]byte("FILE: " + strings.TrimPrefix(line, "WORK classify ") + "\n- id: b1\nbucket: conflict\n"))
	if err != nil || len(blocks) != 1 || blocks[0].at() != "scripts/ai-dlc/c.sh" {
		t.Errorf("%q leads to %+v, %v", line, blocks, err)
	}
}

// The Go updater can take over a pull that the shell engine began. A row of the ledger that names a file by its place in
// the project is judged at that place.
func TestLedgerRowOfAPlaceIsJudgedThere(t *testing.T) {
	w, _ := basetest.WorldToChange(t, basetest.OnlyThisTest, basetest.Installed())
	r := w.Root
	places := []string{"tests/fixtures/x/f.sh", ".github/workflows/c.yml", ".githooks/g", ".claude/fixtures/x/o.sh"}
	rows := ""
	for i, p := range places {
		put(t, r, p, "x\n")
		rows += "delete-consumer-modified\t" + p + "\t" + strings.Repeat(string(rune('a'+i)), 64) + "\tx\tHEAD\n"
	}
	git(t, w, r, "add", "-f", ".")
	git(t, w, r, "commit", "-qm", "a")
	put(t, r, ".git/ai-dlc-pull/asks.tsv", rows)
	p, err := ProjOpen(w, r)
	must(t, err)
	list, err := KeyLedgerRead(p)
	must(t, err)
	var judged []string
	for _, a := range list {
		judged = append(judged, ApplyAsk{Family: a.Family, Path: a.Path}.place())
	}
	if !slices.Equal(judged, places) {
		t.Errorf("judged at %q, want %q", judged, places)
	}
}
