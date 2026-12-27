package record

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
)

func TestLifeNotices(t *testing.T) {
	const tag = "<note"
	note := func(task, use, more string) string {
		return tag + ">\n<task-id>" + task + "</task-id>\n<tool-use-id>" + use + "</tool-use-id>\n" + more + "</note>"
	}
	queue := func(op, text string) string {
		b, _ := json.Marshal(map[string]string{"type": "queue-operation", "operation": op, "content": text, "timestamp": "T"})
		return string(b)
	}
	user := func(content any) string {
		b, _ := json.Marshal(map[string]any{"type": "user", "message": map[string]any{"role": "user", "content": content}})
		return string(b)
	}
	side := func(l string) string { return `{"isSidechain":true,` + l[1:] }
	n := note("a1", "u1", "")
	for _, c := range []struct {
		name           string
		lines          []string
		named, waiting string // line:task:use; the names sorted
	}{
		{"none", nil, "", ""},
		{"queued", []string{user("x"), queue("enqueue", n)}, "1::u1 1:a1:", "1:a1:u1"},
		{"of a failed task", []string{queue("enqueue", note("a1", "u1", "<status>failed</status>"))}, "0::u1 0:a1:", "0:a1:u1"},
		{"no tool use", []string{queue("enqueue", tag+"><task-id>b\u00e91</task-id></note>")}, "0:b\u00e91:", "0:b\u00e91:"},
		{"behind white space", []string{queue("enqueue", " \n"+n)}, "0::u1 0:a1:", ""},
		{"behind a no-break space", []string{queue("enqueue", "\u00a0"+n)}, "0::u1 0:a1:", ""},
		{"quoted in typed words", []string{queue("enqueue", "why is <tool-use-id>u1</tool-use-id> slow")}, "0::u1", ""},
		{"behind typed words", []string{queue("enqueue", "see "+n)}, "0::u1 0:a1:", ""},
		{"a longer tag", []string{queue("enqueue", strings.Replace(n, tag, tag+"s", 1))}, "0::u1 0:a1:", ""},
		{"not closed", []string{queue("enqueue", strings.TrimSuffix(n, "</note>"))}, "0::u1 0:a1:", ""},
		{"no id", []string{queue("enqueue", tag+"></note>")}, "", ""},
		{"an id only in the summary", []string{queue("enqueue", tag+"><summary><task-id>a1</task-id></summary></note>")}, "0:a1:", ""},
		{"another id in the result", []string{queue("enqueue", note("a1", "u1", "<result><task-id>a2</task-id></result>"))}, "0::u1 0:a1: 0:a2:", "0:a1:u1"},
		{"a second element", []string{queue("enqueue", n+note("a2", "u2", ""))}, "0::u1 0::u2 0:a1: 0:a2:", "0:a1:u1"},
		{"one inside another", []string{queue("enqueue", tag+">"+n)}, "0::u1 0:a1:", ""},
		{"a tool use in a tool result", []string{user([]any{map[string]any{"type": "tool_result", "content": "x <tool-use-id>u1</tool-use-id>"}})}, "", ""},
		{"a tool use in a message", []string{user("<tool-use-id>u1</tool-use-id>")}, "", ""},
		{"a tool use in what was taken out", []string{queue("remove", n)}, "", ""},
		{"a tool use in a kept result", []string{`{"type":"user","toolUseResult":"<tool-use-id>u1</tool-use-id>"}`}, "", ""},
		{"a task in a message", []string{user("<task-id>a1</task-id>")}, "", ""},
		{"ids with no marks", []string{user("a1 u1"), queue("enqueue", "a1 u1")}, "", ""},
		{"in a subagent", []string{side(queue("enqueue", n))}, "", ""},
		{"delivered", []string{queue("enqueue", n), user("before\n" + n)}, "0::u1 0:a1:", ""},
		{"delivered in a block", []string{queue("enqueue", n), user([]any{map[string]string{"type": "text", "text": n}})}, "0::u1 0:a1:", ""},
		{"another delivered", []string{queue("enqueue", n), user(note("a2", "u2", ""))}, "0::u1 0:a1:", "0:a1:u1"},
		{"delivered to a subagent", []string{queue("enqueue", n), side(user(n))}, "0::u1 0:a1:", "0:a1:u1"},
		{"taken out", []string{queue("enqueue", n), queue("remove", n)}, "0::u1 0:a1:", ""},
		{"another taken out", []string{queue("enqueue", n), queue("remove", "x")}, "0::u1 0:a1:", "0:a1:u1"},
		{"moved on", []string{queue("enqueue", n), queue("dequeue", "")}, "0::u1 0:a1:", "0:a1:u1"},
		{"emptied", []string{queue("enqueue", n), queue("popAll", "")}, "0::u1 0:a1:", ""},
		{"an unknown step", []string{queue("enqueue", n), queue("q\u00e9", "")}, "0::u1 0:a1:", ""},
	} {
		lines, _ := TranscriptParse([]byte(strings.Join(c.lines, "\n")+"\n"), TranscriptOptions{})
		show := func(ns []LifeNotice) string {
			var out []string
			for _, n := range ns {
				if n.Task != "" && n.Use != "" && n.Stamp != "T" {
					t.Errorf("%s: time %q", c.name, n.Stamp)
				}
				out = append(out, fmt.Sprintf("%d:%s:%s", n.Line, n.Task, n.Use))
			}
			slices.Sort(out)
			return strings.Join(out, " ")
		}
		set := LifeNotices(lines, tag)
		if e, w := show(set.Named), show(set.Waiting); e != c.named || w != c.waiting {
			t.Errorf("%s: named %q, waiting %q; want %q and %q", c.name, e, w, c.named, c.waiting)
		}
		if none := LifeNotices(lines, ""); len(none.Waiting) != 0 || show(none.Named) != c.named {
			t.Errorf("%s: with no tag declared: %+v", c.name, none)
		}
	}
}

// A row binds its dispatch whenever it carries a role, whatever the role's text or type is.
func TestLifeBound(t *testing.T) {
	for row, want := range map[string]bool{
		`{"v":1,"tool_use_id":"u1","role":"dev"}`: true, `{"v":1,"tool_use_id":"u1","role":""}`: true, `{"v":1,"tool_use_id":"u1","role":7}`: true,
		`{"v":1,"tool_use_id":"u1","role":null}`: false, `{"v":1,"tool_use_id":"u1"}`: false, `{"v":2,"tool_use_id":"u1","role":"dev"}`: false,
		`{"v":1,"tool_use_id":"","role":"dev"}`: false,
	} {
		rows, _ := SpawnParse([]byte(row + "\n"))
		if len(rows) != 1 || LifeBound(rows[0]) != want {
			t.Errorf("%s: %d rows, want %v", row, len(rows), want)
		}
	}
}
func TestLifeNamedUses(t *testing.T) {
	for data, want := range map[string]string{
		"": "", "u1": "", "<tool-use-id>u1</tool-use-id>": "u1", "<tool-use-id></tool-use-id>": "", "<tool-use-id>u1": "", "<task-id>a1</task-id>": "",
		`{"isSidechain":true,"m":"<tool-use-id>u1</tool-use-id>"}` + "\n" + `{"type":"api-request-blob","m":"<tool-use-id>u2</tool-use-id>"}` + "\n" + `{"mess<tool-use-id>u3</tool-use-id>`: "u1 u2 u3",
		"\xff\x00<tool-use-id>u\xff1</tool-use-id>\x00<tool-use-id>\u00e9</tool-use-id>":                                                                                                     "u\xff1 \u00e9",
		"<tool-use-id>u1\n</tool-use-id>\n<tool-use-id>u2</tool-use-id>":                                                                                                                     "u2",
		"<tool-use-id><tool-use-id>u1</tool-use-id>":                                                                                                                                         "u1",
	} {
		if got := strings.Join(LifeNamedUses([]byte(data)), " "); got != want {
			t.Errorf("%q: %q, want %q", data, got, want)
		}
	}
}
