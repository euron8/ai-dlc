package checks

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// escTestRules is a rules file publishing the set the tests judge by.
const escTestRules = "# Escalations\n\n**S" + "tatus:** HARD_BLOCK | DECIDED_AUTONOMOUSLY | DEFERRAL_REQUEST | OPERATOR_DECISION\n\ntext\n\n**Terminal statuses** (set at resolution, never at authorship): `RESOLVED | OVERRIDDEN | SUPPRESSED`\n"

func escTestVocab(t *testing.T) escVocab {
	t.Helper()
	v, ok := escVocabOf(escLines([]byte(escTestRules)))
	if !ok {
		t.Fatal("the test rules give no set")
	}
	return v
}

func escTestPut(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// escTestRulesPath is where a root keeps the rules file, by layout.
func escTestRulesPath(root string, installed bool) string {
	dir := "core"
	if installed {
		dir = ".claude"
	}
	return filepath.Join(root, dir, "skills", "ai-dlc", "escalations"+".md")
}

func escTestPending(root string) string {
	return filepath.Join(root, "docs", "escalations", "pending"+".md")
}

func escTestLedger(root string, archive bool) string {
	name := "push-candidate-ledger"
	if archive {
		name += ".archive"
	}
	return filepath.Join(root, "_bmad-output", "ai-dlc-update", name+".md")
}

func TestEscVocab(t *testing.T) {
	v := escTestVocab(t)
	if got := strings.Join(v.Sorted, " "); got != "DECIDED_AUTONOMOUSLY DEFERRAL_REQUEST HARD_BLOCK OPERATOR_DECISION OVERRIDDEN RESOLVED SUPPRESSED" {
		t.Errorf("the set: %s", got)
	}
	if !v.Terminal["RESOLVED"] || !v.Terminal["SUPPRESSED"] || v.Terminal["HARD_BLOCK"] || len(v.Terminal) != 3 {
		t.Errorf("the terminal set: %v", v.Terminal)
	}
	for status, want := range map[string]string{"HARD_BLOCK": EscClassOpen, "RESOLVED": EscClassClosed, "": EscClassUnclassified, "BOGUS": EscClassUnclassified, "(none)": EscClassUnclassified, "resolved": EscClassUnclassified} {
		if got := v.class(status); got != want {
			t.Errorf("class of %q: %s, want %s", status, got, want)
		}
	}
	terminalOnly := "**Terminal statuses**: `RESOLVED` | `OVERRIDDEN`\n"
	cases := []struct {
		name, text string
		ok         bool
		n          int
	}{
		{"widened", strings.Replace(escTestRules, "HARD_BLOCK |", "HARD_BLOCK | NEW_ONE |", 1), true, 8},
		{"narrowed to one line", terminalOnly, true, 2},
		{"one token left", "**Terminal statuses**: `RESOLVED`\n", false, 1},
		{"no line", "# Escalations\ntext RESOLVED | OVERRIDDEN\n", false, 0},
		{"the small-letter label publishes nothing", "**s" + "tatus:** `A_B` | `C_D`\n", false, 0},
		{"a label that does not open its line", "- **S" + "tatus:** `A_B` | `C_D`\n", false, 0},
		{"empty", "", false, 0},
	}
	for _, c := range cases {
		got, ok := escVocabOf(escLines([]byte(c.text)))
		if ok != c.ok || len(got.Sorted) != c.n {
			t.Errorf("%s: ok=%v tokens=%v; want ok=%v n=%d", c.name, ok, got.Sorted, c.ok, c.n)
		}
	}
}

func escTestRead(t *testing.T, text string) escStatusRead {
	t.Helper()
	doc, err := record.SuppressEntriesParse([]byte(text))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	read, err := escStatusOf("p", doc, escTestVocab(t))
	if err != nil {
		t.Fatalf("status: %v", err)
	}
	return read
}

func escTestFindings(fs []EscFinding) string {
	var out []string
	for _, f := range fs {
		out = append(out, fmt.Sprintf("%s@%d[%s]", f.Kind, f.Line, f.Token))
	}
	return strings.Join(out, " ")
}

func TestEscStatusOf(t *testing.T) {
	st := escTestStatus
	cases := []struct {
		name, text string
		judged     int
		findings   string
	}{
		{"every published token", "## 2030-01-01 a\n" + st + "HARD_BLOCK\n### b\n" + st + "DEFERRAL_REQUEST\n### c\n" + st + "OPERATOR_DECISION\n### d\n" + st + "DECIDED_AUTONOMOUSLY\n### e\n" + st + "RESOLVED\n### f\n" + st + "OVERRIDDEN\n### g\n" + st + "SUPPRESSED\n", 7, ""},
		{"out of the set", "## 2030-01-01 a\n" + st + "DONE\n", 1, "out-of-vocab@2[DONE]"},
		{"a dated entry with no status", "## 2030-01-01 a\ntext\n", 0, "statusless@1[]"},
		{"an undated section with no status", "## Open items\ntext\n", 0, ""},
		{"an undated section with a bad status is still judged", "## Open items\n" + st + "DONE\n", 1, "out-of-vocab@2[DONE]"},
		{"a status under a level-three record answers for the dated entry", "## 2030-01-01 a\ntext\n### part\n" + st + "RESOLVED\n", 1, ""},
		{"a level-three record alone is no entry", "### 2030-01-01 a\ntext\n", 0, ""},
		{"an appended resolution wins", "## 2030-01-01 a\n" + st + "DONE\ntext\n" + st + "RESOLVED\n", 1, ""},
		{"an appended bad status wins", "## 2030-01-01 a\n" + st + "RESOLVED\ntext\n" + st + "DONE\n", 1, "out-of-vocab@4[DONE]"},
		{"prose above the field does not outrank it", "## 2030-01-01 a\nit had no " + st + "It was bare\n" + st + "RESOLVED\n", 1, ""},
		{"prose below the field does not outrank it", "## 2030-01-01 a\n" + st + "RESOLVED\nit had no " + st + "It was bare\n", 1, ""},
		{"a mid-line status that is all the entry has is judged", "## 2030-01-01 a\n- " + st + "DONE\n", 1, "out-of-vocab@2[DONE]"},
		{"a mid-line status that is all the entry has, sound", "## 2030-01-01 a\n- " + st + "HARD_BLOCK\n", 1, ""},
		{"inline lines are each judged", "## Items\n**[A-1]** S" + "tatus: HARD_BLOCK\n\n**[A-2]** S" + "tatus: DONE\n\n**[A-3]** S" + "tatus:\n", 3, "out-of-vocab@4[DONE] out-of-vocab@6[(none)]"},
		{"an inline line in small letters and marks", "## Items\n**[A-1]** s" + "tatus: `resolved`\n", 1, "out-of-vocab@2[resolved]"},
		{"a backtick mention is no inline line", "## Items\ntext `**[A-1]** S" + "tatus: DONE`\n", 0, ""},
		{"a prose mention is no inline line", "## Items\nsee **[A-1]** S" + "tatus: DONE\n", 0, ""},
		{"an earlier line of an id is still judged", "## Items\n**[A-1]** S" + "tatus: DONE\n\n**[A-1]** S" + "tatus: RESOLVED\n", 2, "out-of-vocab@2[DONE]"},
		{"findings in line order", "## 2030-01-01 a\ntext\n## 2030-01-02 b\n" + st + "DONE\n## 2030-01-03 c\n", 1, "statusless@1[] out-of-vocab@4[DONE] statusless@5[]"},
	}
	for _, c := range cases {
		read := escTestRead(t, c.text)
		if read.Judged != c.judged || escTestFindings(read.Findings) != c.findings {
			t.Errorf("%s: judged %d, findings %q; want %d, %q", c.name, read.Judged, escTestFindings(read.Findings), c.judged, c.findings)
		}
		for _, f := range read.Findings {
			if f.Path != "p" || f.Header == "" {
				t.Errorf("%s: a finding without its path or heading: %+v", c.name, f)
			}
		}
	}
}

func TestEscStatusOfRefuses(t *testing.T) {
	v := escTestVocab(t)
	for name, text := range map[string]string{
		"a tab in a heading that carries a status":    "## 2030-01-01 a\tb\n" + escTestStatus + "RESOLVED\n",
		"a wide blank where an inline line needs one": "## Items\n**[A-1]**\u2003S" + "tatus: DONE\n",
		"a wide blank before an inline token":         "## Items\n**[A-1]** S" + "tatus:\u2003DONE\n",
		"a line of wide blanks beside an inline line": "## Items\n**[A-1]** S" + "tatus: HARD_BLOCK\n\u2003\ntext\n",
		"a wide blank before a core-ambiguity label":  "## Items\n\u2003Core ambiguity: PC-S1-A\n",
		"a dotted capital in a core-ambiguity label":  "## Items\nCore amb\u0130guity: PC-S1-A\n",
		"a wide blank around none":                    "## Items\nCore ambiguity: none\u2003\n",
	} {
		doc, err := record.SuppressEntriesParse([]byte(text))
		if err != nil {
			t.Errorf("%s: the entry reader refused first, so this rule's refusal was not reached: %v", name, err)
			continue
		}
		if _, err := escStatusOf("p", doc, v); err == nil {
			t.Errorf("%s: read without a refusal", name)
		}
	}
	for name, text := range map[string]string{
		"a tab in a heading that carries no status":  "## Open\titems\ntext\n",
		"a wide blank inside an inline entry's text": "## Items\n**[A-1]** S" + "tatus: HARD_BLOCK the\u2003reason\n",
		"a line of wide blanks with no inline line":  "## 2030-01-01 a\n" + escTestStatus + "RESOLVED\n\u2003\ntext\n",
		"a wide blank inside a core-ambiguity value": "## Items\nCore ambiguity: PC-S1-A\u2003and more\n",
	} {
		doc, err := record.SuppressEntriesParse([]byte(text))
		if err != nil {
			t.Errorf("%s: the reader refused: %v", name, err)
			continue
		}
		if _, err := escStatusOf("p", doc, v); err != nil {
			t.Errorf("%s: refused: %v", name, err)
		}
	}
}

func TestEscCoreLine(t *testing.T) {
	cases := []struct {
		line   string
		opener bool
		field  bool
		ids    string
	}{
		{"Core ambiguity: PC-S12-SOME-SLUG", false, true, "PC-S12-SOME-SLUG"},
		{"core ambiguity: PC-S12-A and PC-S13-B-2.", false, true, "PC-S12-A,PC-S13-B-2"},
		{"CORE AMBIGUITY: PC-S12-A", false, true, "PC-S12-A"},
		{"**Core ambiguity:** PC-S12-A", false, true, "PC-S12-A"},
		{"**Core ambiguity**: PC-S12-A", false, true, "PC-S12-A"},
		{"  - Core ambiguity: PC-S12-A", false, true, "PC-S12-A"},
		{"- **core ambiguity:** the rule is unclear", false, true, ""},
		{"Core ambiguity:", false, true, ""},
		{"Core ambiguity: none", false, false, ""},
		{"Core ambiguity: None.", false, false, ""},
		{"Core ambiguity:   NONE  ", false, false, ""},
		{"**Core ambiguity:** none", false, false, ""},
		{"Core ambiguity: none, see PC-S12-A", false, true, "PC-S12-A"},
		{"Core ambiguity: none..", false, true, ""},
		{"Core ambiguity: nonesuch", false, true, ""},
		{"Core ambiguity PC-S12-A", false, false, ""},
		{"The Core ambiguity: PC-S12-A", false, false, ""},
		{"* Core ambiguity: PC-S12-A", false, false, ""},
		{"-Core ambiguity: PC-S12-A", false, false, ""},
		{"`Core ambiguity:` is a field name", false, false, ""},
		{"Core ambiguity: pc-s12-a", false, true, ""},
		{"Core ambiguity: PC-S-A", false, true, ""},
		{"**[A-1]** S" + "tatus: HARD_BLOCK. Core ambiguity: PC-S12-A", true, true, "PC-S12-A"},
		{"**[A-1]** S" + "tatus: HARD_BLOCK. **Core ambiguity:** none", true, false, ""},
		{"**[A-1]** S" + "tatus: HARD_BLOCK. See `Core ambiguity:` in the rules", true, false, ""},
		{"**[A-1]** S" + "tatus: HARD_BLOCK. See `Core ambiguity:` then Core ambiguity: PC-S12-A", true, true, "PC-S12-A"},
		{"**[A-1]** S" + "tatus: HARD_BLOCK. Core ambiguity is discussed", true, false, ""},
		{"text. Core ambiguity: PC-S12-A", false, false, ""},
	}
	for _, c := range cases {
		ids, field, _ := escPlain.core(c.line, c.opener)
		if field != c.field || strings.Join(ids, ",") != c.ids {
			t.Errorf("%q: field=%v ids=%v; want %v %q", c.line, field, ids, c.field, c.ids)
		}
	}
}

func TestEscCoreFindings(t *testing.T) {
	core := []escCoreLine{{Line: 3, IDs: []string{"PC-S1-A"}}, {Line: 5}, {Line: 7, IDs: []string{"PC-S1-A", "PC-S1-GONE", "PC-S1-ALSO-GONE"}}}
	ids := map[string]bool{"PC-S1-A": true}
	if got := escTestFindings(escCoreFindings("p", core, ids, 1)); got != "core-ambiguity@5[] core-ambiguity@7[PC-S1-GONE] core-ambiguity@7[PC-S1-ALSO-GONE]" {
		t.Errorf("with a ledger: %s", got)
	}
	if got := escTestFindings(escCoreFindings("p", core, ids, 0)); got != "core-ambiguity@3[] core-ambiguity@5[] core-ambiguity@7[]" {
		t.Errorf("with no ledger every line fails: %s", got)
	}
	if got := escCoreFindings("p", nil, ids, 0); got != nil {
		t.Errorf("no field line: %v", got)
	}
}

func TestEscStatusExit(t *testing.T) {
	cases := []struct {
		status, core int
		failed       bool
		want         int
	}{{0, 0, false, 0}, {1, 0, false, 1}, {1, 0, true, 1}, {0, 0, true, 2}, {0, 2, true, 2}, {0, 2, false, 1}, {3, 2, false, 1}}
	for _, c := range cases {
		if got := escStatusExit(c.status, c.core, c.failed); got != c.want {
			t.Errorf("status %d core %d ledger failed %v: exit %d, want %d", c.status, c.core, c.failed, got, c.want)
		}
	}
}

func TestEscOpenReportAndRows(t *testing.T) {
	st := escTestStatus
	var b strings.Builder
	for i := 1; i <= 39; i++ {
		fmt.Fprintf(&b, "## 2030-01-%02d closed %d\n%sRESOLVED\nbody\n\n", i%28+1, i, st)
	}
	b.WriteString("## 2030-02-01 the open one\n" + st + "HARD_BLOCK\nwhy it blocks\n\nmore\n\n")
	read := escTestRead(t, b.String())
	out, counts, truncated := escOpenReport(read.Open, escLines([]byte(b.String())), escTestVocab(t), escOpenBudget)
	want := []string{"L157-162 ## 2030-02-01 the open one", st + "HARD_BLOCK\nwhy it blocks\n\nmore", "OPEN 1 of 40"}
	if !reflect.DeepEqual(out, want) || counts.Open != 1 || counts.Total != 40 || truncated != 0 {
		t.Errorf("forty entries, one open:\n got %q (%+v, %d)\nwant %q", out, counts, truncated, want)
	}

	text := "## 2030-01-01 deferral\n" + st + "DEFERRAL_REQUEST\nd body\n" +
		"## 2030-01-02 block\n" + st + "HARD_BLOCK\nb body\n" +
		"## 2030-01-03 decision\n" + st + "OPERATOR_DECISION\n" +
		"## 2030-01-04 own\n" + st + "DECIDED_AUTONOMOUSLY\n" +
		"## 2030-01-05 decision two\n" + st + "OPERATOR_DECISION\n" +
		"## 2030-01-06 bare\ntext\n" +
		"## 2030-01-07 odd\n" + st + "DONE\n" +
		"## 2030-01-08 closed\n" + st + "SUPPRESSED\n" +
		"## Section\n" +
		"**[X-1]** S" + "tatus: HARD_BLOCK first\nits line\n\n" +
		"**[X-2]** S" + "tatus: DEFERRAL_REQUEST\n\n" +
		"**[X-1]** S" + "tatus: RESOLVED later\n\n" +
		"**[X-3]** S" + "tatus:\n"
	read = escTestRead(t, text)
	out, counts, truncated = escOpenReport(read.Open, escLines([]byte(text)), escTestVocab(t), escOpenBudget)
	want = []string{
		"L4-6 ## 2030-01-02 block", st + "HARD_BLOCK\nb body",
		"L1-3 ## 2030-01-01 deferral", st + "DEFERRAL_REQUEST\nd body",
		"L23-23 **[X-2]**",
		"STATUSLESS-OPEN:", "L13-14 ## 2030-01-06 bare",
		"OPEN-UNACTED OPERATOR_DECISION 2", "OPEN-UNACTED DECIDED_AUTONOMOUSLY 1", "OPEN-UNACTED DONE 1", "OPEN-UNACTED (none) 1",
		"OPEN 9 of 11",
	}
	if !reflect.DeepEqual(out, want) || truncated != 0 {
		t.Errorf("the report:\n got %q\nwant %q", out, want)
	}

	// The rows: one per dated entry, one per inline line, an id's last status on each of its lines.
	var rows []string
	for _, r := range read.Entries {
		rows = append(rows, escEntryLine(r))
	}
	wantRows := []string{
		"ENTRY\t1-3\tDEFERRAL_REQUEST\topen\t## 2030-01-01 deferral",
		"ENTRY\t4-6\tHARD_BLOCK\topen\t## 2030-01-02 block",
		"ENTRY\t7-8\tOPERATOR_DECISION\topen\t## 2030-01-03 decision",
		"ENTRY\t9-10\tDECIDED_AUTONOMOUSLY\topen\t## 2030-01-04 own",
		"ENTRY\t11-12\tOPERATOR_DECISION\topen\t## 2030-01-05 decision two",
		"ENTRY\t13-14\t-\tunclassified\t## 2030-01-06 bare",
		"ENTRY\t15-16\tDONE\tunclassified\t## 2030-01-07 odd",
		"ENTRY\t17-18\tSUPPRESSED\tclosed\t## 2030-01-08 closed",
		"ENTRY\t20-21\tRESOLVED\tclosed\t**[X-1]**",
		"ENTRY\t23-23\tDEFERRAL_REQUEST\topen\t**[X-2]**",
		"ENTRY\t25-25\tRESOLVED\tclosed\t**[X-1]**",
		"ENTRY\t27-27\t(none)\tunclassified\t**[X-3]**",
	}
	if !reflect.DeepEqual(rows, wantRows) {
		t.Errorf("the rows:\n got %q\nwant %q", rows, wantRows)
	}
	// The rows and the report's counts agree once an inline id is counted by its last row.
	lastOf := map[string]int{}
	for i, r := range read.Entries {
		if r.Inline {
			lastOf[r.Header] = i
		}
	}
	open, total := 0, 0
	for i, r := range read.Entries {
		if r.Inline && lastOf[r.Header] != i {
			continue
		}
		total++
		if r.Class != EscClassClosed {
			open++
		}
		if r.Class != EscClassOpen && r.Class != EscClassClosed && r.Class != EscClassUnclassified {
			t.Errorf("row %d has class %q", i, r.Class)
		}
	}
	if open != counts.Open || total != counts.Total {
		t.Errorf("rows give open %d of %d, the report %d of %d", open, total, counts.Open, counts.Total)
	}
	if len(rows) != 12 {
		t.Errorf("%d rows, want 12:\n%s", len(rows), strings.Join(rows, "\n"))
	}
	lines := escLines([]byte(text))
	for _, r := range read.Entries {
		if r.First < 1 || r.Last > len(lines) || r.First > r.Last || lines[r.First-1] != r.Header && !r.Inline {
			t.Errorf("row %+v does not span its own lines", r)
		}
		if r.Inline && !strings.HasPrefix(lines[r.First-1], r.Header) {
			t.Errorf("inline row %+v does not open at its line", r)
		}
	}
}

func TestEscOpenReportBudget(t *testing.T) {
	st := escTestStatus
	big := strings.Repeat("x", 7000)
	text := "## 2030-01-01 one\n" + st + "HARD_BLOCK\n" + big + "\n## 2030-01-02 two\n" + st + "HARD_BLOCK\n" + big + "\n## 2030-01-03 three\n" + st + "DEFERRAL_REQUEST\nsmall\n"
	read := escTestRead(t, text)
	out, _, truncated := escOpenReport(read.Open, escLines([]byte(text)), escTestVocab(t), escOpenBudget)
	want := []string{
		"L1-3 ## 2030-01-01 one", st + "HARD_BLOCK\n" + big,
		"L4-6 ## 2030-01-02 two",
		"L7-9 ## 2030-01-03 three", st + "DEFERRAL_REQUEST\nsmall",
		"TRUNCATED 1 body(ies); each range below is one entry:", "TRUNCATED read lines 4-6",
		"OPEN 3 of 3",
	}
	if !reflect.DeepEqual(out, want) || truncated != 1 {
		t.Errorf("the budget: truncated %d\n got %.200q\nwant %.200q", truncated, out, want)
	}
	// A body exactly at what is left is printed; one byte more is not.
	body := st + "HARD_BLOCK\nab"
	text = "## 2030-01-01 one\n" + body + "\n"
	read = escTestRead(t, text)
	if _, _, n := escOpenReport(read.Open, escLines([]byte(text)), escTestVocab(t), len(body)); n != 0 {
		t.Error("a body of exactly the budget is cut")
	}
	if _, _, n := escOpenReport(read.Open, escLines([]byte(text)), escTestVocab(t), len(body)-1); n != 1 {
		t.Error("a body one byte over the budget is printed")
	}
}

// escTestStatusWorld is a World whose root holds the rules file.
func escTestStatusWorld(t *testing.T, opts ...basetest.Option) (base.World, *basetest.Control) {
	t.Helper()
	w, c := basetest.World(t, opts...)
	escTestPut(t, escTestRulesPath(w.Root, w.Layout == base.Installed), escTestRules)
	return w, c
}

func TestEscStatusVerbs(t *testing.T) {
	basetest.Beside(t)
	st := escTestStatus
	sound := "## 2030-01-01 a\n" + st + "HARD_BLOCK\nbody\n"
	cases := []struct {
		name   string
		text   *string // nil: no file
		ledger string  // "": none; "dir": a directory in its place
		exit   int
		skip   bool
		rules  string
	}{
		{"sound", &sound, "", 0, false, ""},
		{"absent", nil, "", 0, true, ""},
		{"empty", escStr(""), "", 0, true, ""},
		{"white space only", escStr(" \n\t\n"), "", 0, true, ""},
		{"a heading only", escStr("## Open items\n"), "", 0, false, ""},
		{"statusless", escStr("## 2030-01-01 a\ntext\n"), "", 1, false, "esc-statusless"},
		{"out of the set", escStr("## 2030-01-01 a\n" + st + "DONE\n"), "", 1, false, "esc-out-of-vocab"},
		{"core ambiguity with no ledger", escStr(sound + "Core ambiguity: PC-S1-A\n"), "", 1, false, "esc-core-ambiguity"},
		{"core ambiguity resolved", escStr(sound + "Core ambiguity: PC-S1-A\n"), "## PC-S1-A the candidate\n", 0, false, ""},
		{"core ambiguity resolved by a list row", escStr(sound + "Core ambiguity: PC-S1-A\n"), "- **PC-S1-A** the candidate\n", 0, false, ""},
		{"core ambiguity dangling", escStr(sound + "Core ambiguity: PC-S1-A\n"), "## PC-S1-AB longer id\n#### PC-S1-A too deep\ntext PC-S1-A\n", 1, false, "esc-core-ambiguity"},
		{"core ambiguity none", escStr(sound + "Core ambiguity: none\n"), "", 0, false, ""},
		{"a ledger that cannot be read", escStr(sound + "Core ambiguity: PC-S1-A\n"), "dir", 2, false, ""},
		{"a ledger that cannot be read beside a status finding", escStr("## 2030-01-01 a\n" + st + "DONE\nCore ambiguity: PC-S1-A\n"), "dir", 1, false, "esc-out-of-vocab"},
		{"a ledger that cannot be read and no field line", &sound, "dir", 0, false, ""},
		{"not valid UTF-8", escStr("## 2030-01-01 a\xff\n" + st + "HARD_BLOCK\n"), "", 2, false, ""},
	}
	for _, c := range cases {
		w, ctl := escTestStatusWorld(t)
		p := escTestPending(w.Root)
		if c.text != nil {
			escTestPut(t, p, *c.text)
		}
		switch c.ledger {
		case "":
		case "dir":
			if err := os.MkdirAll(escTestLedger(w.Root, false), 0o755); err != nil {
				t.Fatal(err)
			}
		default:
			escTestPut(t, escTestLedger(w.Root, false), c.ledger)
		}
		for _, verb := range []func(base.World, []string) base.Result{EscStatus, EscOpen} {
			res := verb(w, []string{p})
			if res.Exit != c.exit || (res.Status == "SKIP") != c.skip || c.skip && res.Reason != "empty" {
				t.Errorf("%s: exit %d status %q reason %q; want exit %d skip %v\n%s", c.name, res.Exit, res.Status, res.Reason, c.exit, c.skip, ctl.Stderr())
			}
			rules := map[string]bool{}
			for _, f := range res.Findings {
				rules[f.Rule] = true
				if f.Path != p || f.Line < 1 {
					t.Errorf("%s: a finding without the file and line: %+v", c.name, f)
				}
			}
			if c.rules == "" && len(rules) != 0 || c.rules != "" && (len(rules) != 1 || !rules[c.rules]) {
				t.Errorf("%s: finding rules %v, want %q", c.name, rules, c.rules)
			}
		}
		// The default file is the work tree's own.
		if res := EscStatus(w, nil); res.Exit != c.exit {
			t.Errorf("%s: with no argument exit %d, want %d", c.name, res.Exit, c.exit)
		}
	}
}

func escStr(s string) *string { return &s }

func TestEscStatusVerbFileStates(t *testing.T) {
	w, _ := escTestStatusWorld(t)
	p := escTestPending(w.Root)
	if err := os.MkdirAll(p, 0o755); err != nil {
		t.Fatal(err)
	}
	if res := EscStatus(w, []string{p}); res.Exit != 2 {
		t.Errorf("a directory in the file's place: exit %d, want 2", res.Exit)
	}
	if err := os.Remove(p); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(w.Root, "nowhere"), p); err != nil {
		t.Fatal(err)
	}
	if res := EscStatus(w, []string{p}); res.Exit != 2 {
		t.Errorf("a link that leads nowhere: exit %d, want 2", res.Exit)
	}
	if err := os.Remove(p); err != nil {
		t.Fatal(err)
	}
	escTestPut(t, p, "## 2030-01-01 a\n"+escTestStatus+"HARD_BLOCK\n")
	if os.Getuid() != 0 {
		if err := os.Chmod(p, 0); err != nil {
			t.Fatal(err)
		}
		if res := EscStatus(w, []string{p}); res.Exit != 2 {
			t.Errorf("a file that cannot be read: exit %d, want 2", res.Exit)
		}
		if err := os.Chmod(p, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if res := EscStatus(w, []string{p, "second"}); res.Exit != 2 {
		t.Errorf("two arguments: exit %d, want 2", res.Exit)
	}
	if res := EscStatus(w, []string{""}); res.Exit != 2 {
		t.Errorf("an empty argument: exit %d, want 2", res.Exit)
	}
	// The set could not be read: no verdict.
	escTestPut(t, escTestRulesPath(w.Root, false), "**Terminal statuses**: `RESOLVED`\n")
	if res := EscStatus(w, []string{p}); res.Exit != 2 {
		t.Errorf("a rules file that lost a line: exit %d, want 2", res.Exit)
	}
	if err := os.Remove(escTestRulesPath(w.Root, false)); err != nil {
		t.Fatal(err)
	}
	if res := EscStatus(w, []string{p}); res.Exit != 2 {
		t.Errorf("no rules file: exit %d, want 2", res.Exit)
	}
}

func TestEscStatusVerbsPrint(t *testing.T) {
	st := escTestStatus
	text := "## 2030-01-01 a\n" + st + "HARD_BLOCK\nbody\n## 2030-01-02 b\n" + st + "DONE\n**[X-1]** S" + "tatus: RESOLVED\n"
	w, ctl := escTestStatusWorld(t)
	p := escTestPending(w.Root)
	escTestPut(t, p, text)
	res := EscOpen(w, []string{p})
	wantOpen := "L1-3 ## 2030-01-01 a\n" + st + "HARD_BLOCK\nbody\nOPEN-UNACTED DONE 1\nOPEN 2 of 3\n"
	if res.Exit != 1 || ctl.Stdout() != wantOpen {
		t.Errorf("open at exit %d printed:\n%q\nwant:\n%q", res.Exit, ctl.Stdout(), wantOpen)
	}
	want := map[string]string{"entries": "3", "open": "2", "total": "3", "statusless": "0", "out_of_vocab": "1", "core_ambiguity": "0", "truncated": "0"}
	if !reflect.DeepEqual(res.Values, want) {
		t.Errorf("values %v, want %v", res.Values, want)
	}

	w, _ = escTestStatusWorld(t)
	p = escTestPending(w.Root)
	escTestPut(t, p, text)
	out, res := escTestEntries(w, p)
	wantRows := "ENTRY\t1-3\tHARD_BLOCK\topen\t## 2030-01-01 a\nENTRY\t4-6\tDONE\tunclassified\t## 2030-01-02 b\nENTRY\t6-6\tRESOLVED\tclosed\t**[X-1]**\n"
	if res.Exit != 1 || out != wantRows {
		t.Errorf("entries at exit %d:\n%q\nwant:\n%q", res.Exit, out, wantRows)
	}

	w, ctl = escTestStatusWorld(t)
	p = escTestPending(w.Root)
	escTestPut(t, p, text)
	if res = EscStatus(w, []string{p}); res.Exit != 1 || ctl.Stdout() != "" {
		t.Errorf("the verdict verb printed on Stdout: %q", ctl.Stdout())
	}

	rows, counts, res := EscRows(w, p)
	if res.Exit != 1 || len(rows) != 3 || counts.Open != 2 || counts.Total != 3 || !rows[2].Inline || rows[1].Class != EscClassUnclassified {
		t.Errorf("EscRows: exit %d rows %+v counts %+v", res.Exit, rows, counts)
	}
}

func TestEscScanJudgesTheRootGiven(t *testing.T) {
	// The program's own project publishes the usual set; the root asked about publishes another, in the
	// installed layout, and holds its own ledger.
	w, ctl := escTestStatusWorld(t)
	other := t.TempDir()
	escTestPut(t, escTestRulesPath(other, true), "**S"+"tatus:** `PARKED` | `HARD_BLOCK`\n**Terminal statuses**: `RESOLVED`\n")
	escTestPut(t, escTestLedger(other, true), "### PC-S9-THEIRS archived\n")
	p := escTestPending(other)
	escTestPut(t, p, "## 2030-01-01 a\n"+escTestStatus+"PARKED\nCore ambiguity: PC-S9-THEIRS\n## 2030-01-02 b\n"+escTestStatus+"SUPPRESSED\n## 2030-01-03 c\ntext\nCore ambiguity: PC-S9-OURS\n")
	got, exit := EscScan(w, other, p)
	if exit != 1 || escTestFindings(got) != "out-of-vocab@5[SUPPRESSED] statusless@6[] core-ambiguity@8[PC-S9-OURS]" {
		t.Errorf("by the other root: exit %d findings %s", exit, escTestFindings(got))
	}
	for _, f := range got {
		if f.Path != p {
			t.Errorf("a finding names %q, want the file given", f.Path)
		}
	}
	// The same file by the program's own root: PARKED is outside its set and it holds no ledger.
	got, exit = EscScan(w, w.Root, p)
	if exit != 1 || escTestFindings(got) != "out-of-vocab@2[PARKED] statusless@6[] core-ambiguity@3[] core-ambiguity@8[]" {
		t.Errorf("by the program's own root: exit %d findings %s", exit, escTestFindings(got))
	}
	if ctl.Stdout() != "" || ctl.Stderr() != "" {
		t.Errorf("EscScan printed: %q %q", ctl.Stdout(), ctl.Stderr())
	}
	if _, exit := EscScan(w, t.TempDir(), p); exit != 2 {
		t.Errorf("a root with no rules file: exit %d, want 2", exit)
	}
}

func TestEscVerbNames(t *testing.T) {
	registered := map[string]bool{}
	for _, n := range base.Names() {
		registered[n] = true
	}
	for name, constant := range map[string]string{
		"check escalation-resolution": EscResolutionVerb,
		"check escalation-status":     EscStatusVerb,
		"check escalation-open":       EscOpenVerb,
	} {
		if name != constant || !registered[name] {
			t.Errorf("verb %q: constant %q, registered %v", name, constant, registered[name])
		}
	}
}

// The budget the verb gives the open report: a body just under it is printed, one just over is named by its
// line range instead.
func TestEscOpenVerbBudget(t *testing.T) {
	for _, c := range []struct {
		pad       int
		truncated string
	}{{11900, "0"}, {12100, "1"}} {
		w, ctl := escTestStatusWorld(t)
		p := escTestPending(w.Root)
		escTestPut(t, p, "## 2030-01-01 big\n"+escTestStatus+"HARD_BLOCK\n"+strings.Repeat("x", c.pad)+"\n")
		res := EscOpen(w, []string{p})
		if res.Exit != 0 || res.Values["truncated"] != c.truncated || strings.Contains(ctl.Stdout(), "TRUNCATED read lines 1-3") != (c.truncated == "1") {
			t.Errorf("a body of %d bytes: exit %d truncated %q", c.pad, res.Exit, res.Values["truncated"])
		}
	}
}

// A file with nothing the rule judges has no open report; one that holds any judged thing has its counts,
// zero included.
func TestEscOpenReportOnlyWhenSomethingWasJudged(t *testing.T) {
	st := escTestStatus
	for _, c := range []struct {
		name, text, ledger, want string
	}{
		{"a heading only", "## Open items\ntext\n", "", ""},
		{"prose only", "no heading here\n", "", ""},
		{"a level-three record with no status", "### 2030-01-01 part\ntext\n", "", ""},
		{"a core-ambiguity line that says none", "## Open items\nCore ambiguity: none\n", "", ""},
		{"an undated section with a status", "## Open items\n" + st + "RESOLVED\n", "", "OPEN 0 of 0\n"},
		{"a core-ambiguity field line alone", "## Open items\nCore ambiguity: PC-S1-A\n", "## PC-S1-A x\n", "OPEN 0 of 0\n"},
		{"a dated closed entry", "## 2030-01-01 a\n" + st + "RESOLVED\n", "", "OPEN 0 of 1\n"},
		{"an inline closed entry", "## Open items\n**[A-1]** S" + "tatus: RESOLVED\n", "", "OPEN 0 of 1\n"},
	} {
		w, ctl := escTestStatusWorld(t)
		p := escTestPending(w.Root)
		escTestPut(t, p, c.text)
		if c.ledger != "" {
			escTestPut(t, escTestLedger(w.Root, false), c.ledger)
		}
		if res := EscOpen(w, []string{p}); res.Exit != 0 || ctl.Stdout() != c.want {
			t.Errorf("%s: exit %d printed %q, want %q", c.name, res.Exit, ctl.Stdout(), c.want)
		}
	}
}

// A dated entry with no status is judged: its open report stands beside the finding.
func TestEscOpenReportOfAStatuslessEntry(t *testing.T) {
	w, ctl := escTestStatusWorld(t)
	p := escTestPending(w.Root)
	escTestPut(t, p, "## 2030-01-01 a\ntext\n")
	if res := EscOpen(w, []string{p}); res.Exit != 1 || !strings.HasSuffix(ctl.Stdout(), "OPEN 1 of 1\n") {
		t.Errorf("exit %d printed %q, want 1 and the counts", res.Exit, ctl.Stdout())
	}
}

// escEntryLine is one row as these tests compare it: its lines, status, class and heading, tabs between.
func escEntryLine(r EscRow) string {
	status := r.Status
	if status == "" {
		status = "-"
	}
	return fmt.Sprintf("ENTRY\t%d-%d\t%s\t%s\t%s", r.First, r.Last, status, r.Class, r.Header)
}

// escTestEntries is EscRows' rows, one a line, and its verdict.
func escTestEntries(w base.World, pending string) (string, base.Result) {
	rows, _, res := EscRows(w, pending)
	var b strings.Builder
	for _, r := range rows {
		b.WriteString(escEntryLine(r) + "\n")
	}
	return b.String(), res
}
