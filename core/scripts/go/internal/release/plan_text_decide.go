package release

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

// White space of a plan rule. planBlank is what a rule accepts as white space in text a plan must hold, the
// narrow reading; planWide is what it accepts in text a plan must not hold, the wide one.
const (
	planBlank = `[ \t\v\f\r]`
	planWide  = `[ \t\v\f\r\x{85}\x{A0}\x{1680}\x{180E}\x{2000}-\x{200B}\x{2028}\x{2029}\x{202F}\x{205F}\x{3000}\x{FEFF}]`
)

// planHeadLines is the window a fresh session reads first: the closed banner and the resume line count there.
const planHeadLines = 12

// planLines is a document's lines without their newlines. A last line with no newline counts.
func planLines(doc []byte) []string {
	if len(doc) == 0 {
		return nil
	}
	return strings.Split(strings.TrimSuffix(string(doc), "\n"), "\n")
}

// planFold lowers the letters A to Z and changes no other byte.
func planFold(s string) string {
	b := []byte(s)
	for i, c := range b {
		if 'A' <= c && c <= 'Z' {
			b[i] = c + 'a' - 'A'
		}
	}
	return string(b)
}

// planFoldWide is planFold with a wider reading of what a letter is. Only rules about text a plan must not
// hold read it.
func planFoldWide(s string) string {
	return strings.NewReplacer("\u212a", "k", "\u0130", "i").Replace(planFold(s))
}

// planBytes is planFold in the narrow reading of what one character is. Every rule about text a plan must
// hold, or that excuses it, reads this.
func planBytes(s string) string {
	b := []byte(planFold(s))
	for i, c := range b {
		if c >= 0x80 {
			b[i] = 1
		}
	}
	return string(b)
}

// planIsText says whether a document can be judged: UTF-8 with no NUL byte.
func planIsText(doc []byte) bool {
	return utf8.Valid(doc) && !strings.Contains(string(doc), "\x00")
}

func planHead(doc []byte) []string {
	lines := planLines(doc)
	if len(lines) > planHeadLines {
		lines = lines[:planHeadLines]
	}
	return lines
}

var planBanners = []string{"discharged", "spent", "do not execute", "superseded"}

func planHasBanner(line string) bool {
	line = planFold(line)
	for _, b := range planBanners {
		if strings.Contains(line, b) {
			return true
		}
	}
	return false
}

// PlanClosed says whether a plan's first 12 lines carry a closed banner: DISCHARGED, SPENT, DO NOT EXECUTE or
// SUPERSEDED, in ASCII letters of either case, inside a longer word too.
func PlanClosed(doc []byte) bool {
	for _, l := range planHead(doc) {
		if planHasBanner(l) {
			return true
		}
	}
	return false
}

// planResumes says whether the first 12 lines carry the line that resumes the plan, naming its own file: the
// name as written, not as the end of a longer name.
func planResumes(doc []byte, base string) bool {
	// A name with a character that means something in a pattern cannot be looked for safely.
	if base == "" || strings.ContainsAny(base, "\\[](){}*+?|^$\n") {
		return false
	}
	name := planFold(base)
	for _, l := range planHead(doc) {
		l = planFold(l)
		at := strings.Index(l, "read and follow")
		if at < 0 {
			continue
		}
		rest := l[at+len("read and follow"):]
		for from := 0; ; {
			i := strings.Index(rest[from:], name)
			if i < 0 {
				break
			}
			if i += from; i == 0 || !planNameByte(rest[i-1]) {
				return true
			}
			from = i + 1
		}
	}
	return false
}

func planWordByte(c byte) bool {
	return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9' || c == '_'
}

// planNameByte: a character of a file name in a cite, the slash not included.
func planNameByte(c byte) bool { return planWordByte(c) || c == '.' || c == '-' }

// planCite is one `path:line` token of a document.
type planCite struct {
	Path string
	Num  string
	At   int  // the line of the document it is on
	Root bool // a name with no slash: judged only when the root holds a file by that name
	// Counts: the cite may stand as a live plan's evidence. A cite into a dot-directory, one of a root file,
	// and one whose ends cannot be told are judged and never count.
	Counts bool
}

// planCites finds every cite of a document. Where a token can be read from more than one start, each reading
// is returned: a rule that refuses a cite refuses it under any of them.
func planCites(doc []byte) []planCite {
	var out []planCite
	seen := map[planCite]bool{}
	for n, s := range planLines(doc) {
		prevEnd := 0
		add := func(path, num string, root, counts bool) {
			c := planCite{Path: path, Num: num, At: n + 1, Root: root, Counts: counts}
			if path != "" && !seen[c] {
				seen[c] = true
				out = append(out, c)
			}
		}
		for i := 0; i < len(s); i++ {
			if s[i] != ':' {
				continue
			}
			j := i + 1
			for j < len(s) && '0' <= s[j] && s[j] <= '9' {
				j++
			}
			if j == i+1 || j < len(s) && planWordByte(s[j]) {
				continue
			}
			a := i
			for a > 0 && (planNameByte(s[a-1]) || s[a-1] == '/') {
				a--
			}
			if k := strings.LastIndex(s[a:i], "//"); k >= 0 {
				a += k + 2
			}
			if a == i || s[i-1] == '/' {
				continue
			}
			run, num := s[a:i], s[i+1:j]
			if !strings.Contains(run, "/") {
				add(run, num, true, false)
				continue
			}
			joined := a < prevEnd
			plain := (a == 0 || s[a-1] < 0x80) && (j == len(s) || s[j] < 0x80)
			word := planFromWord(run)
			if strings.Contains(word, "/") {
				add(word, num, false, plain && !joined && (a > 0 || word == run))
			}
			if run[0] != '/' && run != word && (a == 0 || planDotDir(run)) {
				add(run, num, false, false)
			}
			if joined {
				for _, t := range []string{s[prevEnd:i], planFromWord(s[prevEnd:i])} {
					if strings.Contains(t, "/") && t[0] != '/' {
						add(t, num, false, false)
					}
				}
			}
			prevEnd = j
		}
	}
	return out
}

// planFromWord drops what stands before the first letter, digit or underscore.
func planFromWord(s string) string {
	for i := 0; i < len(s); i++ {
		if planWordByte(s[i]) {
			return s[i:]
		}
	}
	return ""
}

// planDotDir: the path starts, after any "./", with a name that starts with a dot and is not "..".
func planDotDir(p string) bool {
	for strings.HasPrefix(p, "./") {
		p = p[2:]
	}
	return len(p) > 1 && p[0] == '.' && planWordByte(p[1])
}

// planWindow is one numbered action of the section that lists the next actions: its own line, and that line
// with everything that belongs to it on one line.
type planWindow struct {
	Head, Win string
	At        int
}

var (
	planHeadingRE = regexp.MustCompile(`^#+[ \t]`)
	planActionRE  = regexp.MustCompile(`^(\*\*)?[0-9]+[a-z]?\.[ \t]`)
	planItemRE    = regexp.MustCompile(`^([-*+]|[0-9]+[.)])[ \t]`)
	planSqueezeRE = regexp.MustCompile(`[ \t]+`)
)

const planActionsTitle = "next actions"

// planWindows returns the actions of every level 2 or 3 section whose heading says "next actions", to the next
// heading of the same or a higher level. An action ends at the next action or heading, and at a line in the
// first column that follows a blank line and is no list item. A fenced block belongs whole to its action.
// odd is the line of a heading that says the words in a form the rule does not read, 0 for none.
func planWindows(doc []byte) (wins []planWindow, odd int) {
	var fence, insec, inwin, pend bool
	var seclvl, at int
	var head, win string
	flush := func() {
		if inwin {
			rec := head + "\x1f" + planSqueezeRE.ReplaceAllString(win, " ")
			h, w, _ := strings.Cut(rec, "\x1f")
			wins = append(wins, planWindow{Head: h, Win: w, At: at})
		}
		inwin, pend, head, win = false, false, "", ""
	}
	for i, l := range planLines(doc) {
		switch {
		case strings.HasPrefix(strings.TrimLeft(l, " \t"), "```"):
			fence, pend = !fence, false
			if inwin {
				win += " " + l
			}
		case fence:
			if inwin {
				win += " " + l
			}
		case planHeadingRE.MatchString(l):
			lvl := strings.IndexAny(l, " \t")
			flush()
			if insec && lvl <= seclvl {
				insec = false
			}
			if !insec && lvl >= 2 && lvl <= 3 {
				if strings.Contains(planFold(l), planActionsTitle) {
					insec, seclvl = true, lvl
				} else if odd == 0 && strings.Contains(planFoldWide(l), planActionsTitle) {
					odd = i + 1
				}
			}
		case !insec:
		case planActionRE.MatchString(l):
			flush()
			inwin, head, win, at = true, l, l, i+1
		case !inwin:
		case strings.Trim(l, " \t") == "":
			pend = true
		case pend && l[0] != ' ' && l[0] != '\t' && !planItemRE.MatchString(l):
			flush()
		default:
			pend = false
			win += " " + l
		}
	}
	flush()
	return wins, odd
}

// planCeiling reads a byte ceiling: ASCII digits, and a size the program can count to.
func planCeiling(s string) (int64, bool) {
	if s == "" {
		return 0, false
	}
	var n int64
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' || n > (1<<62)/10 {
			return 0, false
		}
		n = n*10 + int64(s[i]-'0')
	}
	return n, true
}

// planCompareNumbers compares two runs of ASCII digits as numbers of any length.
func planCompareNumbers(a, b string) int {
	a, b = strings.TrimLeft(a, "0"), strings.TrimLeft(b, "0")
	if len(a) != len(b) {
		return len(a) - len(b)
	}
	return strings.Compare(a, b)
}
