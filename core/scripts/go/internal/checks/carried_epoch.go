package checks

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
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

// carriedGit runs git in dir, blind to a repository the caller's environment names, with git's words untranslated.
func carriedGit(w base.World, dir string, args ...string) base.Out {
	return w.Run(base.Cmd{Dir: dir, Argv: append([]string{"git"}, args...), Env: []string{"LC_ALL=C"},
		Unset: base.GitVars()})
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
		if !carriedRan(out) && !record.NoRepository(w, carriedDir(file), out) {
			return carriedRepo{}, carriedDir(file) + ": git does not say which repository this is" + base.GitSaid(out)
		}
		return carriedRepo{}, ""
	}
	out = carriedGit(w, r.top, "rev-parse", "--is-shallow-repository")
	if !carriedRan(out) {
		return r, r.top + ": git does not say whether this repository is shallow, so the commit that first added this rule cannot be found"
	}
	if carriedFirst(out.Stdout) == "true" {
		return r, r.top + " is a shallow repository; the commit that first added this rule cannot be found in a truncated history (git fetch --unshallow)"
	}
	unborn := false
	first := func(paths []string) (string, string) {
		out := carriedGit(w, r.top, append([]string{"-c", "log.showSignature=false", "log", "--diff-filter=A", "--reverse", "--format=%H", "HEAD", "--"}, paths...)...)
		if !carriedRan(out) {
			if head := carriedGit(w, r.top, "rev-parse", "--verify", "--quiet", "HEAD^{commit}"); head.Err == nil && head.Exit == 1 {
				if _, unread := record.RefUnread(func(args ...string) base.Out { return carriedGit(w, r.top, args...) }, "HEAD"); !unread {
					unborn = true // no commit yet: nothing was added before the rule
					return "", ""
				}
			}
			return "", r.top + ": git does not read the history, so the commit that first added this rule cannot be found" + base.GitSaid(out)
		}
		return carriedFirst(out.Stdout), ""
	}
	old, refused := first(carriedOldPaths)
	if refused != "" || unborn {
		return r, refused
	}
	module, refused := first(carriedGoPaths)
	if refused != "" {
		return r, refused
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
// file no commit adds is new. refused is why git does not say.
func (r carriedRepo) carriedBefore(w base.World, file string) (added string, before bool, refused string) {
	if !r.known || r.loose != "" || len(r.epochs) == 0 || !strings.HasPrefix(file, r.top+"/") {
		return "", false, ""
	}
	unsaid := func(out base.Out) string {
		return r.top + ": git does not say whether " + file + " is from before this rule" + base.GitSaid(out)
	}
	out := carriedGit(w, r.top, "-c", "log.showSignature=false", "log", "--diff-filter=A", "--format=%H", "-1", "HEAD", "--", file)
	if !carriedRan(out) {
		return "", false, unsaid(out)
	}
	if added = carriedFirst(out.Stdout); added == "" {
		return "", false, ""
	}
	for _, e := range r.epochs {
		if out := carriedGit(w, r.top, "merge-base", "--is-ancestor", e, added); carriedRan(out) {
			return added, false, ""
		} else if out.Err != nil || out.Exit != 1 {
			return "", false, unsaid(out)
		}
	}
	return added, true, ""
}

// carriedPending is why a review predates the rule; "" when the rule binds it. refused is why git does not say.
func (r carriedRepo) carriedPending(w base.World, file string) (why, refused string) {
	if !r.known || r.loose != "" {
		return "", ""
	}
	if len(r.epochs) == 0 {
		return "no commit on the history of HEAD in " + r.top + " adds it", ""
	}
	added, before, refused := r.carriedBefore(w, file)
	if !before {
		return "", refused
	}
	if len(r.epochs) == 2 {
		return fmt.Sprintf("the review was added at %.12s, which descends from neither %.12s nor %.12s (the commits that first added the rule)", added, r.epochs[0], r.epochs[1]), ""
	}
	return fmt.Sprintf("the review was added at %.12s, which does not descend from %.12s (the first commit that added the rule)", added, r.epochs[0]), ""
}

// carriedLegacy says which role file a gate-2 pass ran against, when that file asks for no carried: lines; "" when
// the pass is checked. The role file is read at the pass's reviewed sha, and in the checkout when it cannot be
// found there. A role file that is there and cannot be read lets nothing go unchecked, and so does none at all. A
// sha below a fence that nothing closes may be the pass's own, so where the role file at one asks for the lines the
// pass is checked. refused is why git does not say what is at a sha.
func (r carriedRepo) carriedLegacy(w base.World, review []byte) (legacy, refused string) {
	if r.top == "" {
		return "", ""
	}
	sha, why := carriedSha(review)
	if why == "" {
		var asks bool
		if legacy, asks, why, refused = r.carriedRoleAt(w, sha); refused != "" || asks {
			return "", refused
		}
	}
	if why != "" {
		legacy = r.carriedRoleHere(w, why)
	}
	if legacy == "" {
		return "", ""
	}
	for _, sha := range carriedShasBelow(review) {
		if _, asks, _, no := r.carriedRoleAt(w, sha); no != "" || asks {
			return "", no
		}
	}
	return legacy, ""
}

// carriedRoleAt reads the role file at a commit: asks when it asks for carried: lines or cannot be read, else its
// place. why says that the sha leads to none.
func (r carriedRepo) carriedRoleAt(w base.World, sha string) (at string, asks bool, why, refused string) {
	out := carriedGit(w, r.top, "rev-parse", "-q", "--verify", sha+"^{commit}")
	if out.Err != nil || out.Exit > 1 || out.Exit == 1 && record.ObjectUnread(out) {
		return "", false, "", r.top + ": git does not say whether " + carriedShaField + " " + sha + " names a commit" + base.GitSaid(out)
	}
	if out.Exit != 0 {
		return "", false, "its " + carriedShaField + " " + sha + " names no commit in " + r.top, ""
	}
	for _, p := range carriedRolePaths {
		held := carriedGit(w, r.top, "ls-tree", "--full-tree", sha, "--", p)
		if !carriedRan(held) {
			return "", false, "", r.top + ": git does not say whether " + p + " is tracked at " + sha
		}
		if len(held.Stdout) == 0 {
			continue
		}
		role := carriedGit(w, r.top, "cat-file", "blob", sha+":"+p)
		if !carriedRan(role) || carriedHasDuty(role.Stdout) {
			return "", true, "", ""
		}
		return p + " at " + sha, false, "", ""
	}
	return "", false, "qa.md is tracked at " + sha + " in neither layout", ""
}

// carriedRoleHere is the place of the checkout's role file when it asks for no carried: lines; "" otherwise.
func (r carriedRepo) carriedRoleHere(w base.World, why string) string {
	for _, p := range carriedRolePaths {
		at := r.top + "/" + p
		st, err := w.FS.Stat(at)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil || !st.IsRegular {
			return ""
		}
		role, err := w.FS.ReadFile(at)
		if err != nil || carriedHasDuty(role) {
			return ""
		}
		return at + " (on disk: " + why + ")"
	}
	return ""
}
