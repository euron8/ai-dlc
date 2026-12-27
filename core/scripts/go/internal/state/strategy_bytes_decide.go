package state

import (
	"strings"

	"ai-dlc/internal/base"
)

// strategyDigits says whether s holds nothing but the digits 0 to 9.
func strategyDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if !base.IsDigitC(s[i]) {
			return false
		}
	}
	return true
}

// strategyEmpty says whether a cell holds nothing but space, in the C locale or in a UTF-8 one.
func strategyEmpty(cell string) bool { return strings.TrimFunc(cell, base.IsSpaceEither) == "" }

// strategyLess compares two runs of digits as decimal numbers of any length.
func strategyLess(a, b string) bool {
	a, b = strings.TrimLeft(a, "0"), strings.TrimLeft(b, "0")
	if len(a) != len(b) {
		return len(a) < len(b)
	}
	return a < b
}
