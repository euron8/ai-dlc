package checks

import (
	"strings"
	"testing"
)

const stubGoodReason = "deferral-reason: the broker sandbox is not up"

// stubGood is a marker with all four elements.
var stubGood = []string{
	"# Item 7 in the backlog",
	"# see src/feed.py:12 for the caller",
	"# " + stubGoodReason,
	"# TODO wire the feed",
}

func stubOpenBacklog() StubBacklog {
	return StubBacklog{Lines: []string{"- Item 7: feed (OPEN)", "- Item 70: other (CLOSED)"}}
}

func stubRules(rep StubReport) string {
	var out []string
	for _, f := range rep.Findings {
		out = append(out, f.Rule)
	}
	return strings.Join(out, ",")
}

func TestStubMarker(t *testing.T) {
	for _, c := range []struct {
		label, path, text string
		want              bool
	}{
		{"code word on a bare line", "a.py", "raise NotImplementedError()", true},
		{"code word inside a longer name", "a.py", "raise MyNotImplementedErrorX()", false},
		{"TODO in a comment", "a.py", "x = 1  # TODO later", true},
		{"TODO in code", "a.py", "TODO = 1", false},
		{"TODO in a string that holds an opener", "a.py", `print("# TODO later")`, false},
		{"FIXME after //", "a.ts", "f(); // FIXME", true},
		{"wired later after --", "a.sql", "select 1 -- wired later", true},
		{"lower-case todo", "a.py", "# todo later", false},
		{"stub in a comment", "a.py", "# stub, wire it", true},
		{"stub inside a name", "a.py", "# the client_stub helper", false},
		{"stub beside a letter outside ASCII", "a.py", "# \u00e9stub", true},
		{"no inline stub", "a.ts", "// Real asset - no inline stub.", false},
		{"a dash before the negation", "a.ts", "// real\u2014not a stub", false},
		{"a letter outside ASCII before the negation", "a.ts", "// \u00e9no stub", true},
		{"a negation cut off by a colon", "a.py", "# not yet done: stub", true},
		{"a negation that defers", "a.py", "# not implemented stub", true},
		{"a negation that defers, parted by a no-break space", "a.py", "# no\u00a0yet not stub", true},
		{"three words between", "a.py", "# no one two three stub", true},
		{"two words between", "a.py", "# no one two stub", false},
		{"one negated, one not", "a.py", "# no stub here, but this is a stub", true},
		{"a negated stub beside a TODO", "a.py", "# no stub yet, TODO", true},
		{"a test double in a test", "tests/test_a.py", "m = AsyncMock()\n# goes via the stub", false},
		{"a test double outside a test", "src/a.py", "m = AsyncMock()\n# goes via the stub", true},
		{"a stub in a test with no double", "tests/test_a.py", "# goes via the stub", true},
		{"a double named ten lines up", "tests/test_a.py", "AsyncMock" + strings.Repeat("\n", 10) + "# the stub", false},
		{"a double named eleven lines up", "tests/test_a.py", "AsyncMock" + strings.Repeat("\n", 11) + "# the stub", true},
		{"a double named on a line that is not text", "tests/test_a.py", "AsyncMock \xff\n# the stub", true},
		{"a TODO beside a double", "tests/test_a.py", "AsyncMock\n# TODO the stub", true},
		{"a phase with an absence", "a.py", "x = 0  # deferred to Phase 2", true},
		{"a phase as a topic", "a.py", "# Phase 2 reads the feed", false},
		{"a marker on a line that is not UTF-8", "a.py", "# \xff TODO", true},
	} {
		lines := stubLines(c.text)
		if got := stubMarker(c.path, lines, len(lines)-1); got != c.want {
			t.Errorf("%s: %v, want %v", c.label, got, c.want)
		}
	}
}

// Each element missing alone is the finding; the nearest text that has it is not.
func TestStubElements(t *testing.T) {
	const wide = "\u3000"
	for _, c := range []struct {
		label string
		line  int // of stubGood, replaced by text
		text  string
		want  string
	}{
		{"all four", 3, stubGood[3], ""},
		{"no item", 0, "# in the backlog", StubRuleItemRef},
		{"an item with no number", 0, "# Item seven", StubRuleItemRef},
		{"an item on a line that is not text", 0, "# Item 7 \xff", StubRuleItemRef},
		{"an item the backlog lacks", 0, "# Item 8", StubRuleItemOpen},
		{"an item that is closed", 0, "# Item 70", StubRuleItemOpen},
		{"no file and line", 1, "# see src/feed.py", StubRuleFileLine},
		{"a line that is no number", 1, "# see src/feed.py:twelve", StubRuleFileLine},
		{"a number with a word after it", 1, "# see src/feed.py:12x", StubRuleFileLine},
		{"a file name outside ASCII", 1, "# see src/f\u00e9ed.py:12", ""},
		{"a colon after a separator outside ASCII", 1, "# see" + wide + ":12", StubRuleFileLine},
		{"no reason", 2, "# the broker sandbox is not up", StubRuleReason},
		{"a reason of 19", 2, "# deferral-reason: 1234567890123456789", StubRuleReason},
		{"a reason of 20", 2, "# deferral-reason: 12345678901234567890", ""},
		{"a reason of 10 letters in 20 bytes", 2, "# deferral-reason: " + strings.Repeat("\u00e9", 10), StubRuleReason},
		{"a reason of 20 letters outside ASCII", 2, "# deferral-reason: " + strings.Repeat("\u00e9", 20), ""},
		{"nine characters in twenty", 2, "# deferral-reason: a b c d e f g h i          ", StubRuleReason},
		{"ten characters in twenty", 2, "# deferral-reason: a b c d e f g h i j        ", ""},
		{"a reason of separators outside ASCII", 2, "# deferral-reason: abc" + strings.Repeat(wide, 30), StubRuleReason},
		{"a reason after no space", 2, "# deferral-reason:the broker sandbox is not up", StubRuleReason},
		{"a reason not at the front", 2, "# a " + stubGoodReason, StubRuleReason},
		{"a reason with another capital", 2, "# Deferral-reason: the broker sandbox is not up", StubRuleReason},
		{"a reason after ###", 2, "  ### " + stubGoodReason, ""},
		{"a reason after //", 2, "\t// " + stubGoodReason, ""},
		{"a reason with no opener", 2, stubGoodReason, ""},
		{"a reason that is not text", 2, "# " + stubGoodReason + " \xff", StubRuleReason},
	} {
		lines := append([]string(nil), stubGood...)
		lines[c.line] = c.text
		rep := StubAuditFile("src/a.py", strings.Join(lines, "\n"), stubOpenBacklog())
		if got := stubRules(rep); got != c.want || rep.Markers != 1 || rep.Blocked != "" {
			t.Errorf("%s: findings %q, markers %d, blocked %q; want %q", c.label, got, rep.Markers, rep.Blocked, c.want)
		}
	}
}

func TestStubWindow(t *testing.T) {
	near := stubGood[0] + "\n\n\n" + strings.Join(stubGood[1:], "\n")
	if got := stubRules(StubAuditFile("a.py", near, stubOpenBacklog())); got != "" {
		t.Errorf("an item five lines up: %q", got)
	}
	far := StubAuditFile("a.py", stubGood[0]+"\n\n\n\n"+strings.Join(stubGood[1:], "\n"), stubOpenBacklog())
	if stubRules(far) != StubRuleItemRef || far.Findings[0].Line != 7 {
		t.Errorf("an item six lines up: %+v", far.Findings)
	}
	twice := StubAuditFile("a.py", "# TODO\n# TODO\n", stubOpenBacklog())
	if twice.Markers != 2 || len(twice.Findings) != 2 {
		t.Errorf("two markers: %+v", twice)
	}
}

func TestStubBacklogOpen(t *testing.T) {
	for _, c := range []struct {
		line string
		want bool
	}{
		{"- Item 7: feed (OPEN)", true},
		{"- Item 7: feed (OPEN), blocked", true},
		{"- Item 7: feed (IN SPRINT 43) carried", true},
		{"- Item 7: feed (IN SPRINT)", false},
		{"- Item 7: OPENAPI feed (CLOSED)", false},
		{"- Item 7: reOPEN the feed (CLOSED)", false},
		{"- Item 7: the OPEN question (CLOSED)", false},
		{"- Item 7: feed OPEN", false},
		{"- Item 7: feed (OPEN)x", false},
		{"- Item 7: feed (OPEN)\u00a0x", false},
		{"- Item 7: feed (OPEN) \xff", false},
		{"- Item 7: feed (open)", false},
		{"- Item 71: feed (OPEN)", false},
		{" - Item 7: feed (OPEN)", false},
		{"- Item 7: feed (CLOSED)\n- Item 7: feed (OPEN)", false},
	} {
		if got := (StubBacklog{Lines: stubLines(c.line)}).open("7"); got != c.want {
			t.Errorf("%q: %v, want %v", c.line, got, c.want)
		}
	}
}

func TestStubBlocked(t *testing.T) {
	gone := StubBacklog{Why: "is not there"}
	if rep := StubAuditFile("a.py", strings.Join(stubGood, "\n"), gone); rep.Blocked == "" || len(rep.Findings) != 0 {
		t.Errorf("a cited item with no backlog: %+v", rep)
	}
	if rep := StubAuditFile("a.py", "# TODO", gone); rep.Blocked != "" || stubRules(rep) != StubRuleItemRef {
		t.Errorf("no item cited, no backlog: %+v", rep)
	}
}

func TestStubHotAndTestPaths(t *testing.T) {
	for p, want := range map[string]bool{
		"a.py": true, "a/b.tsx": true, "a.ts": true, "a.js": true, "a.s" + "h": true, "a.sql": true, "f\u00e9.py": true,
		".github/workflows/ci.yml": true, "./.github/workflows/ci.yml": true,
		"a.pyc": false, "a.PY": false, "py": false, "a.md": false, "ci.yml": false, "x/.github/workflows/ci.yml": false,
	} {
		if stubHot(p) != want {
			t.Errorf("hot %q: want %v", p, want)
		}
	}
	for p, want := range map[string]bool{
		"tests/a.py": true, "x/tests/a.py": true, "test_a.py": true, "x/test_a.py": true, "a_test.go": true,
		"a.test.ts": true, "x/conftest.py": true, "src/a.py": false, "contests/a.py": false, "latest_a.py": false,
	} {
		if stubTestPath(p) != want {
			t.Errorf("test path %q: want %v", p, want)
		}
	}
}

func TestStubParse(t *testing.T) {
	for _, c := range []struct {
		label string
		args  []string
		ok    bool
	}{
		{"paths", []string{"a.py", "b.py"}, true},
		{"a range", []string{"--changed-from", "main"}, true},
		{"a range with a head", []string{"--changed-from", "main", "HEAD~1", "--root", "x"}, true},
		{"a range and a path", []string{"--changed-from", "main", "HEAD", "a.py"}, false},
		{"a base like an option", []string{"--changed-from", "--output=x"}, false},
		{"an empty head", []string{"--changed-from", "main", ""}, false},
		{"no value", []string{"a.py", "--root"}, false},
		{"an empty value", []string{"a.py", "--backlog", ""}, false},
		{"an unknown option", []string{"--all", "a.py"}, false},
		{"help", []string{"-h"}, false},
		{"an absolute path", []string{"/a.py"}, false},
		{"a step up", []string{"scripts/../a.py"}, false},
		{"two dots in a name", []string{"a..b.py"}, true},
		{"an empty path", []string{""}, false},
		{"an absolute backlog", []string{"--backlog", "/b", "a.py"}, false},
		{"an absolute manifest", []string{"--manifest", "/m", "a.py"}, true},
	} {
		if _, why := stubParse(c.args); (why == "") != c.ok {
			t.Errorf("%s: %q, want ok %v", c.label, why, c.ok)
		}
	}
	if a, _ := stubParse([]string{"--changed-from", "main"}); a.Head != "HEAD" {
		t.Errorf("the head when none is given: %q", a.Head)
	}
}
