package round

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"
	"unicode/utf8"

	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/record"
)

// waitDispatchWide is a second reading of one id, made by the bytes of the records alone. It looks where the first
// reading does not, and says whether each record it went by is whole.
type waitDispatchWide struct {
	TS   string            // the time the records' bytes give; "" when they give none
	Bad  string            // with TS: which record is damaged or oddly spelled; "" when each is whole
	Stop *waitDispatchStop // without TS: why there is none
}

// waitDispatchSpellable says whether an id is made of the bytes an id may hold, and is not empty.
func waitDispatchSpellable(id string) bool {
	for i := 0; i < len(id); i++ {
		c := id[i]
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '.' || c == '-' || c == '@') {
			return false
		}
	}
	return id != ""
}

// waitDispatchHeld is how many lines hold the key with exactly that text value, and the last of them.
func waitDispatchHeld(data []byte, key, value string) (line []byte, n int) {
	pair := waitDispatchPair(key, value)
	record.TranscriptEachLine(data, func(_ int, raw []byte) {
		if bytes.Contains(raw, pair) {
			line = raw
			n++
		}
	})
	return line, n
}

// waitDispatchLastValue is the text after the last `"key":"` that a quote closes; "" when there is none.
func waitDispatchLastValue(line []byte, key string) string {
	open := []byte(`"` + key + `":"`)
	for rest := line; ; {
		at := bytes.LastIndex(rest, open)
		if at < 0 {
			return ""
		}
		value := line[at+len(open):]
		if end := bytes.IndexByte(value, '"'); end >= 0 {
			return string(value[:end])
		}
		rest = rest[:at]
	}
}

// waitDispatchMetaValue is the tool-use id the bytes of a meta file give; "" when no line or more than one has the
// key with a text value, an empty one included.
func waitDispatchMetaValue(data []byte) string {
	use, n := "", 0
	record.TranscriptEachLine(data, func(_ int, raw []byte) {
		if bytes.Contains(raw, []byte(`"toolUseId":"`)) {
			use = waitDispatchLastValue(raw, "toolUseId")
			n++
		}
	})
	if n != 1 {
		return ""
	}
	return use
}

// waitDispatchMetaNamed says whether a meta file is that of a teammate started by name: one whole JSON object that
// holds something, and nowhere a tool-use id, not even an empty one.
func waitDispatchMetaNamed(data []byte) bool {
	s, ok := record.TranscriptSubagentParse("", data)
	if !ok || !utf8.Valid(data) || len(s.Fields) == 0 || bytes.Contains(data, []byte("toolUseId")) {
		return false
	}
	_, has := s.Fields["toolUseId"]
	return !has
}

// waitDispatchWideName is the dispatch of the one ledger line that holds the name before the first @ of an id; "" when
// there is no such line, or more than one, or it gives no tool-use id.
func waitDispatchWideName(ledger []byte, id string) (toolUse, bad string) {
	name := id[:strings.IndexByte(id, '@')]
	line, n := waitDispatchHeld(ledger, "name", name)
	if n != 1 {
		return "", ""
	}
	toolUse = waitDispatchLastValue(line, "tool_use_id")
	if row, _, _ := waitDispatchLedgerRow(line, "name", name); row == nil || row.ToolUseID != toolUse {
		bad = "its ledger row"
	}
	return toolUse, bad
}

// waitDispatchWideRow reads the time of a dispatch from the one ledger line that holds its id in the writers' own
// spelling. A line that names it in another spelling does not count. n is how many lines hold it.
func waitDispatchWideRow(ledger []byte, toolUse string) (ts, bad string, n int) {
	line, n := waitDispatchHeld(ledger, "tool_use_id", toolUse)
	if n != 1 {
		return "", "", n
	}
	ts = waitDispatchLastValue(line, "ts")
	row, _, _ := waitDispatchLedgerRow(line, "tool_use_id", toolUse)
	if _, ok := waitDispatchStamp(ts); !ok || row == nil || row.TS != ts || !waitDispatchSpelled(line, "ts", ts) {
		bad = "its ledger row"
	}
	return ts, bad, 1
}

// waitDispatchBadLead names the lead's line of a dispatch as the damaged record.
const waitDispatchBadLead = "its line in the lead's transcript"

var waitDispatchLeadStampRE = regexp.MustCompile(`(?s)^.*"timestamp":"([0-9T:-]*)[.0-9]*Z"`)

// waitDispatchWideLead reads the time of a dispatch without a row from the lead's transcript: from the one line that
// is no echo, holds the id and is not seen to name a role: a line that cannot be read gives its time as a damaged one. ""
// when there is no such line.
func waitDispatchWideLead(lead []byte, toolUse string) (ts, bad string) {
	pair, n := waitDispatchPair("id", toolUse), 0
	var line []byte
	record.TranscriptEachLine(lead, func(_ int, raw []byte) {
		if bytes.Contains(raw, pair) && !bytes.HasPrefix(raw, []byte(waitDispatchEcho)) {
			line = raw
			n++
		}
	})
	if n != 1 || bytes.Contains(line, []byte(`"subagent_type"`)) || waitDispatchPromptBound(line, toolUse) {
		return "", ""
	}
	m := waitDispatchLeadStampRE.FindSubmatch(line)
	if m == nil {
		return "", ""
	}
	ts = string(m[1]) + "Z"
	if strict, _, ok := waitDispatchLeadTime(lead, toolUse); !ok || strict != ts {
		return ts, waitDispatchBadLead
	}
	return ts, ""
}

// waitDispatchDamaged is what a damaged transcript of the lead still holds of a dispatch: its time, and the number of
// its line. The zero value is nothing.
type waitDispatchDamaged struct {
	TS   string
	Line int
}

// waitDispatchDamagedLead reads the time of a dispatch without a row from a transcript that is damaged, on the
// dispatch's own line or elsewhere. The one line that names the dispatch must show no role and be no line of a teammate's,
// so far as it can be read.
func waitDispatchDamagedLead(lead []byte, toolUse string) (d waitDispatchDamaged) {
	pair, n := waitDispatchPair("id", toolUse), 0
	var line []byte
	record.TranscriptEachLine(lead, func(at int, raw []byte) {
		if !bytes.HasPrefix(raw, []byte(waitDispatchEcho)) && (bytes.Contains(raw, pair) || waitDispatchIsUse(raw, toolUse)) {
			line, d.Line = raw, at
			n++
		}
	})
	if n != 1 || bytes.Contains(line, []byte(`"subagent_type"`)) || waitDispatchPromptBound(line, toolUse) {
		return waitDispatchDamaged{}
	}
	stamp := waitDispatchLineStamp(line, toolUse)
	ts, ok := waitDispatchCutSecond(stamp)
	if _, valid := waitDispatchStamp(ts); !ok || !valid || !waitDispatchSpelled(line, "timestamp", stamp) {
		return waitDispatchDamaged{}
	}
	d.TS = ts
	return d
}

// waitDispatchLineStamp is the timestamp of a transcript line that need not be whole. It is read up to where the line
// stops being JSON; a control byte there reads as a space. By then the line's own object must have given
// the id among the blocks of its message, and up to where the id and the timestamp are both read no unbroken run of damaged
// bytes may be longer than one character: a longer hole can hide the end of one record and the head of the next, whose time is another's. "" when it has not, or when the line says that it is no turn of the lead's own.
func waitDispatchLineStamp(line []byte, toolUse string) string {
	type level struct {
		object, named bool // named: the key is read, its value is next
		key           string
	}
	plain := bytes.Clone(line)
	for i, c := range plain {
		if c < ' ' {
			plain[i] = ' '
		}
	}
	var open []level
	stamp, held, both := "", false, false
	for dec := json.NewDecoder(bytes.NewReader(plain)); ; {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		delim, _ := tok.(json.Delim)
		if delim == '}' || delim == ']' {
			if open = open[:len(open)-1]; len(open) == 0 {
				break
			}
			continue
		}
		depth := len(open)
		if depth == 0 && delim != '{' {
			return ""
		}
		if depth > 0 && open[depth-1].object {
			in := &open[depth-1]
			if !in.named {
				in.key, _ = tok.(string)
				in.named = true
				continue
			}
			in.named = false
		}
		text, _ := tok.(string)
		switch {
		case depth == 1 && open[0].key == "timestamp":
			stamp = text
		case depth == 1 && (open[0].key == "type" && text != "assistant" || open[0].key == "isSidechain" && tok == true):
			return ""
		case depth == 4 && open[0].key == "message" && open[1].key == "content" && open[3].key == "id" && text == toolUse:
			held = true
		}
		if delim != 0 {
			open = append(open, level{object: delim == '{'})
		}
		if !both && held && stamp != "" {
			if both = true; waitDispatchHole(line[:dec.InputOffset()]) {
				return ""
			}
		}
	}
	if !held {
		return ""
	}
	return stamp
}

// waitDispatchHole says whether more bytes in a row than one character has are control bytes or no text.
func waitDispatchHole(data []byte) bool {
	run := 0
	for len(data) > 0 {
		c, n := utf8.DecodeRune(data)
		if c < ' ' || c == utf8.RuneError && n == 1 {
			run++
		} else {
			run = 0
		}
		if run > utf8.UTFMax {
			return true
		}
		data = data[n:]
	}
	return false
}

var waitDispatchEscapeRE = regexp.MustCompile(`\\u00[2-7][0-9A-Fa-f]`)

// waitDispatchPlain writes the letters out that a JSON text spells as escapes.
func waitDispatchPlain(data []byte) []byte {
	return waitDispatchEscapeRE.ReplaceAllFunc(data, func(esc []byte) []byte {
		b, err := strconv.ParseUint(string(esc[4:]), 16, 8)
		if err != nil {
			return esc
		}
		return []byte{byte(b)}
	})
}

// waitDispatchNames says whether a string in data opens with the id, whole or cut short after it, whatever key it has
// and however its letters, or the id's, are spelled. An id in a text that quotes another record does not count: its quote is escaped.
func waitDispatchNames(data []byte, id string) bool {
	plain, open := waitDispatchPlain(data), append([]byte(`"`), waitDispatchPlain([]byte(id))...)
	for rest := plain; ; {
		at := bytes.Index(rest, open)
		if at < 0 {
			return false
		}
		end := rest[at+len(open):]
		if (at == 0 || rest[at-1] != '\\') && (len(end) == 0 || !waitDispatchSpellable(string(end[:1]))) {
			return true
		}
		rest = rest[at+1:]
	}
}

// waitDispatchIsAbsent says whether a cause means that nothing here tells the time, as for another session's dispatch.
func waitDispatchIsAbsent(cause string) bool {
	switch cause {
	case WaitDispatchCauseID, WaitDispatchCauseNoRow, WaitDispatchCauseManyRows, WaitDispatchCauseNoAgent,
		WaitDispatchCauseNoToolUse, WaitDispatchCauseNoSession, WaitDispatchCauseNamed:
		return true
	}
	return false
}

// waitDispatchManyPlaces says that a session's teammates are not in one directory.
func waitDispatchManyPlaces(n int) string {
	return strconv.Itoa(n) + " directories hold a session of this id"
}

// waitDispatchAbsentAll is the answer of places that each say the id is absent: of the first that knows more than that
// it started no such teammate. nil when one of them says anything else.
func waitDispatchAbsentAll(wide []waitDispatchWide) (absent *waitDispatchStop) {
	for _, a := range wide {
		if a.Stop == nil || !waitDispatchIsAbsent(a.Stop.Cause) {
			return nil
		}
		if absent == nil || absent.Cause == WaitDispatchCauseNoAgent {
			absent = a.Stop
		}
	}
	return absent
}

// waitDispatchSettle joins the two readings of an id. stop is why the first gave no time. wide holds the second, once
// for each place the session's teammates were found in. A time is taken only from one place and whole records; where
// the bytes give a time that is not taken, the answer is never one of the causes that mean absent.
func waitDispatchSettle(stop *waitDispatchStop, wide []waitDispatchWide) (ts string, _ *waitDispatchStop) {
	if len(wide) == 0 && stop.Cause == WaitDispatchCauseTranscript {
		return "", waitDispatchStopAt(WaitDispatchCauseNoSession, true, stop.Why, stop.Remedy)
	}
	if waitDispatchIsAbsent(stop.Cause) {
		for _, a := range wide {
			if a.TS != "" && len(wide) != 1 {
				return "", waitDispatchStopAt(WaitDispatchCauseTranscript, true, waitDispatchManyPlaces(len(wide)),
					"Pass the tool-use id of the dispatch.")
			}
			if a.Stop != nil && !waitDispatchIsAbsent(a.Stop.Cause) {
				return "", a.Stop
			}
		}
	}
	if len(wide) != 1 {
		if absent := waitDispatchAbsentAll(wide); absent != nil && stop.Cause == WaitDispatchCauseTranscript {
			return "", absent
		}
		return "", stop
	}
	a := wide[0]
	open := waitDispatchIsAbsent(stop.Cause) || stop.Cause == WaitDispatchCauseTranscript
	switch {
	case !open:
		return "", stop
	case a.TS != "" && a.Bad == "":
		return a.TS, nil
	case a.TS != "":
		return "", waitDispatchStopAt(WaitDispatchCauseUnsure, false,
			"what would tell its time is damaged or not spelled as such records are written: "+a.Bad,
			"No dispatch time is given from such a record. Only the budget check goes by one, for an in-flight row, where the lead's line still holds its own timestamp whole.")
	case stop.Cause == WaitDispatchCauseTranscript && a.Stop != nil:
		return "", a.Stop
	}
	return "", stop
}

// waitDispatchTeammateDirLead is the lead's transcript that belongs to a directory of teammates.
func waitDispatchTeammateDirLead(dir string) string {
	return strings.TrimSuffix(dir, "/subagents") + ".jsonl"
}
