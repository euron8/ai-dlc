package checks

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
	"ai-dlc/internal/seal"
)

const (
	adjudT0      = "20300102T010000Z" // the earlier pass
	adjudT1      = "20300102T030000Z" // the pass judged
	adjudPrior   = "planning-" + adjudT0
	adjudNow     = "planning-" + adjudT1
	adjudSeries4 = "planning-s4-" + adjudT0
	adjudQuote   = "please go on with this gate"
	adjudMapTxt  = `catalog: core
carry_exclude: ["notes/run-{sprint}.md"]
checks:
  - id: "1"
    title: one
    gate_types: [planning]
    adjudication: script
  - id: "3"
    title: three
    gate_types: [planning, story]
    adjudication: llm
  - id: "5"
    title: five
    gate_types: [planning, story]
    adjudication: llm
    carry_by_gate: [planning]
  - id: "6"
    title: six
    gate_types: [planning]
    adjudication: llm
    carry_by_gate: [planning]
  - id: "7"
    title: seven
    gate_types: [planning, story]
    adjudication: lead
    adjudication_by_gate: {planning: llm}
  - id: "9"
    title: nine
    gate_types: [implementation]
    adjudication: llm
  - id: "11"
    title: eleven
    gate_types: [retro]
    adjudication: lead
`
)

var adjudIDs = []string{"3", "5", "6", "7"} // the escalated set at planning

type adjudTree struct {
	t *testing.T
	w base.World
	c *basetest.Control
}

const adjudMapAt = "core/skills/ai-dlc/enforcement-map.yaml"

func newAdjudTree(t *testing.T, opts ...basetest.Option) adjudTree {
	t.Helper()
	w, c := basetest.World(t, opts...)
	a := adjudTree{t, w, c}
	for _, name := range []string{"gate-adjudication-verdict.json", "harness-origin.json"} {
		text, err := os.ReadFile("../../../../schemas/" + name)
		if err != nil {
			t.Fatal(err)
		}
		a.put("core/schemas/"+name, string(text))
	}
	a.put(adjudMapAt, adjudMapTxt)
	a.put("core/skills/ai-dlc/"+manifestRootsName, `{"planning": ["notes/plan-{sprint}/**", "notes/*.md"]}`)
	a.put("notes/plan-4/a.md", "plan\n")
	a.put("notes/run-4.md", "state\n")
	if err := os.MkdirAll(record.OutputDir(w)+"/planning-artifacts", 0o755); err != nil {
		t.Fatal(err)
	}
	return a
}

func (a adjudTree) put(rel, text string) {
	a.t.Helper()
	if strings.HasPrefix(rel, "core/") {
		if at, ok := base.InLayout(a.w.Layout, rel); ok {
			rel = at
		}
	}
	stubPut(a.t, a.w, rel, text)
}

func (a adjudTree) putAbs(path, text string) {
	a.t.Helper()
	a.put(strings.TrimPrefix(path, a.w.Root+"/"), text)
}

func (a adjudTree) drop(path string) {
	a.t.Helper()
	if err := os.Remove(path); err != nil {
		a.t.Fatal(err)
	}
}

func (a adjudTree) run(form string, args ...string) base.Result {
	a.t.Helper()
	return base.Call(a.w, AdjudVerb+" "+form, args...)
}

// want checks a result's exit and that its text, findings included, holds a word.
func (a adjudTree) want(r base.Result, exit int, says string) {
	a.t.Helper()
	text := string(r.Printed) + string(r.PrintedErr)
	for _, f := range r.Findings {
		text += f.Rule + " " + f.Text + "\n"
	}
	if r.Exit != exit || !strings.Contains(text, says) {
		a.t.Errorf("exit %d with %q, want %d with %q", r.Exit, text, exit, says)
	}
}

func (a adjudTree) spawn(ts, role, use string) {
	a.t.Helper()
	if err := record.SpawnAppend(a.w, record.SpawnRow{TS: ts, Role: role, ToolUseID: use}); err != nil {
		a.t.Fatal(err)
	}
}

func adjudRowText(id, verdict, waiver string) string {
	if waiver != "" {
		waiver = `,"waiver_id":"` + waiver + `"`
	}
	return `{"check_id":"` + id + `","verdict":"` + verdict + `","evidence":"seen ` + id + `"` + waiver + `}`
}

// adjudVerdictText is a verdict of a planning pass whose checks pass but for those named.
func adjudVerdictText(nonce, series string, other map[string]string) string {
	var rows []string
	for _, id := range adjudIDs {
		row := adjudRowText(id, "PASS", "")
		if o, ok := other[id]; ok {
			row = o
		}
		rows = append(rows, row)
	}
	return `{"schema_id":"GATE_ADJUDICATION_VERDICT v1","gate_type":"planning","gate_series_id":"` + series + `","gate_nonce":"` + nonce +
		`","generated_at":"2030-01-02T03:03:00Z","adjudicator_agent_id":"gate-adjudicator","catalog":"core","verdicts":[` + strings.Join(rows, ",") + `]}`
}

func adjudFailed(ids ...string) map[string]string {
	out := map[string]string{}
	for _, id := range ids {
		out[id] = adjudRowText(id, "FAIL", "")
	}
	return out
}

func (a adjudTree) verdict(nonce, text string) string {
	a.t.Helper()
	path := record.AdjudVerdictPath(a.w, nonce)
	a.putAbs(path, text)
	return path
}

func TestAdjudForms(t *testing.T) {
	a := newAdjudTree(t)
	forms := []string{"verdict", "expected", "subjects", "carry-plan", "read-roots", "merge", "check-part", "coverage", "series"}
	if len(adjudForms) != len(forms) {
		t.Errorf("%d forms", len(adjudForms))
	}
	for _, f := range forms {
		a.want(a.run(f), 2, "")
		if r := a.run(f); strings.Contains(string(r.PrintedErr), "not built") {
			t.Errorf("%s is no verb", f)
		}
	}
	if r := Adjud(a.w, []string{"expected", "planning"}); r.Exit != 0 || a.c.Stdout() != "3\n5\n6\n7\n" {
		t.Errorf("the dispatcher: %+v %q", r, a.c.Stdout())
	}
	for _, args := range [][]string{nil, {"none"}} {
		if r := Adjud(a.w, args); r.Exit != 2 {
			t.Errorf("%v: %+v", args, r)
		}
	}
	if r := base.Call(a.w, AdjudVerb); !strings.Contains(string(r.PrintedErr), "not built") {
		t.Errorf("the prefix is a verb: %+v", r)
	}
}

func TestAdjudExpected(t *testing.T) {
	a := newAdjudTree(t)
	for gate, want := range map[string]string{"planning": "3\n5\n6\n7\n", "story": "3\n5\n", "implementation": "9\n", "retro": "", "other": ""} {
		if r := a.run("expected", gate); r.Exit != 0 || string(r.Printed) != want {
			t.Errorf("%s: %+v", gate, r)
		}
	}
	for n := 1; n <= 4; n++ { // the shards are the list, cut
		all := ""
		for i := 1; i <= n; i++ {
			r := a.run("expected", "planning", "--shard", fmt.Sprintf("%d/%d", i, n))
			if r.Exit != 0 || len(r.Printed) == 0 {
				t.Errorf("shard %d of %d: %+v", i, n, r)
			}
			all += string(r.Printed)
		}
		if all != "3\n5\n6\n7\n" {
			t.Errorf("%d shards together: %q", n, all)
		}
	}
	for _, spec := range []string{"1/5", "3/2", "0/2", "1/0", "01/2", "1", "1/2/3", "1/99999999999999999999", "٢/٣"} {
		a.want(a.run("expected", "planning", "--shard", spec), 2, "shard")
	}
	a.want(a.run("expected", "retro", "--shard", "1/1"), 2, "0 checks")
	for _, args := range [][]string{{"planning", "--nonce", adjudNow}, {"planning", "--shard"}, {"planning", "--sard", "1/2"}, {"planning", "x"},
		{"planning", "--shard", "1/2", "--shard", "1/2"}, {""}, {"--shard", "1/2"}} {
		a.want(a.run("expected", args...), 2, "usage")
	}
	a.want(a.run("expected", "planning", "--shard", "1/2", "--nonce", "story-"+adjudT1), 2, "not a nonce")
	for _, e := range [][2]string{{"adjudication: script", "adjudication: scirpt"}, {"{planning: llm}", "{planing: llm}"}, {"{planning: llm}", "{planning: lm}"},
		{"    adjudication: script\n", ""}} {
		a.put(adjudMapAt, strings.Replace(adjudMapTxt, e[0], e[1], 1))
		a.want(a.run("expected", "story"), 2, "")
	}
	a.drop(a.w.Root + "/" + adjudMapAt)
	a.want(a.run("expected", "planning"), 2, "map")
	a.put(adjudMapAt, adjudMapTxt)
	a.drop(a.w.Root + "/core/schemas/gate-adjudication-verdict.json")
	a.want(a.run("expected", "planning"), 2, "schema")
}

func TestAdjudCoverageForm(t *testing.T) {
	a := newAdjudTree(t)
	good := adjudVerdictText(adjudNow, adjudSeries4, adjudFailed("5"))
	path := a.verdict(adjudNow, good)
	if r := a.run("coverage", "planning", path); r.Exit != 0 || r.Values["failed"] != "5" || r.Values["outcome"] != "covered" {
		t.Errorf("a whole verdict: %+v", r)
	}
	row3, row5 := adjudRowText("3", "PASS", ""), adjudRowText("5", "FAIL", "")
	for _, k := range []struct {
		name, old, new string
		exit           int
	}{
		{"another schema", "VERDICT v1", "VERDICT v2", 1},
		{"another gate type", `"gate_type":"planning"`, `"gate_type":"story"`, 1},
		{"a gate type that is no text", `"gate_type":"planning"`, `"gate_type":["planning"]`, 1},
		{"a nonce of another file", `"gate_nonce":"` + adjudNow, `"gate_nonce":"` + adjudPrior, 1},
		{"no series id", `"gate_series_id"`, `"gate_series"`, 1},
		{"a blank series id", adjudSeries4, "\u00a0", 1},
		{"a series of another gate type", adjudSeries4, "story-s4-" + adjudT0, 1},
		{"a series with no sprint", adjudSeries4, "planning-" + adjudT0, 1},
		{"a sprint with a leading zero", adjudSeries4, "planning-s04-" + adjudT0, 1},
		{"a slug after the sprint", adjudSeries4, "planning-s4-story1-" + adjudT0, 1},
		{"a slug that is no story", adjudSeries4, "planning-reset-s4-" + adjudT0, 1},
		{"a story's slug", adjudSeries4, "planning-story4x1-s4-" + adjudT0, 0},
		{"a series time with a line end", adjudSeries4, adjudSeries4 + `\n`, 1},
		{"a series later than its pass", adjudSeries4, "planning-s4-20300102T030001Z", 1},
		{"a series as old as its pass", adjudSeries4, "planning-s4-" + adjudT1, 0},
		{"a time without a zone", "03:03:00Z", "03:03:00", 1},
		{"no adjudicator", `"adjudicator_agent_id":"gate-adjudicator",`, "", 1},
		{"a blank catalog", `"catalog":"core"`, `"catalog":" "`, 1},
		{"no list", `"verdicts":[`, `"verdict":[`, 1},
		{"a row that is no object", row3, "3", 1},
		{"a check missing", row3 + ",", "", 1},
		{"a check too many", row3, row3 + "," + adjudRowText("1", "PASS", ""), 1},
		{"a check twice", row3, row3 + "," + row3, 1},
		{"an id that is a number", `"check_id":"3"`, `"check_id":3`, 1},
		{"no evidence", `"evidence":"seen 3"`, `"evidence":""`, 1},
		{"evidence that is no text", `"evidence":"seen 3"`, `"evidence":["seen"]`, 1},
		{"another word", `"FAIL"`, `"fail"`, 1},
		{"a word that is no text", `"FAIL"`, `null`, 1},
		{"a waiver on a failure", row5, adjudRowText("5", "FAIL", "S4 x"), 1},
		{"a null waiver on a pass", `"evidence":"seen 3"`, `"evidence":"seen 3","waiver_id":null`, 1},
		{"waived with no waiver", `"FAIL"`, `"FAIL_WAIVED"`, 1},
		{"waived", row5, adjudRowText("5", "FAIL_WAIVED", "S4 x"), 0},
		{"no object", good, "[]", 1},
		{"two documents", good, good + good, 2},
		{"empty", good, "", 2},
	} {
		text := strings.Replace(good, k.old, k.new, 1)
		if text == good {
			t.Fatalf("%s: nothing changed", k.name)
		}
		a.putAbs(path, text)
		if r := a.run("coverage", "planning", path); r.Exit != k.exit || (r.Exit == 1) != (len(r.Findings) == 1) {
			t.Errorf("%s: %+v", k.name, r)
		}
	}
	a.putAbs(path, good)
	a.putAbs(record.AdjudVerdictPath(a.w, "retro-"+adjudT1), strings.NewReplacer("planning", "retro", `"verdicts":[`, `"verdicts":null,"x":[`).Replace(good))
	a.want(a.run("coverage", "retro", record.AdjudVerdictPath(a.w, "retro-"+adjudT1)), 1, "not a list")
	a.putAbs(path, strings.Replace(good, `"check_id":"3"`, `"check_id":3`, 1))
	a.want(a.run("coverage", "planning", path), 1, "verdicts[0] is not an object with a check_id")
	a.putAbs(path, good)
	a.want(a.run("coverage", "story", path), 1, "gate type")
	os.Chmod(path, 0)
	a.want(a.run("coverage", "planning", path), 2, "cannot be read")
	os.Chmod(path, 0o644)
	a.drop(path)
	a.want(a.run("coverage", "planning", path), 2, "no verdict")
}

func TestAdjudVerdictBinding(t *testing.T) {
	a := newAdjudTree(t)
	path := a.verdict(adjudNow, adjudVerdictText(adjudNow, adjudSeries4, nil))
	outcome := func(name string, exit int, outcome, says string) {
		t.Helper()
		r := a.run("verdict", "planning", path)
		if r.Exit != exit || r.Values["outcome"] != outcome || r.Values["blocking"] != "" || r.Values["blocking_reason"] != "" {
			t.Errorf("%s: %+v", name, r)
		}
		a.want(r, exit, says)
	}
	spawns := record.OutputDir(a.w) + "/spawn-ledger.jsonl"
	outcome("no ledger", 0, "pass", "PASS")
	a.spawn("2030-01-01T00:00:00Z", "dev", "t0")
	if _, err := os.Stat(spawns); err != nil {
		t.Fatal(err)
	}
	outcome("a tree that records, and no dispatch", 1, "invalid", adjudRuleBinding)
	a.spawn("2030-01-02T03:15:01Z", "gate-adjudicator", "t1")
	outcome("a dispatch past the window", 1, "invalid", adjudRuleBinding)
	a.spawn("2030-01-02T03:15:00Z", "gate-adjudicator", "t2")
	outcome("a dispatch at the window's end", 0, "pass", "PASS")
	a.drop(spawns)
	a.spawn("2030-01-02T03:01:00Z", "dev", "t3")
	outcome("a pass older than the ledger", 0, "pass", "PASS")
	old, _ := os.ReadFile(spawns)
	os.WriteFile(spawns, append(old, "{cut\n"...), 0o644)
	outcome("and a line of it that cannot be read", 1, "invalid", "cannot be read")
	os.WriteFile(spawns, old, 0)
	os.Chmod(spawns, 0)
	outcome("a ledger that cannot be read", 2, "invalid", "")
	os.Chmod(spawns, 0o644)

	stray := a.w.Root + "/notes/" + adjudNow + ".verdict.json"
	a.putAbs(stray, adjudVerdictText(adjudNow, adjudSeries4, nil))
	a.want(a.run("verdict", "planning", stray), 2, "not directly in")
	for _, args := range [][]string{{"planning"}, {"planning", path, "--transcript"}, {"planning", path, "x"}, {"planning", path, "--transcript", "a", "--transcript", "b"}} {
		a.want(a.run("verdict", args...), 2, "usage")
	}
	a.drop(path)
	a.want(a.run("verdict", "planning", path), 2, "no verdict")
	a.verdict(adjudNow, "")
	a.want(a.run("verdict", "planning", path), 2, "cannot be read")
}

// adjudOperator writes a transcript in which the operator said something at a time.
func (a adjudTree) operator(ts, text string) string {
	line, _ := json.Marshal(map[string]any{"type": "user", "timestamp": ts, "message": map[string]any{"role": "user", "content": text}})
	a.put("sessions/s.jsonl", string(line)+"\n")
	return a.w.Root + "/sessions"
}

func adjudEntry(head, status, target, auth string) string {
	return "## " + head + "\n" + suppressBold + status + "\n**Suppresses:** " + target + " — why\n**Expires after:** 3\n**Operator authorization:** " + auth + "\n\n"
}

func TestAdjudVerdictBlock(t *testing.T) {
	basetest.Beside(t)
	said := `"` + adjudQuote + `" 2030-01-02T02:00:00Z`
	forged := `"words nobody ever wrote here" 2030-01-02T02:00:00Z`
	waived := func(id, waiver string) map[string]string {
		return map[string]string{id: adjudRowText(id, "FAIL_WAIVED", waiver)}
	}
	both := adjudFailed("5")
	both["6"] = adjudRowText("6", "FAIL_WAIVED", "S4 waive")
	none := "\x00"
	for _, k := range []struct {
		name                             string
		rows                             map[string]string
		entries                          string // none: no file
		outcome, blocking, reason, extra string
	}{
		{"one failure, entries of other checks", adjudFailed("5"), adjudEntry("S4 other", "SUPPRESSED (operator)", "6", said), "blocked", "5", "", ""},
		{"two failures, the ids in order", adjudFailed("7", "3"), "", "blocked", "3\n7", "", ""},
		{"no entries file", adjudFailed("5"), none, "blocked", "5", adjudNoEscalations, ""},
		{"suppressed", adjudFailed("5"), adjudEntry("S4 five", "SUPPRESSED (operator)", "5", said), "pass-suppressed", "", "", ""},
		{"suppressed in the catalog named", adjudFailed("5"), adjudEntry("S4 five", "SUPPRESSED (operator)", "[core] 5", said), "pass-suppressed", "", "", ""},
		{"suppressed in another catalog", adjudFailed("5"), adjudEntry("S4 five", "SUPPRESSED (operator)", "[ext] 5", said), "blocked", "5", "", ""},
		{"one of two is suppressed", adjudFailed("5", "6"), adjudEntry("S4 five", "SUPPRESSED (operator)", "5", said), "blocked", "6", adjudPartlyCovered, ""},
		{"words nobody said", adjudFailed("5"), adjudEntry("S4 five", "SUPPRESSED (operator)", "5", forged), "blocked", "5", adjudUnverifiedCite, ""},
		{"too few words", adjudFailed("5"), adjudEntry("S4 five", "SUPPRESSED (operator)", "5", `"go on" 2030-01-02T02:00:00Z`), "blocked", "5", adjudUnverifiedCite, ""},
		{"words said at another time", adjudFailed("5"), adjudEntry("S4 five", "SUPPRESSED (operator)", "5", `"`+adjudQuote+`" 2029-12-01T02:00:00Z`), "blocked", "5", adjudUnverifiedCite, ""},
		{"a time to the minute", waived("5", "S4 five"), adjudEntry("S4 five", "OVERRIDDEN", "5", `"`+adjudQuote+`" 2030-01-02T02:00Z`), "pass-waived", "", "", ""},
		{"suppressed to the minute", adjudFailed("5"), adjudEntry("S4 five", "SUPPRESSED (operator)", "5", `"`+adjudQuote+`" 2030-01-02T02:00Z`), "pass-suppressed", "", "", ""},
		{"suppressed to the minute, hours from the words", adjudFailed("5"), adjudEntry("S4 five", "SUPPRESSED (operator)", "5", `"`+adjudQuote+`" 2030-01-01T09:00Z`), "blocked", "5", adjudUnverifiedCite, ""},
		{"a time to the minute, hours from the words", waived("5", "S4 five"), adjudEntry("S4 five", "OVERRIDDEN", "5", `"`+adjudQuote+`" 2030-01-02T09:00Z`), "blocked", "5", adjudUnverifiedCite, ""},
		{"no transcripts", adjudFailed("5"), adjudEntry("S4 five", "SUPPRESSED (operator)", "5", said), "blocked", "5", adjudNoTranscripts, "none"},
		{"waived", waived("5", "S4 five"), adjudEntry("S4 five", "OVERRIDDEN", "5", said), "pass-waived", "", "", ""},
		{"waived by another sprint", waived("5", "S5 five"), adjudEntry("S5 five", "OVERRIDDEN", "5", said), "blocked", "5", adjudWaiverOpen, ""},
		{"waived by nobody", waived("5", "S4 gone"), adjudEntry("S4 five", "OVERRIDDEN", "5", said), "blocked", "5", adjudWaiverOpen, ""},
		{"waived on words nobody said", waived("5", "S4 five"), adjudEntry("S4 five", "OVERRIDDEN", "5", forged), "blocked", "5", adjudUnverifiedCite, ""},
		{"an open waiver, and a suppression that covers", waived("5", "S4 gone"), adjudEntry("S4 five", "SUPPRESSED (operator)", "5", said), "pass-suppressed", "", "", ""},
		{"another check is waived", both, adjudEntry("S4 waive", "OVERRIDDEN", "6", said), "blocked", "5", adjudPartlyCovered, ""},
		{"no failure, and no entries file", nil, none, "pass", "", "", ""},
	} {
		a := newAdjudTree(t)
		a.put(suppressLedger, "")
		if k.entries != none {
			a.put(suppressEsc, k.entries)
		}
		path := a.verdict(adjudNow, adjudVerdictText(adjudNow, adjudSeries4, k.rows))
		args := []string{"planning", path}
		if dir := a.operator("2030-01-02T02:00:05Z", adjudQuote); k.extra == "" {
			args = append(args, "--transcript-dir", dir)
		}
		r := a.run("verdict", args...)
		v := r.Values
		if v["outcome"] != k.outcome || v["blocking"] != k.blocking || v["blocking_reason"] != k.reason || v["nonce"] != adjudNow ||
			(r.Exit == 0) != strings.HasPrefix(k.outcome, "pass") || r.Exit > 1 || len(r.Findings) != r.Exit {
			t.Errorf("%s: %+v\n%s", k.name, r, r.PrintedErr)
		}
	}
}

// A lifetime that is over, a list that cannot be made and a transcript named alone.
func TestAdjudVerdictEntries(t *testing.T) {
	a := newAdjudTree(t)
	entry := adjudEntry("S4 five", "SUPPRESSED (operator)", "5", `"`+adjudQuote+`" 2030-01-02T02:00:00Z`)
	a.put(suppressEsc, entry)
	a.put(suppressLedger, "")
	path := a.verdict(adjudNow, adjudVerdictText(adjudNow, adjudSeries4, adjudFailed("5")))
	a.operator("2030-01-02T02:00:05Z", adjudQuote)
	session := a.w.Root + "/sessions/s.jsonl"
	if r := a.run("verdict", "planning", path, "--transcript", session); r.Values["outcome"] != "pass-suppressed" {
		t.Errorf("the transcript alone: %+v %s", r, r.PrintedErr)
	}
	if r := a.run("verdict", "planning", path, "--transcript", a.w.Root+"/none/x.jsonl"); r.Values["blocking_reason"] != adjudNoTranscripts {
		t.Errorf("a transcript that is not there: %+v", r)
	}
	gates := ""
	for i := 1; i <= 4; i++ {
		gates += suppressLine(fmt.Sprintf("2030-01-02T02:1%d:00Z", i), "core", "5", "FAIL", "")
	}
	a.put(suppressLedger, gates)
	if r := a.run("verdict", "planning", path, "--transcript", session); r.Values["outcome"] != "blocked" || r.Values["blocking_reason"] != "" {
		t.Errorf("a lifetime that is over: %+v", r)
	}
	row3, row7 := adjudRowText("3", "FAIL", ""), adjudRowText("7", "FAIL", "")
	a.verdict(adjudNow, strings.NewReplacer(row3, row7, row7, row3).Replace(adjudVerdictText(adjudNow, adjudSeries4, adjudFailed("3", "7"))))
	if r := a.run("verdict", "planning", path); r.Values["blocking"] != "3\n7" {
		t.Errorf("rows in another order: %+v", r)
	}
	a.drop(a.w.Root + "/" + suppressEsc)
	os.Mkdir(a.w.Root+"/"+suppressEsc, 0o755)
	if r := a.run("verdict", "planning", path, "--transcript", session); r.Values["outcome"] != "blocked" || r.Values["blocking_reason"] != adjudVerifierError {
		t.Errorf("entries that cannot be read: %+v", r)
	}
}

func TestAdjudVerdictTimedDecision(t *testing.T) {
	a := newAdjudTree(t)
	a.put(suppressLedger, "")
	a.put(suppressEsc, adjudEntry("S4 five", "OVERRIDDEN", "5", "Timed decision: DP-4-1"))
	path := a.verdict(adjudNow, adjudVerdictText(adjudNow, adjudSeries4, map[string]string{"5": adjudRowText("5", "FAIL_WAIVED", "S4 five")}))
	dir := a.operator("2030-01-02T02:00:05Z", "other")
	var asked []string
	answer := base.Result{}
	basetest.Stub(t, record.DecVerifyVerb, func(w base.World, args []string) base.Result {
		asked = args
		return answer
	})
	esc := a.w.Root + "/" + suppressEsc
	for _, k := range []struct {
		answer          base.Result
		outcome, reason string
	}{
		{base.Result{Values: map[string]string{"outcome": record.DecReleased}}, "pass-waived", ""},
		{base.Result{}, "blocked", adjudVerifierError}, // an exit of 0 that does not say it released
		{base.Result{Exit: 1}, "blocked", adjudUnverifiedCite},
		{base.Result{Exit: 2}, "blocked", adjudVerifierError},
	} {
		answer = k.answer
		r := a.run("verdict", "planning", path, "--transcript-dir", dir)
		if r.Values["outcome"] != k.outcome || r.Values["blocking_reason"] != k.reason {
			t.Errorf("%+v: %+v", k.answer, r)
		}
	}
	want := []string{"DP-4-1", "--release", "ENTRY", "S4 five", "--dir", dir, "--pending", esc, "--pending", filepath.Dir(esc) + "/" + suppressArchiveName}
	if !slices.Equal(asked, want) {
		t.Errorf("asked %q", asked)
	}
}

func TestAdjudReadRoots(t *testing.T) {
	a := newAdjudTree(t)
	ext := "core/skills/ai-dlc/" + manifestRootsName
	if r := a.run("read-roots", "planning", "--sprint", "4"); r.Exit != 0 || string(r.Printed) != "notes/plan-4/**\nnotes/*.md\n" {
		t.Errorf("with a sprint: %+v", r)
	}
	if r := a.run("read-roots", "planning"); string(r.Printed) != "notes/plan-{sprint}/**\nnotes/*.md\n" {
		t.Errorf("without: %+v", r)
	}
	a.want(a.run("read-roots", "story"), 0, "NONE: story")
	for _, args := range [][]string{{"planning", "--sprint"}, {"planning", "--sprint", "04"}, {"planning", "4"}} {
		a.want(a.run("read-roots", args...), 2, "usage")
	}
	a.put(adjudMapAt, adjudMapTxt+"read_roots:\n  planning: [map.md]\n  story: [map.md]\n")
	a.want(a.run("read-roots", "story"), 0, "map.md")
	a.want(a.run("read-roots", "planning"), 0, "notes/*.md")
	for _, bad := range []string{`[`, `{"story": []}`, `{"story": ["a", 1]}`, `{"story": ["a/**/b"]}`} {
		a.put(ext, bad)
		r := a.run("read-roots", "story")
		if r.Exit != 0 || !strings.HasPrefix(string(r.Printed), "NONE") || !strings.HasPrefix(string(r.PrintedErr), "NOTE") {
			t.Errorf("%s: %+v", bad, r)
		}
	}
	for _, bad := range []string{"/a", "../a", "{x}", "a/{sprint"} {
		a.put(ext, `{"story": ["`+bad+`"]}`)
		a.want(a.run("read-roots", "story"), 2, "CARRY-BAD-TEMPLATE")
	}
}

func adjudPartLine(id, verdict string, more ...string) string {
	text := `{"gate_nonce":"` + adjudNow + `","gate_series_id":"` + adjudSeries4 + `","catalog":"core","adjudicator_agent_id":"gate-adjudicator","check_id":"` +
		id + `","verdict":"` + verdict + `","evidence":"seen ` + id + `"}`
	return strings.NewReplacer(more...).Replace(text) + "\n"
}

func (a adjudTree) part(nonce string, i, n int, lines ...string) string {
	a.t.Helper()
	path := fmt.Sprintf("%s/%s.part-%dof%d.jsonl", record.AdjudDir(a.w), nonce, i, n)
	a.putAbs(path, strings.Join(lines, ""))
	return path
}

func TestAdjudCheckPart(t *testing.T) {
	a := newAdjudTree(t)
	good := adjudPartLine("3", "PASS")
	if r := a.run("check-part", a.part(adjudNow, 1, 2, good, adjudPartLine("5", "FAIL_WAIVED", `"evidence"`, `"waiver_id":"S4 x","evidence"`))); r.Exit != 0 || r.Values["rows"] != "2" {
		t.Errorf("a good part: %+v", r)
	}
	for _, e := range [][]string{
		{`"seen 3"`, `"seen 3","gate_type":"planning"`}, {`"seen 3"`, `"seen 3","carried":{}`}, {`"seen 3"`, `"seen 3","carried_from":"x"`},
		{`"catalog":"core",`, ``}, {`"core"`, `""`}, {`"core"`, `1`}, {`"gate-adjudicator"`, `" "`}, {adjudNow, adjudPrior}, {adjudSeries4, " "},
		{`"PASS"`, `"pass"`}, {`"PASS"`, `true`}, {`"seen 3"`, `" "`}, {`"seen 3"`, `null`}, {`"check_id":"3"`, `"check_id":3`},
		{`"PASS"`, `"FAIL_WAIVED"`}, {`"seen 3"`, `"seen 3","waiver_id":"S4 x"`}, {`"seen 3"`, `"seen 3","waiver_id":null`}, {`{`, `[{`, `}`, `}]`},
	} {
		bad := adjudPartLine("3", "PASS", e...)
		if bad == good {
			t.Fatalf("%q changes nothing", e)
		}
		a.want(a.run("check-part", a.part(adjudNow, 1, 2, good, bad)), 2, "jsonl:2")
	}
	for _, field := range []string{"carried", "carried_from"} {
		a.want(a.run("check-part", a.part(adjudNow, 1, 2, adjudPartLine("3", "PASS", `"seen 3"`, `"seen 3","`+field+`":"x"`))), 2, "CARRY-PART-FIELD")
	}
	a.want(a.run("check-part", a.part(adjudNow, 1, 2, "\n")), 2, "no line")
	a.want(a.run("check-part", a.part("planning-x", 1, 2, good)), 2, "not named")
	a.want(a.run("check-part", a.w.Root+"/none"), 2, "")
	a.want(a.run("check-part", a.w.Root+"/a", a.w.Root+"/b"), 2, "usage")
}

const adjudAgent = "a0123456789abcdef"

// sealed records a part as a tool's own write by an agent that a dispatch started.
func (a adjudTree) sealed(path, agent, use, role, ts string) {
	a.t.Helper()
	at, err := time.Parse(time.RFC3339, ts)
	if err != nil {
		a.t.Fatal(err)
	}
	was := a.w.Now()
	a.c.SetNow(at)
	r, err := seal.RecordTool(a.w, record.OutputDir(a.w), seal.ToolWrite{Tool: "Write", FilePath: path, AgentID: agent, Session: "s", ToolUseID: "w", TranscriptPath: a.w.Root + "/sessions/s.jsonl"})
	a.c.SetNow(was)
	if err != nil || r.Status != seal.RecordAppended {
		a.t.Fatalf("%s is not sealed: %+v %v", path, r, err)
	}
	if use != "" {
		a.put("sessions/s/subagents/agent-"+agent+".meta.json", `{"toolUseId":"`+use+`"}`)
		if role != "" {
			a.spawn(ts, role, use)
		}
	}
}

func (a adjudTree) mergeArgs(nonce string, parts ...string) []string {
	return append([]string{"planning", record.AdjudVerdictPath(a.w, nonce)}, parts...)
}

func TestAdjudMerge(t *testing.T) {
	a := newAdjudTree(t)
	one := a.part(adjudNow, 1, 2, adjudPartLine("7", "PASS"), adjudPartLine("3", "PASS"))
	two := a.part(adjudNow, 2, 2, adjudPartLine("5", "FAIL"), adjudPartLine("6", "PASS", `seen`, `vu é`))
	r := a.run("merge", a.mergeArgs(adjudNow, two, one)...)
	path := record.AdjudVerdictPath(a.w, adjudNow)
	if r.Exit != 0 || r.Values["path"] != path {
		t.Fatalf("a merge: %+v", r)
	}
	v, err := record.AdjudVerdictRead(a.w, path)
	if err != nil || len(v.Verdicts) != 4 || !v.Verdicts[0].CheckID.Is("3") || !v.Verdicts[3].CheckID.Is("7") || !v.Verdicts[2].Evidence.Is("vu é 6") ||
		!v.GeneratedAt.Is("2030-01-02T03:04:05Z") || !v.AdjudicatorAgentID.Is("gate-adjudicator") || v.Carried.Kind != record.AdjudAbsent {
		t.Errorf("the verdict: %+v %v", v, err)
	}
	c := &adjudCase{w: a.w, state: a.w}
	if ok, _, err := c.attested(adjudSealVerdict, path); !ok || err != nil {
		t.Errorf("the verdict has no seal row of its bytes: %v", err)
	}
	a.want(a.run("coverage", "planning", path), 0, "COVERAGE-OK")
	a.want(a.run("merge", a.mergeArgs(adjudNow, one, two)...), 2, "already exists")
	if again, _ := os.ReadFile(path); string(again) != string(v.Data) {
		t.Error("a second merge changed the verdict")
	}
}

func TestAdjudMergeRefuses(t *testing.T) {
	basetest.Beside(t)
	line := adjudPartLine
	three, five, six, seven := line("3", "PASS"), line("5", "PASS"), line("6", "PASS"), line("7", "PASS")
	half := six + seven
	type prep func(a adjudTree) []string
	two := func(first, second string) prep {
		return func(a adjudTree) []string {
			return []string{a.part(adjudNow, 1, 2, first), a.part(adjudNow, 2, 2, second)}
		}
	}
	live := func(role, agent, use string, change bool) prep {
		return func(a adjudTree) []string {
			p := two(three+five, half)(a)
			a.sealed(p[0], adjudAgent, "u1", "gate-adjudicator", "2030-01-02T03:01:00Z")
			a.sealed(p[1], agent, use, role, "2030-01-02T03:01:30Z")
			if change {
				a.part(adjudNow, 2, 2, half, "\n")
			}
			return p
		}
	}
	for _, k := range []struct {
		name string
		prep prep
		says string // "" for a merge that is made
	}{
		{"whole", two(three+five, half), ""},
		{"a shard judged another's check", two(three, five+half), ""},
		{"a part missing", func(a adjudTree) []string { return two(three+five, half)(a)[:1] }, "not each of 1 to N"},
		{"a part twice", func(a adjudTree) []string { p := two(three+five, half)(a); return []string{p[0], p[0]} }, "not each of 1 to N"},
		{"another count", func(a adjudTree) []string {
			return []string{a.part(adjudNow, 1, 2, three+five), a.part(adjudNow, 2, 3, half)}
		}, "not each of 1 to N"},
		{"another pass's part", func(a adjudTree) []string {
			return []string{a.part(adjudNow, 1, 2, three+five), a.part(adjudPrior, 2, 2, half)}
		}, "not named"},
		{"more parts than checks", func(a adjudTree) []string {
			var p []string
			for i, l := range []string{three, five, six, seven, "\n"} {
				p = append(p, a.part(adjudNow, i+1, 5, l))
			}
			return p
		}, "5 parts for 4 checks"},
		{"a check twice", two(three+five, five+half), "judged twice"},
		{"a check missing", two(three, half), "missing [5]"},
		{"a check too many", two(three+five, half+line("1", "PASS")), "unexpected [1]"},
		{"another series", two(three+five, six+line("7", "PASS", adjudSeries4, "planning-s4-"+adjudT1)), "not one pass"},
		{"another catalog", two(three+five, six+line("7", "PASS", `"core"`, `"ext"`)), "not one pass"},
		{"a bad row", two(three+five, six+line("7", "pass")), "jsonl:2"},
		{"a series id no verdict may have", two(strings.ReplaceAll(three+five, "-s4-", "-"), strings.ReplaceAll(half, "-s4-", "-")), "would not stand"},
		{"a run record that cannot be read", func(a adjudTree) []string {
			a.putAbs(record.AdjudRunPath(a.w, adjudNow), "{")
			return two(three+five, half)(a)
		}, "MERGE-SUBJECTS-UNWRITTEN"},
		{"a link that leads nowhere", func(a adjudTree) []string {
			p := two(three+five, half)(a)
			a.armed(adjudNow)
			os.Symlink("none", record.AdjudVerdictPath(a.w, adjudNow))
			return p
		}, "already exists"},
		{"a carry plan nobody attests", func(a adjudTree) []string {
			a.putAbs(record.AdjudCarryPath(a.w, adjudNow), "5\t"+adjudPrior+"\t"+strings.Repeat("a", 64)+"\n")
			return two(three+five, half)(a)
		}, "CARRY-UNATTESTED"},
		{"sealed by adjudicators", live("gate-adjudicator", "a1123456789abcdef", "u2", false), ""},
		{"changed after its seal", live("gate-adjudicator", "a1123456789abcdef", "u2", true), "part-2of2"},
		{"written by a developer", live("dev", "a1123456789abcdef", "u2", false), `started as "dev"`},
		{"written by an agent no ledger holds", live("", "a1123456789abcdef", "u2", false), "not in the spawn ledger"},
		{"written by an agent with no dispatch", live("", "a1123456789abcdef", "", false), "dispatch cannot be read"},
		{"written by the session", live("", "", "", false), "no agent id"},
		{"no seal, in a tree that recorded before", func(a adjudTree) []string {
			old := a.part("planning-20300101T000000Z", 1, 1, three)
			a.sealed(old, adjudAgent, "u1", "gate-adjudicator", "2030-01-01T00:01:00Z")
			return two(three+five, half)(a)
		}, "no seal row"},
		{"no seal, in a tree that recorded only since", func(a adjudTree) []string {
			p := two(three+five, half)(a)
			a.sealed(p[0], adjudAgent, "u1", "gate-adjudicator", "2030-01-02T03:01:00Z")
			return p
		}, ""},
		{"a line naming another agent than the seal", func(a adjudTree) []string {
			p := two(strings.ReplaceAll(three+five, "gate-adjudicator", "affffffffffffffff"), half)(a)
			a.sealed(p[0], adjudAgent, "u1", "gate-adjudicator", "2030-01-02T03:01:00Z")
			return p
		}, "the part's seal says"},
	} {
		a := newAdjudTree(t)
		parts := k.prep(a)
		r := a.run("merge", a.mergeArgs(adjudNow, parts...)...)
		if k.says == "" {
			if r.Exit != 0 {
				t.Errorf("%s: %s", k.name, r.PrintedErr)
			}
			continue
		}
		if r.Exit != 2 || !strings.Contains(string(r.PrintedErr), k.says) {
			t.Errorf("%s: %+v %s", k.name, r, r.PrintedErr)
		}
		if _, err := os.Stat(record.AdjudVerdictPath(a.w, adjudNow)); err == nil {
			t.Errorf("%s: a verdict was written", k.name)
		}
		if _, err := os.Stat(record.AdjudMergeSubjectsPath(a.w, adjudNow)); err == nil {
			t.Errorf("%s: a subject record was written", k.name)
		}
	}
	a := newAdjudTree(t)
	p := two(three+five, half)(a)
	a.want(a.run("merge", append([]string{"story", record.AdjudVerdictPath(a.w, adjudNow)}, p...)...), 2, "nonce of story")
	a.want(a.run("merge", append([]string{"planning", record.AdjudDir(a.w) + "/" + adjudNow + ".json"}, p...)...), 2, "not named")
	a.want(a.run("merge", append([]string{"planning", a.w.Root + "/none/" + adjudNow + ".verdict.json"}, p...)...), 2, "")
}

// The id a sealed part's verdict names is the one its seal gives.
func TestAdjudMergeAuthor(t *testing.T) {
	a := newAdjudTree(t)
	p := a.part(adjudNow, 1, 1, adjudPartLine("3", "PASS"), adjudPartLine("5", "PASS", `"gate-adjudicator"`, `""`), adjudPartLine("6", "PASS"), adjudPartLine("7", "PASS"))
	a.sealed(p, adjudAgent, "u1", "gate-adjudicator", "2030-01-02T03:01:00Z")
	a.want(a.run("merge", a.mergeArgs(adjudNow, p)...), 0, "MERGED")
	if v, err := record.AdjudVerdictRead(a.w, record.AdjudVerdictPath(a.w, adjudNow)); err != nil || !v.AdjudicatorAgentID.Is(adjudAgent) {
		t.Errorf("the verdict names %q (%v)", v.AdjudicatorAgentID.Text, err)
	}
	a.want(a.run("verdict", "planning", record.AdjudVerdictPath(a.w, adjudNow)), 0, "PASS")
}

// A verdict in another tree is bound by that tree's ledgers, and by the map of the project that asks.
func TestAdjudVerdictOtherTree(t *testing.T) {
	a := newAdjudTree(t)
	a.spawn("2030-01-01T00:00:00Z", "dev", "t0") // the asking project records, and holds no dispatch for the pass
	other := a.w
	other.Root = a.w.Root + "/worktrees/x"
	path := record.AdjudVerdictPath(other, adjudNow)
	a.putAbs(path, adjudVerdictText(adjudNow, adjudSeries4, nil))
	if err := record.SpawnAppend(other, record.SpawnRow{TS: "2030-01-02T03:01:00Z", Role: "gate-adjudicator", ToolUseID: "t1"}); err != nil {
		t.Fatal(err)
	}
	a.want(a.run("verdict", "planning", path), 0, "PASS")
	a.drop(record.OutputDir(other) + "/spawn-ledger.jsonl")
	if err := record.SpawnAppend(other, record.SpawnRow{TS: "2030-01-01T00:00:00Z", Role: "dev", ToolUseID: "t1"}); err != nil {
		t.Fatal(err)
	}
	a.want(a.run("verdict", "planning", path), 1, adjudRuleBinding)
}
