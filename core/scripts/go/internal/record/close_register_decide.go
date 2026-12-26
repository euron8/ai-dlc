package record

import (
	"encoding/json"
	"errors"
	"strconv"
	"strings"
)

// CloseRegisterRow is one line of the layer-adjudication register that is not blank.
type CloseRegisterRow struct {
	Line int // counted from 1
	// Fields holds the row's values as they were written: a string, a json.Number, a bool, nil for null, a
	// []any or a map[string]any, so that a reader can tell a wrong type from an absent field. It is nil when
	// the line is not one JSON object.
	Fields map[string]any
}

var errCloseRegisterText = errors.New("not valid UTF-8")

// CloseRegisterParse reads the register's text. A row ends at a line ending of a text file (newline, carriage
// return, or the two together) and nowhere else: the line and paragraph separators, which may stand inside a
// row's prose, do not end it. A line of separators alone is no row. A line that is not one JSON object, or
// that escapes half of a surrogate pair, is a row with no Fields.
func CloseRegisterParse(data []byte) ([]CloseRegisterRow, error) {
	if !CloseTextValid(data) {
		return nil, errCloseRegisterText
	}
	var rows []CloseRegisterRow
	for i, line := range CloseTextLines(CloseTextUniversal(string(data))) {
		if line = CloseTextStrip(line); line != "" {
			rows = append(rows, CloseRegisterRow{Line: i + 1, Fields: closeRegisterObject(line)})
		}
	}
	return rows, nil
}

// closeRegisterObject is the line's JSON object, nil when it is anything else.
func closeRegisterObject(line string) map[string]any {
	if !json.Valid([]byte(line)) || closeRegisterHalfPair(line) {
		return nil
	}
	dec := json.NewDecoder(strings.NewReader(line))
	dec.UseNumber()
	var v any
	if dec.Decode(&v) != nil {
		return nil
	}
	m, _ := v.(map[string]any)
	return m
}

// closeRegisterHalfPair reports whether valid JSON text escapes a surrogate with no partner: it stands for no
// character, and two different ones would read as one text.
func closeRegisterHalfPair(s string) bool {
	unit := func(i int) (uint64, bool) {
		if i+6 > len(s) || s[i] != '\\' || s[i+1] != 'u' {
			return 0, false
		}
		n, err := strconv.ParseUint(s[i+2:i+6], 16, 32)
		return n, err == nil
	}
	for i := 0; i < len(s); {
		if s[i] != '\\' {
			i++
			continue
		}
		n, ok := unit(i)
		switch {
		case !ok:
			i += 2
		case n >= 0xdc00 && n <= 0xdfff:
			return true
		case n >= 0xd800 && n <= 0xdbff:
			if low, ok := unit(i + 6); !ok || low < 0xdc00 || low > 0xdfff {
				return true
			}
			i += 12
		default:
			i += 6
		}
	}
	return false
}
