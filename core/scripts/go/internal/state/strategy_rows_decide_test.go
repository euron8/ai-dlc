package state

import (
	"fmt"
	"strings"
	"testing"

	"ai-dlc/internal/base"
)

// strategyDoc is a story with an id and a body.
func strategyDoc(id, body string) []byte {
	return []byte("---\nid: " + id + "\n---\n\n" + body)
}

const strategyOneAC = "## Acceptance Criteria\n\n- **AC1** it works\n"

// strategyRowsOf is the mapping rows of stories, or the refusals' texts when there are any.
func strategyRowsOf(files []strategyFile, counts strategyCounts) (rows []string, refused string) {
	stories, bad := strategyStories(files)
	for _, s := range stories {
		bad = append(bad, strategyUnderived(s)...)
	}
	return strategyMapping("9", stories, counts), strategyTexts(bad)
}

func strategyTexts(bad []base.Finding) string {
	var out []string
	for _, f := range bad {
		out = append(out, fmt.Sprintf("%s:%d: %s", f.Path, f.Line, f.Text))
	}
	return strings.Join(out, "\n")
}

// strategyShort is the rows of story 1.1 as `<label><case>` words.
func strategyShort(rows []string) string {
	var out []string
	for _, r := range rows {
		c := strings.Split(r, " | ")
		out = append(out, strings.TrimPrefix(c[0], "| ST9-1.1-")+c[1])
	}
	return strings.Join(out, " ")
}

func TestStrategyCriteria(t *testing.T) {
	const ac = "- **AC1** x\n"
	for _, k := range []struct{ name, body, want string }{
		// The heading: level 1 to 6, any case, bold, a colon, blanks after.
		{"level 1", "# Acceptance Criteria\n" + ac, "AC1-"},
		{"level 6", "###### Acceptance Criteria\n" + ac, "AC1-"},
		{"level 7", "####### Acceptance Criteria\n" + ac, "no Acceptance Criteria"},
		{"case, bold, colon", "## **ACCEPTANCE\tcriteria:**  \n" + ac, "AC1-"},
		{"no blank after the run", "##Acceptance Criteria\n" + ac, "AC1-"},
		{"evidence", "## Acceptance Criteria Evidence\n" + ac, "no Acceptance Criteria"},
		{"continued", "## Acceptance Criteria (cont.)\n" + ac, "no Acceptance Criteria"},
		{"a no-break space between the words", "## Acceptance\u00a0Criteria\n" + ac, "no Acceptance Criteria"},
		{"a dotted capital I", "## Acceptance Cr\u0130teria\n" + ac, "no Acceptance Criteria"},
		{"a carriage return", "## Acceptance Criteria\r\n" + ac, "no Acceptance Criteria"},
		// The bold label takes the level of the heading above it.
		{"label", "**Acceptance Criteria:**\n" + ac, "AC1-"},
		{"label, colon outside", "** acceptance criteria **:\n" + ac, "AC1-"},
		{"label not alone", "**Acceptance Criteria:** see below\n" + ac, "no Acceptance Criteria"},
		{"label under a heading, ended by its level", "## A\n**Acceptance Criteria**\n" + ac + "## B\n- **AC2** y\n", "AC1-"},
		{"label under a heading, a deeper one inside", "## A\n**Acceptance Criteria**\n" + ac + "### B\n- **AC2** y\n", "AC1- AC2-"},
		{"label under nothing, ended by any heading", "**Acceptance Criteria**\n" + ac + "###### B\n- **AC2** y\n", "AC1-"},
		// The section's end.
		{"a deeper heading inside", "## Acceptance Criteria\n" + ac + "### More\n- **AC2** y\n", "AC1- AC2-"},
		{"the same level closes", "## Acceptance Criteria\n" + ac + "## More\n- **AC2** y\n", "AC1-"},
		{"a shallower one closes", "### Acceptance Criteria\n" + ac + "# More\n- **AC2** y\n", "AC1-"},
		{"a criterion before it", ac + "## Acceptance Criteria\n- **AC2** y\n", "AC2-"},
		// The opener.
		{"label forms", "## Acceptance Criteria\n- **AC1** x\n- **AC1a** x\n- **AC21B** x\n", "AC1- AC1a- AC21-"},
		{"not openers", "## Acceptance Criteria\n" + ac + " - **AC2** x\n* **AC3** x\n- AC4 x\n- **ac5** x\n- **ACx** x\n", "AC1-"},
		// Fences.
		{"fenced heading, label and opener", "```\n## Acceptance Criteria\n**Acceptance Criteria**\n```\n## Acceptance Criteria\n~~~\n- **AC2** x\n~~~\n" + ac, "AC1-"},
		{"a fenced heading does not close", "## Acceptance Criteria\n```\n## B\n```\n" + ac, "AC1-"},
		{"a shorter run does not close a fence", "````\n```\n## Acceptance Criteria\n````\n## Acceptance Criteria\n" + ac, "AC1-"},
		{"never closed", "## Acceptance Criteria\n" + ac + "```\n- **AC2** x\n", ":7: REFUSED -- a fence opened at line 7 is never closed"},
		// How many sections, criteria, labels.
		{"two sections", "## Acceptance Criteria\n" + ac + "## Acceptance Criteria\n- **AC2** x\n", "2 Acceptance Criteria sections"},
		{"no criterion", "## Acceptance Criteria\n\nnone\n", "no `- **AC<n>` line"},
		{"a label twice, apart", "## Acceptance Criteria\n- **AC1** x\n- **AC2** x\n- **AC1** y\n", ":8: REFUSED -- AC1 opens a criterion at line 6 and again here"},
		{"fenced letters", "## Acceptance Criteria\n- **AC1** x (a)\n```\n(a) y\n(b) y\n```\n", "AC1-"},
		{"bytes that are no text", "## Acceptance Criteria\n- **AC1** \xff\xfe (a) and (b)\n", "AC1a AC1b"},
	} {
		rows, bad := strategyRowsOf([]strategyFile{{"s", strategyDoc("S9-1.1", k.body)}}, nil)
		got := strategyShort(rows)
		if bad != "" {
			got = bad
		}
		if got != k.want && (bad == "" || !strings.Contains(bad, k.want)) {
			t.Errorf("%s: got %q, want %q", k.name, got, k.want)
		}
	}
}

func TestStrategyLetters(t *testing.T) {
	for _, k := range []struct {
		text string
		want int
	}{
		{"(a) x (b) y", 2},
		{"it (a)(b)", 2}, // the letter before is cut away, so (b) touches nothing
		{"(a) x (b) y (d) z", 2},
		{"(b) x (c) y", 0},
		{"(a) x", 1},
		{"(a) x (c) y", 1},
		{"(A) x (B) y", 0},
		// Citations beside their nearest counted neighbour.
		{"f(a) (b)", 0}, {"f (a) (b)", 2},
		{"AC3(c) AC3 (a) and (b)", 0}, {"AC (a) and (b)", 2},
		{"x) (a) (b)", 2}, {"x)(a) (b)", 0}, {"_(a) (b)", 0}, {"-(a) (b)", 2},
		{"Rule (a), (b)", 0}, {"RULE (a), (b)", 2}, {"rules (a), (b)", 2},
		{"option (a) or (b)", 0}, {"Story-1.2 (a) (b)", 0}, {"FR-S9-2 (a) (b)", 0}, {"FR_S9 (a) (b)", 2},
		{"AD-12 (a) (b)", 0}, {"step  (a) (b)", 2}, {"AC2a (a) (b)", 0}, {"AC2ab (a) (b)", 2},
		{"Answer (a) (b)", 0}, {"answers (a) (b)", 2},
		// A preposition before the first (a) alone.
		{"of (a) and (b)", 0}, {"often (a) and (b)", 2}, {"proof (a) and (b)", 2}, {"Of (a) and (b)", 2},
		{"with (b) and (a)", 2},
		{"(a) of (b)", 2}, {"(a) per (a) (b)", 2},
		{"\u00e9of (a) and (b)", 0},
		// Lines that open with a letter take over from the prose.
		{"see (a), (b), (c):\n  - (a) x\n  - (b) y", 2},
		{"x\n(a) one\n2. **(b) two\n* (c) three", 3},
		{"x (a), (b), (c):\n- (b) x\n- (c) y", 3},
		{"x (a), (b), (c):\n- (a) x\n- (c) y", 3},
		{"- (a) x\n- (b) y", 2},
		{"x\n\u00a0(a) one\n(b) two (c)", 3},
		// Fenced lines are not read.
		{"(a) x\n```\n(b) y\n```", 1},
		{"(a) x (b) y\n```\n(a) x\n(b) y\n(c) z\n```", 2},
		{"(a) " + strings.Repeat("x", 3) + " (b) (c) (d) (e) (f) (g) (h) (i) (j) (k) (l) (m) (n) (o) (p) (q) (r) (s) (t) (u) (v) (w) (x) (y) (z)", 26},
	} {
		text, _, why := strategyRead([]byte("- **AC1** " + k.text))
		if why != "" {
			t.Fatal(why)
		}
		if got := strategyLetters(text.Lines, func() (live []bool) {
			for i := range text.Lines {
				live = append(live, text.live(i))
			}
			return live
		}()); got != k.want {
			t.Errorf("%q: %d case(s), want %d", k.text, got, k.want)
		}
	}
}

func TestStrategyStories(t *testing.T) {
	file := func(name, text string) strategyFile { return strategyFile{name, []byte(text)} }
	good := func(name, id string) strategyFile { return strategyFile{name, strategyDoc(id, strategyOneAC)} }
	for _, k := range []struct {
		name  string
		files []strategyFile
		want  string // the story ids in order, or part of the refusals
	}{
		{"as numbers", []strategyFile{good("a", "S9-1.10"), good("b", "S9-2.1"), good("c", "S9-1.08"), good("d", "S9-1.2"), good("e", "S9-10.1")},
			"S9-1.2 S9-1.08 S9-1.10 S9-2.1 S9-10.1"},
		{"longer than a machine number", []strategyFile{good("a", "S9-1.99999999999999999999"), good("b", "S9-1.100000000000000000000")},
			"S9-1.99999999999999999999 S9-1.100000000000000000000"},
		{"no frontmatter, no id: no story", []strategyFile{file("a", "# Notes\nid: S9-1.1\n"), file("b", "---\ntitle: x\n---\n"), file("c", ""), good("d", "S9-1.1")}, "S9-1.1"},
		{"a second field after the id", []strategyFile{file("a", "---\nid:\tS9-1.1 # the id\n---\n")}, "S9-1.1"},
		{"no sprint letter", []strategyFile{good("a", "X-1.2")}, "a:2: REFUSED -- the id line"},
		{"no story number", []strategyFile{good("a", "S9-3")}, "names no S<N>"},
		{"three numbers", []strategyFile{good("a", "S9-1.2.3")}, "names no S<N>"},
		{"quoted", []strategyFile{good("a", `"S9-1.1"`)}, "names no S<N>"},
		{"other digits", []strategyFile{good("a", "S9-1.\u0661")}, "names no S<N>"},
		{"a no-break space for the blank", []strategyFile{file("a", "---\nid:\u00a0S9-1.1\n---\n")}, "names no S<N>"},
		{"no blank after the colon", []strategyFile{file("a", "---\nid:S9-1.1\n---\n")}, "names no S<N>"},
		{"empty id", []strategyFile{file("a", "---\nid:\n---\n")}, "names no S<N>"},
		{"below the frontmatter", []strategyFile{file("a", "---\nx: y\n---\nid: S9-1.1\n")}, "a:4: REFUSED -- the `id:` line is not inside"},
		{"frontmatter never closed", []strategyFile{file("a", "---\nid: S9-1.1\n")}, "a:2: REFUSED -- the `id:` line is not inside"},
		{"a carriage return on line 1", []strategyFile{file("a", "---\r\nid: S9-1.1\r\n---\r\n")}, "a:1: REFUSED -- the frontmatter does not open"},
		{"a byte order mark", []strategyFile{file("a", "\ufeff---\nid: S9-1.1\n---\n")}, "a:1: REFUSED -- the frontmatter does not open"},
		{"a blank line above it", []strategyFile{file("a", " \n\n---\nid: S9-1.1\n---\n"), good("b", "S9-1.2")}, "a:3: REFUSED -- the frontmatter does not open"},
		{"blank lines and no frontmatter", []strategyFile{file("a", "\n# Notes\n---\nid: S9-1.1\n---\n"), file("b", "\n\n"), good("c", "S9-1.2")}, "S9-1.2"},
		{"a blank after the closing line", []strategyFile{file("a", "---\nid: S9-1.1\n--- \t\n")}, "S9-1.1"},
		{"one number, two spellings", []strategyFile{good("a", "S9-1.1"), good("b", "S9-01.1"), good("c", "S9-1.01")}, "a:0: REFUSED -- its id S9-1.1 names story 1.1, and more than one file does: a, b, c\nb:0:"},
		{"zero is a number", []strategyFile{good("a", "S9-0.1"), good("b", "S9-1.0"), good("c", "S9-1.00")}, "b:0: REFUSED -- its id S9-1.0 names story 1.0, and more than one file does: b, c"},
		{"one id twice", []strategyFile{good("a", "S9-1.1"), good("b", "S9-1.2"), good("c", "S9-1.1")}, "a:0: REFUSED -- its id S9-1.1 names story 1.1, and more than one file does: a, c\nc:0:"},
		{"two sprints, one strategy id", []strategyFile{good("a", "S9-1.1"), good("b", "S8-1.1")}, "more than one file does: a, b"},
		{"a NUL", []strategyFile{file("a", "---\nid: S9-1.1\n---\nx\x00y\n")}, "a:4: REFUSED -- the line holds a NUL"},
	} {
		stories, bad := strategyStories(k.files)
		var ids []string
		for _, s := range stories {
			ids = append(ids, s.ID)
		}
		got := strings.Join(ids, " ")
		if len(bad) > 0 {
			got = strategyTexts(bad)
		}
		if got != k.want && (len(bad) == 0 || !strings.Contains(got, k.want)) {
			t.Errorf("%s: got %q, want %q", k.name, got, k.want)
		}
	}
}

func TestStrategyCounts(t *testing.T) {
	body := "## Acceptance Criteria\n- **AC2** (a) (b)\n- **AC2a** x\n- **AC21** x\n"
	files := []strategyFile{{"s", strategyDoc("S9-1.1", body)}}
	for _, k := range []struct{ given, want string }{
		{"", "AC2a AC2b AC2a- AC21-"},
		{"S9-1.1:AC2=3", "AC2a AC2b AC2c AC2a- AC21-"},
		{"S9-1.1:AC2a=2", "AC2a AC2b AC2aa AC2ab AC21-"},
		{"S9-1.1:AC2=0", "AC2- AC2a- AC21-"},
		{"S9-1.1:AC2=1", "AC2- AC2a- AC21-"},
		{"S9-1.1:AC2=002", "AC2a AC2b AC2a- AC21-"},
		{"S9-1.2:AC2=3", "AC2a AC2b AC2a- AC21-"},
		{"S9-1.1:AC2=26", "AC2a AC2b AC2c AC2d AC2e AC2f AC2g AC2h AC2i AC2j AC2k AC2l AC2m AC2n AC2o AC2p AC2q AC2r AC2s AC2t AC2u AC2v AC2w AC2x AC2y AC2z AC2a- AC21-"},
		{"S9-1.1:AC2=27", "more cases than there are letters"},
		{"S9-1.1:AC2=2000", "is not <story id>"},
		{"S9-1.1:AC2=x", "is not <story id>"},
		{"S9-1.1:AC2=", "is not <story id>"},
		{"S9-1.1:AC2=3 S9-1.1:AC21=2", "is not <story id>"},
		{"S9-1.1:AC2=3,S9-1.1:AC2=4", "names S9-1.1:AC2 twice"},
	} {
		var given []string
		if k.given != "" {
			given = strings.Split(k.given, ",")
		}
		counts, why := strategyReadCounts(given)
		rows, bad := strategyRowsOf(files, counts)
		if bad != "" {
			t.Fatal(bad)
		}
		got := strategyShort(rows)
		if why != "" {
			got = why
		}
		if got != k.want && (why == "" || !strings.Contains(why, k.want)) {
			t.Errorf("%q: got %q, want %q", k.given, got, k.want)
		}
	}
	stories, _ := strategyStories(files)
	if got := strategyUnused(strategyCounts{"S9-1.1:AC2": 2, "S9-1.1:AC3": 2, "S9-1.2:AC2": 2}, stories); fmt.Sprint(got) != "[S9-1.1:AC3 S9-1.2:AC2]" {
		t.Errorf("unused: %v", got)
	}
}
