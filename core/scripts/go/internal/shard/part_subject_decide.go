package shard

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

const (
	// PartPairSep is the separator between a stem and its hash in an expect list, as a bracket class: `=` or `@`.
	PartPairSep = "[=@]"

	partSubjManifestName = "requirements-subject.md"
	partSubjSpec         = "SPEC"
)

var (
	partSubjStems = []string{partSubjSpec, "prd"}
	// A series opened before the subject became two files records four, and keeps them to its end.
	partSubjOldStems = []string{"product-brief", partSubjSpec, "prd", "architecture-impact"}
)

// PartSubjectAsk is which subject to map, and how. Base "" asserts nothing; ReadOnly refuses to write a
// missing manifest; Manifest maps from that file alone.
type PartSubjectAsk struct {
	Sprint, Base string
	ReadOnly     bool
	Manifest     string
}

// PartSubjectMapped is a subject's map: Rows, or Serial when it is one part.
type PartSubjectMapped struct {
	Serial   string
	Rows     []record.PartSubjectRow
	Base     string // the commit it is mapped against, in full
	Root     string // the project root, with no link in it
	Manifest string // the subject manifest's path
	Files    []record.PartSubjectFile

	sprint string
	bytes  map[string][]byte      // each file as it was mapped, by stem
	bases  map[string]partDocBase // each mapped file as the base holds it, by path
	spots  map[string]partDocSpot // where each directory asked about stands, by its path
	gitDir map[string]string      // the git directory of Root's repository, by Root, once it was asked for
}

// Text is what the subject map verb prints.
func (m PartSubjectMapped) Text() string {
	if m.Serial != "" {
		return partDocSerialLine(m.Serial)
	}
	var b strings.Builder
	for _, r := range m.Rows {
		b.WriteString(r.Line() + "\n")
	}
	return b.String()
}

// partSubjSprint reads a sprint number, given with or without its s.
func partSubjSprint(s string) (string, bool) {
	if len(s) > 1 && s[0] == 's' && s[1] >= '0' && s[1] <= '9' {
		s = s[1:]
	}
	return s, record.PartDigits(s)
}

// partSubjHas says whether the files are these stems, in order.
func partSubjHas(files []record.PartSubjectFile, stems []string) bool {
	if len(files) != len(stems) {
		return false
	}
	for i, f := range files {
		if f.Stem != stems[i] {
			return false
		}
	}
	return true
}

func partSubjSame(a, b []record.PartSubjectFile) bool {
	return partSubjList(a) == partSubjList(b)
}

// partSubjList is the files as the refusal that compares two lists prints them.
func partSubjList(files []record.PartSubjectFile) string {
	var b strings.Builder
	for _, f := range files {
		b.WriteString(f.Stem + " " + f.Path + " ")
	}
	return b.String()
}

// partSubjWholeRow is the one part of a file that is not cut.
func partSubjWholeRow(f record.PartSubjectFile, data []byte) record.PartSubjectRow {
	return record.PartSubjectRow{File: f.Path, First: 1, Last: partDocCount(data), Stem: f.Stem, Heading: record.PartSubjectWhole}
}

// partSubjRowsOf is a changed file's rows, without ordinals. A spec, a file whose map is one part and a file
// none of whose lines is in scope are each one whole part.
func partSubjRowsOf(f record.PartSubjectFile, data []byte, m PartDocMap) (rows []record.PartSubjectRow) {
	if f.Stem == partSubjSpec || m.Serial != "" || len(m.Rows) == 0 {
		return []record.PartSubjectRow{partSubjWholeRow(f, data)}
	}
	for _, r := range m.Rows {
		rows = append(rows, record.PartSubjectRow{File: f.Path, First: r.First, Last: r.Last, Stem: f.Stem, Heading: r.Heading})
	}
	return rows
}

// partSubjNumber gives the rows their ordinals, or says that there is one part.
func partSubjNumber(rows []record.PartSubjectRow) (serial string) {
	if len(rows) == 1 {
		r := rows[0]
		return fmt.Sprintf("the subject maps to one part (%s %s, lines %d-%d)", r.Stem, base.ShownLine(r.Heading), r.First, r.Last)
	}
	for i := range rows {
		rows[i].Ordinal = partDocOrdinal(i+1, len(rows))
	}
	return ""
}

// partSubjWhole: the row is a whole file and has no section copy.
func partSubjWhole(r record.PartSubjectRow) bool { return r.Heading == record.PartSubjectWhole }

// partSubjExpect holds a list of `<stem>=<sha>` or `<stem>@<sha>` words to the files: every stem once, each
// with the hash its file has.
func partSubjExpect(list string, shas []record.PartSubjectSHA) *PartDocRefusal {
	var stems []string
	for _, s := range shas {
		stems = append(stems, s.Stem)
	}
	named := strings.Join(stems, " ")
	seps := strings.Trim(PartPairSep, "[]")
	count, want := map[string]int{}, map[string]string{}
	for _, tok := range strings.FieldsFunc(list, func(r rune) bool { return r == ' ' || r == '\t' || r == '\n' }) {
		at := strings.IndexAny(tok, seps)
		if at < 0 || at == 0 && strings.IndexAny(tok[1:], seps) < 0 {
			return partSubjCannot("--expect-sha token '%s' is not <stem>=<sha> or <stem>@<sha>", tok)
		}
		stem := tok[:at]
		if !strings.Contains(" "+named+" ", " "+stem+" ") {
			return partSubjCannot("--expect-sha names stem '%s', not one of: %s", stem, named)
		}
		count[stem]++
		want[stem] = tok[at+1:]
	}
	for _, s := range shas {
		if n := count[s.Stem]; n != 1 {
			return partSubjCannot("--expect-sha names stem %s %d time(s); it names every subject stem once", s.Stem, n)
		}
		if base.LowerASCII(want[s.Stem]) != s.SHA256 {
			return partSubjState("%s is not the reviewed bytes: sha256 %s, expected %s", s.Stem, s.SHA256, want[s.Stem])
		}
	}
	return nil
}

// partSubjReproduces: a file's split cut the ranges its map rows name.
func partSubjReproduces(stem string, rows []record.PartSubjectRow, parts []record.PartSectionRow) bool {
	i := 0
	for _, r := range rows {
		if r.Stem != stem {
			continue
		}
		if i >= len(parts) || parts[i].First != r.First || parts[i].Last != r.Last {
			return false
		}
		i++
	}
	return i == len(parts)
}

// partSubjRecord is the .subject file. dir is the repair directory from the project root; cut holds each cut
// file's own parts, by stem.
func partSubjRecord(m PartSubjectMapped, dir string, shas []record.PartSubjectSHA, cut map[string][]record.PartSectionRow) record.PartSubjectSplit {
	s := record.PartSubjectSplit{Sprint: m.sprint, Base: m.Base, Manifest: strings.TrimPrefix(m.Manifest, m.Root+"/"), SHAs: shas}
	for _, r := range m.Rows {
		p := record.PartSubjectPart{PartSubjectRow: r, Section: "-"}
		for _, c := range cut[r.Stem] {
			if c.First == r.First {
				p.Section = dir + "/" + r.Stem + "/sections/" + c.Ordinal + ".md"
				break
			}
		}
		s.Parts = append(s.Parts, p)
	}
	return s
}

// partSubjOf is the stems of the rows that are, or are not, whole files, each once, in order.
func partSubjOf(rows []record.PartSubjectRow, whole bool) (stems []string) {
	for _, r := range rows {
		if partSubjWhole(r) == whole && (len(stems) == 0 || stems[len(stems)-1] != r.Stem) {
			stems = append(stems, r.Stem)
		}
	}
	return stems
}
