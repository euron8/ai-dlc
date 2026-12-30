package hooks

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/record"
)

const (
	operAskTool  = "AskUserQuestion"
	operAskBadge = "(Recommended)"
	operAskNone  = "No premise:"
	operAskReach = 160 // characters between a file name and its line
)

// operAskQuestion is one question of a call.
type operAskQuestion struct {
	Header, Text string
	Options      json.RawMessage
}

// operAskQuestions reads the questions of a tool input. ok is false when there is no list of questions, or
// when one of them is not an object.
func operAskQuestions(input json.RawMessage) (out []operAskQuestion, ok bool) {
	var in map[string]json.RawMessage
	var list []json.RawMessage
	if json.Unmarshal(input, &in) != nil || json.Unmarshal(in["questions"], &list) != nil {
		return nil, false
	}
	for _, raw := range list {
		var q map[string]json.RawMessage
		if json.Unmarshal(raw, &q) != nil {
			return nil, false
		}
		out = append(out, operAskQuestion{Header: operAskText(q["header"]), Text: operAskText(q["question"]), Options: q["options"]})
	}
	return out, true
}

// operAskText is a field as text: a string's own, nothing for a field that is absent, null or false, and the
// JSON of any other value.
func operAskText(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var b bytes.Buffer
	if json.Compact(&b, raw) != nil || b.String() == "false" {
		return ""
	}
	return b.String()
}

// operAskOptions reads a question's options, given as a list or as an object of them. No options is an empty
// list; ok is false for options that are neither, and for one that is not an object.
func operAskOptions(raw json.RawMessage) (labels, descriptions []string, ok bool) {
	if len(raw) == 0 || string(raw) == "false" {
		return nil, nil, true
	}
	var list []map[string]json.RawMessage
	if json.Unmarshal(raw, &list) != nil {
		var named map[string]map[string]json.RawMessage
		if json.Unmarshal(raw, &named) != nil {
			return nil, nil, false
		}
		list = nil
		for _, o := range named {
			list = append(list, o)
		}
	}
	for _, o := range list {
		labels = append(labels, operAskText(o["label"]))
		descriptions = append(descriptions, operAskText(o["description"]))
	}
	return labels, descriptions, true
}

// operAskJudge names each refused question, once per fault, and says how to comply; "" refuses nothing.
func operAskJudge(questions []operAskQuestion) string {
	refused := ""
	for i, q := range questions {
		labels, descriptions, ok := operAskOptions(q.Options)
		if !ok {
			return ""
		}
		name := fmt.Sprintf(`ask-shape: question %d "%s": `, i+1, record.OperOneLine(q.Header))
		switch exact, near := operAskBadges(labels); {
		case near > 1:
			refused += fmt.Sprintf("%s%d option labels end in \"%s\" -- badge exactly one, the option you recommend.\n", name, near, operAskBadge)
		case exact != 1:
			refused += fmt.Sprintf("%sno option label ends in exactly \"%s\" -- badge the option you recommend.\n", name, operAskBadge)
		}
		located := operAskNoPremise(q.Text)
		for _, text := range append([]string{q.Text}, descriptions...) {
			located = located || operAskLocated(text)
		}
		if !located {
			refused += name + "no premise locator -- cite each premise stated as fact as path:line (or <file> ~N, or <file> ... line N) in the question or an option description, or end the question text with \"" + operAskNone + " <reason>\".\n"
		}
	}
	if refused == "" {
		return ""
	}
	return refused + "Nothing was asked: AI/DLC ask shape (Rule 11, one shape) holds every question to a recommendation and a premise locator. Re-ask the call. ARM R: exactly one option label ends in `(Recommended)`, on every question, an operator-owned value included: state each option's effect, including the value it leaves in force, recommend one, and the operator decides; a program-printed option label is badged by appending ` (Recommended)`, and its reader accepts the badged label. ARM P: each premise the question states as fact carries a locator to the file, record or command output that shows it; a question that states no premise ends its question text with `No premise: <reason>`, which clears ARM P only.\n" +
		"Both combine with the standing-rulings check's `not SR-<n>: <reason>`. An `LR-S<N>-<m> (lead interpretation): ` question keeps that opening, names no other LR id, and badges the option you recommend."
}

// operAskBadges counts the labels that end in the badge. near also counts one with a line end after it: such
// a label is no recommendation, and beside a badged one it is a second.
func operAskBadges(labels []string) (exact, near int) {
	for _, l := range labels {
		if strings.HasSuffix(l, operAskBadge) {
			exact++
		}
		if strings.HasSuffix(strings.TrimSuffix(l, "\n"), operAskBadge) {
			near++
		}
	}
	return exact, near
}

// operAskNoPremise says whether the text closes with "No premise:" and a reason: on its last line, with
// nothing but white space after that line.
func operAskNoPremise(text string) bool {
	last := base.TrimRightSpaceC(text)
	last = last[strings.LastIndexByte(last, '\n')+1:]
	_, reason, found := strings.Cut(last, operAskNone)
	return found && operAskVisible(reason)
}

// operAskWord is a character that keeps a "line" after it from being a word of its own.
const operAskWord = `\p{L}\p{M}\p{N}\p{Pc}\x{24B6}-\x{24E9}\x{1F130}-\x{1F189}`

var (
	operAskPathRe = regexp.MustCompile(`[A-Za-z0-9_.-]*/[A-Za-z0-9_./-]*:[0-9]+|[A-Za-z0-9_-]+\.[A-Za-z][A-Za-z0-9]*:[0-9]+`)
	operAskExtRe  = regexp.MustCompile(`\.[A-Za-z][A-Za-z0-9]+`)
	operAskMarkRe = regexp.MustCompile(`(~[0-9]+)|(?:^|[^` + operAskWord + `])(lines? [0-9]+)`)
	operAskUnitRe = regexp.MustCompile(`^(?:[bB]|[kKmMgG]i?[bB]|[bB]ytes?|[kK]|ms|s|secs?|seconds?|m|mins?|minutes?|h|hrs?|hours?|d|days?)$`)
)

// operAskLocated says whether one text holds a locator: <path>:<N>, <name>.<ext>:<N>, or a <name>.<ext>
// followed on its line, within operAskReach characters, by ~<N> or by "line <N>".
func operAskLocated(text string) bool {
	if operAskPathRe.MatchString(text) {
		return true
	}
	var ends []int // where each file name ends
	for _, m := range operAskExtRe.FindAllStringIndex(text, -1) {
		if m[0] > 0 {
			if c := text[m[0]-1]; base.IsAlnumC(c) || c == '_' || c == '-' {
				ends = append(ends, m[1])
			}
		}
	}
	if len(ends) == 0 {
		return false
	}
	next, end := 0, -1
	for _, m := range operAskMarkRe.FindAllStringSubmatchIndex(text, -1) {
		at := m[2]
		if at < 0 {
			at = m[4]
		} else if operAskMeasure(text[m[3]:]) {
			continue
		}
		for ; next < len(ends) && ends[next] <= at; next++ {
			end = ends[next] // the nearest name before the mark
		}
		if end >= 0 && at-end <= operAskReach*utf8.UTFMax {
			if gap := text[end:at]; !strings.Contains(gap, "\n") && utf8.RuneCountInString(gap) <= operAskReach {
				return true
			}
		}
	}
	return false
}

// operAskMeasure reads what follows the digits after a "~": true when they are a time, a number with a
// thousands comma, a size, a duration or a share, and so no line.
func operAskMeasure(rest string) bool {
	if strings.HasPrefix(rest, ":") {
		return true
	}
	if len(rest) > 3 && rest[0] == ',' && base.IsDigitC(rest[1]) && base.IsDigitC(rest[2]) && base.IsDigitC(rest[3]) {
		return true
	}
	if r, n := utf8.DecodeRuneInString(rest); base.IsSpaceEither(r) || r == 0x85 {
		rest = rest[n:]
	}
	if strings.HasPrefix(rest, "%") {
		return true
	}
	n := 0
	for n < len(rest) && (base.IsAlnumC(rest[n]) || rest[n] == '_') {
		n++
	}
	return operAskUnitRe.MatchString(rest[:n])
}
