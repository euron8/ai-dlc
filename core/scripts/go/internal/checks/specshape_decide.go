package checks

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
)

// The decisions of `check spec-shape`: the shape of one specification file. SpecShapeBlockSentence says
// where a capability block opens and ends. A field is a 2-space list item opening with a bold label; a
// success bullet is the field's inline value or a list item indented exactly 4 spaces under it; deeper
// items and lines with no list marker join the item above; a 2-space item with no bold label ends the
// field. A fenced line is never structure.
//
//	S1  each block has a non-empty intent and at least one success bullet
//	S2  each success bullet, without its backticks and a leading bold label, opens with THE, WHILE, WHEN,
//	    WHERE or IF as a word and holds SHALL as a word after it
//	S3  `## Non-goals` holds at least one bullet
//	S4  no capability id is defined twice
//	S5  a warning only: no sentence of 8 or more words stands twice
//
// A blank is one of the characters anchorIsBlank lists; a word ends at the characters anchorEdge names.

// Verb names after the program.
const (
	SpecShapeFileVerb   = "check spec-shape file"
	SpecShapeSprintVerb = "check spec-shape sprint"
)

// SpecShapeReport is what a file's reading gives. Refusal is set when the file has no shape to read; then
// nothing else is.
type SpecShapeReport struct {
	Refusal  string
	Findings []string
	Warns    []string
	Blocks   int
	Bullets  int
}

var (
	specShapeH2RE       = regexp.MustCompile(`^#{1,2}[` + anchorBlank + `]`)
	specShapeCapHeadRE  = regexp.MustCompile(`^##[` + anchorBlank + `]+Capabilities[` + anchorBlank + `]*$`)
	specShapeNonGoalsRE = regexp.MustCompile(`^##[` + anchorBlank + `]+non-goals[` + anchorBlank + `]*$`)
	specShapeCapOpenRE  = regexp.MustCompile(`^- \*\*(CAP-[0-9]+[a-z]*)\*\*`)
	specShapeFieldRE    = regexp.MustCompile(`^  [-*+] \*\*([^*]+)\*\*(.*)$`)
	specShapeItemRE     = regexp.MustCompile(`^( *)(?:[-*+]|[0-9]+[.)])[` + anchorBlank + `]+(.*)$`)
	specShapeLabelRE    = regexp.MustCompile(`^\*\*(?:[^*]+:\*\*|[^*]+\*\*:)[` + anchorBlank + `]*`)
	specShapeSuccessRE  = regexp.MustCompile(`^success[` + anchorBlank + `]*\(.*\)$`)
)

func specShapeStrip(s string) string { return strings.TrimFunc(s, anchorIsBlank) }

// specShapeLines splits a text at its line ends: a line feed, a carriage return, or the two together.
func specShapeLines(text string) []string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	return strings.Split(text, "\n")
}

// specShapeFences marks each line of a code fence: its opener, body and closer. A fence opens at a line
// whose text, without the blanks around it, starts with 3 or more backticks or tildes, and closes at a line
// holding nothing but a run of the same character at least as long. open is the line number of a fence
// never closed, else 0.
func specShapeFences(lines []string) (fenced []bool, open int) {
	fenced = make([]bool, len(lines))
	var ch byte
	run := 0
	for i, l := range lines {
		st := specShapeStrip(l)
		if ch == 0 {
			if st == "" || st[0] != '`' && st[0] != '~' {
				continue
			}
			n := 0
			for n < len(st) && st[n] == st[0] {
				n++
			}
			if n >= 3 {
				ch, run, open = st[0], n, i+1
				fenced[i] = true
			}
			continue
		}
		fenced[i] = true
		if len(st) >= run && st == strings.Repeat(string(ch), len(st)) {
			ch = 0
		}
	}
	if ch == 0 {
		open = 0
	}
	return fenced, open
}

// specShapeBefore says whether a word may begin after the text s: the tri-state anchorEdge gives for a
// word's end, read at the character before.
func specShapeBefore(s string) int {
	if s == "" {
		return anchorYes
	}
	c := s[len(s)-1]
	if c < 0x80 {
		if anchorWordASCII(c) {
			return anchorNo
		}
		return anchorYes
	}
	if r, _ := utf8.DecodeLastRuneInString(s); anchorIsBlank(r) || anchorIsMark(r) {
		return anchorYes
	}
	return anchorDoubt
}

// specShapeOpeners are the words a success bullet may open with. No one is the start of another's whole.
func specShapeOpeners() []string { return []string{"THE", "WHILE", "WHEN", "WHERE", "IF"} }

// SpecShapeBulletHolds says whether a success bullet's text opens with one of the opening words as a word
// and holds SHALL as a word after it: anchorYes, anchorNo, or anchorDoubt when a character outside ASCII
// that is no listed blank and no listed mark stands directly beside the word that would decide.
func SpecShapeBulletHolds(t string) int {
	rest, opened := "", anchorNo
	for _, word := range specShapeOpeners() {
		if after, ok := strings.CutPrefix(t, word); ok {
			if e := anchorEdge(after); e != anchorNo {
				rest, opened = after, e
				break
			}
		}
	}
	const shall = "SHALL"
	held := anchorNo
	for from := 0; ; {
		i := strings.Index(rest[from:], shall)
		if i < 0 {
			break
		}
		at := from + i
		before, after := specShapeBefore(rest[:at]), anchorEdge(rest[at+len(shall):])
		switch {
		case before == anchorYes && after == anchorYes:
			held = anchorYes
		case before != anchorNo && after != anchorNo && held == anchorNo:
			held = anchorDoubt
		}
		from = at + 1
	}
	if held == anchorYes && opened == anchorDoubt {
		return anchorDoubt
	}
	return held
}

// specShapeSentences splits a text after each full stop, exclamation mark or question mark that blanks
// follow.
func specShapeSentences(text string) []string {
	var out []string
	start, prev := 0, rune(0)
	for i := 0; i < len(text); {
		r, n := utf8.DecodeRuneInString(text[i:])
		if anchorIsBlank(r) && (prev == '.' || prev == '!' || prev == '?') {
			out = append(out, text[start:i])
			for i < len(text) {
				r, n = utf8.DecodeRuneInString(text[i:])
				if !anchorIsBlank(r) {
					break
				}
				i += n
			}
			start, prev = i, 0
			continue
		}
		prev = r
		i += n
	}
	return append(out, text[start:])
}

// specShapeWords splits a text at its runs of blanks; no word is empty.
func specShapeWords(s string) []string {
	return strings.FieldsFunc(s, anchorIsBlank)
}

type specShapeBullet struct {
	line int
	text string
}

type specShapeBlock struct {
	id      string
	line    int
	intent  string
	success []*specShapeBullet
}

// SpecShapeLint reads one specification's text. path is the name each line it gives starts with.
func SpecShapeLint(path, text string) SpecShapeReport {
	const who = "ERROR: validate-spec-shape: "
	lines := specShapeLines(text)
	fenced, open := specShapeFences(lines)
	if open != 0 {
		return SpecShapeReport{Refusal: fmt.Sprintf(who+"%s: the code fence opened at line %d is never closed", path, open)}
	}
	capLine := -1
	for i, l := range lines {
		if !fenced[i] && specShapeCapHeadRE.MatchString(l) {
			capLine = i
			break
		}
	}
	if capLine < 0 {
		return SpecShapeReport{Refusal: fmt.Sprintf(who+"%s has no '## Capabilities' heading", path)}
	}

	var rep SpecShapeReport
	find := func(n int, arm, id, text string) {
		rep.Findings = append(rep.Findings, fmt.Sprintf("%s:%d %s %s %s", path, n, arm, id, text))
	}

	var blocks []*specShapeBlock
	var cur *specShapeBlock
	var item *specShapeBullet
	field := ""
	for i := capLine + 1; i < len(lines); i++ {
		l, n := lines[i], i+1
		if !fenced[i] && specShapeH2RE.MatchString(l) {
			break
		}
		if !fenced[i] {
			if m := specShapeCapOpenRE.FindStringSubmatch(l); m != nil {
				cur = &specShapeBlock{id: m[1], line: n}
				blocks = append(blocks, cur)
				field, item = "", nil
				continue
			}
		}
		if cur == nil || specShapeStrip(l) == "" {
			continue
		}
		var fm, im []string
		if !fenced[i] {
			fm, im = specShapeFieldRE.FindStringSubmatch(l), specShapeItemRE.FindStringSubmatch(l)
		}
		switch {
		case fm != nil:
			label, rest := specShapeStrip(fm[1]), fm[2]
			if strings.HasSuffix(label, ":") {
				label = specShapeStrip(label[:len(label)-1])
			} else {
				rest = strings.TrimPrefix(rest, ":")
			}
			rest = specShapeStrip(rest)
			low := base.LowerASCII(label)
			switch {
			case low == "intent":
				field, item, cur.intent = "intent", nil, rest
			case low == "success" || specShapeSuccessRE.MatchString(low):
				field, item = "success", nil
				if rest != "" {
					item = &specShapeBullet{n, rest}
					cur.success = append(cur.success, item)
				}
			default:
				field, item = "other", nil
			}
		case im != nil:
			ind, text := len(im[1]), specShapeStrip(im[2])
			switch {
			case ind < 4:
				field, item = "", nil
			case field == "success" && ind == 4:
				item = &specShapeBullet{n, text}
				cur.success = append(cur.success, item)
			case field == "success" && item != nil:
				item.text += " " + text
			case field == "intent":
				cur.intent += " " + text
			}
		default:
			text := specShapeStrip(l)
			if field == "success" && item != nil {
				item.text += " " + text
			} else if field == "intent" {
				cur.intent += " " + text
			}
		}
	}
	if blocks == nil {
		return SpecShapeReport{Refusal: fmt.Sprintf(who+"%s has no '- **CAP-<n>**' block under '## Capabilities'", path)}
	}

	seen := map[string]int{}
	for _, b := range blocks {
		if specShapeStrip(b.intent) == "" {
			find(b.line, "S1", b.id, "no non-empty intent")
		}
		if b.success == nil {
			find(b.line, "S1", b.id, "no success bullet")
		}
		if first, twice := seen[b.id]; twice {
			find(b.line, "S4", b.id, fmt.Sprintf("defined twice (first at line %d)", first))
		} else {
			seen[b.id] = b.line
		}
		for _, s := range b.success {
			rep.Bullets++
			t := specShapeStrip(strings.ReplaceAll(s.text, "`", ""))
			if loc := specShapeLabelRE.FindStringIndex(t); loc != nil {
				t = t[loc[1]:]
			}
			switch SpecShapeBulletHolds(specShapeStrip(t)) {
			case anchorNo:
				find(s.line, "S2", b.id, "success bullet is not '(THE|WHILE|WHEN|WHERE|IF) ... SHALL': "+base.ShownLine(s.text))
			case anchorDoubt:
				find(s.line, "S2", b.id, "success bullet has a character outside ASCII directly beside its opening word or SHALL, which leaves open whether the word stands alone; put a space there: "+base.ShownLine(s.text))
			}
		}
	}
	rep.Blocks = len(blocks)

	ng := -1
	for i, l := range lines {
		if !fenced[i] && specShapeNonGoalsRE.MatchString(anchorFold(l)) {
			ng = i
			break
		}
	}
	if ng < 0 {
		find(1, "S3", "-", "no '## Non-goals' section")
	} else {
		has := false
		for j := ng + 1; j < len(lines) && (fenced[j] || !specShapeH2RE.MatchString(lines[j])); j++ {
			if fenced[j] {
				continue
			}
			if m := specShapeItemRE.FindStringSubmatch(lines[j]); m != nil && specShapeStrip(m[2]) != "" {
				has = true
				break
			}
		}
		if !has {
			find(ng+1, "S3", "-", "'## Non-goals' holds no bullet")
		}
	}

	// S5: the body unwrapped into units, one per heading, list item or paragraph.
	capAt := func(n int) string {
		id := "-"
		for _, b := range blocks {
			if b.line <= n {
				id = b.id
			}
		}
		return id
	}
	var units []*specShapeBullet
	var u *specShapeBullet
	for i, l := range lines {
		s := specShapeStrip(l)
		if fenced[i] || s == "" {
			u = nil
			continue
		}
		im := specShapeItemRE.FindStringSubmatch(l)
		if strings.HasPrefix(l, "#") || im != nil || u == nil {
			text := strings.TrimLeft(s, "#")
			if im != nil {
				text = im[2]
			}
			u = &specShapeBullet{i + 1, specShapeStrip(text)}
			units = append(units, u)
		} else {
			u.text += " " + s
		}
	}
	sentAt := map[string]int{}
	pairs := map[[2]int]bool{}
	for _, u := range units {
		for _, sent := range specShapeSentences(u.text) {
			words := specShapeWords(sent)
			if len(words) < 8 {
				continue
			}
			key := strings.Join(words, " ")
			first, known := sentAt[key]
			switch {
			case known && first != u.line:
				if p := [2]int{u.line, first}; !pairs[p] {
					pairs[p] = true
					rep.Warns = append(rep.Warns, fmt.Sprintf("%s:%d S5 %s WARN sentence also at line %d: %s", path, u.line, capAt(u.line), first, base.ShownLine(key)))
				}
			case !known:
				sentAt[key] = u.line
			}
		}
	}
	return rep
}

// SpecShapeLines is what a reading prints, in order: the findings, the verdict line, the warnings.
func SpecShapeLines(path string, rep SpecShapeReport) []string {
	out := append([]string(nil), rep.Findings...)
	if rep.Findings != nil {
		out = append(out, fmt.Sprintf("FAIL: validate-spec-shape: %d finding(s) in %s", len(rep.Findings), path))
	} else {
		out = append(out, fmt.Sprintf("OK: validate-spec-shape: %s: %d capability block(s), %d success bullet(s), %d WARN", path, rep.Blocks, rep.Bullets, len(rep.Warns)))
	}
	return append(out, rep.Warns...)
}

// specShapeDigits says whether s is one or more of the digits 0 to 9.
func specShapeDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return s != ""
}

// SpecShapeStepName says whether s is a step file's name: letters, digits, `_`, `.` and `-`, ending `.md`
// after at least one of them.
func SpecShapeStepName(s string) bool {
	head, ok := strings.CutSuffix(s, ".md")
	if !ok || head == "" {
		return false
	}
	for i := 0; i < len(head); i++ {
		c := head[i]
		if !(c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '_' || c == '.' || c == '-') {
			return false
		}
	}
	return true
}
