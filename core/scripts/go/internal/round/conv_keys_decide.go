package round

import (
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
)

// ConvDispatchIDPattern is a real dispatch id, whole: the harness's two spellings, and a local model's call id.
const ConvDispatchIDPattern = `^(toolu_[0-9A-Za-z_-]{24}|toolu_[0-9]{13}_[0-9]+|call_[0-9a-f]{32})$`

// ConvDispatchIDPrefixes are the openings a value must have to count as carrying a dispatch id at all. Every
// form of ConvDispatchIDPattern opens with one of them.
var ConvDispatchIDPrefixes = []string{"toolu_", "call_"}

// ConvAtKey is the ordering key of an invoked_at: the seconds, a dot, and the fraction filled up to nine
// digits, so a time with a fraction and one without compare as text in the order of time.
func ConvAtKey(at string) string {
	head, frac := at, ""
	if len(at) > 19 {
		head, frac = at[:19], at[19:]
	}
	frac = strings.TrimSuffix(strings.TrimPrefix(frac, "."), "Z")
	return head + "." + (frac + "000000000")[:9]
}

var convPassToken = regexp.MustCompile(`(pass|p)[0-9]+`)

// ConvOrderKey is the pass number a file name carries, in three digits or more: the last `pass<N>` or `p<N>`
// in the name less its `.md`. "" when the name carries none.
func ConvOrderKey(path string) string {
	name := strings.TrimRight(path, "/")
	name = strings.TrimSuffix(name[strings.LastIndex(name, "/")+1:], ".md")
	all := convPassToken.FindAllString(name, -1)
	if len(all) == 0 {
		return ""
	}
	return convPad(strings.TrimLeft(all[len(all)-1], "pas"))
}

// ConvBlockField is the value of the first line of a key inside a provenance block, without the blanks after
// the colon and otherwise as it stands; "" when there is none.
func ConvBlockField(data []byte, key string) string {
	in := false
	for _, l := range mergeAdvLines(data) {
		if strings.Contains(l, mergeAdvBlockOpen) {
			in = true
			continue
		}
		if strings.Contains(l, mergeAdvBlockClose) {
			in = false
		}
		if in && strings.HasPrefix(l, key+":") {
			return strings.TrimLeft(l[len(key)+1:], " \t")
		}
	}
	return ""
}

// convOnlyDigits drops every byte that is no digit.
func convOnlyDigits(s string) string {
	return strings.Map(func(r rune) rune {
		if r < '0' || r > '9' {
			return -1
		}
		return r
	}, s)
}

// ConvSeverityCount is how many findings of a class (CRITICAL, MAJOR, MINOR) a pass declares: the digits of
// its `findings_<class>` field or, when that has none, the number before the class in its `findings` line.
// "" when neither gives one.
func ConvSeverityCount(data []byte, class string) string {
	if n := convOnlyDigits(ConvBlockField(data, "findings_"+base.LowerASCII(class))); n != "" {
		return n
	}
	re := regexp.MustCompile(`[0-9]+ +` + regexp.QuoteMeta(base.LowerASCII(class)))
	return convOnlyDigits(re.FindString(base.LowerASCII(ConvBlockField(data, "findings"))))
}
