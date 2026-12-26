package round

import (
	"errors"
	"fmt"
	"strings"

	"ai-dlc/internal/shard"
)

// Where a review or a shard directory lies says which sprint's record it belongs to. A link that makes the path
// read as another sprint's is refused by comparing the path as it was given with the physical one.

// mergePathRefusal is a refusal of the lead's to mend: the reason, and the exit code it is answered with.
type mergePathRefusal struct {
	text string
	exit int
}

func (r *mergePathRefusal) Error() string { return r.text }

func mergePathRefuse(exit int, format string, a ...any) error {
	return &mergePathRefusal{text: fmt.Sprintf(format, a...), exit: exit}
}

// mergePathExit is the exit code an error is answered with: a refusal's own, else 2.
func mergePathExit(err error) int {
	var r *mergePathRefusal
	if errors.As(err, &r) {
		return r.exit
	}
	return 2
}

// mergePathReviews is where the sprints' review directories lie below a worktree's top.
const mergePathReviews = "docs/" + "reviews/"

// mergePathSpelled is a directory's path as the caller spelled it, from the root. Nothing inside it is changed:
// only a leading "./" before a relative path and the trailing slashes go.
func mergePathSpelled(cwd, p string) string {
	if !strings.HasPrefix(p, "/") {
		p = strings.TrimPrefix(p, "./")
		if p == "" || p == "." {
			return cwd
		}
		p = cwd + "/" + p
	}
	return strings.TrimRight(p, "/")
}

// mergePathUp takes the last n names off a spelled path, as text.
func mergePathUp(p string, n int) string {
	for ; n > 0; n-- {
		p = p[:strings.LastIndex(p, "/")+1]
		p = strings.TrimRight(p, "/")
	}
	return p
}

// mergePathDirname is the directory a file's path names, as the caller spelled it; "." for a bare name.
func mergePathDirname(p string) string {
	p = strings.TrimRight(p, "/")
	i := strings.LastIndex(p, "/")
	if i < 0 {
		return "."
	}
	if d := strings.TrimRight(p[:i], "/"); d != "" {
		return d
	}
	return "/"
}

// mergePathBase is the last name of a path.
func mergePathBase(p string) string {
	p = strings.TrimRight(p, "/")
	return p[strings.LastIndex(p, "/")+1:]
}

// mergePathReviewSprint is the sprint a review directory is the slot of: its last name is "s" and digits, and
// nothing else.
func mergePathReviewSprint(dir string) (sprint string, ok bool) {
	dir = strings.TrimSuffix(dir, "/")
	n, ok := strings.CutPrefix(dir[strings.LastIndex(dir, "/")+1:], "s")
	if !ok || n == "" || strings.Trim(n, "0123456789") != "" {
		return "", false
	}
	return n, true
}

// mergePathSame says whether a directory's spelled path ends in its physical path below the worktree's top. Only
// that part is compared, so a worktree reached through a link above its top is one place.
func mergePathSame(spelled, rel string) bool { return strings.HasSuffix(spelled, "/"+rel) }

// mergePathShardSprint is the sprint of a shard directory from its path below the worktree's top, which must be
// <reviews>/s<N>/shards/<one name>.
func mergePathShardSprint(rel string) (sprint string, ok bool) {
	below, ok := strings.CutPrefix(rel, mergePathReviews)
	if !ok {
		return "", false
	}
	slot, _, _ := strings.Cut(below, "/")
	name, ok := strings.CutPrefix(below, slot+"/shards/")
	if !ok || name == "" || strings.Contains(name, "/") {
		return "", false
	}
	return mergePathReviewSprint(slot)
}

func mergePathOr(s, none string) string {
	if s == "" {
		return none
	}
	return s
}

func mergePathCheckoutText(what, path, theirs, cwd, ours string) string {
	return fmt.Sprintf("%s %s keeps its git common dir at %s, and this run's working directory %s keeps it at %s, so the lead record cannot be read: run it again from the lead checkout (the repository the dev worktrees were added from); no re-dispatch is needed",
		what, path, mergePathOr(theirs, "<none>"), cwd, mergePathOr(ours, "<none>"))
}

func mergePathLinkText(what, given string) string {
	return what + " " + given + " is not spelled as the directory lies below its worktree top: a symlink on the way, a doubled slash or a closing '/.' makes the path read differently, so the record name it derives may not be the one the lead assigned. Re-run from the lead checkout with the shard directory's plain path; no re-dispatch is needed"
}

func mergePathNoTopText(what, given string) string {
	return what + " " + given + " is not enterable or git names no worktree top there, so it names no lead record: re-run from the lead checkout with the shard directory in place (no symlink); no re-dispatch is needed"
}

func mergePathNoSlotText(what, given, rel string) string {
	return fmt.Sprintf("%s %s sits at %s below its worktree top, not at %ss<N>/shards/<dir>, so it names no story record s<N>-<idx>: partition into the path implementation.md names (Gate-2 dispatch: %s, then %s) and run from the lead checkout",
		what, given, rel, mergePathReviews, mergeCommand(shard.PartDiffMapVerb), mergeCommand(MergeRecordPartitionVerb))
}

// mergePathTwoSprints is the refusal of a review path whose two spellings name different sprints, "" when they
// name one, or neither names any.
func mergePathTwoSprints(logical, physical string) string {
	l, _ := mergePathReviewSprint(logical)
	p, _ := mergePathReviewSprint(physical)
	if l == p {
		return ""
	}
	return fmt.Sprintf("STORY-BIND: the review path names two sprints: the logical directory %s reads sprint %s and the physical directory %s reads sprint %s; write the review at the path qa.md names, with no symlink choosing its sprint",
		logical, mergePathOr(l, "<none>"), physical, mergePathOr(p, "<none>"))
}
