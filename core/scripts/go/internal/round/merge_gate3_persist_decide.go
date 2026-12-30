package round

import (
	"strings"

	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/record"
)

// mergeGate3Pid is the holder a lock's pid file names, "?" when it names none.
func mergeGate3Pid(data []byte) string {
	if pid, _, _ := strings.Cut(string(data), "\n"); mergeFreezeDigits(pid) {
		return pid
	}
	return "?"
}

// mergeGate3Said is what a called verb wrote, its output before its errors, with no newline at the end.
func mergeGate3Said(out, errOut []byte) string {
	a, b := string(out), string(errOut)
	if a != "" && b != "" && !strings.HasSuffix(a, "\n") {
		a += "\n"
	}
	return strings.TrimRight(a+b, "\n")
}

// mergeGate3Change is one path of a status listing. Dir: it is a directory, links followed. Link: it is a link.
type mergeGate3Change struct {
	Path      string
	Dir, Link bool
}

// mergeGate3Status reads `git status --porcelain=v1 -z --no-renames`.
func mergeGate3Status(out []byte) (paths []string) {
	entries := strings.Split(string(out), "\x00")
	for _, e := range entries[:len(entries)-1] {
		paths = append(paths, e[min(3, len(e)):])
	}
	return paths
}

func mergeGate3InReviews(sprint, path string) bool {
	return strings.HasPrefix(path, mergePathReviews+"s"+sprint+"/")
}

// mergeGate3Set sorts the changes of a frozen worktree: the review records to commit, and what is no record and
// refuses the commit. Drafts and a merge's temporary files are in neither.
func mergeGate3Set(sprint string, changes []mergeGate3Change) (records, bad []string) {
	for _, c := range changes {
		name := mergeFreezeName(c.Path)
		switch {
		case !mergeGate3InReviews(sprint, c.Path), name == "", c.Dir:
			bad = append(bad, c.Path)
		case strings.HasSuffix(name, ".draft"), strings.Contains(name, ".merge-tmp."):
		case mergeFreezeCollectable(name), c.Link:
			bad = append(bad, c.Path)
		default:
			records = append(records, c.Path)
		}
	}
	return records, bad
}

// mergeGate3CodeReview is the code review a gate-1 plan's pass writes. skipped: the plan passed the gate with
// no review. "" with skipped false: no plan names one.
func mergeGate3CodeReview(sprint string, g mergeFreezeGate1) (rel string, skipped bool) {
	switch g.Get(record.MergePlanGate) {
	case "skip":
		return "", true
	case "1":
		return mergeFreezeRecordRel(sprint, g.Plan.Index, "code-review", g.Plan.Pass), false
	}
	return "", false
}

// mergeGate3Live says whether the gate in flight is this story's: one of its gate-3 plans carries the nonce.
func mergeGate3Live(nonce, planNonce string) bool { return nonce != "" && planNonce == nonce }

// mergeGate3FirstLine is the first line of what the failed commands wrote.
func mergeGate3FirstLine(texts ...[]byte) string {
	all := ""
	for _, t := range texts {
		all += string(t)
	}
	line, _, _ := strings.Cut(all, "\n")
	return line
}

var mergeGate3HeldText = regexp.MustCompile(`(?s)^lock "?/.*: (held by pid [0-9]+ after waiting [0-9a-zµ.]+|this process already holds it)$`)

// mergeGate3Held says whether the text of a lock error is one of the two that say the lock is held: by a process
// named by its pid, or by this one. It is read by how it ends: the directory it names is the lock's own with every
// link followed, and need not be spelled as the caller spelled it.
func mergeGate3Held(text string) bool { return mergeGate3HeldText.MatchString(text) }
