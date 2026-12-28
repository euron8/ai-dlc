package round

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"ai-dlc/internal/seal"
	"ai-dlc/internal/shard"
)

// The rules one shard is held to, whichever verb asks: the merge for every shard in key order, the shard check for
// its one target.

// mergeReviewShardRules is what a shard is judged by.
type mergeReviewShardRules struct {
	Lifts mergeReviewLifts
	At    mergeReviewFrozen
	Ord   mergeReviewOrdinals
	Cross mergeReviewCross  // the shape the set delivered
	Table []string          // the group table's own cross keys
	Rows  map[string]string // each cross key's ordinals, as the table prints them
}

// mergeReviewShardFile is one shard: its key, how a message names it, and its bytes.
type mergeReviewShardFile struct {
	Key, Path string
	Data      []byte
}

// mergeReviewShardTally is what the shards read so far add up to.
type mergeReviewShardTally struct {
	Worst    string // the worst verdict so far, by the gate's order
	Verdicts []string
	Findings int
	Hands    []string // "<ordinal> <AC>" of each hand-over
	Runs     []string // the same of each replay
	Replays  []string // each replay's row in the merged file
	Force    string   // the first replay that is an unmet gate, "" for none
}

var (
	mergeReviewShardCited = regexp.MustCompile(`^[0-9]+(,[0-9]+)*$`)
	mergeReviewShardAC    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
)

// mergeReviewShardOpen holds a shard to its sha and its verdict, and counts the verdict in.
func mergeReviewShardOpen(r mergeReviewShardRules, f mergeReviewShardFile, p mergeReviewShard, t *mergeReviewShardTally) *mergeReviewRefusal {
	refuse := func(format string, a ...any) *mergeReviewRefusal {
		return mergeReviewRefuse(f.Key, f.Path+fmt.Sprintf(format, a...))
	}
	switch {
	case p.ReviewedSha.Count != 1:
		return refuse(" carries %d 'reviewed-sha:' line(s) outside a fence; a shard carries exactly one", p.ReviewedSha.Count)
	case p.ReviewedSha.Word != r.At.Sha:
		return refuse(" reviewed %s, not the frozen sha %s; the shard reviewed another tree", p.ReviewedSha.Word, r.At.Sha)
	case p.Verdict.Count != 1:
		return refuse(" carries %d 'shard-verdict:' line(s) outside a fence; a shard carries exactly one", p.Verdict.Count)
	}
	v := p.Verdict.Word
	rank := r.Lifts.Gate.Rank(v)
	if rank == 0 {
		return refuse(" shard-verdict '%s' is not one of %s", v, r.Lifts.Gate.RankedText())
	}
	if rank > r.Lifts.Gate.Rank(t.Worst) {
		t.Worst = v
	}
	t.Verdicts = append(t.Verdicts, "| "+f.Key+" | "+v+" |")
	return nil
}

// mergeReviewShardForm holds a shard to its count, its sections and its hand-over lines, and counts them in. count
// is the finding count the shard ends in, or the one the caller gives in its place; "" when there is none to hold
// it to.
func mergeReviewShardForm(r mergeReviewShardRules, f mergeReviewShardFile, p mergeReviewShard, count string, t *mergeReviewShardTally) *mergeReviewRefusal {
	refuse := func(format string, a ...any) *mergeReviewRefusal {
		return mergeReviewRefuse(f.Key, f.Path+fmt.Sprintf(format, a...))
	}
	n := len(p.Findings)
	t.Findings += n
	switch {
	case count != "" && count != strconv.Itoa(n):
		return refuse(" ends in 'seat-complete: ... findings=%s' but its ## Findings section heads %d finding(s); the marker is written once, last, counting the shard's findings", count, n)
	case !p.HasFindings:
		return refuse(" carries no '## Findings' section; a shard reports its findings there, even when it has none")
	case p.StrayParts != 0:
		return refuse(":%d carries a 'parts:' line outside a '#### ' finding under '## Findings' (indented, bulleted, or under another section); every finding is a '#### ' heading there", p.StrayParts)
	}
	if r.Lifts.Gate.Name == "qa" {
		if bad := mergeReviewShardSections(r.Cross.First, f, p); bad != nil {
			return bad
		}
	}
	return mergeReviewShardHands(r, f, p, t)
}

// mergeReviewShardSections: the shard that runs the suite writes the per-AC table and the deferred ACs, and no
// other shard writes either.
func mergeReviewShardSections(first string, f mergeReviewShardFile, p mergeReviewShard) *mergeReviewRefusal {
	refuse := func(format string, a ...any) *mergeReviewRefusal {
		return mergeReviewRefuse(f.Key, f.Path+fmt.Sprintf(format, a...))
	}
	switch {
	case f.Key == first && p.Criteria != 1:
		return refuse(" carries %d '## Acceptance Criteria' section(s) outside a fence; the cross shard carries exactly one, the story's per-AC table", p.Criteria)
	case f.Key == first && p.Deferred > 1:
		return refuse(" carries %d '## Deferred ACs' sections outside a fence; the cross shard carries at most one", p.Deferred)
	case f.Key == first:
		return nil
	case mergeReviewIsCross(f.Key) && p.Criteria != 0:
		return refuse(" (%s) carries a '## Acceptance Criteria' section; only %s, the execution owner, writes the per-AC table", f.Key, first)
	case mergeReviewIsCross(f.Key) && p.Deferred != 0:
		return refuse(" (%s) carries a '## Deferred ACs' section; only %s, the execution owner, writes the deferred-AC discharge predicates", f.Key, first)
	case p.Criteria != 0:
		return refuse(" (part shard %s) carries a '## Acceptance Criteria' section; only the cross shard writes the per-AC table", f.Key)
	case p.Deferred != 0:
		return refuse(" (part shard %s) carries a '## Deferred ACs' section; only the cross shard writes the deferred-AC discharge predicates", f.Key)
	}
	return nil
}

// mergeReviewShardHands holds the hand-over lines of a shard to their form, under both gates. The declared count is
// judged before a malformed line is named: a hand-over spelled in a way that is not read disagrees with its count.
func mergeReviewShardHands(r mergeReviewShardRules, f mergeReviewShardFile, p mergeReviewShard, t *mergeReviewShardTally) *mergeReviewRefusal {
	refuse := func(format string, a ...any) *mergeReviewRefusal {
		return mergeReviewRefuse(f.Key, f.Path+fmt.Sprintf(format, a...))
	}
	if p.StrayHand != 0 {
		return refuse(":%d carries a 'handover:' or 'handover-run:' line outside a '#### ' finding under '## Findings' (indented, bulleted, another case, or under another section); each sits at column 0 inside its finding", p.StrayHand)
	}
	cross, declared, parsed := mergeReviewIsCross(f.Key), p.Declared.Word, p.HandOverCount()
	switch {
	case cross && p.Declared.Count != 0:
		return refuse(" carries a 'handovers:' line; only a part shard declares a hand-over count, the cross shard records its replays as 'handover-run:'")
	case cross:
	case p.Declared.Count != 1:
		return refuse(" (part shard %s) carries %d 'handovers:' line(s) outside a fence; a part shard carries exactly one column-0 'handovers: <n>', 0 when it handed nothing over", f.Key, p.Declared.Count)
	case !mergeReviewDigits(declared) || len(declared) > 9:
		return refuse(" (part shard %s) 'handovers: %s' is not a non-negative integer", f.Key, strings.ReplaceAll(declared, "_", " "))
	case mergeAdvNumber(declared) != strconv.Itoa(parsed):
		note := ""
		if p.BadHand != 0 {
			note = fmt.Sprintf(" (%s:%d is a malformed hand-over line)", f.Path, p.BadHand)
		}
		return refuse(" (part shard %s) declares 'handovers: %s' but the merge parsed %d 'handover:' line(s); a hand-over is counted only as a bare column-0 'handover: <AC-id>' line inside its '#### ' finding%s", f.Key, declared, parsed, note)
	}
	if p.BadHand != 0 {
		return refuse(":%d is a malformed hand-over line (decorated, quoted, hyphenated or missing its colon); a hand-over is written bare as 'handover: <AC-id>' or 'handover-run: <ordinal> <AC-id> <result>' at column 0", p.BadHand)
	}
	for _, h := range p.Hands {
		word := func(i int) string {
			if i < len(h.Words) {
				return h.Words[i]
			}
			return ""
		}
		if !h.Run {
			switch {
			case cross:
				return refuse(":%d carries a 'handover:' line; only a part shard hands an AC over, the cross shard records the replay as 'handover-run:'", h.Line)
			case word(1) != "":
				return refuse(":%d handover: '%s %s' names more than one AC; a hand-over line names exactly one <AC-id>", h.Line, word(0), word(1))
			case !mergeReviewShardAC.MatchString(word(0)):
				return refuse(":%d handover: '%s' is not an <AC-id> (one token beginning with a letter or digit)", h.Line, word(0))
			}
			t.Hands = append(t.Hands, f.Key+" "+word(0))
			continue
		}
		switch {
		case !cross:
			return refuse(":%d (part shard %s) carries a 'handover-run:' line; only the cross shard runs a handed-over replay", h.Line, f.Key)
		case f.Key != r.Cross.First:
			return refuse(":%d (%s) carries a 'handover-run:' line; only %s, the execution owner, runs a handed-over replay in the frozen worktree", h.Line, f.Key, r.Cross.First)
		}
		o, ac, result, rest := r.Ord.Norm(word(0)), word(1), word(2), ""
		if len(h.Words) > 3 {
			rest = strings.Join(h.Words[3:], " ")
		}
		if o == "" || !mergeReviewShardAC.MatchString(ac) || rest != "" {
			return refuse(":%d handover-run: '%s %s %s %s' is not <ordinal 1..%d> <AC-id> <result>", h.Line, word(0), ac, result, rest, r.Ord.Parts)
		}
		switch result {
		case "RED":
		case "GREEN-SURVIVED", "NO-BASELINE":
			if t.Force == "" {
				t.Force = o + " " + ac + " " + result
			}
		default:
			return refuse(":%d handover-run result '%s' is not RED, GREEN-SURVIVED or NO-BASELINE", h.Line, result)
		}
		t.Runs = append(t.Runs, o+" "+ac)
		t.Replays = append(t.Replays, "| "+o+" | "+ac+" | "+result+" |")
	}
	return nil
}

// mergeReviewShardFinding holds one finding to the parts it cites. foreign is the cross key that owns the finding
// when it is another shard's than this one, with the ordinals cited: the owner's shard may not carry the same set.
func mergeReviewShardFinding(r mergeReviewShardRules, f mergeReviewShardFile, p mergeReviewShard, x mergeReviewFinding) (foreign string, cited []string, bad *mergeReviewRefusal) {
	refuse := func(format string, a ...any) (string, []string, *mergeReviewRefusal) {
		return "", nil, mergeReviewRefuse(f.Key, fmt.Sprintf("%s:%d ", f.Path, x.Line)+fmt.Sprintf(format, a...))
	}
	if x.PartsLines != 1 {
		return refuse("finding carries %d 'parts:' lines; each finding carries exactly one", x.PartsLines)
	}
	if !mergeReviewShardCited.MatchString(x.Parts) {
		return refuse("parts: '%s' is not <ordinal>[, <ordinal>...]", x.Parts)
	}
	for _, c := range strings.Split(x.Parts, ",") {
		o := r.Ord.Norm(c)
		if o == "" {
			return refuse("cites part %s, outside 1..%d", c, r.Ord.Parts)
		}
		if !slices.Contains(cited, o) {
			cited = append(cited, o)
		}
	}
	if x.HandOvers > 1 {
		return refuse("finding carries %d 'handover:' lines; a hand-over finding names exactly one AC", x.HandOvers)
	}
	shown := " " + strings.Join(cited, " ")
	cross := mergeReviewIsCross(f.Key)
	switch {
	case cross && x.HandOverRuns > 0:
		var ran []string
		for _, h := range p.Hands {
			if h.Run && h.Finding == x.Line {
				ran = append(ran, r.Ord.Norm(h.Words[0]))
			}
		}
		want, got := mergeReviewShardSorted(ran), mergeReviewShardSorted(cited)
		if !slices.Equal(want, got) {
			return refuse("(cross shard) cites%s but its 'handover-run:' lines name %s; a hand-over replay finding cites exactly the parts it ran replays for", shown, strings.Join(want, " "))
		}
		return "", nil, nil
	case !cross && (len(cited) != 1 || cited[0] != f.Key):
		return refuse("(shard %s) cites%s; a part shard reports only findings citing its own part alone", f.Key, shown)
	case !cross:
		return "", nil, nil
	case len(cited) < 2:
		return refuse("(cross shard) cites only%s; a cross finding cites two or more parts, a one-part finding belongs to that part's shard", shown)
	}
	ordinals := make([]int, len(cited))
	for i, c := range cited {
		ordinals[i], _ = strconv.Atoi(c)
	}
	own, err := shard.PartCrossOwner(r.Ord.Parts, ordinals)
	if err != nil {
		return "", nil, mergeReviewRefuse(f.Key, fmt.Sprintf("%s failed: %v", mergeCommand(shard.PartCrossOwnerVerb, strconv.Itoa(r.Ord.Parts), "on"+shown), err))
	}
	owner := "cross"
	if r.Cross.Groups != 1 {
		owner = "cross-" + strconv.Itoa(own)
	}
	if owner == f.Key {
		return "", nil, nil
	}
	return owner, cited, nil
}

// mergeReviewShardSorted is the members of a list, sorted, once each.
func mergeReviewShardSorted(list []string) []string {
	out := slices.Clone(list)
	slices.Sort(out)
	return slices.Compact(out)
}

// mergeReviewShardTwice is the refusal of a finding the owning shard carries as well.
func mergeReviewShardTwice(f mergeReviewShardFile, line int, cited []string, owner string) *mergeReviewRefusal {
	return mergeReviewRefuse(f.Key, fmt.Sprintf("%s:%d (%s) cites %s, a finding owned by %s (%s), whose shard carries the identical set; one finding is reported once, or the merged verdict and finding count depend on the cover",
		f.Path, line, f.Key, strings.Join(cited, " "), owner, mergeCommand(shard.PartCrossOwnerVerb)))
}

// mergeReviewShardBacked holds a verdict to the shard's own findings. severity is false for a shard held to the
// count alone.
func mergeReviewShardBacked(r mergeReviewShardRules, f mergeReviewShardFile, p mergeReviewShard, severity bool) *mergeReviewRefusal {
	v, l, best := p.Verdict.Word, r.Lifts, r.Lifts.Gate.Ranked[0]
	refuse := func(format string, a ...any) *mergeReviewRefusal {
		return mergeReviewRefuse(f.Key, f.Path+fmt.Sprintf(format, a...))
	}
	if !severity {
		if v == "NEEDS_REWORK" && len(p.Findings) == 0 {
			return refuse(" carries 'shard-verdict: NEEDS_REWORK' but no '#### ' finding in its '## Findings'; a shard's verdict is backed by its own findings. If the finding belongs to another shard, set 'shard-verdict: %s' here and let that shard's verdict carry it; otherwise file the finding that makes it NEEDS_REWORK here, as a '#### ' heading under '## Findings' (any '### ' container, or none) with a 'parts:' set this shard may own (one the owning group's shard does not already carry)", best)
		}
		return nil
	}
	if p.Unclassed != 0 {
		return refuse(":%d is a '#### ' finding under '## Findings' with no '### ' container above it; every finding sits under '### %s', '### %s' or '### %s', the %s ## Findings template: put it under the container its severity names",
			p.Unclassed, l.Critical, l.Important, l.Suggestion, l.Gate.RoleName)
	}
	if v != best && p.Critical+p.Important == 0 {
		return refuse(" carries 'shard-verdict: %[1]s' but no '#### ' finding under '### %[2]s' or '### %[3]s' in its '## Findings'; a shard's verdict is backed by its own findings. If the finding belongs to another shard, set 'shard-verdict: %[5]s' here and let that shard's verdict carry it; otherwise file the finding that makes it %[1]s here, as a '#### ' heading under '### %[2]s' or '### %[3]s' with a 'parts:' set this shard may own (one the owning group's shard does not already carry), or move the finding this shard already files under '### %[4]s' there",
			v, l.Critical, l.Important, l.Suggestion, best)
	}
	if v == best && p.Critical != 0 {
		return refuse(" carries 'shard-verdict: %s' but %d '#### ' finding(s) under '### %s'; a Critical finding is not approvable. Either downgrade the finding to '### %s' or '### %s' with the evidence that it is not Critical, or set 'shard-verdict: NEEDS_REWORK'",
			v, p.Critical, l.Critical, l.Important, l.Suggestion)
	}
	return nil
}

// mergeReviewShardMarked holds a completion marker's key words to the shard. keyed is false for a marker with no
// `key=`: the program at the frozen sha then says whether one is owed.
func mergeReviewShardMarked(r mergeReviewShardRules, f mergeReviewShardFile, m mergeReviewMark) (keyed bool, bad *mergeReviewRefusal) {
	if m.Keys == 0 {
		return false, nil
	}
	ours := func(name string) bool {
		k, why := mergeReviewKeyOf(name+".md", r.Ord)
		return why == mergeReviewKeyOK && k == f.Key
	}
	refuse := func(format string, a ...any) (bool, *mergeReviewRefusal) {
		return true, mergeReviewRefuse(f.Key, f.Path+"'s seat-complete marker "+fmt.Sprintf(format, a...)+": re-dispatch the reviewer for that shard")
	}
	switch {
	case m.Keys != 1:
		return refuse("carries %d 'key=' tokens; the marker --mark writes carries one", m.Keys)
	case !ours(m.Key):
		return refuse("carries key=%s, not this shard's key %s (its file name); the marker belongs to another shard", m.Key, f.Key)
	case !ours(m.Shard):
		return refuse("names shard '%s', not this shard's key %s (its file name); the <shard> field is the shard's own key", m.Shard, f.Key)
	}
	return true, nil
}

// mergeReviewShardKeyless judges a marker with no `key=` by the program at the frozen sha: accepted, with the line
// to print, only when that program wrote none.
func mergeReviewShardKeyless(at mergeReviewFrozen, f mergeReviewShardFile, e mergeReviewEngine) (legacy string, bad *mergeReviewRefusal) {
	switch e.State {
	case mergeReviewEngineAbsent:
		return "LEGACY: " + f.Path + " accepted without key= only because reviewed sha " + at.Sha + " predates the key= engine", nil
	case mergeReviewEnginePresent:
		return "", mergeReviewRefuse(f.Key, fmt.Sprintf("%s's seat-complete marker carries no key=, but the frozen sha %s's %s is the key= engine, whose --mark always writes key=; the marker was not written by --mark: re-dispatch the reviewer for that shard",
			f.Path, at.Sha, e.At))
	}
	return "", mergeReviewRefuse(f.Key, fmt.Sprintf("%s's seat-complete marker carries no key=, and the program that writes the marker cannot be read at the frozen sha %s in %s (in neither scripts/ai-dlc/ nor core/scripts/), so the marker cannot be shown to predate the key= engine: re-dispatch the reviewer for that shard",
		f.Path, at.Sha, at.Worktree))
}

// mergeReviewShardSealed judges what the content seal says of a shard. A seal that cannot be read in this checkout
// is the lead's to repair; any other fault is the shard's.
func mergeReviewShardSealed(f mergeReviewShardFile, ans seal.ReviewAnswer, err error, legacy bool) *mergeReviewRefusal {
	if err != nil {
		text := strings.TrimSuffix(strings.ReplaceAll(err.Error(), "\n", " "), " ")
		if seal.CauseOf(err) != seal.CauseUsage {
			return mergeReviewCannot("lead", f.Path+": the content seal cannot be read in this environment ("+text+"); the merge needs jq on PATH, the shard inside a git worktree and a ledger that parses: repair the environment in the lead checkout and merge again, never re-dispatch a reviewer for it")
		}
		mode := ""
		if legacy {
			mode = " --legacy"
		}
		return mergeReviewRefuse(f.Key, fmt.Sprintf("%s: content-seal"+".sh --review-shard%s exited 2 (%s); a shard whose seal cannot be read is not merged: re-dispatch the reviewer for that shard", f.Path, mode, text))
	}
	if ans.Status == seal.ReviewSound || legacy && ans.Status == seal.ReviewNoRow {
		return nil
	}
	return mergeReviewRefuse(f.Key, "SEAL-REFUSED: "+strings.TrimSuffix(strings.ReplaceAll(ans.Text, "\n", " "), " "))
}

// mergeReviewShardOK is the line of a shard that passed.
func mergeReviewShardOK(path string, findings int) string {
	return fmt.Sprintf("SHARD-OK: %s findings=%d", path, findings)
}

// mergeReviewShardAbsent is the refusal of a target that is no plain file.
func mergeReviewShardAbsent(key, path string) *mergeReviewRefusal {
	return mergeReviewRefuse(key, path+" is not a regular file; write the shard, then check it")
}

// mergeReviewShardUnread is the refusal of a shard whose bytes could not be read.
func mergeReviewShardUnread(key, path string) *mergeReviewRefusal {
	return mergeReviewCannot(key, "parsing "+path+" did not run")
}
