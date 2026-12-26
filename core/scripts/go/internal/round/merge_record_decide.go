package round

import (
	"strings"

	"ai-dlc/internal/record"
)

// mergeRecordBreak is the first of the texts that holds a line break.
func mergeRecordBreak(texts ...string) (text string, found bool) {
	for _, s := range texts {
		if record.MergeLeadBreak(s) {
			return s, true
		}
	}
	return "", false
}

// mergeRecordPass says whether what follows "-p" in a name is a pass: digits, at least one.
func mergeRecordPass(s string) bool { return s != "" && strings.Trim(s, "0123456789") == "" }

// mergeRecordShardIndex is the story index a QA shard directory's name carries for a frozen sha:
// <idx>-qa-validation-<first 12 of the sha>[-p<M>]. ok is false for a name of another shape.
func mergeRecordShardIndex(name, sha string) (idx string, ok bool) {
	mark := "-qa-validation-" + sha[:min(12, len(sha))]
	if idx, ok := strings.CutSuffix(name, mark); ok {
		return idx, true
	}
	if i := strings.LastIndex(name, mark+"-p"); i >= 0 && mergeRecordPass(name[i+len(mark+"-p"):]) {
		return name[:i], true
	}
	return "", false
}

// mergeRecordFileIndex is the story index a serial validation file's name carries: <idx>-qa-validation[-p<M>].md.
// It is "" for a name of another shape.
func mergeRecordFileIndex(name string) string {
	stem, ok := strings.CutSuffix(name, ".md")
	if !ok {
		return ""
	}
	if idx, ok := strings.CutSuffix(stem, "-qa-validation"); ok && idx != "" {
		return idx
	}
	const pass = "-qa-validation-p"
	if i := strings.LastIndex(stem, pass); i > 0 && mergeRecordPass(stem[i+len(pass):]) {
		return stem[:i]
	}
	return ""
}

// mergeRecordHex says whether s is lowercase hex and not empty.
func mergeRecordHex(s string) bool { return s != "" && strings.Trim(s, "0123456789abcdef") == "" }
