package update

import (
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// The shell engine's answers to the questions of the tests here, recorded while it was there (basetest.Kept). A
// question is the locale, a digest of the files the script was asked about, the script and its arguments. A test
// that lays another project than the recorded one fails; what its repository holds beside its files is not in the
// digest. testdata/answers/record holds what recorded them.

type classifyOldFile struct{ kept *basetest.KeptFile }

type classifyOld struct{ calls *basetest.KeptCalls }

func classifyRecorded(t *testing.T, count int) classifyOldFile {
	t.Helper()
	return classifyOldFile{basetest.Kept(t, count)}
}

// of is the answers to one test or subtest. dist and root are the release clone and the project it asks about.
func (f classifyOldFile) of(t *testing.T, dist, root string) classifyOld {
	t.Helper()
	return classifyOld{f.kept.Calls(t, "{DIST}", dist, "{ROOT}", root, "{OUT}", record.OutputName, "{SH}", "scripts/ai-dlc/")}
}

// token names another place that stands in a question or an answer.
func (o classifyOld) token(name, at string) { o.calls.Token(name, at) }

// ask is the answer of a script. about is the directory it was asked about, "" where the arguments hold it all.
func (o classifyOld) ask(t *testing.T, locale, about, script string, args ...string) base.Out {
	t.Helper()
	a := o.calls.Answer(append([]string{locale, classifyDigest(t, about), script}, args...)...)
	return base.Out{Exit: a.Exit, Stdout: []byte(a.Out), Stderr: []byte(a.Err)}
}
