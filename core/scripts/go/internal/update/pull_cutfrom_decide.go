package update

import "strings"

// pullCutFromPick is the branch that branch was cut from, by HEAD's reflog subjects, newest first. The oldest
// move to branch answers: the one that made it.
func pullCutFromPick(reflog []byte, branch string) (string, bool) {
	const moving = "checkout: moving from "
	to := " to " + branch
	from := ""
	for _, l := range strings.Split(string(reflog), "\n") {
		// The length is judged first: the two ends of a short line may share bytes.
		if len(l) > len(moving)+len(to) && strings.HasPrefix(l, moving) && strings.HasSuffix(l, to) {
			from = l[len(moving) : len(l)-len(to)]
		}
	}
	return from, from != ""
}
