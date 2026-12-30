package state

import (
	"bytes"
	"errors"
	"fmt"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/checks"
	"ai-dlc/internal/round"
)

// ReviewVerdictsVerb is the verb's name.
const ReviewVerdictsVerb = "review verdicts"

func init() {
	base.Register(base.Verb{Name: ReviewVerdictsVerb, Usage: "[--gate 1|2|both] <review-file>...", Run: ReviewVerdicts})
}

// reviewVerdictsCarried asks whether a review pass carries every finding of the pass before it. Exit 0: it does, or
// it is not held to them (a pass from before that rule, or a gate-2 pass whose role file does not ask for it); 1: it
// does not, the first line printed saying why; 2: that could not be judged.
var reviewVerdictsCarried = func(w base.World, prev, cur string) base.Result {
	return checks.CarriedPair(w, []string{prev, cur})
}

// reviewVerdictsSubject is one file named in the call, and what is read for it.
type reviewVerdictsSubject struct {
	file, read string
	data       []byte
	previous   []string
}

// ReviewVerdicts reads each review file's verdict against a gate's set and prints one PASS or FAIL line for each. The
// latest pass of a review is read in place of the one named; a pass after the first must also carry the findings of
// the pass before it. Exit 0: every file passes; 1: at least one fails; 2: the call is wrong, or a file or a check
// could not be read or run, and then no line is printed.
func ReviewVerdicts(w base.World, args []string) base.Result {
	gate, files, problem := reviewVerdictsArgs(args)
	if problem != "" {
		fmt.Fprintf(w.Stderr, "%s: %s\n", ReviewVerdictsVerb, problem)
		return base.Usage(w, ReviewVerdictsVerb)
	}
	var subjects []reviewVerdictsSubject
	for _, f := range files {
		s, err := reviewVerdictsLoad(w, f)
		if err != nil {
			return storyRefuse(w, "%s: cannot read %s: %v", ReviewVerdictsVerb, base.ShownName(f), err)
		}
		subjects = append(subjects, s)
	}
	var rules []reviewVerdictsRule
	for _, g := range reviewVerdictsGates(gate) {
		r, err := round.MergeVerdictRulesOf(w, g[1])
		if err != nil {
			return storyRefuse(w, "%s: the rules of gate %s cannot be read: %v", ReviewVerdictsVerb, g[0], err)
		}
		rules = append(rules, reviewVerdictsRule{g[0], r})
	}
	exit := 0
	var lines []string
	for _, s := range subjects {
		value, reason := reviewVerdictsJudge(rules, s.data, s.read)
		for _, prev := range s.previous {
			if reason != "" {
				break
			}
			ran, why := reviewVerdictsAskCarried(w, prev, s.read)
			if !ran {
				return storyRefuse(w, "%s: %s: the carried findings could not be checked: %s", ReviewVerdictsVerb, base.ShownName(s.read), why)
			}
			reason = why
		}
		if reason != "" {
			exit = 1
		}
		lines = append(lines, reviewVerdictsReport(s.file, s.read, value, reason))
	}
	for _, l := range lines {
		fmt.Fprintln(w.Stdout, l)
	}
	return base.Result{Exit: exit}
}

// reviewVerdictsAskCarried runs the carried-findings check on two passes. ran is false when it could not judge;
// reason is then what it printed, and otherwise the reason to fail the file, empty when there is none.
func reviewVerdictsAskCarried(w base.World, prev, cur string) (ran bool, reason string) {
	var printed bytes.Buffer
	inner := w
	inner.Stdout, inner.Stderr = &printed, &printed
	res := reviewVerdictsCarried(inner, prev, cur)
	if res.Exit == 0 {
		return true, ""
	}
	fallback := "no reason was printed"
	if len(res.Findings) > 0 {
		fallback = base.FindingLine(res.Findings[0])
	}
	if res.Exit != 1 {
		return false, reviewVerdictsFirstLine(printed.String(), fallback)
	}
	return true, "carried findings: " + reviewVerdictsFirstLine(printed.String(), fallback)
}

// reviewVerdictsLoad finds the pass to read for a file named in the call, and reads it.
func reviewVerdictsLoad(w base.World, file string) (reviewVerdictsSubject, error) {
	s := reviewVerdictsSubject{file: file}
	if _, err := reviewVerdictsBytes(w, file); err != nil {
		return s, err
	}
	dir, _ := reviewVerdictsSplit(file)
	names, err := w.FS.ReadDir(dir)
	if err != nil {
		return s, fmt.Errorf("its directory cannot be listed for a later pass: %w", err)
	}
	if !reviewVerdictsListed(file, names) {
		return s, errors.New("its directory lists no file of exactly that name")
	}
	if reviewVerdictsUnclear(file) {
		return s, errors.New("its name does not say clearly which pass it is: a pass is named -p<number>, with no leading zero")
	}
	for _, other := range reviewVerdictsUnlisted(file, names) {
		if _, err := w.FS.Lstat(other); err == nil {
			return s, fmt.Errorf("another pass of it is there as %s, and its directory lists no file of exactly that name", base.ShownName(other))
		} else if !base.NothingThere(err) {
			return s, fmt.Errorf("another pass of it cannot be looked at: %w", err)
		}
	}
	all := reviewVerdictsPasses(file, names)
	passes := all[:1:1]
	for _, p := range all[1:] {
		st, err := w.FS.Stat(p.Path)
		if err != nil {
			return s, fmt.Errorf("another pass of it cannot be read: %w", err)
		}
		if st.IsRegular {
			passes = append(passes, p)
		}
	}
	var problem string
	if s.read, s.previous, problem = reviewVerdictsPick(passes); problem != "" {
		return s, errors.New(problem)
	}
	s.data, err = reviewVerdictsBytes(w, s.read)
	return s, err
}

// reviewVerdictsBytes reads a plain file whose path a printed line can hold.
func reviewVerdictsBytes(w base.World, path string) ([]byte, error) {
	if reviewVerdictsSpaced(path) {
		return nil, fmt.Errorf("the path %q holds white space", path)
	}
	st, err := w.FS.Stat(path)
	if err != nil {
		return nil, err
	}
	if !st.IsRegular {
		return nil, fmt.Errorf("%s is not a plain file", base.ShownName(strings.TrimRight(path, "/")))
	}
	return w.FS.ReadFile(path)
}
