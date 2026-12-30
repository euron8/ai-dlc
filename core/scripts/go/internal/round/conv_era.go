package round

import (
	"bytes"
	"fmt"
	"strings"

	"ai-dlc/internal/base"
)

// ConvEraResolve answers which side of a rule a series stands on: token is the rule's sentence, firstPass the
// path of the series' first pass file and firstAt that pass's invoked_at. The rulebook read is the first
// installed one in the directories above the pass, as the caller names it. The sentence is dated by the oldest commit on this branch
// that added it to the installed file, a merge counting as the commit that brought it here.
func ConvEraResolve(w base.World, token, firstPass, firstAt string) ConvEra {
	era, _ := convEraResolve(w, token, firstPass, firstAt)
	return era
}

// convEraResolve is ConvEraResolve with what it could not read: err is set when a directory, the rulebook or
// git did not answer, and the era given beside it is the one ConvEraResolve answers.
func convEraResolve(w base.World, token, firstPass, firstAt string) (ConvEra, error) {
	return convEraResolveIn(w, token, firstPass, firstAt, new(convEraRepo))
}

// convEraRepo is what git said of the repository a rulebook stands in: root is the directory asked, "" before git answered.
// It holds while nothing writes there.
type convEraRepo struct {
	root     string
	workTree bool
	full     bool // the history is known to be whole
}

// convEraResolveIn is convEraResolve for a caller that asks more than one era of a series.
func convEraResolveIn(w base.World, token, firstPass, firstAt string, repo *convEraRepo) (ConvEra, error) {
	if token == "" {
		return ConvEra{State: ConvEraUndeclared}, nil
	}
	none := ConvEra{State: ConvEraNoToken}
	dir := "."
	if i := strings.LastIndex(firstPass, "/"); i >= 0 {
		dir = firstPass[:i+1]
	}
	if _, err := mergePhysical(w, dir); err != nil {
		return none, fmt.Errorf("cannot read %s: %v", dir, err)
	}
	// One walk, up the directories of the pass's path as the caller names it. A path with a step to a parent
	// names no such row of directories and finds no rulebook. The walk ends below the file system's root.
	given := mergePathSpelled(w.Cwd, dir)
	for _, step := range strings.Split(given, "/") {
		if step == ".." {
			return none, nil
		}
	}
	root := ""
	var unread error
	for at := given; at != "" && root == ""; at = at[:strings.LastIndex(at, "/")] {
		st, err := w.FS.Stat(at + "/" + convEraRulebook)
		if err == nil && st.IsRegular {
			root = at
		} else if err != nil && !mergePathGone(err) && unread == nil {
			unread = fmt.Errorf("cannot read %s: %v", at+"/"+convEraRulebook, err)
		}
	}
	if root == "" {
		return none, unread
	}
	text, err := w.FS.ReadFile(root + "/" + convEraRulebook)
	if err != nil {
		none.Root = root
		return none, fmt.Errorf("cannot read %s: %v", root+"/"+convEraRulebook, err)
	}
	if !bytes.Contains(text, []byte(token)) {
		none.Root = root
		return none, unread
	}
	if repo.root != root {
		got, err := convEraRepoOf(w, root)
		if err != nil && unread == nil {
			unread = err
		}
		if *repo = got; err != nil {
			repo.root = "" // no answer is kept for the next era
		}
	}
	g := convEraGit{WorkTree: repo.workTree, Full: repo.full}
	if g.Full {
		out := mergeGit(w, root, "log", "--first-parent", "--diff-merges=first-parent", "--no-patch", "--no-color",
			"-S"+token, "--format=%ct", "--", convEraRulebook)
		if out.Err == nil && out.Exit == 0 {
			g.Commits = string(out.Stdout)
		} else if head := mergeGit(w, root, "rev-parse", "--verify", "--quiet", "HEAD"); unread == nil && (out.Err != nil || head.Err != nil || head.Exit != 1) {
			// Git answers 1 here on a branch with no commit yet: there is no history to ask, which is an answer.
			unread = fmt.Errorf("git did not answer in %s (exit %d)", root, out.Exit)
		}
	}
	return convEraDecide(root, firstAt, g), unread
}

// convEraRepoOf asks git about the repository root stands in. The error is a git that did not answer; what is known is
// given beside it. Outside every repository git fails, and that is an answer here.
func convEraRepoOf(w base.World, root string) (convEraRepo, error) {
	r := convEraRepo{root: root}
	var unread error
	asked := mergeGit(w, root, "rev-parse", "--is-inside-work-tree")
	if asked.Err != nil || asked.Exit != 0 && convEraHasGit(w, root) {
		unread = fmt.Errorf("git did not answer in %s (exit %d)", root, asked.Exit)
	}
	if r.workTree = mergeGitLine(asked) == "true"; r.workTree {
		asked = mergeGit(w, root, "rev-parse", "--is-shallow-repository")
		if (asked.Err != nil || asked.Exit != 0) && unread == nil {
			unread = fmt.Errorf("git did not answer in %s (exit %d)", root, asked.Exit)
		}
		r.full = mergeGitLine(asked) == "false"
	}
	return r, unread
}

// convEraHasGit says whether a repository is named in a directory or above it, so that a git that fails there
// failed over a repository and did not say there is none. A directory that cannot be asked counts as one.
func convEraHasGit(w base.World, dir string) bool {
	at, err := mergePhysical(w, dir)
	if err != nil {
		return true
	}
	for ; ; at = at[:strings.LastIndex(at, "/")] {
		if _, err := w.FS.Lstat(at + "/.git"); err == nil || !mergePathGone(err) {
			return true
		}
		if at == "" {
			return false
		}
	}
}
