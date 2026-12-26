package round

import (
	"reflect"
	"strings"
	"testing"
)

const mergeAdvTick = "```"

func mergeAdvDoc(lines ...string) []byte { return []byte(strings.Join(lines, "\n") + "\n") }

// Must-not 4 and 13: one reading of a finding for the merge, its checks and the later units.
func TestMergeAdvFindingsReadsABlockAndItsFindings(t *testing.T) {
	doc := mergeAdvDoc(
		"<!-- SKILL_INVOCATION_PROVENANCE v1",
		"skill: adversarial   # a comment",
		"findings_critical: 1",
		"skill: second",
		"not a key",
		"SKILL_INVOCATION_PROVENANCE_END -->",
		"## Findings",
		"### **F-1.** CRITICAL: a MAJOR thing",
		"stories: 1, 2",
		"quote: a b  ",
		"sections: 3",
		"### MINOR no id here",
		"stories: 4",
		"stories:\t5 , 6\t",
		"### a heading with no severity",
		"stories: 9",
		"## Other",
		"### MAJOR: M-2",
	)
	p := MergeAdvFindings(doc, "stories", "sections")
	if p.Starts != 1 || p.Ends != 1 {
		t.Fatalf("block lines: %d %d", p.Starts, p.Ends)
	}
	wantFields := []MergeAdvField{{"skill", "adversarial"}, {"findings_critical", "1"}}
	if !reflect.DeepEqual(p.Fields, wantFields) {
		t.Errorf("fields: %v", p.Fields)
	}
	want := []MergeAdvFinding{
		{Line: 8, Severity: "CRITICAL", ID: "F-1", CiteLines: 1, Cited: "1,2", Quotes: []string{"a b"}},
		{Line: 12, Severity: "MINOR", CiteLines: 2, Cited: "5,6"},
	}
	if !reflect.DeepEqual(p.Findings, want) {
		t.Errorf("findings: %+v", p.Findings)
	}
	if p.WrongAxis != 11 || p.NoSeverity != 15 || p.IDHeading != 0 || p.OpenFence != 0 {
		t.Errorf("wrong axis %d, no severity %d, id heading %d, open fence %d", p.WrongAxis, p.NoSeverity, p.IDHeading, p.OpenFence)
	}
	if v, ok := p.Field("skill"); !ok || v != "adversarial" {
		t.Errorf("Field: %q %v", v, ok)
	}
	if _, ok := p.Field("verdict"); ok {
		t.Error("Field found a key the block does not carry")
	}
}

func TestMergeAdvFindingsFences(t *testing.T) {
	for _, c := range []struct {
		label    string
		lines    []string
		findings int
		open     int
	}{
		{"a fenced heading is no finding", []string{"## Findings", mergeAdvTick + "text", "### CRITICAL C-1", mergeAdvTick, "### MAJOR M-1"}, 1, 0},
		{"a shorter run does not close", []string{"## Findings", mergeAdvTick + "`", "### CRITICAL C-1", mergeAdvTick, "### MAJOR M-1"}, 0, 2},
		{"the other character does not close", []string{"## Findings", "~~~", "### CRITICAL C-1", mergeAdvTick, "~~~~ ", "### MAJOR M-1"}, 1, 0},
		{"a closing line with text does not close", []string{"## Findings", mergeAdvTick, mergeAdvTick + " x", "### MAJOR M-1"}, 0, 2},
		{"backticks after the run open nothing", []string{"## Findings", mergeAdvTick + "a`b", "### MAJOR M-1"}, 1, 0},
		{"an indented fence", []string{"## Findings", " \t" + mergeAdvTick, "### MAJOR M-1", "\t" + mergeAdvTick + "\t", "### MAJOR M-2"}, 1, 0},
	} {
		p := MergeAdvFindings(mergeAdvDoc(c.lines...), "stories", "")
		if len(p.Findings) != c.findings || p.OpenFence != c.open {
			t.Errorf("%s: %d findings, open fence %d", c.label, len(p.Findings), p.OpenFence)
		}
	}
}

func TestMergeAdvFindingsShardMapAndIDHeading(t *testing.T) {
	doc := mergeAdvDoc(
		"## Shard: story 07",
		"## Shard: cross-section group 2 (1,3)",
		"## Shard: cross-part  ",
		"## Shard: cross-part x",
		"## Shard: part 0",
		"## AB-12: a heading",
		"## AB-13",
	)
	p := MergeAdvFindings(doc, "sections", "stories")
	want := []MergeAdvShardLine{{1, "7.md"}, {2, "cross-2.md"}, {3, "cross.md"}, {4, "?"}, {5, "0.md"}}
	if !reflect.DeepEqual(p.Shards, want) {
		t.Errorf("shard lines: %v", p.Shards)
	}
	if p.IDHeading != 6 {
		t.Errorf("id heading at %d", p.IDHeading)
	}
	if q := MergeAdvFindings(mergeAdvDoc("## AB-12x", "## Findings"), "sections", ""); q.IDHeading != 0 {
		t.Errorf("near miss read as an id heading at %d", q.IDHeading)
	}
}

func TestMergeAdvFindingsLineShapes(t *testing.T) {
	// No final newline, a carriage return kept in its line, a block marker inside a fence still counted.
	p := MergeAdvFindings([]byte("## Findings\n### N-1 NIT\r\nquote: x \t\r\n"+mergeAdvTick+"\nSKILL_INVOCATION_PROVENANCE v1\nverdict: MET"), "stories", "")
	if len(p.Findings) != 1 || p.Findings[0].ID != "N-1" || !reflect.DeepEqual(p.Findings[0].Quotes, []string{"x"}) {
		t.Errorf("findings: %+v", p.Findings)
	}
	if p.Starts != 1 || p.Ends != 0 || p.OpenFence != 4 {
		t.Errorf("starts %d ends %d open %d", p.Starts, p.Ends, p.OpenFence)
	}
	if v, _ := p.Field("verdict"); v != "MET" {
		t.Errorf("verdict %q", v)
	}
	if q := MergeAdvFindings(nil, "stories", ""); q.Starts != 0 || len(q.Findings) != 0 {
		t.Errorf("an empty file: %+v", q)
	}
}

func TestMergeFindingID(t *testing.T) {
	for _, c := range []struct{ heading, id string }{
		{"### CRITICAL: F-1 title", ""},
		{"### F-1. CRITICAL title", "F-1"},
		{"### **`[C-12]`** MAJOR", "C-12"},
		{"### Finding 3: MAJOR", "3"},
		{"###  finding\tA.b-9-. x", "A.b-9"},
		{"### MAJOR", ""},
		{"### -1 MAJOR", ""},
		{"## X1", "X1"},
		{"# X1", ""},
		{"###X1", ""},
		{"### _M_2_ rest", "M2"},
	} {
		id, ok := MergeFindingID(c.heading)
		if id != c.id || ok != (c.id != "") {
			t.Errorf("%q: %q %v, want %q", c.heading, id, ok, c.id)
		}
	}
}
