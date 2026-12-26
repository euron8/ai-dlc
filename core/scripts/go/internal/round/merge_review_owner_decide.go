package round

import (
	"strings"

	"ai-dlc/internal/base"
)

// mergeReviewRefusal is one refusal of the review merge or of one of its checks. Owner names the shard whose
// file must change ("lead" for an input the lead owns, "serial" for a serial review file), several keys with
// a blank between them.
type mergeReviewRefusal struct {
	Reason string
	Owner  string
	Exit   int // 1: a file must change; 2: something the merge reads could not be read
}

// Line is the refusal as it is printed, without a newline.
func (r mergeReviewRefusal) Line() string { return mergeReviewRefusedLine(r.Reason, r.Owner) }

// mergeReviewRefusedLine is the one form every refusal is printed in.
func mergeReviewRefusedLine(reason, owner string) string {
	return "REFUSED: " + reason + " [owner: " + owner + "]"
}

// mergeReviewRefuse is a refusal that names a file to fix.
func mergeReviewRefuse(owner, reason string) *mergeReviewRefusal {
	return &mergeReviewRefusal{Reason: reason, Owner: owner, Exit: 1}
}

// mergeReviewCannot is a refusal because something could not be read.
func mergeReviewCannot(owner, reason string) *mergeReviewRefusal {
	return &mergeReviewRefusal{Reason: reason, Owner: owner, Exit: 2}
}

// mergeReviewRefusals collects refusals in the order they are found. An owner duplicate is added and the
// checks go on; any other refusal is added and ends the run.
type mergeReviewRefusals struct{ all []mergeReviewRefusal }

// Add collects one refusal; nil adds nothing.
func (c *mergeReviewRefusals) Add(r *mergeReviewRefusal) {
	if r != nil {
		c.all = append(c.all, *r)
	}
}

// Count is how many were collected.
func (c mergeReviewRefusals) Count() int { return len(c.all) }

// Text is every collected line, each with its newline.
func (c mergeReviewRefusals) Text() string {
	var b strings.Builder
	for _, r := range c.all {
		b.WriteString(r.Line() + "\n")
	}
	return b.String()
}

// Owners is every owner key named, once each, in the order first named, with a blank between two.
func (c mergeReviewRefusals) Owners() string {
	var out []string
	seen := map[string]bool{}
	for _, r := range c.all {
		for _, k := range base.FieldsBlank(r.Owner) {
			if !seen[k] {
				seen[k] = true
				out = append(out, k)
			}
		}
	}
	return strings.Join(out, " ")
}

// Exit is 0 with nothing collected, else the highest exit among the refusals.
func (c mergeReviewRefusals) Exit() int {
	exit := 0
	for _, r := range c.all {
		exit = max(exit, r.Exit)
	}
	return exit
}
