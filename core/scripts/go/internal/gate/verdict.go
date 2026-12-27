package gate

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
)

// Verdict is the verb: it runs one rule here and prints its verdict as a gate log takes it. Its exit is the
// rule's own; 2 when there is no such rule, and when the rule passed and said nothing at all.
func Verdict(w base.World, args []string) base.Result {
	rule, words := verdictRule(base.Verbs(), args)
	if rule.Run == nil {
		return base.Refuse(w, "FAIL  %s\n      no such rule; it takes the words of a verb", oneLine(strings.Join(args, " ")))
	}
	r := runRule(w, ruleFunc(rule.Run), words)
	if r.Result.Exit < 0 || r.Result.Exit > 2 || r.Panic != "" {
		r.Result.Exit = 2
	}
	if s := r.Result.Status; s != "" && (s != resSkip || r.Result.Exit != 0 || r.Result.Reason == "") {
		r.Lines = append(r.Lines, fmt.Sprintf("FAIL the rule answered exit %d with the status %q and the reason %q", r.Result.Exit, s, r.Result.Reason))
		r.Result.Exit, r.Result.Status = 2, ""
	}
	if r.Result.Exit == 0 && trimBlanks(strings.Join(r.Lines, "")) == "" && r.Result.Status == "" && verdictValues(r.Result.Values) == "" {
		r.Lines = append(r.Lines, "FAIL the rule returned nothing")
		r.Result.Exit = 2
	}
	for _, l := range verdictLines(rule.Name, r) {
		fmt.Fprintln(w.Stdout, l)
	}
	return base.Result{Exit: r.Result.Exit, Status: r.Result.Status, Reason: r.Result.Reason, Values: r.Result.Values}
}

// verdictRule is the verb the words open with, and the words after its name. This verb is none of them.
func verdictRule(verbs []base.Verb, args []string) (rule base.Verb, rest []string) {
	for _, v := range verbs {
		name := strings.Split(v.Name, " ")
		if len(args) >= len(name) && strings.Join(args[:len(name)], " ") == v.Name && v.Name != VerdictVerb {
			return v, args[len(name):]
		}
	}
	return base.Verb{}, nil
}
