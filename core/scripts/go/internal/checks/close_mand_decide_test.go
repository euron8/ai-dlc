package checks

import (
	"fmt"
	"strings"
	"testing"

	"ai-dlc/internal/record"
)

func closeMandWantState(t *testing.T, label string, c closeMandCheck, state string, broken bool) {
	t.Helper()
	if c.State != state || c.Broken != broken {
		t.Errorf("%s: check %d is %s broken=%v (%s), want %s broken=%v", label, c.N, c.State, c.Broken, c.Note, state, broken)
	}
	if (c.State == closeMandFail) != (len(c.Whys) > 0) {
		t.Errorf("%s: a %s with %d reason(s)", label, c.State, len(c.Whys))
	}
	if c.State == closeMandSkip && c.Note == "" {
		t.Errorf("%s: a skip that names no cause", label)
	}
}

func TestCloseMandSprint(t *testing.T) {
	for _, r := range []struct {
		args []string
		n    int
		ok   bool
	}{
		{[]string{"7"}, 7, true},
		{[]string{"310"}, 310, true},
		{nil, 0, false},
		{[]string{""}, 0, false},
		{[]string{"7", "8"}, 0, false},
		{[]string{"0"}, 0, false},
		{[]string{"07"}, 0, false},
		{[]string{"-7"}, 0, false},
		{[]string{"7a"}, 0, false},
		{[]string{"7 "}, 0, false},
		{[]string{"7\u00a0"}, 0, false},
		{[]string{"\u0667"}, 0, false},
		{[]string{"99999999999999999999"}, 0, false},
	} {
		n, ok := closeMandSprint(r.args)
		if ok != r.ok || ok && n != r.n {
			t.Errorf("%q: %d %v, want %d %v", r.args, n, ok, r.n, r.ok)
		}
	}
}

func TestCloseMandTotal(t *testing.T) {
	mk := func(states string) []closeMandCheck {
		var out []closeMandCheck
		for i, s := range states {
			c := closeMandCheck{N: i + 1}
			switch s {
			case 'p':
				c = c.pass("")
			case 's':
				c = c.skip("why")
			case 'f':
				c = c.fail("", closeMandWhy{Text: "x"})
			case 'b':
				c = c.broken("p", "x")
			}
			out = append(out, c)
		}
		return out
	}
	for _, r := range []struct {
		states            string
		exit              int
		examined, skipped string
		word              string
	}{
		{"pppppppp", 0, "8", "", "VALIDATE-MANDATORY-RULES: PASS"},
		{"pspspppp", 0, "8", "2 4", "VALIDATE-MANDATORY-RULES: PASS WITH SKIPS"},
		{"pspspppf", 1, "8", "2 4", "VALIDATE-MANDATORY-RULES: FAIL"},
		{"pppppppb", 2, "8", "", "VALIDATE-MANDATORY-RULES: FAIL"},
		{"bppfpppp", 1, "8", "", "VALIDATE-MANDATORY-RULES: FAIL"},
		{"fppppppb", 1, "8", "", "VALIDATE-MANDATORY-RULES: FAIL"},
		{"", 2, "0", "", "VALIDATE-MANDATORY-RULES: FAIL"},
	} {
		s := closeMandTotal("7", mk(r.states))
		if s.Exit != r.exit || s.Examined != r.examined || s.Skipped != r.skipped || s.Lines[0] != r.word {
			t.Errorf("%q: %+v, want exit %d examined %q skipped %q %q", r.states, s, r.exit, r.examined, r.skipped, r.word)
		}
		if r.skipped != "" && !strings.Contains(strings.Join(s.Lines, "\n"), "SKIPPED (check "+r.skipped+")") {
			t.Errorf("%q: the summary does not name the skipped checks: %q", r.states, s.Lines)
		}
	}
}

func TestCloseMandLines(t *testing.T) {
	c := closeMandCheck{N: 4, Title: "T"}
	for _, r := range []struct {
		c    closeMandCheck
		want string
	}{
		{c.pass(""), "  CHECK 4: PASS"},
		{c.pass("n"), "  CHECK 4: PASS — n"},
		{c.skip("n"), "  CHECK 4: SKIP (n)"},
		{c.fail("n"), "  CHECK 4: FAIL — n"},
	} {
		if got := closeMandLines(r.c); len(got) != 2 || got[0] != "[Check 4] T..." || got[1] != r.want {
			t.Errorf("%q, want %q", got, r.want)
		}
	}
}

func TestCloseMandCalleeChecks(t *testing.T) {
	file, none := closeMandText{Path: "p", Kind: closeMandFile}, closeMandText{Path: "p"}
	dark := closeMandText{Path: "p", Kind: closeMandUnreadable, Err: "denied"}
	for _, r := range []struct {
		label string
		got   closeMandCallee
		state string
	}{
		{"0", closeMandCallee{}, closeMandPass},
		{"1", closeMandCallee{Exit: 1}, closeMandFail},
		{"nothing measured", closeMandCallee{Exit: 1, Outcome: "nothing-measured"}, closeMandFail},
		{"2", closeMandCallee{Exit: 2}, closeMandFail},
		{"not started", closeMandCallee{Err: "permission denied"}, closeMandFail},
		{"a skip", closeMandCallee{Status: "SKIP"}, closeMandFail},
	} {
		closeMandWantState(t, r.label, closeMandEvidence("b", r.got), r.state, false)
		closeMandWantState(t, r.label, closeMandCycles(file, "b", r.got), r.state, false)
		closeMandWantState(t, r.label, closeMandPrereq(file, r.got), r.state, false)
	}
	closeMandWantState(t, "no log", closeMandCycles(none, "b", closeMandCallee{Exit: 1}), closeMandSkip, false)
	closeMandWantState(t, "dark log", closeMandCycles(dark, "b", closeMandCallee{}), closeMandFail, true)
	closeMandWantState(t, "no prereq", closeMandPrereq(none, closeMandCallee{Exit: 1}), closeMandSkip, false)
	closeMandWantState(t, "dark prereq", closeMandPrereq(dark, closeMandCallee{}), closeMandFail, true)

	six := []string{"1", "2", "3", "4", "5", "6"}
	if s := closeMandEvidence("b", closeMandCallee{Exit: 1, Out: six}).Whys[0].Text; !strings.HasSuffix(s, "exited 1. Output: 1 | 2 | 3 | 4 | 5") {
		t.Errorf("check 1 says %q", s)
	}
	for _, found := range [][]string{{"A: f:1: a"}, {"A: f:1: a", "B: f:2: b", "C: f:3: c", "D: f:4: d", "E: f:5: e", "F: f:6: f"}} {
		got := closeMandCallee{Exit: 1, Found: found, Out: six}
		want := " exited 1. Findings: " + strings.Join(found, " | ")
		for _, c := range []closeMandCheck{closeMandEvidence("b", got), closeMandCycles(file, "b", got)} {
			if s := c.Whys[0].Text; !strings.HasSuffix(s, want) {
				t.Errorf("check %d with %d finding(s) beside six lines says %q, want %q", c.N, len(found), s, want)
			}
		}
	}
	if s := closeMandCycles(file, "b", closeMandCallee{Exit: 1, Outcome: "o", Out: six}).Whys[0].Text; !strings.HasSuffix(s, "exited 1 (o). Output: 4 | 5 | 6") {
		t.Errorf("check 2 says %q", s)
	}
}

func TestCloseMandBase(t *testing.T) {
	sha := strings.Repeat("a1", 20)
	file := closeMandText{Path: "anchors", Kind: closeMandFile}
	for _, r := range []struct {
		label     string
		in        closeMandText
		got       closeMandCallee
		sha, says string
	}{
		{"resolved", file, closeMandCallee{Sha: sha}, sha, ""},
		{"no file", closeMandText{Path: "anchors"}, closeMandCallee{Sha: sha}, "", "anchors not found"},
		{"not resolved", file, closeMandCallee{Exit: 1, Out: []string{"PENDING", "b"}}, "", "PENDING b"},
		{"not resolved, a sha beside it", file, closeMandCallee{Exit: 1, Sha: sha}, "", "exited 1"},
		{"could not run", file, closeMandCallee{Exit: 2, Out: []string{"usage"}}, "", "usage"},
		{"passed with none", file, closeMandCallee{}, "", "gave no commit"},
		{"passed with a short one", file, closeMandCallee{Sha: sha[:39]}, "", "gave no commit"},
		{"passed with an option", file, closeMandCallee{Sha: "-" + sha[1:]}, "", "gave no commit"},
	} {
		got, why := closeMandBase(r.in, r.got)
		if got != r.sha || !strings.Contains(why, r.says) || (got == "") == (why == "") {
			t.Errorf("%s: %q %q", r.label, got, why)
		}
	}
}

func TestCloseMandVisual(t *testing.T) {
	log := closeMandText{Path: "log", Kind: closeMandFile}
	src := []string{"web/src/A.jsx"}
	head := "## Gate Log: Sprint 7"
	for _, r := range []struct {
		label   string
		files   []string
		section []string
		state   string
	}{
		{"confirmed", src, []string{head, "user-Confirmed by the operator"}, closeMandPass},
		{"trace", src, []string{head, "| 9 | Playwright | out/trace.ZIP |"}, closeMandPass},
		{"playwright alone", src, []string{head, "playwright could not run"}, closeMandFail},
		{"trace on another line", src, []string{head, "playwright", "trace.zip"}, closeMandFail},
		{"a letter outside ASCII", src, []string{head, "U\u017fER-CONFIRMED"}, closeMandFail},
		{"a separator outside ASCII", src, []string{head, "USER\u00a0CONFIRMED"}, closeMandFail},
		{"nothing", src, []string{head}, closeMandFail},
		{"no section", src, nil, closeMandSkip},
		{"no web file", nil, []string{head}, closeMandSkip},
		{"tests only", []string{"web/src/A.test.jsx", "web/e2e/b.spec.ts"}, []string{head}, closeMandSkip},
		{"one source beside a test", []string{"web/src/A.test.jsx", "web/src/A.jsx"}, []string{head}, closeMandFail},
		{"a directory named like a test", []string{"web/a.test.d/b.js"}, []string{head}, closeMandFail},
		{"a helper beside tests", []string{"web/tests/helpers.js"}, []string{head}, closeMandFail},
		{"a name that only holds the word", []string{"web/latest.js", "web/test.js"}, []string{head}, closeMandFail},
		{"a name in other letters", []string{"web/A.TEST.js"}, []string{head}, closeMandFail},
	} {
		closeMandWantState(t, r.label, closeMandVisual(closeMandWeb{Sprint: 7, Base: "x", Files: r.files, Log: log, Section: r.section}), r.state, false)
	}
	closeMandWantState(t, "no base", closeMandVisual(closeMandWeb{NoBase: "why", Files: src}), closeMandSkip, false)
	closeMandWantState(t, "no diff", closeMandVisual(closeMandWeb{Base: "x", DiffErr: "e"}), closeMandFail, true)
	closeMandWantState(t, "no gate log", closeMandVisual(closeMandWeb{Base: "x", Files: src}), closeMandFail, false)
	seen := []string{head, "USER-CONFIRMED"}
	closeMandWantState(t, "a gate log that is not text", closeMandVisual(closeMandWeb{Base: "x", Files: src, Log: log, NotText: true, Section: seen}), closeMandFail, true)
	closeMandWantState(t, "an unclear header alone", closeMandVisual(closeMandWeb{Base: "x", Files: src, Log: log, Unclear: true}), closeMandFail, true)
	closeMandWantState(t, "an unclear header beside a clear one", closeMandVisual(closeMandWeb{Base: "x", Files: src, Log: log, Unclear: true, Section: seen}), closeMandPass, false)
	for in, want := range map[string]bool{head: false, head + " x": false, head + "\u00a0x": true, "a\n" + head + "\u3000": true, head + "0\u00a0": false, head + "\u00e9": false, " " + head + "\u00a0": false} {
		if got := closeMandUnclearHeader(in, 7); got != want {
			t.Errorf("header %q: unclear %v", in, got)
		}
	}
	closeMandWantState(t, "dark gate log", closeMandVisual(closeMandWeb{Base: "x", Files: src, Log: closeMandText{Kind: closeMandUnreadable}}), closeMandFail, true)
}

func TestCloseMandPlace(t *testing.T) {
	p, ok := closeMandPlaceOf("out/planning/s{n}/stories", "{n}", 7)
	if !ok || p != (closeMandPlace{Dir: "out/planning/s7/stories", Area: "out/planning", Pfx: "s"}) {
		t.Fatalf("%+v %v", p, ok)
	}
	for name, want := range map[string]bool{"s7": true, "s310": true, "s": false, "sx": false, "s7x": false, "7": false, "S7": false, "s\u0667": false, "stories": false} {
		if p.isSlot(name) != want {
			t.Errorf("isSlot(%q) is not %v", name, want)
		}
	}
	if q, ok := closeMandPlaceOf("a/x{n}y/z", "{n}", 7); !ok || !q.isSlot("x12y") || q.isSlot("xy") || q.isSlot("x12") {
		t.Errorf("a slot with text on both sides: %+v %v", q, ok)
	}
	for _, bad := range [][2]string{{"a/b", "{n}"}, {"s{n}/stories", "{n}"}, {"/s{n}", "{n}"}, {"a/s{n}", ""}, {"", ""}} {
		if q, ok := closeMandPlaceOf(bad[0], bad[1], 7); ok {
			t.Errorf("%q is taken: %+v", bad, q)
		}
	}
}

func TestCloseMandStoryIDs(t *testing.T) {
	for _, r := range [][3]string{
		{"story-1.md", "story-7-1", "Story 7-1"},
		{"story-12-login.md", "story-7-12", "Story 7-12"},
		{"story-x.md", "story-x", "Story x"},
		{"login.md", "login", "login"},
		{"story-\u0661.md", "story-\u0661", "Story \u0661"},
	} {
		if id, d := closeMandStoryIDs(7, r[0]); id != r[1] || d != r[2] {
			t.Errorf("%s: %q %q", r[0], id, d)
		}
	}
}

func TestCloseMandSelfLine(t *testing.T) {
	const self = "- Agent: lead (self-executed)\n"
	for _, r := range []struct {
		label, text string
		line        int
	}{
		{"in the record", "# S\n## Dev Agent Record\n" + self, 3},
		{"no newline at the end", "## Dev Agent Record\nlead (self-executed", 2},
		{"before the record", "## ACs\n" + self + "## Dev Agent Record\n- Agent: dev\n", 0},
		{"after the record", "## Dev Agent Record\n- dev\n## QA\n" + self, 0},
		{"under a deeper heading", "## Dev Agent Record\n### Log\n" + self, 3},
		{"past a heading that opens with no letter", "## Dev Agent Record\n## 1\n" + self, 3},
		{"past a heading that opens with a letter outside ASCII", "## Dev Agent Record\n## \u00c9\n" + self, 3},
		{"another spelling", "## Dev Agent Record\nLead (self-executed)\n", 0},
		{"another separator", "## Dev Agent Record\nlead\u00a0(self-executed)\n", 0},
		{"no record", self, 0},
	} {
		if got := closeMandSelfLine(r.text); got != r.line {
			t.Errorf("%s: line %d, want %d", r.label, got, r.line)
		}
	}
}

func TestCloseMandWaived(t *testing.T) {
	const tok = "**Outcome:** DECIDED_AUTONOMOUSLY\n"
	for _, r := range []struct {
		label, text string
		want        bool
	}{
		{"on the naming line", "## [Story 7-1] HARD_BLOCK\n", true},
		{"the other token, the file's spelling", "## [story-7-1] lead\n" + tok, true},
		{"five lines after", "## [Story 7-1]\n1\n2\n3\n4\n" + tok, true},
		{"six lines after", "## [Story 7-1]\n1\n2\n3\n4\n5\n" + tok, false},
		{"in the next entry", "## [Story 7-1]\n## [Story 7-2]\n" + tok, false},
		{"before the name", "## [x]\n" + tok + "Story 7-1\n", false},
		{"a longer number", "## [Story 7-10]\n" + tok, false},
		{"a longer number, then the story", "## [Story 7-10, Story 7-1]\n" + tok, true},
		{"another separator", "## [Story\u00a07-1]\n" + tok, false},
		{"a digit outside ASCII after it", "## [Story 7-1\u0661]\n" + tok, false},
		{"a dash outside ASCII after it, then the story", "Story 7-1\u2014 x\n## [Story 7-1]\n" + tok, false},
		{"the same under its file name", "## [story-7-1\u2014 x]\n" + tok, false},
		{"the story, then a dash outside ASCII after it", "## [Story 7-1]\n" + tok + "Story 7-1\u2014 x\n", true},
		{"a dash outside ASCII past a blank", "## [Story 7-1 \u2014 x]\n" + tok, true},
		{"another spelling of the token", "## [Story 7-1]\ndecided_autonomously\n", false},
		{"empty", "", false},
	} {
		if got := closeMandWaived(r.text, "story-7-1", "Story 7-1"); got != r.want {
			t.Errorf("%s: %v", r.label, got)
		}
	}
	if closeMandWaived("od\\tb HARD_BLOCK\n", `od\tb`, `od\tb`) || !closeMandWaived("odtb HARD_BLOCK\n", "odtb", "odtb") {
		t.Error("a name with a backslash is waived, or one without is not")
	}
	if closeMandWaived("HARD_BLOCK\n", "", "") {
		t.Error("an empty id is named by every line")
	}
}

func TestCloseMandRecords(t *testing.T) {
	place, _ := closeMandPlaceOf("a/s{n}/stories", "{n}", 7)
	clean := closeMandStory{Path: "a/s7/stories/story-2.md", Name: "story-2.md", Text: "## Dev Agent Record\ndev\n"}
	self := closeMandStory{Path: "a/s7/stories/story-1.md", Name: "story-1.md", Text: "## Dev Agent Record\nlead (self-executed)\n"}
	waiver := closeMandText{Path: "pending", Kind: closeMandFile, Data: "## [Story 7-1]\nHARD_BLOCK\n"}
	dark := closeMandText{Path: "pending", Kind: closeMandUnreadable, Err: "e"}
	for _, r := range []struct {
		label  string
		in     closeMandCorpus
		state  string
		broken bool
	}{
		{"clean", closeMandCorpus{Stories: []closeMandStory{clean}}, closeMandPass, false},
		{"clean, dark pending", closeMandCorpus{Stories: []closeMandStory{clean}, Pending: dark}, closeMandPass, false},
		{"waived", closeMandCorpus{Stories: []closeMandStory{clean, self}, Pending: waiver}, closeMandPass, false},
		{"no pending file", closeMandCorpus{Stories: []closeMandStory{clean, self}}, closeMandFail, false},
		{"dark pending", closeMandCorpus{Stories: []closeMandStory{self}, Pending: dark}, closeMandFail, true},
		{"empty", closeMandCorpus{}, closeMandSkip, false},
		{"flat", closeMandCorpus{Flat: 3}, closeMandFail, false},
		{"unreadable", closeMandCorpus{ReadPath: "p", ReadErr: "e"}, closeMandFail, true},
		{"unresolved", closeMandCorpus{Unresolved: "e"}, closeMandFail, true},
	} {
		r.in.Sprint, r.in.Place = 7, place
		closeMandWantState(t, r.label, closeMandRecords(r.in), r.state, r.broken)
	}
	if c := closeMandRecords(closeMandCorpus{Sprint: 7, Place: place, Stories: []closeMandStory{clean, self}}); c.Whys[0].Path != self.Path || c.Whys[0].Line != 2 {
		t.Errorf("the failure is at %s:%d", c.Whys[0].Path, c.Whys[0].Line)
	}
}

func TestCloseMandFresh(t *testing.T) {
	for _, r := range []struct {
		label  string
		in     closeMandRef
		state  string
		broken bool
		says   string
	}{
		{"level", closeMandRef{HasRemote: true, Fetched: true, Behind: "0"}, closeMandPass, false, "origin/t refreshed"},
		{"behind", closeMandRef{HasRemote: true, Fetched: true, Behind: "2"}, closeMandFail, false, "2 commit(s) behind"},
		{"ten behind", closeMandRef{HasRemote: true, Fetched: true, Behind: "10"}, closeMandFail, false, "10 commit(s) behind"},
		{"offline, level", closeMandRef{HasRemote: true, Behind: "0"}, closeMandPass, false, "NOT refreshed"},
		{"offline, behind", closeMandRef{HasRemote: true, Behind: "1"}, closeMandFail, false, "NOT refreshed"},
		{"offline, no ref", closeMandRef{HasRemote: true, RefGone: true}, closeMandSkip, false, "NOT refreshed"},
		{"no remote, a ref", closeMandRef{Behind: "0"}, closeMandPass, false, "no remote named origin"},
		{"no count", closeMandRef{Fetched: true}, closeMandFail, false, "undeterminable"},
		{"a count that is none", closeMandRef{Behind: "0\u00a0"}, closeMandFail, false, "undeterminable"},
		{"count refused", closeMandRef{Behind: "0", BehindErr: "e"}, closeMandFail, true, "could not be judged"},
		{"ref not asked", closeMandRef{RefErr: "e"}, closeMandFail, true, "could not be judged"},
	} {
		r.in.Trunk = "t"
		c := closeMandFresh(r.in)
		closeMandWantState(t, r.label, c, r.state, r.broken)
		if !strings.Contains(c.Note, r.says) {
			t.Errorf("%s: %q does not say %q", r.label, c.Note, r.says)
		}
	}
}

func TestCloseMandPosition(t *testing.T) {
	pos := "## " + record.SnapshotSectionPosition + "\n"
	for _, r := range []struct{ label, text, state string }{
		{"at retro", pos + "- current_step_file: retro.md\n", closeMandPass},
		{"bold, with a remark", pos + "- **Current step file:** `retro.md` — in flight\n", closeMandPass},
		{"a whole path, a stop after it", pos + "- current_step_file: .claude/skills/ai-dlc/steps/retro.md.\n", closeMandPass},
		{"CRLF", pos + "- current_step_file: retro.md\r\n", closeMandPass},
		{"CRLF, no bullet mark", "## " + record.SnapshotSectionPosition + "\r\ncurrent_step_file: retro.md\r\n", closeMandPass},
		{"CRLF, no bullet mark, at deploy", "## " + record.SnapshotSectionPosition + "\r\ncurrent_step_file: deploy-validate.md\r\n", closeMandFail},
		{"a quoted name that opens with a dash", pos + "- current_step_file: `-retro.md`\n", closeMandFail},
		{"a quoted dash before the name", pos + "- current_step_file: `- retro.md`\n", closeMandSkip},
		{"a name quoted twice", pos + "- current_step_file: `` `retro.md` ``\n", closeMandFail},
		{"stars inside the quotes, after a blank", pos + "- current_step_file: ` **retro.md**`\n", closeMandFail},
		{"no bullet mark, a dash at the end", pos + "current_step_file: retro.md-\n", closeMandSkip},
		{"no bullet mark, a star and a dash at the end", pos + "current_step_file: retro.md*- \n", closeMandSkip},
		{"another step, quoted with a dash and a stop", pos + "- current_step_file: `-deploy-validate.md,`\n", closeMandFail},
		{"another step, a control blank before its directory", pos + "- current_step_file: x\v/deploy-validate.md.\n", closeMandFail},
		{"another step, a next-line character and a stop", pos + "- current_step_file: \u0085deploy-validate.md.\n", closeMandFail},
		{"a labelled line alone", pos + "- prior current step: retro.md\n", closeMandPass},
		{"no colon, the name first", pos + "retro.md is the current step\n", closeMandPass},
		{"no colon", pos + "current step retro.md\n", closeMandSkip},
		{"left at deploy", pos + "- current_step_file: deploy-validate.md\n", closeMandFail},
		{"left at deploy, retro named below", pos + "- current_step_file: deploy-validate.md\n- routing to retro.md next\n", closeMandFail},
		{"no bullet mark", pos + "current_step_file: `retro.md` — now\n", closeMandPass},
		{"no bullet mark, at deploy", pos + "current_step_file: `deploy-validate.md`\n", closeMandFail},
		{"retro only in another section", pos + "- note: x\n\n## Recent Activity\n- current step: retro.md\n", closeMandSkip},
		{"retro before the section, deploy in it with no mark", "current step: retro.md\n\n" + pos + "current_step_file: deploy-validate.md\n", closeMandFail},
		{"no section", "- current_step_file: retro.md\n", closeMandSkip},
		{"two names", pos + "- current_step_file: retro.md\n- current step: deploy-validate.md\n", closeMandSkip},
		{"one name twice", pos + "- current_step_file: deploy-validate.md\n- current step: `deploy-validate.md`\n", closeMandFail},
		{"a labelled one beside it", pos + "- Prior current step: deploy-validate.md\n- current_step_file: retro.md\n", closeMandPass},
		{"an empty bullet first", pos + "- current_step_file:\n- current step: retro.md\n", closeMandSkip},
		{"an empty bullet second", pos + "- current_step_file: retro.md\n- current step:\n", closeMandPass},
		{"a closed pipeline", pos + "- current_step_file: CLOSED\n", closeMandSkip},
		{"another ending", pos + "- current_step_file: retro.md\u00e9\n", closeMandSkip},
		{"another separator on another line", pos + "- current_step_file: retro.md\n- last\u00a0gate:\u00a0x\n", closeMandPass},
		{"no blank in any locale after the name", pos + "- current_step_file: retro.md\u0085closed\n", closeMandSkip},
		{"no blank in any locale before the name", pos + "- current_step_file:\u0085retro.md\n", closeMandFail},
		{"a tab after it", pos + "- current_step_file: retro.md\tclosed\n", closeMandPass},
		{"another case", pos + "- current_step_file: Retro.md\n", closeMandFail},
		{"empty", "", closeMandSkip},
	} {
		closeMandWantState(t, r.label, closeMandPosition(closeMandText{Path: "s", Kind: closeMandFile, Data: r.text}), r.state, false)
	}
	two := closeMandPosition(closeMandText{Path: "s", Kind: closeMandFile, Data: pos + "- current_step_file: retro.md\n- current step: qa.md\n"})
	if !strings.Contains(two.Note, "2 live position bullets") || !strings.Contains(two.Note, "retro.md qa.md") {
		t.Errorf("two names are skipped with %q", two.Note)
	}
	// A blank that the script takes for a space in a UTF-8 locale alone. Where the two readings of the position
	// lead to different answers the check is not judged.
	key := "- current_step_file: "
	for _, wide := range []string{"\u00a0", "\u2003", "\u3000"} {
		for _, r := range []struct{ label, text, state string }{
			{"before the name", "- current_step_file:" + wide + "retro.md\n", ""},
			{"after a blank, before the name", key + wide + "retro.md\n", ""},
			{"after stars, before the name", key + "** " + wide + "retro.md\n", ""},
			{"before the name, no dash", "current_step_file:" + wide + "retro.md\n", ""},
			{"at the end", key + "retro.md" + wide + "\n", ""},
			{"at the end, no dash", "current_step_file: retro.md" + wide + "\n", ""},
			{"between the name and its remark", key + "retro.md" + wide + "\u2014 now\n", ""},
			{"before the dash, another step above", "current_step_file: deploy-validate.md\n" + wide + key + "retro.md\n", ""},
			{"before the dash, another step below", "current_step_file: retro.md\n" + wide + key + "deploy-validate.md\n", ""},
			{"before the dash of the second of two", key + "deploy-validate.md\n" + wide + key + "retro.md\n", ""},
			{"before another step", key + wide + "deploy-validate.md\n", closeMandFail},
			{"before a word that is no step file", key + wide + "CLOSED\n", closeMandSkip},
			{"between the name and a word", key + "retro.md" + wide + "closed\n", closeMandSkip},
			{"in a remark", key + "retro.md \u2014 in" + wide + "flight\n", closeMandPass},
			{"after a quoted name", key + "`retro.md`" + wide + "\u2014 now\n", closeMandPass},
			{"before the colon", "- current_step_file" + wide + ": retro.md\n", closeMandPass},
			{"before the only dash", wide + key + "retro.md\n", closeMandPass},
			{"in a labelled line beside the bullet", key + "retro.md\n- prior current step:" + wide + "qa.md\n", closeMandPass},
			{"in a sentence beside the bullet", key + "retro.md\nThe current step began" + wide + "at noon\n", closeMandPass},
		} {
			c := closeMandPosition(closeMandText{Path: "s", Kind: closeMandFile, Data: pos + r.text})
			broken := r.state == ""
			if broken {
				r.state = closeMandFail
			}
			closeMandWantState(t, fmt.Sprintf("%q %s", wide, r.label), c, r.state, broken)
		}
	}
	for _, bad := range []string{"\x00", "\xff"} {
		at := func(text string) closeMandCheck {
			return closeMandPosition(closeMandText{Path: "s", Kind: closeMandFile, Data: text})
		}
		closeMandWantState(t, "no text, at retro", at(pos+"- current_step_file: retro.md\n- note: "+bad+"\n"), closeMandFail, true)
		closeMandWantState(t, "no text above the section", at("x"+bad+"\n"+pos+"- current_step_file: retro.md\n"), closeMandFail, true)
		closeMandWantState(t, "no text, no position", at(pos+bad+"\n"), closeMandFail, true)
		closeMandWantState(t, "no text, two names", at(pos+"- current_step_file: retro.md\n- current step: qa.md\n"+bad), closeMandFail, true)
		closeMandWantState(t, "no text, at deploy", at(pos+"- current_step_file: deploy-validate.md\n- note: "+bad+"\n"), closeMandFail, false)
	}
	closeMandWantState(t, "no snapshot", closeMandPosition(closeMandText{Path: "s"}), closeMandSkip, false)
	closeMandWantState(t, "dark snapshot", closeMandPosition(closeMandText{Path: "s", Kind: closeMandUnreadable}), closeMandFail, true)
}
