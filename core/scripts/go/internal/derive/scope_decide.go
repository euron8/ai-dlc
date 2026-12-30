package derive

import (
	"strconv"
	"strings"

	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/record"
)

// The scope of a path under the state directory: whether a derivation in it is still enforced. One
// classifier, for the owed reader, for the sweep and for every caller that asks.

// The four scopes.
const (
	ScopeHistory = "HISTORY" // a file a program writes as history, or under an archive directory: never enforced
	ScopeCurrent = "CURRENT" // of the sprint in flight, or of the live gate
	ScopePast    = "PAST"    // of a sprint that has finished
	ScopeLiving  = "LIVING"  // a document with no sprint slot, edited in place
)

// out is the state directory's name, and the prefix every path under it carries.
const out = record.OutputName

var (
	slotRE          = regexp.MustCompile(`^s[0-9]+$`)
	reconcileLogRE  = regexp.MustCompile(`^[0-9]{8}T[0-9]{4,6}Z$`)
	readinessRE     = regexp.MustCompile(`^implementation-readiness-report-[0-9]{4}-[0-9]{2}-[0-9]{2}\.md$`)
	gateStampRE     = regexp.MustCompile(`^[0-9]{8}T[0-9]{6}Z$`)
	historyNames    = []string{"prd-history.md", "product-brief-history.md", "carry-over-backlog-archive.md", "architecture-history.md", "push-candidate-ledger.archive.md", "operator-answers-history.md", "operator-requests-history.md", "pipeline-snapshot-history.md"}
	verdictSuffix   = ".verdict.json"
	gateDirName     = "gate-adjudication"
	updateDirName   = "ai-dlc-update"
	artifactDirName = "implementation-artifacts"
)

func dirPart(p string) string {
	if i := strings.LastIndexByte(p, '/'); i >= 0 {
		return p[:i]
	}
	return p
}

// isHistory says whether a root-relative path is one an ai-dlc program writes as history. Exact names
// only: no substring and no suffix matching, which would catch live documents. It is asked first, so a
// history file inside the current sprint's slot is still history.
func isHistory(p string) bool {
	pre := out + "/"
	ia := pre + artifactDirName + "/"
	// the rotated gate-adjudication directories
	if strings.HasPrefix(p, ia+"pre-series/"+gateDirName+"/") {
		return true
	}
	if rest, ok := strings.CutPrefix(p, ia); ok {
		if seg, after, ok := strings.Cut(rest, "/"); ok && slotRE.MatchString(seg) && strings.HasPrefix(after, gateDirName+"/") {
			return true
		}
	}
	under := strings.HasPrefix(p, pre)
	// a WHOLE directory component named archive
	if under && strings.Contains("/"+dirPart(p)+"/", "/archive/") {
		return true
	}
	b := baseName(p)
	if inList(historyNames, b) {
		return true
	}
	if p == pre+"pipeline-history/pipeline-snapshot-archive.md" {
		return true
	}
	if strings.HasPrefix(p, pre+updateDirName+"/reconcile-log-") && strings.HasSuffix(p, ".md") &&
		reconcileLogRE.MatchString(strings.TrimSuffix(strings.TrimPrefix(b, "reconcile-log-"), ".md")) {
		return true
	}
	if rest, ok := strings.CutPrefix(p, pre+"planning-artifacts/"); ok && readinessRE.MatchString(rest) {
		return true
	}
	return false
}

// slotOf is the sprint of a root-relative path: the number of the FIRST whole s<digits> directory component
// under the state directory. The file's own name is never a slot, and s319x/ is none.
func slotOf(p string) (string, bool) {
	pre := out + "/"
	d, ok := strings.CutPrefix(dirPart(p), pre)
	if !ok || !strings.HasPrefix(p, pre) {
		return "", false
	}
	for _, seg := range strings.Split(d, "/") {
		if slotRE.MatchString(seg) {
			return seg[1:], true
		}
	}
	return "", false
}

// LiveGateHas says whether a file name in the live gate directory belongs to the live gate: the stem
// itself, or the stem and a dot and anything.
func LiveGateHas(stem, name string) bool {
	return stem != "" && (name == stem || strings.HasPrefix(name, stem+"."))
}

// classify is the scope of a root-relative path, given the live gate's stem and the current sprint. In
// order: history beats everything; a file of the live gate directory with no slot is current when it is
// the live gate's and history otherwise; a slot is current when it is the sprint in flight and past
// otherwise; anything else is living.
func classify(p, liveStem string, current int) string {
	if isHistory(p) {
		return ScopeHistory
	}
	n, slotted := slotOf(p)
	if strings.HasPrefix(p, out+"/"+gateDirName+"/") && !slotted {
		if LiveGateHas(liveStem, baseName(p)) {
			return ScopeCurrent
		}
		return ScopeHistory
	}
	if slotted {
		if v, err := strconv.Atoi(n); err == nil && v == current {
			return ScopeCurrent
		}
		return ScopePast
	}
	return ScopeLiving
}

// gateStem is the stem and the stamp of a verdict file's name; ok is false for a name that is no verdict
// of a gate pass.
func gateStem(name string) (stem, stamp string, ok bool) {
	stem, ok = strings.CutSuffix(name, verdictSuffix)
	if !ok {
		return "", "", false
	}
	stamp = stem[strings.LastIndexByte(stem, '-')+1:]
	if !gateStampRE.MatchString(stamp) {
		return "", "", false
	}
	return stem, stamp, true
}

// pickLiveGate picks the live gate among the verdict file names of the live gate directory, given in name
// order: the one with the greatest stamp, ordered by the stamp and never by a file's time; of two equal
// stamps the first. stems is every name that conforms.
func pickLiveGate(names []string) (live string, stems []string) {
	top := ""
	for _, n := range names {
		stem, stamp, ok := gateStem(n)
		if !ok {
			continue
		}
		stems = append(stems, stem)
		if stamp > top {
			top, live = stamp, stem
		}
	}
	return live, stems
}
