package record

import (
	"bytes"
	"strings"
	"unicode/utf8"
)

// The spec-layer adoption declaration: one file a project's operator writes, naming the sprint from which
// the specification rules are in force.

// AdoptFileHeader is the line that says which shape the declaration has.
const AdoptFileHeader = "<!-- SPEC_ADOPTION v1 -->"

// adoptFileBlanks is what is dropped around a field's value.
const adoptFileBlanks = " \t\n\v\f\r"

// AdoptFile is a declaration that reads whole.
type AdoptFile struct {
	Floor     string // the sprint the rules are in force from: digits, as written
	Sha       string // the commit the declaration was made at
	Rationale string
}

// AdoptFileProblem is why a declaration that is there does not read.
type AdoptFileProblem struct {
	Kind  string // "text", "header", "floor" or "fields"
	Found string // the floor as found, for "floor"
	Sha   string // for "fields"
	Why   string // for "fields"
	Odd   bool   // the text holds a byte outside ASCII or a NUL byte: read otherwise, it might be whole
}

// adoptFileField is the value of the first line opening `<name>:`, without the blanks around it; "" when no
// line opens so.
func adoptFileField(text []byte, name string) string {
	for _, line := range bytes.Split(text, []byte{'\n'}) {
		if rest, ok := bytes.CutPrefix(line, []byte(name+":")); ok {
			return string(bytes.Trim(rest, adoptFileBlanks))
		}
	}
	return ""
}

// AdoptFileNumber says whether a text is a sprint number: one to eighteen digits and nothing else.
func AdoptFileNumber(s string) bool {
	if s == "" || len(s) > 18 {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// AdoptFileCompare orders two sprint numbers as numbers, a leading zero counting for nothing: -1, 0 or 1.
func AdoptFileCompare(a, b string) int {
	a, b = strings.TrimLeft(a, "0"), strings.TrimLeft(b, "0")
	switch {
	case len(a) != len(b):
		if len(a) < len(b) {
			return -1
		}
		return 1
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// adoptFileEmpty says whether a value holds nothing but blanks, those outside ASCII counted.
func adoptFileEmpty(v string) bool { return sprintStrip(v) == "" }

// AdoptFileParse reads a declaration's text. problem is nil for one that reads whole: it is UTF-8 with no NUL
// byte, the header line is somewhere in it, the floor is a sprint number, and the sha and the rationale are
// not empty.
func AdoptFileParse(text []byte) (f AdoptFile, problem *AdoptFileProblem) {
	if f, problem = adoptFileParse(text); problem != nil {
		problem.Odd = bytes.ContainsFunc(text, func(r rune) bool { return r == 0 || r >= utf8.RuneSelf })
	}
	return f, problem
}

func adoptFileParse(text []byte) (f AdoptFile, problem *AdoptFileProblem) {
	if !utf8.Valid(text) || bytes.IndexByte(text, 0) >= 0 {
		return f, &AdoptFileProblem{Kind: "text"}
	}
	if !bytes.Contains(text, []byte(AdoptFileHeader)) {
		return f, &AdoptFileProblem{Kind: "header"}
	}
	f.Floor = adoptFileField(text, "adopted_from_sprint")
	f.Sha = adoptFileField(text, "declared_at_sha")
	f.Rationale = adoptFileField(text, "rationale")
	if !AdoptFileNumber(f.Floor) {
		return f, &AdoptFileProblem{Kind: "floor", Found: f.Floor}
	}
	if adoptFileEmpty(f.Sha) || adoptFileEmpty(f.Rationale) {
		return f, &AdoptFileProblem{Kind: "fields", Sha: f.Sha, Why: f.Rationale}
	}
	return f, nil
}

// AdoptFileFormat is the declaration's text.
func AdoptFileFormat(f AdoptFile) []byte {
	return []byte(AdoptFileHeader + "\n" +
		"adopted_from_sprint: " + f.Floor + "\n" +
		"declared_at_sha: " + f.Sha + "\n" +
		"rationale: " + f.Rationale + "\n")
}
