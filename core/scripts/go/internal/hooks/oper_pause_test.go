package hooks

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
	"ai-dlc/internal/steer"
)

const (
	operPauseLead    = `{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Skill","input":{"skill":"ai-dlc"}}]}}` + "\n"
	operPauseUpdater = `{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Skill","input":{"skill":"ai-dlc-update"}}]}}` + "\n"
	operPausePlain   = `{"type":"user","message":{"role":"user","content":"hello"}}` + "\n"
	operPauseListed  = `{"type":"attachment","attachment":{"type":"invoked_skills","skills":[{"name":"ai-dlc","path":"x"}]}}` + "\n"
	operPauseNote    = "<system-" + "reminder>note</system-" + "reminder>"
	operPauseNote3   = "<system-" + "reminder>\none\ntwo\n</system-" + "reminder>"
)

// operPauseRig is a project with a live pipeline and its lead's transcript.
type operPauseRig struct {
	t          *testing.T
	w          base.World
	c          *basetest.Control
	transcript string
	prefix     string // one of the declared harness prefixes
	tag        string // the teammate tag
}

func newOperPauseRig(t *testing.T) *operPauseRig {
	t.Helper()
	w, c := basetest.World(t)
	operPauseSchemas(t, w, operPauseOrigin, operPauseRouting)
	operPausePut(t, record.SnapshotPath(w), "# Snapshot\n")
	r := &operPauseRig{t: t, w: w, c: c, transcript: filepath.Join(t.TempDir(), "s.jsonl")}
	operPausePut(t, r.transcript, operPauseLead)
	o, err := steer.OriginRead(w)
	if err != nil {
		t.Fatal(err)
	}
	r.prefix, r.tag = o.Prefixes[0], o.TeammateTag
	return r
}

func (r *operPauseRig) say(prompt string) Answer {
	r.t.Helper()
	raw, err := json.Marshal(map[string]string{"prompt": prompt})
	if err != nil {
		r.t.Fatal(err)
	}
	return r.sayRaw(prompt, string(raw))
}

func (r *operPauseRig) sayRaw(prompt, raw string) Answer {
	r.t.Helper()
	a := OperPause(r.w, Payload{Event: evPrompt, SessionID: "s-1", TranscriptPath: r.transcript, Prompt: prompt, Raw: json.RawMessage(raw)})
	operPauseQuiet(r.t, a)
	return a
}

func (r *operPauseRig) entries() []record.DecHistEntry {
	r.t.Helper()
	return record.DecHistParse([]byte(operPauseGet(r.t, record.HistoryRequestsPath(r.w))), nil, false).Entries
}

func (r *operPauseRig) schema(name string) string {
	return filepath.Join(r.w.Root, "core", "schemas", name+".json")
}

// What is recorded of a message, and under which command.
func TestOperPauseRecord(t *testing.T) {
	long := "/" + strings.Repeat("c", 69)
	for name, c := range map[string]struct{ prompt, command, body string }{
		"typed":                          {"do it", "(typed)", "do it"},
		"altered in nothing":             {"  a\t\u00a0é\r\n\n## x\n```\nb  \n\n", "(typed)", "  a\t\u00a0é\r\n\n## x\n```\nb  "},
		"a NUL is dropped":               {"a\x00b", "(typed)", "ab"},
		"a wide space alone":             {"\u00a0", "(typed)", "\u00a0"},
		"a command and its body":         {"/cmd body here", "/cmd", "body here"},
		"a command, body on line two":    {"/cmd\nbody\n/x y", "/cmd", "\nbody\n/x y"},
		"a command alone":                {"/cmd", "", ""},
		"a command and spaces":           {"/cmd \t ", "", ""},
		"a command, a wide space":        {"/cmd\u00a0body", "/cmd", "body"},
		"a command, only a wide space":   {"/cmd \u00a0", "/cmd", "\u00a0"},
		"a command of 70 characters":     {long + " body", long[:64], "body"},
		"a command of 70 wide letters":   {"/" + strings.Repeat("é", 69) + " body", "/" + strings.Repeat("é", 63), "body"},
		"a NUL in the command":           {"/c\x00md body", "/cmd", "body"},
		"a slash later":                  {" /cmd body", "(typed)", " /cmd body"},
		"a reminder on one line":         {"a " + operPauseNote + "b" + operPauseNote + " c", "(typed)", "a b c"},
		"a reminder on several lines":    {"a\n" + operPauseNote3 + "\nb", "(typed)", "a\n\nb"},
		"a reminder joined to a command": {"/cmd" + operPauseNote3 + " body", "/cmd", "body"},
		"a mention above a block":        {"why does " + operPauseOpen + " show?\nStop story 4.\n" + operPauseNote, "(typed)", "why does " + operPauseOpen + " show?\nStop story 4."},
		"a mention at the start":         {operPauseOpen + " shows up in my log. Stop story 4.\n" + operPauseNote3, "(typed)", operPauseOpen + " shows up in my log. Stop story 4."},
		"a closing tag between blocks":   {operPauseNote + "a" + operPauseClose + "b" + operPauseNote, "(typed)", "a" + operPauseClose + "b"},
		"an opening tag alone":           {"a <system-" + "reminder> b", "(typed)", "a <system-" + "reminder> b"},
		"a closing tag alone":            {"a </system-" + "reminder> b", "(typed)", "a </system-" + "reminder> b"},
		"the opening of a compaction":    {steer.CompactResumeOpening + ", said", "(typed)", steer.CompactResumeOpening + ", said"},
	} {
		t.Run(name, func(t *testing.T) {
			r := newOperPauseRig(t)
			a := r.say(c.prompt)
			got := r.entries()
			if c.command == "" {
				if len(got) != 0 {
					t.Errorf("recorded %+v", got)
				}
			} else if len(got) != 1 {
				t.Fatalf("%d entries", len(got))
			} else if e := got[0]; e.Malformed || e.Body != c.body || e.Heading != operAnswersAt+" -- "+c.command || !slices.Equal(e.Before, []string{"- Session: s-1"}) || len(e.After) != 0 {
				t.Errorf("reads %+v, want %q %q", e, c.command, c.body)
			} else if n := len(base.FieldsAwk("## " + e.Heading)); n != 4 {
				t.Errorf("a heading of %d fields: %q", n, e.Heading)
			}
			if !operPauseUp(t, r.w) || a.Context == "" || a.Message != "" {
				t.Errorf("no pause: %+v", a)
			}
		})
	}
}

// An update command with no body is recorded beside the updater's own records, and nothing else is.
func TestOperPauseBare(t *testing.T) {
	r := newOperPauseRig(t)
	common, err := record.GitCommonDir(r.w, r.w.Root)
	if err != nil {
		t.Fatal(err)
	}
	at := record.UpdateBarePath(common)
	for _, prompt := range []string{"/ai-dlc-update main", "/ai-dlc-update \u00a0", "/ai-dlc", "/ai-dlc-updates", " /ai-dlc-update", r.prefix + "/ai-dlc-update"} {
		r.say(prompt)
		if _, err := os.Lstat(at); !os.IsNotExist(err) {
			t.Fatalf("%q is recorded as bare: %v", prompt, err)
		}
	}
	had := len(r.entries())
	r.say("/ai-dlc-update")
	r.say("/ai-dlc-update \t\n" + operPauseNote)
	if got, line := operPauseGet(t, at), operAnswersAt+"\ts-1\n"; got != line+line || len(r.entries()) != had {
		t.Errorf("recorded %q, %d entries, had %d", got, len(r.entries()), had)
	}
	// With no pipeline live nothing pauses, and the command is recorded all the same.
	if err := os.Remove(record.SnapshotPath(r.w)); err != nil {
		t.Fatal(err)
	}
	a := r.say("/ai-dlc-update")
	if got, line := operPauseGet(t, at), operAnswersAt+"\ts-1\n"; got != line+line+line || a.Context != "" || a.Message != "" {
		t.Errorf("no pipeline live: recorded %q, %+v", got, a)
	}
	if err := os.RemoveAll(filepath.Dir(at)); err != nil {
		t.Fatal(err)
	}
	operPausePut(t, filepath.Dir(at), "")
	if a := r.say("/ai-dlc-update"); !strings.Contains(a.Message, "this update command could not be recorded") {
		t.Errorf("not told: %+v", a)
	}
}

// A prompt the harness raised is not recorded and does not pause; one that only mentions a harness word is
// the operator's.
func TestOperPauseHarness(t *testing.T) {
	r0 := newOperPauseRig(t)
	const empty, harness = "empty after stripping", "matched a prefix"
	for name, c := range map[string]struct{ prompt, reason string }{
		"empty":                       {"", empty},
		"white space":                 {" \t\r\n\n", empty},
		"one reminder":                {operPauseNote, empty},
		"a reminder on several lines": {operPauseNote3 + "\n" + operPauseNote, empty},
		"a prefix":                    {r0.prefix + ">x", harness},
		"spaces and a prefix":         {" \t" + r0.prefix + ">x", harness},
		"a reminder and a prefix":     {operPauseNote + r0.prefix, harness},
		"a prefix later":              {"see " + r0.prefix, ""},
		"a prefix on line two":        {"\n" + r0.prefix, ""},
		"a wide space and a prefix":   {"\u00a0" + r0.prefix, ""},
		"the teammate tag later":      {"what is " + r0.tag + ">?", ""},
		"a reminder and prose":        {operPauseNote3 + "go", ""},
		"a prefix in other letters":   {strings.ToUpper(r0.prefix), ""},
	} {
		t.Run(name, func(t *testing.T) {
			r := newOperPauseRig(t)
			a := r.say(c.prompt)
			rows := operPauseRows(t, r.w)
			if skipped := c.reason != ""; operPauseUp(t, r.w) == skipped || (len(r.entries()) == 0) != skipped || (a.Context == "") != skipped {
				t.Errorf("paused %v, %d entries, %+v", operPauseUp(t, r.w), len(r.entries()), a)
			}
			if c.reason != "" && (!strings.HasPrefix(rows, "## "+operAnswersAt+" -- PAUSE_SKIPPED\n- Session: s-1\n- Reason: ") || !strings.Contains(rows, c.reason) || strings.Contains(rows, "UNRESOLVED")) {
				t.Errorf("rows %q", rows)
			}
		})
	}
}

// A prompt that is not a string is recorded as its JSON and pauses; null and false are no prompt.
func TestOperPauseNotText(t *testing.T) {
	for raw, body := range map[string]string{`["a", 1]`: `["a",1]`, `7`: `7`, `null`: "", `false`: "", `""`: "", `true`: "true"} {
		r := newOperPauseRig(t)
		r.sayRaw("", `{"prompt": `+raw+`}`)
		got := r.entries()
		if (len(got) == 1) != (body != "") || (len(got) == 1 && got[0].Body != body) || operPauseUp(t, r.w) != (body != "") {
			t.Errorf("%s: %+v", raw, got)
		}
	}
}

// Without a live pipeline the message is recorded and nothing else happens.
func TestOperPauseNoSnapshot(t *testing.T) {
	r := newOperPauseRig(t)
	if err := os.Remove(record.SnapshotPath(r.w)); err != nil {
		t.Fatal(err)
	}
	for i, prompt := range []string{"go", "", "/ai-dlc do x"} {
		a := r.say(prompt)
		if operPauseUp(t, r.w) || a.Context != "" || a.Message != "" || operPauseGet(t, record.HandoffLogPath(r.w)) != "" {
			t.Errorf("%d: %+v", i, a)
		}
	}
	if got := r.entries(); len(got) != 2 || got[1].Body != "do x" || !strings.HasSuffix(got[1].Heading, " -- /ai-dlc") {
		t.Errorf("%+v", got)
	}
	// A directory in the snapshot's place is no pipeline.
	if err := os.Mkdir(record.SnapshotPath(r.w), 0o755); err != nil {
		t.Fatal(err)
	}
	if a := r.say("go"); operPauseUp(t, r.w) || a.Message != "" {
		t.Errorf("%+v", a)
	}
	// A snapshot that cannot be looked at is taken as there.
	r = newOperPauseRig(t)
	if err := os.Remove(record.SnapshotPath(r.w)); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Base(record.SnapshotPath(r.w)), record.SnapshotPath(r.w)); err != nil {
		t.Fatal(err)
	}
	if a := r.say("go"); !operPauseUp(t, r.w) || !strings.Contains(a.Message, "not known whether a pipeline is live") {
		t.Errorf("%+v", a)
	}
}

// Which session a message was typed in: a lead's pauses, and so does every one that cannot be told.
func TestOperPauseSession(t *testing.T) {
	other := " (its transcript's last ai-dlc marker: "
	for name, c := range map[string]struct{ transcript, prompt, reason string }{
		"lead":                        {operPauseLead, "go", ""},
		"lead, then updater":          {operPauseLead + operPauseUpdater, "go", other + "ai-dlc-update)"},
		"lead, updater on a bad line": {operPauseLead + "\xff" + operPauseUpdater, "go", ""},
		"updater, then lead":          {operPauseUpdater + operPauseLead, "go", ""},
		"plain":                       {operPausePlain, "go", other + "none)"},
		"an empty transcript":         {"", "go", other + "none)"},
		"the skill list only":         {operPausePlain + operPauseListed, "go", ""},
		"plain, not valid UTF-8":      {"\xff\x00" + operPausePlain, "go", other + "none)"},
		"lead after damaged bytes":    {"\xff\x00\n" + operPauseLead, "go", ""},
		"plain, the pipeline command": {operPausePlain, "/ai-dlc go", ""},
		"plain, the command alone":    {operPausePlain, "/ai-dlc", ""},
		"plain, a wide space":         {operPausePlain, "/ai-dlc\u00a0go", ""},
		"plain, a line end":           {operPausePlain, "/ai-dlc\ngo", ""},
		"plain, a longer command":     {operPausePlain, "/ai-dlcs go", other + "none)"},
		"lead, the updater command":   {operPauseLead, "/ai-dlc-update go", other + "ai-dlc-update)"},
		"lead, updater, wide space":   {operPauseLead, "/ai-dlc-update\u00a0go", ""},
		"lead, updater, longer":       {operPauseLead, "/ai-dlc-updates go", ""},
	} {
		t.Run(name, func(t *testing.T) {
			r := newOperPauseRig(t)
			operPausePut(t, r.transcript, c.transcript)
			a := r.say(c.prompt)
			rows := operPauseRows(t, r.w)
			if operPauseUp(t, r.w) != (c.reason == "") || (a.Context != "") != (c.reason == "") {
				t.Errorf("paused %v: %+v", operPauseUp(t, r.w), a)
			}
			if c.reason != "" && (!strings.Contains(rows, " -- PAUSE_SKIPPED\n") || !strings.Contains(rows, c.reason) || !strings.Contains(rows, "\n- Preview: "+c.prompt+"\n\n")) {
				t.Errorf("rows %q", rows)
			}
			if c.prompt == "go" && len(r.entries()) != 1 {
				t.Error("not recorded")
			}
		})
	}
	for name, c := range map[string]struct {
		path func(r *operPauseRig) string
		skip bool
	}{
		"not there yet":            {func(r *operPauseRig) string { return r.transcript + "x" }, true},
		"its directory not there":  {func(r *operPauseRig) string { return filepath.Join(r.transcript+"d", "s.jsonl") }, false},
		"a file for its directory": {func(r *operPauseRig) string { return r.transcript + "/s.jsonl" }, false},
		"none named":               {func(r *operPauseRig) string { return "" }, false},
		"a directory":              {func(r *operPauseRig) string { return filepath.Dir(r.transcript) }, false},
		"a link to itself": {func(r *operPauseRig) string {
			p := r.transcript + "l"
			if err := os.Symlink(filepath.Base(p), p); err != nil {
				r.t.Fatal(err)
			}
			return p
		}, false},
		"unreadable": {func(r *operPauseRig) string {
			operPausePut(r.t, r.transcript, operPausePlain)
			if err := os.Chmod(r.transcript, 0); err != nil {
				r.t.Fatal(err)
			}
			return r.transcript
		}, false},
	} {
		t.Run(name, func(t *testing.T) {
			r := newOperPauseRig(t)
			r.transcript = c.path(r)
			r.say("go")
			if operPauseUp(t, r.w) == c.skip || len(r.entries()) != 1 {
				t.Errorf("paused %v, %d entries", operPauseUp(t, r.w), len(r.entries()))
			}
			if rows := operPauseRows(t, r.w); c.skip && !strings.Contains(rows, "a new session whose transcript is not written yet") {
				t.Errorf("rows %q", rows)
			}
		})
	}
}

// The pause itself: the flag, the row, the text for the lead, and what a flag already up holds.
func TestOperPauseRaised(t *testing.T) {
	r := newOperPauseRig(t)
	operPausePut(t, record.HandoffPauseFlagPath(r.w), "STALLED: x\n")
	a := r.say("one\r\ntwo " + strings.Repeat("a", 110) + "é tail")
	routing, err := record.HandoffRoutingRead(r.w)
	if err != nil {
		t.Fatal(err)
	}
	marker, body, _ := strings.Cut(a.Context, "\n")
	if body != routing.PromptPreamble+routing.BranchText || !strings.Contains(marker, "ai-dlc-pause") || !strings.Contains(marker, evPrompt) || a.Message != "" {
		t.Errorf("%+v", a)
	}
	if got := operPauseGet(t, record.HandoffPauseFlagPath(r.w)); got != "STALLED: x\n" {
		t.Errorf("the flag holds %q", got)
	}
	want := "## " + operAnswersAt + " -- USER_PAUSE\n- Session: s-1\n- Channel: UserPromptSubmit (typed message)\n- Prompt (first 120 chars): one  two " + strings.Repeat("a", 110) + "\n\n"
	if got := operPauseRows(t, r.w); got != want {
		t.Errorf("rows %q\nwant %q", got, want)
	}
}

// A lost declaration never drops a steer: it pauses, records and says so in the row.
func TestOperPauseDeclarations(t *testing.T) {
	for _, damage := range []string{"absent", "{}", "not JSON"} {
		for _, name := range []string{operPauseOrigin, operPauseRouting} {
			r := newOperPauseRig(t)
			if damage == "absent" {
				if err := os.Remove(r.schema(name)); err != nil {
					t.Fatal(err)
				}
			} else {
				operPausePut(t, r.schema(name), damage)
			}
			a := r.say(r.prefix + ">x")
			if name == operPauseRouting {
				a = r.say("go")
			}
			rows := operPauseRows(t, r.w)
			if !operPauseUp(t, r.w) || len(r.entries()) != 1 || (a.Context != "") != (name == operPauseOrigin) ||
				strings.Contains(rows, "- HARNESS_ORIGIN_UNRESOLVED: ") != (name == operPauseOrigin) || strings.Contains(rows, "- PAUSE_ROUTING_UNRESOLVED: ") != (name == operPauseRouting) {
				t.Errorf("%s %s: %+v, rows %q", name, damage, a, rows)
			}
		}
	}
	r := newOperPauseRig(t)
	if err := os.Remove(r.schema(operPauseOrigin)); err != nil {
		t.Fatal(err)
	}
	r.say("")
	if rows := operPauseRows(t, r.w); !strings.Contains(rows, "PAUSE_SKIPPED") || !strings.Contains(rows, "- HARNESS_ORIGIN_UNRESOLVED: ") {
		t.Errorf("rows %q", rows)
	}
}

// A place that cannot be written is told; the prompt goes on, and the rest is still done.
func TestOperPauseUnwritable(t *testing.T) {
	r := newOperPauseRig(t)
	for _, p := range []string{record.HistoryRequestsPath(r.w), record.HandoffPauseFlagPath(r.w)} {
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	a := r.say("go")
	if a.Context == "" || !strings.Contains(a.Message, "could not be recorded") || !strings.Contains(a.Message, "flag could not be raised") || !strings.Contains(operPauseRows(t, r.w), "USER_PAUSE") {
		t.Errorf("%+v", a)
	}
	r = newOperPauseRig(t)
	if err := os.MkdirAll(record.HandoffLogPath(r.w), 0o755); err != nil {
		t.Fatal(err)
	}
	if a := r.say("go"); !operPauseUp(t, r.w) || a.Context == "" || !strings.Contains(a.Message, "the flow log could not be written") {
		t.Errorf("%+v", a)
	}
	if a := r.say(""); !strings.Contains(a.Message, "the flow log could not be written") {
		t.Errorf("%+v", a)
	}
}

// operPausePending is one escalation entry; more is added to its lines.
func operPausePending(id string, more ...string) string {
	return "## [STANDARD] x\n\n**Status:** DECIDED_AUTONOMOUSLY \r\n**Decision/Question:** source: recommendation, y\n**Veto window:** open \u2014 " + id + "\t\n" + strings.Join(append(more, ""), "\n")
}

// Which decisions a reply is recorded as an answer to.
func TestOperPauseTags(t *testing.T) {
	one, two := operPausePending("DP-1-1"), operPausePending("DP-1-12")
	done := operPausePending("DP-2-3", "**Proceeded:** x")
	reversed := operPausePending("DP-3-4", "**Reversed:** x")
	quoted := record.DecHistFormat(record.DecHistEntry{Heading: "2029-01-01T00:00:00Z -- (typed)", Before: []string{"- Session: s"}, Body: "about DP-1-12"})
	shared := func(ids ...string) (lines []string) {
		for _, id := range ids {
			lines = append(lines, "- Pending decision, one of several open, none named: "+id)
		}
		return lines
	}
	both := shared("DP-1-1", "DP-1-12")
	scope := operPausePending("DP-5-1", "- A: Confirm scope S5 cite-1 (Recommended)", "- B: correct it")
	open := shared("DP-1-1", "DP-5-1")
	confirmed := []string{record.DecScopeTag + "DP-5-1", record.DecSharedTag + "DP-1-1"}
	tag := newOperPauseRig(t).tag
	for name, c := range map[string]struct {
		pending, prompt string
		want            []string // the ids answered, or whole lines
	}{
		"one open, not named":                         {one, "yes", []string{"DP-1-1"}},
		"two open, not named":                         {one + two, "yes", both},
		"three open, a command's words":               {one + two + operPausePending("DP-4-1"), "/ai-dlc go on", shared("DP-1-1", "DP-1-12", "DP-4-1")},
		"two open and one proceeded":                  {one + done + two, "yes", both},
		"two open, text the steering check drops":     {one + two, "why does it show " + tag + " x>?", nil},
		"one open, text the steering check drops":     {one, "why does it show " + tag + " x>?", []string{"DP-1-1"}},
		"two open, the prompt after a compaction":     {one + two, steer.CompactResumeOpening + " yes", nil},
		"two open, another id named":                  {one + two, "dp-9-9 is right", nil},
		"a scope confirmed beside another":            {one + scope, "Confirm scope S5", confirmed},
		"a scope, with the badge":                     {one + scope, "Confirm scope S5 (Recommended) ", confirmed},
		"a scope, no label on its option":             {one + operPausePending("DP-5-1", "- Confirm scope S5 cite-1 (Recommended)"), "Confirm scope S5", confirmed},
		"a scope, its option in a part":               {one + operPausePending("DP-5-1") + "### Options\n- A: Confirm scope S5 cite-1 (Recommended)\n", "Confirm scope S5", confirmed},
		"a scope, its option names another":           {one + operPausePending("DP-5-1", "- A: Confirm scope S5 after DP-1-1 (Recommended)"), "Confirm scope S5", confirmed},
		"a scope, that option typed":                  {one + operPausePending("DP-5-1", "- A: Confirm scope S5 after DP-1-1 (Recommended)"), "Confirm scope S5 after DP-1-1", []string{"DP-1-1"}},
		"a scope, that option names a closed one":     {one + operPausePending("DP-5-1", "- A: Confirm scope S5 after DP-4-4 (Recommended)"), "Confirm scope S5 after DP-4-4", nil},
		"a scope, more words":                         {one + scope, "Confirm scope S5 without BL-5", open},
		"a scope, a second line":                      {one + scope, "Confirm scope S5\nbut wait", open},
		"a scope, another sprint":                     {one + scope, "Confirm scope S50", open},
		"a scope, the number of another begins so":    {one + operPausePending("DP-5-1", "- A: Confirm scope S50 (Recommended)"), "Confirm scope S5", open},
		"a scope, after a command":                    {one + scope, "/ai-dlc Confirm scope S5", open},
		"a scope not recommended":                     {one + operPausePending("DP-5-1", "- A: Confirm scope S5 cite-1", "- B: wait (Recommended)"), "Confirm scope S5", open},
		"a scope beside a second option of it":        {one + operPausePending("DP-5-1", "- A: Confirm scope S5 cite-1 (Recommended)", "- B: Confirm scope S5 without BL-5"), "Confirm scope S5", open},
		"a scope, a closed one under its heading":     {one + scope + "### Old\n**Veto window:** closed \u2014 DP-8-8\n", "Confirm scope S5", open},
		"a scope, an open one under its heading":      {one + scope + strings.Replace(two, "## [", "### [", 1), "Confirm scope S5", shared("DP-1-1", "DP-5-1", "DP-1-12")},
		"a scope under two headings":                  {one + scope + scope, "Confirm scope S5", open},
		"a scope, its id closed under another":        {one + scope + "## Old\n**Veto window:** closed \u2014 DP-5-1\n", "Confirm scope S5", open},
		"two scope decisions":                         {scope + operPausePending("DP-5-2", "- A: Confirm scope S5 cite-2 (Recommended)"), "Confirm scope S5", shared("DP-5-1", "DP-5-2")},
		"a scope, another open one speaks of a scope": {operPausePending("DP-1-1", "Widen the Scope?") + scope, "Confirm scope S5", open},
		"a scope, a closed one speaks of a scope":     {one + operPausePending("DP-3-3", "Widen the scope?", "**Proceeded:** x") + scope, "Confirm scope S5", confirmed},
		"a scope alone":                               {scope, "Confirm scope S5", []string{"DP-5-1"}},
		"one open, a closed one named":                {one + strings.Replace(two, "open \u2014", "closed \u2014", 1), "yes, DP-1-12", []string{record.DecAstrayTag + "DP-1-1"}},
		"one open, resume and another named":          {one, "/ai-dlc resume dp-9-9", []string{record.DecAstrayTag + "DP-1-1"}},
		"the same id twice beside another":            {one + one + two, "yes", shared("DP-1-1", "DP-1-12")},
		"two open, resume":                            {one + two, "/ai-dlc resume", nil},
		"one named":                                   {one + two, "ok DP-1-1.", []string{"DP-1-1"}},
		"named in small letters":                      {one + two, "ok dp-1-12", []string{"DP-1-12"}},
		"both named":                                  {one + two, "DP-1-12 and\nDP-1-1", []string{"DP-1-1", "DP-1-12"}},
		"inside a longer id":                          {one + done, "about DP-1-123 and XDP-2-3", []string{record.DecAstrayTag + "DP-1-1"}},
		"inside a longer id, two open":                {one + two, "about DP-1-123", nil},
		"a letter of another alphabet":                {one + two, "éDP-1-1é", []string{"DP-1-1"}},
		"proceeded, not named":                        {done, "yes", nil},
		"proceeded, named":                            {done + one + two, "no: DP-2-3", []string{"DP-2-3"}},
		"reversed beside one open":                    {reversed + one, "yes", []string{"DP-1-1"}},
		"reversed, named":                             {reversed + one, "DP-3-4", []string{"DP-3-4"}},
		"a closed window, then an open":               {strings.Replace(one, "**Veto window:** open \u2014 DP-1-1", "**Veto window:** closed \u2014 DP-8-8\n"+"**Veto window:** open \u2014 DP-1-1", 1), "yes", []string{"DP-1-1"}},
		"the same, the closed one named":              {strings.Replace(one, "**Veto window:** open \u2014 DP-1-1", "**Veto window:** closed \u2014 DP-8-8\n"+"**Veto window:** open \u2014 DP-1-1", 1) + two, "DP-8-8", nil},
		"the same, the open one named":                {strings.Replace(one, "**Veto window:** open \u2014 DP-1-1", "**Veto window:** closed \u2014 DP-8-8\n"+"**Veto window:** open \u2014 DP-1-1", 1) + two, "DP-1-1", []string{"DP-1-1"}},
		"two open windows, the last is it":            {strings.Replace(one, "**Veto window:** open \u2014 DP-1-1", "**Veto window:** open \u2014 DP-8-8\n"+"**Veto window:** open \u2014 DP-1-1", 1), "yes", []string{"DP-1-1"}},
		"parts under one heading":                     {strings.Replace(one, "**Veto window:** open \u2014 DP-1-1", "### Window\n"+"**Veto window:** open \u2014 DP-1-1", 1) + two, "DP-1-1", []string{"DP-1-1"}},
		"parts, two decisions, the first":             {"## Pending\n" + strings.ReplaceAll(one+two, "## [", "### ["), "DP-1-1", []string{"DP-1-1"}},
		"parts, a window with no decision":            {"## Pending\n### Old\n**Veto window:** open \u2014 DP-8-8\n" + strings.ReplaceAll(one, "## [", "### [") + two, "DP-8-8", nil},
		"parts, none named":                           {strings.Replace(one, "**Decision", "### Question\n**Decision", 1), "yes", []string{"DP-1-1"}},
		"parts beside an open one":                    {strings.Replace(one, "**Decision", "### Question\n**Decision", 1) + two, "yes", both},
		"parts, proceeded in a later one":             {strings.Replace(one, "**Decision", "### Question\n**Decision", 1) + "### Later\n**Proceeded:** x\n" + two, "yes", []string{"DP-1-12"}},
		"parts, reversed":                             {strings.Replace(one, "**Decision", "### Question\n**Decision", 1) + "**Reversed:** x\n" + two, "yes", []string{"DP-1-12"}},
		"parts, its act checked in one":               {strings.Replace(one, "**Decision", "### Question\n**Decision", 1) + "### Later\n**Act check:** x\n" + two, "yes", []string{"DP-1-12"}},
		"parts, not taken in one":                     {strings.Replace(one, "**Decision", "### Question\n**Decision", 1) + "### Later\n**Not taken:**\n" + two, "yes", []string{"DP-1-12"}},
		"parts, two decisions, none named":            {"## Pending\n" + strings.ReplaceAll(one+two, "## [", "### ["), "yes", both},
		"parts, a second one proceeded":               {one + strings.Replace(done, "## [", "### [", 1), "yes", []string{"DP-1-1"}},
		"whole, act checked beside a closed window":   {one + "### Later\n**Veto window:** closed \u2014 DP-1-1\n**Act check:** x\n" + two, "yes", []string{"DP-1-12"}},
		"whole, act checked in a part with no window": {one + "### Later\n**Act check:** x\n" + two, "yes", []string{"DP-1-12"}},
		"whole, not taken beside a closed window":     {one + "### Later\n**Veto window:** closed \u2014 DP-1-1\n**Not taken:**\n" + two, "yes", []string{"DP-1-12"}},
		"whole, not taken in a part with no window":   {one + "### Later\n**Not taken:**\n" + two, "yes", []string{"DP-1-12"}},
		"whole, proceeded beside a closed window":     {one + "### Later\n**Veto window:** closed \u2014 DP-1-1\n**Proceeded:** x\n" + two, "yes", []string{"DP-1-12"}},
		"whole, proceeded in a part with no window":   {one + "### Later\n**Proceeded:** x\n" + two, "yes", []string{"DP-1-12"}},
		"whole, reversed beside a closed window":      {one + "### Later\n**Veto window:** closed \u2014 DP-1-1\n**Reversed:** x\n" + two, "yes", []string{"DP-1-12"}},
		"whole, reversed past a NUL":                  {one + "### Later\n\x00**Reversed:** x\n" + two, "yes", []string{"DP-1-12"}},
		"whole, a NUL before another line":            {one + "### Later\n\x00**Note:** x\n" + two, "yes", both},
		"whole, reversed in a part with no window":    {one + "### Later\n**Reversed:** x\n" + two, "yes", []string{"DP-1-12"}},
		"whole, another id closed in a part":          {one + "### Old\n**Veto window:** closed \u2014 DP-8-8\n**Reversed:** x\n", "yes", []string{"DP-1-1"}},
		"split, another id reversed in a part":        {strings.Replace(one, "**Decision", "### Old\n**Veto window:** closed \u2014 DP-8-8\n**Reversed:** x\n### Question\n**Decision", 1), "yes", []string{"DP-1-1"}},
		"split, another id proceeded in a part":       {strings.Replace(one, "**Decision", "### Old\n**Veto window:** closed \u2014 DP-8-8\n**Proceeded:** x\n### Question\n**Decision", 1), "yes", nil},
		"its window twice under one heading":          {one + "### Window\n**Veto window:** open \u2014 DP-1-1\n", "yes", []string{"DP-1-1"}},
		"closed by its part's last window":            {one + "### Later\n**Veto window:** closed \u2014 DP-8-8\n**Veto window:** open \u2014 DP-1-1\n**Proceeded:** x\n" + two, "yes", []string{"DP-1-12"}},
		"its window twice, another id proceeded":      {one + "### Old\n**Veto window:** closed \u2014 DP-8-8\n**Proceeded:** x\n### Window\n**Veto window:** open \u2014 DP-1-1\n", "yes", []string{"DP-1-1"}},
		"the same id under two headings":              {one + one, "yes", nil},
		"split, another id not taken in a part":       {strings.Replace(one, "**Decision", "### Old\n**Veto window:** closed \u2014 DP-8-8\n**Not taken:** x\n### Question\n**Decision", 1), "yes", []string{"DP-1-1"}},
		"split, another id act checked in a part":     {strings.Replace(one, "**Decision", "### Old\n**Veto window:** closed \u2014 DP-8-8\n**Act check:** x\n### Question\n**Decision", 1), "yes", []string{"DP-1-1"}},
		"whole, proceeded beside two closed windows":  {one + "### Later\n**Veto window:** closed \u2014 DP-8-8\n**Veto window:** closed \u2014 DP-1-1\n**Proceeded:** x\n" + two, "yes", []string{"DP-1-12"}},
		"split, its first window is no decision":      {"## Pending\n### Question\n**Status:** DECIDED_AUTONOMOUSLY\n**Decision/Question:** source: recommendation, y\n### Window\n**Veto window:** open \u2014 DP-1-1\n" + strings.Replace(two, "## [", "### [", 1), "DP-1-1", []string{record.DecAstrayTag + "DP-1-12"}},
		"whole, another id closed names it in a line": {one + "### Old\n**Veto window:** closed \u2014 DP-8-8\n**Reversed:** x, for DP-1-1\n", "yes", []string{"DP-1-1"}},
		"parts, the question apart":                   {strings.Replace(one, "**Decision", "### Question\n**Decision", 1), "DP-1-1", []string{"DP-1-1"}},
		"no window line":                              {strings.Replace(one, "open \u2014", "closed \u2014", 1), "DP-1-1", nil},
		"another status":                              {strings.Replace(one, "DECIDED_AUTONOMOUSLY", "RESOLVED", 1), "DP-1-1", nil},
		"another source":                              {strings.Replace(one, "source: recommendation", "source: operator", 1), "DP-1-1", nil},
		"the same id twice":                           {one + one, "DP-1-1", []string{"DP-1-1"}},
		"resume":                                      {one, "/ai-dlc resume", nil},
		"handoff":                                     {one, "/ai-dlc Hand\u00a0OFF ", nil},
		"resume, typed":                               {one, "resume", []string{"DP-1-1"}},
		"resume and more":                             {one, "/ai-dlc resume now", []string{"DP-1-1"}},
		"a quoted entry, own lines name":              {one + two, quoted + "DP-1-1 yes", []string{"DP-1-1"}},
		"a quoted entry, own lines do not":            {one + two, quoted + "yes", []string{"DP-1-12"}},
		"a quoted entry, one open":                    {one, quoted + "yes", []string{record.DecAstrayTag + "DP-1-1"}},
		"a quoted entry, the one open named":          {one, quoted + "DP-1-1: yes", []string{"DP-1-1"}},
		"the same split, the other named":             {"## Pending\n### Question\n**Status:** DECIDED_AUTONOMOUSLY\n**Decision/Question:** source: recommendation, y\n### Window\n**Veto window:** open \u2014 DP-1-1\n" + strings.Replace(two, "## [", "### [", 1), "DP-1-12", []string{"DP-1-12"}},
		"no file":                                     {"", "DP-1-1", nil},
	} {
		t.Run(name, func(t *testing.T) {
			r := newOperPauseRig(t)
			operPausePut(t, record.HistoryRequestsPath(r.w), record.HistoryRequestsHeader+quoted)
			if c.pending != "" {
				operPausePut(t, record.DecPendingPaths(r.w)[0], c.pending)
			}
			a := r.say(c.prompt)
			got := r.entries()
			var want []string
			for _, id := range c.want {
				if !strings.HasPrefix(id, "- ") {
					id = "- Pending decision: " + id
				}
				want = append(want, id)
			}
			if len(got) != 2 || got[1].Malformed || !slices.Equal(got[1].After, want) || a.Message != "" {
				t.Errorf("%+v %+v, want %q", got, a, want)
			}
		})
	}
}

// Parts are put together under one heading of one file only.
func TestOperPauseTimedFiles(t *testing.T) {
	one := record.DecEntriesParse("a.md", []byte(operPausePending("DP-1-1")))
	two := record.DecEntriesParse("b.md", []byte("### Window\n**Veto window:** open \u2014 DP-2-2\n"))
	if got := operPauseTimed(append(one, two...)); !slices.Equal(got, []operPauseDecision{{"DP-1-1", true}}) {
		t.Errorf("%+v", got)
	}
}

// A file the tag is read from that cannot be read is told, and the message is still recorded.
func TestOperPauseTagsUnread(t *testing.T) {
	quoted := record.DecHistFormat(record.DecHistEntry{Heading: "2029-01-01T00:00:00Z -- (typed)", Before: []string{"- Session: s"}, Body: "about DP-1-1"})
	r := newOperPauseRig(t)
	pending := record.DecPendingPaths(r.w)[0]
	operPausePut(t, pending, operPausePending("DP-1-1"))
	if err := os.Chmod(pending, 0); err != nil {
		t.Fatal(err)
	}
	a := r.say("DP-1-1")
	if got := r.entries(); len(got) != 1 || len(got[0].After) != 0 || !strings.Contains(a.Message, "without the decision it may answer") || a.Context == "" {
		t.Errorf("%+v %+v", got, a)
	}
	r = newOperPauseRig(t)
	operPausePut(t, record.DecPendingPaths(r.w)[0], operPausePending("DP-1-1")+operPausePending("DP-1-2"))
	if err := os.MkdirAll(record.HistoryAnswersPath(r.w), 0o755); err != nil {
		t.Fatal(err)
	}
	a = r.say(quoted + "yes")
	if got := r.entries(); len(got) == 0 || !slices.Contains(got[0].After, "- Pending decision: DP-1-1") || !strings.Contains(a.Message, "read as the operator's own words") {
		t.Errorf("%+v %+v", got, a)
	}
}

// 120 bytes, and never a part of a character.
func TestOperPauseFirst(t *testing.T) {
	a := strings.Repeat("a", 119)
	for in, want := range map[string]string{
		a + "b": a + "b", a + "bc": a + "b", a + "é": a, a + "\nb": a + " ", "a\tb\x00c": "a\tb c", "": "",
	} {
		if got := operPauseFirst(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}
