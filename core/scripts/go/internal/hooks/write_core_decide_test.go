package hooks

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

const writeCoreTestSites = "sites:\n" +
	"  - id: own\n    file: core/team-roles/dev.md\n    heading: '## Ownership'\n    next_heading: '## Next'\n\n" +
	"  - id: cmd\n    file: core/skills/ai-dlc/steps/s.md\n    match: '^(.+?) 2>&1 \\| tee out\\.txt$'\n" +
	"  - id: bad\n    file: core/skills/ai-dlc/steps/bad.md\n    match: '^(unclosed$'\n" +
	"  - id: void\n    file: core/skills/ai-dlc/steps/void.md\n    match: ''\n" +
	"  - id: head\n    file: core/skills/ai-dlc/steps/void.md\n    next_heading: '## Next'\n"

func TestWriteCoreSites(t *testing.T) {
	got := WriteCoreSites(writeCoreTestSites + "    match: \"dq\" \t\n  - id: none\n    match: 'no file'\n    file: core/a\n     match: 'deeper'\n")
	want := []WriteCoreSite{
		{ID: "own", File: "core/team-roles/dev.md", Block: true, Heading: "## Ownership", Next: "## Next"},
		{ID: "cmd", File: "core/skills/ai-dlc/steps/s.md", Match: `^(.+?) 2>&1 \| tee out\.txt$`},
		{ID: "bad", File: "core/skills/ai-dlc/steps/bad.md", Match: "^(unclosed$"},
		{ID: "void", File: "core/skills/ai-dlc/steps/void.md"},
		{ID: "head", File: "core/skills/ai-dlc/steps/void.md", Block: true, Next: "## Next"},
		{ID: "head", File: "core/skills/ai-dlc/steps/void.md", Match: "dq"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}

func TestWriteCoreJudge(t *testing.T) {
	const dev, step = ".claude/team-roles/dev.md", ".claude/skills/ai-dlc/steps/s.md"
	const devText = "# Dev\nrule\n## Ownership\n- src/\n\tcafé ünï\n\n## Next\nafter\n## Ownership again\n- lib/\n"
	const stepText = "run:\nnpm test 2>&1 | tee out.txt\n 2>&1 | tee out.txt\nx 2>&1 | tee outAtxt\nnul\x00 2>&1 | tee out.txt\n"
	sites := WriteCoreSites(writeCoreTestSites)
	const pass, deny = "", "deny"
	for _, c := range []struct {
		name, rel, text string
		old             []string
		want            string
	}{
		{"a block's line", dev, devText, []string{"- src/"}, pass},
		{"the block's heading and a blank line", dev, devText, []string{"## Ownership\n- src/\n \t\n\tcafé ünï\n"}, pass},
		{"the block opens again", dev, devText, []string{"- lib/"}, pass},
		{"two edits inside", dev, devText, []string{"- src/", "- lib/"}, pass},
		{"nothing replaced", dev, devText, []string{""}, pass},
		{"one edit of two outside", dev, devText, []string{"- src/", "rule"}, deny},
		{"one line of two outside", dev, devText, []string{"- src/\nrule"}, deny},
		{"the heading that ends the block", dev, devText, []string{"## Next"}, deny},
		{"a line after the block", dev, devText, []string{"after"}, deny},
		{"part of a line", dev, devText, []string{"src/"}, deny},
		{"a space more", dev, devText, []string{"- src/ "}, deny},
		{"a CR more", dev, devText, []string{"- src/\r"}, deny},
		{"a lone CR is not blank", dev, devText, []string{"\r"}, deny},
		{"a no-break space is not blank", dev, devText, []string{"\u00a0"}, deny},
		{"a full-width space is not blank", dev, devText, []string{"\u3000"}, deny},
		{"another letter case", dev, devText, []string{"\tCAFÉ ünï"}, deny},
		{"a letter composed otherwise", dev, devText, []string{"\tcafe\u0301 ünï"}, deny},
		{"full-width sign", dev, devText, []string{"－ src/"}, deny},
		{"the pattern's line", step, stepText, []string{"npm test 2>&1 | tee out.txt"}, pass},
		{"a line the pattern does not match", step, stepText, []string{"run:"}, deny},
		{"the right side of the pattern's bar alone", step, stepText, []string{" 2>&1 | tee out.txt"}, ""},
		{"the pattern's dot is any character", step, stepText, []string{"x 2>&1 | tee outAtxt"}, ""},
		{"neither side of the pattern's bar", step, stepText, []string{"x 2>&1"}, deny},
		{"a line with a NUL", step, stepText, []string{"nul\x00 2>&1 | tee out.txt"}, deny},
		{"the pattern matches it, the file does not hold it", step, stepText, []string{"other 2>&1 | tee out.txt"}, deny},
		{"a file with no site", ".claude/team-roles/qa.md", devText, []string{"- src/"}, deny},
		{"a file the sites cannot name", ".claude/hooks/x", devText, []string{""}, deny},
		{"empty pattern and heading", ".claude/skills/ai-dlc/steps/void.md", "a\n", []string{"a"}, deny},
		{"a pattern that does not compile declares no line", ".claude/skills/ai-dlc/steps/bad.md", "a\n", []string{"a"}, deny + " bad"},
		{"a pattern that does not compile, nothing replaced", ".claude/skills/ai-dlc/steps/bad.md", "a\n", []string{""}, "bad"},
	} {
		v := writeCoreJudge(sites, c.rel, c.text, true, c.old)
		got := v.BadSite
		if v.Deny && v.BadSite != "" {
			got = deny + " " + v.BadSite
		} else if v.Deny {
			got = deny
		}
		if got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
	if v := writeCoreJudge(sites, dev, "", false, []string{"rule"}); v != (writeCoreVerdict{}) {
		t.Errorf("a file that cannot be read: %+v", v)
	}
	for _, h := range [][2]string{{"a\t", "b"}, {"a", "b\\"}, {"a", ""}} {
		lines, _, _ := writeCoreRegion([]WriteCoreSite{{Block: true, Heading: h[0], Next: h[1]}}, "a\t\nx\nb\\\n")
		if len(lines) != 0 {
			t.Errorf("heading %q, next %q: declares %v", h[0], h[1], lines)
		}
	}
}

func TestWriteCoreOld(t *testing.T) {
	for _, c := range []struct {
		tool, input string
		want        []string
	}{
		{"Edit", `{"old_string":"a","new_string":"n"}`, []string{"a"}},
		{"Edit", `{"old_string":7}`, []string{"\x00"}},
		{"Edit", `{"edits":[{"old_string":"a"}]}`, []string{""}},
		{"MultiEdit", `{"edits":[{"old_string":"a"},"x",null,{"old_string":"b"}]}`, []string{"a", "", "", "b"}},
		{"MultiEdit", `{"edits":{"k":{"old_string":"a"}}}`, []string{"a"}},
		{"MultiEdit", `{"edits":"x"}`, nil},
		{"MultiEdit", `{}`, nil},
	} {
		got := writeCoreOld(Payload{ToolName: c.tool, ToolInput: json.RawMessage(c.input)})
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s %s: got %q, want %q", c.tool, c.input, got, c.want)
		}
	}
}

func TestWriteCoreRoute(t *testing.T) {
	homes := writeCoreHomes{Scripts: "own/tools/", Templates: "own/shapes/"}
	kinds := []string{"CORE hook", "CORE validator", "CORE template", "CORE fixture", "CORE file"}
	for i, c := range []struct {
		rel, home, layer string
	}{
		{".claude/hooks/x", "", "take the change upstream"},
		{writeCoreScripts + "x", homes.Scripts, "take the change upstream"},
		{".claude/skills/ai-dlc/templates/x.md", homes.Templates, "take it upstream"},
		{"tests/fixtures/x/y", "tests/fixtures/<your-own-name>/", "take it upstream"},
		{".claude/skills/ai-dlc/SKILL.md", "", "an overrides/ entry that shadows it"},
	} {
		reason, ctx := writeCoreRoute(c.rel, homes)
		for j, k := range kinds {
			if strings.Contains(reason, k+" ") != (i == j) {
				t.Errorf("%s: %q in the reason: %v", c.rel, k, i != j)
			}
		}
		if !strings.HasPrefix(reason, c.rel+" ") || !strings.Contains(reason, c.home) || !strings.Contains(reason, c.layer) {
			t.Errorf("%s: %s", c.rel, reason)
		}
		if ctx == "" || strings.Contains(reason+ctx, "AI_DLC_") || strings.Contains(reason+ctx, "grep") {
			t.Errorf("%s: context %q, or advice to search the file", c.rel, ctx)
		}
		for _, home := range []string{homes.Scripts, homes.Templates} {
			if c.home == home && !strings.Contains(ctx, home) {
				t.Errorf("%s: the context does not name %s", c.rel, home)
			}
		}
	}
}

func TestWriteCoreHomes(t *testing.T) {
	line := func(s, m string) string {
		return fmt.Sprintf("x\nconsumer_machinery_home: %s\ntemplates_local_home:\t%s\n", s, m)
	}
	fallback := writeCoreHomes{Scripts: "scripts/" + "ai-dlc" + "-local/", Templates: ".claude/skills/ai-dlc/templates-local/"}
	for _, c := range []struct {
		name  string
		texts []string
		want  writeCoreHomes
	}{
		{"declared", []string{line("a/b/", "c/d")}, writeCoreHomes{"a/b/", "c/d/"}},
		{"CR line ends", []string{line("a/\r", "c \r")}, writeCoreHomes{"a/", "c/"}},
		{"the second file", []string{"", line("a", "c")}, writeCoreHomes{"a/", "c/"}},
		{"declared empty", []string{line("", "")}, fallback},
		{"an indented line declares nothing", []string{" consumer_machinery_home: a\n"}, fallback},
		{"nothing to read", nil, fallback},
	} {
		if got := writeCoreHomesOf(c.texts...); got != c.want {
			t.Errorf("%s: got %+v, want %+v", c.name, got, c.want)
		}
	}
}

// What an edit replaces is text. A list or an object matches no line, even one that reads like it.
func TestWriteCoreOldOf(t *testing.T) {
	site := []WriteCoreSite{{ID: "all", File: "core/team-roles/dev.md", Match: `^.+$`}}
	for input, want := range map[string]string{
		`{"old_string":["core"]}`: "deny", `{"old_string":{"a":1}}`: "deny", `{"old_string":" [\"core\"]"}`: "deny",
		`{"old_string":"[\"core\"]"}`: "", `{"old_string":7}`: "deny", `{"old_string":1e2}`: "deny", `{"old_string":true}`: "deny", `{"old_string":false}`: "", `{"old_string":null}`: "", `{}`: "",
		`{"edits":[{"old_string":["core"]}]}`: "deny", `{"edits":{"a":{"old_string":{"x":"7"}}}}`: "deny", `{"edits":[{"old_string":"7"}]}`: "",
	} {
		tool := "Edit"
		if strings.Contains(input, "edits") {
			tool = "MultiEdit"
		}
		v := writeCoreJudge(site, ".claude/team-roles/dev.md", "[\"core\"]\n7\n{\"a\":1}\n{\"x\":\"7\"}\n", true,
			writeCoreOld(Payload{ToolName: tool, ToolInput: json.RawMessage(input)}))
		got := ""
		if v.Deny {
			got = "deny"
		}
		if got != want {
			t.Errorf("%s: got %q, want %q", input, got, want)
		}
	}
}

// How a setup site pattern is taken: a backslash before a mark is dropped, a backslash-s is the letter s,
// and a pattern in a wider syntax is not taken at all.
func TestWriteCoreSitePattern(t *testing.T) {
	for _, pattern := range []string{
		`^core \d$`, `[\d]`, `\w+`, `a\b`, `\D`, `x\z`, `\Ax`, `\x63ore`, `\Qa.b\E`, `\pL`, `\1`, `a\tb`, `a\101`,
		`(?i)core`, `(?:core)`, `(?P<x>core)`, `\(\?x\)`, `a\\d`, `a\\`, `x\`, `a()b`, `a||b`, `(|a)`, `(a|)`, `|a`, `a|`, `a\|`,
		`a{2}`, `a\{2\}`, `a}`, `[[:word:]]`, `[[:ascii:]]`, `[[:^alpha:]]`, `a(`, `a**`, `^(^a)$`, `^^a`, `^\^a`, `a|^b`, `^[[.a.]]$`, `^[[=a=]]$`, `^[a^]$`, `^[[:alpha:]]+$`, `^[^[:alpha:]]+$`, `^[^[:space:]]+$`, `^*a`, `^?a`, `^+a`, `a$*`, `a$?b`,
		`^a$$`, `^a\$$`, `^a\$b$`, `^a($|b)$`, `^[a-c-e]$`, `^[^a-c-e]$`, `^[^a]$`, `^[]a]$`, `^[abc]$`, `a]`, "^[\u00e9]$",
	} {
		if re, why := WriteCoreSitePattern(pattern); re != nil || why == "" {
			t.Errorf("%q is taken (%q)", pattern, why)
		}
	}
	for _, c := range []struct {
		pattern, line string
		want          bool
	}{
		{`^core\s1$`, "cores1", true}, {`^core\s1$`, "core 1", false},
		{`^\(x\)$`, "x", true}, {`^\(x\)$`, "(x)", false},
		{`^a\*b$`, "aab", true}, {`^a\*b$`, "ab", true}, {`^a\*b$`, "a*b", false},
		{`^a\.b$`, "a.b", true}, {`^a\.b$`, "axb", true},
		{`^a\+b$`, "aab", true}, {`^a\+b$`, "a+b", false},
		{`^a\|b$`, "a|b", true}, {`^a\|b$`, "a", true}, {`^a\|b$`, "xb", true}, {`^a\|b$`, "x", false},
		{`^a\/b$`, "a/b", true}, {`^a\"b$`, `a"b`, true}, {`^a\-b$`, "a-b", true},
		{`^\s*\((.+?)\) and log\.`, "  (npm x) and log.", true}, {`^\s*\((.+?)\) and log\.`, "and log.", false},
		{`^(.+)$`, "a", true}, {`^(.+)$`, "", false},
		{`^a.b$`, "axb", true}, {`^a.b$`, "a\u00e9b", false}, {`^.$`, "\u00e9", false}, {"^\u00e9+$", "\u00e9\u00e9", false},
		{`^a.+b$`, "a\u00e9b", true}, {`^a..b$`, "a\u00e9b", false}, {"^\u00e9$", "\u00e9", true}, {`^a$`, "a", true}, {`^(.+)$`, "x\u00ffy", true}, {`^a|b$`, "xb", true},
	} {
		re, why := WriteCoreSitePattern(c.pattern)
		if re == nil {
			t.Errorf("%q is not taken: %s", c.pattern, why)
		} else if got := re.Declares(c.line); got != c.want {
			t.Errorf("%q on %q: %v, want %v", c.pattern, c.line, got, c.want)
		}
	}
	site := []WriteCoreSite{{ID: "wide", File: "core/team-roles/dev.md", Match: `^core \d$`}}
	v := writeCoreJudge(site, ".claude/team-roles/dev.md", "core 1\n", true, []string{"core 1"})
	if !v.Deny || v.BadSite != "wide" || v.Why == "" {
		t.Errorf("an edit of a line only a pattern that is not taken matches: %+v", v)
	}
	site = []WriteCoreSite{{ID: "s", File: "core/team-roles/dev.md", Match: `^\(core\) \s1$`}}
	const text = "a\n(core)  1\ncore s1\nb\n"
	if v := writeCoreJudge(site, ".claude/team-roles/dev.md", text, true, []string{"(core)  1"}); !v.Deny {
		t.Errorf("a line the pattern declares only with its backslashes kept: %+v", v)
	}
	if v := writeCoreJudge(site, ".claude/team-roles/dev.md", text, true, []string{"core s1"}); v.Deny || v.BadSite != "" {
		t.Errorf("the line the pattern declares: %+v", v)
	}
	site = []WriteCoreSite{{ID: "all", File: "core/team-roles/dev.md", Match: `^(.+)$`}}
	if v := writeCoreJudge(site, ".claude/team-roles/dev.md", "abc\nx\xffy\n", true, []string{"abc"}); !v.Deny {
		t.Errorf("a pattern site in a file that is not valid UTF-8: %+v", v)
	}
	if v := writeCoreJudge(site, ".claude/team-roles/dev.md", "abc\nx\u00ffy\n", true, []string{"abc"}); v.Deny {
		t.Errorf("the same site in a file that is valid UTF-8: %+v", v)
	}
}
