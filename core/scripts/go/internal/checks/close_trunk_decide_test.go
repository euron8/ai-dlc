package checks

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"ai-dlc/internal/record"
)

func TestCloseTrunkCompile(t *testing.T) {
	for _, c := range []struct {
		pattern, line string
		want          bool
	}{
		{`^docs/`, "docs/a", true},
		{`^docs/`, "x/docs/a", false},
		{`(^|/)docs/`, "x/docs/a", true},
		{`\.md$`, "a.md", true},
		{`\.md$`, "a.md\r", false},
		{`[[:space:]]x`, "\tx", true},
		{`[[:space:]]x`, "\u00a0x", false},
		{`^a{2,3}$`, "aaa", true},
		{`^a{2}$`, "aaa", false},
		{`^a{2,}$`, "aaaaa", true},
		{`[]a]b`, "]b", true},
		{`[a-]b`, "-b", true},
		{`[^[:digit:]_]z`, "_z", false},
		{`^[\.]$`, `\`, true},
		{`(foo|bar)$`, "a bar", true},
		{`Café x`, "Café x", true},
		{`a]b}`, "a]b}", true},
		{`foo$|^bar`, "bar x", true},
		{`.`, "x", true},
	} {
		p, why := closeTrunkCompile(c.pattern)
		if why != "" {
			t.Errorf("%q: %s", c.pattern, why)
			continue
		}
		if got := p.Match(c.line); got != c.want {
			t.Errorf("%q on %q: %v", c.pattern, c.line, got)
		}
	}
	for _, bad := range []string{
		``, `-a`, `a\`, `\d+`, `\bx`, `\<x`, `\>`, "a\\é", `(?:a)`, "(?" + "i)a", `a*?`, `a**`, `a+{2}`, `(a|)`, `(|a)`,
		`a||b`, `|a`, `a|`, `()`, `*a`, `(*a)`, `a^b`, `x(^a|b)`, `a$b`, `(a$|b)c`, `(^a)*b`, `^*a`, `a{`, `a{,3}`,
		`a{3,2}`, `a{256}`, `a{x}`, `a)`, `(a`, `[a`, `[[.a.]]`, `[[=a=]]`, `[[:<:]]x`, `[[:word:]]`, `[\d]`, `[é]`,
		`[z-a]`, `[a-c-e]`, `[!-[:digit:]]`, `[[:digit:]-z]`, "é+", "a\x01", "a\nb", "\xff",
	} {
		if _, why := closeTrunkCompile(bad); why == "" {
			t.Errorf("%q was taken", bad)
		}
	}
}

func TestCloseTrunkCaptureText(t *testing.T) {
	for _, c := range []struct {
		pattern, line, want string // want: "-" for no match
	}{
		{`^docs/s([0-9]+)/r\.md$`, "docs/s168/r.md", "168"},
		{`^docs/s([0-9]+)/r\.md$`, "docs/s/r.md", "-"},
		{`^d/s([0-9]+)/r$`, "d/s7/r", "7"},
		{`^docs/([a-z0-9-]+)/.*$`, "docs/a-1/b/c", "a-1"},
		{`^docs/([a-z0-9-]+)/(x|xy)*$`, "docs/a-1/xyx", "a-1"},
		{`^d/(.*)$`, "d/a/b", "a/b"},
		{`^d/(.*)/r$`, "d/a/r/r", "a/r"},
		{`^.*/s([0-9]+)/r$`, "x/s1/s22/r", "22"},
		{`^d/(a|ab)/r$`, "d/ab/r", "ab"},
		{`^(z(b)|(c))$`, "c", "c"},
		{`^d/([a-z]?[0-9]{2,3})/.*$`, "d/x123/4", "x123"},
		{`^s?([0-9]+)\.md$`, "s12.md", "12"},
		{`^d/([a-z]{2})[a-z]*$`, "d/abc", "ab"},
	} {
		p, why := closeTrunkCompile(c.pattern)
		if why != "" || !p.Settled {
			t.Errorf("%q: %q, settled %v", c.pattern, why, p.Settled)
			continue
		}
		got, hit := p.First(c.line)
		if !hit {
			got = "-"
		}
		if got != c.want {
			t.Errorf("%q on %q: %q, want %q", c.pattern, c.line, got, c.want)
		}
	}
	for _, bad := range []string{
		`^docs/(s?(s[0-9]+)?)(.*)$`, `^(a?(ab)?)(b?.*)$`, `^([a-z]?([a-z][0-9])?)(.*)$`,
		`^(a|ab)(c|bcd)$`, `^(x|xy)(y|z)?$`, `^d/(a)?$`, `^d/(a)+$`, `^([a-z]+)[a-z0-9]*$`, `^([a-z]*)-?[a-z]*$`,
		`^a?([ab]*)b*$`, `^.*([0-9]+).*$`, `^(.*)/.*$`, `^([a-z]{1,2})[a-z]*$`, `^(a)$|^b$`, `^[a-z]*([a-z0-9]+)/r$`,
	} {
		p, why := closeTrunkCompile(bad)
		if why != "" || p.Settled {
			t.Errorf("%q: %q, settled %v", bad, why, p.Settled)
		}
		tax := closeTrunkTaxonomyOf(closeTrunkFenced("class: a\npaths: x\ncapture: n " + bad + "\nvalidator: v {n}"))
		if len(tax.Unusable) != 1 || len(tax.Errs) != 0 || !strings.Contains(tax.Unusable[0], "'"+bad+"'") {
			t.Errorf("%q: %q %q", bad, tax.Unusable, tax.Errs)
		}
	}
}

// A named class is asked about ASCII text alone, and a . or a bracket about valid UTF-8 alone.
func TestCloseTrunkUnread(t *testing.T) {
	const no = "unread"
	for _, c := range []struct{ pattern, line, want string }{
		{`^\+[^[:punct:]]$`, "+\u2014", no},
		{`[^[:space:]]`, "\u00a0", no},
		{`[^[:upper:]]`, "É", no},
		{`[^[:graph:]]`, "é", no},
		{`[^[:cntrl:]]`, "\u0085", no},
		{`[^[:alpha:]]`, "é", no},
		{`[^[:print:]]`, "é", no},
		{`[^[:alnum:]]`, "é", no},
		{`x[[:digit:]]`, "x1 é", no},
		{`^\+[^[:punct:]]$`, "+a", "yes"},
		{`^\+[^[:punct:]]$`, "+-", "no"},
		{`^x.$`, "x\xe9", no},
		{`^x[^a]$`, "x\xe9", no},
		{`x[a]`, "xa\xff", no},
		{`^xa`, "xa\xff", "yes"},
		{`^x.$`, "xé", "yes"},
		{`^x[^a]$`, "xé", "yes"},
		{`^x[a]$`, "xé", "no"},
	} {
		p, why := closeTrunkCompile(c.pattern)
		if why != "" {
			t.Fatalf("%q: %s", c.pattern, why)
		}
		got := no
		if p.Unread(c.line) == "" {
			got = map[bool]string{true: "yes", false: "no"}[p.Match(c.line)]
		}
		if got != c.want {
			t.Errorf("%q on %q: %s, want %s", c.pattern, c.line, got, c.want)
		}
	}
	tax := closeTrunkTaxonomyOf(closeTrunkFenced("class: a\npaths: ^d/\nadded: [[:digit:]]\nvalidator: none\nclass: b\npaths: .\ncapture: n ^([[:alpha:]]+)$\nvalidator: v {n}"))
	if i, cannot := closeTrunkResolve(tax.Classes, []string{"d/x"}, []string{"+é"}); i != 0 || cannot != "" {
		t.Errorf("a class another text matches: %d %q", i, cannot)
	}
	if i, cannot := closeTrunkResolve(tax.Classes, []string{"q"}, []string{"+é"}); i != -1 || !strings.Contains(cannot, "class 'a'") {
		t.Errorf("a class nothing matches for certain: %d %q", i, cannot)
	}
	if lines, whys, cannot := closeTrunkFill(tax.Classes[1], []string{"v {n}"}, []string{"a", "é"}); lines != nil || whys != nil || cannot == "" {
		t.Errorf("a capture: %q %q %q", lines, whys, cannot)
	}
}

func TestCloseTrunkTemporaryName(t *testing.T) {
	for in, want := range map[string]bool{
		"/tmp/" + closeTrunkTemp + "ab": true, "/tmp/" + closeTrunkTemp: false, "/tmp/x": false, "": false, "/": false,
		closeTrunkTemp + "ab": false, "/a\n/" + closeTrunkTemp + "ab": false, "/" + closeTrunkTemp + "ab/x": false,
	} {
		if closeTrunkTempOK(in) != want {
			t.Errorf("%q", in)
		}
	}
	if got := closeTrunkAbove("/a/b"); !reflect.DeepEqual(got, []string{"/a/b", "/a", "/"}) {
		t.Errorf("%q", got)
	}
	if got := closeTrunkKeepOut("/l", "/m/.git"); !reflect.DeepEqual(got, []string{"/l", "/m/.git", "/m"}) {
		t.Errorf("%q", got)
	}
	if got := closeTrunkKeepOut("/l", "/m/b.git"); !reflect.DeepEqual(got, []string{"/l", "/m/b.git"}) {
		t.Errorf("%q", got)
	}
}

func closeTrunkFenced(lines string) string { return "text\n```\n" + lines + "\n```\nclass: outside\n" }

func TestCloseTrunkTaxonomyErrors(t *testing.T) {
	const ok = "class: a\npaths: ^a/\nvalidator: none"
	entry := closeTrunkEntry
	for _, c := range []struct {
		label, block, want string // want: part of the one error; "" for none
	}{
		{"good", ok, ""},
		{"comments and blanks", "# c\n\n  " + ok, ""},
		{"no name", ok + "\nclass:", "declares no name"},
		{"twice", ok + "\n" + ok, "declared twice"},
		{"a near name", ok + "\nclass: A\npaths: x\nvalidator: none", ""},
		{"before a class", "paths: x\n" + ok, "before any 'class:' line"},
		{"empty value", ok + "\nadded:", "empty 'added:' value"},
		{"a no-break space for a name", ok + "\nclass: \u00a0", "declares no name"},
		{"a wide space for a pattern", ok + "\npaths: \u3000", "empty 'paths:' value"},
		{"a line separator for a pattern", ok + "\nadded: \u2028", "empty 'added:' value"},
		{"a no-break space for a capture", ok + "\ncapture: \u00a0 \u3000", "empty 'capture:' value"},
		{"a no-break space for a validator", ok + "\nvalidator: \u00a0", "empty 'validator:' value"},
		{"empty validator", ok + "\nvalidator:", "empty 'validator:' value"},
		{"unknown key", ok + "\npath: x", "unknown key 'path'"},
		{"a key in capitals", ok + "\nPaths: x", "unknown key 'Paths'"},
		{"a key and a no-break space", ok + "\npaths\u00a0: x", "unknown key"},
		{"no colon", ok + "\nvalidator", "has no key"},
		{"no pattern at all", "class: a\nvalidator: none", "neither 'paths:' nor 'added:'"},
		{"added alone", "class: a\nadded: x\nvalidator: none", ""},
		{"owes nothing said", "class: a\npaths: x", "declares no 'validator:'"},
		{"no classes", "# only\nnone\nnone", "has no key"},
		{"capture", ok + "\ncapture: n ^a/(.*)$\nvalidator: v {n}", ""},
		{"capture, no pattern", ok + "\ncapture: n", "no pattern after it"},
		{"capture, a tab for the blank", ok + "\ncapture: n\t^a/(.*)$", "no pattern after it"},
		{"capture name", ok + "\ncapture: 1n ^a/(.*)$", "capture name '1n'"},
		{"capture name outside ASCII", ok + "\ncapture: é ^a/(.*)$", "capture name"},
		{"capture, no ^", ok + "\ncapture: n a/(.*)$", "not anchored"},
		{"capture, no $", ok + "\ncapture: n ^a/(.*)", "not anchored"},
		{"capture, an escaped $", ok + "\ncapture: n ^a/(.*)\\$", "not anchored"},
		{"capture, one alternative loose", ok + "\ncapture: n ^(a)|b$", "not anchored"},
		{"capture, no group", ok + "\ncapture: n ^a/x$", "no group"},
		{"capture, an escaped group", ok + "\ncapture: n ^a/\\(x\\)$", "no group"},
		{"capture, a group sign in brackets", ok + "\ncapture: n ^a/[(]$", "no group"},
		{"capture twice", ok + "\ncapture: n ^a/(.*)$\ncapture: n ^b/(.*)$\nvalidator: v {n}", "'n' twice"},
		{"capture, every mark", ok + "\ncapture: n ^(/#%,@=\\+~:;!\\|)$", "every one of the characters"},
		{"capture nobody reads", ok + "\ncapture: n ^a/(.*)$", "no validator: names {n}"},
		{"a name nobody supplies", ok + "\nvalidator: v {n} {n}", "no 'capture: n'"},
		{"not a name", ok + "\nvalidator: v {1} {}", ""},
		{"our line", ok + "\nvalidator: " + entry + " check ci-gates a/b-c.d", ""},
		{"our line, quoted", ok + "\nvalidator: " + entry + " check ci-gates 'a'", "more than plain words"},
		{"our line, two commands", ok + "\nvalidator: " + entry + " check ci-gates; true", "more than plain words"},
		{"our line, braces", ok + "\nvalidator: " + entry + " check {a,b}", "more than plain words"},
		{"their line, two commands", ok + "\nvalidator: x; y", ""},
	} {
		tax := closeTrunkTaxonomyOf(closeTrunkFenced(c.block))
		if len(tax.Unusable) != 0 {
			t.Errorf("%s: %q", c.label, tax.Unusable)
		}
		if c.want == "" {
			if len(tax.Errs) != 0 {
				t.Errorf("%s: %q", c.label, tax.Errs)
			}
			continue
		}
		if len(tax.Errs) == 0 || !strings.Contains(strings.Join(tax.Errs, "\n"), c.want) {
			t.Errorf("%s: %q, want %q", c.label, tax.Errs, c.want)
		}
	}
	for _, l := range []string{"paths: \\d", "added: a**", "capture: n ^(a|)$\nvalidator: {n}"} {
		if tax := closeTrunkTaxonomyOf(closeTrunkFenced(ok + "\n" + l)); len(tax.Unusable) != 1 || len(tax.Errs) != 0 {
			t.Errorf("%s: %q %q", l, tax.Unusable, tax.Errs)
		}
	}
	if tax := closeTrunkTaxonomyOf("class: a\n"); tax.Block || len(tax.Errs) != 0 {
		t.Errorf("no fence: %+v", tax)
	}
	if tax := closeTrunkTaxonomyOf(closeTrunkFenced(" none ")); !tax.None || !tax.Block {
		t.Errorf("none: %+v", tax)
	}
	if tax := closeTrunkTaxonomyOf(closeTrunkFenced("None")); tax.None || len(tax.Errs) == 0 {
		t.Errorf("None: %+v", tax)
	}
}

// Each key the parser knows fills its own part of a class, and a key it does not know is a declaration error.
func TestCloseTrunkClassKeys(t *testing.T) {
	fills := map[string]func(c closeTrunkClass) bool{
		"class":     func(c closeTrunkClass) bool { return c.Name == "^(x)$" },
		"paths":     func(c closeTrunkClass) bool { return len(c.Paths) == 1 && len(c.Added) == 0 },
		"added":     func(c closeTrunkClass) bool { return len(c.Added) == 1 && len(c.Paths) == 0 },
		"capture":   func(c closeTrunkClass) bool { return len(c.Captures) == 1 },
		"validator": func(c closeTrunkClass) bool { return len(c.Validators) == 1 },
	}
	keys := CloseTrunkClassKeys()
	if len(keys) != len(fills) {
		t.Errorf("%d keys, want %d", len(keys), len(fills))
	}
	for _, k := range keys {
		val := "^(x)$"
		if k == "capture" {
			val = "n " + val
		}
		tax := closeTrunkTaxonomyOf(closeTrunkFenced("class: a\n" + k + ": " + val))
		if fill := fills[k]; fill == nil || len(tax.Classes) == 0 || !fill(tax.Classes[len(tax.Classes)-1]) {
			t.Errorf("%s: %+v", k, tax)
		}
	}
	const all = "class:, paths:, added:, capture: and validator:"
	for _, line := range []string{"path: x", "no key"} {
		tax := closeTrunkTaxonomyOf(closeTrunkFenced("class: a\npaths: x\nvalidator: none\n" + line))
		if len(tax.Errs) != 1 || !strings.Contains(tax.Errs[0], all) {
			t.Errorf("%s: %q", line, tax.Errs)
		}
	}
}

func TestCloseTrunkClassFile(t *testing.T) {
	k := closeTrunkContractKey
	for in, want := range map[string]string{
		"a: b\n" + k + " \t.x/y.md \r\n" + k + " z\n": ".x/y.md",
		" " + k + " z\n":         "",
		k + "\n" + k + " z\n":    "",
		"#" + k + " z\n":         "",
		k + "\u00a0z\u3000\n":    "z",
		"x" + k + "\n" + k + "z": "z",
	} {
		if got := closeTrunkClassFile(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

func TestCloseTrunkResolve(t *testing.T) {
	tax := closeTrunkTaxonomyOf(closeTrunkFenced(strings.Join([]string{
		"class: first", "paths: ^docs/", "validator: none",
		"class: mark", "added: ^\\+MARK", "validator: none",
		"class: docs2", "paths: ^docs/x", "paths: ^src/", "validator: none",
	}, "\n")))
	if len(tax.Errs)+len(tax.Unusable) != 0 {
		t.Fatalf("%+v", tax)
	}
	for _, c := range []struct {
		label        string
		paths, added []string
		want         int
	}{
		{"the first declared wins", []string{"docs/x"}, nil, 0},
		{"an earlier class by its added line", []string{"src/a"}, []string{"+MARK"}, 1},
		{"the plus is part of the line", []string{"q"}, []string{"MARK"}, -1},
		{"a later pattern of one class", []string{"q", "src/a"}, []string{"+ MARK"}, 2},
		{"nothing changed", nil, nil, -1},
		{"no match", []string{"xdocs/"}, nil, -1},
	} {
		if got, cannot := closeTrunkResolve(tax.Classes, c.paths, c.added); got != c.want || cannot != "" {
			t.Errorf("%s: %d, want %d", c.label, got, c.want)
		}
	}
	if got := closeTrunkAdded("+++ b/x\n+a\n-b\n c\n+\n"); !reflect.DeepEqual(got, []string{"+a", "+"}) {
		t.Errorf("added: %q", got)
	}
}

func TestCloseTrunkFill(t *testing.T) {
	tax := closeTrunkTaxonomyOf(closeTrunkFenced("class: a\npaths: .\ncapture: n ^d/s(.*)/r$\nvalidator: v {n} {n}x\nvalidator: w"))
	if len(tax.Errs) != 0 {
		t.Fatal(tax.Errs)
	}
	c := tax.Classes[0]
	for _, r := range []struct {
		label string
		paths []string
		why   string
	}{
		{"one", []string{"d/s1.a_B-2/r", "q"}, ""},
		{"the same value twice", []string{"d/s1.a_B-2/r", "d/s1.a_B-2/r"}, ""},
		{"none", []string{"d/s1/rr"}, "from none of this commit's 1"},
		{"an empty value", []string{"d/s/r"}, "from none"},
		{"two", []string{"d/s1/r", "d/s2/r"}, "2 different values"},
		{"one and an empty one", []string{"d/s1/r", "d/s/r"}, "2 different values"},
		{"a shell character", []string{"d/s1;x/r"}, "outside"},
		{"a blank", []string{"d/s1 2/r"}, "outside"},
		{"a slash", []string{"d/s1/2/r"}, "outside"},
		{"a letter outside ASCII", []string{"d/sé/r"}, "outside"},
		{"a no-break space", []string{"d/s1\u00a0/r"}, "outside"},
	} {
		lines, whys, _ := closeTrunkFill(c, c.Validators, r.paths)
		if r.why == "" {
			if want := []string{"v 1.a_B-2 1.a_B-2x", "w"}; !reflect.DeepEqual(lines, want) || whys != nil {
				t.Errorf("%s: %q %q", r.label, lines, whys)
			}
		} else if len(whys) != 1 || !strings.Contains(whys[0], r.why) || lines != nil {
			t.Errorf("%s: %q %q", r.label, lines, whys)
		}
	}
	if lines, whys, _ := closeTrunkFill(c, []string{"w"}, nil); len(whys) != 0 || len(lines) != 1 {
		t.Errorf("a capture no line names was looked at: %q", whys)
	}
	if c.Validators[0] != "v {n} {n}x" {
		t.Errorf("the class was changed: %q", c.Validators)
	}
}

func TestCloseTrunkMarker(t *testing.T) {
	e, s := closeTrunkEntryFiles(), closeTrunkShellFiles()
	for _, c := range []struct {
		label string
		paths []string
		tree  string
		file  string
	}{
		{"entry only, installed", []string{e[0]}, "judge", ""},
		{"entry only, distribution", []string{e[1]}, "judge", ""},
		{"both", []string{e[0], s[0]}, "both", s[0]},
		{"both, one of each layout", []string{e[1], s[0]}, "both", s[0]},
		{"both, distribution", []string{s[1], e[1]}, "both", s[1]},
		{"shell only", []string{s[1]}, "shell", s[1]},
		{"neither", []string{"a", e[0] + "x", "x" + s[0]}, "neither", ""},
		{"nothing", nil, "neither", ""},
	} {
		if tree, file := closeTrunkMarker(c.paths); tree != c.tree || file != c.file {
			t.Errorf("%s: %s %q", c.label, tree, file)
		}
	}
	list := "100755 blob 0123\ta b\x00040000 tree 0123\t" + e[0] + "\x00120000 blob 1\tc\x00"
	if got := closeTrunkBlobs(list); !reflect.DeepEqual(got, []string{"a b", "c"}) {
		t.Errorf("blobs: %q", got)
	}
}

func TestCloseTrunkVerbOf(t *testing.T) {
	names := []string{"check ci-gates", CloseTrunkAuditVerb, CloseTrunkCommitsVerb}
	name, args, why := closeTrunkVerbOf(names, closeTrunkEntry+"  check\tci-gates a b")
	if name != "check ci-gates" || !reflect.DeepEqual(args, []string{"a", "b"}) || why != "" {
		t.Errorf("%q %q %q", name, args, why)
	}
	for _, l := range []string{"", " check", " check ci-gate", " check CI-gates", " " + CloseTrunkAuditVerb, " " + CloseTrunkCommitsVerb + " x"} {
		if name, _, why := closeTrunkVerbOf(names, closeTrunkEntry+l); name != "" || why == "" {
			t.Errorf("%q: %q %q", l, name, why)
		}
	}
	for l, want := range map[string]bool{closeTrunkEntry + "\tx": true, "\u00a0" + closeTrunkEntry: false, closeTrunkEntry + "x": false, "bash " + closeTrunkEntry: false} {
		if closeTrunkOurs(l) != want {
			t.Errorf("ours %q", l)
		}
	}
}

func TestCloseTrunkJudgeAndTally(t *testing.T) {
	why := []string{"x"}
	for _, c := range []struct {
		whys []string
		ours bool
		tree string
		want string
	}{
		{nil, false, "", closeTrunkClean},
		{why, false, "", closeTrunkFail},
		{nil, true, closeTrunkTreeJudge, closeTrunkClean},
		{why, true, closeTrunkTreeJudge, closeTrunkFail},
		{nil, true, closeTrunkTreeBoth, closeTrunkUnjudge},
		{nil, true, closeTrunkTreeShell, closeTrunkUnjudge},
		{nil, true, closeTrunkTreeNeither, closeTrunkUnjudge},
		{why, true, closeTrunkTreeBoth, closeTrunkFail},
	} {
		if got := closeTrunkJudge(c.whys, c.ours, c.tree); got != c.want {
			t.Errorf("%+v: %s", c, got)
		}
	}
	for _, c := range []struct {
		label   string
		t       closeTrunkTally
		outcome string
		exit    int
	}{
		{"clean", closeTrunkTally{Of: 1, Clean: 1}, closeTrunkPass, 0},
		{"finding", closeTrunkTally{Of: 3, Both: 1, Findings: 1}, closeTrunkFindings, 1},
		{"none judged", closeTrunkTally{Of: 1, Shell: 1}, closeTrunkNotJudged, 0},
		{"the project's lines alone were", closeTrunkTally{Of: 2, Neither: 1, Clean: 1}, closeTrunkNotJudged, 0},
		{"one judged", closeTrunkTally{Of: 2, Both: 1, Clean: 1, Judged: 1}, closeTrunkPass, 0},
		{"no commit", closeTrunkTally{}, closeTrunkEmptyRange, 0},
	} {
		if c.t.outcome() != c.outcome || c.t.exit() != c.exit {
			t.Errorf("%s: %s %d", c.label, c.t.outcome(), c.t.exit())
		}
	}
	var y closeTrunkTally
	y.add("a", closeTrunkUnjudge, true, closeTrunkTreeBoth, "f1")
	if stop := y.add("b", closeTrunkFail, true, closeTrunkTreeJudge, ""); !stop || y.mark() != "a" || y.FailedSha != "b" || y.Kept != "f1" || y.Judged != 1 {
		t.Errorf("%+v", y)
	}
}

const (
	closeTrunkShaA = "abcdef0123456789abcdef0123456789abcdef01"
	closeTrunkShaB = "bbcdef0123456789abcdef0123456789abcdef01"
)

func TestCloseTrunkSelect(t *testing.T) {
	entry := func(h, body string) string { return h + " HB-1\n" + body + "\n" }
	for _, c := range []struct {
		label, text string
		want        bool
	}{
		{"the whole id", entry("##", "commit "+closeTrunkShaA), true},
		{"seven digits", entry("###", "x abcdef0."), true},
		{"in the heading", "## abcdef01 failed\n", true},
		{"six digits", entry("##", "abcdef"), false},
		{"capitals", entry("##", "ABCDEF01"), false},
		{"another id", entry("##", closeTrunkShaB), false},
		{"not from its start", entry("##", "bcdef012"), false},
		{"longer than the id", entry("##", closeTrunkShaA+"0"), false},
		{"no entry", "abcdef01\n# T\nabcdef01\n", false},
		{"a first-level heading opens none", "# abcdef01\n", false},
		{"no blank after the marks", "##\u00a0abcdef01\n", false},
	} {
		got := closeTrunkSelect(c.text, closeTrunkShaA)
		if (got != "") != c.want || c.want && got != c.text {
			t.Errorf("%s: %q", c.label, got)
		}
	}
	two := "## one\nabcdef01\n#### sub\nmore\n"
	if got := closeTrunkSelect("intro\n"+two+"## two\nbbcdef01\n"+two, closeTrunkShaA); got != two+two {
		t.Errorf("%q", got)
	}
}

func TestCloseTrunkVariant(t *testing.T) {
	at := func(l string) string {
		return "# S\n## " + record.SnapshotSectionPosition + "\n" + l + "\n## Other\n- pipeline_variant: feature\n"
	}
	for in, want := range map[string]string{
		"- pipeline_variant: carry-over":                              "carry-over",
		"- **pipeline_variant:** carry-over (s9)":                     "carry-over",
		"- pipeline_variant: feature":                                 "feature",
		"- pipeline_variant: Carry-over":                              "Carry-over",
		"- pipeline_variant:":                                         "",
		"- pipeline_variant: `carry-over`":                            "",
		"- x: 1":                                                      "",
		"- pipeline_variant: carry-over\n- pipeline_variant: feature": "",
		"- pipeline_variant: carry-over\u00a0x":                       "carry-over",
		"- pipeline_variant: carry\u2010over":                         "carry",
	} {
		if got := closeTrunkVariant([]byte(at(in))); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

// Every outcome of one audit with every answer about an escalation, as one table.
func TestCloseTrunkAuditTable(t *testing.T) {
	find := closeTrunkRun{1, closeTrunkFindings, closeTrunkShaA}
	for _, c := range []struct {
		label   string
		run     closeTrunkRun
		round   int
		counts  closeTrunkCounts
		next    int
		exit    int
		outcome string
	}{
		{"pass", closeTrunkRun{0, closeTrunkPass, ""}, 1, closeTrunkCounts{}, closeTrunkEnd, 0, closeTrunkPass},
		{"pass, some judged", closeTrunkRun{0, closeTrunkPass, ""}, 1, closeTrunkCounts{Judged: 1, Unjudged: 2}, closeTrunkEnd, 0, closeTrunkPass},
		{"empty range", closeTrunkRun{0, closeTrunkEmptyRange, ""}, 1, closeTrunkCounts{}, closeTrunkEnd, 0, closeTrunkPass},
		{"empty range after unjudged ones", closeTrunkRun{0, closeTrunkEmptyRange, ""}, 2, closeTrunkCounts{Unjudged: 1}, closeTrunkEnd, 0, closeTrunkNotJudged},
		{"not judged", closeTrunkRun{0, closeTrunkNotJudged, ""}, 1, closeTrunkCounts{Unjudged: 1}, closeTrunkEnd, 0, closeTrunkNotJudged},
		{"not judged, no count", closeTrunkRun{0, closeTrunkNotJudged, ""}, 1, closeTrunkCounts{}, closeTrunkEnd, 0, closeTrunkNotJudged},
		{"not judged after a judged one", closeTrunkRun{0, closeTrunkNotJudged, ""}, 2, closeTrunkCounts{Unjudged: 1, Judged: 1}, closeTrunkEnd, 0, closeTrunkPass},
		{"worklist", closeTrunkRun{0, closeTrunkWorklist, ""}, 1, closeTrunkCounts{}, closeTrunkEnd, 0, closeTrunkWorklist},
		{"no outcome", closeTrunkRun{0, "", ""}, 1, closeTrunkCounts{}, closeTrunkEnd, 2, ""},
		{"findings with exit 0", closeTrunkRun{0, closeTrunkFindings, closeTrunkShaA}, 1, closeTrunkCounts{}, closeTrunkEnd, 2, ""},
		{"bad taxonomy", closeTrunkRun{1, closeTrunkBadTaxonomy, ""}, 1, closeTrunkCounts{}, closeTrunkEnd, 1, closeTrunkFindings},
		{"could not run", closeTrunkRun{2, "", ""}, 1, closeTrunkCounts{}, closeTrunkEnd, 2, ""},
		{"could not run, naming a pass", closeTrunkRun{2, closeTrunkPass, ""}, 1, closeTrunkCounts{}, closeTrunkEnd, 2, ""},
		{"finding", find, 1, closeTrunkCounts{}, closeTrunkAsk, 1, closeTrunkFindings},
		{"finding, no sha", closeTrunkRun{1, closeTrunkFindings, ""}, 1, closeTrunkCounts{}, closeTrunkEnd, 1, closeTrunkFindings},
		{"finding, part of a sha", closeTrunkRun{1, closeTrunkFindings, "abcdef01"}, 1, closeTrunkCounts{}, closeTrunkEnd, 1, closeTrunkFindings},
		{"finding, the last round", find, closeTrunkRounds, closeTrunkCounts{}, closeTrunkAsk, 1, closeTrunkFindings},
		{"finding, past it", find, closeTrunkRounds + 1, closeTrunkCounts{}, closeTrunkEnd, 1, closeTrunkFindings},
	} {
		if n, e, o := closeTrunkNext(c.run, c.round, c.counts); n != c.next || e != c.exit || o != c.outcome {
			t.Errorf("%s: %d %d %q", c.label, n, e, o)
		}
	}
	for _, c := range []struct {
		a          closeEscAnswer
		next, exit int
	}{
		{closeEscAnswer{Accepted: true}, closeTrunkAgain, 0},
		{closeEscAnswer{}, closeTrunkEnd, 1},
		{closeEscAnswer{Exit: 1}, closeTrunkEnd, 1},
		{closeEscAnswer{Exit: 1, Accepted: true}, closeTrunkEnd, 1},
		{closeEscAnswer{Exit: 2}, closeTrunkEnd, 2},
		{closeEscAnswer{Exit: 2, Accepted: true}, closeTrunkEnd, 2},
		{closeEscAnswer{Exit: 3, Accepted: true}, closeTrunkEnd, 2},
	} {
		if n, e := closeTrunkAnswered(c.a); n != c.next || e != c.exit {
			t.Errorf("%+v: %d %d", c.a, n, e)
		}
	}
	for o, want := range map[string]string{closeTrunkPass: " ", closeTrunkFindings: " ", "": " ", closeTrunkWorklist: "SKIP empty",
		closeTrunkNotApplicable: "SKIP empty", closeTrunkNotJudged: "SKIP not-judged"} {
		if s, r := closeTrunkStatus(o); s+" "+r != want {
			t.Errorf("%s: %s %s", o, s, r)
		}
	}
}

func TestCloseTrunkArgs(t *testing.T) {
	for in, want := range map[string]bool{
		"": true, "--sprint 9": true, "--snapshot a --sprint 09": true, "--sprint": false, "--sprint x": false, "--sprint -1": false,
		"--sprint 1 --sprint 2": false, "--other 1": false, "9": false, "--sprint 9\u00a0": false, "--sprint \u0663": false,
	} {
		var args []string
		if in != "" {
			args = strings.Split(in, " ")
		}
		if _, ok := closeTrunkAuditParse(args); ok != want {
			t.Errorf("%q: %v", in, ok)
		}
	}
	if _, ok := closeTrunkAuditParse([]string{"--sprint", ""}); ok {
		t.Error("an empty value was taken")
	}
	for _, c := range []struct {
		args []string
		want bool
	}{{nil, true}, {[]string{"x"}, true}, {[]string{""}, false}, {[]string{"-x"}, false}, {[]string{"x", "y"}, false}} {
		if closeTrunkArgsOK(c.args) != c.want {
			t.Errorf("%q", c.args)
		}
	}
	if s, ok := closeTrunkShas(closeTrunkShaA + "\n" + closeTrunkShaB + "\n"); !ok || len(s) != 2 {
		t.Errorf("%q", s)
	}
	for _, bad := range []string{"x\n", closeTrunkShaA + "\nabc\n", strings.Repeat("A", 40), fmt.Sprintf("%41d", 0)} {
		if _, ok := closeTrunkShas(bad); ok {
			t.Errorf("%q", bad)
		}
	}
}
