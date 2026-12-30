package shard

import (
	"strings"
	"testing"
)

func TestPartLabelFences(t *testing.T) {
	for _, c := range []struct {
		name, text, value string
		found             bool
		hidden            string
		open              int
	}{
		{"a value fence nothing closes", "Run:\n```\npytest -q\n", "", false, "pytest -q", 2},
		{"a value fence closed by a carriage return line", "Run:\r\n```\r\npytest -q\r\n```\r\n12 passed\r\n", "pytest -q 12 passed", true, "", 0},
		{"a value fence that shows a fence", "Run:\n````\n```\na\n```\n````\n", "``` a ```", true, "", 0},
		{"a value fence with two returns after the closing run", "Run:\n```\na\n```\r\r\nb\n", "", false, "a ```\r b", 2},
		{"below a fence nothing closes", "x\n````\n```\nRun: a\n", "", false, "a", 2},
		{"in a closed fence below one", "x\n````\n```\nRun: a\n```\n", "", false, "a", 2},
		{"a value fence below one", "~~~\nRun:\n```\na\nb\n```\n2 passed\n", "", false, "a b 2 passed", 1},
		{"above a fence nothing closes", "Run: a\n```\nRun: b\n", "a", true, "", 0},
		{"an empty value above other text", "Run:\n\n# Next\n```\nRun: b\n", "", true, "", 0},
		{"a value fence above one nothing closes", "Run:\n```\na\n```\n~~~\nb\n", "a", true, "", 0},
		{"in a closed fence alone", "````\n```\nRun: a\n```\n````\n", "", false, "", 0},
		{"no label, a fence nothing closes", "```\nx\n", "", false, "", 0},
	} {
		if value, found := PartLabel([]byte(c.text), "Run:"); value != c.value || found != c.found {
			t.Errorf("%s: %q %v, want %q %v", c.name, value, found, c.value, c.found)
		}
		if value, open := PartLabelHidden([]byte(c.text), "Run:"); open != c.open || open > 0 && value != c.hidden {
			t.Errorf("%s: hidden %q %d, want %q %d", c.name, value, open, c.hidden, c.open)
		}
	}
}

func TestPartRoWaivedFences(t *testing.T) {
	const head, entry = "## Canonical-run waivers\n", "- **AC-1** waives the canonical run: docs\n"
	for _, c := range []struct {
		name, story string
		answer      PartRoAnswer
		say         string
		open        string // "" when the text names no fence
	}{
		{"below a fence that shows a fence line", "````\n```\n````\n" + head + entry, PartRoYes, "WAIVED: AC-1", ""},
		{"the heading below a fence nothing closes", "````\n```\n" + head + entry, PartRoNo, "no ## Canonical-run waivers section", "line 1 "},
		{"the entry below one", head + "````\n```\n" + entry, PartRoNo, "no '- **AC-1**", "line 2 "},
		{"a second heading below one", head + entry + "````\n```\n" + head, PartRoNo, "2 ## Canonical-run waivers headings", "line 3 "},
		{"a fence nothing closes that hides no waiver", "x\n" + entry + "```\nx\n", PartRoNo, "no ## Canonical-run waivers section", ""},
		{"another entry above one that hides none", head + "- x\n```\nx\n", PartRoNo, "no '- **AC-1**", ""},
		{"granted above a fence nothing closes", head + entry + "```\nx\n", PartRoYes, "WAIVED: AC-1", ""},
	} {
		got := partRoWaived(c.story, "AC-1", "s.md", "base")
		if got.Answer != c.answer || !strings.Contains(got.Text, c.say) || strings.Contains(got.Text, "never closed") != (c.open != "") || !strings.Contains(got.Text, c.open) {
			t.Errorf("%s: %+v", c.name, got)
		}
	}
}

func TestPartRoBaseTextFences(t *testing.T) {
	const label = "Full-collection run: `pytest`\n"
	for story, want := range map[string]string{
		"x\n" + label:                    "already carries",
		"````\n```\n" + label:            "opened at line 1 is never closed",
		"````\n```\n" + label + "```\n":  "opened at line 1 is never closed",
		"Full-collection run:\n```\na\n": "opened at line 2 is never closed",
		"```\n" + label + "```\n":        "",
		"```\nx\n":                       "",
	} {
		if refusal, ok := partRoBaseText(story, "base"); ok != (want == "") || !strings.Contains(refusal, want) {
			t.Errorf("%q: %q %v", story, refusal, ok)
		}
	}
}
