package checks

import (
	"fmt"
	"path/filepath"
	"strconv"

	"ai-dlc/internal/base"
)

// ReattachVerb judges whether the post-compact recovery protocol survives a compaction whole.
const ReattachVerb = "check reattach-budget"

func init() {
	base.Register(base.Verb{Name: ReattachVerb, Usage: "[--skill <path>]", Run: Reattach})
}

// Reattach answers 0 when the skill file's recovery protocol ends inside the window the harness attaches again,
// less the margin, and names the digest, the skill file and the router; 1 when not, or when the skill file or
// the section is not there; 2 when a setting or the file cannot be read. The size of the whole file is reported
// and never judged. Without --skill it reads the project's own skill file.
func Reattach(w base.World, args []string) base.Result {
	var skill string
	switch {
	case len(args) == 0:
		rel, ok := base.InLayout(w.Layout, "core/skills/ai-dlc/SKILL.md")
		if !ok {
			return base.Refuse(w, "ERROR: the layout has no place for the skill file; nothing was judged.")
		}
		skill = filepath.Join(w.Root, rel)
	case len(args) == 2 && args[0] == "--skill" && args[1] != "":
		skill = args[1]
	default:
		return base.Usage(w, ReattachVerb)
	}
	budget, err := windowCount("AI_DLC_REATTACH_BUDGET", w.Env("AI_DLC_REATTACH_BUDGET"), ReattachWindowDefault, 0)
	var margin, divisor int64
	if err == nil {
		margin, err = windowCount("AI_DLC_REATTACH_MARGIN", w.Env("AI_DLC_REATTACH_MARGIN"), ReattachMarginDefault, 0)
	}
	if err == nil {
		divisor, err = windowCount("AI_DLC_BYTES_PER_TOKEN", w.Env("AI_DLC_BYTES_PER_TOKEN"), ReattachDivisorDefault, 1)
	}
	if err != nil {
		return base.Refuse(w, "ERROR: %v; nothing was judged.", err)
	}

	fail := func(format string, a ...any) base.Result {
		fmt.Fprintf(w.Stderr, "FAIL: "+format+"\n", a...)
		return base.Result{Exit: 1}
	}
	info, err := w.FS.Stat(skill)
	if base.NothingThere(err) || (err == nil && !info.IsRegular) {
		return fail("cannot read SKILL.md -- no such file: %s", base.ShownName(skill))
	}
	var text []byte
	if err == nil {
		text, err = w.FS.ReadFile(skill)
	}
	if err != nil {
		return base.Refuse(w, "ERROR: %s cannot be read: %v; nothing was judged.", base.ShownName(skill), err)
	}
	r, problem := reattachRead(text)
	if problem != "" {
		return fail("%s %s.\n      Re-measure before shipping.", base.ShownName(skill), problem)
	}

	ceiling := budget - margin
	tokens := r.Bytes / divisor
	slack := ceiling - tokens
	values := map[string]string{"slack_tokens": strconv.FormatInt(slack, 10), "whole_bytes": strconv.FormatInt(r.Whole, 10)}
	fmt.Fprintf(w.Stdout, "re-attach window    : %d tokens (Claude Code re-attaches the first ~%d)\n"+
		"safety margin       : %d tokens  (ceiling %d)\n"+
		"protocol section    : lines %d..%d\n"+
		"protocol end offset : %d bytes ~= %d tokens (at %d bytes/token)\n"+
		"whole file          : %d bytes (OBSERVATION -- reported, never gated)\n\n",
		budget, budget, margin, ceiling, r.Start, r.End, r.Bytes, tokens, divisor, r.Whole)

	var res base.Result
	switch {
	case slack < 0:
		res = fail("POST-COMPACT RECOVERY PROTOCOL ends at ~%d tokens, past the\n"+
			"      %d-token ceiling (%d re-attach window - %d margin).\n"+
			"      Content ABOVE the protocol grew and is pushing its tail toward the end of\n"+
			"      the window, where a compaction would drop the recovery instructions.\n"+
			"      Fix: move non-critical prose BELOW the protocol (into the HANDOFF\n"+
			"      TRIGGERS section) or relocate rationale out of the resident region.", tokens, ceiling, budget, margin)
	case r.Skill == 0 || r.Digest == 0:
		res = fail("the POST-COMPACT RECOVERY PROTOCOL does not tell the lead how to recover\n"+
			"      its rulebook. Expected both '%s'\n"+
			"      (the recovery Read) and '%s' (where a rule's full text\n"+
			"      lives) inside lines %d..%d, outside any HTML comment; found digest=%d skill=%d.",
			reattachDigest, reattachSkill, r.Start, r.End, r.Digest, r.Skill)
	case r.Routers == 0:
		res = fail("the POST-COMPACT RECOVERY PROTOCOL does not send an un-routed session to the\n"+
			"      router. Expected '%s' inside lines\n"+
			"      %d..%d, outside any HTML comment; found 0. A session started with\n"+
			"      '/ai-dlc resume' reads this section as its resume procedure, and without the\n"+
			"      path here it proceeds un-routed.", reattachRouter, r.Start, r.End)
	default:
		fmt.Fprintf(w.Stdout, "PASS  protocol ends at ~%d tokens; %d tokens of slack under the %d-token ceiling (%d window - %d margin); whole file %d bytes (observation).\n"+
			"      protocol names the digest to recover from, SKILL.md for full rule text, and the router for an un-routed session.\n",
			tokens, slack, ceiling, budget, margin, r.Whole)
	}
	res.Values = values
	return res
}
