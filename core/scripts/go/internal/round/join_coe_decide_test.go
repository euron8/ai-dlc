package round

import (
	"reflect"
	"sort"
	"strings"
	"testing"
)

func TestJoinCoeKeys(t *testing.T) {
	const top = "## Findings\n"
	for _, c := range []struct {
		label, text, want string
	}{
		{"the two severities and no other", top + "### F-1 CRITICAL a\n### F-2 MAJOR b\n### F-3 MINOR c\n### F-4 critical d\n", "F-1 F-2"},
		{"the word anywhere in the heading", top + "### F-1 a (MAJORITY)\n### F-2 [x] -- CRITICAL\n", "F-1 F-2"},
		{"emphasis, brackets and the word finding", top + "### **[F-1]** MAJOR\n### Finding F-2 MAJOR\n### finding `F-3`. MAJOR\n", "F-1 F-2 F-3"},
		{"no digit is no id", top + "### MAJOR points\n### F-a CRITICAL\n", ""},
		{"an id once", top + "### F-1 MAJOR\n### F-1 CRITICAL again\n", "F-1"},
		{"above the section and below it", "### F-1 MAJOR\n" + top + "### F-2 MAJOR\n## Findings closed\n### F-3 MAJOR\n", "F-2"},
		{"the section's heading with blanks after it", "## Findings \t\n### F-1 MAJOR\n", "F-1"},
		{"another level", "# Findings\n### F-1 MAJOR\n" + top + "#### F-2 MAJOR\n## F-3 MAJOR\n", ""},
		{"a third-level heading with a tab", top + "###\tF-1 MAJOR\n", ""},
		{"inside a fence", top + "```\n### F-1 MAJOR\n```\n### F-2 MAJOR\n", "F-2"},
		{"a shorter run closes no fence", top + "~~~~\n~~~\n### F-1 MAJOR\n~~~~\n### F-2 MAJOR\n", "F-2"},
		{"a run of three inside a run of four", top + "````\n```\n### F-1 MAJOR\n````\n### F-2 MAJOR\n", "F-2"},
		{"a longer run closes", top + "```\n### F-1 MAJOR\n`````\n### F-2 MAJOR\n", "F-2"},
		{"backticks inside tildes", top + "~~~\n```\n### F-1 MAJOR\n~~~\n### F-2 MAJOR\n", "F-2"},
		{"a fence left open", top + "### F-1 MAJOR\n```\n### F-2 MAJOR\n", "F-1"},
		{"an info string with a backtick opens no fence", top + "``` a`b\n### F-1 MAJOR\n", "F-1"},
		{"text and a run of backticks on one line opens no fence", top + "```x```\n### F-1 MAJOR\n", "F-1"},
		{"a run with text after it closes no fence", top + "```\n### F-1 MAJOR\n``` x\n### F-2 MAJOR\n```\n### F-3 MAJOR\n", "F-3"},
		{"a run with a carriage return after it closes no fence", top + "```\n```\r\n### F-1 MAJOR\n", ""},
		{"an indented opener and an indented closer", top + " \t```go\n### F-1 MAJOR\n  ``` \t\n### F-2 MAJOR\n", "F-2"},
		{"tildes with an info string, backticks in it", top + "~~~ a`b ~~~\n### F-1 MAJOR\n~~~\n### F-2 MAJOR\n", "F-2"},
		{"a run of two opens no fence", top + "``\n~~\n### F-1 MAJOR\n", "F-1"},
		{"bytes of no character in an info string", top + "```\xff\n### F-1 MAJOR\n```\n### F-2 MAJOR\n", "F-2"},
		{"a line ends at a zero byte: a closer", top + "~~~\n~~~\x00x\n### F-1 MAJOR\n", "F-1"},
		{"the section opened inside a fence", "```\n" + top + "```\n### F-1 MAJOR\n", ""},
		{"the provenance block", top + "<!-- " + joinCoeProvenance + "\n### F-1 MAJOR\n```\n" + joinCoeProvenanceEnd + " -->\n### F-2 MAJOR\n", "F-2"},
		{"a block that opens and ends on one line hides nothing", top + "<!-- " + joinCoeProvenance + " " + joinCoeProvenanceEnd + " -->\n### F-1 MAJOR\n", "F-1"},
		{"nothing", "", ""},
	} {
		if got := strings.Join(joinCoeKeys([]byte(c.text)), " "); got != c.want {
			t.Errorf("%s: %q, want %q", c.label, got, c.want)
		}
	}
}

func TestJoinCoeLabel(t *testing.T) {
	for _, c := range []struct {
		line, rest string
		ok         bool
	}{
		{"source: a", " a", true},
		{"- source: a", " a", true},
		{" \t-- **source**: a", " a", true},
		{"`source`:", "", true},
		{"source:a:b", "a:b", true},
		{"Source: a", "", false},
		{"* source: a", "", false},
		{"source : a", "", false},
		{"sources: a", "", false},
		{"the source: a", "", false},
		{"source", "", false},
		{"", "", false},
	} {
		if rest, ok := joinCoeLabel(c.line, "source"); rest != c.rest || ok != c.ok {
			t.Errorf("%q: %q %v", c.line, rest, ok)
		}
	}
}

func TestJoinCoeTokens(t *testing.T) {
	for in, want := range map[string][]string{
		"": nil, " ,; ": nil, " a#1": {"a#1"}, "a#1,b#2;c#3 d#4\te#5\r": {"a#1", "b#2", "c#3", "d#4", "e#5"}, "`a#1`": {"`a#1`"}, "a/b.md#1.": {"a/b.md#1."},
	} {
		if got := joinCoeTokens(in); !reflect.DeepEqual(got, want) {
			t.Errorf("%q: %q", in, got)
		}
	}
}

func TestJoinCoeClosed(t *testing.T) {
	for _, c := range []struct {
		label string
		parts []string
		want  string
	}{
		{"repaired and escalated", []string{"### a\n- source: p.md#1\n- disposition: repaired\n### b\n- source: p.md#2\n- disposition: escalated\n"}, "p.md#1 p.md#2"},
		{"the other words", []string{"### a\n- source: p.md#1\n- disposition: skipped\n### b\n- source: p.md#2\n- disposition: repaired-later\n"}, ""},
		{"a word in capitals and marks, with a remark", []string{"- source: p.md#1\n- **disposition:** `Repaired` (x)\n"}, "p.md#1"},
		{"a label with a capital is no disposition", []string{"- source: p.md#1\n- Disposition: repaired\n"}, ""},
		{"the source below the disposition", []string{"### a\n- disposition: repaired\n- source: p.md#1\n"}, ""},
		{"a heading ends the entry", []string{"- source: p.md#1\n### b\n- disposition: repaired\n"}, ""},
		{"a heading of another level does not", []string{"- source: p.md#1\n#### b\n- disposition: repaired\n"}, "p.md#1"},
		{"a shard marker ends the entry", []string{"- source: p.md#1\n<!-- shard: 2.md -->\n- disposition: repaired\n"}, ""},
		{"a file ends the entry", []string{"- source: p.md#1\n", "- disposition: repaired\n"}, ""},
		{"a source is used once", []string{"- source: p.md#1\n- disposition: skipped\n- disposition: repaired\n"}, ""},
		{"the last source line counts", []string{"- source: p.md#1\n- source: p.md#2\n- disposition: repaired\n"}, "p.md#2"},
		{"a fence hides nothing: an example entry in one names its finding", []string{"```\n- source: p.md#1\n- disposition: repaired\n```\n"}, "p.md#1"},
		{"a line ends at a zero byte", []string{"- source: p.md#1 \x00 p.md#2\n- disposition: repaired\n"}, "p.md#1"},
		{"several, by their last names", []string{"- source: x/p.md#1, ./y/p.md#2;p.md#3\n- disposition: repaired\n"}, "p.md#1 p.md#2 p.md#3"},
	} {
		var parts []joinFile
		for _, p := range c.parts {
			parts = append(parts, joinFile{Name: "1.md", Data: []byte(p)})
		}
		var got []string
		for k := range joinCoeClosed(parts) {
			got = append(got, k)
		}
		sort.Strings(got)
		if s := strings.Join(got, " "); s != c.want {
			t.Errorf("%s: %q, want %q", c.label, s, c.want)
		}
	}
}

func TestJoinCoeOpen(t *testing.T) {
	pass := []byte("## Findings\n### F-1 MAJOR\n### F-2 CRITICAL\n### F-3 MINOR\n")
	one := []joinFile{{Name: "1.md", Data: []byte("- source: coe-adversarial-p2.md#F-1\n- disposition: repaired\n\n- source: coe-adversarial-p1.md#F-2\n- disposition: repaired\n")}}
	want := []string{"coe-adversarial-p2.md#F-2 is a CRITICAL/MAJOR finding of the serial pass 2 that no repaired or escalated entry names as its source: (the pass-2 join, arm P1J, fails it)"}
	if got := joinCoeOpen("2", pass, one); !reflect.DeepEqual(got, want) {
		t.Errorf("got %q", got)
	}
	// An id is compared whole.
	near := []joinFile{{Name: "1.md", Data: []byte("- source: coe-adversarial-p2.md#F-1. coe-adversarial-p2.md#F-22\n- disposition: repaired\n")}}
	if got := joinCoeOpen("2", pass, near); len(got) != 2 {
		t.Errorf("near ids: %q", got)
	}
}
