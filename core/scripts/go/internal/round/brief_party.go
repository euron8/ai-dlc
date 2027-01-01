package round

import (
	"fmt"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
	"ai-dlc/internal/shard"
)

// briefMembersFile is the file in the out directory that lists a party round's members: seat, brief and
// deliverable, tab-separated, in dispatch order.
const briefMembersFile = "members.tsv"

// BriefParty writes the briefs of one party round: for each seat a cross member and one member a part, the
// members list and the command that waits on them; it prints that command and a dispatch prompt for each
// member. Every refusal is judged before the first write.
func BriefParty(w base.World, args []string) base.Result {
	a, why := briefParse(args, briefPartyFlags, nil)
	if why != "" {
		fmt.Fprintf(w.Stderr, "%s: %s\n", BriefPartyVerb, why)
		return base.Usage(w, BriefPartyVerb)
	}
	in, outArg, out, no := briefPartyOpen(w, a)
	if no != nil {
		return briefEnd(w, BriefPartyVerb, no)
	}
	members, no := briefPartyBriefs(in)
	if no != nil {
		return briefEnd(w, BriefPartyVerb, no)
	}
	words := []string{WaitCompleteFlag, WaitSinceFlag, a.get("--since")}
	list, prompts := "", ""
	var files []briefFile
	for _, m := range members {
		path := out + "/" + m.Name
		words = append(words, m.Deliverable)
		list += m.Seat + "\t" + path + "\t" + m.Deliverable + "\n"
		prompts += briefPartyPrompt(path, !in.Bound[m.Seat], m.Seat)
		files = append(files, briefFile{m.Name, m.Text + "\n"})
	}
	join := WaitCommand(WaitVerb, words...)
	files = append([]briefFile{{briefMembersFile, list}}, files...)
	files = append(files, briefFile{briefJoinFile, join + "\n"})
	// The record of the round's start set is written before the briefs, so a run that cannot write it writes none.
	if in.Axis == briefAxisFiles {
		if no := briefPartyRecord(w, in, a.get("--subject-dir")); no != nil {
			return briefEnd(w, BriefPartyVerb, no)
		}
	}
	if no := briefWrite(w, outArg, files); no != nil {
		return briefEnd(w, BriefPartyVerb, no)
	}
	fmt.Fprintf(w.Stdout, "%s: wrote %d party brief(s), %s and %s under %s\n", BriefPartyVerb, len(members), briefMembersFile, briefJoinFile, base.ShownName(out))
	fmt.Fprintf(w.Stdout, "join: %s\n", join)
	fmt.Fprintf(w.Stdout, "dispatch prompts, one per member in %s order:\n", briefMembersFile)
	fmt.Fprint(w.Stdout, prompts)
	return briefDone(len(members), "")
}

// briefPartyRecord writes the cover record of a files-axis round from the subject directory itself.
func briefPartyRecord(w base.World, in briefPartyIn, subjectDir string) *briefNo {
	place, no := briefPlaceOf(w)
	if no != nil {
		return no
	}
	r := coverRound{state: place.root + "/" + record.OutputName, sprint: in.Sprint, word: in.Step, seats: coverSeats(in.Step, in.Seats)}
	plan, err := coverPlanned(w, r, subjectDir)
	if err == nil {
		err = plan.put(w)
	}
	if err != nil {
		return briefCannot("the cover record of the round was not written: %v. Repair what that names, then run this again; no brief was written", base.ShownName(err.Error()))
	}
	return nil
}

// briefPartyOpen takes a party round's arguments, in the order their refusals are owed, and reads its
// inputs. It writes nothing.
func briefPartyOpen(w base.World, a briefArgs) (in briefPartyIn, outArg, out string, no *briefNo) {
	fail := func(no *briefNo) (briefPartyIn, string, string, *briefNo) { return briefPartyIn{}, "", "", no }
	in = briefPartyIn{Axis: a.get("--axis"), Sprint: a.get("--sprint"), Step: a.get("--step"), MapName: a.get("--map"), Bound: map[string]bool{}, Engine: record.EngineDir(w)}
	if !briefAxis(in.Axis) {
		return fail(briefCannot("--axis must be files, sections or subject"))
	}
	if !briefDigits(in.Sprint) {
		return fail(briefCannot("--sprint <N> is required and numeric"))
	}
	if !briefLowerWord(in.Step) {
		return fail(briefCannot("--step <step-word> is required: lower-case letters, digits and '-', the step prefix of every deliverable"))
	}
	seats, why := briefSeats(a.get("--seats"))
	if why != "" {
		return fail(briefCannot("%s", why))
	}
	in.Seats = seats
	mapText, no := briefReadText(w, in.MapName, "--map")
	if no != nil {
		return fail(no)
	}
	if a.get("--cited-paths") == "" {
		return fail(briefCannot("--cited-paths FILE is required and non-empty: the whole output of one `%s %s <every subject file>` run", briefProgram, briefCiteResolve))
	}
	cited, no := briefReadText(w, a.get("--cited-paths"), "--cited-paths")
	if no != nil {
		return fail(no)
	}
	if cited == "" {
		return fail(briefCannot("--cited-paths FILE is required and non-empty: the whole output of one `%s %s <every subject file>` run", briefProgram, briefCiteResolve))
	}
	in.Cited = briefTrimEnd(cited)
	if f := a.get("--focus"); f != "" {
		focus, no := briefReadText(w, f, "--focus")
		if no != nil {
			return fail(no)
		}
		in.Focus = briefTrimEnd(focus)
	}
	since := a.get("--since")
	if since == "" || since[0] == '-' || briefHasSpace(since) {
		return fail(briefCannot("--since <round epoch> is required (one word that opens with no '-', the epoch recorded before wave 1)"))
	}
	outArg = briefTrimDir(a.get("--out-dir"))
	if outArg == "" {
		return fail(briefCannot("--out-dir DIR is required"))
	}
	place, no := briefPlaceOf(w)
	if no != nil {
		return fail(no)
	}
	switch in.Axis {
	case briefAxisFiles:
		d := a.get("--subject-dir")
		if d == "" || !briefIsDir(w, d) {
			return fail(briefCannot("--subject-dir DIR is required on the files axis; pass the directory the map's basenames live in (stories/)"))
		}
		if in.SubjectDir, no = place.shown(d, false); no != nil {
			return fail(no)
		}
	case briefAxisSections:
		d := a.get("--doc")
		if d == "" || !briefIsFile(w, d) {
			return fail(briefCannot("--doc FILE is required on the sections axis; pass the document the map was partitioned from"))
		}
		if in.Doc, no = place.shown(d, true); no != nil {
			return fail(no)
		}
	}
	out, inArea, no := place.area(outArg)
	if no != nil {
		return fail(no)
	}
	if !inArea {
		return fail(briefAreaNo("--out-dir", outArg, place.root))
	}
	if in.Rows, no = briefMapRows(mapText, in.Axis, in.MapName); no != nil {
		return fail(no)
	}
	if no := briefPartyCover(in.Rows, in.MapName); no != nil {
		return fail(no)
	}
	in.MapText = briefTrimEnd(mapText)
	in.SeatDir = record.OutputName + "/" + joinSeatParty + "/s" + in.Sprint
	for _, s := range seats {
		in.Bound[s] = briefDefinitionCurrent(w, s)
	}
	return in, outArg, out, nil
}

// briefCiteResolve is the verb whose whole output a party round's cited-paths file holds.
const briefCiteResolve = shard.CiteResolveVerb
