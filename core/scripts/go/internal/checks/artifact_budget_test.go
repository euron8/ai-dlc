package checks

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

const artifactBudgetGood = "## Pipeline Position\n- step\n## Recent Activity\n- 2030-01-02T03:00Z began\n## In-Flight Teammates\n(none)\n"

// artifactBudgetSized is a good snapshot of exactly n bytes.
func artifactBudgetSized(n int) string {
	return artifactBudgetGood + strings.Repeat("x", n-len(artifactBudgetGood)-1) + "\n"
}

func TestArtifactBudgetRegistered(t *testing.T) {
	basetest.Beside(t)
	for _, v := range base.Verbs() {
		if v.Name == ArtifactBudgetVerb {
			if v.Usage != "[--only <name>] [--warn-only] [--fail-on <name>]... | --stamps <candidate> --payload <file> | --measure <candidate>" {
				t.Error(v.Usage)
			}
			return
		}
	}
	t.Error("not registered")
}

func TestArtifactBudgetCouldNotRun(t *testing.T) {
	basetest.Beside(t)
	f := artifactBudgetWorld(t)
	f.snap(artifactBudgetGood)
	only := []string{"--only", record.SnapshotName}
	f.want(0, only)
	f.want(2, []string{"--root", "x"}, "unknown argument", "usage:")
	f.want(2, []string{"--only", record.SnapshotName, "--measure", "x"}, "one form a call")
	for name, value := range map[string]string{artifactBudgetEnvBPT: "0", artifactBudgetEnvGrace: "ten", artifactBudgetEnvStrike: "no", "AI_DLC_BUDGET_PIPELINE_SNAPSHOT_MD": "6k"} {
		f.c.SetEnv(name, value)
		f.want(2, only, name)
		f.c.SetEnv(name, "")
	}
	f.want(0, only)
	w := f.w
	w.Root = filepath.Join(f.w.Root, "gone")
	if res := ArtifactBudget(w, only); res.Exit != 2 {
		t.Errorf("a root that is not there: exit %d", res.Exit)
	}
	w.Root = filepath.Join(f.w.Root, f.out(record.SnapshotName))
	if res := ArtifactBudget(w, only); res.Exit != 2 {
		t.Errorf("a root that is a file: exit %d", res.Exit)
	}
}

func TestArtifactBudgetUnreadable(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root reads everything")
	}
	basetest.Beside(t)
	f := artifactBudgetWorld(t)
	only := []string{"--only", record.SnapshotName}
	p := f.snap(artifactBudgetGood)
	shut := func(path string, mode os.FileMode, args []string) {
		t.Helper()
		if err := os.Chmod(path, 0); err != nil {
			t.Fatal(err)
		}
		f.want(2, args, "could not run")
		if err := os.Chmod(path, mode); err != nil {
			t.Fatal(err)
		}
		f.want(0, args)
	}
	shut(p, 0o644, only)
	shut(p, 0o644, []string{"--measure", p})
	shut(filepath.Dir(f.put(f.out("a/x.md"), "x")), 0o755, only)
	shut(f.put(artifactBudgetDocs+"prd.md", "x"), 0o644, []string{"--only", "prd.md"})
	shut(f.put(".claude/settings.json", "{}"), 0o644, []string{"--only", "prd.md"})
	shut(f.put(".claude/settings.local.json", "{}"), 0o644, []string{"--only", "prd.md"})
	shut(f.put("core/skills/ai-dlc/steps/a.md", "x"), 0o644, nil)
	// A file apart from every tree that holds artifacts is not asked about.
	f.put("docs/node_modules/a/prd.md", "x")
	os.Chmod(filepath.Join(f.w.Root, "docs/node_modules/a"), 0)
	defer os.Chmod(filepath.Join(f.w.Root, "docs/node_modules/a"), 0o755)
	f.want(0, nil)
}

func TestArtifactBudgetMeasure(t *testing.T) {
	basetest.Beside(t)
	f := artifactBudgetWorld(t, basetest.In("sub"))
	p := f.put("sub/cand", strings.Repeat("\xff\x00\u00e9\n", 5)+"abc")
	res := f.want(0, []string{"--measure", "cand"}, "tokens=7 budget=6000 ceiling=6600 bytes_per_token=4\n")
	f.want(0, []string{"--measure", p}, "tokens=7 ")
	for k, v := range map[string]string{"tokens": "7", "budget": "6000", "ceiling": "6600", "bytes_per_token": "4"} {
		if res.Values[k] != v {
			t.Errorf("%s = %q, want %s", k, res.Values[k], v)
		}
	}
	f.c.SetEnv(artifactBudgetEnvBPT, "3")
	f.c.SetEnv(artifactBudgetEnvGrace, "0")
	f.c.SetEnv("AI_DLC_BUDGET_PIPELINE_SNAPSHOT_MD", "9")
	f.want(0, []string{"--measure", "cand"}, "tokens=9 budget=9 ceiling=9 bytes_per_token=3")
	for _, bad := range []string{"gone", ".", "cand/x", "/dev/null"} {
		if res := f.want(2, []string{"--measure", bad}, "!tokens="); res.Values != nil {
			t.Errorf("%s: %v", bad, res.Values)
		}
	}
}

func TestArtifactBudgetGrace(t *testing.T) {
	basetest.Beside(t)
	f := artifactBudgetWorld(t, basetest.Installed())
	only := []string{"--only", record.SnapshotName}
	rel := f.out(record.SnapshotName)
	for _, c := range []struct {
		tokens int
		exit   int
		says   string
	}{
		{6000, 0, "  ok  "}, {6001, 0, "warn  "}, {6600, 0, "within 10% grace"}, {6601, 1, "OVER  "},
	} {
		f.snap(artifactBudgetSized(c.tokens * 4))
		res := f.want(c.exit, only, c.says, rel, strconv.Itoa(c.tokens)+" tok")
		if res.Values["tokens"] != strconv.Itoa(c.tokens) || res.Values["ceiling"] != "6600" || res.Values["examined"] != "1" {
			t.Errorf("%d: %v", c.tokens, res.Values)
		}
		if (res.Values["reported"] != "") != (c.exit == 1) {
			t.Errorf("%d: reported %q", c.tokens, res.Values["reported"])
		}
	}
	res := f.want(0, append(only, "--warn-only"), "OVER", "NOT a clean result", "!PASS")
	if res.Values["reported"] != artifactBudgetSaidBreach {
		t.Errorf("reported %q", res.Values["reported"])
	}
	f.want(0, append(only, "--warn-only", "--fail-on", "gate-log.md"), "NOT a clean result")
	f.want(1, append(only, "--warn-only", "--fail-on", record.SnapshotName), "blocks despite --warn-only")
}

func TestArtifactBudgetNothingMeasured(t *testing.T) {
	basetest.Beside(t)
	f := artifactBudgetWorld(t)
	skip := func(args ...string) {
		t.Helper()
		res := f.want(0, args, "SKIP  nothing was measured", "!PASS")
		if res.Status != "SKIP" || res.Reason != "empty" || res.Values["examined"] != "0" {
			t.Errorf("%q: %+v", args, res)
		}
	}
	skip()
	skip("--only", record.SnapshotName)
	skip("--only", "prd.md")
	f.put(f.out(record.SnapshotHistoryName), strings.Repeat("x", 99999))
	f.put("docs/node_modules/"+record.SnapshotName, "x")
	skip("--only", record.SnapshotName)
	f.snap("")
	if res := f.want(0, []string{"--only", record.SnapshotName}, "PASS", "0 tok"); res.Status != "" {
		t.Errorf("an empty snapshot: %+v", res)
	}
	skip("--only", "gate-log.md")
	f.put(artifactBudgetDocs+"prd.md", "x")
	if res := f.want(0, []string{"--only", "prd.md"}, "PASS"); res.Status != "" || res.Values["examined"] != "0" {
		t.Errorf("a pool alone: %+v", res)
	}
}

func TestArtifactBudgetWhichFiles(t *testing.T) {
	basetest.Beside(t)
	f := artifactBudgetWorld(t)
	log := []string{"--only", "gate-log.md"}
	f.put(f.out("implementation-artifacts/gate-log.md"), "x")
	f.put("docs/s3/gate-log.md", "x")
	f.put(artifactBudgetDocs+"gate-log-archive.md", "x")
	f.put("docs/pre-ai-dlc/gate-log.md", "x")
	f.put("other/gate-log.md", "x")
	f.put("docs/s2-archive-old/gate-log.md", "x")
	if res := f.want(0, log); res.Values["examined"] != "2" || res.Values["tokens"] != "" {
		t.Errorf("%v", res.Values)
	}
	// A link counts for the file it leads to, once.
	big := f.put("elsewhere/log", strings.Repeat("x", 4*27501))
	link := func(to, at string) {
		if err := os.Symlink(to, filepath.Join(f.w.Root, at)); err != nil {
			t.Fatal(err)
		}
	}
	link(filepath.Join(f.w.Root, "docs/s3/gate-log.md"), f.out("gate-log.md"))
	if res := f.want(0, log); res.Values["examined"] != "2" {
		t.Errorf("a second name of one file: %v", res.Values)
	}
	link(big, artifactBudgetDocs+"gate-log.md")
	f.want(1, log, "OVER")
	// A snapshot that is there under other letters is the snapshot where the disk opens it by its name.
	p := f.put(f.out("Pipeline-Snapshot.md"), artifactBudgetGood+"## Invented\n")
	if _, err := os.Stat(filepath.Join(filepath.Dir(p), record.SnapshotName)); err != nil {
		t.Log("this disk opens a name by its stored spelling alone; the row on another spelling is skipped")
		return
	}
	f.want(1, []string{"--only", record.SnapshotName}, "unknown section: ## Invented")
}

// Each shape finding, what the sweep answers for it alone, under --warn-only, and with the snapshot hardened.
func TestArtifactBudgetSnapshotFindings(t *testing.T) {
	basetest.Beside(t)
	f := artifactBudgetWorld(t)
	f.session("a1")
	f.ledger(artifactBudgetSpawn(artifactBudgetAgo(60), "dev", "a1") + artifactBudgetSpawn(artifactBudgetAgo(30), "pm", "p1"))
	flight := func(agent, role, at, status string) string {
		return "## Pipeline Position\n" + artifactBudgetHead + artifactBudgetFlight(agent, role, at, status)
	}
	const name = record.SnapshotName
	for _, c := range []struct {
		what, text, said string
		soft             int // the exit with --warn-only and the snapshot hardened
	}{
		{"section", artifactBudgetGood + "## Teammate Ledger\n", artifactBudgetSaidSchema, 0},
		{"struck", flight("~~a1~~", "dev", "-", "-"), artifactBudgetSaidStruck, 0},
		{"status", flight("a1", "dev", "-", "delivered"), artifactBudgetSaidStatus, 0},
		{"marker", artifactBudgetGood + "## Open Items\nSUPERSEDED\n", artifactBudgetSaidMarker, 1},
		{"future", artifactBudgetGood + "## Recent Activity\n- 2030-01-02T05:00Z x\n", artifactBudgetSaidFuture, 1},
		{"back-dated", flight("p1", "pm", artifactBudgetAgo(40), "in-flight"), artifactBudgetSaidBackdated, 1},
		{"late", flight("a1", "dev", artifactBudgetAgo(59), "in-flight"), artifactBudgetSaidLate, 1},
	} {
		f.snap(c.text)
		for _, r := range []struct {
			args []string
			exit int
		}{
			{[]string{"--only", name}, 1}, {[]string{"--only", name, "--warn-only"}, 0},
			{[]string{"--only", name, "--warn-only", "--fail-on", name}, c.soft}, {nil, 1},
		} {
			res := f.want(r.exit, r.args, "!PASS")
			if res.Values["reported"] != c.said {
				t.Errorf("%s %q: reported %q", c.what, r.args, res.Values["reported"])
			}
		}
	}
	// The nearest passing neighbours, together.
	f.snap("## Pipeline Position (now)\n- superseded by; WONTFIX/SUPERSEDED\n## Recent Activity\n- 2030-01-02T03:14Z x\n~~old~~\n" +
		strings.TrimPrefix(flight("a1", "dev", artifactBudgetAgo(60), "in-flight, x"), "## Pipeline Position\n") + artifactBudgetFlight("p1", "pm", artifactBudgetAgo(40), "stopped"))
	if res := f.want(0, []string{"--only", name}, "PASS", "!SKIP"); res.Values["reported"] != "" {
		t.Errorf("reported %q", res.Values["reported"])
	}
	f.c.SetEnv(artifactBudgetEnvStrike, "forbid")
	f.want(1, []string{"--only", name}, "strikethrough")
	f.c.SetEnv(artifactBudgetEnvStrike, "")
	// A misfiled entry is said and changes no exit.
	f.snap("## Sprint Context\n- 2030-01-02T01:00Z x\n- 2030-01-02T01:01Z y\n")
	f.want(0, []string{"--only", name, "--warn-only", "--fail-on", name}, "files 2 dated activity entries", "(Sprint Context 2)", "PASS")
	// A NUL makes the lines untellable.
	f.snap(artifactBudgetGood + "\x00\n")
	f.want(2, []string{"--only", name}, "NUL")
}

func TestArtifactBudgetSweepLedger(t *testing.T) {
	basetest.Beside(t)
	f := artifactBudgetWorld(t)
	f.session("a1", "a2", "!f")
	args := []string{"--only", record.SnapshotName}
	put := func(agent string) {
		f.snap(artifactBudgetHead + artifactBudgetFlight(agent, "dev", artifactBudgetAgo(60), "in-flight"))
	}
	f.snap(artifactBudgetGood)
	f.want(0, args, "dispatched-at not compared", "dispatched-at not judged for LATE", "PASS")
	put("a1")
	f.want(0, args, "SKIP  "+record.OutputName+"/"+record.SnapshotName+" line ", "there is no spawn ledger at", "WARN  ", "PASS")
	row := artifactBudgetSpawn(artifactBudgetAgo(60), "dev", "a1")
	f.ledger(row)
	if res := f.want(0, args, "!SKIP"); res.Values["unjudged"] != "0" {
		t.Errorf("unjudged %q", res.Values["unjudged"])
	}
	f.ledger("")
	f.want(0, args, "SKIP", "is empty", "WARN  ", "PASS")
	f.ledger(row)
	// The row names a time that is not its dispatch's; how far before it may stand is the round's figure.
	f.ledger(artifactBudgetSpawn(artifactBudgetAgo(59), "dev", "a1"))
	f.want(1, args, "LATE  "+record.OutputName+"/"+record.SnapshotName, "!BACKDATED")
	f.ledger(strings.Replace(artifactBudgetSpawn(artifactBudgetAgo(59), "dev", "a1"), ":05Z", ":06Z", 1))
	f.want(1, args, "LATE  ", "BACKDATED  "+record.OutputName+"/"+record.SnapshotName, "is 61 s before its dispatch")
	f.ledger(row)
	put("someone")
	// As every row of a session before this one, which a resumed lead still has.
	count := func(want string, res base.Result) {
		t.Helper()
		if got := res.Values["unjudged"]; got != want {
			t.Errorf("unjudged %q, want %q", got, want)
		}
	}
	at := record.OutputName + "/" + record.SnapshotName + " line "
	count("1", f.want(0, args, "SKIP  "+at, `agent cell "someone"`, "this session started no such teammate", "WARN  "+at, "not judged for LATE", "PASS", "!UNJUDGED", "!ERROR"))
	put("rem - (pass 1)")
	count("1", f.want(0, args, "SKIP  "+at, "WARN  "+at, "PASS"))
	put("x@y@z")
	count("1", f.want(0, args, "SKIP  "+at, "not an agent id", "WARN  "+at, "PASS"))
	put("-")
	count("1", f.want(0, args, "SKIP  "+at, "WARN  "+at, "PASS"))
	put("someone")
	f.ledger(row + "damaged\n")
	f.want(0, args, "SKIP  "+at, "; 1 line(s) of the spawn ledger gave no dispatch", "PASS")
	f.ledger(row)
	// A finding that blocks stays one, and the row is still named.
	f.snap("## Recent Activity\n- 2030-01-02T05:00Z ahead\n" + artifactBudgetHead + artifactBudgetFlight("f", "dev", artifactBudgetAgo(60), "in-flight") + artifactBudgetFlight("-", "dev", artifactBudgetAgo(60), "in-flight"))
	count("2", f.want(1, args, "FUTURE", "UNJUDGED"))
	f.want(2, append(args, "--warn-only"), "FUTURE", "UNJUDGED")
	put("a1 a2")
	f.ledger(row + artifactBudgetSpawn(artifactBudgetAgo(50), "dev", "a2"))
	f.want(0, args, "SKIP", "2 of its words name dispatches, of 2 different times", "WARN  ", "PASS")
	put("f")
	f.want(2, args, "UNJUDGED", "agent-f.meta.json holds a NUL byte", "(Pass the tool-use id of the dispatch)", "ERROR: an in-flight row", "!PASS")
	f.want(2, append(args, "--warn-only"), "UNJUDGED", "!PASS")
	put("a1")
	f.ledger(row + "damaged\n")
	f.want(0, args, "1 line(s) of the spawn ledger gave no dispatch")
	if err := os.Remove(f.ledger(row)); err != nil {
		t.Fatal(err)
	}
	f.put(f.out(filepath.Base(record.SpawnLedgerPath(f.w))+"/x"), "a directory stands where the ledger should")
	f.want(2, args, "spawn ledger cannot be read")
	f.snap(artifactBudgetGood)
	f.want(0, args, "PASS")
}

func TestArtifactBudgetPool(t *testing.T) {
	basetest.Beside(t)
	const heading = "### CO-S7-WHOLE-READ-POOL-OVER -- x"
	backlog := func(status string) string {
		text := heading + "\n**Status:** " + status + "\n"
		return text + strings.Repeat("x", 4*130-len(text))
	}
	f := artifactBudgetWorld(t)
	f.c.SetEnv(artifactBudgetEnvWindow, "1000") // a pool of 330, a ceiling of 363
	kb := func(tokens int) string { return strings.Repeat("x", 4*tokens) }
	f.put(artifactBudgetDocs+"prd.md", kb(100))
	f.put(f.out("planning-artifacts/architecture.md"), kb(100))
	f.put(f.out("planning-artifacts/s6/architecture.md"), kb(1000))
	f.put(f.out("planning-artifacts/"+artifactBudgetBacklogName), backlog("OPEN"))
	args := []string{"--only", "prd.md"}
	f.want(0, args, "330 tok  (pool    330, 100% of it)", "(3 planning artifacts)", "live sprint unresolved", "!s6/")
	f.put(artifactBudgetDocs+"prd.md", kb(133))
	f.want(0, args, "warn  WHOLE-READ POOL")
	f.want(0, append(args, "--warn-only", "--fail-on", artifactBudgetPoolToken), "PASS", "!pool breach recorded")
	f.put(artifactBudgetDocs+"prd.md", kb(134))
	f.want(1, args, "OVER  WHOLE-READ POOL")
	hard := append(args, "--warn-only", "--fail-on", artifactBudgetPoolToken)
	f.want(0, hard, "pool breach recorded: OPEN carry-over item "+heading, "NOT a clean result")
	f.put(f.out("planning-artifacts/"+artifactBudgetBacklogName), backlog("CLOSED"))
	f.want(1, hard, "no OPEN carry-over item cites it")
	f.put(f.out("planning-artifacts/"+artifactBudgetBacklogName), strings.Replace(backlog("OPEN"), "**Status", "x\x00**Status", 1))
	f.want(2, hard, "the backlog that may record the breach cannot be read", "NUL byte")
	f.put(f.out("planning-artifacts/"+artifactBudgetBacklogName), backlog("CLOSED"))
	f.want(0, append(args, "--warn-only", "--fail-on", record.SnapshotName))

	// The live sprint's locked requirements are pooled, a past sprint's are not.
	f.put(artifactBudgetDocs+"prd.md", kb(100))
	slot := func(n string) string { return f.out("planning-artifacts/s" + n + "/" + artifactBudgetSlotted) }
	f.put(slot("6"), kb(1000))
	f.want(2, args, "live sprint cannot be resolved")
	f.sprint("sprint: 7\nstatus: in-progress\n")
	f.want(0, args, "(3 planning artifacts)")
	f.put(slot("7"), kb(34))
	f.want(1, args, slot("7"), "(4 planning artifacts)", "!"+slot("6"))
	f.put(slot("7"), kb(33))
	f.want(0, args, "warn  WHOLE-READ POOL")
	f.c.SetEnv(artifactBudgetEnvShare, "0")
	f.want(2, args, artifactBudgetEnvShare)
}

// The window the pool is a share of is the one the window's own reader gives.
func TestArtifactBudgetWindow(t *testing.T) {
	basetest.Beside(t)
	f := artifactBudgetWorld(t)
	at := func(rel string) string { return filepath.Join(f.w.Root, rel) }
	is := func(want int64, source string) {
		t.Helper()
		got, src, err := artifactBudgetWindow(f.w)
		if err != nil || got != want || !strings.Contains(src, source) {
			t.Errorf("%d from %q, %v; want %d from %q", got, src, err, want, source)
		}
	}
	is(200000, "no .claude/settings.json")
	settings := func(model string) {
		f.put(".claude/settings.json", `{"aiDlcRoles":{"analyst":{"model":"k"}},"aiDlcModels":{"k":"`+model+`"}}`)
		a := record.WindowModelWindow(f.w, model, at(".claude/settings.local.json"), at(".claude/settings.json"))
		is(a.Window, a.Source)
	}
	settings("opus")
	is(1000000, "bare alias")
	settings("claude-opus-9")
	is(200000, "")
	settings("claude-opus-9[1m]")
	is(1000000, "[1m]")
	settings("opu\u017f")
	is(200000, "")
	f.put(".claude/settings.local.json", `{"env":{"AI_DLC_MODEL_OPUS_WINDOW":"300000"}}`)
	settings("opus")
	is(300000, "settings.local.json")
	f.c.SetEnv(artifactBudgetEnvWindow, "123")
	is(123, artifactBudgetEnvWindow)
	f.c.SetEnv(artifactBudgetEnvWindow, "")
	f.put(".claude/settings.json", "{")
	is(200000, "no aiDlcRoles.analyst")
}

func TestArtifactBudgetUngoverned(t *testing.T) {
	basetest.Beside(t)
	for _, opts := range [][]basetest.Option{nil, {basetest.Installed()}} {
		f := artifactBudgetWorld(t, opts...)
		steps, _ := base.InLayout(f.w.Layout, "core/skills/ai-dlc/steps")
		f.snap(artifactBudgetGood)
		f.put(steps+"/a.md", "read "+f.out("a/notes.md")+" and "+f.out("gate-log.md"))
		f.put(f.out("b/notes.md"), strings.Repeat("x", 7999))
		f.want(0, nil, "PASS", "!NO budget governs")
		f.put(f.out("b/notes.md"), strings.Repeat("x", 8000))
		if res := f.want(0, nil, "PASS", "NO budget governs", f.out("b/notes.md")); res.Values["reported"] != "" {
			t.Errorf("reported %q", res.Values["reported"])
		}
		f.want(0, []string{"--only", record.SnapshotName}, "!NO budget governs")
	}
}

func TestArtifactBudgetStamps(t *testing.T) {
	basetest.Beside(t)
	f := artifactBudgetWorld(t, basetest.In(record.OutputName))
	f.session("a1", "!f")
	f.ledger(artifactBudgetSpawn(artifactBudgetAgo(60), "dev", "a1") + artifactBudgetSpawn(artifactBudgetAgo(30), "pm", "p1"))
	const bad = "- 2030-01-02T05:00Z x\n"
	old := "## Notes 2030-01-02T02:2xZ\n## Recent Activity\n" + bad + artifactBudgetHead + artifactBudgetFlight("z", "pm", "2030-01-02T05:00Z", "in-flight, dispatched-at guessed")
	for _, c := range []struct {
		what, cand, pay string
		exit            int
		texts           []string
	}{
		{"old lines, none added", old, "", 0, nil},
		{"old lines, a good one added", old + "## Recent Activity\n- 2030-01-02T03:00Z y\n", "- 2030-01-02T03:00Z y\n", 0, nil},
		{"a second copy of an old one", strings.Replace(old, bad, bad+bad, 1), bad, 1, []string{"line 3:", "line 4:"}},
		{"future", "## Recent Activity\n" + bad, bad, 1, []string{"FUTURE  cand line 2"}},
		{"a deadline in another section", "## Open Items\n" + bad, bad, 0, nil},
		{"placeholder", "x\n- 2030-01-02T02:2xZ\n", "- 2030-01-02T02:2xZ\n", 1, []string{"MALFORMED  cand line 2"}},
		{"estimated", "- done (~03:30Z)\n", "- done (~03:30Z)\n", 0, []string{"WARN ESTIMATED cand:1:", "!FAIL"}},
		{"back-dated", artifactBudgetHead + artifactBudgetFlight("p1", "pm", artifactBudgetAgo(40), "in-flight"), artifactBudgetFlight("p1", "pm", artifactBudgetAgo(40), "in-flight"), 1, []string{"BACKDATED"}},
		{"late", artifactBudgetHead + artifactBudgetFlight("a1", "dev", artifactBudgetAgo(59), "in-flight"), artifactBudgetFlight("a1", "dev", artifactBudgetAgo(59), "in-flight"), 1, []string{"LATE", artifactBudgetAgo(60)}},
		{"its own time", artifactBudgetHead + artifactBudgetFlight("a1", "dev", artifactBudgetAgo(60), "in-flight"), artifactBudgetFlight("a1", "dev", artifactBudgetAgo(60), "in-flight"), 0, []string{"!WARN"}},
		{"an agent cell that names no dispatch", artifactBudgetHead + artifactBudgetFlight("who", "dev", artifactBudgetAgo(60), "in-flight"), artifactBudgetFlight("who", "dev", artifactBudgetAgo(60), "in-flight"), 2, []string{`UNJUDGED  cand line`, `agent cell "who"`, "ERROR: an in-flight row", "!FAIL"}},
		{"an old one that names no dispatch", artifactBudgetHead + artifactBudgetFlight("who", "dev", artifactBudgetAgo(60), "in-flight") + "x\n", "x\n", 0, nil},
		{"one that names no dispatch, beside a finding", "## Recent Activity\n" + bad + artifactBudgetHead + artifactBudgetFlight("who", "dev", artifactBudgetAgo(60), "in-flight"), bad + artifactBudgetFlight("who", "dev", artifactBudgetAgo(60), "in-flight"), 1, []string{"UNJUDGED", "FUTURE"}},
		{"bytes that are no text", "## Recent Activity\n- \xff 2030-01-02T05:00Z\n", "- \xff 2030-01-02T05:00Z\n", 1, []string{"FUTURE"}},
		{"a NUL", "x\x00\n", "x\x00\n", 2, nil},
		{"a payload of another write", "x\n", "y\n", 2, []string{"does not hold a line"}},
	} {
		f.put(f.out("cand"), c.cand)
		f.put(f.out("pay"), c.pay)
		res, o, e := f.run("--stamps", "cand", "--payload", "pay")
		artifactBudgetHold(t, c.what, res, c.exit, e, c.texts)
		if o != "" || c.exit == 0 && c.texts == nil && e != "" {
			t.Errorf("%s: stdout %q, stderr %q", c.what, o, e)
		}
	}
	// A line the write did not add is not the write's to answer for, whatever it names and whatever it holds; the
	// sweep that the gate close, the resume check and the sprint start run refuses each of them.
	const added = "the gate is closed now\n"
	for _, c := range []struct{ what, old, line string }{
		{"an old row that names the column", artifactBudgetHead + artifactBudgetFlight("z", "pm", "2030-01-02T05:00Z", "in-flight, dispatched-at guessed"), "5"},
		{"an old line that holds the added one", "## Recent Activity\n- 2030-01-02T05:00Z " + added, "2"},
	} {
		text := c.old + added
		f.put(f.out("cand"), text)
		f.put(f.out("pay"), added)
		if res, o, e := f.run("--stamps", "cand", "--payload", "pay"); res.Exit != 0 || o+e != "" {
			t.Errorf("%s: exit %d, %q", c.what, res.Exit, o+e)
		}
		f.snap(text)
		for _, args := range [][]string{nil, {"--only", record.SnapshotName}} {
			f.want(1, args, "FUTURE  "+f.out(record.SnapshotName)+" line "+c.line+": 2030-01-02T05:00Z")
		}
	}
	// An unfinished stamp is refused when a write adds it, and by nothing once it is in the file: no sweep judges it.
	// This is ruled; to change it is a decision.
	for _, c := range []struct{ head, line, at string }{
		{artifactBudgetHead, artifactBudgetFlight("z", "pm", "2030-01-02T02:2xZ", "in-flight, dispatched-at guessed"), "5"},
		{"", "## Open Items (since 2030-01-02T02:2xZ)\n", "1"},
		{"## Recent Activity\n", "- 2030-01-02T02:2xZ " + added, "2"},
	} {
		f.put(f.out("cand"), c.head+c.line+added)
		f.put(f.out("pay"), added)
		if res, o, e := f.run("--stamps", "cand", "--payload", "pay"); res.Exit != 0 || o+e != "" {
			t.Errorf("an old unfinished stamp, %q: exit %d, %q", c.line, res.Exit, o+e)
		}
		f.put(f.out("pay"), c.line)
		f.want(1, []string{"--stamps", "cand", "--payload", "pay"}, "MALFORMED  cand line "+c.at)
		f.snap(c.head + c.line)
		f.want(0, []string{"--only", record.SnapshotName}, "PASS", "!MALFORMED")
	}
	// A size setting that cannot be read stops no write through this form, which uses none.
	f.put(f.out("cand"), "x\n")
	f.put(f.out("pay"), "x\n")
	f.c.SetEnv(artifactBudgetEnvGrace, "08")
	f.want(0, []string{"--stamps", "cand", "--payload", "pay"}, "!FAIL")
	f.want(2, []string{"--measure", "cand"}, artifactBudgetEnvGrace)
	f.c.SetEnv(artifactBudgetEnvGrace, "")
	f.c.SetEnv(artifactBudgetEnvStrike, "no")
	f.want(2, []string{"--stamps", "cand", "--payload", "pay"}, artifactBudgetEnvStrike)
	f.c.SetEnv(artifactBudgetEnvStrike, "")
	f.want(2, []string{"--stamps", "gone", "--payload", "pay"})
	f.want(2, []string{"--stamps", "cand", "--payload", "gone"})

	// The dispatch times cannot be known: a line for each row, and no pass.
	unasked := func(what string) {
		t.Helper()
		rows := artifactBudgetFlight("f", "dev", artifactBudgetAgo(60), "in-flight") + artifactBudgetFlight("f x", "dev", artifactBudgetAgo(60), "in-flight")
		f.put(f.out("cand"), artifactBudgetHead+rows)
		f.put(f.out("pay"), rows)
		res, _, e := f.run("--stamps", "cand", "--payload", "pay")
		if res.Exit != 2 || res.Values["unjudged"] != "2" || strings.Count(e, "UNJUDGED  cand line ") != 2 || strings.Count(e, "\n") != 3 {
			t.Errorf("%s: exit %d, %q", what, res.Exit, e)
		}
	}
	unasked("the id's time")
	if err := os.Remove(f.ledger("")); err != nil {
		t.Fatal(err)
	}
	unasked("no ledger")
	f.put(f.out(filepath.Base(record.SpawnLedgerPath(f.w))+"/x"), "")
	unasked("the ledger")
}

// The writer of the snapshot reaches the real rule, under its lock, for the stamps and for the measure.
func TestArtifactBudgetThroughWriter(t *testing.T) {
	f := artifactBudgetWorld(t, basetest.Installed())
	pass := func(base.World, []string) base.Result { return base.Result{} }
	basetest.Stub(t, "check snapshot-conservation", pass)
	basetest.Stub(t, "check held-stories", pass)
	lock, calls := record.SnapshotLock(f.w).Dir, ""
	basetest.Stub(t, ArtifactBudgetVerb, func(w base.World, args []string) base.Result {
		if _, err := os.Lstat(lock); err != nil {
			t.Errorf("%s was asked outside the lock", args[0])
		}
		res := ArtifactBudget(w, args)
		calls += args[0] + " " + strconv.Itoa(res.Exit) + "\n"
		return res
	})
	put := func(section, line string) (int, string, string) {
		t.Helper()
		calls = ""
		e := len(f.c.Stderr())
		res := record.SnapshotUpdate(f.w, []string{"--line-add", section, line})
		data, err := os.ReadFile(record.SnapshotPath(f.w))
		if err != nil {
			t.Fatal(err)
		}
		return res.Exit, string(data), f.c.Stderr()[e:]
	}
	start := "## Recent Activity\n- 2030-01-02T03:00Z began\n## Open Items\n- 2030-01-02T02:2xZ old\n"
	f.snap(start)
	if exit, got, e := put("Recent Activity", "- 2030-01-02T05:00Z ahead"); exit != 1 || got != start || !strings.Contains(e, "FUTURE") || calls != "--stamps 1\n" {
		t.Errorf("a stamp ahead: exit %d, calls %q, %q\n%s", exit, calls, got, e)
	}
	if exit, got, e := put("Open Items", "- done (~03:30Z)"); exit != 0 || got == start || !strings.Contains(e, "WARN ESTIMATED "+record.SnapshotName+":") || calls != "--stamps 0\n--measure 0\n" {
		t.Errorf("a good line: exit %d, calls %q, %q\n%s", exit, calls, got, e)
	}
	f.c.SetEnv("AI_DLC_BUDGET_PIPELINE_SNAPSHOT_MD", "60") // a ceiling of 66 tokens
	f.snap(start + strings.Repeat("y", 100) + "\n")
	_, before, _ := func() (int, string, string) { b, _ := os.ReadFile(record.SnapshotPath(f.w)); return 0, string(b), "" }()
	if exit, got, e := put("Open Items", "- "+strings.Repeat("z", 200)); exit != 1 || got != before || !strings.Contains(e, "REFUSED by the budget") || calls != "--stamps 0\n--measure 0\n" {
		t.Errorf("over the ceiling: exit %d, calls %q\n%s", exit, calls, e)
	}
	if exit, got, e := put("Open Items", "- "+strings.Repeat("z", 40)); exit != 0 || got == before || calls != "--stamps 0\n--measure 0\n" {
		t.Errorf("inside the grace: exit %d, calls %q\n%s", exit, calls, e)
	}
	if _, err := os.Lstat(lock); err == nil {
		t.Error("the lock is still held")
	}
}

// The ledger is the one in the candidate's directory as the system finds it, through a link and `..`.
func TestArtifactBudgetLedgerBesideCandidate(t *testing.T) {
	basetest.Beside(t)
	f := artifactBudgetWorld(t)
	f.session("a1")
	row := artifactBudgetFlight("a1", "dev", artifactBudgetAgo(59), "in-flight")
	f.put(f.out("cand"), artifactBudgetHead+row)
	pay := f.put(f.out("pay"), row)
	f.ledger(artifactBudgetSpawn(artifactBudgetAgo(60), "dev", "a1"))
	f.put(f.out("in/x"), "")
	link := filepath.Join(f.w.Root, "link")
	if err := os.Symlink(filepath.Join(f.w.Root, f.out("in")), link); err != nil {
		t.Fatal(err)
	}
	f.want(1, []string{"--stamps", link + "/../cand", "--payload", pay}, "LATE")

	// The ledger asked is the one beside the candidate, whatever the project's own says.
	beside := f.put("other/cand", artifactBudgetHead+row)
	of := "other/" + filepath.Base(record.SpawnLedgerPath(f.w))
	f.put(of, artifactBudgetSpawn(artifactBudgetAgo(59), "dev", "a1"))
	f.want(0, []string{"--stamps", beside, "--payload", pay}, "!WARN")
	f.put(of, artifactBudgetSpawn(artifactBudgetAgo(60), "dev", "a1"))
	f.ledger(artifactBudgetSpawn(artifactBudgetAgo(59), "dev", "a1"))
	f.want(1, []string{"--stamps", beside, "--payload", pay}, "LATE")

	// A row whose dispatch may stand on a damaged line is not judged, and the line count says so; one that is
	// resolved is judged.
	f.ledger("damaged\n" + artifactBudgetSpawn(artifactBudgetAgo(59), "dev", "a1"))
	f.want(0, []string{"--stamps", f.w.Root + "/" + f.out("cand"), "--payload", pay}, "!WARN")
	row = artifactBudgetFlight("someone", "dev", artifactBudgetAgo(59), "in-flight")
	f.put(f.out("cand"), artifactBudgetHead+row)
	f.put(f.out("pay"), row)
	f.want(2, []string{"--stamps", f.w.Root + "/" + f.out("cand"), "--payload", pay}, "; 1 line(s) of the spawn ledger gave no dispatch")
	f.ledger(artifactBudgetSpawn(artifactBudgetAgo(59), "dev", "a1"))
	f.want(2, []string{"--stamps", f.w.Root + "/" + f.out("cand"), "--payload", pay}, "UNJUDGED", "!gave no dispatch")
}

// The sizes that stand and the closing line go to Stdout; the rows of a finding go to Stderr, with --warn-only too.
func TestArtifactBudgetStreams(t *testing.T) {
	basetest.Beside(t)
	f := artifactBudgetWorld(t)
	f.snap(artifactBudgetSized(26404) + "## Bogus\n")
	f.put(f.out("implementation-artifacts/gate-log.md"), "x")
	for _, soft := range []bool{false, true} {
		var args []string
		head := func(o, e string) string { return e }
		if soft {
			args, head = []string{"--warn-only"}, func(o, e string) string { return o }
		}
		_, o, e := f.run(args...)
		for _, l := range []string{"OVER  ", "SCHEMA  ", "consolidate -> "} {
			if strings.Contains(o, l) || !strings.Contains(e, l) {
				t.Errorf("%q: %q is not on Stderr alone", args, l)
			}
		}
		if strings.Contains(e, "  ok  ") || !strings.Contains(o, "  ok  ") {
			t.Errorf("%q: a size that stands is not on Stdout alone", args)
		}
		if !strings.Contains(head(o, e), ": 1 artifact(s) over the Rule 25(d) budget.") {
			t.Errorf("%q: the opening line is on the other stream", args)
		}
	}
}

// The writer reaches the verb this package registers.
func TestArtifactBudgetThroughRegistered(t *testing.T) {
	f := artifactBudgetWorld(t)
	pass := func(base.World, []string) base.Result { return base.Result{} }
	basetest.Stub(t, "check snapshot-conservation", pass)
	basetest.Stub(t, "check held-stories", pass)
	f.snap("## Recent Activity\n- 2030-01-02T03:00Z began\n")
	if res := record.SnapshotUpdate(f.w, []string{"--line-add", "Recent Activity", "- 2030-01-02T05:00Z ahead"}); res.Exit != 1 || !strings.Contains(f.c.Stderr(), "FUTURE") {
		t.Errorf("a stamp ahead: exit %d, %q", res.Exit, f.c.Stderr())
	}
	if res := record.SnapshotUpdate(f.w, []string{"--line-add", "Recent Activity", "- 2030-01-02T03:01Z went on"}); res.Exit != 0 {
		t.Errorf("a good line: exit %d, %q", res.Exit, f.c.Stderr())
	}
}

// A repository named in the environment changes no answer.
func TestArtifactBudgetGitEnvironment(t *testing.T) {
	f := artifactBudgetWorld(t)
	f.sprint("sprint: 7\nstatus: in-progress\n")
	f.put(f.out("planning-artifacts/s7/"+artifactBudgetSlotted), "xxxx")
	f.put(f.out("a/s6/gate-log.md"), artifactBudgetGateEntry("", "-"))
	f.put(f.out("b/s7/gate-log.md"), artifactBudgetGateEntry("", "5000 tok"))
	answer := func() string {
		_, o, e := f.run()
		n := len(f.c.Stdout())
		ArtifactBudgetEvidence(f.w, "")
		return o + e + f.c.Stdout()[n:]
	}
	want := answer()
	if !strings.Contains(want, "(1 planning artifact)") || !strings.Contains(want, "cites 5000 tok") {
		t.Fatal(want)
	}
	for _, n := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_COMMON_DIR"} {
		t.Setenv(n, filepath.Join(f.w.Root, "nowhere"))
		f.c.SetEnv(n, filepath.Join(f.w.Root, "nowhere"))
	}
	if got := answer(); got != want {
		t.Errorf("with a repository named in the environment:\n%s\nwithout:\n%s", got, want)
	}
}

// A dispatch whose records are odd or not in their usual place is timed, or the row is refused: it is never skipped as
// another session's would be.
func TestArtifactBudgetOddRecordsOfADispatch(t *testing.T) {
	basetest.Beside(t)
	const lead = `{"type":"assistant","timestamp":"2030-01-02T02:04:05.123Z","message":{"id":"m","role":"assistant","content":[{"type":"tool_use","id":"toolu_r1","name":"Agent","input":{"prompt":"go"}}]}}` + "\n"
	row := artifactBudgetSpawn(artifactBudgetAgo(59), "dev", "a1")
	for _, c := range []struct {
		what, agent string
		ledger      string
		at          func(t *testing.T, transcript string) // what the session's files are, if not all in order
		exit        int                                   // of both forms
		said        string
	}{
		{"the session's transcript under another project", "a1", row, func(t *testing.T, transcript string) {
			if err := os.Rename(filepath.Dir(transcript), filepath.Join(filepath.Dir(filepath.Dir(transcript)), "-other")); err != nil {
				t.Fatal(err)
			}
		}, 1, "LATE"},
		{"a ledger row cut short", "a1", row[:len(row)-6] + "\n", nil, 2, "is damaged or not spelled as rows are written"},
		{"a ledger row of a day that is none", "a1", strings.Replace(row, "2030-01-02", "2029-02-30", 1), nil, 2, "is no stamp"},
		{"a ledger row twice, one with its id escaped", "a1", row + strings.Replace(row, "toolu_a1", `toolu\u005fa1`, 1), nil, 1, "LATE"},
		{"a meta file cut short", "a1", row, func(t *testing.T, transcript string) {
			conservePut(t, record.TranscriptSubagentMetaPath(transcript, "a1"), `{"toolUseId":"toolu_a1","x`)
		}, 2, "its meta file names no dispatch"},
		{"no transcript of the lead", "a1", row, func(t *testing.T, transcript string) {
			if err := os.Remove(transcript); err != nil {
				t.Fatal(err)
			}
		}, 1, "LATE"},
		{"an agent cell in other letters", "A1", row, nil, 1, "LATE"},
		{"a dispatch without a role on a line that lost its head", "toolu_r1", row, func(t *testing.T, transcript string) {
			conservePut(t, transcript, lead[1:]+"\n")
		}, 2, "is damaged or not spelled as such records are written"},
		{"a dispatch without a role on a side line", "toolu_r1", row, func(t *testing.T, transcript string) {
			conservePut(t, transcript, strings.Replace(lead, `"type"`, `"isSidechain":true,"type"`, 1))
		}, 2, "is damaged or not spelled as such records are written"},
		{"a dispatch without a role on a line of two times", "toolu_r1", row, func(t *testing.T, transcript string) {
			conservePut(t, transcript, strings.Replace(lead, `"message"`, `"x":{"timestamp":"2030-01-02T02:00:00.000Z"},"message"`, 1))
		}, 2, "is damaged or not spelled as such records are written"},
		{"a dispatch without a role beside a damaged meta file", "toolu_r1", row, func(t *testing.T, transcript string) {
			conservePut(t, transcript, lead)
			conservePut(t, record.TranscriptSubagentMetaPath(transcript, "zz"), "\x00")
		}, 2, "this session's teammates cannot be read"},
		{"a closed directory of another project", "a1", row, func(t *testing.T, transcript string) {
			artifactBudgetClosed(t, filepath.Join(filepath.Dir(filepath.Dir(transcript)), "-closed"))
		}, 1, "-closed; a teammate recorded there is not seen"},
	} {
		t.Run(c.what, func(t *testing.T) {
			f := artifactBudgetWorld(t)
			f.session("a1", "r1")
			f.ledger(c.ledger)
			line := artifactBudgetFlight(c.agent, "dev", artifactBudgetAgo(60), "in-flight")
			f.snap(artifactBudgetHead + line)
			if c.at != nil {
				c.at(t, filepath.Join(record.TranscriptProjectsDir(f.w), record.TranscriptSlug(f.w.Root), f.w.Env("CLAUDE_CODE_SESSION_ID")+".jsonl"))
			}
			tag := map[int]string{1: "LATE  ", 2: "UNJUDGED  "}[c.exit]
			if res := f.want(c.exit, []string{"--only", record.SnapshotName}, tag, c.said); c.exit != 1 && res.Values["unjudged"] != "1" {
				t.Errorf("unjudged %q", res.Values["unjudged"])
			}
			f.snap(artifactBudgetGood) // the row is a new one
			cand, pay := f.put(f.out("cand"), artifactBudgetHead+line), f.put(f.out("pay"), line)
			f.want(c.exit, []string{"--stamps", cand, "--payload", pay}, tag+"cand line ", c.said)
		})
	}
}

// artifactBudgetClosed makes a directory that cannot be entered while the test runs.
func artifactBudgetClosed(t *testing.T, dir string) {
	t.Helper()
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	artifactBudgetShut(t, dir)
}

func artifactBudgetShut(t *testing.T, dir string) {
	t.Helper()
	if err := os.Chmod(dir, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(dir, 0o755) })
}

// A lead that resumed keeps rows of a session that is gone. What stands in the present session and is not of their
// dispatch refuses none of them, in the sweep or when the row is written again.
func TestArtifactBudgetOldRowInAResumedSession(t *testing.T) {
	basetest.Beside(t)
	for _, c := range []struct {
		what, agent string
		at          func(t *testing.T, transcript, projects string)
		exit        int
		said        string
	}{
		{"a teammate's meta file that is no text", "toolu_gone", func(t *testing.T, transcript, _ string) {
			conservePut(t, record.TranscriptSubagentMetaPath(transcript, "zz"), "\x00")
		}, 0, "holds no row for the tool-use id"},
		{"the same, and the lead's transcript names the dispatch", "toolu_gone", func(t *testing.T, transcript, _ string) {
			conservePut(t, record.TranscriptSubagentMetaPath(transcript, "zz"), "\x00")
			conservePut(t, transcript, `{"type":"assistant","timestamp":"2030-01-02T02:04:05.123Z","message":{"content":[{"type":"tool_use","id":"toolu_gone","name":"Agent","input":{"prompt":"go"}}]}}`+"\n")
		}, 2, "holds a NUL byte"},
		{"the session under two projects", "gone", func(t *testing.T, transcript, projects string) {
			conservePut(t, filepath.Join(projects, "-other", filepath.Base(transcript)), "{}\n")
		}, 0, "started no such teammate"},
		{"a closed directory of another project", "gone", func(t *testing.T, _, projects string) {
			artifactBudgetClosed(t, filepath.Join(projects, "-closed"))
		}, 0, "-closed; a teammate recorded there is not seen"},
		{"the session's own directory closed, a dispatch by its tool-use id", "toolu_gone", func(t *testing.T, transcript, projects string) {
			conservePut(t, filepath.Join(projects, "-other", filepath.Base(transcript)), "{}\n")
			artifactBudgetShut(t, strings.TrimSuffix(transcript, ".jsonl"))
		}, 2, "cannot be read"},
		{"the session's own directory closed, and its id under another project", "gone", func(t *testing.T, transcript, projects string) {
			conservePut(t, filepath.Join(projects, "-other", filepath.Base(transcript)), "{}\n")
			artifactBudgetShut(t, strings.TrimSuffix(transcript, ".jsonl"))
		}, 2, "cannot be read"},
	} {
		t.Run(c.what, func(t *testing.T) {
			f := artifactBudgetWorld(t)
			f.session("a1")
			f.ledger(artifactBudgetSpawn(artifactBudgetAgo(90), "dev", "older") + artifactBudgetSpawn(artifactBudgetAgo(59), "dev", "a1"))
			projects := record.TranscriptProjectsDir(f.w)
			c.at(t, filepath.Join(projects, record.TranscriptSlug(f.w.Root), f.w.Env("CLAUDE_CODE_SESSION_ID")+".jsonl"), projects)
			old := artifactBudgetFlight(c.agent, "dev", artifactBudgetAgo(90), "in-flight")
			f.snap(artifactBudgetHead + old)
			tag := map[int]string{0: "SKIP  ", 2: "UNJUDGED  "}[c.exit]
			if res := f.want(c.exit, []string{"--only", record.SnapshotName}, tag, c.said); res.Values["unjudged"] != "1" {
				t.Errorf("unjudged %q", res.Values["unjudged"])
			}
			cand, pay := f.put(f.out("cand"), artifactBudgetHead+old), f.put(f.out("pay"), old)
			f.want(c.exit, []string{"--stamps", cand, "--payload", pay}, tag+"cand line ", c.said)
		})
	}
}

// The teammates are looked for where AI_DLC_TEAMMATE_DIR says, session or none.
func TestArtifactBudgetTeammateDir(t *testing.T) {
	basetest.Beside(t)
	f := artifactBudgetWorld(t)
	f.session("a1")
	f.ledger(artifactBudgetSpawn(artifactBudgetAgo(59), "dev", "a1"))
	f.snap(artifactBudgetHead + artifactBudgetFlight("a1", "dev", artifactBudgetAgo(60), "in-flight"))
	args := []string{"--only", record.SnapshotName}
	f.want(1, args, "LATE  ")
	dir := record.TranscriptSubagentDir(filepath.Join(record.TranscriptProjectsDir(f.w), record.TranscriptSlug(f.w.Root), f.w.Env("CLAUDE_CODE_SESSION_ID")+".jsonl"))
	f.c.SetEnv("CLAUDE_CODE_SESSION_ID", "")
	f.want(0, args, "SKIP  ", "no session id", "WARN  ")
	f.c.SetEnv("AI_DLC_TEAMMATE_DIR", dir)
	f.want(1, args, "LATE  ")
	// The id of a teammate started by name leads to no dispatch; the line says what to write in its place.
	conservePut(t, dir+"/agent-n1.meta.json", `{"agentType":"dev"}`)
	f.snap(artifactBudgetHead + artifactBudgetFlight("n1", "dev", artifactBudgetAgo(60), "in-flight"))
	f.want(0, args, "SKIP  ", "started by name", "asked for as <name>@<team>", "WARN  ")
}

// A lead that resumed in a new session still has the rows of the old one. To write one of them again is no refusal;
// to add a row that cannot be judged is one.
func TestArtifactBudgetStampsOnARowThatWasThere(t *testing.T) {
	basetest.Beside(t)
	f := artifactBudgetWorld(t)
	f.session("a1", "!f")
	f.ledger(artifactBudgetSpawn(artifactBudgetAgo(90), "dev", "gone") + artifactBudgetSpawn(artifactBudgetAgo(60), "dev", "a1"))
	row := func(agent string, ago int, status string) string {
		return artifactBudgetFlight(agent, "dev", artifactBudgetAgo(ago), status)
	}
	ask := func(exit int, had, now, added string, texts ...string) base.Result {
		t.Helper()
		f.snap(artifactBudgetHead + had)
		return f.want(exit, []string{"--stamps", f.put(f.out("cand"), artifactBudgetHead+now), "--payload", f.put(f.out("pay"), added)}, texts...)
	}
	old, again := row("gone", 90, "in-flight"), row("gone", 90, "in-flight, asked again")
	if res := ask(0, old, again, again, "SKIP  cand line ", "WARN  cand line ", "!UNJUDGED", "!ERROR"); res.Values["unjudged"] != "1" {
		t.Errorf("unjudged %q", res.Values["unjudged"])
	}
	ask(2, old, row("gone", 89, "in-flight"), row("gone", 89, "in-flight"), "UNJUDGED  cand line ")
	ask(2, old, row("went", 90, "in-flight"), row("went", 90, "in-flight"), "UNJUDGED  cand line ")
	ask(2, row("gone", 90, "delivered"), old, old, "UNJUDGED  cand line ")
	ask(2, old, old+again, again, "UNJUDGED  cand line ")
	ask(2, old, again+row("new", 60, "in-flight"), again+row("new", 60, "in-flight"), "WARN  cand line ", `agent cell "new"`, "ERROR")
	// What the sweep refuses is refused here too, however old; what it judges is judged.
	ask(2, row("f", 60, "in-flight"), row("f", 60, "in-flight, x"), row("f", 60, "in-flight, x"), "UNJUDGED  cand line ")
	ask(1, row("a1", 59, "in-flight"), row("a1", 59, "in-flight, x"), row("a1", 59, "in-flight, x"), "LATE  ")
	// The snapshot itself, or none beside it, says nothing of what stood there before.
	snap := f.snap(artifactBudgetHead + old)
	f.want(2, []string{"--stamps", snap, "--payload", f.put(f.out("pay"), old)}, "UNJUDGED")
	cand := f.put(f.out("cand"), artifactBudgetHead+old)
	if err := os.WriteFile(snap, []byte("x\x00"), 0o644); err != nil {
		t.Fatal(err)
	}
	f.want(2, []string{"--stamps", cand, "--payload", f.w.Root + "/" + f.out("pay")}, "the snapshot this write replaces cannot be read")
	if err := os.Remove(snap); err != nil {
		t.Fatal(err)
	}
	f.want(2, []string{"--stamps", cand, "--payload", f.w.Root + "/" + f.out("pay")}, "UNJUDGED  cand line ")
}

// A directory that was not looked into is named once, however many rows were timed beside it, and changes no exit.
func TestArtifactBudgetClosedDirectoryIsNamedOnce(t *testing.T) {
	basetest.Beside(t)
	f := artifactBudgetWorld(t)
	f.session("a1", "a2")
	f.ledger(artifactBudgetSpawn(artifactBudgetAgo(60), "dev", "a1") + artifactBudgetSpawn(artifactBudgetAgo(59), "qa", "a2"))
	artifactBudgetClosed(t, filepath.Join(record.TranscriptProjectsDir(f.w), "-closed"))
	rows := artifactBudgetFlight("a1", "dev", artifactBudgetAgo(60), "in-flight") + artifactBudgetFlight("a2", "qa", artifactBudgetAgo(59), "in-flight")
	f.snap(artifactBudgetHead + rows)
	f.closedNamedOnce(rows)
	// So it is where only a word that is no id was looked for among the teammates.
	words := artifactBudgetFlight("dev (toolu_a1)", "dev", artifactBudgetAgo(60), "in-flight")
	f.snap(artifactBudgetHead + words)
	f.closedNamedOnce(words)
}

func (f *artifactBudgetFx) closedNamedOnce(rows string) {
	t := f.t
	t.Helper()
	for _, args := range [][]string{{"--only", record.SnapshotName},
		{"--stamps", f.put(f.out("cand"), artifactBudgetHead+rows), "--payload", f.put(f.out("pay"), rows)}} {
		res, o, e := f.run(args...)
		artifactBudgetHold(t, args[0], res, 0, o+e, []string{"-closed; a teammate recorded there is not seen", "!SKIP", "!LATE"})
		var named []string
		for _, l := range strings.Split(o+e, "\n") {
			if strings.Contains(l, "-closed") {
				named = append(named, l)
			}
		}
		if len(named) != 1 || !strings.HasPrefix(named[0], "WARN  ") {
			t.Errorf("%s: want one WARN line that names it, got %q", args[0], named)
		}
	}
}

var artifactBudgetPrintedRE = regexp.MustCompile("([A-Z][^.`]*: )`" + regexp.QuoteMeta(mutateProgram) + " ([^`]*)`")

// What the refusal says of a row that a write adds.
const artifactBudgetAddedRow = "A row that a write adds is written with `-` as its dispatched-at and, while its teammate is still working, the status `" +
	record.SnapshotStatusInFlight + "`; once it has ended, `" + record.SnapshotStatusStopped + "` or `" + record.SnapshotStatusDelivered + "`"

// A dispatch without a ledger row whose line stands twice in the transcript, cut short, has a time that nothing tells. Each command that
// the refusal prints for its row is typed as printed and settles it: with `-` for the time while the teammate still works, where the
// row stays in flight, and by its status or its removal once it has ended. In another session the row is only named.
func TestArtifactBudgetUnsettledRemedyIsTyped(t *testing.T) {
	const line = `{"type":"assistant","timestamp":"2030-01-02T02:04:05.123Z","message":{"id":"m","role":"assistant","content":[{"type":"tool_use","id":"toolu_r1","name":"Agent","input":{"prompt":"go`
	args := []string{"--only", record.SnapshotName}
	row := func(status string) string {
		return artifactBudgetFlight("r1 toolu_r1", "-", artifactBudgetAgo(60), status)
	}
	world := func() *artifactBudgetFx {
		f := artifactBudgetWorld(t, basetest.Installed())
		f.session("r1", "r2")
		f.ledger(artifactBudgetSpawn(artifactBudgetAgo(59), "dev", "r2"))
		f.lead(line + "\n" + line + "\x00\n")
		f.snap("## Recent Activity\n- " + artifactBudgetAgo(60) + " began\n" + artifactBudgetHead + row("in-flight"))
		return f
	}
	f := world()
	_, _, said := f.run(args...)
	f.want(2, args, "UNJUDGED", "ERROR: an in-flight row", "!PASS", "!--row-set r1", "Only where its line names no time and neither of these can be done",
		"the row stays in flight with `-` as its dispatched-at, and the teammate is not stopped or re-dispatched",
		artifactBudgetAddedRow)
	typed := artifactBudgetPrintedRE.FindAllStringSubmatch(said, -1)
	wants := []struct{ when, end, left string }{
		{artifactBudgetWorking, "--row-set <agent> dispatched-at -", artifactBudgetFlight("r1 toolu_r1", "-", "-", "in-flight")},
		{artifactBudgetStopped, " " + record.SnapshotStatusStopped, row(record.SnapshotStatusStopped)},
		{artifactBudgetReachable, " " + record.SnapshotStatusDelivered, row(record.SnapshotStatusDelivered)},
		{artifactBudgetGone, "--row-delete <agent>", ""},
	}
	if len(typed) != len(wants) || strings.Count(said, "`scripts/") != len(wants) {
		t.Fatalf("%d command(s) are printed, want %d:\n%s", len(typed), len(wants), said)
	}
	for i, c := range wants {
		if typed[i][1] != c.when || !strings.HasSuffix(typed[i][2], c.end) {
			t.Fatalf("command %d is %q, want %q and one that ends in %q", i+1, typed[i][1:], c.when, c.end)
		}
		f := world()
		words := strings.Fields(strings.ReplaceAll(typed[i][2], "<agent>", "r1"))
		if res := base.Call(f.w, strings.Join(words[:2], " "), words[2:]...); res.Exit != 0 {
			t.Fatalf("%q: exit %d %s%s", words, res.Exit, res.Printed, res.PrintedErr)
		}
		data, err := os.ReadFile(record.SnapshotPath(f.w))
		if err != nil || !strings.HasSuffix(string(data), "|---|---|---|---|---|\n"+c.left) {
			t.Errorf("%q: the row is not left as %q: %v\n%s", words, c.left, err, data)
		}
		f.want(0, args, "PASS", "!UNJUDGED", "!ERROR")
		if i == 0 {
			f.inflight(c.left)
		}
	}
	f = world()
	f.c.SetEnv("CLAUDE_CODE_SESSION_ID", "5e55-11")
	f.want(0, args, "SKIP  ", "WARN  ", "PASS", "!UNJUDGED")
}

var artifactBudgetRowTimeRE = regexp.MustCompile("`" + regexp.QuoteMeta(mutateProgram) + " ([^`]*--row-set [^`]* dispatched-at [0-9][^`]*)`")

// A dispatch without a ledger row whose transcript is damaged is judged by the time that its line there still holds whole.
// The right cell passes with a warning; any other is refused with the command that writes that time, which is typed as
// printed and settles the row while it stays in flight. Where the line holds no whole time, no cell passes for right.
func TestArtifactBudgetDamagedLead(t *testing.T) {
	const at = `"timestamp":"2030-01-02T02:04:05.123Z"`
	const said = `"message":{"id":"m","role":"assistant","content":[{"type":"tool_use","id":"toolu_r1","name":"Agent","input":{"prompt":"go`
	const first, last, end = `{"type":"assistant",` + at + `,` + said, `{"type":"assistant",` + said, `"}}]},` + at + `}`
	args := []string{"--only", record.SnapshotName}
	right, wrong := artifactBudgetAgo(60), artifactBudgetAgo(61)
	row := func(ts, status string) string { return artifactBudgetFlight("r1 toolu_r1", "-", ts, status) }
	const table = "## Recent Activity\n- 2030-01-02T02:00:00Z began\n" + artifactBudgetHead
	stamps := func(f *artifactBudgetFx, had, now string) []string {
		f.snap(table + had)
		return []string{"--stamps", f.put(f.out("cand"), table+now), "--payload", f.put(f.out("pay"), now)}
	}
	for _, c := range []struct{ what, text, line string }{
		{"cut behind its timestamp", "{}\n" + first + "\n", "line 2"},
		{"a bad byte", last + "\xff" + end + "\n", "line 1"},
		{"a NUL on the line", last + "\x00" + end + "\n", "line 1"},
		{"a NUL on another line", "\x00\n" + last + end + "\n", "line 2"},
	} {
		t.Run(c.what, func(t *testing.T) {
			f := artifactBudgetWorld(t, basetest.Installed())
			f.session("r1", "r2")
			f.ledger(artifactBudgetSpawn(artifactBudgetAgo(59), "dev", "r2"))
			f.lead(c.text)
			f.snap(table + row(right, "in-flight"))
			named := c.line + " of the lead's transcript"
			if res := f.want(0, args, "PASS", "WARN  ", named, "!UNJUDGED", "!SKIP", "!ERROR", "!--row-set"); res.Values["unjudged"] != "0" {
				t.Errorf("unjudged %q", res.Values["unjudged"])
			}
			// So does a write that adds the row, and one that changes it; with another time each is refused.
			f.want(0, stamps(f, "", row(right, "in-flight")), "WARN  cand line ", named, "!UNJUDGED", "!ERROR")
			f.want(0, stamps(f, row(right, "in-flight"), row(right, "in-flight, x")), "WARN  cand line ", named, "!ERROR")
			f.want(2, stamps(f, "", row(wrong, "in-flight")), "UNJUDGED  cand line ", "write "+right+" into it", "!WARN")

			f.snap(table + row(wrong, "in-flight"))
			f.want(2, args, "UNJUDGED", named, "that command settles it, and the row stays in flight", "!PASS")
			_, o, e := f.run(args...)
			typed := artifactBudgetRowTimeRE.FindAllStringSubmatch(o+e, -1)
			if len(typed) != 1 {
				t.Fatalf("%d command(s) are printed:\n%s", len(typed), o+e)
			}
			words := strings.Fields(typed[0][1])
			if res := base.Call(f.w, strings.Join(words[:2], " "), words[2:]...); res.Exit != 0 {
				t.Fatalf("%q: exit %d %s%s", words, res.Exit, res.Printed, res.PrintedErr)
			}
			if data, err := os.ReadFile(record.SnapshotPath(f.w)); err != nil || !strings.HasSuffix(string(data), row(right, "in-flight")) {
				t.Errorf("%q: %v\n%s", words, err, data)
			}
			f.want(0, args, "PASS", "WARN  ", "!UNJUDGED", "!ERROR")
		})
	}
	// Cut before its timestamp, the line holds no time: the row is only named, and a write that adds it is refused.
	f := artifactBudgetWorld(t, basetest.Installed())
	f.session("r1", "r2")
	f.ledger(artifactBudgetSpawn(artifactBudgetAgo(59), "dev", "r2"))
	f.lead(last + "\n")
	for _, ts := range []string{right, wrong} {
		f.snap(table + row(ts, "in-flight"))
		f.want(0, args, "SKIP  ", "!UNJUDGED", "!--row-set")
		f.want(2, stamps(f, "", row(ts, "in-flight")), "UNJUDGED  cand line ", "!--row-set r1", "ERROR: ", artifactBudgetAddedRow)
	}
	// The same row is refused as a new one with a time, and written with `-`, where it stays in flight.
	f.snap(table)
	add := func(ts string) base.Result {
		return base.Call(f.w, record.SnapshotUpdateVerb, "--row-add", strings.Trim(strings.TrimSpace(row(ts, "in-flight")), "| "))
	}
	res := add(right)
	if data, err := os.ReadFile(record.SnapshotPath(f.w)); res.Exit != 2 || err != nil || string(data) != table {
		t.Errorf("with a time: exit %d %v\n%s", res.Exit, err, data)
	}
	if res := add("-"); res.Exit != 0 {
		t.Fatalf("with no time: exit %d %s%s", res.Exit, res.Printed, res.PrintedErr)
	}
	f.inflight(row("-", "in-flight"))
	f.want(0, args, "PASS", "!UNJUDGED", "!ERROR")
	// Once its teammate has ended, the row is added with `-` and the status it ended with.
	f.snap(table)
	ended := row("-", record.SnapshotStatusDelivered)
	if res := base.Call(f.w, record.SnapshotUpdateVerb, "--row-add", strings.Trim(strings.TrimSpace(ended), "| ")); res.Exit != 0 {
		t.Fatalf("an ended teammate: exit %d %s%s", res.Exit, res.Printed, res.PrintedErr)
	}
	data, err := os.ReadFile(record.SnapshotPath(f.w))
	if err != nil || len(record.InflightParse(data).InFlightRows()) != 0 || !strings.HasSuffix(string(data), ended) {
		t.Errorf("want the row %q and none in flight: %v\n%s", ended, err, data)
	}
	f.want(0, args, "PASS", "!UNJUDGED", "!SKIP", "!ERROR")
}

// inflight holds the snapshot on disk to one teammate in flight, on the row given.
func (f *artifactBudgetFx) inflight(row string) {
	f.t.Helper()
	data, err := os.ReadFile(record.SnapshotPath(f.w))
	if err != nil || len(record.InflightParse(data).InFlightRows()) != 1 || !strings.HasSuffix(string(data), row) {
		f.t.Errorf("want one row in flight, %q: %v\n%s", row, err, data)
	}
}

// The command is printed only where `snapshot update` finds the row by it: the first word of the agent cell is plain as it
// stands, and no other row's cell opens with it, one that is not in flight included.
func TestArtifactBudgetRowTime(t *testing.T) {
	row := func(agent, status string) string {
		return artifactBudgetFlight(agent, "-", artifactBudgetAgo(60), status)
	}
	for _, c := range []struct{ what, rows, word string }{
		{"plain", row("r1 toolu_r1", "in-flight"), "r1"},
		{"a dot, an at and a dash", row("a.b@c-1", "in-flight"), "a.b@c-1"},
		{"another row's word", row("r1 x", "in-flight") + row("r2 y", "stopped"), "r1"},
		{"backticks", row("`r1` toolu_r1", "in-flight"), ""},
		{"a substitution", row("$(x) y", "in-flight"), ""},
		{"a dash first", row("-x", "in-flight"), ""},
		{"a tab in it", row("a\tb", "in-flight"), "a"},
		{"two rows of one word", row("dev toolu_r1", "in-flight") + row("dev toolu_r2", "stopped"), ""},
	} {
		rows := artifactBudgetDispatchRows(record.SnapshotParse([]byte(artifactBudgetHead+c.rows)), nil)
		if len(rows) == 0 || rows[0].Word != c.word {
			t.Errorf("%s: %+v, want %q", c.what, rows, c.word)
			continue
		}
		if got := artifactBudgetRowTime(rows[0], "T"); strings.Contains(got, "`") != (c.word != "") {
			t.Errorf("%s: %q", c.what, got)
		}
	}
	// So the refusal of such a row names the time and prints no command.
	f := artifactBudgetWorld(t)
	f.session("r1", "r2")
	f.ledger(artifactBudgetSpawn(artifactBudgetAgo(59), "dev", "r2"))
	f.lead(`{"type":"assistant","timestamp":"2030-01-02T02:04:05Z","message":{"content":[{"type":"tool_use","id":"toolu_r1","name":"Agent","input":{"prompt":"go` + "\n")
	f.snap(artifactBudgetHead + artifactBudgetFlight("`r1` toolu_r1", "-", artifactBudgetAgo(61), "in-flight"))
	f.want(2, []string{"--only", record.SnapshotName}, "UNJUDGED", "write "+artifactBudgetAgo(60)+" into it", "No command is printed for it", "!dispatched-at "+artifactBudgetAgo(60))
}

// A row in flight whose dispatched-at holds no full stamp is judged like any other where a record tells its time: it is refused with
// the time and the command that writes it, which is typed as printed and settles it. The same row with that time passes.
func TestArtifactBudgetRowWithNoStamp(t *testing.T) {
	basetest.Beside(t)
	right := artifactBudgetAgo(60)
	row := func(ts string) string { return artifactBudgetFlight("a1 toolu_a1", "dev", ts, "in-flight") }
	args := []string{"--only", record.SnapshotName}
	for _, c := range []struct{ what, cell string }{
		{"a dash", "-"}, {"about", "~2h ago"}, {"empty", ""}, {"an integer epoch", "1893553445"},
	} {
		t.Run(c.what, func(t *testing.T) {
			f := artifactBudgetWorld(t, basetest.Installed())
			f.session("a1")
			f.ledger(artifactBudgetSpawn(right, "dev", "a1"))
			stamps := func(cell string) []string {
				f.snap(artifactBudgetHead)
				return []string{"--stamps", f.put(f.out("cand"), artifactBudgetHead+row(cell)), "--payload", f.put(f.out("pay"), row(cell))}
			}
			f.want(1, stamps(c.cell), "LATE  cand line ", "is not its dispatch's ledger ts "+right, "--row-set a1 dispatched-at "+right, "and make the write again")
			f.want(0, stamps(right), "!LATE", "!WARN", "!ERROR")
			f.snap(artifactBudgetHead + row(c.cell))
			_, o, e := f.run(args...)
			typed := artifactBudgetRowTimeRE.FindAllStringSubmatch(o+e, -1)
			f.want(1, args, "LATE  ", "is not its dispatch's ledger ts "+right, "!BACKDATED", "!PASS")
			if len(typed) != 1 {
				t.Fatalf("%d command(s) are printed:\n%s", len(typed), o+e)
			}
			words := strings.Fields(typed[0][1])
			if res := base.Call(f.w, strings.Join(words[:2], " "), words[2:]...); res.Exit != 0 {
				t.Fatalf("%q: exit %d %s%s", words, res.Exit, res.Printed, res.PrintedErr)
			}
			f.inflight(row(right))
			f.want(0, args, "PASS", "!LATE", "!UNJUDGED", "!SKIP")
		})
	}
}

// A row with no stamp that no record tells the time of passes with a warning, in the sweep and as a row a write adds.
func TestArtifactBudgetRowWithNoStampAndNoTime(t *testing.T) {
	basetest.Beside(t)
	args := []string{"--only", record.SnapshotName}
	// The first two are the rows a project may hold already: an integer and a dash.
	for _, c := range []struct{ what, cell string }{
		{"an integer cell already in flight", "1893553445"}, {"a dash already in flight", "-"},
		{"about", "~2h ago"}, {"empty", ""},
	} {
		t.Run(c.what, func(t *testing.T) {
			f := artifactBudgetWorld(t, basetest.Installed())
			f.session("a1")
			f.ledger(artifactBudgetSpawn(artifactBudgetAgo(60), "dev", "a1"))
			row := artifactBudgetFlight("gone", "dev", c.cell, "in-flight")
			f.snap(artifactBudgetHead + row)
			res := f.want(0, args, "PASS", "SKIP  ", "WARN  ", "its dispatched-at holds no full stamp", "!UNJUDGED", "!ERROR", "!LATE  ")
			if res.Values["unjudged"] != "1" {
				t.Errorf("unjudged %q", res.Values["unjudged"])
			}
			cand := []string{"--stamps", f.put(f.out("cand"), artifactBudgetHead+row), "--payload", f.put(f.out("pay"), row)}
			f.want(0, cand, "WARN  cand line ", "!UNJUDGED", "!ERROR")
			f.snap(artifactBudgetHead) // the write adds the row
			f.want(0, cand, "WARN  cand line ", "!UNJUDGED", "!ERROR")
			// What the replaced snapshot holds says nothing of a row with no stamp, so one that cannot be read stops none.
			f.snap("x\x00")
			f.want(0, cand, "WARN  cand line ", "!UNJUDGED", "!ERROR", "!cannot be read")
		})
	}
}

// Without a ledger that can be read, a row with no stamp passes with a warning, though one with a ledger would be refused. The line
// that says nothing was compared stands where no row in flight holds a stamp, as before.
func TestArtifactBudgetRowWithNoStampAndNoLedger(t *testing.T) {
	basetest.Beside(t)
	args := []string{"--only", record.SnapshotName}
	row := artifactBudgetFlight("a1 toolu_a1", "dev", "-", "in-flight")
	for _, c := range []struct {
		what, says string
		dir        bool
	}{
		{what: "missing", says: "there is no spawn ledger at "},
		{what: "empty", says: " is empty"},
		{what: "a directory", says: "the spawn ledger cannot be read", dir: true},
	} {
		t.Run(c.what, func(t *testing.T) {
			f := artifactBudgetWorld(t, basetest.Installed())
			f.session("a1")
			switch {
			case c.dir:
				f.put(f.out(filepath.Base(record.SpawnLedgerPath(f.w))+"/x"), "x")
			case c.what == "empty":
				f.ledger("")
			}
			f.snap(artifactBudgetHead + row)
			f.want(0, args, "PASS", "SKIP  ", "WARN  ", c.says, "!UNJUDGED", "!ERROR", "!LATE  ")
			f.want(0, []string{"--stamps", f.put(f.out("cand"), artifactBudgetHead+row), "--payload", f.put(f.out("pay"), row)},
				"WARN  cand line ", c.says, "!UNJUDGED", "!ERROR")
		})
	}
}

// A damaged transcript that still holds the time whole refuses a row with no stamp with that time, exit 2, as it does a stamped one;
// one that holds no whole time passes it with a warning.
func TestArtifactBudgetRowWithNoStampAndADamagedLead(t *testing.T) {
	basetest.Beside(t)
	const at = `"timestamp":"2030-01-02T02:04:05.123Z"`
	const said = `"message":{"id":"m","role":"assistant","content":[{"type":"tool_use","id":"toolu_r1","name":"Agent","input":{"prompt":"go`
	right := artifactBudgetAgo(60)
	args := []string{"--only", record.SnapshotName}
	row := func(ts string) string { return artifactBudgetFlight("r1 toolu_r1", "-", ts, "in-flight") }
	world := func(line string) *artifactBudgetFx {
		f := artifactBudgetWorld(t, basetest.Installed())
		f.session("r1", "r2")
		f.ledger(artifactBudgetSpawn(artifactBudgetAgo(59), "dev", "r2"))
		f.lead(line + "\n")
		return f
	}
	stamps := func(f *artifactBudgetFx, cell string) []string {
		f.snap(artifactBudgetHead)
		return []string{"--stamps", f.put(f.out("cand"), artifactBudgetHead+row(cell)), "--payload", f.put(f.out("pay"), row(cell))}
	}
	whole := world(`{"type":"assistant",` + at + `,` + said)
	for _, cell := range []string{"-", "1893553445"} {
		whole.want(2, stamps(whole, cell), "UNJUDGED  cand line ", "write "+right+" into it", "--row-set r1 dispatched-at "+right)
		whole.snap(artifactBudgetHead + row(cell))
		whole.want(2, args, "UNJUDGED", "write "+right+" into it", "!PASS")
	}
	whole.snap(artifactBudgetHead + row(right))
	whole.want(0, args, "PASS", "WARN  ", "!UNJUDGED")
	cut := world(`{"type":"assistant",` + said)
	cut.want(0, stamps(cut, "-"), "WARN  cand line ", "!UNJUDGED", "!ERROR")
	cut.snap(artifactBudgetHead + row("-"))
	cut.want(0, args, "PASS", "SKIP  ", "WARN  ", "!UNJUDGED", "!ERROR")
	// So does one that stands twice, cut short, with a NUL: the transcript is damaged and no time is told.
	const twice = `{"type":"assistant",` + at + `,` + said
	nul := world(twice + "\n" + twice + "\x00")
	nul.want(0, stamps(nul, "-"), "WARN  cand line ", "!UNJUDGED", "!ERROR")
	nul.snap(artifactBudgetHead + row("-"))
	nul.want(0, args, "PASS", "SKIP  ", "WARN  ", "!UNJUDGED", "!ERROR")
}

// A row whose dispatched-at is its own dispatch's time is not BACKDATED, though another dispatch of its role is the nearer one
// by the role cell: the time the refusal names, typed as printed, settles the row. With another time it is still refused.
func TestArtifactBudgetOwnTimeIsNotBackdated(t *testing.T) {
	basetest.Beside(t)
	right, later := artifactBudgetAgo(60), artifactBudgetAgo(50)
	wrong := artifactBudgetAgo(61)
	args := []string{"--only", record.SnapshotName}
	for _, c := range []struct {
		what, agent, role, ledger, lead string
	}{
		{"a dispatch the transcript alone tells", "r1 toolu_r1", "adversary", artifactBudgetSpawn(later, "adversary", "r2"),
			`{"type":"assistant","timestamp":"2030-01-02T02:04:05.123Z","message":{"id":"m","role":"assistant","content":[{"type":"tool_use","id":"toolu_r1","name":"Agent","input":{"prompt":"go"}}]}}` + "\n"},
		{"a ledger role that the row's cell shortens", "a1 toolu_a1", "dev", artifactBudgetSpawn(right, "dev-story", "a1") + artifactBudgetSpawn(later, "dev", "b1"), ""},
	} {
		t.Run(c.what, func(t *testing.T) {
			f := artifactBudgetWorld(t, basetest.Installed())
			f.session("r1", "r2", "a1", "b1")
			f.ledger(c.ledger)
			f.lead(c.lead)
			row := func(ts string) string { return artifactBudgetFlight(c.agent, c.role, ts, "in-flight") }
			f.snap(artifactBudgetHead + row("-"))
			f.want(1, args, "LATE  ", "!BACKDATED")
			_, o, e := f.run(args...)
			typed := artifactBudgetRowTimeRE.FindAllStringSubmatch(o+e, -1)
			if len(typed) != 1 {
				t.Fatalf("%d command(s) are printed:\n%s", len(typed), o+e)
			}
			words := strings.Fields(typed[0][1])
			if res := base.Call(f.w, strings.Join(words[:2], " "), words[2:]...); res.Exit != 0 {
				t.Fatalf("%q: exit %d %s%s", words, res.Exit, res.Printed, res.PrintedErr)
			}
			f.inflight(row(right))
			f.want(0, args, "PASS", "!BACKDATED", "!LATE  ", "!UNJUDGED")
			// The same row with a wrong time is back-dated as before.
			f.snap(artifactBudgetHead + row(wrong))
			f.want(1, args, "LATE  ", "BACKDATED  ")
			// So does the check of a write: the right time passes and the dash is refused.
			stamps := func(ts string) []string {
				f.snap(artifactBudgetHead)
				return []string{"--stamps", f.put(f.out("cand"), artifactBudgetHead+row(ts)), "--payload", f.put(f.out("pay"), row(ts))}
			}
			f.want(0, stamps(right), "!BACKDATED", "!LATE  ")
			f.want(1, stamps("-"), "LATE  cand line ", "!BACKDATED  cand line ")
		})
	}
	// A damaged transcript that holds the row's time whole exempts it too.
	f := artifactBudgetWorld(t, basetest.Installed())
	f.session("r1", "r2")
	f.ledger(artifactBudgetSpawn(later, "adversary", "r2"))
	f.lead(`{"type":"assistant","timestamp":"2030-01-02T02:04:05.123Z","message":{"content":[{"type":"tool_use","id":"toolu_r1","name":"Agent","input":{"prompt":"go` + "\n")
	f.snap(artifactBudgetHead + artifactBudgetFlight("r1 toolu_r1", "adversary", right, "in-flight"))
	f.want(0, args, "PASS", "WARN  ", "!BACKDATED", "!UNJUDGED")
}

// The exemption is for the row's own dispatch alone. Where the agent cell is a dispatch's ledger name alone, a row that holds
// the earlier time of another dispatch of its role is still back-dated. With `a1 toolu_a1` in that cell the row is judged by
// its role, and gets LATE without BACKDATED.
func TestArtifactBudgetAnotherDispatchsTimeIsBackdated(t *testing.T) {
	basetest.Beside(t)
	f := artifactBudgetWorld(t, basetest.Installed())
	f.session("a1", "b1")
	other, own := artifactBudgetAgo(70), artifactBudgetAgo(60)
	f.ledger(artifactBudgetSpawn(other, "dev", "b1") + artifactBudgetSpawn(own, "dev", "a1"))
	f.snap(artifactBudgetHead + artifactBudgetFlight("a1", "dev", other, "in-flight"))
	f.want(1, []string{"--only", record.SnapshotName}, "LATE  ", "BACKDATED  ", "is 600 s before its dispatch")
}

// One write that adds a row with no stamp and a new row with one, neither with a time any record tells: only the stamped one is
// refused.
func TestArtifactBudgetStampsNewRowsOfBothKinds(t *testing.T) {
	basetest.Beside(t)
	f := artifactBudgetWorld(t, basetest.Installed())
	f.session("a1")
	f.ledger(artifactBudgetSpawn(artifactBudgetAgo(60), "dev", "a1"))
	rows := artifactBudgetFlight("gone", "dev", "-", "in-flight") + artifactBudgetFlight("who", "dev", artifactBudgetAgo(60), "in-flight")
	f.snap(artifactBudgetHead)
	args := []string{"--stamps", f.put(f.out("cand"), artifactBudgetHead+rows), "--payload", f.put(f.out("pay"), rows)}
	res, o, e := f.run(args...)
	artifactBudgetHold(t, "both kinds", res, 2, o+e, []string{`agent cell "gone"`, `agent cell "who"`, "WARN  cand line ", "ERROR: "})
	var unjudged []string
	for _, l := range strings.Split(o+e, "\n") {
		if strings.HasPrefix(l, "UNJUDGED  ") {
			unjudged = append(unjudged, l)
		}
	}
	if len(unjudged) != 1 || !strings.Contains(unjudged[0], `agent cell "who"`) {
		t.Errorf("want one UNJUDGED line, for the stamped row: %q", unjudged)
	}
}
