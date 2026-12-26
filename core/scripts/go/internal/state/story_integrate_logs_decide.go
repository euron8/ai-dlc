package state

import "sort"

// storyIntegrateLost is the lines of the base's text that the head's text no longer holds, each once, in byte
// order. A blank line is a line.
func storyIntegrateLost(base, head string) []string {
	has := map[string]bool{}
	for _, l := range storyIntegrateLines(head) {
		has[l] = true
	}
	var lost []string
	for _, l := range storyIntegrateLines(base) {
		if !has[l] {
			has[l] = true
			lost = append(lost, l)
		}
	}
	sort.Strings(lost)
	return lost
}
