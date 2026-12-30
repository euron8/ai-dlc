package gate

import (
	"os"
	"reflect"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/checks"
	"ai-dlc/internal/record"
)

// Must-not 28: the text a digest is made of.
func TestTransitionEntry(t *testing.T) {
	for name, c := range map[string]struct{ text, want string }{
		"to the next heading":        {"# P\n## A b\none\n### C\ntwo\n", "## A b\none\n"},
		"of level three":             {"### A b\none\n## C\n", "### A b\none\n"},
		"to the end, no line end":    {"## A b\none", "## A b\none\n"},
		"carriage returns":           {"## A b\r\none\r\n", "## A b\none\n"},
		"spaces at line ends":        {"## A b \t\none \v\f\n\n two\n", "## A b\none\n\n two\n"},
		"empty lines at the end":     {"## A b\none\n\n \t\n## C\n", "## A b\none\n"},
		"the heading alone":          {"## A b\n\n", "## A b\n"},
		"over a level one or four":   {"## A b\n# x\n#### y\n##z\n", "## A b\n# x\n#### y\n##z\n"},
		"to a heading of no text":    {"## A b\none\n## \ntwo\n", "## A b\none\n"},
		"a no-break space stays":     {"## A b\none\u00a0\n", "## A b\none\u00a0\n"},
		"bytes that are no text":     {"## A b\n\xff\xfe\n", "## A b\n\xff\xfe\n"},
		"the heading twice":          {"## A b\none\n### A b\none\n", ""},
		"no such heading":            {"## A bc\none\n A b\n## a b\n", ""},
		"a space before the heading": {"##  A b\n", ""},
		"a NUL":                      {"## A b\n\x00\n", ""},
		"an empty file":              {"", ""},
	} {
		if got := transitionEntry([]byte(c.text), "A b"); got != c.want {
			t.Errorf("%s: %q", name, got)
		}
	}
}

func TestTransitionDigest(t *testing.T) {
	b := newTransitionBed(t)
	// Git's own name for these bytes, asked without the function under test.
	put(t, b.w, "entry", "## A b\none\n")
	want := git(t, b.w, b.w.Root, "hash-object", "--no-filters", "entry")
	got, err := transitionDigestOf(b.w, transitionEntry([]byte("# P\n\n## A b  \r\none\t\n\n\n### C\n"), "A b"))
	if err != nil || got != want {
		t.Errorf("%q %v, want %q", got, err, want)
	}
	if got, err := transitionDigestOf(b.w, ""); got != "" || err != nil {
		t.Errorf("no entry: %q %v", got, err)
	}
	b.gitFails("hash-object")
	if _, err := transitionDigestOf(b.w, "x\n"); err == nil {
		t.Error("git that fails gives a digest")
	}
}

func TestTransitionViolations(t *testing.T) {
	headings, loose := transitionViolations("k1\tcite\tB  x\nk2\tshard\t-\nk3\tcite\tA\nk4\tcite\tB  x\nk5\tcover\t-\nbroken")
	if !reflect.DeepEqual(headings, []string{"B  x", "A"}) || !reflect.DeepEqual(loose, []string{"k2", "k5", "broken"}) {
		t.Errorf("%q %q", headings, loose)
	}
}

func TestTransitionLedgerOf(t *testing.T) {
	r := func(exit int, status, outcome string) ruleRun {
		return ruleRun{Result: base.Result{Exit: exit, Status: status, Values: map[string]string{"outcome": outcome}}}
	}
	for name, c := range map[string]struct {
		r    ruleRun
		want transitionLedger
	}{
		"pass":                  {r(0, "", checks.SpawnOutcomePass), ledgerPass},
		"no pin":                {r(0, "", checks.SpawnOutcomeNoPin), ledgerPass},
		"exit 0 of no outcome":  {r(0, "", ""), ledgerCannot},
		"a skip that says pass": {r(0, "SKIP", checks.SpawnOutcomePass), ledgerCannot},
		"pre-ledger":            {r(0, "SKIP", checks.SpawnOutcomePreLedger), ledgerNothing},
		"no role":               {r(0, "SKIP", checks.SpawnOutcomeNoRole), ledgerNothing},
		"recorded":              {r(1, "", checks.SpawnOutcomeRecorded), ledgerRecorded},
		"recorded at exit 0":    {r(0, "", checks.SpawnOutcomeRecorded), ledgerCannot},
		"findings":              {r(1, "", checks.SpawnOutcomeFindings), ledgerFindings},
		"exit 2":                {r(2, "", checks.SpawnOutcomeRecorded), ledgerCannot},
		"a panic":               {ruleRun{Panic: "x", Result: base.Result{Values: map[string]string{"outcome": "pass"}}}, ledgerCannot},
	} {
		if got := transitionLedgerOf(c.r); got != c.want {
			t.Errorf("%s: %d", name, got)
		}
	}
}

// Must-not 28: a waiver stands only by a gate 3 of the sprint that recorded it with this digest and was closed.
func TestTransitionStanding(t *testing.T) {
	three := func(nonce string, lines ...string) (p record.GatePlan) {
		p.Nonce = nonce
		for _, l := range lines {
			p.Add(record.GatePlanWaiver, l)
		}
		return p
	}
	s := transitionStandingOf([]record.GatePlan{three("n1", "A digest=aa ", "B"), three("n2", "C digest=cc"), three("", "D digest=dd")},
		[]record.GatePlan{{Nonce: "n1"}, {Nonce: ""}})
	for _, c := range []struct {
		heading, digest string
		want            bool
	}{{"A", "aa", true}, {"A", "ab", false}, {"A", "", false}, {"B", "", false}, {"C", "cc", false}, {"D", "dd", false}} {
		if s.has(c.heading, c.digest) != c.want {
			t.Errorf("%s %s", c.heading, c.digest)
		}
	}
}

// transitionSpawnSays puts an answer in place of the spawn-ledger rule.
func transitionSpawnSays(t *testing.T, res base.Result, says string) *[]string {
	t.Helper()
	var got []string
	was := transitionSpawn
	basetest.Alone(t)
	t.Cleanup(func() { transitionSpawn = was })
	transitionSpawn = func(w base.World, args []string) base.Result {
		got = args
		_, _ = w.Stdout.Write([]byte(says))
		return res
	}
	return &got
}

func transitionFound(outcome string, rows ...string) base.Result {
	return base.Result{Exit: 1, Values: map[string]string{"outcome": outcome, "violation-rows": strings.Join(rows, "\n")}}
}

// Check 22 from the rule's answer to row 22, the plan and the close that reads both.
func TestTransitionWaivers(t *testing.T) {
	b := newTransitionBed(t)
	b.ready()
	transitionRules[checks.SuppressVerb] = func(base.World, []string) base.Result { return base.Result{} }
	row22 := func(nonce string) string {
		rows, err := record.CheckpointRows(b.w, nonce)
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range rows {
			if r.ID == "22" {
				return r.Verdict + " " + r.Note
			}
		}
		return ""
	}
	args := transitionSpawnSays(t, transitionFound(checks.SpawnOutcomeFindings, "k1\tcite\t-", "k2\tcite\tE"), "VIOLATION\tk1\n")
	b.stops("a violation no entry names", 1, []string{"REFUSED check-22", "names k1 in "}, b.threeArgs("1")...)
	if strings.Contains(strings.Join(*args, " "), "--escalations") {
		t.Errorf("asked with entries there are none of: %q", *args)
	}
	transitionSpawnSays(t, transitionFound(checks.SpawnOutcomeRecorded), "RECORDED: x\n")
	b.stops("recorded, and nothing named", 2, []string{"COULD NOT RUN check-22"}, b.threeArgs("1")...)
	transitionSpawnSays(t, base.Result{Exit: 2}, "")
	b.stops("a rule that cannot run", 2, []string{"COULD NOT RUN check-22"}, b.threeArgs("1")...)
	transitionSpawnSays(t, base.Result{Values: map[string]string{"outcome": checks.SpawnOutcomePass}}, "OK\n")
	if q := b.pass(b.threeArgs("1")...); !strings.HasPrefix(row22(q.Nonce), record.CheckpointPass+" ") || len(q.All("check22-waiver")) > 0 {
		t.Errorf("a pass: row 22 is %q, %+v", row22(q.Nonce), q)
	}
	transitionSpawnSays(t, base.Result{Status: "SKIP", Reason: "pre-adoption", Values: map[string]string{"outcome": "pre-ledger"}}, "PRE-LEDGER: none\nCOUNTS: 0\n")
	p := b.pass(b.threeArgs("1")...)
	if got := row22(p.Nonce); got != "SKIP reason=pre-ledger PRE-LEDGER: none" {
		t.Errorf("row 22 is %q", got)
	}
	transitionHas(t, "pre-ledger", p.All("gate-log"), "Check 22 SKIP: PRE-LEDGER: none")
	transitionHas(t, "pre-ledger", p.All("gate-log"), "Check 22 COUNTS: 0")

	put(t, b.w, pendingFile, "## S7 E one\ntext\n### S7 F\nmore\n")
	transitionSpawnSays(t, transitionFound(checks.SpawnOutcomeRecorded, "k1\tcite\tS7 E one", "k2\tcite\t-"), "RECORDED: x\n")
	b.stops("recorded, and one that no entry names", 2, []string{"COULD NOT RUN check-22"}, b.threeArgs("1")...)
	args = transitionSpawnSays(t, transitionFound(checks.SpawnOutcomeRecorded, "k1\tcite\tS7 E one", "k2\tcite\tS7 F"), "RECORDED: every one\n")
	run := func(pass, nonce string) record.GatePlan {
		t.Helper()
		b.nonce = nonce
		return b.pass(b.threeArgs(pass)...)
	}
	p = run("2", transitionNonce)
	if !strings.Contains(strings.Join(*args, " "), "--escalations "+pendingFile) {
		t.Errorf("asked without the entries: %q", *args)
	}
	if got := row22(p.Nonce); got != "SKIP reason=new-waiver S7 E one ; S7 F" {
		t.Errorf("a new waiver: row 22 is %q", got)
	}
	if logs := "\n" + strings.Join(p.All("gate-log"), "\n") + "\n"; !strings.Contains(logs, "\nCheck 22 RECORDED: every one\n") {
		t.Errorf("the line of recorded violations is not as it should be: %q", logs)
	}
	digest, _ := transitionDigestOf(b.w, "## S7 E one\ntext\n")
	if w := p.All("check22-waiver"); len(w) != 2 || w[0] != "S7 E one digest="+digest {
		t.Errorf("waivers %q", w)
	}
	p = run("3", transitionLater)
	if got := row22(p.Nonce); got != "SKIP reason=new-waiver S7 E one ; S7 F" {
		t.Errorf("a gate 3 that was not closed: row 22 is %q", got)
	}

	// The adjudicator waives it; a PASS does not.
	b.records(transitionLater, "26", record.CheckpointPass)
	verdict := func(rows string) {
		b.put(record.AdjudVerdictPath(b.w, transitionLater), `{"gate_series_id":"implementation-story1x1-s7-x","verdicts":[`+rows+`]}`)
	}
	b.stops("no verdict", 1, []string{"does not waive them: it is not there"}, b.args("close", "1")...)
	verdict(`{"check_id":"22r","verdict":"PASS"}`)
	b.stops("a PASS", 1, []string{"reads 'PASS'"}, b.args("close", "1")...)
	verdict(`{"check_id":"22r","verdict":"FAIL_WAIVED","waiver_id":"G"}`)
	b.stops("another heading", 1, []string{"is no heading gate 3 recorded"}, b.args("close", "1")...)
	b.put(record.AdjudVerdictPath(b.w, transitionLater), "{")
	b.stops("a verdict cut short", 2, []string{"COULD NOT RUN close"}, b.args("close", "1")...)
	verdict(`{"check_id":"22r","verdict":"FAIL\u005fWAIVED","waiver_id":"S7 F"}`)
	b.stops("the word written with an escape", 1, []string{"not waived by the adjudication's own rule"}, b.args("close", "1")...)
	verdict(`{"check_id":"22","verdict":"FAIL"},{"check_id":"22r","verdict":"FAIL_WAIVED","waiver_id":"S7 F "}`)
	b.pass(b.args("close", "1")...)

	// The entries stand now, at any later pass, until one of them is edited.
	const third = "implementation-20300102T050405Z"
	p = run("4", third)
	if got := row22(third); got != "WAIVED S7 E one ; S7 F" {
		t.Errorf("a standing waiver: row 22 is %q", got)
	}
	b.records(third, "26", record.CheckpointPass)
	if q := b.pass(b.args("close", "1")...); len(q.All("check22")) != 1 || q.Nonce != third {
		t.Errorf("close at a standing waiver: %+v", q)
	}
	put(t, b.w, pendingFile, "## S7 E one\ntext \n\n### S7 F\nmore!\n")
	const fourth = "implementation-20300102T060405Z"
	run("5", fourth)
	if got := row22(fourth); got != "SKIP reason=new-waiver S7 F" {
		t.Errorf("an edited entry: row 22 is %q", got)
	}
	// Put aside under another nonce than its own, which is a closed one.
	edited, _ := transitionDigestOf(b.w, "### S7 F\nmore!\n")
	odd := b.three("9-9-g3-p2", b.sha, third, "check22-waiver: S7 F digest="+edited+"\n")
	if err := os.Rename(odd, odd+"."+fourth); err != nil {
		t.Fatal(err)
	}
	const fifth = "implementation-20300102T070405Z"
	run("6", fifth)
	if got := row22(fifth); got != "SKIP reason=new-waiver S7 F" {
		t.Errorf("an aside of another nonce: row 22 is %q", got)
	}
	b.put(b.path("9-9-g3-p1"), "sha: cut")
	b.stops("another story's damaged plan", 2, []string{"COULD NOT RUN check-22", "cut short"}, b.threeArgs("6")...)
	os.Remove(b.path("9-9-g3-p1"))
	mend := b.gitFails("hash-object")
	b.stops("git that gives no digest", 2, []string{"COULD NOT RUN check-22"}, b.threeArgs("6")...)
	mend()
}
