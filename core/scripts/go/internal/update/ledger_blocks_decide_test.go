package update

import (
	"errors"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
)

const ledgerFront = "---\npush_candidate: true\n---\n"

// The digests are the ones a recorded refusal is matched against: a change to any of them stops recorded
// refusals from matching.
func TestLedgerBlockDigests(t *testing.T) {
	basetest.Beside(t)
	const one = "5f02ea4acd5a92ecc2f8c01bfd5de1b33a1476e2"
	for _, c := range []struct {
		name, doc string
		want      []LedgerBlock
		dropped   bool
	}{
		{"one block", ledgerFront + "## One\nbody\n", []LedgerBlock{{Index: 1, Digest: one, Heading: "## One"}}, false},
		{"carriage returns", "---\r\npush_candidate: true\r\n---\r\n## One\r\nbody\r\n", []LedgerBlock{{Index: 1, Digest: one, Heading: "## One"}}, false},
		{"text above the first heading", ledgerFront + "before\n## One\nbody\n", []LedgerBlock{{Index: 1, Digest: one, Heading: "## One"}}, true},
		{"an empty heading joins the next", ledgerFront + "## One\n\n### Two\nbody\n### Three\nmore\n", []LedgerBlock{
			{Index: 1, Digest: "1e32eb523fd4d19a56b1f1cb0a2a43940026b450", Heading: "## One"},
			{Index: 2, Digest: "3d8426d5b59c676facc1cd448d4c47b8d5ae37b5", Heading: "### Three"}}, false},
		{"no heading", ledgerFront + "just  text\n\tand more\n", []LedgerBlock{{Index: 1, Digest: "d4d568682ce78ab1aaea3eca9df02b24cc5efd76", Heading: "(whole body)"}}, false},
		{"level 4, and a no-break space after the marks", ledgerFront + "#### Four\nx\n##\u00a0Nbsp\ny\n", []LedgerBlock{{Index: 1, Digest: "2a580b111f9bed8ae150e0e8864a58f3a038a150", Heading: "(whole body)"}}, false},
		{"a carriage return inside a line", ledgerFront + "## One\na\rb\n", []LedgerBlock{{Index: 1, Digest: "058ca9fd9948d5e158570989074690d3613f76e8", Heading: "## One"}}, false},
		{"bytes that are not UTF-8", ledgerFront + "## One\na\xffb \u00a0c\n", []LedgerBlock{{Index: 1, Digest: "7a7432212949b877bc6baa9bef75f1f328ae9571", Heading: "## One"}}, false},
		{"no newline at the end", ledgerFront + "## One\tand   two  \nbody", []LedgerBlock{{Index: 1, Digest: "2d1f88e8178b6f7317baa7b0bb52cf33946e6a3d", Heading: "## One and two"}}, false},
		{"blank body", ledgerFront + " \t\n\n", nil, false},
	} {
		got, dropped, err := ledgerBlocks([]byte(c.doc))
		if err != nil || dropped != c.dropped || len(got) != len(c.want) {
			t.Errorf("%s: %v, dropped %v, %v; want %v, dropped %v", c.name, got, dropped, err, c.want, c.dropped)
			continue
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Errorf("%s: block %d is %v, want %v", c.name, i+1, got[i], c.want[i])
			}
		}
	}
}

func TestLedgerExtensionRead(t *testing.T) {
	basetest.Beside(t)
	for _, c := range []struct {
		name, doc string
		candidate bool
		note      string
		err       error
	}{
		{"candidate", ledgerFront + "## One\nbody\n", true, "", nil},
		{"blanks around the value", "--- \npush_candidate:\ttrue \n---\t\n## One\nbody\n", true, "", nil},
		{"false", "---\npush_candidate: false\n---\n## One\nbody\n", false, "", nil},
		{"another word", "---\npush_candidate: True\n---\n## One\nbody\n", false, "neither true nor false", nil},
		{"a no-break space after the word", "---\npush_candidate: true\u00a0\n---\n## One\nbody\n", false, "neither true nor false", nil},
		{"no such key", "---\nname: x\n---\npush_candidate: true\n", false, "", nil},
		{"no frontmatter", "push_candidate: true\n", false, "", nil},
		{"empty file", "", false, "", nil},
		{"empty body", ledgerFront, true, "empty body", nil},
		{"text above the first heading", ledgerFront + "before\n## One\nbody\n", true, "above its first heading", nil},
		{"open frontmatter, candidate", "---\npush_candidate: true\n## One\n", true, "", errLedgerFrontOpen},
		{"open frontmatter, no candidate", "---\nname: x\n## One\n", false, "", nil},
		{"mark, candidate", "\ufeff" + ledgerFront + "## One\nbody\n", false, "", errLedgerMark},
		{"mark, no candidate", "\ufeff---\nname: x\n---\n## One\n", false, "", nil},
		{"NUL, candidate", ledgerFront + "## One\na\x00b\n", true, "", errLedgerNUL},
		{"NUL, no candidate", "---\nname: x\n---\na\x00b\n", false, "", nil},
	} {
		got, err := ledgerExtensionRead([]byte(c.doc))
		if got.Candidate != c.candidate || !errors.Is(err, c.err) || (err == nil) != (c.err == nil) {
			t.Errorf("%s: candidate %v, %v; want %v, %v", c.name, got.Candidate, err, c.candidate, c.err)
		}
		if notes := strings.Join(got.Notes, "|"); (c.note == "") != (notes == "") || !strings.Contains(notes, c.note) {
			t.Errorf("%s: notes %q, want %q", c.name, notes, c.note)
		}
	}
}

func TestLedgerRefusals(t *testing.T) {
	basetest.Beside(t)
	a, b := strings.Repeat("a", 40), strings.Repeat("0", 40)
	for _, c := range []struct {
		name, doc string
		rows      int // -1: refused
	}{
		{"two rows, a remark and blank lines", "# x\n\n \t\n" + a + "\tid\tsome reason\n" + b + "\tid\tr\n", 2},
		{"empty", "", 0},
		{"no newline at the end", a + "\tid\tr", 1},
		{"not UTF-8 in the reason", a + "\tid\t\xff\n", 1},
		{"spaces for tabs", a + " id r\n", -1},
		{"a fourth field", a + "\tid\tr\tx\n", -1},
		{"no reason", a + "\tid\t \n", -1},
		{"no id", a + "\t\tr\n", -1},
		{"a space in the id", a + "\ti d\tr\n", -1},
		{"39 digits", a[1:] + "\tid\tr\n", -1},
		{"large letters", strings.ToUpper(a) + "\tid\tr\n", -1},
		{"a carriage return", a + "\tid\tr\r\n", -1},
		{"a NUL", a + "\tid\tr\x00\n", -1},
		{"a digest twice", a + "\tid\tr\n" + a + "\tid2\tr\n", -1},
		{"a remark behind a space", " # x\n", -1},
	} {
		got, err := ledgerRefusals([]byte(c.doc))
		if (err != nil) != (c.rows < 0) || err == nil && len(got) != c.rows {
			t.Errorf("%s: %d rows, %v; want %d", c.name, len(got), err, c.rows)
		}
	}
	blocks := ledgerJudgeBlocks("x.md", []LedgerBlock{{Index: 1, Digest: a}, {Index: 2, Digest: b}}, map[string]bool{a: true})
	if blocks[0].Status != LedgerPushRefused || blocks[1].Status != LedgerPushCandidate || blocks[1].Path != "x.md" {
		t.Errorf("judged as %v", blocks)
	}
}
