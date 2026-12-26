package checks

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"ai-dlc/internal/base"
)

// The rule binds a review from the commit that brought it. Two things may have brought it, each in either
// layout: the program that stated it before this module, and this module itself.
var (
	carriedOldName  = "validate-carried-findings" + ".s" + "h"
	carriedOldPaths = []string{"scripts/ai-dlc/" + carriedOldName, "core/scripts/" + carriedOldName}
	carriedGoPaths  = []string{"scripts/ai-dlc/go/go.mod", "core/scripts/go/go.mod"}

	carriedRolePaths = []string{".claude/team-roles/qa.md", "core/team-roles/qa.md"}
)

// carriedRepo is the repository a review lies in, found from the review's own directory.
type carriedRepo struct {
	top    string   // "" outside any repository
	known  bool     // its history could be read
	epochs []string // the earliest commit that added each of the two; the rule binds what descends from either
	older  bool     // the first of the two is there: some commit added the older program
	loose  string   // the rule sits here in the checkout and no commit adds it: there is no epoch, and it binds
	why    string   // gitignored or untracked
}

// carriedGit runs git in dir, blind to a repository the caller's environment names.
func carriedGit(w base.World, dir string, args ...string) base.Out {
	return w.Run(base.Cmd{Dir: dir, Argv: append([]string{"git"}, args...),
		Unset: []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_COMMON_DIR"}})
}

func carriedRan(o base.Out) bool { return o.Err == nil && o.Exit == 0 }

func carriedFirst(b []byte) string {
	l, _, _ := strings.Cut(string(b), "\n")
	return l
}

// carriedLocate reads the repository of the review file (a physical path). refused is why no answer can be given.
func carriedLocate(w base.World, file string) (r carriedRepo, refused string) {
	out := carriedGit(w, carriedDir(file), "rev-parse", "--show-toplevel")
	r.top = strings.TrimSuffix(string(out.Stdout), "\n")
	if !carriedRan(out) || r.top == "" {
		return carriedRepo{}, ""
	}
	out = carriedGit(w, r.top, "rev-parse", "--is-shallow-repository")
	if !carriedRan(out) {
		return r, r.top + ": git does not say whether this repository is shallow, so the commit that first added this rule cannot be found"
	}
	if carriedFirst(out.Stdout) == "true" {
		return r, r.top + " is a shallow repository; the commit that first added this rule cannot be found in a truncated history (git fetch --unshallow)"
	}
	first := func(paths []string) (string, bool) {
		out := carriedGit(w, r.top, append([]string{"-c", "log.showSignature=false", "log", "--diff-filter=A", "--reverse", "--format=%H", "HEAD", "--"}, paths...)...)
		return carriedFirst(out.Stdout), carriedRan(out)
	}
	old, ok := first(carriedOldPaths)
	if !ok {
		return r, ""
	}
	module, ok := first(carriedGoPaths)
	if !ok {
		return r, ""
	}
	r.known, r.older = true, old != ""
	for _, c := range []string{old, module} {
		if c != "" {
			r.epochs = append(r.epochs, c)
		}
	}
	if old == "" {
		refused = r.carriedLoose(w, carriedOldPaths)
		if refused == "" && module == "" && r.loose == "" {
			refused = r.carriedLoose(w, carriedGoPaths)
		}
	}
	return r, refused
}

// carriedLoose looks in the checkout for a copy that no commit adds. refused is why it cannot be told.
func (r *carriedRepo) carriedLoose(w base.World, paths []string) (refused string) {
	for _, p := range paths {
		st, _, err := checksStat(w, r.top+"/"+p)
		if err != nil {
			return fmt.Sprintf("whether this rule sits in the checkout cannot be told: %v", err)
		}
		if !st.IsRegular {
			continue
		}
		r.loose, r.why = p, "untracked"
		if carriedRan(carriedGit(w, r.top, "check-ignore", "-q", "--", p)) {
			r.why = "gitignored"
		}
		return ""
	}
	return ""
}

// carriedBefore says whether a file (a physical path) was added by a commit from before the rule, and which. A
// file no commit adds is new, and a question git cannot answer never puts a file before the rule.
func (r carriedRepo) carriedBefore(w base.World, file string) (added string, before bool) {
	if !r.known || r.loose != "" || len(r.epochs) == 0 || !strings.HasPrefix(file, r.top+"/") {
		return "", false
	}
	out := carriedGit(w, r.top, "-c", "log.showSignature=false", "log", "--diff-filter=A", "--format=%H", "-1", "HEAD", "--", file)
	if added = carriedFirst(out.Stdout); !carriedRan(out) || added == "" {
		return "", false
	}
	for _, e := range r.epochs {
		if out := carriedGit(w, r.top, "merge-base", "--is-ancestor", e, added); out.Err != nil || out.Exit != 1 {
			return added, false
		}
	}
	return added, true
}

// carriedPending is why a review predates the rule; "" when the rule binds it.
func (r carriedRepo) carriedPending(w base.World, file string) string {
	if !r.known || r.loose != "" {
		return ""
	}
	if len(r.epochs) == 0 {
		return "no commit on the history of HEAD in " + r.top + " adds it"
	}
	added, before := r.carriedBefore(w, file)
	if !before {
		return ""
	}
	if len(r.epochs) == 2 {
		return fmt.Sprintf("the review was added at %.12s, which descends from neither %.12s nor %.12s (the commits that first added the rule)", added, r.epochs[0], r.epochs[1])
	}
	return fmt.Sprintf("the review was added at %.12s, which does not descend from %.12s (the first commit that added the rule)", added, r.epochs[0])
}

// carriedLegacy says which role file a gate-2 pass ran against, when that file asks for no carried: lines; "" when
// the pass is checked. The role file is read at the pass's reviewed sha, and in the checkout when it cannot be
// found there. A role file that is there and cannot be read lets nothing go unchecked, and so does none at all.
// refused is why git does not say what is at the sha.
func (r carriedRepo) carriedLegacy(w base.World, review []byte) (legacy, refused string) {
	if r.top == "" {
		return "", ""
	}
	sha, why := carriedSha(review)
	if why == "" {
		out := carriedGit(w, r.top, "rev-parse", "-q", "--verify", sha+"^{commit}")
		if out.Err != nil || out.Exit > 1 {
			return "", r.top + ": git does not say whether " + carriedShaField + " " + sha + " names a commit"
		}
		if out.Exit != 0 {
			why = "its " + carriedShaField + " " + sha + " names no commit in " + r.top
		}
	}
	if why == "" {
		for _, p := range carriedRolePaths {
			held := carriedGit(w, r.top, "ls-tree", "--full-tree", sha, "--", p)
			if !carriedRan(held) {
				return "", r.top + ": git does not say whether " + p + " is tracked at " + sha
			}
			if len(held.Stdout) == 0 {
				continue
			}
			role := carriedGit(w, r.top, "cat-file", "blob", sha+":"+p)
			if !carriedRan(role) || carriedHasDuty(role.Stdout) {
				return "", ""
			}
			return p + " at " + sha, ""
		}
		why = "qa.md is tracked at " + sha + " in neither layout"
	}
	for _, p := range carriedRolePaths {
		at := r.top + "/" + p
		st, err := w.FS.Stat(at)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil || !st.IsRegular {
			return "", ""
		}
		role, err := w.FS.ReadFile(at)
		if err != nil || carriedHasDuty(role) {
			return "", ""
		}
		return at + " (on disk: " + why + ")", ""
	}
	return "", ""
}
