package checks

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

const spawnGood = `{"name":"d1","role":"dev","tool_use_id":"A","role_contract_cited":true,"model_bound":"opus","tier_pinned":"opus","shard":"1/1 x"}`

var spawnTestArgs = []string{"--ledger", "state/ledger.jsonl", "--sprint", "S7", "--settings", "conf/settings.json"}

// spawnEnded puts the rows of ended teammates and gives the arguments that name them.
func spawnEnded(t *testing.T, w base.World, lines ...string) []string {
	spawnPut(t, w, "state/ended.jsonl", strings.Join(lines, "\n")+"\n")
	return append(append([]string{}, spawnTestArgs...), "--probe", "state/ended.jsonl")
}

func spawnWant(t *testing.T, label string, got base.Result, exit int, outcome string, values ...string) {
	t.Helper()
	if got.Exit != exit || got.Values["outcome"] != outcome {
		t.Errorf("%s: exit %d outcome %q, want %d %q: %+v", label, got.Exit, got.Values["outcome"], exit, outcome, got.Findings)
	}
	for i := 0; i+1 < len(values); i += 2 {
		if v := got.Values[values[i]]; v != values[i+1] {
			t.Errorf("%s: %s is %q, want %q", label, values[i], v, values[i+1])
		}
	}
	if exit == 1 && len(got.Findings) == 0 {
		t.Errorf("%s: exit 1 with no finding", label)
	}
}

// Must-not 33: a ledger that cannot be read whole is no answer, and one with no row of the sprint is no pass.
func TestSpawnLedgerStates(t *testing.T) {
	basetest.Beside(t)
	w, _ := spawnWorld(t, spawnGood)
	spawnWant(t, "control", Spawn(w, spawnTestArgs), 0, SpawnOutcomePass, "checked", "1", "insprint", "1")
	pre := func(label string, args []string) {
		t.Helper()
		got := Spawn(w, args)
		spawnWant(t, label, got, 0, SpawnOutcomePreLedger)
		if got.Status != "SKIP" || got.Reason != "pre-adoption" {
			t.Errorf("%s: status %q reason %q", label, got.Status, got.Reason)
		}
	}
	other := append([]string{}, spawnTestArgs...)
	other[3] = "8"
	pre("no row of the sprint", other)
	spawnPut(t, w, "state/ledger.jsonl", "")
	pre("an empty ledger", spawnTestArgs)
	os.Remove(filepath.Join(w.Root, "state/ledger.jsonl"))
	pre("no ledger", spawnTestArgs)

	good := strings.Join(spawnTestLines(t, spawnGood), "\n") + "\n"
	for label, breakIt := range map[string]func(w base.World, args []string) []string{
		"a cut line":        func(w base.World, a []string) []string { spawnPut(t, w, a[1], good+`{"v":1,"spr`); return a },
		"a line of no JSON": func(w base.World, a []string) []string { spawnPut(t, w, a[1], good+"oops\n"); return a },
		"a line of a list":  func(w base.World, a []string) []string { spawnPut(t, w, a[1], good+"[]\n"); return a },
		"a role of a number": func(w base.World, a []string) []string {
			spawnPut(t, w, a[1], strings.Replace(good, `"role":"dev"`, `"role":5`, 1))
			return a
		},
		"an unreadable ledger":       func(w base.World, a []string) []string { spawnUnreadable(t, w, a[1]); return a },
		"a directory for ledger":     func(w base.World, a []string) []string { a[1] = "state"; return a },
		"settings of no JSON":        func(w base.World, a []string) []string { spawnPut(t, w, a[5], "{"); return a },
		"no settings file":           func(w base.World, a []string) []string { a[5] = "conf/none.json"; return a },
		"a cut probe line":           func(w base.World, a []string) []string { return spawnEnded(t, w, `{"tool_use_id":"A"`) },
		"no escalation file":         func(w base.World, a []string) []string { return append(a, "--escalations", "none.md") },
		"a directory of escalations": func(w base.World, a []string) []string { return append(a, "--escalations", "state") },
		"a dangling escalation link": func(w base.World, a []string) []string {
			os.Symlink("gone", filepath.Join(w.Root, "esc.md"))
			return append(a, "--escalations", "esc.md")
		},
		"an escalation line a no-break space decides": func(w base.World, a []string) []string {
			spawnPut(t, w, "esc.md", "## x\nCheck\u00a05\n")
			return append(a, "--escalations", "esc.md")
		},
		"no sprint number":     func(w base.World, a []string) []string { a[3] = "S7b"; return a },
		"a sprint with a zero": func(w base.World, a []string) []string { a[3] = "07"; return a },
		"no --sprint":          func(w base.World, a []string) []string { return append(a[:2:2], a[4:]...) },
		"a flag with no value": func(w base.World, a []string) []string { return append(a, "--probe") },
		"an unknown flag":      func(w base.World, a []string) []string { return append(a, "--all", "x") },
		"a flag given twice":   func(w base.World, a []string) []string { return append(a, "--sprint", "7") },
		"two probe files":      func(w base.World, a []string) []string { return append(a, "--probe", "x", "--context", "y") },
	} {
		w, c := spawnWorld(t, spawnGood)
		got := Spawn(w, breakIt(w, append([]string{}, spawnTestArgs...)))
		if got.Exit != 2 || got.Values["outcome"] != "" || c.Stderr() == "" {
			t.Errorf("%s: %+v, stderr %q; want exit 2 and a line", label, got, c.Stderr())
		}
	}
}

// Must-not 34 and 35: every role arm, each beside the row that passes it.
func TestSpawnRoleArms(t *testing.T) {
	basetest.Beside(t)
	const effort = `{"name":"d1","role":"dev","tool_use_id":"A","role_contract_cited":true,"tier_pinned":"opus","definition_bound":true,"effort_bound":"high"}`
	ran := func(model, effort, version string) string {
		return `{"v":3,"tool_use_id":"A","agent_id":"a1","model":"` + model + `","effort":"` + effort + `","transcript_version":"` + version + `"}`
	}
	for _, c := range []struct {
		label, row, ended string
		exit              int
		outcome           string
		values            []string
	}{
		{"unreadable role file", `{"role":"dev","role_file_readable":false,"role_contract_cited":true,"tier_pinned":"opus"}`, "", 1, SpawnOutcomeFindings, []string{"unreadable", "1", "violations", "1"}},
		{"no citation", `{"role":"dev","tier_pinned":"opus"}`, "", 1, SpawnOutcomeFindings, []string{"uncited", "1", "violation-rows", "-\tcite\t-"}},
		{"another model than bound, old row", `{"role":"dev","role_contract_cited":true,"model_bound":"claude-sonnet-5"}`, "", 1, SpawnOutcomeFindings, []string{"mismatch", "1", "tier-legacy", "1"}},
		{"the bound model, old row", `{"role":"dev","role_contract_cited":true,"model_bound":"claude-opus-5[1m]"}`, "", 0, SpawnOutcomePass, []string{"mismatch", "0", "tier-legacy", "1"}},
		{"an asked model the guard replaced", `{"role":"dev","role_contract_cited":true,"model_bound":"opus","model_requested":"sonnet"}`, "", 0, SpawnOutcomePass, []string{"corrected", "1"}},
		{"no ended row", effort, "", 0, SpawnOutcomePass, []string{"tier-pending", "1", "effort-pending", "1", "tier-ok", "0", "effort-ok", "0"}},
		{"ran as bound", effort, ran("claude-opus-5", "high", "2.1.300"), 0, SpawnOutcomePass, []string{"tier-ok", "1", "effort-ok", "1"}},
		{"ran on another model", effort, ran("claude-sonnet-5", "high", "2.1.300"), 1, SpawnOutcomeFindings, []string{"mismatch", "1", "violation-rows", "A\ttier\t-"}},
		{"ran at another effort", effort, ran("claude-opus-5", "low", "2.1.300"), 1, SpawnOutcomeFindings, []string{"effort-mismatch", "1", "violation-rows", "A\teffort\t-"}},
		{"no model produced the turn", effort, ran("<synthetic>", "", ""), 0, SpawnOutcomePass, []string{"tier-pending", "1", "effort-pending", "1"}},
		{"an effort that is no evidence", effort, ran("claude-opus-4-8", "low", "2.1.266"), 0, SpawnOutcomePass, []string{"effort-refused", "1", "effort-ok", "0"}},
		{"the first version that is evidence", effort, ran("claude-opus-4-8", "low", "2.1.267"), 1, SpawnOutcomeFindings, []string{"effort-mismatch", "1"}},
		{"judged by the pin at dispatch", strings.Replace(effort, `"opus"`, `"sonnet"`, 1), ran("claude-sonnet-5", "high", "2.1.300"), 0, SpawnOutcomePass, []string{"tier-ok", "1", "tier-repinned", "1"}},
		{"not judged by today's pin", strings.Replace(effort, `"opus"`, `"sonnet"`, 1), ran("claude-opus-5", "high", "2.1.300"), 1, SpawnOutcomeFindings, []string{"mismatch", "1"}},
		{"a null pin at dispatch", `{"role":"dev","role_contract_cited":true,"model_bound":"claude-sonnet-5","tier_pinned":null}`, "", 0, SpawnOutcomeNoPin, []string{"unpinned", "1", "tier-legacy", "0"}},
		{"no role is bound", `{"name":"dev-1","role":"fork"}`, "", 0, SpawnOutcomeNoRole, []string{"checked", "0", "outscope", "1", "suspect", "1", "outscope-roles", "fork"}},
		{"another program's row", `{"role":"dev","v":"none"}`, "", 0, SpawnOutcomeNoRole, []string{"foreign", "1", "insprint", "1"}},
	} {
		w, _ := spawnWorld(t, c.row)
		args := spawnTestArgs
		if c.ended != "" {
			args = spawnEnded(t, w, c.ended)
		}
		spawnWant(t, c.label, Spawn(w, args), c.exit, c.outcome, c.values...)
	}
	// The last ended row of an id is the one that counts.
	w, _ := spawnWorld(t, effort)
	spawnWant(t, "two ended rows", Spawn(w, spawnEnded(t, w, ran("claude-opus-5", "high", "2.1.300"), ran("claude-sonnet-5", "high", "2.1.300"))), 1, SpawnOutcomeFindings, "mismatch", "1")
	w, _ = spawnWorld(t, strings.Replace(effort, `"high"`, `"highest"`, 1))
	if got := Spawn(w, spawnTestArgs); got.Exit != 2 {
		t.Errorf("an effort that is no level: %+v", got)
	}
}

// Every level of the one list may be bound at dispatch, and nothing that is near one.
func TestSpawnEffortLevels(t *testing.T) {
	levels := record.EffortLevels()
	if len(levels) < 3 {
		t.Fatalf("the list of effort levels: %q", levels)
	}
	row := func(level string) string {
		return `{"role":"dev","role_contract_cited":true,"tier_pinned":"opus","definition_bound":true,"effort_bound":"` + level + `"}`
	}
	for _, level := range levels {
		w, _ := spawnWorld(t, row(level))
		spawnWant(t, level, Spawn(w, spawnTestArgs), 0, SpawnOutcomePass)
	}
	for _, level := range []string{"High", "high ", "maximum", "xx-high"} {
		w, c := spawnWorld(t, row(level))
		if got := Spawn(w, spawnTestArgs); got.Exit != 2 || !strings.Contains(c.Stderr(), "is no effort level") {
			t.Errorf("%q: %+v, %q", level, got, c.Stderr())
		}
	}
}

// Must-not 36 and 37.
func TestSpawnShardArms(t *testing.T) {
	const bad = `{"name":"u1","role":"code-reviewer","tool_use_id":"V","shard":"invalid-exception","shard_raw":"none (5)"}`
	const cross = `{"name":"x1","role":"adversary","tool_use_id":"V","shard":"cross/3 g1/1 1,3"}`
	w, _ := spawnWorld(t, bad)
	spawnWant(t, "an invented exception, no row in scope", Spawn(w, spawnTestArgs), 1, SpawnOutcomeFindings, "checked", "0", "shard-viol", "1", "violation-rows", "V\tshard\t-")
	w, _ = spawnWorld(t, cross)
	spawnWant(t, "a cross review that leaves out a part", Spawn(w, spawnTestArgs), 1, SpawnOutcomeFindings, "checked", "0", "shard-cov", "1", "violation-rows", "V\tcover\t-")
	w, _ = spawnWorld(t, strings.Replace(cross, "1,3", "1,2,3", 1))
	spawnWant(t, "a cross review of every part", Spawn(w, spawnTestArgs), 0, SpawnOutcomeNoRole, "shard-ok", "1")
	w, _ = spawnWorld(t, spawnGood, strings.Replace(bad, `"invalid-exception"`, "null", 1), `{"role":"adversary"}`, `{"role":"ux","shard":"1/1 a"}`, `{"role":"dev","role_contract_cited":true,"tier_pinned":"opus"}`)
	spawnWant(t, "no shard line", Spawn(w, spawnTestArgs), 1, SpawnOutcomeFindings, "shard-warn", "1", "shard-viol", "0") // the ux row cites no contract
	fix := `{"name":"u2","role":"code-reviewer","tool_use_id":"R","shard":"1/1 a","remediates":"V"}`
	w, _ = spawnWorld(t, bad, fix)
	spawnWant(t, "repaired", Spawn(w, spawnEnded(t, w, `{"v":3,"tool_use_id":"R"}`)), 0, SpawnOutcomeNoRole, "remediated", "1", "shard-viol", "0")
	spawnWant(t, "the repair has not ended", Spawn(w, spawnTestArgs), 1, SpawnOutcomeFindings, "pending-remedy", "1", "shard-viol", "1")
	w, _ = spawnWorld(t, strings.Replace(bad, `"shard":`, `"role_contract_cited":true,"role_file_readable":false,"shard":`, 1), fix)
	spawnWant(t, "a repair clears no other class", Spawn(w, spawnEnded(t, w, `{"v":3,"tool_use_id":"R"}`)), 1, SpawnOutcomeFindings, "remediated", "1", "violation-rows", "V\tunread\t-")
}

// Must-not 38.
func TestSpawnRecorded(t *testing.T) {
	rows := []string{`{"name":"d1","role":"dev","tool_use_id":"T1","tier_pinned":"opus"}`, `{"name":"d2","role":"dev","tier_pinned":"opus"}`}
	entry := func(head, status, body string) string {
		return "## " + head + "\n\n**Status:** " + status + "\n\n" + body + "\n\n"
	}
	try := func(label, text string, exit int, outcome string, rows ...string) base.Result {
		t.Helper()
		w, _ := spawnWorld(t, rows...)
		spawnPut(t, w, "esc.md", text)
		got := Spawn(w, append(spawnEnded(t, w, `{"v":3,"sprint":7,"tool_use_id":"T1","agent_id":"ag9"}`, `{"v":3,"sprint":6,"tool_use_id":"T1","agent_id":"ag6"}`), "--escalations", "esc.md"))
		spawnWant(t, label, got, exit, outcome)
		if n := strings.Count(got.Values["violation-rows"], "\n") + 1; len(got.Findings) != n || got.Values["violations"] != strconv.Itoa(n) {
			t.Errorf("%s: %d finding(s), %s counted, rows %q", label, len(got.Findings), got.Values["violations"], got.Values["violation-rows"])
		}
		return got
	}
	got := try("both named", entry("S7 GATE: a", "OVERRIDDEN", "T1, and d2."), 1, SpawnOutcomeRecorded, rows...)
	if want := "T1\tcite\tS7 GATE: a\nd2\tcite\tS7 GATE: a"; got.Values["violation-rows"] != want {
		t.Errorf("rows %q, want %q", got.Values["violation-rows"], want)
	}
	try("named by the agent that ran", entry("S7 a", "OVERRIDDEN", "ag9 d2"), 1, SpawnOutcomeRecorded, rows...)
	for label, text := range map[string]string{
		"one is not named":           entry("S7 a", "OVERRIDDEN", "T1"),
		"an entry of another sprint": entry("S71 a", "OVERRIDDEN", "T1 d2"),
		"an open entry":              entry("S7 a", "OPEN", "T1 d2"),
		"a longer word":              entry("S7 a", "OVERRIDDEN", "T1 d2-b xd2"),
		"an agent of another sprint": entry("S7 a", "OVERRIDDEN", "ag6 d2"),
		"a line of two statuses":     entry("S7 a", "OPEN **Status:** OVERRIDDEN", "T1 d2"),
		"an empty file":              "",
	} {
		try(label, text, 1, SpawnOutcomeFindings, rows...)
	}
	named := entry("S7 a", "OVERRIDDEN", "T1 d2 dev")
	try("a repeated name", named, 1, SpawnOutcomeFindings, append(rows, rows[1])...)
	try("a name that is the role", named, 1, SpawnOutcomeFindings, rows[0], `{"name":"dev","role":"dev","tier_pinned":"opus"}`)
	// A heading is printed as its row's last field. One that holds a line end is quoted, so that it ends no row and
	// starts none; one that holds quotes and a backslash alone is printed as it stands.
	for _, c := range []struct{ label, head, shown string }{
		{"a heading with a line end in it", "S7 GATE: a\rb", `"S7 GATE: a\rb"`},
		{"a heading with none", `S7 GATE: "a"\rb`, `S7 GATE: "a"\rb`},
	} {
		w, out := spawnWorld(t, rows...)
		spawnPut(t, w, "esc.md", entry(c.head, "OVERRIDDEN", "T1, and d2."))
		got := Spawn(w, append(append([]string{}, spawnTestArgs...), "--escalations", "esc.md"))
		spawnWant(t, c.label, got, 1, SpawnOutcomeRecorded, "violations", "2")
		if want := "\nVIOLATION\tT1\tcite\t" + c.shown + "\nVIOLATION\td2\tcite\t" + c.shown + "\n"; !strings.Contains(out.Stdout(), want) || strings.Contains(out.Stdout(), "\r") {
			t.Errorf("%s: Stdout %q, want %q in it and no raw line end", c.label, out.Stdout(), want)
		}
	}
}

func TestSpawnPasses(t *testing.T) {
	w, _ := spawnWorld(t, spawnGood)
	spawnSchemas(t, w)
	pass := "state/planning-artifacts/s7/prd-adversarial-p1.md"
	spawnPut(t, w, pass, "x\n"+spawnBlock("skill: bmad-review", "shard_tool_use_ids: a=A cross=nobody"))
	got := Spawn(w, spawnTestArgs)
	spawnWant(t, "a merged pass", got, 0, SpawnOutcomePass, "shard-joined", "1", "shard-orphan", "1", "shard-unread", "0")
	for label, c := range map[string]struct{ body, joined, orphan string }{
		"an id on a line that goes on": {"shard_tool_use_ids: a=A\n  cross=nobody", "1", "1"},
		"a comment after the ids":      {"shard_tool_use_ids: a=A # from the ledger", "1", "0"},
		"a comment on such a line":     {"shard_tool_use_ids: a=nobody\n  b=A # from the ledger", "1", "1"},
		"the key on two lines":         {"shard_tool_use_ids: a=nobody\nshard_tool_use_ids: b=A", "1", "1"},
		"past a line that is no field": {"no field\nshard_tool_use_ids: a=nobody", "0", "1"},
		"another key":                  {"shard_tool_use_idsx: a=nobody", "0", "0"},
	} {
		spawnPut(t, w, pass, "x\n"+spawnBlock("skill: bmad-review", c.body))
		spawnWant(t, label, Spawn(w, spawnTestArgs), 0, SpawnOutcomePass, "shard-joined", c.joined, "shard-orphan", c.orphan, "shard-unread", "0")
	}
	spawnUnreadable(t, w, pass)
	spawnWant(t, "an unreadable pass", Spawn(w, spawnTestArgs), 0, SpawnOutcomePass, "shard-joined", "0", "shard-unread", "1")
}

func TestSpawnTierMatches(t *testing.T) {
	for _, c := range []struct {
		seen, key, resolved string
		want                bool
	}{{"claude-opus-5", "opus", "", true}, {"m-7", "big", "m-7[1m]", true}, {"m-7-x[1m]", "big", "m-7", true}, {"m-8", "big", "m-7[1m]", false},
		{"m-7", "big", "", false}, {"", "big", "m-7", false}, {"x", "big", "[1m]", false}, {"m-7", "big", "m-7[1m] ", false}} {
		if got := spawnTierMatches(c.seen, c.key, c.resolved); got != c.want {
			t.Errorf("%+v: %v", c, got)
		}
	}
}

func TestSpawnEffortEvidence(t *testing.T) {
	for v, want := range map[string]bool{"2.1.267": true, "2.1.266": false, "2.2.0": true, "3": true, "2": false, "2.1": false, "": false, "1.9.999": false,
		"2.1.267.0": true, "10.0.0": true, "2.1.300": true, "2.0.999": false} {
		if got, err := spawnEffortEvidence("claude-fable-5", v); got != want || err != nil {
			t.Errorf("version %q: %v", v, got)
		}
	}
	for _, v := range []string{"2.1. 300", "2.1.+300", "2.1.９９９", "2.1.300\n", ".2", "2.1.267-beta", "2.1.1e3", "2.1.3000e-1", "2.1e-0.500", "2.infinity", "2.1.inf", "2.1.300.x", "2.1."} {
		if got, err := spawnEffortEvidence("claude-opus-4-7", v); err == nil {
			t.Errorf("version %q: %v with no error", v, got)
		}
	}
	if got, err := spawnEffortEvidence("claude-opus-5", ""); !got || err != nil {
		t.Error("a model with no fixed effort was refused")
	}
}

func TestSpawnNameRole(t *testing.T) {
	for name, want := range map[string]string{"dev": "dev", "dev-1": "dev", "dev-x-1": "dev-x", "devops": "", "xdev": "", "": "", "Dev": ""} {
		if got := spawnNameRole([]string{"", "dev", "dev-x"}, name); got != want {
			t.Errorf("%q: %q", name, got)
		}
	}
}

// A sprint number is taken up to fifteen digits, and past that refused, never cut to one that fits.
func TestSpawnSprintLargest(t *testing.T) {
	if n, err := spawnSprint("S999999999999999"); n != 999999999999999 || err != nil {
		t.Errorf("fifteen digits: %d %v", n, err)
	}
	for _, s := range []string{"1000000000000000", "9223372036854775807", "9223372036854775808", "18446744073709551617", "07"} {
		if n, err := spawnSprint(s); err == nil {
			t.Errorf("%s: %d", s, n)
		}
	}
}
