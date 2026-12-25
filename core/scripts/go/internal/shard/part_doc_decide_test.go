package shard

import (
	"fmt"
	"strings"
	"testing"

	"ai-dlc/internal/record"
)

// partDocMany is n lines of one text.
func partDocMany(n int, line string) string { return strings.Repeat(line+"\n", n) }

// partDocCut is where a map's parts begin and end, or its SERIAL reason.
func partDocCut(m PartDocMap) string {
	if m.Serial != "" {
		return m.Serial
	}
	var s []string
	for _, r := range m.Rows {
		s = append(s, fmt.Sprintf("%d-%d", r.First, r.Last))
	}
	return strings.Join(s, " ")
}

// What opens a part and what does not (must-not 2). Each document is three sections of equal weight whose
// middle one is the case.
func TestPartDocBoundaries(t *testing.T) {
	for _, c := range []struct {
		name, middle string
		parts        int
	}{
		{"nothing special", "text\n", 3},
		{"a heading", "text\n## Real\ntext\n", 4},
		{"a heading in a backtick fence", "```\n## in\n```\n", 3},
		{"in a tilde fence", "~~~\n## in\n~~~\n", 3},
		{"in an indented fence", " \t```sh\n## in\n```\n", 3},
		{"a shorter run does not close", "````\n```\n## in\n````\n", 3},
		{"the other character does not close", "```\n~~~\n## in\n```\n", 3},
		{"a longer run closes", "```\nx\n`````\n## Real\n", 4},
		{"a run with words after it closes", "```\nx\n``` end\n## Real\n", 4},
		{"two backticks open nothing", "``\n## Real\n", 4},
		{"in a comment", "<!--\n## in\n-->\n", 3},
		{"a comment of one line", "<!-- x -->\n## Real\n", 4},
		{"a comment does not close on its own opener", "<!-->\n## in\n-->\n", 3},
		{"a comment opened after text is not one", "x <!--\n## Real\n", 4},
		{"a fence opened in a comment is not one", "<!--\n```\n-->\n## Real\n", 4},
		{"a comment opened in a fence is not one", "```\n<!--\n```\n## Real\n", 4},
		{"an indented heading", " ## not one\n", 3},
		{"a heading with no blank", "##not one\n", 3},
	} {
		doc := "## A\n" + partDocMany(20, "aaaaaaaa") + "## B\n" + c.middle + partDocMany(20, "bbbbbbbb") + "## C\n" + partDocMany(20, "cccccccc")
		lines := partDocSplit([]byte(doc))
		n := 0
		for _, l := range partDocClassify(lines) {
			if l.section {
				n++
			}
		}
		m := partDocPartition([]byte(doc), nil)
		if n != c.parts || m.Serial != "" {
			t.Errorf("%s: %d sections, want %d (%s)", c.name, n, c.parts, partDocCut(m))
		}
		for _, r := range m.Rows {
			if !strings.HasPrefix(lines[r.First-1], "## ") || r.Heading != lines[r.First-1] {
				t.Errorf("%s: a part begins at %q with heading %q", c.name, lines[r.First-1], r.Heading)
			}
		}
	}
}

// Tables are cut between rows below a separator row, never between the header and it, and only when the
// section is over the cap.
func TestPartDocTables(t *testing.T) {
	doc := func(head string, rows int, eol string) string {
		return strings.ReplaceAll("## A\nx\n## T\n"+head+partDocMany(rows, "| cell | cell |"), "\n", eol)
	}
	for _, c := range []struct{ name, doc, first string }{
		{"with a separator", doc("| h | h |\n|:-|-:|\n", 12, "\n"), "1-5"},
		{"CRLF", doc("| h | h |\n|:-|-:|\n", 12, "\r\n"), "1-2"},
		{"no separator", doc("| h | h |\n", 12, "\n"), ""},
		{"a separator cell with a letter", doc("| h | h |\n|-|x|\n", 12, "\n"), ""},
		{"rows in a fence", doc("```\n| h | h |\n|-|-|\n", 12, "\n"), ""},
		{"the run is broken after the separator", doc("|-|-|\ntext\n", 12, "\n"), ""},
	} {
		m := partDocPartition([]byte(c.doc), nil)
		if c.first == "" {
			if !strings.HasSuffix(m.Serial, "no-boundary)") {
				t.Errorf("%s: %s", c.name, partDocCut(m))
			}
			continue
		}
		if m.Serial != "" || !strings.HasPrefix(partDocCut(m), c.first+" ") {
			t.Fatalf("%s: %s", c.name, partDocCut(m))
		}
		if len(m.Runs) != 1 || len(m.Runs[0]) < 2 {
			t.Errorf("%s: runs %v over %d parts", c.name, m.Runs, len(m.Rows))
		}
		for _, r := range m.Rows {
			if strings.ContainsAny(r.Heading, "\r\t") {
				t.Errorf("%s: heading %q", c.name, r.Heading)
			}
		}
	}
	// Under the cap the same table stays whole.
	small := "## A\n" + partDocMany(20, "some more text") + "## T\n| h |\n|-|\n" + partDocMany(5, "| c |") + "## B\n" + partDocMany(20, "some more text")
	if m := partDocPartition([]byte(small), nil); partDocCut(m) != "1-21 22-29 30-50" || len(m.Runs) != 0 {
		t.Errorf("a small table: %s %v", partDocCut(m), m.Runs)
	}
}

// Never more than eight parts, none over half, and one that could be cut is not called one part (must-not 3).
func TestPartDocSizes(t *testing.T) {
	bullets := partDocMany(300, "- a point with a good many words in it to take up the room it needs\n")
	for _, c := range []struct{ name, doc, want string }{
		{"no heading", "text\n", "no ## heading outside a fence"},
		{"empty", "", "no ## heading outside a fence"},
		{"one section", "## A\nx\n", "one part"},
		{"exactly half", "## A\nxx\n## B\nxx\n", "1-2 3-4"},
		{"a byte over half", "## A\nxx\n## B\nxxx\n", "largest part is 52% of the document (lines 3-4, 52%, no-boundary)"},
		{"one long line", "## A\nxx\n## B\n" + strings.Repeat("x", 90) + "\n", "largest part is 92% of the document (lines 3-4, 92%, single-line)"},
		{"cut at the minor headings", "## A\nxx\n## B\n### C\nxxx\n### D\nxxx\n", "1-2 3-3 4-5 6-7"},
		{"a long list in one section", "## A\n" + bullets, "one part"}, // never cut at blank lines,
	} {
		got := partDocCut(partDocPartition([]byte(c.doc), nil))
		if got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
	for n := 2; n <= 60; n++ {
		doc := ""
		for i := 0; i < n; i++ {
			doc += "## S\n" + partDocMany(i%4+3, "text")
		}
		m := partDocPartition([]byte(doc), nil)
		if len(m.Rows) > PartCap {
			t.Errorf("%d sections: %d parts", n, len(m.Rows))
		}
		partDocTiled(t, []byte(doc), m)
	}
	// The size rule needs two sections, more than one context read, over a third of the bytes, and neither a
	// table row nor a minor heading in the section.
	side := partDocMany(700, "a line of another section")
	for _, c := range []struct {
		name, list string
		cut        bool
	}{
		{"a long list", bullets, true},
		{"with a table row in it", "| x |\n" + bullets, false},
		{"with a minor heading in it", "### m\n" + bullets, false},
		{"with no blank line", strings.ReplaceAll(bullets, "\n\n", "\n"), false},
	} {
		doc := "## A\n" + side + "## L\n" + c.list + "## B\n" + side
		starts := 0
		for _, r := range partDocPartition([]byte(doc), nil).Rows {
			if r.Heading == "## L" {
				starts++
			}
		}
		if c.cut != (starts > 1) {
			t.Errorf("%s: %d parts begin in it", c.name, starts)
		}
	}
}

// partDocTiled checks that an unscoped map covers every line once.
func partDocTiled(t *testing.T, data []byte, m PartDocMap) {
	t.Helper()
	if m.Serial != "" {
		return
	}
	next, whole := 1, ""
	for _, r := range m.Rows {
		if r.First != next {
			t.Errorf("a part begins at %d, want %d", r.First, next)
		}
		next = r.Last + 1
		whole += string(partDocSlice(data, r.First, r.Last))
	}
	if whole != string(data) {
		t.Error("the parts do not make the document")
	}
}

// A scoped map covers every line in scope, bridges gaps rather than exceed eight parts, and answers one part
// only when the whole document is one (must-nots 4 and 5).
func TestPartDocScoped(t *testing.T) {
	sections := func(n int) string {
		s := ""
		for i := 1; i <= n; i++ {
			s += fmt.Sprintf("## S%d\n", i) + partDocMany(4, "text")
		}
		return s
	}
	covered := func(name string, doc string, scope partDocScope) PartDocMap {
		m := partDocPartition([]byte(doc), &scope)
		for _, k := range scope {
			in := false
			for _, r := range m.Rows {
				in = in || r.First <= k && k <= r.Last
			}
			if !in && m.Serial == "" {
				t.Errorf("%s: line %d is in no part of %s", name, k, partDocCut(m))
			}
		}
		if len(m.Rows) > PartCap {
			t.Errorf("%s: %d parts", name, len(m.Rows))
		}
		return m
	}
	ten := sections(10)
	for _, c := range []struct {
		name  string
		scope partDocScope
		want  string
	}{
		{"nothing", partDocScope{}, ""},
		{"one line of a partitionable file is one part", partDocScope{7}, "6-10"},
		{"two sections apart", partDocScope{7, 27}, "6-10 26-30"},
		{"two sections side by side", partDocScope{7, 12}, "6-10 11-15"},
		{"a heading", partDocScope{6}, "6-10"},
		{"line 1", partDocScope{1}, "1-5"},
	} {
		if got := partDocCut(covered(c.name, ten, c.scope)); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	var odd partDocScope
	for i := 0; i < 20; i += 2 { // ten changed sections of twenty, none beside another
		odd = append(odd, i*5+2)
	}
	if m := covered("ten apart", sections(20), odd); m.Serial != "" || len(m.Rows) < 2 {
		t.Errorf("ten apart: %s", partDocCut(m))
	}
	covered("eight apart", sections(20), odd[:8])
	if m := partDocPartition([]byte(sections(20)), partDocPtr(odd[:8])); len(m.Rows) != 8 || m.Rows[1].First != 11 || m.Rows[1].Last != 15 {
		t.Errorf("eight apart are not bridged: %s", partDocCut(m))
	}
	// One part whole and one part in scope: the whole document's reason.
	serial := "## A\nx\n## B\n" + partDocMany(30, "text")
	if m := covered("serial both ways", serial, partDocScope{9}); !strings.Contains(m.Serial, "of the document (lines 3-33") {
		t.Errorf("serial both ways: %s", partDocCut(m))
	}
	// The span cap: scattered changes in one long section do not make one part of all that stands between.
	long := "## A\nx\n## L\n" + partDocMany(1500, "a paragraph of some length, so that the section is long enough\n") + "## Z\nx\n"
	m := covered("scattered", long, partDocScope{104, 1404, 2804})
	for _, r := range m.Rows {
		if r.Last-r.First > 700 {
			t.Errorf("a part spans lines %d-%d", r.First, r.Last)
		}
	}
	if len(m.Rows) != 3 {
		t.Errorf("scattered: %s", partDocCut(m))
	}
}

func partDocPtr(s partDocScope) *partDocScope { return &s }

func TestPartDocHunks(t *testing.T) {
	diff := "diff --git a/- b/x\n--- a/-\n+++ b/x\n@@ -1 +0,0 @@\n-gone\n@@ -3,2 +2,3 @@ @@ -9 +99 @@\n-a\n+@@ x\n@@ -8 +9 @@\n@@ -12,2 +12,0 @@\n"
	if got := fmt.Sprint(partDocHunks([]byte(diff))); got != "[1 2 3 4 9 12]" {
		t.Error(got)
	}
	if got := partDocHunks([]byte("+@@ -1 +1 @@\nBinary files differ\n")); got == nil || len(got) != 0 {
		t.Errorf("no hunk: %v", got)
	}
}

// The manifest's rows tile the document, and an assembly of untouched copies is the document (must-not 6).
func TestPartDocTiles(t *testing.T) {
	data := []byte("1\n2\n3\n4\n5\n6")
	row := func(o string, a, z int) record.PartSectionRow {
		return record.PartSectionRow{Ordinal: o, First: a, Last: z, Heading: "## h"}
	}
	for _, c := range []struct {
		rows []record.PartSectionRow
		want string
	}{
		{[]record.PartSectionRow{row("1", 1, 3), row("2", 4, 6)}, "part 1-3 part 4-6 "},
		{[]record.PartSectionRow{row("1", 2, 2), row("2", 5, 5)}, "gap 1-1 part 2-2 gap 3-4 part 5-5 gap 6-6 "},
	} {
		man := record.PartSectionManifest{Document: "/d", SHA256: partDocSHA(data), Tiles: partDocTiles(data, c.rows)}
		got, copies := "", map[string][]byte{}
		for _, tile := range man.Tiles {
			kind := "part"
			if tile.Gap {
				kind = "gap"
			} else {
				copies[tile.Ordinal] = partDocSlice(data, tile.First, tile.Last)
			}
			got += fmt.Sprintf("%s %d-%d ", kind, tile.First, tile.Last)
		}
		if got != c.want || string(partDocCompose(man, copies, data)) != string(data) {
			t.Errorf("%q, want %q", got, c.want)
		}
		back, err := record.PartSectionManifestParse(record.PartSectionManifestEncode(man))
		if err != nil || fmt.Sprint(back) != fmt.Sprint(man) {
			t.Errorf("read back: %v %v", back, err)
		}
	}
}

// What an assembly does about each state of the document, the manifest and the copies (must-nots 7 and 8).
func TestPartDocAssembleDecisions(t *testing.T) {
	before := "## A\na\n## B\nb\ngap\n## C\nc\n"
	rows := []record.PartSectionRow{{Ordinal: "1", First: 1, Last: 2, Heading: "## A"}, {Ordinal: "2", First: 3, Last: 4, Heading: "## B"},
		{Ordinal: "3", First: 6, Last: 7, Heading: "## C"}}
	man := record.PartSectionManifest{Document: "/d", SHA256: partDocSHA([]byte(before)), Tiles: partDocTiles([]byte(before), rows)}
	type copies map[string]string
	as := copies{"1": "## A\na\n", "2": "## B\nb\n", "3": "## C\nc\n"}
	with := func(o, text string) copies {
		c := copies{}
		for k, v := range as {
			c[k] = v
		}
		if c[o] = text; text == "-" {
			delete(c, o)
		}
		return c
	}
	edited := "## A\na\n## B\nB!\ngap\n## C\nc\n"
	disk := func(doc string, c copies, extra ...string) partDocOnDisk {
		d := partDocOnDisk{document: []byte(doc), copies: map[string][]byte{}, before: []byte(before), hasBefore: true, names: extra}
		for k, v := range c {
			d.copies[k] = []byte(v)
			d.names = append(d.names, k+".md")
		}
		return d
	}
	assembled := man
	assembled.Assembled = partDocSHA([]byte(edited))
	twice := assembled // reassembled: edited again to edited2, copies recorded
	edited2 := strings.Replace(edited, "c\n", "C!\n", 1)
	c2 := with("2", "## B\nB!\n")
	c2["3"] = "## C\nC!\n"
	twice.ReassembledFrom, twice.Assembled = assembled.Assembled, partDocSHA([]byte(edited2))
	first := func(m record.PartSectionManifest, d partDocOnDisk) partDocAssembleStep {
		return partDocAssemble(m, "MF", "SEC", d)
	}
	again := func(m record.PartSectionManifest, d partDocOnDisk) partDocAssembleStep {
		return partDocReassemble(m, "MF", "SEC", d)
	}
	nl := with("3", "## C\nc")
	noBefore := disk(edited, c2)
	noBefore.hasBefore = false
	for _, c := range []struct {
		name  string
		step  partDocAssembleStep
		want  string // "write", "record", "done", or words of the refusal
		bytes string
	}{
		{"untouched copies", first(man, disk(before, as)), "write", before},
		{"an edited copy", first(man, disk(before, with("2", "## B\nB!\n"))), "write", edited},
		{"an emptied copy", first(man, disk(before, with("2", ""))), "write", "## A\na\ngap\n## C\nc\n"},
		{"the document moved in a part", first(man, disk(strings.Replace(before, "a\n", "z\n", 1), as)), "no longer the bytes it was split from", ""},
		{"it moved in a gap", first(man, disk(strings.Replace(before, "gap", "gip", 1), as)), "gap lines 5-5 of /d moved", ""},
		{"written and not recorded", first(man, disk(edited, with("2", "## B\nB!\n"))), "record", ""},
		{"a missing copy", first(man, disk(before, with("2", "-"))), "section 2 is missing", ""},
		{"a foreign file", first(man, disk(before, as, "2b.md")), "SEC/2b.md is not a section of MF", ""},
		{"a lost newline", first(man, disk(before, with("2", "## B\nb"))), "section 2 does not end in a newline", ""},
		{"a lost newline in the last", first(man, disk(before, nl)), "write", strings.TrimSuffix(before, "\n")},
		{"already assembled", first(assembled, disk(edited, nil)), "done", ""},
		{"assembled and moved since", first(assembled, disk(edited+"x\n", nil)), "already assembled", ""},

		{"reassemble before any assembly", again(man, disk(before, as)), "has no assembled row", ""},
		{"reassemble edits", again(assembled, disk(edited, c2)), "write", edited2},
		{"written and not recorded, again", again(assembled, disk(edited2, c2)), "record", ""},
		{"another write", again(assembled, disk(edited+"x\n", c2)), "no longer the bytes the first assembly wrote", ""},
		{"a kept copy is missing", again(assembled, disk(edited, with("1", "-"))), "kept section 1 is missing", ""},
		{"missing, and the document moved", again(assembled, disk(before, with("1", "-"))), "no longer the bytes the first assembly wrote", ""},
		{"no document as split", again(assembled, noBefore), "no SEC/.before", ""},
		{"a kept copy lost its newline", again(assembled, disk(edited, with("1", "## A"))), "section 1 does not end", ""},
		{"recorded", again(twice, disk(edited2, c2)), "done", ""},
		{"recorded, copies gone", again(twice, disk(edited2, nil)), "done", ""},
	} {
		got := "record"
		switch {
		case c.step.refuse != nil:
			got = c.step.refuse.Reason
		case c.step.done:
			got = "done"
		case c.step.write != nil:
			got = "write"
		}
		if !strings.Contains(got, c.want) || string(c.step.write) != c.bytes {
			t.Errorf("%s: %s %q, want %s", c.name, got, c.step.write, c.want)
		}
	}
	read := partDocHashes(man, disk(before, as).copies)
	drop, late := partDocLeft(man, read, disk(before, with("2", "edited\n")).copies)
	if fmt.Sprint(drop, late) != "[1 3] [2]" {
		t.Errorf("drop %v, keep %v", drop, late)
	}
}

func TestPartDocJoinRuns(t *testing.T) {
	m := PartDocMap{Rows: []record.PartSectionRow{{First: 1, Last: 4}, {First: 5, Last: 9}, {First: 20, Last: 22}}, Runs: [][]int{{1, 2}, {2, 3}}}
	rows := []record.PartSubjectRow{{Ordinal: "01", File: "s", First: 1, Last: 4}, {Ordinal: "02", File: "p", First: 1, Last: 4}, {Ordinal: "03", File: "p", First: 5, Last: 9}}
	if got := fmt.Sprint(partDocJoinRuns(m, "p", rows)); got != "[run:2,3]" { // the second run's part 3 is no row
		t.Error(got)
	}
	if got := partDocJoinRuns(m, "s", rows); len(got) != 0 {
		t.Error(got)
	}
}

func TestPartDocCheckRow(t *testing.T) {
	for _, c := range []struct {
		r  record.PartSubjectRow
		ok bool
	}{
		{record.PartSubjectRow{Ordinal: "01", First: 1, Last: 0}, true}, // an empty file
		{record.PartSubjectRow{Ordinal: "1x", First: 1, Last: 2}, false},
		{record.PartSubjectRow{Ordinal: "1", First: 0, Last: 2}, false},
		{record.PartSubjectRow{Ordinal: "1", First: 5, Last: 3}, false},
	} {
		if got := partDocCheckRow(c.r); (got == "") != c.ok {
			t.Errorf("%+v: %q", c.r, got)
		}
	}
}

// Every pair of parts is in some group, one group owns each pair, and no order of citing changes it
// (must-not 17).
func TestPartCross(t *testing.T) {
	for k := 2; k <= 40; k++ {
		groups := partCrossGroups(k)
		if want := map[int]int{2: 1, 3: 3}[k]; want == 0 && len(groups) != 6 || want != 0 && len(groups) != want {
			t.Errorf("K=%d: %d groups", k, len(groups))
		}
		for a := 1; a <= k; a++ {
			for b := a + 1; b <= k; b++ {
				lowest := 0
				for _, g := range groups {
					n := 0
					for _, o := range g.Ordinals {
						if o == a || o == b {
							n++
						}
					}
					if n == 2 && lowest == 0 {
						lowest = g.Number
					}
				}
				one, e1 := partCrossOwner(k, []int{a, b})
				two, e2 := partCrossOwner(k, []int{k, b, a, b})
				if lowest == 0 || e1 != nil || e2 != nil || one != lowest || two != one {
					t.Fatalf("K=%d %d,%d: owners %d and %d, lowest group with both %d", k, a, b, one, two, lowest)
				}
			}
		}
	}
	for _, c := range []struct {
		k, cited string
		ok       bool
	}{
		{"8", "1,2", true}, {"008", " 3 ,\t1", true}, {"1", "1,2", false}, {"", "1,2", false}, {"-3", "1,2", false},
		{"1000000", "1,2", false}, {"100000", "1,2", true}, {"8", "", false}, {"8", "1", false}, {"8", "3,3", false},
		{"8", "1,9", false}, {"8", "0,1", false}, {"8", "1,,2", false}, {"8", "1,2x", false},
	} {
		k, bad := partCrossK(c.k)
		if bad == nil {
			var cited []int
			if cited, bad = partCrossCited(c.cited, k); bad == nil {
				_, bad = partCrossOwner(k, cited)
			}
		}
		if (bad == nil) != c.ok || bad != nil && (bad.Exit != 2 || bad.Word != "USAGE") {
			t.Errorf("K %q cited %q: %v", c.k, c.cited, bad)
		}
	}
}
