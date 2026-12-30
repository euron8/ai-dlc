package state

import (
	"fmt"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
	"ai-dlc/internal/round"
)

// ArchFanoutVerb lists the citations a repair may have made stale.
const ArchFanoutVerb = "architecture fanout"

func init() {
	base.Register(base.Verb{Name: ArchFanoutVerb, Usage: "<base-ref> [<head-ref>] [--sprint sNNN] [--no-frozen]", Run: ArchFanout})
}

// ArchFanout compares a commit with the work tree, or with a second commit, and prints a worklist, never a
// verdict. An empty list says something only when the scope was found: without a current sprint, or with one
// that holds no file here, the answer is Exit 2 with the outcome scoping.
func ArchFanout(w base.World, args []string) base.Result {
	var refs []string
	sprint, frozenToo := "", false
	for i := 0; i < len(args); i++ {
		switch a := args[i]; {
		case a == "--sprint" && sprint == "" && i+1 < len(args) && strings.HasPrefix(args[i+1], "s") && retroDigits(args[i+1][1:]):
			i++
			sprint = args[i]
		case a == "--no-frozen":
			frozenToo = true
		case a == "" || strings.HasPrefix(a, "-") || len(refs) == 2 || !retroOneLine(a):
			return base.Usage(w, ArchFanoutVerb)
		default:
			refs = append(refs, a)
		}
	}
	if len(refs) == 0 {
		return base.Usage(w, ArchFanoutVerb)
	}
	w, no := retroOwn(w, ArchFanoutVerb)
	if no != nil {
		return *no
	}
	fail := func(err error) base.Result { return retroCannot(w, ArchFanoutVerb, err) }
	if err := retroTopIsRoot(w); err != nil {
		return fail(err)
	}
	for _, ref := range refs {
		if kind, err := retroObjectType(w, ref+"^{commit}"); err != nil {
			return fail(err)
		} else if kind != "commit" {
			return base.Refuse(w, "%s: %s does not lead to a commit", ArchFanoutVerb, ref)
		}
	}
	if sprint == "" {
		var err error
		if sprint, err = archSprint(w); err != nil {
			return fail(err)
		}
	}
	// What a user's own configuration changes in a diff's text is pinned.
	diff, err := retroGit(w, append(append([]string{"-c", "core.quotepath=false", "diff", "--no-ext-diff", "--no-textconv", "--no-color",
		"--src-prefix=a/", "--dst-prefix=b/", "--inter-hunk-context=0", "--ignore-submodules", "-M", "-U0"}, refs...), "--")...)
	if err != nil {
		return fail(err)
	}
	shifts, err := archShifts(diff)
	if err != nil {
		return fail(err)
	}
	tracked, err := retroGitNames(w, "ls-files", "-z")
	if err != nil {
		return fail(err)
	}
	untracked, err := retroGitNames(w, "ls-files", "--others", "--exclude-standard", "-z")
	if err != nil {
		return fail(err)
	}
	corpus, own := archCorpus(append(tracked, untracked...), record.OutputName, sprint, frozenToo)
	loose, late := retroSet(untracked), 0
	var all []archStale
	gone := 0
	for _, p := range corpus {
		if loose[p] {
			late++
		}
		data, err := base.ReadPlain(w.FS, retroAt(w, p))
		if base.NothingThere(err) {
			gone++ // the index still holds it
			continue
		}
		if err != nil {
			return fail(err)
		}
		for i, l := range retroLines(string(data)) {
			all = append(all, archMoved(p, i+1, round.JoinCites(l), shifts)...)
		}
	}
	work := archWorklist(all)

	to, named, control, applied := "<working tree>", sprint, "", "applied"
	if len(refs) == 2 {
		to = refs[1]
	}
	if sprint == "" {
		named = "UNDETECTED"
	}
	if frozenToo {
		control, applied = "   [--no-frozen: this is the CONTROL run]", "DISABLED"
	}
	say := func(format string, a ...any) { fmt.Fprintf(w.Stdout, format, a...) }
	say("propagation fan-out worklist — %s..%s\n  sprint:         %s\n  shifting files: %d\n  mutable corpus: %d files%s\n", refs[0], to, named, len(shifts), len(corpus), control)
	say("    of those, from the current sprint: %d\n    of those, untracked (not yet git-added): %d\n  frozen set:     %s\n", own, late, applied)
	if gone > 0 {
		say("  not on disk:    %d file(s) of the index\n", gone)
	}
	say("\n")
	scoped := true
	lost := func(why string) { scoped = false; say("SCOPING FAILURE: %s\n\n", why) }
	if sprint == "" {
		lost("no current sprint could be detected, so the sprint's own files dropped out entirely. Either the project root is not a consumer's, or pass --sprint.")
	} else if own == 0 {
		lost("sprint " + sprint + " was declared, but not one corpus file came from its artifact directory. The tree at this root does not hold that sprint.")
	}
	if len(corpus) == 0 {
		lost("the corpus is empty — every candidate was filtered out. Re-run with --no-frozen to see whether the frozen set swallowed it.")
	}
	if len(shifts) == 0 && scoped {
		say("NOTE: the diff contains no line-shifting hunk in a citable file. An empty worklist here means nothing moved, NOT that the citations were checked.\n\n")
	}
	say("WORKLIST (%d)\n", len(work))
	for _, s := range work {
		say("  %s:%d  ->  %s:%d   (first shift %d)\n", base.ShownName(s.file), s.line, base.ShownName(s.target), s.cited, s.from)
	}
	if len(work) == 0 {
		say("  (none — subject to the controls above)\n")
	} else {
		say("\nEach line is a citation whose target moved at or above the cited line. Open both ends and re-derive it. This is a worklist, not a verdict — a citation here may still be correct.\n")
	}
	if !scoped {
		say("\nThe scope was never established, so the worklist above is not a statement about this repository's citations. Nothing here was judged.\n")
		return retroAnswer(2, "scoping")
	}
	return retroAnswer(0, "listed")
}

// archSprint is the current sprint's directory name: the one the status files hold, else the highest directory
// of a sprint among the planning files; "" for none.
func archSprint(w base.World) (string, error) {
	n, has, err := record.SprintOnDisk(w, w.Root)
	if err != nil {
		return "", err
	}
	if has {
		return "s" + strconv.Itoa(n), nil
	}
	names, err := w.FS.ReadDir(retroAt(w, retroStateRel(retroPlanning)))
	if err != nil {
		if base.NothingThere(err) {
			return "", nil
		}
		return "", err
	}
	best := -1
	for _, name := range names {
		if d, ok := strings.CutPrefix(name, "s"); ok && retroSprintOK(d) && retroAtoi(d) > best {
			best = retroAtoi(d)
		}
	}
	if best < 0 {
		return "", nil
	}
	return "s" + strconv.Itoa(best), nil
}
