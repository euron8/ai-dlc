package base

import (
	"fmt"
	"strings"
)

// RunProgram is the runner without the process around it: it finds the verb the words select, calls it,
// prints its findings, and returns the exit. Main calls it with the real World; a test calls it directly.
func RunProgram(w World, program string, args []string) (exit int) {
	defer func() {
		if p := recover(); p != nil {
			fmt.Fprintf(w.Stderr, "%s: panic: %v\n", program, p)
			exit = 2
		}
	}()
	if len(args) == 1 && args[0] == VerbsWord {
		for _, n := range Names() {
			fmt.Fprintln(w.Stdout, n)
		}
		return 0
	}
	name, n := pickVerb(Names(), args)
	if n == 0 {
		fmt.Fprintln(w.Stderr, noVerbText(program, args))
		return 2
	}
	if w.Root == "" {
		fmt.Fprintf(w.Stderr, "%s: no project root: not from AI_DLC_PROJECT_ROOT, the entry file's directory, CLAUDE_PROJECT_DIR or %s\n", program, w.Cwd)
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

// RunFunc is MainFunc without the process around it.
func RunFunc(w World, program string, args []string) (exit int) {
	defer func() {
		if p := recover(); p != nil {
			fmt.Fprintf(w.Stderr, "%s: panic: %v\n", program, p)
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

// FindingLine is how a finding is printed.
func FindingLine(f Finding) string {
	return fmt.Sprintf("%s: %s:%d: %s", f.Rule, f.Path, f.Line, f.Text)
}

// Usage answers exit 2 with the verb's usage line on Stderr: what a verb returns for arguments it cannot take.
func Usage(w World, name string) Result {
	v, _ := lookup(name)
	fmt.Fprintf(w.Stderr, "usage: %s\n", strings.TrimSpace(name+" "+v.Usage))
	return Result{Exit: 2}
}

// Refuse prints one line on Stderr and answers exit 2: the verb could not do its work.
func Refuse(w World, format string, a ...any) Result {
	fmt.Fprintf(w.Stderr, format+"\n", a...)
	return Result{Exit: 2}
}
