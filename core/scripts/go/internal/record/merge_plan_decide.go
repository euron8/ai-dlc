package record

import (
	"strconv"
	"strings"

	regexp "ai-dlc/internal/base/lazyre"
)

// MergePlan is one gate-transition plan file, by what its name says.
type MergePlan struct {
	Path  string
	Index string // the story; "" when the name says no gate
	Gate  string
	Pass  int // 0 when the name carries no pass number, or one with a leading zero
}

// The keys of a plan the merges read.
const (
	MergePlanSha       = "sha"
	MergePlanWorktree  = "worktree"
	MergePlanBase      = "base"
	MergePlanStoryFile = "story-file"
	MergePlanGate      = "gate"
	MergePlanNonce     = "nonce"
)

const mergePlanEnd = ".plan"

var mergePlanName = regexp.MustCompile(`(?s)^(.*)-g([^-]+)-p(.*)$`)

// mergePlanOf reads a plan's file name. ok is false for a file that is no plan.
func mergePlanOf(dir, name string) (p MergePlan, ok bool) {
	stem, ok := strings.CutSuffix(name, mergePlanEnd)
	if !ok || strings.HasPrefix(name, ".") {
		return p, false
	}
	p.Path = dir + "/" + name
	m := mergePlanName.FindStringSubmatch(stem)
	if m == nil {
		return p, true
	}
	p.Index, p.Gate = m[1], m[2]
	if mergeDigits(m[3]) && m[3][0] != '0' {
		if n, err := strconv.Atoi(m[3]); err == nil {
			p.Pass = n
		}
	}
	return p, true
}

// MergePlanGet is the value on a plan's first line of that key, "" when it has none. A last line with no newline
// is one still being written, and is not read.
func MergePlanGet(text []byte, key string) string {
	lines := strings.Split(string(text), "\n")
	for _, l := range lines[:len(lines)-1] {
		if v, ok := strings.CutPrefix(l, key+": "); ok {
			return v
		}
	}
	return ""
}

// MergePlanNewest is the plan of that story and gate with the highest pass, compared as a number.
func MergePlanNewest(plans []MergePlan, idx, gate string) (newest MergePlan, ok bool) {
	for _, p := range plans {
		if p.Index == idx && p.Gate == gate && p.Pass > newest.Pass {
			newest, ok = p, true
		}
	}
	return newest, ok
}
