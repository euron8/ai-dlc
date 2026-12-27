package update

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
)

func TestLedgerPlace(t *testing.T) {
	basetest.Beside(t)
	files := []string{"core/a/one.sh", "core/b/two.sh", "core/c/two.sh", "docs/one.shx"}
	for path, want := range map[string]string{
		"core/a/one.sh": "core/a/one.sh", "old/one.sh": "core/a/one.sh", "one.sh": "core/a/one.sh",
		"core/b/two.sh": "core/b/two.sh", "old/two.sh": "", "core/b": "core/b", "core/b/": "core/b/",
		"none.sh": "", "": "", `core/a/one\.sh`: "",
	} {
		if at, ok := ledgerPlace(path, files); at != want || ok != (want != "") {
			t.Errorf("%q: %q %v, want %q", path, at, ok, want)
		}
	}
}

func TestLedgerNamesWhole(t *testing.T) {
	basetest.Beside(t)
	for message, want := range map[string]bool{
		"fix PC-S1-A": true, "PC-S1-A, and": true, "PC-S1-A. Then": true, "PC-S1-A.": true, "PC-S1-A\nx": true,
		"PC-S1-AB": false, "PC-S1-A-B": false, "PC-S1-A_b": false, "PC-S1-A.3-x": false, "x": false, "": false,
		"PC-S1-A-B and PC-S1-A": true,
	} {
		if got := ledgerNamesWhole(message, "PC-S1-A"); got != want {
			t.Errorf("%q: %v, want %v", message, got, want)
		}
	}
}

// ledgerTestDiff writes a diff the way git does: a commit's id before each parent, then its files.
func ledgerTestDiff(parents ...string) []byte {
	return []byte(strings.Join(parents, ""))
}

func TestLedgerAttributed(t *testing.T) {
	basetest.Beside(t)
	id := strings.Repeat("a", 40) + "\n"
	file := func(p string, lines ...string) string {
		return "diff --git a/" + p + " b/" + p + "\nindex 1..2 100644\n--- a/" + p + "\n+++ b/" + p + "\n@@ -1 +1 @@\n" + strings.Join(lines, "\n") + "\n"
	}
	mine := []ledgerSpot{{"PC-S1-X", "f.sh", []string{"my text", "my other"}}, {"PC-S1-X", "g.sh", []string{"in g"}}}
	others := []ledgerSpot{{"PC-S1-Y", "f.sh", []string{"|its.*"}}, {"PC-S1-Z", "h.sh", []string{"z"}}, {"PC-S1-P", "f.sh", []string{"f.sh"}}}
	const both = "PC-S1-X and PC-S1-Y"
	for _, c := range []struct {
		name    string
		commits []ledgerSpan
		to      string
		ok      bool
	}{
		{"the other's text only", []ledgerSpan{{both, ledgerTestDiff(id, file("f.sh", "-|its.* old", "+new"))}}, "PC-S1-Y", true},
		{"my text too", []ledgerSpan{{both, ledgerTestDiff(id, file("f.sh", "-|its.*", "+my text"))}}, "", false},
		{"my second text", []ledgerSpan{{both, ledgerTestDiff(id, file("f.sh", "-|its.*", "+my other"))}}, "", false},
		{"my text in my other file", []ledgerSpan{{both, ledgerTestDiff(id, file("f.sh", "-|its.*"), file("g.sh", "+in g"))}}, "", false},
		{"neither text", []ledgerSpan{{both, ledgerTestDiff(id, file("f.sh", "+x"))}}, "", false},
		{"the other is not named", []ledgerSpan{{"PC-S1-X", ledgerTestDiff(id, file("f.sh", "+|its.*"))}}, "", false},
		{"a longer id is named", []ledgerSpan{{"PC-S1-X PC-S1-Y-2", ledgerTestDiff(id, file("f.sh", "+|its.*"))}}, "", false},
		{"the text only in the diff's headers", []ledgerSpan{{"PC-S1-X PC-S1-P", ledgerTestDiff(id, file("f.sh", "+x"))}}, "", false},
		{"no change at all", []ledgerSpan{{both, nil}}, "", false},
		{"a merge, both parents good", []ledgerSpan{{both, ledgerTestDiff(id, file("f.sh", "+|its.*"), id, file("f.sh", "-|its.*"))}}, "PC-S1-Y", true},
		{"a merge, one parent with neither", []ledgerSpan{{both, ledgerTestDiff(id, file("f.sh", "+|its.*"), id, file("f.sh", "+x"))}}, "", false},
		{"two commits, the older holds mine", []ledgerSpan{{both, ledgerTestDiff(id, file("f.sh", "+|its.*"))}, {both, ledgerTestDiff(id, file("f.sh", "+my text"))}}, "", false},
		{"a file replaced by a link", []ledgerSpan{{both, ledgerTestDiff(id, file("f.sh", "-|its.*"), file("f.sh", "+x"))}}, "PC-S1-Y", true},
		{"a changed line that looks like a header", []ledgerSpan{{both, ledgerTestDiff(id, file("f.sh", "+@@ |its.*", "-- my"))}}, "PC-S1-Y", true},
	} {
		to, ok, err := ledgerAttributed(mine, others, c.commits)
		if err != nil || ok != c.ok || strings.Join(to, ",") != c.to {
			t.Errorf("%s: %v %v %v, want %q %v", c.name, to, ok, err, c.to, c.ok)
		}
	}
	if _, _, err := ledgerAttributed(mine, others, []ledgerSpan{{both, ledgerTestDiff(id, file("k.sh", "+x"))}}); !errors.Is(err, errLedgerDiffPath) {
		t.Errorf("a file not asked for: %v", err)
	}
	if got := []string{ledgerKey("PC-S1-A (filed, there)"), ledgerKey("A title")}; !slices.Equal(got, []string{"PC-S1-A", "A title"}) {
		t.Errorf("keys %v", got)
	}
}
