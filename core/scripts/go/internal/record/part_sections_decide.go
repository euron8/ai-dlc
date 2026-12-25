package record

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"
)

// PartSectionRow is one part of a document's map, as it is printed: `<ordinal>\t<first>\t<last>\t<heading>`.
type PartSectionRow struct {
	Ordinal     string // zero-padded to the width of the number of parts
	First, Last int    // line numbers from 1, both included
	Heading     string
}

// Line is the row as printed, with no newline.
func (r PartSectionRow) Line() string {
	return fmt.Sprintf("%s\t%d\t%d\t%s", r.Ordinal, r.First, r.Last, r.Heading)
}

// PartSectionTile is one row of a split's manifest: a part, or a gap (a range no part covers, kept with the
// hash of its lines).
type PartSectionTile struct {
	PartSectionRow
	Gap    bool
	SHA256 string // a gap's only
}

// PartSectionCopy is a section copy's hash as a reassembly read it.
type PartSectionCopy struct{ Ordinal, SHA256 string }

// PartSectionManifest is sections/.manifest: what a split cut, and what an assembly wrote back.
type PartSectionManifest struct {
	Document string // absolute, its directory with no link in it
	SHA256   string // of the document as split
	Tiles    []PartSectionTile
	// Copies and ReassembledFrom are a reassembly's; Assembled is the document's hash as last written back.
	Copies          []PartSectionCopy
	ReassembledFrom string
	Assembled       string
}

// Parts is the manifest's parts, without the gaps.
func (m PartSectionManifest) Parts() []PartSectionRow {
	var out []PartSectionRow
	for _, t := range m.Tiles {
		if !t.Gap {
			out = append(out, t.PartSectionRow)
		}
	}
	return out
}

// PartSectionManifestEncode is the file a split writes.
func PartSectionManifestEncode(m PartSectionManifest) []byte {
	var b bytes.Buffer
	fmt.Fprintf(&b, "document\t%s\nsha256\t%s\n", m.Document, m.SHA256)
	for _, t := range m.Tiles {
		if t.Gap {
			fmt.Fprintf(&b, "gap\t%d\t%d\t%s\n", t.First, t.Last, t.SHA256)
		} else {
			fmt.Fprintf(&b, "part\t%s\n", t.Line())
		}
	}
	return b.Bytes()
}

// PartSectionAssembledRow is the row an assembly appends.
func PartSectionAssembledRow(sha string) []byte { return []byte("assembled\t" + sha + "\n") }

// PartSectionManifestReassembled is the manifest a reassembly leaves: every other row as it was, then the
// copies as they were read, the assembly it replaced and the document it wrote.
func PartSectionManifestReassembled(old []byte, copies []PartSectionCopy, from, now string) []byte {
	var b bytes.Buffer
	for _, l := range partSectionLines(old) {
		key, _, tab := strings.Cut(l, "\t")
		if tab && (key == "assembled" || key == "reassembled_from" || key == "copy") {
			continue
		}
		b.WriteString(l + "\n")
	}
	for _, c := range copies {
		fmt.Fprintf(&b, "copy\t%s\t%s\n", c.Ordinal, c.SHA256)
	}
	fmt.Fprintf(&b, "reassembled_from\t%s\nassembled\t%s\n", from, now)
	return b.Bytes()
}

// PartSectionManifestParse reads the file. A part or a gap that is not one is an error; an unknown key is not.
func PartSectionManifestParse(data []byte) (m PartSectionManifest, err error) {
	for n, l := range partSectionLines(data) {
		f := strings.Split(l, "\t")
		bad := fmt.Errorf("line %d is not a %s row: %q", n+1, f[0], l)
		field := ""
		if len(f) > 1 {
			field = f[1]
		}
		switch f[0] {
		case "document":
			partSectionFirst(&m.Document, field)
		case "sha256":
			partSectionFirst(&m.SHA256, field)
		case "assembled":
			partSectionFirst(&m.Assembled, field)
		case "reassembled_from":
			m.ReassembledFrom = field
		case "copy":
			if len(f) != 3 {
				return m, bad
			}
			m.Copies = append(m.Copies, PartSectionCopy{f[1], f[2]})
		case "part":
			if len(f) != 5 || !PartDigits(f[1]) {
				return m, bad
			}
			first, last, ok := PartRange(f[2], f[3])
			if !ok {
				return m, bad
			}
			m.Tiles = append(m.Tiles, PartSectionTile{PartSectionRow: PartSectionRow{f[1], first, last, f[4]}})
		case "gap":
			if len(f) != 4 {
				return m, bad
			}
			first, last, ok := PartRange(f[1], f[2])
			if !ok {
				return m, bad
			}
			m.Tiles = append(m.Tiles, PartSectionTile{Gap: true, SHA256: f[3], PartSectionRow: PartSectionRow{First: first, Last: last}})
		}
	}
	return m, nil
}

func partSectionFirst(to *string, v string) {
	if *to == "" {
		*to = v
	}
}

func partSectionLines(data []byte) []string {
	s := strings.TrimSuffix(string(data), "\n")
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

// PartDigits: s is one or more decimal digits and nothing else.
func PartDigits(s string) bool { return s != "" && strings.Trim(s, "0123456789") == "" }

// PartRange reads a line range. A range may be empty (last one below first), never start below line 1.
func PartRange(a, z string) (first, last int, ok bool) {
	if !PartDigits(a) || !PartDigits(z) {
		return 0, 0, false
	}
	first, e1 := strconv.Atoi(a)
	last, e2 := strconv.Atoi(z)
	return first, last, e1 == nil && e2 == nil && first >= 1 && last >= first-1
}
