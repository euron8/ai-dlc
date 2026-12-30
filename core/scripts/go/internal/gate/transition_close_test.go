package gate

import (
	"os"
	"strings"
	"testing"

	"ai-dlc/internal/record"
)

func TestTransitionSeries(t *testing.T) {
	for index, want := range map[string]string{"2-1.B-": "implementation-story2x1xb-s7-", "A": "implementation-storya-s7-", "a_b": "implementation-storya_b-s7-", "_": "", "7._-": "implementation-story7-s7-"} {
		if got := transitionSeries(index, "7"); got != want {
			t.Errorf("%s: %q", index, got)
		}
	}
	v := func(stem, id string) record.AdjudVerdict {
		return record.AdjudVerdict{Stem: stem, GateSeriesID: record.AdjudTextValue(id)}
	}
	for name, c := range map[string]struct {
		files     []record.AdjudVerdict
		nonce     string
		storyless bool
	}{
		"none":                        {nil, "", false},
		"the story's newest":          {[]record.AdjudVerdict{v("n3", "implementation-story1x1-s7-b"), v("n1", "implementation-story1x1-s7-a")}, "n3", false},
		"over a newer one of no name": {[]record.AdjudVerdict{v("n1", "implementation-story1x1-s7-a"), v("n9", "implementation-s7-20300102T030405Z")}, "n1", false},
		"of no name":                  {[]record.AdjudVerdict{v("n8", "implementation-s7-20300102T030405Z"), v("n9", "implementation-s7-20300102T030405Z")}, "n9", true},
		"of no name, not exact":       {[]record.AdjudVerdict{v("n8", "implementation-s7-20300102T030405Zx"), v("n9", "ximplementation-s7-20300102T030405Z")}, "", false},
		"another sprint":              {[]record.AdjudVerdict{v("n1", "implementation-story1x1-s77-a"), v("n2", "implementation-s17-20300102T030405Z")}, "", false},
		"another story":               {[]record.AdjudVerdict{v("n1", "implementation-story1x10-s7-a")}, "", false},
		"a series of no text":         {[]record.AdjudVerdict{{Stem: "n1"}}, "", false},
	} {
		if nonce, storyless := transitionLiveVerdict(c.files, "1-1", "7"); nonce != c.nonce || storyless != c.storyless {
			t.Errorf("%s: %q %v", name, nonce, storyless)
		}
	}
}

func TestTransitionWaivedRows(t *testing.T) {
	row := func(id, verdict, waiver string) record.AdjudVerdictRow {
		return record.AdjudVerdictRow{CheckID: record.AdjudTextValue(id), Verdict: record.AdjudTextValue(verdict), WaiverID: record.AdjudTextValue(waiver)}
	}
	escaped := row("22r", "FAIL_WAIVED", "S7 A")
	escaped.Verdict.Raw = []byte(`"FAIL\u005fWAIVED"`)
	for name, c := range map[string]struct {
		rows []record.AdjudVerdictRow
		ok   bool
	}{
		"waived":                {[]record.AdjudVerdictRow{row("22r", "FAIL_WAIVED", "S7 A \n")}, true},
		"waived at 22":          {[]record.AdjudVerdictRow{row("22", "FAIL_WAIVED", "S7 A")}, true},
		"22r over 22":           {[]record.AdjudVerdictRow{row("22", "FAIL_WAIVED", "S7 A"), row("22r", "PASS", "")}, false},
		"two rows":              {[]record.AdjudVerdictRow{row("22r", "FAIL_WAIVED", "S7 A"), row("22r", "FAIL_WAIVED", "S7 A")}, false},
		"none":                  {nil, false},
		"a PASS that names one": {[]record.AdjudVerdictRow{row("22r", "PASS", "S7 A")}, false},
		"no heading":            {[]record.AdjudVerdictRow{row("22r", "FAIL_WAIVED", " ")}, false},
		"another":               {[]record.AdjudVerdictRow{row("22r", "FAIL_WAIVED", "S7 a")}, false},
		"a wide space behind":   {[]record.AdjudVerdictRow{row("22r", "FAIL_WAIVED", "S7 A\u00a0")}, false},
		"the word escaped":      {[]record.AdjudVerdictRow{escaped}, false},
		"another sprint's":      {[]record.AdjudVerdictRow{row("22r", "FAIL_WAIVED", "S70 A")}, false},
	} {
		v := record.AdjudVerdict{GateSeriesID: record.AdjudTextValue("implementation-story1x1-s7-x"), Verdicts: c.rows}
		if why := transitionWaived(v, []string{"S7 A", "S70 A", ""}); (why == "") != c.ok {
			t.Errorf("%s: %q", name, why)
		}
	}
	var p record.GatePlan
	p.Add("gate-log", "x "+transitionRecorded)
	p.Add("gate-log", "Check 22 exit 3: x")
	p.Add("gate-log", "Check 22 SKIP: x")
	if on, _ := transitionWaivers(p); on {
		t.Error("another line reads as a recorded violation")
	}
	for _, opens := range []string{"Check 22 RECORDED", "Check 22 exit 4"} {
		one := record.GatePlan{}
		one.Add("gate-log", opens+": x")
		if on, _ := transitionWaivers(one); !on {
			t.Errorf("a line that opens with %s does not read as a recorded violation", opens)
		}
	}
	p.Add("gate-log", transitionRecorded+": x")
	for _, l := range []string{"A digest=0123456789 ", "B digest=x", "C digest=d digest=0123456789", "D"} {
		p.Add("check22-waiver", l)
	}
	if on, h := transitionWaivers(p); !on || strings.Join(h, "|") != "A|B digest=x|C digest=d|D" {
		t.Errorf("%v %q", on, h)
	}
	p.Inputs = p.Inputs[6:]
	if on, h := transitionWaivers(p); !on || len(h) != 2 {
		t.Errorf("waivers with no log line: %v %q", on, h)
	}
}

// Must-not 29: the nonce close binds to, and what its ledger has to hold.
func TestTransitionClose(t *testing.T) {
	b := newTransitionBed(t)
	b.ready()
	stops := func(name string, exit int, words ...string) {
		t.Helper()
		b.calls = nil
		b.stops(name, exit, words, b.args("close", "1")...)
		if len(b.calls) > 0 {
			t.Errorf("%s: a gate 3 was asked for", name)
		}
	}
	const newest = "implementation-20300102T080405Z"
	stops("no gate 3", 1, "REFUSED close", "names a nonce")
	verdict := func(nonce, series string) {
		b.put(record.AdjudVerdictPath(b.w, nonce), `{"gate_series_id":"`+series+`","verdicts":[]}`)
	}
	verdict(transitionLater, "implementation-s7-20300102T040405Z")
	stops("no ledger", 1, "no gate-3 ledger")
	b.records(transitionLater, "26", record.CheckpointPass)
	if p := b.pass(b.args("close", "1")...); p.Nonce != transitionLater || len(p.All("gate3-scope")) != 1 || p.Route != "close 26 PASS" || p.Gate != "close" {
		t.Errorf("a gate 3 of no story: %+v", p)
	}
	verdict(transitionNonce, "implementation-story1x1-s7-x")
	b.records(transitionNonce, "26", record.CheckpointFail)
	stops("the story's own, failed", 1, "no '26 PASS' row", transitionNonce)
	b.records(transitionNonce, "26", record.CheckpointPass)
	if p := b.pass(b.args("close", "1")...); p.Nonce != transitionNonce || len(p.All("gate3-scope")) > 0 {
		t.Errorf("the story's own: %+v", p)
	}
	b.put(record.AdjudVerdictPath(b.w, "implementation-20300102T010405Z"), "{")
	stops("a verdict cut short", 2, "COULD NOT RUN close")
	fs := b.w.FS
	b.w.FS = transitionFS{FS: fs, list: func(p string) error {
		if p == record.AdjudDir(b.w) {
			return os.ErrPermission
		}
		return nil
	}}
	stops("verdicts that cannot be listed", 2, "COULD NOT RUN close", "cannot be listed")
	b.w.FS = fs

	// A plan is there: the verdicts are not looked at.
	b.three("1-1-g3-p9", b.sha, transitionNonce)
	b.three("1-1-g3-p10", b.sha, newest)
	stops("the newest has no ledger", 1, "no gate-3 ledger", newest)
	b.records(newest, "4", record.CheckpointPass)
	stops("the newest has not passed", 1, "no '26 PASS' row", newest)
	b.records(newest, "26", record.CheckpointPass)
	res, stdout, _ := b.run(b.args("close", "1")...)
	if res.Exit != 0 || stdout != b.path("1-1-gclose-p1")+"\nnext: y\n" || strings.Join(b.calls, "|") != "next 7" {
		t.Errorf("exit %d, %q, %q", res.Exit, stdout, b.calls)
	}
	b.calls = nil
	res, stdout, _ = b.run(b.args("close", "1", "--transcript-dir", b.tree+"/../talk")...)
	at := strings.TrimSuffix(b.tree, "dev") + "talk"
	if res.Exit != 0 || stdout != b.path("1-1-gclose-p1")+"\nGATE3-STARTED: x\nnext: y\n" || strings.Join(b.calls, "|") != "next 7 --transcript-dir "+at {
		t.Errorf("exit %d, %q, %q", res.Exit, stdout, b.calls)
	}

	os.Rename(b.path("1-1-g3-p10"), b.path("1-1-g3-p10")+"."+newest)
	stops("the newest was armed again", 1, "wrote no plan", " 3 --pass 10 -C ")
	b.put(b.path("1-1-g3-p11"), "story: 1-1\nsha: "+b.sha+"\n")
	stops("the newest names no nonce", 1, "names no nonce")
	b.put(b.path("1-1-g3-p11"), "sha")
	stops("the newest is cut short", 2, "COULD NOT RUN close")
	b.three("1-1-g3-p11", b.sha, transitionNonce)
	ledger := record.CheckpointLedgerPath(b.w, transitionNonce)
	os.Remove(ledger)
	b.put(ledger+"/x", "")
	stops("a ledger that is no file", 2, "COULD NOT RUN close")
}
