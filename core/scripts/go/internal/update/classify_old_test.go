package update

import (
	"compress/gzip"
	"io"
	"os"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// The shell engine's answers to the questions of the tests here, recorded while it was there (basetest.Kept). A
// question is the locale, a digest of the files the script was asked about, the script and its arguments. A test
// that lays another project than the recorded one fails; what its repository holds beside its files is not in the
// digest. The test that recorded them ran the scripts and is gone with them; the answers were taken at 0.1461.0, those on the
// layer contract at 0.1500.0.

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

// classifyOldText is a file of this release as it was when the answers were recorded: the shipped one goes on changing,
// and nothing can be asked again. It is packed, because it is no second copy to read.
func classifyOldText(t *testing.T, name string) string {
	t.Helper()
	f, err := os.Open("testdata/answers/kept/" + name + ".gz")
	must(t, err)
	defer f.Close()
	z, err := gzip.NewReader(f)
	must(t, err)
	text, err := io.ReadAll(z)
	must(t, err)
	return string(text)
}

// ask is the answer of a script. about is the directory it was asked about, "" where the arguments hold it all.
func (o classifyOld) ask(t *testing.T, locale, about, script string, args ...string) base.Out {
	t.Helper()
	a := o.calls.Answer(append([]string{locale, classifyDigest(t, about), script}, args...)...)
	return base.Out{Exit: a.Exit, Stdout: []byte(a.Out), Stderr: []byte(a.Err)}
}
