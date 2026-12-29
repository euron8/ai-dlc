package round

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/record"
)

// The words Values[WaitValueRefused] carries for a dispatch id that gave no time.
const (
	WaitDispatchCauseUsage      = "usage"          // the command line is not one id and at most one ledger
	WaitDispatchCauseID         = "bad-id"         // the text is no dispatch id of any form
	WaitDispatchCauseLedger     = "ledger"         // the ledger is missing or cannot be read
	WaitDispatchCauseNoRow      = "no-row"         // no ledger row answers
	WaitDispatchCauseManyRows   = "many-rows"      // more than one line of the ledger names it
	WaitDispatchCauseDamagedRow = "damaged-row"    // one line names it, and that line is not a row as rows are written
	WaitDispatchCauseTranscript = "transcript"     // this session's transcript or its teammates cannot be read, or not told apart
	WaitDispatchCauseNoSession  = "no-session"     // no session is named, or nothing of it is found
	WaitDispatchCauseNoAgent    = "no-agent"       // this session started no teammate with that agent id
	WaitDispatchCauseNamed      = "named"          // the agent id of a teammate started by name: ask for it as <name>@<team>
	WaitDispatchCauseMetaFile   = "meta-file"      // a teammate's meta file is damaged or oddly spelled, or is no text
	WaitDispatchCauseNoToolUse  = "no-tool-use-id" // the ledger row of a named teammate does not say which dispatch it was
	WaitDispatchCauseUnsure     = "unsure"         // a time is there, in a record that is damaged or oddly spelled
	WaitDispatchCauseManyTimes  = "many-times"     // two directories of teammates give it two times
	WaitDispatchCauseTime       = "time"           // the row's ts is no stamp
)

// The forms a dispatch id takes.
type waitDispatchKind int

const (
	waitDispatchBad     waitDispatchKind = iota
	waitDispatchToolUse                  // a tool-use id: one of ConvDispatchIDPrefixes and at least one byte more
	waitDispatchNamed                    // <name>@<team>
	waitDispatchAgent                    // the agent id of a teammate of this session
)

// waitDispatchClassify says which form an id has; name is the part before the @ of a waitDispatchNamed. An id is
// ASCII letters, digits, '_', '@', '.' and '-' and nothing else. A tool-use prefix is asked for first and is
// matched byte for byte. A named teammate has one @ with text on both sides.
func waitDispatchClassify(id string) (kind waitDispatchKind, name string) {
	if id == "" {
		return waitDispatchBad, ""
	}
	at, ats := -1, 0
	for i := 0; i < len(id); i++ {
		c := id[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '_', c == '.', c == '-':
		case c == '@':
			if ats++; at < 0 {
				at = i
			}
		default:
			return waitDispatchBad, ""
		}
	}
	for _, p := range ConvDispatchIDPrefixes {
		if waitHasPrefix(id, p) && len(id) > len(p) {
			return waitDispatchToolUse, ""
		}
	}
	switch {
	case ats == 0:
		return waitDispatchAgent, ""
	case ats == 1 && at > 0 && at < len(id)-1:
		return waitDispatchNamed, id[:at]
	}
	return waitDispatchBad, ""
}

// waitDispatchPair is a key and its text value as every writer of these records spells them: no blank between.
func waitDispatchPair(key, value string) []byte { return []byte(`"` + key + `":"` + value + `"`) }

// waitDispatchSpelled says whether line carries the key with a text value once only, and that value is value.
func waitDispatchSpelled(line []byte, key, value string) bool {
	return bytes.Count(line, []byte(`"`+key+`":"`)) == 1 && bytes.Contains(line, waitDispatchPair(key, value))
}

// waitDispatchLedgerRow looks a value up in the ledger's bytes under one of its keys, name or tool_use_id. n is
// how many lines name it: a line does when its bytes hold the pair, a damaged line included, or when it is a row
// whose key reads as the value however it is spelled. row and line are given only when n is 1 and that line is
// both, in valid text; row is nil otherwise.
func waitDispatchLedgerRow(data []byte, key, value string) (row *record.SpawnRow, line []byte, n int) {
	if value == "" {
		return nil, nil, 0
	}
	pair := waitDispatchPair(key, value)
	record.TranscriptEachLine(data, func(at int, raw []byte) {
		if !bytes.Contains(raw, []byte(value)) && bytes.IndexByte(raw, '\\') < 0 {
			return
		}
		held := bytes.Contains(raw, pair)
		var read *record.SpawnRow
		if rows, _ := record.SpawnParse(raw); len(rows) == 1 {
			got := rows[0].ToolUseID
			if key == "name" {
				got = rows[0].Name
			}
			if got == value {
				read = &rows[0]
				read.Line = at
			}
		}
		if !held && read == nil {
			return
		}
		n++
		row, line = nil, nil
		if n == 1 && held && read != nil && utf8.Valid(raw) {
			row, line = read, raw
		}
	})
	return row, line, n
}

// waitDispatchStamp reads a dispatch time: the stamp `2006-01-02T15:04:05Z`, after 1970, and no other form.
func waitDispatchStamp(ts string) (epoch int64, ok bool) {
	if waitDigits(ts) {
		return 0, false
	}
	epoch, ok = waitEpoch(ts)
	return epoch, ok && epoch > 0
}

// waitDispatchMetaToolUse is the dispatch a teammate's meta file names; "" when it names none.
func waitDispatchMetaToolUse(data []byte) string {
	s, ok := record.TranscriptSubagentParse("", data)
	if !ok || s.ToolUseID == "" || !utf8.Valid(data) || !waitDispatchSpelled(data, "toolUseId", s.ToolUseID) {
		return ""
	}
	return s.ToolUseID
}

// waitDispatchEcho opens a transcript line that holds a copy of the conversation and no turn of it.
const waitDispatchEcho = `{"type":"api-request`

// waitDispatchLeadTime reads when a teammate bound to no role was dispatched, from the bytes of the lead's own
// transcript: the timestamp of the one line that holds the tool use, cut to the second. ok is false unless
// exactly one line that is no echo names the id, and that line is the lead's own, is an Agent or Task tool use
// of that id, and is bound to no role: no subagent_type, and no prompt that names a role.
func waitDispatchLeadTime(data []byte, toolUse string) (ts string, epoch int64, ok bool) {
	if toolUse == "" {
		return "", 0, false
	}
	pair, n := waitDispatchPair("id", toolUse), 0
	var line []byte
	record.TranscriptEachLine(data, func(_ int, raw []byte) {
		if !bytes.Contains(raw, []byte(toolUse)) || bytes.HasPrefix(raw, []byte(waitDispatchEcho)) {
			return
		}
		if bytes.Contains(raw, pair) || waitDispatchIsUse(raw, toolUse) {
			n++
			line = raw
		}
	})
	if n != 1 || !bytes.Contains(line, pair) || !utf8.Valid(line) || !waitDispatchIsUse(line, toolUse) ||
		waitDispatchRoleBound(line, toolUse) {
		return "", 0, false
	}
	lines, _ := record.TranscriptParse(line, record.TranscriptOptions{DropSidechain: true})
	if len(lines) != 1 {
		return "", 0, false
	}
	var stamp string
	if json.Unmarshal(lines[0].Fields["timestamp"], &stamp) != nil || !waitDispatchSpelled(line, "timestamp", stamp) {
		return "", 0, false
	}
	if ts, ok = waitDispatchCutSecond(stamp); !ok {
		return "", 0, false
	}
	epoch, ok = waitDispatchStamp(ts)
	if !ok {
		return "", 0, false
	}
	return ts, epoch, true
}

// waitDispatchIsUse says whether a transcript line holds the Agent or Task tool use with that id.
func waitDispatchIsUse(raw []byte, toolUse string) bool {
	lines, _ := record.TranscriptParse(raw, record.TranscriptOptions{})
	for _, d := range record.TranscriptDispatches(lines) {
		if d.ID == toolUse {
			return true
		}
	}
	return false
}

// waitDispatchRoleBound says whether the dispatch of that id on a line is bound to a role: the line has a
// subagent_type, in its bytes or in what its escapes stand for, or the prompt names a role.
func waitDispatchRoleBound(line []byte, toolUse string) bool {
	typed := []byte(`"subagent_type"`)
	if bytes.Contains(line, typed) || waitDispatchPromptBound(line, toolUse) {
		return true
	}
	var v any
	if json.Unmarshal(line, &v) != nil {
		return true
	}
	plain, err := json.Marshal(v)
	return err != nil || bytes.Contains(plain, typed)
}

// waitDispatchPromptBound says whether a dispatch of that id on a line has a prompt that names a role as the dispatch
// guard reads it, or a prompt that is no text. A line that cannot be read, or holds no such dispatch, has none.
func waitDispatchPromptBound(line []byte, toolUse string) bool {
	lines, _ := record.TranscriptParse(line, record.TranscriptOptions{})
	for _, l := range lines {
		for _, b := range l.Blocks() {
			if b.ID != toolUse || b.Type != "tool_use" {
				continue
			}
			var in map[string]json.RawMessage
			if json.Unmarshal(b.Fields["input"], &in) != nil || in["prompt"] == nil {
				continue
			}
			var prompt string
			if json.Unmarshal(in["prompt"], &prompt) != nil {
				return true
			}
			if role, _ := record.DispatchPromptRole(record.DispatchPlain(prompt)); role != "" {
				return true
			}
		}
	}
	return false
}

// waitDispatchCutSecond drops a stamp's fraction of a second: `...:05.123Z` is `...:05Z`. ok is false when what
// stands between the seconds and the closing Z is anything but a dot and digits.
func waitDispatchCutSecond(stamp string) (string, bool) {
	const whole = len("2006-01-02T15:04:05")
	if len(stamp) <= whole || stamp[len(stamp)-1] != 'Z' {
		return "", false
	}
	if frac := stamp[whole : len(stamp)-1]; frac != "" && (frac[0] != '.' || !waitDigits(frac[1:])) {
		return "", false
	}
	return stamp[:whole] + "Z", true
}

// waitDispatchStop is why an id gave no dispatch time.
type waitDispatchStop struct {
	Cause       string // one of the WaitDispatchCause words
	Fault       bool   // the question could not be asked
	Why, Remedy string // one line each
}

func waitDispatchStopAt(cause string, fault bool, why, remedy string) *waitDispatchStop {
	return &waitDispatchStop{Cause: cause, Fault: fault, Why: waitDispatchOneLine(why), Remedy: remedy}
}

// waitDispatchCount is the refusal of a lookup that did not give one row; nil when it did.
func waitDispatchCount(row *record.SpawnRow, n int, what string) *waitDispatchStop {
	switch {
	case n == 0:
		return waitDispatchStopAt(WaitDispatchCauseNoRow, false, "the ledger holds no row for "+what,
			"Pass the id the dispatch itself returned.")
	case n > 1:
		return waitDispatchStopAt(WaitDispatchCauseManyRows, false,
			"the ledger holds "+strconv.Itoa(n)+" rows for "+what+", not one",
			"One dispatch writes one row: pass the id of the one meant.")
	case row == nil:
		return waitDispatchStopAt(WaitDispatchCauseDamagedRow, false, "the one ledger line for "+what+
			" is damaged or not spelled as rows are written", "No time is taken from such a line.")
	}
	return nil
}

// waitDispatchOneLine keeps a text on one line: a line end in it, as in a file's name, reads as a question mark.
func waitDispatchOneLine(s string) string {
	return strings.NewReplacer("\n", "?", "\r", "?").Replace(s)
}

// waitDispatchNoAgent is the refusal of an agent id no teammate of the session has.
func waitDispatchNoAgent() *waitDispatchStop {
	return waitDispatchStopAt(WaitDispatchCauseNoAgent, false, "this session started no such teammate",
		"Pass the agent id from this session's own Agent result.")
}

// waitDispatchNoUse is the refusal of an agent id whose meta file gives no tool-use id. A whole file that never had
// one is that of a teammate started by name.
func waitDispatchNoUse(meta []byte) *waitDispatchStop {
	const remedy = "A named teammate is asked for as <name>@<team>."
	if waitDispatchMetaNamed(meta) {
		return waitDispatchStopAt(WaitDispatchCauseNamed, false, "it is a teammate started by name, whose meta file holds no tool-use id", remedy)
	}
	return waitDispatchStopAt(WaitDispatchCauseMetaFile, false, "its meta file names no dispatch", remedy)
}
