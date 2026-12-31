package round

import (
	"sort"
	"strings"
	"time"
)

// Which adversarial series is live in the declared sprint. This is not the state of a series: a caller asks
// this first and then asks ConvergeState about the answer.

// The scopes of an answer.
const (
	ConvLiveScopeSeries      = "series"      // a live series was picked
	ConvLiveScopeNone        = "none"        // the sprint's directory holds no conforming pass, or no sprint directory exists at all
	ConvLiveScopeUnresolved  = "unresolved"  // the sprint id is empty or not digits, or a directory or a pass file could not be read
	ConvLiveScopePending     = "pending"     // a sprint before its first artifact
	ConvLiveScopeMisdeclared = "misdeclared" // the sprint's directory is absent while other sprints' exist
	ConvLiveScopeDamaged     = "damaged"     // a NUL byte in a sprint status file leaves the sprint id unread
)

// ConvLive is the answer.
type ConvLive struct {
	Sprint string // the sprint id, digits; "" when unresolved
	Dir    string // the sprint's directory under the planning directory; "" when unresolved
	Series string // the prefix to hand to ConvergeState; "" unless Scope is series
	Scope  string
	Unread string // with scope unresolved or damaged: what could not be read; "" when nothing failed
}

// ConvLiveFile is one entry of the sprint's directory that is not a directory.
type ConvLiveFile struct {
	Name    string
	ModTime time.Time
}

func convLiveDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// convLiveNumber is a digit string with its leading zeros gone, so that two compare as numbers by length and
// then by bytes.
func convLiveNumber(s string) string {
	for len(s) > 1 && s[0] == '0' {
		s = s[1:]
	}
	return s
}

func convLiveGreater(a, b string) bool {
	a, b = convLiveNumber(a), convLiveNumber(b)
	if len(a) != len(b) {
		return len(a) > len(b)
	}
	return a > b
}

// convLiveBefore is the number one below a digit string above zero.
func convLiveBefore(s string) string {
	b := []byte(convLiveNumber(s))
	for i := len(b) - 1; i >= 0; i-- {
		if b[i] > '0' {
			b[i]--
			break
		}
		b[i] = '9'
	}
	return convLiveNumber(string(b))
}

// convLiveSprintDir says whether a name under the planning directory is taken for a sprint's directory: `s`
// and a digit open it.
func convLiveSprintDir(name string) bool {
	return len(name) >= 2 && name[0] == 's' && name[1] >= '0' && name[1] <= '9'
}

// convLivePrefix is a pass file's name with its pass token cut: the name must END `p<digits>.md` or
// `pass<digits>.md`. ok is false for a name that does not, for one that opens with a dot, and for one that
// does not carry `adversarial` before the token.
func convLivePrefix(name string) (prefix string, ok bool) {
	const md = ".md"
	if strings.HasPrefix(name, ".") || !strings.HasSuffix(name, md) {
		return "", false
	}
	i := len(name) - len(md)
	d := i
	for d > 0 && name[d-1] >= '0' && name[d-1] <= '9' {
		d--
	}
	if d == i || d == 0 {
		return "", false
	}
	switch {
	case strings.HasSuffix(name[:d], "pass"):
		prefix = name[:d-len("pass")]
	case name[d-1] == 'p':
		prefix = name[:d-1]
	default:
		return "", false
	}
	if !strings.Contains(prefix, "adversarial") {
		return "", false
	}
	return prefix, true
}

// convLiveRecord says whether a prefix is a record's and not a series': `-resolution-` or `-repair-` stands
// after `adversarial` in it.
func convLiveRecord(prefix string) bool {
	a := strings.Index(prefix, "adversarial")
	if a < 0 {
		return false
	}
	tail := prefix[a+len("adversarial"):]
	return strings.Contains(tail, "-resolution-") || strings.Contains(tail, "-repair-")
}

// ConvLivePick decides. sprint is the sprint id as it was answered; hasDir says whether the sprint's own
// directory exists; sprintDirs are the names of the directories under the planning directory that open with
// `s` and a digit; files are the entries of the sprint's directory that are not directories. It answers the
// scope and, for scope series, the name prefix of the series. The newest file wins, and of two written at one
// time the one whose name sorts first; a name that does not end in the pass token is never a candidate.
func ConvLivePick(sprint string, hasDir bool, sprintDirs []string, files []ConvLiveFile) (scope, prefix string) {
	if !convLiveDigits(sprint) {
		return ConvLiveScopeUnresolved, ""
	}
	if !hasDir {
		before, later, any := false, false, false
		for _, d := range sprintDirs {
			if !convLiveSprintDir(d) {
				continue
			}
			any = true
			if d == "s"+convLiveBefore(sprint) {
				before = true
			}
			if convLiveDigits(d[1:]) && convLiveGreater(d[1:], sprint) {
				later = true
			}
		}
		switch {
		case !any:
			return ConvLiveScopeNone, ""
		case convLiveGreater(sprint, "1") && before && !later:
			return ConvLiveScopePending, ""
		}
		return ConvLiveScopeMisdeclared, ""
	}
	sorted := append([]ConvLiveFile(nil), files...)
	sort.SliceStable(sorted, func(i, j int) bool {
		if !sorted[i].ModTime.Equal(sorted[j].ModTime) {
			return sorted[i].ModTime.After(sorted[j].ModTime)
		}
		return sorted[i].Name < sorted[j].Name
	})
	for _, f := range sorted {
		p, ok := convLivePrefix(f.Name)
		if !ok || convLiveRecord(p) {
			continue
		}
		return ConvLiveScopeSeries, p
	}
	return ConvLiveScopeNone, ""
}
