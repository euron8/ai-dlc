package hooks

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"syscall"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// lifeTestBands put a 200000 window's bands at 100000, 140000 and 170000, and its ceiling at 180000.
var lifeTestBands = lifeBands{Reserve: 20000, YellowPct: 50, YellowMinLead: 60000, YellowMaxLead: 100000,
	RedPct: 70, RedMinLead: 30000, RedMaxLead: 55000, ImminentPct: 85, ImminentMinLead: 5000, ImminentMaxLead: 25000}

func lifeUseBands(t *testing.T) {
	old := lifeBandValues
	lifeBandValues = func() (lifeBands, error) { return lifeTestBands, nil }
	basetest.Alone(t)
	t.Cleanup(func() { lifeBandValues = old })
}

func lifePut(t *testing.T, w base.World, path, text string) {
	t.Helper()
	if err := w.FS.Mkdir(path[:strings.LastIndexByte(path, '/')], 0o755); err != nil {
		t.Fatal(err)
	}
	if err := w.FS.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func lifeGet(t *testing.T, w base.World, path string) string {
	t.Helper()
	data, err := w.FS.ReadFile(path)
	if err != nil && !base.NothingThere(err) {
		t.Fatal(err)
	}
	return string(data)
}

func lifeTurn(model string, tokens int) string {
	return fmt.Sprintf(`{"type":"assistant","message":{"model":%q,"usage":{"input_tokens":%d}}}`+"\n", model, tokens)
}

const (
	lifeOpus     = "claude-opus-9-9"
	lifeBoundary = `{"type":"system","subtype":"compact_boundary"}` + "\n"
)

func TestLifeSensorLimits(t *testing.T) {
	for _, c := range []struct {
		effective int64
		want      lifeSensorLimits
	}{
		{200000, lifeSensorLimits{100000, 140000, 170000, 180000}},
		{1000000, lifeSensorLimits{880000, 925000, 955000, 980000}}, // held to the largest distance
		{120000, lifeSensorLimits{40000, 70000, 95000, 100000}},     // held to the smallest
		{200055, lifeSensorLimits{100027, 140038, 170046, 180055}},  // a share is rounded down
	} {
		if got := lifeSensorLimitsFor(lifeTestBands, c.effective); got != c.want {
			t.Errorf("%d: %+v, want %+v", c.effective, got, c.want)
		}
	}
	if r := lifeSensorRulesFrom(func(string) string { return "0" }); r.TailBytes <= 0 || r.RecurTurns != 0 {
		t.Errorf("a tail of nothing would read the whole file: %+v", r)
	}
	env := map[string]string{"AI_DLC_SENSOR_RESERVE": "30000", "AI_DLC_SENSOR_RED_PCT": "7 5", "AI_DLC_SENSOR_YELLOW_PCT": "-1",
		"AI_DLC_SENSOR_IMMINENT_PCT": "99999999999999999999"}
	got := lifeSensorBandsFrom(lifeTestBands, func(n string) string { return env[n] })
	want := lifeTestBands
	want.Reserve = 30000
	if got != want {
		t.Errorf("settings: %+v", got)
	}
}

func TestLifeSensorLevel(t *testing.T) {
	l := lifeSensorLimits{100, 140, 170, 180}
	for _, c := range []struct {
		tokens   int64
		declared bool
		want     string
	}{{99, true, "none"}, {100, true, "yellow"}, {139, true, "yellow"}, {140, true, "red"}, {169, true, "red"},
		{170, true, "imminent"}, {170, false, "red"}} {
		if got := lifeSensorLevel(l, c.tokens, c.declared); got != c.want {
			t.Errorf("%d declared %v: %s", c.tokens, c.declared, got)
		}
	}
	if got := lifeSensorLevel(lifeSensorLimits{0, -5, 0, 10}, 50, true); got != "none" {
		t.Errorf("bands that are off: %s", got)
	}
}

func TestLifeSensorStep(t *testing.T) {
	r := lifeSensorRulesFrom(func(string) string { return "" })
	k := record.StatefileKnown
	at := func(level string, tokens, turn, now int64) record.StatefileSensor {
		return record.StatefileSensor{LastLevel: level, LastFireTokens: k(tokens), LastFireTurn: k(turn), TurnCounter: k(now)}
	}
	for name, c := range map[string]struct {
		prev         record.StatefileSensor
		level        string
		tokens       int64
		tell         bool
		atTokens, on int64
	}{
		"first crossing":              {record.StatefileSensor{}, "yellow", 100000, true, 100000, 1},
		"no band":                     {record.StatefileSensor{}, "none", 10, false, 0, 1},
		"same band":                   {at("yellow", 100000, 1, 1), "yellow", 101000, false, 100000, 1},
		"higher band":                 {at("yellow", 100000, 1, 1), "red", 140000, true, 140000, 2},
		"imminent from red":           {at("red", 140000, 1, 1), "imminent", 170000, true, 170000, 2},
		"growth of the full step":     {at("yellow", 100000, 1, 1), "yellow", 150000, true, 150000, 2},
		"growth of one less":          {at("yellow", 100000, 1, 1), "yellow", 149999, false, 100000, 1},
		"twenty readings":             {at("yellow", 100000, 1, 20), "yellow", 100000, true, 100000, 21},
		"nineteen readings":           {at("yellow", 100000, 1, 19), "yellow", 100000, false, 100000, 1},
		"a lower band":                {at("red", 140000, 1, 1), "yellow", 130000, false, 140000, 1},
		"dropped by more than a step": {at("red", 160000, 1, 1), "yellow", 109999, true, 109999, 2},
		"dropped by the step":         {at("red", 160000, 1, 1), "yellow", 110000, false, 160000, 1},
		"dropped to no band":          {at("red", 160000, 1, 1), "none", 5, false, 0, 0},
	} {
		next, tell := lifeSensorStep(c.prev, c.level, c.tokens, r)
		if tell != c.tell || next.LastFireTokens.N != c.atTokens || next.LastLevel != c.level || next.LastMeasured.N != c.tokens {
			t.Errorf("%s: tell %v, %+v", name, tell, next)
		}
		if name != "no band" && next.LastFireTurn.N != c.on {
			t.Errorf("%s: told on turn %d, want %d", name, next.LastFireTurn.N, c.on)
		}
		if next.TurnCounter.N != c.prev.TurnCounter.N+1 {
			t.Errorf("%s: turn %d", name, next.TurnCounter.N)
		}
	}
}

func TestLifeSensorSkip(t *testing.T) {
	r := lifeSensorRules{ThrottleBytes: 1000, RelaxTokens: 30000}
	k := record.StatefileKnown
	prev := func(level string, tokens int64) record.StatefileSensor {
		return record.StatefileSensor{LastLevel: level, LastReadSize: k(5000), LastMeasured: k(tokens), EffectiveWindow: k(200000)}
	}
	noWindow := prev("none", 90000)
	noWindow.EffectiveWindow = record.StatefileCount{}
	for name, c := range map[string]struct {
		prev record.StatefileSensor
		size int64
		skip bool
	}{
		"no state":                    {record.StatefileSensor{}, 1, false},
		"little growth, far away":     {prev("none", 69999), 5999, true},
		"enough growth":               {prev("none", 69999), 6000, false},
		"little growth, near yellow":  {prev("none", 70000), 5000, false},
		"near red":                    {prev("yellow", 110000), 5000, false},
		"far from red":                {prev("yellow", 109999), 5000, true},
		"near imminent":               {prev("red", 150000), 5000, false},
		"in the last band":            {prev("imminent", 175000), 5000, true},
		"a level that is no word":     {prev("", 99999), 5000, true},
		"no window recorded":          {noWindow, 5000, true},
		"a smaller file, another one": {prev("none", 10), 4999, false},
	} {
		if got := lifeSensorSkip(c.prev, c.size, lifeTestBands, r); got != c.skip {
			t.Errorf("%s: skip %v", name, got)
		}
	}
}

func TestLifeArmRow(t *testing.T) {
	const at = "2030-01-02T03:04:05Z"
	row := func(sprint, model string) string {
		return `{"v":1,"ts":"` + at + `","sprint":` + sprint + `,"lead_model":"` + model + `"}` + "\n"
	}
	for name, c := range map[string]struct{ tail, model, sprint, want string }{
		"first":                    {"", "m", "7", row("7", "m")},
		"no sprint":                {"", "m", "", row("null", "m")},
		"no model":                 {"", "", "7", ""},
		"same":                     {row("7", "m"), "m", "7", ""},
		"same, zero in front":      {row("7", "m"), "m", "007", ""},
		"same, no sprint":          {row("null", "m"), "m", "", ""},
		"sprint zero is a sprint":  {row("null", "m"), "m", "0", row("0", "m")},
		"another model":            {row("7", "m"), "n", "7", row("7", "n")},
		"another sprint":           {row("7", "m"), "m", "8", row("8", "m")},
		"another, zero in front":   {row("7", "m"), "m", "08", row("8", "m")},
		"back to an earlier one":   {row("7", "m") + row("7", "n"), "m", "7", row("7", "m")},
		"last line is no row":      {row("7", "m") + "torn {\n", "m", "7", row("7", "m")},
		"last line has no end":     {`{"v":1`, "m", "7", "\n" + row("7", "m")},
		"same, last has no end":    {strings.TrimSuffix(row("7", "m"), "\n"), "m", "7", ""},
		"signs in a model's name":  {"", "<a&b>", "7", row("7", "<a&b>")},
		"a no-break space differs": {row("7", "m"), "m\u00a0", "7", row("7", "m\u00a0")},
	} {
		if got := string(lifeArmRow([]byte(c.tail), c.model, c.sprint, at)); got != c.want {
			t.Errorf("%s:\n%q, want\n%q", name, got, c.want)
		}
	}
	for _, odd := range []string{"a\nb", "a\tb", "a\x00b", "a\xffb", "é"} {
		got := string(lifeArmRow(nil, odd, "7", at))
		var m map[string]any
		if strings.Count(got, "\n") != 1 || json.Unmarshal([]byte(got), &m) != nil {
			t.Errorf("%q is not one line of JSON: %q", odd, got)
		}
	}
}

// No reminder asks for a handoff, and only the last band's names a command.
func TestLifeSensorText(t *testing.T) {
	l := lifeSensorLimitsFor(lifeTestBands, 200000)
	for level, limit := range map[string]string{"yellow": "YELLOW threshold (100000)", "red": "RED threshold (140000)", "imminent": "IMMINENT threshold (170000)"} {
		s := record.StatefileSensor{LastLevel: level, LastMeasured: record.StatefileKnown(171000), EffectiveWindow: record.StatefileKnown(200000),
			ModelFamily: "OPUS", WindowDeclared: true}
		text := lifeSensorText(s, l, 200000)
		if !strings.Contains(text, limit) || !strings.Contains(text, "~171000 tokens (~85% of the 200000-token") {
			t.Errorf("%s: %s", level, text)
		}
		if strings.Contains(text, "/clear") || strings.Contains(text, "."+"sh") || strings.Contains(text, "No context window is declared") {
			t.Errorf("%s holds a word it must not: %s", level, text)
		}
		if got := strings.Contains(text, "scripts/ai-dlc/go/"+"ai-dlc "+record.SnapshotUpdateVerb); got != (level == "imminent") {
			t.Errorf("%s: names the command: %v", level, got)
		}
		if level == "imminent" && (!strings.Contains(text, "roughly 7 more turns") || !strings.Contains(text, "A threshold is not a request.")) {
			t.Errorf("imminent: %s", text)
		}
		s.WindowDeclared = false
		if !strings.Contains(lifeSensorText(s, l, 200000), "set env AI_DLC_MODEL_OPUS_WINDOW") {
			t.Errorf("%s: an assumed window is not said", level)
		}
	}
}

func lifeSensorWorld(t *testing.T, transcript string, opts ...basetest.Option) (base.World, *basetest.Control, Payload) {
	t.Helper()
	lifeUseBands(t)
	w, c := basetest.World(t, opts...)
	lifePut(t, w, record.SnapshotPath(w), "# Snapshot\n\n- sprint_id: 7\n")
	c.SetEnv("AI_DLC_MODEL_OPUS_WINDOW", "200000")
	path := w.Root + "/t/lead.jsonl"
	lifePut(t, w, path, transcript)
	return w, c, Payload{Event: evStop, SessionID: "s-1", TranscriptPath: path}
}

func TestLifeSensorCheck(t *testing.T) {
	for _, opts := range [][]basetest.Option{nil, {basetest.Installed()}} {
		w, _, p := lifeSensorWorld(t, lifeTurn(lifeOpus, 171000), opts...)
		a := lifeSensorCheck(w, p)
		if a.Deny != "" || a.Message != "" || !strings.HasPrefix(a.Context, "[AI-"+"DLC-HOOK-PROVENANCE hook=ai-dlc-context-sensor event=Stop ") ||
			!strings.Contains(a.Context, "IMMINENT") {
			t.Fatalf("the first reading: %+v", a)
		}
		want := "last_level=imminent\nlast_fire_tokens=171000\nlast_fire_turn=1\nturn_counter=1\nlast_measured=171000\nlast_read_size=" +
			fmt.Sprint(len(lifeTurn(lifeOpus, 171000))) + "\nmodel_family=OPUS\nwindow_declared=1\neffective_window=200000\nwindow_source="
		if got := lifeGet(t, w, record.StatefileSensorPath(w)); !strings.HasPrefix(got, want) || strings.Count(got, "\n") != 10 {
			t.Errorf("the state:\n%s", got)
		}
		if got := lifeGet(t, w, record.OutputPath(w, "arm-log.jsonl")); got != `{"v":1,"ts":"2030-01-02T03:04:05Z","sprint":7,"lead_model":"`+lifeOpus+`"}`+"\n" {
			t.Errorf("the model log: %q", got)
		}
		if a := lifeSensorCheck(w, p); a.Context != "" {
			t.Errorf("told twice: %s", a.Context)
		}
		if got := lifeGet(t, w, record.OutputPath(w, "arm-log.jsonl")); strings.Count(got, "\n") != 1 {
			t.Errorf("a second row with no change: %q", got)
		}
	}
}

// Which reading counts: after the last compaction, on the lead's own line, from the last request of a turn
// that called the advisor.
func TestLifeSensorReadingPicked(t *testing.T) {
	side := strings.Replace(lifeTurn(lifeOpus, 171000), `{"type"`, `{"isSidechain":true,"type"`, 1)
	advisor := `{"type":"assistant","message":{"model":"` + lifeOpus + `","usage":{"input_tokens":300000,"iterations":[` +
		`{"type":"message","input_tokens":150000},{"type":"advisor_message","input_tokens":150000}]}}}` + "\n"
	for name, c := range map[string]struct{ transcript, level string }{
		"none after the compaction":   {lifeTurn(lifeOpus, 171000) + lifeBoundary, ""},
		"one after it":                {lifeTurn(lifeOpus, 171000) + lifeBoundary + lifeTurn(lifeOpus, 100000), "yellow"},
		"a teammate's line":           {lifeTurn(lifeOpus, 100000) + side, "yellow"},
		"a turn that called advisor":  {advisor, "red"},
		"no turn":                     {`{"type":"user"}` + "\n", ""},
		"no tokens":                   {lifeTurn("<synthetic>", 0), ""},
		"usage that cannot be read":   {lifeTurn(lifeOpus, 171000) + `{"type":"assistant","message":{"usage":{"input_tokens":"x"}}}` + "\n", ""},
		"a damaged last line":         {lifeTurn(lifeOpus, 100000) + `{"type":"assis`, "yellow"},
		"a long line after the turn":  {lifeTurn(lifeOpus, 100000) + `{"type":"user","x":"` + strings.Repeat("y", 300*1024) + `"}` + "\n", "yellow"},
		"a turn past the third tail":  {lifeTurn(lifeOpus, 100000) + `{"type":"user","x":"` + strings.Repeat("y", 5<<20) + `"}` + "\n", ""},
		"odd bytes in another line":   {"\xff\x00\u00a0\n" + lifeTurn(lifeOpus, 100000), "yellow"},
		"a carriage return at an end": {strings.TrimSuffix(lifeTurn(lifeOpus, 100000), "\n") + "\r\n", "yellow"},
	} {
		w, _, p := lifeSensorWorld(t, c.transcript)
		a := lifeSensorCheck(w, p)
		state := lifeGet(t, w, record.StatefileSensorPath(w))
		if c.level == "" {
			if a.Context != "" || state != "" {
				t.Errorf("%s: %q, state %q", name, a.Context, state)
			}
		} else if a.Context == "" || !strings.HasPrefix(state, "last_level="+c.level+"\n") {
			t.Errorf("%s: %q, state %q", name, a.Context, state)
		}
	}
}

// Who is measured: the lead of a pipeline, and nobody else leaves a file.
func TestLifeSensorWhoIsMeasured(t *testing.T) {
	for name, change := range map[string]func(w base.World, p *Payload){
		"a teammate":          func(w base.World, p *Payload) { p.AgentID = "a-1" },
		"no transcript named": func(w base.World, p *Payload) { p.TranscriptPath = "" },
		"no transcript there": func(w base.World, p *Payload) { p.TranscriptPath += "x" },
		"a directory for one": func(w base.World, p *Payload) { p.TranscriptPath = w.Root },
		"a pipe for one": func(w base.World, p *Payload) {
			p.TranscriptPath = w.Root + "/pipe"
			if err := syscall.Mkfifo(p.TranscriptPath, 0o600); err != nil {
				t.Fatal(err)
			}
		},
		"no snapshot": func(w base.World, p *Payload) { w.FS.Remove(record.SnapshotPath(w)) },
		"a directory for a snapshot": func(w base.World, p *Payload) {
			w.FS.Remove(record.SnapshotPath(w))
			w.FS.Mkdir(record.SnapshotPath(w), 0o755)
		},
	} {
		w, _, p := lifeSensorWorld(t, lifeTurn(lifeOpus, 171000))
		change(w, &p)
		if a := lifeSensorCheck(w, p); a.Context != "" {
			t.Errorf("%s: told", name)
		}
		if lifeGet(t, w, record.StatefileSensorPath(w))+lifeGet(t, w, record.OutputPath(w, "arm-log.jsonl")) != "" {
			t.Errorf("%s: a file was written", name)
		}
	}
}

func TestLifeSensorInsideATurn(t *testing.T) {
	w, c, p := lifeSensorWorld(t, lifeTurn(lifeOpus, 5000))
	c.SetEnv("AI_DLC_SENSOR_THROTTLE_BYTES", "100000")
	c.SetEnv("AI_DLC_SENSOR_RELAX_TOKENS", "20000")
	p.Event = evBatch
	step := func(name string, tokens int, tell, read bool) {
		t.Helper()
		if err := w.FS.Append(p.TranscriptPath, []byte(lifeTurn(lifeOpus, tokens)), 0o644); err != nil {
			t.Fatal(err)
		}
		a := lifeSensorCheck(w, p)
		s, _, _ := record.StatefileSensorRead(w)
		if (a.Context != "") != tell || (s.LastMeasured.N == int64(tokens)) != read {
			t.Errorf("%s: told %v, last reading %d", name, a.Context != "", s.LastMeasured.N)
		}
		if tell && !strings.Contains(a.Context, "event="+evBatch) {
			t.Errorf("%s: %s", name, a.Context)
		}
	}
	step("the first is read", 60000, false, true)
	step("little growth, far from a band", 120000, false, false)
	p.Event = evStop
	step("the end of a turn is always read", 85000, false, true)
	p.Event = evBatch
	step("near the band every call reads", 100000, true, true)
	step("and it is told once", 100500, false, false)
}

func TestLifeSensorWindow(t *testing.T) {
	for name, c := range map[string]struct {
		env             map[string]string
		local, project  string
		session, runner string
		effective       int64
		declared        bool
	}{
		"assumed":                         {effective: 200000},
		"declared for the family":         {env: map[string]string{"AI_DLC_MODEL_OPUS_WINDOW": "500000"}, effective: 500000, declared: true},
		"declared in the project":         {project: `{"env":{"AI_DLC_MODEL_OPUS_WINDOW":"400k"}}`, effective: 400000, declared: true},
		"the local file before it":        {local: `{"env":{"AI_DLC_MODEL_OPUS_WINDOW":"300k"}}`, project: `{"env":{"AI_DLC_MODEL_OPUS_WINDOW":"400k"}}`, effective: 300000, declared: true},
		"a smaller compaction point":      {env: map[string]string{"AI_DLC_MODEL_OPUS_WINDOW": "500000"}, project: `{"autoCompactWindow":300000}`, effective: 300000, declared: true},
		"one below nothing is none":       {project: `{"autoCompactWindow":"-5k"}`, effective: 200000},
		"a larger one changes nothing":    {project: `{"autoCompactWindow":900000}`, effective: 200000},
		"the session's own file":          {runner: `{"session_id":"s-1","ts":%d,"target":262144,"window":262144}`, effective: 262144, declared: true},
		"another session's file":          {runner: `{"session_id":"s-2","ts":%d,"target":262144,"window":262144}`, effective: 200000},
		"a settings file that is no JSON": {project: "{", effective: 200000},
	} {
		w, ctl := basetest.World(t)
		for k, v := range c.env {
			ctl.SetEnv(k, v)
		}
		ctl.SetEnv("HOME", w.Root+"/home")
		if c.local != "" {
			lifePut(t, w, w.Root+"/.claude/settings.local.json", c.local)
		}
		if c.project != "" {
			lifePut(t, w, w.Root+"/.claude/settings.json", c.project)
		}
		if c.runner != "" {
			lifePut(t, w, w.Root+"/home/.ai-dlc/window.json", fmt.Sprintf(c.runner, w.Now().Unix()))
		}
		effective, _, declared, _ := lifeSensorWindow(w, "s-1", lifeOpus)
		if effective != c.effective || declared != c.declared {
			t.Errorf("%s: %d, declared %v", name, effective, declared)
		}
	}
	// The operator's own settings are the last place, in the directory the variable names when it is set.
	w, ctl := basetest.World(t)
	ctl.SetEnv("HOME", w.Root+"/home")
	lifePut(t, w, w.Root+"/home/.claude/settings.json", `{"autoCompactWindow":150000}`)
	lifePut(t, w, w.Root+"/other/settings.json", `{"autoCompactWindow":160000}`)
	if n, _, _, _ := lifeSensorWindow(w, "s-1", lifeOpus); n != 150000 {
		t.Errorf("the home directory's settings: %d", n)
	}
	ctl.SetEnv("CLAUDE_CONFIG_DIR", w.Root+"/other")
	if n, _, _, _ := lifeSensorWindow(w, "s-1", lifeOpus); n != 160000 {
		t.Errorf("the named directory's settings: %d", n)
	}
}

// With no band values nothing is told and no state is written; the model log is kept, and the reason is said.
func TestLifeSensorWithoutBands(t *testing.T) {
	w, c, p := lifeSensorWorld(t, lifeTurn(lifeOpus, 171000))
	lifeBandValues = func() (lifeBands, error) { return lifeBands{}, errors.New("no values") }
	if a := lifeSensorCheck(w, p); a.Context != "" || lifeGet(t, w, record.StatefileSensorPath(w)) != "" {
		t.Errorf("told %q", a.Context)
	}
	if lifeGet(t, w, record.OutputPath(w, "arm-log.jsonl")) == "" || !strings.Contains(c.Stderr(), "no values") {
		t.Errorf("model log or reason missing: %q", c.Stderr())
	}
	said := c.Stderr()
	p.Event = evBatch
	lifeSensorCheck(w, p)
	if c.Stderr() != said {
		t.Error("said again inside the turn")
	}
}

// A state that cannot be kept: told at the end of a turn, not on every call inside one.
func TestLifeSensorStateNotKept(t *testing.T) {
	w, c, p := lifeSensorWorld(t, lifeTurn(lifeOpus, 171000))
	if err := w.FS.Mkdir(record.StatefileSensorPath(w)+"/x", 0o755); err != nil {
		t.Fatal(err)
	}
	p.Event = evBatch
	if a := lifeSensorCheck(w, p); a.Context != "" {
		t.Error("told inside a turn")
	}
	p.Event = evStop
	if a := lifeSensorCheck(w, p); a.Context == "" || !strings.Contains(c.Stderr(), "the state was not written") {
		t.Errorf("not told at the end: %q", c.Stderr())
	}
}

// A model log that cannot be read gains no row.
func TestLifeArmLogUnreadable(t *testing.T) {
	w, c := basetest.World(t)
	if err := w.FS.Mkdir(record.OutputPath(w, "arm-log.jsonl"), 0o755); err != nil {
		t.Fatal(err)
	}
	lifeArmLog(w, "m")
	if !strings.Contains(c.Stderr(), "the model log was not read") {
		t.Errorf("standard error: %q", c.Stderr())
	}
}

// With a snapshot that cannot be read the sprint is not known, which is no change of it: no row is written, and
// the next readable one adds none either.
func TestLifeArmLogSnapshotUnreadable(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("this user reads every file")
	}
	w, c := basetest.World(t)
	path := record.SnapshotPath(w)
	lifePut(t, w, path, "# S\n\n## Pipeline Position\n- sprint_id: 7\n")
	lifeArmLog(w, "m")
	before := lifeGet(t, w, record.OutputPath(w, "arm-log.jsonl"))
	if !strings.Contains(before, `"sprint":7`) {
		t.Fatalf("the row to keep: %q", before)
	}
	if err := os.Chmod(path, 0); err != nil {
		t.Fatal(err)
	}
	lifeArmLog(w, "m")
	if got := lifeGet(t, w, record.OutputPath(w, "arm-log.jsonl")); got != before || !strings.Contains(c.Stderr(), "the snapshot was not read") {
		t.Errorf("log %q, standard error %q", got, c.Stderr())
	}
}

// The values in force with no setting, which no other test here uses: the ones the hook script ships.
func TestLifeBandValues(t *testing.T) {
	got, err := lifeBandValues()
	want := lifeBands{Reserve: 31000, YellowPct: 60, YellowMinLead: 89000, YellowMaxLead: 200000,
		RedPct: 75, RedMinLead: 49000, RedMaxLead: 88000, ImminentPct: 90, ImminentMinLead: 20000, ImminentMaxLead: 24000}
	if err != nil || got != want {
		t.Errorf("%+v, %v", got, err)
	}
}
