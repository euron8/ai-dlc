package round

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// briefSingleShard is the shard line of a repair one remediator makes alone.
const briefSingleShard = "none (serial-document)"

// BriefSingle writes the brief of a repair one remediator makes alone, as a dispatch brief, and prints its
// dispatch prompt.
func BriefSingle(w base.World, args []string) base.Result {
	a, why := briefParse(args, briefSingleFlags, briefSingleMany)
	if why != "" {
		fmt.Fprintf(w.Stderr, "%s: %s\n", BriefSingleVerb, why)
		return base.Usage(w, BriefSingleVerb)
	}
	path, size, sent, roleFile, roleName, no := briefSingleWrite(w, a)
	if no != nil {
		return briefEnd(w, BriefSingleVerb, no)
	}
	fmt.Fprint(w.Stdout, briefPrompt(path, size, true, sent, roleFile, roleName))
	return briefDone(1, "")
}

// briefSingleRecord refuses a deliverable that is no serial repair record of the pass.
func briefSingleRecord(deliverable, pass string) *briefNo {
	switch {
	case strings.Contains("/"+deliverable, "/shards/"):
		return briefRefuse(BriefRefusedDeliverable, "--deliverable '%s' is a shard part, not the serial repair record", base.ShownName(deliverable))
	case !strings.HasSuffix("/"+deliverable, "-repair-p"+pass+".md"):
		return briefRefuse(BriefRefusedDeliverable, "--deliverable '%s' is not a serial repair record <dir>/<artifact>-repair-p%s.md", base.ShownName(deliverable), pass)
	}
	return nil
}

func briefSingleWrite(w base.World, a briefArgs) (path string, size int, sent bool, roleFile, roleName string, no *briefNo) {
	fail := func(no *briefNo) (string, int, bool, string, string, *briefNo) { return "", 0, false, "", "", no }
	sprint, artifact, pass, out := a.get("--sprint"), a.get("--artifact"), a.get("--pass"), briefTrimDir(a.get("--out-dir"))
	if sprint == "" || artifact == "" || pass == "" || out == "" {
		return fail(briefCannot("--sprint, --artifact, --pass and --out-dir are required"))
	}
	if !briefDigits(sprint) || !briefDigits(pass) {
		return fail(briefCannot("--sprint and --pass are numeric"))
	}
	place, no := briefPlaceOf(w)
	if no != nil {
		return fail(no)
	}
	deliverable := a.get("--deliverable")
	if no := briefSingleRecord(deliverable, pass); no != nil {
		return fail(no)
	}
	if deliverable, no = place.shown(deliverable, true); no != nil {
		return fail(no)
	}
	// Judged again as the brief spells it: an argument taken from a shard directory does not name that directory.
	if no := briefSingleRecord(deliverable, pass); no != nil {
		return fail(no)
	}
	findFile := a.get("--findings")
	if findFile == "" {
		return fail(briefCannot("--findings FILE (one finding token per line) is required and non-empty"))
	}
	finds, no := briefReadText(w, findFile, "--findings")
	if no != nil {
		return fail(no)
	}
	if finds == "" {
		return fail(briefCannot("--findings FILE (one finding token per line) is required and non-empty"))
	}
	if len(a.many["--subject"]) == 0 {
		return fail(briefCannot("--subject PATH is required"))
	}
	given := a.get("--role-file") != ""
	roleFile = briefRolesDir + WaitRemediatorSeat + ".md"
	if given {
		if roleFile, no = place.shown(a.get("--role-file"), true); no != nil {
			return fail(no)
		}
	}
	roleName = strings.TrimSuffix(briefBase(roleFile), ".md")
	var subjects, render []string
	prd := false
	for _, s := range a.many["--subject"] {
		if s == "" || strings.ContainsAny(s, "\n\r") {
			return fail(briefCannot("--subject takes one path"))
		}
		if s, no = place.shown(s, true); no != nil {
			return fail(no)
		}
		subjects = append(subjects, s)
		switch {
		case strings.HasSuffix("/"+s, "/SPEC.md"):
			d := strings.TrimSuffix(strings.TrimSuffix(s, "SPEC.md"), "/")
			if d == "" {
				d = "."
			}
			there, no := briefLook(w, place.at(d+"/"+record.JoinMemlogName))
			if no != nil {
				return fail(no)
			}
			if there {
				render = append(render, briefRenderClause(d, pass, WaitMarkRepairVerb))
			}
		case strings.HasSuffix("/"+s, "/prd.md"):
			prd = true
		}
	}
	var tokens []string
	for _, l := range briefLines(finds) {
		if l != "" {
			tokens = append(tokens, l)
		}
	}
	fields := []string{
		"role=" + roleName,
		"task=You are the single remediator of the AI/DLC " + artifact + " repair (sprint " + sprint + ", pass " + pass + ")." + briefRoleFirst(roleFile),
		"subject=" + strings.Join(subjects, ", "),
		"findings=" + strings.Join(tokens, "; ") + " (apply ALL; read each finding's full text in its source file, in `offset`/`limit` chunks of at most 16 KB, halving the limit when one is refused for size; the token is `<file>#<id>`)",
	}
	if len(render) > 0 {
		fields = append(fields, "render="+strings.Join(render, " "))
	}
	if prd {
		fields = append(fields, "cap="+briefCapClause(len(render) > 0))
	}
	fields = append(fields, "edit=Edit the subject with Write or Edit, never Bash. Write your repair record to the deliverable path.")
	ask := briefDispatchAsk{Role: WaitRemediatorSeat, Step: artifact + "-p" + pass, Shard: briefSingleShard, Deliverable: deliverable,
		MarkStep: "repair", Fields: fields, Engine: record.EngineDir(w)}
	b, no := briefDispatchDecide(ask)
	if no != nil {
		return fail(no)
	}
	if path, no = briefDispatchWrite(w, ask, out, "--out-dir"); no != nil {
		return fail(no)
	}
	return path, len(b.Text), briefRoleSent(w, place, roleFile, roleName, given), roleFile, roleName, nil
}
