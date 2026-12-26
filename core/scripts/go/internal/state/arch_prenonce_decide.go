package state

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
)

// archPrenonceScan counts a sprint's entries of an escalation file and names each that does not hold exactly one
// Status line. An entry is a level two heading that carries S and the sprint's number.
func archPrenonceScan(text, sprint string) (examined int, bad []string) {
	head, at, status := "", 0, 0
	end := func() {
		if head != "" {
			examined++
			if status != 1 {
				bad = append(bad, fmt.Sprintf("  line %d, %d **Status:** line(s): %s", at, status, head))
			}
		}
		head, status = "", 0
	}
	for i, l := range retroLines(text) {
		switch {
		case strings.HasPrefix(l, "## "):
			end()
			if archCarries(l, "S"+sprint) {
				head, at = l, i+1
			}
		case strings.HasPrefix(l, "**Status:**") && head != "":
			status++
		}
	}
	end()
	return examined, bad
}

// archCarries says whether a line holds a sprint's token: S3 is not in S30.
func archCarries(l, token string) bool {
	for {
		at := strings.Index(l, token)
		if at < 0 {
			return false
		}
		l = l[at+len(token):]
		if l == "" || !base.IsDigitC(l[0]) {
			return true
		}
	}
}
