package release

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

func planItoa(n int) string { return strconv.Itoa(n) }

const (
	planBig  = planDir + "/big.md"
	planBigA = planArchDir + "big.md"
)

func planFill(word string, lines int) string {
	var b strings.Builder
	for i := 0; i < lines; i++ {
		b.WriteString(word + " " + strconv.Itoa(i) + " of the record, kept as it was written at the time\n")
	}
	return b.String()
}

// planLong is a plan with spent sections, batch records in a live section and indented batch paragraphs.
func planLong() string {
	return "# Big\n\nREAD and FOLLOW " + planBig + "\n\n## Resume\n\n1. Read `## Resume`, `## Hazards` and `### Next`.\n\n" +
		"## Hazards\n\n**BATCH 9** first\n" + planFill("nine", 5) + "**BATCH 12** now\n" + planFill("twelve", 5) +
		"**BATCH 10** old\n" + planFill("ten", 5) + "**BATCH 11** newer\n" + planFill("eleven", 5) +
		"### Next\n\n1. go\n   **BATCH 3** indented\n   more\n\nstays\n" +
		"## Old one\n\n" + planFill("old", 60) + "### Child\n\n" + planFill("child", 3) +
		"## Hazards\n\nsecond of its name\n## Old two\n\n" + planFill("two", 20)
}

func planCutOf(t *testing.T, doc string, ceiling int) planCut {
	t.Helper()
	c, ref := planSplit([]byte(doc), int64(ceiling), planBigA, "big.md")
	if ref != nil {
		t.Fatalf("refused: %+v", ref)
	}
	return c
}

func TestPlanSplit(t *testing.T) {
	doc := planLong()
	c := planCutOf(t, doc, len(doc)-1)
	if len(c.spans) != 1 || !strings.HasPrefix(c.moved[0], "## Old one") || !strings.Contains(string(c.plan), "## Old two") {
		t.Errorf("the largest spent run first: %v", c.spans)
	}
	// Down to the least it can be: what is protected is still there.
	low := 0
	for n := len(doc) - 1; ; n -= 10 {
		if _, ref := planSplit([]byte(doc), int64(n), planBigA, "big.md"); ref != nil {
			if ref.outcome != PlanRefusedStillOver {
				t.Errorf("under every ceiling it can meet: %+v", ref)
			}
			break
		}
		low = n
	}
	c = planCutOf(t, doc, low)
	plan := string(c.plan)
	for _, stays := range []string{"# Big", "## Resume", "### Next\n", "**BATCH 9** first", "**BATCH 12** now", "\nstays\n", "second of its name", "twelve 4"} {
		if !strings.Contains(plan, stays) {
			t.Errorf("%q moved", stays)
		}
	}
	for _, goes := range []string{"## Old one", "### Child", "## Old two", "**BATCH 10**", "**BATCH 11**", "**BATCH 3**"} {
		if strings.Contains(plan, goes) || !strings.Contains(strings.Join(c.moved, "\n"), goes) {
			t.Errorf("%q did not move", goes)
		}
	}
	if lines := strings.Split(plan, "\n"); lines[1] != "" || lines[2] != c.pointer || lines[0] != "# Big" {
		t.Errorf("the pointer line is not after the title: %q", lines[:4])
	}
	if PlanClosed(c.plan) || !planResumes(c.plan, "big.md") || len(planCites([]byte(c.pointer))) != 0 {
		t.Error("the head changed")
	}
}

// Batch records leave the oldest first, whatever their size or place.
func TestPlanSplitOldestRecordFirst(t *testing.T) {
	doc := "# Big\n## Live\n1. `## Live`\n\n## Live\n**BATCH 1** first\n**BATCH 20** a\n" + planFill("twenty", 30) +
		"**BATCH 7** b\n" + planFill("seven", 12) + "**BATCH 100** newest\nx\n"
	c := planCutOf(t, doc, len(doc)-1)
	if len(c.spans) != 1 || c.spans[0].num != "7" {
		t.Errorf("moved %v", c.spans)
	}
}

// Of two records with one number, the later one leaves first.
func TestPlanSplitEqualNumbers(t *testing.T) {
	doc := "# Big\n## Live\n1. `## Live`\n\n## Live\n**BATCH 1** first\n**BATCH 7** b\n" + planFill("seven", 12) +
		"**BATCH 7** c\n" + planFill("again", 12) + "**BATCH 100** newest\nx\n"
	c := planCutOf(t, doc, len(doc)-1)
	if len(c.spans) != 1 || c.moved[0] != "**BATCH 7** c" {
		t.Errorf("moved %v %q", c.spans, c.moved)
	}
}

func TestPlanSplitRefusals(t *testing.T) {
	long := planFill("x", 40)
	head := "# T\n\n## Live\n\n1. `## Live`\n\n"
	for _, c := range []struct{ label, doc, want string }{
		{"quiet", head + "## Old\n" + long, ""},
		{"an open fence", head + "## Old\n```\n" + long, PlanRefusedFence},
		{"quiet: a run of backticks with a backtick after it", head + "## Old\n```a`b\n" + long, ""},
		{"quiet: a fence indented by four", head + "## Old\n    ```\n" + long, ""},
		{"a cut inside a fence", head + "   **BATCH 1** x\n  ```\n  a\ncolumn one\n  ```\n" + long, PlanRefusedFence},
		{"a cut before a fence's end", head + "   **BATCH 1** x\n  ```\n  a\n```\n" + long, PlanRefusedFence},
		{"no level-2 section", "# T\n\n### Old\n" + long, PlanRefusedShape},
		{"nothing named", "# T\n\n## Live\n\n`## Live`\n\n## Old\n" + long, PlanRefusedShape},
		{"a NUL byte", head + "## Old\n\x00" + long, PlanRefusedShape},
		{"nothing may move", head + long, PlanRefusedNoCandidate},
		{"what stays is too big", head + long + "## Old\nx\n", PlanRefusedStillOver},
		{"no newline at the end", head + "## Old\n" + long + "x", PlanRefusedConservation},
		{"a live section that is not there", strings.Replace(head, "`## Live`", "`## Live` `## Gone`", 1) + "## Old\n" + long, PlanRefusedLiveSet},
		{"a live title with a carriage return", strings.Replace(head, "`## Live`", "`## Live` `## More`", 1) + "## More\r\n## Old\n" + long, PlanRefusedLiveSet},
		{"a live title with a tab", strings.Replace(head, "`## Live`", "`## a\tb`", 1) + "## a\tb\n## Old\n" + long, PlanRefusedLiveSet},
		{"records under a heading named like a live one", head + "## Old\n" + long + "## T\n**BATCH 1** x\n", PlanRefusedBatchOrder},
		{"a line that starts like the pointer", head + planPtrOpen + " somewhere\n## Old\n" + long, PlanRefusedShape},
		{"a pointer line inside a fence", head + "```\n" + planPointerLine(planBigA, "1..2") + "\n```\n## Old\n" + long, PlanRefusedShape},
		{"a pointer line to another archive", head + planPointerLine("other.md", "1..2") + "\n## Old\n" + long, PlanRefusedShape},
		{"the closed banner would leave the window", "# T\n\n## Live\n\n1. `## Live`\n\n\n\n\n\nSPENT\n## Old\n" + long, PlanRefusedShape},
		{"quiet: the closed banner stays in the window", "# T\n\n## Live\n\n1. `## Live`\n\n\n\n\nSPENT\n## Old\n" + long, ""},
		{"a banner word would enter the window", "# T\n## Live\n1. `## Live` `## End`\n## Old\n" + long + "## End\nsuperseded\n", PlanRefusedShape},
		{"the resume line would leave the window", "# T\n\n## Live\n\n1. `## Live`\n\n\n\n\n\nREAD and FOLLOW big.md\n## Old\n" + long, PlanRefusedShape},
	} {
		got := ""
		if _, ref := planSplit([]byte(c.doc), 1000, planBigA, "big.md"); ref != nil {
			got = ref.outcome
		}
		if got != c.want {
			t.Errorf("%s: %q, want %q", c.label, got, c.want)
		}
	}
	doc := head + "## Old\n" + long
	for _, c := range []struct{ label, archive, want string }{
		{"a banner word in the archive's name", planArchDir + "old-spent-work.md", PlanRefusedShape},
		{"a backtick in it", planArchDir + "a`b.md", PlanRefusedShape},
		{"a cite in it", planArchDir + "a:1", PlanRefusedShape},
	} {
		if _, ref := planSplit([]byte(doc), 1000, c.archive, "x.md"); ref == nil || ref.outcome != c.want {
			t.Errorf("%s: %+v", c.label, ref)
		}
	}
	if _, ref := planSplit([]byte(strings.Replace(doc, "# T\n", "# T SPENT\n", 1)), 1000, planArchDir+"old-spent-work.md", "x.md"); ref != nil {
		t.Errorf("a closed plan may have a banner word in its name: %+v", ref)
	}
}

// The checks on a finished split, each on a split that breaks it.
func TestPlanKeeps(t *testing.T) {
	doc := planLong()
	good := planCutOf(t, doc, len(doc)-1)
	d, ref := planReadDoc([]byte(doc), planBigA)
	if ref != nil {
		t.Fatal(ref)
	}
	lost := good
	lost.moved = good.moved[1:]
	if ref := planKeepsText(d.lines, lost); ref == nil || ref.outcome != PlanRefusedConservation {
		t.Errorf("a lost line: %+v", ref)
	}
	changed := good
	changed.moved = append([]string{"## Old onE"}, good.moved[1:]...)
	if ref := planKeepsText(d.lines, changed); ref == nil || ref.outcome != PlanRefusedConservation {
		t.Errorf("a changed line of the same length: %+v", ref)
	}
	drop := func(line string) []string {
		var out []string
		for _, l := range good.rest {
			if l != line {
				out = append(out, l)
			}
		}
		return out
	}
	gone := good
	gone.rest = drop("### Next")
	if ref := planKeepsLive(d, gone); ref == nil || ref.outcome != PlanRefusedLiveSet {
		t.Errorf("a live section moved: %+v", ref)
	}
	for _, l := range []string{"**BATCH 9** first", "**BATCH 12** now", "**BATCH 11** newer"} {
		if ref := planKeepsBatches(d.lines, drop(l)); ref == nil || ref.outcome != PlanRefusedBatchOrder {
			t.Errorf("%s moved: %+v", l, ref)
		}
	}
	if ref := planKeepsBatches(d.lines, drop("**BATCH 10** old")); ref != nil {
		t.Errorf("the oldest record moved: %+v", ref)
	}
}

func TestPlanPointer(t *testing.T) {
	doc := planLong()
	first := planCutOf(t, doc, len(doc)-1)
	second := planCutOf(t, string(first.plan), len(first.plan)-1)
	if want := first.ranges + ", " + second.ranges; !strings.Contains(string(second.plan), "original lines "+want+". It") {
		t.Errorf("the ranges %q are not in %q", want, second.pointer)
	}
	if strings.Count(string(second.plan), planPtrOpen) != 1 {
		t.Error("two pointer lines")
	}
	// The same plan with the pointer line in its earlier wording.
	old := strings.Replace(string(first.plan), planPtrProg, planPtrOld, 1)
	if got := planCutOf(t, old, len(old)-1); got.pointer != second.pointer || strings.Contains(string(got.plan), planPtrOld) {
		t.Errorf("the earlier wording: %q", got.pointer)
	}
	if got := planRanges([]planSpan{{first: 3, last: 5}, {first: 6, last: 9}, {first: 11, last: 11}}); got != "3..9, 11..11" {
		t.Errorf("ranges %q", got)
	}
}

func TestPlanArchiveText(t *testing.T) {
	doc := []byte("# plan\n## A\na\n## B\nb\n")
	c := planCut{moved: []string{"## A", "a"}, ranges: "2..3"}
	mark := planMark(doc, c)
	other := planMark(doc, planCut{ranges: "4..5"})
	changed := planMark([]byte("# plan as it was before\n"), c)
	if !strings.HasPrefix(mark, planMarkOpen+"2..3 ") || mark == other || mark == changed || strings.Count(mark, "\n") != 1 {
		t.Fatalf("mark %q", mark)
	}
	for _, x := range []struct {
		label, old, want string
		write            bool
		refused          bool
	}{
		{"an archive", "# x\nz\n", "# x\nz\n" + mark + "## A\na\n", true, false},
		{"no newline at its end", "# x\nz", "# x\nz\n" + mark + "## A\na\n", true, false},
		{"it ends with this cut's block", "# x\n" + mark + "## A\na\n", "# x\n" + mark + "## A\na\n", false, false},
		{"it ends with the same text cut from the plan as it was", "# x\n" + changed + "## A\na\n", "", false, true},
		{"it ends with another cut of this plan", "# x\n" + other + "## B\nb\n", "", false, true},
		{"it ends with a longer cut of this plan that ends with the same text", "# x\n" + other + "## B\nb\n## A\na\n", "", false, true},
		{"it ends with this cut's line over other text", "# x\n" + mark + "## A\nother\n", "", false, true},
		{"it ends with the text and no line above it", "# x\n## A\na\n", "", false, true},
		{"it holds the text, not last, and no line", "## A\na\n## C\n", "## A\na\n## C\n" + mark + "## A\na\n", true, false},
		{"it ends with a longer line", "# x## A\na\n", "# x## A\na\n" + mark + "## A\na\n", true, false},
	} {
		got, write, ref := planArchiveText([]byte(x.old), doc, planBig, "big", c)
		if (ref != nil) != x.refused || string(got) != x.want || write != x.write {
			t.Errorf("%s: %q %v %+v", x.label, got, write, ref)
		}
		if ref != nil && ref.outcome != PlanRefusedConservation {
			t.Errorf("%s: %s", x.label, ref.outcome)
		}
	}
	// A block of this plan as it stands, cut with another ceiling, is named as that even when it ends with
	// the text that moves.
	if _, _, ref := planArchiveText([]byte("# x\n"+other+"## B\nb\n## A\na\n"), doc, planBig, "big", c); ref == nil || !strings.Contains(ref.text, "another ceiling") {
		t.Errorf("a longer cut of this plan: %+v", ref)
	}
	// The last block was cut from the plan as it was: its text inside what moves now, and what moves now
	// inside its text, are both refused; other text is added.
	wider := planCut{moved: []string{"## A", "a", "## B", "b"}, ranges: "2..5"}
	if _, write, ref := planArchiveText([]byte("# x\n"+changed+"## A\na\n"), doc, planBig, "big", wider); ref == nil || write {
		t.Errorf("the last block's text is inside what moves: %v %+v", write, ref)
	}
	if _, write, ref := planArchiveText([]byte("# x\n"+changed+"## A\na\n## Z\nz\n"), doc, planBig, "big", c); ref == nil || write {
		t.Errorf("what moves is inside the last block: %v %+v", write, ref)
	}
	if _, write, ref := planArchiveText([]byte("# x\n"+changed+"## Z\nz\n"), doc, planBig, "big", wider); ref != nil || !write {
		t.Errorf("a last block of other text: %v %+v", write, ref)
	}
	// Two of three sections that move stand in the last block, the third between them does not.
	three := planCut{moved: []string{"## A", "a", "## B", "b", "## C", "c"}, ranges: "2..3, 6..7, 9..10", spans: []planSpan{{first: 1, last: 2}, {first: 5, last: 6}, {first: 8, last: 9}}}
	if _, write, ref := planArchiveText([]byte("# x\n"+changed+"## A\na\n## C\nc\n"), doc, planBig, "big", three); ref == nil || write {
		t.Errorf("sections of what moves stand in the last block: %v %+v", write, ref)
	}
	if _, write, ref := planArchiveText([]byte("# x\n"+changed+"## A\nb\n## C\na\n"), doc, planBig, "big", three); ref != nil || !write {
		t.Errorf("a last block holding no whole section of what moves: %v %+v", write, ref)
	}
	// The last block holds two sections by its line; one of them stands in a wider section that moves.
	pair := planMarkOpen + "2..3, 6..7 of a plan with sha256 00 -->\n"
	grown := planCut{moved: []string{"## A", "a", "## N", "n"}, ranges: "2..5", spans: []planSpan{{first: 1, last: 4}}}
	if _, write, ref := planArchiveText([]byte("# x\n"+pair+"## A\na\n## C\nc\n"), doc, planBig, "big", grown); ref == nil || write {
		t.Errorf("a section of the last block stands in what moves: %v %+v", write, ref)
	}
	if _, write, ref := planArchiveText([]byte("# x\n"+pair+"## A\nb\n## C\nc\n"), doc, planBig, "big", grown); ref != nil || !write {
		t.Errorf("no section of the last block stands in what moves: %v %+v", write, ref)
	}
	for line, want := range map[string]int{pair[:len(pair)-1]: 2, planMarkOpen + "2..3 of a plan with sha256 00 -->": 1, planMarkOpen + "2..3, 6..9 of a plan with sha256 00 -->": 1, planMarkOpen + "x..1, 6..7 of a plan with sha256 00 -->": 1, planMarkOpen + "0..y, 5..7 of a plan with sha256 00 -->": 1, planMarkOpen + "5..4, 2..3, 6..7 of a plan with sha256 00 -->": 1, "another line": 1} {
		if got := planMarkParts(line, "## A\na\n## C\nc\n"); len(got) != want || strings.Join(got, "") != "## A\na\n## C\nc\n" {
			t.Errorf("%q: parts %q", line, got)
		}
	}
	if got := planMarkParts(pair[:len(pair)-1], ""); len(got) != 0 {
		t.Errorf("a block with no text: parts %q", got)
	}
	// What moves ends with a line of the form the archive carries above a block; the archive ends with it,
	// cut from the plan as it was.
	tail := planCut{moved: []string{"## A", planMarkOpen + "9..9 of a plan with sha256 00 -->"}, ranges: "2..3"}
	stopped, _, _ := planArchiveText([]byte("# x\n"), []byte("# plan as it was before\n"), planBig, "big", tail)
	if _, write, ref := planArchiveText(stopped, doc, planBig, "big", tail); ref == nil || write {
		t.Errorf("what moves ends with such a line and the archive ends with it: %v %+v", write, ref)
	}
	if got, write, _ := planArchiveText(nil, doc, planBig, "big", c); !write || !strings.HasPrefix(string(got), "# big ") || !strings.HasSuffix(string(got), "\n\n"+mark+"## A\na\n") {
		t.Errorf("a new archive: %q", got)
	}
}

func planRotateWorld(t *testing.T) (base.World, *basetest.Control, string, string) {
	t.Helper()
	w, c := basetest.World(t)
	doc := planLong()
	planPut(t, w, planBig, doc)
	return w, c, doc, planItoa(len(doc) - 1)
}

func TestPlanRotateReport(t *testing.T) {
	w, c, doc, ceiling := planRotateWorld(t)
	planPut(t, w, planBigA, "# old\n")
	res := planRotateAs(planReport)(w, []string{planBig, "--ceiling", ceiling})
	if res.Exit != 0 || res.Status != "" || res.Values["ranges"] == "" {
		t.Fatalf("%+v %s", res, c.Stderr())
	}
	if planGet(t, w, planBig) != doc || planGet(t, w, planBigA) != "# old\n" {
		t.Error("the report wrote a file")
	}
}

func TestPlanRotateApply(t *testing.T) {
	w, c, doc, ceiling := planRotateWorld(t)
	os.Chmod(filepath.Join(w.Root, planBig), 0o600)
	want := planCutOf(t, doc, len(doc)-1)
	res := planRotateAs(planApply)(w, []string{"--ceiling", ceiling, planBig})
	if res.Exit != 0 || res.Status != "" {
		t.Fatalf("%+v %s", res, c.Stderr())
	}
	archive := planGet(t, w, planBigA)
	if planGet(t, w, planBig) != string(want.plan) || !strings.HasSuffix(archive, "\n\n"+planMark([]byte(doc), want)+strings.Join(want.moved, "\n")+"\n") {
		t.Error("the two files do not hold the two halves")
	}
	if st, _ := os.Stat(filepath.Join(w.Root, planBig)); st.Mode().Perm() != 0o600 {
		t.Errorf("mode %v", st.Mode())
	}
	if res := planRotateAs(planApply)(w, []string{planBig, "--ceiling", ceiling}); res.Status != "SKIP" || res.Reason != "empty" {
		t.Errorf("again: %+v", res)
	}
	if planGet(t, w, planBigA) != archive {
		t.Error("the second run wrote the archive")
	}
}

// A run that stopped after it wrote the archive is finished by the next one.
func TestPlanRotateApplyStopped(t *testing.T) {
	for _, had := range []string{"", "# old\n\nan earlier record\n"} {
		w, c, doc, ceiling := planRotateWorld(t)
		cut := planCutOf(t, doc, len(doc)-1)
		text, write, ref := planArchiveText([]byte(had), []byte(doc), planBig, "big", cut)
		if !write || ref != nil {
			t.Fatal(write, ref)
		}
		planPut(t, w, planBigA, string(text))
		// With another ceiling the archive's part is not told from the plan's: nothing is written.
		if res := planRotateAs(planApply)(w, []string{planBig, "--ceiling", planItoa(len(cut.plan) - 1)}); res.Exit != 1 || res.Values["outcome"] != PlanRefusedConservation {
			t.Errorf("another ceiling: %+v", res)
		}
		if res := planRotateAs(planApply)(w, []string{planBig, "--ceiling", ceiling}); res.Exit != 0 || res.Status != "" {
			t.Fatalf("%+v %s", res, c.Stderr())
		}
		if planGet(t, w, planBigA) != string(text) || planGet(t, w, planBig) != string(cut.plan) {
			t.Error("text was lost or doubled")
		}
	}
}

func TestPlanRotateArguments(t *testing.T) {
	w, c, doc, ceiling := planRotateWorld(t)
	os.Symlink("big.md", filepath.Join(w.Root, planDir, "link.md"))
	os.Link(filepath.Join(w.Root, planBig), filepath.Join(w.Root, planDir, "hard.md"))
	for _, x := range []struct {
		label   string
		args    []string
		exit    int
		outcome string
	}{
		{"the plan as its archive", []string{planBig, "--ceiling", ceiling, "--archive", planBig}, 1, PlanRefusedArchive},
		{"the same, another spelling", []string{planBig, "--ceiling", ceiling, "--archive", planDir + "/../plans/./big.md"}, 1, PlanRefusedArchive},
		{"the same, through a link", []string{planBig, "--ceiling", ceiling, "--archive", planDir + "/link.md"}, 1, PlanRefusedArchive},
		{"the same file under another name", []string{planBig, "--ceiling", ceiling, "--archive", planDir + "/hard.md"}, 1, PlanRefusedArchive},
		{"the same, under the ceiling", []string{planBig, "--archive", planBig}, 1, PlanRefusedArchive},
		{"nothing stays small enough", []string{planBig, "--ceiling", "10"}, 1, PlanRefusedStillOver},
		{"no plan", nil, 2, ""},
		{"two plans", []string{planBig, planBig}, 2, ""},
		{"no value", []string{planBig, "--ceiling"}, 2, ""},
		{"an empty value", []string{planBig, "--archive", ""}, 2, ""},
		{"an option as a value", []string{planBig, "--archive", "--ceiling"}, 2, ""},
		{"not a number", []string{planBig, "--ceiling", "1x"}, 2, ""},
		{"an unknown option", []string{planBig, "--apply"}, 2, ""},
		{"a plan that is not there", []string{planDir + "/none.md"}, 2, ""},
		{"a directory", []string{planDir}, 2, ""},
		{"an archive that is a directory", []string{planBig, "--ceiling", ceiling, "--archive", planDir}, 2, ""},
		{"under the default ceiling", []string{planBig}, 0, ""},
	} {
		for _, word := range []string{planReport, planApply} {
			before := c.Stderr()
			res := PlanRotate(w, append([]string{word}, x.args...))
			if res.Exit != x.exit || res.Values["outcome"] != x.outcome {
				t.Errorf("%s, %s: %+v", x.label, word, res)
			}
			if res.Exit != 0 && c.Stderr() == before {
				t.Errorf("%s, %s: no reason given", x.label, word)
			}
		}
	}
	if planGet(t, w, planBig) != doc {
		t.Error("the plan was written")
	}
	if res := PlanRotate(w, []string{"move", planBig}); res.Exit != 2 {
		t.Errorf("an unknown first word: %+v", res)
	}
	c.SetEnv(planCeilingEnv, "many")
	if res := PlanRotate(w, []string{planReport, planBig}); res.Exit != 2 {
		t.Errorf("a ceiling in the environment that is no number: %+v", res)
	}
	c.SetEnv(planCeilingEnv, ceiling)
	if res := PlanRotate(w, []string{planReport, planBig}); res.Exit != 0 || res.Status != "" {
		t.Errorf("the environment's ceiling: %+v", res)
	}
}

// A plan reached through a link is written where the link leads, and the link stays one.
func TestPlanRotateThroughALink(t *testing.T) {
	w, c, doc, ceiling := planRotateWorld(t)
	link := filepath.Join(w.Root, "plan.md")
	os.Symlink(planBig, link)
	if res := PlanRotate(w, []string{planApply, "plan.md", "--ceiling", ceiling, "--archive", planBigA}); res.Exit != 0 {
		t.Fatalf("%+v %s", res, c.Stderr())
	}
	if st, err := os.Lstat(link); err != nil || st.Mode()&os.ModeSymlink == 0 || planGet(t, w, planBig) == doc {
		t.Error("the link was replaced, or its file not written")
	}
}

func TestPlanRotateTwoAtOnce(t *testing.T) {
	w, c, doc, ceiling := planRotateWorld(t)
	want := planCutOf(t, doc, len(doc)-1)
	res := make([]base.Result, 2)
	var wg sync.WaitGroup
	for i := range res {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res[i] = PlanRotate(w, []string{planApply, planBig, "--ceiling", ceiling})
		}()
	}
	wg.Wait()
	movers := 0
	for _, r := range res {
		if r.Exit == 0 && r.Status == "" {
			movers++
		}
	}
	if movers != 1 {
		t.Errorf("%d movers: %+v %s", movers, res, c.Stderr())
	}
	if planGet(t, w, planBig) != string(want.plan) || strings.Count(planGet(t, w, planBigA), strings.Join(want.moved, "\n")) != 1 {
		t.Error("text was lost or doubled")
	}
}

// The lock is one that another process holds: an apply does not write beside it.
func TestPlanRotateLocked(t *testing.T) {
	w, _, doc, ceiling := planRotateWorld(t)
	dir := ""
	lock := w.Lock
	w.Lock = func(l base.LockSpec) (func(), error) { dir = l.Dir; return nil, os.ErrExist }
	if res := PlanRotate(w, []string{planApply, planBig, "--ceiling", ceiling}); res.Exit != 2 || planGet(t, w, planBig) != doc {
		t.Errorf("held: %+v", res)
	}
	if want := filepath.Join(w.Root, ".git", "ai-dlc-plan-rotate.lock"); dir != want {
		t.Errorf("lock %s, want %s", dir, want)
	}
	if res := PlanRotate(w, []string{planReport, planBig, "--ceiling", ceiling}); res.Exit != 0 {
		t.Errorf("the report needs no lock: %+v", res)
	}
	w.Lock = lock
}

// A plan that regains a section whose text the archive already ends with is refused: nothing is written, so
// the text is never dropped as a move already made and never written a second time.
func TestPlanRotateSameTextAgain(t *testing.T) {
	w, c, doc, ceiling := planRotateWorld(t)
	first := planCutOf(t, doc, len(doc)-1)
	if res := planRotateAs(planApply)(w, []string{planBig, "--ceiling", ceiling}); res.Exit != 0 || res.Status != "" {
		t.Fatalf("%+v %s", res, c.Stderr())
	}
	moved := strings.Join(first.moved, "\n") + "\n"
	const line, at = "old 59 of the record", "## Hazards\n\nsecond of its name"
	again := strings.Replace(planGet(t, w, planBig), at, moved+at, 1)
	archive := planGet(t, w, planBigA)
	if strings.Count(again, line) != 1 || strings.Count(archive, line) != 1 {
		t.Fatal("the plan did not regain the section")
	}
	planPut(t, w, planBig, again)
	res := planRotateAs(planApply)(w, []string{planBig, "--ceiling", planItoa(len(again) - 1)})
	if res.Exit != 1 || res.Values["outcome"] != PlanRefusedConservation {
		t.Fatalf("second: %+v %s", res, c.Stderr())
	}
	if planGet(t, w, planBig) != again || planGet(t, w, planBigA) != archive {
		t.Error("a refused run wrote a file")
	}
}

// A run that stopped after the archive write, then an edit to the plan: the next run is refused and the
// archive holds the text once.
func TestPlanRotateStoppedThenEdited(t *testing.T) {
	w, c, doc, ceiling := planRotateWorld(t)
	real := w.FS
	w.FS = planFailFS{real, planBig}
	if res := planRotateAs(planApply)(w, []string{planBig, "--ceiling", ceiling}); res.Exit != 2 {
		t.Fatalf("the plan cannot be written: %+v", res)
	}
	w.FS = real
	archive := planGet(t, w, planBigA)
	edited := doc + "one more line\n"
	planPut(t, w, planBig, edited)
	res := planRotateAs(planApply)(w, []string{planBig, "--ceiling", ceiling})
	if res.Exit != 1 || res.Values["outcome"] != PlanRefusedConservation {
		t.Fatalf("%+v %s", res, c.Stderr())
	}
	if planGet(t, w, planBig) != edited || planGet(t, w, planBigA) != archive {
		t.Error("a refused run wrote a file")
	}
}

// An archive that is there keeps its mode when a block is added to it.
func TestPlanRotateKeepsTheArchiveMode(t *testing.T) {
	w, c, _, ceiling := planRotateWorld(t)
	planPut(t, w, planBigA, "# old\n")
	if err := os.Chmod(filepath.Join(w.Root, planBigA), 0o600); err != nil {
		t.Fatal(err)
	}
	if res := planRotateAs(planApply)(w, []string{planBig, "--ceiling", ceiling}); res.Exit != 0 || res.Status != "" {
		t.Fatalf("%+v %s", res, c.Stderr())
	}
	if st, err := os.Stat(filepath.Join(w.Root, planBigA)); err != nil || st.Mode().Perm() != 0o600 || !strings.HasPrefix(planGet(t, w, planBigA), "# old\n"+planMarkOpen) {
		t.Errorf("the archive's mode was not kept, or no block was added: %v %v", st, err)
	}
}

// Text that moves may itself hold a line of the form the archive carries above a block: the block a stopped
// run wrote is still found, and is not written again.
func TestPlanArchiveTextMarkInMovedText(t *testing.T) {
	doc := []byte("# plan\n## A\na\n")
	c := planCut{moved: []string{"## A", planMarkOpen + "9..9 of a plan with sha256 00 -->", "a"}, ranges: "2..4"}
	first, write, ref := planArchiveText([]byte("# x\n"), doc, planBig, "big", c)
	if ref != nil || !write {
		t.Fatalf("%v %+v", write, ref)
	}
	second, write, ref := planArchiveText(first, doc, planBig, "big", c)
	if ref != nil || write || string(second) != string(first) {
		t.Errorf("the second call: write %v, refusal %+v, %q", write, ref, second)
	}
}

// planFailFS fails the write of one path.
type planFailFS struct {
	base.FS
	fail string
}

func (f planFailFS) WriteFile(path string, data []byte, mode uint32) error {
	if strings.HasSuffix(path, "/"+f.fail) {
		return errors.New("no space left on device")
	}
	return f.FS.WriteFile(path, data, mode)
}

// The archive is written before the plan: a failed archive write leaves the plan as it was, and a failed
// plan write leaves the archive written, for the next run to finish.
func TestPlanRotateWriteOrder(t *testing.T) {
	w, _, doc, ceiling := planRotateWorld(t)
	real := w.FS
	w.FS = planFailFS{real, planBigA}
	if res := planRotateAs(planApply)(w, []string{planBig, "--ceiling", ceiling}); res.Exit != 2 {
		t.Fatalf("the archive cannot be written: %+v", res)
	}
	if planGet(t, w, planBig) != doc {
		t.Fatal("the plan was written though the archive was not")
	}
	if _, err := os.Stat(filepath.Join(w.Root, planBigA)); err == nil {
		t.Fatal("an archive is there")
	}
	w.FS = planFailFS{real, planBig}
	if res := planRotateAs(planApply)(w, []string{planBig, "--ceiling", ceiling}); res.Exit != 2 {
		t.Fatalf("the plan cannot be written: %+v", res)
	}
	cut := planCutOf(t, doc, len(doc)-1)
	archive := planGet(t, w, planBigA)
	if planGet(t, w, planBig) != doc || !strings.HasSuffix(archive, planMark([]byte(doc), cut)+strings.Join(cut.moved, "\n")+"\n") {
		t.Fatal("after a failed plan write the plan changed, or the archive does not hold what moves")
	}
	w.FS = real
	if res := planRotateAs(planApply)(w, []string{planBig, "--ceiling", ceiling}); res.Exit != 0 || res.Status != "" {
		t.Fatalf("the next run: %+v", res)
	}
	if planGet(t, w, planBigA) != archive || planGet(t, w, planBig) != string(cut.plan) {
		t.Error("the next run lost or doubled text")
	}
}
