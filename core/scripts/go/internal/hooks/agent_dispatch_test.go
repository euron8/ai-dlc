package hooks

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
	"ai-dlc/internal/round"
	"ai-dlc/internal/state"
)

// agentTestState is the state directory and agentTestRoles the role files', from the project's root.
const (
	agentTestState = record.OutputName + "/"
	agentTestRoles = ".claude/team-roles/"
	agentTestPlan  = agentTestState + "implementation-artifacts/s291/gate-transition/3-g1-p1.plan"
	agentTestDL    = "\nDeliverable: out/x.md"
	agentTestSeat  = agentTestState + "party-mode/s291/stories-p1-pm-1.md"
)

const agentTestSettings = `{"aiDlcModels":{"opus":"claude-opus-x[1m]","sonnet":"claude-sonnet-x"},"aiDlcRoles":{` +
	`"dev":{"model":"sonnet","effort":"high"},"dev-escalated":{"model":"opus","effort":"max"},"qa":{"model":"opus"},` +
	`"code-reviewer":{"model":"opus"},"adversary":{"model":"opus","effort":"loud"},"pm":{"model":"ghost"},` +
	`"gate-adjudicator":{"model":"opus"},"remediator":{"model":"opus"}}}`

// agentTestDef is a generated definition of a role, with a copy of its contract and of any base's.
func agentTestDef(model, effort string, roles ...string) string {
	b := "---\nname: " + roles[0] + "\nmodel: " + model + "\n"
	if effort != "" {
		b += "effort: " + effort + "\n"
	}
	b += "---\n" + state.SyncAgentsPrefix + "x -->\n" + state.SyncRoleContractLine(roles[0]) + "\nFIRST action.\n"
	for _, r := range roles {
		b += state.SyncRoleContractBegin(r) + "\n" + agentTestRoleText(r) + state.SyncRoleContractEnd + "\n"
	}
	return b
}

func agentTestRoleText(role string) string {
	if role == "pm" {
		return "# pm\nThe lead spawns you as a party-mode persona.\n"
	}
	return "# " + role + "\nDo the work of " + role + ".\n"
}

func agentTestSnapshot(step string) string {
	return "# Snapshot\n- **sprint_id:** 291\n\n## Pipeline Position\n- **current_step_file:** `" + step + "`\n"
}

// agentTestTree is a project whose gates run on plans and whose rows a hook writes.
func agentTestTree() map[string]string {
	steps := strings.TrimPrefix(agentStepsDir, "/")
	files := map[string]string{
		".claude/.ai-dlc-version":             "1\n",
		".claude/settings.json":               agentTestSettings,
		steps + agentStepImplementation:       "# Step\n" + agentPlanSentinel + "\n",
		steps + agentProceduresDoc:            "In-Flight Teammates " + agentEraSentence + "; the lead never adds one.\n",
		agentTestState + record.SnapshotName:  agentTestSnapshot(agentStepImplementation),
		"lead.jsonl":                          "{}\n",
		".claude/agents/dev.md":               agentTestDef("sonnet", "high", "dev"),
		".claude/agents/dev-escalated.md":     agentTestDef("opus", "max", "dev-escalated", "dev"),
		agentTestSnapDir + "dev.md":           agentTestDef("sonnet", "high", "dev"),
		agentTestSnapDir + "dev-escalated.md": agentTestDef("opus", "max", "dev-escalated", "dev"),
		agentTestPlan:                         agentTestPlanText("1", "none", ""),
		agentTestState + "briefs/none":        "",
	}
	for _, r := range []string{"dev", "dev-escalated", "qa", "code-reviewer", "adversary", "pm", "gate-adjudicator", "remediator"} {
		files[agentTestRoles+r+".md"] = agentTestRoleText(r)
	}
	return files
}

const agentTestSnapDir = agentTestState + ".agent-definitions/s1/"

func agentTestPlanText(gate, manifest, parts string) string {
	return "story: 7\ngate: " + gate + "\npass: 1\nsha: abc\nworktree: /w\nmanifest: " + manifest + "\nroute: x y\nnonce: " + agentTestNonce + "\n" + parts
}

const agentTestNonce = "implementation-20300101t000000z"

// agentTestCase is one call and what is said of it. In files a value of "-" takes the file away.
type agentTestCase struct {
	name  string
	in    map[string]any
	agent string
	files map[string]string
	deny  string // a part of the refusal; "" for a call that is not refused
	row   string // a part of its ledger row; "-" for no row at all
	edit  string // a part of the corrected input; "" for a call that is not corrected
	say   string // a part of the context
	quiet string // what the context must not say
	// render: the definitions are the ones the real render writes from the settings, and the session loaded them.
	render bool
	// shell is "" when the old script answers the same, else the reason why it does not.
	shell string
}

func agentTestCall(role, more string) map[string]any {
	return map[string]any{"prompt": "Read ." + agentTestRoles[1:] + role + ".md first." + more, "model": "opus", "description": "d", "keep": map[string]any{"n": 1.5, "a": []any{nil, true}}}
}

func agentTestWith(in map[string]any, kv ...any) map[string]any {
	out := map[string]any{}
	for k, v := range in {
		out[k] = v
	}
	for i := 0; i+1 < len(kv); i += 2 {
		if kv[i+1] == "-" {
			delete(out, kv[i].(string))
		} else {
			out[kv[i].(string)] = kv[i+1]
		}
	}
	return out
}

func agentTestLedgerRow(id, name, role, shard, more string) string {
	return `{"v":1,"ts":"2030-01-01T00:00:00Z","sprint":291,"name":"` + name + `","role":"` + role + `","role_contract_cited":true,"tool_use_id":"` + id + `","shard":"` + shard + `"` + more + "}\n"
}

func agentTestEntry(head, body string) string {
	return "# Pending\n\n## S291-1 " + head + "\n**Status:** OVERRIDDEN\n" + body + "\n"
}

func agentTestMark(file, shard, last string) string {
	return "\nClose with `scripts/ai-dlc/wait-for-deliverable" + shcmdExt + " " + shcmdOldFlagMark + " " + file + " stories pm " + shard + " " + last + "`."
}

// agentTestCases are the calls. The builder ran the same ones, once, through the script the check replaces.
func agentTestCases() []agentTestCase {
	const inv = "invalid-exception"
	seat := func(more string) map[string]any {
		return agentTestCall("pm", " Write "+agentTestSeat+"."+agentTestDL+more)
	}
	gate := func(role, shard, more string) map[string]any {
		return agentTestCall(role, agentTestDL+"\nshard: "+shard+"\ngate-plan: "+agentTestPlan+more)
	}
	plan := func(text string) map[string]string { return map[string]string{agentTestPlan: text} }
	adj := agentTestCall("gate-adjudicator", agentTestDL+"\ngate_nonce: "+agentTestNonce)
	ledger, pending := agentTestState+"spawn-ledger.jsonl", agentPendingDoc[1:]
	bad := agentTestLedgerRow("toolu_1", "adversary", "adversary", inv, "")
	waiver := func(rows, entry string) map[string]string { return map[string]string{ledger: rows, pending: entry} }
	cross := "1\ta.go\tx\n2\tb.go c.go\tx\n"
	sharded := plan(agentTestPlanText("1", "m.tsv", cross))
	sharded["m.tsv"] = "v\t1\nsha\tabc\n"
	nonce := agentTestState + ".gate-checkpoint/" + agentTestNonce + ".tsv"
	open := agentTestState + ".gate-checkpoint/OPEN"
	limit := agentTestResult("A1", `"`+agentHoldText+`. Do not retry"`, true)
	launch := func(id, message, description string) string {
		return `{"type":"assistant","message":{"id":"` + message + `","content":[{"type":"tool_use","id":"` + id + `","name":"Agent","input":{"description":"` + description + `"}}]}}`
	}
	lead := func(lines ...string) map[string]string {
		return map[string]string{"lead.jsonl": strings.Join(lines, "\n") + "\n"}
	}
	dev := agentTestCall("dev", agentTestDL)
	const plain = "it binds the plain role"
	// Each dispatch of type dev-escalated that names only dev.md stands beside its twin that names no role file.
	upDev := agentTestWith(dev, "subagent_type", "dev-escalated")
	upNone := agentTestWith(upDev, "prompt", "Do the work."+agentTestDL)
	upMention := agentTestWith(upDev, "prompt", "Follow .claude/team-roles/dev.md closely."+agentTestDL)
	general := agentTestWith(dev, "subagent_type", "general-purpose")
	upStale := map[string]string{".claude/agents/dev-escalated.md": agentTestDef("sonnet", "high", "dev-escalated", "dev")}
	upUndefined := map[string]string{".claude/agents/dev-escalated.md": "-", agentTestSnapDir + "dev-escalated.md": "-"}
	upUncopied := map[string]string{agentTestSnapDir + "dev-escalated.md": "-"}
	const upRefused = "does not name `.claude/team-roles/dev-escalated.md`"
	const upOrder = "team-roles/dev-escalated.md`. Read it"
	upUndeclared := strings.Replace(agentTestSettings, `"dev-escalated":{"model":"opus","effort":"max"},`, "", 1)
	reviewers := map[string]string{
		agentTestRoles + "code-reviewer-escalated.md": agentTestRoleText("code-reviewer-escalated"),
		".claude/agents/code-reviewer-escalated.md":   agentTestDef("opus", "", "code-reviewer-escalated", "code-reviewer"),
		".claude/settings.json":                       strings.Replace(agentTestSettings, `"qa":{`, `"code-reviewer-escalated":{"model":"opus"},"qa":{`, 1),
	}
	long := strings.Repeat("a", 250)
	// The larger reviewer at a closing writer's plan, beside its twin that names no role file.
	larger := agentTestWith(gate("code-reviewer", "1/1 7", ""), "subagent_type", "code-reviewer-escalated")
	largerNone := agentTestWith(larger, "prompt", "Do the work."+agentTestDL+"\nshard: 1/1 7\ngate-plan: "+agentTestPlan)
	closingAt := func(at string) map[string]string {
		files := plan(agentTestPlanText(at, "none", ""))
		for name, text := range reviewers {
			files[name] = text
		}
		return files
	}
	const plainWriter = "is dispatched as a plain `code-reviewer`. Send this brief again with `subagent_type: code-reviewer`"
	const otherWriter = "it sends the closing writer to the plain reviewer"
	escalated := agentTestCall("dev-escalated", agentTestDL)
	position := func(lines string) map[string]string {
		return map[string]string{agentTestState + record.SnapshotName: "# S\n- **sprint_id:** 291\n\n## Pipeline Position\n" + lines}
	}
	named := func(prompt string) map[string]any {
		return map[string]any{"prompt": prompt + agentTestDL, "subagent_type": "dev"}
	}
	uncopied := map[string]string{agentTestSnapDir + "dev.md": "-"}
	based := agentTestWith(escalated, "prompt", "base-contract-current: dev\n\n"+escalated["prompt"].(string))
	serial := func(file, shard string) string {
		return "\nClose: wait-for-deliverable" + shcmdExt + " " + shcmdOldFlagMark + " " + file + " prd remediator " + shard + " findings=<n>"
	}
	unplanned := agentTestCall("code-reviewer", agentTestDL+"\nshard: 1/1 7")
	const noPlan = "carries no `gate-plan:` line"
	repaired := func(cited, shard string) map[string]string {
		first := strings.Replace(bad, `"role_contract_cited":true`, `"role_contract_cited":`+cited, 1)
		return map[string]string{pending: "# Pending\n", ledger: first + agentTestLedgerRow("toolu_2", "adversary", "adversary", shard, `,"remediates":"toolu_1"`),
			agentTestState + "subagent-context.jsonl": `{"v":1,"tool_use_id":"toolu_2","role":"adversary"}` + "\n"}
	}
	slashed := func(end string) agentTestCase {
		return agentTestCase{name: "a brief named with " + end + " behind it", in: agentTestCall("adversary", agentTestDL+"\nBrief: "+agentTestState+"planning-artifacts/b.md"+end),
			files: map[string]string{agentTestState + "planning-artifacts/b.md": "shard: none (because)\n"}, deny: `"shard: none (because)"`}
	}
	const ownReading = "it reads the settings otherwise than the render does"
	devIs := func(models, entry string) map[string]string {
		return map[string]string{".claude/settings.json": `{"aiDlcModels":{` + models + `},"aiDlcRoles":{"dev":` + entry + `}}`}
	}
	and := func(a, b map[string]string) map[string]string {
		out := map[string]string{}
		for _, m := range []map[string]string{a, b} {
			for k, v := range m {
				out[k] = v
			}
		}
		return out
	}
	rendered := func(name, models, entry, row, say string) agentTestCase {
		return agentTestCase{name: "rendered: " + name, in: dev, files: devIs(models, entry), render: true, row: row, edit: `"subagent_type":"dev"`, say: say, quiet: "NOTE", shell: ownReading}
	}
	effortLF := devIs(`"sonnet":"m"`, `{"model":"sonnet","effort":"high\n"}`)
	devDef := func(model, effort string) map[string]string {
		return map[string]string{".claude/agents/dev.md": agentTestDef(model, effort, "dev"), agentTestSnapDir + "dev.md": agentTestDef(model, effort, "dev")}
	}
	refusedWhole := func(name, settings, effort string, bound bool) agentTestCase {
		c := agentTestCase{name: "settings no render takes: " + name, in: dev, files: and(devDef("sonnet", effort), map[string]string{".claude/settings.json": settings}),
			row: `"definition_bound":true,"definition_stale":false`, edit: `"subagent_type":"dev"`, say: "name and model params removed"}
		if !bound {
			c.row, c.edit, c.say = `"definition_bound":false,"definition_stale":true`, `"model":"sonnet"`, "against the settings' sonnet/high), so it was NOT selected, and nothing binds this role's effort. No definition can be rendered from .claude/settings.json as it stands (not parseable JSON: more than one JSON value): mend that file first, then render: "
			c.quiet = "a render writes"
		}
		return c
	}
	return []agentTestCase{
		// The definition is judged by what a render writes.
		rendered("a plain entry", `"sonnet":"m"`, `{"model":"sonnet","effort":"high"}`, `"tier_pinned":"sonnet","model_requested":"opus","model_bound":"sonnet"`, "model=sonnet, effort=high"),
		rendered("an effort with a line end behind it", `"sonnet":"m"`, `{"model":"sonnet","effort":"high\n"}`, `"definition_bound":true`, "model=sonnet, effort=<none>"),
		rendered("a model key that is a number", `"7":"m"`, `{"model":7,"effort":"high"}`, `"model_pinned":null,"tier_pinned":null,"model_requested":"opus","model_bound":"7"`, "model=7, effort=high"),
		rendered("a model key that is true", `"true":"m"`, `{"model":true}`, `"model_bound":"true"`, "model=true, effort=<none>"),
		rendered("a model key with a backslash", `"a\\b":"m"`, `{"model":"a\\b"}`, `"definition_bound":true`, `model=a\b`),
		rendered("a model that is no text", `"sonnet":5`, `{"model":"sonnet"}`, `"tier_pinned":null,"model_requested":"opus","model_bound":"sonnet"`, "model=sonnet"),
		rendered("a model key that opens with a blank", `" sonnet":"m"`, `{"model":" sonnet"}`, `"definition_bound":true`, "model=sonnet"),
		{name: "an effort no render writes, in a definition", in: dev, files: and(effortLF, devDef("sonnet", "high")), row: `"definition_bound":false,"definition_stale":true`, edit: `"model":"sonnet"`, say: "against the sonnet/<none> that a render writes", shell: ownReading},
		{name: "a stale definition and a plain key", in: dev, files: devDef("sonnet", "low"), row: `"definition_stale":true`, edit: `"model":"sonnet"`, say: "against the sonnet/high that a render writes"},
		{name: "a stale definition and a key that ends a line", in: dev, files: and(devIs(`"son\u2028net":"m"`, `{"model":"son\u2028net","effort":"high"}`), devDef("sonnet", "low")), row: `"definition_stale":true`, edit: `net"`, say: `against the "son\u2028net"/high that a render writes`, quiet: "against the son\u2028net", shell: ownReading},
		rendered("a model key that ends a line", `"son\u2028net":"m"`, `{"model":"son\u2028net","effort":"high"}`, `"definition_bound":true`, `model="son\u2028net", effort=high`),
		{name: "an effort no render writes, and no definition", in: dev, files: and(effortLF, map[string]string{".claude/agents/dev.md": "-"}), row: `"definition_stale":false`, edit: `"model":"sonnet"`, say: "model=sonnet", quiet: "NOTE", shell: ownReading},
		{name: "an effort a render writes, and no definition", in: dev, files: map[string]string{".claude/agents/dev.md": "-"}, row: `"definition_stale":false`, edit: `"model":"sonnet"`, say: "the configured effort (high) binds nothing"},
		{name: "a definition where a render writes none", in: based, files: map[string]string{".claude/settings.json": strings.Replace(agentTestSettings, `"model":"opus","effort":"max"`, `"effort":"max"`, 1)}, row: `"definition_stale":true`, edit: `"prompt":"Read`, say: "a render writes no definition for this role", shell: ownReading},
		refusedWhole("two values", agentTestSettings+"{}", "high", true),
		refusedWhole("two values, another effort", agentTestSettings+"{}", "low", false),
		{name: "settings no render takes: no definition", in: dev, files: map[string]string{".claude/settings.json": agentTestSettings + "{}", ".claude/agents/dev.md": "-"}, row: `"definition_stale":false`, edit: `"model":"sonnet"`, say: "mend that file first, then render: ", quiet: "Render it"},
		refusedWhole("a byte that is no text", strings.Replace(agentTestSettings, `{`, "{\"x\":\"\xff\",", 1), "high", true),
		refusedWhole("half a pair", strings.Replace(agentTestSettings, `{`, `{"x":"\ud800",`, 1), "high", true),

		// What the check does not judge.
		{name: "no stamp", in: agentTestCall("adversary", "\nshard: none (x)"), files: map[string]string{".claude/.ai-dlc-version": "-"}, row: "-"},
		{name: "a lead's helper", in: map[string]any{"prompt": "look", "subagent_type": "Explore"}, row: "-"},
		{name: "a teammate's helper", in: map[string]any{"prompt": "look", "subagent_type": "Explore"}, agent: "a1", row: `"role":"",`},
		{name: "an undeclared type", in: map[string]any{"prompt": "look", "subagent_type": "general-purpose"}, row: `"role_contract_cited":false`},

		// The role, the pin and the definition.
		{name: "another role's text under the role's own marks", in: map[string]any{"prompt": "x" + agentTestDL, "subagent_type": "dev"}, files: map[string]string{agentTestSnapDir + "dev.md": strings.Replace(agentTestDef("sonnet", "high", "dev"), agentTestRoleText("dev"), agentTestRoleText("qa"), 1)}, deny: "by neither carrier"},
		{name: "a copy that opens with no front matter", in: map[string]any{"prompt": "x" + agentTestDL, "subagent_type": "dev"}, files: map[string]string{agentTestSnapDir + "dev.md": strings.TrimPrefix(agentTestDef("sonnet", "high", "dev"), "---\n")}, row: `"contract_via":"prompt"`, edit: "never `ctx_*`.", say: "was added to the prompt"},
		{name: "a generated definition", in: dev, row: `"definition_bound":true`, edit: `"subagent_type":"dev"`, say: "name and model params removed"},
		{name: "a name goes too", in: agentTestWith(dev, "name", "d-1"), row: `"name_stripped":"d-1"`, edit: `"keep":{"a":[null,true],"n":1.5}`},
		{name: "a file named and not ordered read", in: named("Follow .claude/team-roles/dev.md closely."), files: uncopied, row: `"contract_via":"prompt"`, edit: "never `ctx_*`.\\n\\nFollow", say: "was added to the prompt"},
		{name: "a file ordered read", in: named("Please read .claude/team-roles/dev.md with care."), files: uncopied, row: `"contract_via":"prompt"`},
		{name: "a file ordered read by the next sentence", in: named("See .claude/team-roles/dev.md for it. Read it now."), files: uncopied, row: `"contract_via":"prompt"`},
		{name: "a file named beside another role's line", in: named("role: qa\nSee .claude/team-roles/dev.md for it."), files: uncopied, row: `"contract_via":"prompt"`},
		{name: "a file named beside another role's file", in: named("See .claude/team-roles/dev.md and .claude/team-roles/qa.md for it."), files: uncopied, row: `"contract_via":"prompt"`},
		{name: "a file named beside another contract", in: named("Your operating contract is docs/x.md for now. See .claude/team-roles/dev.md for it."), files: uncopied, row: `"contract_via":"prompt"`},
		{name: "marks of a web page in a prompt", in: named("a <b> & c"), files: uncopied, row: `"contract_via":"prompt"`, edit: "a <b> & c", say: "was added to the prompt"},
		{name: "a definition of another effort", in: dev, files: map[string]string{".claude/agents/dev.md": agentTestDef("sonnet", "low", "dev")}, row: `"definition_stale":true`, edit: `"model":"sonnet"`, say: "STALE"},
		{name: "a person's definition that quotes the marker", in: dev, files: map[string]string{".claude/agents/dev.md": "---\nname: dev\nmodel: opus\n---\nOurs, not <!-- " + state.SyncAgentsMarker + " x -->\nand not " + state.SyncAgentsPrefix + "x -->\n"}, row: `"definition_bound":false,"definition_stale":false`, edit: `"model":"sonnet"`, say: "no rendered"},
		{name: "a definition and a pin of no model", in: agentTestWith(dev, "model", "-"), files: map[string]string{".claude/agents/dev.md": agentTestDef("", "", "dev"), ".claude/settings.json": `{"aiDlcRoles":{"dev":{}}}`}, row: `"definition_bound":false`},
		{name: "an effort that is none", in: agentTestCall("adversary", agentTestDL), files: map[string]string{".claude/agents/adversary.md": agentTestDef("opus", "", "adversary")}, row: `"definition_bound":true`, edit: `"subagent_type":"adversary"`, say: "name and model params removed"},
		{name: "a definition and no role file", in: named("x"), files: map[string]string{agentTestRoles + "dev.md": "-"}, deny: "by neither carrier"},
		{name: "a copy of an older role file", in: named("x"), files: map[string]string{agentTestRoles + "dev.md": "# dev\nDo other work.\n"}, row: `"contract_via":"prompt"`, edit: "never `ctx_*`.\\n\\nx", say: "was added to the prompt"},
		{name: "a copy with no contract line", in: named("x"), files: map[string]string{agentTestSnapDir + "dev.md": strings.Replace(agentTestDef("sonnet", "high", "dev"), state.SyncRoleContractLine("dev")+"\n", "", 1)}, row: `"contract_via":"prompt"`, edit: "never `ctx_*`.\\n\\nx", say: "was added to the prompt"},
		{name: "a null name goes too", in: agentTestWith(dev, "name", nil, "model", "-", "subagent_type", "dev"), row: `"name":"dev"`, edit: `"subagent_type":"dev"`},
		{name: "nothing to correct", in: map[string]any{"prompt": "x" + agentTestDL, "subagent_type": "dev"}, row: `"contract_via":"definition"`},
		{name: "no copy of the definition", in: map[string]any{"prompt": "x" + agentTestDL, "subagent_type": "dev"}, files: map[string]string{agentTestSnapDir + "dev.md": "-"}, row: `"contract_via":"prompt"`, edit: "never `ctx_*`.\\n\\nx", say: "was added to the prompt"},
		{name: "a stale definition", in: dev, files: map[string]string{".claude/agents/dev.md": agentTestDef("opus", "high", "dev")}, row: `"definition_stale":true`, edit: `"model":"sonnet"`, say: "STALE"},
		{name: "a definition by hand", in: dev, files: map[string]string{".claude/agents/dev.md": "---\nmodel: sonnet\neffort: high\n---\n"}, row: `"definition_bound":false`, edit: `"model":"sonnet"`, say: "no rendered"},
		{name: "another role's definition", in: map[string]any{"prompt": "x" + agentTestDL, "subagent_type": "dev"}, files: map[string]string{agentTestSnapDir + "dev.md": strings.ReplaceAll(agentTestDef("sonnet", "high", "qa"), "name: qa", "name: dev")}, deny: "by neither carrier"},
		{name: "the pinned model", in: agentTestCall("qa", agentTestDL), row: `"model_bound":"opus"`},
		{name: "a name with no definition", in: agentTestWith(agentTestCall("qa", agentTestDL), "name", "q-1"), row: `"name_stripped":null`},
		{name: "a full model name", in: agentTestWith(agentTestCall("qa", agentTestDL), "model", "claude-opus-9"), row: `"model_requested":"claude-opus-9"`},
		{name: "another model", in: agentTestWith(agentTestCall("qa", agentTestDL), "model", "haiku"), row: `"model_bound":"opus"`, edit: `"model":"opus"`, say: "requested: haiku"},
		{name: "a pin to no model", in: agentTestWith(seat("\nshard: 1/2 a"), "model", "-"), row: `"model_bound":"inherit"`},
		{name: "a role line", in: map[string]any{"prompt": "role: qa" + agentTestDL}, deny: "by neither carrier"},
		{name: "two role lines", in: map[string]any{"prompt": "role: ghost\nrole: qa"}, row: `"role":"ghost"`},
		{name: "a role line in a fence", in: map[string]any{"prompt": "```\nrole: qa\n```"}, row: "-"},
		{name: "a role without a file", in: map[string]any{"prompt": "team-roles/ghost.md", "model": "opus"}, row: `"role_file_readable":false`},
		{name: "damaged settings", in: map[string]any{"prompt": "role: qa" + agentTestDL}, files: map[string]string{".claude/settings.json": "{"}, row: `"model_pinned":null`},
		{name: "two settings objects", in: map[string]any{"prompt": "role: qa" + agentTestDL}, files: map[string]string{".claude/settings.json": agentTestSettings + "{}\x00"}, deny: "by neither carrier"},
		{name: "a damaged entry of another role", in: map[string]any{"prompt": "role: qa" + agentTestDL}, files: map[string]string{".claude/settings.json": `{"aiDlcRoles":{"qa":{"model":"opus"},"dev":7}}`}, deny: "by neither carrier"},
		{name: "a base copy that is current", in: escalated, row: `"role":"dev-escalated"`, edit: `"prompt":"base-contract-current: dev\n\nRead`, say: "opens with"},
		{name: "a base copy that is not", in: agentTestWith(escalated, "prompt", "> `base-contract-current: dev`\n>\n"+escalated["prompt"].(string)), files: map[string]string{agentTestRoles + "dev.md": "changed\n"}, row: `"role":"dev-escalated"`, edit: `"prompt":"Read`, say: "was removed from the prompt"},
		{name: "a base copy of other text", in: based, files: map[string]string{agentTestRoles + "dev.md": "# dev\nDo other work.\n"}, row: `"role":"dev-escalated"`, edit: `"prompt":"Read`, say: "was removed from the prompt"},
		{name: "two base copies", in: based, files: map[string]string{agentTestSnapDir + "dev-escalated.md": agentTestDef("opus", "max", "dev-escalated", "dev", "dev")}, row: `"role":"dev-escalated"`, edit: `"prompt":"Read`, say: "was removed from the prompt"},

		// The escalated role that the type or the name asks for.
		{name: "escalated and stale, the plain file named", in: upDev, files: upStale, deny: upRefused, shell: plain},
		{name: "escalated and stale, no file named", in: upNone, files: upStale, deny: upRefused},
		{name: "escalated with no definition, the plain file named", in: upDev, files: upUndefined, deny: upRefused, shell: plain},
		{name: "escalated with no definition, no file named", in: upNone, files: upUndefined, deny: upRefused},
		{name: "escalated with no copy, the plain file mentioned", in: upMention, files: upUncopied, row: `"role_contract_cited":true,"contract_via":"prompt"`, edit: upOrder, say: "was added to the prompt", shell: plain},
		{name: "escalated with no copy, no file named", in: upNone, files: upUncopied, row: `"role_contract_cited":true,"contract_via":"prompt"`, edit: upOrder, say: "was added to the prompt"},
		{name: "escalated and current, the plain file ordered read", in: upDev, row: `"role_contract_cited":true,"contract_via":"definition"`, edit: `"subagent_type":"dev-escalated"`, say: "opens with", shell: plain},
		{name: "escalated and current, no file named", in: upNone, row: `"role_contract_cited":true,"contract_via":"definition"`, edit: `"subagent_type":"dev-escalated"`, say: "opens with"},
		{name: "an escalated type beside a plain role line", in: map[string]any{"prompt": "role: dev" + agentTestDL, "subagent_type": "dev-escalated"}, row: `"role":"dev-escalated"`, edit: `"prompt":"base-contract-current: dev\n\nrole: dev`, say: "opens with", shell: plain},
		{name: "an escalated name on a general type", in: agentTestWith(general, "name", "dev-escalated"), row: `"role":"dev-escalated"`, edit: `"subagent_type":"dev-escalated"`, say: "name and model params removed", shell: plain},
		{name: "an escalated name on the plain type", in: agentTestWith(dev, "subagent_type", "dev", "name", "dev-escalated"), row: `"role":"dev-escalated"`, edit: `"subagent_type":"dev-escalated"`, say: "name and model params removed", shell: plain},
		{name: "another escalated role", in: agentTestWith(gate("code-reviewer", "1/1 7", ""), "subagent_type", "code-reviewer-escalated"), files: reviewers, row: `"role":"code-reviewer-escalated"`, edit: "team-roles/code-reviewer-escalated.md`. Read it", say: "was added to the prompt", shell: plain},
		{name: "a stale escalated definition and its own file named second", in: agentTestWith(upDev, "prompt", upDev["prompt"].(string)+"\nRead .claude/team-roles/dev-escalated.md too."), files: upStale, row: `"role_contract_cited":true,"contract_via":"prompt","role_file_readable":true,"definition_bound":false,"definition_stale":true`, shell: plain},
		{name: "an escalated role declared with no role file", in: upDev, files: map[string]string{agentTestRoles + "dev-escalated.md": "-"}, deny: upRefused, shell: plain},
		{name: "an escalated role with a file and no declaration", in: upDev, files: map[string]string{".claude/settings.json": upUndeclared, ".claude/agents/dev-escalated.md": "-"}, row: `"role":"dev-escalated"`, shell: plain},
		{name: "an escalated role whose file cannot be looked at", in: map[string]any{"prompt": "role: " + long + agentTestDL, "subagent_type": long + "-escalated"}, row: `"role":"` + long + `-escalated"`, shell: plain},
		{name: "an escalated name the project does not have", in: agentTestWith(agentTestCall("qa", agentTestDL), "subagent_type", "general-purpose", "name", "qa-escalated"), row: `"role":"qa"`},
		{name: "an escalated type of another role than the file", in: agentTestWith(upDev, "prompt", "Read .claude/team-roles/qa.md first, not .claude/team-roles/dev.md."+agentTestDL), row: `"role":"qa"`},
		{name: "a general type and the plain file", in: general, row: `"role":"dev"`, edit: `"subagent_type":"dev"`, say: "name and model params removed"},
		{name: "a name that only starts as the escalated one", in: agentTestWith(general, "name", "dev-escalated-2"), row: `"role":"dev"`, edit: `"subagent_type":"dev"`, say: "name and model params removed"},
		{name: "a larger reviewer at a gate-3 plan, the plain file named", in: larger, files: closingAt("3"), deny: plainWriter, shell: otherWriter},
		{name: "a larger reviewer at a gate-3 plan, no file named", in: largerNone, files: closingAt("3"), deny: plainWriter, shell: otherWriter},
		{name: "a larger reviewer at a close plan", in: larger, files: closingAt("close"), deny: plainWriter, shell: otherWriter},
		{name: "one part of a larger review at a gate-3 plan", in: agentTestWith(larger, "prompt", strings.Replace(larger["prompt"].(string), "1/1 7", "2/3 a.go", 1)), files: closingAt("3"), deny: "(a code-reviewer-escalated takes only a gate-1 plan)", shell: otherWriter},
		{name: "a qa at a gate-3 plan", in: gate("qa", "1/1 7", ""), files: plan(agentTestPlanText("3", "none", "")), deny: "a qa takes only a gate-2 plan"},
		{name: "a type with a line end behind it", in: agentTestWith(upDev, "subagent_type", "dev-escalated\n"), row: `"role":"dev-escalated"`, edit: `"subagent_type":"dev-escalated"`, say: "name and model params removed", shell: plain},
		{name: "a name with a NUL byte in it", in: agentTestWith(general, "name", "dev-esca\x00lated"), row: `"role":"dev-escalated"`, edit: `"subagent_type":"dev-escalated"`, say: "name and model params removed", shell: plain},

		// The agent limit.
		{name: "a re-send", in: agentTestCall("qa", agentTestDL), files: lead(launch("A1", "m1", "d"), limit), deny: "refused a re-send"},
		{name: "another description", in: agentTestCall("qa", agentTestDL), files: lead(launch("A1", "m1", "e"), limit), row: `"role":"qa"`},
		{name: "an agent started since", in: agentTestCall("qa", agentTestDL), files: lead(launch("A1", "m1", "d"), limit, launch("A2", "m2", "e"), agentTestResult("A2", `"ok"`, false)), row: `"role":"qa"`},
		{name: "a sibling of the same message", in: agentTestCall("qa", agentTestDL), files: lead(launch("A1", "m1", "d"), launch("A2", "m1", "e"), limit, agentTestResult("A2", `"ok"`, false)), deny: "refused a re-send"},
		{name: "a refused call since", in: agentTestCall("qa", agentTestDL), files: lead(launch("A1", "m1", "d"), limit, launch("A2", "m2", "e"), agentTestResult("A2", `"no"`, true)), deny: "refused a re-send"},
		{name: "an agent that ended", in: agentTestCall("qa", agentTestDL), files: lead(launch("A1", "m1", "d"), limit, `{"type":"queue-operation","operation":"enqueue","content":"`+strings.ReplaceAll(agentHoldExit, `"`, `\"`)+`x\" done"}`), row: `"role":"qa"`},
		{name: "a command that ended", in: agentTestCall("qa", agentTestDL), files: lead(launch("A1", "m1", "d"), limit, `{"type":"queue-operation","operation":"enqueue","content":"<summary>Background command"}`), deny: "refused a re-send"},
		{name: "a re-send by a teammate", in: agentTestCall("qa", agentTestDL), agent: "a1", files: lead(launch("A1", "m1", "d"), limit), row: `"parent_agent_id":"a1"`},
		{name: "a call refused for another reason", in: agentTestCall("qa", agentTestDL), files: lead(launch("A1", "m1", "d"), agentTestResult("A1", `"no"`, true), launch("A2", "m2", "e"), strings.Replace(limit, "A1", "A2", 1)), row: `"role":"qa"`},
		{name: "a re-send with another fault", in: agentTestCall("adversary", agentTestDL+"\nshard: none (because)"), files: lead(launch("A1", "m1", "d"), limit), deny: "refused a re-send"},

		// The waivers of an implementation gate.
		{name: "an exception that a later dispatch repaired", in: adj, files: repaired("true", "1/2 a"), row: `"role":"gate-adjudicator"`},
		{name: "an exception repaired in another respect", in: adj, files: repaired("false", ""), deny: "toolu_1. Check 22 arm S3"},
		{name: "another role at such a gate", in: agentTestCall("qa", agentTestDL+"\ngate_nonce: "+agentTestNonce), files: waiver(bad, "# Pending\n"), row: `"role":"qa"`},
		{name: "an entry and no dispatch on record", in: adj, files: map[string]string{pending: agentTestEntry("Check 22", "82 dev rows"), agentTestState + "subagent-context.jsonl": `{"v":1,"sprint":291,"agent_id":"a7"}` + "\n"}, row: `"role":"gate-adjudicator"`},
		{name: "an exception that no entry repairs", in: adj, files: waiver(bad, "# Pending\n"), deny: "toolu_1. Check 22 arm S3"},
		{name: "an entry that names an exception", in: adj, files: waiver(bad, agentTestEntry("Check 22", "**Context:** toolu_1 ran under exception (3).")), row: `"role":"gate-adjudicator"`},
		{name: "an entry cut by a NUL byte", in: adj, files: waiver(bad, strings.Replace(agentTestEntry("Check 22", "**Context:** toolu_1 ran under exception (3)."), "OVERR", "\x00OVERR", 1)), deny: "toolu_1. Check 22 arm S3"},
		{name: "an entry that denies one", in: adj, files: waiver(bad, agentTestEntry("Check 22", "**Context:** toolu_1: no exception (3) applies.")), deny: "toolu_1. Check 22 arm S3"},
		{name: "a remediation over two lines", in: adj, files: waiver(bad, agentTestEntry("Check 22", "**Spawn:** toolu_1\n**Remediation:** the work was re-dispatched\nin shards, not serially.")), row: `"role":"gate-adjudicator"`},
		{name: "an entry that names no spawn", in: adj, files: waiver(agentTestLedgerRow("toolu_1", "dev", "dev", "", ""), agentTestEntry("Check 22", "82 dev rows")), deny: "names no spawn of that sprint"},
		{name: "an entry of another sprint", in: adj, files: waiver(agentTestLedgerRow("toolu_1", "dev", "dev", "", ""), strings.Replace(agentTestEntry("Check 22", "82 dev rows"), "S291", "S2910", 1)), row: `"role":"gate-adjudicator"`},
		{name: "rows of another sprint only", in: adj, files: waiver(strings.Replace(bad, "291", "290", 1), agentTestEntry("Check 22", "82 dev rows")), row: `"role":"gate-adjudicator"`},
		{name: "an entry that names a started agent", in: adj, files: map[string]string{ledger: agentTestLedgerRow("toolu_1", "dev", "dev", "", ""), pending: agentTestEntry("Check 22", "**Context:** a7 stopped early"), agentTestState + "subagent-context.jsonl": `{"v":1,"sprint":291,"agent_id":"a7"}` + "\n"}, row: `"role":"gate-adjudicator"`},
		{name: "an entry about another check", in: adj, files: waiver(agentTestLedgerRow("toolu_1", "dev", "dev", "", ""), agentTestEntry("Check 24", "**Context:** 82 dev rows")), row: `"role":"gate-adjudicator"`},
		{name: "an entry that repairs nothing", in: adj, files: waiver(bad, agentTestEntry("Check 22", "**Context:** toolu_1 ran late.")), deny: "toolu_1. Check 22 arm S3"},
		{name: "an entry that denies one afterwards", in: adj, files: waiver(bad, agentTestEntry("Check 22", "**Context:** toolu_1: exception (3) does not apply.")), deny: "toolu_1. Check 22 arm S3"},
		{name: "a remediation that denies the dispatch", in: adj, files: waiver(bad, agentTestEntry("Check 22", "**Spawn:** toolu_1\n**Remediation:** it was not re-dispatched in shards.")), deny: "toolu_1. Check 22 arm S3"},
		{name: "a remediation that denies the shards", in: adj, files: waiver(bad, agentTestEntry("Check 22", "**Spawn:** toolu_1\n**Remediation:** it was re-dispatched without shards.")), deny: "toolu_1. Check 22 arm S3"},
		{name: "an open entry", in: adj, files: waiver(agentTestLedgerRow("toolu_1", "dev", "dev", "", ""), agentTestEntry("Check 22", "82 dev rows\n**Status:** OPEN")), row: `"role":"gate-adjudicator"`},
		{name: "two nonces on a line", in: agentTestCall("gate-adjudicator", agentTestDL+"\nnot gate_nonce: planning-20300101t000000z but gate_nonce: "+agentTestNonce), files: waiver(bad, "# Pending\n"), deny: "toolu_1. Check 22 arm S3"},
		{name: "a planning gate", in: agentTestCall("gate-adjudicator", agentTestDL+"\ngate_nonce: planning-20300101t000000z"), files: waiver(bad, "# Pending\n"), row: `"role":"gate-adjudicator"`},
		{name: "a role that owes no shard", in: adj, files: waiver(agentTestLedgerRow("toolu_1", "dev", "dev", inv, ""), "# Pending\n"), row: `"role":"gate-adjudicator"`},
		{name: "no escalation file", in: adj, files: map[string]string{ledger: bad}, row: `"role":"gate-adjudicator"`},

		// The shard line.
		{name: "an invented exception", in: agentTestCall("adversary", agentTestDL+"\n- **Shard:** none (because)"), deny: `"shard: none (because)"`},
		{name: "an invented exception of a seat", in: seat("\nshard: none (solo)"), deny: "Rule 28's four"},
		{name: "an invented exception that owes nothing", in: agentTestWith(dev, "prompt", dev["prompt"].(string)+"\nshard: none (\u00e9"+strings.Repeat("x", 151)+"\u00e9)"), row: "\"shard_raw\":\"none (\u00e9" + strings.Repeat("x", 151) + `"`, edit: `"subagent_type":"dev"`, shell: "the raw text is cut at a character's end"},
		{name: "an exception by name", in: agentTestCall("adversary", agentTestDL+"\nshard: NONE( authoring-chain ) then"), row: `"shard":"none (3)"`},
		{name: "a part with zeros", in: agentTestCall("adversary", agentTestDL+"\n* `shard`: 01/002  a  b "), row: `"shard":"1/2 a b"`},
		{name: "two shard lines", in: agentTestCall("adversary", agentTestDL+"\nshard: 1/2 a\nshard: 2/2 b"), row: `"shard":null`},
		{name: "a shard line beside one that does not parse", in: agentTestCall("adversary", agentTestDL+"\nshard: 1/2 a\nshard: half"), row: `"shard":null`},
		{name: "a part numbered zero", in: agentTestCall("adversary", agentTestDL+"\nshard: 0/2 a"), row: `"shard":null`},
		{name: "a cross of no parts", in: agentTestCall("adversary", agentTestDL+"\nshard: cross/0 g1/1 1"), row: `"shard":null`},
		{name: "a part above its count", in: agentTestCall("adversary", agentTestDL+"\nshard: 3/2 a"), row: `"shard":null`},
		{name: "a fenced shard line", in: agentTestCall("adversary", agentTestDL+"\n~~~\nshard: none (x)\n~~~"), row: `"shard":null`},
		{name: "remediates", in: agentTestCall("adversary", agentTestDL+"\nremediates: `toolu_9`."), row: `"remediates":"toolu_9"`},
		{name: "remediates twice", in: agentTestCall("adversary", agentTestDL+"\nremediates: a\nremediates: b"), row: `"remediates_invalid":"multiple"`},

		// The shard directory and the one cross reviewer.
		{name: "a directory the merge refuses", in: agentTestCall("adversary", agentTestDL+" "+agentTestState+"planning-artifacts/s291/shards/architecture-adversarial-p1/x.md"), deny: "a shard directory the merge will refuse"},
		{name: "a directory it takes", in: agentTestCall("adversary", agentTestDL+" "+agentTestState+"planning-artifacts/s291/shards/architecture-p1/x.md"), row: `"role":"adversary"`},
		{name: "a cross that leaves out a part", in: agentTestCall("adversary", agentTestDL+"\nshard: cross/3 g1/1 1,3"), deny: "omits part(s) 2 of 1..3"},
		{name: "a cross of a number past 64 bits", in: agentTestCall("adversary", agentTestDL+"\nshard: cross/99999999999999999999 g1/1 1,2"), deny: "omits part(s)", shell: "it counts the parts one by one and does not end"},
		{name: "a directory named by another role", in: agentTestCall("qa", agentTestDL+" "+agentTestState+"planning-artifacts/s291/shards/architecture-adversarial-p1/x.md"), row: `"role":"qa"`},
		{name: "a cross of a role that owes no shard", in: agentTestCall("dev", agentTestDL+"\nshard: cross/3 g1/1 1,3"), row: `"shard":"cross/3 g1/1 1,3"`, edit: `"subagent_type":"dev"`},
		{name: "a cross that covers all", in: agentTestCall("adversary", agentTestDL+"\nshard: cross/3 g1/1 1, 2,3 all"), row: `"shard":"cross/3 g1/1 1, 2,3 all"`},

		// The gate plan.
		{name: "a gate plan", in: gate("code-reviewer", "1/1 7", ""), row: `"shard":"1/1 7"`},
		{name: "no gate plan line", in: agentTestCall("code-reviewer", agentTestDL+"\nshard: 1/1 7"), deny: "carries no `gate-plan:` line"},
		{name: "two gate plan lines", in: gate("code-reviewer", "1/1 7", "\ngate-plan: x"), deny: "more than one `gate-plan:` line"},
		{name: "a serial gate reviewer", in: gate("code-reviewer", "none (3)", ""), deny: "never under a serial exception"},
		{name: "a plan that is not there", in: gate("code-reviewer", "1/1 7", ""), files: map[string]string{agentTestPlan: "-"}, deny: "names no readable plan"},
		{name: "a plan not written whole", in: gate("code-reviewer", "1/1 7", ""), files: plan("story: 7\ngate: 1\nsha: abc"), deny: "not written whole", shell: "a plan cut in its last line is refused"},
		{name: "a plan with a NUL byte", in: gate("code-reviewer", "1/1 7", ""), files: plan(agentTestPlanText("1", "none", "\x00\n")), deny: "it holds a NUL byte", shell: "it drops the byte and takes the plan"},
		{name: "a plan with no manifest named", in: gate("code-reviewer", "1/1 7", ""), files: plan(agentTestPlanText("1", "", "")), deny: "its manifest line is empty", shell: "it takes the plan as one that names none"},
		{name: "a plan that names its gate twice", in: gate("code-reviewer", "1/1 7", ""), files: plan(agentTestPlanText("2", "none", "gate: 1\n")), deny: "takes only a gate-1 plan"},
		{name: "a part numbered with zeros in the plan", in: gate("code-reviewer", "2/2 b.go c.go", ""), files: map[string]string{agentTestPlan: agentTestPlanText("1", "m.tsv", strings.ReplaceAll(cross, "2\tb", "02\tb")), "m.tsv": "v\t1\nsha\tabc\n"}, row: `"shard":"2/2 b.go c.go"`},
		{name: "a plan of another gate", in: gate("qa", "1/1 7", ""), deny: "takes only a gate-2 plan"},
		{name: "a plan of another story", in: gate("code-reviewer", "1/1 8", ""), deny: "is for story `7`"},
		{name: "a part of the plan", in: gate("code-reviewer", "2/2 b.go c.go", ""), files: sharded, row: `"shard":"2/2 b.go c.go"`},
		{name: "a part of a plan with more parts", in: gate("code-reviewer", "2/2 b.go c.go", ""), files: map[string]string{agentTestPlan: agentTestPlanText("1", "m.tsv", cross+"3\td.go\tx\n"), "m.tsv": "v\t1\nsha\tabc\n"}, deny: "3-part map"},
		{name: "one key of a part", in: gate("code-reviewer", "2/2 b.go", ""), files: sharded, deny: "Send the line `shard: 2/2 b.go c.go`"},
		{name: "a cross of the plan", in: gate("code-reviewer", "cross/2 g1/1 1,2", ""), files: sharded, row: `"shard":"cross/2`},
		{name: "a cross of another count", in: gate("code-reviewer", "cross/3 g1/1 1,2,3", ""), files: sharded, deny: "2 map line(s)"},
		{name: "parts and no manifest", in: gate("code-reviewer", "1/2 a.go", ""), files: plan(agentTestPlanText("1", "none", cross)), deny: "says `manifest: none`"},
		{name: "a manifest of another tree", in: gate("code-reviewer", "1/2 a.go", ""), files: plan(agentTestPlanText("1", "m2.tsv", cross)), deny: "does not describe the frozen tree"},
		{name: "neither the plan nor the manifest names a tree", in: gate("code-reviewer", "1/2 a.go", ""), files: map[string]string{agentTestPlan: strings.Replace(agentTestPlanText("1", "m.tsv", cross), "sha: abc", "sha: ", 1), "m.tsv": "v\t1\n"}, deny: "does not describe the frozen tree"},
		{name: "a closing writer", in: gate("code-reviewer", "1/1 7", ""), files: map[string]string{agentTestPlan: agentTestPlanText("close", "none", ""), nonce: "26\tPASS\tx\n"}, row: `"shard":"1/1 7"`},
		{name: "a closing writer and another check", in: gate("code-reviewer", "1/1 7", ""), files: map[string]string{agentTestPlan: agentTestPlanText("close", "none", ""), nonce: "25\tPASS\tx\n"}, deny: "check 26 is not PASS"},
		{name: "a part at a closing plan", in: gate("code-reviewer", "1/2 a.go", ""), files: plan(agentTestPlanText("close", "none", cross)), deny: "only the 1/1 closing writer"},
		{name: "a closing writer before gate 3", in: gate("code-reviewer", "1/1 7", ""), files: plan(agentTestPlanText("3", "none", "")), deny: "no gate checkpoint ledger"},
		{name: "a closing writer and a failed check", in: gate("code-reviewer", "1/1 7", ""), files: map[string]string{agentTestPlan: agentTestPlanText("close", "none", ""), nonce: "26\tFAIL\tx\n"}, deny: "check 26 is not PASS"},
		{name: "an adjudicator and its gate", in: gate("gate-adjudicator", "1/1 implementation", "\nstory: 7"), files: map[string]string{agentTestPlan: agentTestPlanText("3", "none", ""), open: agentTestNonce + "\n"}, row: `"role":"gate-adjudicator"`},
		{name: "an adjudicator and no gate", in: gate("gate-adjudicator", "1/1 implementation", "\nstory: 7"), files: plan(agentTestPlanText("3", "none", "")), deny: "does not carry its plan's nonce"},
		{name: "an adjudicator of a story and no plan", in: agentTestCall("gate-adjudicator", agentTestDL+"\nstory: 7\ngate_nonce: "+agentTestNonce), deny: noPlan},
		{name: "an adjudicator, no gate and a plan with no nonce", in: gate("gate-adjudicator", "1/1 implementation", "\nstory: 7"), files: plan(strings.Replace(agentTestPlanText("3", "none", ""), agentTestNonce, "", 1)), deny: "does not carry its plan's nonce"},
		{name: "an adjudicator of no one story", in: agentTestCall("gate-adjudicator", agentTestDL+"\nshard: 1/1 implementation"), row: `"role":"gate-adjudicator"`},
		{name: "another step", in: agentTestCall("code-reviewer", agentTestDL+"\nshard: 1/1 7"), files: map[string]string{agentTestState + record.SnapshotName: agentTestSnapshot("deploy.md")}, row: `"shard":"1/1 7"`},
		{name: "another step beside a byte that is not UTF-8", in: unplanned, files: position("- current_step_file: deploy.md\n\xff\n"), deny: noPlan, shell: "it reads the step and lets the call through"},
		{name: "another step beside a NUL byte", in: unplanned, files: position("- current_step_file: `deploy.md`\n\x00\n"), deny: noPlan, shell: "under some locales it reads no step and lets the call through"},
		{name: "a step with a wide space behind it", in: unplanned, files: position("- **current_step_file:** implementation.md\u00a0\n"), deny: noPlan},
		{name: "a step with a wide space and a note", in: unplanned, files: position("- current_step_file: implementation.md\u2003\u2014 note\n"), deny: noPlan},
		{name: "a step with a wide space before it", in: unplanned, files: position("- current_step_file:\u3000implementation.md\n"), deny: noPlan},
		{name: "a step in backticks with a wide space before it", in: unplanned, files: position("- **current_step_file:**\u00a0`implementation.md`\n"), deny: noPlan},
		{name: "a bold step with a wide space before it", in: unplanned, files: position("- current_step_file:\u2003**implementation.md**\n"), deny: noPlan},
		{name: "the gate step, a wide space and a remark that holds a slash", in: unplanned, files: position("- current_step_file: gate-validation.md\u00a0\u2014docs/x.md\n"), deny: noPlan},
		{name: "a step named twice, once with a wide space", in: unplanned, files: position("- current_step_file: implementation.md\n- current_step: implementation.md\u00a0\n"), deny: noPlan},
		{name: "a second step that one locale reads", in: unplanned, files: position("- current_step_file: implementation.md\n\u2003- current_step_file: prd.md\n"), deny: noPlan},
		{name: "a step that only one locale reads", in: unplanned, files: position("\u2003- current_step_file: implementation.md\n"), deny: noPlan},
		{name: "a step, a wide space and a remark that holds a slash", in: unplanned, files: position("- current_step_file: implementation.md\u00a0\u2014docs/x.md\n"), deny: noPlan},
		{name: "a step, a wide space and a remark with a slash and a second wide space", in: unplanned, files: position("- current_step_file: implementation.md\u2003\u2014docs/x\u00a0y\n"), deny: noPlan},
		{name: "a step named twice, once with a remark that holds a slash", in: unplanned, files: position("- current_step_file: implementation.md\n- current_step: implementation.md\u00a0\u2014see/x\n"), deny: noPlan},
		{name: "a step with a wide space inside its path", in: unplanned, files: position("- current_step_file: steps/\u00a0implementation.md\n"), row: `"shard":"1/1 7"`},
		{name: "a step with a wide space inside its backticks", in: unplanned, files: position("- current_step_file: `implementation.md\u00a0`\n"), row: `"shard":"1/1 7"`},
		{name: "two steps", in: unplanned, files: position("- current_step_file: implementation.md\n- current_step_file: prd.md\n"), row: `"shard":"1/1 7"`, say: "names no single current_step_file"},
		{name: "no step", in: agentTestCall("code-reviewer", agentTestDL+"\nshard: 1/1 7"), files: map[string]string{agentTestState + record.SnapshotName: "# S\n- **sprint_id:** 291\n"}, row: `"shard":"1/1 7"`, say: "names no single current_step_file"},
		{name: "a project without plans", in: agentTestCall("code-reviewer", agentTestDL+"\nshard: 1/1 7"), files: map[string]string{agentStepsDir[1:] + agentStepImplementation: "quotes " + agentPlanSentinel + "\n"}, row: `"shard":"1/1 7"`},

		// The mark command and the party seat.
		{name: "a mark that will be refused", in: seat(agentTestMark(agentTestSeat, "1/2 a", "errors=3")), deny: "(got 'errors=3')"},
		{name: "a mark", in: seat(agentTestMark(agentTestSeat, "1/2 a", "findings=<n>")), row: `"mark":"rendered","mark_file":"party-mode/s291/stories-p1-pm-1.md"`},
		{name: "two marks", in: seat(agentTestMark(agentTestSeat, "1/2 a", "findings=<n>") + agentTestMark("b.md", "1/2 a", "findings=2") + "\nshard: 1/2 a"), row: `"mark":"rendered"}`},
		{name: "a mark and one without a count", in: seat(agentTestMark(agentTestSeat, "1/2 a", "findings=<n>") + agentTestMark("b.md", "1/2 a", "done") + "\nshard: 1/2 a"), row: `"invoked_bound":true}`},
		{name: "a mark of two words", in: seat("\nClose with `wait-for-deliverable" + shcmdExt + " " + shcmdOldFlagMark + " b.md findings=1`.\nshard: 1/2 a"), row: `"invoked_bound":true}`},
		{name: "a mark with the period of its sentence", in: seat("\nClose with wait-for-deliverable" + shcmdExt + " " + shcmdOldFlagMark + " b.md stories pm 1/2 a findings=<n>.\nshard: 1/2 a"), row: `"invoked_bound":true}`},
		{name: "a mark of a file still to be named", in: seat(agentTestMark("<file>", "1/2 a", "findings=<n>") + "\nshard: 1/2 a"), row: `"mark":"rendered"}`},
		{name: "a mark whose part has a period", in: seat(agentTestMark(agentTestSeat, "1/2 a. B c", "findings=<n>") + "\nshard: 1/2 a. B c"), row: `"mark":"rendered","mark_file"`},
		{name: "a repair of a mark", in: seat("\nRun `" + shcmdEntry + " " + round.WaitMarkVerb + " " + round.WaitMarkRepairFlag + " b.md x=1`.\nshard: 1/2 a"), row: `"invoked_bound":true}`},
		{name: "a mark of another role", in: seat(agentTestMark(strings.Replace(agentTestSeat, "-pm-", "-architect-", 1), "1/2 a", "findings=<n>") + "\nshard: 1/2 a"), deny: "names the party seat file"},
		{name: "a mark without a count", in: seat(agentTestMark(agentTestSeat, "1/2 a", "done") + "\nshard: 1/2 a"), row: `"invoked_bound":true}`},
		{name: "a seat that no join takes", in: seat(""), deny: "names the party seat file"},
		{name: "a seat with its part", in: seat("\nshard: 1/2 a"), row: `"shard":"1/2 a"`},
		{name: "a mark of another sprint", in: seat(agentTestMark(strings.Replace(agentTestSeat, "s291", "s290", 1), "1/2 a", "findings=<n>") + "\nshard: 1/2 a"), deny: "names the party seat file"},
		{name: "a brief that is not there", in: seat("\nBrief: nowhere.md"), row: `"role":"pm"`},
		{name: "a brief", in: agentTestCall("pm", " Write "+agentTestSeat+".\nBrief: "+agentTestState+"planning-artifacts/b.md"), files: map[string]string{agentTestState + "planning-artifacts/b.md": "Deliverable: x/y.md\nshard: 1/2 a\n"}, row: `"shard":"1/2 a"`},
		slashed("/"), slashed("//"),
		{name: "a serial record sealed as a seat", in: agentTestCall("remediator", agentTestDL+"\nClose: wait-for-deliverable"+shcmdExt+" "+shcmdOldFlagMark+" r/prd-repair-p2.md prd remediator none findings=<n>"), row: `"mark_file":"r/prd-repair-p2.md"`, say: "repair-complete: serial"},
		{name: "a serial record sealed by another role", in: agentTestCall("qa", agentTestDL+serial("r/prd-repair-p2.md", "none")), row: `"mark_file":"r/prd-repair-p2.md"`},
		{name: "a repair record of a part", in: agentTestCall("remediator", agentTestDL+serial("r/prd-repair-p2.md", "1/2 a")+"\nshard: 1/2 a"), row: `"mark_file":"r/prd-repair-p2.md"`},
		{name: "a repair record among the shards", in: agentTestCall("remediator", agentTestDL+serial("r/shards/prd-repair-p2.md", "none")), row: `"mark_file":"r/shards/prd-repair-p2.md"`},

		// The deliverable.
		{name: "no deliverable", in: agentTestCall("qa", ""), deny: "carries no `Deliverable: <path>` line"},
		{name: "a deliverable that is no path", in: agentTestCall("qa", "\nDeliverable: a reply"), deny: "carries no `Deliverable: <path>` line"},
		{name: "a mark's file", in: agentTestCall("pm", agentTestMark(agentTestSeat, "1/2 a", "findings=<n>")), row: `"mark_file":"party-mode/s291/stories-p1-pm-1.md"`},
		{name: "in the foreground", in: agentTestWith(agentTestCall("qa", ""), "run_in_background", false), row: `"role":"qa"`},
		{name: "by a teammate", in: agentTestCall("qa", ""), agent: "a1", row: `"parent_agent_id":"a1"`},
		{name: "in an update", in: agentTestCall("qa", ""), files: lead(`{"type":"assistant","message":{"content":[{"type":"tool_use","id":"s","name":"Skill","input":{"skill":"ai-dlc-update"}}]}}`), row: `"role":"qa"`},
		{name: "in a run, an update named behind a bad byte", in: agentTestCall("qa", ""), files: lead("\xff" + `{"type":"assistant","message":{"content":[{"type":"tool_use","id":"s","name":"Skill","input":{"skill":"ai-dlc-update"}}]}}`), deny: "carries no `Deliverable: <path>` line"},
		{name: "in a project whose lead writes rows", in: agentTestCall("qa", ""), files: map[string]string{agentStepsDir[1:] + agentProceduresDoc: "x\n"}, row: `"role":"qa"`},
		{name: "without a run", in: agentTestCall("qa", ""), files: map[string]string{agentTestState + record.SnapshotName: "-"}, row: `"sprint":null`},
		{name: "in a run whose snapshot is empty", in: agentTestCall("qa", agentTestDL), files: map[string]string{agentTestState + record.SnapshotName: ""}, row: `"sprint":null`},
		{name: "in a run whose sprint is a word", in: agentTestCall("qa", agentTestDL), files: map[string]string{agentTestState + record.SnapshotName: strings.Replace(agentTestSnapshot(agentStepImplementation), "291", "none", 1)}, row: `"sprint":null`, say: agentTestNoSprint},
	}
}

func agentTestPlant(t *testing.T, root string, trees ...map[string]string) {
	t.Helper()
	for _, tree := range trees {
		for name, text := range tree {
			path := filepath.Join(root, name)
			if text == "-" {
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
				continue
			}
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
}

// agentTestOwn is a World on an empty project of its own. It shares all else with w, so that a table makes one repository.
func agentTestOwn(t *testing.T, w base.World) base.World {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	w.Root, w.Cwd, w.FS = root, root, base.OSFS(root)
	return w
}

func (c agentTestCase) payload(t *testing.T, root string) Payload {
	return agentTestPayload(t, map[string]any{"hook_event_name": evPre, "tool_name": "Agent", "tool_use_id": "toolu_new", "tool_input": c.in,
		"transcript_path": filepath.Join(root, "lead.jsonl"), "session_id": "s1", "agent_id": c.agent})
}

// agentTestRun takes a call through both phases, as the hook program does.
func agentTestRun(w base.World, p Payload) (first, second Answer) {
	p.ContextLeft = FrameContextCap
	if first = agentDispatchJudgeRow(w, p); first.Deny == "" {
		second = agentDispatchApplyRow(w, p)
	}
	return first, second
}

// agentTestNewRow is the ledger's row of the call under test, "" when there is none.
func agentTestNewRow(root string) string {
	data, _ := os.ReadFile(filepath.Join(root, agentTestState, "spawn-ledger.jsonl"))
	for _, l := range strings.Split(string(data), "\n") {
		if strings.Contains(l, `"toolu_new"`) || strings.Contains(l, `"tool_use_id":null`) {
			return l
		}
	}
	return ""
}

// agentTestRender has the real render write the definitions, and copies them as this session's own.
func agentTestRender(t *testing.T, w base.World) {
	t.Helper()
	w.Stdout, w.Stderr = io.Discard, io.Discard
	state.SyncAgents(w, nil)
	def, err := os.ReadFile(filepath.Join(w.Root, ".claude/agents/dev.md"))
	if err != nil || !agentIsGenerated(def) {
		t.Fatalf("the render wrote no definition: %v", err)
	}
	agentTestPlant(t, w.Root, map[string]string{agentTestSnapDir + "dev.md": string(def)})
}

func TestAgentDispatch(t *testing.T) {
	shared, _ := basetest.World(t, basetest.Installed())
	for _, c := range agentTestCases() {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			w := agentTestOwn(t, shared)
			agentTestPlant(t, w.Root, agentTestTree(), c.files)
			if c.render {
				agentTestRender(t, w)
			}
			first, second := agentTestRun(w, c.payload(t, w.Root))
			row := agentTestNewRow(w.Root)
			if c.deny != "" {
				if !strings.Contains(first.Deny, c.deny) || row != "" || first.Context != "" {
					t.Errorf("got %+v, row %q; want a refusal with %q and nothing else", first, row, c.deny)
				}
				return
			}
			if first.Deny != "" {
				t.Fatalf("refused: %s", first.Deny)
			}
			if c.row == "-" && row != "" || c.row != "-" && (row == "" || !strings.Contains(row, c.row)) {
				t.Errorf("row %s\nwant %s", row, c.row)
			}
			if (c.edit == "") != (second.Rewrite == nil) || (second.Allow == "") != (second.Rewrite == nil) || !strings.Contains(agentTestSorted(t, second.Rewrite), c.edit) {
				t.Errorf("corrected to %s, allowed %q\nwant %q", second.Rewrite, second.Allow, c.edit)
			}
			if !strings.Contains(second.Context, c.say) || c.say == "" && c.edit == "" && second.Context != "" {
				t.Errorf("said %q, want %q", second.Context, c.say)
			}
			if c.quiet != "" && strings.Contains(second.Context, c.quiet) {
				t.Errorf("said %q, which holds %q", second.Context, c.quiet)
			}
			if strings.Contains(string(second.Rewrite), "\\u003c") {
				t.Errorf("a mark of a web page is escaped: %s", second.Rewrite)
			}
			if strings.Contains(c.edit, "subagent_type") {
				if m := agentObject(second.Rewrite); m["name"] != nil || m["model"] != nil {
					t.Errorf("a name or a model is left: %s", second.Rewrite)
				}
			}
		})
	}
}

// agentTestSorted is a JSON object with its keys in order.
func agentTestSorted(t *testing.T, raw json.RawMessage) string {
	t.Helper()
	if raw == nil {
		return ""
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(m); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func agentTestQA(t *testing.T, w base.World) Payload {
	return agentTestCase{in: agentTestWith(agentTestCall("qa", agentTestDL), "model", "haiku")}.payload(t, w.Root)
}

// The second phase uses what the first one read, writes one row for one call, and changes the input it is handed.
func TestAgentDispatchTwoPhases(t *testing.T) {
	w, _ := basetest.World(t, basetest.Installed())
	agentTestPlant(t, w.Root, agentTestTree())
	p := agentTestQA(t, w)
	p.ContextLeft = FrameContextCap
	if got := agentDispatchApplyRow(w, p); got.Rewrite != nil || got.Message != "" || agentTestNewRow(w.Root) != "" {
		t.Errorf("a call that was not judged gets %+v", got)
	}
	if got := agentDispatchJudgeRow(w, p); got.Deny != "" || agentTestNewRow(w.Root) != "" {
		t.Fatalf("the first phase answers %+v or writes", got)
	}
	agentTestPlant(t, w.Root, map[string]string{".claude/settings.json": "{}"})
	p.ToolInput = json.RawMessage(`{"prompt":"changed by another check","b":1.50,"a":"<&>"}`)
	got := agentDispatchApplyRow(w, p)
	if want := `{"prompt":"changed by another check","b":1.50,"a":"<&>","model":"opus"}`; string(got.Rewrite) != want {
		t.Errorf("rewrite %s, want %s", got.Rewrite, want)
	}
	if again := agentDispatchApplyRow(w, p); again.Rewrite != nil {
		t.Error("one judgement is used twice")
	}
	ledger, _ := os.ReadFile(record.SpawnLedgerPath(w))
	if strings.Count(string(ledger), "\n") != 1 {
		t.Errorf("ledger %q, want one row", ledger)
	}
}

// A context that does not fit goes to the operator, and the correction stays.
func TestAgentDispatchNoRoom(t *testing.T) {
	w, _ := basetest.World(t, basetest.Installed())
	agentTestPlant(t, w.Root, agentTestTree())
	p := agentTestQA(t, w)
	agentDispatchJudgeRow(w, p)
	p.ContextLeft = 40
	if got := agentDispatchApplyRow(w, p); got.Context != "" || !strings.Contains(got.Message, "requested: haiku") || got.Rewrite == nil {
		t.Errorf("got %+v", got)
	}
}

// agentTestFS fails to read the files whose path ends in one of the names. A name with "stat:" before it cannot be
// looked at, one with "kind:" is no plain file.
type agentTestFS struct {
	base.FS
	names []string
}

var errAgentTest = errors.New("disk trouble")

func (f agentTestFS) bad(path string) bool {
	for _, n := range f.names {
		if strings.HasSuffix(path, n) {
			return true
		}
	}
	return false
}

func (f agentTestFS) Stat(path string) (base.Info, error) {
	for _, n := range f.names {
		if n, ok := strings.CutPrefix(n, "stat:"); ok && strings.HasSuffix(path, n) {
			return base.Info{}, errAgentTest
		}
		if n, ok := strings.CutPrefix(n, "kind:"); ok && strings.HasSuffix(path, n) {
			return base.Info{}, nil
		}
	}
	return f.FS.Stat(path)
}

func (f agentTestFS) ReadFile(path string) ([]byte, error) {
	if f.bad(path) {
		return nil, errAgentTest
	}
	return f.FS.ReadFile(path)
}

func (f agentTestFS) ReadTail(path string, most int64) ([]byte, error) {
	if f.bad(path) {
		return nil, errAgentTest
	}
	return f.FS.ReadTail(path, most)
}

func (f agentTestFS) ReadDir(path string) ([]string, error) {
	if f.bad(path) {
		return nil, errAgentTest
	}
	return f.FS.ReadDir(path)
}

// A file that cannot be read refuses nothing, but for the brief and a gate's plan; the part that was not judged is
// named each time.
func TestAgentDispatchUnread(t *testing.T) {
	shared, _ := basetest.World(t, basetest.Installed())
	brief := agentTestCall("qa", agentTestDL+"\nBrief: "+agentTestState+"planning-artifacts/b.md")
	inv := agentTestLedgerRow("toolu_1", "adversary", "adversary", "invalid-exception", "")
	adj := agentTestCall("gate-adjudicator", agentTestDL+"\ngate_nonce: "+agentTestNonce)
	esc := map[string]string{agentTestState + "spawn-ledger.jsonl": inv, agentPendingDoc[1:]: "# P\n", agentTestState + "subagent-context.jsonl": "{}\n"}
	gate := agentTestCall("code-reviewer", agentTestDL+"\nshard: 1/1 7\ngate-plan: "+agentTestPlan)
	seat := func(brief string) map[string]any {
		return agentTestCall("pm", " Write "+agentTestSeat+"."+agentTestDL+"\nBrief: "+brief)
	}
	for _, k := range []struct {
		name, file string
		in         map[string]any
		files      map[string]string
		deny, say  string
	}{
		{"the settings", "settings.json", map[string]any{"prompt": "role: qa" + agentTestDL}, nil, "", "the project's settings"},
		{"the settings that are no file", "kind:settings.json", map[string]any{"prompt": "role: qa" + agentTestDL}, nil, "", "it is no plain file"},
		{"the installation", "stat:.ai-dlc-version", agentTestCall("qa", agentTestDL), nil, "", "the check of this dispatch"},
		{"the session's copy of a definition", agentTestSnapDir + "dev.md", agentTestCall("dev", agentTestDL), nil, "", "the definition this session loaded"},
		{"the dispatches on record", "spawn-ledger.jsonl", adj, esc, "", "the spawn waivers"},
		{"the settings a repair is judged by", "-", adj, agentTestTreeOf(agentTestTreeOf(map[string]string{agentTestState + "spawn-ledger.jsonl": inv}, agentPendingDoc[1:], "# P\n"), ".claude/settings.json", "{"), "Check 22 arm S3", "the project's settings"},
		{"a role's file that two dispatches ask for", "team-roles/pm.md", adj, map[string]string{agentTestState + "spawn-ledger.jsonl": agentTestLedgerRow("toolu_1", "a", "pm", "invalid-exception", "") + agentTestLedgerRow("toolu_2", "b", "pm", "invalid-exception", ""), agentPendingDoc[1:]: "# P\n"}, "", "whether the role is a party seat"},
		{"the snapshot and no deliverable", record.SnapshotName, agentTestCall("qa", ""), nil, "carries no `Deliverable: <path>` line", "the pipeline's snapshot"},
		{"the session's kind", "lead.jsonl", agentTestCall("qa", ""), nil, "carries no `Deliverable: <path>` line", "whether this session is an update"},
		{"a seat's brief that is not there", "-", seat("nowhere.md"), nil, "", "the check of the party seat"},
		{"a seat's brief that is too long", "-", seat(agentTestState + "planning-artifacts/b.md"), map[string]string{agentTestState + "planning-artifacts/b.md": strings.Repeat("x", record.BriefLimit+1)}, "", "the check of the party seat"},
		{"a seat's brief outside the briefs' place", "-", seat("out/b.md"), map[string]string{"out/b.md": "x\n"}, "", "the check of the party seat"},
		{"the checks of a gate", agentTestNonce + ".tsv", gate, map[string]string{agentTestPlan: agentTestPlanText("close", "none", ""), agentTestState + ".gate-checkpoint/" + agentTestNonce + ".tsv": "26\tPASS\tx\n"}, "no gate checkpoint ledger", ""},
		{"the pin", "-", agentTestCall("qa", agentTestDL), map[string]string{".claude/settings.json": `{"aiDlcRoles":{"qa":{"model":3}}}`}, "", "the model the role is pinned to"},
		{"settings that go on", "-", map[string]any{"prompt": "role: qa" + agentTestDL}, map[string]string{".claude/settings.json": agentTestSettings + "x"}, "", "the project's settings"},
		{"the brief", "b.md", brief, map[string]string{agentTestState + "planning-artifacts/b.md": "x\n"}, "could not be read", ""},
		{"the transcript", "lead.jsonl", agentTestCall("qa", agentTestDL), nil, "", "a re-send after the agent limit"},
		{"the escalations", "pending.md", adj, esc, "", "the spawn waivers"},
		{"the ended teammates", "subagent-context.jsonl", adj, esc, "", "the spawn waivers"},
		{"the plan", ".plan", gate, nil, "names no readable plan", "the gate plan"},
		{"the step", agentStepImplementation, gate, nil, "", "the gate plan"},
		{"the role files", "team-roles", agentTestCall("pm", agentTestDL+"\nshard: none (x)"), nil, "", "the role files"},
		{"the snapshot", record.SnapshotName, gate, nil, "", "the pipeline's snapshot"},
	} {
		w := agentTestOwn(t, shared)
		agentTestPlant(t, w.Root, agentTestTree(), k.files)
		w.FS = agentTestFS{w.FS, []string{k.file}}
		first, _ := agentTestRun(w, agentTestCase{in: k.in}.payload(t, w.Root))
		if (k.deny == "") != (first.Deny == "") || !strings.Contains(first.Deny, k.deny) || !strings.Contains(first.Message, k.say) || k.say != "" && strings.Count(first.Message, k.say) != 1 {
			t.Errorf("%s: %+v", k.name, first)
		}
	}
}

// A row that cannot be written stops no dispatch, and is told.
func TestAgentDispatchNoRow(t *testing.T) {
	w, _ := basetest.World(t, basetest.Installed())
	agentTestPlant(t, w.Root, agentTestTree())
	if err := os.Mkdir(record.SpawnLedgerPath(w), 0o755); err != nil {
		t.Fatal(err)
	}
	first, second := agentTestRun(w, agentTestQA(t, w))
	if first.Deny != "" || second.Rewrite == nil || !strings.Contains(second.Message, "the record of this dispatch") {
		t.Errorf("got %+v and %+v", first, second)
	}
}

// A judgement serves the call it was made for, and no other.
func TestAgentDispatchOtherCall(t *testing.T) {
	w, _ := basetest.World(t, basetest.Installed())
	agentTestPlant(t, w.Root, agentTestTree())
	p := agentTestQA(t, w)
	agentDispatchJudgeRow(w, p)
	other := p
	other.ToolUseID = "toolu_other"
	if got := agentDispatchApplyRow(w, other); got.Rewrite != nil || agentTestNewRow(w.Root) != "" {
		t.Errorf("another call gets %+v", got)
	}
	p.ToolUseID, p.ToolName = "toolu_bash", "Bash"
	if first, second := agentTestRun(w, p); first.Deny != "" || second.Rewrite != nil || agentTestNewRow(w.Root) != "" {
		t.Errorf("another tool's call: %+v, %+v", first, second)
	}
}

// agentTestBriefFS answers for the brief with a size of its own, and can fail to read it.
type agentTestBriefFS struct {
	base.FS
	size int64
	fail bool
}

func (f agentTestBriefFS) Lstat(path string) (base.Info, error) {
	st, err := f.FS.Lstat(path)
	if strings.HasSuffix(path, "/b.md") {
		st.Size = f.size
	}
	return st, err
}

func (f agentTestBriefFS) ReadFile(path string) ([]byte, error) {
	if f.fail && strings.HasSuffix(path, "/b.md") {
		return nil, errAgentTest
	}
	return f.FS.ReadFile(path)
}

// A brief past the limit is no part of the prompt: neither one that is found so, which is not read, nor one that grew
// after it was looked at.
func TestAgentDispatchLongBrief(t *testing.T) {
	shared, _ := basetest.World(t, basetest.Installed())
	name := agentTestState + "planning-artifacts/b.md"
	text := func(n int) string { return "shard: none (x)\n" + strings.Repeat("x", n-16) }
	for _, k := range []struct {
		name string
		n    int
		fs   func(base.FS) base.FS
		read bool
	}{
		{"at the limit", record.BriefLimit, func(fs base.FS) base.FS { return fs }, true},
		{"one past it", record.BriefLimit + 1, func(fs base.FS) base.FS { return fs }, false},
		{"one past it is not read", record.BriefLimit + 1, func(fs base.FS) base.FS { return agentTestBriefFS{fs, record.BriefLimit + 1, true} }, false},
		{"one that grew", record.BriefLimit + 1, func(fs base.FS) base.FS { return agentTestBriefFS{fs, 1, false} }, false},
	} {
		w := agentTestOwn(t, shared)
		agentTestPlant(t, w.Root, agentTestTree(), map[string]string{name: text(k.n)})
		w.FS = k.fs(w.FS)
		first, _ := agentTestRun(w, agentTestCase{in: agentTestCall("adversary", agentTestDL+"\nBrief: "+name)}.payload(t, w.Root))
		if got := first.Deny != ""; got != k.read || strings.Contains(first.Deny, "could not be read") {
			t.Errorf("%s: refused %v (%s)", k.name, got, first.Deny)
		}
	}
}

// A project whose role files' place is no directory has no roles to judge by.
func TestAgentDispatchNoRoles(t *testing.T) {
	w, _ := basetest.World(t, basetest.Installed())
	agentTestPlant(t, w.Root, agentTestTree())
	if err := os.RemoveAll(filepath.Join(w.Root, agentTestRoles)); err != nil {
		t.Fatal(err)
	}
	agentTestPlant(t, w.Root, map[string]string{strings.TrimSuffix(agentTestRoles, "/"): "x\n"})
	if first, second := agentTestRun(w, agentTestQA(t, w)); first.Deny != "" || second.Rewrite != nil || agentTestNewRow(w.Root) != "" {
		t.Errorf("got %+v and %+v", first, second)
	}
}

// A call whose input another check left without a prompt to correct is told of, and still recorded.
func TestAgentDispatchNoCorrection(t *testing.T) {
	shared, _ := basetest.World(t, basetest.Installed())
	for input, why := range map[string]string{`[1]`: "its input is no JSON object", `{"prompt":3}`: "its prompt is no text"} {
		w := agentTestOwn(t, shared)
		agentTestPlant(t, w.Root, agentTestTree(), map[string]string{agentTestSnapDir + "dev.md": "-"})
		p := agentTestCase{in: map[string]any{"prompt": "x" + agentTestDL, "subagent_type": "dev"}}.payload(t, w.Root)
		p.ContextLeft = FrameContextCap
		agentDispatchJudgeRow(w, p)
		p.ToolInput = json.RawMessage(input)
		if got := agentDispatchApplyRow(w, p); got.Rewrite != nil || got.Allow != "" || !strings.Contains(got.Message, why) || agentTestNewRow(w.Root) == "" {
			t.Errorf("%s: %+v", input, got)
		}
	}
}

func TestAgentDispatchRowBytes(t *testing.T) {
	w, c := basetest.World(t, basetest.Installed())
	c.SetNow(time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC))
	agentTestPlant(t, w.Root, agentTestTree())
	agentTestRun(w, agentTestQA(t, w))
	want := `{"v":1,"ts":"2030-01-02T03:04:05Z","sprint":291,"name":null,"role":"qa","model_pinned":"claude-opus-x[1m]","tier_pinned":"opus","model_requested":"haiku","model_bound":"opus","effort_bound":null,"role_contract_cited":true,"contract_via":"prompt","role_file_readable":true,"definition_bound":false,"definition_stale":false,"name_stripped":null,"tool_use_id":"toolu_new","parent_agent_id":"","shard":null,"invoked_bound":true}`
	if got := agentTestNewRow(w.Root); got != want {
		t.Errorf("row %s\nwant %s", got, want)
	}
}

func TestAgentScalar(t *testing.T) {
	for raw, want := range map[string]string{``: "", `null`: "", `false`: "", `7`: "7", `"a\u0000b\n\n"`: "ab", `"false"`: "false", `[1]`: "[1]"} {
		if got := agentScalar(json.RawMessage(raw)); got != want {
			t.Errorf("%s: %q, want %q", raw, got, want)
		}
	}
}

func TestAgentPlanPath(t *testing.T) {
	const place = agentTestState + "implementation-artifacts/s1/gate-transition/"
	for named, want := range map[string]string{
		place + "7-g1-p1.plan": place + "7-g1-p1.plan", "/r/" + place + "a.plan": place + "a.plan", "/q/" + place + "a.plan": "", "/" + place + "a.plan": "",
		place + "../" + "a.plan": "", place + "./a.plan": "", place + "a.txt": "", "out/" + place + "a.plan": "", "a.plan": "", "": "",
	} {
		if got := agentPlanPath("/r/", named); got != want {
			t.Errorf("%q: %q, want %q", named, got, want)
		}
	}
}

// The refusal of a larger reviewer at a closing writer's plan carries no remedy that runs the gate transition again.
func TestAgentPlanClosingWriterRemedy(t *testing.T) {
	why := agentPlanRefusal(agentPlanAsk{Role: agentRoleReviewer + agentEscalated, Lines: agentLines{Shard: "1/1 7", Plan: agentTestPlan}, File: agentPlanFile{Gate: "close"}, There: true})
	if !strings.Contains(why, "plain `code-reviewer`") || strings.Contains(why, agentPlanRemedy()) {
		t.Errorf("refused with %q", why)
	}
}

// agentTestNoSprint is in what is said of a dispatch whose snapshot names no sprint.
const agentTestNoSprint = "names no sprint that can be read"

// A sprint that is not read: the dispatch goes through and says so, and what it says mends it. The commands are typed as
// they are printed; where one is refused, the snapshot is written as the operator is told to. The next dispatch carries
// the sprint and says nothing.
func TestAgentDispatchSprintMended(t *testing.T) {
	shared, _ := basetest.World(t, basetest.Installed())
	section := "\n## " + record.SnapshotSectionSprint + "\n"
	for _, c := range []struct {
		name, sprint string
		add, refused bool // the section is missing, so the second command goes first; the first command is refused
	}{
		{name: "a line that is indented", sprint: section + "  - sprint_id: 37\n"},
		{name: "a word", sprint: section + "- sprint_id: none\n"},
		{name: "no line", sprint: section + "- sprint_name: x\n"},
		{name: "two lines", sprint: section + "- sprint_id: none\n- sprint_id: TBD\n", refused: true},
		{name: "a line that is a part of the one above it", sprint: section + "- sprint_name: x\n  - sprint_id: 37\n", refused: true},
		{name: "a line above the first section", sprint: "- sprint_id: none\n", add: true, refused: true},
		{name: "no section", add: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			w := agentTestOwn(t, shared)
			head := "## Pipeline Position\n- current_step_file: " + agentStepImplementation + "\n"
			text := head + c.sprint
			if strings.HasPrefix(c.sprint, "- ") {
				text = c.sprint + "\n" + head
			}
			agentTestPlant(t, w.Root, agentTestTree(), map[string]string{agentTestState + record.SnapshotName: text})
			call := agentTestCase{in: agentTestCall("qa", agentTestDL)}
			first, second := agentTestRun(w, call.payload(t, w.Root))
			if row := agentTestNewRow(w.Root); first.Deny != "" || !strings.Contains(row, `"sprint":null`) || !strings.Contains(second.Context, agentTestNoSprint) {
				t.Fatalf("refused %q, said %q, row %s", first.Deny, second.Context, row)
			}
			said := strings.Split(strings.ReplaceAll(second.Context, "<N>", "38"), "`") // what stands between ticks has the odd places
			if len(said) != 9 {
				t.Fatalf("not two commands, a line and a heading: %q", second.Context)
			}
			typed := []string{said[1]}
			if c.add {
				typed = []string{said[3], said[1]}
			}
			for _, command := range typed {
				_, args, found := strings.Cut(command, " "+record.SnapshotUpdateVerb+" ")
				open, last, quoted := strings.Cut(args, "'")
				if !found || !quoted {
					t.Fatalf("no command to type: %q", command)
				}
				words := append(strings.Fields(open), strings.TrimSuffix(last, "'"))
				refused := c.refused && command == said[1]
				if res := record.SnapshotUpdate(w, words); (res.Exit != 0) != refused {
					t.Fatalf("typed %q: exit %d, want a refusal: %v", words, res.Exit, refused)
				}
			}
			if c.refused {
				agentTestPlant(t, w.Root, map[string]string{agentTestState + record.SnapshotName: head + "\n" + said[7] + "\n" + said[5] + "\n"})
			}
			if err := os.Remove(filepath.Join(w.Root, agentTestState, "spawn-ledger.jsonl")); err != nil {
				t.Fatal(err)
			}
			first, second = agentTestRun(w, call.payload(t, w.Root))
			if row := agentTestNewRow(w.Root); first.Deny != "" || !strings.Contains(row, `"sprint":38`) || second.Context != "" {
				t.Errorf("refused %q, said %q, row %s", first.Deny, second.Context, row)
			}
		})
	}
}
