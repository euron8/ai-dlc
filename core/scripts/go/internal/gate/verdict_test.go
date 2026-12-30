package gate

import (
	"fmt"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

func TestVerdictLines(t *testing.T) {
	many := func(n int, line string) (out []string) {
		for i := 0; i < n; i++ {
			out = append(out, fmt.Sprintf("%s %d", line, i))
		}
		return out
	}
	for name, c := range map[string]struct {
		run  ruleRun
		want string
	}{
		"a pass and its measurement": {ruleRun{Lines: []string{"working", "check x: PASS 3 things"}}, "PASS  check x|2:check x: PASS 3 things"},
		"a pass with plain words":    {ruleRun{Lines: []string{"3 things"}}, "PASS  check x|1:3 things"},
		"a pass that printed none":   {ruleRun{Result: base.Result{Values: map[string]string{"examined": "3", "at": "f"}}}, "PASS  check x|at=f examined=3"},
		"a pass that skipped a part": {ruleRun{Lines: []string{"ok a", "SKIP b"}}, "PASS  check x|1:ok a|2:SKIP b"},
		"a skip is no pass":          {ruleRun{Result: base.Result{Status: "SKIP", Reason: "empty"}, Lines: []string{"none"}}, "SKIP  check x  reason=empty|1:none"},
		"six are shown whole":        {ruleRun{Lines: many(6, "ok")}, "PASS  check x|1:ok 0|2:ok 1|3:ok 2|4:ok 3|5:ok 4|6:ok 5"},
		"the seventh is counted":     {ruleRun{Lines: many(7, "ok")}, "PASS  check x|1:ok 0|2:ok 1|3:ok 2|4:ok 3|5:ok 4|6:ok 5|… 1 more matching line(s); run scripts/ai-dlc/go/" + "ai-dlc check x directly for all"},
		"a failure":                  {ruleRun{Result: base.Result{Exit: 1}, Lines: []string{"ok a", "FAIL b", "note"}}, "FAIL  check x  (exit 1)|2:FAIL b"},
		"a finding is shown":         {ruleRun{Result: base.Result{Exit: 1, Findings: []base.Finding{{}}}, Lines: []string{"note", "check x: f:3: b"}, First: 2}, "FAIL  check x  (exit 1)|2:check x: f:3: b"},
		"a failure in plain words":   {ruleRun{Result: base.Result{Exit: 2}, Lines: many(7, "said")}, "FAIL  check x  (exit 2)|2:said 1|3:said 2|4:said 3|5:said 4|6:said 5|7:said 6|… 1 more earlier line(s); run scripts/ai-dlc/go/" + "ai-dlc check x directly for all"},
		"a panic":                    {ruleRun{Panic: "nil map", Result: base.Result{Exit: 2}}, "FAIL  check x  (it panicked: nil map)"},
	} {
		if got := strings.ReplaceAll(strings.Join(verdictLines("check x", c.run), "|"), "      ", ""); got != c.want {
			t.Errorf("%s:\n got %s\nwant %s", name, got, c.want)
		}
	}
}

// A rule that could not run and gave no finding shows its reason however much it noted before.
func TestVerdictOfALateReason(t *testing.T) {
	w, _ := basetest.World(t)
	r := runRule(w, func(w base.World, _ []string) base.Result {
		fmt.Fprint(w.Stderr, strings.Repeat("a note\n", 8)+"ERROR: why\n")
		return base.Result{Exit: 2}
	}, nil)
	if got := strings.Join(verdictLines("check x", r), "|"); got != "FAIL  check x  (exit 2)|      9:ERROR: why" {
		t.Error(got)
	}
}

func TestVerdictVerb(t *testing.T) {
	for name, c := range map[string]struct {
		res  base.Result
		exit int
		line string
	}{
		"passes":              {base.Result{Values: map[string]string{"n": "4"}}, 0, "PASS  check toy\n      n=4\n"},
		"fails":               {base.Result{Exit: 1, Findings: []base.Finding{{Rule: "r", Path: "p", Line: 2, Text: "bad"}}}, 1, "FAIL  check toy  (exit 1)\n      1:r: p:2: bad\n"},
		"could not run":       {base.Result{Exit: 2}, 2, "FAIL  check toy  (exit 2)\n"},
		"an exit of no one":   {base.Result{Exit: 5}, 2, "FAIL  check toy  (exit 2)\n"},
		"skips":               {base.Result{Status: "SKIP", Reason: "empty"}, 0, "SKIP  check toy  reason=empty\n"},
		"says nothing":        {base.Result{}, 2, "FAIL  check toy  (exit 2)\n      1:FAIL the rule returned nothing\n"},
		"only an empty value": {base.Result{Values: map[string]string{"n": ""}}, 2, "FAIL  check toy  (exit 2)\n"},
		"a skip untold":       {base.Result{Status: "SKIP"}, 2, "FAIL  check toy  (exit 2)\n"},
	} {
		w, ctl := basetest.World(t)
		var got []string
		basetest.Stub(t, "check toy", func(_ base.World, args []string) base.Result { got = args; return c.res })
		res := Verdict(w, []string{"check", "toy", "a", "b c"})
		if res.Exit != c.exit || !strings.HasPrefix(ctl.Stdout(), c.line) || strings.Join(got, "|") != "a|b c" {
			t.Errorf("%s: %+v %q %q", name, res, ctl.Stdout(), got)
		}
	}
	basetest.Stub(t, "check toy", func(base.World, []string) base.Result { panic("nil map") })
	for _, args := range [][]string{nil, {"check"}, {"check", "toyx"}, {"check", "toy"}, {"gate", "verdict", "check", "toy"}} {
		w, ctl := basetest.World(t)
		if res := Verdict(w, args); res.Exit != 2 || !strings.HasPrefix(ctl.Stdout()+ctl.Stderr(), "FAIL  ") {
			t.Errorf("%q: %+v %q %q", args, res, ctl.Stdout(), ctl.Stderr())
		}
	}
}
