package gate

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

func TestOneRunOfARule(t *testing.T) {
	skips := []string{skipEmpty, skipNotJudged}
	said := []string{"", " looked at 3 "}
	for name, c := range map[string]struct {
		run  ruleRun
		want string
	}{
		"passes":                {ruleRun{Lines: said, File: "f"}, "PASS - f:2 looked at 3"},
		"counts":                {ruleRun{Lines: said, File: "f", Result: base.Result{Values: map[string]string{"examined": "3"}}}, "PASS 3 f:2 looked at 3"},
		"looked at nothing":     {ruleRun{Lines: said, File: "f", Result: base.Result{Values: map[string]string{"examined": "00"}}}, "FAIL 00 f:2 examined-nothing looked at 3"},
		"returned nothing":      {ruleRun{File: "f"}, "FAIL - - the rule returned nothing"},
		"nothing in its values": {ruleRun{File: "f", Result: base.Result{Values: map[string]string{"n": ""}}}, "FAIL - - the rule returned nothing"},
		"a count and no line":   {ruleRun{File: "f", Result: base.Result{Values: map[string]string{"n": "1"}}}, "PASS - - "},
		"passes but for some":   {ruleRun{Lines: said, File: "f", Result: base.Result{Values: map[string]string{"unjudged": "K\tlegacy\nH\tno-stamp"}}}, "PASS - f:2 unjudged=K legacy, H no-stamp looked at 3"},
		"none unjudged":         {ruleRun{Lines: said, File: "f", Result: base.Result{Values: map[string]string{"unjudged": "0"}}}, "PASS - f:2 looked at 3"},
		"skips":                 {ruleRun{Lines: said, File: "f", Result: base.Result{Status: resSkip, Reason: skipEmpty}}, "SKIP - reason=empty looked at 3"},
		"judged none of them":   {ruleRun{Lines: said, Result: base.Result{Status: resSkip, Reason: skipNotJudged, Values: map[string]string{"unjudged": "4"}}}, "SKIP - reason=not-judged not-judged unjudged=4 looked at 3"},
		"skips undeclared":      {ruleRun{Lines: said, File: "f", Result: base.Result{Status: resSkip, Reason: skipNoStories}}, "FAIL - f:2 undeclared-skip:no-stories looked at 3"},
		"skips with no word":    {ruleRun{Lines: said, File: "f", Result: base.Result{Status: resSkip}}, "FAIL - f:2 undeclared-skip:none looked at 3"},
		"another status":        {ruleRun{Lines: said, File: "f", Result: base.Result{Status: "OK"}}, `FAIL - f:2 the rule answered with the unknown status "OK"`},
		"refuses":               {ruleRun{Lines: said, File: "f", Result: base.Result{Exit: 1}}, "FAIL - f:2 rc=1 looked at 3"},
		"refuses and skips":     {ruleRun{Lines: said, File: "f", Result: base.Result{Exit: 2, Status: resSkip, Reason: skipEmpty}}, "FAIL - f:2 rc=2 looked at 3"},
		"every finding": {ruleRun{Lines: []string{"x", "r: p:1: a", "r: p:2: b"}, First: 2, File: "f",
			Result: base.Result{Exit: 1, Findings: []base.Finding{{Rule: "r", Path: "p", Line: 1, Text: "a"}, {Rule: "r", Path: "p", Line: 2, Text: "b"}}}}, "FAIL - f:2 rc=1 r: p:1: a | r: p:2: b"},
		"panics": {ruleRun{Lines: said, File: "f", Panic: "boom"}, "FAIL - f:2 the rule panicked: boom"},
	} {
		a := judgeRun(c.run, skips)
		if got := strings.Join([]string{a.Result, a.Examined, a.Evidence, a.Message}, " "); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

func TestRowOfSeveralRuns(t *testing.T) {
	p, s := answer{resPass, "-", "f:1", "p"}, answer{resSkip, "-", "reason=x", "s"}
	u, v := answer{resPass, "-", "f:4", "unjudged=K x"}, answer{resPass, "-", "f:5", "unjudged=L y"}
	f, g := answer{resFail, "-", "f:2", "a"}, answer{resFail, "-", "f:3", "b"}
	for name, c := range map[string]struct {
		as   []answer
		want answer
	}{
		"none":                   {nil, answer{resFail, "0", "-", "examined-nothing"}},
		"one":                    {[]answer{s}, s},
		"one that passes":        {[]answer{p}, answer{resPass, "1", "f:1", "p"}},
		"all pass":               {[]answer{p, p}, answer{resPass, "2", "f:1", "p"}},
		"the second judged less": {[]answer{p, u}, answer{resPass, "2", "f:4", "unjudged=K x"}},
		"two judged less":        {[]answer{u, p, v}, answer{resPass, "3", "f:4,f:5", "unjudged=K x ; unjudged=L y"}},
		"a skip beside a pass":   {[]answer{s, p}, answer{resPass, "2", "f:1", "p"}},
		"all skip":               {[]answer{s, s}, s},
		"one fails":              {[]answer{p, f, s}, f},
		"two fail":               {[]answer{f, p, g}, answer{resFail, "3", "f:2,f:3", "a ; b"}},
	} {
		if got := foldRuns(c.as, true); got != c.want {
			t.Errorf("%s: %+v, want %+v", name, got, c.want)
		}
	}
	n := func(examined string) answer { return answer{resPass, examined, "-", ""} }
	if got := armsFoldNative([]answer{n("2"), s, n("3")}); got.Result != resPass || got.Examined != "5" {
		t.Errorf("%+v", got)
	}
	if got := armsFoldNative([]answer{n("2"), n("99999999999999999999")}); got.Result != resFail {
		t.Errorf("a count too large to add: %+v", got)
	}
}

func TestWordsOfARow(t *testing.T) {
	v := rowValues{Named: map[string]string{"SPRINT": "7", "SHA": "abcdef1", "BASE": "main~2", "STEP": "a.md", "REVIEW": "/r/x.md", "WORKTREE": "/w t"}, Stories: []string{"a.md", "b.md"}}
	for _, c := range []struct{ args, want string }{
		{"--n {SPRINT} x{SPRINT}y", "--n|7|x7y"},
		{"{STORIES}", "a.md|b.md"},
		{"{STORIES:--story}", "--story|a.md|--story|b.md"},
		{"{SHA} {BASE} {STEP} {REVIEW}", "abcdef1|main~2|a.md|/r/x.md"},
		{"{NOPE}", "!unfilled"},
		{"{WORKTREE}", "!outside"},
	} {
		words, refused := fillWords(strings.Split(c.args, " "), v)
		if got := strings.Join(words, "|"); refused == "" && got != c.want || refused != "" && (c.want[0] != '!' || !strings.Contains(refused, c.want[1:])) {
			t.Errorf("%s: %q %q, want %q", c.args, got, refused, c.want)
		}
	}
	for _, c := range []struct {
		name, value string
		ok          bool
	}{
		{"SPRINT", "7", true}, {"SPRINT", "٧", false}, {"SPRINT", "7\n", false}, {"SHA", "abcdef", false}, {"SHA", "ABCDEF1", false},
		{"TRANSCRIPT", "a b", true}, {"TRANSCRIPT", "-a", false}, {"TRANSCRIPT", "a\nb", false}, {"TRANSCRIPT", "a\x00", false}, {"TRANSCRIPT", "", false},
		{"REVIEW", "none", true}, {"REVIEW", "nones", false}, {"REVIEW", "r.md", false}, {"WORKTREE", "/w", true}, {"WORKTREE", "w", false},
	} {
		if valueOK(c.name, c.value) != c.ok {
			t.Errorf("%s %q: want %v", c.name, c.value, c.ok)
		}
	}
	for _, c := range []struct {
		arm, want string
		ok        bool
	}{
		{"a  b\tc", "a|b|c", true}, {`'a b' "c d"e`, "a b|c de", true}, {`a\ b`, "a b", true}, {`"a\"b\c"`, `a"b\c`, true}, {`a ''`, "a|", true},
		{"", "", true}, {"'a", "", false}, {`"a`, "", false}, {`a\`, "", false}, {`'a\'`, `a\`, true},
	} {
		words, ok := cutArm(c.arm)
		if ok != c.ok || ok && strings.Join(words, "|") != c.want {
			t.Errorf("%q: %q %v", c.arm, words, ok)
		}
	}
}

// TestARuleRunsAtTheRoot: a relative path and a command with no directory go by the World's own root.
func TestARuleRunsAtTheRoot(t *testing.T) {
	w, c := basetest.World(t)
	put(t, w, "sub/f", "here\n")
	put(t, w, "f", "not here\n")
	at := atRoot(w, w.Root+"/sub")
	r := runRule(at, func(w base.World, _ []string) base.Result {
		data, err := w.FS.ReadFile("f")
		names, gerr := w.FS.Glob("*")
		out := w.Run(base.Cmd{Argv: []string{"cat", "f"}})
		_, _ = w.Stdout.Write([]byte(string(data) + strings.Join(names, ",") + "\n" + string(out.Stdout)))
		_, _ = w.Stderr.Write([]byte("and this\n"))
		if err != nil || gerr != nil || w.FS.WriteFile("g", nil, 0o644) != nil {
			return base.Result{Exit: 2}
		}
		return base.Result{Exit: 1, Findings: []base.Finding{{Rule: "r", Path: "p", Line: 1, Text: "two\nlines"}}}
	}, nil)
	if got := strings.Join(r.Lines, "|"); got != `here|f|here|and this|r: p:1: two\nlines` || r.First != 5 || r.Result.Exit != 1 {
		t.Errorf("%q first %d %+v", got, r.First, r.Result)
	}
	if _, err := w.FS.Stat(w.Root + "/sub/g"); err != nil {
		t.Error(err)
	}
	if c.Stdout()+c.Stderr() != "" {
		t.Errorf("the rule's words reached the gate's output: %q %q", c.Stdout(), c.Stderr())
	}
	if _, err := namedRoot(w, "sub/f"); err == nil {
		t.Error("a file was taken for a root")
	}
	if at, err := namedRoot(w, "sub"); err != nil || !strings.HasSuffix(at.Root, "/sub") {
		t.Errorf("%s %v", at.Root, err)
	}
}

// TestARulesCommandHasALimit: a command a rule starts without a limit gets the gate's, and one with its own keeps it.
func TestARulesCommandHasALimit(t *testing.T) {
	w, _ := basetest.World(t)
	var got []time.Duration
	w.Run = func(c base.Cmd) base.Out { got = append(got, c.Timeout); return base.Out{} }
	runRule(w, func(w base.World, _ []string) base.Result {
		w.Run(base.Cmd{Argv: []string{"x"}, ToOutputEnd: true})
		w.Run(base.Cmd{Argv: []string{"x"}, Timeout: time.Second})
		return base.Result{}
	}, nil)
	if len(got) != 2 || got[0] != armsLimit || got[1] != time.Second {
		t.Errorf("the limits are %v", got)
	}
}

// A rule that could not run is quoted by its error output, not by what it printed before; a refusal and a pass are
// quoted as they were.
func TestARuleThatCouldNotRunIsQuoted(t *testing.T) {
	w, _ := basetest.World(t)
	for name, c := range map[string]struct {
		res       base.Result
		out, errs string
		want      string
	}{
		"could not run":        {base.Result{Exit: 2}, "banner\nmore\n", "\nwhy\nthen\n", "f:4 rc=2 why"},
		"nothing on errors":    {base.Result{Exit: 2}, "banner\n", "", "f:1 rc=2 banner"},
		"only blanks there":    {base.Result{Exit: 2}, "banner\n", " \n", "f:1 rc=2 banner"},
		"a finding goes first": {base.Result{Exit: 2, Findings: []base.Finding{{Rule: "r", Path: "p", Line: 1, Text: "a"}}}, "banner\n", "why\n", "f:3 rc=2 r: p:1: a"},
		"a refusal":            {base.Result{Exit: 1}, "banner\n", "why\n", "f:1 rc=1 banner"},
		"a pass with a note":   {base.Result{}, "banner\n", "a note\n", "f:1 banner"},
	} {
		r := runRule(w, func(w base.World, _ []string) base.Result {
			fmt.Fprint(w.Stdout, c.out)
			fmt.Fprint(w.Stderr, c.errs)
			return c.res
		}, nil)
		r.File = "f"
		if a := judgeRun(r, nil); a.Evidence+" "+a.Message != c.want {
			t.Errorf("%s: %q %q", name, a.Evidence, a.Message)
		}
	}
}

// TestNamedRootLayout: a root whose layout cannot be read is refused; the one that can is taken as it is.
func TestNamedRootLayout(t *testing.T) {
	w, _ := basetest.World(t)
	for _, d := range []string{"a/.claude/skills/ai-dlc", "b/core/skills/ai-dlc"} {
		if err := os.MkdirAll(w.Root+"/"+d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	put(t, w, "a/.claude/skills/ai-dlc/SKILL"+".md", "")
	put(t, w, "b/.claude", "a file")
	if at, err := namedRoot(w, w.Root+"/a"); err != nil || at.Layout != base.Installed || at.Root != w.Root+"/a" {
		t.Errorf("%+v %v", at.Layout, err)
	}
	if at, err := namedRoot(w, w.Root+"/b"); err != nil || at.Layout != base.Distribution { // a file in the way: nothing is there
		t.Errorf("%+v %v", at.Layout, err)
	}
}
