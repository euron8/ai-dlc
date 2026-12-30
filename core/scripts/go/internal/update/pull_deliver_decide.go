package update

import (
	"fmt"
	"regexp"
	"strings"

	"ai-dlc/internal/base"
)

// What `pull deliver` decides about the call, the branch, the operator's files and the commit's text.

// pullDeliverAsk is what the step was called with.
type pullDeliverAsk struct {
	Whole        []string
	From, Theirs string
}

func pullDeliverParse(args []string) (a pullDeliverAsk, ok bool) {
	for len(args) > 1 && args[0] == "--whole" {
		if args[1] == "" {
			return a, false
		}
		a.Whole, args = append(a.Whole, args[1]), args[2:]
	}
	if len(args) != 2 || args[0] == "" || strings.HasPrefix(args[0], "-") {
		return a, false
	}
	a.From, a.Theirs = args[0], args[1]
	return a, true
}

// pullDeliverAgain is the whole command, with more files taken whole.
func pullDeliverAgain(pair pullPair, whole []string, more ...string) string {
	var words []string
	seen := map[string]bool{}
	for _, p := range append(append([]string(nil), whole...), more...) {
		if !seen[p] {
			seen[p] = true
			words = append(words, "--whole", p)
		}
	}
	return applyRun(PullDeliverVerb, append(words, pair.from, pair.theirs)...)
}

const pullUntanglePrefix = pullBranchPrefix + "untangle-"

// pullUntangled: the branch is an untangle's, and no step of a pull to theirs has run here. An untangle's files are named by its
// plan alone: deliver would commit every changed file of the project.
func pullUntangled(branch, theirs string, k pullKept) bool {
	return strings.HasPrefix(branch, pullUntanglePrefix) && k.Snapshot.Theirs != theirs && k.Writes.Theirs != theirs
}

func pullUntangleWords(branch string) string {
	const plan = "_bmad-output/ai-dlc-update/untangle-plan.md"
	return "this is an untangle branch, and no step of this pull has run in this project, so nothing tells the untangle's files from your own. Nothing was written. Deliver it by hand: " +
		"(1) `git --literal-pathspecs add -- <path>...` with every file " + plan + " names, and no other; (2) `git --literal-pathspecs commit -- <path>...` with the same files, which leaves out what else is staged; (3) `git push -u origin " + nextQuote(branch) +
		"`; (4) " + applyRun(PullCutFromVerb, branch) + " prints the branch the pull request goes into, and when it prints nothing, ask the operator; (5) `gh pr create --base <that branch> --head " +
		nextQuote(branch) + " --title <title> --body-file " + plan + "`."
}

var pullSkillBranchRE = regexp.MustCompile(`^ai-dlc-update/([0-9]+\.[0-9]+\.[0-9]+-reconcile-|self-update-|untangle-)`)

// pullSkillBranch: the name is one of a branch the update cuts itself, never one a pull request goes into.
func pullSkillBranch(name string) bool { return pullSkillBranchRE.MatchString(name) }

// pullPR is an open pull request of the branch.
type pullPR struct{ Number, URL string }

// pullPRList reads the lines of `gh pr list`: a number, a tab and an address, and of a merged one a tab and the last commit that it took.
func pullPRList(text []byte) (open []pullPR, merged map[string]string, err error) {
	if len(text) == 0 {
		return nil, nil, nil
	}
	merged = map[string]string{}
	for _, l := range strings.Split(strings.TrimSuffix(string(text), "\n"), "\n") {
		if l = strings.TrimSuffix(l, "\r"); l == "" {
			continue
		}
		number, url, ok := strings.Cut(l, "\t")
		url, head, done := strings.Cut(url, "\t")
		for i := 0; i < len(number); i++ {
			ok = ok && base.IsDigitC(number[i])
		}
		if !ok || number == "" || !pullPlainWord(url) || done && !pullIsID(head) {
			return nil, nil, fmt.Errorf("gh printed a line that is no pull request: %q", l)
		}
		if done {
			merged[head] = url
		} else {
			open = append(open, pullPR{number, url})
		}
	}
	return open, merged, nil
}

func pullPlainWord(s string) bool {
	for i := 0; i < len(s); i++ {
		if !base.IsGraphC(s[i]) {
			return false
		}
	}
	return s != ""
}

// pullOperatorNew is the selected files that were there when the pull began, that no commit holds, and that are not committed
// whole by rule. Such a file has no earlier version to take the pull's change from.
func pullOperatorNew(snap *pullSnapshot, take []pullStatusRow, always map[string]bool, head map[string]pullEntry) []string {
	if snap == nil {
		return nil
	}
	was, seen := pullPaths(snap.Rows), map[string]bool{}
	var out []string
	for _, r := range take {
		if was[r.Path] && !seen[r.Path] && !always[r.Path] && r.Pair == "-" && head[r.Path].Mode == "" {
			seen[r.Path] = true
			out = append(out, r.Path)
		}
	}
	return out
}

// pullSplitNames is the selected files whose names would break a list of one path to a line with a tab between fields, as they
// are printed.
func pullSplitNames(take []pullStatusRow) []string {
	var out []string
	for _, r := range take {
		if strings.ContainsAny(r.Path, "\t\n") {
			out = append(out, base.ShownName(r.Path))
		}
	}
	return out
}

// pullNewWhy is the reason word of such a file.
const pullNewWhy = "new"

func pullOverlapRows(files []pullApartNot) []string {
	var out []string
	for _, f := range files {
		out = append(out, "NOTE deliver-dirty-overlap "+base.ShownName(f.Path)+" "+f.Why)
	}
	return out
}

func pullOverlapWords(pair pullPair, whole []string, files []pullApartNot) string {
	var all, unrecorded []string
	for _, f := range files {
		all = append(all, f.Path)
		if f.Why == "unrecorded" {
			unrecorded = append(unrecorded, f.Path)
		}
	}
	out := "each file above was already changed when the pull began and the pull changed it too, and its change cannot be told from your own edit (overlap: the edits touch the same lines; unrecorded: what the file held before the pull was not recorded, or no step of this update recorded what it holds now; " +
		pullNewWhy + ": the file was there and in no commit, and it is not what the release ships). Nothing was committed. Staging a file does not change this. "
	if len(unrecorded) > 0 {
		out += "For an unrecorded file that the pull itself wrote, move your own edits to it aside and run " + applyRun(PullRecordVerb, append([]string{pair.from, pair.theirs, "--"}, unrecorded...)...) +
			" with only such files named, then deliver again. "
	}
	return out + "To commit a file whole, as it is now, your own edit in it included, name it with --whole; the commit and the pull request say so. For every file above: " +
		pullDeliverAgain(pair, whole, all...) + ". To keep your edit out, save it elsewhere and take it out of the file first, then make it again after the deliver."
}

// The record of the commit deliver is about to make: the commit it goes on, the files it is made from, and the operator's edits that a commit
// hook of the project could add to it. While it stands, every run asks again what the hook did, so a run that was killed over
// the commit, or stopped on it, pushes nothing unseen.
const pullCommitWord = "ai-dlc-pull-commit"

type pullCommitRecord struct {
	Theirs, Head, Tree string
	Mine               []string
}

func pullCommitParse(text []byte) (pullCommitRecord, error) {
	h, lines, err := pullRecordSplit(text, pullCommitWord)
	if err != nil {
		return pullCommitRecord{}, err
	}
	if h.Version != "1" || len(h.Rest) != 3 || !pullIsID(h.Rest[0]) || !pullIsID(h.Rest[1]) || !pullIsID(h.Rest[2]) {
		return pullCommitRecord{}, fmt.Errorf("the first line of the %s record is not one this program knows", pullCommitWord)
	}
	r := pullCommitRecord{Theirs: h.Rest[0], Head: h.Rest[1], Tree: h.Rest[2]}
	for i, l := range lines {
		p, err := pullPathIn(l)
		if err != nil {
			return pullCommitRecord{}, fmt.Errorf("line %d: %w", i+2, err)
		}
		r.Mine = append(r.Mine, p)
	}
	return r, nil
}

func pullCommitFormat(r pullCommitRecord) []byte {
	var b strings.Builder
	fmt.Fprintf(&b, "%s 1 %s %s %s\n", pullCommitWord, r.Theirs, r.Head, r.Tree)
	for _, p := range r.Mine {
		b.WriteString(pullPathOut(p) + "\n")
	}
	return []byte(b.String())
}

// pullMine is the files with an edit of the operator's that the commit leaves out: one taken apart, and a changed one that the pull did
// not select.
func pullMine(apart []pullEntry, now, take []pullStatusRow) []string {
	var out []string
	taken, seen := pullPaths(take), map[string]bool{}
	for _, e := range apart {
		seen[e.Path] = true
		out = append(out, e.Path)
	}
	for _, r := range now {
		if !taken[r.Path] && !seen[r.Path] {
			seen[r.Path] = true
			out = append(out, r.Path)
		}
	}
	return out
}

// pullHooked is the commit into which a hook put such edits, and their files; no Paths, none.
type pullHooked struct {
	Commit string
	Before string // the commit it was made on, as the branch is now
	Paths  []string
	Others []string // files that the hook changed or added itself, the pull's own too
}

// pullHookedOf: wanted is what deliver put into its commit, changed what the commit changes, differ where it is not what deliver made. A commit
// with none of the pull's own files is one the operator made, not deliver's. A hook that changes only the pull's own files, or
// adds one it made, touches none of the operator's. whole: the commit has every one of the pull's own files, so it is deliver's and no other.
func pullHookedOf(commit string, wanted, changed, differ, mine []string) (r pullHooked, whole bool) {
	is, in := pullSet(mine), pullSet(changed)
	own, some := false, false
	whole = true
	for _, p := range wanted {
		if !is[p] {
			own, some, whole = true, some || in[p], whole && in[p]
		}
	}
	if own && !some {
		return pullHooked{}, false
	}
	r.Commit = commit
	for _, p := range differ {
		switch {
		case !in[p]:
		case is[p]:
			r.Paths = append(r.Paths, p)
		default:
			r.Others = append(r.Others, p)
		}
	}
	return r, whole && own
}

func pullHookedRows(files []string) []string {
	var out []string
	for _, p := range files {
		out = append(out, "NOTE deliver-hook-changed "+base.ShownName(p)+" holds an edit of your own in the commit")
	}
	return out
}

func pullHookedWords(pair pullPair, whole []string, r pullHooked, left []string) string {
	others := ""
	if len(r.Others) > 0 {
		var names []string
		for _, p := range r.Others {
			names = append(names, base.ShownName(p))
		}
		others = "run " + applyRun(PullRecordVerb, append([]string{pair.from, pair.theirs, "--"}, r.Others...)...) + ", which takes these files as they are on disk now, what the hook made or changed and any edit you made since (" + strings.Join(names, ", ") + "; look at each first), and then "
	}
	return "the commit " + r.Commit + " holds this update and your own edit to each file above: a commit hook of this project put it there, or you made that commit yourself. Nothing was pushed, and nothing will be while that commit is in the branch. " +
		"To keep the edits out: stop the hook, if one did it, from adding those files, take the commit back with `git reset --soft " + r.Commit + "^` (the files and what you had staged of them stay as they are), and " + others + "run " + pullDeliverAgain(pair, whole) + ". To let the edits into the update, run " + pullDeliverAgain(pair, whole, left...) + "."
}
