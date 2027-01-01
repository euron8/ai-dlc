package round

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/prov"
	"ai-dlc/internal/record"
)

// OwedVerb is the row of the planning, story and sprint-review gates that derives the seat files a step's party
// round owes and fails when one is absent.
const OwedVerb = "round seats-owed"

const owedUsage = "--sprint <N> --step <step file name>.md"

// owedRuleWord is the rule word of every finding of the verb.
const owedRuleWord = "seats-owed"

// owedImpactFile is the file of a sprint the fast track of the architecture step is declared in.
const owedImpactFile = "architecture-impact.md"

func init() { base.Register(base.Verb{Name: OwedVerb, Usage: owedUsage, Run: SeatsOwed}) }

// owedRun is one call of the verb.
type owedRun struct {
	w             base.World
	sprint, state string // state is the state directory
	seatDir       string
}

// SeatsOwed judges the party rounds the gate of one step owes. Exit 0: every owed seat file is there and finished,
// or the row skips; 1 a finding, or an intensity or route that cannot be told; 2 usage, a step with no row, or
// something that could not be read.
func SeatsOwed(w base.World, args []string) base.Result {
	var sprint, step string
	for i := 0; i < len(args); i += 2 {
		var to *string
		switch args[i] {
		case "--sprint":
			to = &sprint
		case "--step":
			to = &step
		}
		if to == nil || *to != "" || i+1 >= len(args) || args[i+1] == "" {
			return base.Usage(w, OwedVerb)
		}
		*to = args[i+1]
	}
	if !joinSeatDigits(sprint) || step == "" {
		return base.Usage(w, OwedVerb)
	}
	row, ok := owedStepNamed(step)
	if !ok {
		return owedCannot(w, "no row of the program says whether the step "+base.ShownName(step)+" owes a party round, so the gate cannot tell")
	}
	if row.NoParty {
		return owedSkip(w, OwedSkipNoParty, "the step "+step+" runs no party round")
	}
	state := record.OutputDir(w)
	if phys, err := base.PhysicalPath(w.FS, w.Cwd, state); err == nil {
		state = phys
	} else if !base.NothingThere(err) {
		return owedCannot(w, "the state directory "+state+" cannot be resolved: "+err.Error())
	}
	o := &owedRun{w: w, sprint: sprint, state: state, seatDir: state + "/" + joinSeatParty + "/s" + sprint}

	rounds, skips, res := o.owed(row)
	if res != nil {
		return *res
	}
	var refusals, passed []string
	files, reason := 0, ""
	for _, s := range skips {
		owedSay(w.Stdout, OwedVerb+": NOTE not owed: ", s.text)
		reason = s.reason
	}
	for _, r := range rounds {
		n, bad, preAdoption, res := o.judge(r)
		switch {
		case res != nil:
			return *res
		case preAdoption != "":
			owedSay(w.Stdout, OwedVerb+": NOTE not judged: the party round '", r.Word, "': ", preAdoption)
			reason = OwedSkipPreAdoption
		case len(bad) > 0:
			refusals = append(refusals, bad...)
		default:
			files += n
			passed = append(passed, fmt.Sprintf("'%s' %d seat file(s)", r.Word, n))
		}
	}
	if len(refusals) > 0 {
		out := base.Result{Exit: 1}
		for _, f := range refusals {
			out.Findings = append(out.Findings, base.Finding{Rule: owedRuleWord, Path: step, Text: f})
		}
		return out
	}
	if files == 0 {
		return owedSkip(w, reason, "no party round of the step "+step+" is judged in sprint "+sprint)
	}
	owedSay(w.Stdout, OwedVerb+": PASS every owed seat file of sprint ", sprint, " is there and finished: ", strings.Join(passed, ", "))
	return base.Result{Values: map[string]string{"examined": strconv.Itoa(files)}}
}

// owedSay is the one write of this verb. head is text the program owns, printed as it is; a path never goes into it.
// Each value is a name or a path from outside the program and is quoted when it would not print on one line. The line
// end is the writer's, so no caller can forget it either.
func owedSay(out io.Writer, head string, values ...string) {
	line := head
	for _, v := range values {
		line += base.ShownLine(v)
	}
	fmt.Fprintf(out, "%s\n", line)
}

func owedCannot(w base.World, why string) base.Result {
	owedSay(w.Stderr, OwedVerb+": ", why)
	return base.Result{Exit: 2}
}

// owedRefuse names something to fix.
func owedRefuse(w base.World, why string) base.Result {
	owedSay(w.Stderr, OwedVerb+": ", why)
	return base.Result{Exit: 1}
}

func owedSkip(w base.World, reason, why string) base.Result {
	owedSay(w.Stdout, OwedVerb+": SKIP ", reason, " -- ", why)
	return base.Result{Status: "SKIP", Reason: reason}
}

type owedNot struct{ reason, text string }

// owed is the rounds the step's gate owes, and why each other one of them is not owed. Intensity and route are
// read only where they change the answer.
func (o *owedRun) owed(row OwedStep) (rounds []OwedStep, skips []owedNot, stop *base.Result) {
	if row.Always {
		return []OwedStep{row}, nil, nil
	}
	refuse := func(res base.Result) ([]OwedStep, []owedNot, *base.Result) { return nil, nil, &res }
	run := &convRun{w: o.w}
	plan, err := run.convElicPlanRead(o.state+"/planning-artifacts/s"+o.sprint, o.sprint)
	switch {
	case err != nil:
		return refuse(owedCannot(o.w, "the validation_intensity of sprint "+o.sprint+" cannot be read: "+err.Error()))
	case plan.Odd != "":
		return refuse(owedRefuse(o.w, convElicOddFinding(o.sprint, plan.Odd)))
	case !convElicKnown(plan.Intensity):
		return refuse(owedRefuse(o.w, fmt.Sprintf("neither the snapshot nor a sprint status records a validation_intensity for sprint %s that is one of the four, so what the gate of %s owes cannot be told. Record it with `%s --set validation_intensity <value> '%s'`",
			o.sprint, row.Step, base.Command(record.SnapshotUpdateVerb), record.SnapshotSectionSprint)))
	}
	if plan.Intensity == "lightweight" {
		why := "the party round '" + row.Word + "' at validation_intensity lightweight"
		if row.Step == "architecture.md" {
			why += ". The Step 2 assessment (NO CHANGES NEEDED) was not checked"
		}
		return nil, []owedNot{{OwedSkipLightweight, why}}, nil
	}
	if row.Step != "architecture.md" {
		return []OwedStep{row}, nil, nil
	}
	if !plan.Current || plan.Variant == "" {
		return refuse(owedRefuse(o.w, "the pipeline snapshot does not record the pipeline_variant of sprint "+o.sprint+", so whether its architecture gate owes the requirements round cannot be told"))
	}
	impact := o.state + "/planning-artifacts/s" + o.sprint + "/" + owedImpactFile
	data, err := o.w.FS.ReadFile(impact)
	switch {
	case err != nil && !errors.Is(err, fs.ErrNotExist):
		return refuse(owedCannot(o.w, impact+" cannot be read: "+err.Error()))
	case err == nil && FastTrackNone(data):
		skips = append(skips, owedNot{OwedSkipFastTrack, "the party round 'architecture': every architecture_impact line of " + impact + " reads none. The Step 2 assessment (NO CHANGES NEEDED) was not checked"})
	default:
		rounds = append(rounds, row)
	}
	if plan.Variant == "carry-over" {
		req, _ := owedStepNamed("requirements.md")
		rounds = append(rounds, req)
	}
	return rounds, skips, nil
}

// judge judges one owed round: the number of seat files it owes, its findings, or why it is from before the row.
func (o *owedRun) judge(step OwedStep) (files int, refusals []string, preAdoption string, stop *base.Result) {
	cannot := func(why string) (int, []string, string, *base.Result) {
		res := owedCannot(o.w, why)
		return 0, nil, "", &res
	}
	names, fault := joinSeatNames(o.w, o.seatDir)
	if fault != "" {
		return cannot(fault)
	}
	in := owedRound{Step: step, Dir: o.seatDir, Marks: map[string]owedMark{}, Rows: map[string]string{}}
	in.Whole, in.Parts = owedPresent(step, joinSeatShown(names))
	present := append(append([]string{}, in.Whole...), in.Parts...)
	if len(present) == 0 {
		// A round from before the row may stand under the step file's name. That is asked only to leave it unjudged.
		if old := step; strings.TrimSuffix(step.Step, ".md") != step.Word {
			old.Word = strings.TrimSuffix(step.Step, ".md")
			whole, parts := owedPresent(old, joinSeatShown(names))
			if files := append(whole, parts...); len(files) > 0 {
				why, fault := o.preAdoption(files)
				if fault != "" {
					return cannot(fault)
				}
				if why != "" {
					return 0, nil, why, nil
				}
			}
		}
		return 0, []string{"the party round '" + step.Word + "': no seat file of it stands in " + o.seatDir + "; the step owes one for each of " + strings.Join(step.Seats, ", ")}, "", nil
	}
	why, fault := o.preAdoption(present)
	if fault != "" {
		return cannot(fault)
	}
	if why != "" {
		return 0, nil, why, nil
	}
	for _, n := range present {
		data, err := o.w.FS.ReadFile(o.seatDir + "/" + n)
		if err != nil {
			return cannot(joinSeatUnread("seat file "+o.seatDir+"/"+n, err))
		}
		in.Marks[n] = owedMarkOf(data)
	}
	if len(in.Parts) > 0 {
		if fault := o.spawnRows(in.Rows); fault != "" {
			return cannot(fault)
		}
	}
	if step.Axis == OwedFiles {
		// The story files give the count of a sharded round that records none, and say which recorded stories the
		// sprint still holds.
		if in.Stories, fault = o.stories(); fault != "" {
			if len(in.Parts) > 0 && len(in.Whole) == 0 && owedStated(in) == 0 {
				return cannot(fault)
			}
			in.Unread = true
			owedSay(o.w.Stdout, OwedVerb+": NOTE the party round '", step.Word, "': the story files could not be read and were not compared: ", fault)
		}
	}
	files, refusals, note := owedSeatsJudge(in)
	// A round that mixes sharded and unsharded files is refused as that and nothing more.
	if step.Axis == OwedFiles && (len(in.Whole) == 0 || len(in.Parts) == 0) {
		bad, covered, recorded, res := o.coverage(in)
		if res != nil {
			return 0, nil, "", res
		}
		refusals = append(refusals, bad...)
		if recorded {
			note = covered
		}
	}
	if note != "" {
		owedSay(o.w.Stdout, OwedVerb+": NOTE the party round '", step.Word, "': ", note)
	}
	if len(in.Whole) > 0 && len(in.Parts) == 0 {
		bad, res := o.roundRecord(step)
		if res != nil {
			return 0, nil, "", res
		}
		refusals = append(refusals, bad...)
	}
	return files, refusals, "", nil
}

// coverage judges a round on the files axis over its cover record. recorded says that a record stands: with none the
// round is noted, never failed, and the records of the round keep their own note.
func (o *owedRun) coverage(in owedRound) (refusals []string, note string, recorded bool, stop *base.Result) {
	cannot := func(why string) ([]string, string, bool, *base.Result) {
		res := owedCannot(o.w, why)
		return nil, "", false, &res
	}
	path := o.seatDir + "/" + coverFileName(in.Step.Word)
	data, there, err := joinSeatRead(o.w, path)
	if err != nil {
		return cannot(joinSeatUnread("cover record "+path, err))
	}
	if !there {
		owedSay(o.w.Stdout, OwedVerb+": NOTE the party round '", in.Step.Word, "': no cover record stands, so its coverage was not judged")
		return nil, "", false, nil
	}
	names, why := coverParse(data)
	if why != "" {
		return cannot("the cover record " + path + " is malformed: " + why + "; commit and delete the round's seat files and its round record and run it again: the next writer replaces the malformed record")
	}
	if len(names) == 0 {
		return []string{"the party round '" + in.Step.Word + "': the cover record " + path + " names no story, so its coverage cannot be judged; re-run the round under the current engine: commit and delete its seat files and round record, and run it again"}, "", true, nil
	}
	refusals, note = coverJudge(in, names)
	return refusals, note, true, nil
}

// stories is the names of the sprint's story files.
func (o *owedRun) stories() (names []string, fault string) {
	place, err := record.StoriesDeclared(o.w)
	if err != nil {
		return nil, "the declared stories directory: " + err.Error()
	}
	dir := o.w.Root + "/" + place.Dir(o.sprint)
	entries, _, err := (&convRun{w: o.w}).convElicRead(dir, false)
	if err != nil {
		return nil, "the stories directory " + dir + " cannot be read: " + err.Error()
	}
	for _, f := range entries {
		if f.shard() {
			names = append(names, f.Name)
		}
	}
	return names, ""
}

// spawnRows puts the shard of the newest role-bound row that names each seat file of the sprint into rows.
func (o *owedRun) spawnRows(rows map[string]string) (fault string) {
	ledger := o.state + "/spawn-ledger" + ".jsonl"
	data, there, err := joinSeatRead(o.w, ledger)
	if err != nil {
		return joinSeatUnread("spawn ledger "+ledger, err)
	}
	if !there {
		return ""
	}
	spawned, damaged := record.SpawnParse(data)
	if damaged > 0 {
		return "the spawn ledger " + ledger + " holds " + strconv.Itoa(damaged) + " line(s) that are not a JSON object"
	}
	for _, r := range spawned {
		name, ok := strings.CutPrefix(JoinSeatTail(r.MarkFile), "s"+o.sprint+"/")
		if ok && r.RoleContractCited {
			rows[name] = r.Shard
		}
	}
	return ""
}

// preAdoption says why the seat files are from before the row, "" when they are judged: every one is committed,
// clean, and last changed before the sentence that installs the row was committed. A rulebook without the sentence
// installs no row. Where the install cannot be dated, a shallow clone or a sentence no commit introduces, files
// that stand as committed are not judged. A file that is not committed or not clean is always judged.
func (o *owedRun) preAdoption(files []string) (why, fault string) {
	rulebook := o.w.Root + "/" + joinSeatRulebook
	text, there, err := joinSeatRead(o.w, rulebook)
	if err != nil {
		return "", joinSeatUnread("rulebook "+rulebook, err)
	}
	if !there || !bytes.Contains(text, []byte(owedToken)) {
		return "the installed " + rulebook + " does not carry the sentence that installs this row", ""
	}
	w, since, fault := joinSeatSince(o.w, owedToken)
	if fault != "" || !since.History {
		return "", fault
	}
	sha, at, why := since.SHA, since.At, "every seat file of it is committed, clean, and last changed before this row was installed"
	if !since.Dated {
		sha, at = "", math.MaxInt64
		why = "no commit dates the install of this row (a shallow clone, or a rulebook sentence no commit introduces), and every seat file of it is committed and clean"
	}
	era, fault := joinSeatRoundEra(w, o.seatDir, files, sha, at)
	if fault != "" || era != joinSeatLegacy {
		return "", fault
	}
	return why, ""
}

// roundRecord judges the file an unsharded round's provenance block goes into.
func (o *owedRun) roundRecord(step OwedStep) (refusals []string, stop *base.Result) {
	path := o.seatDir + "/" + step.Word + "-round.md"
	bad := func(why string) []string {
		return []string{"the party round '" + step.Word + "': the round record " + path + " " + why}
	}
	data, there, err := joinSeatRead(o.w, path)
	if err != nil {
		res := owedCannot(o.w, joinSeatUnread("round record "+path, err))
		return nil, &res
	}
	if !there {
		return bad("is missing; an unsharded round's " + prov.Marker + " block is written there"), nil
	}
	sink := o.w
	var out, said bytes.Buffer
	sink.Stdout, sink.Stderr = &out, &said
	switch got := prov.Check(sink, []string{path, "--require-skill", "bmad-party-mode"}); got.Exit {
	case 0:
	case 1:
		var why []string
		for _, f := range got.Findings {
			why = append(why, f.Text)
		}
		return bad("does not hold: " + strings.Join(why, "; ")), nil
	default:
		res := owedCannot(o.w, "the block of "+path+" cannot be checked: "+strings.TrimRight(said.String(), "\n"))
		return nil, &res
	}
	s, err := prov.LoadSchema(o.w)
	if err != nil {
		res := owedCannot(o.w, err.Error())
		return nil, &res
	}
	text, ok := prov.Text(data)
	if !ok {
		res := owedCannot(o.w, path+" is not UTF-8 text")
		return nil, &res
	}
	for _, b := range prov.Blocks(s, text) {
		if f, _, ok := prov.Fields(s, b.Body); ok && f.Get("skill") == "bmad-party-mode" && f.Get("mode") == "subagent" && f.Get("lead_role") == step.Step {
			return nil, nil
		}
	}
	return bad("holds no bmad-party-mode block with `mode: subagent` and `lead_role: " + step.Step + "`"), nil
}
