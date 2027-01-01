package round

import (
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
)

// The run record: what one run of a story's canonical test command left, under keys that open with "run." and the
// shard directory's or the review file's name.

func mergeRecordRunKey(name string) string { return "run." + name }

// mergeRecordRunArgs is what the verb was asked: the shard directory or serial review file, its options, and the
// command. ok is false for arguments it cannot take.
type mergeRecordRunArgs struct {
	target, dir, frozen string
	argv                []string
}

func mergeRecordRunParse(args []string) (a mergeRecordRunArgs, ok bool) {
	if len(args) == 0 || args[0] == "" {
		return a, false
	}
	a.target, args = args[0], args[1:]
	for len(args) > 0 && (args[0] == "--dir" || args[0] == "--frozen") {
		if len(args) < 2 || args[1] == "" {
			return a, false
		}
		if args[0] == "--dir" {
			a.dir = args[1]
		} else {
			a.frozen = args[1]
		}
		args = args[2:]
	}
	if len(args) < 2 || args[0] != "--" {
		return a, false
	}
	a.argv = args[1:]
	return a, true
}

// mergeRecordRunFlat is an argument of the command as the record takes it: each line feed and tab is a blank.
var mergeRecordRunFlat = strings.NewReplacer("\n", " ", "\t", " ")

// mergeRecordRunBreak is the first argument that the record cannot take on one line. A line feed or a tab inside the
// command is none, for the invocation is recorded with a blank in its place; any other character that does not print,
// a carriage return among them, is one.
func mergeRecordRunBreak(a mergeRecordRunArgs) (text string, found bool) {
	if s, broken := mergeRecordBreak(a.target, a.dir, a.frozen); broken {
		return s, true
	}
	for _, s := range a.argv {
		if flat := mergeRecordRunFlat.Replace(s); base.ShownName(flat) != flat {
			return s, true
		}
	}
	return "", false
}

// mergeRecordRunDirOut says whether a --dir leaves the worktree: it is absolute, or climbs.
func mergeRecordRunDirOut(dir string) bool {
	return strings.HasPrefix(dir, "/") || strings.Contains("/"+dir+"/", "/../")
}

var (
	mergeRecordRunTitle   = regexp.MustCompile("\x1b\\][^\x07]*\x07")
	mergeRecordRunColour  = regexp.MustCompile("\x1b\\[[0-9;?]*[A-Za-z]")
	mergeRecordRunSession = regexp.MustCompile(`^=+ .*(passed|failed|errors?).* in [0-9.]+s`)
	mergeRecordRunCount   = regexp.MustCompile(`[0-9]+[ \t\n\v\f\r]+(passed|failed|collected|errors?)([^a-z]|$)`)
	mergeRecordRunOneTest = regexp.MustCompile(`( PASSED| FAILED).*\[ *[0-9]+%\]`)
	mergeRecordRunFiles   = regexp.MustCompile(`^[ \t\n\v\f\r]*Test Files[ \t\n\v\f\r]`)
	mergeRecordRunTests   = regexp.MustCompile(`^[ \t\n\v\f\r]*Tests[ \t\n\v\f\r]`)
)

const mergeRecordRunBlank = " \t\n\v\f\r"

// mergeRecordRunSummary is a run's own summary line. A line ends at its first zero byte. Titles, colours and carriage returns are taken out first.
// It is the last "Test Files" line joined to a "Tests" line right after it; else the last session line of the
// shape "=== 3 passed in 1.2s ==="; else the last line with a count of passed, failed, collected or errors that is
// not one test's own progress line. ok is false when the output has none, as a run that was stopped has none.
func mergeRecordRunSummary(output []byte) (line string, ok bool) {
	if len(output) == 0 {
		return "", false
	}
	lines := strings.Split(strings.TrimSuffix(string(output), "\n"), "\n")
	files, session, count := -1, -1, -1
	for i, l := range lines {
		l, _, _ = strings.Cut(l, "\x00")
		l = mergeRecordRunTitle.ReplaceAllString(l, "")
		l = mergeRecordRunColour.ReplaceAllString(l, "")
		l = strings.ReplaceAll(l, "\r", "")
		lines[i] = l
		if mergeRecordRunSession.MatchString(l) {
			session = i
		}
		if mergeRecordRunCount.MatchString(base.LowerASCII(l)) && !strings.Contains(l, "::") && !mergeRecordRunOneTest.MatchString(l) {
			count = i
		}
		if mergeRecordRunFiles.MatchString(l) {
			files = i
		}
	}
	trim := func(i int) string { return strings.Trim(lines[i], mergeRecordRunBlank+"=") }
	switch {
	case files >= 0:
		line = trim(files)
		if files+1 < len(lines) && mergeRecordRunTests.MatchString(lines[files+1]) {
			line += "; " + trim(files+1)
		}
	case session >= 0:
		line = trim(session)
	case count >= 0:
		line = trim(count)
	}
	return line, line != ""
}

// mergeRecordRunNorm is the form a recorded invocation or result is compared in: backticks and "=" gone, blanks
// run together and trimmed, line by line.
func mergeRecordRunNorm(text string) string {
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		l = strings.NewReplacer("`", "", "=", "", "\r", "").Replace(l)
		lines[i] = strings.Join(strings.FieldsFunc(l, func(r rune) bool { return strings.ContainsRune(mergeRecordRunBlank, r) }), " ")
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n")
}

// mergeRecordRunQuote is a command as one shell line that can be copied and run again: an argument of plain
// characters bare, any other in single quotes.
func mergeRecordRunQuote(argv []string) string {
	out := make([]string, len(argv))
	for i, a := range argv {
		plain := a != ""
		for j := 0; j < len(a) && plain; j++ {
			c := a[j]
			plain = c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.IndexByte("_./=:,+@-", c) >= 0
		}
		if !plain {
			a = "'" + strings.ReplaceAll(a, "'", `'\''`) + "'"
		}
		out[i] = a
	}
	return strings.Join(out, " ")
}

// mergeRecordRunInvocation is the command as the record holds it, on one line: a line feed or a tab inside an argument
// is a blank, put there before the argument is quoted, so a script is one single-quoted word that the run filter
// reads. argv is not changed, for it is also the command that is run.
func mergeRecordRunInvocation(argv []string) string {
	flat := make([]string, len(argv))
	for i, a := range argv {
		flat[i] = mergeRecordRunFlat.Replace(a)
	}
	return mergeRecordRunQuote(flat)
}

// mergeSuiteAdmitVerb is the verb of package state that waits in the box's suite queue and then runs a command. State
// imports this package, so the name stands here; a test of state runs the line it is printed in.
const mergeSuiteAdmitVerb = "session admit"

// mergeRecordRunWrapped is the command that runs the recorder through the box's suite queue. Both programs are the one
// of engine, a scripts/ai-dlc directory named by its whole path; sprint and words stand as they are given.
func mergeRecordRunWrapped(engine, sprint string, words ...string) string {
	return base.EngineCommand(engine, mergeSuiteAdmitVerb, "--sprint", sprint, "--", base.EngineCommand(engine, MergeRecordRunVerb, words...))
}

// mergeRecordRunWords is the verb's arguments as a shell reads them back.
func mergeRecordRunWords(a mergeRecordRunArgs) []string {
	words := []string{base.ShellWord(a.target)}
	if a.frozen != "" {
		words = append(words, "--frozen", base.ShellWord(a.frozen))
	}
	if a.dir != "" {
		words = append(words, "--dir", base.ShellWord(a.dir))
	}
	words = append(words, "--")
	for _, arg := range a.argv {
		words = append(words, base.ShellWord(arg))
	}
	return words
}
