package round

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/shard"
)

// A line feed in an argument is a blank in the recorded invocation, and the command that is run keeps its own words.
func TestMergeRecordRunInvocationLineFeed(t *testing.T) {
	t.Parallel()
	argv := []string{"x\ny"}
	if got := mergeRecordRunInvocation(argv); got != "'x y'" || !slices.Equal(argv, []string{"x\ny"}) {
		t.Errorf("%s, and argv %q", got, argv)
	}
}

// An invocation recorded in the form written before the dollar quoting is compared byte for byte with its span.
func TestMergeReviewCanonRecordedOldForm(t *testing.T) {
	t.Parallel()
	blank, ended := "./pytest 'a b'", "./pytest '--color=no '"
	for want, argv := range map[string][]string{blank: {"./pytest", "a b"}, ended: {"./pytest", "--color=no\n"}} {
		if got := mergeRecordRunInvocation(argv); got != want {
			t.Errorf("%q: %s, want %s", argv, got, want)
		}
	}
	data := []byte(mergeReviewRanLines("a", "1", blank) + mergeReviewRanLines("b", "2", ended))
	for span, want := range map[string]bool{blank: true, ended: true, "./pytest 'a c'": false, "./pytest '--color=no'": false} {
		if got := mergeReviewCanonRecorded(data, span); got != want {
			t.Errorf("%q: %v", span, got)
		}
	}
}

// A script given to a shell is recorded as one single-quoted word, so the run filter reads the -k inside it.
func TestMergeRecordRunScriptIsFiltered(t *testing.T) {
	t.Parallel()
	conv := shard.PartRoConventions{Readable: true, Text: []byte("Canonical: `pytest backend/tests`\n")}
	for _, c := range []struct {
		last, why string
	}{{"pytest -k foo", "by name"}, {"pytest -v", ""}} {
		got := mergeRecordRunInvocation([]string{"bash", "-c", "\n\tcd backend &&\n\t" + c.last + "\n"})
		if want := "bash -c '  cd backend &&  " + c.last + " '"; got != want {
			t.Errorf("%s, want %s", got, want)
		}
		if ok, why := shard.PartRunFilter("`"+got+"`", conv); ok != (c.why == "") || !strings.Contains(why, c.why) {
			t.Errorf("%s: canonical %v, %q", got, ok, why)
		}
	}
}

// A line feed or a tab in an argument is taken; any other character that does not print is refused.
func TestMergeRecordRunBreakOdd(t *testing.T) {
	t.Parallel()
	for argument, want := range map[string]bool{"a\nb": false, "a\tb": false, "a b": false, "a\u2028b": true, "a\x01b": true, "a\rb": true, "a\xffb": true} {
		s, found := mergeRecordRunBreak(mergeRecordRunArgs{target: "t", argv: []string{"pytest", "-k", argument}})
		if found != want || found && s != argument {
			t.Errorf("%q: %v %q", argument, found, s)
		}
	}
}

// The refusal names a line break only where one is all that does not print.
func TestMergeRecordRefuseBreakWords(t *testing.T) {
	t.Parallel()
	for argument, holds := range map[string]string{
		"a\rb": "a line break", "a\nb": "a line break", "a\n\x01": "a character that does not print on one line",
		"a\u2028b": "a character that does not print on one line",
	} {
		var out bytes.Buffer
		if res := mergeRecordRefuseBreak(base.World{Stdout: &out}, "verb", argument); res.Exit != 1 || !strings.Contains(out.String(), " holds "+holds+";") {
			t.Errorf("%q: %d %q", argument, res.Exit, out.String())
		}
	}
}
