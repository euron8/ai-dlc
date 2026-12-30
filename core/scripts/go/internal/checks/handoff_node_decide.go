package checks

import (
	"strings"
	"unicode/utf8"

	regexp "ai-dlc/internal/base/lazyre"
)

// handoffNode is a test a cell names: a Python file and the classes and functions in it, outermost first.
type handoffNode struct {
	Text, Path string
	Names      []string
}

var handoffNodeRE = regexp.MustCompile(`[A-Za-z0-9_./-]+\.py(::[A-Za-z_][A-Za-z0-9_]*)+`)

func handoffNodes(cell string) []handoffNode {
	var out []handoffNode
	for _, t := range handoffNodeRE.FindAllString(cell, -1) {
		parts := strings.Split(t, "::")
		out = append(out, handoffNode{t, parts[0], parts[1:]})
	}
	return out
}

// handoffNodeLost is the first name the file defines no class or function by; "" when it defines them all. A line
// whose next byte after the opening parenthesis or the colon is not UTF-8 defines nothing.
func handoffNodeLost(src string, names []string) string {
	lines := strings.Split(src, "\n")
	for _, n := range names {
		re := regexp.MustCompile(`^` + handoffS + `*((async` + handoffS + `+)?def|class)` + handoffS + `+` + n + handoffS + `*[(:]`)
		found := false
		for _, l := range lines {
			if at := re.FindStringIndex(l); at != nil {
				next, size := utf8.DecodeRuneInString(l[at[1]:])
				if found = next != utf8.RuneError || size != 1; found {
					break
				}
			}
		}
		if !found {
			return n
		}
	}
	return ""
}
