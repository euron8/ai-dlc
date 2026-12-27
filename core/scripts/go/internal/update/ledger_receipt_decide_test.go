package update

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// ledgerTestCloses stands in for the close grammar: a line that holds CLOSED closes.
func ledgerTestCloses(doc string) []ledgerCloses {
	lines := record.LedgerSplit([]byte(doc))
	out := make([]ledgerCloses, len(lines))
	for i, l := range lines {
		c := strings.Contains(l, "CLOSED")
		out[i] = ledgerCloses{Entry: c, Body: c}
	}
	return out
}

func TestLedgerReceipts(t *testing.T) {
	basetest.Beside(t)
	const fence = "```"
	for _, c := range []struct{ name, doc, want string }{
		{"two receipts, one entry", "## PC-S1-A \u2014 title\nverify: sh a\ntext\n- verify: sh b\n", "PC-S1-A 1/2 sh a|PC-S1-A 2/2 sh b"},
		{"an id and no receipt", "## PC-S1-A\ntext\n", "PC-S1-A 0/0 "},
		{"no id and no receipt", "## A title\ntext\n", ""},
		{"a bullet entry", "- **PC-S1-A** \u2014 title\n  verify: manual\n", "PC-S1-A 1/1 manual"},
		{"closed on its own line", "## PC-S1-A CLOSED\nverify: sh a\n## PC-S1-B\nverify: sh b\n", "PC-S1-B 1/1 sh b"},
		{"closed below its receipt", "## PC-S1-A\nverify: sh a\nCLOSED\n", ""},
		{"closed inside a fence", "## PC-S1-A\nverify: sh a\n" + fence + "\nCLOSED\n" + fence + "\n", ""},
		{"a receipt inside a fence", "## PC-S1-A\n" + fence + "\nverify: sh a\n" + fence + "\n", "PC-S1-A 1/1 sh a"},
		{"a mention in the middle of a line", "## PC-S1-A\nsee verify: sh a\n", "PC-S1-A 0/0 "},
		{"in backticks, behind a break", "## PC-S1-A\n<br/> `verify: sh a` \n", "PC-S1-A 1/1 sh a"},
		{"nothing after the colon", "## PC-S1-A\nverify:\n", "PC-S1-A 1/1 "},
		{"a dash inside parentheses", "## A (b \u2014 c) d \u2014 e\nverify: sh a\n", "A (b \u2014 c) d 1/1 sh a"},
		{"an id line under a prose title", "## A title\n`PC-S1-A` \u2014\nverify: sh a\n", "PC-S1-A 1/1 sh a"},
		{"a no-break space after the id", "## PC-S1-A\u00a0\nverify: sh a\n", "PC-S1-A 1/1 sh a"},
		{"a no-break space before verify", "## PC-S1-A\n\u00a0verify: sh a\n", "PC-S1-A 0/0 "},
		{"a carriage return at the line's end", "## PC-S1-A\r\nverify: sh a\r\n", "PC-S1-A 1/1 sh a"},
		{"a receipt above every entry", "verify: sh a\n## PC-S1-A\n", "PC-S1-A 0/0 "},
		{"no newline at the end", "## PC-S1-A\nverify: sh a", "PC-S1-A 1/1 sh a"},
	} {
		var got []string
		for _, r := range ledgerReceipts([]byte(c.doc), ledgerTestCloses(c.doc)) {
			got = append(got, fmt.Sprintf("%s %d/%d %s", r.Entry, r.Ord, r.Of, r.Text))
		}
		if g := strings.Join(got, "|"); g != c.want {
			t.Errorf("%s: %q, want %q", c.name, g, c.want)
		}
	}
}

func TestLedgerDirective(t *testing.T) {
	basetest.Beside(t)
	for text, want := range map[string][2]string{
		"sh a b":                 {"sh", "a b"},
		"**theirs_has** p \"x\"": {"theirs_has", "p \"x\""},
		"manual":                 {"manual", ""},
		"sh\ta":                  {"sh\ta", ""},
		"":                       {"", ""},
	} {
		if v, r := ledgerDirective(text); v != want[0] || r != want[1] {
			t.Errorf("%q: %q and %q, want %q", text, v, r, want)
		}
	}
}

func TestLedgerAnchorOf(t *testing.T) {
	basetest.Beside(t)
	for _, c := range []struct {
		rest, path string
		texts      []string
		bad        bool
	}{
		{`a/b.sh "x y"`, "a/b.sh", []string{"x y"}, false},
		{`a/b.sh "x" "y z"`, "a/b.sh", []string{"x", "y z"}, false},
		{`a/b.sh x`, "a/b.sh", []string{"x"}, false},
		{`a/b.sh`, "a/b.sh", nil, true},
		{`a/b.sh ""`, "a/b.sh", nil, true},
		{`a/b.sh "" ""`, "a/b.sh", nil, true},
		{``, "", nil, true},
		{`a\_b.sh "x"`, `a\_b.sh`, []string{"x"}, true},
		{"a/b.sh \"\\`x\"", "a/b.sh", []string{"\\`x"}, true},
	} {
		a, why := ledgerAnchorOf(c.rest)
		if a.Path != c.path || !slices.Equal(a.Texts, c.texts) || (why != "") != c.bad {
			t.Errorf("%q: %q %q, %q", c.rest, a.Path, a.Texts, why)
		}
	}
}

func TestLedgerJudgeAnchor(t *testing.T) {
	basetest.Beside(t)
	for _, c := range []struct {
		name, verb, texts, base, theirs string
		want                            ledgerAnchorVerdict
		near                            string
	}{
		{"has: fixed", ledgerVerbHas, `"old"`, "old", "new", ledgerAnchorClosed, ""},
		{"has: in both", ledgerVerbHas, `"old"`, "old", "old", ledgerAnchorUndecided, ""},
		{"has: only at theirs", ledgerVerbHas, `"old"`, "", "old", ledgerAnchorLive, ""},
		{"has: in neither", ledgerVerbHas, `"old"`, "x", "x", ledgerAnchorVacuous, ""},
		{"lacks: absorbed", ledgerVerbLacks, `"new"`, "old", "new", ledgerAnchorClosed, ""},
		{"lacks: in both", ledgerVerbLacks, `"new"`, "new", "new", ledgerAnchorVacuous, ""},
		{"lacks: taken out", ledgerVerbLacks, `"new"`, "new", "", ledgerAnchorLive, ""},
		{"lacks: in neither", ledgerVerbLacks, `"new"`, "x", "x", ledgerAnchorNowhere, ""},
		{"lacks: one of two texts", ledgerVerbLacks, `"new" "more"`, "x", "new", ledgerAnchorNowhere, ""},
		{"lacks: both texts", ledgerVerbLacks, `"new" "more"`, "new", "new more", ledgerAnchorClosed, ""},
		{"lacks: other spelling", ledgerVerbLacks, `"skill_commit:"`, "x", "skill-commit = 1", ledgerAnchorNearMiss, "skill-commit"},
		{"lacks: other spelling at base too", ledgerVerbLacks, `"a_b"`, "a-b", "a-b", ledgerAnchorNowhere, ""},
	} {
		a, why := ledgerAnchorOf("p " + c.texts)
		if why != "" {
			t.Fatalf("%s: %s", c.name, why)
		}
		if got, near := ledgerJudgeAnchor(c.verb, a, c.base, c.theirs); got != c.want || near != c.near {
			t.Errorf("%s: %d %q, want %d %q", c.name, got, near, c.want, c.near)
		}
	}
}
