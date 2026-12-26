package record_test

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// What the shell form of gate-slice printed, and its exit, for every call the tests of this verb compare. The
// shell form starts Python and no Go test may, so its answers are kept: BL-1482 says from which run. The first
// line of the file is the SHA-256 of the gate file the answers of TestGatesliceRealFileAsShell were taken on;
// that gate file is kept beside it, packed. Each other line is one call: the test, its arguments, the exit,
// what was printed and what was printed as errors, the last two and each argument quoted as Go quotes them. The
// calls of one test stand in the order it makes them.
const (
	gatesliceAnswersFile = "testdata/gateslice/answers.tsv"
	gatesliceCopyFile    = "testdata/gateslice/gate-validation.md.gz"
	gatesliceRootToken   = "{ROOT}" // stands for the test's root in the kept text
)

type gatesliceAnswer struct {
	Args     []string
	Exit     int
	Out, Err string
}

func gatesliceKept(t *testing.T) (digest string, answers map[string][]gatesliceAnswer) {
	t.Helper()
	b, err := os.ReadFile(gatesliceAnswersFile)
	if err != nil {
		t.Fatal(err)
	}
	digest, answers, err = gatesliceParse(string(b))
	if err != nil {
		t.Fatalf("%s: %v", gatesliceAnswersFile, err)
	}
	return digest, answers
}

func gatesliceParse(text string) (string, map[string][]gatesliceAnswer, error) {
	first, rest, _ := strings.Cut(text, "\n")
	digest, ok := strings.CutPrefix(first, "gate file sha256\t")
	if !ok || !strings.HasSuffix(rest, "\n") {
		return "", nil, errors.New("no digest line, or no line end at the end")
	}
	answers := map[string][]gatesliceAnswer{}
	for i, line := range strings.Split(strings.TrimSuffix(rest, "\n"), "\n") {
		f := strings.Split(line, "\t")
		if len(f) != 5 {
			return "", nil, fmt.Errorf("line %d has %d fields", i+2, len(f))
		}
		var a gatesliceAnswer
		var errs [3]error
		a.Exit, errs[0] = strconv.Atoi(f[2])
		a.Out, errs[1] = strconv.Unquote(f[3])
		a.Err, errs[2] = strconv.Unquote(f[4])
		if err := errors.Join(errs[:]...); err != nil {
			return "", nil, fmt.Errorf("line %d: %w", i+2, err)
		}
		for left := f[1]; left != ""; left = strings.TrimPrefix(left, " ") {
			q, err := strconv.QuotedPrefix(left)
			if err != nil {
				return "", nil, fmt.Errorf("line %d: %w", i+2, err)
			}
			arg, err := strconv.Unquote(q)
			if err != nil {
				return "", nil, fmt.Errorf("line %d: %w", i+2, err)
			}
			a.Args, left = append(a.Args, arg), left[len(q):]
		}
		answers[f[0]] = append(answers[f[0]], a)
	}
	return digest, answers, nil
}

// gatesliceUnpack gives the kept gate file, and refuses one that is not the file the answers were taken on.
func gatesliceUnpack(packed []byte, digest string) (string, error) {
	z, err := gzip.NewReader(bytes.NewReader(packed))
	if err != nil {
		return "", err
	}
	text, err := io.ReadAll(z)
	if err != nil {
		return "", err
	}
	if got := fmt.Sprintf("%x", sha256.Sum256(text)); got != digest {
		return "", fmt.Errorf("the kept gate file is %s and the answers were taken on %s", got, digest)
	}
	return string(text), nil
}

// gatesliceShell gives the call that runs the verb and holds it to the shell's kept answer: the same bytes and
// exit. The test's calls are the kept ones, all of them, in their order.
func gatesliceShell(t *testing.T, w base.World, answers map[string][]gatesliceAnswer) func(args ...string) base.Result {
	t.Helper()
	kept, next := answers[t.Name()], 0
	t.Cleanup(func() {
		if next != len(kept) {
			t.Errorf("%d calls, and %d kept answers of the shell", next, len(kept))
		}
	})
	return func(args ...string) base.Result {
		t.Helper()
		next++
		if next > len(kept) {
			t.Fatalf("%q: the shell's answer to this call is not kept", args)
		}
		root := func(s string) string { return strings.ReplaceAll(s, gatesliceRootToken, w.Root) }
		sh := kept[next-1]
		asked := make([]string, len(sh.Args))
		for i, a := range sh.Args {
			asked[i] = root(a)
		}
		if !slices.Equal(asked, args) {
			t.Fatalf("call %d is %q; the shell was asked %q", next, args, asked)
		}
		r := base.Call(w, record.GatesliceVerb, args...)
		if r.Exit != sh.Exit || string(r.Printed) != root(sh.Out) || string(r.PrintedErr) != root(sh.Err) {
			t.Errorf("%q differs\n-- go, exit %d\n%s%s\n-- shell, exit %d\n%s%s", args,
				r.Exit, r.Printed, r.PrintedErr, sh.Exit, root(sh.Out), root(sh.Err))
		}
		return r
	}
}

// gatesliceAllKept fails when an answer is kept for a subtest of t that is not one of names.
func gatesliceAllKept(t *testing.T, answers map[string][]gatesliceAnswer, names []string) {
	t.Helper()
	for name := range answers {
		if sub, ok := strings.CutPrefix(name, t.Name()+"/"); ok && !slices.Contains(names, sub) {
			t.Errorf("answers of the shell are kept for %s, which is not run", name)
		}
	}
}

// The kept gate file and the kept answers are one pair: another gate file, or another digest, is refused.
func TestGatesliceKeptPair(t *testing.T) {
	digest, _ := gatesliceKept(t)
	packed, err := os.ReadFile(gatesliceCopyFile)
	if err != nil {
		t.Fatal(err)
	}
	text, err := gatesliceUnpack(packed, digest)
	if err != nil {
		t.Fatal(err)
	}
	var other bytes.Buffer
	z := gzip.NewWriter(&other)
	if _, err := z.Write([]byte(text + "\n")); err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := gatesliceUnpack(other.Bytes(), digest); err == nil || !strings.Contains(err.Error(), "were taken on") {
		t.Errorf("a gate file with one more line end was taken for the kept one: %v", err)
	}
	if _, err := gatesliceUnpack(packed, strings.Repeat("0", 64)); err == nil {
		t.Error("the kept gate file was taken for the one of another digest")
	}
}
