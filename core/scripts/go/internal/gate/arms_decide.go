package gate

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/checks"
	"ai-dlc/internal/record"
)

// armsAsk is what a gate's first half is run with. Paths are as the caller gave them; "" is not given.
type armsAsk struct {
	Gate, Sprint, Step        string
	Base, Sha                 string
	Transcript, TranscriptDir string
	Worktree, Review          string
	Stories, Series           []string
	Repaired                  []string // the checks named as repaired, each once
	ByTransition              bool     // asked by the gate-3 transition, never by a command line
	Story                     string   // the story index that transition was asked for, as asked
}

// armsRow is one row and what it came to.
type armsRow struct {
	ID, Kind string
	answer
}

// armsOutcome is what a gate's first half came to. Exit 0: a nonce was minted, the gate is open and its rows,
// worklist and record are written. Exit 1: a row failed; no nonce, and nothing but the rows' own output files
// is written. Exit 2: Why it could not run.
type armsOutcome struct {
	Exit     int
	Why      string
	Rows     []armsRow
	Reused   []record.GatesliceExtCheck // the project's checks that got no row, for a core row has their number
	Nonce    string
	LeadRows []string // the rows the lead owes before close, in order
	Worklist string   // the worklist's path; "" when no row waits for the adjudicator
	Notes    []string // what was set aside for this gate, a line each
}

// row is the row with this id.
func (o armsOutcome) row(id string) (armsRow, bool) {
	for _, r := range o.Rows {
		if r.ID == id {
			return r, true
		}
	}
	return armsRow{}, false
}

var armsStepForm = regexp.MustCompile(`\A[A-Za-z0-9_.-]+\.md\z`)

// armsFlags reads the verb's arguments. A flag given twice that may stand once is refused.
func armsFlags(args []string) (ask armsAsk, root, refused string) {
	one := map[string]*string{"--gate": &ask.Gate, "--sprint": &ask.Sprint, "--step": &ask.Step, "--base": &ask.Base,
		"--sha": &ask.Sha, "--transcript": &ask.Transcript, "--transcript-dir": &ask.TranscriptDir,
		"--worktree": &ask.Worktree, "--review": &ask.Review, "--root": &root}
	many := map[string]*[]string{"--story": &ask.Stories, "--series": &ask.Series, armsRepairedFlag: &ask.Repaired}
	seen := map[string]bool{}
	for i := 0; i < len(args); i += 2 {
		name := args[i]
		if i+1 == len(args) {
			return ask, root, fmt.Sprintf("%q is unknown or has no value", name)
		}
		value := args[i+1]
		if to, ok := many[name]; ok && value != "" {
			if name != armsRepairedFlag || !slices.Contains(*to, value) {
				*to = append(*to, value)
			}
			continue
		}
		to, ok := one[name]
		if !ok || value == "" || seen[name] {
			return ask, root, fmt.Sprintf("%q is unknown, given twice, or has no value", name)
		}
		*to, seen[name] = value, true
	}
	return ask, root, ""
}

// armsRefusal is why a gate cannot be asked for in these words, "" when it can.
func armsRefusal(ask armsAsk) string {
	switch {
	case !isDigits(ask.Sprint):
		return "--sprint <N> is required"
	case !armsStepForm.MatchString(ask.Step):
		return "--step <step file name>.md is required"
	}
	return ""
}

// armsRoot is a path from the project's root when it stands under it, else the path as it is.
func armsRoot(path, root string) string {
	if rest, ok := strings.CutPrefix(path, strings.TrimSuffix(root, "/")+"/"); ok && rest != "" {
		return rest
	}
	return path
}

// armsValues is what the rows' arguments are filled from. stories are absolute.
func armsValues(ask armsAsk, root string, stories []string) rowValues {
	v := rowValues{Named: map[string]string{"ROOT": root, "SPRINT": ask.Sprint, "STEP": ask.Step, "BASE": ask.Base,
		"SHA": ask.Sha, "TRANSCRIPT": ask.Transcript, "TRANSCRIPT_DIR": ask.TranscriptDir,
		"STATE": root + "/" + outDir, "WORKTREE": ask.Worktree, "REVIEW": ask.Review}}
	if len(ask.Series) > 0 {
		v.Named["SERIES"] = ask.Series[0]
	}
	for _, s := range stories {
		v.Stories = append(v.Stories, armsRoot(s, root))
	}
	return v
}

// armsCalls is the argument lists a row's rule runs with: one for each story when it asks for a story, one for
// each series when several are named, else one. none says the row asks for stories and there are none.
func armsCalls(args []string, v rowValues, stories, series []string) (calls [][]string, none bool, refused string) {
	each, name := []string{""}, ""
	switch {
	case asksFor(args, "STORY") || asksFor(args, "STORIES"):
		if len(stories) == 0 {
			return nil, true, ""
		}
		if asksFor(args, "STORY") {
			each, name = stories, "STORY"
		}
	case asksFor(args, "SERIES") && len(series) > 1:
		each, name = series, "SERIES"
	}
	for _, value := range each {
		at := v
		if name != "" {
			at = v.with(name, value)
		}
		words, why := fillWords(args, at)
		if why != "" {
			return nil, false, why
		}
		calls = append(calls, words)
	}
	return calls, false, ""
}

// armsNoStories is a row that asks for stories in a sprint that has none.
func armsNoStories(skips []string) answer {
	if contains(skips, skipNoStories) {
		return answer{Result: resSkip, Examined: "0", Evidence: "reason=" + skipNoStories, Message: "no story files"}
	}
	return answer{Result: resFail, Examined: "0", Evidence: "-", Message: "examined-nothing"}
}

var armsFileWord = regexp.MustCompile(`[^A-Za-z0-9_.-]`)

// armsFile is the name of the file that keeps run k of n of a row.
func armsFile(id string, k, n int) string {
	name := armsFileWord.ReplaceAllString(id, "_")
	if n > 1 {
		name += "." + strconv.Itoa(k)
	}
	return name + ".out"
}

// armsDisagrees is the checks on which the gate's judgment rows and the adjudicator's own set differ. A gate
// that holds only a part of its type's checks may lack some, never have more.
func armsDisagrees(g GateRows, expected []string) (ids []string) {
	have := map[string]bool{}
	for _, r := range g.Rows {
		if r.Kind == KindJudgment {
			have[r.ID] = true
			if !contains(expected, r.ID) {
				ids = append(ids, r.ID)
			}
		}
	}
	for _, id := range expected {
		if g.ID == g.Type && !have[id] {
			ids = append(ids, id)
		}
	}
	return ids
}

// armsWorklist is the rows an adjudicator judges, each with the lines of the gate file to read for it. All of them
// are ours: a check of the project's is a script's or the lead's.
func armsWorklist(rows []armsRow, plan record.GateslicePlanResult) (list []record.LookWorklistRow) {
	for _, r := range rows {
		if r.Kind != KindJudgment {
			continue
		}
		at := record.LookWorklistRow{Check: r.ID}
		for _, read := range plan.Reads {
			if contains(read.Checks, r.ID) {
				at.Offset, at.Limit = read.Offset, read.Limit
			}
		}
		list = append(list, at)
	}
	return list
}

// armsCount is how many rows came to a result.
func armsCount(rows []armsRow, result string) (n int) {
	for _, r := range rows {
		if r.Result == result {
			n++
		}
	}
	return n
}

// armsReused is a line for each check of the project's that got no row, for its number is that of a core row.
func armsReused(o armsOutcome) (lines []string) {
	for _, c := range o.Reused {
		instead, _ := checks.LayerOutOfBand(c.ID) // a core row never has a number of the project's range
		lines = append(lines, oneLine(fmt.Sprintf("NO-ROW check %s of %s has the number of a core check of this gate, so it got no row and nothing records it: call it %s or the next free one, for a project's own numbers start at %d and its own letters with %s",
			c.ID, base.ShownName(c.Entry), instead, checks.LayerBandFloor, checks.LayerBandAlphaPrefix)))
	}
	return lines
}

// armsLines is what a gate's first half prints: a line for each row, then a remedy for each that failed, or
// the rows the lead owes and the worklist, then the line that ends the run. rerun is the command that runs
// the gate again.
func armsLines(gate string, o armsOutcome, rerun string) (lines []string) {
	for _, r := range o.Rows {
		lines = append(lines, oneLine(fmt.Sprintf("%s%s %s examined=%s evidence=%s %s", record.LookGateResult, r.ID, r.Result, r.Examined, r.Evidence, r.Message)))
	}
	lines = append(lines, armsReused(o)...)
	lines = append(lines, o.Notes...)
	tally := fmt.Sprintf("pass=%d fail=%d skip=%d pending=%d", armsCount(o.Rows, resPass), armsCount(o.Rows, resFail),
		armsCount(o.Rows, resSkip), armsCount(o.Rows, resPending))
	if o.Exit != 0 {
		for _, r := range o.Rows {
			if r.Result == resFail {
				lines = append(lines, oneLine(fmt.Sprintf("%s%s take Check %s through gate-validation.md Gate Failure now, while no adjudicator runs (%s); then re-run %s",
					record.LookGateRemedy, r.ID, r.ID, r.Message, rerun)))
			}
		}
		return append(lines, fmt.Sprintf("%s%s arms FAIL nonce=- %s", record.LookGateRun, gate, tally))
	}
	owed := strings.Join(o.LeadRows, " ")
	if owed == "" {
		owed = "none"
	}
	lines = append(lines, "LEAD-ROWS: "+owed)
	if o.Worklist == "" {
		return append(lines, record.LookGateAdjudicate+"none", fmt.Sprintf("%s%s arms PASS nonce=%s %s", record.LookGateRun, gate, o.Nonce, tally))
	}
	return append(lines, record.LookGateAdjudicate+o.Worklist+" nonce="+o.Nonce,
		fmt.Sprintf("%s%s arms ADJUDICATE nonce=%s %s", record.LookGateRun, gate, o.Nonce, tally))
}
