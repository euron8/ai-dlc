package checks

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
)

// Findings, answers and verdicts count by the fences the review merge follows.
func TestCarriedCountsByFences(t *testing.T) {
	const more = "#### B\ncarried: B \u2014 open\nVerdict: BLOCKED\n"
	for name, c := range map[string]struct {
		text string
		seen bool
	}{
		"in no fence":                     {more, true},
		"inside a fence shown in a fence": {"````\n```\n" + more + "```\n````\n", false},
		"below a fence line with a word":  {"```\nx\n```sh\n" + more + "```\n", false},
		"below a line of code":            {"```text```\n" + more, true},
		"below a fence that shows one":    {"````\n```\nx\n````\n" + more, true},
	} {
		text := []byte("## Findings\n#### A\n" + c.text)
		want, count := []string{"heading A [-|-]"}, 0
		if c.seen {
			want, count = append(want, "heading B [-|-]"), 1
		}
		if got := carriedShow(carriedPriors(text, true)); !slices.Equal(got, want) {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
		if a, v := carriedAnswers(text), carriedVerdicts(text); len(a) != count || len(v) != count {
			t.Errorf("%s: answers %v, verdicts %q, want %d of each", name, a, v, count)
		}
	}
}

// What stands below a fence that nothing closes cannot be told from an example. In a prior a finding there still
// counts, in doubt; what it says of the finding above can put that in doubt and never clears it. Lines that are no
// finding change nothing.
func TestCarriedBelowOpenFence(t *testing.T) {
	const top, crit, open = "## Findings\n#### A\nClass: EVIDENCE\n", "## Findings\n### Critical\n", "````\nx\n```\n"
	for name, c := range map[string]struct {
		text string
		want []string
	}{
		"a heading":                          {top + open + "#### B\nClass: EVIDENCE\nFiles: b.go\nhandover: AC-1\n", []string{"heading A [?|?]", "heading B [?|?]"}},
		"a container and a heading":          {top + open + "### Important\n#### B\n", []string{"heading A [EVIDENCE|-]", "heading B [?|?]"}},
		"a section and a heading":            {open + "## Findings\n#### B\n", []string{"heading B [?|?]"}},
		"a heading below a comment":          {top + open + "# x\n## y\n#### B\n", []string{"heading A [EVIDENCE|-]", "heading B [?|?]"}},
		"a heading below another container":  {top + open + "### Suggestions\n#### B\n", []string{"heading A [EVIDENCE|-]", "heading B [?|?]"}},
		"a class and files of the one above": {top + open + "Class: EVIDENCE\nFiles: a\n", []string{"heading A [?|?]"}},
		"a class below another container":    {top + open + "### Important\nClass: CODE\n", []string{"heading A [?|-]"}},
		"a hand-over of the one above":       {top + open + "handover: AC-1\n", []string{"heading A [EVIDENCE|-]"}},
		"a heading that names nothing":       {top + open + "#### \n", []string{"heading A [EVIDENCE|-]", "heading finding without a name at line 7 [?|?]"}},
		"list lines below a heading":         {top + open + "- old\n+ new\n1. x\n", []string{"heading A [EVIDENCE|-]"}},
		"list lines in another section":      {"## Evidence\n" + open + "- old\n+ new\n1. x\n", nil},
		"prose where a finding goes":         {crit + open + "x\n", nil},
		"a list line where a finding goes":   {crit + open + "- foo\n", []string{"heading - foo [?|?]"}},
		"that one below a heading":           {crit + open + "#### B\n- foo\n", []string{"heading B [?|?]", "heading - foo [?|?]"}},
		"a closed fence":                     {top + "````\n#### B\n````\n", []string{"heading A [EVIDENCE|-]"}},
	} {
		if got := carriedShow(carriedPriors([]byte(c.text), true)); !slices.Equal(got, c.want) {
			t.Errorf("%s\ngot  %q\nwant %q", name, got, c.want)
		}
	}
	if !carriedMarked([]byte(open + carriedMark)) {
		t.Error("a review whose sha stands below an open fence is not held to the heading form")
	}
	if sha, why := carriedSha([]byte(open + carriedMark)); sha != "" || why == "" {
		t.Errorf("a sha below an open fence was taken: %q", sha)
	}
}

// In the review that is written, what stands below such a fence answers nothing, and still contradicts what does.
func TestCarriedOpenFenceAnswers(t *testing.T) {
	const done, open = "carried: A \u2014 resolved\n", "````\nx\n```\n"
	for name, c := range map[string]struct{ cur, want string }{
		"an answer":                      {open + done, "has no carried: line"},
		"text":                           {done + open + "x\n", ""},
		"the same answer again":          {done + open + done, ""},
		"an open one beside the answer":  {done + "Verdict: APPROVED\n" + open + "carried: A \u2014 open\n", "requires NEEDS_REWORK or BLOCKED"},
		"one that answers nothing":       {done + open + "carried: A\n", "does not end in"},
		"another verdict":                {"carried: A \u2014 open\nVerdict: BLOCKED\n" + open + "Verdict: APPROVED\n", "more than one verdict"},
		"a verdict after the same one":   {"carried: A \u2014 open\nVerdict: BLOCKED\n## Verdict\n````\nBLOCKED\n```\nAPPROVED\n", "more than one verdict"},
		"a verdict in the fence's place": {"carried: A \u2014 open\nVerdict: BLOCKED\n## Verdict\n````\nBLOCKED\n", ""},
		"code where the verdict goes":    {"carried: A \u2014 open\n## Verdict\n```APPROVED```\nBLOCKED\n", "requires NEEDS_REWORK or BLOCKED"}, // no fence is open
		"text after a verdict below":     {"carried: A \u2014 open\nVerdict: BLOCKED\n" + open + "## Verdict\nBLOCKED\nSummary text\n", "more than one verdict"},
		"the only verdict":               {"carried: A \u2014 open\n" + open + "Verdict: BLOCKED\n", "no verdict that can be read"},
	} {
		a := carriedDecidePair("p", "c", []carriedPrior{{Text: "A", Key: "A"}}, []byte(c.cur))
		if got := a.Refused + strings.Join(a.Fails, " "); (c.want == "") != (got == "") || !strings.Contains(got, c.want) {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
	shas := []byte("reviewed-sha: abc\n" + open + "reviewed-sha: `abd`\nreviewed-sha: abd\nreviewed-sha: main\nreviewed-sha:\n")
	if sha, why := carriedSha(shas); sha != "abc" || why != "" || !slices.Equal(carriedShasBelow(shas), []string{"abd"}) {
		t.Errorf("sha %q, %q, below %q", sha, why, carriedShasBelow(shas))
	}
}

// The pair check asks for an answer to such a finding, and the answer alone passes it: the prior is left as it is.
// The list and the classes carry it too.
func TestCarriedBelowOpenFenceVerb(t *testing.T) {
	w, _ := basetest.World(t)
	const answer = "carried: A \u2014 resolved\n"
	for name, text := range map[string]string{
		"p1.md": "## Findings\n#### A\nClass: EVIDENCE\n````\nx\n```\n#### B\nClass: EVIDENCE\n",
		"n1.md": "## Findings\n#### A\n````\nx\n```\n#### \n", "n2.md": answer + "carried: finding without a name at line 6 \u2014 resolved\n",
		"n3.md": "## Findings\n#### A\n#### \n",
		"p2.md": answer, "p3.md": answer + "carried: B \u2014 resolved\n", "p4.md": answer + "~~~\ncarried: B \u2014 resolved\n",
	} {
		if err := os.WriteFile(filepath.Join(w.Root, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		exit int
		say  string
		args []string
	}{
		{1, "has no carried: line in p2.md: B", []string{"p1.md", "p2.md"}},
		{0, "PASS: 2 prior", []string{"p1.md", "p3.md"}},
		{1, "has no carried: line in p4.md: B", []string{"p1.md", "p4.md"}},
		{0, "A\nB\n", []string{"--list", "p1.md"}},
		{1, "has no carried: line in p2.md: finding without a name at line 6", []string{"n1.md", "p2.md"}},
		{0, "PASS: 2 prior", []string{"n1.md", "n2.md"}},
		{1, "whose heading names nothing, so it cannot be carried", []string{"n3.md", "n2.md"}},
		{0, "?\tA\t-\n?\tB\t?\n", []string{"--classes", "p1.md"}},
	} {
		var out, errs strings.Builder
		w.Stdout, w.Stderr = &out, &errs
		if exit := Carried(w, c.args).Exit; exit != c.exit || !strings.Contains(out.String()+errs.String(), c.say) {
			t.Errorf("%q: exit %d, %s%s", c.args, exit, out.String(), errs.String())
		}
	}
}

// A gate-2 pass from before the duty is let off by the sha outside its fences, or by the checkout without one. A sha
// below a fence that nothing closes never lets a pass off, and where the role file at it has the duty the pass is
// checked.
func TestCarriedOpenFenceLegacy(t *testing.T) {
	basetest.Beside(t)
	role, open := carriedRolePaths[0], "````\nx\n```\n"
	b := carriedSeed(t)
	b.commit(carriedGoPaths[1], "x\n")
	before := "reviewed-sha: " + b.commit(role, "# QA\n") + "\n"
	other := "reviewed-sha: " + b.commit("y", "y\n") + "\n" // without the duty too
	after := "reviewed-sha: " + b.commit(role, "# QA\n## Carried Findings\n") + "\n"
	b.write(b.w.Root, carriedQ1, carriedOne)
	for _, c := range []struct {
		name, here, text string
		legacy           bool
	}{
		{"a finished pass, the checkout with the duty", "## Carried Findings\n", before + open, true},
		{"the same sha again below", "## Carried Findings\n", before + open + before, true},
		{"a sha without it, another below, the checkout with the duty", "## Carried Findings\n", before + open + other, true}, // as with no fence in it
		{"a sha that names nothing below", "## Carried Findings\n", before + open + "reviewed-sha: 1111111\n", true},
		{"a sha with the duty, another below", "", after + open + before, false},
		{"a sha without it, one with it below", "", before + open + after, false},
		{"only one below, with the duty", "", open + after, false},
		{"only one below, without it", "", open + before, true},
		{"only one below, the checkout with the duty", "## Carried Findings\n", open + before, false},
	} {
		b.write(b.w.Root, role, "# QA\n"+c.here, carriedQ2, c.text)
		if c.legacy {
			b.want(c.name, 0, "pre-adoption", "LEGACY: ", carriedQ1, carriedQ2)
		} else {
			b.want(c.name, 1, "", "has no carried: line", carriedQ1, carriedQ2)
		}
	}
}
