package shard

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
)

// partRouteFindingsVerb reads the prior review's findings. It belongs to a higher package, so it is called by name.
const partRouteFindingsVerb = "check carried-findings"

var (
	partRouteFindingsProgram = "validate-carried-findings" + ".sh"
	partRouteProgram         = "partition-review-diff" + ".sh"
)

// partRoutePrior is what a prior review and the rework since it say.
type partRoutePrior struct {
	wt        string
	from, sha string // the prior's reviewed sha and the frozen one, both full
	classes   string // the findings rows as they were given
	findings  []partRouteFinding
	delta     []string // `git diff --name-status` lines
	code      []partRouteChange
	name      string
	review    []byte
	roots     []string
	captures  map[string]bool
}

// partRouteRead reads the inputs and the prior's findings. captures "" means no list was given. The answer is
// FULL for every doubt; its Word is "" when there is none.
func partRouteRead(w base.World, worktree, prior, sha, captures string) (p partRoutePrior, full PartRouteAnswer) {
	p.name = prior
	var ok bool
	if captures != "" {
		data, ok := partDiffRead(w, captures)
		if !ok {
			return p, partRouteFull("--exclude-captures file %s is not a readable file", captures)
		}
		p.captures = partDiffCaptures(data)
	}
	if p.review, ok = partDiffRead(w, prior); !ok {
		return p, partRouteFull("prior review %s is not a readable file", prior)
	}
	var fault string
	if p.wt, p.roots, fault = partRouteSetup(w, worktree); fault != "" {
		return p, partRouteFull("%s", fault)
	}
	if sha == "" || partDiffShaFault(sha) != "" {
		return p, partRouteFull("frozen sha '%s' is not a full lowercase hex object name", sha)
	}
	if p.sha, ok = partDiffCommit(w, p.wt, sha); !ok {
		return p, partRouteFull("frozen sha %s names no commit in %s", sha, p.wt)
	}
	_, abs, ok := partDiffNamed(w, prior)
	if !ok {
		return p, partRouteFull("prior review %s is not a readable file", prior)
	}
	got := base.Call(w, partRouteFindingsVerb, "--classes", abs)
	if got.Exit != 0 {
		why := partDiffFirstLine(got.PrintedErr)
		if why == "" {
			why = partDiffFirstLine(got.Printed)
		}
		return p, partRouteFull("%s --classes %s exited non-zero: %s", partRouteFindingsProgram, prior, why)
	}
	p.classes = got.Values["classes"]
	if p.findings = partRouteFindings(p.classes); len(p.findings) == 0 {
		return p, partRouteFull("%s carries no Critical or Important finding; a re-review with nothing to route is a full review", prior)
	}
	return p, full
}

// partRouteDelta reads the rework since the prior: from its one reviewed sha to the frozen one.
func (p *partRoutePrior) partRouteDelta(w base.World) (full PartRouteAnswer) {
	outside := partRouteOutside(p.review)
	if run := partRouteReplay(outside); run != "" {
		return partRouteFull("%s carries '%s', a hand-over replay whose result is not RED; a failed replay is re-validated in full", p.name, run)
	}
	short, fault := partRouteReviewed(p.name, outside)
	if fault != "" {
		return partRouteFull("%s", fault)
	}
	var ok bool
	if p.from, ok = partDiffCommit(w, p.wt, short); !ok {
		return partRouteFull("the prior reviewed-sha %s names no commit in %s", short, p.wt)
	}
	if partDiffAncestor(w, p.wt, p.from, p.sha) != 0 {
		return partRouteFull("the prior reviewed-sha %s is not an ancestor of %s (a rebase or force-push); the delta is not this rework", p.from, p.sha)
	}
	if p.delta, ok = partRouteNames(w, p.wt, p.from, p.sha); !ok {
		return partRouteFull("git diff %s..%s failed in %s", p.from, p.sha, p.wt)
	}
	if partDiffFilled(p.delta) == 0 {
		return partRouteFull("the delta %s..%s is empty; nothing reworked is nothing to route", p.from, p.sha)
	}
	p.code = partRouteCode(p.delta, p.roots, p.captures)
	return full
}

// partRouteSetup is the worktree and its scan roots. A list that cannot be read is a fault, never an empty list.
func partRouteSetup(w base.World, worktree string) (wt string, roots []string, fault string) {
	wt, fault = partDiffWorktree(w, worktree)
	if fault != "" {
		return "", nil, fault
	}
	roots, err := base.ArtifactScanRoots(w, wt, "")
	if err != nil || partDiffFilled(roots) == 0 {
		return "", nil, partDiffRootsProgram + " --scan-roots --root " + wt + " printed no scan root"
	}
	return wt, roots, ""
}

// partRouteNames is the changed paths of a range, one `<status>\t<path>` line each, from the top of the work tree
// wherever in it wt is.
func partRouteNames(w base.World, wt, from, to string) ([]string, bool) {
	out := partDiffGit(w, wt, "-c", "core.quotePath=false", "diff", "--name-status", "--no-relative", "--no-renames", "--no-textconv", "--no-ext-diff", from+".."+to)
	return partDiffLines(out.Stdout), out.Err == nil && out.Exit == 0
}

// PartRoute says whether a gate-1 re-review is record-only: every finding of the prior review is of a class in
// PartRouteClasses, and the rework since it changed no code or test path. The word is ROUTE or FULL, and FULL is
// the answer to every doubt. captures "" means no list.
func PartRoute(w base.World, worktree, prior, sha, captures string) PartRouteAnswer {
	p, full := partRouteRead(w, worktree, prior, sha, captures)
	if full.Word != "" {
		return full
	}
	if why := partRouteClassFault(p.findings); why != "" {
		return partRouteFull("%s", why)
	}
	if full = p.partRouteDelta(w); full.Word != "" {
		return full
	}
	if len(p.code) > 0 {
		return partRouteFull("the delta %.12s..%.12s changes %d code path(s), first %s; a rework that edits code or tests is re-reviewed in full whatever the findings' classes",
			p.from, p.sha, len(p.code), p.code[0].Path)
	}
	return PartRouteAnswer{PartRouteRoute, fmt.Sprintf("ROUTE: %d Critical/Important finding(s), every one %s; the delta %.12s..%.12s (%d path(s)) carries no code path",
		len(p.findings), strings.ReplaceAll(PartRouteClasses, " ", "|"), p.from, p.sha, partDiffFilled(p.delta))}
}

// PartNarrowAnswer is a narrowed re-review: the reworked code paths the prior's CODE and TEST findings name, and
// every other reworked code path. Only Word and Line are set when the word is FULL.
type PartNarrowAnswer struct {
	PartRouteAnswer
	ResidueLine    string // printed after Line
	Named, Residue []string
	Base           string // the prior's reviewed sha, full
}

// PartNarrow splits the rework since a prior review by what that review's findings name. The word is NARROW or
// FULL.
func PartNarrow(w base.World, worktree, prior, sha, captures string) PartNarrowAnswer {
	no := func(a PartRouteAnswer) PartNarrowAnswer { return PartNarrowAnswer{PartRouteAnswer: a} }
	p, full := partRouteRead(w, worktree, prior, sha, captures)
	if full.Word != "" {
		return no(full)
	}
	if why := partRouteNarrowFault(p.findings); why != "" {
		return no(partRouteFull("%s", why))
	}
	if full = p.partRouteDelta(w); full.Word != "" {
		return no(full)
	}
	named, residue, ok := partRouteSplit(p.classes, p.code)
	if !ok {
		return no(partRouteFull("the named set and the residue do not hold every code path of the delta exactly once; a narrowed pass would drop a reworked file"))
	}
	if len(named) == 0 {
		return no(partRouteFull("no code path of the delta %.12s..%.12s is a file the prior's CODE or TEST findings name; a rework of other files is re-reviewed in full", p.from, p.sha))
	}
	return PartNarrowAnswer{
		PartRouteAnswer: PartRouteAnswer{PartRouteNarrow, partRouteListLine("NARROW:", named)},
		ResidueLine:     partRouteListLine("RESIDUE:", residue),
		Named:           named,
		Residue:         residue,
		Base:            p.from,
	}
}

// partRouteFrozen reads what the two gate questions share: the captures, the worktree, its roots and the shape
// of the frozen sha.
func partRouteFrozen(w base.World, worktree, sha, captures string) (wt string, roots []string, cited map[string]bool, no PartRouteAnswer) {
	if captures != "" {
		data, ok := partDiffRead(w, captures)
		if !ok {
			return "", nil, nil, partRouteRefuse("--exclude-captures file %s is not a readable file", captures)
		}
		cited = partDiffCaptures(data)
	}
	wt, roots, fault := partRouteSetup(w, worktree)
	if fault != "" {
		return "", nil, nil, partRouteRefuse("%s", fault)
	}
	if partDiffShaFault(sha) != "" {
		return "", nil, nil, partRouteRefuse("frozen sha '%s' is not a full lowercase hex object name", sha)
	}
	return wt, roots, cited, no
}

// PartGate1Rerun says whether gate 1 runs again after a rework: the range adds a test file, or changes a line of
// a code or test path that is not blank, a comment or a docstring, or changes a submodule or a path git has to
// quote, whose lines cannot be read. The word is GATE1-RERUN, GATE1-SKIP or REFUSED; only GATE1-SKIP lets gate 1
// stand.
func PartGate1Rerun(w base.World, worktree, from, sha, captures string) PartRouteAnswer {
	if worktree == "" || from == "" || sha == "" {
		return partRouteRefuse("usage: %s --gate1-rerun <worktree> <base> <frozen-sha> [--exclude-captures <file>]", partRouteProgram)
	}
	wt, roots, cited, no := partRouteFrozen(w, worktree, sha, captures)
	if no.Word != "" {
		return no
	}
	to, ok := partDiffCommit(w, wt, sha)
	if !ok {
		return partRouteRefuse("frozen sha %s names no commit in %s", sha, wt)
	}
	at, ok := partDiffCommit(w, wt, from)
	if !ok {
		return partRouteRefuse("base '%s' names no commit in %s", from, wt)
	}
	if partDiffAncestor(w, wt, at, to) != 0 {
		return partRouteRefuse("base %s is not an ancestor of %s", at, to)
	}
	delta, ok := partRouteNames(w, wt, at, to)
	if !ok {
		return partRouteRefuse("git diff %s..%s failed in %s", at, to, wt)
	}
	code := partRouteCode(delta, roots, cited)
	if added := partRouteAddedTest(code); added != "" {
		return PartRouteAnswer{PartRouteRerun, fmt.Sprintf("GATE1-RERUN: the range %.12s..%.12s adds the test file %s", at, to, added)}
	}
	// Asked of git with the modes, and with no submodule left out by a setting: a change nobody can read here
	// runs gate 1 again.
	raw := partDiffGit(w, wt, "-c", "core.quotePath=false", "diff", "--raw", "--no-relative", "--no-renames", "--no-ext-diff", "--ignore-submodules=none", at+".."+to)
	if raw.Err != nil || raw.Exit != 0 {
		return partRouteRefuse("git diff --raw %s..%s failed in %s", at, to, wt)
	}
	if doubt := partRouteDoubt(partDiffLines(raw.Stdout)); doubt != "" {
		return PartRouteAnswer{PartRouteRerun, fmt.Sprintf("GATE1-RERUN: the range %.12s..%.12s changes %s", at, to, doubt)}
	}
	moved, first := 0, ""
	for _, c := range code {
		n, ok := partRouteMoved(w, wt, at, to, c)
		if !ok {
			return partRouteRefuse("git diff -U0 of %s failed", c.Path)
		}
		if moved += n; n > 0 && first == "" {
			first = c.Path
		}
	}
	if moved > 0 {
		return PartRouteAnswer{PartRouteRerun, fmt.Sprintf("GATE1-RERUN: the range %.12s..%.12s changes %d non-blank, non-comment, non-docstring line(s) in code or test paths, first %s", at, to, moved, first)}
	}
	return PartRouteAnswer{PartRouteSkip, fmt.Sprintf("GATE1-SKIP: the range %.12s..%.12s adds no test file and changes no code or test line outside blanks, comments and docstrings (%d code path(s) read, %d path(s) in the range)",
		at, to, len(code), partDiffFilled(delta))}
}

// partRouteNameAsIs keeps git on macOS from composing the letters of a file name it is given: the name then names
// no file, and a change in the file reads as none.
const partRouteNameAsIs = "core.precomposeUnicode=false"

// partRouteMoved is how many code lines one path's change touches, on both sides. A binary change is one.
func partRouteMoved(w base.World, wt, from, to string, c partRouteChange) (n int, ok bool) {
	// The path is that one file, never a pattern: git reads a leading `:` and any glob character otherwise. It is
	// taken from the top of the work tree, as it was listed, not from wt. A caller's setting that turns the
	// `:(...)` form itself into a file name is dropped. In colour no hunk header would be known.
	out := w.Run(base.Cmd{
		Argv:  []string{"git", "-C", wt, "-c", partRouteNameAsIs, "diff", "-U0", "--no-color", "--no-relative", "--no-renames", "--no-textconv", "--no-ext-diff", from + ".." + to, "--", ":(top,literal)" + c.Path},
		Env:   []string{"LC_ALL=C"},
		Unset: []string{"GIT_LITERAL_PATHSPECS", "GIT_GLOB_PATHSPECS", "GIT_NOGLOB_PATHSPECS", "GIT_ICASE_PATHSPECS"},
	})
	if out.Err != nil || out.Exit != 0 {
		return 0, false
	}
	old, now, binary := partRouteHunks(out.Stdout)
	if binary {
		return 1, true
	}
	lang := partRouteLang(c.Path)
	if c.Status != "A" {
		data, there, ok := partRouteBlob(w, wt, from, c.Path)
		if !there || !ok { // the diff has just listed it there
			return 0, false
		}
		n += partRouteTouched(old, partRouteCodeLines(lang, data))
	}
	if c.Status != "D" {
		data, there, ok := partRouteBlob(w, wt, to, c.Path)
		if !there || !ok {
			return 0, false
		}
		n += partRouteTouched(now, partRouteCodeLines(lang, data))
	}
	return n, true
}

// partRouteBlob is a file's bytes at a commit; there is false when the commit does not hold it, and ok when git
// could not say or could not read it.
func partRouteBlob(w base.World, wt, at, p string) (data []byte, there, ok bool) {
	out := partDiffGit(w, wt, "-c", partRouteNameAsIs, "show", at+":"+p, "--") // never a pattern of paths
	if out.Err == nil && out.Exit == 0 {
		return out.Stdout, true, true
	}
	ls := partDiffGit(w, wt, "-c", partRouteNameAsIs, "--literal-pathspecs", "ls-tree", "--full-tree", "-z", at, "--", p)
	return nil, false, ls.Err == nil && ls.Exit == 0 && len(ls.Stdout) == 0
}

// PartRouteG3 says whether gate 2 stands after a gate-3 rework: the rework from the sha QA passed, through the
// sha gate 3 judged, to the frozen one changed no code path, and the story file only in its Dev Agent Record.
// The word is ROUTE, FULL or REFUSED (a bad argument). story is relative to the worktree's top.
func PartRouteG3(w base.World, worktree, goSha, g3Sha, sha, story, captures string) PartRouteAnswer {
	if worktree == "" || goSha == "" || g3Sha == "" || sha == "" || story == "" {
		return partRouteRefuse("usage: %s --route-g3 <worktree> <go-sha> <g3-sha> <frozen-sha> <story file> [--exclude-captures <file>]", partRouteProgram)
	}
	wt, roots, cited, no := partRouteFrozen(w, worktree, sha, captures)
	if no.Word != "" {
		return no
	}
	to, ok := partDiffCommit(w, wt, sha)
	if !ok {
		return partRouteFull("frozen sha %s names no commit in %s", sha, wt)
	}
	passed, ok := partDiffCommit(w, wt, goSha)
	if !ok {
		return partRouteFull("the go-signal sha '%s' names no commit in %s", goSha, wt)
	}
	judged, ok := partDiffCommit(w, wt, g3Sha)
	if !ok {
		return partRouteFull("the gate-3 sha '%s' names no commit in %s", g3Sha, wt)
	}
	if partDiffAncestor(w, wt, passed, judged) != 0 {
		return partRouteFull("the go-signal sha %s is not an ancestor of the gate-3 sha %s; gate 3 did not judge a rework of what QA passed", passed, judged)
	}
	if judged == to {
		return partRouteFull("the frozen sha is the sha gate 3 judged, no new commit: a re-validation gate 3 asked for")
	}
	if partDiffAncestor(w, wt, judged, to) != 0 {
		return partRouteFull("the gate-3 sha %s is not an ancestor of the frozen sha %s", judged, to)
	}
	delta, ok := partRouteNames(w, wt, passed, to)
	if !ok {
		return partRouteFull("git diff %s..%s failed in %s", passed, to, wt)
	}
	if partDiffFilled(delta) == 0 {
		return partRouteFull("the delta %s..%s is empty; nothing reworked is nothing to route", passed, to)
	}
	if code := partRouteCode(delta, roots, cited); len(code) > 0 {
		return partRouteFull("the delta %.12s..%.12s changes %d code path(s), first %s; a rework that edits code or tests is re-validated in full",
			passed, to, len(code), code[0].Path)
	}
	was, _, ok := partRouteBlob(w, wt, passed, story)
	if !ok {
		return partRouteFull("git cannot read the story file %s at %s in %s", story, passed, wt)
	}
	is, _, ok := partRouteBlob(w, wt, to, story)
	if !ok {
		return partRouteFull("git cannot read the story file %s at %s in %s", story, to, wt)
	}
	if partRouteStoryMoved(was, is) {
		return partRouteFull("the story file %s changes outside its Dev Agent Record between %.12s and %.12s; the rework moved the acceptance text", story, passed, to)
	}
	return PartRouteAnswer{PartRouteRoute, fmt.Sprintf("ROUTE: the gate-3 rework %.12s..%.12s (%d path(s)) carries no code path and no story change outside the Dev Agent Record",
		passed, to, partDiffFilled(delta))}
}
