package prov

import (
	"errors"
	"fmt"
	"strings"

	"ai-dlc/internal/base"
)

// The reading that refuses a text two readers could take in two ways, for a rule that joins a block's values
// to other records. It takes no comment off a value and joins no line to the one above it.

// plainRareEnds are the line ends beside the newline that some readers cut a line at.
const plainRareEnds = "\v\f\x1c\x1d\x1e\u0085\u2028\u2029"

// PlainText is a file's text; an error is a file whose bytes have no one reading as lines, or are not UTF-8.
func PlainText(data []byte) (string, error) {
	for i, c := range data {
		if c == '\r' && (i+1 == len(data) || data[i+1] != '\n') {
			return "", errors.New("holds a carriage return with no newline after it")
		}
	}
	text, ok := Text(data)
	if !ok {
		return "", errors.New("is not UTF-8 text")
	}
	return text, nil
}

// PlainBlocks is a text's provenance blocks, its lines cut at newlines alone: a block opens on a line that
// holds the schema's whole opening text and closes on the next that holds the first word of the closing text.
// Outside a block nothing is looked at. An error is a block that could be read in two ways: one of its lines
// holds another line end, or the marker without the whole opening text, or its skill is not plain ASCII.
func PlainBlocks(s Schema, text string) ([]Block, error) {
	end := closeWord(s)
	var out []Block
	var body []string
	at := 0 // the line the open block opened on; 0 for none
	put := func(closed bool) {
		if at > 0 {
			out = append(out, Block{Body: strings.Join(body, "\n"), Line: at, Closed: closed})
		}
		at, body = 0, nil
	}
	for i, line := range strings.Split(text, "\n") {
		opens, marked := strings.Contains(line, s.Open), strings.Contains(line, s.Marker)
		if at == 0 && !marked {
			continue
		}
		if strings.ContainsAny(line, plainRareEnds) {
			return nil, fmt.Errorf("line %d, of a provenance block, holds a line end that is no newline", i+1)
		}
		switch {
		case opens:
			put(false)
			at = i + 1
		case at == 0:
		case marked:
			return nil, fmt.Errorf("line %d, in a provenance block, holds the block's marker and does not open one", i+1)
		case strings.Contains(line, end):
			put(true)
		default:
			if skill, ok := strings.CutPrefix(line, "skill:"); ok && !PlainPrints(strings.Trim(skill, base.Blanks)) {
				return nil, fmt.Errorf("line %d, in a provenance block, gives a skill that is not plain ASCII", i+1)
			}
			body = append(body, line)
		}
	}
	put(false)
	return out, nil
}

// PlainPrints says whether a text holds only ASCII that prints, blanks included.
func PlainPrints(s string) bool {
	for i := 0; i < len(s); i++ {
		if !base.IsPrintC(s[i]) {
			return false
		}
	}
	return true
}

// PlainField is the value of a `key: value` line at the start of a block's line, its blanks off. It is the
// first such line's; clash is set when a later one says something else.
func PlainField(body, key string) (value string, clash bool) {
	seen := false
	for _, line := range strings.Split(body, "\n") {
		v, ok := strings.CutPrefix(line, key+":")
		if !ok {
			continue
		}
		v = strings.Trim(v, base.Blanks)
		if !seen {
			value, seen = v, true
		} else if v != value {
			clash = true
		}
	}
	return value, clash
}
