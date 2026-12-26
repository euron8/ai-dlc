package basetest

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const keptSample = "TestX\t\"a\" \"{ROOT}/b\"\t0\t\"in {ROOT}\\n\"\t\"\"\n" +
	"TestX\t\"c\"\t1\t\"\"\t\"no\\n\"\n" +
	"TestX/sub\t\t2\t\"\"\t\"\"\n"

func TestKeptNext(t *testing.T) {
	rows, err := keptParse(keptSample, "TestX", 3)
	if err != nil {
		t.Fatal(err)
	}
	root := []string{"{ROOT}", "/tmp/r"}
	if a, err := keptNext(rows["TestX"], 0, root, []string{"a", "/tmp/r/b"}); err != nil || a != (KeptAnswer{0, "in /tmp/r\n", ""}) {
		t.Errorf("the first question: %+v %v", a, err)
	}
	if a, err := keptNext(rows["TestX"], 1, root, []string{"c"}); err != nil || a != (KeptAnswer{1, "", "no\n"}) {
		t.Errorf("the second question: %+v %v", a, err)
	}
	if a, err := keptNext(rows["TestX/sub"], 0, nil, nil); err != nil || a.Exit != 2 {
		t.Errorf("a question with no input: %+v %v", a, err)
	}
	for name, c := range map[string]struct {
		i      int
		inputs []string
		want   string
	}{
		"out of order":     {0, []string{"c"}, "the recorded one is"},
		"another input":    {1, []string{"d"}, "the recorded one is"},
		"an input more":    {1, []string{"c", ""}, "the recorded one is"},
		"a question more":  {2, []string{"c"}, "no answer is recorded"},
		"an unfilled root": {0, []string{"a", "{ROOT}/b"}, "the recorded one is"},
	} {
		if a, err := keptNext(rows["TestX"], c.i, root, c.inputs); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %+v %v", name, a, err)
		}
	}
	if got := keptUnasked(rows, map[string]bool{"TestX": true}); !slices.Equal(got, []string{"TestX/sub"}) {
		t.Errorf("names that asked for nothing: %q", got)
	}
	if got := keptUnasked(rows, map[string]bool{"TestX": true, "TestX/sub": true}); len(got) != 0 {
		t.Errorf("every name asked, and still: %q", got)
	}
}

func TestKeptParseRefuses(t *testing.T) {
	for name, c := range map[string]struct {
		text  string
		count int
		want  string
	}{
		"nothing":            {"", 0, "no line end"},
		"a count of none":    {"\n", 0, "a count of 0"},
		"a line too few":     {keptSample, 4, "3 answers, and the test says 4"},
		"a line too many":    {keptSample, 2, "3 answers, and the test says 2"},
		"a cut last line":    {strings.TrimSuffix(keptSample, "\n"), 3, "no line end"},
		"another test's":     {strings.Replace(keptSample, "TestX/sub", "TestXY", 1), 3, `"TestXY", not to TestX`},
		"a field too few":    {strings.Replace(keptSample, "\t2\t", "\t", 1), 3, "line 3 has 4 fields"},
		"an exit of letters": {strings.Replace(keptSample, "\t2\t", "\tx\t", 1), 3, "line 3"},
		"unquoted text":      {strings.Replace(keptSample, `"no\n"`, "no", 1), 3, "line 2"},
		"unquoted input":     {strings.Replace(keptSample, `"c"`, "c", 1), 3, "line 2"},
		"joined inputs":      {strings.Replace(keptSample, `"a" `, `"a"`, 1), 3, "one blank between two"},
		"two blanks":         {strings.Replace(keptSample, `"a" `, `"a"  `, 1), 3, "one blank between two"},
		"a blank at the end": {strings.Replace(keptSample, "\"c\"", "\"c\" ", 1), 3, "one blank between two"},
	} {
		rows, err := keptParse(c.text, "TestX", c.count)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v %v", name, rows, err)
		}
	}
}

func TestKeptToken(t *testing.T) {
	one, err := keptToken(nil, "{A}", "a")
	if err != nil {
		t.Fatal(err)
	}
	if two, err := keptToken(one, "{B}", "a"); err != nil || !slices.Equal(two, []string{"{A}", "a", "{B}", "a"}) || len(one) != 2 {
		t.Errorf("a second token: %q %v, the first list %q", two, err, one)
	}
	for _, c := range [][2]string{{"{A}", "b"}, {"{B}", ""}, {"", "b"}} {
		if got, err := keptToken(one, c[0], c[1]); err == nil {
			t.Errorf("%q: taken: %q", c, got)
		}
	}
}

// keptT is a test that keeps what it is told and ends at its first Fatal, for a look at the reader's own refusals.
type keptT struct {
	testing.TB
	name string
	said []string
	last []func()
}

type keptStop struct{}

func (f *keptT) Helper()                   {}
func (f *keptT) Name() string              { return f.name }
func (f *keptT) Cleanup(fn func())         { f.last = append(f.last, fn) }
func (f *keptT) Errorf(s string, a ...any) { f.said = append(f.said, fmt.Sprintf(s, a...)) }
func (f *keptT) Fatalf(s string, a ...any) { f.Errorf(s, a...); panic(keptStop{}) }
func (f *keptT) Fatal(a ...any)            { f.Fatalf("%s", fmt.Sprint(a...)) }

// run is the test's body, then its cleanups, the last one first.
func (f *keptT) run(body func()) {
	func() {
		defer func() {
			if r := recover(); r != nil && r != (keptStop{}) {
				panic(r)
			}
		}()
		body()
	}()
	for i := len(f.last) - 1; i >= 0; i-- {
		f.last[i]()
	}
}

// What a test that uses the reader is told when it ends or goes wrong.
func TestKeptInATest(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.MkdirAll(filepath.Join("testdata", "answers"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join("testdata", "answers", "TestX.tsv"), []byte(keptSample), 0o644); err != nil {
		t.Fatal(err)
	}
	const sub = "TestX/sub"
	for name, c := range map[string]struct {
		body func(top, sub *keptT)
		want string // "" for a test that is told nothing
	}{
		"all asked": {func(top, sub *keptT) {
			k := Kept(top, 3)
			c := k.Calls(top, "{ROOT}", "/r")
			if a := c.Answer("a", "/r/b"); a.Out != "in /r\n" {
				t.Errorf("the answer: %+v", a)
			}
			c.Answer("c")
			sub.run(func() { k.Calls(sub).Answer() })
		}, ""},
		"a token given later": {func(top, sub *keptT) {
			k := Kept(top, 3)
			c := k.Calls(top)
			c.Token("{ROOT}", "/r")
			c.Answer("a", "/r/b")
			c.Answer("c")
			sub.run(func() { k.Calls(sub).Answer() })
		}, ""},
		"one left": {func(top, sub *keptT) {
			k := Kept(top, 3)
			k.Calls(top, "{ROOT}", "/r").Answer("a", "/r/b")
			sub.run(func() { k.Calls(sub).Answer() })
		}, "TestX asked 1 questions and 2 are recorded"},
		"a subtest that did not run": {func(top, sub *keptT) {
			c := Kept(top, 3).Calls(top, "{ROOT}", "/r")
			c.Answer("a", "/r/b")
			c.Answer("c")
		}, "answers are recorded for TestX/sub, which asked for none"},
		"a wrong question": {func(top, sub *keptT) { Kept(top, 3).Calls(top).Answer("c") }, "the recorded one is"},
		"Calls twice": {func(top, sub *keptT) {
			k := Kept(top, 3)
			k.Calls(top)
			k.Calls(top)
		}, "Calls was called twice for TestX"},
		"a name with no answers": {func(top, sub *keptT) {
			sub.name = "TestX/other"
			Kept(top, 3).Calls(sub)
		}, "no answers are recorded for TestX/other"},
		"half a token":     {func(top, sub *keptT) { Kept(top, 3).Calls(top, "{ROOT}") }, "tokens are pairs"},
		"an empty token":   {func(top, sub *keptT) { Kept(top, 3).Calls(top).Token("{ROOT}", "") }, "no name or no value"},
		"a wrong count":    {func(top, sub *keptT) { Kept(top, 2) }, "3 answers, and the test says 2"},
		"a test's no file": {func(top, sub *keptT) { top.name = "TestY"; Kept(top, 3) }, "TestY.tsv"},
	} {
		top, under := &keptT{name: "TestX"}, &keptT{name: sub}
		top.run(func() { c.body(top, under) })
		said := strings.Join(append(under.said, top.said...), "\n")
		if (c.want == "") != (said == "") || !strings.Contains(said, c.want) {
			t.Errorf("%s: told %q, want %q", name, said, c.want)
		}
	}
}
