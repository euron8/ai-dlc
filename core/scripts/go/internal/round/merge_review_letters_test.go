package round

import (
	"testing"

	"ai-dlc/internal/base"
)

// Must-not 24: a result counts only when it holds a count before one of the summary words, spelled in the
// letters a to z in either case.
func TestMergeReviewCanonLetters(t *testing.T) {
	for _, c := range []struct {
		result           string
		running, counted bool
	}{
		{"812 passed, 3 skipped", false, true},
		{"812 PASSED", false, true},
		{"812 Errors", false, true},
		{"812 pa\u017f\u017fed", false, false},
		{"3 error\u017f", false, true},
		{"812 passedx", false, false},
		{"812 passed\u00e9", false, true},
		{"Not  Finished, 3 passed", true, true},
		{"\u212a12 passed", false, true},
		{"passed", false, false},
	} {
		low := base.LowerASCII(c.result)
		if got := mergeReviewCanonRunning.MatchString(c.result); got != c.running {
			t.Errorf("%q: running %v, want %v", c.result, got, c.running)
		}
		if got := mergeReviewCanonCounted.MatchString(low); got != c.counted {
			t.Errorf("%q: counted %v, want %v", c.result, got, c.counted)
		}
	}
	if got := base.LowerASCII("AZaz\u212a\u017f[@"); got != "azaz\u212a\u017f[@" {
		t.Errorf("lowered to %q", got)
	}
}

// Must-not 24: the recorded sha of a run is the second word of its line, words parted by blanks and tabs
// only; any other character after the sha is part of the word.
func TestMergeReviewBindRunWords(t *testing.T) {
	sha := "0123456789abcdef0123456789abcdef01234567"
	for _, c := range []struct{ name, tail, want string }{
		{"alone", "", sha},
		{"blank then a word", " x", sha},
		{"tab then a word", "\tx", sha},
		{"carriage return", "\r", sha + "\r"},
		{"no-break space then a letter", "\u00a0x", sha + "\u00a0x"},
		{"vertical tab then a letter", "\vx", sha + "\vx"},
		{"form feed then a letter", "\fx", sha + "\fx"},
		{"next-line character then a letter", "\u0085x", sha + "\u0085x"},
		{"a letter", "x", sha + "x"},
	} {
		runs := mergeReviewBindRuns([]byte("dispatch: a\nrun.k1.sha: " + sha + c.tail + "\n"))
		if len(runs) != 1 || runs[0].Key != "k1" || runs[0].Sha != c.want {
			t.Errorf("%s: %+v, want sha %q", c.name, runs, c.want)
		}
	}
}

// Must-not 24: a run line with no key is no run, alone and beside a keyed one.
func TestMergeReviewBindRunNoKey(t *testing.T) {
	sha := "0123456789abcdef0123456789abcdef01234567"
	if runs := mergeReviewBindRuns([]byte("run..sha: " + sha + "\nrun..result: 3 passed\n")); len(runs) != 0 {
		t.Errorf("a run with no key: %+v", runs)
	}
	runs := mergeReviewBindRuns([]byte("run..sha: " + sha + "\nrun.k1.sha: " + sha + "\n"))
	if len(runs) != 1 || runs[0].Key != "k1" {
		t.Errorf("beside a keyed run: %+v", runs)
	}
	if key, ok := mergeReviewBindOwn(mergeReviewBindRun{Key: "run.", Sha: sha}, runs); !ok || key != "k1" {
		t.Errorf("the run at the frozen sha: %q %v", key, ok)
	}
}

// The count of a class in a findings line is read with the class in either case of the letters a to z.
func TestConvSeverityCountLetters(t *testing.T) {
	block := func(line string) []byte { return []byte(convTestBlock("findings: " + line)) }
	for _, c := range []struct{ line, class, want string }{
		{"2 critical, 3 major", "MAJOR", "3"},
		{"2 CRITICAL, 3 Major", "major", "3"},
		{"4 minor", "MAJOR", ""},
	} {
		if got := ConvSeverityCount(block(c.line), c.class); got != c.want {
			t.Errorf("%q %s: %q, want %q", c.line, c.class, got, c.want)
		}
	}
}

// mergeASCIIUpperTest is s with the letters a to z raised, nothing else changed.
func mergeASCIIUpperTest(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'a' && c <= 'z' {
			b[i] = c - 32
		}
	}
	return string(b)
}
