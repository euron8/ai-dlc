package shard

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"ai-dlc/internal/record"
)

func partDiffWeighed(paths ...string) (out []partDiffFile) {
	for _, p := range paths {
		w := 1
		if name, n, ok := strings.Cut(p, "="); ok {
			fmt.Sscan(n, &w)
			p = name
		}
		out = append(out, partDiffFile{p, w})
	}
	return out
}

func partDiffMapText(rows []record.PartDiffRow) string {
	var l []string
	for _, r := range rows {
		l = append(l, strings.ReplaceAll(r.Line(), "\t", " "))
	}
	return strings.Join(l, "|")
}

func TestPartDiffTestStem(t *testing.T) {
	for p, want := range map[string]string{
		"a/test_x.py": "x", "x_test.go": "x", "a/x.test.ts": "x", "x.spec.js": "x", "test_a_test.py": "a_test", "test_x.test.js": "x.test",
		// The nearest names that are not tests.
		"a/test_.py": "", "_test.go": "", ".test.ts": "", "testx.py": "", "x_tests.go": "", "x.specs.js": "", "test_x": "", "test_x.": "", "test_d/x.py": "", "latest.py": "",
	} {
		stem, is := partDiffTestStem(p)
		if stem != want || is != (want != "") {
			t.Errorf("%s: %q, %v; want %q", p, stem, is, want)
		}
	}
}

// Must-not 18: every file is in exactly one part, and a test goes with its subject only when there is one.
func TestPartDiffPairing(t *testing.T) {
	for name, c := range map[string]struct {
		files []partDiffFile
		want  []string // each atom's files
	}{
		"joins":                  {partDiffWeighed("a/x.go", "a/b/x_test.go"), []string{"a/x.go a/b/x_test.go"}},
		"another top":            {partDiffWeighed("a/x.go", "b/x_test.go"), []string{"a/x.go", "b/x_test.go"}},
		"two subjects":           {partDiffWeighed("a/x.go", "a/c/x.py", "a/x_test.go"), []string{"a/x.go", "a/c/x.py", "a/x_test.go"}},
		"no subject":             {partDiffWeighed("a/y.go", "a/x_test.go"), []string{"a/y.go", "a/x_test.go"}},
		"a test is no subject":   {partDiffWeighed("a/test_x_test.py", "a/x_test.py"), []string{"a/test_x_test.py", "a/x_test.py"}},
		"two tests, one subject": {partDiffWeighed("a/test_x.py", "a/x.py", "a/x_test.py"), []string{"a/x.py a/test_x.py a/x_test.py"}},
	} {
		var got []string
		for _, a := range partDiffPair(c.files) {
			got = append(got, strings.Join(a.files, " "))
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

func TestPartDiffSetDepthAndPacking(t *testing.T) {
	for name, c := range map[string]struct {
		files   []partDiffFile
		residue []string
		k       int
		want    string
		serial  string
	}{
		"a group at the limit stays whole": {partDiffWeighed("a/x", "a/y", "b/x", "b/y"), nil, 2, "1 a/ a/x a/y|2 b/ b/x b/y", ""},
		"a group over it splits":           {partDiffWeighed("a/x=2", "a/y", "b/x", "b/y"), nil, 2, "1 a/x,a/y a/x a/y|2 b/ b/x b/y", ""},
		"a directory splits by its next":   {partDiffWeighed("a/p/x", "a/q/x", "a/z"), nil, 2, "1 a/*,a/q/ a/q/x a/z|2 a/p/ a/p/x", ""},
		"a lone heavy file is a leaf":      {partDiffWeighed("a/x=9", "b/x"), nil, 2, "1 a/* a/x|2 b/ b/x", ""},
		"the root level":                   {partDiffWeighed("x", "a/x"), nil, 2, "1 * x|2 a/ a/x", ""},
		"a file named like a level":        {partDiffWeighed("*=2", "x=2"), nil, 2, "1 * *|2 x x", ""},
		"empty bins are dropped":           {partDiffWeighed("a/x", "b/x"), nil, 9, "1 a/* a/x|2 b/* b/x", ""},
		"one group":                        {partDiffWeighed("a/x"), nil, 4, "", "one group (a/*); a review with one group has no independent parts"},
		"one group and a residue":          {partDiffWeighed("a/x"), []string{"c", "b"}, 4, "1 a/* a/x|2 residue b c", ""},
	} {
		rows, serial := partDiffSet(c.files, c.residue, c.k)
		if got := partDiffMapText(rows); got != c.want || serial != c.serial {
			t.Errorf("%s: %q, %q; want %q, %q", name, got, serial, c.want, c.serial)
		}
	}
}

// Must-not 18 and 19 over many shapes: every file once, at most k parts, and the same bytes every time.
func TestPartDiffSetConserves(t *testing.T) {
	var files []partDiffFile
	for i := 0; i < 60; i++ {
		files = append(files, partDiffFile{fmt.Sprintf("d%d/e%d/f%d.go", i%3, i%5, i), 1 + i*i%17})
	}
	for k := 2; k <= 64; k++ {
		rows, serial := partDiffSet(files, nil, k)
		if serial != "" || len(rows) < 2 || len(rows) > k {
			t.Fatalf("k %d: %d rows, %q", k, len(rows), serial)
		}
		seen := map[string]int{}
		for _, r := range rows {
			if len(r.Ordinal) != len(fmt.Sprint(len(rows))) {
				t.Errorf("k %d: ordinal %q of %d", k, r.Ordinal, len(rows))
			}
			for _, f := range r.Files {
				seen[f]++
			}
		}
		for _, f := range files {
			if seen[f.Path] != 1 {
				t.Errorf("k %d: %s is in %d parts", k, f.Path, seen[f.Path])
			}
		}
		for i := 0; i < 5; i++ {
			if again, _ := partDiffSet(files, nil, k); !reflect.DeepEqual(again, rows) {
				t.Fatalf("k %d: a second map differs", k)
			}
		}
	}
}

// Must-not 20.
func TestPartDiffKeyFault(t *testing.T) {
	row := func(key string, files ...string) []record.PartDiffRow {
		return []record.PartDiffRow{{Ordinal: "1", Groups: "ok", Files: []string{"ok"}}, {Ordinal: "2", Groups: key, Files: files}}
	}
	for _, c := range []struct {
		rows []record.PartDiffRow
		want string
	}{
		{row("a  b,c", "c", "a  b"), "a run of two blanks, from the file 'a  b'"},
		{row(" a,c", "c", " a"), "a leading blank, from the file ' a'"},
		{row("a,c ", "a", "c "), "a trailing blank, from the file 'c '"},
		{row("a b,c, d", "a b", "c", " d"), ""},
		{row("a", "x  y"), ""}, // only the key goes on a shard line
		{row("a,b,*", "a,b", "*"), ""},
	} {
		got := partDiffKeyFault(c.rows)
		if (got == "") != (c.want == "") || !strings.Contains(got, c.want) {
			t.Errorf("%q: %q, want %q", c.rows[1].Groups, got, c.want)
		}
	}
}

func TestPartDiffAfter(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"10", "9", true}, {"9", "10", false}, {"9", "09", false}, {"1e2", "20", true}, {"-10", "-9", false},
		{"10x", "9", false}, {"d/10", "d/9", false}, {"b", "a", true}, {"é", "z", true}, {"a", "a", false},
	} {
		if got := partDiffAfter(c.a, c.b); got != c.want {
			t.Errorf("%q after %q: %v", c.a, c.b, got)
		}
	}
}

// Must-not 24.
func TestPartDiffLimits(t *testing.T) {
	set := func(n string) PartDiffOptions { return PartDiffOptions{MinFiles: n, MinFilesSet: true} }
	for _, c := range []struct {
		o         PartDiffOptions
		env       string
		min, most int
		fault     string
	}{
		{PartDiffOptions{}, "", PartDefaultMinFiles, 4, ""},
		{PartDiffOptions{}, "12", 12, 4, ""},
		{set("3"), "12", 3, 4, ""},
		{set("0"), "", 0, 4, ""},
		{set("008"), "", 8, 4, ""},
		{set("123456789"), "", 123456789, 4, ""},
		{set("1234567890"), "", 0, 0, "longer than 9 digits"},
		{set(""), "", 0, 0, "--min-files '' is not a non-negative integer"},
		{set("-1"), "", 0, 0, "not a non-negative"},
		{set("+1"), "", 0, 0, "not a non-negative"},
		{set("1 "), "", 0, 0, "not a non-negative"},
		{set("0x8"), "", 0, 0, "not a non-negative"},
		{set("٣"), "", 0, 0, "not a non-negative"},
		{PartDiffOptions{}, "eight", 0, 0, partDiffMinFilesEnv + " 'eight' is not"},
		{PartDiffOptions{}, " ", 0, 0, "not a non-negative"},
		{PartDiffOptions{MaxParts: "2"}, "", 8, 2, ""},
		{PartDiffOptions{MaxParts: "64"}, "", 8, 64, ""},
		{PartDiffOptions{MaxParts: "1"}, "", 0, 0, "below 2"},
		{PartDiffOptions{MaxParts: "65"}, "", 0, 0, "above 64"},
		{PartDiffOptions{MaxParts: "3.0"}, "", 0, 0, "is not an integer"},
		{PartDiffOptions{MaxParts: "0000000004"}, "", 0, 0, "longer than 9 digits"},
	} {
		l, fault := partDiffLimitsOf(c.o, c.env)
		if c.fault != "" {
			if !strings.Contains(fault, c.fault) {
				t.Errorf("%+v env %q: %q, want %q", c.o, c.env, fault, c.fault)
			}
		} else if fault != "" || l.MinFiles != c.min || l.MaxParts != c.most {
			t.Errorf("%+v env %q: %+v, %q", c.o, c.env, l, fault)
		}
	}
}

// Must-not 18 and 20, on what git prints.
func TestPartDiffReviewable(t *testing.T) {
	roots := []string{"out", "notes/rev/", ""}
	files, all, quoted := partDiffReviewable([]byte("3\t4\ta.go\n-\t-\tb.bin\n0\t0\tmode.x\n9\t9\tout/x\n1\t0\touter\n1\t0\tnotes/rev/x\n1\t0\tnotes/revx\n1\t1\tout\n"), roots)
	want := partDiffWeighed("a.go=7", "b.bin", "mode.x", "outer", "notes/revx")
	if !reflect.DeepEqual(files, want) || all != 8 || quoted != "" {
		t.Errorf("%v, %d, %q", files, all, quoted)
	}
	if files, _, quoted = partDiffReviewable([]byte("1\t1\ta\n1\t1\t\"b\\tc\"\n"), roots); files != nil || quoted != `"b\tc"` {
		t.Errorf("quoted: %v, %q", files, quoted)
	}
	if _, _, quoted = partDiffReviewable([]byte("1\t1\tb\"c\n"), roots); quoted != "" {
		t.Errorf("a quote inside a name reads as quoted: %q", quoted)
	}
	if files, all, _ = partDiffReviewable(nil, roots); files != nil || all != 0 {
		t.Errorf("nothing: %v, %d", files, all)
	}
}

func TestPartDiffThreshold(t *testing.T) {
	l := partDiffLimits{MinFiles: 3, Source: "s"}
	for _, c := range []struct {
		files, cited int
		listed       bool
		want         string
	}{
		{3, 0, false, ""},
		{2, 0, false, "2 reviewable file(s) (9 in the diff, scan roots excluded), below the threshold of 3 (s)"},
		{4, 1, true, ""},
		{4, 2, true, "2 reviewable file(s) (9 in the diff, scan roots excluded, 2 cited capture(s) not counted), below the threshold of 3 (s)"},
		{4, 3, true, "1 reviewable file(s) (9 in the diff, scan roots excluded, 3 cited capture(s) not counted); a review of at most one counted file is never sharded, whatever the threshold"},
	} {
		if got := partDiffThreshold(l, c.files, 9, c.cited, c.listed); got != c.want {
			t.Errorf("%+v: %q", c, got)
		}
	}
	if got := partDiffThreshold(partDiffLimits{Source: "s"}, 99, 99, 0, false); got != "review sharding is disabled -- s is 0" {
		t.Errorf("off: %q", got)
	}
	files := partDiffWeighed("a", "b", "c")
	if n := partDiffCited(files, partDiffCaptures([]byte("b\r\n\nx\nc"))); n != 2 {
		t.Errorf("cited %d, want 2", n)
	}
}

// Must-not 22.
func TestPartDiffNarrowConserves(t *testing.T) {
	files := partDiffWeighed("a", "b", "c")
	in, residue, ok := partDiffNarrow(files, []string{"b"})
	if !ok || !reflect.DeepEqual(in, files[1:2]) || !reflect.DeepEqual(residue, []string{"a", "c"}) {
		t.Errorf("%v, %v, %v", in, residue, ok)
	}
	if _, _, ok = partDiffNarrow(files, []string{"b", "gone"}); ok {
		t.Error("a named path that is not reviewable was dropped in silence")
	}
	if _, _, ok = partDiffNarrow(partDiffWeighed("a", "a"), []string{"a"}); ok {
		t.Error("a file listed twice passes as conserved")
	}
	for _, c := range []struct {
		a, b, all []string
		want      bool
	}{
		{[]string{"a"}, []string{"b"}, []string{"a", "b"}, true},
		{nil, nil, nil, true},
		{[]string{"a"}, nil, []string{"a", "b"}, false},
		{[]string{"a"}, []string{"a", "b"}, []string{"a", "b"}, false},
		{[]string{"a", "z"}, []string{"b"}, []string{"a", "b"}, false},
	} {
		if got := partRouteConserved(c.a, c.b, c.all); got != c.want {
			t.Errorf("%v + %v of %v: %v", c.a, c.b, c.all, got)
		}
	}
	for _, c := range []struct {
		narrowed, whole int
		serial, refused bool
	}{{3, 3, false, false}, {4, 3, false, true}, {2, 0, true, true}} {
		if got := partDiffNarrowTooWide("p", c.narrowed, c.whole, c.serial); (got != "") != c.refused {
			t.Errorf("%+v: %q", c, got)
		}
	}
}

// Must-not 23, the class of a path.
func TestPartRouteCode(t *testing.T) {
	roots, captures := []string{"out"}, map[string]bool{"tests/g.txt": true, "x.py": true}
	for l, want := range map[string]bool{
		"M\tsrc/a.py": true, "D\tsrc/a.py": true, "M\tx.py": true, "M\tMakefile": true, "M\toutx/a": true,
		"M\ttests/b.txt": true, "M\ta/fixtures/b/c.log": true, "M\ta.md.bak": true, "M\ta.TXT": true, "M\t\"a\\tb.md\"": true,
		"M\tout/a.py": false, "M\tdeep/a.md": false, "M\tshots/a.txt": false, "M\ta.out": false, "M\ttests/g.txt": false, "M\ttests.txt": false, "M\tmytests/a.txt": false, "": false,
	} {
		if got := len(partRouteCode([]string{l}, roots, captures)) == 1; got != want {
			t.Errorf("%q is code: %v, want %v", l, got, want)
		}
	}
}

func TestPartRouteFindings(t *testing.T) {
	got := partRouteFindings("CODE\tC1. x\ta.go,b.go\n-\tC2\t-\nEVIDENCE\tC3\t\nTEST\t\ta.go\n")
	want := []partRouteFinding{{"CODE", "C1. x", "a.go,b.go"}, {"-", "C2", "-"}, {"EVIDENCE", "C3", ""}, {"TEST", "a.go", ""}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%q", got)
	}
	for _, c := range []struct {
		f             partRouteFinding
		route, narrow string
	}{
		{partRouteFinding{"EVIDENCE", "x", "?"}, "the files of the prior finding 'x' could not be decided", "the files of the prior finding 'x' could not be decided"},
		{partRouteFinding{"EVIDENCE", "x", "-"}, "", ""},
		{partRouteFinding{"EVIDENCE", "?", "a?"}, "", ""},
		{partRouteFinding{"?", "x", "?"}, "the class and files of the prior finding 'x'", "the class and files of the prior finding 'x'"},
		{partRouteFinding{"BOOKKEEPING", "x", "-"}, "", ""},
		{partRouteFinding{"EVIDENC", "x", "-"}, "Class EVIDENC,", "Class EVIDENC,"},
		{partRouteFinding{"", "x", "-"}, "Class ,", "Class ,"},
		{partRouteFinding{"-", "x", "-"}, "no Class line", "unclassed"},
		{partRouteFinding{"?", "x", "-"}, "the class of the prior finding 'x' could not be decided", "the class of the prior finding 'x' could not be decided"},
		{partRouteFinding{"CODE", "x", "a"}, "Class CODE,", ""},
		{partRouteFinding{"TEST", "x", "-"}, "Class TEST,", "no Files: line"},
		{partRouteFinding{"TEST", "x", ""}, "Class TEST,", "no Files: line"},
		{partRouteFinding{"CODE", "x", "?"}, "the files of the prior finding 'x'", "the files of the prior finding 'x'"},
	} {
		good := partRouteFinding{"EVIDENCE", "ok", "-"}
		for what, p := range map[string]struct{ got, want string }{
			"route":  {partRouteClassFault([]partRouteFinding{good, c.f}), c.route},
			"narrow": {partRouteNarrowFault([]partRouteFinding{good, c.f}), c.narrow},
		} {
			if (p.got == "") != (p.want == "") || !strings.Contains(p.got, p.want) {
				t.Errorf("%s %q: %q, want %q", what, c.f, p.got, p.want)
			}
		}
	}
}

func TestPartRoutePriorText(t *testing.T) {
	sha := strings.Repeat("ab", 20)
	for _, c := range []struct{ text, replay, sha, fault string }{
		{"reviewed-sha: `" + sha + "`\r\n", "", sha, ""},
		{"reviewed-sha: " + sha + "\nreviewed-sha:\t" + sha + "\n", "", sha, ""},
		{" reviewed-sha: " + sha + "\n", "", "", "carries 0 distinct"},
		{"```\nreviewed-sha: " + sha + "\n", "", "", "carries 0 distinct"},
		{"```\nx\n  ````  \nreviewed-sha: " + sha, "", sha, ""},
		{"reviewed-sha: " + sha + "\nreviewed-sha: abcdef0\n", "", "", "carries 2 distinct"},
		{"reviewed-sha: abcdef0\n", "", "abcdef0", ""},
		{"reviewed-sha: abcdef\n", "", "", "too short"},
		{"reviewed-sha: ABCDEF0\n", "", "", "not a hex"},
		{"reviewed-sha: abcdef0\nhandover-run: a b RED \r\n", "", "abcdef0", ""},
		{"reviewed-sha: abcdef0\nhandover-run: a b REDDER\n", "handover-run: a b REDDER", "abcdef0", ""},
		{"reviewed-sha: abcdef0\nhandover-run: a RED\n", "handover-run: a RED", "abcdef0", ""},
	} {
		out := partRouteOutside([]byte(c.text))
		if got := partRouteReplay(out); got != c.replay {
			t.Errorf("%q: replay %q", c.text, got)
		}
		got, fault := partRouteReviewed("p", out)
		if got != c.sha || (fault == "") != (c.fault == "") || !strings.Contains(fault, c.fault) {
			t.Errorf("%q: %q, %q", c.text, got, fault)
		}
	}
}

// Must-not 23, the line filter: the wanted numbers are the lines that are code.
func TestPartRouteCodeLines(t *testing.T) {
	const q = `"""`
	for _, c := range []struct {
		file, blob string
		want       []int
	}{
		{"a.py", "# c\n\nx = 1  # c\n  # c\ny\n", []int{3, 5}},
		{"a.py", "def f():\n  " + q + "doc" + q + "\n  return\n", []int{1, 3}},
		{"a.py", "def f():\n  r" + q + "doc\n  more\n  " + q + "\n  return\n", []int{1, 5}},
		{"a.py", "x = " + q + "value\n# in it\n" + q + "\ny\n", []int{1, 2, 3, 4}},
		{"a.py", "f(\n" + q + "argument" + q + ")\n", []int{1, 2}},
		{"a.py", "f()\n" + q + "statement" + q + "\n", []int{1}},
		{"a.py", "'''doc\n" + q + "\n'''\nx\n", []int{4}},
		{"a.ts", "// c\n/* c\nin\n*/\nx // c\n/* c */\ny\n", []int{5, 7}},
		{"a.go", "x /* tail\nstill read as code\n", []int{1, 2}},
		{"a.yaml", "# c\nk: v # c\n  # c\n\n", []int{2}},
		{"Makefile", "# read as code\n \t\r\nx\n", []int{1, 3}},
		{"a.sql", "-- read as code\n", []int{1}},
		{"a.go", "", nil},
	} {
		got := partRouteCodeLines(partRouteLang(c.file), []byte(c.blob))
		if len(got) != len(c.want) {
			t.Errorf("%s %q: %v, want %v", c.file, c.blob, got, c.want)
		}
		for _, n := range c.want {
			if !got[n] {
				t.Errorf("%s %q: line %d is not code", c.file, c.blob, n)
			}
		}
	}
	for f, want := range map[string]string{"a.py": "py", "a.scss": "c", "a." + "sh": "hash", "a.pyc": "plain", "py": "plain", "d.py/x": "plain"} {
		if got := partRouteLang(f); got != want {
			t.Errorf("%s: %s", f, got)
		}
	}
}

func TestPartRouteHunks(t *testing.T) {
	old, now, binary := partRouteHunks([]byte("--- a\n+++ b\n@@ -3 +3,2 @@ f\n-@@ -9 +9 @@\n+x\n+y\n@@ -7,2 +8,0 @@\n-a\n-b\n"))
	if !reflect.DeepEqual(old, []int{3, 7, 8}) || !reflect.DeepEqual(now, []int{3, 4}) || binary {
		t.Errorf("%v, %v, %v", old, now, binary)
	}
	if _, _, binary = partRouteHunks([]byte("diff\nBinary files a and b differ\n")); !binary {
		t.Error("a binary change reads as no change")
	}
	if _, _, binary = partRouteHunks([]byte("@@ -1 +1 @@\n-Binary files x\n+y\n")); binary {
		t.Error("a line of text reads as a binary change")
	}
	if n := partRouteTouched([]int{1, 2, 3}, map[int]bool{2: true, 9: true}); n != 1 {
		t.Errorf("touched %d", n)
	}
}

// Must-not 23: what the line filter cannot read is named, and nothing else is.
func TestPartRouteDoubt(t *testing.T) {
	const file = ":100644 100755 1111111 2222222 M\t"
	for l, want := range map[string]string{
		":160000 160000 1111111 2222222 M\tlib/sub":   "the submodule lib/sub,",
		":000000 160000 0000000 2222222 A\tsub.md":    "the submodule sub.md,",
		":160000 000000 1111111 0000000 D\tsub":       "the submodule sub,",
		":100644 160000 1111111 2222222 T\tsub":       "the submodule sub,",
		file + `"a/b\tc.py"`:                          `"a/b\tc.py", a path git had to quote`,
		file + "a.py":                                 "",
		file + "160000 b.py":                          "",
		file + `a"b.py`:                               "",
		":100644 100644 1600000 2160000 M\tcafé x.py": "",
		":120000 120000 1111111 2222222 M\tlink":      "",
	} {
		got := partRouteDoubt([]string{file + "first.py", l})
		if (got == "") != (want == "") || !strings.HasPrefix(got, want) {
			t.Errorf("%q: %q, want %q", l, got, want)
		}
	}
	if got := partRouteDoubt(nil); got != "" {
		t.Errorf("nothing changed: %q", got)
	}
}

func TestPartRouteAddedTest(t *testing.T) {
	if got := partRouteAddedTest([]partRouteChange{{"M", "a_test.go"}, {"D", "b_test.go"}, {"A", "c.go"}}); got != "" {
		t.Errorf("%q", got)
	}
	if got := partRouteAddedTest([]partRouteChange{{"A", "c.go"}, {"A", "x/c_test.go"}}); got != "x/c_test.go" {
		t.Errorf("%q", got)
	}
}

func TestPartRouteStoryMoved(t *testing.T) {
	const s = "# S\n- a\n## Dev Agent Record\nr\n### sub\nr\n## Next\n- n\n"
	for _, c := range []struct {
		from, to string
		moved    bool
	}{
		{"\nr\n### sub\nr\n", "\nq\n### bus\n", false},
		{"- a", "- b", true},
		{"- n", "- m", true},
		{"## Dev Agent Record\n", "## Dev Agent Record (2)\n", true},
		{"## Dev Agent Record\n", "", true},
		{"## Next", "### Next", true}, // the text after it falls into the section
	} {
		if got := partRouteStoryMoved([]byte(s), []byte(strings.Replace(s, c.from, c.to, 1))); got != c.moved {
			t.Errorf("%q to %q: %v", c.from, c.to, got)
		}
	}
	if !partRouteStoryMoved(nil, []byte(s)) || partRouteStoryMoved(nil, nil) || partRouteStoryMoved([]byte("a"), []byte("a\n")) {
		t.Error("an absent story, or one that only gained its last newline, is misread")
	}
}

func TestPartDiffArgs(t *testing.T) {
	o, fault := partDiffArgs([]string{"--max-parts", "3", "w", "--shard-dir", "d", "b", "--exclude-captures", "", "s"})
	if fault != "" || o != (PartDiffOptions{Worktree: "w", Base: "b", Sha: "s", MaxParts: "3", ShardDir: "d", CapturesSet: true}) {
		t.Errorf("%+v, %q", o, fault)
	}
	for args, want := range map[string]string{
		"w b":                  "usage: " + PartDiffMapVerb,
		"w b s x":              "unexpected argument x",
		"w b s --narrow":       "unknown flag --narrow",
		"w b s --min-files":    "--min-files needs a value",
		"w b s --narrow-from":  "--narrow-from needs the pass M-1 review file",
		"w b s --narrow-from ": "--narrow-from needs the pass M-1 review file",
	} {
		if _, fault := partDiffArgs(strings.Split(args, " ")); !strings.HasPrefix(fault, want) {
			t.Errorf("%q: %q, want %q", args, fault, want)
		}
	}
}
