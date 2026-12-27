package state

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/base"
	"ai-dlc/internal/round"
)

// The output of every look-up: rows, at most lookMaxRows and about lookMaxBytes of them, what was left out,
// and a last line that counts them all.
const (
	lookMaxRows  = 59
	lookMaxBytes = 4096
	lookRowCut   = 200 // the longest a row that quotes a record is
	lookTextCut  = 170 // the longest a quoted line in a row is
)

// lookRow is one row. Open is true for a row that names something missing or not resolved.
type lookRow struct {
	Text string
	Open bool
}

type lookRows []lookRow

// lookLineEnds makes a value that holds a line end one line: a row is one line whatever a file is called.
var lookLineEnds = strings.NewReplacer("\n", " ")

// add is a row of an answer, whole.
func (r *lookRows) add(format string, a ...any) {
	*r = append(*r, lookRow{Text: lookLineEnds.Replace(fmt.Sprintf(format, a...))})
}

// quote is a row that quotes a record, cut to size.
func (r *lookRows) quote(format string, a ...any) {
	r.add("%s", lookCut(fmt.Sprintf(format, a...), lookRowCut))
}

// absent is the row of something that is not there.
func (r *lookRows) absent(format string, a ...any) { r.open("ABSENT ", format, a...) }

// unresolved is the row of something that is there and could not be read or decided.
func (r *lookRows) unresolved(format string, a ...any) { r.open("UNRESOLVED ", format, a...) }

func (r *lookRows) open(word, format string, a ...any) {
	*r = append(*r, lookRow{Text: word + lookLineEnds.Replace(fmt.Sprintf(format, a...)), Open: true})
}

// lookCut is the first n bytes of s, less a character that would be cut through.
func lookCut(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for at := n; at > n-utf8.UTFMax && at > 0; at-- {
		if utf8.RuneStart(s[at]) {
			if _, size := utf8.DecodeRuneInString(s[at:]); size > n-at || at == n {
				return s[:at]
			}
			break
		}
	}
	return s[:n]
}

// lookShown is what one call prints of its rows.
type lookShown struct {
	Rows []string
	Next int // the row, from 1, that the following call starts at; 0 when every row from the first asked was shown
	Left int // how many rows are not shown after the last one
}

// lookCap takes rows from the from-th on until either bound is met. The first is always taken, however long, so
// that the call that follows gets on.
func lookCap(rows lookRows, from int) (s lookShown) {
	size := 0
	for i := from - 1; i < len(rows); i++ {
		size += len(rows[i].Text) + 1
		if n := len(s.Rows); n > 0 && (n >= lookMaxRows || size > lookMaxBytes) {
			s.Next, s.Left = i+1, len(rows)-i
			return s
		}
		s.Rows = append(s.Rows, rows[i].Text)
	}
	return s
}

// lookLast is the last line: every row counted, shown or not.
func lookLast(rows lookRows) (line string, open int) {
	for _, r := range rows {
		if r.Open {
			open++
		}
	}
	return fmt.Sprintf("look: %d rows, %d unresolved", len(rows), open), open
}

// lookTruncated is the line under a cut answer. more is the command that prints the rest, "" when a narrower
// question is the only way on.
func lookTruncated(s lookShown, more string) string {
	if more == "" {
		return fmt.Sprintf("TRUNCATED %d more rows (narrow the query)", s.Left)
	}
	return fmt.Sprintf("TRUNCATED %d more rows (the rest: %s --from %d)", s.Left, more, s.Next)
}

// lookQuoted is a word as a shell reads it back, on one line: a word that a print would quote as a name is written
// with the shell's own escapes.
func lookQuoted(word string) string {
	if base.ShownName(word) != word {
		out := "$'"
		for i := 0; i < len(word); i++ {
			switch c := word[i]; {
			case c < ' ' || c > '~':
				out += fmt.Sprintf("\\%03o", c)
			case c == '\'' || c == '\\':
				out += "\\" + string(rune(c))
			default:
				out += string(rune(c))
			}
		}
		return out + "'"
	}
	safe := word != ""
	for i := 0; i < len(word) && safe; i++ {
		safe = base.IsAlnumC(word[i]) || strings.IndexByte("_./:=@%+,-", word[i]) >= 0
	}
	if safe {
		return word
	}
	return "'" + strings.ReplaceAll(word, "'", `'\''`) + "'"
}

// lookCommand is a command line for one of the program's verbs, to be pasted where the caller stands: outside
// the project root the program is named in full.
func lookCommand(root, cwd, verb string, words ...string) string {
	quoted := make([]string, len(words))
	for i, w := range words {
		quoted[i] = lookQuoted(w)
	}
	line := round.WaitCommand(verb, quoted...)
	if cwd == root {
		return line
	}
	program, _, _ := strings.Cut(line, " ")
	return lookQuoted(root+"/"+program) + line[len(program):]
}

// lookRel is a path from the root, or the path itself when it is not under it.
func lookRel(root, path string) string {
	if rel, ok := strings.CutPrefix(path, root+"/"); ok {
		return rel
	}
	return path
}

// lookTail is the last n of what matched.
func lookTail[T any](all []T, n int) []T {
	if len(all) > n {
		return all[len(all)-n:]
	}
	return all
}

// lookHit is one line of a file, numbered from 1.
type lookHit struct {
	Line int
	Text string
}

func (h lookHit) String() string { return strconv.Itoa(h.Line) + ":" + h.Text }

// lookHits is the lines of a file that match.
func lookHits(lines []string, match func(string) bool) (hits []lookHit) {
	for i, l := range lines {
		if match(l) {
			hits = append(hits, lookHit{i + 1, l})
		}
	}
	return hits
}

// lookOpens says whether a line opens with one of the words.
func lookOpens(words ...string) func(string) bool {
	return func(line string) bool {
		for _, w := range words {
			if strings.HasPrefix(line, w) {
				return true
			}
		}
		return false
	}
}
