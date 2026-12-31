package round

import (
	"fmt"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// BriefDispatch writes the brief of one dispatch and prints its path. Nothing is created for a brief that
// is refused: the out directory is made after the last refusal.
func BriefDispatch(w base.World, args []string) base.Result {
	a, why := briefParse(args, briefDispatchFlags, briefDispatchMany)
	if why != "" {
		fmt.Fprintf(w.Stderr, "%s: %s\n", BriefDispatchVerb, why)
		return base.Usage(w, BriefDispatchVerb)
	}
	ask := briefDispatchAsk{Role: a.get("--role"), Step: a.get("--step"), Shard: a.get("--shard"),
		Deliverable: a.get("--deliverable"), MarkStep: a.get("--mark-step"), Plan: a.get("--plan"), Fields: a.many["--field"],
		Engine: record.EngineDir(w)}
	path, no := briefDispatchWrite(w, ask, a.get("--out"), "--out")
	if no != nil {
		return briefEnd(w, BriefDispatchVerb, no)
	}
	fmt.Fprintln(w.Stdout, path)
	return briefDone(1, "")
}

// briefDispatchWrite renders one dispatch brief into an out directory inside the brief area and answers the
// brief's path as a prompt names it.
func briefDispatchWrite(w base.World, ask briefDispatchAsk, out, flag string) (path string, no *briefNo) {
	b, no := briefDispatchDecide(ask)
	if no != nil && no.Exit == 2 {
		return "", no
	}
	if out = briefTrimDir(out); out == "" {
		return "", briefCannot("%s is required", flag)
	}
	if no != nil {
		return "", no
	}
	place, no := briefPlaceOf(w)
	if no != nil {
		return "", no
	}
	shown, in, no := place.area(out)
	if no != nil {
		return "", no
	}
	if !in {
		return "", briefAreaNo(flag, out, place.root)
	}
	if no := briefWrite(w, out, []briefFile{{b.Name, b.Text}}); no != nil {
		return "", no
	}
	return shown + "/" + b.Name, nil
}
