package hooks

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/record"
)

// writeProtectOut and writeProtectDocs start the paths of the tests, so that no such path stands here whole.
const (
	writeProtectOut  = record.OutputName + "/"
	writeProtectDocs = "docs" + "/"
)

const writeProtectTestRoot = "/work/made-up"

// writeProtectTestSet is a set with the shapes a project's own file can add to it.
func writeProtectTestSet() record.ProtectedSet {
	return record.ProtectedSet{
		Root: writeProtectTestRoot,
		Patterns: []string{".claude/skills/ai-dlc/*", ".claude/team-roles/*.md", "CLAUDE.md", "*/CLAUDE.md",
			writeProtectDocs + "escalations/pending.md", writeProtectOut + "pipeline-snapshot.md",
			writeProtectOut + "implementation-artifacts/gate-log.md", "*/stories/*.md",
			"*.pem", "k[12].key", "c++(x).txt"},
		Excludes: []string{"*.archive.*", "*-archive.md", "*/pre-ai-dlc/*"},
	}
}

func writeProtectPayload(t *testing.T, tool, input string) Payload {
	t.Helper()
	name, _ := json.Marshal(tool)
	p, err := frameParse([]byte(`{"hook_event_name":"PreToolUse","session_id":"s-1","tool_name":` + string(name) +
		`,"tool_input":` + input + `}`))
	if err != nil {
		t.Fatalf("%s: %v", input, err)
	}
	return p
}

func writeProtectJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return string(b)
}

func writeProtectAsk(t *testing.T, tool, input string) writeProtectCall {
	t.Helper()
	return writeProtectJudge(writeProtectTestSet(), nil, tool, writeProtectPayload(t, WriteCtxPrefixes[0]+tool, input))
}

// A path given in the tool's own field, for the three tools that take one.
func TestWriteProtectPathFields(t *testing.T) {
	fields := map[string]string{"ctx_execute": "file", "ctx_execute_file": "path", "ctx_index": "path"}
	rows := []struct {
		path any
		deny bool
	}{
		{"CLAUDE.md", true},
		{"./CLAUDE.md", true},
		{writeProtectTestRoot + "/CLAUDE.md", true},
		{"/elsewhere/tree/" + writeProtectOut + "pipeline-snapshot.md", true},
		{writeProtectOut + "s1/stories/a.md", true},
		{writeProtectOut + "s1/é/stories/ü.md", true},
		{".claude/skills/ai-dlc", true},
		{".claude/skills", true},
		{".claude/team-roles", true},
		{".claude/team-roles/", true},
		{".claude/team-roles//", true},
		{writeProtectOut + "implementation-artifacts/gate-log*.md", true},
		{writeProtectOut + "implementation-artifacts/gate-lo?.md", true},
		{"CLAUDE.md\n", true},
		{"CLAUDE.md\n\n\n", true},
		{"\nCLAUDE.md", true},
		{"README.md\nCLAUDE.md", true},
		{"CLAU\x00DE.md", true},
		{"CLAUDE.md\x00", true},
		{"CLAUDE.md\x00x", true},
		{"\x00\n", false},
		{[]string{"README.md", "CLAUDE.md"}, true},
		{map[string]any{"a": []string{"CLAUDE.md\n"}}, true},
		{[]string{"/x/.claude/skills/ai-dlc/old-archive.md"}, true},
		{map[string]any{"CLAUDE.md": 1}, true},
		{[]string{"README.md"}, false},

		{"README.md", false},
		{"CLAUDE.md.bak", false},
		{"ＣLAUDE.md", false},
		{"claude.md", false},
		{"CLAUDE.md\u00a0", false},
		{".claude", true},
		{".claude/other", false},
		{writeProtectOut, false},
		{writeProtectOut + "planning-artifacts/prd.md", false},
		{writeProtectOut + "planning-artifacts/architecture.md", false},
		{writeProtectOut + "implementation-artifacts/gate-log-archive.md", false},
		{writeProtectOut + "implementation-artifacts/gate-log.archive.md", false},
		{writeProtectDocs + "pre-ai-dlc/CLAUDE.md", false},
		{"/", false},
		{"", false},
		{nil, false},
		{false, false},
		{7, false},
	}
	for tool, key := range fields {
		for _, r := range rows {
			input := writeProtectJSON(map[string]any{key: r.path})
			if got := writeProtectAsk(t, tool, input).refused(); got != r.deny {
				t.Errorf("%s %s: refused %v, want %v", tool, input, got, r.deny)
			}
		}
		// No path at all, and a path under the name another tool reads.
		for _, input := range []string{`{}`, `{"content":"CLAUDE.md"}`, `{"queries":["CLAUDE.md"]}`, `null`, `[]`, `"CLAUDE.md"`} {
			if c := writeProtectAsk(t, tool, input); c.refused() || len(c.Paths) > 0 {
				t.Errorf("%s %s: %+v, want nothing", tool, input, c)
			}
		}
	}
	if writeProtectAsk(t, "ctx_execute", `{"code":"cat CLAUDE.md"}`).refused() {
		t.Error("a path in free code is refused")
	}
	// An escaped spelling in the payload is the text it stands for.
	if !writeProtectAsk(t, "ctx_index", `{"path":"\u0043LAUDE.md"}`).refused() {
		t.Error("an escaped letter hides the path")
	}
}

// Paths in the commands of the two batch tools, each command as a text and in an object.
func TestWriteProtectBatchPaths(t *testing.T) {
	rows := []struct {
		command string
		deny    bool
	}{
		{"cat CLAUDE.md", true},
		{"cat 'CLAUDE.md'|head", true},
		{"cat x/CLAUDE.md", true},
		{"cat\tCLAUDE.md\r\n", true},
		{"cat\u00a0CLAUDE.md\u3000", true},
		{"éCLAUDE.mdé", true},
		{"echo a\ncat " + writeProtectDocs + "escalations/pending.md\n", true},
		{"cat CLAU\x00DE.md", true},
		{"cat CLAUDE.md\x00", true},
		{"cat " + writeProtectOut + "pipeline-snapshot.md\x00x", true},
		{"wc -l .claude/skills/ai-dlc/SKILL.md", true},
		{"wc -l .claude/team-roles", true},
		{"wc -l .claude/team-roles/", true},
		{"cat " + writeProtectOut + "implementation-artifacts/gate-log*.md", true},
		{"cat " + writeProtectTestRoot + "/" + writeProtectOut + "s1/stories/a.md", true},
		{"cat elsewhere/stories/a.md", true},
		{"cat é/stories/a.md", true},
		{"cat certs/site.pem", true},
		{"cat k1.key", true},
		{"cat c++(x).txt", true},

		{"cat README.md", false},
		{"cat claude.md", false},
		{"cat ＣLAUDE.md", false},
		{"cat " + writeProtectOut + "planning-artifacts/prd.md", false},
		{"cat " + writeProtectOut + "implementation-artifacts/gate-log-archive.md", false},
		{"cat elsewhere/stories/a-archive.md", false},
		{"cat elsewhere/stories-old/a.md", false},
		{"cat certs/site.pub", false},
		{"cat k3.key", false},
		{"cat c++x.txt", false},
		{"ls .claude/", false},
		{"", false},
	}
	for _, tool := range []string{"ctx_batch", "ctx_batch_execute"} {
		for _, r := range rows {
			for form, command := range map[string]any{
				"text":   r.command,
				"object": map[string]any{"label": "l", "command": r.command},
				"list":   []string{r.command},
			} {
				input := writeProtectJSON(map[string]any{"commands": []any{"true", command}, "queries": []string{"CLAUDE.md"}})
				if got := writeProtectAsk(t, tool, input).refused(); got != r.deny {
					t.Errorf("%s %s %q: refused %v, want %v", tool, form, r.command, got, r.deny)
				}
			}
			for _, commands := range []any{r.command, map[string]any{"a": r.command}} {
				if got := writeProtectAsk(t, tool, writeProtectJSON(map[string]any{"commands": commands})).refused(); got != r.deny {
					t.Errorf("%s commands %v: refused %v, want %v", tool, commands, got, r.deny)
				}
			}
		}
		for _, input := range []string{`{}`, `{"commands":null}`, `{"commands":[]}`, `{"commands":[null,false,3]}`, `{"commands":false}`} {
			if c := writeProtectAsk(t, tool, input); c.refused() || len(c.Paths) > 0 && c.Paths[0] != "" {
				t.Errorf("%s %s: %+v, want nothing", tool, input, c)
			}
		}
		if !writeProtectAsk(t, tool, `{"commands":[{"label":"CLAUDE.md","command":"true"}]}`).refused() {
			t.Error("a path in a label is not seen")
		}
		if !writeProtectAsk(t, tool, `{"commands":["cat .claude\/team-roles\u002fpm.md"]}`).refused() {
			t.Error("an escaped slash hides the path")
		}
	}
}

// The path pattern takes the longest text at the leftmost place, and quotes what a pattern gives.
func TestWriteProtectPattern(t *testing.T) {
	rooted, others, _ := writeProtectPatterns([]string{"a.b/x", "a.b/y", "ab", "abc", "*/z.md", "/q", "w?/v"}, nil)
	if got := rooted.FindAllString("abcd a.b/x/y axb/x a.b/ a.b/é", -1); !slices.Equal(got, []string{"abc", "a.b/x/y"}) {
		t.Errorf("rooted finds %q", got)
	}
	var got []string
	for _, re := range others {
		got = append(got, writeProtectFound(re, "p/z.md p/zxmd w1/v w/v p/z.mdx q/z.md. r/z.md* s/z.md/ t/z.md,")...)
	}
	if !slices.Equal(got, []string{"p/z.md", "q/z.md", "r/z.md", "s/z.md", "t/z.md", "w1/v"}) {
		t.Errorf("the others find %q", got)
	}
	if r, o, unread := writeProtectPatterns(nil, nil); r != nil || len(o) != 0 || unread {
		t.Error("no patterns give a pattern that matches")
	}
}

// The reader is the entry file's name as its own token and then the word, wherever they stand.
func TestWriteProtectLooks(t *testing.T) {
	e, l := writeProtectEntry, writeProtectLook
	rows := []struct {
		text string
		deny bool
	}{
		{e + " " + l, true},
		{"scripts/" + e + "/" + e + " " + l + " round 1", true},
		{`"$R/` + e + `" ` + l + "\n", true},
		{"echo '" + e + " " + l + "'", true},
		{`run(["x/` + e + `", "` + l + `", "1"])`, true},
		{e + "\t" + l, true},
		{e + "\r\n" + l, true},
		{e + " \\\n  " + l, true},
		{`cd x\n` + e + " " + l + `\n`, true},
		{e + "\u00a0" + l, true},
		{e + "\u3000" + l, true},
		{e + "é" + l, true},
		{"é" + e + " " + l, true},
		{e + " " + l + "é", true},
		{e + " " + l + "\u00a0", true},
		{"\xff" + e + " " + l + "\xff", true},
		{e + " l\x00ook", true},
		{e + "\x00" + l, true},
		{e + " " + l + "\x00", true},
		{e + " " + l + "\x00s", true},
		{e + " status; " + e + " " + l, true},

		{e + l, false},
		{e + "-" + l, false},
		{e + "." + l, false},
		{e + "_" + l, false},
		{e + "/" + l, false},
		{"my-" + e + " " + l, false},
		{"my." + e + " " + l, false},
		{"x" + e + " " + l, false},
		{"9" + e + " " + l, false},
		{e + "-hook " + l, false},
		{e + "s " + l, false},
		{e + " " + l + "s", false},
		{e + " " + l + "-up", false},
		{e + " " + l + ".md", false},
		{e + " " + l + "_x", false},
		{e + " " + l + "2", false},
		{e + " status " + l, false},
		{"AI-DLC " + l, false},
		{e + " Look", false},
		{e + " ｌook", false},
		{l + " " + e, false},
		{e, false},
		{"", false},
	}
	for _, r := range rows {
		code := map[string]any{"code": r.text}
		// A byte that is no letter's reaches the check as the replacement character: the payload is JSON.
		for _, tool := range []string{"ctx_execute", "ctx_execute_file"} {
			if got := writeProtectAsk(t, tool, writeProtectJSON(code)); got.Look != r.deny || got.refused() != r.deny {
				t.Errorf("%s code %q: %+v, want %v", tool, r.text, got, r.deny)
			}
		}
		for _, tool := range []string{"ctx_batch", "ctx_batch_execute"} {
			for _, command := range []any{r.text, map[string]any{"command": r.text}, map[string]any{"command": []string{r.text}}} {
				input := writeProtectJSON(map[string]any{"commands": []any{"true", command}})
				if got := writeProtectAsk(t, tool, input); got.Look != r.deny || got.refused() != r.deny {
					t.Errorf("%s %s: %+v, want %v", tool, input, got, r.deny)
				}
			}
		}
	}
	both := e + " " + l
	for tool, input := range map[string]any{
		"ctx_index":         map[string]any{"path": both, "code": both},
		"ctx_execute":       map[string]any{"file": both, "language": both},
		"ctx_execute_file":  map[string]any{"path": both},
		"ctx_batch":         map[string]any{"commands": []any{map[string]any{"label": both, "command": "true"}}, "queries": []string{both}},
		"ctx_batch_execute": map[string]any{"code": both},
	} {
		if writeProtectAsk(t, tool, writeProtectJSON(input)).refused() {
			t.Errorf("%s: %v is refused, and runs nothing", tool, input)
		}
	}
	for _, input := range []string{`{"code":["` + e + `","` + l + `"]}`, `{"code":{"` + e + `":"` + l + `"}}`} {
		if !writeProtectAsk(t, "ctx_execute", input).Look {
			t.Errorf("%s: the reader in a value that is no text is not seen", input)
		}
	}
}

// The words that name the commands never change the answer: with every label, and with the words left out.
func TestWriteProtectOffenders(t *testing.T) {
	look := writeProtectReader
	rows := []struct{ commands, words, next string }{
		{`["true","cat CLAUDE.md"]`, "command 2 of 2", "The other 1 of 2 carry"},
		{`["cat CLAUDE.md",null,"cat CLAUDE.md"]`, "commands 1, 3 of 3", "The other 1 of 3 carry"},
		{`[{"label":"a\u001f\nb","command":"cat CLAUDE.md"}]`, `command 1 of 1 (label "a  b")`, "No command in this batch"},
		{`[{"label":"","command":"cat CLAUDE.md"}]`, "command 1 of 1", "No command in this batch"},
		{`[{"label":null,"command":"cat CLAUDE.md"}]`, "command 1 of 1", "No command in this batch"},
		{`[{"label":{"x":1},"command":"cat CLAUDE.md"}]`, `command 1 of 1 (label "{"x":1}")`, "No command in this batch"},
		{`[{"label":"a","command":"cat CLAUDE.md"},{"label":"é","command":"` + look + `"}]`, `commands 1, 2 of 2 (labels "a", "é")`, "scripts/ai-dlc/go/" + look + " reads"},
		{`["` + look + `","true"]`, "command 1 of 2", "reader invoked: " + look + ". Offending"},
		{`{"a":"cat CLAUDE.md"}`, "", "for verbatim content."},
	}
	for _, r := range rows {
		c := writeProtectAsk(t, "ctx_batch", `{"commands":`+r.commands+`}`)
		if got := c.offenders(); got != r.words || !c.refused() {
			t.Errorf("%s: %q refused %v, want %q and a refusal", r.commands, got, c.refused(), r.words)
		}
		if reason, context := writeProtectWords(c, ""); !strings.Contains(reason, r.next) || !strings.Contains(reason, r.words) || context == "" {
			t.Errorf("%s: reason %q context %q", r.commands, reason, context)
		}
		c.Offending, c.Labels, c.Commands = nil, nil, 0
		if reason, _ := writeProtectWords(c, ""); !c.refused() || reason == "" {
			t.Errorf("%s: with no words the call is not refused", r.commands)
		}
	}
	quiet := writeProtectAsk(t, "ctx_batch", `{"commands":[{"label":"PROTECTED","command":"true"}]}`)
	if quiet.refused() || quiet.offenders() != "" {
		t.Errorf("a batch with nothing protected: %+v", quiet)
	}
}

// Every prefix with every tool is judged and is taken by the row; the row's matcher names nothing else.
func TestWriteProtectTools(t *testing.T) {
	match := ""
	for _, r := range FrameRows() {
		if r.Check == "protect" && r.Event == evPre {
			match = r.Match
		}
	}
	var names []string
	for _, prefix := range WriteCtxPrefixes {
		for _, tool := range WriteCtxTools {
			name := prefix + tool
			names = append(names, name)
			if ok, err := frameMatches(match, name); !ok || err != nil {
				t.Errorf("the row does not take %s (%v)", name, err)
			}
			if got := writeProtectTool(name); got != tool {
				t.Errorf("%s is judged as %q", name, got)
			}
			input := `{"file":"CLAUDE.md","path":"CLAUDE.md","commands":["cat CLAUDE.md"]}`
			if !writeProtectJudge(writeProtectTestSet(), nil, writeProtectTool(name), writeProtectPayload(t, name, input)).refused() {
				t.Errorf("%s consolidates a protected file", name)
			}
			for _, other := range []string{name + "s", name + " ", name + "\u00a0", "x" + name, name + "_x"} {
				if writeProtectTool(other) != "" {
					t.Errorf("%q is judged", other)
				}
			}
			for _, same := range []string{name + "\n", name + "\n\n", name + "\x00"} {
				if writeProtectTool(same) != tool {
					t.Errorf("%q is not judged", same)
				}
			}
		}
	}
	got := strings.Split(match, "|")
	slices.Sort(got)
	slices.Sort(names)
	if len(names) != 10 || !slices.Equal(got, names) {
		t.Errorf("the row names %q, the lists give %q", got, names)
	}
}

// The first directories and names word by word: what a pattern's bytes mean there, and what is no expression.
func TestWriteProtectByWord(t *testing.T) {
	for _, r := range []struct {
		roots, names []string
		text         string
		want         []string
	}{
		{[]string{"my", "a.b"}, []string{"n.md"}, "q/my/x a.b/y axb/z n.md nxmd my", []string{"my/x", "a.b/y", "n.md"}},
		{[]string{"a+b"}, nil, "q/aab/x a+b/y ab/z b/z", []string{"aab/x", "ab/z"}},
		{[]string{"(app)"}, nil, "q/app/x", []string{"app/x"}},
		{[]string{"a{02}b", "c{00,01}d"}, nil, "q/aab/x ccd/y cd/z", []string{"aab/x", "cd/y", "cd/z"}},
		{[]string{"(?:ab)c"}, nil, "q/abc/x", []string{"abc/x"}},
		{[]string{"a)"}, nil, "q/a)/x a/y", []string{"a)/x"}},
		{nil, []string{`a\b`, "c*$"}, `a\b ab c*$ cc`, []string{`a\b`, "c*$"}},
		{[]string{"(a", "my"}, []string{"+b", "n"}, "q/my/x n", []string{"my/x", "n"}},
		{[]string{"+a"}, nil, "q/a/x", nil},
		{nil, nil, "x", nil},
	} {
		var got []string
		found, unread := writeProtectByWord(r.roots, r.names)
		if unread {
			t.Errorf("%q %q: unread", r.roots, r.names)
		}
		for _, re := range found {
			got = append(got, re.FindAllString(r.text, -1)...)
		}
		if !slices.Equal(got, r.want) {
			t.Errorf("%q %q in %q: %q, want %q", r.roots, r.names, r.text, got, r.want)
		}
	}
}

// A repeat of a repeat with a "?" is read both ways; more repeats than can be searched for are said, and no other word.
func TestWriteProtectExpression(t *testing.T) {
	out, large := writeProtectExpression("a+?")
	var got []string
	for _, re := range out {
		got = append(got, re.FindString("baab"))
	}
	if large || !slices.Equal(got, []string{"aa", "a"}) {
		t.Errorf("%q, %v", got, large)
	}
	for text, want := range map[string]bool{"(a{20}){60}": true, "(a": false, "c++": false, "a{20}": false,
		"a{2024}": false, "a{2,1}": false, "(a{20}){60}b{255}": true, "(a{20}){60}b{256}": false, "(a{20}){60}b{3,2}": false,
		"(a{20}){60}b{2,2}": true, "(a{20}){60}b{99999999999999999999}": false, "(a{20}){60}b{2,}": true, "(a{0255}){9}": true} {
		if _, large := writeProtectExpression(text); large != want {
			t.Errorf("%q: %v, want %v", text, large, want)
		}
	}
}
