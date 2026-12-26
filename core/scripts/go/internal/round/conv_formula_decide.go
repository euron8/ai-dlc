package round

import (
	"math"
	"strconv"
	"strings"
)

// The two ceilings a pass is held to when it asks to close its series.
const (
	ConvCriticalExitCeiling = 0
	ConvMajorExitCeiling    = 3
)

// The verdict and the measure a provisional pass carries, and the answer that its bytes are the merge's own.
const (
	convNotMet   = "EXIT_CONDITION_NOT_MET"
	convWords    = "words"
	convAttested = "attested"
)

// convNumber reads a count as a comparison reads it: decimal, blanks at the ends and a sign allowed.
func convNumber(s string) (int64, bool) {
	n, err := strconv.ParseInt(strings.TrimRight(strings.TrimLeft(s, " \t\n\v\f\r"), " \t"), 10, 64)
	return n, err == nil
}

// convTerm reads a count as a sum reads it: a leading zero makes it octal, and an 8 or a 9 after one is no
// number at all.
func convTerm(s string) (int64, bool) {
	s = strings.Trim(s, " \t\n")
	neg := strings.HasPrefix(s, "-")
	if neg || strings.HasPrefix(s, "+") {
		s = s[1:]
	}
	if s == "" {
		return 0, false
	}
	base := int64(10)
	if s[0] == '0' {
		base = 8
	}
	var n int64
	for i := 0; i < len(s); i++ {
		d := int64(s[i]) - '0'
		if d < 0 || d >= base {
			return 0, false
		}
		n = n*base + d
	}
	if neg {
		n = -n
	}
	return n, true
}

// convDigits says whether s is one or more digits and nothing else.
func convDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return s != ""
}

// ConvBlockingMajor is how many MAJOR findings of a pass block its exit: major less the larger of underived
// and repairIntroduced, so one finding in both classes is taken off once. The three are counts as a pass
// header spells them, "" for one it does not carry. An underived count above major takes nothing off, nor does
// a larger class above major; what is no number takes nothing off. ok is false when the counts are digits that
// cannot be subtracted (08): blocking is then major as it stands, and nothing may be decided on it.
func ConvBlockingMajor(major, underived, repairIntroduced string) (blocking string, ok bool) {
	if underived == "" {
		underived = "0"
	}
	if repairIntroduced == "" {
		repairIntroduced = "0"
	}
	m, okM := convNumber(major)
	u, okU := convNumber(underived)
	if major == "" || !okM || !okU || u > m {
		return major, true
	}
	off, offText := u, underived
	if r, ok := convNumber(repairIntroduced); ok && r > off {
		off, offText = r, repairIntroduced
	}
	if off > m {
		return major, true
	}
	mt, ok1 := convTerm(major)
	ot, ok2 := convTerm(offText)
	if !ok1 || !ok2 {
		return major, false
	}
	return strconv.FormatInt(mt-ot, 10), true
}

// ConvProvisionalCounts says whether a pass is inside the MAJOR ceiling only because its repair-introduced
// findings were taken off: no CRITICAL, more than ceiling MAJORs beside the underived ones, and no more than
// ceiling blocking. A count that is absent or is not plain digits: not provisional. ok is false when the
// counts are digits that cannot be summed (08): nothing may be decided on such a pass.
func ConvProvisionalCounts(ceiling int, critical, major, underived, repairIntroduced string) (provisional, ok bool) {
	for _, n := range []string{critical, major, underived, repairIntroduced} {
		if !convDigits(n) {
			return false, true
		}
	}
	if c, ok := convNumber(critical); !ok || c != 0 {
		return false, true
	}
	m, ok1 := convTerm(major)
	u, ok2 := convTerm(underived)
	if !ok1 || !ok2 {
		return false, false
	}
	if m-u <= int64(ceiling) {
		return false, true
	}
	blocking, ok := ConvBlockingMajor(major, underived, repairIntroduced)
	if !ok {
		return false, false
	}
	b, isNum := convNumber(blocking)
	return isNum && b <= int64(ceiling), true
}

// ConvPassHeader is what a pass header says that decides whether the pass is provisional. Merged: the header
// carries the merge's own list of shard ids. Attestation: "attested" when the newest row the merge wrote for
// the file records its bytes. Every other field is the header's text, "" when absent.
type ConvPassHeader struct {
	Merged                             bool
	Attestation, Measure, Verdict      string
	Critical, Major, Underived, Repair string
}

// ConvProvisionalPass says whether a pass is provisional: merged, attested, measured by words, stamped not
// met, and inside the ceiling only through its repair-introduced findings. Such a pass closes nothing; one
// full-width pass after it decides. ok is ConvProvisionalCounts'.
func ConvProvisionalPass(ceiling int, p ConvPassHeader) (provisional, ok bool) {
	if !p.Merged || p.Attestation != convAttested || p.Measure != convWords || p.Verdict != convNotMet {
		return false, true
	}
	return ConvProvisionalCounts(ceiling, p.Critical, p.Major, p.Underived, p.Repair)
}

// convPad is a pass number as an ordering key spells it, in three digits or more. A number that opens with a
// zero is octal, and is 0 when it holds an 8 or a 9.
func convPad(digits string) string {
	base := uint64(10)
	if digits[0] == '0' {
		if base = 8; strings.ContainsAny(digits, "89") {
			return "000"
		}
	}
	var n uint64
	for i := 0; i < len(digits); i++ {
		d := uint64(digits[i] - '0')
		if n > (math.MaxInt64-d)/base {
			n = math.MaxInt64
			break
		}
		n = n*base + d
	}
	s := strconv.FormatUint(n, 10)
	for len(s) < 3 {
		s = "0" + s
	}
	return s
}
