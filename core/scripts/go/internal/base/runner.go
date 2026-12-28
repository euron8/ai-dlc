package base

import (
	"bytes"
	"fmt"
	"io"
)

// RunProgram is the runner without the process around it: it finds the verb the words select, calls it,
// prints its findings, and returns the exit. Main calls it with the real World; a test calls it directly.
func RunProgram(w World, program string, args []string) (exit int) {
	w, _ = ensureExits(w)
	defer func() {
		if p := recover(); p != nil {
			fmt.Fprintf(w.Stderr, "%s: panic: %v\n", program, p)
			exit = 2
		}
		if !atExit(w, program) {
			exit = 2
		}
	}()
	if len(args) == 1 && args[0] == VerbsWord {
		for _, n := range verbsLines(Names(), len(groupVerbs([]string{GroupWord})) > 0) {
			fmt.Fprintln(w.Stdout, n)
		}
		return 0
	}
	if group := groupVerbs(args); len(group) > 0 {
		if w.Root == "" {
			fmt.Fprintf(w.Stderr, "%s: no project root: not from AI_DLC_PROJECT_ROOT, the entry file's directory, CLAUDE_PROJECT_DIR or %s\n", program, ShownName(w.Cwd))
			return 2
		}
		return runGroup(w, program, group)
	}
	name, n := pickVerb(Names(), args)
	if n == 0 {
		fmt.Fprintln(w.Stderr, noVerbText(program, args))
		return 2
	}
	if w.Root == "" {
		fmt.Fprintf(w.Stderr, "%s: no project root: not from AI_DLC_PROJECT_ROOT, the entry file's directory, CLAUDE_PROJECT_DIR or %s\n", program, ShownName(w.Cwd))
		return 2
	}
	v, _ := lookup(name)
	res := checked(v.Run(w, args[n:]))
	for _, f := range res.Findings {
		fmt.Fprintln(w.Stdout, FindingLine(f))
	}
	if res.Status != "" {
		fmt.Fprintln(w.Stdout, res.Status+" "+res.Reason)
	}
	return res.Exit
}

// groupVerbs is the verbs the one word `check` runs: every registered verb whose Group is GroupReleasePush,
// in name order. It is empty for any other words, and for a program that registers no such verb, which
// then answers `check` like any word that starts no verb.
func groupVerbs(args []string) []Verb {
	if len(args) != 1 || args[0] != GroupWord {
		return nil
	}
	var out []Verb
	for _, v := range Verbs() {
		if v.Group == GroupReleasePush {
			out = append(out, v)
		}
	}
	return out
}

// runGroup reads standard input once and runs every verb of the group with no arguments, each with a
// reader of its own over those bytes. It prints each one's findings, runs them all whatever the earlier
// ones answered (a panic in one is printed and counts as exit 2), and returns the highest exit. An input that
// InputHeld names is not read: a line says so, and each verb gets an empty one.
func runGroup(w World, program string, group []Verb) (exit int) {
	var in []byte
	if InputHeld(w) {
		fmt.Fprintf(w.Stderr, "%s: standard input is a terminal or a socket and was not read: no line of a push is judged\n", program)
	} else if w.Stdin != nil {
		b, err := io.ReadAll(w.Stdin)
		if err != nil {
			fmt.Fprintf(w.Stderr, "%s: reading standard input: %s\n", program, ShownName(err.Error()))
			return 2
		}
		in = b
	}
	for _, v := range group {
		w.exits.hold() // a signal came while the last verb was undone: the next does not start
		res := runOne(w, program, v, in)
		for _, f := range res.Findings {
			fmt.Fprintln(w.Stdout, FindingLine(f))
		}
		if res.Status != "" {
			fmt.Fprintln(w.Stdout, res.Status+" "+res.Reason)
		}
		if res.Exit > exit {
			exit = res.Exit
		}
	}
	return exit
}

// runOne runs one verb of the group. What the verb gave AtExit runs, and a lock it left held is released,
// when it returns: the next verb of the group starts from nothing.
func runOne(w World, program string, v Verb, in []byte) (res Result) {
	defer func() {
		if p := recover(); p != nil {
			fmt.Fprintf(w.Stderr, "%s: %s: panic: %v\n", program, v.Name, p)
			res = Result{Exit: 2}
		}
		if !atExit(w, program+": "+v.Name) {
			res.Exit, res.Status, res.Reason = 2, "", "" // what the verb found is still printed
		}
	}()
	w.Stdin = bytes.NewReader(in)
	return checked(v.Run(w, nil))
}

// RunFunc is MainFunc without the process around it.
func RunFunc(w World, program string, args []string) (exit int) {
	w, _ = ensureExits(w)
	defer func() {
		if p := recover(); p != nil {
			fmt.Fprintf(w.Stderr, "%s: panic: %v\n", program, p)
			exit = 2
		}
		if !atExit(w, program) {
			exit = 2
		}
	}()
	f, ok := lookupMain(program)
	if !ok {
		fmt.Fprintf(w.Stderr, "%s: not built\n", program)
		return 2
	}
	if w.Root == "" {
		fmt.Fprintf(w.Stderr, "%s: no project root\n", program)
		return 2
	}
	exit = f(w, args)
	if exit < 0 || exit > 255 {
		exit = 2
	}
	return exit
}

// FindingLine is how a finding is printed: on one line, whatever its path and its text hold. The path goes
// through ShownName; a line end in the text is written as its escape.
func FindingLine(f Finding) string {
	return fmt.Sprintf("%s: %s:%d: %s", f.Rule, ShownName(f.Path), f.Line, oneLine(f.Text))
}

// Usage answers exit 2 with the verb's usage line on Stderr: what a verb returns for arguments it cannot take.
func Usage(w World, name string) Result {
	v, _ := lookup(name)
	fmt.Fprintf(w.Stderr, "usage: %s\n", TrimSpaceC(name+" "+v.Usage))
	return Result{Exit: 2}
}

// Refuse prints one line on Stderr and answers exit 2: the verb could not do its work.
func Refuse(w World, format string, a ...any) Result {
	fmt.Fprintf(w.Stderr, format+"\n", a...)
	return Result{Exit: 2}
}
