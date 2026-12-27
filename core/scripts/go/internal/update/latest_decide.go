package update

import "strings"

// latestCompare says whether version a is behind b (-1), the same (0) or ahead (1). Both are three numbers of any
// length.
func latestCompare(a, b string) int {
	x, y := strings.Split(a, "."), strings.Split(b, ".")
	for i := range x {
		m, n := strings.TrimLeft(x[i], "0"), strings.TrimLeft(y[i], "0")
		switch {
		case len(m) != len(n):
			return map[bool]int{true: -1, false: 1}[len(m) < len(n)]
		case m != n:
			return strings.Compare(m, n)
		}
	}
	return 0
}
