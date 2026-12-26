package round

import (
	"fmt"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
	"ai-dlc/internal/shard"
)

// briefRound is one run of an adversary, repair or cross verb after its arguments were taken. Every
// directory is held twice: as the caller gave it, which the file calls take, and as a brief names it.
type briefRound struct {
	w     base.World
	place briefPlace
	verb  string
	kind  string // "review", "elicitation" or "repair"
	cross bool   // the repair's second run

	axis, sprint, artifact, pass string

	shardArg, shardDir string
	outArg, out        string
	outIn              bool // the out directory lies in the brief area
	subjArg, subjDir   string
	docArg, doc        string
	findArg, findDir   string

	roleAt, roleFile, roleName string
	sent                       bool

	mapName string
	rows    []briefMapRow
}

// briefRoundOpen takes the arguments every round verb shares, in the order their refusals are owed, and
// reads the map. It writes nothing.
func briefRoundOpen(w base.World, verb, kind string, cross bool, a briefArgs) (*briefRound, *briefNo) {
	r := &briefRound{w: w, verb: verb, kind: kind, cross: cross, axis: a.get("--axis"), sprint: a.get("--sprint"),
		artifact: a.get("--artifact"), pass: a.get("--pass")}
	repair := kind == "repair"
	if !briefAxis(r.axis) {
		return nil, briefCannot("--axis must be files, sections or subject")
	}
	if !briefDigits(r.sprint) {
		return nil, briefCannot("--sprint <N> is required and numeric")
	}
	switch {
	case r.axis == briefAxisSubject && kind == "elicitation":
		if r.pass != "elicitation" {
			return nil, briefCannot("--pass elicitation is required for an elicitation round on the subject axis")
		}
	case r.axis == briefAxisSubject && repair:
		if r.pass != "party" && r.pass != "elicitation" && !briefDigits(r.pass) {
			return nil, briefCannot("--pass <M>|party|elicitation is required on the subject axis (the subject join's own pass set)")
		}
	default:
		if !briefDigits(r.pass) {
			return nil, briefCannot("--pass <M> is required and numeric")
		}
	}
	r.shardArg, r.outArg = briefTrimDir(a.get("--shard-dir")), briefTrimDir(a.get("--out-dir"))
	if r.artifact == "" || r.shardArg == "" || r.outArg == "" {
		return nil, briefCannot("--artifact, --shard-dir and --out-dir are required")
	}
	var no *briefNo
	if r.place, no = briefPlaceOf(w); no != nil {
		return nil, no
	}
	if r.shardDir, no = r.place.shown(r.shardArg, false); no != nil {
		return nil, no
	}
	if !briefShardDirOK(r.shardDir, r.sprint, record.OutputName) {
		return nil, briefCannot("--shard-dir '%s' is not [<project root>/]%s/planning-artifacts/s%s/shards/<name>, the only shape the merge and the join read; pass the directory `%s %s <artifact path> <M> --sprint %s` printed, or for an elicitation or repair round a directory beside it", base.ShownName(r.shardArg), record.OutputName, r.sprint, briefProgram, shard.PartDirVerb, r.sprint)
	}
	if !repair && r.axis == briefAxisSubject {
		want, an := "requirements-p"+r.pass, "a"
		if kind == "elicitation" {
			want, an = "requirements-elicitation", "an"
		}
		if briefBase(r.shardDir) != want {
			return nil, briefRefuse(BriefRefusedShardDir, "--shard-dir '%s' is not named %s; the subject's merge reads %s %s round's shards from no other directory", base.ShownName(r.shardArg), want, an, kind)
		}
	}
	r.findArg = briefTrimDir(a.get("--findings-dir"))
	if repair {
		if r.findArg == "" || !briefIsDir(w, r.findArg) {
			return nil, briefCannot("--findings-dir DIR is required for a repair round; pass the directory holding <ordinal>.txt finding tokens per shard")
		}
		party := r.pass == "party"
		step, isParty := strings.CutSuffix(r.artifact, "-party")
		if r.axis != briefAxisSubject {
			party = isParty && step != ""
		}
		if !isParty {
			step = r.artifact
		}
		if party {
			if no := r.seatCheck(step); no != nil {
				return nil, no
			}
		}
	}
	r.mapName = a.get("--map")
	mapText, no := briefReadText(w, r.mapName, "--map")
	if no != nil {
		return nil, no
	}
	role := "adversary"
	if repair {
		role = WaitRemediatorSeat
	}
	given := a.get("--role-file") != ""
	r.roleFile = briefRolesDir + role + ".md"
	r.roleAt = r.place.fromRoot(r.roleFile)
	if given {
		r.roleAt = a.get("--role-file")
		if r.roleFile, no = r.place.shown(r.roleAt, true); no != nil {
			return nil, no
		}
	}
	r.roleName = strings.TrimSuffix(briefBase(r.roleFile), ".md")
	if repair {
		if r.findDir, no = r.place.shown(briefTrimDir(r.findArg), false); no != nil {
			return nil, no
		}
	}
	switch r.axis {
	case briefAxisFiles:
		r.subjArg = a.get("--subject-dir")
		if r.subjArg == "" || !briefIsDir(w, r.subjArg) {
			return nil, briefCannot("--subject-dir DIR is required on the files axis; pass the directory the map's basenames live in (stories/)")
		}
		if r.subjDir, no = r.place.shown(r.subjArg, false); no != nil {
			return nil, no
		}
	case briefAxisSections:
		r.docArg = a.get("--doc")
		if r.docArg == "" || !briefIsFile(w, r.docArg) {
			return nil, briefCannot("--doc FILE is required on the sections axis; pass the document the map was partitioned from")
		}
		if r.doc, no = r.place.shown(r.docArg, true); no != nil {
			return nil, no
		}
	}
	if r.out, r.outIn, no = r.place.area(r.outArg); no != nil {
		return nil, no
	}
	if r.axis == briefAxisSubject && !cross && !r.outIn {
		return nil, briefAreaNo("--out-dir", r.outArg, r.place.root)
	}
	if !cross {
		r.sent = briefRoleSent(w, r.place, r.roleFile, r.roleName, given)
	}
	if r.rows, no = briefMapRows(mapText, r.axis, r.mapName); no != nil {
		return nil, no
	}
	return r, nil
}

// seatCheck is the seat-record check of a party repair, made before anything is written: every sharded seat
// of the round's step must have its spawn row. The step is the word the cited seat files' markers carry,
// when a seat file of that step exists, and otherwise the one given. A citation on a last line with no line end adds
// its step and does not stand for the one given: that one is checked too. A refusal refuses the run with the
// join's own lines. What this function cannot list, read or take, and a fault the join's own check of a step
// reports, stop the run too: seats that could not be checked are not taken for checked ones. A round that check
// skips is a note.
func (r *briefRound) seatCheck(given string) *briefNo {
	w := r.w
	state, ok := briefStateDir(r.shardDir)
	if !ok {
		return briefCannot("--shard-dir '%s' names no state directory, so the seat records of this party repair cannot be found", base.ShownName(r.shardArg))
	}
	// The seat records lie under s<N> with N as the join writes it; a sprint spelled any other way would be
	// looked for in another directory than the one its seats are in.
	sprint, err := strconv.Atoi(r.sprint)
	if err != nil || strconv.Itoa(sprint) != r.sprint {
		return briefCannot("--sprint '%s' is not a sprint number as the seat records' directory names it (digits, no leading zero); the seat records of this party repair cannot be checked under it", r.sprint)
	}
	seatDir := state + "/" + joinSeatParty + "/s" + r.sprint
	at := r.place.fromRoot(seatDir)
	var cited []string
	seen := map[string]bool{}
	whole := map[string]bool{} // cited on a line that has its line end
	names, err := w.FS.ReadDir(r.findArg)
	if err != nil {
		return briefCannot("cannot list --findings-dir %s: %v", base.ShownName(r.findArg), err)
	}
	for _, n := range names {
		if !strings.HasSuffix(n, ".txt") || strings.HasPrefix(n, ".") {
			continue
		}
		if there, no := briefLook(w, r.findArg+"/"+n); no != nil {
			return no
		} else if !there {
			continue
		}
		text, no := briefReadIfAny(w, r.findArg+"/"+n, "the findings file")
		if no != nil {
			return no
		}
		for _, k := range briefSeatCited(text[:strings.LastIndexByte(text, '\n')+1]) {
			whole[k] = true
		}
		for _, k := range briefSeatCited(text) {
			if seen[k] {
				continue
			}
			if there, no := briefLook(w, at+"/"+k); no != nil {
				return no
			} else if there {
				seen[k] = true
				cited = append(cited, k)
			}
		}
	}
	var steps []string
	settled := false
	for _, k := range cited {
		data, err := w.FS.ReadFile(at + "/" + k)
		if err != nil {
			return briefCannot("cannot read the seat file %s: %v", base.ShownName(at+"/"+k), err)
		}
		word, marked := JoinSeatMarked(data)
		if !marked || !briefLowerWord(word) {
			continue
		}
		if briefHas(steps, word) {
			settled = settled || whole[k]
			continue
		}
		seats, err := w.FS.ReadDir(at)
		if err != nil {
			return briefCannot("cannot list the seat directory %s: %v", base.ShownName(at), err)
		}
		for _, f := range seats {
			if !strings.HasPrefix(f, word+"-") || !strings.HasSuffix(f, ".md") {
				continue
			}
			// The first seat file of the step, in name order, decides.
			if there, no := briefLook(w, at+"/"+f); no != nil {
				return no
			} else if there {
				steps = append(steps, word)
				settled = settled || whole[k]
			}
			break
		}
	}
	if !settled && !briefHas(steps, given) {
		steps = append(steps, given)
	}
	// A record the check joins the seats to that is there and cannot be read is no verdict to go on without:
	// the repair is not written until it can be read.
	for _, rec := range []string{w.Root + "/" + joinSeatRulebook, r.place.fromRoot(state) + "/spawn-ledger" + ".jsonl"} {
		if _, _, err := joinSeatRead(w, rec); err != nil {
			return briefCannot("%s is there and cannot be read (%v), so the seat records of this party repair cannot be checked; no brief was written", base.ShownName(rec), err)
		}
	}
	// Every step is judged by its name before the seats of any are looked at.
	for _, step := range steps {
		if !joinSeatStep(step) {
			return briefRefuse(BriefRefusedSeatRows, "the party repair's step '%s' is not a step name (letters, digits, _ and -), so the join can check no seat of it; no brief was written. Pass --artifact <step>-party with the step the seats were dispatched for", base.ShownName(step))
		}
	}
	for _, step := range steps {
		a := JoinSeatRound(w, step, sprint, state)
		for _, s := range a.Skips {
			fmt.Fprintln(w.Stderr, joinTold("NOTE: "+s))
		}
		if a.Fault != "" {
			return briefCannot("the seat records of step %s could not be checked (%s); no brief was written", step, joinTold(a.Fault))
		}
		if len(a.Refusals) > 0 {
			for _, s := range a.Refusals {
				fmt.Fprintln(w.Stderr, joinTold("REFUSED: "+s))
			}
			return briefRefuse(BriefRefusedSeatRows, "the party repair of %s (sprint %s) has a seat the join would refuse; no brief was written. Re-dispatch the unrecorded seats as role-bound Agent spawns, then generate the repair briefs", strings.Join(steps, " "), r.sprint)
		}
	}
	return nil
}

func briefHas(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// write makes the out directory and writes the run's files, after the last refusal.
func (r *briefRound) write(files []briefFile) *briefNo {
	return briefWrite(r.w, r.outArg, files)
}
