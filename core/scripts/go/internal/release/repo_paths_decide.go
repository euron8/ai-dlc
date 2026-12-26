package release

import (
	"regexp"
	"strings"

	"ai-dlc/internal/base"
)

const (
	repoGrammarFile = repoSkillDir + "/artifact-path-grammar" + repoMD
	repoLedgerFence = "legacy-artifact-paths"
	repoArchiveDest = "implementation-artifacts/s<N>/<basename>-archive.md"
	repoGoDir       = "core/scripts/go"
	repoStateVar    = "AI_DLC_" + "STATE_DIR"
)

// repoPathUse is an artifact path as prose writes it, with no `/` at its end. Dir: it was written with one.
type repoPathUse struct {
	File string
	Line int
	Path string
	Dir  bool
}

// repoPathUses is every path under a scan root that the texts write. A path runs on over ASCII letters,
// digits and the marks of a placeholder, a pattern or a variable; the full stops of the sentence are cut off.
func repoPathUses(files []repoFile, roots []string) (out []repoPathUse) {
	for _, f := range files {
		for i, l := range repoLines(f.Text) {
			for at := 0; at < len(l); {
				end := repoPathEnd(l, at, roots)
				if end == at {
					at++
					continue
				}
				p := strings.TrimRight(l[at:end], ".")
				out = append(out, repoPathUse{f.Path, i + 1, strings.TrimRight(p, "/"), strings.HasSuffix(p, "/")})
				at = end
			}
		}
	}
	return out
}

// repoPathEnd is where the path that starts at a place in a line ends; the place itself when none starts there.
func repoPathEnd(l string, at int, roots []string) int {
	for _, r := range roots {
		if r = strings.TrimRight(r, "/") + "/"; strings.HasPrefix(l[at:], r) {
			end := at + len(r)
			for end < len(l) && (base.IsAlnumC(l[end]) || strings.IndexByte("_./<>{}*$-", l[end]) >= 0) {
				end++
			}
			return end
		}
	}
	return at
}

// repoPathLedger is the paths the grammar's ledger excuses, each with its line.
func repoPathLedger(grammar string) map[string]int {
	out, in := map[string]int{}, false
	for i, l := range repoLines(grammar) {
		switch {
		case strings.HasPrefix(l, "```"):
			in = l == "```"+repoLedgerFence
		case in && l != "":
			out[l] = i + 1
		}
	}
	return out
}

// repoPathsJudge holds the paths that prose prescribes to the artifact path grammar.
func repoPathsJudge(uses []repoPathUse, grammar string, areas, roots []string) (out []base.Finding) {
	ledger, isArea, used := repoPathLedger(grammar), map[string]bool{}, map[string]bool{}
	for _, a := range areas {
		isArea[a] = true
		if !repoBelow(a, roots) {
			out = append(out, repoFind("I82", repoGrammarFile, 0, "the area %s is under no scan root, so nothing reads it", a))
		}
	}
	for _, u := range uses {
		used[u.Path] = true
		parts := strings.Split(u.Path, "/")
		last := parts[len(parts)-1]
		bad, slot, varSlot := "", -1, false
		for i, c := range parts {
			switch {
			case base.SprintSlotPrescribed(c):
				if slot < 0 {
					slot = i
				}
			case base.SprintSlotVar(c):
				varSlot = true
			case base.SprintTokenPrescribed(c), base.SprintTokenVar(c):
				bad = c
			}
		}
		if slot < 0 && !varSlot && base.CarriesVar(last) {
			bad = last
		}
		excused := ledger[u.Path] > 0
		if bad != "" && !excused {
			out = append(out, repoFind("I82", u.File, u.Line, "%s: %q carries a sprint outside the s<N>/ directory; write <area>/s<N>/<kind>.md", u.Path, bad))
		}
		if base.ConcealsSprint(last) && !base.SprintTokenPrescribed(last) && (slot < 0 || base.ConcealsSprintID(last)) && !excused {
			out = append(out, repoFind("I99", u.File, u.Line, "%s: a placeholder in the file name %q hides a sprint; put the sprint in the directory and name the file by its place in the sprint", u.Path, last))
		}
		if u.Dir && slot < 0 && !isArea[u.Path] && repoBelow(u.Path, areas) {
			out = append(out, repoFind("I82b", u.File, u.Line, "the directory %s/ is under an area and places no sprint; write <area>/s<N>/<dir>/", u.Path))
		}
		if slot >= 0 && !isArea[strings.Join(parts[:slot], "/")] {
			out = append(out, repoFind("I82b", u.File, u.Line, "%s: the sprint directory stands under %q, which is no area of the grammar", u.Path, strings.Join(parts[:slot], "/")))
		}
	}
	for i, l := range repoLines(grammar) {
		if ledger[l] == i+1 && !used[l] {
			out = append(out, repoFind("I82", repoGrammarFile, i+1, "the ledger excuses %s, which no prose prescribes; delete the entry", l))
		}
	}
	return out
}

// repoBelow says whether a path is one of the directories or below one.
func repoBelow(p string, dirs []string) bool {
	for _, d := range dirs {
		if strings.HasPrefix(p+"/", strings.TrimRight(d, "/")+"/") {
			return true
		}
	}
	return false
}

// repoArchiveJudge: the grammar states where a rotation archive goes.
func repoArchiveJudge(grammar string) []base.Finding {
	if strings.Contains(grammar, repoArchiveDest) {
		return nil
	}
	return []base.Finding{repoFind("I102", repoGrammarFile, 0, "the grammar does not state the destination of a rotation archive, %s", repoArchiveDest)}
}

// repoJoined is where Go text joins two strings: what stands on its two sides is one text.
var repoJoined = regexp.MustCompile(`"\s*\+\s*"`)

// repoStateVarJudge: one wait_*.go file of the Go tree reads the state directory's override, by its name written
// whole or joined from strings. Anywhere else its name stands only in a prose line that writes it, each time, as
// an assignment of a placeholder; a name joined from strings is not seen there.
func repoStateVarJudge(files []repoFile) (out []base.Finding) {
	var readers []string
	for _, f := range files {
		name := f.Path[strings.LastIndexByte(f.Path, '/')+1:]
		if repoBelow(f.Path, []string{repoGoDir}) && strings.HasPrefix(name, "wait_") && strings.HasSuffix(name, ".go") {
			if strings.Contains(repoJoined.ReplaceAllString(f.Text, ""), repoStateVar) {
				readers = append(readers, f.Path)
			}
			continue
		}
		if !strings.Contains(f.Text, repoStateVar) {
			continue
		}
		for i, l := range repoLines(f.Text) {
			if strings.HasSuffix(name, repoMD) {
				l = strings.ReplaceAll(l, repoStateVar+"=<", "")
			}
			if strings.Contains(l, repoStateVar) {
				out = append(out, repoFind("I136", f.Path, i+1, "names %s; only the wait beat reads it, and prose writes it as %s=<directory>", repoStateVar, repoStateVar))
			}
		}
	}
	if len(readers) == 0 {
		out = append(out, repoFind("I136", repoGoDir, 0, "no wait_*.go file reads %s", repoStateVar))
	}
	for i, p := range readers {
		if i > 0 {
			out = append(out, repoFind("I136", p, 0, "names %s, which %s already reads", repoStateVar, base.ShownName(readers[0])))
		}
	}
	return out
}
