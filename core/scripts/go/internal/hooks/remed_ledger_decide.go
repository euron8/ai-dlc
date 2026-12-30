package hooks

import (
	"strings"

	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/record"
)

const remedVerdictSuffix = record.AdjudVerdictSuffix

var (
	remedVerdictStemRE = regexp.MustCompile(`(?s)^.*-[0-9]{8}T[0-9]{6}Z$`)
	remedSpecRE        = regexp.MustCompile(`(?s)^specs/s[0-9].*/.*$`)
	remedPartRE        = regexp.MustCompile(`(?s)^gate-adjudication/.*\.part-.*\.jsonl$`)
	remedShardRE       = regexp.MustCompile(`(?s)/planning-artifacts/s.*/shards/`)
	remedRepairRE      = regexp.MustCompile(`(?s)/planning-artifacts/.*-repair`)
)

// remedIsEdit says whether a tool is one of the three that edit a file.
func remedIsEdit(tool string) bool { return tool == "Edit" || tool == "Write" || tool == "MultiEdit" }

// remedVerdictStemOf is the pass a written path is the verdict file of; "" for any other path, a name that ends in
// no pass time included.
func remedVerdictStemOf(p string) string {
	stem, ok := strings.CutSuffix(p, remedVerdictSuffix)
	if !ok || !remedUnder(stem, remedState+remedGateDir) {
		return ""
	}
	stem = stem[strings.LastIndexByte(stem, '/')+1:]
	if !remedVerdictStemRE.MatchString(stem) {
		return ""
	}
	return stem
}

// remedSubject is a written file as the write ledger names it: Path from the state directory's name on, and Root
// the tree that holds that directory, as the payload spells it.
type remedSubject struct{ Path, Root string }

// remedArtifactKind says whether a path below the state directory is recorded: a planning artifact or a sprint's
// spec, and, for a teammate, a part of a gate's adjudication.
func remedArtifactKind(rel string, parts bool) bool {
	return strings.HasPrefix(rel, remedPlanning) || remedSpecRE.MatchString(rel) || parts && remedPartRE.MatchString(rel)
}

// remedSubjectOf reads a payload's path. The project's own state directory comes first, so a directory further
// down that has its name does not move the cut.
func remedSubjectOf(p, root string, parts bool) (remedSubject, bool) {
	root = strings.TrimSuffix(root, "/")
	if rel, ok := strings.CutPrefix(p, root+"/"+remedState); ok && remedArtifactKind(rel, parts) {
		return remedSubject{Path: remedState + rel, Root: root}, true
	}
	if at := strings.Index(p, "/"+remedState); at >= 0 {
		// Any place the name stands may make the path one that is recorded; the cut is at the first.
		for i := at; i >= 0; {
			if remedArtifactKind(p[i+1+len(remedState):], parts) {
				return remedSubject{Path: p[at+1:], Root: p[:at]}, true
			}
			next := strings.Index(p[i+1:], "/"+remedState)
			if next < 0 {
				break
			}
			i += 1 + next
		}
	}
	if rel, ok := strings.CutPrefix(p, remedState); ok && remedArtifactKind(rel, parts) {
		return remedSubject{Path: p, Root: root}, true
	}
	return remedSubject{}, false
}

// remedLeadRecorded says whether a lead's own write is recorded: not a shard, a repair record or the ledger.
func remedLeadRecorded(p string) bool {
	return !remedShardRE.MatchString(p) && !remedRepairRE.MatchString(p) &&
		!strings.HasSuffix(p, "/"+remedPlanning+".artifact-writes.jsonl")
}

// remedDocumentPath is how the ledger names a document a split was cut from: from the state directory's name on
// inside it, else from the project's root; ok is false outside the project. All three are paths with no link.
func remedDocumentPath(doc, state, root string) (string, bool) {
	if rel, ok := strings.CutPrefix(doc, state+"/"); ok && state != "" {
		return remedState + rel, true
	}
	if rel, ok := strings.CutPrefix(doc, strings.TrimSuffix(root, "/")+"/"); ok && root != "" {
		return rel, true
	}
	return "", false
}

// remedClean is a payload's text field as every test takes it: no NUL, no line end after it.
func remedClean(s string) string {
	return strings.TrimRight(strings.ReplaceAll(s, "\x00", ""), "\n")
}
