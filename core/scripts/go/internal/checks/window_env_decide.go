package checks

import (
	"fmt"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
)

// windowNumberCap bounds every number a setting may hold, so that no sum or product of them can overflow.
const windowNumberCap = 1_000_000_000_000

// windowInteger reads a whole number from a setting. Unset or empty is def. A sign other than one leading
// minus, a leading zero, a blank, and anything past the cap are an error: a setting is never read as something
// near what it says.
func windowInteger(name, raw string, def int64) (int64, error) {
	if raw == "" {
		return def, nil
	}
	digits, neg := strings.CutPrefix(raw, "-")
	ok := digits != "" && (digits == "0" || digits[0] != '0')
	for i := 0; ok && i < len(digits); i++ {
		ok = base.IsDigitC(digits[i])
	}
	n, err := strconv.ParseInt(digits, 10, 64)
	if !ok || err != nil || n > windowNumberCap {
		return 0, fmt.Errorf("%s must be a whole number in plain digits, got %q", name, raw)
	}
	if neg {
		n = -n
	}
	return n, nil
}

// windowCount is windowInteger for a setting that cannot be below min.
func windowCount(name, raw string, def, min int64) (int64, error) {
	n, err := windowInteger(name, raw, def)
	if err == nil && n < min {
		err = fmt.Errorf("%s must be at least %d, got %q", name, min, raw)
	}
	return n, err
}
