package checks

import (
	"errors"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/record"
)

// heldSnapshot is what held state reads of a snapshot. No line inside a code fence is read by any rule.
type heldSnapshot struct {
	Items []heldItem // every line of Open Items that opens as a hold, in file order
	Cells []string   // the role and deliverable cells of every In-Flight row
	Any   []string   // the cells some reading of the table takes for those, of any barred line under its header
	Impl  bool       // the first step file line names the implementation step
	Owed  bool       // the account is owed: no single, plain step file name says the sprint is at another step
	Step  error      // the step cannot be told, which stops the account and not the gates' population
	Raw   []byte     // the file as the snapshot verb reads it, for the close commands
}

const heldImplStep = "implementation" + ".md"

var (
	heldStepRE = regexp.MustCompile(`^-[ \t]*` + "current_step" + "_file" + `:`)
	heldBareRE = regexp.MustCompile(`^[A-Za-z0-9_.-]+\.md$`)
	heldDashRE = regexp.MustCompile(`^-+$`)

	errHeldNoItems = errors.New("no '## " + record.SnapshotSectionOpenItems + "' section")
	errHeldFence   = errors.New("an unclosed code fence")
	errHeldSpace   = errors.New("a '## " + record.SnapshotSectionOpenItems + "' heading with a space that is not a blank, or a character outside ASCII")
	errHeldText    = errors.New("bytes that are not text (a NUL, or not UTF-8)")
	errHeldStep    = errors.New("a step file line that names " + heldImplStep + " beside a character outside ASCII")
)

// heldLines is the snapshot's lines, one carriage return at a line's end gone.
func heldLines(data []byte) ([]string, error) {
	if !utf8.Valid(data) || strings.IndexByte(string(data), 0) >= 0 {
		return nil, errHeldText
	}
	if len(data) == 0 {
		return nil, nil
	}
	lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	for i := range lines {
		lines[i] = strings.TrimSuffix(lines[i], "\r")
	}
	return lines, nil
}

func heldJoin(lines []string) []byte {
	if len(lines) == 0 {
		return nil
	}
	return []byte(strings.Join(lines, "\n") + "\n")
}

// heldRead reads the snapshot, given which of its lines are fenced and whether a fence is still open at its end.
func heldRead(lines []string, fenced []bool, open int) (heldSnapshot, error) {
	var s heldSnapshot
	if len(fenced) != len(lines) {
		return s, errors.New("a fence reading of another text")
	}
	if open != 0 {
		return s, errHeldFence
	}
	seen := make([]string, len(lines))
	for i, l := range lines {
		if !fenced[i] {
			seen[i] = l
		}
	}
	doc := record.SnapshotParse(heldJoin(seen))
	found := false
	for _, sec := range doc.Sections {
		name := base.TrimBlank(sec.Name)
		if name != record.SnapshotSectionOpenItems && strings.TrimFunc(name, base.IsSpaceEither) == record.SnapshotSectionOpenItems ||
			heldNearly(name, record.SnapshotSectionOpenItems) {
			return s, errHeldSpace
		}
		body := doc.Lines[sec.Line+1 : sec.End]
		switch name {
		case record.SnapshotSectionOpenItems:
			found = true
			for i, l := range body {
				if it, is := heldItemOf(l); is {
					it.Line = sec.Line + 1 + i
					s.Items = append(s.Items, it)
				}
			}
		case record.SnapshotSectionInflight:
			cells, some := heldCells(doc.Lines[sec.Line:sec.End])
			s.Cells, s.Any = append(s.Cells, cells...), append(s.Any, some...)
		default:
			if heldNearly(name, record.SnapshotSectionInflight) || strings.TrimFunc(name, base.IsSpaceEither) == record.SnapshotSectionInflight {
				_, some := heldCells(doc.Lines[sec.Line:sec.End])
				s.Any = append(s.Any, some...)
			}
		}
	}
	if !found {
		return s, errHeldNoItems
	}
	s.Impl, s.Owed, s.Step = heldPhase(doc)
	return s, nil
}

// heldNearly says whether a text, no blank at either end, is a word but for characters outside ASCII: some readers
// pass over them and take it for the word, and others do not. With a blank before such a character no reader does.
func heldNearly(s, word string) bool { return s != word && textDropWide(s) == word }

// heldPhase reads the step the sprint is at. The account is owed unless the first step file line at the margin
// holds a plain step file name other than the implementation step's, and the bullets of Pipeline Position name no
// other file.
func heldPhase(doc record.SnapshotDoc) (impl, owed bool, err error) {
	for _, l := range doc.Lines {
		at := heldStepRE.FindStringIndex(l)
		if at == nil {
			continue
		}
		v := base.TrimBlank(l[at[1]:])
		v = v[strings.LastIndexByte(v, '/')+1:]
		if v == heldImplStep {
			return true, true, nil
		}
		if heldNearly(v, heldImplStep) {
			return false, true, errHeldStep
		}
		r := record.SnapshotStepFile(doc)
		agree := !r.Ambiguous && (r.Bullets == 0 || r.Name == v)
		return false, !(agree && heldBareRE.MatchString(v)), nil
	}
	return false, true, nil
}

// heldCells is the role and the deliverable cell of every row of one table section, whatever the row's status.
// The first line with a bar that is no separator is the header, also when it is prose or names no column this
// reader knows; then they are the second and the third. No row is read when the table's own header, or the same
// header without its characters outside ASCII, puts the columns elsewhere: a row then accounts for no story.
//
// some is the cells at any of those places, of every barred line under the header, whether it reads as a row or
// not: what may say that a story is dispatched, where the plain cells do not.
func heldCells(section []string) (out, some []string) {
	first, header := -1, []string(nil)
	for i, l := range section {
		if !strings.Contains(l, "|") {
			continue
		}
		cells := strings.Split(strings.TrimPrefix(strings.TrimLeft(l, base.Blanks), "|"), "|")
		if !heldDashRE.MatchString(base.TrimBlank(cells[0])) {
			first, header = i, cells
			break
		}
	}
	if first < 0 {
		return nil, nil
	}
	places := func(cells []string, read func(string) string) [2]int {
		at := [2]int{1, 2}
		for i, c := range cells {
			switch base.LowerASCII(base.TrimBlank(read(c))) {
			case "role":
				at[0] = i
			case record.InflightDeliverableCell:
				at[1] = i
			}
		}
		return at
	}
	asWritten := func(s string) string { return s }
	at := places(header, asWritten)
	t := record.InflightParse(heldJoin(section))
	bare, own := places(header, textDropWide), at
	if t.HeaderLine > first {
		own = places(t.Header, asWritten)
	}
	for _, l := range section[first+1:] {
		if !strings.Contains(l, "|") {
			continue
		}
		cells := strings.Split(strings.TrimPrefix(strings.TrimLeft(l, base.Blanks), "|"), "|")
		for _, i := range []int{at[0], at[1], bare[0], bare[1], own[0], own[1]} {
			if i < len(cells) {
				some = append(some, cells[i])
			}
		}
	}
	if at != bare || at != own {
		return nil, some
	}
	for _, r := range t.Rows {
		if r.Line <= first || r.Separator || (len(r.Cells) > 0 && heldDashRE.MatchString(r.Cells[0])) {
			continue
		}
		for _, i := range at {
			if i < len(r.Cells) {
				out = append(out, r.Cells[i])
			}
		}
	}
	return out, some
}
