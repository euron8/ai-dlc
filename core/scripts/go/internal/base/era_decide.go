package base

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

const (
	// EraToken is the whole line that the opening artifact of a unit carries when the unit was opened under
	// the present rules. It is a fixed text, never a version.
	EraToken = "ai-dlc-era: e4-forward-1"
	// EraRestart begins the second line of the .era file of a restarted cycle's first pass; the pass
	// number follows it.
	EraRestart = "ai-dlc-era-restart:"
)

// eraPass reads a pass number: digits only, leading zeros decimal.
func eraPass(pass string) (int, bool) {
	if pass == "" || strings.Trim(pass, "0123456789") != "" {
		return 0, false
	}
	n, err := strconv.Atoi(pass)
	return n, err == nil
}

func eraShardDir(sprintDir, stem string, pass int) string {
	return fmt.Sprintf("%s/shards/%s-p%d", sprintDir, stem, pass)
}

// eraPasses picks, out of the names in the shards directory, the stem's passes at or below pass, highest
// first.
func eraPasses(names []string, stem string, pass int) []int {
	var out []int
	for _, name := range names {
		rest, ok := strings.CutPrefix(name, stem+"-p")
		if !ok {
			continue
		}
		if n, ok := eraPass(rest); ok && n >= 1 && n <= pass && strconv.Itoa(n) == rest {
			out = append(out, n)
		}
	}
	sort.Sort(sort.Reverse(sort.IntSlice(out)))
	return out
}

// eraOpening is the opening pass and the file that says which era it opened in. marked is the highest pass
// that holds a .era file, 0 for none; then the opening pass is 1, read from its shard directory when it has
// one and from its own file when it has not.
func eraOpening(sprintDir, stem string, marked int, firstHasDir bool) (opening int, file string) {
	if marked > 0 {
		return marked, eraShardDir(sprintDir, stem, marked) + "/.era"
	}
	if firstHasDir {
		return 1, eraShardDir(sprintDir, stem, 1) + "/.era"
	}
	return 1, sprintDir + "/" + stem + "-adversarial-p1.md"
}

// eraMarked: the text carries the token as a whole line.
func eraMarked(text string) bool {
	for _, l := range strings.Split(text, "\n") {
		if l == EraToken {
			return true
		}
	}
	return false
}
