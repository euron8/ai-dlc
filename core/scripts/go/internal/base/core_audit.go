package base

import (
	"fmt"
	"io"
	"strings"
)

// PathsCoreAuditVerb audits a commit range for in-place edits of core.
const PathsCoreAuditVerb = "paths core-audit"

// EscalationResolutionVerb is the verb of a higher package that answers for the operator: with "accepted",
// is any operator citation accepted; with "releases CORE-EDIT <path>", does a timed decision name the path.
// Exit 0 yes, 1 no, 2 could not run.
const EscalationResolutionVerb = "check escalation-resolution"

// auditGit runs git in dir and returns its output. A git that failed is an error, never an empty answer.
func auditGit(w World, dir string, args ...string) (string, error) {
	out := Git(w, dir, args...)
	if out.Err != nil {
		return "", fmt.Errorf("git: %v", out.Err)
	}
	if out.Exit != 0 {
		return "", fmt.Errorf("git exited %d: %s", out.Exit, TrimSpaceC(string(out.Stderr)))
	}
	return string(out.Stdout), nil
}

// PathsCoreAudit fails (exit 1) when a commit in the range edited core in place and nothing allows it: it is
// not the update's own commit, does not carry one's exact content, and has neither an operator citation nor
// a timed decision for the path. Exit 2 when any of that could not be established.
func PathsCoreAudit(w World, args []string) Result {
	if len(args) < 1 || len(args) > 2 || args[0] == "" || args[len(args)-1] == "" {
		return Usage(w, PathsCoreAuditVerb)
	}
	refs := []string{args[0], "HEAD"}
	if len(args) == 2 {
		refs[1] = args[1]
	}
	cannot := func(format string, a ...any) Result {
		return Refuse(w, "%s: cannot audit: %s", PathsCoreAuditVerb, ShownName(fmt.Sprintf(format, a...)))
	}

	w, err := OwnGitWorld(w, w.Root)
	if err != nil {
		return cannot("%v", err)
	}
	top, err := auditGit(w, w.Root, "rev-parse", "--show-toplevel")
	if err != nil {
		return cannot("%s is in no git repository: %v", w.Root, err)
	}
	w.Root = strings.TrimSuffix(top, "\n")
	var shas [2]string
	for i, ref := range refs {
		out, err := auditGit(w, w.Root, "rev-parse", "--verify", "--quiet", ref+"^{commit}")
		sha, ok := auditSha(out)
		if err != nil || !ok {
			return cannot("%q names no commit here", ref)
		}
		shas[i] = sha
	}
	base, head := shas[0], shas[1]
	span := refs[0] + ".." + refs[1]

	atBase, err := auditAtBase(w, base)
	if err != nil {
		return cannot("the tree at %s: %v", refs[0], err)
	}
	if why := auditDormant(atBase); why != "" {
		fmt.Fprintf(w.Stdout, "DORMANT: nothing was examined: %s is not a project with AI/DLC layers (%s)\n", refs[0], why)
		return Result{}
	}
	globs, err := auditCoreSet(w, refs[0], atBase)
	if err != nil {
		return cannot("%v", err)
	}

	changed, err := auditGit(w, w.Root, "-c", "diff.relative=false", "-c", "core.quotePath=false",
		"diff", "--no-renames", "--name-only", base+"..."+head)
	if err != nil {
		return cannot("the changed files of %s: %v", span, err)
	}
	if changed == "" {
		fmt.Fprintf(w.Stdout, "N/A: %s changes no file\n", span)
		return Result{}
	}
	touched, quoted := auditClassify(changed, globs)
	if len(quoted) != 0 {
		return cannot("git can only quote the name of a changed core path, so it cannot be followed; rename it or review it by hand: %s", strings.Join(quoted, " "))
	}
	if len(touched) == 0 {
		fmt.Fprintf(w.Stdout, "PASS: %s touches no core path\n", span)
		return Result{}
	}

	// -c lists a path under a merge only when it differs from every parent; --root lists a root commit's
	// files whatever the configuration; the other pins keep configuration out of the lines read back.
	walk, err := auditLog(w, "-c", "--no-renames", "--root", "--name-only", base+".."+head)
	if err != nil {
		return cannot("the commits of %s: %v", span, err)
	}
	offenders := auditOffenders(walk, touched, head)
	if len(offenders) == 0 {
		fmt.Fprintf(w.Stdout, "PASS: %s touches core only in /ai-dlc-update reconcile commits:\n", span)
		auditPrintPaths(w.Stdout, touched)
		return Result{}
	}

	all, err := auditLog(w, "--branches", "--remotes")
	if err != nil {
		return cannot("the commits of the branches: %v", err)
	}
	want := append(auditPathsOf(offenders), auditStamp)
	commits := auditHold(w, auditCommitsOf(offenders), want)
	order := auditReconciles(all, walk)
	order = auditSameStamp(commits, auditHold(w, order, want, auditStamp), order)
	left, acquitted, unvouched := auditContent(offenders, commits, auditHold(w, order, want), order)

	facts := auditFacts{Offenders: len(left)}
	var said Result
	var cleared, uncleared []string
	if len(left) != 0 {
		said = Call(w, EscalationResolutionVerb, "accepted")
		facts.Citation = auditReply(said.Exit, said.Status)
	}
	if facts.Citation == auditNo {
		for _, p := range auditPathsOf(left) {
			if auditInChain(p) {
				uncleared = append(uncleared, p+" (in the verifying chain: only the operator's citation clears it)")
				continue
			}
			said = Call(w, EscalationResolutionVerb, "releases", "CORE-EDIT", p)
			answer := auditReply(said.Exit, said.Status)
			if answer == auditUnknown {
				facts.Unasked = true
				break
			}
			if answer == auditYes {
				cleared = append(cleared, p)
			} else {
				uncleared = append(uncleared, p)
			}
		}
	}
	facts.Cleared, facts.Left = len(cleared), len(uncleared)

	switch auditDecide(facts) {
	case auditPassContent:
		fmt.Fprintf(w.Stdout, "PASS (content arm): every core path %s touches outside a reconcile commit has that reconcile's exact mode and content, at the same installed stamp:\n", span)
		auditPrintAcquitted(w.Stdout, acquitted)
		return Result{}
	case auditPassCited:
		fmt.Fprintf(w.Stdout, "PASS (with citation): %s edits core in place, and the working tree holds an operator citation. This says only that one is present; whether it covers these edits is the reader's to judge:\n", span)
		w.Stdout.Write(said.Printed)
		auditPrintOffenders(w.Stdout, left)
		return Result{}
	case auditPassTimed:
		fmt.Fprintf(w.Stdout, "PASS (timed decision): %s edits core in place, and a timed decision names each path:\n", span)
		auditPrintPaths(w.Stdout, cleared)
		auditPrintOffenders(w.Stdout, left)
		return Result{}
	case auditFail:
		fmt.Fprintf(w.Stdout, "FAIL: %s edits core in place, with no operator citation:\n", span)
		auditPrintOffenders(w.Stdout, left)
		if len(unvouched) != 0 {
			fmt.Fprintln(w.Stdout, "content arm: no reconcile commit with the same installed stamp is on any branch or remote ref (its ref may have been pruned) for:")
			auditPrintPaths(w.Stdout, unvouched)
		}
		if len(acquitted) != 0 {
			fmt.Fprintln(w.Stdout, "content arm: these are a reconcile's exact content and are not counted:")
			auditPrintAcquitted(w.Stdout, acquitted)
		}
		if len(cleared) != 0 {
			fmt.Fprintln(w.Stdout, "cleared by a timed decision:")
			auditPrintPaths(w.Stdout, cleared)
		}
		fmt.Fprintln(w.Stdout, "not cleared by a timed decision:")
		auditPrintPaths(w.Stdout, uncleared)
		return Result{Exit: 1}
	}
	w.Stderr.Write(said.PrintedErr)
	auditPrintOffenders(w.Stderr, left)
	return cannot("%q did not answer whether the operator allowed the edits above", EscalationResolutionVerb)
}

// auditAtBase is what the base commit holds at every path the audit reads there.
func auditAtBase(w World, base string) (map[string]auditEntry, error) {
	want := append([]string{auditStamp, auditOverrides, auditExtensions}, coreFiles(auditManifests)...)
	out, err := auditGit(w, w.Root, append([]string{"ls-tree", "-z", "--full-tree", base, "--"}, want...)...)
	if err != nil {
		return nil, err
	}
	held, ok := auditTree(out, want)
	if !ok {
		return nil, fmt.Errorf("its listing does not parse")
	}
	return held, nil
}

// auditCoreSet is the core set as the base commit's manifest gives it, so that a range cannot narrow what it
// is judged by. Only a base with no manifest is judged by the working tree's, and the output says so.
func auditCoreSet(w World, ref string, atBase map[string]auditEntry) ([]string, error) {
	if !auditHasManifest(atBase) {
		globs, used, err := CoreGlobs(w)
		if err != nil {
			return nil, err
		}
		fmt.Fprintf(w.Stdout, "NOTE: %s holds no core manifest; the working tree's %s is used\n", ref, used)
		return globs, nil
	}
	files := map[string]coreFile{}
	for _, p := range coreFiles(auditManifests) {
		if atBase[p].ID == "" {
			continue
		}
		text, err := auditGit(w, w.Root, "cat-file", "blob", atBase[p].ID)
		if err != nil {
			return nil, fmt.Errorf("%s as of %s: %v", p, ref, err)
		}
		files[p] = coreFile{Text: text, There: true}
	}
	globs, used, why := coreSet(auditManifests, files)
	if why != "" {
		return nil, fmt.Errorf("the core manifest as of %s: %s", ref, why)
	}
	fmt.Fprintf(w.Stdout, "core set: %s as of %s\n", used, ref)
	return globs, nil
}

// auditLog walks commits, in the form auditWalk reads.
func auditLog(w World, args ...string) ([]auditCommit, error) {
	out, err := auditGit(w, w.Root, append([]string{"-c", "core.quotePath=false", "log",
		"--no-show-signature", "--encoding=UTF-8", "--format=%x01%H %s"}, args...)...)
	if err != nil {
		return nil, err
	}
	commits, ok := auditWalk(out)
	if !ok {
		return nil, fmt.Errorf("the log does not parse")
	}
	return commits, nil
}

// auditHold reads what each commit holds at the wanted paths. With no only, the whole tree is listed, so
// that no touched path is handed to git, which may respell it. A commit whose listing fails is left out, and
// so vouches for nothing and is vouched for by nothing.
func auditHold(w World, commits, want []string, only ...string) map[string]auditHeld {
	held := map[string]auditHeld{}
	for _, c := range commits {
		out, err := auditGit(w, w.Root, append([]string{"ls-tree", "-r", "-z", "--full-tree", c, "--"}, only...)...)
		if err != nil {
			continue
		}
		at, ok := auditTree(out, want)
		held[c] = auditHeld{At: at, OK: ok}
	}
	return held
}

func auditPrintPaths(to io.Writer, paths []string) {
	for _, p := range paths {
		fmt.Fprintf(to, "  %s\n", ShownName(p))
	}
}

func auditPrintOffenders(to io.Writer, offenders []auditOffender) {
	for _, o := range offenders {
		fmt.Fprintf(to, "  %s %s :: %s\n", o.Commit, ShownName(o.Path), o.Subject)
	}
}

func auditPrintAcquitted(to io.Writer, acquitted []auditAcquit) {
	for _, a := range acquitted {
		fmt.Fprintf(to, "  %s %s == reconcile %s\n", a.Offender.Commit, ShownName(a.Offender.Path), a.Reconcile)
	}
}

func init() {
	Register(Verb{Name: PathsCoreAuditVerb, Usage: "<base> [<head>]", Run: PathsCoreAudit})
}
