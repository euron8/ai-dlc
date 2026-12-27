package state

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
	"ai-dlc/internal/round"
)

const (
	driveSeriesFlag   = "--series"
	driveSnapshotFlag = "--snapshot"
	driveUsage        = "[" + driveSeriesFlag + " <prefix>] [" + driveSnapshotFlag + " <file>] -- "
)

// What a drive's Values say beside those of the merge or the join.
const (
	driveValueDir      = "shard_dir"
	driveValueDigest   = "digest"      // printed or absent
	driveValueState    = "cycle_state" // the state, skipped, or none when no state was given
	driveValueExit     = "cycle_exit"
	driveValueSnapshot = "snapshot"  // written, unchanged or not-written
	driveValueRefused  = "refused"   // the word the snapshot update refused with
	driveValueItem     = "open_item" // closed or not-closed
	driveValueNext     = "next"      // brief, lanes, unread or none
)

// driveSplit reads what stands before `--` and hands on what stands after it, unread. ok is false for any other
// word before it, a flag with no value or given twice, and nothing after it.
func driveSplit(args []string) (series, snapshot string, rest []string, ok bool) {
	for i := 0; i < len(args); i++ {
		var to *string
		switch args[i] {
		case "--":
			rest = args[i+1:]
			return series, snapshot, rest, len(rest) > 0
		case driveSeriesFlag:
			to = &series
		case driveSnapshotFlag:
			to = &snapshot
		default:
			return "", "", nil, false
		}
		if i++; *to != "" || i >= len(args) || args[i] == "" {
			return "", "", nil, false
		}
		*to = args[i]
	}
	return "", "", nil, false
}

// The facts of a round its activity line carries, by the callee's own names, in this order.
var (
	driveMergeFacts = []string{"verdict", "shards", "critical", "major", "underived", "blocking", "ceiling", "superseded"}
	driveJoinFacts  = []string{"parts", "writers", "escalated", "cross", "lanes", "fanin", "worklist"}
)

// driveActivity is the line a round leaves in the snapshot. It opens with a UTC time, which is what the
// snapshot's readers date an entry by.
func driveActivity(stamp, word, name, rec string, facts []string, values map[string]string, extra string) string {
	line := fmt.Sprintf("%s %s round %s: %s", stamp, word, name, rec)
	for _, f := range facts {
		if v := values[f]; v != "" {
			line += " " + f + "=" + v
		}
	}
	if extra != "" {
		line += " " + extra
	}
	return strings.NewReplacer("\n", " ", "\r", " ").Replace(line)
}

// driveItem is the text the round's own open item holds.
func driveItem(name string) string { return record.DriveRoundItem + name + " since " }

// driveCycle is the row of a series' state, from the rule's answer and what it wrote. A stop is an answer here:
// it is never the exit of the drive.
func driveCycle(res base.Result, stdout, stderr []byte) (row, state string) {
	state = res.Values[round.ConvValueState]
	text := driveLastLine(stdout)
	if text == "" {
		text = driveLastLine(stderr)
	}
	switch {
	case res.Status != "":
		state, text = "skipped", base.TrimSpaceC(res.Status+" "+res.Reason+" "+text)
	case state == "":
		state = "none"
		if base.TrimSpaceC(string(stdout)) == "" {
			text = driveSaid(stderr)
		}
		if text == "" {
			text = "no state was given"
		}
		for i, f := range res.Findings {
			text += map[bool]string{true: ": ", false: " | "}[i == 0] + base.FindingLine(f)
		}
	case !strings.HasPrefix(text, state):
		text = strings.TrimSuffix(state+" "+text, " ")
	}
	// A refused pass that a looser reading could count is both: the state word alone would name the wrong repair.
	// The line of an UNFILLED state holds its fix already.
	if v := res.Values[round.ConvValueOutcome]; v != "" {
		text += " " + round.ConvValueOutcome + "=" + v
	}
	if v := res.Values[round.ConvValueUnjudged]; v != "" { // the arms that could not judge, beside whatever stands
		text += " " + round.ConvValueUnjudged + "=" + strings.NewReplacer("\t", ":", "\n", ",").Replace(v)
	}
	if said := driveSaid(stderr); said != "" && round.ConvStateIsStop(state) { // what the rule could not take may be why it stops
		text += " | " + said
	}
	return "cycle-state exit=" + strconv.Itoa(res.Exit) + " " + strings.ReplaceAll(text, "\t", " "), state
}

// driveSaid is every line the rule wrote on standard error, each once: it may look twice, so its last line is not
// always its reason.
func driveSaid(stderr []byte) string {
	var said []string
	for _, line := range lookLines([]byte(base.TrimSpaceC(string(stderr)))) {
		if !slices.Contains(said, line) {
			said = append(said, line)
		}
	}
	return strings.Join(said, " | ")
}

func driveLastLine(text []byte) (last string) {
	for _, l := range lookLines(text) {
		if strings.Trim(l, " \t\r") != "" {
			last = l
		}
	}
	return last
}

// driveNextUnread is the answer for a plan that cannot be read, whole or in a lane.
const driveNextUnread = "unread"

// driveNext is what a join's plan opens: a brief for its routed findings, its lanes, or nothing; and how many of
// its items nobody could assess, none of which is passed. A plan with a line whose lane cannot be read opens nothing: no work is dealt from it.
func driveNext(plan record.JoinPlan) (next string, unassessed int) {
	next = "none"
	for _, item := range append(append([]record.JoinPlanItem(nil), plan.LaneItems...), plan.Fanin...) {
		switch {
		case item.Cross:
			next = "brief"
		case next == "none":
			next = "lanes"
		}
		if strings.Contains(item.Text, "UNASSESSED") {
			unassessed++
		}
	}
	if next == "none" && len(plan.Lane) > 0 {
		next = "lanes"
	}
	if strings.Contains(plan.Edges, "UNASSESSED") {
		unassessed++
		if next == "none" {
			next = "lanes"
		}
	}
	if len(plan.Unread) > 0 {
		next = driveNextUnread
	}
	return next, unassessed
}
