package gate

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/checks"
	"ai-dlc/internal/record"
)

const (
	closeStamp  = "20300102T030000Z"
	closeTS     = "2030-01-02T03:00:00Z"
	closeStep   = "discovery.md"
	closeStory  = "docs/stories/4-1-first.md"
	closeTokens = "PASS " + "5076 tok of 12000 tok"
)

// closeFx is a project whose gate has run its first half, whose verdict passes and whose lead rows are recorded.
type closeFx struct {
	t     *testing.T
	w     base.World
	c     *basetest.Control
	gate  string
	nonce string
	run   record.GateRun
	sha   string
	// What unit C5 answers; evidence is asked once the stand-in has judged the candidate itself.
	budget, evidence func(w base.World) base.Result
	judged           int // how often the evidence rule was asked
}

// closeKept is a project closeWorld has made: where it is kept, and its run and commit.
type closeKept struct {
	root string
	run  record.GateRun
	sha  string
}

// closeMade is each project closeWorld has had made, by its gate and layout. Every test gets a copy, the first one too.
var closeMade = map[string]closeKept{}

func closeWorld(t *testing.T, gate string, opts ...basetest.Option) *closeFx {
	t.Helper()
	basetest.Alone(t) // the made projects are every test's
	w, c := basetest.World(t, opts...)
	key := fmt.Sprintf("%s %d", gate, w.Layout)
	made, ok := closeMade[key]
	if !ok {
		made = closeMake(t, gate, opts...)
		closeMade[key] = made
	}
	f := closeOver(t, w, c, gate) // after the making, whose stand-ins are the maker's
	copyTree(t, made.root, w.Root)
	f.run, f.sha = cloneRun(made.run), made.sha
	return f
}

// closeOver is a closeFx over a World, with its stand-ins in place.
func closeOver(t *testing.T, w base.World, c *basetest.Control, gate string) *closeFx {
	t.Helper()
	g, _ := Table(gate)
	f := &closeFx{t: t, w: w, c: c, gate: gate, nonce: g.Type + "-" + closeStamp}
	c.SetEnv(record.SnapshotLockTenthsEnv, "2")
	f.units()
	return f
}

// closeMake makes the project of a gate and a layout with git, in a World of its own, and keeps it.
func closeMake(t *testing.T, gate string, opts ...basetest.Option) closeKept {
	t.Helper()
	w, c := basetest.WorldToChange(t, basetest.OtherChange("made once for the process and copied without starting git, where a copy of a preparation refreshes the index"), opts...)
	f := closeOver(t, w, c, gate)
	g, _ := Table(gate)
	for _, name := range []string{"schemas/gate-adjudication-verdict.json", "schemas/harness-origin.json", "schemas/sprint-status.json", "skills/ai-dlc/enforcement-map.yaml"} {
		data, err := os.ReadFile("../../../../" + name)
		if err != nil {
			t.Fatal(err)
		}
		f.core(name, string(data))
	}
	f.core("skills/ai-dlc/steps/gate-validation.md", "# Gate\n\n<!-- CHECK_LOADED: 1 -->\n"+strings.Repeat("é", 100)+"\n<!-- CHECK_LOADED: 2 -->\nx\n")
	put(t, w, pendingFile, "")
	put(t, w, closeStory, "---\nstatus: review\n---\n# One\n")
	if err := os.MkdirAll(record.OutputDir(w), 0o755); err != nil {
		t.Fatal(err)
	}
	if r := runRule(w, record.SnapshotUpdate, []string{"--init", "route.md", "4"}); r.Result.Exit != 0 {
		t.Fatalf("snapshot: %v", r.Lines)
	}
	git(t, w, w.Root, "add", "docs")
	git(t, w, w.Root, "commit", "-q", "-m", "one")
	f.sha = git(t, w, w.Root, "rev-parse", "HEAD")

	f.run = record.GateRun{AdjudRun: record.AdjudRun{Gate: gate, GateType: g.Type, Sprint: "4", Step: closeStep, Nonce: f.nonce, TS: closeTS, Stories: []string{closeStory, "docs/stories/gone.md"}}}
	for _, r := range g.Rows {
		row := record.GateRunRow{ID: r.ID, Kind: r.Kind, Result: resPending, Examined: "-", Evidence: "-", Message: "waits"}
		switch {
		case r.Kind == KindJudgment:
			f.run.Judgment = append(f.run.Judgment, r.ID)
		case r.Kind != KindLead && r.ID != "26":
			row.Result, row.Examined, row.Evidence, row.Message = resPass, "3", "out/"+r.ID+".out:1", "3 things looked at"
		}
		if r.ID == "2a" {
			row = record.GateRunRow{ID: "2a", Kind: r.Kind, Result: resSkip, Examined: "0", Evidence: "reason=empty", Message: "no | escalation"}
		}
		f.run.Rows = append(f.run.Rows, row)
	}
	f.record()
	if err := record.CheckpointOpenGate(w, f.nonce); err != nil {
		t.Fatal(err)
	}
	f.lead("13", resPass, "")
	f.lead("H1", resSkip, "no strategy | here")
	var list []record.LookWorklistRow
	for _, id := range f.run.Judgment {
		list = append(list, record.LookWorklistRow{Check: id})
	}
	if _, err := record.LookWorklistWrite(w, f.nonce, list); err != nil {
		t.Fatal(err)
	}
	f.verdict(nil)
	return closeKept{root: keepTree(t, w.Root), run: cloneRun(f.run), sha: f.sha}
}

// units stands in for the budget rule and the evidence rule: for the close, and for the snapshot's writer, which asks
// the first by name.
func (f *closeFx) units() {
	say := func(w base.World, text string) base.Result {
		_, _ = w.Stdout.Write([]byte(text + "\n"))
		return base.Result{}
	}
	setRules(f.t, func(w base.World, verb string, args []string) base.Result {
		if verb == ruleBudget && strings.Join(args, " ") == "--only "+record.SnapshotName {
			if f.budget != nil {
				return f.budget(w)
			}
			return say(w, "ok "+strings.TrimPrefix(record.SnapshotPath(w), w.Root+"/")+" "+closeTokens)
		}
		if verb != ruleLogEvidence || len(args) != 1 {
			f.t.Errorf("a rule was asked %s %v", verb, args)
			return base.Result{Exit: 2}
		}
		f.judged++
		data, err := w.FS.ReadFile(args[0])
		if err != nil {
			f.t.Error(err)
		}
		all := record.GatelogSections(data)
		last := all[len(all)-1]
		if n := len(last.Rows); last.Nonce != f.nonce || last.Rows[n-1].Check != "14" || !strings.Contains(last.Rows[n-1].Evidence, " tok") {
			_, _ = w.Stderr.Write([]byte("FAIL no figure\n"))
			return base.Result{Exit: 1}
		}
		if f.evidence != nil {
			return f.evidence(w)
		}
		return base.Result{}
	}, ruleBudget, ruleLogEvidence)
	pass := func(base.World, []string) base.Result {
		return base.Result{Values: map[string]string{"tokens": "10", "budget": "100", "ceiling": "200", "bytes_per_token": "4"}}
	}
	for _, verb := range []string{ruleBudget, ruleConservation, "check held-stories"} {
		basetest.Stub(f.t, verb, pass)
	}
}

// core writes a file of ours at its place in the World's layout.
func (f *closeFx) core(name, text string) {
	f.t.Helper()
	at, ok := base.InLayout(f.w.Layout, "core/"+name)
	if !ok {
		f.t.Fatalf("%s has no place", name)
	}
	put(f.t, f.w, at, text)
}

func (f *closeFx) record() {
	f.t.Helper()
	if _, err := record.GateRunWrite(f.w, f.run); err != nil {
		f.t.Fatal(err)
	}
}

func (f *closeFx) lead(id, verdict, note string) {
	f.t.Helper()
	if _, _, err := record.CheckpointRecord(f.w, f.nonce, id, verdict, note); err != nil {
		f.t.Fatal(err)
	}
}

// at is a path's place under the root.
func (f *closeFx) at(path string) string { return strings.TrimPrefix(path, f.w.Root+"/") }

// verdict writes the verdict of the gate: every escalated check passes but those named, each a verdict word and,
// after a blank, a waiver.
func (f *closeFx) verdict(other map[string]string) {
	f.t.Helper()
	exp := runRule(f.w, checks.AdjudExpected, []string{f.run.GateType})
	v := record.AdjudVerdict{Verdicts: nil, VerdictsKind: record.AdjudList}
	text := func(s string) record.AdjudValue { return record.AdjudValue{Kind: record.AdjudText, Text: s} }
	v.SchemaID, v.GateType, v.GateSeriesID, v.GateNonce = text("GATE_ADJUDICATION_VERDICT v1"), text(f.run.GateType), text(f.run.GateType+"-s4-"+closeStamp), text(f.nonce)
	v.GeneratedAt, v.AdjudicatorAgentID, v.Catalog = text("2030-01-02T03:03:00Z"), text("gate-adjudicator"), text("core")
	for _, id := range linesOf(exp.Result.Values["checks"]) {
		word, waiver, _ := strings.Cut(other[id], " ")
		if word == "" {
			word = resPass
		}
		row := record.AdjudVerdictRow{IsObject: true, CheckID: text(id), Verdict: text(word), Evidence: text("seen " + id + " | at\nline 2")}
		if waiver != "" {
			row.WaiverID = text(waiver)
		}
		v.Verdicts = append(v.Verdicts, row)
	}
	put(f.t, f.w, f.at(record.AdjudVerdictPath(f.w, f.nonce)), string(record.AdjudVerdictEncode(v)))
}

// covered writes an escalation the operator authorized, and the words it was authorized with; it gives the
// arguments that let the rule find them.
func (f *closeFx) covered(head, status, target string) []string {
	f.t.Helper()
	const said = "please go on with this gate"
	put(f.t, f.w, pendingFile, "## "+head+"\n**Status:** "+status+"\n**Suppresses:** "+target+" — why\n**Expires after:** 3\n**Operator authorization:** \""+
		said+"\" 2030-01-02T02:00:00Z\n\n")
	put(f.t, f.w, f.at(record.GatelogMetricsPath(f.w)), "")
	line, _ := json.Marshal(map[string]any{"type": "user", "timestamp": "2030-01-02T02:00:05Z", "message": map[string]any{"role": "user", "content": said}})
	put(f.t, f.w, "sessions/s.jsonl", string(line)+"\n")
	return []string{"--transcript-dir", "sessions"}
}

func (f *closeFx) args(more ...string) []string {
	return append([]string{"--gate", f.gate, "--nonce", f.nonce, "--sprint", "4", "--step", closeStep}, more...)
}

// close runs the close and gives what it printed on both streams.
func (f *closeFx) close(more ...string) (exit int, text string) {
	f.t.Helper()
	r := base.Call(f.w, CloseVerb, f.args(more...)...)
	return r.Exit, string(r.Printed) + string(r.PrintedErr)
}

// want runs the close and checks its exit and what it says.
func (f *closeFx) want(exit int, says string, more ...string) string {
	f.t.Helper()
	got, text := f.close(more...)
	if got != exit || !strings.Contains(text, says) {
		f.t.Errorf("exit %d, want %d saying %q:\n%s", got, exit, says, text)
	}
	return text
}

// wantNothing is want for a close that must change no file.
func (f *closeFx) wantNothing(exit int, says string, more ...string) string {
	f.t.Helper()
	before := tree(f.t, f.w)
	text := f.want(exit, says, more...)
	if after := tree(f.t, f.w); after != before {
		f.t.Errorf("%q: a file changed", says)
	}
	return text
}

func (f *closeFx) open() bool {
	f.t.Helper()
	m, err := record.CheckpointOpenNonce(f.w)
	if err != nil {
		f.t.Fatal(err)
	}
	return m.Present
}

// candidate says whether the file the evidence rule judges is there.
func (f *closeFx) candidate() bool {
	f.t.Helper()
	names, err := filepath.Glob(filepath.Dir(record.GatelogPath(f.w)) + "/.gate-log.candidate.*")
	if err != nil {
		f.t.Fatal(err)
	}
	return len(names) > 0
}

// files is every file of the project, the commit's name left out: equal for two projects whose gates ended alike.
func (f *closeFx) files() string {
	f.t.Helper()
	return strings.ReplaceAll(tree(f.t, f.w), f.sha, "<commit>")
}

func (f *closeFx) metrics() []record.GatelogMetric {
	f.t.Helper()
	rows, skipped, err := record.GatelogMetricsRead(f.w)
	if err != nil || skipped != 0 {
		f.t.Fatalf("%v, %d skipped", err, skipped)
	}
	return rows
}

func (f *closeFx) metric(id string) record.GatelogMetric {
	f.t.Helper()
	for _, m := range f.metrics() {
		if m.Check == id {
			return m
		}
	}
	f.t.Fatalf("no metrics row for %s", id)
	return record.GatelogMetric{}
}

// entry is the gate's entry read back from the log.
func (f *closeFx) entry() (s record.GatelogSection) {
	f.t.Helper()
	data, _, err := record.GatelogRead(f.w)
	if err != nil {
		f.t.Fatal(err)
	}
	n := 0
	for _, x := range record.GatelogSections(data) {
		if x.Nonce == f.nonce {
			s, n = x, n+1
		}
	}
	if n != 1 {
		f.t.Fatalf("%d entries of %s", n, f.nonce)
	}
	return s
}

func (f *closeFx) logRow(id string) record.GatelogRow {
	f.t.Helper()
	for _, r := range f.entry().Rows {
		if r.Check == id {
			return r
		}
	}
	f.t.Fatalf("no log row for %s", id)
	return record.GatelogRow{}
}

func (f *closeFx) ledger(id string) string { return f.ledgerRow(id).Verdict }

func (f *closeFx) ledgerNote(id string) string { return f.ledgerRow(id).Note }

func (f *closeFx) ledgerRow(id string) record.CheckpointRow {
	f.t.Helper()
	rows, err := record.CheckpointRows(f.w, f.nonce)
	if err != nil {
		f.t.Fatal(err)
	}
	for _, r := range rows {
		if r.ID == id {
			return r
		}
	}
	return record.CheckpointRow{}
}

var errClosePlace = errors.New("no space left")

// closeFS fails the nth call of one operation on a file whose name holds a word (the snapshot by its
// whole name, not the files its writer keeps beside it): before the call has done its
// work, or after.
type closeFS struct {
	base.FS
	op, word string
	nth      int
	after    bool
	seen     *int
}

func (s closeFS) try(op, path string, do func() error) error {
	name := filepath.Base(path)
	if op != s.op || name != s.word && (s.word == record.SnapshotName || !strings.Contains(name, s.word)) {
		return do()
	}
	if *s.seen++; *s.seen != s.nth {
		return do()
	}
	if s.after {
		if err := do(); err != nil {
			return err
		}
	}
	return errClosePlace
}

func (s closeFS) WriteFile(p string, b []byte, m uint32) error {
	return s.try("write", p, func() error { return s.FS.WriteFile(p, b, m) })
}
func (s closeFS) Append(p string, b []byte, m uint32) error {
	return s.try("append", p, func() error { return s.FS.Append(p, b, m) })
}
func (s closeFS) Remove(p string) error {
	return s.try("remove", p, func() error { return s.FS.Remove(p) })
}
func (s closeFS) ReadFile(p string) (b []byte, err error) {
	err = s.try("read", p, func() (err error) { b, err = s.FS.ReadFile(p); return err })
	return b, err
}
func (s closeFS) Stat(p string) (i base.Info, err error) {
	err = s.try("stat", p, func() (err error) { i, err = s.FS.Stat(p); return err })
	return i, err
}

// failing makes one file operation of the World fail; restore undoes it.
func (f *closeFx) failing(op, word string, nth int, after bool) (seen *int, restore func()) {
	old := f.w.FS
	seen = new(int)
	f.w.FS = closeFS{FS: old, op: op, word: word, nth: nth, after: after, seen: seen}
	return seen, func() { f.w.FS = old }
}
