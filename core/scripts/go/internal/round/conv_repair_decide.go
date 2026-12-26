package round

import (
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// The three readers of a repair record's fields that other units call. Each takes the label and the record's
// bytes. A label opens its line after blanks and dashes, may be wrapped in at most two of `*`, `_` and
// backtick on each side, and its colon follows at once; the label is matched as written, byte for byte. A record
// that reads two ways by locale gives nothing: each of the three says where. So does a label that is not made of ASCII
// letters, digits, `_` and `-` alone.

// convRepairPlain says whether a label is one these readers take.
func convRepairPlain(label string) bool {
	return label != "" && !strings.ContainsFunc(label, func(c rune) bool {
		return c >= utf8.RuneSelf || !base.IsAlnumC(byte(c)) && c != '_' && c != '-'
	})
}

// ConvRepairField says whether any line of a record carries the label. A line whose colon is followed at once by a
// byte that starts no UTF-8 character does not.
func ConvRepairField(label string, text []byte) bool {
	if !convRepairPlain(label) {
		return false
	}
	for _, line := range record.ConvRepairLines(text) {
		if rest, ok := record.ConvRepairLabel(line, label); ok {
			if c, n := utf8.DecodeRuneInString(rest); c != utf8.RuneError || n != 1 {
				return true
			}
		}
	}
	return false
}

// convRepairRest is what follows the label's colon on the first line that carries it. ok is false when no line
// does, and when a line up to that one is not UTF-8 text, holds a NUL or carries the label behind a
// blank outside ASCII.
func convRepairRest(label string, text []byte) (rest string, ok bool) {
	if !convRepairPlain(label) {
		return "", false
	}
	for _, line := range record.ConvRepairLines(text) {
		if !utf8.ValidString(line) || strings.IndexByte(line, 0) >= 0 {
			return "", false
		}
		if rest, ok = record.ConvRepairLabel(line, label); ok {
			return rest, true
		}
		if _, wide := record.ConvRepairLabel(convHWide(line), label); wide {
			return "", false
		}
	}
	return "", false
}

// ConvRepairValue is the first word of the value on the first line that carries the label, emphasis and
// backticks removed; "" when no line carries it, when that line's value has no first word or one that holds a
// blank outside ASCII, and when a line up to it is not UTF-8 text or holds a NUL.
func ConvRepairValue(label string, text []byte) string {
	rest, ok := convRepairRest(label, text)
	if !ok {
		return ""
	}
	if v := record.ConvRepairFirst(rest); !convWideBlank(v) {
		return v
	}
	return ""
}

// ConvRepairList is the whole value on the first line that carries the label, as its words: emphasis,
// backticks, brackets and quote marks removed, cut at commas, spaces and tabs; nil when no line carries it, when
// its first word holds a blank outside ASCII, and when a line up to it is not UTF-8 text or holds a NUL.
func ConvRepairList(label string, text []byte) []string {
	rest, ok := convRepairRest(label, text)
	if !ok {
		return nil
	}
	words := record.ConvRepairWords(rest)
	if len(words) > 0 && convWideBlank(words[0]) {
		return nil
	}
	return words
}
