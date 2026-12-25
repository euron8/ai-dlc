package shard

import (
	"bytes"
	"fmt"
	"strings"

	"ai-dlc/internal/record"
)

// PartDocAssembly is what an assembly or a reassembly did.
type PartDocAssembly struct {
	Word     string // ASSEMBLED, REASSEMBLED or UNCHANGED
	Document string
	SHA256   string // of the document now
	From     string // a reassembly's: the hash the first assembly left
}

// Line is the answer as printed, with no newline.
func (a PartDocAssembly) Line() string {
	s := a.Word + ": " + a.Document + " sha256=" + a.SHA256
	if a.From != "" {
		s += " from=" + a.From
	}
	return s
}

// partDocOnDisk is what an assembly found: the document, the section copies by ordinal, the names in the
// sections directory that are not dot files, and the document as it was split.
type partDocOnDisk struct {
	document  []byte
	copies    map[string][]byte
	names     []string
	before    []byte
	hasBefore bool
}

// partDocAssembleStep is what to do about a split: refuse; or write the document (nil: it already holds the
// bytes), then record it; or, when done, neither.
type partDocAssembleStep struct {
	refuse *PartDocRefusal
	done   bool   // nothing to write or record
	write  []byte // the document's new bytes
	now    string // the document's hash afterwards
}

// partDocManifestFault refuses a manifest with no part in it.
func partDocManifestFault(m record.PartSectionManifest, file string) *PartDocRefusal {
	if len(m.Parts()) == 0 {
		return partDocCannot("%s lists no part", file)
	}
	return nil
}

// partDocCompose is the document the copies make, each gap taken from the lines of gaps.
func partDocCompose(m record.PartSectionManifest, copies map[string][]byte, gaps []byte) []byte {
	var b bytes.Buffer
	for _, t := range m.Tiles {
		if t.Gap {
			b.Write(partDocSlice(gaps, t.First, t.Last))
		} else {
			b.Write(copies[t.Ordinal])
		}
	}
	return append([]byte{}, b.Bytes()...) // never nil: a document may become empty
}

// partDocGlue finds a section, not the last, that lost its final newline: the next one's heading would join
// its last line. An empty section is allowed.
func partDocGlue(m record.PartSectionManifest, copies map[string][]byte) *PartDocRefusal {
	parts := m.Parts()
	for _, p := range parts[:len(parts)-1] {
		if c := copies[p.Ordinal]; len(c) > 0 && c[len(c)-1] != '\n' {
			return partDocState("section %s does not end in a newline; it would glue onto the heading of the next section", p.Ordinal)
		}
	}
	return nil
}

// partDocMissing is the first section with no copy, "" for none.
func partDocMissing(m record.PartSectionManifest, copies map[string][]byte) string {
	for _, p := range m.Parts() {
		if _, ok := copies[p.Ordinal]; !ok {
			return p.Ordinal
		}
	}
	return ""
}

// partDocAssemble decides a first assembly. file and sections are the manifest's and the directory's paths,
// for the messages.
func partDocAssemble(m record.PartSectionManifest, file, sections string, d partDocOnDisk) (s partDocAssembleStep) {
	s.now = partDocSHA(d.document)
	if m.Assembled != "" {
		if s.now != m.Assembled {
			s.refuse = partDocState("%s was already assembled (sha256 %s) and has moved since (sha256 %s); its sections are gone", m.Document, m.Assembled, s.now)
		}
		s.done = true
		return s
	}
	missing := partDocMissing(m, d.copies)
	// A run that ended between the document and its record left the document holding what the copies make.
	if s.now != m.SHA256 && missing == "" && d.hasBefore && partDocSHA(d.before) == m.SHA256 && len(m.Parts()) > 0 &&
		partDocForeign(m, d.names) == "" && partDocGlue(m, d.copies) == nil &&
		bytes.Equal(partDocCompose(m, d.copies, d.before), d.document) {
		return s
	}
	for _, t := range m.Tiles {
		if t.Gap && partDocSHA(partDocSlice(d.document, t.First, t.Last)) != t.SHA256 {
			s.refuse = partDocState("gap lines %d-%d of %s moved since the split (sha256 %s); an out-of-scope range was written while the sections were out", t.First, t.Last, m.Document, t.SHA256)
			return s
		}
	}
	if s.now != m.SHA256 {
		s.refuse = partDocState("%s is no longer the bytes it was split from (sha256 %s, now %s); something wrote it in place while the sections were out", m.Document, m.SHA256, s.now)
		return s
	}
	if s.refuse = partDocManifestFault(m, file); s.refuse != nil {
		return s
	}
	if f := partDocForeign(m, d.names); f != "" {
		s.refuse = partDocState("%s/%s is not a section of %s", sections, f, file)
		return s
	}
	if missing != "" {
		s.refuse = partDocState("section %s is missing from %s", missing, sections)
		return s
	}
	if s.refuse = partDocGlue(m, d.copies); s.refuse != nil {
		return s
	}
	s.write = partDocCompose(m, d.copies, d.document)
	s.now = partDocSHA(s.write)
	return s
}

// partDocForeign is the first name in the sections directory that is no section, "" for none.
func partDocForeign(m record.PartSectionManifest, names []string) string {
	ours := map[string]bool{}
	for _, p := range m.Parts() {
		ours[p.Ordinal+".md"] = true
	}
	for _, n := range names {
		if !ours[n] {
			return n
		}
	}
	return ""
}

// partDocReassemble decides the assembly of copies that were kept and edited since the first one.
func partDocReassemble(m record.PartSectionManifest, file, sections string, d partDocOnDisk) (s partDocAssembleStep) {
	s.now = partDocSHA(d.document)
	if m.Assembled == "" {
		s.refuse = partDocState("%s has no assembled row; --reassemble follows an --assemble --keep", file)
		return s
	}
	if s.refuse = partDocManifestFault(m, file); s.refuse != nil {
		return s
	}
	if m.ReassembledFrom != "" && s.now == m.Assembled { // written and recorded: only copies can be left
		s.done = true
		return s
	}
	moved := partDocState("%s is no longer the bytes the first assembly wrote (sha256 %s); something wrote it while the lanes edited", m.Document, m.Assembled)
	if o := partDocMissing(m, d.copies); o != "" {
		if s.refuse = moved; s.now == m.Assembled {
			s.refuse = partDocState("kept section %s is missing from %s; --assemble was not run with --keep", o, sections)
		}
		return s
	}
	if !d.hasBefore {
		s.refuse = partDocCannot("no %s/.before to read the out-of-scope ranges from", sections)
		return s
	}
	if s.refuse = partDocGlue(m, d.copies); s.refuse != nil {
		return s
	}
	made := partDocCompose(m, d.copies, d.before)
	if s.now == m.Assembled {
		s.write, s.now = made, partDocSHA(made)
	} else if !bytes.Equal(made, d.document) { // equal: written, and not yet recorded
		s.refuse = moved
	}
	return s
}

// partDocHashes is the copies' hashes in map order.
func partDocHashes(m record.PartSectionManifest, copies map[string][]byte) (out []record.PartSectionCopy) {
	for _, p := range m.Parts() {
		if c, ok := copies[p.Ordinal]; ok {
			out = append(out, record.PartSectionCopy{Ordinal: p.Ordinal, SHA256: partDocSHA(c)})
		}
	}
	return out
}

// partDocLeft sorts the copies on disk: those still the bytes that were read for the document may go, any
// other holds a later edit and stays.
func partDocLeft(m record.PartSectionManifest, read []record.PartSectionCopy, copies map[string][]byte) (drop, late []string) {
	was := map[record.PartSectionCopy]bool{}
	for _, c := range read {
		was[c] = true
	}
	for _, c := range partDocHashes(m, copies) {
		if was[c] {
			drop = append(drop, c.Ordinal)
		} else {
			late = append(late, c.Ordinal)
		}
	}
	return drop, late
}

// partDocLate says which copies were kept and what to do with them.
func partDocLate(did, document, sha, sections string, late []string) *PartDocRefusal {
	return partDocState("%s is %s (sha256 %s), and these copies in %s were written after their bytes were read for it: %s. "+
		"They are kept, and their late edits may not be in %s. Move them out of %s and keep them, run the same command again, "+
		"then make their edits in %s after the lane join has written its record",
		document, did, sha, sections, strings.Join(late, ".md ")+".md", document, sections, document)
}

func partDocUnrecorded(document, file, sha string) *PartDocRefusal {
	return partDocCannot("%s was written but %s could not record it (sha256 %s)", document, file, sha)
}

func partDocNoManifest(file string, err error) *PartDocRefusal {
	return partDocCannot("%s cannot be read: %s", file, fmt.Sprint(err))
}
