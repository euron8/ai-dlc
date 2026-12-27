package record

import (
	"bytes"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// What a gate leaves for a reader: the worklist of the checks an adjudicator judges, the lines a gate run
// prints, and the keys of a gate-transition plan. The gate writes all three; a look-up and the gate's own close
// read them. They are declared here once, for both sides.

// The words the lines of a gate run open with, each with the blank that follows it.
const (
	LookGateResult     = "GATE-RESULT " // <check id> <result> ...
	LookGateRun        = "GATE-RUN "    // the last line of a run: <gate> <phase> <answer> nonce=<n> ...
	LookGateRemedy     = "REMEDY "      // one for each check that failed
	LookGateAdjudicate = "ADJUDICATE "  // the worklist and the nonce, or none
)

// lookGateOpen are the results of a check that a gate run leaves open.
var lookGateOpen = []string{CheckpointFail, CheckpointPending}

// LookGateLine says whether a line of a gate run is one that somebody has to act on: a result that opens with
// FAIL or PENDING, a remedy, the worklist, or the run's last line. The word opens the line.
func LookGateLine(line string) bool {
	for _, word := range []string{LookGateRun, LookGateRemedy, LookGateAdjudicate} {
		if strings.HasPrefix(line, word) {
			return true
		}
	}
	rest, ok := strings.CutPrefix(line, LookGateResult)
	if !ok {
		return false
	}
	id, result, ok := strings.Cut(rest, " ")
	if !ok || id == "" {
		return false
	}
	for _, open := range lookGateOpen {
		if strings.HasPrefix(result, open) {
			return true
		}
	}
	return false
}

// The keys of a gate-transition plan that the merges do not read; those they do are the MergePlan constants.
const (
	LookPlanStory    = "story"
	LookPlanPass     = "pass"
	LookPlanRoute    = "route"
	LookPlanCaptures = "captures"
	LookPlanPrior    = "prior"
	LookPlanShardDir = "shard-dir"
	LookPlanManifest = "manifest"
	LookPlanLeadRows = "lead-rows"
	LookPlanGateLog  = "gate-log" // may stand on any number of lines
)

// LookPlanKeys are the keys a look-up shows of a plan, in the order it shows them. Each stands on one line of a
// plan at most. LookPlanGateLog is not among them: its lines are counted.
func LookPlanKeys() []string {
	return []string{LookPlanStory, MergePlanGate, LookPlanPass, MergePlanSha, MergePlanBase, LookPlanRoute,
		MergePlanWorktree, MergePlanStoryFile, LookPlanCaptures, LookPlanPrior, LookPlanShardDir, LookPlanManifest,
		LookPlanLeadRows}
}

// LookWorklistRow is one check an adjudicator judges at a nonce.
type LookWorklistRow struct {
	Check string
	// Offset and Limit are the lines of the gate file to read for the check, from 1. Both are 0 when the plan
	// gave no lines for it.
	Offset, Limit int
	Entry         string // the extension entry the check comes from; "" for one of ours
}

// lookWorklistNone stands in a field that has no value.
const lookWorklistNone = "-"

var lookWorklistSpan = regexp.MustCompile(`^([1-9][0-9]*):([1-9][0-9]*)$`)

// lookWorklistRefusal is why a row cannot stand on a worklist, "" when it can.
func lookWorklistRefusal(r LookWorklistRow) string {
	switch {
	case !checkpointTokenRE.MatchString(r.Check):
		return fmt.Sprintf("check id %q is not a bare [A-Za-z0-9._-] token", r.Check)
	case (r.Offset != 0 || r.Limit != 0) && (r.Offset < 1 || r.Limit < 1):
		return fmt.Sprintf("check %s has no span of lines at offset %d, limit %d", r.Check, r.Offset, r.Limit)
	case r.Entry == lookWorklistNone:
		return fmt.Sprintf("check %s has an entry spelled %q, which means none", r.Check, r.Entry)
	case strings.ContainsAny(r.Entry, "\t\n\r\x00") || !utf8.ValidString(r.Entry):
		return fmt.Sprintf("check %s has an entry that is no one field of text: %q", r.Check, r.Entry)
	}
	return ""
}

// Line is the row as written, with no newline.
func (r LookWorklistRow) Line() string {
	span, entry := lookWorklistNone, r.Entry
	if r.Offset != 0 || r.Limit != 0 {
		span = strconv.Itoa(r.Offset) + ":" + strconv.Itoa(r.Limit)
	}
	if entry == "" {
		entry = lookWorklistNone
	}
	return r.Check + "\t" + span + "\t" + entry
}

// lookWorklistWhole refuses rows that are no worklist: none at all (a gate with nothing to judge writes no
// file), or one check twice.
func lookWorklistWhole(rows []LookWorklistRow) error {
	if len(rows) == 0 {
		return errors.New("a worklist holds at least one check")
	}
	seen := map[string]bool{}
	for _, r := range rows {
		if seen[r.Check] {
			return fmt.Errorf("check %s stands on the worklist twice", r.Check)
		}
		seen[r.Check] = true
	}
	return nil
}

// LookWorklistEncode is a worklist's bytes, one line a row in the order given. A row that would not read back as
// itself is an error.
func LookWorklistEncode(rows []LookWorklistRow) ([]byte, error) {
	var b bytes.Buffer
	for _, r := range rows {
		if why := lookWorklistRefusal(r); why != "" {
			return nil, errors.New(why)
		}
		b.WriteString(r.Line() + "\n")
	}
	if err := lookWorklistWhole(rows); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// LookWorklistParse reads a worklist. A file that is not one from its first byte to its last is an error and
// gives no rows, so that a damaged list is never taken for a shorter one.
func LookWorklistParse(data []byte) ([]LookWorklistRow, error) {
	var rows []LookWorklistRow
	for n := 1; len(data) > 0; n++ {
		line, rest, ended := bytes.Cut(data, []byte("\n"))
		if !ended {
			return nil, fmt.Errorf("line %d is cut short: it has no line end", n)
		}
		r, why := lookWorklistLine(string(line))
		if why != "" {
			return nil, fmt.Errorf("line %d: %s", n, why)
		}
		rows, data = append(rows, r), rest
	}
	if err := lookWorklistWhole(rows); err != nil {
		return nil, err
	}
	return rows, nil
}

func lookWorklistLine(line string) (r LookWorklistRow, why string) {
	f := strings.Split(line, "\t")
	if len(f) != 3 {
		return r, fmt.Sprintf("a row has three fields with a tab between them, and this has %d", len(f))
	}
	r.Check = f[0]
	if f[1] != lookWorklistNone {
		m := lookWorklistSpan.FindStringSubmatch(f[1])
		if m == nil {
			return r, fmt.Sprintf("%q is no <offset>:<limit>", f[1])
		}
		var errA, errB error
		r.Offset, errA = strconv.Atoi(m[1])
		r.Limit, errB = strconv.Atoi(m[2])
		if errA != nil || errB != nil {
			return r, fmt.Sprintf("%q holds a number too large to read", f[1])
		}
	}
	switch f[2] {
	case "":
		return r, "the entry is empty"
	case lookWorklistNone:
	default:
		r.Entry = f[2]
	}
	return r, lookWorklistRefusal(r)
}
