package share

import (
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"
)

// Each fault is told, beside the table that fits.
func TestFaults(t *testing.T) {
	table := map[string]string{"one": `^TestA`, "two": `^TestB`}
	tests := []string{"TestRest", "TestA", "TestAlso", "TestB"}
	both := map[string]bool{"one": true, "two": true}
	for _, c := range []struct {
		name     string
		table    map[string]string
		tests    []string
		packages map[string]bool
		want     []string
	}{
		{"it fits, and a test in no pattern is no fault", table, tests, both, nil},
		{"a test in two shares", map[string]string{"one": `^TestA`, "two": `^Test(B|Al)`}, tests, both,
			[]string{"TestAlso is in more than one share: one, two"}},
		{"a pattern with no test", table, tests[:3], both,
			[]string{"no test is matched by ^TestB, the pattern of package two"}},
		{"a package with no test file", table, tests, map[string]bool{"one": true},
			[]string{"the table names package two, whose two_test.go does not run its share"}},
		{"a package that does not run its share", table, tests, map[string]bool{"one": true, "two": false},
			[]string{"the table names package two, whose two_test.go does not run its share"}},
		{"a package that the table does not name", table, tests, map[string]bool{"one": true, "three": true, "two": true},
			[]string{"package three has a test file, and the table does not name it"}},
	} {
		if got := faults(c.table, c.tests, c.packages); !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, not %q", c.name, got, c.want)
		}
	}
}

// A file counts only when go test runs the share from it on every system.
func TestRunsShare(t *testing.T) {
	const good = "package one\n" + runs
	for _, c := range []struct {
		name, file, text string
		want             bool
	}{
		{"as it is", "one_test.go", good, true},
		{"another test in its place", "one_test.go", "package one\n\nfunc TestShare(t *testing.T) {}\n", false},
		{"a name that is no test", "one_test.go", "package one\n\nfunc share1(t *testing.T) { share.Run(t) }\n", false},
		{"a comment", "one_test.go", "package one\n\n//func TestShare(t *testing.T) { share.Run(t) }\n", false},
		{"for one system by its name", "one_linux_test.go", good, false},
		{"for one system by its first line", "one_test.go", "//go:build linux\n\n" + good, false},
	} {
		if got := runsShare("one", c.file, c.text); got != c.want {
			t.Errorf("%s: %v", c.name, got)
		}
	}
}

// A test that skips itself has ended as one that passed has; one that failed, or was cut off, has not. The output comes in pieces, and the
// text of a whole line is passed on before the next one is there.
func TestReader(t *testing.T) {
	var text strings.Builder
	r := &reader{to: &text}
	r.Write([]byte(`{"Action":"run","Test":"TestCut"}
{"Action":"output","Test":"TestCut","Output":"said\n"}
{"Action":"pass","Te`))
	if text.String() != "said\n" {
		t.Errorf("passed on so far: %q", text.String())
	}
	r.Write([]byte(`st":"TestA"}
{"Action":"pass","Test":"TestA/part"}
{"Action":"skip","Test":"TestB"}
{"Action":"skip","Test":"TestC/part"}
{"Action":"fail","Test":"TestC"}
{"Action":"pass"}
go's own words`))
	r.end()
	if text.String() != "said\ngo's own words" || !slices.Equal(r.ended, []string{"TestA", "TestB"}) || !slices.Equal(r.skipped, []string{"TestB", "TestC/part"}) {
		t.Errorf("%q %q %q", text.String(), r.ended, r.skipped)
	}
}

// A run that is cut off names the tests that ran then: not one that waited for its turn, nor one that waited for its subtest.
func TestReaderNamesWhatRan(t *testing.T) {
	r := &reader{to: io.Discard}
	for _, e := range []string{"run TestA", "pass TestA", "run TestPar", "pause TestPar", "run TestLate", "pause TestLate", "run TestB", "run TestB/one", "fail TestB/one", "run TestB/two", "cont TestLate"} {
		action, test, _ := strings.Cut(e, " ")
		fmt.Fprintf(r, `{"Action":%q,"Test":%q}`+"\n", action, test)
	}
	if got := r.running(); !slices.Equal(got, []string{"TestB/two", "TestLate"}) {
		t.Errorf("%q", got)
	}
}

// The table fits package update as it stands.
func TestTableFits(t *testing.T) {
	if _, err := Check("../../update"); err != nil {
		t.Error(err)
	}
}

// The inner run logs its reads where the calling one does, under a name of its own, and only then.
func TestInnerRunLogsItsReads(t *testing.T) {
	const words = "test -count=1 -timeout=0 -json -run ^TestA ai-dlc/internal/update"
	for log, want := range map[string]string{"": words, "/a/log": words + " -args -test.testlogfile=/a/log" + Log} {
		if got := strings.Join(inner("^TestA", log), " "); got != want {
			t.Errorf("with the log %q: %s", log, got)
		}
	}
}
