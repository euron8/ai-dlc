package record

import (
	"math"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
)

// decSameLine says whether the shell reader's awk takes two lines for the same line: their bytes are equal, or both
// read as numbers and neither is the greater. "5.0" is "5.", and "nan" is every number.
//
// The answer is that awk's own and leans to neither side: whether "it is a quote" refuses or passes is the caller's.
func decSameLine(a, b string) bool {
	if a == b {
		return true
	}
	x, ok := decAwkNumber(a)
	if !ok {
		return false
	}
	y, ok := decAwkNumber(b)
	if !ok {
		return false
	}
	d := x - y // awk asks only for the sign of the difference: a nan has none
	return !(d < 0) && !(d > 0)
}

// decAwkNumberForm is a whole line that awk reads as a number, in lower case and without its blanks: a hexadecimal and
// its exponent, the digits of a decimal, an infinity or a nan.
var decAwkNumberForm = regexp.MustCompile(`^[+-]?(?:0x([0-9a-f]+\.?[0-9a-f]*|\.[0-9a-f]+)(?:p([+-]?[0-9]+))?|([0-9]+\.?[0-9]*|\.[0-9]+)(?:e[+-]?[0-9]+)?|(inf(?:inity)?)|(nan(?:\([^)]*\))?))$`)

const decLeastNormal = 0x1p-1022

// decAwkNumber reads a line as this system's awk (20200816) does under the C locale. White space may stand before the
// number, and only spaces, tabs and carriage returns after it. An infinity with no minus and a value too large are
// text. So is a value below the least normal number, but for a zero and for a hexadecimal that is held exactly.
func decAwkNumber(l string) (float64, bool) {
	l = base.LowerASCII(strings.TrimRight(base.TrimLeftSpaceC(l), " \t\r"))
	m := decAwkNumberForm.FindStringSubmatch(l)
	if m == nil {
		return 0, false
	}
	hex, exp, dec := m[1], m[2], m[3]
	switch {
	case m[4] != "":
		return math.Inf(-1), l[0] == '-'
	case m[5] != "":
		return math.NaN(), true
	case hex != "" && exp == "":
		l += "p0" // the form Go reads
	}
	v, err := strconv.ParseFloat(l, 64)
	switch {
	case err != nil:
		return 0, false
	case !strings.ContainsAny(hex+dec, "123456789abcdef"):
		return v, true
	case hex != "":
		return v, math.Abs(v) >= decLeastNormal || decHexHeld(hex, exp)
	case v == -decLeastNormal:
		// A negative decimal rounded up to it is text in one stretch of digits, as measured on that awk.
		digits := strings.TrimLeft(strings.Replace(dec, ".", "", 1), "0")
		return v, digits < "2225073858507201137" || digits >= "2225073858507201261"
	}
	return v, math.Abs(v) >= decLeastNormal
}

// decHexHeld says whether a hexadecimal below the least normal number is a whole count of the least step, 2 to -1074.
func decHexHeld(digits, exp string) bool {
	p := 0
	if exp != "" {
		var err error
		if p, err = strconv.Atoi(exp); err != nil {
			return false
		}
	}
	whole, part, _ := strings.Cut(digits, ".")
	all := whole + part
	last := strings.TrimRight(all, "0")
	d, _ := strconv.ParseUint(last[len(last)-1:], 16, 8)
	low := p + 4*(len(whole)-len(last)) // the place of the last digit's lowest bit
	for ; d&1 == 0; d >>= 1 {
		low++
	}
	return low >= -1074
}
