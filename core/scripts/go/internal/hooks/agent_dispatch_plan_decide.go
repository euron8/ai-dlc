package hooks

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/record"
	"ai-dlc/internal/round"
)

// agentPlanSentinel is the whole line of the implementation step that says its gates run on a plan.
const agentPlanSentinel = "<!-- ai-dlc: gate-transition-plan-required v1 -->"

// The two steps in which a gate dispatch is judged against its plan.
const (
	agentStepImplementation = "implementation.md"
	agentStepGate           = "gate-validation.md"
)

const (
	agentRoleAdjudicator = "gate-adjudicator"
	agentRoleReviewer    = "code-reviewer"
	agentRoleQA          = "qa"
)

const agentGateImplementation = "implementation"

var agentNonceRE = regexp.MustCompile(`(planning|story|implementation|sprint-review|retro)-[0-9]{8}t[0-9]{6}z`)

// agentGateType is the gate a brief's nonce names: the first nonce behind the last gate_nonce key of a line, else
// the first anywhere. "" when it names none.
func agentGateType(text string) string {
	low := base.LowerASCII(text)
	for _, l := range strings.Split(low, "\n") {
		if i := strings.LastIndex(l, "gate_nonce"); i >= 0 {
			if m := agentNonceRE.FindStringSubmatch(l[i:]); m != nil {
				return m[1]
			}
		}
	}
	if m := agentNonceRE.FindStringSubmatch(low); m != nil {
		return m[1]
	}
	return ""
}

// agentPlanSubject says whether a dispatch is one that a gate's plan must describe: a reviewer or QA with a shard
// line, or the implementation gate's adjudicator of one story.
func agentPlanSubject(role string, l agentLines, gate string) bool {
	part, _, key := agentShardParts(l.Shard)
	switch role {
	case agentRoleReviewer, agentRoleReviewer + agentEscalated, agentRoleQA:
		return part != "" || strings.HasPrefix(l.Shard, "none")
	case agentRoleAdjudicator:
		return l.Story && (gate == agentGateImplementation ||
			part != "" && part != "cross" && (key == agentGateImplementation || strings.HasSuffix(key, " "+agentGateImplementation)))
	}
	return false
}

// agentStepNow is the step file the snapshot says the pipeline is in, "" when it names no single one. The name is read
// with the spaces of either locale, and a gate's step that one of the two readings gives is the step.
func agentStepNow(d record.SnapshotDoc) string {
	inC, inUTF8 := record.AgentStepNames(d)
	if inUTF8 == agentStepImplementation || inUTF8 == agentStepGate {
		return inUTF8
	}
	return inC
}

// agentPlanFile is a gate plan as the check reads it.
type agentPlanFile struct {
	Story, Gate, Sha, Manifest, Nonce string
	Map                               []agentPlanPart
	Fault                             string // why the file is no whole plan
}

// agentPlanPart is one line of the plan's map.
type agentPlanPart struct{ Ordinal, Groups string }

func agentPlanParse(data []byte) (p agentPlanFile) {
	text := string(data)
	if strings.IndexByte(text, 0) >= 0 {
		p.Fault = "it holds a NUL byte"
		return p
	}
	if !strings.HasSuffix(text, "\n") {
		p.Fault = "its last line has no line end, so it is not written whole"
		return p
	}
	fields := map[string]*string{"story": &p.Story, record.MergePlanGate: &p.Gate, record.MergePlanSha: &p.Sha,
		"manifest": &p.Manifest, record.MergePlanNonce: &p.Nonce}
	for _, l := range agentFileLines(data) {
		if ordinal, rest, ok := strings.Cut(l, "\t"); ok && l != "" && base.IsDigitC(l[0]) {
			groups, _, _ := strings.Cut(rest, "\t")
			for len(ordinal) > 1 && ordinal[0] == '0' {
				ordinal = ordinal[1:]
			}
			p.Map = append(p.Map, agentPlanPart{ordinal, groups})
			continue
		}
		key, v, ok := strings.Cut(l, ": ")
		if to := fields[key]; ok && to != nil && *to == "" {
			*to = v
			if key == "manifest" && v == "" {
				p.Fault = "its manifest line is empty"
			}
		}
	}
	return p
}

var agentPlanPathRE = regexp.MustCompile(`(?s)^` + record.OutputName + `/implementation-artifacts/s[0-9].*/gate-transition/.*\.plan$`)

// agentPlanPath is the plan a brief names, from the project's root; "" when it names no place a plan is written to.
func agentPlanPath(root, named string) string {
	rel := strings.TrimPrefix(named, strings.TrimRight(root, "/")+"/")
	if p := "/" + rel + "/"; strings.Contains(p, "/../") || strings.Contains(p, "/./") || !agentPlanPathRE.MatchString(rel) {
		return ""
	}
	return rel
}

// agentPlanAsk is everything a gate dispatch is judged on.
type agentPlanAsk struct {
	Role, Step  string
	Lines       agentLines
	File        agentPlanFile
	There       bool   // the plan's file could be read
	ManifestSha string // the sha the partition's manifest records; "" when it could not be read
	Open        string // the nonce of the gate that is open
	Ledger      bool   // the plan's nonce has a ledger
	Check26     bool   // and its check 26 passed
}

// partitioned says whether the brief is one of several parts.
func (a agentPlanAsk) partitioned() bool {
	part, of, _ := agentShardParts(a.Lines.Shard)
	return part == "cross" || part != "" && of != "1"
}

func agentPlanRemedy() string {
	return "Remedy: run `" + round.WaitCommand(round.MergeGateTransitionVerb, "<story>", "<1|2|3|close>", "[--pass M]", "-C", "<worktree>", "--base", "<sha>", "--sprint", "<N>", "--story-file", "<path>") +
		"` (gate 3 also takes `--transcript-dir <dir>`, and re-opens the checkpoint under a fresh nonce; a story already past gate 3 takes the `close` form), then re-send this brief with the `gate-plan: <path>` line it prints."
}

func agentOr(s, none string) string {
	if s == "" {
		return none
	}
	return base.ShownName(s)
}

// agentPlanRefusal is why a gate dispatch may not run, "" when its plan describes it.
func agentPlanRefusal(a agentPlanAsk) string {
	l, p := a.Lines, a.File
	refuse := func(format string, v ...any) string {
		return "AI/DLC dispatch guard: refused a `" + a.Role + "` " + fmt.Sprintf(format, v...) + " " + agentPlanRemedy()
	}
	shard := "\"shard: " + agentOr(l.Shard, "none") + "\""
	if strings.HasPrefix(l.Shard, "none") {
		return refuse("gate dispatch at %s, because its brief declares %s. An implementation gate dispatches a reviewer or QA as `shard: 1/1 <story-index>` or `shard: <i>/<N> <groups>` (<groups> the plan's map line's groups column, whole) from its plan, never under a serial exception, so no plan can describe this dispatch. Re-send it with the shard line its gate-transition plan names.", a.Step, shard)
	}
	if l.PlanMulti {
		return refuse("gate dispatch (%s) at %s, because its brief carries more than one `gate-plan:` line, so it names no single plan. Keep exactly one.", shard, a.Step)
	}
	if l.Plan == "" {
		return refuse("gate dispatch (%s) at %s, because its brief carries no `gate-plan:` line. This tree's implementation.md requires every gated reviewer, QA, adjudicator and closing-writer brief to cite the plan the gate transition writes once every check of that gate has exited 0.", shard, a.Step)
	}
	plan := base.ShownName(l.Plan)
	if !a.There {
		return refuse("gate dispatch, because its `gate-plan: %s` names no readable plan at %s/implementation-artifacts/s<N>/gate-transition/<idx>-g<gate>-p<M>.plan. The gate transition writes the plan only after every check of the gate has exited 0 and removes a stale one before it starts, so an absent plan means the gate's checks have not all passed.", plan, record.OutputName)
	}
	if p.Fault != "" {
		return refuse("gate dispatch, because its plan %s cannot be judged: %s.", plan, p.Fault)
	}
	part, of, key := agentShardParts(l.Shard)
	want := "1"
	switch a.Role {
	case agentRoleAdjudicator:
		want = "3"
	case agentRoleQA:
		want = "2"
	}
	closing := a.Role == agentRoleReviewer && (p.Gate == "3" || p.Gate == "close")
	switch {
	case closing && (part != "1" || of != "1"):
		return refuse("dispatch (%s), because its plan %s is a `gate: %s` plan, which only the 1/1 closing writer may cite.", shard, plan, p.Gate)
	case closing:
	case a.Role == agentRoleReviewer+agentEscalated && part == "1" && of == "1" && (p.Gate == "3" || p.Gate == "close"):
		// The plan is right and the role is not, so the gate transition's remedy is left off.
		return "AI/DLC dispatch guard: refused a `" + a.Role + "` dispatch, because its plan " + plan + " is a `gate: " + p.Gate + "` plan, and the closing writer that cites it is dispatched as a plain `" + agentRoleReviewer + "`. Send this brief again with `subagent_type: " + agentRoleReviewer + "`, and with `" + a.Role + "` neither as its `name` nor in its prompt. Let the prompt name `.claude/team-roles/" + agentRoleReviewer + ".md`. A gate-1 review cites its gate-1 plan instead."
	case p.Gate != want:
		return refuse("dispatch, because its plan %s carries `gate: %s`, which is not a gate this role is dispatched at (a %s takes only a gate-%s plan). Run the gate transition for gate %s, then cite the plan it prints.", plan, agentOr(p.Gate, "<none>"), a.Role, want, want)
	}
	if a.Role != agentRoleAdjudicator {
		if why := agentPlanPartWhy(p, part, of, key); why != "" {
			return refuse("dispatch (%s), because its plan %s %s", shard, plan, why)
		}
		if a.partitioned() && p.Manifest == "none" {
			return refuse("dispatch (%s), because the brief is a partitioned dispatch and its plan %s says `manifest: none`. A partitioned run always writes the partition manifest, so this plan does not describe this dispatch.", shard, plan)
		}
	}
	if p.Manifest != "" && p.Manifest != "none" && (p.Sha == "" || p.Sha != a.ManifestSha) {
		return refuse("dispatch, because its plan %s records `sha: %s` and the partition manifest %s records `%s`. The plan does not describe the frozen tree this partition was cut from.", plan, agentOr(p.Sha, "<none>"), base.ShownName(p.Manifest), agentOr(a.ManifestSha, "<unreadable>"))
	}
	if a.Role == agentRoleAdjudicator && (p.Nonce == "" || p.Nonce != a.Open) {
		return refuse("dispatch, because the gate that is open does not carry its plan's nonce (plan %s: `%s`; open: `%s`). The adjudicator runs only inside the gate the gate transition opened.", plan, agentOr(p.Nonce, "<none>"), agentOr(a.Open, "<none>"))
	}
	if closing && !a.Ledger {
		return refuse("closing-writer dispatch, because its `gate: %s` plan %s names nonce `%s` and that nonce has no gate checkpoint ledger that can be read. The closing writer runs only after a gate 3 that recorded its checks.", p.Gate, plan, agentOr(p.Nonce, "<none>"))
	}
	if closing && p.Gate == "close" && !a.Check26 {
		return refuse("closing-writer dispatch, because its close plan %s names nonce `%s` and that ledger's check 26 is not PASS, so that gate 3 did not pass.", plan, agentOr(p.Nonce, "<none>"))
	}
	return ""
}

// agentPlanPartWhy is why a shard value is no part of a plan, "" when it is one. A part's key is the whole groups
// column of its map line, never one of the keys in it.
func agentPlanPartWhy(p agentPlanFile, part, of, key string) string {
	count := fmt.Sprint(len(p.Map))
	if part == "cross" {
		if len(p.Map) >= 2 && count == of {
			return ""
		}
		return "carries " + count + " map line(s) where the brief declares " + of + " parts."
	}
	if of == "1" {
		if first, _, _ := strings.Cut(key, " "); first == p.Story {
			return ""
		}
		return "is for story `" + agentOr(p.Story, "<none>") + "`, not `" + base.ShownName(key) + "`."
	}
	hit, last := false, ""
	for _, m := range p.Map {
		if m.Ordinal == part {
			hit, last = hit || m.Groups == key, m.Groups
		}
	}
	if hit && count == of {
		return ""
	}
	why := "has a " + count + "-part map, and no line of it is part " + part + " `" + base.ShownName(key) + "` of " + of + ": a part key is its map line's whole groups column, never one of the keys in it."
	if last != "" {
		why += " Send the line `shard: " + part + "/" + count + " " + base.ShownName(last) + "` (part " + part + " of the plan's " + count + ", its groups column whole)."
	}
	return why
}

// agentManifestSha is the sha a partition's manifest records.
func agentManifestSha(data []byte) string {
	for _, l := range agentFileLines(data) {
		if v, ok := strings.CutPrefix(l, "sha\t"); ok {
			return v
		}
	}
	return ""
}
