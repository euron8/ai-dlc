package checks

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/record"
)

// artifactBudgetSpace is one reading of white space at the ends of a cell. A cell is read both ways where the
// two readings can differ, and a row is reported when either reading reports it.
type artifactBudgetSpace struct {
	left, right func(string) string
	cut         func(string) string // a cell up to its first space, comma or semicolon
}

// artifactBudgetSpaceBytes reads the six ASCII space bytes and no other.
var artifactBudgetSpaceBytes = artifactBudgetSpace{
	left: base.TrimLeftSpaceC, right: base.TrimRightSpaceC,
	cut: func(s string) string {
		if i := strings.IndexAny(s, base.SpacesC+",;"); i >= 0 {
			return s[:i]
		}
		return s
	},
}

// artifactBudgetSpaceWide reads every character that is a space in either locale, and the two lone bytes that
// a UTF-8 locale also takes for one.
var artifactBudgetSpaceWide = artifactBudgetSpace{left: artifactBudgetWideLeft, right: artifactBudgetWideRight,
	cut: func(s string) string {
		for i := 0; i < len(s); {
			r, n := utf8.DecodeRuneInString(s[i:])
			if artifactBudgetIsWide(r, n, s[i]) || s[i] == ',' || s[i] == ';' {
				return s[:i]
			}
			i += n
		}
		return s
	},
}

func artifactBudgetIsWide(r rune, n int, first byte) bool {
	if r == utf8.RuneError && n == 1 {
		return first == 0x85 || first == 0xA0
	}
	return base.IsSpaceEither(r)
}

func artifactBudgetWideLeft(s string) string {
	for s != "" {
		r, n := utf8.DecodeRuneInString(s)
		if !artifactBudgetIsWide(r, n, s[0]) {
			break
		}
		s = s[n:]
	}
	return s
}

func artifactBudgetWideRight(s string) string {
	for s != "" {
		r, n := utf8.DecodeLastRuneInString(s)
		if !artifactBudgetIsWide(r, n, s[len(s)-1]) {
			break
		}
		s = s[:len(s)-n]
	}
	return s
}

// cells cuts a table row at its bars, one bar at either end left out. A row may have no bar in front; piped
// says whether it has.
func (sp artifactBudgetSpace) cells(line string) (cells []string, piped bool) {
	row := line
	if t := sp.left(line); strings.HasPrefix(t, "|") {
		piped, row = true, t[1:]
	}
	if t := sp.right(row); strings.HasSuffix(t, "|") {
		row = t[:len(t)-1]
	}
	if row == "" {
		return nil, piped
	}
	return strings.Split(row, "|"), piped
}

// text is a cell without its backticks and the space at its ends.
func (sp artifactBudgetSpace) text(cell string) string {
	return sp.right(sp.left(strings.ReplaceAll(cell, "`", "")))
}

// artifactBudgetHeads is the name of each heading line's section, by the line's index.
func artifactBudgetHeads(d record.SnapshotDoc) map[int]string {
	heads := map[int]string{}
	for _, s := range d.Sections {
		heads[s.Line] = base.TrimSpaceC(s.Name)
	}
	return heads
}

func artifactBudgetIsInflight(section string) bool {
	return strings.HasPrefix(section, record.SnapshotSectionInflight)
}

// artifactBudgetIsCore says whether a section is one of the seven, a decorated heading of one included.
func artifactBudgetIsCore(section string) bool {
	for _, name := range record.SnapshotSections() {
		if strings.HasPrefix(section, name) {
			return true
		}
	}
	return false
}

// artifactBudgetUnknown lists the section names that are neither one of the seven nor one the project declared.
func artifactBudgetUnknown(d record.SnapshotDoc, extra []string) []string {
	var out []string
	heads := artifactBudgetHeads(d)
	for i := range d.Lines {
		name, ok := heads[i]
		if !ok || name == "" || artifactBudgetIsCore(name) {
			continue
		}
		declared := false
		for _, e := range extra {
			declared = declared || strings.HasPrefix(name, e)
		}
		if !declared {
			out = append(out, name)
		}
	}
	return out
}

// artifactBudgetEntry is a dated activity entry that stands under another section than the activity log.
type artifactBudgetEntry struct {
	Line    int
	Section string
	Text    string
}

var (
	artifactBudgetBulletRE = regexp.MustCompile(`^([-*]|[0-9]+\.)[ \t]+`)
	artifactBudgetDatedRE  = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}`)
)

// artifactBudgetMisfiled lists the dated entries filed under one of the seven that is not the activity log. The
// bullet stands at the margin: an indented line continues the one above it, and a stamp in the middle of a line
// is a value, not an entry's time. A section the project declared is its own to fill.
func artifactBudgetMisfiled(d record.SnapshotDoc) []artifactBudgetEntry {
	var out []artifactBudgetEntry
	heads := artifactBudgetHeads(d)
	section, judged := "", false
	for i, l := range d.Lines {
		if name, ok := heads[i]; ok {
			section = name
			judged = artifactBudgetIsCore(name) && !strings.HasPrefix(name, record.SnapshotSectionActivity)
			continue
		}
		mark := artifactBudgetBulletRE.FindString(l)
		if !judged || mark == "" {
			continue
		}
		p := strings.TrimPrefix(l[len(mark):], "`")
		p = strings.TrimPrefix(strings.TrimPrefix(p, "**"), "`")
		if artifactBudgetDatedRE.MatchString(p) {
			out = append(out, artifactBudgetEntry{Line: i + 1, Section: section, Text: artifactBudgetCut(l, 60)})
		}
	}
	return out
}

// artifactBudgetCut is the first max bytes of s, never half a character.
func artifactBudgetCut(s string, max int) string {
	if len(s) <= max {
		return s
	}
	for max > 0 && !utf8.RuneStart(s[max]) {
		max--
	}
	return s[:max]
}

// artifactBudgetStruck lists the lines of the dispatch table's section that carry struck-through text.
func artifactBudgetStruck(d record.SnapshotDoc) []string {
	var out []string
	heads := artifactBudgetHeads(d)
	in := false
	for i, l := range d.Lines {
		if name, ok := heads[i]; ok {
			in = artifactBudgetIsInflight(name)
		} else if in && strings.Contains(l, "~~") {
			out = append(out, l)
		}
	}
	return out
}

var artifactBudgetRuleRE = regexp.MustCompile(`^:?-+:?$`)

// artifactBudgetBadStatus lists the In-Flight rows whose status opens with none of the three words. A table is
// judged only once a header row has declared `status` its last column; a row with no bar in front must have the
// header's width, or it is prose. A struck row is artifactBudgetStruck's.
func artifactBudgetBadStatus(d record.SnapshotDoc) []string {
	var out []string
	exact := func(s string) bool { return s == "status" }
	bytes := artifactBudgetBadStatusBy(d, artifactBudgetSpaceBytes, exact)
	wide := artifactBudgetBadStatusBy(d, artifactBudgetSpaceWide, exact)
	loose := artifactBudgetBadStatusBy(d, artifactBudgetSpaceWide, artifactBudgetLooseHead)
	for i, l := range d.Lines {
		if bytes[i] || wide[i] || loose[i] {
			out = append(out, l)
		}
	}
	return out
}

func artifactBudgetBadStatusBy(d record.SnapshotDoc, sp artifactBudgetSpace, head func(string) bool) map[int]bool {
	bad := map[int]bool{}
	heads := artifactBudgetHeads(d)
	in, width := false, 0 // width: of the header that declared the column; 0 while none has
	for i, l := range d.Lines {
		if name, ok := heads[i]; ok {
			in, width = artifactBudgetIsInflight(name), 0
			continue
		}
		if !in || !strings.Contains(l, "|") || strings.Contains(l, "~~") {
			continue
		}
		cells, piped := sp.cells(l)
		n := len(cells)
		if n < 2 {
			continue
		}
		s := sp.text(cells[n-1])
		if head(s) {
			width = n
			continue
		}
		if width == 0 || !piped && n != width || artifactBudgetRuleRE.MatchString(s) {
			continue
		}
		bad[i] = !record.SnapshotStatusOK(sp.cut(s))
	}
	return bad
}

// artifactBudgetLooseHead finds the status header also with characters outside ASCII in it: with none found, no row
// of the table would be judged. It is never the only reading, because it takes a row whose status is such a text
// for a header.
func artifactBudgetLooseHead(s string) bool { return base.TrimSpaceC(textDropWide(s)) == "status" }

// artifactBudgetMarker is a line that marks superseded text in place.
type artifactBudgetMarker struct {
	Line int
	How  string
}

var (
	artifactBudgetStrikeRE  = regexp.MustCompile(`~~[^~]*~~`)
	artifactBudgetBracketRE = regexp.MustCompile(`\*\*\[[^\]]*SUPERSEDED[^\]]*\]\*\*`)
	artifactBudgetStatusRE  = regexp.MustCompile(`(^|[^A-Za-z0-9/])SUPERSEDED([^A-Za-z0-9/]|$)`)
)

// artifactBudgetMarkers lists the lines that mark superseded text instead of moving it to the history. The
// upper-case word is the mark: lower-case prose is not one, nor is a word joined by a slash. The dispatch
// table's section is left out under its exact heading, because its struck rows are reported on their own.
func artifactBudgetMarkers(d record.SnapshotDoc, forbidStrike bool) []artifactBudgetMarker {
	var out []artifactBudgetMarker
	in := false
	for i, l := range d.Lines {
		if strings.HasPrefix(l, "## ") {
			if in = strings.HasPrefix(l, "## "+record.SnapshotSectionInflight); in {
				continue
			}
		}
		if in {
			continue
		}
		how := ""
		if forbidStrike && artifactBudgetStrikeRE.MatchString(l) {
			how = "strikethrough(~~...~~); "
		}
		if artifactBudgetBracketRE.MatchString(l) {
			how += "bracket-annotation(**[...SUPERSEDED...]**); "
		} else if artifactBudgetStatusRE.MatchString(l) {
			how += "bare-status-word(SUPERSEDED); "
		}
		if how != "" {
			out = append(out, artifactBudgetMarker{Line: i + 1, How: how})
		}
	}
	return out
}

// artifactBudgetSnapshot is everything the sweep found in one snapshot, its size apart.
type artifactBudgetSnapshot struct {
	Unknown   []string
	Misfiled  []artifactBudgetEntry
	Struck    []string
	BadStatus []string
	Markers   []artifactBudgetMarker
	Future    []string
	Unjudged  []string // one line per thing about the dispatch times that was not judged
	Unsettled []string // one line per in-flight row whose dispatch time is not known, for something damaged
	Skipped   []artifactBudgetSkipped
	Backdated []string
	Late      []string
}

// artifactBudgetReadSnapshot fills what the text alone decides; the dispatch times need the ledger. rel names
// the snapshot in the lines, now is the clock.
func artifactBudgetReadSnapshot(d record.SnapshotDoc, rel string, s artifactBudgetSettings, now int64) artifactBudgetSnapshot {
	return artifactBudgetSnapshot{
		Unknown:   artifactBudgetUnknown(d, s.Extra),
		Misfiled:  artifactBudgetMisfiled(d),
		Struck:    artifactBudgetStruck(d),
		BadStatus: artifactBudgetBadStatus(d),
		Markers:   artifactBudgetMarkers(d, s.ForbidStrike),
		Future:    artifactBudgetFuture(d, rel, now, nil),
	}
}

func artifactBudgetPlural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// artifactBudgetMisfiledBy counts the misfiled entries by section, in the order the sections come.
func artifactBudgetMisfiledBy(entries []artifactBudgetEntry) string {
	count := map[string]int{}
	var order, out []string
	for _, e := range entries {
		if count[e.Section] == 0 {
			order = append(order, e.Section)
		}
		count[e.Section]++
	}
	for _, s := range order {
		out = append(out, fmt.Sprintf("%s %d", s, count[s]))
	}
	return strings.Join(out, ", ")
}
