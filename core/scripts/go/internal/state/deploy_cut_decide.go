package state

import (
	"fmt"
	"slices"
	"strings"

	"ai-dlc/internal/base"
)

// The branch of the next sprint: what a route has to do about it, and what of it is there already.

// deployNextBranch is the branch that a route from sprint n cuts.
func deployNextBranch(n string) string { return "ai-dlc/sprint-" + deployNextSprint(n) }

// deployCommit is a commit as a pick keeps it: key is its author date and its message, and comes through a pick that a hand
// finished too.
type deployCommit struct{ sha, key string }

// deployStanding is what the next sprint's branch holds of the commits to be carried.
type deployStanding int

const (
	deployNotRead deployStanding = iota // no branch, or no sprint branch to compare it with
	deployWhole                         // all of them, in their order, and nothing else
	deployPart                          // the first of them, or none: a carry that has not ended
	deployOther                         // anything else: a commit there is not one of them, or stands at another place
)

// deployCompare reads the two lists, oldest first. more is the commits of the branch from the first one on that is not the commit
// to be carried at its place.
func deployCompare(want, got []deployCommit) (s deployStanding, more []string) {
	i := 0
	for i < len(want) && i < len(got) && want[i].key == got[i].key {
		i++
	}
	switch {
	case i < len(got):
		for _, c := range got[i:] {
			more = append(more, c.sha)
		}
		return deployOther, more
	case i < len(want):
		return deployPart, nil
	}
	return deployWhole, nil
}

// deployHolder is a branch that holds the record of a sprint's merge and the head that the record names.
type deployHolder struct {
	name  string
	merge deployMerge
}

// deployBest puts the holders in the order of their rank and narrows them: to the one HEAD is, unless one of a better rank is there,
// and to those of the best rank. A snapshot that names the next sprint's branch no longer tells the sprint's own, so HEAD's is
// taken then, or all are left for what each has to carry.
func deployBest(n, recorded, head string, list []deployHolder) []deployHolder {
	rank := func(h deployHolder) int { return deployRank(n, recorded, h.name) }
	list = slices.Clone(list)
	slices.SortStableFunc(list, func(a, b deployHolder) int { return rank(a) - rank(b) })
	routed := recorded == deployNextBranch(n)
	for _, h := range list {
		if h.name == head && (routed || rank(h) == rank(list[0])) {
			return []deployHolder{h}
		}
	}
	if routed {
		return list
	}
	return slices.DeleteFunc(list, func(h deployHolder) bool { return rank(h) != rank(list[0]) })
}

// deployRank orders the branches that can be the sprint's own: the one the snapshot names, the one named after the sprint, any other.
func deployRank(n, recorded, name string) int {
	switch name {
	case recorded:
		return 0
	case "ai-dlc/sprint-" + n:
		return 1
	}
	return 2
}

// deployReturnName is a free name for a sprint branch that is brought back: its own where the snapshot still says it.
func deployReturnName(n, recorded string, taken []string) string {
	own := "ai-dlc/sprint-" + n
	names := []string{recorded, own, own + "-back"}
	for _, name := range names {
		if name != "" && name != deployTrunk && name != deployNextBranch(n) && !slices.Contains(taken, name) {
			return name
		}
	}
	for i := 2; ; i++ {
		if name := fmt.Sprintf("%s-back-%d", own, i); !slices.Contains(taken, name) {
			return name
		}
	}
}

// deployPlaces are the paths whose tracked changes a route commits before it carries.
func deployPlaces() []string { return []string{retroStateRel(""), "docs/escalations/"} }

// deploySlots are the directories of a sprint.
func deploySlots(n string) []string {
	return []string{retroStateRel(retroPlanning, "s"+n, ""), retroStateRel(retroImpl, "s"+n, ""), retroStateRel("specs", "s"+n, "")}
}

// deployCopies are the directories a route copies from sprint n to the next one. The lint of the spine is not among them:
// the stories step writes it before each of its readers.
func deployCopies(n string) [][2]string {
	next := deployNextSprint(n)
	return [][2]string{
		{retroStateRel("specs", "s"+n), retroStateRel("specs", "s"+next)},
		{retroStateRel(retroPlanning, "s"+n, "architecture-spine"), retroStateRel(retroPlanning, "s"+next, "architecture-spine")},
	}
}

// deployCopiedFrom is the file a path of the next sprint is a copy of, "" for one that no route copies.
func deployCopiedFrom(n, p string) string {
	for _, c := range deployCopies(n) {
		if rest, ok := strings.CutPrefix(p, c[1]+"/"); ok {
			return c[0] + "/" + rest
		}
	}
	return ""
}

// deployShort is a list of names on one line.
func deployShort(names []string) string {
	const most = 20
	if len(names) > most {
		return retroShownAll(names[:most]) + fmt.Sprintf(" and %d more", len(names)-most)
	}
	return retroShownAll(names)
}

// deployFinish says how a pick that is going on is finished.
const deployFinish = "resolve each file and `git add` it, then run `git cherry-pick --continue`; when git says that the pick is empty, run `git commit --allow-empty --no-edit`, and `git cherry-pick --continue` after it if commits are left"

// deployTreeFile is a file of a copied directory: its path below it, and its bytes.
type deployTreeFile struct {
	rel  string
	data []byte
}

const deployTrunk = "main"

func deployShownBranch(name string) string {
	if name == "" {
		return "a detached HEAD"
	}
	return base.ShownName(name)
}
