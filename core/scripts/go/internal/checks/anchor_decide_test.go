package checks

import (
	"strings"
	"testing"
)

func TestAnchorLines(t *testing.T) {
	cases := []struct {
		text string
		want []string
	}{
		{"", nil},
		{"a", []string{"a"}},
		{"a\n", []string{"a"}},
		{"a\n\nb", []string{"a", "", "b"}},
		{"a\r\nb\rc", []string{"a", "b", "c"}},
		{"a\vb\fc", []string{"a", "b", "c"}},
		{"a\x1cb\x1dc\x1ed", []string{"a", "b", "c", "d"}},
		{"a\x1fb", []string{"a\x1fb"}},
		{"a\u0085b\u2028c\u2029d", []string{"a", "b", "c", "d"}},
		{"a\u00a0b\tc", []string{"a\u00a0b\tc"}},
		{"\n", []string{""}},
	}
	for _, c := range cases {
		got := AnchorLines(c.text)
		if strings.Join(got, "|") != strings.Join(c.want, "|") || len(got) != len(c.want) {
			t.Errorf("%q: %q, want %q", c.text, got, c.want)
		}
	}
}

func TestAnchorOpenersAndClosers(t *testing.T) {
	opens := []struct {
		line string
		want int
	}{
		{"<!-- LOCKED_REQUIREMENTS — DO NOT MODIFY DURING VALIDATION -->", anchorYes},
		{"<!--LOCKED_REQUIREMENTS-->", anchorYes},
		{"<!--\t LOCKED_REQUIREMENTS", anchorYes},
		{"<!-- LOCKED_REQUIREMENTS_BEGIN -->", anchorYes},
		{"<!-- LOCKED_REQUIREMENTS_BEGIN", anchorYes},
		{"<!-- LOCKED_REQUIREMENTS\u2014 a dash directly after -->", anchorYes},
		{"<!-- LOCKED_REQUIREMENTS\u2013x -->", anchorYes},
		{"<!-- LOCKED_REQUIREMENTS\u201cq\u201d -->", anchorYes},
		{"<!-- LOCKED_REQUIREMENTS\u2026 -->", anchorYes},
		{"<!-- LOCKED_REQUIREMENTS\u2022 -->", anchorYes},
		{"<!-- LOCKED_REQUIREMENTS\u2192 -->", anchorYes},
		{"<!-- LOCKED_REQUIREMENTS\u00a7 -->", anchorYes},
		{"<!-- LOCKED_REQUIREMENTS\u00b6 -->", anchorYes},
		{"<!-- LOCKED_REQUIREMENTS\u00a0x -->", anchorYes},
		{"<!-- LOCKED_REQUIREMENTS\u00e9 -->", anchorDoubt},
		{"<!-- LOCKED_REQUIREMENTS\u4e2d -->", anchorDoubt},
		{"<!-- LOCKED_REQUIREMENTS\u00b2 -->", anchorDoubt},
		{"<!-- LOCKED_REQUIREMENTS_BEGIN\u00e9 -->", anchorDoubt},
		{"<!-- LOCKED_REQUIREMENTS_END -->", anchorNo},
		{"<!-- LOCKED_REQUIREMENTSX -->", anchorNo},
		{"<!-- LOCKED_REQUIREMENTS2 -->", anchorNo},
		{"<!-- LOCKED_REQUIREMENTS_BEGINX -->", anchorNo},
		{"<!-- locked_requirements -->", anchorNo},
		{"<!-- Locked_Requirements -->", anchorNo},
		{" <!-- LOCKED_REQUIREMENTS -->", anchorNo},
		{"<!--\u00a0LOCKED_REQUIREMENTS -->", anchorNo},
		{"<!-- END LOCKED_REQUIREMENTS -->", anchorNo},
		{"LOCKED_REQUIREMENTS", anchorNo},
	}
	for _, c := range opens {
		if got := anchorOpens(c.line); got != c.want {
			t.Errorf("opens %q: %d, want %d", c.line, got, c.want)
		}
	}
	closes := []struct {
		line string
		want int
	}{
		{"<!-- END LOCKED_REQUIREMENTS -->", anchorYes},
		{"<!-- END S12 LOCKED requirements -->", anchorYes},
		{"<!-- END LOCKED_REQUIREMENTS S12 and more -->", anchorYes},
		{"<!-- END S12 LOCKED_REQUIREMENTS -->", anchorYes},
		{"<!-- LOCKED_REQUIREMENTS_END -->", anchorYes},
		{"<!-- LOCKED_REQUIREMENTS_END-->", anchorYes},
		{"LOCKED_REQUIREMENTS_END-->", anchorYes},
		{"END LOCKED_REQUIREMENTS -->", anchorYes},
		{"END\tLOCKED -->  \t", anchorYes},
		{"<!-- LOCKED_REQUIREMENTS_END\u2014x -->", anchorYes},
		{"<!-- LOCKED_REQUIREMENTS_END\u00e9 -->", anchorDoubt},
		{"<!-- LOCKED_REQUIREMENTS_ENDED -->", anchorNo},
		{"<!-- ENDLOCKED -->", anchorNo},
		{"<!-- END\u00a0LOCKED -->", anchorNo},
		{"<!-- END locked -->", anchorNo},
		{"<!-- end LOCKED -->", anchorNo},
		{"<!-- END LOCKED --> x", anchorNo},
		{"<!-- END LOCKED -->\u00a0", anchorNo},
		{"<!-- END LOCKED", anchorNo},
		{"<!-- END --> LOCKED", anchorNo},
		{" <!-- END LOCKED -->", anchorNo},
		{"<!--\u00a0END LOCKED -->", anchorNo},
	}
	for _, c := range closes {
		if got := anchorCloses(c.line); got != c.want {
			t.Errorf("closes %q: %d, want %d", c.line, got, c.want)
		}
	}
}

func TestAnchorBlocksOf(t *testing.T) {
	const open, shut = "<!-- LOCKED_REQUIREMENTS -->", "<!-- END LOCKED_REQUIREMENTS -->"
	cases := []struct {
		name, text string
		bodies     []string
		dangling   []int
		doubt      []int
	}{
		{"none", "a\nb\n", nil, nil, nil},
		{"one", "x\n" + open + "\n- a\n- b\n" + shut + "\ny\n", []string{"- a\n- b"}, nil, nil},
		{"an empty one", open + "\n" + shut + "\n", []string{""}, nil, nil},
		{"two", open + "\n- a\n" + shut + "\nmid\n" + open + "\n- b\n" + shut + "\n", []string{"- a", "- b"}, nil, nil},
		{"an opener with no closer", "x\n" + open + "\n- a\n", nil, []int{2}, nil},
		{"an opener before the closer of another", open + "\n- a\n" + open + "\n- b\n" + shut + "\n", []string{"- b"}, []int{1}, nil},
		{"a closer alone", shut + "\n- a\n", nil, nil, nil},
		{"a line that cannot be told", open + "\n- a\n<!-- LOCKED_REQUIREMENTS_END\u00e9 -->\n", nil, nil, []int{3}},
		{"carriage returns", open + "\r\n- a\r\n" + shut + "\r\n", []string{"- a"}, nil, nil},
	}
	for _, c := range cases {
		bodies, dangling, doubt := AnchorBlocksOf(c.text)
		if strings.Join(bodies, "\f") != strings.Join(c.bodies, "\f") || len(bodies) != len(c.bodies) ||
			anchorNumbers(dangling) != anchorNumbers(c.dangling) || anchorNumbers(doubt) != anchorNumbers(c.doubt) {
			t.Errorf("%s: %q dangling %v doubt %v", c.name, bodies, dangling, doubt)
		}
	}
}

func TestAnchorBlockOf(t *testing.T) {
	b := AnchorBlockOf(strings.Join([]string{
		"<!-- Source: user input -->",
		"full_text_source: locked.md:LR-1",
		"  full_text_source:\u00a0other.md#A  ",
		"full_text_source: two words",
		"Full_text_source: capital.md:X",
		"requires_context: ctx.md#S",
		"requires_context: two words",
		"- first  bullet \u00a0",
		"* second",
		"\u00a0-\u00a0third",
		"-fourth has no blank",
		"- Source: not a bullet",
		"- full_text_source : not a bullet",
		"- requires_context: not a bullet",
		"- source: a bullet, the key is written with a capital",
		"\u2022 a bullet sign that is no bullet",
		"- ",
	}, "\n"))
	if strings.Join(b.Sources, "|") != "locked.md:LR-1|other.md#A" {
		t.Errorf("sources %q", b.Sources)
	}
	if strings.Join(b.Pointers, "|") != "ctx.md#S" || !b.HasCtx {
		t.Errorf("pointers %q %v", b.Pointers, b.HasCtx)
	}
	want := "first  bullet|second|third|source: a bullet, the key is written with a capital"
	if strings.Join(b.Bullets, "|") != want {
		t.Errorf("bullets %q", b.Bullets)
	}
	if b := AnchorBlockOf("requires_context: two words\n- x"); !b.HasCtx || b.Pointers != nil {
		t.Errorf("a pointer of two words is a pointer line and names nothing: %+v", b)
	}
	if b := AnchorBlockOf("requires_context:\n- x"); b.HasCtx {
		t.Errorf("a pointer line with no value counted")
	}
}

func TestAnchorCollapseAndCite(t *testing.T) {
	for in, want := range map[string]string{
		"  a  b\t\nc ":          "a b c",
		"a\u00a0\u2003b":        "a b",
		"\u3000a\u1680":         "a",
		"a\u200bb":              "a\u200bb",
		"a\ufeffb":              "a\ufeffb",
		"a\u180eb":              "a\u180eb",
		"":                      "",
		" \t ":                  "",
		"a\x1c\x1d\x1e\x1fb":    "a b",
		"a\u0085\u2028\u2029 b": "a b",
	} {
		if got := AnchorCollapse(in); got != want {
			t.Errorf("collapse %q: %q, want %q", in, got, want)
		}
	}
	cites := []struct{ cite, artifact, anchor string }{
		{"brief.md:LR-1", "brief.md", "LR-1"},
		{"brief.md#LR-1", "brief.md", "LR-1"},
		{"a:b#c:d", "a:b", "c:d"},
		{"a:b:c", "a:b", "c"},
		{"`brief.md#X`", "brief.md", "X"},
		{"brief.md", "brief.md", ""},
		{"brief.md:", "brief.md", ""},
		{"#x", "", "x"},
		{"brief.md\uff1ax", "brief.md\uff1ax", ""},
	}
	for _, c := range cites {
		if a, n := AnchorSplitCite(c.cite); a != c.artifact || n != c.anchor {
			t.Errorf("%q: %q %q", c.cite, a, n)
		}
	}
}

func TestAnchorParent(t *testing.T) {
	for d, want := range map[string]string{"/a/b": "/a", "/a": "/", "/": "/", "a": "a"} {
		if got := anchorParent(d); got != want {
			t.Errorf("%s: %s, want %s", d, got, want)
		}
	}
}

func TestAnchorWindow(t *testing.T) {
	src := strings.Join([]string{
		"# Title",           // 1
		"preamble LR-9",     // 2
		"## LR-1 first",     // 3
		"one",               // 4
		"### sub",           // 5
		"deep",              // 6
		"## LR-2 second",    // 7
		"two mentions LR-1", // 8
		"#no heading",       // 9
		"####### seven",     // 10
		"# Last",            // 11
		"end",               // 12
	}, "\n")
	cases := []struct {
		anchor string
		window string
		ok     bool
		doubt  bool
	}{
		{"4-6", "one\n### sub\ndeep", true, false},
		{"12-12", "end", true, false},
		{"04-006", "one\n### sub\ndeep", true, false},
		{"0-2", "", false, false},
		{"5-4", "", false, false},
		{"12-13", "", false, false},
		{"1-99999999999999999999", "", false, false},
		{"LR-1", "## LR-1 first\none\n### sub\ndeep", true, false},
		{"LR-2", "## LR-2 second\ntwo mentions LR-1\n#no heading\n####### seven", true, false},
		{"LR-9", "preamble LR-9", true, false},
		{"mentions", "two mentions LR-1\n#no heading\n####### seven", true, false},
		{"deep", "deep", true, false},
		{"absent", "", false, false},
		{"lr-1", "", false, false},
		{"\u0663-\u0665", "", false, true},
		{"4-\u0666", "", false, true},
		{"4\u20136", "", false, false},
		{"\u00e9t\u00e9-x", "", false, false},
	}
	for _, c := range cases {
		window, ok, doubt := AnchorWindow(src, c.anchor)
		if window != c.window || ok != c.ok || doubt != c.doubt {
			t.Errorf("%q: %q %v %v, want %q %v %v", c.anchor, window, ok, doubt, c.window, c.ok, c.doubt)
		}
	}
	// Two numbers make a range; one beside a hyphen is looked for as text.
	for _, a := range []string{"-5", "5-"} {
		if w, ok, doubt := AnchorWindow("top\nat 5-5 it\n## B\nrest", a); !ok || doubt || w != "at 5-5 it" {
			t.Errorf("%q: %q %v %v", a, w, ok, doubt)
		}
	}
	// A heading needs a blank after its signs, and a wide blank is one.
	if w, ok, _ := AnchorWindow("##\u00a0A x\nbody\n## B\nrest", "A"); !ok || w != "##\u00a0A x\nbody" {
		t.Errorf("a heading with a wide blank: %q %v", w, ok)
	}
	if w, ok, _ := AnchorWindow("##A x\nbody\n## B\nrest", "A"); !ok || w != "##A x\nbody" {
		t.Errorf("a line that is no heading runs to the next heading: %q %v", w, ok)
	}
}

func TestAnchorSprint(t *testing.T) {
	cases := []struct {
		anchor, sprint string
		ok, doubt      bool
	}{
		{"LR-S299-4", "299", true, false},
		{"x LR-S12-1", "12", true, false},
		{"(LR-S12-1)", "12", true, false},
		{"\u2014LR-S12-1", "12", true, false},
		{"\u00a0LR-S12-1", "12", true, false},
		{"XLR-S12-1 LR-S13-1", "13", true, false},
		{"_LR-S12-1", "", false, false},
		{"9LR-S12-1", "", false, false},
		{"LR-S-1", "", false, false},
		{"LR-S12", "", false, false},
		{"LR-S12x", "", false, false},
		{"lr-s12-1", "", false, false},
		{"LR-1", "", false, false},
		{"", "", false, false},
		{"\u00e9LR-S12-1", "", false, true},
		{"LR-S\u0663-1", "", false, true},
		{"LR-S1\u0663-1", "", false, true},
	}
	for _, c := range cases {
		sprint, ok, doubt := AnchorSprint(c.anchor)
		if sprint != c.sprint || ok != c.ok || doubt != c.doubt {
			t.Errorf("%q: %q %v %v", c.anchor, sprint, ok, doubt)
		}
	}
}

func TestAnchorIsIndex(t *testing.T) {
	yes := []string{
		"x\nlocked_requirements_fidelity: index\n", "locked_requirements_fidelity:index", "LOCKED_REQUIREMENTS_FIDELITY:\u00a0\tIndex",
		"a Condensed Index of", "INDEXING, not weakening", "indexing, NOT weakening",
		"conden\u017fed index", "loc\u212aed_requirements_fidelity: index", "condensed \u0131ndex", "condensed \u0130ndex",
	}
	no := []string{
		"", "locked_requirements_fidelity: full", "condensed  index", "condensed\u00a0index", "condensed\tindex", "condensed-index",
		"indexing , not weakening", "c\u00f6ndensed index", "condensed ind\u00e9x", "locked_requirements_fidelity : index",
	}
	for _, s := range yes {
		if !AnchorIsIndex(s) {
			t.Errorf("%q declares an index", s)
		}
	}
	for _, s := range no {
		if AnchorIsIndex(s) {
			t.Errorf("%q declares no index", s)
		}
	}
}

func TestAnchorCandidates(t *testing.T) {
	got := AnchorCandidates("sub/brief.md", "/r/a/b/c/d/e/f/g", "/cwd", "12")
	want := []string{
		"/r/a/b/c/d/e/f/g/s12/brief.md", "/r/a/b/c/d/e/f/s12/brief.md", "/r/a/b/c/d/e/s12/brief.md",
		"/r/a/b/c/d/s12/brief.md", "/r/a/b/c/s12/brief.md", "/r/a/b/s12/brief.md",
		"/r/a/b/c/d/e/f/g/sub/brief.md", "/cwd/sub/brief.md",
		"/r/a/b/c/d/e/f/g/brief.md", "/r/a/b/c/d/e/f/brief.md", "/r/a/b/c/d/e/brief.md",
		"/r/a/b/c/d/brief.md", "/r/a/b/c/brief.md", "/r/a/b/brief.md",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("candidates:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	got = AnchorCandidates("brief.md", "/a", "/", "")
	want = []string{"/a/brief.md", "/brief.md", "/a/brief.md", "/brief.md"}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("near the root:\n%s", strings.Join(got, "\n"))
	}
	if got := AnchorCandidates("/abs/brief.md", "/a", "/cwd", "12"); len(got) != 1 || got[0] != "/abs/brief.md" {
		t.Errorf("an absolute citation: %q", got)
	}
	long := strings.Repeat("\u00e9", 81)
	if got := anchorSnippet(long); got != strings.Repeat("\u00e9", 77)+"..." {
		t.Errorf("a long bullet shown as %q", got)
	}
	if got := anchorSnippet(long[:160]); got != long[:160] {
		t.Errorf("a bullet of eighty characters is shown whole")
	}
}
