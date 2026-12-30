package steer

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

const blobOpen = `{"type":"api-request-blob","body":`

func skillsLine(names ...string) string {
	var parts []string
	for _, n := range names {
		parts = append(parts, `{"name":"`+n+`","path":"/w/skills/`+n+`"}`)
	}
	return `{"type":"attachment","attachment":{"type":"invoked_skills","skills":[` + strings.Join(parts, ",") + `]}}`
}

func TestSessionKind(t *testing.T) {
	typedP, typedU := typedCommand(1, SkillPipeline, ""), typedCommand(1, SkillUpdater, "sync")
	callP, callU := skillCall(2, "s1", SkillPipeline), skillCall(2, "s2", SkillUpdater)
	side := func(line string) string { return strings.Replace(line, `{"type":`, `{"isSidechain":true,"type":`, 1) }
	cut := func(line string) string { return line[:len(line)-3] }
	bad := func(b, line string) string { return `{"y":"` + b + `","x":[` + line + "]}" }
	prose := userText(3, "then run /"+SkillUpdater+" and the "+SkillPipeline+" skill")
	output := userBlocks(3, toolResult("x1", "<command-message>"+SkillPipeline+"</command-message>\n<command-name>/"+SkillPipeline+"</command-name>"))
	for name, c := range map[string]struct {
		lines []any
		want  SessionFacts
	}{
		"no lines":                                       {nil, SessionFacts{}},
		"the pipeline skill typed":                       {[]any{typedP}, SessionFacts{Marker: MarkerPipeline}},
		"the updater skill typed":                        {[]any{typedU}, SessionFacts{Marker: MarkerUpdater}},
		"the pipeline skill called":                      {[]any{callP}, SessionFacts{Marker: MarkerPipeline}},
		"the updater skill called":                       {[]any{callU}, SessionFacts{Marker: MarkerUpdater}},
		"a skill named in prose":                         {[]any{prose}, SessionFacts{}},
		"a command in tool output":                       {[]any{output}, SessionFacts{}},
		"another skill typed":                            {[]any{typedCommand(1, SkillUpdater+"r", ""), typedCommand(1, "x"+SkillPipeline, ""), typedCommand(1, SkillPipeline+"-retro", "")}, SessionFacts{}},
		"another skill called":                           {[]any{skillCall(2, "s1", SkillPipeline+"-retro"), skillCall(2, "s2", "my-"+SkillPipeline)}, SessionFacts{}},
		"a marker only in a copied message":              {[]any{blobOpen + typedU + "}", prose}, SessionFacts{}},
		"a marker in a subagent's line":                  {[]any{side(callU)}, SessionFacts{Marker: MarkerUpdater}},
		"a marker on a line cut off":                     {[]any{prose, cut(typedU)}, SessionFacts{Marker: MarkerUpdater}},
		"a pipeline marker on a line cut off":            {[]any{cut(callP)}, SessionFacts{Marker: MarkerPipeline}},
		"a marker on a line ending in a carriage return": {[]any{typedP + "\r"}, SessionFacts{Marker: MarkerPipeline}},
		"updater, then pipeline":                         {[]any{typedU, prose, callP}, SessionFacts{Marker: MarkerPipeline}},
		"pipeline, then updater":                         {[]any{typedP, prose, callU}, SessionFacts{Marker: MarkerUpdater}},
		"updater, then a copy of the pipeline's":         {[]any{typedU, blobOpen + typedP + "}"}, SessionFacts{Marker: MarkerUpdater}},
		"two markers on one line":                        {[]any{`{"x":[` + callP + "," + callU + "]}"}, SessionFacts{Marker: MarkerUpdater}},
		"the pipeline skill attached":                    {[]any{skillsLine("other", SkillPipeline)}, SessionFacts{AttachPipeline: true}},
		"the updater skill attached":                     {[]any{skillsLine(SkillUpdater)}, SessionFacts{AttachUpdater: true}},
		"both attached":                                  {[]any{skillsLine(SkillUpdater, SkillPipeline)}, SessionFacts{AttachPipeline: true, AttachUpdater: true}},
		"both attached on two lines, and a marker":       {[]any{skillsLine(SkillPipeline), typedU, skillsLine(SkillUpdater)}, SessionFacts{Marker: MarkerUpdater, AttachPipeline: true, AttachUpdater: true}},
		"another skill attached":                         {[]any{skillsLine(SkillPipeline+"-retro", "x"+SkillUpdater)}, SessionFacts{}},
		"an attachment only in a copied message":         {[]any{blobOpen + skillsLine(SkillPipeline, SkillUpdater) + "}"}, SessionFacts{}},
		"the updater attached is no marker":              {[]any{skillsLine(SkillUpdater), typedP}, SessionFacts{Marker: MarkerPipeline, AttachUpdater: true}},
		// Bytes that are not UTF-8. Under a UTF-8 locale the hooks' grep may miss a marker on such a line, behind the
		// byte or just before it: an updater's marker there counts for nothing, the pipeline's counts.
		"an updater's marker behind a bad byte":               {[]any{typedP, bad("\xff", callU)}, SessionFacts{Marker: MarkerPipeline}},
		"an updater's marker typed behind a bad byte":         {[]any{typedP, "\xff" + typedU}, SessionFacts{Marker: MarkerPipeline}},
		"an updater's marker before a bad byte":               {[]any{typedP, callU + "\xff"}, SessionFacts{Marker: MarkerPipeline}},
		"a bad byte on the line before":                       {[]any{typedP, bad("\xff", "1"), callU}, SessionFacts{Marker: MarkerUpdater}},
		"only an updater's marker, behind a bad byte":         {[]any{bad("\xff", callU)}, SessionFacts{}},
		"a pipeline marker behind a bad byte":                 {[]any{typedU, bad("\xff", callP)}, SessionFacts{Marker: MarkerPipeline}},
		"both on a line, the bad byte between":                {[]any{`{"x":[` + callP + ",\"\xff\"," + callU + "]}"}, SessionFacts{Marker: MarkerPipeline}},
		"both on a line, the bad byte first":                  {[]any{bad("\xff", callP+","+callU)}, SessionFacts{Marker: MarkerPipeline}},
		"two updater's markers, the bad byte between":         {[]any{typedP, callU + "\xff" + callU}, SessionFacts{Marker: MarkerPipeline}},
		"a character cut off before the marker":               {[]any{typedP, "\xc3" + callU}, SessionFacts{Marker: MarkerPipeline}},
		"a surrogate before the marker":                       {[]any{typedP, bad("\xed\xa0\x80", callU)}, SessionFacts{Marker: MarkerPipeline}},
		"an overlong character before the marker":             {[]any{typedP, bad("\xc0\xaf", callU)}, SessionFacts{Marker: MarkerPipeline}},
		"a character past the last one before the marker":     {[]any{typedP, bad("\xf4\x90\x80\x80", callU)}, SessionFacts{Marker: MarkerPipeline}},
		"long characters, U+FFFD and a NUL before the marker": {[]any{typedP, bad("\u00e9\U0001f600\ufffd\uffff\x00", callU)}, SessionFacts{Marker: MarkerUpdater}},
		"a copied message with a bad byte":                    {[]any{typedU, blobOpen + "\"\xff\"," + callP + "}"}, SessionFacts{Marker: MarkerUpdater}},
		"the updater attached behind a bad byte":              {[]any{bad("\xff", skillsLine(SkillUpdater, SkillPipeline))}, SessionFacts{AttachPipeline: true, AttachUpdater: true}},
		// The hooks read the updater's attachment with awk, which stops at a NUL.
		"the updater attached behind a NUL":  {[]any{skillsLine(SkillPipeline), bad("\x00", skillsLine(SkillUpdater))}, SessionFacts{AttachPipeline: true}},
		"the updater attached before a NUL":  {[]any{skillsLine(SkillPipeline), skillsLine(SkillUpdater) + "\x00"}, SessionFacts{AttachPipeline: true, AttachUpdater: true}},
		"the pipeline attached behind a NUL": {[]any{bad("\x00", skillsLine(SkillPipeline))}, SessionFacts{AttachPipeline: true}},
	} {
		data := jsonl(t, c.lines...)
		if got := SessionKindOf(data); got != c.want {
			t.Errorf("%s: %+v, want %+v", name, got, c.want)
		}
		w, _ := world(t)
		file := filepath.Join(t.TempDir(), "s.jsonl")
		put(t, file, data)
		if got, err := SessionKind(w, file); err != nil || got != c.want {
			t.Errorf("%s, from the file: %+v %v", name, got, err)
		}
	}
	// A transcript that cannot be read is an error, never "none".
	w, _ := world(t)
	dir := t.TempDir()
	if err := os.Symlink(filepath.Join(dir, "gone"), filepath.Join(dir, "link.jsonl")); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{filepath.Join(dir, "none.jsonl"), filepath.Join(dir, "link.jsonl"), dir} {
		if got, err := SessionKind(w, p); err == nil {
			t.Errorf("%s: no error, %+v", p, got)
		}
	}
	if MarkerNone.String() != "none" || MarkerPipeline.String() != "pipeline" || MarkerUpdater.String() != "updater" {
		t.Error("the markers' names")
	}
	// The steering audit asks for the marker of a line, and its reader goes past a bad byte in every locale.
	if got := SessionLineMarker([]byte("\xff" + callU)); got != MarkerUpdater {
		t.Errorf("a line with a bad byte, for the audit: %v", got)
	}
	// The marker is read off the bytes as written: the same record written out again, keys in another
	// order, carries none.
	if got := SessionKindOf(jsonl(t, userText(1, "<command-message>"+SkillUpdater+"</command-message>\n<command-name>/"+SkillUpdater+"</command-name>"))); got.Marker != MarkerNone {
		t.Errorf("a record written out again: %+v", got)
	}
}

func TestSessionKindOverride(t *testing.T) {
	for _, before := range []Marker{MarkerNone, MarkerPipeline, MarkerUpdater} {
		for _, c := range []struct {
			tool, skill string
			want        Marker
		}{
			{"Skill", SkillUpdater, MarkerUpdater},
			{"Skill", SkillPipeline, MarkerPipeline},
			{"Skill", SkillPipeline + "-retro", before},
			{"Skill", "", before},
			{"Agent", SkillUpdater, before},
			{"Bash", "", before},
		} {
			if got := SessionKindOverride(c.tool, c.skill, before); got != c.want {
				t.Errorf("%s %q in a %v session: %v", c.tool, c.skill, before, got)
			}
		}
	}
}

func TestPauseWriteAllowed(t *testing.T) {
	for path, want := range map[string]bool{
		statePath(updateSpace, "report.md"):                             true,
		"/w/" + statePath(updateSpace, "deep", "report.md"):             true,
		statePath("planning-artifacts", "s3-resolution-p2.md"):          true,
		"/w/" + statePath("planning-artifacts", "s3-resolution-p12.md"): true,
		statePath(snapshotName):                                         true,
		"/w/" + statePath(snapshotHistory):                              true,
		statePath("planning-artifacts", "story-3.md"):                   false,
		statePath("planning-artifacts", "s3-resolution.md"):             false,
		statePath(snapshotName) + ".bak":                                false,
		"x" + statePath(snapshotName):                                   false,
		statePath(updateSpace):                                          false,
		"/w/notes/" + updateSpace + "/report.md":                        false,
		"/w/" + statePath("sprint-status.yaml"):                         false,
	} {
		if PauseWriteAllowed(path) != want {
			t.Errorf("PauseWriteAllowed(%q) = %v", path, !want)
		}
	}
	if len(PauseWriteAllow) != 4 {
		t.Errorf("%d allow patterns", len(PauseWriteAllow))
	}
}

func input(t *testing.T, o obj) map[string]json.RawMessage {
	t.Helper()
	data, err := json.Marshal(o)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]json.RawMessage
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestExploreAllowed(t *testing.T) {
	ok := obj{"subagent_type": "Explore", "prompt": "find every reader of the snapshot", "description": "readers"}
	for name, c := range map[string]struct {
		tool string
		in   obj
		want bool
	}{
		"the built-in Explore":              {"Agent", ok, true},
		"through the Task tool":             {"Task", ok, true},
		"another tool":                      {"Skill", ok, false},
		"another subagent type":             {"Agent", ok.with("subagent_type", "explore"), false},
		"no subagent type":                  {"Agent", obj{"prompt": "find"}, false},
		"a subagent type that is no string": {"Agent", ok.with("subagent_type", 1), false},
		"a name":                            {"Agent", ok.with("name", "dev"), false},
		"an empty name":                     {"Agent", ok.with("name", ""), false},
		"a team name":                       {"Agent", ok.with("team_name", "sprint"), false},
		"a role file in the prompt":         {"Agent", ok.with("prompt", "read core/team-roles/dev-lead.md and act"), false},
		"a role line in the prompt":         {"Agent", ok.with("prompt", "contract\nrole: dev\nscope: x"), false},
		"a role line in a code fence":       {"Agent", ok.with("prompt", "example\n```\nrole: dev\n```\nfind"), true},
		"the word role in a sentence":       {"Agent", ok.with("prompt", "what is the role: of this file"), true},
		"a role file of another shape":      {"Agent", ok.with("prompt", "see team-roles/README.txt"), true},
		"no prompt":                         {"Agent", obj{"subagent_type": "Explore"}, true},
	} {
		if got := ExploreAllowed(c.tool, input(t, c.in)); got != c.want {
			t.Errorf("%s: %v", name, got)
		}
	}
	if ExploreAllowed("Agent", nil) {
		t.Error("an input that is no object")
	}
}

func TestClearsPauseAlone(t *testing.T) {
	old := "bash " + oldScriptsDir + oldClearScript + " " + oldClearWord
	entry := oldScriptsDir + entryTail + " " + VerbSessionClearPause
	for cmd, want := range map[string]bool{
		old:                         true,
		"  " + old + " 2>&1":        true,
		"cd /w/tree && " + old:      true,
		`cd "/w/my tree" && ` + old: true,
		old + " && echo cleared":    true,
		"bash /w/" + oldScriptsDir + oldClearScript + " " + oldClearWord: true,
		entry:                   true,
		"bash " + entry:         true,
		"/w/" + entry + " 2>&1": true,
		"cd /w && /w/" + entry + " && echo cleared":          true,
		old + "; echo cleared":                               false,
		old + " | tail -1":                                   false,
		old + " || true":                                     false,
		old + " && echo a; echo b":                           false,
		"true; " + old:                                       false,
		"echo x && " + old:                                   false,
		old + "\necho cleared":                               false,
		"bash " + oldScriptsDir + oldClearScript + " status": false,
		"bash " + oldScriptsDir + "x-" + oldClearScript + " " + oldClearWord: false,
		entry + "d": false,
		oldScriptsDir + entryTail + " session pause":             false,
		oldScriptsDir + entryTail + "x " + VerbSessionClearPause: false,
		"echo " + entry: false,
	} {
		if ClearsPauseAlone(cmd) != want {
			t.Errorf("ClearsPauseAlone(%q) = %v", cmd, !want)
		}
	}
}

func TestOperatorPredicates(t *testing.T) {
	o := realOrigin(t)
	parse := func(lines ...any) []record.TranscriptLine {
		got, _ := record.TranscriptParse(jsonl(t, lines...), record.TranscriptOptions{})
		return got
	}
	l := parse(userText(1, "  take B  "), question(2, "q1"), answered(3, "q1", `"Which one?"="the second"`), typedCommand(4, "status", "now please"),
		attachment(5, obj{"type": "queued_command", "prompt": "hold on", "origin": obj{"kind": "human"}}), userText(6, o.Prefixes[0]+"x"))
	asked := map[string]bool{"q1": true}
	typed := []string{"take B", "", "", "", "", ""}
	citable := []string{"take B", "", "the second", "now please", "hold on", ""}
	for i := range l {
		if got := OperatorTyped(o, l[i], time.UTC); got != typed[i] {
			t.Errorf("OperatorTyped, line %d: %q", i+1, got)
		}
		if got := OperatorCitable(o, l[i], asked, time.UTC); got != citable[i] {
			t.Errorf("OperatorCitable, line %d: %q", i+1, got)
		}
	}
	if got := OperatorCitable(o, l[2], nil, time.UTC); got != "" {
		t.Errorf("an answer to a question nobody asked: %q", got)
	}
	// A subagent's line carries no operator words, whatever its shape.
	for i, x := range parse(userText(1, "take B").with("isSidechain", true), answered(3, "q1", `"Which one?"="the second"`).with("isSidechain", true),
		attachment(5, obj{"type": "queued_command", "prompt": "hold on", "origin": obj{"kind": "human"}}).with("isSidechain", true)) {
		if got := OperatorTyped(o, x, time.UTC) + OperatorCitable(o, x, asked, time.UTC); got != "" {
			t.Errorf("a subagent's line %d read as the operator's: %q", i+1, got)
		}
	}
	if OperatorPrompt(o, "<system-reminder>a</system-reminder>  hello ") != "hello" || OperatorPrompt(o, " \n") != "" {
		t.Error("OperatorPrompt trims and cuts reminder blocks")
	}
	for _, c := range []struct {
		text     string
		fromArgs bool
		want     bool
	}{
		{"take b", false, true},
		{"resume", true, false},
		{"handoff", true, false},
		{"resume", false, true},
		{"resume now", true, true},
		{"/ai-dlc resume", false, false},
		{"/ai-dlc handoff", false, false},
		{"/ai-dlc", false, false},
		{"/ai-dlc resume", true, true},
		{"/ai-dlc resume and take b", false, true},
		{"dp-7-2: take b", false, true},
		{"dp-7-9: take b", false, false},
		{"dp-7-9 or dp-7-2", false, true},
		{"dp-7-21: take b", false, false},
		{"see x.dp-7-9 for more", false, true},
	} {
		if got := OperatorAnswers(c.text, c.fromArgs, dp); got != c.want {
			t.Errorf("OperatorAnswers(%q, %v) = %v", c.text, c.fromArgs, got)
		}
	}
	// A declaration that names no teammate tag is refused, never read as "no teammate traffic".
	if _, err := OriginOf(record.StatefileOrigin{Prefixes: []string{"<x-y"}}); err == nil {
		t.Error("a declaration with no teammate tag was taken")
	}
	if !strings.HasPrefix(o.TeammateTag, "<") || len(o.Prefixes) < 5 {
		t.Errorf("the real declaration: %+v", o)
	}
}

func TestParseTime(t *testing.T) {
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	ms := func(s string) int64 {
		at, err := time.Parse(time.RFC3339Nano, s)
		if err != nil {
			t.Fatal(err)
		}
		return at.UnixMilli()
	}
	for _, c := range []struct {
		in   string
		zone *time.Location
		want string
	}{
		{"2030-01-02", ny, "2030-01-02T00:00:00Z"},
		{"2030-01-02T01:30", nil, "2030-01-02T01:30:00Z"},
		{"2030-01-02T01:30Z", ny, "2030-01-02T01:30:00Z"},
		{"2030-01-02T01:30:45", nil, "2030-01-02T01:30:45Z"},
		{"2030-01-02T01:30:45", ny, "2030-01-02T06:30:45Z"},
		{"2030-07-02T01:30:45", ny, "2030-07-02T05:30:45Z"},
		{"2030-01-02T01:30:45.250Z", nil, "2030-01-02T01:30:45.25Z"},
		{"2030-01-02T01:30:45+02:00", ny, "2030-01-01T23:30:45Z"},
		{"2030-01-02T01:30:45-0500", nil, "2030-01-02T06:30:45Z"},
		{"2030-01-02 01:30Z", ny, "2030-01-02T01:30:00Z"},
		{"2030-01-02 01:30:45.5-05:00", nil, "2030-01-02T06:30:45.5Z"},
	} {
		got, ok := ParseTime(c.in, c.zone)
		if !ok || got != ms(c.want) {
			t.Errorf("ParseTime(%q) = %d %v, want %s", c.in, got, ok, c.want)
		}
	}
	for _, bad := range []string{"", "soon", "2030-01-02 01:30", "2030-01-02 01:30:45", "2030-01-02  01:30Z", "2030-01-02 01:30 UTC", "2030-01", "2030-01-02T24:00Z", "2030-1-2", "2030-01-02T1:30", "2030-02-30", "2030-13-01", "2030-01-02T24:30", "2030-01-02T01:60",
		"2030-01-02T01:30:45+2", "2030-01-02T01:30:45 Z", " 2030-01-02", "2030-01-02T", "1893456000", "2030-01-02T01:30:45z"} {
		if got, ok := ParseTime(bad, nil); ok {
			t.Errorf("ParseTime(%q) read as %d", bad, got)
		}
	}
	if formatTime(ms("2030-01-02T01:30:45Z")) != "2030-01-02T01:30:45Z" || formatTime(ms("2030-01-02T01:30:45.25Z")) != "2030-01-02T01:30:45.250Z" {
		t.Error("formatTime")
	}
	w, c := world(t)
	if LocalZone(w) != time.UTC {
		t.Error("TZ=UTC")
	}
	c.SetEnv("TZ", "America/New_York")
	if LocalZone(w).String() != "America/New_York" {
		t.Error("TZ names a zone")
	}
	c.SetEnv("TZ", "Nowhere/At_All")
	if LocalZone(w) != time.UTC {
		t.Error("an unknown TZ is not UTC")
	}
	c.SetEnv("TZ", "")
	if LocalZone(w) != time.Local {
		t.Error("no TZ is not the machine's zone")
	}
}

// Every row of this unit that names a command names a verb this package registers, and every verb this
// package registers is named by a row.
func TestReplacedRowsOfL4(t *testing.T) {
	old := "core/scripts/" + oldSteeringName
	mine := map[string]bool{}
	for _, n := range base.Names() {
		if strings.HasPrefix(n, "steering ") {
			mine[n] = true
		}
	}
	if len(mine) != 3 || !mine[VerbAudit] || !mine[VerbCite] || !mine[VerbTimed] {
		t.Fatalf("this package registers %v, want the three on the card", mine)
	}
	named := map[string]bool{}
	forms := map[string]string{}
	for _, r := range base.Replaced(old) {
		if (r.Verb == "") == (r.Note == "") {
			t.Errorf("row %q: exactly one of a verb and a note", r.Form)
		}
		forms[r.Form] = r.Verb
		if r.Verb == "" {
			continue
		}
		verb, ok := strings.CutPrefix(r.Verb, "ai-dlc ")
		if !ok || !mine[verb] {
			t.Errorf("row %q names %q, which is no verb this package registers", r.Form, r.Verb)
		}
		named[verb] = true
	}
	want := map[string]string{"": "ai-dlc " + VerbAudit, "--count": "ai-dlc " + VerbAudit, "--cite": "ai-dlc " + VerbCite,
		"--timed-proceed": "ai-dlc " + VerbTimed, "--cite-batch": ""}
	if len(forms) != len(want) {
		t.Errorf("%d rows, want %d: %v", len(forms), len(want), forms)
	}
	for f, v := range want {
		if got, ok := forms[f]; !ok || got != v {
			t.Errorf("form %q: %q %v, want %q", f, got, ok, v)
		}
	}
	if len(named) != len(mine) {
		t.Errorf("verbs a row names: %v of %v", named, mine)
	}
	for _, v := range base.Verbs() {
		if mine[v.Name] && (v.Usage == "" || v.Run == nil) {
			t.Errorf("%s has no usage or no function", v.Name)
		}
	}
}

// One value, one place: what another unit takes from this package is the value this package's own checks
// use, because the source holds it once.
func TestConstantsHeldOnce(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	var src strings.Builder
	n := 0
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		src.Write(data)
		n++
	}
	if n < 12 {
		t.Fatalf("%d source files read", n)
	}
	for lit, want := range map[string]int{
		"7200":                     1,
		"CiteFloor = 12":           1,
		"= 120":                    1,
		`"AI_DLC_STEERING_BUDGET"`: 1,
		`"AI_DLC_STEERING_GRACE"`:  1,
		`"AI_DLC_MAX_WAIT_BEATS"`:  1,
		"did not land within":      1,
		"AI/DLC Rule 29":           1,
		"DECISION PENDING":         2, // this decision's heading and any decision's
		`"(Recommended)"`:          1,
		"<command-message>":        1,
		"invoked_skills":           2, // the two attachment facts
		"team-roles/":              0, // the rule for the role a prompt names is package record's
		"git[ \\t]+push":           1,
		"previous conversation":    1,
		`"pipeline-paused"`:        1,
		"toLower":                  0,
		"regexp.MustCompile(`(?i)": 0,
		`"CLAUDE_CODE_SESSION_ID"`: 1,
	} {
		if got := strings.Count(src.String(), lit); got != want {
			t.Errorf("%q stands %d time(s) in the package's source, want %d", lit, got, want)
		}
	}
	// The patterns other units take compile, and are the ones the checks were built from.
	for name, p := range map[string]string{"HookHoldPattern": HookHoldPattern, "SessionMarkerPattern": SessionMarkerPattern} {
		if _, err := regexp.Compile(p); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	if hookHoldRe.String() != HookHoldPattern || sessionMarkerRe.String() != SessionMarkerPattern {
		t.Error("a check was built from a pattern other than the exported one")
	}
	if !DecisionOptionRe.MatchString(optA) || DecisionOptionRe.MatchString("A: ship it") || !DecisionAnyHeadingRe.MatchString(posted(dp, "01:30")) ||
		DecisionHeadingRe.FindStringSubmatch(posted(dp, "01:30"))[1] != dp {
		t.Error("the decision block's exported patterns")
	}
}

// A message a person queued is handed on as written; the same line of any other origin is none.
func TestQueuedByPerson(t *testing.T) {
	const words = " <system-reminder>x</system-reminder>\nhold on "
	human := obj{"kind": "human"}
	for name, c := range map[string]struct {
		attached obj
		want     string
	}{
		"a person's":          {obj{"type": "queued_command", "prompt": words, "origin": human}, words},
		"a task's":            {obj{"type": "queued_command", "prompt": words, "origin": obj{"kind": "task-notification"}}, ""},
		"of no origin":        {obj{"type": "queued_command", "prompt": words}, ""},
		"another kind":        {obj{"type": "task_status", "prompt": words, "origin": human}, ""},
		"no text":             {obj{"type": "queued_command", "prompt": []any{words}, "origin": human}, ""},
		"another letter case": {obj{"type": "queued_command", "prompt": words, "origin": obj{"kind": "Human"}}, ""},
	} {
		raw, err := json.Marshal(obj{"attachment": c.attached})
		if err != nil {
			t.Fatal(err)
		}
		l := record.TranscriptLine{Type: "attachment"}
		if err := json.Unmarshal(raw, &l.Fields); err != nil {
			t.Fatal(err)
		}
		if got := QueuedByPerson(l); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
		if l.Type = "user"; QueuedByPerson(l) != "" {
			t.Errorf("%s: a line that is no attachment holds a queued message", name)
		}
	}
}
