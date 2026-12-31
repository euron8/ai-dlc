package state

import (
	"fmt"
	"strconv"
	"strings"

	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/record"
)

// The quotes of a line and what they are held to. A quote ATTACHED to a cite of a line of the operator's
// answers must be in the block of that file holding the line (QUOTE). In the slot, a quote no cite covers
// that the text gives to the operator must be in one of the two histories (ATTRIB). A quote is attached in
// two forms: the cite, a dash, the quote; or the quote, "(" or ",", the cite.

// requirementsPrecheckQuoted is one quote of a line: Start its opening mark, End the byte after its closing one.
type requirementsPrecheckQuoted struct {
	Start, End int
	Text       string
}

// requirementsPrecheckQuotes are the quotes of a line, straight or curly, from the left. A mark that is never
// closed opens nothing and hides nothing behind it.
func requirementsPrecheckQuotes(line string) (out []requirementsPrecheckQuoted) {
	for at := 0; at < len(line); {
		i := strings.IndexAny(line[at:], "\"“")
		if i < 0 {
			break
		}
		open := at + i
		mark, closing := "\"", "\""
		if line[open] != '"' {
			mark, closing = "“", "”"
		}
		body := open + len(mark)
		j := strings.Index(line[body:], closing)
		if j < 0 {
			at = body
			continue
		}
		at = body + j + len(closing)
		out = append(out, requirementsPrecheckQuoted{open, at, line[body : body+j]})
	}
	return out
}

// requirementsPrecheckFlat makes every run of spaces, tabs and carriage returns one space and drops one at
// either end. No other character is a space here.
func requirementsPrecheckFlat(s string) string {
	words := strings.FieldsFunc(s, func(r rune) bool { return r == ' ' || r == '\t' || r == '\r' })
	return strings.Join(words, " ")
}

// requirementsPrecheckHeld says whether every piece of a quote, cut where it leaves something out, is in one
// of the texts, which are flat already.
func requirementsPrecheckHeld(quote string, texts ...string) bool {
	for _, part := range strings.Split(quote, "...") {
		for _, piece := range strings.Split(part, "…") {
			piece = requirementsPrecheckFlat(piece)
			held := piece == ""
			for _, t := range texts {
				held = held || strings.Contains(t, piece)
			}
			if !held {
				return false
			}
		}
	}
	return true
}

var (
	requirementsPrecheckHistCite    = regexp.MustCompile(regexp.QuoteMeta(record.HistoryAnswersName) + `:([0-9]+)(?:-([0-9]+))?`)
	requirementsPrecheckCiteFirst   = regexp.MustCompile("^`? +(?:—|–|-) +$")
	requirementsPrecheckQuoteFirst  = regexp.MustCompile("^ *[(,] *`?[A-Za-z0-9_./-]*$")
	requirementsPrecheckGivenBefore = regexp.MustCompile("[Oo]perator answers?(?: +[0-9]{4}-[0-9]{2}-[0-9]{2}| +`?AskUserQuestion`?)?(?: *(?::|—|–))? *$|[Oo]perator (?:typed|wrote|said|ruled)")
)

// requirementsPrecheckSpan reads a cite's line or range of lines.
func requirementsPrecheckSpan(from, to string) (first, last int) {
	number := func(s string) int {
		n, err := strconv.Atoi(s)
		if err != nil {
			return int(^uint(0) >> 1) // more digits than any file has lines
		}
		return n
	}
	first = number(from)
	if to == "" {
		return first, first
	}
	return first, number(to)
}

// requirementsPrecheckWords are the QUOTE findings of the documents and the ATTRIB findings of the slot, in the
// order of their lines. A cite of a line that is in no block (no such file, past its end, above its first
// heading) is not judged and covers no quote. A cite under a stray heading (record.DecHistPlaces.Stray) covers its
// quotes and is a finding for each.
func requirementsPrecheckWords(docs []requirementsPrecheckDoc, slot string, answers, requests record.RequirementsHistoryLines) (out []requirementsPrecheckFinding) {
	allAnswers := requirementsPrecheckFlat(strings.Join(answers.Lines(), " "))
	allRequests := requirementsPrecheckFlat(strings.Join(requests.Lines(), " "))
	for _, doc := range docs {
		for i, l := range doc.Lines {
			quotes := requirementsPrecheckQuotes(l)
			if len(quotes) == 0 {
				continue
			}
			covered := make([]bool, len(quotes))
			for _, m := range requirementsPrecheckHistCite.FindAllStringSubmatchIndex(l, -1) {
				to := ""
				if m[4] >= 0 {
					to = l[m[4]:m[5]]
				}
				first, last := requirementsPrecheckSpan(l[m[2]:m[3]], to)
				block, ok := answers.Block(first, last)
				stray := !ok && answers.UnderStray(first, last)
				if !ok && !stray {
					continue
				}
				held := requirementsPrecheckFlat(strings.Join(block, " "))
				for k, q := range quotes {
					switch {
					case q.Start >= m[1] && requirementsPrecheckCiteFirst.MatchString(l[m[1]:q.Start]):
					case q.End <= m[0] && requirementsPrecheckQuoteFirst.MatchString(l[q.End:m[0]]):
					default:
						continue
					}
					covered[k] = true
					switch {
					case stray:
						out = append(out, requirementsPrecheckFinding{requirementsPrecheckQuote, doc.Rel, i + 1,
							fmt.Sprintf("\"%s\" cites :%d, which stands under a ## line inside a damaged entry and is no record; cite the heading of a sound entry, or have the operator give the words again", q.Text, first)})
					case !requirementsPrecheckHeld(q.Text, held):
						out = append(out, requirementsPrecheckFinding{requirementsPrecheckQuote, doc.Rel, i + 1,
							fmt.Sprintf("\"%s\" is not in the %s entry holding :%d", q.Text, record.HistoryAnswersName, first)})
					}
				}
			}
			if doc.Rel != slot {
				continue
			}
			before := 0
			for k, q := range quotes {
				lead := l[before:q.Start]
				before = q.End
				if !covered[k] && requirementsPrecheckGivenBefore.MatchString(lead) && !requirementsPrecheckHeld(q.Text, allAnswers, allRequests) {
					out = append(out, requirementsPrecheckFinding{requirementsPrecheckAttrib, doc.Rel, i + 1,
						fmt.Sprintf("\"%s\" is attributed to the operator and is in neither %s nor %s", q.Text, record.HistoryAnswersName, record.HistoryRequestsName)})
				}
			}
		}
	}
	return out
}
