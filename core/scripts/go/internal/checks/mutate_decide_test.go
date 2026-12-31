package checks

import (
	"strings"
	"testing"
)

func TestMutateParse(t *testing.T) {
	ok := []string{"f", "3", "x", "run"}
	cases := []struct {
		name    string
		args    []string
		problem string // "" runs; otherwise what the problem holds
	}{
		{"four words", ok, ""},
		{"a flag before the target", append([]string{"--syntax-check", "sh -n"}, ok...), ""},
		{"the end of flags", append([]string{"--"}, ok...), ""},
		{"a flag of the test stays the test's", []string{"f", "3", "x", "run", "--syntax-check"}, ""},
		{"three words", []string{"f", "3", "x"}, "usage"},
		{"none", nil, "usage"},
		{"an unknown flag", append([]string{"--other"}, ok...), "unknown flag: --other"},
		{"a flag with no value", []string{"--syntax-check"}, "needs a command"},
		{"a flag with an empty value", append([]string{"--syntax-check", ""}, ok...), "needs a command"},
		{"a flag of blanks only", append([]string{"--syntax-check", " \t "}, ok...), "only whitespace"},
		{"a line that is no number", []string{"f", "3x", "x", "run"}, "positive integer"},
		{"a signed line", []string{"f", "+3", "x", "run"}, "positive integer"},
		{"a line with a blank", []string{"f", " 3", "x", "run"}, "positive integer"},
		{"an empty line", []string{"f", "", "x", "run"}, "positive integer"},
		{"line zero", []string{"f", "0", "x", "run"}, ">= 1"},
		{"a line past every file", []string{"f", "99999999999999999999999", "x", "run"}, "too large"},
		{"a line written with wide digits", []string{"f", "\uff13", "x", "run"}, "positive integer"},
	}
	for _, c := range cases {
		a, problem := MutateParse(c.args)
		if c.problem == "" {
			if problem != "" {
				t.Errorf("%s: problem %q, want none", c.name, problem)
			}
			if a.Target != "f" || a.Line != 3 || a.Repl != "x" || a.Test[0] != "run" {
				t.Errorf("%s: read %+v", c.name, a)
			}
			continue
		}
		if !strings.Contains(problem, c.problem) {
			t.Errorf("%s: problem %q, want one holding %q", c.name, problem, c.problem)
		}
	}
	a, _ := MutateParse([]string{"--syntax-check", "  sh\t-n  x\nsecond line", "f", "08", "x", "run", "-k", "a"})
	if strings.Join(a.Syntax, "|") != "sh|-n|x" {
		t.Errorf("the checker's words: %q", a.Syntax)
	}
	if a.Line != 8 || a.LineS != "08" {
		t.Errorf("a line with a leading zero: %d %q", a.Line, a.LineS)
	}
	if strings.Join(a.Test, "|") != "run|-k|a" {
		t.Errorf("the test's words: %q", a.Test)
	}
}

func TestMutateReplace(t *testing.T) {
	cases := []struct {
		name, data string
		n          int
		repl       string
		mutant     string
		was        string
		ok         bool
	}{
		{"a middle line", "a\nb\nc\n", 2, "B", "a\nB\nc\n", "b", true},
		{"the last line with no newline gets one", "a\nb", 2, "B", "a\nB\n", "b", true},
		{"a line ending in a carriage return loses only its own", "a\r\nb\r\n", 1, "A", "A\nb\r\n", "a\r", true},
		{"an empty line", "a\n\nc\n", 2, "x", "a\nx\nc\n", "", true},
		{"a replacement of two lines", "a\nb\n", 1, "x\ny", "x\ny\nb\n", "a", true},
		{"past the end", "a\nb\n", 3, "x", "", "", false},
		{"an empty file", "", 1, "x", "", "", false},
		{"line zero", "a\n", 0, "x", "", "", false},
	}
	for _, c := range cases {
		mutant, was, ok := MutateReplace([]byte(c.data), c.n, c.repl)
		if ok != c.ok || string(mutant) != c.mutant || was != c.was {
			t.Errorf("%s: %q %q %v, want %q %q %v", c.name, mutant, was, ok, c.mutant, c.was, c.ok)
		}
	}
	for data, want := range map[string]int{"": 0, "a": 1, "a\n": 1, "a\n\n": 2, "\n": 1, "a\nb": 2} {
		if got := MutateLineCount([]byte(data)); got != want {
			t.Errorf("lines of %q: %d, want %d", data, got, want)
		}
	}
}

func TestMutateIsPytest(t *testing.T) {
	if MutateIsPytest(nil) {
		t.Error("no command is pytest")
	}
	yes := [][]string{
		{"pytest"}, {"py.test", "-q"}, {"/usr/bin/pytest"}, {"pytest-3"}, {"py.test-3.11"}, {"venv/bin/pytest-9"},
		{"python3", "-m", "pytest"}, {"python3", "-mpytest"}, {"env", "X=1", "python", "-m", "pytest", "t.py"},
	}
	no := [][]string{
		{"make", "pytest"}, {"make", "-C", "dir", "pytest"}, {"tox"}, {"uv", "run", "pytest"}, {"pytest-x"}, {"pytest-"},
		{"mypytest"}, {"python3", "-m", "pytest2"}, {"python3", "-m"}, {"Pytest"}, {"PYTEST"}, {"pytest "}, {"run", "-M", "pytest"},
		{"python3", "-mPytest"}, {"pytest\u00a0"},
	}
	for _, c := range yes {
		if !MutateIsPytest(c) {
			t.Errorf("%q is pytest", c)
		}
	}
	for _, c := range no {
		if MutateIsPytest(c) {
			t.Errorf("%q is not pytest", c)
		}
	}
}

func TestMutateSummary(t *testing.T) {
	cases := []struct{ name, out, want string }{
		{"passed", "x\n=== 2 passed in 0.01s ===\n", MutateSummaryRan},
		{"quiet form", "2 passed in 0.01s\n", MutateSummaryRan},
		{"all skipped", "==== 3 skipped in 0.10s ====\n", MutateSummaryNoRun},
		{"skipped and warnings", "1 skipped, 2 warnings in 1.5s\n", MutateSummaryNoRun},
		{"deselected only", "4 deselected in 0.02s\n", MutateSummaryNoRun},
		{"warnings only", "1 warning in 0.02s\n", MutateSummaryRan},
		{"no tests ran", "===== no tests ran in 0.00s =====\n", MutateSummaryNoRun},
		{"skipped and passed", "1 passed, 3 skipped in 0.1s\n", MutateSummaryRan},
		{"skipped and failed", "1 failed, 3 skipped in 0.1s\n", MutateSummaryRan},
		{"an unknown word counts as a run", "1 rerun, 3 skipped in 0.1s\n", MutateSummaryRan},
		{"with the long time", "== 1 skipped in 61.00s (0:01:01) ==\n", MutateSummaryNoRun},
		{"coloured and with a carriage return", "\x1b[33m=== \x1b[33m1 skipped\x1b[0m in 0.01s ===\x1b[0m\r\n", MutateSummaryNoRun},
		{"indented", "   1 skipped in 0.01s \t\n", MutateSummaryNoRun},
		{"the last such line is read", "1 skipped in 0.01s\n1 passed in 0.01s\n", MutateSummaryRan},
		{"the last such line is read, the other way", "1 passed in 0.01s\n1 skipped in 0.01s\n", MutateSummaryNoRun},
		{"no line", "collected 0 items\n", MutateSummaryNone},
		{"empty", "", MutateSummaryNone},
		{"a capital is no count word", "1 Skipped in 0.01s\n", MutateSummaryNone},
		{"a wide blank is no blank", "1\u00a0skipped in 0.01s\n", MutateSummaryNone},
		{"a wide blank at the end is not dropped", "1 skipped in 0.01s\u00a0\n", MutateSummaryNone},
		{"an accented word is no count word", "1 skipp\u00e9d in 0.01s\n", MutateSummaryNone},
		{"a tab between words", "1\tskipped in 0.01s\n", MutateSummaryNone},
		{"two blanks between words", "1  skipped in 0.01s\n", MutateSummaryNone},
		{"no time", "1 skipped\n", MutateSummaryNone},
		{"a byte that is no text beside it", "1 skipped in 0.01s\xff\n", MutateSummaryNone},
	}
	for _, c := range cases {
		if got := MutateSummary([]byte(c.out)); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
	// Both outputs are read: one that says no test ran decides, and a NUL byte in either leaves it unread.
	const ran, skipped = "1 passed in 0.1s\n", "1 skipped in 0.1s\n"
	for _, c := range []struct{ out, errs, want string }{
		{ran, skipped, MutateSummaryNoRun}, {skipped, ran, MutateSummaryNoRun}, {ran, ran, MutateSummaryRan}, {ran, "noise\n", MutateSummaryRan}, {"", ran, MutateSummaryRan},
		{"1 skipped in 0.01s\x00junk\n", "", MutateSummaryUnread}, {ran, "\x00", MutateSummaryUnread},
	} {
		if got := MutateSummaryOf([]byte(c.out), []byte(c.errs)); got != c.want {
			t.Errorf("%q and %q: %s, want %s", c.out, c.errs, got, c.want)
		}
	}
	if got := MutateSummaryOf([]byte("noise\n"), []byte("1 skipped in 0.1s\n")); got != MutateSummaryNoRun {
		t.Errorf("standard error alone: %s", got)
	}
	if got := MutateSummaryOf(nil, nil); got != MutateSummaryNone {
		t.Errorf("neither: %s", got)
	}
}

func TestMutateQuote(t *testing.T) {
	cases := []struct{ word, want string }{
		{"", `''`},
		{"a b", `a\ b`},
		{"it's", `it\'s`},
		{`x"y`, `x\"y`},
		{`a\b`, `a\\b`},
		{"p|q&r;s", `p\|q\&r\;s`},
		{"(a)<b>", `\(a\)\<b\>`},
		{"!x{y}", `\!x\{y\}`},
		{"*[?]", `\*\[\?\]`},
		{"^$`,", "\\^\\$\\`\\,"},
		{"#lead", `\#lead`},
		{"mid#x", `mid#x`},
		{"~root", `\~root`},
		{"x=~root", `x=\~root`},
		{"a:~/b", `a:\~/b`},
		{"plain-._/@%+=:", `plain-._/@%+=:`},
		{"tab\there", `$'tab\011here'`},
		{"nl\nx", `$'nl\012x'`},
		{"esc\x1b[m", `$'esc\033[m'`},
		{"bell\a", `$'bell\007'`},
		{"v\vf\fb\br\r", `$'v\013f\014b\010r\015'`},
		{"q's\\", `q\'s\\`},
		{"q's\\\t", `$'q\047s\\\011'`},
		{"caf\xc3\xa9", `$'caf\303\251'`},
		{"\x01\x7f", `$'\001\177'`},
		{"~t\tx", `$'~t\011x'`},
		{"a or b", `a\ or\ b`},
		{"<word>", `\<word\>`},
		{"\u00a0", `$'\302\240'`},
	}
	for _, c := range cases {
		if got := MutateQuote(c.word); got != c.want {
			t.Errorf("%q: %s, want %s", c.word, got, c.want)
		}
	}
	got := MutateCommand([]string{"--syntax-check", "sh -n", "--", "lib/x", "7", "  exit 3", "run", "-k", "a or b"})
	want := `scripts/ai-dlc/go/ai-dlc check mutation-red --syntax-check sh\ -n -- lib/x 7 \ \ exit\ 3 run -k a\ or\ b`
	if got != want {
		t.Errorf("the command line:\n%s\nwant:\n%s", got, want)
	}
}

func TestMutateBodyAndTail(t *testing.T) {
	got := MutateBody(MutateRun{Cwd: "/w", Target: "f", LineS: "2", Was: " a", Repl: " b", Test: []string{"run", "x y"},
		Notes: []string{"note one"}, Mutated: "RED (exit 1)"})
	want := "  cwd:        /w\n  target:     f:2\n  was:         a\n  mutated to:  b\n  test:       run x\\ y\n" +
		"  baseline:   GREEN (exit 0)\n  note one\n  mutated:    RED (exit 1)\n  restore:    byte-identical\n"
	if got != want {
		t.Errorf("body:\n%s\nwant:\n%s", got, want)
	}
	var out strings.Builder
	for i := 0; i < 25; i++ {
		out.WriteString("l\n")
	}
	tail := MutateTail("a run", []byte(out.String()+"last"))
	if n := strings.Count(tail, "\n  | ") + 0; n != MutateEvidenceLines {
		t.Errorf("%d lines shown, want %d", n, MutateEvidenceLines)
	}
	if !strings.HasPrefix(tail, "  --- a run (last 20 lines) ---\n") || !strings.HasSuffix(tail, "  | last\n") {
		t.Errorf("tail:\n%s", tail)
	}
	if MutateTail("x", nil) != "  --- x (last 20 lines) ---\n" {
		t.Errorf("an empty output: %q", MutateTail("x", nil))
	}
	for target, want := range map[string]string{"f": ".", "d/f": "d", "/f": "/", "a/b/f": "a/b", "./f": "."} {
		if got := MutateDirOf(target); got != want {
			t.Errorf("directory of %q: %q, want %q", target, got, want)
		}
	}
	for target, want := range map[string]bool{"a.py": true, "d/a.py": true, "a.PY": false, "a.pyc": false, "a.py ": false, "py": false, "a.p\u0443": false} {
		if got := MutateNeedsSyntax(target); got != want {
			t.Errorf("%q needs the caller's parser: %v, want %v", target, got, want)
		}
	}
}

func TestMutateBackupName(t *testing.T) {
	name := MutateBackupName("/p/lib.txt")
	if got := MutateBackupName("/P/Lib.TXT"); got != name {
		t.Errorf("one file in two spellings: %s and %s", name, got)
	}
	if got := MutateBackupName("/p/lib2.txt"); got == name {
		t.Errorf("two files, one name: %s", name)
	}
}
