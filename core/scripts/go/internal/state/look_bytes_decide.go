package state

import (
	"strings"

	"ai-dlc/internal/base"
)

// lookLines is a text's lines. A last line with no line end is a line; an empty text has none.
func lookLines(data []byte) []string {
	if len(data) == 0 {
		return nil
	}
	return strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
}

// lookNumber reads a number from 1 written without a leading zero.
func lookNumber(s string) (n int, ok bool) {
	if s == "" || len(s) > 9 || s[0] == '0' {
		return 0, false
	}
	for i := 0; i < len(s); i++ {
		if !base.IsDigitC(s[i]) {
			return 0, false
		}
		n = n*10 + int(s[i]-'0')
	}
	return n, true
}
