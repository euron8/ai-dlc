package update

import (
	"fmt"
	"slices"
	"strings"

	"ai-dlc/internal/base"
)

// pullLeftoverMost is how many leftovers one run names. The rest come when those are settled.
const pullLeftoverMost = 20

// pullGoneFile is a core file that a release took out of core, and a place where a project can still have it.
type pullGoneFile struct{ Core, At string }

// test says that a detector lists it with its way on: it is of a test that no file in ships is of any more.
func (f pullGoneFile) test(ships map[string]bool) bool {
	rest, under := strings.CutPrefix(f.Core, classifyTestsCore)
	name, _, below := strings.Cut(rest, "/")
	if !under || !below || f.At == applyOldPlace(f.Core) {
		return false
	}
	dir := strings.TrimSuffix(f.At, rest) + name + "/"
	for at := range ships {
		if strings.HasPrefix(at, dir) {
			return false
		}
	}
	return true
}

// pullDroppedPlaces reads git's list of the deleted paths, each ended by a NUL, and gives every place of each that ships does not name: the
// one of today, and those of older layouts. The Go tree is left out: an update puts it in place whole.
func pullDroppedPlaces(list string, ships map[string]bool) (out []pullGoneFile) {
	seen := map[string]bool{}
	for _, core := range strings.Split(list, "\x00") {
		core = strings.TrimLeft(core, "\n")
		at, placed := base.MapToInstalled(core)
		if !placed || !strings.HasPrefix(core, "core/") || ships[at] || strings.HasPrefix(at, applyGoTreeRel+"/") {
			continue
		}
		for _, place := range []string{at, pullFlatName(at), applyOldPlace(core)} {
			if place != "" && !ships[place] && !seen[place] {
				seen[place] = true
				out = append(out, pullGoneFile{core, place})
			}
		}
	}
	slices.SortFunc(out, func(a, b pullGoneFile) int { return strings.Compare(a.At, b.At) })
	return out
}

// pullKeepDigests is every digest under which a keep of the file may be on record: that of each question about it that an engine asks or
// asked, and that of the decision an update writes, for each release up to the stamp's. at is the file's committed blob, core that of a file
// of the project's at core's own path, "-" for none.
func pullKeepDigests(f pullGoneFile, releases []string, at, core string) map[string]bool {
	out := map[string]bool{}
	for _, release := range releases {
		// No commit held the file when it was kept, and one does now.
		out[keyRowDigest(applyDropFamily+"\t"+strings.TrimPrefix(f.Core, "core/"), release, "-")] = true
		out[keyRowDigest(applyDropFamily+"\t"+f.At, release, "-")] = true
		for _, row := range [][2]string{
			{applyDropFamily + "\t" + strings.TrimPrefix(f.Core, "core/"), at},
			{applyDropFamily + "\t" + f.At, at},
			{ClassifyUpstreamDeletedMine + " " + f.Core, core},
			{ClassifyOrphanedMine + " " + f.Core, core},
		} {
			out[keyRowDigest(row[0], release, row[1])] = true
		}
	}
	return out
}

// pullLeftoverLine: named is the settings file that names the leftover, "" for none. A command that is gone fails wherever it is still used.
func pullLeftoverLine(f pullGoneFile, unsaved bool, named, digest string) string {
	away := applyAway(f.At, unsaved)
	if named != "" {
		away = named + " still names it, and what is named there and gone fails: take what names it out of that file, then run this again, which says how it goes"
	}
	return fmt.Sprintf("core shipped %s and no longer does, and the project still has it. %s; or, to keep it, record an answer that opens with `%s` to the question %s",
		base.ShownName(f.At), away, applyPullKeep, digest)
}

func pullLeftoverTests(f pullGoneFile, stamped string) string {
	return fmt.Sprintf("core tests that core no longer ships still stand in the project, %s among them: %s lists each with its way on",
		base.ShownName(f.At), applyRun(ClassifyVerb, "--only", "retired-tests", "--base", stamped, "--theirs", stamped))
}
