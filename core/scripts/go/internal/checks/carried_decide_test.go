package checks

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

const carriedMark = "reviewed-sha: abc\n"

// carriedShow is the findings a reader got, one string each: the kind, the carry string and what goes with it.
func carriedShow(priors []carriedPrior) (out []string) {
	for _, p := range priors {
		s := []string{"heading", "label", "note", "leadin", "unparsed", "nameless"}[p.Kind] + " " + p.Text
		switch {
		case p.Kind == carriedLabel:
			s += " [" + p.ID + "]"
		case p.Kind == carriedHeading:
			s += " [" + p.Class + "|" + p.Files + "]"
			if p.HandOver {
				s += " handover"
			}
		}
		out = append(out, s)
	}
	return out
}

func TestCarriedPriors(t *testing.T) {
	const both, held, old = "both", "held", "old"
	for _, c := range []struct {
		name, form, text string
		want             []string
	}{
		{"a heading in each container", both, "## Findings\n### Critical (must fix)\n#### A\n### *Important\n#### B\n### Suggestions\n#### C\n", []string{"heading A [-|-]", "heading B [-|-]"}},
		{"directly under Findings", both, "## findings of p1\n#### A\n### Notes\n#### B\n", []string{"heading A [-|-]"}},
		{"outside Findings", both, "## Summary\n#### A\n### Critical\n#### B\n", nil},
		{"a new section ends the container", both, "## Findings\n### Critical\n# x\n#### A\n", nil},
		{"a container is no part of a word", both, "## Findings\n### Not Critical\n#### A\n", nil},
		{"another letter is no letter of the container", both, "## F\u0131ndings\n### Critical\n#### A\n## Findings\n### Cr\u0130tical\n#### B\n", nil},
		{"blanks are a space or a tab", both, "## Findings\n#### \tA \t b \t\n#### \u00a0A\u00a0 b\n", []string{"heading A b [-|-]", "heading \u00a0A\u00a0 b [-|-]"}},

		{"a fenced heading", both, "## Findings\n```\n#### A\n```\n#### B\n", []string{"heading B [-|-]"}},
		{"another mark does not close a fence", both, "~~~\n```\n~~~\n## Findings\n#### B\n  ~~~\n```\n#### C\n~~~\n", []string{"heading B [-|-]"}},
		{"two back quotes are no fence", both, "## Findings\n``\n#### A\n``\n", []string{"heading A [-|-]"}},

		{"no Class and no Files line", both, "## Findings\n#### A\ntext\n", []string{"heading A [-|-]"}},
		{"one of each", both, "## Findings\n#### A\nClass: CODE\nFiles: a.go, b.go \n", []string{"heading A [CODE|a.go, b.go]"}},
		{"two of each", both, "## Findings\n#### A\nClass: CODE\nClass: CODE\nFiles: a\nFiles: a\n", []string{"heading A [?|?]"}},
		{"two of each, the first a dash", both, "## Findings\n#### A\nClass: -\nClass: EVIDENCE\nFiles: -\nFiles: a\n", []string{"heading A [?|?]"}},
		{"empty values", both, "## Findings\n#### A\nClass:\nFiles: \t\r\n", []string{"heading A [?|?]"}},
		{"a class with a blank, files with a tab", both, "## Findings\n#### A\nClass: CODE TEST\nFiles: a\tb\n", []string{"heading A [?|?]"}},
		{"fenced and indented lines", both, "## Findings\n#### A\n```\nClass: CODE\nFiles: a\n```\n Class: CODE\n- Files: a\n", []string{"heading A [-|-]"}},
		{"each finding has its own", both, "## Findings\n#### A\nClass: CODE\n#### B\nClass: TEST\n", []string{"heading A [CODE|-]", "heading B [TEST|-]"}},
		{"a line after the section is no finding's", both, "## Findings\n#### A\n## Rest\nClass: CODE\n", []string{"heading A [-|-]"}},
		{"handed over", both, "## Findings\n#### A\nhandover: AC-1\n#### B\nhandover-run: AC-1\n handover: x\n- handover: y\n", []string{"heading A [-|-] handover", "heading B [-|-]"}},

		{"a bullet in a held prior", held, "## Findings\n### Critical\n- foo\n* foo\n+ foo\n1. foo\n 12) foo\n", []string{"unparsed - foo", "unparsed * foo", "unparsed + foo", "unparsed 1. foo", "unparsed 12) foo"}},
		{"no bullet", held, "## Findings\n### Critical\n-foo\n1.foo\n1 foo\n-\u00a0foo\n", []string{"leadin -foo", "leadin 1.foo", "leadin 1 foo", "leadin -\u00a0foo"}},
		{"a bold label in a held prior", held, "## Findings\n### Critical\n**I1. foo** x\n**C1 \u2014 foo\nrest**\n", []string{"unparsed **I1. foo** x", "unparsed **C1 \u2014 foo", "leadin rest**"}},
		{"bold prose", held, "## Findings\n### Critical\n**Both of them** x\n**I1a. foo**\n", []string{"leadin **Both of them** x", "leadin **I1a. foo**"}},
		{"after the first heading all is body", held, "## Findings\n### Critical\n#### A\n- foo\n", []string{"heading A [-|-]"}},
		{"an empty container", both, "## Findings\n### Critical\n- **None.**\n(none found)\nNONE\n\n", nil},
		{"not an empty container", held, "## Findings\n### Critical\nNonesuch\n", []string{"leadin Nonesuch"}},

		{"labels", old, "## Findings\n### Critical\n- **I1.  foo** x\nbody\n**C-2**: y\n", []string{"label I1. foo [I1]", "label C-2 [C-2]"}},
		{"a line before any label", old, "## Findings\n### Critical\n- foo\n**I1 foo\n**I2. foo**\n- bar\n", []string{"note - foo", "note **I1 foo", "label I2. foo [I2]"}},
		{"an indented label", old, "## Findings\n### Critical\n **I1. foo**\n", []string{"note **I1. foo**"}},

		{"a heading that names nothing", both, "## Findings\n#### \t\n#### ...\n#### .a\n", []string{"nameless #### \t", "nameless #### ...", "heading .a [-|-]"}},
	} {
		for _, form := range []string{held, old} {
			if c.form != both && c.form != form {
				continue
			}
			if got := carriedShow(carriedPriors([]byte(c.text), form == held)); !slices.Equal(got, c.want) {
				t.Errorf("%s (%s)\ngot  %q\nwant %q", c.name, form, got, c.want)
			}
		}
	}
}

func TestCarriedMarked(t *testing.T) {
	for text, want := range map[string]bool{
		"x\nreviewed-sha: abc\n":        true,
		" reviewed-sha: abc\n":          false,
		"```\nreviewed-sha: abc\n```\n": false,
		"":                              false,
	} {
		if got := carriedMarked([]byte(text)); got != want {
			t.Errorf("%q: %v", text, got)
		}
	}
}

func TestCarriedSha(t *testing.T) {
	for _, c := range []struct{ text, sha, why string }{
		{"reviewed-sha: `abc1` \r\n", "abc1", ""},
		{"reviewed-sha: abc1\nreviewed-sha: abc1\n", "abc1", ""},
		{"reviewed-sha: abc1\nreviewed-sha: abc2\n", "", "more than one"},
		{"reviewed-sha:\nreviewed-sha: abc1\n", "", "more than one"},
		{"```\nreviewed-sha: abc1\n```\n", "", "no column-0"},
		{"reviewed-sha:\n", "", "no column-0"},
		{"reviewed-sha: ABC1\n", "", "not a hex"},
		{"reviewed-sha: main\n", "", "not a hex"},
	} {
		if sha, why := carriedSha([]byte(c.text)); sha != c.sha || !strings.Contains(why, c.why) || (why == "") != (c.why == "") {
			t.Errorf("%q: %q %q", c.text, sha, why)
		}
	}
}

func TestCarriedIsGate2(t *testing.T) {
	for name, want := range map[string]bool{
		"1-2-qa-validation-p2.md":                true,
		"1-2-qa-validation-p12-late.md":          true,
		"a-qa-validation-px-qa-validation-p2.md": true,
		"1-2-qa-validation.md":                   false,
		"1-2-qa-validation-p.md":                 false,
		"1-2-qa-validation-p2.txt":               false,
		"1-2-code-review-p2.md":                  false,
		"1-2-qa-validation-p\u0662.md":           false,
	} {
		if got := carriedIsGate2(name); got != want {
			t.Errorf("%s: %v", name, got)
		}
	}
}

func TestCarriedHasDuty(t *testing.T) {
	if !carriedHasDuty([]byte("# QA\n## Carried Findings (pass 2)\n")) || carriedHasDuty([]byte("# QA\n ## Carried Findings\n### Carried Findings\n")) {
		t.Error("the section is a column-0 `## ` heading")
	}
}

func TestCarriedVerdicts(t *testing.T) {
	for _, c := range []struct {
		text string
		want []string
	}{
		{"## Verdict\n\n**NEEDS_REWORK** (two)\n", []string{"NEEDS_REWORK"}},
		{"## Verdict: BLOCKED.\nVerdict: BLOCKED\r\n", []string{"BLOCKED"}},
		{"## Verdict\nAPPROVED\nVerdict: BLOCKED\n", []string{"APPROVED", "BLOCKED"}},
		{"## Verdict\nVerdict: BLOCKED\n", []string{"Verdict:", "BLOCKED"}},
		{"Verdict: BLOCKED-ish now\n", []string{"BLOCKED-ish"}},
		{"Verdict: BLOCKED\u00a0now\n", []string{"BLOCKED\u00a0now"}},
		{"Verdict: blocked\n", []string{"blocked"}},
		{"```\nVerdict: BLOCKED\n```\n", nil},
		{" Verdict: BLOCKED\n## Verdicts\nBLOCKED\n", nil},
		{"## Verdict\n", nil},
	} {
		if got := carriedVerdicts([]byte(c.text)); !slices.Equal(got, c.want) {
			t.Errorf("%q: %q, want %q", c.text, got, c.want)
		}
	}
}

// Each pair is a prior and the pass after it. want is part of the first failure or of the refusal; "" is a pass.
func TestCarriedDecidePair(t *testing.T) {
	const (
		one    = carriedMark + "## Findings\n### Critical\n#### One: a.\n"
		labels = "## Findings\n### Critical\n- **I1. foo** x\n- **I11. bar** x\n"
		twice  = "## Findings\n### Critical\n- **I1. foo** x\n### Important\n- **I1. bar** x\n"
	)
	for _, c := range []struct{ name, prior, cur, want string }{
		{"answered", one, "carried: One: a. \u2014 resolved\n", ""},
		{"answered, blanks and the end apart", one, "carried:  One:\ta \u2014  resolved \n", ""},
		{"not answered", one, "x\n", "has no carried: line"},
		{"another letter case", one, "carried: one: a. \u2014 resolved\n", "has no carried: line"},
		{"another separator", one, "carried: One:\u00a0a. \u2014 resolved\n", "has no carried: line"},
		{"numbers are text", carriedMark + "## Findings\n#### 1.0\n", "carried: 1 \u2014 resolved\n", "has no carried: line"},
		{"a fenced answer", one, "```\ncarried: One: a. \u2014 resolved\n```\n", "has no carried: line"},
		{"an indented answer", one, " carried: One: a. \u2014 resolved\n", "has no carried: line"},
		{"a hyphen", one, "carried: One: a. - resolved\n", "does not end in"},
		{"another state", one, "carried: One: a. \u2014 Resolved\n", "does not end in"},
		{"text after the state", one, "carried: One: a. \u2014 resolved.\n", "does not end in"},
		{"no finding named", one, "carried: One: a. \u2014 resolved\ncarried: . \u2014 resolved\n", "does not end in"},

		{"open under a failing verdict", one, "carried: One: a. \u2014 open\nVerdict: NEEDS_REWORK\n", ""},
		{"open, blocked", one, "carried: One: a. \u2014 open\nVerdict: BLOCKED\n", ""},
		{"open under an approval", one, "carried: One: a. \u2014 open\nVerdict: APPROVED\n", "under verdict APPROVED"},
		{"open with no verdict", one, "carried: One: a. \u2014 open\n", "REFUSED no verdict"},
		{"open under a fenced verdict", one, "carried: One: a. \u2014 open\n```\nVerdict: BLOCKED\n```\n", "REFUSED no verdict"},
		{"open under two verdicts", one, "carried: One: a. \u2014 open\nVerdict: BLOCKED\nVerdict: NEEDS_REWORK\n", "REFUSED more than one verdict"},
		{"two verdicts and nothing open", one, "carried: One: a. \u2014 resolved\nVerdict: BLOCKED\nVerdict: APPROVED\n", ""},

		{"a label by its text", labels, "carried: I1. foo \u2014 resolved\ncarried: I11. bar \u2014 resolved\n", ""},
		{"a label by its id", labels, "carried: I1 \u2014 resolved\ncarried: I11 \u2014 resolved\n", ""},
		{"a longer id is another id", labels, "carried: I11 \u2014 resolved\n", "Critical finding has no carried: line in q: I1. foo"},
		{"a shorter id is another id", labels, "carried: I1 \u2014 resolved\n", "Critical finding has no carried: line in q: I11. bar"},
		{"one id of two labels", twice, "carried: I1 \u2014 resolved\n", "has no carried: line in q: I1. foo"},
		{"two labels of one id by their text", twice, "carried: I1. foo \u2014 resolved\ncarried: I1. bar \u2014 resolved\n", ""},
		{"an id that a line not carried gives too", "## Findings\n### Critical\nx\tI1\n- **I1. foo**\n", "carried: I1 \u2014 resolved\n", "has no carried: line"},
		{"an id inside a line not carried", "## Findings\n### Critical\nx I1\n- **I1. foo**\n", "carried: I1 \u2014 resolved\n", ""},
		{"a heading has no id", carriedMark + "## Findings\n#### I1. foo\n", "carried: I1 \u2014 resolved\n", "has no carried: line"},

		{"a bullet in a held prior", carriedMark + "## Findings\n### Critical\n- foo\n", "x\n", "so it cannot be carried"},
		{"a heading that names nothing", carriedMark + "## Findings\n####  \n", "x\n", "names nothing"},
		{"nothing to carry", carriedMark + "## Findings\n### Critical\nNone.\n", "", ""},
	} {
		prior := []byte(c.prior)
		a := carriedDecidePair("p", "q", carriedPriors(prior, carriedMarked(prior)), []byte(c.cur))
		got := ""
		if a.Refused != "" {
			got = "REFUSED " + a.Refused
		} else if len(a.Fails) > 0 {
			got = a.Fails[0]
		}
		want, refused := strings.CutPrefix(c.want, "REFUSED ")
		if refused != (a.Refused != "") || (c.want == "") != (got == "") || !strings.Contains(got, want) {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

// The list, the classes and the pair check name the same findings in the same order.
func TestCarriedOneReader(t *testing.T) {
	for _, held := range []bool{true, false} {
		priors := carriedPriors([]byte("## Findings\n#### T\n### Critical\nlead\n#### B\nClass: CODE\n### Important\n**I1. a** x\n#### A\nFiles: f\n"), held)
		list, fails, _ := carriedRows("p", priors, false)
		classes, _, _ := carriedRows("p", priors, true)
		var named []string
		for _, r := range classes {
			named = append(named, strings.Split(r, "\t")[1])
		}
		var pair []string
		for _, f := range carriedDecidePair("p", "q", priors, nil).Fails {
			if _, name, ok := strings.Cut(f, "line in q: "); ok {
				pair = append(pair, name)
			}
		}
		want := []string{"T", "B", "A"}
		if !held {
			want = []string{"T", "B", "I1. a", "A"}
		}
		if !slices.Equal(list, want) || !slices.Equal(named, want) || !slices.Equal(pair, want) || (len(fails) > 0) != held {
			t.Errorf("held %v: list %q classes %q pair %q fails %q", held, list, named, pair, fails)
		}
	}
}

func TestCarriedCountsInThePass(t *testing.T) {
	prior := []byte(carriedMark + "## Findings\n#### A\n#### B\n")
	a := carriedDecidePair("p", "q", carriedPriors(prior, true), []byte("carried: A \u2014 resolved\ncarried: B \u2014 open\nVerdict: BLOCKED\n"))
	if want := fmt.Sprintf("PASS: %d prior Critical/Important finding(s) carried into q (1 resolved, 1 open, verdict BLOCKED)", 2); a.Pass != want {
		t.Errorf("%q", a.Pass)
	}
}
