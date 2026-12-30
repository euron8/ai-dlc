package checks

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// spawnSchemas copies the project's own schemas into a world.
func spawnSchemas(t *testing.T, w base.World) {
	t.Helper()
	at, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for ; at != "/"; at = filepath.Dir(at) {
		for _, d := range []string{"core/schemas", ".claude/schemas"} {
			if _, err := os.Stat(filepath.Join(at, d, "provenance-block.json")); err != nil {
				continue
			}
			for _, n := range []string{"provenance-block.json", "sprint-status.json"} {
				data, err := os.ReadFile(filepath.Join(at, d, n))
				if err != nil {
					t.Fatal(err)
				}
				spawnPut(t, w, "core/schemas/"+n, string(data))
			}
			return
		}
	}
	t.Fatal("no schema directory above the test")
}

func spawnBlock(lines ...string) string {
	mark := "SKILL_INVOCATION" + "_PROVENANCE"
	return "<!-- " + mark + " v1\n" + strings.Join(lines, "\n") + "\n" + mark + "_END -->\n"
}

// spawnFoldTexts are the files of a fold that passes, by their place in the world.
type spawnFoldTexts map[string]string

const (
	spawnFoldSlot = "plan/s7/"
	spawnFoldOne  = spawnFoldSlot + "bug-fix-oneshot-fix-it.md"
	spawnFoldRes  = spawnFoldSlot + "fold-architecture-fix-it.md"
	spawnFoldTale = spawnFoldSlot + "stories/story-1.md"
)

func spawnFoldBody(skill, id, artifact string) string {
	return spawnBlock("skill: "+skill, "lens: adversarial", "invoked_at: 2026-09-24T06:40:02Z", "tool_use_id: "+id, "mode: subagent",
		"lead_role: bug-investigation.md", "artifact: "+artifact, "findings_critical: 0", "findings_major: 0", "findings_minor: 1")
}

func spawnFoldGood() spawnFoldTexts {
	return spawnFoldTexts{
		"route.md": "| Variant | Pipeline Sequence |\n|---|---|\n| full | prd -> [architecture] -> dev |\n| bug | dev |\n\n| late | architecture |\n",
		"ledger.jsonl": `{"v":1,"sprint":7,"role":"architect","tool_use_id":"toolu_fold_early","ts":"2026-09-24T01:00:00Z"}` + "\n" +
			`{"v":1,"sprint":7,"role":"adversary","tool_use_id":"toolu_fold_one","ts":"2026-09-24T02:00:00Z"}` + "\n" +
			`{"v":1,"sprint":7,"role":"architect","tool_use_id":"toolu_fold_arch","ts":"2026-09-24T03:00:00Z"}` + "\n" +
			`{"v":1,"sprint":6,"role":"architect","tool_use_id":"toolu_fold_old","ts":"2026-09-24T03:00:00Z"}` + "\n",
		spawnFoldOne:  "# One\n\n" + spawnFoldBody("bmad-review", "toolu_fold_one", spawnFoldTale),
		spawnFoldRes:  "# Fold\n\n" + spawnFoldBody("bmad-review", "toolu_fold_arch", spawnFoldTale),
		spawnFoldTale: "# Story\n\n" + spawnFoldBody("bmad-review", "toolu_fold_one", spawnFoldTale),
	}
}

func spawnFoldArgs(more ...string) []string {
	return append([]string{spawnFoldRes, spawnFoldOne, "--ledger", "ledger.jsonl", "--route", "route.md"}, more...)
}

func spawnFoldRun(t *testing.T, f spawnFoldTexts, args []string) (base.Result, *basetest.Control) {
	t.Helper()
	w, c := basetest.World(t)
	spawnSchemas(t, w)
	for p, text := range f {
		spawnPut(t, w, p, text)
	}
	return SpawnFold(w, args), c
}

func spawnFoldStatus() string {
	return strings.TrimPrefix(record.SprintViewPath("", record.SprintImplementation), "/")
}

// Must-not 41, the dispatches: each fold one change away from the one that passes.
func TestSpawnFoldJudge(t *testing.T) {
	basetest.Beside(t)
	full := spawnFoldArgs("--variant", "full")
	if got, c := spawnFoldRun(t, spawnFoldGood(), full); got.Exit != 0 || got.Values["outcome"] != SpawnOutcomePass || got.Status != "" {
		t.Fatalf("control: %+v %q", got, c.Stderr())
	}
	sub := func(p, old, with string) func(spawnFoldTexts) {
		return func(f spawnFoldTexts) {
			if !strings.Contains(f[p], old) {
				t.Fatalf("%s has no %q", p, old)
			}
			f[p] = strings.Replace(f[p], old, with, 1)
		}
	}
	for label, c := range map[string]struct {
		edit func(spawnFoldTexts)
		rule string // the finding; "" is exit 2
	}{
		"an architect before the one-shot": {sub(spawnFoldRes, "id: toolu_fold_arch", "id: toolu_fold_early"), SpawnRuleFoldArchitect},
		"an architect of another sprint":   {sub(spawnFoldRes, "id: toolu_fold_arch", "id: toolu_fold_old"), SpawnRuleFoldArchitect},
		"no architect":                     {sub(spawnFoldRes, "id: toolu_fold_arch", "id: toolu_fold_one"), SpawnRuleFoldArchitect},
		"an id on no row":                  {sub(spawnFoldRes, "id: toolu_fold_arch", "id: toolu_fold_nobody"), SpawnRuleFoldArchitect},
		"no id":                            {sub(spawnFoldRes, "id: toolu_fold_arch", "id: NOT_ACCESSIBLE"), SpawnRuleFoldArchitect},
		"an architect with no time":        {sub("ledger.jsonl", `"ts":"2026-09-24T03:00:00Z"`, `"ts":"soon"`), SpawnRuleFoldArchitect},
		"another artifact":                 {sub(spawnFoldRes, "artifact: "+spawnFoldSlot, "artifact: other/"), SpawnRuleFoldResidue},
		"no residue":                       {func(f spawnFoldTexts) { delete(f, spawnFoldRes) }, SpawnRuleFoldResidue},
		"a dispatch cited twice":           {func(f spawnFoldTexts) { f[spawnFoldSlot+"fold-architecture-aaa.md"] = f[spawnFoldRes] }, SpawnRuleFoldTwice},
		"a one-shot of no dispatch":        {sub(spawnFoldOne, "id: toolu_fold_one", "id: toolu_fold_nobody"), SpawnRuleFoldOneShot},
		"a one-shot by an architect":       {sub(spawnFoldOne, "id: toolu_fold_one", "id: toolu_fold_early"), SpawnRuleFoldOneShot},
		"a one-shot row with no time":      {sub("ledger.jsonl", `"ts":"2026-09-24T02:00:00Z"`, `"ts":""`), SpawnRuleFoldOneShot},
		"that, and a row with no id": {func(f spawnFoldTexts) {
			sub("ledger.jsonl", `"ts":"2026-09-24T02:00:00Z"`, `"ts":""`)(f)
			f["ledger.jsonl"] += `{"v":1,"sprint":7,"role":"qa"}` + "\n"
		}, SpawnRuleFoldOneShot},
		"no story":                      {func(f spawnFoldTexts) { delete(f, spawnFoldTale) }, SpawnRuleFoldStamp},
		"a story with no stamp":         {func(f spawnFoldTexts) { f[spawnFoldTale] = "# Story\n" }, SpawnRuleFoldStamp},
		"a story with an older stamp":   {sub(spawnFoldTale, "id: toolu_fold_one", "id: toolu_fold_older"), SpawnRuleFoldStamp},
		"a story with a cut stamp":      {sub(spawnFoldTale, "_END -->", ""), SpawnRuleFoldStamp},
		"a cut ledger":                  {func(f spawnFoldTexts) { f["ledger.jsonl"] += `{"v":1` }, ""},
		"no ledger":                     {func(f spawnFoldTexts) { delete(f, "ledger.jsonl") }, ""},
		"no one-shot":                   {func(f spawnFoldTexts) { delete(f, spawnFoldOne) }, ""},
		"a one-shot with no artifact":   {sub(spawnFoldOne, "artifact:", "artefact:"), ""},
		"a one-shot that gives two ids": {sub(spawnFoldOne, "mode: subagent", "tool_use_id: two"), ""},
		"a residue that gives two ids":  {sub(spawnFoldRes, "mode: subagent", "tool_use_id: two"), ""},
	} {
		f := spawnFoldGood()
		c.edit(f)
		got, ctl := spawnFoldRun(t, f, full)
		if c.rule == "" {
			if got.Exit != 2 || ctl.Stderr() == "" {
				t.Errorf("%s: %+v; want exit 2", label, got)
			}
			continue
		}
		if got.Exit != 1 || got.Values["outcome"] != SpawnOutcomeFindings || len(got.Findings) == 0 || got.Findings[0].Rule != c.rule {
			t.Errorf("%s: %+v; want finding %s", label, got, c.rule)
		}
	}
	f := spawnFoldGood()
	f[spawnFoldRes] = strings.Replace(f[spawnFoldRes], "findings_minor: 1\n", "", 1)
	if got, _ := spawnFoldRun(t, f, full); got.Exit != 1 || len(got.Findings) == 0 {
		t.Errorf("a residue whose block lacks a field: %+v", got)
	}
	// Two residues, two dispatches.
	f = spawnFoldGood()
	f[spawnFoldSlot+"fold-architecture-aaa.md"] = spawnFoldBody("bmad-review", "toolu_fold_early", "x")
	if got, _ := spawnFoldRun(t, f, full); got.Exit != 0 || got.Values["outcome"] != SpawnOutcomePass {
		t.Errorf("two residues that cite two dispatches: %+v", got)
	}
	f = spawnFoldGood()
	f[spawnFoldSlot+"bug-fix-oneshot.md"] = f[spawnFoldOne]
	args := append([]string{}, full...)
	args[1] = spawnFoldSlot + "bug-fix-oneshot.md"
	if got, _ := spawnFoldRun(t, f, args); got.Exit != 1 || got.Findings[0].Rule != SpawnRuleFoldName {
		t.Errorf("the old name: %+v", got)
	}
}

// Must-not 41, what is not judged: neither answer opens the residue, here one nobody can read.
func TestSpawnFoldNotJudged(t *testing.T) {
	run := func(f spawnFoldTexts, args []string) base.Result {
		t.Helper()
		w, _ := basetest.World(t)
		spawnSchemas(t, w)
		for p, text := range f {
			spawnPut(t, w, p, text)
		}
		spawnUnreadable(t, w, spawnFoldRes)
		return SpawnFold(w, args)
	}
	full := spawnFoldArgs("--variant", "full")
	if got := run(spawnFoldGood(), full); got.Exit != 2 {
		t.Errorf("control, a residue nobody can read: %+v", got)
	}
	if got := run(spawnFoldGood(), spawnFoldArgs("--variant", "bug")); got.Exit != 0 || got.Values["outcome"] != SpawnOutcomeNotOwed {
		t.Errorf("no architecture step: %+v", got)
	}
	f := spawnFoldGood()
	f["ledger.jsonl"] = `{"v":1,"sprint":7,"role":"architect"}` + "\n"
	if got := run(f, full); got.Exit != 0 || got.Status != "SKIP" || got.Values["outcome"] != SpawnOutcomePreAdoption {
		t.Errorf("no row with an id: %+v", got)
	}
	f = spawnFoldGood()
	f["ledger.jsonl"] += `{"v":1,"sprint":7,"role":"architect"}` + "\n"
	f[spawnFoldOne] = strings.Replace(f[spawnFoldOne], "id: toolu_fold_one", "id: toolu_fold_lost", 1)
	if got := run(f, full); got.Exit != 0 || got.Status != "SKIP" || got.Values["outcome"] != SpawnOutcomePreAdoption {
		t.Errorf("the one-shot may be a row with no id: %+v", got)
	}
}

// Must-not 41, the variant: one that cannot be read or found is never not-owed.
func TestSpawnFoldVariant(t *testing.T) {
	const status = "sprint: 7\nvariant: bug\nstatus: in_progress\n"
	for label, c := range map[string]struct {
		snapshot, status string
		more             []string
		exit             int
		outcome          string
	}{
		"the snapshot's":                  {"- pipeline_variant: bug\n", "", nil, 0, SpawnOutcomeNotOwed},
		"the sprint status's":             {"- **Variant:** bug\n", status, nil, 0, SpawnOutcomeNotOwed},
		"both, the same":                  {"pipeline_variant: bug\n", status, nil, 0, SpawnOutcomeNotOwed},
		"none, so the fold is owed":       {"", "", nil, 0, SpawnOutcomePass},
		"the two differ":                  {"pipeline_variant: full\n", status, nil, 2, ""},
		"the flag and the status differ":  {"", status, []string{"--variant", "full"}, 2, ""},
		"no row of the table":             {"pipeline_variant: Bug\n", "", nil, 2, ""},
		"a row after the table":           {"", "", []string{"--variant", "late"}, 2, ""},
		"two variant lines":               {"", status + "variant: full\n", nil, 2, ""},
		"an empty flag":                   {"", "", []string{"--variant", ""}, 2, ""},
		"a named snapshot that is absent": {"", "", []string{"--snapshot", "none.md"}, 2, ""},
		"a named status that is absent":   {"", "", []string{"--sprint-status", "none.yaml"}, 2, ""},
		"a named status":                  {"", "", []string{"--sprint-status", "other.yaml"}, 0, SpawnOutcomeNotOwed},
	} {
		f := spawnFoldGood()
		f["other.yaml"] = status
		w, ctl := basetest.World(t)
		if c.snapshot != "" {
			f[strings.TrimPrefix(record.SnapshotPath(w), w.Root+"/")] = c.snapshot
		}
		if c.status != "" {
			f[spawnFoldStatus()] = c.status
		}
		spawnSchemas(t, w)
		for p, text := range f {
			spawnPut(t, w, p, text)
		}
		if got := SpawnFold(w, spawnFoldArgs(c.more...)); got.Exit != c.exit || got.Values["outcome"] != c.outcome {
			t.Errorf("%s: %+v %q; want %d %q", label, got, ctl.Stderr(), c.exit, c.outcome)
		}
	}
}

func TestSpawnSnapshotVariant(t *testing.T) {
	for text, want := range map[string]string{
		"pipeline_variant: bug": "bug", "- **pipeline_variant:** `bug` (x)": "bug", "x\n  - pipeline_variant:\tbug\n": "bug",
		"```\npipeline_variant: a\n```\npipeline_variant: b": "b", "<!-- pipeline_variant: a -->\npipeline_variant: b": "b",
		"<!--\npipeline_variant: a\n-->\npipeline_variant: b": "b", "the pipeline_variant: a": "", "": "", "pipeline_variant:": "",
		"pipeline_variant: bug\u00a0x": "bug\u00a0x",
	} {
		if got := spawnSnapshotVariant(text); got != want {
			t.Errorf("%q: %q, want %q", text, got, want)
		}
	}
}

func TestSpawnStatusVariant(t *testing.T) {
	for text, want := range map[string]bool{"variant: bug\n": true, "variant: \"bug\" # x\n": true, "variant: 'bug'\r\n": true,
		"variant: bug full\n": false, "variant: bug\nvariant: bug\n": false, "variant: \"bug'\n": false, "variant: bugs\n": false, " variant: bug\n": false} {
		if err := spawnStatusVariant([]byte(text), "bug"); (err == nil) != want {
			t.Errorf("%q: %v", text, err)
		}
	}
	if err := spawnStatusVariant([]byte("sprint: 7\n"), ""); err != nil {
		t.Error(err)
	}
}

func TestSpawnEpoch(t *testing.T) {
	z, _ := spawnEpoch("2026-09-24T03:00:00Z")
	for ts, want := range map[string]int64{"2026-09-24T03:00Z": 0, "2026-09-24T03:00:00.9Z": 0, "2026-09-24T05:00:00+02:00": 0, "2026-09-24T01:30:00-0130": 0, "2026-09-24T02:59:59Z": -1} {
		if got, ok := spawnEpoch(ts); !ok || got-z != want {
			t.Errorf("%s: %d %v", ts, got-z, ok)
		}
	}
	for _, ts := range []string{"", "2026-09-24", "2026-09-24T03:00:00", "2026-13-24T03:00:00Z", "2026-02-30T03:00:00Z", "２026-09-24T03:00:00Z", "2026-09-24T03:00:00Z\n", "2026-09-24T25:00:00Z"} {
		if _, ok := spawnEpoch(ts); ok {
			t.Errorf("%q was read as a time", ts)
		}
	}
}

func TestSpawnFoldNames(t *testing.T) {
	for name, want := range map[string]string{"bug-fix-oneshot-a-b.md": "a-b", "bug-fix-oneshot-.md": "", "bug-fix-oneshot-a.txt": "", "Bug-fix-oneshot-a.md": "", "bug-fix-oneshot.md": ""} {
		if slug, why := spawnFoldSlug(name); slug != want || (why == "") != (want != "") {
			t.Errorf("%s: %q %q", name, slug, why)
		}
	}
	for dir, want := range map[string]bool{"s7": true, "S7": false, "7": false, "s07": false, "s7b": false, "": false, "s７": false} {
		if _, ok := spawnFoldSprint(dir); ok != want {
			t.Errorf("%q: %v", dir, ok)
		}
	}
}

// What follows the refusal of two records that differ: commands only where both were read with no flag naming them,
// and each only where the value it writes is a row of the variant table. Each line of stderr is held whole.
func TestSpawnFoldVariantWayOut(t *testing.T) {
	const (
		set      = "  scripts/ai-dlc/go/ai-dlc sprint set --variant "
		update   = "  scripts/ai-dlc/go/ai-dlc snapshot update --set pipeline_variant "
		section  = " 'Pipeline Position'"
		rerouted = "If "
		asked    = " is the sprint's variant, bring the views into line with:"
		wrong    = "If the snapshot is wrong, give it the variant the sprint status holds:"
		give     = "To give the snapshot the variant the sprint status holds:"
		none     = "The snapshot's variant is still none. To give it the one the sprint status holds:"
	)
	table := "| Variant | Pipeline Sequence |\n|---|---|\n| full | architecture |\n| bug | dev |\n| a b | dev |\n"
	for _, c := range []struct {
		label, snapshot, status, flag string // flag names, with its own path, what the call reads by itself
		noRoute                       bool
		more                          []string // the lines after the refusal
	}{
		{"two rows of the table", "full", "bug", "", false, []string{rerouted + "full" + asked, set + "full", wrong, update + "bug" + section}},
		{"the other way round", "bug", "full", "", false, []string{rerouted + "bug" + asked, set + "bug", wrong, update + "full" + section}},
		{"a snapshot at none", "none", "bug", "", false, []string{none, update + "bug" + section}},
		{"only the status is a row", "Bug", "bug", "", false, []string{give, update + "bug" + section}},
		{"only the snapshot is a row", "full", "Bug", "", false, []string{rerouted + "full" + asked, set + "full"}},
		{"a status that is a row and no word", "full", `"a b"`, "", false, []string{rerouted + "full" + asked, set + "full"}},
		{"neither is a row", "Bug", "Full", "", false, nil},
		{"none, and a status that is no row", "none", "Bug", "", false, nil},
		{"none, and a row that is no word", "none", `"a b"`, "", false, nil},
		{"--variant", "full", "bug", "--variant", false, nil},
		{"--snapshot", "full", "bug", "--snapshot", false, nil},
		{"--sprint-status", "full", "bug", "--sprint-status", false, nil},
		{"no route step", "full", "bug", "", true, []string{SpawnFoldVerb + ": no command is given: the route step: route.md is not there"}},
	} {
		w, ctl := basetest.World(t)
		spawnSchemas(t, w)
		f := spawnFoldGood()
		f["route.md"] = table
		if c.noRoute {
			delete(f, "route.md")
		}
		snapshot, view := record.SnapshotPath(w), record.SprintViewPath(w.Root, record.SprintImplementation)
		f[strings.TrimPrefix(snapshot, w.Root+"/")] = "pipeline_variant: " + c.snapshot + "\n"
		f[spawnFoldStatus()] = "sprint: 7\nvariant: " + c.status + "\nstatus: in_progress\n"
		for p, text := range f {
			spawnPut(t, w, p, text)
		}
		from := snapshot
		var args []string
		switch c.flag {
		case "--variant":
			from, args = "--variant", []string{c.flag, c.snapshot}
		case "--snapshot":
			args = []string{c.flag, snapshot}
		case "--sprint-status":
			args = []string{c.flag, view}
		}
		want := SpawnFoldVerb + ": " + from + " says variant " + c.snapshot + " and " + view + " says " + strings.Trim(c.status, `"`) + ": make the two records agree\n"
		for _, ln := range c.more {
			want += ln + "\n"
		}
		if got := SpawnFold(w, spawnFoldArgs(args...)); got.Exit != 2 || ctl.Stderr() != want {
			t.Errorf("%s: exit %d\n%q\nwant\n%q", c.label, got.Exit, ctl.Stderr(), want)
		}
	}
}
