package hooks

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
)

// A file in the project that is a link is judged by its own name: product code wherever it leads, and an exempt
// name free wherever it leads. A name outside every tree is judged by the file it leads to.
func TestRemedProductLinks(t *testing.T) {
	remedBoth(t, func(t *testing.T, opts ...basetest.Option) {
		b := remedNew(t, opts...)
		b.put(b.transcript, remedMarker(remedSkill))
		outside := t.TempDir()
		b.put("src/a.py", "x")
		b.put(remedArch, "x")
		b.put(remedEsc+"notes"+".md", "x")
		b.put("shared/agents.md", "x")
		b.put(".claude/x.py", "x")
		b.put(outside+"/o.py", "x")
		link := func(to, from string) {
			t.Helper()
			if err := os.Symlink(to, b.path(from)); err != nil {
				t.Fatal(err)
			}
		}
		link(outside+"/o.py", "src/out.py")
		link(outside+"/none.py", "src/dangling.py")
		link("loop.py", "src/loop.py")
		link(b.path(remedArch), "src/doc.py")
		link(b.path(remedArch), "one"+".md")
		link(b.path(remedEsc+"notes"+".md"), "src/esc.py")
		link(outside, "srcout")
		link("shared/agents.md", "CLAUDE.md")
		link("../src/a.py", ".claude/rule.py")
		link("../src/a.py", remedDocs+"code.py")
		link(b.path("src/a.py"), outside+"/in.py")
		judge := func(root string) {
			t.Helper()
			for f, deny := range map[string]bool{
				"src/a.py": true, "src/out.py": true, "src/dangling.py": true, "src/loop.py": true, "src/doc.py": true,
				"one" + ".md": true, "src/esc.py": true, "src/a.py/b": true, outside + "/in.py": true, "shared/agents.md": true,
				"srcout/o.py": false, outside + "/o.py": false, "CLAUDE.md": false, ".claude/rule.py": false, remedDocs + "code.py": false,
			} {
				if got := strings.Contains(b.call(f).Deny, "THE LEAD DOES NOT EDIT PRODUCT CODE"); got != deny {
					t.Errorf("%s in %s: refused as product code %v, want %v", f, root, got, deny)
				}
			}
		}
		judge("the project")
		other := filepath.Join(t.TempDir(), "by-link")
		link(b.w.Root, other)
		real := b.w.Root
		b.w.Root = other
		judge("the project named by a link")
		b.w.Root = real
		// With a gate failing the product code refusal is still the one given for such a name.
		b.verdict(remedPass1, remedFail("core", "3a"), true)
		judge("the project, a gate failing")
	})
}

// A teammate's definition is a remediator's where any reader of its meta file finds that.
func TestRemedRemediatorMeta(t *testing.T) {
	basetest.Beside(t)
	b := remedNew(t)
	b.put(remedPending, "x\n")
	meta := filepath.Join(strings.TrimSuffix(b.transcript, ".jsonl"), "subagents", "agent-r1.meta.json")
	for text, deny := range map[string]bool{
		`{"agentType":"remediator"}`:                           true,
		`{"agentType":"remediator\n"}`:                         true,
		`{"agentType":"remediator\u0000"}`:                     true,
		`{"agentType":"remediator"} x`:                         true,
		`{"agentType":"remediator"}{}`:                         true,
		"\xef\xbb\xbf" + `{"agentType":"remediator"}`:          true,
		`{"d":NaN,"agentType":"remediator"}`:                   true,
		`{"agentType":"remediator","AgentType":"dev"}`:         true,
		`{"customAgentType":false,"agentType":"remediator"}`:   true,
		`{"customAgentType":false,"agentType":"remediator"} x`: true,
		`{"customAgentType":"dev","agentType":"remediator"}`:   false,
		`{"agentType":"remediator "}`:                          false,
		`{"agentType":"dev"}{}`:                                false,
		`x {"agentType":"remediator"}`:                         false,
		"":                                                     false,
	} {
		b.put(meta, text)
		if got := b.call(remedPending, remedAgentCallOf("r1")).Deny != ""; got != deny {
			t.Errorf("%q: refused %v, want %v", text, got, deny)
		}
	}
}

// Passes with one time: neither is the newer, so each is judged and one that refuses is the answer.
func TestRemedPassesOfOneTime(t *testing.T) {
	basetest.Beside(t)
	const at = "-20300102T020000Z"
	for _, c := range []struct{ name, failing, clean string }{
		{"the failing one first", "a" + at, "b" + at}, {"the failing one last", "b" + at, "a" + at}, {"by case", "planning" + at, "Story" + at},
	} {
		b := remedNew(t)
		b.verdict(c.clean, remedFail("core"), true)
		b.allow(c.name+", clean alone", remedArch)
		b.verdict(c.failing, remedFail("core", "3a"), true)
		b.deny(c.name, remedArch, []string{"Gate pass `" + c.failing + "`"})
		b.verdict(c.clean, "{", true)
		b.deny(c.name+", the other unreadable", remedArch, []string{"Gate pass `" + c.failing + "`"})
		if strings.Contains(b.flow(), "UNADJUDICABLE") {
			t.Errorf("%s: a refused edit is logged as let through: %s", c.name, b.flow())
		}
		b.verdict(c.failing, remedFail("core"), true)
		b.allow(c.name+", none failing", remedArch)
		if strings.Count(b.flow(), "-- GATE_STATE_UNADJUDICABLE\n") != 1 {
			t.Errorf("%s: the flow log: %s", c.name, b.flow())
		}
	}
}
