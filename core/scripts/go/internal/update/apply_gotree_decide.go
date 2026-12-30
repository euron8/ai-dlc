package update

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"ai-dlc/internal/base"
)

const (
	applyGoTreeCore = "core/scripts/go/"
	applyGoTreeRel  = "scripts/ai-dlc/go"
	applyGoNew      = applyGoTreeRel + ".incoming"
	applyGoOld      = applyGoTreeRel + ".outgoing"
)

// ApplyGoSiblings is the project-relative names of the two directories that a killed exchange of the Go tree
// can leave beside it. They are the engine's own, never the project's files.
func ApplyGoSiblings() []string { return []string{applyGoNew, applyGoOld} }

// applyGoRelease is one release the project's Go tree may equal: how a row names it, and its files.
type applyGoRelease struct {
	name string
	want map[string]incomingFile
	put  string // the command that puts its files in place
}

// applyGoState is what stands at one of the three places.
type applyGoState int

const (
	applyGoAbsent  applyGoState = iota
	applyGoWhole                // it equals one release, file for file
	applyGoCut                  // some files of one release and nothing else: a removal or a write that was stopped
	applyGoChanged              // it holds a file no single release explains
)

// applyGoFound is what was read at one place. Release, names and why are about the release it equals, or else
// the nearest one, the first of two that are equally near.
type applyGoFound struct {
	state   applyGoState
	release string
	names   []string
	why     map[string]string
	put     string // of that release
}

// applyGoJudge compares one place with each release. A release without a Go tree is no whole tree: nothing equals
// it here, and applyGoNone says whether having no tree is right.
func applyGoJudge(have map[string]incomingFile, present bool, releases []applyGoRelease) applyGoFound {
	if !present {
		return applyGoFound{}
	}
	found := applyGoFound{state: applyGoChanged}
	for _, r := range releases {
		names, why := incomingDiff(have, r.want)
		if len(names) == 0 && len(r.want) > 0 {
			return applyGoFound{state: applyGoWhole, release: r.name}
		}
		if found.release == "" || len(names) < len(found.names) {
			found.release, found.names, found.why, found.put = r.name, names, why, r.put
		}
		if len(r.want) > 0 && applyGoOnlyLacks(have, r.want) {
			found.state = applyGoCut
		}
	}
	return found
}

// applyGoOnlyLacks says whether every file there is the release's.
func applyGoOnlyLacks(have, want map[string]incomingFile) bool {
	for name, h := range have {
		if w, ok := want[name]; !ok || w != h {
			return false
		}
	}
	return true
}

// applyGoNone says whether a project of one of these releases rightly has no Go tree.
func applyGoNone(releases []applyGoRelease) bool {
	for _, r := range releases {
		if len(r.want) == 0 {
			return true
		}
	}
	return false
}

// applyGoStep is what a repair does.
type applyGoStep int

const (
	applyGoLeave   applyGoStep = iota // no sibling stands
	applyGoClear                      // the live tree is right: take the siblings away
	applyGoRestore                    // put the outgoing tree back, then clear
	applyGoForward                    // put the incoming tree in place, then clear
	applyGoRefuse                     // a person has to look; nothing is touched
)

// applyGoNext is the one answer to each state a stopped exchange can leave. The outgoing tree goes back before the
// incoming one goes in: the stamp still names it, and the run that follows makes the exchange again. An outgoing
// directory that holds a file no release explains may hold a person's work, so it is never taken away. none is
// applyGoNone's answer.
func applyGoNext(live, out, in applyGoState, none bool) applyGoStep {
	switch {
	case out == applyGoAbsent && in == applyGoAbsent:
		return applyGoLeave
	case out == applyGoChanged:
		return applyGoRefuse
	case live == applyGoWhole:
		return applyGoClear
	case live != applyGoAbsent:
		return applyGoRefuse
	case out == applyGoWhole:
		return applyGoRestore
	case out == applyGoAbsent && none:
		return applyGoClear
	case in == applyGoWhole:
		return applyGoForward
	}
	return applyGoRefuse
}

// applyGoPut is the shell line that writes the Go tree of a release of the clone dist over the one at place.
func applyGoPut(dist, ref, place string) string {
	return "git -C " + nextQuote(dist) + " -c core.autocrlf=false archive " + nextQuote(ref) + " core/scripts/go | tar -x -f - --strip-components=3 -C " + nextQuote(place)
}

// applyGoMend says how a tree that differs from a release so becomes it. put is applyGoPut's line.
func applyGoMend(why map[string]string, put, place string) string {
	if modes := applyGoModes(why, place); modes != "" {
		return "Run `" + modes + "`"
	}
	with := ""
	for _, w := range why {
		if w != incomingExtra && put != "" {
			with = ", with `" + put + "`, which writes over every change to its files"
		}
	}
	return "Put each edited or missing file back as that release has it" + with + ", move each file that is not the release's out of " + place
}

// applyGoModes is the line that sets the modes, "" where something else is wrong too or there are too many for a line.
func applyGoModes(why map[string]string, place string) string {
	if len(why) > applyGoMost {
		return ""
	}
	signs := map[string]string{}
	for _, name := range slices.Sorted(maps.Keys(why)) {
		switch why[name] {
		case incomingNoX:
			signs["+x"] += " " + nextQuote(place+"/"+name)
		case incomingIsX:
			signs["-x"] += " " + nextQuote(place+"/"+name)
		default:
			return ""
		}
	}
	var lines []string
	for _, sign := range slices.Sorted(maps.Keys(signs)) {
		lines = append(lines, "chmod "+sign+signs[sign])
	}
	return strings.Join(lines, " && ")
}

// applyGoMost is how many files a row names.
const applyGoMost = 20

// applyGoLines is what is wrong in a place, for a row. A long list is cut, and says so.
func applyGoLines(place string, f applyGoFound) string {
	if len(f.names) == 0 {
		return "it holds no file"
	}
	var lines []string
	for i, n := range f.names {
		if i == applyGoMost {
			lines = append(lines, fmt.Sprintf("and %d more", len(f.names)-applyGoMost))
			break
		}
		lines = append(lines, base.ShownName(place+"/"+n)+" "+f.why[n])
	}
	return strings.Join(lines, "; ")
}

func applyGoRow(detail string) ApplyRow {
	return ApplyRow{Kind: ApplyDecide, Code: ApplyGoTreeConflict, Subject: applyGoTreeRel, Detail: detail}
}

// applyGoOther is the pull in flight when it is not this one. Theirs is "" when there is none. Whole is set when
// the live tree is that pull's release.
type applyGoOther struct {
	base, theirs string
	whole        bool
}

// applyGoConflictRow is the row for a live tree that is none of the accepted releases'.
func applyGoConflictRow(live applyGoFound, other applyGoOther) ApplyRow {
	named := ""
	if other.theirs != "" {
		named = "The marker names another pull, from " + base.ShownName(other.base) + " to " + base.ShownName(other.theirs)
		if other.whole {
			return applyGoRow(named + ", and " + applyGoTreeRel + " is that release's: that pull wrote it and was never finished. " +
				"Run the pull to " + base.ShownName(other.theirs) + " again and finish it, then start this one")
		}
		named += ". "
	}
	if live.state == applyGoAbsent {
		return applyGoRow(named + "There is no " + applyGoTreeRel + ". Put it back with `git stash push -- " + applyGoTreeRel + "`, which keeps what of it was staged in the stash; where git says that no file matches, with `git checkout HEAD -- " + applyGoTreeRel + "`. Then run this again")
	}
	return applyGoRow(named + applyGoTreeRel + " is not, whole, the Go tree of a release this project is stamped with, nor the incoming one. Against " +
		live.release + ": " + applyGoLines(applyGoTreeRel, live) + ". " + applyGoMend(live.why, live.put, applyGoTreeRel) +
		", and run this again")
}

// applyGoRefusalRow is the row for a repair that a person has to make.
func applyGoRefusalRow(live, out applyGoFound, other applyGoOther) ApplyRow {
	switch {
	case out.state == applyGoChanged && live.state == applyGoAbsent:
		return applyGoRow("a run was stopped while it replaced " + applyGoTreeRel + ", and no tree is in place. " + applyGoOld +
			" is the project's own, with changes: " + applyGoLines(applyGoOld, out) + ". Rename " + applyGoOld + " to " + applyGoTreeRel + " and run this again")
	case out.state == applyGoChanged:
		return applyGoRow("a run was stopped after it replaced " + applyGoTreeRel + ", and " + applyGoOld +
			", the tree that was there before, holds changes: " + applyGoLines(applyGoOld, out) + ". Move " + applyGoOld + " out of the project, keep from it what is yours, and run this again")
	case live.state != applyGoAbsent && out.state == applyGoWhole && !other.whole:
		return applyGoRow(applyGoTreeRel + " is not whole: against " + live.release + ", " + applyGoLines(applyGoTreeRel, live) + ". The whole tree from before is in " +
			applyGoOld + ". Move " + applyGoTreeRel + " out of the project, keep from it what is yours, and run this again: it puts that tree back")
	}
	return applyGoConflictRow(live, other)
}
