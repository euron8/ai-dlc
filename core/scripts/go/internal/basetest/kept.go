package basetest

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// The recorded answers of an old shell program, for a Go test that compared with the program while it was there.
// One top-level test has one file, testdata/answers/<test>.tsv. Each line is one question: the name of the test or
// subtest that asks it, what went in (each input quoted as Go quotes, a blank between two), the exit, what was
// printed and what was printed as errors, both quoted. The questions of one test or subtest stand in the order it asks them.
// A value that changes from run to run, such as the test's root, stands there as a token.

// KeptAnswer is what the old program answered to one question. Where the recording did not keep what was printed as
// errors, Err is "": a test compares Err only if its recording kept it.
type KeptAnswer struct {
	Exit     int
	Out, Err string
}

type keptRow struct {
	inputs []string
	answer KeptAnswer
}

// KeptFile is the recorded answers of one top-level test.
type KeptFile struct {
	path string
	rows map[string][]keptRow
	mu   sync.Mutex
	used map[string]bool // the names that asked
}

// KeptCalls is the questions of one test or subtest, asked in order.
type KeptCalls struct {
	t      testing.TB
	path   string
	rows   []keptRow
	tokens []string
	next   int
}

// Kept reads the recorded answers of the top-level test t, which must be count lines. When t ends, every name with
// recorded answers must have asked for them: a run of one subtest alone (-run Test/sub) therefore fails.
func Kept(t testing.TB, count int) *KeptFile {
	t.Helper()
	path := filepath.Join("testdata", "answers", t.Name()+".tsv")
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := keptParse(string(b), t.Name(), count)
	if err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	k := &KeptFile{path: path, rows: rows, used: map[string]bool{}}
	t.Cleanup(func() {
		k.mu.Lock()
		defer k.mu.Unlock()
		for _, name := range keptUnasked(k.rows, k.used) {
			t.Errorf("%s: answers are recorded for %s, which asked for none", path, name)
		}
	})
	return k
}

// Calls gives the recorded questions of t, a test or a subtest of the one that read the file. tokens is pairs: a
// token as it stands in the file, and its value in this run. When t ends, every recorded question must be asked.
func (k *KeptFile) Calls(t testing.TB, tokens ...string) *KeptCalls {
	t.Helper()
	k.mu.Lock()
	defer k.mu.Unlock()
	if len(k.rows[t.Name()]) == 0 {
		t.Fatalf("%s: no answers are recorded for %s", k.path, t.Name())
	}
	if k.used[t.Name()] {
		t.Fatalf("%s: Calls was called twice for %s", k.path, t.Name())
	}
	k.used[t.Name()] = true
	if len(tokens)%2 != 0 {
		t.Fatalf("%s: tokens are pairs of a name and a value: %q", k.path, tokens)
	}
	c := &KeptCalls{t: t, path: k.path, rows: k.rows[t.Name()]}
	for i := 0; i < len(tokens); i += 2 {
		c.Token(tokens[i], tokens[i+1])
	}
	t.Cleanup(func() {
		if c.next < len(c.rows) {
			t.Errorf("%s: %s asked %d questions and %d are recorded", c.path, t.Name(), c.next, len(c.rows))
		}
	})
	return c
}

// Token adds a token whose value is known only from here on.
func (c *KeptCalls) Token(name, value string) {
	c.t.Helper()
	tokens, err := keptToken(c.tokens, name, value)
	if err != nil {
		c.t.Fatalf("%s: %s: %v", c.path, c.t.Name(), err)
	}
	c.tokens = tokens
}

// Answer gives what the old program answered to the next question, which must be the recorded one.
func (c *KeptCalls) Answer(inputs ...string) KeptAnswer {
	c.t.Helper()
	a, err := keptNext(c.rows, c.next, c.tokens, inputs)
	if err != nil {
		c.t.Fatalf("%s: %s: %v", c.path, c.t.Name(), err)
	}
	c.next++
	return a
}

// keptToken is tokens with one pair more, or why the pair cannot stand beside them.
func keptToken(tokens []string, name, value string) ([]string, error) {
	if name == "" || value == "" {
		return nil, fmt.Errorf("a token with no name or no value: %q, %q", name, value)
	}
	for i := 0; i < len(tokens); i += 2 {
		if tokens[i] == name {
			return nil, fmt.Errorf("the token %s is given twice", name)
		}
	}
	return append(slices.Clone(tokens), name, value), nil
}

// keptNext is the answer to question number i (from 0), or why it is not the recorded one.
func keptNext(rows []keptRow, i int, tokens, inputs []string) (KeptAnswer, error) {
	if i >= len(rows) {
		return KeptAnswer{}, fmt.Errorf("question %d, %q: no answer is recorded", i+1, inputs)
	}
	fill := strings.NewReplacer(tokens...).Replace
	asked := make([]string, len(rows[i].inputs))
	for j, s := range rows[i].inputs {
		asked[j] = fill(s)
	}
	if !slices.Equal(asked, inputs) {
		return KeptAnswer{}, fmt.Errorf("question %d is %q; the recorded one is %q", i+1, inputs, asked)
	}
	a := rows[i].answer
	return KeptAnswer{Exit: a.Exit, Out: fill(a.Out), Err: fill(a.Err)}, nil
}

// keptUnasked is the names with recorded answers that are not in used, sorted.
func keptUnasked(rows map[string][]keptRow, used map[string]bool) []string {
	var names []string
	for name := range rows {
		if !used[name] {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names
}

func keptParse(text, test string, count int) (map[string][]keptRow, error) {
	body, ended := strings.CutSuffix(text, "\n")
	if !ended || count < 1 {
		return nil, fmt.Errorf("no line end at the end, or a count of %d", count)
	}
	lines := strings.Split(body, "\n")
	if len(lines) != count {
		return nil, fmt.Errorf("%d answers, and the test says %d", len(lines), count)
	}
	rows := map[string][]keptRow{}
	for i, line := range lines {
		f := strings.Split(line, "\t")
		if len(f) != 5 {
			return nil, fmt.Errorf("line %d has %d fields, not 5", i+1, len(f))
		}
		if f[0] != test && !strings.HasPrefix(f[0], test+"/") {
			return nil, fmt.Errorf("line %d is an answer to %q, not to %s", i+1, f[0], test)
		}
		var r keptRow
		var errs [4]error
		r.inputs, errs[0] = keptInputs(f[1])
		r.answer.Exit, errs[1] = strconv.Atoi(f[2])
		r.answer.Out, errs[2] = strconv.Unquote(f[3])
		r.answer.Err, errs[3] = strconv.Unquote(f[4])
		if err := errors.Join(errs[:]...); err != nil {
			return nil, fmt.Errorf("line %d: %w", i+1, err)
		}
		rows[f[0]] = append(rows[f[0]], r)
	}
	return rows, nil
}

func keptInputs(text string) ([]string, error) {
	var inputs []string
	for left := text; left != ""; {
		q, err := strconv.QuotedPrefix(left)
		if err != nil {
			return nil, err
		}
		s, err := strconv.Unquote(q)
		if err != nil {
			return nil, err
		}
		inputs, left = append(inputs, s), left[len(q):]
		if left == "" {
			break
		}
		var apart bool
		if left, apart = strings.CutPrefix(left, " "); !apart || !strings.HasPrefix(left, `"`) {
			return nil, errors.New("inputs are quoted, with one blank between two")
		}
	}
	return inputs, nil
}
