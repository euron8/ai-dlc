package release

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"ai-dlc/internal/base"
)

const (
	scoreExt  = backlogScoreScriptExt
	scoreNbsp = "\u00a0"
	scoreE    = "\u00e9"
)

func TestBacklogScoreTokens(t *testing.T) {
	for _, c := range []struct {
		line string
		want []string
	}{
		{`grep -q 'needle' a/b`, []string{"needle"}},
		{`grep -q "needle" a/b`, []string{"needle"}},
		{`grep -q needle a/b`, nil},
		{`grep -q "$x" a/b`, nil},
		{"grep -q \"`x`\" a/b", nil},
		{`grep -q '$x' a/b`, []string{"$x"}},
		{`grep -q '^needle$' a/b`, []string{"needle"}},
		{`grep -q '^$' a/b`, nil},
		{`grep -q nee'dle' a/b`, nil},
		{`grep -q 'nee''dle' a/b`, []string{"needle"}},
		{`n="$(grep -c 'tok' "$V")"; [ "$n" -gt 0 ]`, []string{"tok"}},
		{`n=$(grep -c "tok" a/b)`, []string{"tok"}},
		{`/usr/bin/egrep -e 'one' a/b | fgrep -- 'two'`, []string{"one", "two"}},
		{`./e-grep 'one' a/b`, nil},
		{`grep -f 'pats' a/b`, nil},
		{`grep -qf 'pats' a/b`, nil},
		{`grep -qe 'one' a/b`, []string{"one"}},
		{`grep -qe one a/b`, nil},
		{`grep --include=x -q 'one' a/b; grep 'one' c/d`, []string{"one"}},
		{`Grep -q 'one' a/b`, nil},
		{`grep` + scoreNbsp + `-q 'one' a/b`, nil},
		{"grep\t-q\t'one' a/b", []string{"one"}},
		{"grep -q '" + scoreE + "t" + scoreE + "' a/b", []string{scoreE + "t" + scoreE}},
		{`grep -q "a\` + scoreE + `b" a/b`, []string{"a" + scoreE + "b"}},
		{`grep -q 'open`, nil},
		{`grep -q 'x\'`, []string{`x\`}},
		{`(grep -q 'one' a/b)&&{ grep 'two' c; }`, []string{"one", "two"}},
	} {
		if got := backlogScoreTokens(c.line); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %q, want %q", c.line, got, c.want)
		}
	}
}

func TestBacklogScorePaths(t *testing.T) {
	for _, c := range []struct {
		line string
		want []string
	}{
		{`grep x core/a.txt core/a.txt b/c`, []string{"b/c", "core/a.txt"}},
		{`grep x plain /abs/path $d/x`, nil},
		{`cat "a/b",c/*.txt`, []string{"a/b", "c/"}},
		{"cat a/" + scoreE + "b/c", []string{"a/", "b/c"}},
		{"cat a/b" + scoreNbsp + "c/d\r", []string{"a/b", "c/d"}},
	} {
		if got := backlogScorePaths(c.line); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%q: %q, want %q", c.line, got, c.want)
		}
	}
	for p, want := range map[string]bool{"a/b.json": true, "a/b.yml": true, "a/b.yaml": true, "a/b.JSON": false, "a/json": false} {
		if backlogScoreStructured(p) != want {
			t.Errorf("structured %s: want %t", p, want)
		}
	}
}

func TestBacklogScoreScripts(t *testing.T) {
	a, b := "s/a"+scoreExt, "s/b"+scoreExt
	for _, c := range []struct {
		line string
		want []string
	}{
		{"bash " + a, []string{a}},
		{" bash\t" + a + " --x=1 y ", []string{a}},
		{"bash " + a + " && bash " + b, []string{a, b}},
		{"bash " + a + " && true", nil},
		{"bash " + a + "; true", nil},
		{"bash " + a + " || true", nil},
		{"bash -e " + a, nil},
		{"bash /" + a, nil},
		{"bash s/../" + a, nil},
		{"bash s/..a/x" + scoreExt, []string{"s/..a/x" + scoreExt}},
		{"bash " + a + " 'q'", nil},
		{"bash " + a + "\r", nil},
		{"bash" + scoreNbsp + a, nil},
		{"bash s/" + scoreE + scoreExt, nil},
		{"bash s/a.txt", nil},
		{"Bash " + a, nil},
	} {
		if got := backlogScoreScripts(c.line); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%q: %q, want %q", c.line, got, c.want)
		}
	}
}

func TestBacklogScoreDriverOps(t *testing.T) {
	type op = backlogScoreDriver
	for _, c := range []struct {
		line string
		want []op
	}{
		{"bash a/x y", []op{{false, "a/x"}}},
		{"bash -e a/x", []op{{true, "a/x"}}},
		{"bash -o pipefail --norc a/x", []op{{true, "a/x"}}},
		{"bash a/x && bash -e b/y && cd c && bash d/z", []op{{false, "a/x"}, {true, "b/y"}}},
		{"cd c && bash a/x", nil},
		{"bash", nil},
		{"bash -o", nil},
		{"bash -e", nil},
		{"bash /a/x", nil},
		{"bash a/x > out", nil},
		{"bash -\u00e9 a/x", nil},
		{"bash" + scoreNbsp + "a/x", nil},
		{"bash a/x\r", nil},
	} {
		if got := backlogScoreDriverOps(c.line); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%q: %v, want %v", c.line, got, c.want)
		}
	}
	gone := "bash: a/x: No such file or directory"
	for text, want := range map[string]bool{
		gone:                                     true,
		"first\n" + gone + "\n":                  true,
		gone + "\r\n":                            false,
		"x " + gone:                              false,
		"bash: a/y: No such file or directory\n": false,
		"":                                       false,
	} {
		if backlogScoreMissing("a/x", []byte(text)) != want {
			t.Errorf("missing %q: want %t", text, want)
		}
	}
	for p, want := range map[string]string{"./a//x": "a/x", "a/x": "a/x", "a/../x": "", ".": "", "a/..x": "a/..x"} {
		if got, ok := backlogScoreTreePath(p); got != want || ok != (want != "") {
			t.Errorf("tree path %s: %q %t", p, got, ok)
		}
	}
}

func TestBacklogScoreNoAnswer(t *testing.T) {
	own := backlogReceiptName + ": line 1: nope: command not found\n"
	for _, c := range []struct {
		exit   int
		stderr string
		none   bool
	}{
		{9, "", true}, {126, "", true}, {128, "", true}, {143, "", true}, {-1, "", true},
		{0, own, false}, {1, "", false}, {2, "", false}, {8, own, false}, {10, "", false}, {125, "", false}, {127, "", false},
		{1, own, true}, {2, own, true}, {127, own, true}, {1, "bash: line 1: nope: command not found\n", false},
	} {
		if got := backlogScoreNoAnswer(c.exit, []byte(c.stderr)); (got != "") != c.none {
			t.Errorf("exit %d %q: %q", c.exit, c.stderr, got)
		}
	}
}

// ruleLines is the rules of findings with their lines, in order.
func ruleLines(f []base.Finding) string {
	var out []string
	for _, x := range f {
		out = append(out, fmt.Sprintf("%s:%d", x.Rule, x.Line))
	}
	return strings.Join(out, " ")
}

func TestBacklogScoreSort(t *testing.T) {
	sortOf := func(doc string) backlogScoreOpen {
		return backlogScoreSort("led", backlogParse([]byte(doc), "1.5.0"), BacklogDeclaredEmpty([]byte(doc)))
	}
	for _, c := range []struct {
		name, body                    string
		live, manual, anchored, shell int
		found                         string
	}{
		{"manual", "verify: manual\n", 1, 1, 0, 0, ""},
		{"manual with a reason", "verify: manual by hand\n", 1, 1, 0, 0, ""},
		{"manual with a stop", "verify: manual.\n", 1, 0, 0, 0, "R2:1"},
		{"manual with a no-break space", "verify: manual" + scoreNbsp + "x\n", 1, 0, 0, 0, "R2:1"},
		{"manual with a carriage return", "verify: manual\r\n", 1, 0, 0, 0, "R2:1"},
		{"manual in capitals", "verify: Manual\n", 1, 0, 0, 0, "R2:1"},
		{"shell", "verify: sh true\n", 1, 0, 0, 1, ""},
		{"shell behind a tab", "verify:\tsh true\n", 1, 0, 0, 1, ""},
		{"shell, tab after the word", "verify: sh\ttrue\n", 1, 0, 0, 0, "R2:1"},
		{"empty shell", "verify: sh\n", 1, 0, 0, 1, ""},
		{"empty shell with a space", "verify: sh \n", 1, 0, 0, 1, ""},
		{"has", "verify: has VERSION \"1\"\n", 1, 0, 1, 0, ""},
		{"lacks", "verify: lacks VERSION \"1\"\n", 1, 0, 1, 0, ""},
		{"has with no anchor", "verify: has VERSION\n", 1, 0, 0, 0, "R2:1"},
		{"none", "text\n", 1, 0, 0, 0, "R2:1"},
		{"fenced", "```\nverify: sh true\n```\n", 1, 0, 0, 0, "R2:1"},
		{"below a section", "text\n## Notes\nverify: sh false\n", 1, 0, 0, 0, "R2:1"},
		{"partial", "verify: manual\n**PARTIAL (v1.5.0).** x\n", 1, 1, 0, 0, ""},
		{"closed", "verify: sh false\n**LANDED (v1.5.0).** x\n", 0, 0, 0, 0, ""},
		{"closed for a later release", "verify: sh false\n**LANDED (v1.6.0).** x\n", 0, 0, 0, 0, ""},
		{"closed for the placeholder", "verify: sh false\n**LANDED (v" + backlogPlaceholder + ").** x\n", 0, 0, 0, 0, ""},
		{"a close line in a fence", "verify: sh false\n```\n**LANDED (v1.5.0).** x\n```\n", 0, 0, 0, 0, "R2:1"},
		{"a close line below a section", "verify: manual\n## Notes\n**LANDED (v1.5.0).** x\n", 0, 0, 0, 0, "R2:1"},
		{"a close line with no version", "verify: manual\n**LANDED (vfoo).** x\n", 0, 0, 0, 0, "R2:1"},
		{"a close line after a space", "verify: manual\n **LANDED (v1.5.0).** x\n", 1, 1, 0, 0, ""},
	} {
		o := sortOf("## BL-1 " + dash + " t\n" + c.body)
		if o.Live != c.live || o.Manual != c.manual || o.Anchored != c.anchored || len(o.Shell) != c.shell || ruleLines(o.Findings) != c.found {
			t.Errorf("%s: live %d manual %d anchored %d shell %d findings %v", c.name, o.Live, o.Manual, o.Anchored, len(o.Shell), o.Findings)
		}
	}
	if o := sortOf("# Backlog\n\n" + BacklogEmptyMarker + "\n"); !o.Empty || o.Live != 0 {
		t.Errorf("declared empty: %+v", o)
	}
}

func TestBacklogScoreJudge(t *testing.T) {
	rows := func(classes ...string) []backlogScoreRow {
		var out []backlogScoreRow
		for i, c := range classes {
			r := backlogScoreRow{Class: c, Label: "BL-" + itoa(i+1), Line: i + 1, Detail: "d"}
			if c == "CANNOT" {
				r.Class, r.Cannot = backlogScoreOutside, "why"
			}
			out = append(out, r)
		}
		return out
	}
	const (
		pc, bound, form, pass, drv = backlogScoreProse, backlogScoreBound, backlogScoreFormat, backlogScorePassing, backlogScoreScript
		unsc, unsd, unsb, oop, uns = backlogScoreUnscorable, backlogScoreUnseeded, backlogScoreUnseedable, backlogScoreOutside, backlogScoreUnstable
	)
	lim := backlogLimits{ProseClosable: 1, Unscorable: 2, OutOfPopulation: 1, Unstable: 0, CannotMeasure: 0, MinEntries: 1}
	for _, c := range []struct {
		name string
		rows []backlogScoreRow
		want string
	}{
		{"bound", rows(bound), ""},
		{"format-sensitive is scored", rows(form), ""},
		{"prose at the ceiling", rows(pc, bound), ""},
		{"prose one over", rows(pc, bound, pc), "R2:1 R2:3"},
		{"unscorable at the ceiling, both kinds", rows(unsc, bound, unsd), ""},
		{"unscorable one over", rows(unsc, bound, unsd, unsc), "R3:1 R3:3 R3:4"},
		{"one that cannot be seeded", rows(bound, unsb), "R3:2"},
		{"outside at the ceiling", rows(oop, bound), ""},
		{"outside one over", rows(oop, bound, oop), "R4:1 R4:3"},
		{"unstable one over", rows(uns, bound), "R6:1"},
		{"cannot measure one over", rows(bound, "CANNOT"), "R7:2"},
		{"only a script", rows(drv), ""},
		{"only a passing one", rows(pass), ""},
		{"a script and one outside", rows(drv, oop), ""},
		{"a script and one unscorable", rows(drv, unsc), "R2:0"},
		{"a passing one and one unscorable", rows(pass, unsc), "R2:0"},
		{"only one unscorable", rows(unsc), "R2:0"},
		{"only one outside", rows(oop), "R2:0"},
	} {
		f, notes := backlogScoreJudge("led", backlogScoreOpen{Live: len(c.rows)}, c.rows, lim)
		if ruleLines(f) != c.want {
			t.Errorf("%s: %q, want %q", c.name, ruleLines(f), c.want)
		}
		if len(notes) != 1+len(c.rows) {
			t.Errorf("%s: notes %q", c.name, notes)
		}
	}
	loose := lim
	loose.CannotMeasure, loose.Unstable = 1, 1
	if f, _ := backlogScoreJudge("led", backlogScoreOpen{Live: 3}, rows("CANNOT", bound, uns), loose); len(f) != 0 {
		t.Errorf("at the raised ceilings: %v", f)
	}
	for _, c := range []struct {
		live, min int
		empty     bool
		want      string
	}{
		{0, 1, false, "R2:0"}, {0, 0, false, "R2:0"}, {0, 1, true, ""}, {1, 1, false, ""}, {1, 2, false, "R2:0"}, {2, 2, false, ""},
	} {
		l := lim
		l.MinEntries = c.min
		f, notes := backlogScoreJudge("led", backlogScoreOpen{Live: c.live, Manual: c.live, Empty: c.empty}, nil, l)
		if ruleLines(f) != c.want || len(notes) != 2 {
			t.Errorf("live %d of %d, empty %t: %q %q", c.live, c.min, c.empty, ruleLines(f), notes)
		}
	}
}

func TestBacklogScoreMembers(t *testing.T) {
	doc := func(parts ...string) backlogDoc { return backlogParse([]byte(strings.Join(parts, "")), "1.5.0") }
	open := entry("1", "verify: sh true")
	shut := entry("1", "verify: sh true\n**LANDED (v1.5.0).** ok")
	fenced := entry("1", "verify: sh true\n```\n**LANDED (v1.5.0).** ok\n```")
	other := entry("2", "verify: sh false\n**LANDED (v1.4.0).** ok")
	none := doc()
	for _, c := range []struct {
		name           string
		led, was, a, b backlogDoc
		want           string
	}{
		{"nothing closed", doc(open), doc(open), none, none, ""},
		{"closed in the ledger", doc(shut, other), doc(open, other), none, none, "BL-1 led"},
		{"filed and closed", doc(shut), none, none, none, "BL-1 led"},
		{"closed before", doc(shut), doc(shut), none, none, ""},
		{"closed before, text added since", doc(shut + "more\n"), doc(shut), none, none, ""},
		{"a fenced close line is new", doc(fenced), doc(open), none, none, "BL-1 led"},
		{"a fenced close line made real", doc(shut), doc(fenced), none, none, "BL-1 led"},
		{"a fenced close line unchanged", doc(fenced), doc(fenced), none, none, ""},
		{"a second entry of one label", doc(shut, entry("1", "verify: sh false\n**LANDED (v1.5.0).** b")), doc(shut), none, none, "BL-1 led"},
		{"moved", doc(), doc(shut), doc(other, shut), doc(other), "BL-1 arch"},
		{"moved and never closed", doc(), doc(open), doc(open), none, "BL-1 arch"},
		{"archived heading reworded", none, none, doc(other + "more\n"), doc(other), ""},
		{"closed and moved, one receipt", doc(shut), doc(open), doc(shut), none, "BL-1 led"},
		{"closed and moved, two receipts", doc(shut), doc(open), doc(entry("1", "verify: sh false")), none, "BL-1 led BL-1 arch"},
	} {
		var got []string
		for _, m := range backlogScoreMembers(c.led, c.was, c.a, c.b, "led", "arch") {
			got = append(got, m.Entry.Label+" "+m.Path)
		}
		if strings.Join(got, " ") != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

func TestBacklogConfigHeld(t *testing.T) {
	const kept = "core.hookspath\n/x\x00branch.autosetupmerge\nfalse\x00core.bare\x00remote.branch.a.url\nu\x00"
	const on = "branch.on.it.remote\norigin\x00"
	const other = "branch.on.remote\norigin\x00branch.on.it.x.merge\nrefs/heads/branch.on.it.y\x00branch.bare.rebase\x00"
	for _, c := range []struct{ name, list, branch, want string }{
		{"on a branch", kept + other + on, "on.it", kept + on},
		{"on none", other + kept + on, "", kept},
		{"empty", "", "on.it", ""},
	} {
		if got := backlogConfigHeld(c.list, c.branch); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}
