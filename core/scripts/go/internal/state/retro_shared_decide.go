package state

import (
	"bytes"
	"strings"
	"unicode/utf8"

	regexp "ai-dlc/internal/base/lazyre"
)

// retroSprintRe is a sprint number as these verbs take it. It is written into directory names as given, so a
// number with a leading zero, which names another directory than the sprint's, is not one.
var retroSprintRe = regexp.MustCompile(`^(0|[1-9][0-9]{0,8})$`)

func retroSprintOK(n string) bool { return retroSprintRe.MatchString(n) }

// retroLines is a text's lines without their line ends. A closing line end opens no further line.
func retroLines(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(s, "\n"), "\n")
}

// retroOneLine says that a value can be written on one line of a record.
func retroOneLine(vals ...string) bool {
	for _, v := range vals {
		if strings.ContainsAny(v, "\r\n\x00") {
			return false
		}
	}
	return true
}

var retroHex40Re = regexp.MustCompile(`^[0-9a-f]{40}$`)

func retroDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return s != ""
}

// retroAtoi is the number of a text retroSprintOK took.
func retroAtoi(s string) int {
	n := 0
	for i := 0; i < len(s); i++ {
		n = n*10 + int(s[i]-'0')
	}
	return n
}

func retroHas(list []string, s string) bool {
	for _, l := range list {
		if l == s {
			return true
		}
	}
	return false
}

// retroNoText is the first line, from 1, that holds a NUL or bytes that are not UTF-8; 0 when none does.
func retroNoText(data []byte) int {
	for i, l := range bytes.Split(data, []byte("\n")) {
		if !utf8.Valid(l) || bytes.IndexByte(l, 0) >= 0 {
			return i + 1
		}
	}
	return 0
}
