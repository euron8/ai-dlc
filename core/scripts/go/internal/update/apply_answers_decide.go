package update

import (
	"errors"
	"slices"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

const (
	applyAnswerHead     = " -- AskUserQuestion"
	applyAnswerQuestion = "- Question"
	applyDigestLen      = 64
)

var errApplyHistory = errors.New("the answers history was not read whole, so whether the operator answered cannot be told")

// applyAnswerFirst is the first line of the answer an entry records, when the entry is whole, is an answer to a
// question, and cites accepts its question line. A first line quoted from another entry is no answer.
func applyAnswerFirst(e record.DecHistEntry, cites func(question string) bool) (first string, ok bool) {
	when, isAnswer := strings.CutSuffix(e.Heading, applyAnswerHead)
	if !isAnswer || when == "" || strings.Contains(when, " ") || e.Malformed ||
		len(e.Lines) == 0 || e.Lines[0].Quoted || strings.Contains(e.Lines[0].Text, "\x00") {
		return "", false
	}
	for _, f := range e.Fields {
		if strings.HasPrefix(f, "## ") { // another heading inside it: whose question and whose answer is not known
			return "", false
		}
	}
	for _, f := range append(append([]string{}, e.Before...), e.After...) {
		if strings.HasPrefix(f, applyAnswerQuestion) && !strings.Contains(f, "\x00") && cites(f) {
			return e.Lines[0].Text, true
		}
	}
	return "", false
}

func applyDigest(d string) bool { return len(d) == applyDigestLen && applyHex(d) }

// applyHexRuns is every run of hex digits in s, either case, as long as it goes.
func applyHexRuns(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool { return r > 0x7F || !base.IsXDigitC(byte(r)) })
}

// The two words an answer about a file opens with.
const (
	applyPullKeep   = "Keep"
	applyPullDelete = "Delete"
)

// applyDropFamily is a file that the release dropped and that the update leaves in place.
const applyDropFamily = "delete-consumer-modified"

// applyUnknownFamily is a file that stands where a layout before kept core's and that no release shipped.
const applyUnknownFamily = "orphaned-unknown"

// applyDropCore is the core file that an install puts at rel. Any other place, one of an older layout too, is its own
// name: two copies of one core file are two rows.
func applyDropCore(rel string, cores []string) string {
	for _, core := range cores {
		if at, placed := base.MapToInstalled(core); placed && at == rel && strings.HasPrefix(core, "core/") {
			return core
		}
	}
	return rel
}

// applyAnswerVerb is the first word of the newest answer to the ask, "PULL " before it dropped; ok is false when there
// is no answer. A newer answer that is blank or damaged is one
// with no word: the order decides, and what it said is not known.
func applyAnswerVerb(h record.DecHistList, digest string) (verb string, ok bool, err error) {
	if !h.Whole {
		return "", false, errApplyHistory
	}
	if !applyDigest(digest) {
		return "", false, nil
	}
	return applyAnswerTo(h, func(d string) bool { return d == digest })
}

// applyAnswerTo is that, of the newest answer that quotes one of the digests that ours takes.
func applyAnswerTo(h record.DecHistList, ours func(digest string) bool) (verb string, ok bool, err error) {
	if !h.Whole {
		return "", false, errApplyHistory
	}
	quotes := func(line string) bool { return slices.ContainsFunc(applyHexRuns(line), ours) }
	for _, e := range h.Entries {
		if first, cited := applyAnswerFirst(e, quotes); cited && base.TrimSpaceC(first) != "" {
			verb, _, _ = strings.Cut(strings.TrimPrefix(first, "PULL "), " ")
			ok = true
		} else if strings.HasSuffix(e.Heading, applyAnswerHead) && slices.ContainsFunc(e.Fields, quotes) {
			verb, ok = "", true
		}
	}
	return verb, ok, nil
}
