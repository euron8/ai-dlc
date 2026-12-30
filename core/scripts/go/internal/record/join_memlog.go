package record

import (
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
)

// JoinMemlogName is the file name of a spec's memlog.
const JoinMemlogName = ".memlog.md"

// JoinMemlogPhrase is what a Render line carries when the spec was written whole from the memlog.
const JoinMemlogPhrase = "re-derived from memlog through"

// JoinMemlogKind is what a tagged line records.
type JoinMemlogKind string

const (
	JoinMemlogRender     JoinMemlogKind = "Render"     // `- (event) Render ...`
	JoinMemlogCorrection JoinMemlogKind = "Correction" // `- (event) Correction ...`
	JoinMemlogDecision   JoinMemlogKind = "decision"   // `- (decision) ...`
)

// JoinMemlogRow is one tagged line.
type JoinMemlogRow struct {
	Line    int // in the whole file, from 1
	Kind    JoinMemlogKind
	Through bool   // a Render line that carries JoinMemlogPhrase
	Names   int    // the line a Correction names (`Correction <pass>: line <n>`); 0 when it names none
	Text    string // the line as written, without its line end
}

// JoinMemlog is one memlog as read.
type JoinMemlog struct {
	Rows      []JoinMemlogRow // in file order; a line with any other tag gives none
	Front     []string        // the lines between the two `---` lines
	FrontEnd  int             // the line of the closing `---`; 0 when there is no closed frontmatter
	FrontOpen bool            // the first line opens a frontmatter that nothing closes
	Body      []string        // the lines after FrontEnd; every line when FrontEnd is 0
}

var (
	joinMemlogRenderRE   = regexp.MustCompile(`^[[:space:]]*[-*][[:space:]]*\(event([[:space:]][^)]*)?\)[[:space:]]+Render`)
	joinMemlogCorrectRE  = regexp.MustCompile(`^[[:space:]]*[-*][[:space:]]*\(event([[:space:]][^)]*)?\)[[:space:]]+Correction`)
	joinMemlogNamesRE    = regexp.MustCompile(`^[[:space:]]*[-*][[:space:]]*\(event([[:space:]][^)]*)?\)[[:space:]]+Correction[^:]*:[[:space:]]*line[[:space:]]+[0-9]+`)
	joinMemlogNumberRE   = regexp.MustCompile(`^[^:]*:[[:space:]]*line[[:space:]]+([0-9]+)`)
	joinMemlogDecisionRE = regexp.MustCompile(`^[[:space:]]*[-*][[:space:]]*\(decision([[:space:]][^)]*)?\)`)
)

// JoinMemlogParse reads a memlog's bytes. The word after the type inside a tag's parentheses is free, so
// `(decision by pm)` is a decision.
func JoinMemlogParse(data []byte) JoinMemlog {
	var m JoinMemlog
	var lines []string
	if len(data) > 0 {
		lines = strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	}
	if len(lines) > 0 && lines[0] == "---" {
		m.FrontOpen = true
		for i := 1; i < len(lines); i++ {
			if lines[i] == "---" {
				m.Front, m.FrontEnd, m.FrontOpen = lines[1:i], i+1, false
				break
			}
		}
	}
	m.Body = lines[m.FrontEnd:]
	for i, l := range lines {
		// A row is read up to its first zero byte; the body keeps every byte.
		if z := strings.IndexByte(l, 0); z >= 0 {
			l = l[:z]
		}
		r := JoinMemlogRow{Line: i + 1, Text: l}
		switch {
		case joinMemlogRenderRE.MatchString(l):
			r.Kind, r.Through = JoinMemlogRender, strings.Contains(l, JoinMemlogPhrase)
		case joinMemlogCorrectRE.MatchString(l):
			r.Kind, r.Names = JoinMemlogCorrection, joinMemlogNamed(l)
		case joinMemlogDecisionRE.MatchString(l):
			r.Kind = JoinMemlogDecision
		default:
			continue
		}
		m.Rows = append(m.Rows, r)
	}
	return m
}

// joinMemlogNamed is the line number a Correction names, read after the line's first colon; 0 for none.
func joinMemlogNamed(l string) int {
	if !joinMemlogNamesRE.MatchString(l) {
		return 0
	}
	f := joinMemlogNumberRE.FindStringSubmatch(l)
	if f == nil {
		return 0
	}
	n, err := strconv.Atoi(f[1])
	if err != nil {
		return 0
	}
	return n
}

// JoinMemlogOfSprint finds the memlogs under the sprint's specs directory, one level down, in directories
// whose name does not open with a dot. found is how many there are; path is given only when it is exactly
// one. The error means the specs directory, or a memlog in it, is there and could not be looked at.
func JoinMemlogOfSprint(w base.World, sprint int) (path string, found int, err error) {
	if sprint <= 0 {
		return "", 0, nil
	}
	dir := OutputPath(w, "specs/s"+strconv.Itoa(sprint))
	st, there, err := JoinStat(w, dir)
	if err != nil || !there || !st.IsDir {
		return "", 0, err
	}
	names, err := w.FS.ReadDir(dir)
	if err != nil {
		return "", 0, err
	}
	for _, n := range names {
		if strings.HasPrefix(n, ".") {
			continue
		}
		p := dir + "/" + n + "/" + JoinMemlogName
		st, there, err := JoinStat(w, p)
		if err != nil {
			return "", 0, err
		}
		if there && st.IsRegular {
			path = p
			found++
		}
	}
	if found != 1 {
		path = ""
	}
	return path, found, nil
}
