package gate

import (
	"os"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/checks"
	"ai-dlc/internal/record"
	"ai-dlc/internal/steer"
)

const (
	repairedAt    = "2020-01-01T00:00:00Z" // when the suppressions below are authorized
	repairedRedAt = "2020-03-01T00:00:00Z" // the newest failing row of a suppressed check
)

// repairedEntry is an escalation entry that suppresses a check for one gate.
func repairedEntry(head, check string) string {
	return "## " + head + "\n**Status:** SUPPRESSED\n**Suppresses:** " + check + " — why\n**Expires after:** 1\n**Operator authorization:** \"go\" " + repairedAt + "\n\n"
}

// repairedRed writes two failing metrics rows of each check, which puts a suppression of one gate past its
// lifetime with the check still failing.
func repairedRed(t *testing.T, w base.World, ids ...string) {
	t.Helper()
	var rows []record.GatelogMetric
	for _, ts := range []string{"2020-02-01T00:00:00Z", repairedRedAt} {
		for _, id := range ids {
			rows = append(rows, record.GatelogMetric{V: 1, Sprint: 4, Gate: "story", Phase: "s", TS: ts, Catalog: "core", Check: id, Title: id,
				Verdict: resFail, Evidence: record.GatelogEvidence("x")})
		}
	}
	if err := record.GatelogMetricsAppend(w, rows); err != nil {
		t.Fatal(err)
	}
}

func repairedToy() GateRows {
	return armsToy(Row{ID: checkSuppressions, Kind: KindScript, Rule: checks.SuppressVerb, Args: []string{"--escalations", pendingFile}, Skips: []string{skipEmpty}},
		Row{ID: "x1", Kind: KindScript, Rule: "r"}, Row{ID: "26", Kind: KindScript})
}

var repairedRules = map[string]ruleFunc{checks.SuppressVerb: checks.Suppress, "r": armsPass("PASS")}

// repairedProject is a project of the toy gate with check 1 suppressed, past its lifetime and recorded failing.
func repairedProject(t *testing.T) base.World {
	t.Helper()
	w, _ := armsProject(t)
	w = atRoot(w, w.Root)
	put(t, w, planDir+"/s7/stories/a.md", "a\n")
	if err := os.MkdirAll(w.Root+"/"+outDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(record.OutputDir(w), 0o755); err != nil {
		t.Fatal(err)
	}
	put(t, w, pendingFile, repairedEntry("e", "1"))
	put(t, w, strings.TrimPrefix(record.GatelogMetricsPath(w), w.Root+"/"), "")
	repairedRed(t, w, "1")
	return w
}

func repairedArms(w base.World, named ...string) armsOutcome {
	ask := armsToyAsk
	ask.Repaired = named
	return armsWith(w, ask, repairedToy(), repairedRules)
}

// Without the flag the expired suppression holds the gate as it did, and a clean gate's record and lines say
// nothing of repaired checks. With it row 2t waits for close and is never passed, the record names the check, the
// ledger has no row for 2t and a line says what was set aside.
func TestArmsRepairedCheck(t *testing.T) {
	w := repairedProject(t)
	before := armsTree(t, w)
	o := repairedArms(w)
	if row, _ := o.row(checkSuppressions); o.Exit != 1 || row.Result != resFail || o.Notes != nil || armsTree(t, w) != before {
		t.Fatalf("no flag: %+v", o)
	}
	o = repairedArms(w, "1")
	row, _ := o.row(checkSuppressions)
	if o.Exit != 0 || row.Result != resPending || row.Message != "runs at close" {
		t.Fatalf("named: %d %s %+v", o.Exit, o.Why, o.Rows)
	}
	rec, err := record.GateRunRead(w, o.Nonce)
	if err != nil || !slices.Equal(rec.Repaired, []string{"1"}) || closeRecordWrong(rec, "story") != "" {
		t.Errorf("record: %v %v %q", rec.Repaired, err, closeRecordWrong(rec, "story"))
	}
	ledger, _ := record.CheckpointRows(w, o.Nonce)
	if slices.ContainsFunc(ledger, func(r record.CheckpointRow) bool { return r.ID == checkSuppressions }) || len(ledger) == 0 {
		t.Errorf("ledger: %+v", ledger)
	}
	want := "NOTE check 1: its expired suppression is set aside on --repaired. Its failing row was recorded at " + repairedRedAt +
		" by a story gate; this gate judges the stories: " + planDir + "/s7/stories/a.md"
	if lines := armsLines("toy", o, "again"); !slices.Contains(lines, want) {
		t.Errorf("no %q in\n%s", want, strings.Join(lines, "\n"))
	}

	w2 := repairedProject(t)
	put(t, w2, pendingFile, "## x\n") // a file with no suppression: a blank one skips the row
	clean := repairedArms(w2)
	if clean.Exit != 0 {
		t.Fatalf("clean: %+v", clean)
	}
	bytes, err := w2.FS.ReadFile(record.AdjudRunPath(w2, clean.Nonce))
	if row, _ := clean.row(checkSuppressions); err != nil || row.Result != resPass || strings.Contains(string(bytes), "repaired") ||
		slices.ContainsFunc(armsLines("toy", clean, "again"), func(l string) bool { return strings.HasPrefix(l, "NOTE ") }) {
		t.Errorf("clean, no flag: %+v %v\n%s", row, err, bytes)
	}
}

// Every other finding still fails row 2t: another check's expired suppression, and a suppression that is gone.
func TestArmsRepairedOtherFindings(t *testing.T) {
	w := repairedProject(t)
	put(t, w, pendingFile, repairedEntry("e", "1")+repairedEntry("f", "2"))
	repairedRed(t, w, "2")
	o := repairedArms(w, "1")
	if row, _ := o.row(checkSuppressions); o.Exit != 1 || row.Result != resFail || len(o.Notes) != 1 {
		t.Errorf("another check expired: %+v %v", o.Rows, o.Notes)
	}
	if o = repairedArms(w, "1", "2"); o.Exit != 0 || len(o.Notes) != 2 {
		t.Fatalf("both named: %+v %s", o.Rows, o.Why)
	}

	w = repairedProject(t)
	if err := record.GatelogMetricsAppend(w, []record.GatelogMetric{{V: 1, Sprint: 4, Gate: "story", Phase: "s", TS: repairedRedAt, Catalog: "core",
		Check: "3", Title: "3", Verdict: resFail, Evidence: record.GatelogEvidence(closeEvidenceVerdict)}}); err != nil {
		t.Fatal(err)
	}
	o = repairedArms(w, "1")
	if row, _ := o.row(checkSuppressions); o.Exit != 1 || row.Result != resFail {
		t.Errorf("a suppression removed: %+v", o.Rows)
	}
}

// What the flag does not take is refused with exit 2 and nothing written: a row that is no core judgment row of
// the gate, a check with no expired suppression, and a gate that cannot record a repair.
func TestArmsRepairedRefused(t *testing.T) {
	w := repairedProject(t)
	armsPutOurs(t, w, armsExtFile, armsEntry("EXT-1|"))
	if o := repairedArms(w); o.Exit != 1 {
		t.Fatalf("with the project's check: %+v", o)
	} else if _, ok := o.row("EXT-1"); !ok {
		t.Fatalf("the gate has no row of the project's check: %+v", o.Rows)
	}
	before := tree(t, w)
	for _, id := range []string{"x1", "H1", "12", "26", checkSuppressions, "EXT-1", "99"} {
		if o := repairedArms(w, "1", id); o.Exit != 2 || !strings.Contains(o.Why, "no core check that an adjudicator judges") {
			t.Errorf("%s: %d %s", id, o.Exit, o.Why)
		}
	}
	if o := repairedArms(w, "2"); o.Exit != 2 || !strings.Contains(o.Why, "no expired suppression") {
		t.Errorf("nothing expired: %d %s", o.Exit, o.Why)
	}
	three, _ := Table(GateImplementation3)
	ask := armsAsk{Gate: GateImplementation3, Sprint: "7", Step: "s.md", Repaired: []string{"1"}}
	if o := armsWith(w, ask, three, repairedRules); o.Exit != 2 || !strings.Contains(o.Why, "--repaired is not taken at implementation-g3") {
		t.Errorf("gate 3: %d %s", o.Exit, o.Why)
	}
	ask.Gate = "toy"
	if o := armsWith(w, ask, armsToy(), repairedRules); o.Exit != 2 || !strings.Contains(o.Why, "has no check 2t") {
		t.Errorf("no row 2t: %d %s", o.Exit, o.Why)
	}
	put(t, w, pendingFile, "")
	before = strings.Replace(before, pendingFile+" "+strings.ReplaceAll(repairedEntry("e", "1"), "\n", `\n`), pendingFile+" ", 1)
	if o := repairedArms(w, "1"); o.Exit != 2 {
		t.Errorf("no entry: %+v", o)
	}
	if after := tree(t, w); after != before {
		t.Errorf("a refusal wrote:\n%s", after)
	}
}

// A check 2t that cannot run is said to be so, and not to have found nothing.
func TestArmsRepairedUnreadable(t *testing.T) {
	w := repairedProject(t)
	put(t, w, strings.TrimPrefix(record.GatelogMetricsPath(w), w.Root+"/"), "no metrics row\n")
	before := tree(t, w)
	o := repairedArms(w, "1")
	if o.Exit != 2 || !strings.Contains(o.Why, "check 2t could not run") || !strings.Contains(o.Why, "no metrics row") || strings.Contains(o.Why, "no expired suppression") {
		t.Errorf("%d %s", o.Exit, o.Why)
	}
	if after := tree(t, w); after != before {
		t.Errorf("a refusal wrote:\n%s", after)
	}
}

func TestArmsRepairedFlag(t *testing.T) {
	ask, _, refused := armsFlags([]string{"--repaired", "4", "--repaired", "3", "--repaired", "4", "--story", "a", "--story", "a"})
	if refused != "" || !slices.Equal(ask.Repaired, []string{"4", "3"}) || len(ask.Stories) != 2 {
		t.Errorf("%q %v %v", refused, ask.Repaired, ask.Stories)
	}
	if _, _, refused := armsFlags([]string{"--repaired", ""}); refused == "" {
		t.Error("an empty check was taken")
	}
	w, c := armsProject(t)
	out := Transition(w, []string{"1-1", "1", "-C", ".", "--base", "b", "--sprint", "4", "--story-file", "s.md", "--repaired", "4"})
	if out.Exit != 2 || !strings.Contains(c.Stderr(), "--repaired is taken at gate 3 alone") {
		t.Errorf("gate 1 took the flag: %+v %s", out, c.Stderr())
	}
}

// A verdict shows a named check repaired by PASS alone, on evidence that does not say it was skipped, also under
// the openings of a carried row.
func TestCloseUnrepaired(t *testing.T) {
	text := func(s string) record.AdjudValue { return record.AdjudValue{Kind: record.AdjudText, Text: s} }
	const carried = "carried from story-20290101T000000Z, subjects unchanged: "
	for _, c := range []struct {
		verdict, evidence, says string
	}{
		{resPass, "seen", ""},
		{resPass, "not SKIPPED: judged", ""},
		{resPass, carried + "seen", ""},
		{resFail, "seen", "check 3 reads FAIL"},
		{resFailWaived, "seen", "check 3 reads FAIL_WAIVED"},
		{resSkip, "seen", "check 3 reads SKIP"},
		{resPass, "SKIPPED: not loaded", "was skipped"},
		{resPass, " SKIPPED: not loaded", "was skipped"},
		{resPass, carried + "SKIPPED: not loaded", "was skipped"},
		{resPass, carried + carried + "SKIPPED: not loaded", "was skipped"},
	} {
		v := record.AdjudVerdict{Verdicts: []record.AdjudVerdictRow{{CheckID: text("3"), Verdict: text(c.verdict), Evidence: text(c.evidence)},
			{CheckID: text("4"), Verdict: text(resFail), Evidence: text("not named")}}}
		got := closeUnrepaired([]string{"3"}, v)
		if (got == "") != (c.says == "") || !strings.Contains(got, c.says) {
			t.Errorf("%s %q: %q, want %q", c.verdict, c.evidence, got, c.says)
		}
	}
	if got := closeUnrepaired([]string{"9"}, record.AdjudVerdict{}); !strings.Contains(got, "no row") {
		t.Errorf("a check with no row: %q", got)
	}
}

// repairedBed is a gate opened by the verb with check 3 repaired, ready for a close: the adjudicator's verdict
// passes every check and the lead's rows are recorded. first is the flags of that run beyond gate, sprint and step.
func repairedBed(t *testing.T, gate string, first ...string) (f *closeFx) {
	t.Helper()
	f = closeWorld(t, gate)
	steps, err := os.ReadFile("../../../../skills/ai-dlc/steps/gate-validation.md")
	if err != nil {
		t.Fatal(err)
	}
	f.core("skills/ai-dlc/steps/gate-validation.md", string(steps))
	put(t, f.w, "sessions/s.jsonl", "")
	put(t, f.w, pendingFile, repairedEntry("e", "3"))
	put(t, f.w, f.at(record.GatelogMetricsPath(f.w)), "")
	repairedRed(t, f.w, "3")
	f.c.Advance(1e9)
	f.arm(append([]string{"--gate", gate, "--sprint", "4", "--step", closeStep, "--story", closeStory, "--repaired", "3"}, first...))
	return f
}

// repairedClose is repairedBed at the bug-investigation gate, whose rows ask for nothing a close does not know.
func repairedClose(t *testing.T) (f *closeFx, flags []string) {
	t.Helper()
	pass := func(w base.World, verb string, args []string) base.Result {
		_, _ = w.Stdout.Write([]byte("PASS " + verb + "\n"))
		return base.Result{}
	}
	setRules(t, pass, ruleEscalations, ruleEscalationSet, steer.VerbAudit, checks.AttestVerifyVerb)
	flags = []string{"--transcript", "sessions/s.jsonl", "--transcript-dir", "sessions"}
	return repairedBed(t, "bug-investigation", flags...), flags
}

// arm opens the gate by the verb's words and makes the closeFx that of the new nonce.
func (f *closeFx) arm(words []string) {
	f.t.Helper()
	r := base.Call(f.w, ArmsVerb, words...)
	if r.Exit != 0 {
		f.t.Fatalf("%v: %+v\n%s%s", words, r, r.Printed, r.PrintedErr)
	}
	f.nonce = r.Values["nonce"]
	run, err := record.GateRunRead(f.w, f.nonce)
	if err != nil {
		f.t.Fatal(err)
	}
	f.run = run
	for _, id := range strings.Fields(r.Values["lead_rows"]) {
		f.lead(id, resPass, "")
	}
	f.verdict(nil)
}

// metricNow is the check's metrics row that this gate wrote: the seeded failing rows stand beside it.
func (f *closeFx) metricNow(id string) record.GatelogMetric {
	f.t.Helper()
	for _, m := range f.metrics() {
		if m.Check == id && m.TS == f.run.TS {
			return m
		}
	}
	f.t.Fatalf("no metrics row for %s at %s", id, f.run.TS)
	return record.GatelogMetric{}
}

// A close that passes answers row 2t PASS with the checks in its evidence, and the next judgement of the
// suppressions is clean.
func TestCloseRepairedPasses(t *testing.T) {
	f, flags := repairedClose(t)
	judge := func() base.Result {
		return runRule(f.w, checks.Suppress, []string{"--escalations", pendingFile}).Result
	}
	if r := judge(); r.Exit != 1 {
		t.Fatalf("before the close the suppression is expired and red: %+v", r)
	}
	text := f.want(0, "close PASS", flags...)
	if !strings.Contains(text, "GATE-RESULT 2t PASS examined=- evidence=repaired=3 ") {
		t.Errorf("%s", text)
	}
	m := f.metricNow(checkSuppressions)
	if m.Verdict != resPass || string(m.Evidence) != `"repaired=3"` || f.metricNow("3").Verdict != resPass {
		t.Errorf("metrics: %+v %s", m, m.Evidence)
	}
	if f.ledger(checkSuppressions) != resPass || f.ledgerNote(checkSuppressions) != "repaired=3" {
		t.Errorf("ledger: %+v", f.ledgerRow(checkSuppressions))
	}
	if row := f.logRow(checkSuppressions); !strings.Contains(row.Evidence, "repaired=3") {
		t.Errorf("log: %+v", row)
	}
	if r := judge(); r.Exit != 0 || r.Values["suppressed"] != "1" || r.Values["gates_recorded"] == "0" {
		t.Errorf("after the close: %+v", r)
	}
}

// Anything but an exact, judged PASS stops the close with nothing written, the gate left open, and each command
// the refusal prints runs: with the check named again, and on a fresh suppression without it.
func TestCloseRepairedStops(t *testing.T) {
	f, flags := repairedClose(t)
	const said = "please go on"
	put(t, f.w, "sessions/s.jsonl", `{"type":"user","timestamp":"2030-01-02T02:00:05Z","message":{"role":"user","content":"`+said+`"}}`+"\n")
	entry := func(head, status string) string {
		return "## " + head + "\n**Status:** " + status + "\n**Suppresses:** 3 — why\n**Expires after:** 3\n**Operator authorization:** \"" + said + "\" 2030-01-02T02:00:00Z\n\n"
	}
	put(t, f.w, pendingFile, repairedEntry("e", "3")+entry("S4 over", "OVERRIDDEN"))
	f.verdict(map[string]string{"3": "FAIL_WAIVED S4 over"})
	f.wantNothing(1, "check 3 reads FAIL_WAIVED", flags...)

	// A suppression filed after arms lets the failure through the adjudication rule, and not through this close.
	fresh := entry("n", "SUPPRESSED")
	put(t, f.w, pendingFile, repairedEntry("e", "3")+fresh)
	f.verdict(map[string]string{"3": resFail})
	out := f.wantNothing(1, "check 3 reads FAIL", flags...)
	if !f.open() || strings.Contains(out, "run it again: "+Command(CloseVerb)) {
		t.Errorf("open %v:\n%s", f.open(), out)
	}

	put(t, f.w, pendingFile, repairedEntry("e", "3"))
	f.verdict(nil)
	path := f.at(record.AdjudVerdictPath(f.w, f.nonce))
	put(t, f.w, path, strings.Replace(get(t, f.w, path), "seen 3 ", "SKIPPED: not loaded ", 1))
	out = f.wantNothing(1, "check 3 was skipped", flags...)

	var typed [][]string
	at := strings.Index(out, record.LookGateRemedy)
	if at < 0 {
		t.Fatalf("no remedy in\n%s", out)
	}
	rest := out[at:]
	for {
		i := strings.Index(rest, Command(ArmsVerb)+" ")
		if i < 0 {
			break
		}
		rest = rest[i+len(Command(ArmsVerb))+1:]
		line, _, _ := strings.Cut(rest, "\n")
		line, _, _ = strings.Cut(line, " ; ")
		cut := f.w.Run(base.Cmd{Argv: []string{"bash", "-c", `printf '%s\0' ` + line}})
		typed = append(typed, strings.Split(strings.TrimSuffix(string(cut.Stdout), "\x00"), "\x00"))
	}
	if len(typed) != 2 || !slices.Contains(typed[0], "--repaired") || slices.Contains(typed[1], "--repaired") {
		t.Fatalf("%q in\n%s", typed, out)
	}
	f.c.Advance(1e9)
	f.arm(typed[0])
	if !slices.Equal(f.run.Repaired, []string{"3"}) {
		t.Errorf("the first command: %v", f.run.Repaired)
	}
	put(t, f.w, pendingFile, repairedEntry("e", "3")+fresh)
	f.c.Advance(1e9)
	f.arm(typed[1])
	if f.run.Repaired != nil {
		t.Errorf("the second command: %v", f.run.Repaired)
	}
}

// A plain FAIL with only the expired suppression ends the nonce as any sole FAIL does, and the command for the
// next pass names the repaired check.
func TestCloseRepairedSoleFail(t *testing.T) {
	f, flags := repairedClose(t)
	f.verdict(map[string]string{"3": resFail})
	out := f.want(1, Command(ArmsVerb, "--gate", "bug-investigation", "--repaired", "3", "<flags>"), flags...)
	if f.open() || !strings.Contains(out, "closed on a FAIL verdict") {
		t.Errorf("open %v:\n%s", f.open(), out)
	}
}

// A record of before the key was written closes, a PENDING row 2t without named checks stays damage, and so does
// a named check that is no core judgment row.
func TestCloseRepairedRecord(t *testing.T) {
	f := closeWorld(t, "planning")
	if closeRecordWrong(f.run, "planning") != "" || f.run.Repaired != nil {
		t.Fatalf("%q", closeRecordWrong(f.run, "planning"))
	}
	at := slices.IndexFunc(f.run.Rows, func(r record.GateRunRow) bool { return r.ID == checkSuppressions })
	passed := cloneRun(f.run)
	passed.Repaired = []string{"3"}
	if got := closeRecordWrong(passed, "planning"); !strings.Contains(got, "row 2t reads") {
		t.Errorf("a passed 2t with a named check: %q", got)
	}
	waits := cloneRun(f.run)
	waits.Rows[at].Result = resPending
	if got := closeRecordWrong(waits, "planning"); !strings.Contains(got, "row 2t reads") {
		t.Errorf("a waiting 2t with none: %q", got)
	}
	for _, id := range []string{"2t", "13", "99"} {
		waits.Repaired = []string{id}
		if got := closeRecordWrong(waits, "planning"); !strings.Contains(got, "no core judgment row") {
			t.Errorf("%s: %q", id, got)
		}
	}
	waits.Repaired = []string{"3"}
	if got := closeRecordWrong(waits, "planning"); got != "" {
		t.Errorf("named and waiting: %q", got)
	}
}

// The commands a stopped close prints run as typed once their slots are filled, at a gate whose rows ask for what
// the close does not know: every series of a planning gate is judged again, and a sprint review closed without
// --transcript-dir names the slot for it.
func TestCloseRepairedTypedSlots(t *testing.T) {
	for _, c := range []struct {
		gate         string
		first, close []string
		slots        map[string]string // the printed slot with its flag, and what is typed for it
		series       []string
	}{
		{"planning", []string{"--series", "p/a", "--series", "q/b", "--transcript", "sessions/s.jsonl", "--transcript-dir", "sessions"},
			[]string{"--transcript", "sessions/s.jsonl", "--transcript-dir", "sessions"},
			map[string]string{"--series <series>": "--series p/a --series q/b"}, []string{"p/a", "q/b"}},
		{"sprint-review", []string{"--transcript", "sessions/s.jsonl", "--transcript-dir", "sessions"},
			[]string{"--transcript", "sessions/s.jsonl"},
			map[string]string{"--transcript-dir <transcript-dir>": "--transcript-dir sessions"}, nil},
	} {
		t.Run(c.gate, func(t *testing.T) {
			g, _ := Table(c.gate)
			var verbs, judged []string
			for _, row := range g.Rows {
				if row.Kind == KindScript && !row.atClose() && !slices.Contains(verbs, row.Rule) {
					verbs = append(verbs, row.Rule)
				}
			}
			setRules(t, func(w base.World, verb string, args []string) base.Result {
				if verb == ruleConverge {
					judged = append(judged, strings.Join(args, " "))
				}
				_, _ = w.Stdout.Write([]byte("PASS " + verb + "\n"))
				return base.Result{}
			}, verbs...)
			f := repairedBed(t, c.gate, c.first...)
			path := f.at(record.AdjudVerdictPath(f.w, f.nonce))
			put(t, f.w, path, strings.Replace(get(t, f.w, path), "seen 3 ", "SKIPPED: not loaded ", 1))
			out := f.wantNothing(1, "check 3 was skipped", c.close...)
			at := strings.Index(out, record.LookGateRemedy)
			if at < 0 {
				t.Fatalf("no remedy in\n%s", out)
			}
			var lines []string
			for rest := out[at:]; ; {
				i := strings.Index(rest, Command(ArmsVerb)+" ")
				if i < 0 {
					break
				}
				rest = rest[i+len(Command(ArmsVerb))+1:]
				line, _, _ := strings.Cut(rest, "\n")
				line, _, _ = strings.Cut(line, " ; ")
				lines = append(lines, line)
			}
			if len(lines) != 2 {
				t.Fatalf("%q in\n%s", lines, out)
			}
			for _, line := range lines {
				for slot, typed := range c.slots {
					if !strings.Contains(line, slot) {
						t.Fatalf("no %s in %s", slot, line)
					}
					line = strings.Replace(line, slot, typed, 1)
				}
				if strings.Contains(line, "<") {
					t.Fatalf("a slot the close did not lack: %s", line)
				}
				cut := f.w.Run(base.Cmd{Argv: []string{"bash", "-c", `printf '%s\0' ` + line}})
				judged = nil
				f.c.Advance(1e9)
				f.arm(strings.Split(strings.TrimSuffix(string(cut.Stdout), "\x00"), "\x00"))
				if len(judged) != len(c.series) {
					t.Fatalf("%s: rounds judged %q, want %q", line, judged, c.series)
				}
				for i, s := range c.series {
					if !strings.Contains(judged[i], "--series "+s+" ") {
						t.Errorf("%s: round %d judged %q, want %s", line, i, judged[i], s)
					}
				}
			}
		})
	}
}
