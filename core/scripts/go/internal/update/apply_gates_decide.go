package update

import (
	"fmt"
	"regexp"
	"strings"

	"ai-dlc/internal/base"
)

// The checks of `apply gates`, in the order they are printed.
const (
	applyGateTokens   = "leftover-tokens"
	applyGateSites    = "setup-site-drift"
	applyGateHooks    = "hook-registration"
	applyGateTaught   = "taught-schema"
	applyGateBlockers = "hard-blockers"
)

var applyGateNames = []string{applyGateTokens, applyGateSites, applyGateHooks, applyGateTaught, applyGateBlockers}

// applyGateCheck is what one check answered. A check that was skipped, or that ended in an error, did not run.
type applyGateCheck struct {
	Name string
	Ran  bool
	Exit int
	Rows []string // what it printed, a line each
	Why  string   // why it did not run or could not tell
}

// applyGateVerdict judges the five checks and gives the text to print and the exit: a line for each check, its rows
// set in below it, and a closing line. The rows of a check that passed are left out, but for those of hard-blockers.
// PASS: it ran and its exit is 0. FAIL: it ran and found something. UNDECIDED: it did not run, could not tell, or did
// not answer once. Exit 0: all five pass. Exit 2: one is undecided, whatever the others say. Exit 1: one failed.
func applyGateVerdict(answers []applyGateCheck) (text string, words map[string]string, exit int) {
	var b strings.Builder
	count := map[string]int{}
	words = map[string]string{}
	strange, answered := len(answers), 0
	for _, name := range applyGateNames {
		c, n := applyGateCheck{}, 0
		for _, a := range answers {
			if a.Name == name {
				c = a
				n++
			}
		}
		strange -= n
		word, code, why := "UNDECIDED", "none", c.Why
		switch {
		case n == 0:
			why = "it gave no answer"
		case n > 1:
			c, why = applyGateCheck{}, "it answered more than once"
		case !c.Ran:
			answered++
			if why == "" {
				why = "it did not run"
			}
		default:
			answered++
			code = fmt.Sprint(c.Exit)
			switch c.Exit {
			case 0:
				word = "PASS"
			case 1:
				word = "FAIL"
			default:
				if why == "" {
					why = "it could not tell"
				}
			}
		}
		extra := ""
		if name == applyGateBlockers {
			// Its exit says only that the list was read. The project may have accepted a HARD row, so those are counted
			// for the reader and not judged.
			refused, degenerate := applyGateCount(c.Rows, "DETECTOR-REFUSED"), applyGateCount(c.Rows, "DRIFT-RANGE-DEGENERATE")
			extra = fmt.Sprintf(" hard=%d refused=%d degenerate=%d", applyGateCount(c.Rows, "HARD-"), refused, degenerate)
			if word == "PASS" && refused+degenerate > 0 {
				word = "FAIL"
			}
		}
		count[word]++
		words[name] = word
		fmt.Fprintf(&b, "GATE %s %s rc=%s%s\n", name, word, code, extra)
		if word == "UNDECIDED" {
			b.WriteString(applyGateRow(why))
		}
		if word != "PASS" || name == applyGateBlockers {
			for _, r := range c.Rows {
				b.WriteString(applyGateRow(r))
			}
		}
	}
	if strange > 0 { // an answer of a check that is none of the five
		count["UNDECIDED"]++
	}
	word := "PASS"
	switch {
	case count["UNDECIDED"] > 0:
		word, exit = "UNDECIDED", 2
	case count["FAIL"] > 0:
		word, exit = "FAIL", 1
	}
	words["outcome"] = word
	fmt.Fprintf(&b, "POST-WRITE-GATES %s gates=%d/%d pass=%d fail=%d undecided=%d\n",
		word, answered, len(applyGateNames), count["PASS"], count["FAIL"], count["UNDECIDED"])
	return b.String(), words, exit
}

// applyGateRow is one row of a check as it is printed below the check's line. It stays on that line, and its tabs stay
// tabs; a row that holds another control character or a line end is quoted.
func applyGateRow(row string) string {
	if plain := strings.ReplaceAll(row, "\t", " "); base.ShownName(plain) != plain {
		row = base.ShownName(row)
	}
	return "    | " + row + "\n"
}

// applyGateCount is how many lines of the rows open so.
func applyGateCount(rows []string, open string) (n int) {
	for _, r := range rows {
		for _, l := range strings.FieldsFunc(r, func(c rune) bool { return c == '\n' || c == '\r' }) {
			if strings.HasPrefix(l, open) {
				n++
			}
		}
	}
	return n
}

var applyToken = regexp.MustCompile(`\{[a-z_]*\}`)

// applyTokenHit is a line that still holds a token of the template.
type applyTokenHit struct {
	Line   int
	Tokens []string
}

// applyTokenHits is the lines of a role file with a token of the template in them. A line that holds "<!--" explains
// a token and is left out, but in a file with a NUL byte, whose lines are not lines of text.
func applyTokenHits(text string) (hits []applyTokenHit) {
	binary := strings.IndexByte(text, 0) >= 0
	for i, l := range strings.Split(text, "\n") {
		if t := applyToken.FindAllString(l, -1); t != nil && (binary || !strings.Contains(l, "<!--")) {
			hits = append(hits, applyTokenHit{i + 1, t})
		}
	}
	return hits
}
