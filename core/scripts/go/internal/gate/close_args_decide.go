package gate

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"ai-dlc/internal/record"
)

// closeAsk is what a close is run with. Paths are as the caller gave them.
type closeAsk struct {
	Gate, Nonce, Sprint, Step          string
	Verdict, Transcript, TranscriptDir string
	Root                               string
}

// closeParse reads a close's words: each flag at most once, each with a value of its form. wrong is why they
// cannot be read.
func closeParse(args []string) (a closeAsk, wrong string) {
	flags := map[string]struct {
		to   *string
		form string
	}{
		"--gate": {&a.Gate, ""}, "--nonce": {&a.Nonce, "NONCE"}, "--sprint": {&a.Sprint, "SPRINT"}, "--step": {&a.Step, "STEP"},
		"--verdict": {&a.Verdict, ""}, "--transcript": {&a.Transcript, ""}, "--transcript-dir": {&a.TranscriptDir, ""},
		"--root": {&a.Root, ""},
	}
	for ; len(args) > 0; args = args[2:] {
		f, known := flags[args[0]]
		switch {
		case !known:
			return a, fmt.Sprintf("unknown argument %q", args[0])
		case len(args) == 1:
			return a, args[0] + " needs a value"
		case *f.to != "":
			return a, args[0] + " is given twice"
		case !valueOK(f.form, args[1]):
			return a, fmt.Sprintf("%s has a value outside its form: %q", args[0], args[1])
		}
		*f.to = args[1]
	}
	for _, need := range []string{"--gate", "--nonce", "--sprint", "--step"} {
		if *flags[need].to == "" {
			return a, need + " is needed"
		}
	}
	return a, ""
}

// closeOtherGate says that a close names another gate pass than the record it found, "" when it does not.
func closeOtherGate(a closeAsk, r record.GateRun) string {
	if a.Gate == r.Gate && a.Sprint == r.Sprint && a.Step == r.Step {
		return ""
	}
	return fmt.Sprintf("the flags (gate %s, sprint %s, step %s) differ from the record of the gate's first half (gate %s, sprint %s, step %s)",
		a.Gate, a.Sprint, a.Step, r.Gate, r.Sprint, r.Step)
}

// closeRecordWrong is why a run record is not one a gate's first half leaves when it opens the gate, "" when it
// is. gateType is the type of the gate it names.
func closeRecordWrong(r record.GateRun, gateType string) string {
	if r.GateType != gateType || !strings.HasPrefix(r.Nonce, gateType+"-") {
		return fmt.Sprintf("its gate type %q or its nonce is not of the type %s", r.GateType, gateType)
	}
	if _, err := time.Parse("2006-01-02T15:04:05Z", r.TS); err != nil {
		return fmt.Sprintf("its time %q is not <date>T<time>Z", r.TS)
	}
	if _, err := strconv.Atoi(r.Sprint); err != nil {
		return "its sprint is too large to read"
	}
	var judged []string
	kinds := map[string]string{}
	for _, row := range r.Rows {
		kinds[row.ID] = row.Kind
		want := []string{resPending}
		switch row.Kind {
		case KindJudgment:
			judged = append(judged, row.ID)
		case KindLead:
		case KindScript, KindMulti:
			if row.ID != "26" {
				want = []string{resPass, resSkip}
			}
			if row.ID == checkSuppressions && len(r.Repaired) > 0 {
				want = []string{resPending}
			}
		default:
			return fmt.Sprintf("row %s is of the unknown kind %q", row.ID, row.Kind)
		}
		if !contains(want, row.Result) {
			return fmt.Sprintf("row %s reads %q, and a gate that opened holds %s there", row.ID, row.Result, strings.Join(want, " or "))
		}
	}
	for _, e := range r.Ext {
		if kinds[e.ID] == "" {
			return "it has no row for the project's own check " + e.ID
		}
	}
	switch {
	case kinds["26"] == "":
		return "it has no row 26"
	case len(judged) == 0 || !slices.Equal(judged, r.Judgment):
		return fmt.Sprintf("its judgment list %v is not its judgment rows %v", r.Judgment, judged)
	}
	return closeRepairedRecordWrong(r, judged)
}
