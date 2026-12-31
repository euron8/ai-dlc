package gate

import (
	"fmt"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/checks"
)

// The words a row can answer. The last two are close's: a FAIL the operator waived, never counted as a pass.
const (
	resPass       = "PASS"
	resFail       = "FAIL"
	resSkip       = "SKIP"
	resPending    = "PENDING"
	resWaived     = "WAIVED"
	resFailWaived = "FAIL_WAIVED"
)

// answer is what a row came to: the four cells of its result line.
type answer struct {
	Result   string
	Examined string // how many things were looked at; "-" where the rule gives no count
	Evidence string // "-", reason=<word>, or <file>:<line>
	Message  string
}

func pending(who string) answer {
	return answer{Result: resPending, Examined: "-", Evidence: "-", Message: who}
}

// clip is the first n characters of s.
func clip(s string, n int) string {
	i := 0
	for at := range s {
		if i == n {
			return s[:at]
		}
		i++
	}
	return s
}

// oneLine is s with every line end and control character turned into a blank: a result is one line.
func oneLine(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c < ' ' || c == 0x7f {
			b[i] = ' '
		}
	}
	return string(b)
}

// ruleRun is one run of a rule as it ended.
type ruleRun struct {
	Result base.Result
	Panic  string   // what the rule panicked with
	Lines  []string // what it said: its output, its error output, its findings as the runner prints them
	File   string   // where those lines are kept, from the root
	First  int      // the line, from 1, of its first finding, or with none of why it could not run; 0 with neither
}

// cite is the place of a line of a run's file, "-" for a run that said nothing.
func (r ruleRun) cite(line int) string {
	if r.File == "" || line < 1 || line > len(r.Lines) {
		return "-"
	}
	return r.File + ":" + strconv.Itoa(line)
}

// says is the line that carries the run's answer: its first finding or why it could not run, else its first line
// that is not blank.
func (r ruleRun) says() (line int, text string) {
	if r.First > 0 && r.First <= len(r.Lines) {
		return r.First, trimBlanks(r.Lines[r.First-1])
	}
	for i, l := range r.Lines {
		if t := trimBlanks(l); t != "" {
			return i + 1, t
		}
	}
	return 0, ""
}

// trimBlanks takes the spaces, tabs and carriage returns off both ends.
func trimBlanks(s string) string { return strings.Trim(s, " \t\r") }

// judgeRun is what one run of a rule makes of its row. Only exit 0 passes, and only a skip for a reason the
// row declares is a skip.
func judgeRun(r ruleRun, skips []string) answer {
	line, text := r.says()
	res := r.Result
	examined := "-"
	if n, ok := res.Values["examined"]; ok && isDigits(n) {
		examined = n
	}
	fail := func(why string) answer {
		return answer{Result: resFail, Examined: examined, Evidence: r.cite(line), Message: clip(oneLine(why), 160)}
	}
	switch {
	case r.Panic != "":
		return fail("the rule panicked: " + r.Panic)
	case res.Exit != 0:
		a := fail("")
		a.Message = failingLines(r, res.Exit)
		return a
	case res.Status == resSkip:
		if res.Reason == "" || !contains(skips, res.Reason) {
			word := res.Reason
			if word == "" {
				word = "none"
			}
			return fail(trimBlanks("undeclared-skip:" + word + " " + text))
		}
		return answer{Result: resSkip, Examined: examined, Evidence: "reason=" + res.Reason, Message: clip(oneLine(skipText(res, text)), 140)}
	case res.Status != "":
		return fail(fmt.Sprintf("the rule answered with the unknown status %q", res.Status))
	case text == "" && verdictValues(res.Values) == "":
		return fail("the rule returned nothing")
	case examined != "-" && allZero(examined):
		return fail("examined-nothing " + text)
	}
	said := clip(oneLine(text), 140)
	if n := passUnjudged(res); n != "" {
		said = trimBlanks(unjudgedMark + n + " " + said)
	}
	return answer{Result: resPass, Examined: examined, Evidence: r.cite(line), Message: said}
}

// unjudgedMark opens the message of a pass whose rule could not judge everything.
const unjudgedMark = "unjudged="

// passUnjudged is what a rule that passed says it could not judge, on one line: a count, or each check with its
// reason. "" when it judged everything.
func passUnjudged(res base.Result) string {
	n := res.Values["unjudged"]
	if n == "0" {
		return ""
	}
	return oneLine(strings.ReplaceAll(n, "\n", ", "))
}

// skipText is a skipped row's message: how many things the rule could not judge, when it counts them, then
// what it said.
func skipText(res base.Result, text string) string {
	if n := res.Values["unjudged"]; n != "" {
		return trimBlanks(res.Reason + " unjudged=" + n + " " + text)
	}
	return text
}

// failingLines is a refused run's message: its exit, then every finding, or the line that carries the answer
// when it has none. Each line is cut on its own, so none hides another.
func failingLines(r ruleRun, exit int) string {
	var said []string
	var whole []bool // of a line that carries the commands for a held story, which a cut would break
	for _, f := range r.Result.Findings {
		said = append(said, trimBlanks(base.FindingLine(f)))
		whole = append(whole, f.Rule == checks.SuppressRuleExpired && (strings.Contains(f.Text, Command(TransitionVerb)) || strings.Contains(f.Text, Command(ArmsVerb))))
	}
	if len(said) == 0 {
		_, text := r.says()
		said, whole = []string{text}, []bool{false}
	}
	for i, l := range said {
		if i == 0 {
			l = trimBlanks("rc=" + strconv.Itoa(exit) + " " + l)
		}
		if said[i] = oneLine(l); !whole[i] {
			said[i] = clip(said[i], 160)
		}
	}
	return strings.Join(said, " | ")
}

// foldRuns is a row's answer when its rule ran once per story or per series: any FAIL fails it and names every
// one; skipped only when every run skipped. Every pass that did not judge everything is named. counted says the
// runs are the row's own count.
func foldRuns(as []answer, counted bool) answer {
	if len(as) == 1 {
		if counted && as[0].Result == resPass {
			as[0].Examined = "1"
		}
		return as[0]
	}
	var fails, passes []answer
	for _, a := range as {
		switch a.Result {
		case resFail:
			fails = append(fails, a)
		case resPass:
			passes = append(passes, a)
		}
	}
	runs := strconv.Itoa(len(as))
	switch {
	case len(as) == 0:
		return answer{Result: resFail, Examined: "0", Evidence: "-", Message: "examined-nothing"}
	case len(fails) == 1:
		return fails[0]
	case len(fails) > 1:
		var at, why []string
		for _, f := range fails {
			at, why = append(at, f.Evidence), append(why, f.Message)
		}
		return answer{Result: resFail, Examined: runs, Evidence: strings.Join(at, ","), Message: strings.Join(why, " ; ")}
	case len(passes) == 0:
		return as[0]
	}
	out := passes[0]
	var at, short []string
	for _, p := range passes {
		if strings.HasPrefix(p.Message, unjudgedMark) {
			at, short = append(at, p.Evidence), append(short, p.Message)
		}
	}
	if len(short) > 0 {
		out.Evidence, out.Message = strings.Join(at, ","), strings.Join(short, " ; ")
	}
	if counted {
		out.Examined = runs
	}
	return out
}

func isDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return s != ""
}

func allZero(s string) bool { return strings.Trim(s, "0") == "" }

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
