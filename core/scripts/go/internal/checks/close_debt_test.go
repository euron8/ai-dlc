package checks

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

const closeDebtTestNow = 1790812800 // 2026-10-01T00:00:00Z

// closeDebtTestRow is one register line: base fields with extra ones, written as JSON members, over them.
func closeDebtTestRow(entry, reason string, extra ...string) string {
	r, _ := json.Marshal(reason)
	e, _ := json.Marshal("extensions/" + entry)
	members := append([]string{`"clause":"LC-E4"`, `"verdict":"still-additive"`, `"recorded_utc":"2026-08-06T00:00:00Z"`,
		`"entry":` + string(e), `"reason":` + string(r)}, extra...)
	return "{" + strings.Join(members, ",") + "}"
}

func closeDebtTestReport(t *testing.T, lines ...string) closeDebtReport {
	t.Helper()
	rows, err := record.CloseRegisterParse([]byte(strings.Join(lines, "\n")))
	if err != nil {
		t.Fatal(err)
	}
	return closeDebtCompute(rows, closeDebtTestNow)
}

// closeDebtTestNames is the undeclared rows' names, one word each.
func closeDebtTestNames(rep closeDebtReport) string {
	var out []string
	for _, u := range rep.Undeclared {
		out = append(out, closeDebtName(u.Entry))
	}
	return strings.Join(out, " ")
}

func closeDebtTestOpen(rep closeDebtReport) string {
	var out []string
	for _, d := range rep.Open {
		out = append(out, d.ID)
	}
	return strings.Join(out, " ")
}

// Each class of prose that is no obligation, beside the nearest prose that is one.
func TestCloseDebtCues(t *testing.T) {
	for _, c := range []struct{ reason, want string }{
		// every spelling
		{"TODO: split. Still owed; a followup, a Follow-up and a debt remain", "debt follow-up followup still owed todo"},
		{"OWED REMEDIATION, deferred by operator decision", "deferred owed remediation"},
		{"st\u0131ll owed", "st\u0131ll owed"},
		{"st\u0130ll owed", "sti\u0307ll owed"},
		{"\u017ftill owed", "\u017ftill owed"},
		{"plain", ""},
		// inside a longer name
		{"test-check18-debt-audit and debt_x and xdebt and debts", ""},
		{"the debt, a (debt) and debt", "debt"},
		{"\u00e9debt", ""},
		{"debt\u00e9", ""},
		{"debt\u0660", ""},
		{"\u00a0debt\u3000", "debt"},
		{"\u2014debt\u2014", "debt"},
		{"xstill owed", "owed"}, // the shorter cue inside a longer one that does not stand
		// a mechanism's name
		{"the remediation protocol, a remediation EDIT, remediation edits, the remediation guard, remediation routing", ""},
		{"remediation\u00a0guard", ""},
		{"remediation \t\u3000routing", ""},
		{"remediation guardrail", "remediation"},
		{"remediation edit-queue", "remediation"},
		{"remediation editsx", "remediation"},
		{"remediation guard\u00e9", "remediation"},
		{"remediation, guard", "remediation"},
		{"remediation-guard", ""},
		{"Remediation of the anchor", "remediation"},
		{"remediation\u200bguard", "remediation"}, // a zero-width space is no separator
		// this report quoted back
		{"lists this entry on cue 'deferred'.", ""},
		{"the report says cues: 'debt'", ""},
		{"CUE 'debt'", ""},
		{"cue 'deferred'. The split is still deferred", "deferred"},
		{"The split is 'deferred' to a later pull", "deferred"},
		{"cue: 'debt'", "debt"},
		{"cue \u2018debt\u2019", "debt"},
		// a filed thing's name
		{"files deferred scope as CO- items and records scope_deferred_items", ""},
		{"deferred\u00a0scope", ""},
		{"deferred \u017fcope", ""},
		{"deferred scoped-work", "deferred"},
		{"deferred scopes", "deferred"},
		{"deferred scope-x", "deferred"},
		{"deferred scope\u00e9", "deferred"},
		{"scope is deferred", "deferred"},
		{"deferred guard", "deferred"},
		{"remediation scope", "remediation"},
		// a clause that denies it
		{"No owed is carried here", ""},
		{"New owed is carried here", "owed"},
		{"no re-grain is owed", ""},
		{"closed here rather than deferred", ""},
		{"routed there in\u017ftead of declared as layer debt", ""},
		{"\u00a0no\u00a0debt", ""},
		{"\u00e9no debt", "debt"},
		{"no\u00e9 debt", "debt"},
		{"rather\u00a0than deferred", "deferred"},
		{"not deferred", "deferred"},
		{"never deferred", "deferred"},
		{"Nothing but this reason field is tracking that debt.", "debt"},
		{"There is no restatement, the split is deferred", "deferred"},
		{"There is no restatement. The split is deferred", "deferred"},
		{"There is no restatement; the split is deferred", "deferred"},
		{"There is no restatement: the split is deferred", "deferred"},
		{"There is no restatement\u3002 the split is deferred", ""}, // only . ; : and the comma end a clause
		{"deferred and no one has taken it", "deferred"},
		{"No owed is declared for the anchor. The split remains deferred", "deferred"},
	} {
		if got := strings.Join(closeDebtCues(c.reason), " "); got != c.want {
			t.Errorf("%q: %q, want %q", c.reason, got, c.want)
		}
	}
}

func TestCloseDebtCited(t *testing.T) {
	ids := closeDebtLongestFirst([]string{"OWED-C", "OWED-C1", "OWED.D", "OWED-C:B"})
	for _, c := range []struct {
		reason string
		want   bool
	}{
		{"Tracked under OWED-C1; a narrowing is still owed.", true},
		{"Tracked under OWED-C2", false},
		{"Tracked under OWED-C1-B", false},
		{"PRE-OWED-C1", false},
		{"\u00e9OWED-C1", false},
		{"OWED-C1\u00e9", false},
		{"\u00a0OWED-C1\u3000", true},
		{"OWEDxD", false},
		{"OWED.D", true},
		{"owed-c1", false},
		{"There is no handle in OWED-C1", false},
		{"This is not tracked under OWED-C1", false},
		{"This is not\u00e9 tracked under OWED-C1", true},
		{"This is never tracked under OWED-C1", true},
		{"Kept rather than under OWED-C1", false},
		{"Kept instead of under OWED-C1", false},
		{"Separately and not part of this verdict, OWED-C1", false}, // a comma does not end the sentence
		{"Not a copy; OWED-C1", true},
		{"Not a copy: OWED-C1", true},
		{"This is not new. See OWED-C1", true},
		{"See OWED-C1 which is not closed", true},
		{"Not under OWED-C1. See OWED-C1", true},
		{"Not under OWED-C1. Not in OWED-C1", false},
		{"not in OWED-C:B", false}, // the longer id is the one named
	} {
		if got := closeDebtCited(c.reason, ids); got != c.want {
			t.Errorf("%q: %v", c.reason, got)
		}
	}
	if closeDebtCited("OWED-C1", nil) {
		t.Error("a citation with nothing declared")
	}
}

func TestCloseDebtNamesOwn(t *testing.T) {
	for text, want := range map[string]bool{
		"a later row names OWED-K in closes_owed": true, "OWED-K": true, "\u00a0OWED-K\u3000": true,
		"OWED-K-V2": false, "X-OWED-K": false, "\u00e9OWED-K": false, "OWED-K\u00e9": false, "OWED-K_": false, "after the pull": false,
	} {
		if closeDebtNamesOwn("OWED-K", text) != want {
			t.Errorf("%q: %v", text, !want)
		}
	}
	if closeDebtNamesOwn("OWED.K", "OWEDxK") {
		t.Error("an id was read as a pattern")
	}
}

// Whose prose is reported: a discharge, a debt declared on the entry, an owed object and a citation answer it.
func TestCloseDebtUndeclared(t *testing.T) {
	const still = "The split is still deferred."
	rep := closeDebtTestReport(t,
		closeDebtTestRow("dis.md", "x", `"owed":{"id":"OWED-D1","what":"split"}`),
		closeDebtTestRow("dis2.md", "Debt discharged.", `"closes_owed":["OWED-D1"]`),
		closeDebtTestRow("nom.md", "Debt discharged."),
		closeDebtTestRow("str.md", "Debt discharged.", `"closes_owed":"OWED-D2"`),
		closeDebtTestRow("emp.md", "Debt discharged.", `"closes_owed":[]`),
		closeDebtTestRow("blank.md", "Debt discharged.", `"closes_owed":""`),
		closeDebtTestRow("number.md", "Debt discharged.", `"closes_owed":[7]`),
		closeDebtTestRow("object.md", "Debt discharged.", `"closes_owed":{"OWED-B1":1}`),
		closeDebtTestRow("both.md", still, `"closes_owed":["OWED-D3"]`, `"owed":{"id":"OWED-B1"}`),
		closeDebtTestRow("later.md", still),
		closeDebtTestRow("later.md", "x", `"owed":{"id":"OWED-L"}`),
		closeDebtTestRow("never.md", still),
		closeDebtTestRow("noid.md", still, `"owed":{"what":"w"}`),
		closeDebtTestRow("text.md", still, `"owed":"OWED-S"`),
		closeDebtTestRow("cites.md", "Tracked under OWED-D1; a split is still owed."),
		closeDebtTestRow("denies.md", "Not tracked under OWED-D1 and a split is still owed."),
		closeDebtTestRow("invents.md", "Tracked under OWED-NONE; a split is still owed."),
	)
	if got, want := closeDebtTestNames(rep), "nom.md emp.md blank.md number.md object.md never.md text.md denies.md invents.md"; got != want {
		t.Errorf("undeclared %q\nwant       %q", got, want)
	}
	if got := closeDebtTestOpen(rep); got != "OWED-B1 OWED-L" {
		t.Errorf("open %q", got)
	}
	if rep.Mistyped != 3 || rep.Malformed != 0 || rep.Rows != 17 {
		t.Errorf("mistyped %d, malformed %d, rows %d", rep.Mistyped, rep.Malformed, rep.Rows)
	}
	// Rows that name no entry are not one entry.
	rep = closeDebtTestReport(t, `{"reason":"x","owed":{"id":"OWED-A"}}`, `{"reason":"still deferred"}`)
	if len(rep.Undeclared) != 1 || len(rep.Open) != 1 {
		t.Errorf("rows without an entry: %+v", rep)
	}
}

func TestCloseDebtOpen(t *testing.T) {
	rep := closeDebtTestReport(t,
		closeDebtTestRow("late.md", "x", `"recorded_utc":"2026-08-09T00:00:00Z"`, `"owed":{"id":"OWED-A","what":"one"}`),
		closeDebtTestRow("c.md", "x", `"owed":{"id":"OWED-C","what":["w",1]}`),
		closeDebtTestRow("b.md", "x", `"owed":{"id":"OWED-B","closes_when":0}`),
		closeDebtTestRow("again.md", "x", `"owed":{"id":"OWED-A","what":"two"}`),
		closeDebtTestRow("shut.md", "x", `"owed":{"id":"OWED-Z"}`),
		closeDebtTestRow("shut.md", "x", `"closes_owed":["OWED-Z","OWED-B2",null]`),
	)
	want := []closeDebtOpen{
		{"OWED-B", "", "", "extensions/b.md", "2026-08-06T00:00:00Z"},
		{"OWED-C", `["w",1]`, "", "extensions/c.md", "2026-08-06T00:00:00Z"},
		{"OWED-A", "one", "", "extensions/late.md", "2026-08-09T00:00:00Z"},
	}
	if !reflect.DeepEqual(rep.Open, want) {
		t.Errorf("open %+v", rep.Open)
	}
}

// A row the report cannot read is counted, and the rows around it are still reported.
func TestCloseDebtMalformed(t *testing.T) {
	const still = "still deferred"
	good := closeDebtTestRow("good.md", still)
	for name, c := range map[string]struct {
		row string
		bad bool
	}{
		"no JSON":                      {"{not json", true},
		"a list":                       {"[1]", true},
		"null":                         {"null", true},
		"number reason":                {closeDebtTestRow("a.md", "", `"reason":5`), true},
		"null reason":                  {closeDebtTestRow("a.md", "", `"reason":null`), false},
		"number reason on a discharge": {closeDebtTestRow("a.md", "", `"reason":5`, `"closes_owed":["OWED-X"]`), false},
		"number id":                    {closeDebtTestRow("a.md", "x", `"owed":{"id":7}`), true},
		"zero id":                      {closeDebtTestRow("a.md", "x", `"owed":{"id":0}`), false},
		"list id":                      {closeDebtTestRow("a.md", "x", `"owed":{"id":["OWED-X"]}`), true},
		"number closes_when":           {closeDebtTestRow("a.md", "x", `"owed":{"id":"OWED-X","closes_when":5}`), true},
		"null closes_when":             {closeDebtTestRow("a.md", "x", `"owed":{"id":"OWED-X","closes_when":null}`), false},
		"an object in closes_owed":     {closeDebtTestRow("a.md", "x", `"closes_owed":[{}]`), true},
		"null entry on a debt":         {closeDebtTestRow("a.md", "x", `"entry":null`, `"owed":{"id":"OWED-X"}`), true},
		"null entry on owed prose":     {closeDebtTestRow("a.md", still, `"entry":null`), true},
		"null entry on plain prose":    {closeDebtTestRow("a.md", "x", `"entry":null`), false},
		"number entry":                 {closeDebtTestRow("a.md", "x", `"entry":5`), true},
		"null instant on a debt":       {closeDebtTestRow("a.md", "x", `"recorded_utc":null`, `"owed":{"id":"OWED-X"}`), true},
		"null instant on prose":        {closeDebtTestRow("a.md", "x", `"recorded_utc":null`), false},
		"number instant":               {closeDebtTestRow("a.md", "x", `"recorded_utc":99999999999`), true},
		"list clause on a ruling":      {closeDebtTestRow("a.md", "x", `"clause":[]`, `"verdict":"contradicts-core"`), true},
		"list clause nobody reads":     {closeDebtTestRow("a.md", "x", `"clause":[]`), false},
		"number verdict":               {closeDebtTestRow("a.md", "x", `"verdict":5`), false},
		"withdraws of another type":    {closeDebtTestRow("a.md", "x", `"withdraws":5`), false},
	} {
		rep := closeDebtTestReport(t, c.row, good)
		wantRows, wantBad := 2, 0
		if c.bad {
			wantRows, wantBad = 1, 1
		}
		if rep.Malformed != wantBad || rep.Rows != wantRows || !strings.HasSuffix(closeDebtTestNames(rep), "good.md") {
			t.Errorf("%s: malformed %d, rows %d, undeclared %q", name, rep.Malformed, rep.Rows, closeDebtTestNames(rep))
		}
	}
	// Nothing a malformed row says is believed: it closes no debt.
	rep := closeDebtTestReport(t, closeDebtTestRow("a.md", "x", `"owed":{"id":"OWED-A"}`),
		closeDebtTestRow("b.md", "x", `"entry":5`, `"closes_owed":["OWED-A"]`))
	if closeDebtTestOpen(rep) != "OWED-A" || rep.Malformed != 1 {
		t.Errorf("a malformed row closed a debt: %+v", rep)
	}
}

func TestCloseDebtWithdrawals(t *testing.T) {
	const still = "The split is still deferred."
	at := func(s string) string { return `"recorded_utc":"2026-08-06T` + s + `Z"` }
	names := func(s string) string { return `"withdraws":["2026-08-06T` + s + `Z"]` }
	rep := closeDebtTestReport(t,
		closeDebtTestRow("gone.md", still, at("10:00:00")),
		closeDebtTestRow("gone.md", still, at("10:00:00"), `"clause":"LC-E19"`),
		closeDebtTestRow("gone.md", still, at("10:30:00"), names("10:00:00")), // its own prose is still read
		closeDebtTestRow("other.md", still, at("10:00:00")),
		closeDebtTestRow("ghost.md", still, at("10:00:00")),
		closeDebtTestRow("ghost.md", "x", at("11:00:00"), names("10:00:01")),
		closeDebtTestRow("fwd.md", "x", at("10:00:00"), names("11:00:00")),
		closeDebtTestRow("fwd.md", still, at("11:00:00")),
		closeDebtTestRow("self.md", still, at("10:00:00"), names("10:00:00")),
		closeDebtTestRow("str.md", "x", at("10:00:00"), `"withdraws":"it's"`),
		closeDebtTestRow("mix.md", "x", at("10:00:00"), `"withdraws":["`+strings.Repeat("\u00e9", 80)+`",5]`),
		closeDebtTestRow("null.md", "x", at("10:00:00"), `"withdraws":null`),
		closeDebtTestRow("none.md", still, at("10:00:00"), `"withdraws":[]`),
		closeDebtTestRow("owed.md", "x", at("10:00:00"), `"owed":{"id":"OWED-W"}`),
		closeDebtTestRow("owed.md", "x", at("11:00:00"), names("10:00:00")),
	)
	if got, want := closeDebtTestNames(rep), "gone.md other.md ghost.md fwd.md self.md none.md"; got != want {
		t.Errorf("undeclared %q, want %q", got, want)
	}
	if len(rep.Undeclared) == 0 || rep.Undeclared[0].UTC != "2026-08-06T10:30:00Z" {
		t.Errorf("the withdrawing row lost its own prose: %+v", rep.Undeclared)
	}
	if closeDebtTestOpen(rep) != "OWED-W" {
		t.Errorf("withdrawing prose closed a declared debt: %q", closeDebtTestOpen(rep))
	}
	const none, late, typed = "no record on this entry carries that recorded_utc", "names a record at or after the withdrawing row's own instant", "not an array of recorded_utc strings"
	want := []closeDebtWithdrawal{
		{"extensions/ghost.md", "2026-08-06T11:00:00Z", "2026-08-06T10:00:01Z", none},
		{"extensions/fwd.md", "2026-08-06T10:00:00Z", "2026-08-06T11:00:00Z", late},
		{"extensions/self.md", "2026-08-06T10:00:00Z", "2026-08-06T10:00:00Z", late},
		{"extensions/str.md", "2026-08-06T10:00:00Z", `"it's"`, typed},
		{"extensions/mix.md", "2026-08-06T10:00:00Z", "['" + strings.Repeat("\u00e9", 58), typed},
		{"extensions/null.md", "2026-08-06T10:00:00Z", "None", typed},
	}
	if !reflect.DeepEqual(rep.Withdrawals, want) {
		t.Errorf("withdrawals %+v", rep.Withdrawals)
	}
}

func TestCloseDebtFuture(t *testing.T) {
	for s, want := range map[string]bool{
		"2026-10-01T00:05:00Z": false, // the allowance, to the second
		"2026-10-01T00:05:01Z": true,
		"2099-01-01T00:00:00Z": true,
		"2099-1-1t0:0:0z":      true, // written short, it is still an instant ahead
		"2099-02-30T00:00:00Z": false,
		"2099-01-01":           false,
		"2099-01-01T00:00:00":  false,
		"2099-01-01T24:00:00Z": false,
		"x2099-01-01T00:00:0Z": false,
		"":                     false,
		// digits of another script count by their value
		"\uff12\uff10\uff19\uff19-01-01T00:00:00Z":                                                   true,
		"\uff12\uff10\uff12\uff10-01-01T00:00:00Z":                                                   false,
		"\uff12\uff10\uff12\uff16-\uff11\uff10-\uff10\uff11T\uff10\uff10:\uff10\uff15:\uff10\uff10Z": false, // the allowance again
		"\uff12\uff10\uff12\uff16-\uff11\uff10-\uff10\uff11T\uff10\uff10:\uff10\uff15:\uff10\uff11Z": true,
		"2\u0660\u096f\U0001d7d7-01-01T00:00:00Z":                                                    true, // one year in four scripts
		"2\u0660\u0967\U0001d7d7-01-01T00:00:00Z":                                                    false,
		// no instant: a letter, and a number that is no decimal digit
		"2\uff2f99-01-01T00:00:00Z": false,
		"209\u00b9-01-01T00:00:00Z": false,
	} {
		rep := closeDebtTestReport(t, closeDebtTestRow("a.md", "x", `"recorded_utc":"`+s+`"`))
		if (len(rep.Future) == 1) != want || rep.Rows != 1 || rep.Malformed != 0 {
			t.Errorf("%q: %+v, rows %d, malformed %d", s, rep.Future, rep.Rows, rep.Malformed)
		}
	}
}

func TestCloseDebtUnowed(t *testing.T) {
	const core = `"verdict":"contradicts-core"`
	rep := closeDebtTestReport(t,
		closeDebtTestRow("z.md", "x", core),
		closeDebtTestRow("bare.md", "x", core),
		closeDebtTestRow("bare.md", "x", core),
		closeDebtTestRow("kept.md", "x", core),
		closeDebtTestRow("kept.md", "x", `"owed":{"id":"OWED-K"}`),
		closeDebtTestRow("clause.md", "x", core),
		closeDebtTestRow("clause.md", "x", `"clause":"LC-O15"`, `"owed":{"id":"OWED-O"}`),
		closeDebtTestRow("noid.md", "x", core, `"owed":{"what":"w"}`),
		closeDebtTestRow("null.md", "x", core, `"clause":null`, `"owed":{"id":"OWED-N"}`),
	)
	want := []closeDebtRuling{{"", "extensions/null.md"}, {"LC-E4", "extensions/bare.md"}, {"LC-E4", "extensions/clause.md"},
		{"LC-E4", "extensions/noid.md"}, {"LC-E4", "extensions/z.md"}}
	if !reflect.DeepEqual(rep.Unowed, want) {
		t.Errorf("unowed %+v", rep.Unowed)
	}
}

// closeDebtTestFull reaches every section of the report.
var closeDebtTestFull = strings.Join([]string{
	closeDebtTestRow("alpha.md", "x", `"owed":{"id":"OWED-A","what":"caf\u00e9 <&>","closes_when":"a later row names OWED-A in closes_owed"}`),
	closeDebtTestRow("prose.md", "x", `"owed":{"id":"OWED-P","closes_when":"after the pull"}`),
	closeDebtTestRow("beta.md", "Debt discharged.", `"closes_owed":"OWED-Z"`),
	closeDebtTestRow(strings.Repeat("n", 50)+".md", "The split is still deferred, a debt."),
	"{not json", "",
	closeDebtTestRow("delta.md", "x", `"recorded_utc":"2099-01-01T00:00:00Z"`),
	closeDebtTestRow("epsilon.md", "x", `"withdraws":"2026-08-01T00:00:00Z"`),
	closeDebtTestRow("zeta.md", "x", `"verdict":"contradicts-core"`),
}, "\n") + "\n"

var closeDebtTestFullText = `LAYER DEBT  register=REG  rows=7  MALFORMED=1  FUTURE=1  MISTYPED_CLOSES_OWED=1 (coerced to a list for this run; the schema says array — fix the row)

FUTURE recorded_utc (1) — later than this run by more than 300s; a later correct record sorts before it:
  delta.md                                     2099-01-01T00:00:00Z

  Append a corrected row stamped from ~date -u~; the register is append-only.

OPEN (2) — declared by a row, closed by none:
  OWED-A  [alpha.md]
      what: café <&>
      closes when: a later row names OWED-A in closes_owed
      closes by: the register join, when a later row names this id in closes_owed
      opened: 2026-08-06T00:00:00Z
  OWED-P  [prose.md]
      what: 
      closes when: after the pull
      closes by: a prose condition nothing evaluates; re-read it by hand
      opened: 2026-08-06T00:00:00Z

UNDECLARED (1) — reason prose reads like an obligation, entry declares no ~owed~:
  ` + strings.Repeat("n", 44) + ` still-additive   cues: debt,deferred

  These are the migration backlog: re-record each with an ~owed~ object so it can be
  enumerated and closed. A prose obligation is invisible to every reader but a grep.

WITHDRAWALS THAT RESOLVE TO NOTHING (1) — honoured by no arm; the named row is still read:
  epsilon.md                                   2026-08-06T00:00:00Z  withdraws '2026-08-01T00:00:00Z' — not an array of recorded_utc strings

  ~withdraws~ names the ~recorded_utc~ of an EARLIER record on the SAME entry. Append a
  corrected row; the register is append-only, so the bad value cannot be edited away.

CONTRADICTS-CORE WITHOUT AN ~owed~ (1) — a ruling nothing will surface again:
  LC-E4            extensions/zeta.md
` + strings.ReplaceAll(closeDebtRulingNote, "`", "~") + "\n"

const closeDebtTestEmptyText = `LAYER DEBT  register=REG  rows=0

OPEN (0) — no row declares an undischarged ~owed~ object.

UNDECLARED (0) — no row's prose reads like an undeclared obligation.

CONTRADICTS-CORE WITHOUT AN ~owed~ (0) — every contradicts-core entry declares its debt.
`

func closeDebtTestWrite(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// What is found is printed, in both forms alike, and is neither an exit nor a finding.
func TestCloseLayerDebt(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.World(t, basetest.In("sub"))
	closeDebtTestWrite(t, filepath.Join(w.Cwd, "reg.jsonl"), closeDebtTestFull)
	res := closeCallOwn(w, CloseLayerDebt, "--register", "./reg.jsonl")
	want := strings.ReplaceAll(strings.Replace(closeDebtTestFullText, "=REG", "=./reg.jsonl", 1), "~", "`")
	if res.Exit != 0 || res.Status != "" || res.Findings != nil || len(res.PrintedErr) != 0 || string(res.Printed) != want {
		t.Errorf("exit %d %q %v %s\n%s", res.Exit, res.Status, res.Findings, res.PrintedErr, res.Printed)
	}
	res = closeCallOwn(w, CloseLayerDebt, "--json", "--register", "reg.jsonl")
	var doc closeDebtReport
	if err := json.Unmarshal(res.Printed, &doc); err != nil || res.Exit != 0 || res.Findings != nil {
		t.Fatalf("exit %d, %v:\n%s", res.Exit, err, res.Printed)
	}
	if text := closeDebtText(doc, "./reg.jsonl"); text != want {
		t.Errorf("the JSON holds other rows than the text:\n%s", text)
	}
	if s := string(res.Printed); !strings.HasPrefix(s, "{\n \"open\": [\n  {\n   \"id\": \"OWED-A\",\n   \"what\": \"caf\\u00e9 <&>\",\n") || !strings.HasSuffix(s, "}\n") {
		t.Errorf("JSON form:\n%s", s)
	}
}

func TestCloseLayerDebtEmpty(t *testing.T) {
	basetest.Beside(t)
	for _, opts := range [][]basetest.Option{nil, {basetest.Installed()}, {basetest.In("sub")}} {
		w, _ := basetest.World(t, opts...)
		p := record.CloseRegisterPath(w)
		// No register: refused, whatever the form asked for, and nothing on standard output.
		for _, args := range [][]string{nil, {"--json"}, {"--register", ""}, {"--register", "none.jsonl"}, {"--register", w.Root}} {
			res := closeCallOwn(w, CloseLayerDebt, args...)
			if res.Exit != 2 || len(res.Printed) != 0 || !strings.Contains(string(res.PrintedErr), "not zero open debts") {
				t.Errorf("%q: exit %d, %q, %q", args, res.Exit, res.Printed, res.PrintedErr)
			}
		}
		closeDebtTestWrite(t, p, "")
		res := closeCallOwn(w, CloseLayerDebt)
		if want := strings.ReplaceAll(strings.Replace(closeDebtTestEmptyText, "=REG", "="+p, 1), "~", "`"); res.Exit != 0 || string(res.Printed) != want {
			t.Errorf("empty register: exit %d\n%s", res.Exit, res.Printed)
		}
		if res := closeCallOwn(w, CloseLayerDebt, "--json"); !strings.Contains(string(res.Printed), "\"open\": [],\n \"undeclared\": [],") || strings.Contains(string(res.Printed), "withdrawals") {
			t.Errorf("empty register:\n%s", res.Printed)
		}
		closeDebtTestWrite(t, p, closeDebtTestRow("a.md", "debt")+"\n{\"entry\":\"\xff\"}\n")
		if res := closeCallOwn(w, CloseLayerDebt); res.Exit != 2 || len(res.Printed) != 0 || !strings.Contains(string(res.PrintedErr), "UTF-8") {
			t.Errorf("not UTF-8: exit %d, %q", res.Exit, res.PrintedErr)
		}
	}
}

func TestCloseReportUsage(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.World(t)
	for _, c := range []struct {
		run  func(base.World, []string) base.Result
		flag string
		verb string
	}{{CloseLayerDebt, "--register", CloseLayerDebtVerb}, {CloseUpstreamRouting, "--backlog", CloseUpstreamRoutingVerb}} {
		for _, args := range [][]string{{c.flag}, {"--json", c.flag}, {"-h"}, {"--help"}, {""}, {"x"}, {c.flag + "=x"}, {"--json", "--bogus"}} {
			res := closeCallOwn(w, c.run, args...)
			if res.Exit != 2 || len(res.Printed) != 0 || !strings.HasPrefix(string(res.PrintedErr), "usage: "+c.verb) {
				t.Errorf("%s %q: exit %d, %q", c.verb, args, res.Exit, res.PrintedErr)
			}
		}
	}
	if p, j, ok := closeDebtArgs([]string{"--register", "a", "--register", "--json"}, "--register"); p != "--json" || j || !ok {
		t.Errorf("the flag takes the next argument, the last one wins: %q %v %v", p, j, ok)
	}
}
