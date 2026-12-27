package hooks

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// operAnswersTool is the tool whose answers are recorded.
const operAnswersTool = "AskUserQuestion"

// operAnswersPair is one question of a call and what the operator answered to it.
type operAnswersPair struct {
	Question string
	Text     string // the answer as recorded
	NotText  bool   // the answer was not a string: Text is its compact JSON
	Null     bool   // the harness gave null: no answer
}

// operAnswersRead takes the answers out of the tool's response, in the order the response gives them. A
// response with no answers field, or with null or false there, holds none. why is set when the response or
// the field has a form the answers cannot be read from; the pairs read before it are still given.
func operAnswersRead(response []byte) (pairs []operAnswersPair, why string) {
	if len(base.TrimSpaceC(string(response))) == 0 || string(response) == "null" {
		return nil, ""
	}
	var answers json.RawMessage
	open, ok := operAnswersEach(response, func(key string, v json.RawMessage) {
		if key == "answers" {
			answers = v
		}
	})
	if open != '{' || !ok {
		return nil, "the tool's response is not a JSON object"
	}
	switch string(answers) {
	case "", "null", "false":
		return nil, ""
	}
	open, ok = operAnswersEach(answers, func(key string, v json.RawMessage) {
		pairs = append(pairs, operAnswersPairOf(key, v))
	})
	if open == 0 || !ok {
		why = "the response's answers are neither an object nor a list"
	}
	return pairs, why
}

// operAnswersEach walks a JSON object's fields, or a list's items under their index, in the order written.
// open is the opening bracket, 0 for any other value; ok is false when the text does not read to its end.
func operAnswersEach(raw []byte, f func(key string, v json.RawMessage)) (open byte, ok bool) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	tok, err := dec.Token()
	d, isDelim := tok.(json.Delim)
	if err != nil || !isDelim {
		return 0, false
	}
	for i := 0; dec.More(); i++ {
		key := strconv.Itoa(i)
		if d == '{' {
			k, err := dec.Token()
			if err != nil {
				return byte(d), false
			}
			key, _ = k.(string)
		}
		var v json.RawMessage
		if dec.Decode(&v) != nil {
			return byte(d), false
		}
		f(key, v)
	}
	_, err = dec.Token()
	return byte(d), err == nil
}

func operAnswersPairOf(question string, v json.RawMessage) operAnswersPair {
	p := operAnswersPair{Question: question}
	var s string
	switch {
	case string(v) == "null":
		p.Null = true
	case json.Unmarshal(v, &s) == nil:
		p.Text = operPauseShellText(s)
	default:
		p.NotText = true
		p.Text = operPauseJSON(v)
	}
	return p
}

// operAnswersSays: the answer holds something besides white space. The spaces are the six of the C locale,
// so that an answer of any other character is recorded.
func operAnswersSays(p operAnswersPair) bool { return !p.Null && base.TrimSpaceC(p.Text) != "" }

// operAnswersFlat is the answer on one line, as the handoff patterns are asked of it: they anchor on the
// whole answer, so a line in the middle of a longer one is no request.
func operAnswersFlat(p operAnswersPair) string { return record.OperOneLine(p.Text) }

// operAnswersEntry is one answer's entry in the history of answers. The question stands on a field line that
// no hash covers: it is the lead's text, not the operator's.
func operAnswersEntry(at, session, toolUse string, p operAnswersPair) record.DecHistEntry {
	return record.DecHistEntry{
		Heading: at + " -- " + operAnswersTool,
		Before: []string{
			"- Session: " + record.OperOneLine(session),
			"- Tool-use: " + record.OperOneLine(toolUse),
			"- Question (lead-authored, NOT covered by the hash): " + record.OperOneLine(p.Question),
		},
		Body: p.Text,
	}
}

// operAnswersPauseRow is the flow log's row for a handoff asked for as an answer.
func operAnswersPauseRow(at, session, toolUse string, p operAnswersPair) string {
	return operPauseRow(at, record.OperKindPause, session,
		"- Channel: AskUserQuestion answer (handoff intent)",
		"- Tool-use: "+record.OperOneLine(toolUse),
		"- Question (lead-authored, NOT the intent signal): "+operPauseFirst(p.Question),
		"- Answer (first 120 chars): "+operPauseFirst(p.Text))
}

// operAnswersNamed is how a question is named to the operator.
func operAnswersNamed(p operAnswersPair) string { return strconv.Quote(operPauseFirst(p.Question)) }

// operPauseNotes is what the operator is told, "" when nothing went wrong.
func operPauseNotes(notes []string) string {
	if len(notes) == 0 {
		return ""
	}
	return "AI/DLC: " + record.OperOneLine(strings.Join(notes, "; "))
}
