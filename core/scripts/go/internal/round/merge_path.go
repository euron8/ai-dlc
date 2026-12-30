package round

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// mergePhysical is a path with no link in it and every name as it was asked for, in the path given and in the
// text of each link it passed. The merges judge a path by its names: a path asked for by other names is not
// taken as the one a record holds.
func mergePhysical(w base.World, given string) (string, error) {
	_, asked, err := base.PhysicalPathAsked(w.FS, w.Cwd, given)
	return asked, err
}

// mergePathBoth is a path as its directories hold its names and as they were asked for. A caller that refuses a path
// for being the one it holds compares both, and refuses when either is equal.
func mergePathBoth(w base.World, given string) (at [2]string, err error) {
	at[0], at[1], err = base.PhysicalPathAsked(w.FS, w.Cwd, given)
	return at, err
}

// mergePathLeadsTo says whether two paths lead to one place, however each names it. A caller that refuses, or
// asks more, of a path that is the one it holds reads this; one that takes a path as the one it holds compares
// mergePhysical's answers. A path that cannot be resolved counts as leading there.
func mergePathLeadsTo(w base.World, a, b string) bool {
	x, xerr := mergePathBoth(w, a)
	y, yerr := mergePathBoth(w, b)
	if mergePathGone(xerr) || mergePathGone(yerr) {
		return false
	}
	return xerr != nil || yerr != nil || x[0] == y[0] || x[1] == y[1]
}

// mergePathInside says whether a directory is another or lies below it, however each is named. The error: one of
// them could not be resolved for a reason other than that nothing is there.
func mergePathInside(w base.World, dir, outer string) (bool, error) {
	at := [2][2]string{}
	for i, given := range []string{dir, outer} {
		both, err := mergePathBoth(w, given)
		if mergePathGone(err) {
			return false, nil
		}
		if err != nil {
			return false, fmt.Errorf("%s cannot be read: %w", given, err)
		}
		at[i] = both
	}
	for i, in := range at[0] {
		if in == at[1][i] || strings.HasPrefix(in, strings.TrimRight(at[1][i], "/")+"/") {
			return true, nil
		}
	}
	return false, nil
}

// mergePathGone says whether the error of resolving or reading a path means nothing is there: a missing name, a name
// below something that is no directory, or a loop of links. Any other error is of a path that may be there, which
// a caller refuses.
func mergePathGone(err error) bool {
	return base.NothingThere(err) || err != nil && strings.HasSuffix(err.Error(), mergePathLoopText)
}

// mergePathLoopText is what the system says of a path that runs into a loop of links.
const mergePathLoopText = "too many levels of symbolic links"

// mergePathDir is a directory's physical path. The error says why it cannot be entered, and wraps
// errMergePathNone when no directory is there.
func mergePathDir(w base.World, given string) (string, error) {
	at, err := mergePhysical(w, given)
	is := false
	if err == nil {
		is, err = mergeAdvPlaceIsDir(w, at)
	}
	if err != nil && !mergePathGone(err) {
		return "", err
	}
	if err != nil || !is {
		return "", fmt.Errorf("%s: %w", given, errMergePathNone)
	}
	return at, nil
}

// errMergePathNone: no directory is there.
var errMergePathNone = errors.New("no such directory")

// mergePathExitOf is the exit of a refusal for the error of finding a directory: 1 when none is there or git
// names none, 2 when it could not be asked.
func mergePathExitOf(err error) int {
	if err == nil || errors.Is(err, errMergePathNone) || errors.Is(err, errMergePathNoGit) {
		return 1
	}
	return 2
}

// errMergePathNoGit: git was asked and names no such directory there.
var errMergePathNoGit = errors.New("git names none there")

// mergePathAsk asks git, in a physical directory, for one directory, and gives its physical path. The error is
// errMergePathNoGit when git ran and named none that can be entered.
func mergePathAsk(w base.World, at, question string) (string, error) {
	dir, _, err := mergePathAskSaid(w, at, question)
	return dir, err
}

// mergePathAskSaid is mergePathAsk with what git printed beside it.
func mergePathAskSaid(w base.World, at, question string) (dir, said string, err error) {
	out := mergeGitPlain(w, at, "rev-parse", question)
	if out.Err != nil {
		return "", "", out.Err
	}
	got := strings.TrimRight(string(out.Stdout), "\n")
	if out.Exit != 0 && convEraHasGit(w, at) {
		return "", "", mergeGitFailed(at, out)
	}
	if out.Exit != 0 || got == "" {
		return "", "", errMergePathNoGit
	}
	if !strings.HasPrefix(got, "/") {
		got = at + "/" + got
	}
	dir, err = mergePathDir(w, got)
	if mergePathExitOf(err) == 1 && err != nil {
		return "", "", errMergePathNoGit
	}
	return dir, string(out.Stdout), err
}

// mergeLeadPlace is a directory of a repository, by its physical path, with what git printed there for the directory
// every worktree shares. A verb that has it does not ask git again where a lead record lies. A command of the project ends
// that answer: the one verb that runs one, `merge record run`, says there why it goes on with it.
type mergeLeadPlace struct{ at, said string }

// path is record.MergeLeadPath of that directory. With nothing said, git is asked.
func (p mergeLeadPlace) path(w base.World, name string) (string, error) {
	if p.said == "" {
		return record.MergeLeadPath(w, p.at, name)
	}
	return record.MergeLeadPathFrom(w, p.at, p.said, name)
}

// mergePathCommonDir is the physical path of the directory every worktree of the repository at dir shares.
func mergePathCommonDir(w base.World, dir string) (common string, place mergeLeadPlace, err error) {
	if place.at, err = mergePathDir(w, dir); err != nil {
		return "", place, err
	}
	common, place.said, err = mergePathAskSaid(w, place.at, "--git-common-dir")
	return common, place, err
}

// mergePathTop is the physical path of the top of the worktree dir is in.
func mergePathTop(w base.World, dir string) (string, error) {
	at, err := mergePathDir(w, dir)
	if err != nil {
		return "", err
	}
	return mergePathAsk(w, at, "--show-toplevel")
}

// mergePathLeadCheckout refuses a path whose repository is not the one the caller stands in. The lead record lies
// under the lead checkout's shared git directory, so from anywhere else no record would be found. place is where path's
// records lie.
func mergePathLeadCheckout(w base.World, path, what string) (place mergeLeadPlace, err error) {
	ours, _, oerr := mergePathCommonDir(w, w.Cwd)
	theirs, place, terr := mergePathCommonDir(w, path)
	if ours != "" && ours == theirs {
		return place, nil
	}
	exit := 1
	for _, err := range []error{oerr, terr} {
		exit = max(exit, mergePathExitOf(err))
	}
	return place, mergePathRefuse(exit, "%s", mergePathCheckoutText(what, path, theirs, w.Cwd, ours))
}

// mergePathSlotRel is a directory's path below its worktree's top. same is false when the path as given does not
// read that way. The error: the directory cannot be entered, or git names no top above it.
func mergePathSlotRel(w base.World, given string) (rel string, same bool, err error) {
	at, err := mergePathDir(w, given)
	if err != nil {
		return "", false, err
	}
	top, err := mergePathAsk(w, at, "--show-toplevel")
	if err != nil {
		return "", false, err
	}
	rel, below := strings.CutPrefix(at, top+"/")
	if !below || rel == "" {
		return "", false, errMergePathNoGit
	}
	return rel, mergePathSame(mergePathSpelled(w.Cwd, given), rel), nil
}

// mergePathShardSlot is the sprint a shard directory's records are named by, read off its own place below its
// worktree's top. It refuses a directory reached through a link, and one that is no sprint's shard directory.
func mergePathShardSlot(w base.World, given, what string) (sprint string, err error) {
	rel, same, err := mergePathSlotRel(w, given)
	if err != nil {
		return "", mergePathRefuse(mergePathExitOf(err), "%s", mergePathNoTopText(what, given))
	}
	if !same {
		return "", mergePathRefuse(1, "%s", mergePathLinkText(what, given))
	}
	sprint, ok := mergePathShardSprint(rel)
	if !ok {
		return "", mergePathRefuse(1, "%s", mergePathNoSlotText(what, given, rel))
	}
	return sprint, nil
}

// mergePathOneSprint refuses a review directory whose path as spelled names another sprint than the directory it
// leads to. logical is a spelled path from the root: mergePathSpelled of a review file's directory, or
// mergePathUp of a shard directory's spelled path by two.
func mergePathOneSprint(w base.World, logical string) error {
	physical, err := mergePathDir(w, logical)
	if mergePathExitOf(err) != 1 {
		return mergePathRefuse(2, "the review path %s cannot be read: %v", logical, err)
	}
	if text := mergePathTwoSprints(logical, physical); text != "" {
		return mergePathRefuse(1, "%s", text)
	}
	return nil
}

// mergeLine is a line as a merge prints it: its first word and the owner at its end as they are, the rest through
// base.ShownName, so that a file name holding a line end prints no line of its own.
func mergeLine(line string) string {
	word, rest, ok := strings.Cut(line, ": ")
	if !ok || base.ShownName(word) != word {
		return base.ShownName(line)
	}
	end := len(rest)
	if i := strings.LastIndex(rest, " [owner: "); i >= 0 && base.ShownName(rest[i:]) == rest[i:] {
		end = i
	}
	return word + ": " + base.ShownName(rest[:end]) + rest[end:]
}

// mergeSay prints one line.
func mergeSay(out io.Writer, format string, a ...any) {
	fmt.Fprintln(out, mergeLine(fmt.Sprintf(format, a...)))
}

// mergeNo is base.Refuse for one line.
func mergeNo(w base.World, format string, a ...any) base.Result {
	return base.Refuse(w, "%s", mergeLine(fmt.Sprintf(format, a...)))
}
