package gate

import (
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

func itoa(n int) string { return strconv.Itoa(n) }

func TestCloseOwedRows(t *testing.T) {
	rows := []record.GateRunRow{{ID: "1", Kind: KindJudgment}, {ID: "12", Kind: KindLead}, {ID: "13", Kind: KindLead}, {ID: "14", Kind: KindLead},
		{ID: "15", Kind: KindLead}, {ID: "26", Kind: KindScript}, {ID: "H1", Kind: KindLead}, {ID: "H2", Kind: KindScript}, {ID: "failure", Kind: KindLead},
		{ID: "own-a", Kind: KindScript}, {ID: "own-b", Kind: KindLead}}
	ext := []record.GateRunExt{{ID: "own-a"}, {ID: "own-b"}, {ID: "own-c"}}
	if got := closeOwedRows(rows, ext); !slices.Equal(got, []string{"13", "H1", "own-b", "own-c"}) {
		t.Errorf("%v", got)
	}
	if got := closeOwedRows(rows[:2], nil); got != nil {
		t.Errorf("%v", got)
	}
}

func TestCloseRecordWrong(t *testing.T) {
	good := func() record.GateRun {
		return record.GateRun{AdjudRun: record.AdjudRun{Gate: "planning", GateType: "planning", Sprint: "4", Nonce: "planning-" + closeStamp, TS: closeTS, Judgment: []string{"1"}},
			Rows: []record.GateRunRow{{ID: "1", Kind: KindJudgment, Result: resPending}, {ID: "17", Kind: KindScript, Result: resPass},
				{ID: "r", Kind: KindMulti, Result: resSkip}, {ID: "13", Kind: KindLead, Result: resPending}, {ID: "26", Kind: KindScript, Result: resPending}}}
	}
	if why := closeRecordWrong(good(), "planning"); why != "" {
		t.Fatal(why)
	}
	for says, edit := range map[string]func(r *record.GateRun){
		"gate type":              func(r *record.GateRun) { r.GateType = "story" },
		"its nonce":              func(r *record.GateRun) { r.Nonce = "story-" + closeStamp },
		"its time":               func(r *record.GateRun) { r.TS = "2030-01-02" },
		"too large":              func(r *record.GateRun) { r.Sprint = strings.Repeat("9", 30) },
		"judgment list":          func(r *record.GateRun) { r.Judgment = []string{"2"} },
		"judgment rows":          func(r *record.GateRun) { r.Rows, r.Judgment = r.Rows[1:], nil },
		`row 17 reads "FAIL"`:    func(r *record.GateRun) { r.Rows[1].Result = resFail },
		`row 17 reads "PENDING"`: func(r *record.GateRun) { r.Rows[1].Result = resPending },
		`row r reads "WAIVED"`:   func(r *record.GateRun) { r.Rows[2].Result = resWaived },
		`row 13 reads "PASS"`:    func(r *record.GateRun) { r.Rows[3].Result = resPass },
		`row 1 reads "PASS"`:     func(r *record.GateRun) { r.Rows[0].Result = resPass },
		"unknown kind":           func(r *record.GateRun) { r.Rows[1].Kind = "rule" },
		"no row 26":              func(r *record.GateRun) { r.Rows = r.Rows[:4] },
		"own check x":            func(r *record.GateRun) { r.Ext = []record.GateRunExt{{ID: "x", Entry: "e"}} },
	} {
		r := good()
		edit(&r)
		if why := closeRecordWrong(r, "planning"); !strings.Contains(why, says) {
			t.Errorf("%s: %q", says, why)
		}
	}
}

func TestCloseWorklistWrong(t *testing.T) {
	list := func(ids ...string) (rows []record.LookWorklistRow) {
		for _, id := range ids {
			rows = append(rows, record.LookWorklistRow{Check: id})
		}
		return rows
	}
	for _, k := range []struct {
		list              []record.LookWorklistRow
		judged, escalated string
		whole, ok         bool
	}{
		{list("1", "2"), "1 2", "2 1", true, true},
		{list("1", "2"), "1 2", "1 2 3", false, true},
		{list("1", "2"), "1 2", "1 2 3", true, false},
		{list("1", "2"), "1 2", "1", false, false},
		{list("1", "2"), "1 2", "", false, false},
		{list("1"), "1 2", "1 2", true, false},
		{list("1", "2"), "1", "1 2", true, false},
	} {
		if why := closeWorklistWrong(k.list, strings.Fields(k.judged), strings.Fields(k.escalated), k.whole); (why == "") != k.ok {
			t.Errorf("%+v: %q", k, why)
		}
	}
}

func TestCloseAdjudicated(t *testing.T) {
	values := func(outcome, nonce string) map[string]string {
		return map[string]string{"outcome": outcome, "nonce": nonce}
	}
	for _, k := range []struct {
		name string
		r    ruleRun
		exit int
	}{
		{"pass", ruleRun{Result: base.Result{Values: values("pass", "n")}}, 0},
		{"waived", ruleRun{Result: base.Result{Values: values("pass-waived", "n")}}, 0},
		{"suppressed", ruleRun{Result: base.Result{Values: values("pass-suppressed", "n")}}, 0},
		{"another pass", ruleRun{Result: base.Result{Values: values("pass", "m")}}, 1},
		{"blocked at exit 0", ruleRun{Result: base.Result{Values: values("blocked", "n")}}, 2},
		{"no outcome", ruleRun{}, 2},
		{"a refusal", ruleRun{Result: base.Result{Exit: 1, Values: values("pass", "n")}}, 1},
		{"could not run", ruleRun{Result: base.Result{Exit: 2, Values: values("pass", "n")}}, 2},
		{"a skip", ruleRun{Result: base.Result{Status: "SKIP", Reason: "empty", Values: values("pass", "n")}}, 1},
		{"a panic", ruleRun{Panic: "x", Result: base.Result{Values: values("pass", "n")}}, 2},
	} {
		if why, exit := closeAdjudicated(k.r, "n"); exit != k.exit || (why == "") != (exit == 0) {
			t.Errorf("%s: %d %q", k.name, exit, why)
		}
	}
}

func closeVerdictOf(nonce string, rows ...[3]string) record.AdjudVerdict {
	text := func(s string) record.AdjudValue { return record.AdjudValue{Kind: record.AdjudText, Text: s} }
	v := record.AdjudVerdict{GateNonce: text(nonce)}
	for _, r := range rows {
		row := record.AdjudVerdictRow{CheckID: text(r[0]), Verdict: text(r[1])}
		if r[2] != "" {
			row.WaiverID = text(r[2])
		}
		v.Verdicts = append(v.Verdicts, row)
	}
	return v
}

func TestCloseVerdictRows(t *testing.T) {
	for _, k := range []struct {
		name    string
		v       record.AdjudVerdict
		outcome string
		ok      bool
	}{
		{"a pass", closeVerdictOf("n", [3]string{"1", "PASS"}), "pass", true},
		{"a waived row", closeVerdictOf("n", [3]string{"1", "FAIL_WAIVED", "w"}), "pass-waived", true},
		{"a waived row with no waiver", closeVerdictOf("n", [3]string{"1", "FAIL_WAIVED", " "}), "pass-waived", false},
		{"a waived row in a plain pass", closeVerdictOf("n", [3]string{"1", "FAIL_WAIVED", "w"}), "pass", false},
		{"a suppressed row", closeVerdictOf("n", [3]string{"1", "FAIL"}), "pass-suppressed", true},
		{"a suppressed row no entry is named for", closeVerdictOf("n", [3]string{"1", "PASS"}, [3]string{"2", "FAIL"}), "pass-suppressed", false},
		{"a failed row in a plain pass", closeVerdictOf("n", [3]string{"1", "FAIL"}), "pass", false},
		{"another word", closeVerdictOf("n", [3]string{"1", "SKIP"}), "pass-waived", false},
		{"no row for the check", closeVerdictOf("n", [3]string{"2", "PASS"}), "pass", false},
		{"another pass", closeVerdictOf("m", [3]string{"1", "PASS"}), "pass", false},
	} {
		if _, why := closeVerdictRows(k.v, "n", []string{"1"}, k.outcome, map[string][]record.GatelogCover{"1": {{Heading: "e"}}}); (why == "") != k.ok {
			t.Errorf("%s: %q", k.name, why)
		}
	}
}

func TestCloseSoleFail(t *testing.T) {
	type in struct {
		stops []closeStop
		r     ruleRun
		v     record.AdjudVerdict
		open  record.CheckpointOpenMark
	}
	good := func() in {
		return in{[]closeStop{{ID: "26"}},
			ruleRun{Result: base.Result{Exit: 1, Values: map[string]string{"outcome": "blocked", "blocking_reason": "", "nonce": "n", "blocking": "1\n2"}}},
			closeVerdictOf("n", [3]string{"1", "FAIL"}, [3]string{"2", "FAIL"}, [3]string{"3", "PASS"}), record.CheckpointOpenMark{Present: true, Nonce: "n"}}
	}
	ask := func(x in) []string { return closeSoleFail(x.stops, x.r, x.v, "n", x.open) }
	if got := ask(good()); !slices.Equal(got, []string{"1", "2"}) {
		t.Fatalf("%v", got)
	}
	for name, edit := range map[string]func(x *in){
		"another refusal beside it":   func(x *in) { x.stops = append(x.stops, closeStop{ID: "13"}) },
		"another row's refusal":       func(x *in) { x.stops[0].ID = "13" },
		"exit 2":                      func(x *in) { x.r.Result.Exit = 2 },
		"a verdict that is invalid":   func(x *in) { x.r.Result.Values["outcome"] = "invalid" },
		"a reason":                    func(x *in) { x.r.Result.Values["blocking_reason"] = "partly covered" },
		"another pass judged":         func(x *in) { x.r.Result.Values["nonce"] = "m" },
		"another pass in the verdict": func(x *in) { x.v.GateNonce.Text = "m" },
		"no check named":              func(x *in) { x.r.Result.Values["blocking"] = "" },
		"a waived check among them":   func(x *in) { x.v.Verdicts[1].Verdict.Text = "FAIL_WAIVED" },
		"a check with no row":         func(x *in) { x.r.Result.Values["blocking"] = "1\n9" },
		"no open gate":                func(x *in) { x.open = record.CheckpointOpenMark{} },
		"another open gate":           func(x *in) { x.open.Nonce = "m" },
		"a panic":                     func(x *in) { x.r.Panic = "x" },
	} {
		x := good()
		edit(&x)
		if got := ask(x); len(got) != 0 {
			t.Errorf("%s: %v", name, got)
		}
	}
}

func TestCloseReminders(t *testing.T) {
	snap := record.SnapshotParse([]byte("## Context Reminders\n"))
	fired := record.StatefileSensor{LastLevel: "yellow", LastFireTokens: record.StatefileKnown(5), LastFireTurn: record.StatefileKnown(6)}
	with := func(level string) record.StatefileSensor { s := fired; s.LastLevel = level; return s }
	set := func(kv ...string) (ops []string) {
		for i := 0; i < len(kv); i += 2 {
			ops = append(ops, "--set", kv[i], kv[i+1], "Context Reminders")
		}
		return ops
	}
	noTurn := fired
	noTurn.LastFireTurn = record.StatefileCount{}
	for _, k := range []struct {
		name  string
		s     record.StatefileSensor
		there bool
		snap  record.SnapshotDoc
		want  []string
	}{
		{"yellow", fired, true, snap, set("context_reminders_sent", "yellow", "last_yellow_fire_tokens", "5", "last_yellow_fire_turns", "6")},
		{"red", with("red"), true, snap, set("context_reminders_sent", "red", "last_red_fire_tokens", "5", "last_red_fire_turns", "6")},
		{"above red", with("imminent"), true, snap, set("context_reminders_sent", "red", "last_red_fire_tokens", "5", "last_red_fire_turns", "6")},
		{"none", with("none"), true, snap, set("context_reminders_sent", "none")},
		{"a number not read", noTurn, true, snap, set("context_reminders_sent", "yellow", "last_yellow_fire_tokens", "5")},
		{"an unknown level", with(""), true, snap, nil},
		{"no reading", fired, false, snap, nil},
		{"no section", fired, true, record.SnapshotParse([]byte("## Other\n")), nil},
		{"two sections", fired, true, record.SnapshotParse([]byte("## Context Reminders\n## Context Reminders\n")), nil},
	} {
		if got := closeReminders(k.s, k.there, k.snap); !reflect.DeepEqual(got, k.want) {
			t.Errorf("%s: %v", k.name, got)
		}
	}
}

func TestCloseTexts(t *testing.T) {
	for in, want := range map[string]string{"full (why)": "full", " a\tb": "a", "": "unknown", "é": "unknown", "2030-01-02T03:04": "unknown", "a\x00": "unknown"} {
		if got := closeWord(in); got != want {
			t.Errorf("closeWord(%q) = %q", in, got)
		}
	}
	if got := closeCell(" a|b\nc\x00\xff "); got != "a/b c ?" {
		t.Errorf("%q", got)
	}
	for in, want := range map[string]string{"extensions/a.b.md": "a.b", "x": "x", ".md": ".md"} {
		if got := closeEntryStem(in); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
	for in, want := range map[string]bool{strings.Repeat("a", 40): true, strings.Repeat("0", 64): true, strings.Repeat("a", 39): false, strings.Repeat("g", 40): false, "unknown": false, "": false} {
		if closeIsSha(in) != want {
			t.Errorf("%q", in)
		}
	}
	if got := closeSpanSizes("x\n<!-- CHECK_LOADED: 1 --> \nab\n <!-- CHECK_LOADED: 9 -->\n<!-- CHECK_LOADED: 2 -->\n"); !reflect.DeepEqual(got, map[string]int{"1": 25 + 1 + 2 + 1 + 25, "2": 25}) {
		t.Errorf("%v", got)
	}
	r := closeRow{ID: "20", Kind: KindScript, answer: answer{resPass, "-", "-", strings.Repeat("é", 80)}}
	m := closeMetrics(record.GateRun{AdjudRun: record.AdjudRun{Sprint: "4"}}, []closeRow{r}, map[string]string{"20": strings.Repeat("é", 80)}, nil, "")
	if m[0].Title != strings.Repeat("é", 60) || m[0].TokSlice != 1 {
		t.Errorf("%+v", m)
	}
	if n := closeSteering([]closeRow{{ID: "25", answer: answer{Result: resSkip, Message: "4"}}}); n != resSkip {
		t.Error(n)
	}
	why := closeStopLines("g", "n", []closeStop{{ID: "26", Why: "a\nGATE-RUN g close PASS", Fix: "b\nc"}}, "")
	if len(linesOf(why)) != 3 {
		t.Errorf("a reason broke its line: %q", why)
	}
}

// TestCloseLedgerWants: a waived row is owed until the ledger holds it with its waiver; a note somebody gave a row
// that passed is left alone.
func TestCloseLedgerWants(t *testing.T) {
	rows := []closeRow{{ID: "1", Kind: KindJudgment, Result: resFailWaived, Waiver: "S4 a"}, {ID: "2", Kind: KindJudgment, Result: resPass}, {ID: "3", Kind: KindJudgment, Result: resFail}}
	held := []record.CheckpointRow{{ID: "1", Verdict: resPass, Note: "FAIL_WAIVED S4 a"}, {ID: "2", Verdict: resPass, Note: "by hand"}, {ID: "3", Verdict: resFail}}
	if got := closeLedgerWants(rows, held); len(got) != 0 {
		t.Errorf("all held: %v", got)
	}
	held[0].Note = ""
	held[2].Verdict = resPass
	want := []closeLedgerRow{{"1", resPass, "FAIL_WAIVED S4 a"}, {"3", resFail, ""}}
	if got := closeLedgerWants(rows, held); !reflect.DeepEqual(got, want) {
		t.Errorf("owed: %v", got)
	}
}
