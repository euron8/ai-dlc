package state

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/checks"
	"ai-dlc/internal/derive"
)

// RetroFalsifiersVerb runs the test each open deferral names.
const RetroFalsifiersVerb = "retro falsifiers"

func init() {
	base.Register(base.Verb{Name: RetroFalsifiersVerb, Usage: "<N>", Run: RetroFalsifiers})
}

// retroFalseWait is how long one command may take.
const retroFalseWait = 10 * time.Minute

func retroScratchRel() string { return retroStateRel("retro" + "-artifacts") }

// RetroFalsifiers reads the backlog and the escalation file, runs each open entry's command through the
// derivation's admission, and writes one report section for each entry that carries the field. A command's own
// exit is data; a refused command is not run.
func RetroFalsifiers(w base.World, args []string) base.Result {
	if len(args) != 1 || !retroSprintOK(args[0]) {
		return base.Usage(w, RetroFalsifiersVerb)
	}
	w, no := retroOwn(w, RetroFalsifiersVerb)
	if no != nil {
		return *no
	}
	n, backlog, pending := args[0], retroBacklogRel(), "docs/escalations/pending"+".md"
	var found []retroFalsifier
	examined, files := 0, 0
	for _, rel := range []string{backlog, pending} {
		data, there, err := retroReadText(w, retroAt(w, rel))
		if err != nil {
			return retroCannot(w, RetroFalsifiersVerb, err)
		}
		if !there {
			fmt.Fprintf(w.Stdout, "FALSIFIERS: %s is absent\n", rel)
			continue
		}
		files++
		var entries []retroFalseEntry
		if rel == backlog {
			entries = retroFalseBacklog(RetroLabelEntries(data), len(retroLines(string(data))))
			examined += len(entries)
		} else {
			rows, _, r := checks.EscRows(w, retroAt(w, rel))
			if r.Exit == 2 {
				return retroCannot(w, RetroFalsifiersVerb, errors.New("the entries of "+rel+" could not be read: ask `"+base.Command(checks.EscStatusVerb)+"` why"))
			}
			entries = retroFalsePending(rows, string(data))
			examined += retroFalseCount(rows)
		}
		found = append(found, retroFalsifiers(rel, string(data), entries)...)
	}
	if files == 0 {
		fmt.Fprintf(w.Stdout, "FALSIFIERS: HARD_BLOCK neither %s nor %s exists; nothing examined\n", backlog, pending)
		return retroAnswer(1, "no-input")
	}
	report := strings.Builder{}
	fmt.Fprintf(&report, "# Falsifiers, sprint %s\n\nOne section per entry carrying a Falsifier line (ai-dlc %s %s).\n", n, RetroFalsifiersVerb, n)
	count := map[string]int{}
	for _, f := range found {
		exit, body := 0, ""
		if f.Kind == retroFalseRun {
			ran := derive.RunCommand(w, "", f.Command, w.Now().Add(retroFalseWait))
			switch {
			case ran.Refused != "":
				f.Kind, f.Detail = retroFalseNotRun, "allowlist: "+base.ShownName(ran.Refused)
			case ran.Unrun != "":
				f.Kind, f.Detail = retroFalseNotRun, "unrun: "+base.ShownName(ran.Unrun)
			default:
				exit, body = ran.Status, retroFalseBody(ran.Output)
			}
		}
		count[f.Kind]++
		switch f.Kind {
		case retroFalseRun:
			fmt.Fprintf(w.Stdout, "FALSIFIER %s %s exit %d\n", f.ID, f.At, exit)
		case retroFalseBad, retroFalseUnknown:
			fmt.Fprintf(w.Stdout, "%s %s %s: %s\n", f.Kind, f.At, f.ID, f.Detail)
		default:
			fmt.Fprintf(w.Stdout, "%s %s %s (%s)\n", f.Kind, f.ID, f.At, f.Detail)
		}
		report.WriteString(retroFalseSection(f, exit, body))
	}
	rel := retroScratchRel() + "/s" + n + "/falsifiers" + ".md"
	if err := retroWrite(w, retroAt(w, rel), []byte(report.String())); err != nil {
		return retroCannot(w, RetroFalsifiersVerb, err)
	}
	fmt.Fprintf(w.Stdout, "FALSIFIERS: wrote %s\nRESULT ran=%d not_run=%d malformed=%d unclassified=%d closed=%d examined=%d\n", rel,
		count[retroFalseRun], count[retroFalseNotRun], count[retroFalseBad], count[retroFalseUnknown], count[retroFalseClosed], examined)
	if count[retroFalseBad] > 0 {
		return retroAnswer(1, "malformed")
	}
	return retroAnswer(0, "ran")
}
