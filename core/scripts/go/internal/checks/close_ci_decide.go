package checks

import (
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/record"
)

const closeCIRule = "ci-gates"

// closeCIGate is a gate a retro declares, and where it is first declared.
type closeCIGate struct {
	Name string
	Path string
	Line int
}

var closeCIDecl = regexp.MustCompile("[Cc][Ii] [Gg][Aa][Tt][Ee] `([^`]+)`")

// closeCIDeclared is every gate a retro's text declares: the words "CI gate", in any case, one space, and
// the name in backticks, on one line. A name that carries an angle-bracket placeholder is the form's own
// example, and a name of spaces and tabs alone is none.
func closeCIDeclared(p, text string) []closeCIGate {
	var out []closeCIGate
	for n, line := range strings.Split(text, "\n") {
		for _, m := range closeCIDecl.FindAllStringSubmatch(line, -1) {
			name := m[1]
			if i := strings.IndexByte(name, '<'); i >= 0 && strings.IndexByte(name[i:], '>') >= 0 {
				continue
			}
			if base.TrimBlank(name) == "" {
				continue
			}
			out = append(out, closeCIGate{Name: name, Path: p, Line: n + 1})
		}
	}
	return out
}

// closeCIUnique is the first declaration of each gate, in the order of the names' bytes.
func closeCIUnique(gates []closeCIGate) []closeCIGate {
	seen := map[string]bool{}
	var out []closeCIGate
	for _, g := range gates {
		if !seen[g.Name] {
			seen[g.Name] = true
			out = append(out, g)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// closeCILines is a file's lines that are no whole-line comment: a "#" with nothing before it but
// spaces, tabs, vertical tabs, form feeds and carriage returns. A wider space before it is closeCICode's.
func closeCILines(text string) []string {
	var out []string
	for _, line := range strings.Split(text, "\n") {
		if !strings.HasPrefix(strings.TrimLeft(line, " \t\v\f\r"), "#") {
			out = append(out, line)
		}
	}
	return out
}

// closeCICode is a line without the comment at its end: from a "#" that follows a space and stands outside
// quotes. A quote opens where no letter or digit is before it, and only if the line closes it.
func closeCICode(line string) string {
	for i := 0; i < len(line); i++ {
		switch c := line[i]; c {
		case '\\':
			i++
		case '\'', '"':
			if i > 0 && line[i-1] != '_' && closeBmadWord(line[i-1]) {
				continue
			}
			if j := closeCIQuoteEnd(line, i); j > 0 {
				i = j
			}
		case '#':
			if r, _ := utf8.DecodeLastRuneInString(line[:i]); i > 0 && record.CloseTextIsSpace(r) {
				return line[:i]
			}
		}
	}
	return line
}

// closeCIQuoteEnd is where the quote opened at i closes, or 0.
func closeCIQuoteEnd(line string, i int) int {
	for j := i + 1; j < len(line); j++ {
		if line[j] == '\\' && line[i] == '"' {
			j++
		} else if line[j] == line[i] {
			return j
		}
	}
	return 0
}

var (
	closeCINameEnd   = regexp.MustCompile(`[\p{L}\p{N}_-]$`)
	closeCINameStart = regexp.MustCompile(`^[\p{L}\p{N}_-]`)
)

// closeCINamed reports whether some line's code names a gate: the name whole, never a part of a longer one.
func closeCINamed(lines []string, name string) bool {
	head, tail := closeCINameStart.MatchString(name), closeCINameEnd.MatchString(name)
	for _, line := range lines {
		code := closeCICode(line)
		for from := 0; ; {
			i := strings.Index(code[from:], name)
			if i < 0 {
				break
			}
			at := from + i
			if !(head && closeCINameEnd.MatchString(code[:at])) && !(tail && closeCINameStart.MatchString(code[at+len(name):])) {
				return true
			}
			from = at + 1
		}
	}
	return false
}

// closeCICount is how many times lit occurs in the lines, overlapping ones included.
func closeCICount(lines []string, lit string) int {
	n := 0
	for _, line := range lines {
		for {
			i := strings.Index(line, lit)
			if i < 0 {
				break
			}
			n++
			line = line[i+1:]
		}
	}
	return n
}

// closeCIAlias is one row of the alias table: a gate declared under one name, enforced under another.
type closeCIAlias struct {
	Gate, Enforcer, File, Anchor string
}

// closeCIAliases is the table's rows, `gate|enforcer|file|anchor`. A row counts only when its line is ended
// and all four parts are there; the anchor is the whole rest of the line, one closing "|" apart. unended is
// true for a last line that is not ended.
func closeCIAliases(text string) (rows []closeCIAlias, unended bool) {
	lines := strings.Split(text, "\n")
	unended = lines[len(lines)-1] != ""
	for _, line := range lines[:len(lines)-1] {
		f := strings.SplitN(line, "|", 4)
		if len(f) < 4 || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.Count(f[3], "|") == 1 {
			f[3] = strings.TrimSuffix(f[3], "|")
		}
		if f[0] != "" && f[1] != "" && f[2] != "" && f[3] != "" {
			rows = append(rows, closeCIAlias{Gate: f[0], Enforcer: f[1], File: f[2], Anchor: f[3]})
		}
	}
	return rows, unended
}

// closeCIHolds reports whether a row's two legs both hold in its enforcing file: the enforcer is named in
// the file's code, and the anchor occurs exactly once outside whole-line comments, in code.
func closeCIHolds(row closeCIAlias, text string) bool {
	lines := closeCILines(text)
	if !closeCINamed(lines, row.Enforcer) || closeCICount(lines, row.Anchor) != 1 {
		return false
	}
	for i := range lines {
		lines[i] = closeCICode(lines[i])
	}
	return closeCICount(lines, row.Anchor) == 1
}

// closeCIJudge is one finding per gate that neither the surface nor an alias row enforces. held is the text
// of each enforcing file that may be read, by the name its rows give it.
func closeCIJudge(gates []closeCIGate, surface []string, rows []closeCIAlias, held map[string]string, where string) []base.Finding {
	var lines []string
	for _, text := range surface {
		lines = append(lines, closeCILines(text)...)
	}
	var out []base.Finding
	for _, g := range gates {
		ok := closeCINamed(lines, g.Name)
		for _, r := range rows {
			if text, there := held[r.File]; !ok && there && r.Gate == g.Name {
				ok = closeCIHolds(r, text)
			}
		}
		if !ok {
			out = append(out, base.Finding{Rule: closeCIRule, Path: g.Path, Line: g.Line,
				Text: fmt.Sprintf("DORMANT: gate '%s' is declared in a retro, and no non-comment line in %s names it and no alias row holds on both legs", g.Name, where)})
		}
	}
	return out
}

// closeCIUnjudged is one finding per declared gate when there is no surface and no alias table.
func closeCIUnjudged(gates []closeCIGate, where string) []base.Finding {
	var out []base.Finding
	for _, g := range gates {
		out = append(out, base.Finding{Rule: closeCIRule, Path: g.Path, Line: g.Line,
			Text: fmt.Sprintf("gate '%s' is declared and nothing exists to judge it: no enforcement surface at %s and no alias table", g.Name, where)})
	}
	return out
}
