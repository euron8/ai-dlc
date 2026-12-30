package round

import (
	"reflect"
	"strings"
	"testing"

	"ai-dlc/internal/record"
	"ai-dlc/internal/seal"
)

func mergeReviewTestLines(lines ...string) []byte { return []byte(strings.Join(lines, "\n") + "\n") }

// mergeReviewTestRefused checks a refusal: want "" is none, else a part of its line.
func mergeReviewTestRefused(t *testing.T, name string, r *mergeReviewRefusal, want string) {
	t.Helper()
	switch {
	case r == nil && want != "":
		t.Errorf("%s: accepted, want a refusal with %q", name, want)
	case r != nil && want == "":
		t.Errorf("%s: %s", name, r.Line())
	case r != nil && !strings.Contains(r.Line(), want):
		t.Errorf("%s: %s, want %q in it", name, r.Line(), want)
	}
}

// Must-not 28: every kind of line a shard check reads.
func TestMergeReviewParse(t *testing.T) {
	data := mergeReviewTestLines(
		"reviewed-sha:  abc def ", // 1
		"reviewed-sha: second",
		"shard-verdict: NEEDS_REWORK",
		"handovers: 1  2",
		"### Acceptance criteria: x", // 5
		"## Deferred / other",
		"## Findings",
		"#### unclassed",
		"parts: 1, 2",
		"### critical (x)", // 10
		"#### one",
		"parts:01",
		"parts: 02 , 3",
		"handover: AC-1 AC-2",
		"handover-run: 1 AC-3 RED extra", // 15
		"handover:",
		"### Importantly",
		"#### two",
		"### Important",
		"#### three", // 20
		"## Other",
		"- parts: 9",
		"Handover: AC-1",
		"**handover:** AC-1",
		"#### no finding here", // 25
	)
	got := mergeReviewParse(data, "Critical", "Important")
	want := mergeReviewShard{
		Findings: []mergeReviewFinding{
			{Line: 8, PartsLines: 1, Parts: "1,2"},
			{Line: 11, PartsLines: 2, Parts: "02,3", HandOvers: 2, HandOverRuns: 1},
			{Line: 18, Parts: "-"},
			{Line: 20, Parts: "-"},
		},
		Hands:       []mergeReviewHandLine{{false, 14, 11, []string{"AC-1", "AC-2"}}, {true, 15, 11, []string{"1", "AC-3", "RED", "extra"}}, {false, 16, 11, []string{"-"}}},
		ReviewedSha: mergeReviewValue{2, "abc def", "abc"},
		Verdict:     mergeReviewValue{1, "NEEDS_REWORK", "NEEDS_REWORK"},
		Declared:    mergeReviewValue{1, "1_2", "1_2"},
		HasFindings: true, StrayParts: 22, StrayHand: 23, BadHand: 24,
		Criteria: 1, Deferred: 1, Critical: 1, Important: 1, Unclassed: 8,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
	if n := got.HandOverCount(); n != 2 {
		t.Errorf("%d hand-overs, want 2", n)
	}
	empty := mergeReviewParse(nil, "", "")
	if empty.HasFindings || empty.Verdict != (mergeReviewValue{0, "-", "-"}) {
		t.Errorf("an empty file reads %+v", empty)
	}
	// With no container names nothing is classed, and a heading still classes a finding as placed.
	bare := mergeReviewParse(mergeReviewTestLines("## Findings", "### Critical", "#### a"), "", "")
	if bare.Critical != 0 || bare.Unclassed != 0 || len(bare.Findings) != 1 {
		t.Errorf("no container names: %+v", bare)
	}
}

// Must-not 28: a fence hides what stands in it, under both characters, and only its own kind closes it.
func TestMergeReviewParseFences(t *testing.T) {
	for _, c := range []struct {
		name        string
		open, close string
		hidden      bool
	}{
		{"backticks", "```sh", "```", true},
		{"tildes", "~~~", "~~~~", true},
		{"a longer opening", "````", "```", true}, // never closed, so what follows is hidden too
		{"another character", "```", "~~~", true},
		{"a backtick in the opening line is no fence", "``` a`b", "text", false},
		{"two backticks are no fence", "``", "``", false},
	} {
		in := mergeReviewParse(mergeReviewTestLines("## Findings", c.open, "#### inside", c.close), "Critical", "Important")
		if hidden := len(in.Findings) == 0; hidden != c.hidden {
			t.Errorf("%s: hidden %v", c.name, hidden)
		}
	}
	after := mergeReviewParse(mergeReviewTestLines("~~~", "```", "~~~", "advisor: x", "## Findings", "#### a"), "", "")
	if len(after.Findings) != 1 {
		t.Errorf("what follows a closed fence is not read")
	}
}

func TestMergeReviewSameSet(t *testing.T) {
	data := mergeReviewTestLines("parts: 02, 1,1", "```", "parts: 3", "```")
	for _, c := range []struct {
		want []string
		same bool
	}{{[]string{"01", "02"}, true}, {[]string{"01"}, false}, {[]string{"01", "02", "03"}, false}, {[]string{"03"}, false}} {
		if got := mergeReviewSameSet(data, "parts", c.want); got != c.same {
			t.Errorf("%v: %v", c.want, got)
		}
	}
}

// Must-not 19, 28: the completion marker, its words and its hash.
func TestMergeReviewMarker(t *testing.T) {
	body := "## Findings\n\ntext\n"
	mark := mergeReviewMarkLabel + "review seat 01 key=01 sha=" + seal.Sha([]byte(body)) + " findings=2"
	if _, ok := record.MergeMarkerLast([]byte(body + mark + "\n\n")); !ok {
		t.Error("a marker on the last non-blank line is not seen")
	}
	for name, text := range map[string]string{
		"a line after it": body + mark + "\nmore\n", "an open fence": "```\n" + body + mark + "\n",
		"a carriage return": body + mark + "\r\n", "indented": body + " " + mark + "\n", "nothing": "",
	} {
		if _, ok := record.MergeMarkerLast([]byte(text)); ok {
			t.Errorf("%s: read as marked", name)
		}
	}
	m := mergeReviewMarkRead([]byte(body + mark))
	if !m.There || m.Shard != "01" || m.Keys != 1 || m.Key != "01" || m.Findings != "2" {
		t.Errorf("words: %+v", m)
	}
	for text, want := range map[string]string{
		body + mark: mergeReviewSealed, body + "x\n" + mark: mergeReviewBroken,
		body + mergeReviewMarkLabel + "sha=": mergeReviewBroken, body + mergeReviewMarkLabel + "a b 01": mergeReviewNoMarkSha,
	} {
		if got := mergeReviewSealOf([]byte(text)); got != want {
			t.Errorf("%q: %s, want %s", text, got, want)
		}
	}
}

// Must-not 17.
func TestMergeReviewRank(t *testing.T) {
	for gate, order := range map[string][]string{"code-review": {"APPROVED", "NEEDS_REWORK", "BLOCKED"}, "qa": {"PASS", "NEEDS_REWORK"}} {
		g, ok := mergeReviewGateOf(gate)
		if !ok {
			t.Fatalf("no gate %s", gate)
		}
		for i, v := range order {
			if g.Rank(v) != i+1 {
				t.Errorf("%s %s ranks %d", gate, v, g.Rank(v))
			}
		}
		for _, v := range []string{"", "-", "PASSED", "approved"} {
			if g.Rank(v) != 0 {
				t.Errorf("%s ranks %q", gate, v)
			}
		}
	}
	if g, _ := mergeReviewGateOf("qa"); g.Rank("BLOCKED") != 0 || g.Rank("APPROVED") != 0 {
		t.Error("qa ranks a code-review verdict")
	}
	if _, ok := mergeReviewGateOf("QA"); ok {
		t.Error("QA is no gate")
	}
}

// Must-not 3, 19: which shard a file name is.
func TestMergeReviewNames(t *testing.T) {
	o := mergeReviewOrdinals{Parts: 12, Width: 2}
	for name, want := range map[string]struct {
		key string
		why int
	}{
		"1.md": {"01", 0}, "012.md": {"12", 0}, "cross.md": {"cross", 0}, "cross-02.md": {"cross-2", 0},
		"0.md": {"", mergeReviewKeyOutside}, "13.md": {"", mergeReviewKeyOutside},
		"a.md": {"", mergeReviewKeyNoShard}, ".md": {"", mergeReviewKeyNoShard}, "1": {"", mergeReviewKeyNoShard},
		"cross-.md": {"", mergeReviewKeyNoShard}, "cross-1234567890.md": {"", mergeReviewKeyNoShard},
	} {
		if key, why := mergeReviewKeyOf(name, o); key != want.key || why != want.why {
			t.Errorf("%s: %q %d", name, key, why)
		}
	}
	mergeReviewTestRefused(t, "outside", mergeReviewKeyRefusal(mergeReviewKeyOutside, "d/13.md", o), "REFUSED: d/13.md names ordinal 13, outside 1..12 [owner: lead]")
	mergeReviewTestRefused(t, "no shard", mergeReviewKeyRefusal(mergeReviewKeyNoShard, "d/a.md", o), "d/a.md is not a shard name")
	if c := mergeReviewCrossShape(true, []string{"cross-1", "cross-2"}); c.First != "cross" || c.Groups != 1 {
		t.Errorf("a lone cross shard: %+v", c)
	}
	if c := mergeReviewCrossShape(false, []string{"cross-1", "cross-2"}); c.First != "cross-1" || c.Groups != 2 {
		t.Errorf("grouped cross shards: %+v", c)
	}
	if !mergeReviewIsCross("cross-1") || mergeReviewIsCross("01") {
		t.Error("cross keys")
	}
	for s, ok := range map[string]bool{"2": true, "10": true, "": false, "1": false, "02": false, "2a": false} {
		if mergeReviewPassOK(s) != ok {
			t.Errorf("pass %q: %v", s, !ok)
		}
	}
	if mergeReviewPassName("") != "pass 1 (no marker)" || mergeReviewPassName("2") != "pass 2" {
		t.Error("pass names")
	}
}

// Must-not 25, 32: the story index and the sprint a path names.
func TestMergeReviewIndex(t *testing.T) {
	for s, ok := range map[string]bool{"1-1": true, "2-3a": true, "B-1": true, "DASH": true,
		"": false, "-1": false, "1-1-z": false, "1aa": false, "1-": false, "B.1": false, "B 1": false} {
		if mergeReviewIndexOK(s) != ok {
			t.Errorf("index %q: %v", s, !ok)
		}
	}
	for _, c := range []struct {
		base, idx string
		ok        bool
	}{{"story-1.md", "1", true}, {"story-1-x.md", "1", true}, {"story-1-2-y.md", "1", false},
		{"story-1-.md", "1", false}, {"story-1-a.md", "*", false}, {"story-1-x", "1", false}} {
		if mergeReviewStoryIndexNamed(c.base, c.idx) != c.ok {
			t.Errorf("%s under %s: %v", c.base, c.idx, !c.ok)
		}
	}
	for dir, want := range map[string]string{"a/s12/": "12", "s3": "3", "a/s1x": "", "a/s": "", "s1/b": ""} {
		if n, ok := mergeReviewSprintOf(dir); n != want || ok != (want != "") {
			t.Errorf("%s: %q %v", dir, n, ok)
		}
	}
}

// mergeReviewTestDirective is the gate step file's line that names Check 1's pattern.
const mergeReviewTestDirective = "- **The verdict line.** `grep -inE '^[-#*[:space:]]*([A-Za-z][A-Za-z-]*[[:space:]]+)?(verdict|decision)[*[:space:]]*(:.*)?$' <review-file>`"

func mergeReviewTestPattern(t *testing.T) mergeReviewPattern {
	t.Helper()
	p, r := mergeReviewPatternLift(mergeReviewTestLines("text", mergeReviewTestDirective), "g", "lead")
	if r != nil {
		t.Fatal(r.Line())
	}
	return p
}

// Must-not 18.
func TestMergeReviewCheck1(t *testing.T) {
	p := mergeReviewTestPattern(t)
	for _, c := range []struct {
		name            string
		data            []byte
		count, distinct int
		first, list     string
	}{
		{"one match", mergeReviewTestLines("Verdict: PASS"), 1, 1, "PASS", "PASS"},
		{"two equal", mergeReviewTestLines("Verdict: PASS", "**QA verdict:** PASS."), 2, 1, "PASS", "PASS"},
		{"two different", mergeReviewTestLines("Verdict: PASS", "Decision: BLOCKED"), 2, 2, "PASS", "PASS BLOCKED"},
		{"on the next line that is not blank", mergeReviewTestLines("## Verdict", " ", "", "**NEEDS_REWORK** (x)"), 1, 1, "NEEDS_REWORK", "NEEDS_REWORK"},
		{"decorated", mergeReviewTestLines("**Verdict:** *PASS* (all ACs)"), 1, 1, "PASS", "PASS"},
		{"a longer word", mergeReviewTestLines("Verdict: PASS-pending x"), 1, 1, "PASS-pending", "PASS-pending"},
		{"no value", mergeReviewTestLines("## Verdict"), 1, 1, "<none>", "<none>"},
		{"no match", mergeReviewTestLines("| AC | Verdict: PASS |", "the verdict was PASS"), 0, 0, "", ""},
	} {
		got, r := mergeReviewCheck1Read(p, c.data, "f")
		mergeReviewTestRefused(t, c.name, r, "")
		if got.Count != c.count || got.Distinct != c.distinct || got.First != c.first || got.List() != c.list {
			t.Errorf("%s: %+v", c.name, got)
		}
	}
	for text, doubt := range map[string]string{"Verdict: PASS\n\u00a0Verdict: BLOCKED\n": "has at line 2 a verdict line but", "x\nVerdict: PASS \xff\n": "gives the verdict of line 2 in text",
		"Verdict: PASS\n\x00\n": "holds a NUL byte", "Verdict: PASS\n\u00a0text \xff\n": ""} {
		got, r := mergeReviewCheck1Read(p, []byte(text), "f")
		if r != nil || got.First != "PASS" || (got.Doubt == "") != (doubt == "") || !strings.HasPrefix(got.Doubt, doubt) {
			t.Errorf("%q: %+v %v", text, got, r)
		}
	}
	owners := mergeReviewPatternOwners(p, []mergeReviewKeyedText{
		{"01", mergeReviewTestLines("Verdict: PASS")}, {"02", mergeReviewTestLines("```", "Verdict: PASS", "```")},
		{"cross", mergeReviewTestLines("## Decision")}})
	if owners != "01 cross" {
		t.Errorf("owners %q", owners)
	}
	if o := mergeReviewPatternOwners(p, nil); o != "lead" {
		t.Errorf("no owner: %q", o)
	}
}

// Must-not 23.
func TestMergeReviewFailRows(t *testing.T) {
	table := mergeReviewTestLines(
		"### acceptance criteria:", "| Item | AC | *Result* |", "|---|---|---|",
		"| x | **AC-1** ok | **FAIL** |", "| x | `AC-2` | FAILED (no RED) |", "| x | AC-3 | failure |",
		"| FAIL | AC-4 | PASS |", "| x | - | fail |", "", "| AC | Note |", "| AC-5 | FAIL |",
		"## Other", "| AC | Result |", "| AC-6 | FAIL |")
	want := []mergeReviewFailRow{{4, "AC-1"}, {5, "AC-2"}, {8, "-"}}
	if got := mergeReviewFailRows(table); !reflect.DeepEqual(got, want) {
		t.Errorf("rows %v, want %v", got, want)
	}
	first := mergeReviewTestLines("## Acceptance Criteria", "| Criterion | Verdict |", "| AC-1 | FAIL |")
	if got := mergeReviewFailRows(first); !reflect.DeepEqual(got, []mergeReviewFailRow{{3, "AC-1"}}) {
		t.Errorf("no AC column: %v", got)
	}
	named := func(lines ...string) bool {
		return mergeReviewNamesAC(mergeReviewTestLines(append([]string{"## Findings", "#### F"}, lines...)...), "AC-4")
	}
	if !named("see AC-4, there") || !mergeReviewNamesAC(mergeReviewTestLines("## Findings", "#### AC-4 fails"), "AC-4") {
		t.Error("a named criterion is not seen")
	}
	for _, l := range []string{"AC-4.1", "AC-41", "xAC-4", "parts: AC-4", "handover: AC-4", "handover-run: 1 AC-4 RED", "```\nAC-4"} {
		if named(l) {
			t.Errorf("%q names AC-4", l)
		}
	}
	if named("### Suggestions", "AC-4") || named("## Other", "#### AC-4") {
		t.Error("text outside a finding names the criterion")
	}

	finding := mergeReviewTestLines("## Findings", "#### AC-1 breaks")
	gate := func(data []byte, verdict string, files ...[]byte) *mergeReviewRefusal {
		return mergeReviewFailGate(data, "st/q.md", "cross", verdict, "", "", files)
	}
	mergeReviewTestRefused(t, "backed", gate(first, "NEEDS_REWORK", mergeReviewTestLines("x"), finding), "")
	mergeReviewTestRefused(t, "a PASS over a FAIL row", gate(first, "PASS", finding), "st/q.md:3 per-AC row AC-1 reads FAIL but the QA verdict is PASS")
	mergeReviewTestRefused(t, "no finding", gate(first, "NEEDS_REWORK", mergeReviewTestLines("x")), "no '#### ' finding names AC-1")
	mergeReviewTestRefused(t, "no id", gate(mergeReviewTestLines("## Acceptance Criteria", "| AC | Result |", "| | FAIL |"), "NEEDS_REWORK", finding), "carries no AC id")
}

// Must-not 21, 27, 28.
func TestMergeReviewAdvisorGate(t *testing.T) {
	held := mergeReviewAdvisorEra{State: mergeReviewEraPresent, Why: "; W"}
	old := mergeReviewAdvisorEra{State: mergeReviewEraLegacy, Path: "R"}
	for _, c := range []struct {
		name, line, want string
	}{
		{"called", "advisor: called", ""},
		{"unavailable, blanks after it", "advisor:unavailable \t\r", ""},
		{"in a sentence with a capital", "advisor: called\nAdvisor: the call said so", ""},
		{"another value", "advisor: not called", "'advisor: not called' is not called or unavailable"},
		{"empty", "advisor:", "'advisor: -' is not called"},
		{"two", "advisor: called\nadvisor: called", "carries 2 'advisor:' lines"},
		{"two, one fenced", "advisor: called\n```\nadvisor: called\n```", ""},
		{"bulleted", "- advisor: called", "f:1 is a malformed advisor line"},
		{"decorated beside a sound one", "advisor: called\n**advisor:** called", "f:2 is a malformed advisor line"},
	} {
		for _, era := range []mergeReviewAdvisorEra{held, old} {
			legacy, r := mergeReviewAdvisorGate([]byte(c.line+"\n"), "f", "01", era)
			mergeReviewTestRefused(t, c.name, r, c.want)
			if legacy != "" {
				t.Errorf("%s: %s", c.name, legacy)
			}
		}
	}
	_, r := mergeReviewAdvisorGate(nil, "f", "01", held)
	mergeReviewTestRefused(t, "absent, prescribed", r, "f carries no column-0 'advisor:' line; W: write")
	_, r = mergeReviewAdvisorGate(nil, "f", "01", mergeReviewAdvisorEra{State: mergeReviewEraUnreadable})
	mergeReviewTestRefused(t, "absent, unreadable", r, "carries no column-0 'advisor:' line")
	legacy, r := mergeReviewAdvisorGate(nil, "f", "01", old)
	mergeReviewTestRefused(t, "absent, older role file", r, "")
	if legacy != "LEGACY: advisor: line not checked: R prescribes no column-0 `advisor:` label" {
		t.Errorf("legacy line %q", legacy)
	}
}

// Must-not 28.
func TestMergeReviewClassGate(t *testing.T) {
	classes := []string{"CODE", "EVIDENCE", "TEST"}
	for _, c := range []struct {
		name, lines, want string
	}{
		{"a class", "Class: CODE", ""},
		{"none", "text", ""},
		{"not in the set", "Class: STYLE", "f:4 'Class: STYLE' is not one of CODE EVIDENCE TEST (qa.md's template)"},
		{"empty", "Class:", "'Class: ' is not one of"},
		{"two", "Class: CODE\nClass: CODE", "f:5 is a second 'Class:' line"},
		{"two, one fenced", "Class: CODE\n~~~\nClass: CODE\n~~~", ""},
		{"files", "Class: TEST\nFiles: a/b.go, c", ""},
		{"files before the class", "Files: a\nClass: CODE", ""},
		{"files with another class", "Class: EVIDENCE\nFiles: a", "on a Class EVIDENCE finding"},
		{"files with no class", "Files: a", "on a Class <none> finding"},
		{"files twice", "Class: CODE\nFiles: a\nFiles: b", "f:6 is a second 'Files:' line"},
		{"no path", "Class: CODE\nFiles: ", "names no path"},
		{"a comma with no blank", "Class: CODE\nFiles: a,b", "entry 'a,b' is not a bare"},
		{"rooted", "Class: CODE\nFiles: /a", "entry '/a'"},
		{"dot", "Class: CODE\nFiles: ./a", "entry './a'"},
		{"up", "Class: CODE\nFiles: a/../b", "entry 'a/../b'"},
		{"two dots inside a name", "Class: CODE\nFiles: a..b", ""},
		{"a backtick", "Class: CODE\nFiles: `a`", "entry '`a`'"},
		{"a finding that is no Critical or Important one", "### Suggestions\n#### s\nClass: STYLE\nFiles: /", ""},
	} {
		data := []byte("## Findings\n### Critical\n#### one\n" + c.lines + "\n")
		_, r := mergeReviewClassGate(data, "f", "01", "qa.md", classes)
		mergeReviewTestRefused(t, c.name, r, c.want)
		if _, r = mergeReviewClassGate(data, "f", "01", "qa.md", nil); r != nil {
			t.Errorf("%s: no set, and still %s", c.name, r.Line())
		}
	}
	entries, _ := mergeReviewClassGate([]byte("## Findings\n### Important\n#### one\nClass: CODE\nFiles: a, b/c\n"), "f", "01", "qa.md", classes)
	if !reflect.DeepEqual(entries, []mergeReviewFileEntry{{5, "a"}, {5, "b/c"}}) {
		t.Errorf("entries %v", entries)
	}
}

// Must-not 42: each rule lifted from prose, there once, missing and there twice.
func TestMergeReviewLifts(t *testing.T) {
	const bare = "`grep -inE '' <review-file>`"
	for _, c := range []struct {
		name string
		data []byte
		want string
	}{
		{"once", mergeReviewTestLines("a", mergeReviewTestDirective, "b"), ""},
		{"missing", mergeReviewTestLines("a", "`grep -inE 'x' <other-file>`"), "found 0 `grep -inE"},
		{"twice", mergeReviewTestLines(mergeReviewTestDirective, mergeReviewTestDirective), "found 2 `grep -inE"},
		{"an empty one", mergeReviewTestLines(bare), "want exactly 1"},
		{"an empty one before it", mergeReviewTestLines(bare, mergeReviewTestDirective), "want exactly 1"},
		{"no pattern", mergeReviewTestLines("`grep -inE 'a(' <review-file>`"), "holds no pattern"},
	} {
		_, r := mergeReviewPatternLift(c.data, "g", "lead")
		mergeReviewTestRefused(t, c.name, r, c.want)
		if r != nil && r.Exit != 2 {
			t.Errorf("%s: exit %d", c.name, r.Exit)
		}
	}
	qa, _ := mergeReviewGateOf("qa")
	cr, _ := mergeReviewGateOf("code-review")
	const qaSet, crSet = "PASS | NEEDS_REWORK", "APPROVED | NEEDS_REWORK | BLOCKED"
	for _, c := range []struct {
		name string
		gate mergeReviewGate
		role []byte
		want string
	}{
		{"qa", qa, mergeReviewTestLines(qaSet+" x", "## Verdict", "", qaSet), ""},
		{"code review", cr, mergeReviewTestLines("## Verdict", crSet), ""},
		{"missing", qa, mergeReviewTestLines("## Verdict", "PASS"), "declares '', not exactly PASS NEEDS_REWORK; the worst-of ranking orders only those two"},
		{"no heading above it", qa, mergeReviewTestLines(qaSet), "declares ''"},
		{"one more value", qa, mergeReviewTestLines("## Verdict", qaSet+" | WAIVED"), "declares 'NEEDS_REWORK PASS WAIVED'"},
		{"another gate's", cr, mergeReviewTestLines("## Verdict", qaSet), "orders only those three"},
		{"twice, the first one read", qa, mergeReviewTestLines("## Verdict", crSet, "## Verdict", qaSet), "declares 'APPROVED BLOCKED"},
	} {
		mergeReviewTestRefused(t, c.name, mergeReviewVerdictCheck(c.gate, c.role, "lead"), c.want)
	}

	const classes = "Class: CODE | TEST | EVIDENCE | BOOKKEEPING"
	three := []string{"## Verdict", "## Findings", "### Critical (must fix before PASS)", classes, "### Important (should fix, can be follow-up)", classes, "### Suggestions (optional improvements)", "## End", "### Late"}
	for _, c := range []struct {
		name   string
		gate   mergeReviewGate
		role   []byte
		want   string
		severe bool
	}{
		{"three", qa, mergeReviewTestLines(three...), "", true},
		{"three, code review", cr, mergeReviewTestLines(three...), "", true},
		{"none under qa", qa, mergeReviewTestLines("## Verdict", "## Findings", "## End"), "", false},
		{"none under code review", cr, mergeReviewTestLines("## Verdict", "## Findings"), "declares 0 severity container(s) (''), not exactly three", false},
		{"two under qa", qa, mergeReviewTestLines(append(three[:5:5], "## End")...), "declares 2 severity container(s) ('Critical Important')", false},
		{"the template twice", qa, mergeReviewTestLines(append(append([]string{}, three[:7]...), three[1:7]...)...), "declares 6 severity container(s)", false},
		{"before the verdict", cr, mergeReviewTestLines("## Findings", "### A", "### B", "### C"), "declares 0", false},
	} {
		l := mergeReviewLifts{Gate: c.gate, RolePath: "R", Role: c.role}
		mergeReviewTestRefused(t, c.name, mergeReviewContainers(&l, "lead"), c.want)
		if l.Severity != c.severe || c.severe && (l.Critical != "Critical" || l.Important != "Important" || l.Suggestion != "Suggestions") {
			t.Errorf("%s: %+v", c.name, l)
		}
		if legacy := c.want == "" && !c.severe; (l.Legacy == "LEGACY: R declares no severity containers; QA verdict backing is count-only") != legacy {
			t.Errorf("%s: legacy line %q", c.name, l.Legacy)
		}
	}
	if got := mergeReviewClassLift(mergeReviewTestLines("Class: CODE", classes, "Class: A | B")); strings.Join(got, " ") != "BOOKKEEPING CODE EVIDENCE TEST" {
		t.Errorf("classes %v", got)
	}
	if got := mergeReviewClassLift(mergeReviewTestLines("Class: CODE", " "+classes)); got != nil {
		t.Errorf("no class line, and %v", got)
	}
	installed := mergeReviewAdvisorInstalled(mergeReviewLifts{RolePath: "R", Role: []byte("a " + mergeReviewAdvisorSentinel + " line")})
	if installed.State != mergeReviewEraPresent || mergeReviewAdvisorInstalled(mergeReviewLifts{}).State != mergeReviewEraLegacy {
		t.Error("the installed role file's advisor era")
	}
}

func TestMergeReviewRefusals(t *testing.T) {
	var c mergeReviewRefusals
	if c.Add(nil); c.Count() != 0 || c.Exit() != 0 || c.Text() != "" {
		t.Error("nothing collected is not nothing")
	}
	c.Add(mergeReviewRefuse("02", "a"))
	c.Add(mergeReviewCannot("02 cross", "b"))
	if c.Count() != 2 || c.Exit() != 2 || c.Owners() != "02 cross" || c.Text() != "REFUSED: a [owner: 02]\nREFUSED: b [owner: 02 cross]\n" {
		t.Errorf("%q %q %d", c.Text(), c.Owners(), c.Exit())
	}
}

func TestMergeReviewGrammarText(t *testing.T) {
	for _, s := range []string{"\nSHARD GRAMMAR", "VERDICT BACKING.", "\nSTORY-BIND.", "  THE FILES LINE,", "  THE CLASS LINE,", "  THE ADVISOR LINE,"} {
		if !strings.Contains(MergeReviewGrammarText, s) {
			t.Errorf("the grammar has no %q", s)
		}
	}
}
