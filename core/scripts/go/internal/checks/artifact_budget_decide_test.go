package checks

import (
	"reflect"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
	"ai-dlc/internal/round"
)

func TestArtifactBudgetArgs(t *testing.T) {
	basetest.Beside(t)
	for _, c := range []struct {
		args string
		form string // "" refused
	}{
		{"", artifactBudgetFormSweep},
		{"--only pipeline-snapshot.md", artifactBudgetFormSweep},
		{"--only prd.md", artifactBudgetFormSweep}, {"--only snapshot.md", ""}, {"--only whole-read-pool", ""},
		{"--warn-only --fail-on pipeline-snapshot.md --fail-on whole-read-pool", artifactBudgetFormSweep},
		{"--stamps a --payload b", artifactBudgetFormStamps},
		{"--payload b --stamps a", artifactBudgetFormStamps},
		{"--measure a", artifactBudgetFormMeasure},
		{"--stamps a", ""}, {"--payload b", ""}, {"--stamps a --payload b --measure c", ""},
		{"--measure a --only b", ""}, {"--stamps a --payload b --warn-only", ""}, {"--measure a --fail-on gate-log.md", ""},
		{"--only", ""}, {"--only --warn-only", ""}, {"--measure", ""}, {"--only a --only b", ""}, {"--warn-only --warn-only", ""},
		{"--root /x", ""}, {"--quiet", ""}, {"--check-evidence", ""}, {"x", ""}, {"--fail-on prd.md", ""}, {"--fail-on snapshot.md", ""},
	} {
		got, why := artifactBudgetArgs(strings.Fields(c.args))
		if (why == "") != (c.form != "") || why == "" && got.Form != c.form {
			t.Errorf("%q: %q, %q; want form %q", c.args, got.Form, why, c.form)
		}
	}
	if _, why := artifactBudgetArgs([]string{"--fail-on", record.SnapshotName + " gate-log.md"}); why == "" {
		t.Error("two names in one value were taken")
	}
}

func TestArtifactBudgetNumber(t *testing.T) {
	basetest.Beside(t)
	for _, c := range []struct {
		raw  string
		want int64 // -1 refused
	}{
		{"", 7}, {"1", 1}, {"90000", 90000}, {"999999999", 999999999}, {"1000000000", -1}, {"0", -1}, {"010", -1}, {"-5", -1},
		{"5 ", -1}, {"5x", -1}, {"0x10", -1}, {"\u0665", -1}, {"5\xa0", -1}, {"5\n", -1},
	} {
		got, err := artifactBudgetNumber("X", c.raw, 7, 1)
		if (err != nil) != (c.want < 0) || err == nil && got != c.want {
			t.Errorf("%q: %d, %v; want %d", c.raw, got, err, c.want)
		}
	}
	if got := artifactBudgetEnvOf("pipeline-snapshot.md"); got != "AI_DLC_BUDGET_PIPELINE_SNAPSHOT_MD" {
		t.Error(got)
	}
	if _, err := artifactBudgetSettingsOf(func(n string) string { return map[string]string{artifactBudgetEnvStrike: "Forbid"}[n] }); err == nil {
		t.Error("a posture in other letters was taken")
	}
}

func TestArtifactBudgetSections(t *testing.T) {
	basetest.Beside(t)
	for _, c := range []struct {
		line, extra string
		ok          bool
	}{
		{"## Pipeline Position", "", true}, {"## In-Flight Teammates (none)", "", true}, {"##  Open Items\t", "", true}, {"## Open Items\r", "", true},
		{"## Teammate Ledger (detail)", "", false}, {"## open items", "", false}, {"## \u00a0Open Items", "", false}, {"## Op\u0435n Items", "", false},
		{"## \xffOpen Items", "", false}, {"## Notes", "Notes", true}, {"## Notes (old)", "Other, Notes", true}, {"## Notes", "Other\nNotes", true},
		{"## Notes", "notes", false}, {"## Notes", ",", false}, {"### Notes", "", true}, {"##Notes", "", true}, {"## ", "", true},
	} {
		set, err := artifactBudgetSettingsOf(func(n string) string { return map[string]string{artifactBudgetEnvExtra: c.extra}[n] })
		if err != nil {
			t.Fatal(err)
		}
		if got := artifactBudgetUnknown(artifactBudgetDoc(c.line+"\n"), set.Extra); (len(got) == 0) != c.ok {
			t.Errorf("%q extra %q: %q", c.line, c.extra, got)
		}
	}
}

func TestArtifactBudgetInflightRows(t *testing.T) {
	basetest.Beside(t)
	const head, bare = "## In-Flight Teammates\n| a | status |\n|---|:---:|\n", "## In-Flight Teammates\na | b | status\n"
	for _, c := range []struct {
		name, text     string
		struck, status int
	}{
		{"three words", head + "| x | in-flight |\n| x | delivered-reachable |\n| x | stopped |\n", 0, 0},
		{"notes after the word", head + "| x | in-flight, since then |\n| x | `stopped` (handoff) |\n| x | in-flight; y |\n| x | in-flight\tz |\n", 0, 0},
		{"another word", head + "| x | delivered |\n", 0, 1},
		{"other letters", head + "| x | In-Flight |\n", 0, 1},
		{"no space behind the word", head + "| x | in-flight\u00a0y |\n| x | in-flight\xffy |\n| x | in-flight\u0435 |\n", 0, 3},
		{"a header behind a character that is no letter", "## In-Flight Teammates\n| a | \u200bstatus\u0435 |\n| x | gone |\n| x | stopped |\n", 0, 1},
		{"a header with a letter outside ASCII in the word", "## In-Flight Teammates\n| a | s\u0435tatus |\n| x | gone |\n| x | stopped |\n", 0, 1},
		{"rows whose status is the word beside such a character", "## In-Flight Teammates\n| a | status |\n| x | \u201cstatus\u201d |\n| x | \u00e9status |\n| x | gone |\n| x | \u00a0status |\n", 0, 4},
		{"a wide space around the word", head + "| x | \u00a0stopped |\n", 0, 1},
		{"a wide space before the bar", head + "\u00a0| x | gone |\n", 0, 1},
		{"a lone byte that is a space before the bar", head + "\xa0| x | gone |\n\xffx | gone\n", 0, 2},
		{"a carriage return at the end", "## In-Flight Teammates\r\n| a | status |\r\n| x | stopped |\r\n| x | gone |\r\n", 0, 1},
		{"a NUL in the word", head + "| x | in-fl\x00ight |\n", 0, 1},
		{"struck", head + "| ~~x~~ | - |\n", 1, 0},
		{"struck elsewhere", "## Recent Activity\n~~x~~\n" + head + "| x | stopped |\n## Open Items\n~~y~~ | gone |\n", 0, 0},
		{"no status column", "## In-Flight Teammates\n| a | deliverable |\n| x | file |\n", 0, 0},
		{"empty, none, prose", head + "(none)\n\nwaiting for `a | b | c`\n", 0, 0},
		{"no leading bar", bare + "x | y | gone\nx | y | stopped\nsee `git log | wc -l`\n", 0, 1},
		{"a bar inside a cell", head + "| x|y | gone |\n", 0, 1},
		{"two spaces in the heading", "##  In-Flight Teammates\n| a | status |\n| x | gone |\n~~z~~\n", 1, 1},
	} {
		d := artifactBudgetDoc(c.text)
		if a, b := artifactBudgetStruck(d), artifactBudgetBadStatus(d); len(a) != c.struck || len(b) != c.status {
			t.Errorf("%s: struck %q, status %q; want %d, %d", c.name, a, b, c.struck, c.status)
		}
	}
}

func TestArtifactBudgetMarkers(t *testing.T) {
	basetest.Beside(t)
	for _, c := range []struct {
		line           string
		plain, forbids bool
	}{
		{"SUPERSEDED by the next", true, true}, {"- **[SUPERSEDED 2030-01-01]** old", true, true}, {"was\u00a0SUPERSEDED", true, true}, {"\xffSUPERSEDED\x00", true, true},
		{"\tSUPERSEDED\r", true, true}, {"(SUPERSEDED)", true, true}, {"eSUPERSEDED", false, false}, {"\u00e9SUPERSEDED", true, true},
		{"superseded by the short form", false, false}, {"WONTFIX/SUPERSEDED", false, false}, {"SUPERSEDED/x", false, false}, {"~~old~~", false, true}, {"~~ old", false, false},
	} {
		d := artifactBudgetDoc("## Open Items\n" + c.line + "\n")
		if a, b := len(artifactBudgetMarkers(d, false)) == 1, len(artifactBudgetMarkers(d, true)) == 1; a != c.plain || b != c.forbids {
			t.Errorf("%q: %v %v", c.line, a, b)
		}
	}
	if got := artifactBudgetMarkers(artifactBudgetDoc("## In-Flight Teammates\n~~x~~ SUPERSEDED\n"), true); got != nil {
		t.Errorf("the dispatch table: %v", got)
	}
}

func TestArtifactBudgetMisfiled(t *testing.T) {
	basetest.Beside(t)
	const at = "2030-01-01T01:02Z did it"
	for _, c := range []struct {
		section, line string
		n             int
	}{
		{"Sprint Context", "- " + at, 1}, {"Sprint Context", "* `**" + at, 1}, {"Sprint Context", "12.\t`" + at, 1},
		{"Recent Activity", "- " + at, 0}, {"Sprint Context", at, 0}, {"Sprint Context", "  - " + at, 0}, {"Sprint Context", "- gate: " + at, 0},
		{"Sprint Context", "-\u00a0" + at, 0}, {"Sprint Context", "-" + at, 0}, {"Notes", "- " + at, 0}, {"Sprint Context", "- 2030-01-01 did", 0},
	} {
		if got := artifactBudgetMisfiled(artifactBudgetDoc("## " + c.section + "\n" + c.line + "\n")); len(got) != c.n {
			t.Errorf("%s %q: %v", c.section, c.line, got)
		}
	}
	if got := artifactBudgetCut("ab\u00e9", 3); got != "ab" {
		t.Errorf("cut inside a character: %q", got)
	}
}

func TestArtifactBudgetEpoch(t *testing.T) {
	basetest.Beside(t)
	for in, want := range map[string]int64{"1970-01-01T00:00Z": 0, "2030-01-02T03:04:05Z": basetest.Start.Unix(), "2024-02-29T23:59:59Z": 1709251199, "2000-03-01T00:00:00Z": 951868800} {
		if got := artifactBudgetStampAt(in); got != want {
			t.Errorf("%s: %d, want %d", in, got, want)
		}
	}
}

func TestArtifactBudgetFuture(t *testing.T) {
	basetest.Beside(t)
	now := basetest.Start.Unix() // 2030-01-02T03:04:05Z
	const late = "2030-01-02T05:00Z"
	for _, c := range []struct {
		name, line string
		n          int
	}{
		{"inside the slack", "- 2030-01-02T03:14:05Z x", 0}, {"one second past it", "- 2030-01-02T03:14:06Z x", 1}, {"minutes only", "- 2030-01-02T03:15Z x", 1},
		{"past", "- 2030-01-02T03:00Z x", 0}, {"at the end", "gate PASSED -- " + late, 1}, {"a deadline behind a leading stamp", "- 2030-01-02T01:00Z until " + late, 0},
		{"bold", "**" + late + "** x", 1}, {"star, bold", "* **" + late + "** x", 1}, {"bold and past, a deadline", "**2030-01-02T01:00Z** until " + late, 0},
		{"no dot in the number", "12 " + late, 1}, {"numbered", "3. " + late + " x", 1},
		{"range", "- " + late + "-06:00Z", 0}, {"en dash range", "- " + late + "\u201306:00Z", 0}, {"arrow range", "- " + late + "\u219206:00Z", 0},
		{"spaced range", "- " + late + " - 06:00Z", 0}, {"to", "- " + late + " to 06:00Z", 0}, {"spaced en dash", "- " + late + " \u20136", 0},
		{"a dash and words", "- " + late + " - DEPLOY DONE", 1}, {"to and words", "- " + late + " to be", 1}, {"two spaces before the dash", "- " + late + "  - 06:00Z", 1},
		{"a wide space before the dash", "- " + late + "\u00a0- 06:00Z", 1}, {"a tab before the dash", "- " + late + "\t- 06:00Z", 1},
		{"approximate", "- ~" + late, 0}, {"range end", "x 01:00Z-" + late, 0}, {"spaced range end is read", "x 01:00Z - " + late, 1},
		{"date only", "- 2030-01-03 x", 0}, {"placeholder", "- 2030-01-03Txx:xxZ x", 0}, {"no zone", "- 2030-01-03T01:00 x", 0},
		{"two on the line", "a " + late + " b " + late, 2}, {"bytes that are no text", "- \xff " + late, 1}, {"a NUL before it", "- \x00" + late, 1}, {"carriage return", "- " + late + "\r", 1},
		{"other digits", "- 2030-01-0\u0663T05:00Z", 0}, {"clock correction", "- 2030-01-02T03:00Z CLOCK CORRECTION: rewrote 1: " + late, 0},
	} {
		if got := artifactBudgetFuture(artifactBudgetDoc("## Recent Activity\n"+c.line+"\n"), "s", now, nil); len(got) != c.n {
			t.Errorf("%s: %q: %q", c.name, c.line, got)
		}
		if got := artifactBudgetFuture(artifactBudgetDoc("## Open Items\n"+c.line+"\n"), "s", now, nil); got != nil {
			t.Errorf("%s in another section: %q", c.name, got)
		}
	}
	row := func(at, status string) string {
		return artifactBudgetHead + artifactBudgetFlight("a", "dev", at, status)
	}
	for text, n := range map[string]int{
		row(late, "delivered-reachable"): 1, row("`"+late+"`", "in-flight"): 1, row("2030-01-02T03:00Z", "in-flight, since "+late): 0,
		"## In-Flight Teammates\n| a | when |\n| x | " + late + " |\n":            0,
		"## In-Flight Teammates\na | dispatched-at\nx | " + late + "\n":           1,
		"## In-Flight Teammates\na | dispatched-at\nx | " + late + " | y\n":       0,
		"## In-Flight Teammates\n| a | dispatched-at\u00a0|\n| x | " + late + "|": 0,
	} {
		if got := artifactBudgetFuture(artifactBudgetDoc(text), "s", now, nil); len(got) != n {
			t.Errorf("%q: %q", text, got)
		}
	}
	want := []string{"FUTURE  s line 2: " + late + " is 115 min ahead of now (Recent Activity)"}
	if got := artifactBudgetFuture(artifactBudgetDoc("## Recent Activity\n- "+late+"\n"), "s", now, nil); !reflect.DeepEqual(got, want) {
		t.Errorf("%q", got)
	}
}

func TestArtifactBudgetMalformedAndEstimated(t *testing.T) {
	basetest.Beside(t)
	now := basetest.Start.Unix()
	all := map[int]bool{0: true}
	for _, c := range []struct {
		line     string
		bad, est int
	}{
		{"2030-01-02T02:2xZ", 1, 0}, {"2030-01-02T02:5Z", 1, 0}, {"2030-01-02T02:", 1, 0}, {"2030-01-02T02:\u0662\u0665Z", 1, 0}, {"2030-01-02T02:\t5Z", 1, 0},
		{"2030-01-02T02:25", 0, 0}, {"~2030-01-02T02:2xZ", 0, 0}, {"2030-01-02Txx:xxZ", 0, 0}, {"2030-01-02T2:25Z", 0, 0}, {"a 2030-01-02T02:2x b 2030-01-02T02:3x", 2, 0},
		{"done (~03:30Z)", 0, 1}, {"done (~03:10Z)", 0, 0}, {"done (~03:14:06Z)", 0, 1}, {"done (~03:14:05Z)", 0, 0}, {"until ~03:30Z", 0, 0}, {"ETA: ~03:30Z", 0, 0}, {"due (~03:30Z)", 0, 0},
		{"beta ~03:30Z", 0, 1}, {"\u2192 ~03:30Z", 0, 0}, {"-> ~03:30Z", 0, 0}, {"done ~03:30Z-04:00Z", 0, 0}, {"done ~03:30Z - 04:00Z", 0, 0}, {"CLOCK CORRECTION ~03:30Z", 0, 0},
		{"until\u00a0~03:30Z", 0, 1}, {"2030-01-02 ~03:30Z", 0, 1}, {"2030-01-03 noted, ~03:30Z", 0, 1}, {"20300102T01 ~03:30Z", 0, 1}, {"done ~23:00Z", 0, 0}, {"2030-01-01 ~03:30Z", 0, 0}, {"2030-01-01 noted, ~03:30Z", 0, 1}, {"2030-01-05 ~03:30Z", 0, 1},
	} {
		d := artifactBudgetDoc(c.line + "\n")
		bad, est := artifactBudgetMalformed(d, "s", all), artifactBudgetEstimated(d, "s", now, all)
		if len(bad) != c.bad || len(est) != c.est {
			t.Errorf("%q: malformed %q, estimated %q", c.line, bad, est)
		}
		for _, l := range est {
			if !strings.HasPrefix(l, "WARN ") {
				t.Errorf("%q does not open as the writer passes it on", l)
			}
		}
		if artifactBudgetMalformed(d, "s", nil) != nil || artifactBudgetEstimated(d, "s", now, nil) != nil {
			t.Errorf("%q was judged on a line that was not added", c.line)
		}
	}
}

func TestArtifactBudgetAdded(t *testing.T) {
	basetest.Beside(t)
	cand := []string{"## Recent Activity", "- old", "- 2030-01-02T05:00Z x", "- 2030-01-02T05:00Z x", "- 2030-01-02T05:00Z x and more", ""}
	for _, c := range []struct {
		name    string
		payload []string
		want    map[int]bool
		missing bool
	}{
		{"every copy of a whole line, and not a line that holds it", []string{"- 2030-01-02T05:00Z x"}, map[int]bool{2: true, 3: true}, false},
		{"a piece", []string{"2030-01-02T05:00Z x and"}, map[int]bool{4: true}, false},
		{"a piece too short to tell lines apart", []string{"- 2030-01-02T05:"}, map[int]bool{}, false},
		{"nothing", []string{""}, map[int]bool{}, false},
		{"another file's line", []string{"- other"}, map[int]bool{}, true},
		{"a line end apart", []string{"- old\r"}, map[int]bool{}, true},
	} {
		if got, missing := artifactBudgetAdded(cand, c.payload); !reflect.DeepEqual(got, c.want) || (missing != "") != c.missing {
			t.Errorf("%s: %v, %q", c.name, got, missing)
		}
	}
}

func TestArtifactBudgetBackdated(t *testing.T) {
	basetest.Beside(t)
	ledger := artifactBudgetSpawn("2030-01-01T01:19:55Z", "dev", "Dev-A") + artifactBudgetSpawn("2030-01-01T01:23:30Z", "dev", "dev-b") +
		artifactBudgetSpawn("2030-01-01T02:17:32Z", "pm", "") + "not a row\n" + `{"ts":"yesterday","role":"qa"}` + "\n"
	rows, unread := artifactBudgetLedger([]byte(ledger))
	if len(rows) != 3 || unread != 2 {
		t.Fatalf("%v, %d", rows, unread)
	}
	for _, c := range []struct {
		row  string
		read bool
	}{
		{`{"ts":"2030-00-02T03:04:05Z"}`, false}, {`{"ts":"2030-13-02T03:04:05Z"}`, false}, {`{"ts":"2030-12-02T03:04:05Z"}`, true},
		{`{"ts":"2030-01-00T03:04:05Z"}`, true}, {`{"ts":"2030-01-32T03:04:05Z"}`, false}, {`{"ts":"2030-02-31T03:04:05Z"}`, true},
		{`{"ts":"2030-01- 2T03:04:05Z"}`, true}, {`{"ts":"2030-01-02T03:04:05Z\n x"}`, true}, {`{"ts":"2030-01-02T03:04:05Z\u0000"}`, true},
		{`{"ts":"2030-01-02T03:04:05Zx"}`, false}, {`{"ts":"2030-01-02T03:04:05Z","x":["\ud800"]}`, false}, {`{"ts":"2030-01-02T03:04:05Z","\ud800":1}`, false},
		{`{"ts":"2030-01-02T03:04:05Z","x":"\ud83d\ude00\\ud800\udc00"}`, true}, {`{"ts":"2030-01-02T03:04:05Z","x":"\ud800","x":1}`, false},
		{`{"ts":"2030-01-02T03:04:05Z","\ufffd":1}`, true}, {`{"ts":"2030-01-02T03:04:05Z","\udc00":1}`, true},
		{`{"ts":"2030-01- 02T03:04:05Z"}`, false}, {`{"ts":"2030-01-  2T03:04:05Z"}`, false},
		{`{"ts":"2030-01-02T24:04:05Z"}`, false}, {`{"ts":"2030-01-02T23:60:05Z"}`, false}, {`{"ts":"2030-01-02T23:59:60Z"}`, true},
		{`{"ts":"2030-01-02T03:04:61Z"}`, false},
		{`{"ts":"2030-01-02T03:04:05Z","role":5,"name":"a9"}`, false}, {`{"ts":"2030-01-02T03:04:05Z","role":"pm","name":["a"]}`, false},
		{`{"ts":"2030-01-02T03:04:05Z","role":null,"name":false}`, true},
	} {
		if got, _ := artifactBudgetLedger([]byte("\n" + c.row + "\n")); (len(got) == 1) != c.read {
			t.Errorf("%s: %v", c.row, got)
		}
	}
	for _, c := range []struct {
		name, agent, role, at, status string
		fires                         bool
	}{
		{"by name, 125 s late, though another of its role is nearer", "dev-a", "dev", "2030-01-01T01:22:00Z", "in-flight", false},
		{"by role, the next is nearer", "fold", "dev", "2030-01-01T01:22:00Z", "in-flight", true},
		{"60 s early", "x", "pm", "2030-01-01T02:16:32Z", "in-flight", false},
		{"61 s early", "x", "pm", "2030-01-01T02:16:31Z", "in-flight", true},
		{"minutes only, 92 s early", "x", "pm", "2030-01-01T02:16Z", "in-flight", false},
		{"minutes only, 152 s early", "x", "pm", "2030-01-01T02:15Z", "in-flight", true},
		{"a decorated role and status", "x", "`PM` (opus)", "`2030-01-01T02:10:00Z`", "In-Flight, x", true},
		{"delivered", "x", "pm", "2030-01-01T02:10:00Z", "delivered-reachable", false},
		{"stopped", "x", "pm", "2030-01-01T02:10:00Z", "stopped", false},
		{"no dispatch of the role", "x", "architect", "2030-01-01T02:10:00Z", "in-flight", false},
		{"no stamp", "x", "pm", "~2h ago", "in-flight", false},
	} {
		d := artifactBudgetDoc(artifactBudgetHead + artifactBudgetFlight(c.agent, c.role, c.at, c.status))
		if got := artifactBudgetBackdated(artifactBudgetDispatchRows(d, nil), rows, 60, "s"); (len(got) == 1) != c.fires {
			t.Errorf("%s: %q", c.name, got)
		}
	}
}

func TestArtifactBudgetLateRow(t *testing.T) {
	basetest.Beside(t)
	if got := artifactBudgetCandidates("`rem` (serial, pass 1, a7f_f, rem) x@y\u00a0z"); strings.Join(got, " ") != "rem serial pass 1 a7f_f x@y z" {
		t.Errorf("%q", got)
	}
	const ts, other = "2030-01-01T05:00:03Z", "2030-01-01T05:01:00Z"
	yes := func(id, at string) round.WaitDispatch {
		return round.WaitDispatch{ID: id, TS: at, Found: true}
	}
	no := round.WaitDispatch{ID: "n", Cause: "no-agent", Why: "this session started no such teammate", Remedy: "Not said."}
	fault := round.WaitDispatch{ID: "f", Fault: true, Cause: "transcript", Why: "w", Remedy: "Mend it."}
	torn := func(at string, line int) round.WaitDispatch {
		return round.WaitDispatch{ID: "d", Cause: "unsure", Why: "w", DamagedTS: at, DamagedLine: line}
	}
	for _, c := range []struct {
		name, cell string
		answers    []round.WaitDispatch
		want       int
	}{
		{"its own time", ts, []round.WaitDispatch{no, yes("a", ts)}, artifactBudgetHonest},
		{"a clock's", other, []round.WaitDispatch{yes("a", ts)}, artifactBudgetIsLate},
		{"the time and a note", ts + " (x)", []round.WaitDispatch{yes("a", ts)}, artifactBudgetIsLate},
		{"two ids, one time", ts, []round.WaitDispatch{yes("a", ts), yes("b", ts)}, artifactBudgetHonest},
		{"two times", ts, []round.WaitDispatch{yes("a", ts), yes("b", other)}, artifactBudgetIsSkipped},
		{"none", ts, []round.WaitDispatch{no}, artifactBudgetIsSkipped},
		{"no candidate", ts, nil, artifactBudgetIsSkipped},
		{"a reason not known here", ts, []round.WaitDispatch{no, {ID: "u", Cause: "other", Why: "this session started no such teammate, or so"}}, artifactBudgetIsUnsettled},
		{"one could not be asked", ts, []round.WaitDispatch{no, fault}, artifactBudgetIsUnsettled},
		{"a damaged line's time", ts, []round.WaitDispatch{no, torn(ts, 2), torn(ts, 2)}, artifactBudgetIsDamaged},
		{"another than a damaged line's", other, []round.WaitDispatch{torn(ts, 2)}, artifactBudgetIsUnsettled},
		{"a damaged line's and a note", ts + " (x)", []round.WaitDispatch{torn(ts, 2)}, artifactBudgetIsUnsettled},
		{"two damaged lines, two times", ts, []round.WaitDispatch{torn(other, 1), torn(ts, 2)}, artifactBudgetIsUnsettled},
		{"two damaged lines, one time", ts, []round.WaitDispatch{torn(ts, 1), torn(ts, 2)}, artifactBudgetIsUnsettled},
		{"a damaged line and one that could not be asked", ts, []round.WaitDispatch{torn(ts, 2), fault}, artifactBudgetIsUnsettled},
		{"a damaged line, another answered", other, []round.WaitDispatch{torn(other, 2), yes("a", ts)}, artifactBudgetIsLate},
		{"one could not be asked, another answered", other, []round.WaitDispatch{fault, yes("a", ts)}, artifactBudgetIsLate},
	} {
		if got, line := artifactBudgetLateRow(artifactBudgetDispatchRow{Line: 9, Cell: c.cell, Stamp: c.cell}, c.answers, 0, "s"); got != c.want {
			t.Errorf("%s: %d %q, want %d", c.name, got, line, c.want)
		}
	}
	// A row with no stamp that records give different times for is skipped as well.
	if got, line := artifactBudgetLateRow(artifactBudgetDispatchRow{Line: 9, Cell: "-"}, []round.WaitDispatch{yes("a", ts), yes("b", other)}, 0, "s"); got != artifactBudgetIsSkipped {
		t.Errorf("two times, no stamp: %d %q", got, line)
	}
	why := func(id, text string) round.WaitDispatch {
		return round.WaitDispatch{ID: id, Cause: "no-agent", Why: text}
	}
	for _, c := range []struct {
		answers []round.WaitDispatch
		unread  int
		want    string
	}{
		{nil, 0, "it holds no word that can be an id"},
		{[]round.WaitDispatch{no, why("b", no.Why), fault}, 2, `"f": w (Mend it); "n": this session started no such teammate; 2 line(s) of the spawn ledger gave no dispatch`},
		{[]round.WaitDispatch{why("a", "1"), why("b", "2"), why("c", "3")}, 0, `"a": 1; "b": 2; "c": 3`},
		{[]round.WaitDispatch{why("a", "1"), why("b", "2"), why("c", "3"), why("d", "4")}, 0, `"a": 1; "b": 2; "c": 3; and 1 more reason(s)`},
	} {
		if got := artifactBudgetWhys(c.answers, c.unread); got != c.want {
			t.Errorf("%q, want %q", got, c.want)
		}
	}
}

func TestArtifactBudgetAnalyst(t *testing.T) {
	basetest.Beside(t)
	for in, want := range map[string]string{
		`{"aiDlcRoles":{"analyst":{"model":"big"}},"aiDlcModels":{"big":"claude-opus-9[1m]"}}`: "claude-opus-9[1m]",
		`{"aiDlcRoles":{"analyst":{"model":"opus"}}}`:                                          "opus",
		`{"aiDlcRoles":{"analyst":{"model":"opus"}},"aiDlcModels":{"opus":null}}`:              "opus",
		`{"aiDlcRoles":{"analyst":{"model":"opus"}},"aiDlcModels":{"opus":{"x":"1"}}}`:         "",
		`{"aiDlcRoles":{"analyst":{"model":""}}}`:                                              "",
		`{"AIDLCROLES":{"analyst":{"model":"opus"}}}`:                                          "",
		`{"aiDlcRoles":{"analyst":{"Model":"opus"}}}`:                                          "",
		`{}`: "", `[]`: "", ``: "", `{"aiDlcRoles":`: "",
	} {
		if got, why := artifactBudgetAnalyst([]byte(in)); got != want || (why == "") != (want != "") {
			t.Errorf("%s: %q, %q", in, got, why)
		}
	}
}

func TestArtifactBudgetPoolItem(t *testing.T) {
	basetest.Beside(t)
	const head = "### CO-S9-WHOLE-READ-POOL-OVER -- big"
	for _, c := range []struct {
		name, text string
		ok         bool
	}{
		{"open", head + "\n**Status:** OPEN\n", true},
		{"open, cited in its body", "### CO-S9-X\nStatus: OPEN.\nthe WHOLE-READ-POOL row", true},
		{"closed", head + "\n**Status:** CLOSED", false},
		{"partial", head + "\n**Status:** PARTIAL OPEN", false},
		{"another word", head + "\n**Status:** OPENED", false},
		{"a wide space", head + "\nStatus:\u00a0OPEN", false},
		{"other letters", head + "\nstatus: open", false},
		{"open, and says nothing of the pool", "### CO-S9-X\nStatus: OPEN", false},
		{"another level", "#" + head + "\nStatus: OPEN", false},
		{"another blank after the marks", "###\u00a0CO-S9-WHOLE-READ-POOL\nStatus: OPEN", false},
		{"a tab after the marks", "###\tCO-S9-WHOLE-READ-POOL\nStatus: OPEN", false},
		{"two spaces", "###  CO-S9-WHOLE-READ-POOL\nStatus: OPEN", true},
		{"open in a closed one's neighbour", head + "\nStatus: CLOSED\n### CO-S9-Y\nStatus: OPEN", false},
		{"open in a neighbour with no id", head + "\nStatus: CLOSED\n### Other\nStatus: OPEN", false},
		{"open only past the next heading", head + "\nx\n## Later\nStatus: OPEN", false},
	} {
		if got := artifactBudgetPoolItem(record.CloseBacklogParse([]byte(c.text)).Entries); (got != "") != c.ok {
			t.Errorf("%s: %q", c.name, got)
		}
	}
}

func TestArtifactBudgetPaths(t *testing.T) {
	basetest.Beside(t)
	for p, want := range map[string]bool{"a/x-history.md": true, "a/x-archive.md": true, "a/x-archive-2.md": true, "a/x.precompact.md": true, "a/gate-log.md": false, "a/history.md": false, "a/x-archived.md": false} {
		if artifactBudgetArchived(p) != want {
			t.Errorf("archived %s", p)
		}
	}
	for p, want := range map[string]bool{"a/s12/x.md": true, "s1/x.md": true, "a/s12-close/x.md": false, "a/s/x.md": false, "a/s12": false, "a/S12/x.md": false, "a/s\u0661/x.md": false} {
		if artifactBudgetInSlot(p) != want {
			t.Errorf("slot %s", p)
		}
	}
	o := record.OutputName + "/"
	got := artifactBudgetReadPath([]string{"read " + o + "a/notes.md and " + o + "gate-log.md, " + o + "prd.md, " + o + "x-history.md, " + o + "s{n}/b.md " + o + "c.yaml", o + "notes.md"})
	if strings.Join(got, " ") != "c.yaml notes.md" {
		t.Errorf("%q", got)
	}
}

// Nothing tells the time of a row that a cause of the first list stands for, as of another session's; each other
// cause, one not known here included, is a record that is there and gives no sure time.
func TestArtifactBudgetCausesOfNoTime(t *testing.T) {
	r := artifactBudgetDispatchRow{Agent: "a", Cell: "x", Stamp: "s"}
	for want, causes := range map[int][]string{
		artifactBudgetIsSkipped: {round.WaitDispatchCauseID, round.WaitDispatchCauseNoRow, round.WaitDispatchCauseManyRows, round.WaitDispatchCauseNoAgent,
			round.WaitDispatchCauseNoToolUse, round.WaitDispatchCauseNoSession, round.WaitDispatchCauseNamed},
		artifactBudgetIsUnsettled: {round.WaitDispatchCauseUsage, round.WaitDispatchCauseLedger, round.WaitDispatchCauseTranscript, round.WaitDispatchCauseDamagedRow,
			round.WaitDispatchCauseMetaFile, round.WaitDispatchCauseUnsure, round.WaitDispatchCauseManyTimes, round.WaitDispatchCauseTime, "", "another"},
	} {
		for _, cause := range causes {
			if got, _ := artifactBudgetLateRow(r, []round.WaitDispatch{{ID: "a", Cause: cause, Why: "w"}}, 0, "s"); got != want {
				t.Errorf("%q: verdict %d, want %d", cause, got, want)
			}
			// A row with no stamp is skipped for every cause.
			if got, _ := artifactBudgetLateRow(artifactBudgetDispatchRow{Agent: "a", Cell: "-"}, []round.WaitDispatch{{ID: "a", Cause: cause, Why: "w"}}, 0, "s"); got != artifactBudgetIsSkipped {
				t.Errorf("%q with no stamp: verdict %d, want %d", cause, got, artifactBudgetIsSkipped)
			}
		}
	}
}
