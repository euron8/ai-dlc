package round

import (
	"fmt"
	"slices"
	"strings"
)

// mergeReviewOut is everything the merged review file is written from.
type mergeReviewOut struct {
	Gate    mergeReviewGate
	Index   string
	At      mergeReviewFrozen
	Cross   mergeReviewCross
	Rows    map[string]string // each group key's ordinals
	Map     []string          // the part map's lines, one to a part
	Tally   mergeReviewShardTally
	Verdict string
	Shards  []mergeReviewShardFile // in key order, the cross shards last
}

// mergeReviewOutProgram is the program the summary sentence names.
const mergeReviewOutProgram = "`" + MergeReviewVerb + "`"

// mergeReviewOutText is the merged review file. A shard's completion marker is left out: inside the merged file it
// would read as the merge's own.
func mergeReviewOutText(o mergeReviewOut) []byte {
	var b strings.Builder
	k := len(o.Map)
	fmt.Fprintf(&b, "# %s: %s (merged from %d shards)\n\n## Summary\n\n", o.Gate.Title, o.Index, k+o.Cross.Groups)
	cross := "one cross shard"
	if o.Cross.Groups != 1 {
		cross = fmt.Sprintf("%d cross shards", o.Cross.Groups)
	}
	fmt.Fprintf(&b, "Merged by %s from %d part shards and %s, all reviewing\n", mergeReviewOutProgram, k, cross)
	fmt.Fprintf(&b, "`%s..%s`. The verdict below is RECOMPUTED as the worst shard verdict; the\n", o.At.Base, o.At.Sha)
	b.WriteString("shard verdicts in the table are advisory inputs to it.\n\n")
	if o.Tally.Force != "" {
		fmt.Fprintf(&b, "A handed-over replay is an unmet HARD GATE (%s), so the verdict is at least NEEDS_REWORK\nwhatever the shard verdicts say.\n\n", o.Tally.Force)
	}
	fmt.Fprintf(&b, "## Verdict\n%s\n\n## Shard verdicts\n\n| shard | shard-verdict |\n|---|---|\n", o.Verdict)
	mergeReviewOutLines(&b, o.Tally.Verdicts)
	if len(o.Tally.Replays) > 0 {
		b.WriteString("\n## Hand-over replays\n\n| part | AC | handover-run |\n|---|---|---|\n")
		rows := slices.Clone(o.Tally.Replays)
		slices.Sort(rows)
		mergeReviewOutLines(&b, rows)
	}
	b.WriteString("\n## Part map\n\n```text\n")
	mergeReviewOutLines(&b, o.Map)
	b.WriteString("```\n")
	for _, f := range o.Shards {
		switch {
		case f.Key == "cross":
			b.WriteString("\n## Shard: cross\n\n")
		case mergeReviewIsCross(f.Key):
			fmt.Fprintf(&b, "\n## Shard: %s (%s)\n\n", f.Key, o.Rows[f.Key])
		default:
			fmt.Fprintf(&b, "\n## Shard: part %s\n\n", f.Key)
		}
		for _, l := range mergeReviewLines(f.Data) {
			if !strings.HasPrefix(l, mergeReviewMarkLabel) {
				b.WriteString(l + "\n")
			}
		}
	}
	return []byte(b.String())
}

func mergeReviewOutLines(b *strings.Builder, lines []string) {
	for _, l := range lines {
		b.WriteString(l + "\n")
	}
}

// mergeReviewOutCheck reads the assembled file back: it holds every finding of the shards and no other, and Check 1
// reads the recomputed verdict from it, at one line.
func mergeReviewOutCheck(text []byte, o mergeReviewOut, l mergeReviewLifts) *mergeReviewRefusal {
	if n := len(mergeReviewParse(text, l.Critical, l.Important).Findings); n != o.Tally.Findings {
		return mergeReviewRefuse("lead", fmt.Sprintf("the merged review carries %d finding heading(s) where the shards carry %d; a finding was lost or invented", n, o.Tally.Findings))
	}
	c, bad := mergeReviewCheck1Read(l.Pattern, text, "the merged review")
	if bad != nil {
		return bad
	}
	if c.Doubt != "" {
		var owners []string
		for _, f := range o.Shards {
			if own, r := mergeReviewCheck1Read(l.Pattern, mergeReviewText(f.Data), f.Key); r == nil && own.Doubt != "" {
				owners = append(owners, f.Key)
			}
		}
		if owners == nil {
			owners = []string{"lead"}
		}
		return mergeReviewRefuse(strings.Join(owners, " "), "the merged review "+c.Doubt+", so no verdict would be read from it")
	}
	if c.Count != 1 {
		var shards []mergeReviewKeyedText
		for _, f := range o.Shards {
			shards = append(shards, mergeReviewKeyedText{Key: f.Key, Data: f.Data})
		}
		return mergeReviewRefuse(mergeReviewPatternOwners(l.Pattern, shards), fmt.Sprintf("the merged review matches Check 1's verdict pattern %d time(s), want exactly 1 (a shard body carrying a verdict line such as '## Verdict' is the usual cause; shards write 'shard-verdict:')", c.Count))
	}
	if c.First != o.Verdict {
		return mergeReviewRefuse("lead", fmt.Sprintf("Check 1 would read '%s' from the merged review, not the recomputed %s", c.First, o.Verdict))
	}
	return nil
}

// mergeReviewOutExists refuses to write over another review.
func mergeReviewOutExists(path string) *mergeReviewRefusal {
	return mergeReviewRefuse("lead", path+" already exists and differs from this merge; a review file is never overwritten")
}

// mergeReviewOutUnwritten is the refusal when the file could not be written.
func mergeReviewOutUnwritten(path string) *mergeReviewRefusal {
	return mergeReviewCannot("lead", "writing "+path+" failed")
}

// mergeReviewOutMerged and mergeReviewOutUnchanged are the lines the merge answers with.
func mergeReviewOutMerged(path string, o mergeReviewOut) string {
	return fmt.Sprintf("MERGED: %s verdict=%s parts=%d findings=%d sha=%s", path, o.Verdict, len(o.Map), o.Tally.Findings, o.At.Sha)
}

func mergeReviewOutUnchanged(path string, o mergeReviewOut) string {
	return "UNCHANGED: " + path + " verdict=" + o.Verdict
}
