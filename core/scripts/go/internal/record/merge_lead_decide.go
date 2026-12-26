package record

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
)

// A story's lead record is one file of plain "key: value" lines, named s<sprint>-<index>.

// MergeLeadLine is one line of a lead record.
type MergeLeadLine struct{ Key, Value string }

// ErrMergeLeadValue: a key or a value holding a line break. Each is one line of the record.
var ErrMergeLeadValue = errors.New("holds a line break")

// MergeLeadBreak says whether a text holds a line feed or a carriage return.
func MergeLeadBreak(s string) bool { return strings.ContainsAny(s, "\n\r") }

// mergeLeadCheck refuses the first line whose key or value holds a line break or a zero byte.
func mergeLeadCheck(lines []MergeLeadLine) error {
	for _, l := range lines {
		for _, s := range []string{l.Key, l.Value} {
			if MergeLeadBreak(s) {
				return fmt.Errorf("%q %w", s, ErrMergeLeadValue)
			}
			if strings.Contains(s, "\x00") {
				return fmt.Errorf("%q holds a zero byte", s)
			}
		}
	}
	return nil
}

// MergeLeadIndexOK says whether a story index may key a lead record: ASCII letters, digits, "_" and "-", not
// empty and not opening with "-". The name is one path component, so it never holds "/" or ".".
func MergeLeadIndexOK(idx string) bool {
	if idx == "" || idx[0] == '-' {
		return false
	}
	for i := 0; i < len(idx); i++ {
		c := idx[i]
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '-') {
			return false
		}
	}
	return true
}

// MergeLeadName is the name of a story's record. ok is false for a sprint that is not digits or an index that
// may not key a record.
func MergeLeadName(sprint, idx string) (name string, ok bool) {
	if !mergeDigits(sprint) || !MergeLeadIndexOK(idx) {
		return "", false
	}
	return "s" + sprint + "-" + idx, true
}

// MergeLeadNameSplit reads a record's name back. ok is false for a name that is not s<digits>-<index>.
func MergeLeadNameSplit(name string) (sprint, idx string, ok bool) {
	head, idx, dash := strings.Cut(name, "-")
	if !dash || !strings.HasPrefix(head, "s") || !mergeDigits(head[1:]) || !MergeLeadIndexOK(idx) {
		return "", "", false
	}
	return head[1:], idx, true
}

func mergeDigits(s string) bool { return s != "" && strings.Trim(s, "0123456789") == "" }

// MergeLeadTextGet is the value on the first line of a key.
func MergeLeadTextGet(data []byte, key string) (value string, found bool) {
	for _, l := range mergeLines(data) {
		if v, ok := strings.CutPrefix(l, key+": "); ok {
			return v, true
		}
	}
	return "", false
}

// MergeLeadTextPut takes every line of the key out and adds the new one at the end. Every other line stays as
// it is, in its order.
func MergeLeadTextPut(data []byte, key, value string) []byte {
	var b bytes.Buffer
	for _, l := range mergeLines(data) {
		if !strings.HasPrefix(l, key+": ") {
			b.WriteString(l + "\n")
		}
	}
	b.WriteString(key + ": " + value + "\n")
	return b.Bytes()
}

// mergeLines is a file's lines, a last one without a newline included.
func mergeLines(data []byte) []string {
	if len(data) == 0 {
		return nil
	}
	return strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
}
