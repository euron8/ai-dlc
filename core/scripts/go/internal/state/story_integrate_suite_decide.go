package state

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"ai-dlc/internal/base"
)

// The two vocabularies a suite's lines are read in, line by line. `0 passed` is no pass line. A summary row of
// the registry's runner (`RAN, CLEAN:`, `RAN, FLAGGED:`) has a colon where a check's own line has a space and
// a name, and is neither.
const (
	storyIntegratePassPattern = `^(ok |PASS|[[:space:]]+ok )|(^|[^[:alnum:]_.])[1-9][0-9]* passed|^[[:space:]]*RAN, CLEAN `
	storyIntegrateFailPattern = `^(not ok |FAIL|FAILED)|^[[:space:]]*RAN, FLAGGED `
)

var (
	storyIntegratePassRE   = regexp.MustCompile(storyIntegratePassPattern)
	storyIntegrateFailRE   = regexp.MustCompile(storyIntegrateFailPattern)
	storyIntegrateColourRE = regexp.MustCompile("\x1b" + `\[[0-9;]*m`)
)

const (
	storyIntegrateShown = 40  // failing lines the summary holds at most
	storyIntegrateWidth = 200 // characters of each
)

// storyIntegrateSuite is what a finished suite's exit and log say.
type storyIntegrateSuite struct {
	Exit, Pass, Fail int
	Failing          []string // the first of the failing lines, cut
}

// storyIntegrateReadSuite counts the pass and the failing lines of a log, colour escapes taken out first.
func storyIntegrateReadSuite(exit int, log string) storyIntegrateSuite {
	s := storyIntegrateSuite{Exit: exit}
	for _, l := range storyIntegrateLines(storyIntegrateColourRE.ReplaceAllLiteralString(log, "")) {
		if storyIntegratePassRE.MatchString(l) {
			s.Pass++
		}
		if storyIntegrateFailRE.MatchString(l) {
			s.Fail++
			if len(s.Failing) < storyIntegrateShown {
				s.Failing = append(s.Failing, storyIntegrateCut(l, storyIntegrateWidth))
			}
		}
	}
	return s
}

// storyIntegrateCut is the first n characters of a line; a byte that is no character counts as one.
func storyIntegrateCut(l string, n int) string {
	for i := range l {
		if n == 0 {
			return l[:i]
		}
		n--
	}
	return l
}

// unmatched: the suite failed and no line says what failed. vacuous: it passed and no line says what passed.
func (s storyIntegrateSuite) unmatched() bool { return s.Exit != 0 && s.Fail == 0 }
func (s storyIntegrateSuite) vacuous() bool   { return s.Exit == 0 && s.Pass == 0 }

// keepLog says whether the full log is kept: only where the summary cannot say what happened.
func (s storyIntegrateSuite) keepLog() bool { return s.unmatched() || s.vacuous() }

// storyIntegrateSuiteOpen is the text of the summary file from before the suite starts until it has been judged,
// and of an earlier run's when a run ends before that.
const storyIntegrateSuiteOpen = StoryIntegrateSuiteOpen + ": no answer of the last run's suite is written; this file says nothing about the tree\n"

// summary is the text of the summary file.
func (s storyIntegrateSuite) summary(logPath string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "suite_exit: %d\npass_lines: %d\nfail_lines: %d\n", s.Exit, s.Pass, s.Fail)
	for _, l := range s.Failing {
		b.WriteString("failing: " + l + "\n")
	}
	if s.unmatched() {
		fmt.Fprintf(&b, "unmatched: the suite exited %d but no line matched the failing-line pattern %s; read the full suite log at %s\n", s.Exit, storyIntegrateFailPattern, base.ShownName(logPath))
	}
	if s.vacuous() {
		fmt.Fprintf(&b, "vacuous: the suite exited 0 but no line matched the pass-line pattern %s; read the full suite log at %s\n", storyIntegratePassPattern, base.ShownName(logPath))
	}
	return b.String()
}

// finding is the finding on the suite's own answer, "" for none.
func (s storyIntegrateSuite) finding() string {
	switch {
	case s.Exit != 0:
		return fmt.Sprintf("%s %d", StoryIntegrateSuiteFail, s.Exit)
	case s.vacuous():
		return StoryIntegrateSuiteVacuous
	}
	return ""
}

// storyIntegrateLogName is the log's name; try counts from 1, for a second log of the same second.
func storyIntegrateLogName(now time.Time, try int) string {
	name := "integrate-suite-" + now.UTC().Format("20060102T150405Z")
	if try > 1 {
		name += fmt.Sprintf("-%d", try)
	}
	return name + ".log"
}
