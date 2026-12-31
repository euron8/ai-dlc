package record

import (
	"fmt"
	"strings"
	"testing"
)

// decHistCut is an entry that a crash cut off: what stands before the last at in it.
func decHistCut(t *testing.T, entry, at string) string {
	t.Helper()
	i := strings.LastIndex(entry, at)
	if i < 0 {
		t.Fatalf("the entry holds no %q", at)
	}
	return entry[:i]
}

// Every line of a history has one place. In want o is outside; s is in a sound entry's body, or one of its lines above
// the count that are no field lines; d is in the text of a damaged entry or after it, up to the next entry. An entry is
// its heading's line, the count of its field lines, and ! when it is damaged.
func TestDecHistPlaces(t *testing.T) {
	plain := DecHistFormat(DecHistEntry{Heading: "2029-01-01 -- plain", Body: "b"})
	holds := DecHistFormat(DecHistEntry{Heading: "2030-01-01 -- holds", Before: []string{"- Session: s"}, After: []string{"- Pending decision: DP-7-1"},
		Body: "a\n\n## 2031-01-01 -- x\n```\n- SHA256: z\n## y\n"})
	cutOff := decHistCut(t, DecHistFormat(DecHistEntry{Heading: "2030-01-01 -- cut", Body: "one\ntwo"}), "two")
	old := DecHistFormat(DecHistEntry{Heading: "2030-01-01 -- /a-command\nsee\n```text\nfoo\n```", Before: []string{"- Session: s"}, Body: "b"})
	nul := DecHistFormat(DecHistEntry{Heading: "2030-01-01 -- nul", Body: "a\x00b"})
	pasted := DecHistFormat(DecHistEntry{Heading: "2030-01-01 -- pasted", Body: "- SHA256: " + decRulingSHA("b") + "\n- second point"})
	fenced := DecHistFormat(DecHistEntry{Heading: "2030-01-01 -- fenced", Body: "above\n```text\nbelow"})
	typed := DecHistFormat(DecHistEntry{Heading: "2030-01-01 -- typed", Body: "- Bytes: 1\n- SHA256: " + decRulingSHA("b")})
	ownCount := typed[strings.Index(typed, decHistCount):strings.Index(typed, decHistHash)]
	for _, c := range []struct{ name, text, want, entries string }{
		{"no line", "", "", ""},
		{"no entry", "# T\n\n## x\n- SHA256: z\n", "oooo", ""},
		{"a body that holds a heading, a fence and a closing newline, not first", "# T\n\n" + plain + holds, "oo" + "ooooosoo" + "ooooooo" + "sssssss" + "oo", "3+3 11+5"},
		{"the same entry twice", plain + plain, "ooooosoo" + "ooooosoo", "1+3 9+3"},
		{"a body with a CR, a NUL and bytes that are no text", DecHistFormat(DecHistEntry{Heading: "2030-01-01 -- odd", Body: "a\x00b\r\n\xff"}) + plain, "ooooossoo" + "ooooosoo", "1+3 10+3"},
		{"an empty body", DecHistFormat(DecHistEntry{Heading: "2030-01-01 -- none"}), "ooooosoo", "1+3"},
		{"an entry cut off in its body takes in the next", cutOff + plain, "ooooo" + "ddddddddd", "1+3!"},
		{"the one after that is read again", cutOff + plain + plain, "ooooo" + "ddddddddd" + "ooooosoo", "1+3! 15+3"},
		{"an entry cut off in its last line", decHistCut(t, plain, "b\n"), "ooooo", "1+3!"},
		{"an entry cut off before its body", decHistCut(t, plain, "\n"+decHistFenceOpen) + plain, "ooo" + "ooooosoo", "1+2! 4+3"},
		{"a count that is one too large", strings.Replace(plain, "- Bytes: 1\n", "- Bytes: 2\n", 1) + plain, "oooooddd" + "ooooosoo", "1+3! 9+3"},
		{"no count", strings.Replace(plain, "- Bytes: 1\n", "", 1) + plain, "ooooddd" + "ooooosoo", "1+2! 8+3"},
		{"a second body behind the first", plain + "```text\nz\n```\n" + plain, "oooooddd" + "ddd" + "ooooosoo", "1+3! 12+3"},
		{"a hash that is not its text's", strings.Replace(plain, decRulingSHA("b"), decRulingSHA("x"), 1) + plain, "oooooddd" + "ooooosoo", "1+3! 9+3"},
		{"no hash line", strings.Replace(plain, "- SHA256: "+decRulingSHA("b")+"\n", "", 1) + plain, "ooooddd" + "ooooosoo", "1+2! 8+3"},
		{"an empty hash line", strings.Replace(plain, decRulingSHA("b"), "", 1) + plain, "oooooddd" + "ooooosoo", "1+3! 9+3"},
		{"a NUL in the body, the hash of the text cut there", strings.Replace(nul, decRulingSHA("a\x00b"), decRulingSHA("a"), 1) + plain, "ooooosoo" + "ooooosoo", "1+3 9+3"},
		{"a fence among the field lines, above the count", old + plain, "oossss" + "oooosoo" + "ooooosoo", "1+4 14+3"},
		{"the same in a damaged entry", strings.Replace(old, "- Bytes: 1", "- Bytes: 2", 1) + plain, "odddddddddddd" + "ooooosoo", "1+4! 14+3"},
		{"no field line behind the heading, a message with a hash line and an altered fence", "## 2030-01-01 -- gone\n\n```txt\nwords\n- SHA256: " + decRulingSHA("b") + "\n## pasted\nship\n", "odddddd", "1+6!"},
		{"no field line behind the heading, a message with a count and a hash behind its fence", "## 2030-01-01 -- gone\n\n```text\n## pasted\n- Bytes: 1\n- SHA256: " + decRulingSHA("b") + "\nship\n", "odddddd", "1+4!"},
		{"an altered opening fence", strings.Replace(plain, decHistFenceOpen, "```txt", 1) + plain, "oooodddd" + "ooooosoo", "1+7! 9+3"},
		{"no opening fence, a message of lines that look like fields", strings.Replace(pasted, decHistFenceOpen+"\n", "", 1) + pasted, "oooodddd" + "ooooossoo", "1+7! 9+3"},
		{"an altered opening fence, a fence further down in the message", strings.Replace(fenced, decHistFenceOpen, "```txt", 1) + plain, "oooodddddd" + "ooooosoo", "1+5! 11+3"},
		{"no count of its own, a count and a hash typed in the message", strings.Replace(typed, ownCount, "", 1) + plain, "ooodddd" + "d" + "ooooosoo", "1+6! 9+3"},
	} {
		p := DecHistPlacesOf([]byte(c.text))
		got := ""
		for i, l := range p.Lines() {
			at := string("osd"[p.Place(i+1)])
			got += at
			if heads := strings.HasPrefix(l, "## ") && at != "s"; p.Heads(i+1) != heads {
				t.Errorf("%s: line %d %q heads %v", c.name, i+1, l, !heads)
			}
		}
		var entries []string
		for _, e := range p.entries {
			s := fmt.Sprintf("%d+%d", e.head, len(e.before))
			if e.damaged {
				s += "!"
			}
			entries = append(entries, s)
			if at, ok := p.entryAt(e.head); !ok || at.head != e.head || len(at.before) != len(e.before) {
				t.Errorf("%s: the entry at line %d is %+v %v", c.name, e.head, at, ok)
			}
		}
		if got != c.want || strings.Join(entries, " ") != c.entries {
			t.Errorf("%s: places %q entries %q, want %q %q", c.name, got, entries, c.want, c.entries)
		}
		if strings.Join(p.Lines(), "\n") != strings.TrimSuffix(c.text, "\n") {
			t.Errorf("%s: the lines are not the history's: %q", c.name, p.Lines())
		}
	}
	p := DecHistPlacesOf([]byte(plain + cutOff + plain))
	if e := p.holder(16); e.head != 9 || !e.damaged {
		t.Errorf("the entry that holds line 16: %+v, want the one at line 9", e)
	}
	if _, ok := p.entryAt(15); ok {
		t.Error("a heading that a damaged entry took in is an entry")
	}
}
