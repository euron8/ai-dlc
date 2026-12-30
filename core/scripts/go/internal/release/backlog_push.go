package release

import (
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
)

// The two push rules over the backlog's records: the live ledger's receipts and records, and the closes a
// push adds to the archive.

// The names of the two verbs.
const (
	VerbBacklogReceipts = "backlog receipts"
	VerbBacklogCloses   = "backlog closes"
)

const backlogReceiptsUsage = "[--base <ref>] [--max-prose-closable <n>] [--max-unscorable <n>] [--max-out-of-population <n>] [--max-unstable <n>] [--max-cannot-measure <n>] [--max-unanchored <n>] [--max-unguarded <n>] [--min-entries <n>]"

func init() {
	base.Register(base.Verb{Name: VerbBacklogReceipts, Usage: backlogReceiptsUsage, Run: backlogReceiptsVerb, Group: base.GroupReleasePush})
	base.Register(base.Verb{Name: VerbBacklogCloses, Usage: "", Run: backlogClosesVerb, Group: base.GroupReleasePush})
}

// backlogRunOpen reads the live ledger and what every push rule is judged against.
func backlogRunOpen(w base.World, baseRef string, lim backlogLimits) (*backlogRun, error) {
	l, err := backlogLedgerOpen(w, "")
	if err != nil {
		return nil, err
	}
	r := &backlogRun{W: w, L: l, Base: baseRef, Limits: lim}
	if r.Common, err = backlogCommonDir(w, l.Top); err != nil {
		return nil, err
	}
	head, is, err := backlogCommit(w, l.Top, "HEAD")
	if err != nil {
		return nil, fmt.Errorf("the tree %s: %w", l.Top, err)
	}
	if !is {
		return nil, fmt.Errorf("the tree %s has no commit, so nothing can be checked out or compared", l.Top)
	}
	r.Head = head
	mb := backlogGit(w, l.Top, "merge-base", baseRef, r.Head)
	if mb.Err != nil || mb.Exit > 1 { // with 1 git says that they share none
		if _, is, err := backlogCommit(w, l.Top, baseRef); err != nil {
			return nil, err
		} else if is || mb.Err != nil {
			return nil, fmt.Errorf("git could not look for the commit that %s and HEAD share%s", baseRef, base.GitSaid(mb))
		}
	} else {
		r.MergeBase = strings.TrimRight(string(mb.Stdout), "\n")
	}
	if key := w.Env(backlogReentryEnv); key != "" && key == backlogReentryKey(r.Common, l.Top, l.Path) {
		r.Reentered = true
	}
	return r, nil
}

// backlogReceiptsArgs reads the options of a run typed by hand; with none, the push's own values stand.
func backlogReceiptsArgs(args []string) (baseRef string, lim backlogLimits, err error) {
	baseRef, lim = backlogPushBase, backlogPushLimits
	ints := map[string]*int{
		"--max-prose-closable": &lim.ProseClosable, "--max-unscorable": &lim.Unscorable,
		"--max-out-of-population": &lim.OutOfPopulation, "--max-unstable": &lim.Unstable,
		"--max-cannot-measure": &lim.CannotMeasure, "--max-unanchored": &lim.Unanchored,
		"--max-unguarded": &lim.Unguarded, "--min-entries": &lim.MinEntries,
	}
	for i := 0; i < len(args); i += 2 {
		if i+1 >= len(args) {
			return "", lim, fmt.Errorf("%s needs a value", args[i])
		}
		switch dst, known := ints[args[i]]; {
		case args[i] == "--base":
			if args[i+1] == "" || args[i+1][0] == '-' {
				return "", lim, fmt.Errorf("--base needs a ref")
			}
			baseRef = args[i+1]
		case known:
			n, ok := backlogCount(args[i+1])
			if !ok {
				return "", lim, fmt.Errorf("%s is not a whole number: %q", args[i], args[i+1])
			}
			*dst = n
		default:
			return "", lim, fmt.Errorf("unknown option %s", args[i])
		}
	}
	return baseRef, lim, nil
}

// backlogListErr is an error that is a head line and one line for each thing it names.
type backlogListErr struct {
	head string
	rows []string
}

func (e backlogListErr) Error() string { return e.head + "\n  " + strings.Join(e.rows, "\n  ") }

// backlogErrLines is an error as it is printed: one line for each error joined in it, and a line opening with two
// blanks for each row of a list. No text in it begins a line of its own.
func backlogErrLines(err error) []string {
	if all, ok := err.(interface{ Unwrap() []error }); ok {
		var out []string
		for _, one := range all.Unwrap() {
			out = append(out, backlogErrLines(one)...)
		}
		return out
	}
	list, ok := err.(backlogListErr)
	if !ok {
		return []string{base.TrimSpaceC(base.ShownName(err.Error()))}
	}
	out := []string{base.ShownName(list.head)}
	for _, r := range list.rows {
		out = append(out, "  "+base.ShownName(r))
	}
	return out
}

// backlogNoteShown is a note as it is printed: its fields, which a tab parts, each on the one line.
func backlogNoteShown(n string) string {
	f := strings.Split(n, "\t")
	for i := range f {
		f[i] = base.ShownName(f[i])
	}
	return strings.Join(f, "\t")
}

// backlogJudge runs groups of rules in order, prints what each judged, and answers for all of them: Exit 2
// when any could not run, else Exit 1 when any refused.
func backlogJudge(w base.World, verb string, groups ...func() backlogVerdict) base.Result {
	var res base.Result
	var errs []error
	for _, g := range groups {
		v := g()
		for _, n := range v.Notes {
			fmt.Fprintln(w.Stdout, backlogNoteShown(n))
		}
		res.Findings = append(res.Findings, v.Findings...)
		if v.Err != nil {
			errs = append(errs, v.Err)
		}
	}
	rules := map[string]bool{}
	var names []string
	for _, f := range res.Findings {
		if !rules[f.Rule] {
			rules[f.Rule] = true
			names = append(names, f.Rule)
		}
	}
	res.Values = map[string]string{"findings": strconv.Itoa(len(res.Findings)), "rules": strings.Join(names, " ")}
	switch {
	case len(errs) > 0:
		for _, l := range backlogErrLines(errors.Join(errs...)) {
			if !strings.HasPrefix(l, " ") {
				l = verb + ": could not judge: " + l
			}
			fmt.Fprintln(w.Stderr, l)
		}
		res.Exit = 2
	case len(res.Findings) > 0:
		res.Exit = 1
	}
	return res
}

// backlogReceiptsVerb judges the live ledger: the open receipts (R2, R3, R4, R6, R7), the receipt of every
// entry the branch closed (R8), what an open receipt asserts before it tests (R10), verified shas (R11),
// partial entries (R12), the form of close lines (R14), evidence citations (CITE1), the efficiency entries
// (E1, E2, E3, E3b, E3c) and reads a receipt does not guard (R13). Exit 1 with one finding per refusal; Exit
// 2 when a rule could not judge.
func backlogReceiptsVerb(w base.World, args []string) base.Result {
	if w.Layout != base.Distribution {
		return backlogCannot(w, VerbBacklogReceipts, "this tree is not the distribution; nothing was read")
	}
	baseRef, lim, err := backlogReceiptsArgs(args)
	if err != nil {
		return backlogCannot(w, VerbBacklogReceipts, "%v", err)
	}
	r, err := backlogRunOpen(w, baseRef, lim)
	if err != nil {
		return backlogCannot(w, VerbBacklogReceipts, "%v", err)
	}
	return backlogJudge(w, VerbBacklogReceipts,
		func() backlogVerdict { return backlogTextRules(r) },
		func() backlogVerdict { return backlogCiteRule(r) },
		func() backlogVerdict { return backlogEffRules(r) },
		func() backlogVerdict { return backlogScoreRules(r) },
		func() backlogVerdict { return backlogClosedRules(r) },
		func() backlogVerdict { return backlogTraceRule(r) },
	)
}

// backlogClosesVerb judges the efficiency closes this push adds to the archive. SKIP `empty` when it adds
// none; an entry the archive already held at the push's base is not judged.
func backlogClosesVerb(w base.World, args []string) base.Result {
	if w.Layout != base.Distribution {
		return backlogCannot(w, VerbBacklogCloses, "this tree is not the distribution; nothing was read")
	}
	if len(args) != 0 {
		return backlogCannot(w, VerbBacklogCloses, "it takes no argument")
	}
	r, err := backlogRunOpen(w, backlogPushBase, backlogPushLimits)
	if err != nil {
		return backlogCannot(w, VerbBacklogCloses, "%v", err)
	}
	judged := 0
	res := backlogJudge(w, VerbBacklogCloses, func() backlogVerdict {
		v, n := backlogEffCloses(r, filepath.Join(r.L.Dir, "backlog.archive"+backlogMD))
		judged = n
		return v
	})
	if res.Exit == 0 && judged == 0 {
		fmt.Fprintln(w.Stdout, "backlog closes: this push adds no close to the archive; nothing was judged.")
		return base.Result{Status: "SKIP", Reason: "empty", Values: res.Values}
	}
	res.Values["judged"] = strconv.Itoa(judged)
	return res
}
