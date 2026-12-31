package round

import (
	"strconv"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// The lane report's fault names the subject's stem and file: each is quoted when it would end the line.
func TestJoinWorklistShown(t *testing.T) {
	w, _ := basetest.World(t)
	dir := w.Root + "/r"
	joinRulingTestPut(t, w.Root+"/art/a.md", "x\n")
	for _, c := range []struct{ stem, file, want string }{
		{"st\u2028", "art/a.md", "UNASSESSABLE art/a.md: no pre-repair copy at " + strconv.Quote(dir+"/.before/st\u2028") + " (split before the copy was kept, or removed)"},
		{"st", "art/g\u2028.md", `UNASSESSABLE "art/g\u2028.md": the repaired file is gone`},
	} {
		joinRulingTestPut(t, dir+"/.subject", "part\t1\t"+c.stem+"\t"+c.file+"\t1\t1\t-\tH\n")
		res, err := JoinWorklist(w, dir, "", true)
		if got := joinLaneWorkOf(res, err).Fault; got != c.want {
			t.Errorf("%q %q:\n got %q\nwant %q", c.stem, c.file, got, c.want)
		}
	}
}

// joinGapOddSplit is a split under the sprint directory whose manifest names a document that ends a line, its section
// copy gone: the cite of the copy, a part that claims a gap fill there, and the tail of its GAPFILL: line.
func joinGapOddSplit(t *testing.T, s *joinTestScene) (part, want string) {
	t.Helper()
	doc := s.w.Root + "/art/p\u2028.md"
	joinPartTestPut(t, s.w, doc, joinGapTestDoc)
	const other = "split/sections/" // a files round takes no cite under shards/ or rounds/
	joinPartTestPut(t, s.w, s.slot+"/"+other+".manifest", string(record.PartSectionManifestEncode(record.PartSectionManifest{Document: doc, SHA256: "0",
		Tiles: []record.PartSectionTile{{PartSectionRow: record.PartSectionRow{Ordinal: "02", First: 7, Last: 15, Heading: "B"}}}})))
	cite := record.OutputName + "/planning-artifacts/s7/" + other + "2.md:2"
	s.wrote("a1", other+"2.md", joinTestFirstWrite(s.w))
	part = strings.Replace(joinCovTestPart([]string{cite, "tree/a.md"}), "- derivation:", "- claim now asserted: a gap fill\n- derivation:", 1)
	return part, " -- lands in " + strconv.Quote(doc) + ":8 (span of " + cite + ", lines may have moved) under 'B', which cites D-9"
}

// The part check and the record verb print the same GAPFILL: line as the join, the document quoted.
func TestJoinGapOddOtherVerbs(t *testing.T) {
	for label, run := range map[string]func(s *joinTestScene, part string) string{
		"a part": func(s *joinTestScene, part string) string {
			joinPartTestPut(t, s.w, s.dir+"/1.md", part)
			JoinPart(s.w, []string{s.dir + "/1.md"})
			return s.c.Stdout()
		},
		"a record": func(s *joinTestScene, part string) string {
			joinPartTestPut(t, s.w, s.slot+"/r.md", part)
			JoinRecordEscalations(s.w, []string{"--sprint", "7", s.slot + "/r.md"})
			return s.c.Stdout()
		},
	} {
		s := joinTestNew(t)
		part, want := joinGapOddSplit(t, s)
		if got := run(s, part); !strings.Contains(got, "GAPFILL: ") || !strings.Contains(got, want) || strings.Contains(got, "\u2028") {
			t.Errorf("%s:\n%q", label, got)
		}
	}
}

// A heading in a GAPFILL: line and the headings and texts of a REPLACED row are quoted when they would end the line.
func TestJoinDocumentTextShown(t *testing.T) {
	for heading, want := range map[string]string{
		"A\u2028b": ` -- lands in a.md under '"A\u2028b"', which cites D-1`,
		"A\x1bb":   ` -- lands in a.md under '"A\x1bb"', which cites D-1`,
		"A b":      " -- lands in a.md under 'A b', which cites D-1",
	} {
		if got := joinGapLands("a.md", heading, "D-1"); got != want {
			t.Errorf("%q:\n got %q\nwant %q", heading, got, want)
		}
	}
	lines := joinWlPrint(JoinWorklistResult{Replaced: []JoinWorklistReplaced{{File: "a.md", OldFirst: 1, OldLast: 1, NewFirst: 1, NewLast: 1,
		Entries: []JoinWorklistEntry{{"s\x1b.md", "F\u2028"}, {"s.md", "F\tb"}, {"s.md", "F-1"}},
		Texts:   []JoinWorklistText{{Text: "x\x1by"}, {Text: "x\ty"}, {Text: "x y"}}}}})
	want := []string{"REPLACED a.md:1-1 -> 1-1  entries: \"s\\x1b.md\"#\"F\\u2028\"; s.md#F\tb; s.md#F-1", `  text: "x\x1by"`, "  text: x\ty", "  text: x y"}
	if got := strings.Join(lines[:len(lines)-1], "\n"); got != strings.Join(want, "\n") {
		t.Errorf("\n got %q\nwant %q", got, strings.Join(want, "\n"))
	}
}
