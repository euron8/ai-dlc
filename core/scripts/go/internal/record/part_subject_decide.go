package record

import (
	"bytes"
	"fmt"
	"strings"

	"ai-dlc/internal/base"
)

// PartSubjectWhole is the heading of a part that is a whole file.
const PartSubjectWhole = "(whole file)"

// PartSubjectRow is one part of the requirements subject's map, as it is printed:
// `<ordinal>\t<file>\t<first>\t<last>\t<stem> <heading>`.
type PartSubjectRow struct {
	Ordinal     string
	File        string // from the project root
	First, Last int
	Stem        string
	Heading     string
}

// Line is the row as printed, with no newline.
func (r PartSubjectRow) Line() string {
	return fmt.Sprintf("%s\t%s\t%d\t%d\t%s %s", r.Ordinal, r.File, r.First, r.Last, r.Stem, r.Heading)
}

// PartSubjectRowParse reads one printed row.
func PartSubjectRowParse(line string) (PartSubjectRow, bool) {
	f := strings.Split(line, "\t")
	if len(f) != 5 || !PartDigits(f[0]) {
		return PartSubjectRow{}, false
	}
	first, last, ok := PartRange(f[2], f[3])
	stem, heading, sp := strings.Cut(f[4], " ")
	return PartSubjectRow{f[0], f[1], first, last, stem, heading}, ok && sp
}

// PartSubjectFile is one file of the subject, its path from the project root.
type PartSubjectFile struct{ Stem, Path string }

// PartSubjectManifest is a sprint's requirements-subject file: the base every later map reads, and the files.
type PartSubjectManifest struct {
	Sprint, Trunk, Base string
	Files               []PartSubjectFile
}

// PartSubjectManifestEncode is the whole file, written once by the sprint's first map.
func PartSubjectManifestEncode(m PartSubjectManifest) []byte {
	var b bytes.Buffer
	fmt.Fprintf(&b, "# Requirements subject -- sprint %s\n\n", m.Sprint)
	b.WriteString("Written by partition-subject" + ".sh at the subject's first map. Every later sub-pass, the merge, the\n")
	b.WriteString("join and Check 24 arm K3 READ the base here; nothing re-derives it.\n\n")
	fmt.Fprintf(&b, "<!-- REQUIREMENTS_SUBJECT v1\nsprint: %s\ntrunk: %s\nbase: %s\n", m.Sprint, m.Trunk, m.Base)
	for _, f := range m.Files {
		fmt.Fprintf(&b, "file: %s %s\n", f.Stem, f.Path)
	}
	b.WriteString("REQUIREMENTS_SUBJECT_END -->\n")
	return b.Bytes()
}

// PartSubjectManifestParse reads the block. What the block does not say is empty.
func PartSubjectManifestParse(data []byte) (m PartSubjectManifest) {
	in := false
	for _, l := range partSectionLines(data) {
		switch {
		case strings.Contains(l, "REQUIREMENTS_SUBJECT v1"):
			in = true
			continue
		case strings.Contains(l, "REQUIREMENTS_SUBJECT_END"):
			in = false
		}
		if !in {
			continue
		}
		key, v, ok := strings.Cut(l, ": ")
		if !ok {
			continue
		}
		switch key {
		case "sprint":
			partSectionFirst(&m.Sprint, v)
		case "trunk":
			partSectionFirst(&m.Trunk, v)
		case "base":
			partSectionFirst(&m.Base, v)
		case "file":
			// The first blank, a space or a tab, ends the stem: the Go gives the shell program's answer.
			stem, path := base.TrimBlank(v), ""
			if i := strings.IndexAny(stem, base.Blanks); i >= 0 {
				stem, path = stem[:i], strings.TrimLeft(stem[i:], base.Blanks)
			}
			m.Files = append(m.Files, PartSubjectFile{stem, path})
		}
	}
	return m
}

// PartSubjectSHA is one subject file's hash as split.
type PartSubjectSHA struct{ Stem, SHA256 string }

// PartSubjectPart is one part of a subject split. Section is the section copy's path from the project root,
// "-" for a whole-file part, whose owner edits the file itself.
type PartSubjectPart struct {
	PartSubjectRow
	Section string
}

// PartSubjectSplit is a repair directory's .subject file.
type PartSubjectSplit struct {
	Sprint, Base string
	Manifest     string // the subject manifest, from the project root
	SHAs         []PartSubjectSHA
	Parts        []PartSubjectPart
}

// PartSubjectSplitEncode is the whole file.
func PartSubjectSplitEncode(s PartSubjectSplit) []byte {
	var b bytes.Buffer
	fmt.Fprintf(&b, "sprint\t%s\nbase\t%s\nmanifest\t%s\n", s.Sprint, s.Base, s.Manifest)
	for _, h := range s.SHAs {
		fmt.Fprintf(&b, "sha\t%s\t%s\n", h.Stem, h.SHA256)
	}
	for _, p := range s.Parts {
		fmt.Fprintf(&b, "part\t%s\t%s\t%s\t%d\t%d\t%s\t%s\n", p.Ordinal, p.Stem, p.File, p.First, p.Last, p.Section, p.Heading)
	}
	return b.Bytes()
}

// PartSubjectSplitParse reads the file. A sha or part row that is not one is an error.
func PartSubjectSplitParse(data []byte) (s PartSubjectSplit, err error) {
	for n, l := range partSectionLines(data) {
		f := strings.Split(l, "\t")
		bad := fmt.Errorf("line %d is not a %s row: %q", n+1, f[0], l)
		switch f[0] {
		case "sprint", "base", "manifest":
			if len(f) != 2 {
				return s, bad
			}
			partSectionFirst(map[string]*string{"sprint": &s.Sprint, "base": &s.Base, "manifest": &s.Manifest}[f[0]], f[1])
		case "sha":
			if len(f) != 3 {
				return s, bad
			}
			s.SHAs = append(s.SHAs, PartSubjectSHA{f[1], f[2]})
		case "part":
			if len(f) != 8 || !PartDigits(f[1]) {
				return s, bad
			}
			first, last, ok := PartRange(f[4], f[5])
			if !ok {
				return s, bad
			}
			s.Parts = append(s.Parts, PartSubjectPart{PartSubjectRow{f[1], f[3], first, last, f[2], f[7]}, f[6]})
		}
	}
	return s, nil
}
