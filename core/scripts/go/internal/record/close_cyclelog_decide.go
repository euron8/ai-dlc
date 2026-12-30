package record

import (
	"strings"
	"unicode"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
)

// CloseCycleSection is one `## Sprint N -- <Label>` section of the validation cycle log.
type CloseCycleSection struct {
	Sprint string   // the digits as written
	Label  string   // the artifact, by its normalized name
	Line   int      // the heading's line, from 1
	Rows   int      // table rows that open with a number
	SHAs   []string // the commit each row cites in its last column; a pending row cites none
}

// Key names the section: a commit subject says the same sprint and artifact.
func (s CloseCycleSection) Key() string { return s.Sprint + ":" + s.Label }

// CloseCycleLog is the validation cycle log, read.
type CloseCycleLog struct {
	Lines    int                 // how many lines the file has
	Sections []CloseCycleSection // in the order each sprint and artifact is first named
}

// CloseCycleSpace is the wide separator set as the inside of a bracket in a pattern.
const CloseCycleSpace = CloseTextSpaceClass

var (
	closeCycleHeading = regexp.MustCompile(`^## Sprint (\p{Nd}+) [\x{2014}\-]+ (.+)`)
	closeCycleParen   = regexp.MustCompile(`[` + CloseCycleSpace + `]*\(.*\)[` + CloseCycleSpace + `]*$`)
	closeCycleRow     = regexp.MustCompile(`^\|[` + CloseCycleSpace + `]*\p{Nd}+[` + CloseCycleSpace + `]*\|`)
	closeCycleSHA     = regexp.MustCompile("\\|[" + CloseCycleSpace + "]*`?([0-9a-f]{6,40})`?[" + CloseCycleSpace + "]*\\|?[" + CloseCycleSpace + "]*$")
)

// CloseCycleLogParse reads the log's text. A row belongs to the last section heading above it. A sprint and
// artifact named by a second heading starts over: the later section's rows are the ones that count.
func CloseCycleLogParse(text string) CloseCycleLog {
	lines := CloseTextLines(CloseTextUniversal(text))
	log := CloseCycleLog{Lines: len(lines)}
	at := map[string]int{}
	cur := -1
	for i, ln := range lines {
		if m := closeCycleHeading.FindStringSubmatch(ln); m != nil {
			sec := CloseCycleSection{Sprint: m[1], Label: closeCycleLabel(m[2]), Line: i + 1}
			n, seen := at[sec.Key()]
			if seen {
				log.Sections[n] = sec
			} else {
				n = len(log.Sections)
				at[sec.Key()] = n
				log.Sections = append(log.Sections, sec)
			}
			cur = n
			continue
		}
		if cur < 0 || !closeCycleRow.MatchString(ln) {
			continue
		}
		log.Sections[cur].Rows++
		if m := closeCycleSHA.FindStringSubmatch(ln); m != nil {
			log.Sections[cur].SHAs = append(log.Sections[cur].SHAs, m[1])
		}
	}
	return log
}

// closeCycleLabel is a heading's label with its trailing parenthesis off, by its normalized name.
func closeCycleLabel(raw string) string {
	label := CloseTextStrip(closeCycleParen.ReplaceAllString(CloseTextStrip(raw), ""))
	low := base.LowerASCII(label)
	switch {
	case strings.HasPrefix(low, "brief"):
		return "b" + label[1:]
	case strings.HasPrefix(low, "prd"):
		return label
	case strings.HasPrefix(low, "architecture"):
		return "architecture"
	case strings.HasPrefix(low, "stories"):
		return "stories"
	case strings.HasPrefix(low, "test strategy"), strings.HasPrefix(low, "test-strategy"):
		return "test-strategy"
	case strings.HasPrefix(low, "retro"):
		return "retro"
	}
	return label
}

// CloseCycleNumber is the number a run of decimal digits spells, in ASCII digits with no leading zero: two
// spellings of one sprint have one answer, whatever their length. ok is false for anything but digits.
func CloseCycleNumber(s string) (n string, ok bool) {
	var b []byte
	for _, r := range s {
		d := closeCycleDigit(r)
		if d < 0 {
			return "", false
		}
		if d > 0 || len(b) > 0 {
			b = append(b, byte('0'+d))
		}
	}
	if s == "" {
		return "", false
	}
	if len(b) == 0 {
		return "0", true
	}
	return string(b), true
}

// closeCycleDigit is the value of one decimal digit, -1 for another character. The digits of each script
// stand together from zero to nine, and every range of the table is a whole number of such runs.
func closeCycleDigit(r rune) int {
	for _, g := range unicode.Nd.R16 {
		if r >= rune(g.Lo) && r <= rune(g.Hi) {
			return int(r-rune(g.Lo)) % 10
		}
	}
	for _, g := range unicode.Nd.R32 {
		if r >= rune(g.Lo) && r <= rune(g.Hi) {
			return int(r-rune(g.Lo)) % 10
		}
	}
	return -1
}

// CloseCycleNumberLess orders two answers of CloseCycleNumber.
func CloseCycleNumberLess(a, b string) bool {
	if len(a) != len(b) {
		return len(a) < len(b)
	}
	return a < b
}
