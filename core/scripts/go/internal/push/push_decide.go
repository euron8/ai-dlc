package push

import (
	"slices"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// deleteOnly says whether every ref of a push is a delete: at least one ref line, and on every one the
// local sha is all zeros. No ref line at all is a push whose rules all run, and so is a line that cannot be read.
func deleteOnly(refs string) bool {
	seen := false
	for _, line := range strings.Split(refs, "\n") {
		if line == "" {
			continue
		}
		if sha, ok := localSHA(line); !ok || strings.Trim(sha, "0") != "" {
			return false
		}
		seen = true
	}
	return seen
}

// localSHA reads "<local ref> <local sha> <remote ref> <remote sha>" from its end: git writes the local ref as
// it was typed, and that may hold blanks.
func localSHA(line string) (string, bool) {
	f := strings.Split(line, " ")
	n := len(f)
	if n < 4 || !fullSHA(f[n-3]) || !fullSHA(f[n-1]) {
		return "", false
	}
	return f[n-3], true
}

func fullSHA(s string) bool {
	return (len(s) == 40 || len(s) == 64) && strings.Trim(s, "0123456789abcdef") == ""
}

// ruleEnd is how one rule of the table ended.
type ruleEnd int

const (
	rulePass ruleEnd = iota
	ruleSkip         // it skipped, for a reason its row declares
	ruleFail         // it found something, could not run, or answered what no rule may answer
)

// judgeRule reads a rule's answer. A finding beside exit 0 fails too: the rule named something wrong.
func judgeRule(res base.Result, skips []string) ruleEnd {
	switch {
	case res.Exit != 0 || len(res.Findings) > 0:
		return ruleFail
	case res.Status == "":
		return rulePass
	case res.Status == "SKIP" && res.Reason != "" && slices.Contains(skips, res.Reason):
		return ruleSkip
	}
	return ruleFail
}

// testEnd is how one of the project's tests ended. The zero value is a test nothing was heard of.
type testEnd int

const (
	testLost testEnd = iota // no verdict: it was never started, or its end was not seen
	testPass
	testFail
	testStuck // it made no progress and was stopped
)

// outcome is how the push ends. A push is REFUSED, which means "push once more", only when a test that was
// stopped for making no progress is all that is wrong.
func outcome(ruleRed bool, tests []testEnd) record.PrepushKind {
	stuck, red := false, ruleRed
	for _, t := range tests {
		stuck = stuck || t == testStuck
		red = red || t == testLost || t == testFail
	}
	switch {
	case red:
		return record.PrepushKindBlocked
	case stuck:
		return record.PrepushKindRefused
	}
	return record.PrepushKindGreen
}

const defaultWidth = 12

// pool reads how deep this push is inside another push's tests, and how many tests run at once. A push at
// depth 2 or more runs no test. A depth that is not a number of at most five digits counts as 2. width 0 is
// no limit. bad says that jobs was not a number, and the default is used.
func pool(depthText, jobs string) (depth, width int, bad bool) {
	depth, ok := small(depthText)
	if depthText != "" && !ok {
		depth = 2
	}
	if depth > 0 {
		if width, _ = Jobs(jobs, 2); width != 1 {
			width = 2
		}
		return depth, width, false
	}
	width, bad = Jobs(jobs, defaultWidth)
	return depth, width, bad
}

// Jobs reads how many may run at once: the number in text, or otherwise where there is none. bad says that text is there and is no
// number of at most five digits.
func Jobs(text string, otherwise int) (n int, bad bool) {
	if n, ok := small(text); ok {
		return n, false
	}
	return otherwise, text != ""
}

const defaultStall = 600

// stall reads how many seconds a test may go without progress.
func stall(text string) (seconds int, bad bool) {
	n, ok := small(text)
	if !ok || n == 0 {
		return defaultStall, text != ""
	}
	return n, false
}

// small reads a whole number of one to five digits.
func small(s string) (int, bool) {
	if s == "" || len(s) > 5 {
		return 0, false
	}
	n := 0
	for i := 0; i < len(s); i++ {
		if !base.IsDigitC(s[i]) {
			return 0, false
		}
		n = n*10 + int(s[i]-'0')
	}
	return n, true
}

// shortEnough says whether tests may have their temporary directories under dir: a path below it must stay
// short enough for a socket's name and for a name made from it with every slash spelled out.
func shortEnough(dir string) bool {
	return utf8.RuneCountInString(dir)+2*strings.Count(dir, "/") <= 35
}

const failuresName = "ai-dlc-fixture-failures"

// oldFailures returns, of the names in a directory, the dated copies of the failure log that go when only
// the newest keep stay. A name that is not exactly the push's own form is never returned.
func oldFailures(names []string, keep int) []string {
	var dated []string
	for _, n := range names {
		if rest, ok := strings.CutPrefix(n, failuresName+"."); ok && ownStamp(rest) {
			dated = append(dated, n)
		}
	}
	slices.Sort(dated)
	return dated[:max(0, len(dated)-keep)]
}

// ownStamp reads "20300102T030405Z.<pid>".
func ownStamp(s string) bool {
	const form = "ddddddddTddddddZ."
	if len(s) <= len(form) {
		return false
	}
	for i := 0; i < len(s); i++ {
		if i < len(form) && form[i] != 'd' {
			if s[i] != form[i] {
				return false
			}
		} else if !base.IsDigitC(s[i]) {
			return false
		}
	}
	return true
}

// why is an error as the push prints it: a path in it may be named anything.
func why(err error) string { return base.ShownName(err.Error()) }
