package state

import (
	"fmt"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
)

// The five scripted arms of the retro gate.

var retroPlaceRe = regexp.MustCompile(`^[^ ]+:[0-9]+`)

// retroGateArm is one arm's answer. Verdict is PASS, FAIL or SKIP.
type retroGateArm struct {
	ID, Verdict       string
	Examined          int
	Evidence, Message string
}

// retroGateJudge turns a rule's answer into the arm's: an arm that examined nothing never passes, and a rule that
// could not run fails.
func retroGateJudge(id, rule string, r base.Result, examined string) retroGateArm {
	a := retroGateArm{ID: id, Evidence: "reason=ok", Verdict: "PASS"}
	if retroDigits(examined) && len(examined) < 10 {
		a.Examined = retroAtoi(examined)
	}
	var said []string
	for _, f := range r.Findings {
		said = append(said, base.FindingLine(f))
	}
	place := ""
	for _, l := range append(retroLines(string(r.Printed)+string(r.PrintedErr)), said...) {
		if a.Message == "" && base.TrimSpaceC(l) != "" {
			a.Message = l
		}
		if place == "" {
			place = retroPlaceRe.FindString(l)
		}
	}
	if len(r.Findings) > 0 && r.Findings[0].Path != "" {
		place = fmt.Sprintf("%s:%d", base.ShownName(r.Findings[0].Path), r.Findings[0].Line)
	}
	left := ""
	for _, name := range []string{"unjudged", "unsafe", "skipped"} { // what a rule left unjudged, a count or the numbers of its checks
		if n := r.Values[name]; n != "" && n != "0" {
			left += name + "=" + strings.ReplaceAll(n, " ", ",") + " "
		}
	}
	a.Message = fmt.Sprintf("%s exit %d: %s%s", rule, r.Exit, left, retroCut(a.Message, 160))
	switch {
	case r.Exit == 2:
		a.Verdict, a.Evidence = "FAIL", "reason=could-not-run"
	case r.Exit != 0:
		a.Verdict, a.Evidence = "FAIL", fmt.Sprintf("reason=exit-%d", r.Exit)
		if place != "" {
			a.Evidence = place
		}
	case r.Status == "SKIP" && r.Reason != "":
		a.Verdict, a.Evidence = "SKIP", "reason="+r.Reason
	case r.Status == "SKIP" || a.Examined == 0:
		a.Verdict, a.Evidence = "SKIP", "reason=empty"
	}
	return a
}

// retroGateTotal is the gate's answer: it fails when one arm does. A skipped arm does not hold it.
func retroGateTotal(arms []retroGateArm) base.Result {
	rows, sum, res := []string{}, 0, retroAnswer(0, "passed")
	for _, a := range arms {
		rows = append(rows, a.row())
		sum += a.Examined
		if a.Verdict == "FAIL" {
			res = retroAnswer(1, "failed")
		}
	}
	res.Values["arms"], res.Values["examined"] = strings.Join(rows, "\n"), strconv.Itoa(sum)
	return res
}

// row is the arm on one line, five fields apart by tabs.
func (a retroGateArm) row() string {
	flat := strings.NewReplacer("\t", " ", "\n", " ", "\r", " ").Replace
	return fmt.Sprintf("%s\t%s\t%d\t%s\t%s", a.ID, a.Verdict, a.Examined, flat(a.Evidence), flat(a.Message))
}

// retroCut is the first max characters of a text; a byte that is no character counts as one.
func retroCut(s string, max int) string {
	n := 0
	for at := range s {
		if n == max {
			return s[:at]
		}
		n++
	}
	return s
}
