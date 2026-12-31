package seal

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

const tAgent = "a0123456789abcdef"

func tState(w base.World) string { return filepath.Join(w.Root, record.OutputName) }

// tPut writes a file, making its directories.
func tPut(t *testing.T, path, text string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// tShard is a file under seal in the World's state directory.
func tShard(w base.World, name string) string {
	return filepath.Join(tState(w), tPlan, "s3", "shards", "arch-p1", name)
}

// tPath is the path a row carries for a file under the World's state directory.
func tPath(w base.World, file string) string {
	rel, err := filepath.Rel(w.Root, file)
	if err != nil {
		panic(err)
	}
	return rel
}

// tRow appends a tool row for a file with the bytes given.
func tRow(t *testing.T, w base.World, s record.ArtifactSeal) {
	t.Helper()
	if s.Root == "" {
		s.Root = w.Root
	}
	if err := record.ArtifactSealAppend(w, s); err != nil {
		t.Fatal(err)
	}
}

func tAgentRow(w base.World, file, text string) record.ArtifactSeal {
	return record.ArtifactSeal{Path: tPath(w, file), Actor: ActorAgent, AgentID: tAgent, Tool: "Write", SHA256: Sha([]byte(text))}
}

func tLedgerLines(t *testing.T, w base.World) []string {
	t.Helper()
	data, err := os.ReadFile(record.ArtifactLedgerPath(w))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.SplitAfter(string(data), "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

func tStatuses(got []FileSeal) string {
	var s []string
	for _, g := range got {
		s = append(s, g.Status)
	}
	return strings.Join(s, " ")
}

func tFault(t *testing.T, name string, err error, cause string) {
	t.Helper()
	if err == nil || CauseOf(err) != cause {
		t.Errorf("%s: want a fault of cause %s, got %v", name, cause, err)
	}
}

var bothLayouts = [][]basetest.Option{nil, {basetest.Installed()}}

func TestCheck(t *testing.T) {
	basetest.Beside(t)
	for _, opts := range bothLayouts {
		w, _ := basetest.World(t, opts...)
		state := tState(w)
		a, b, c, out := tShard(w, "a.md"), tShard(w, "b.md"), tShard(w, "c.md"), filepath.Join(state, "pipeline-notes.md")
		files := []string{a, b, c, out}

		// No state directory: no rows, every file none, and no error.
		got, err := Check(w, state, files)
		if err != nil || tStatuses(got) != "none none none none" {
			t.Fatalf("no state directory: %v %s", err, tStatuses(got))
		}
		for _, f := range []string{a, b, c, out} {
			tPut(t, f, "text of "+filepath.Base(f)+"\n")
		}
		// No ledger: the sealed files have no row; never a match.
		if got, err = Check(w, state, files); err != nil || tStatuses(got) != "none none none unsealed" {
			t.Fatalf("no ledger: %v %s", err, tStatuses(got))
		}
		// An empty ledger.
		tPut(t, record.ArtifactLedgerPath(w), "")
		if got, err = Check(w, state, files); err != nil || tStatuses(got) != "none none none unsealed" {
			t.Fatalf("an empty ledger: %v %s", err, tStatuses(got))
		}
		tRow(t, w, tAgentRow(w, a, "text of a.md\n"))
		tRow(t, w, tAgentRow(w, b, "what the agent wrote\n")) // b was rewritten since
		row := tAgentRow(w, out, "other bytes")               // a row on a file outside the set moves nothing
		tRow(t, w, row)
		got, err = Check(w, state, files)
		if err != nil || tStatuses(got) != "match mismatch none unsealed" {
			t.Fatalf("rows: %v %s", err, tStatuses(got))
		}
		if !got[0].HasRow || got[0].Text != "" || got[0].Path != tPath(w, a) || got[0].Have != Sha([]byte("text of a.md\n")) {
			t.Errorf("the match: %+v", got[0])
		}
		for _, want := range []string{"agent " + tAgent + " (Write)", Sha([]byte("what the agent wrote\n")), Sha([]byte("text of b.md\n")), "re-dispatch the adversary"} {
			if !strings.Contains(got[1].Text, want) {
				t.Errorf("the mismatch sentence lacks %q: %s", want, got[1].Text)
			}
		}
		if strings.Contains(got[1].Text, b) {
			t.Error("the sentence names the file; the caller does")
		}

		// A sanctioned edit after a mismatch: the newest row is the one compared, in file order.
		tRow(t, w, tAgentRow(w, b, "text of b.md\n"))
		if got, _ = Check(w, state, []string{b}); got[0].Status != StatusMatch {
			t.Errorf("after a newer row: %s", got[0].Status)
		}
		// Another tree's row for the same path is not this tree's seal; a row that names no tree is.
		other := tAgentRow(w, a, "another worktree's bytes")
		other.Root = "/another/tree"
		tRow(t, w, other)
		if got, _ = Check(w, state, []string{a}); got[0].Status != StatusMatch {
			t.Errorf("another tree's row was compared: %s", got[0].Status)
		}
		tPut(t, record.ArtifactLedgerPath(w), strings.Join(tLedgerLines(t, w), "")+
			`{"v":1,"kind":"content-seal","ts":"2031-01-01T00:00:00Z","path":"`+tPath(w, a)+`","actor":"session","sha256":"00"}`+"\n")
		if got, _ = Check(w, state, []string{a}); got[0].Status != StatusMismatch || !strings.Contains(got[0].Text, "top-level session") {
			t.Errorf("a row with no root: %+v", got[0])
		}
		// A missing file with a row is a mismatch, never a pass.
		os.Remove(a)
		if got, _ = Check(w, state, []string{a}); got[0].Status != StatusMismatch || !strings.Contains(got[0].Text, "<unreadable>") {
			t.Errorf("a missing file: %+v", got[0])
		}

		// NewestRow, LastToolRow, FirstToolTime read the same rows.
		if r, ok, err := NewestRow(w, state, b); err != nil || !ok || r.SHA256 != Sha([]byte("text of b.md\n")) {
			t.Errorf("NewestRow: %+v %v %v", r, ok, err)
		}
		if _, ok, _ := NewestRow(w, state, c); ok {
			t.Error("NewestRow gave a row for a file with none")
		}
		if _, ok, _ := NewestRow(w, state, out); ok {
			t.Error("NewestRow gave a row for a file outside the set")
		}
		tool, err := LastToolRow(w, state, []string{a, b, c, out})
		if err != nil || len(tool) != 4 || !tool[0].Has || tool[0].Row.Actor != ActorSession || !tool[1].Has || tool[1].Row.AgentID != tAgent || tool[2].Has || tool[3].Has {
			t.Errorf("LastToolRow: %+v %v", tool, err)
		}
		if ts, ok, err := FirstToolTime(w, state); err != nil || !ok || ts != basetest.Start.Format(time.RFC3339) {
			t.Errorf("FirstToolTime: %q %v %v", ts, ok, err)
		}
	}
}

func TestCheckLedgerFaults(t *testing.T) {
	w, _ := basetest.World(t)
	state := tState(w)
	a := tPut(t, tShard(w, "a.md"), "a\n")
	good := tSeal(tAgentRow(w, a, "a\n"))
	path := record.ArtifactLedgerPath(w)
	every := func(name, cause string) {
		t.Helper()
		_, err := Check(w, state, []string{a})
		tFault(t, name+": Check", err, cause)
		_, _, err = NewestRow(w, state, a)
		tFault(t, name+": NewestRow", err, cause)
		_, err = LastToolRow(w, state, []string{a})
		tFault(t, name+": LastToolRow", err, cause)
		_, _, err = FirstToolTime(w, state)
		tFault(t, name+": FirstToolTime", err, cause)
		_, err = ProgramRow(w, state, "merge", []string{a})
		tFault(t, name+": ProgramRow", err, cause)
		res := base.Call(w, CheckVerb, a)
		if res.Exit != 2 || res.Values["cause"] != cause || len(res.Printed) != 0 {
			t.Errorf("%s: the verb: exit %d, %v, printed %q", name, res.Exit, res.Values, res.Printed)
		}
	}
	// A line that is not JSON, among good rows that would match.
	tPut(t, path, good+"{torn\n"+good)
	every("a torn line", CauseLedger)
	// A line of valid JSON that is no object: passed over by the shell, refused here.
	tPut(t, path, good+"7\n")
	every("a bare number line", CauseLedger)
	// A blank line is no line.
	tPut(t, path, good+"\n"+good)
	if got, err := Check(w, state, []string{a}); err != nil || got[0].Status != StatusMatch {
		t.Errorf("a blank line: %v %+v", err, got)
	}
	// A directory where the ledger should be is not "no ledger".
	os.Remove(path)
	if err := os.Mkdir(path, 0o755); err != nil {
		t.Fatal(err)
	}
	every("a directory for a ledger", CauseLedger)
	os.Remove(path)
	// A ledger that cannot be read.
	if os.Geteuid() != 0 {
		tPut(t, path, good)
		if err := os.Chmod(path, 0); err != nil {
			t.Fatal(err)
		}
		every("an unreadable ledger", CauseLedger)
		os.Chmod(path, 0o644)
	}
	// A state directory of another name cannot be read through record: refused, never "no rows".
	otherName := filepath.Join(w.Root, "other-output")
	tPut(t, filepath.Join(otherName, tPlan, "s3", "shards", "p", "a.md"), "a\n")
	_, err := Check(w, otherName, []string{a})
	tFault(t, "a state directory of another name", err, CauseUsage)
	_, err = Check(w, "", []string{a})
	tFault(t, "no state directory named", err, CauseUsage)
	// A file where the state directory should be.
	w2, _ := basetest.World(t)
	tPut(t, tState(w2), "not a directory")
	_, err = Check(w2, tState(w2), []string{"x"})
	tFault(t, "a file for a state directory", err, CauseEnvironment)
}

func TestCheckSpellings(t *testing.T) {
	// The same sealed file named relative, absolute, from a subdirectory, and through a linked state directory.
	w, _ := basetest.World(t, basetest.In("src/deep"))
	real := filepath.Join(w.Root, "store", record.OutputName)
	a := tPut(t, filepath.Join(real, tPlan, "s3", "shards", "arch-p1", "a.md"), "a\n")
	b := tPut(t, filepath.Join(real, tPlan, "s3", "shards", "arch-p1", "b.md"), "changed\n")
	if err := os.Symlink(filepath.Join("store", record.OutputName), tState(w)); err != nil {
		t.Fatal(err)
	}
	// Rows as the recorder writes them: the path from the state directory's name as spelled, the root its
	// spelled parent.
	rowPath := func(name string) string { return record.OutputName + "/" + tPlan + "/s3/shards/arch-p1/" + name }
	tRow(t, w, record.ArtifactSeal{Path: rowPath("a.md"), Actor: ActorAgent, AgentID: tAgent, SHA256: Sha([]byte("a\n"))})
	tRow(t, w, record.ArtifactSeal{Path: rowPath("b.md"), Actor: ActorAgent, AgentID: tAgent, SHA256: Sha([]byte("b\n"))})
	if _, err := os.Stat(filepath.Join(real, tPlan, ".artifact-writes.jsonl")); err != nil {
		t.Fatalf("the linked ledger was not the one appended to: %v", err)
	}
	rel := func(p string) string {
		r, err := filepath.Rel(w.Cwd, p)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	for _, c := range []struct{ name, state, a, b string }{
		{"absolute, through the link", tState(w), tShard(w, "a.md"), tShard(w, "b.md")},
		{"absolute, the real files", tState(w), a, b},
		{"relative from a subdirectory", rel(tState(w)), rel(tShard(w, "a.md")), rel(b)},
		{"a trailing slash and a dot", tState(w) + "/", filepath.Dir(tShard(w, "a.md")) + "/./a.md", b},
	} {
		got, err := Check(w, c.state, []string{c.a, c.b})
		if err != nil || tStatuses(got) != "match mismatch" {
			t.Errorf("%s: %v %s", c.name, err, tStatuses(got))
		}
		if err == nil && got[0].Path != rowPath("a.md") {
			t.Errorf("%s: the path looked up is %q", c.name, got[0].Path)
		}
	}
	// The verb finds the state directory itself, from any directory.
	res := base.Call(w, CheckVerb, rel(a), b)
	if res.Exit != 1 || res.Values["row"] != StatusMismatch || len(res.Findings) != 1 || res.Findings[0].Rule != "seal" || res.Findings[0].Path != b {
		t.Errorf("the verb: %+v", res)
	}
	if want := rel(a) + "\t" + StatusMatch + "\n" + b + "\t" + StatusMismatch + "\n"; string(res.Printed) != want {
		t.Errorf("the verb printed %q", res.Printed)
	}
	// A record through the link lands in the linked ledger and reads back.
	n := len(tLedgerLines(t, w))
	if rec, err := Record(w, tState(w), "join-remediator-shards", Sha([]byte("changed\n")), rel(b)); err != nil || rec.Status != RecordAppended {
		t.Fatalf("record through the link: %+v %v", rec, err)
	}
	if got := tLedgerLines(t, w); len(got) != n+1 || !strings.Contains(got[n], `"path":"`+rowPath("b.md")+`"`) || !strings.Contains(got[n], `"root":"`+w.Root+`"`) {
		t.Errorf("the row: %v", got[n:])
	}
	if got, _ := Check(w, tState(w), []string{b}); got[0].Status != StatusMatch {
		t.Errorf("after the program's row: %s", got[0].Status)
	}
}

func TestCheckVerb(t *testing.T) {
	for _, opts := range bothLayouts {
		w, _ := basetest.World(t, opts...)
		a, c, out := tShard(w, "a.md"), tShard(w, "c.md"), filepath.Join(w.Root, "src", "x.md")
		// No state directory: exit 0, every file none (it was exit 2).
		res := base.Call(w, CheckVerb, a, out)
		if res.Exit != 0 || res.Values["row"] != StatusNone || string(res.Printed) != a+"\tnone\n"+out+"\tnone\n" {
			t.Errorf("no state directory: %+v", res)
		}
		tPut(t, a, "a\n")
		tPut(t, c, "c\n")
		tPut(t, out, "x\n")
		res = base.Call(w, CheckVerb, a, c, out)
		if res.Exit != 0 || res.Values["row"] != StatusNone || len(res.Findings) != 0 {
			t.Errorf("no ledger: %+v", res)
		}
		tRow(t, w, tAgentRow(w, a, "a\n"))
		res = base.Call(w, CheckVerb, a, c, out)
		if res.Exit != 0 || res.Values["row"] != StatusNone || string(res.Printed) != a+"\tmatch\n"+c+"\tnone\n"+out+"\tunsealed\n" {
			t.Errorf("one row: %+v %q", res, res.Printed)
		}
		if res = base.Call(w, CheckVerb, a); res.Exit != 0 || res.Values["row"] != StatusMatch {
			t.Errorf("a match alone: %+v", res)
		}
		if res = base.Call(w, CheckVerb, out); res.Exit != 0 || res.Values["row"] != "" {
			t.Errorf("an unsealed file alone: %+v", res)
		}
		tPut(t, a, "rewritten\n")
		if res = base.Call(w, CheckVerb, c, a); res.Exit != 1 || res.Values["row"] != StatusMismatch || len(res.Findings) != 1 || res.Findings[0].Path != a {
			t.Errorf("a mismatch: %+v", res)
		}
		if res = base.Call(w, CheckVerb); res.Exit != 2 || res.Values["cause"] != CauseUsage || !strings.Contains(string(res.PrintedErr), "usage: "+CheckVerb) {
			t.Errorf("no file: %+v %q", res, res.PrintedErr)
		}
		if res = base.Call(w, CheckVerb, a, ""); res.Exit != 2 || res.Values["cause"] != CauseUsage {
			t.Errorf("an empty name: %+v", res)
		}
	}
}

// tQuiet is a World that fails the test if anything is started, locked or slept on.
func tQuiet(t *testing.T, w base.World) base.World {
	w.Run = func(c base.Cmd) base.Out {
		t.Errorf("a command was started: %v", c.Argv)
		return base.Out{Exit: -1}
	}
	w.Lock = func(l base.LockSpec) (func(), error) {
		t.Errorf("a lock was taken: %s", l.Dir)
		return func() {}, nil
	}
	w.Sleep = func(time.Duration) { t.Error("a sleep") }
	return w
}

func TestRecord(t *testing.T) {
	basetest.Beside(t)
	for _, opts := range bothLayouts {
		w, _ := basetest.World(t, opts...)
		state := tState(w)
		q := tQuiet(t, w)
		a := tShard(w, "a.md")
		pass := filepath.Join(state, tPlan, "s3", "arch-adversarial-p1.md") // outside the sealed set
		sha := Sha([]byte("a\n"))

		// No state directory, then one with no planning directory: nothing is recorded and nothing is made.
		rec, err := Record(q, state, "merge", sha, a)
		if err != nil || rec.Status != RecordNotRecorded || rec.Reason == "" {
			t.Errorf("no state directory: %+v %v", rec, err)
		}
		if _, err := os.Stat(state); !os.IsNotExist(err) {
			t.Error("the state directory was made")
		}
		lone := tPut(t, filepath.Join(state, "specs", "s3", "x", "SPEC.md"), "a\n")
		if rec, err = Record(q, state, "merge", sha, lone); err != nil || rec.Status != RecordNotRecorded {
			t.Errorf("no planning directory: %+v %v", rec, err)
		}
		if _, err := os.Stat(filepath.Join(state, tPlan)); !os.IsNotExist(err) {
			t.Error("the planning directory was made")
		}

		tPut(t, a, "a\n")
		tPut(t, pass, "pass\n")
		outside := tPut(t, filepath.Join(w.Root, "src", "x.md"), "a\n")
		if rec, err = Record(q, state, "merge", sha, outside); err != nil || rec.Status != RecordNotRecorded {
			t.Errorf("a file outside the state directory: %+v %v", rec, err)
		}
		// A wrong hash, and bytes that changed after the hash was taken: no row.
		if rec, err = Record(q, state, "merge", Sha([]byte("b\n")), a); err != nil || rec.Status != RecordMoved || rec.Have != sha {
			t.Errorf("a wrong hash: %+v %v", rec, err)
		}
		tPut(t, a, "a\nand a write that landed after\n")
		if rec, err = Record(q, state, "merge", sha, a); err != nil || rec.Status != RecordMoved {
			t.Errorf("bytes changed after the hash: %+v %v", rec, err)
		}
		if rec, err = Record(q, state, "merge", sha, tShard(w, "missing.md")); err != nil || rec.Status != RecordMoved || rec.Have != "" {
			t.Errorf("a missing file: %+v %v", rec, err)
		}
		if got := tLedgerLines(t, w); len(got) != 0 {
			t.Fatalf("rows were written: %v", got)
		}
		_, err = Record(q, state, "program:merge", sha, a)
		tFault(t, "a bad program name", err, CauseUsage)
		_, err = Record(q, state, "merge", "not-hex", a)
		tFault(t, "a bad hash", err, CauseUsage)

		// The right hash: exactly one row, the line the shell wrote.
		tPut(t, a, "a\n")
		if rec, err = Record(q, state, "merge", sha, a); err != nil || rec.Status != RecordAppended {
			t.Fatalf("the right hash: %+v %v", rec, err)
		}
		want := `{"v":1,"kind":"content-seal","ts":"2030-01-02T03:04:05Z","path":"` + tPath(w, a) + `","actor":"program:merge","agent_id":"","session":"","tool":"","tool_use_id":"","transcript_path":"","root":"` + w.Root + `","sha256":"` + sha + `"}` + "\n"
		if got := tLedgerLines(t, w); len(got) != 1 || got[0] != want {
			t.Fatalf("the row:\n%v\nwant\n%s", got, want)
		}
		// Read back by the comparison.
		if got, _ := Check(w, state, []string{a}); got[0].Status != StatusMatch || got[0].Row.Actor != ProgramActor+"merge" {
			t.Errorf("read back: %+v", got[0])
		}

		// A pass file is outside the sealed set and its program row is its attestation.
		psha := Sha([]byte("pass\n"))
		if rec, err = Record(q, state, "merge", psha, pass); err != nil || rec.Status != RecordAppended {
			t.Fatalf("a pass file: %+v %v", rec, err)
		}
		att, err := ProgramRow(q, state, "merge", []string{pass, a, outside, tShard(w, "missing.md"), filepath.Dir(a)})
		if err != nil || len(att) != 5 || att[0].Status != AttestAttested || att[0].Row.SHA256 != psha || att[1].Status != AttestAttested ||
			att[2].Status != AttestNone || att[3].Status != AttestNone || att[4].Status != AttestNone {
			t.Errorf("attestation: %+v %v", att, err)
		}
		if att, _ = ProgramRow(q, state, "join", []string{pass}); att[0].Status != AttestNone {
			t.Errorf("another program's row attested: %+v", att[0])
		}
		tPut(t, pass, "pasS\n")
		if att, _ = ProgramRow(q, state, "merge", []string{pass}); att[0].Status != AttestDiffers || att[0].Row.SHA256 != psha {
			t.Errorf("one byte changed: %+v", att[0])
		}
		if got, _ := Check(w, state, []string{pass}); got[0].Status != StatusUnsealed {
			t.Errorf("a pass file was compared: %s", got[0].Status)
		}
		// A row the same program wrote in another clone attests the same bytes: no root filter.
		clone := programSeal(tPath(w, pass), "/another/clone", "merge", Sha([]byte("pasS\n")), "")
		tRow(t, w, clone)
		if att, _ = ProgramRow(q, state, "merge", []string{pass}); att[0].Status != AttestAttested {
			t.Errorf("a row from another clone: %+v", att[0])
		}

		// A recording by name, read back by the check.
		tPut(t, a, "a2\n")
		n := len(tLedgerLines(t, w))
		if rec, err = Record(q, state, "wait-for-deliverable", Sha([]byte("a2\n")), a); err != nil || rec.Status != RecordAppended || len(tLedgerLines(t, w)) != n+1 {
			t.Errorf("the right hash: %+v %v", rec, err)
		}
		if res := base.Call(w, CheckVerb, a); res.Exit != 0 || res.Values["row"] != StatusMatch {
			t.Errorf("the recorded row read back: %+v", res)
		}
		for _, args := range [][2]string{{"Merge", sha}, {"merge", "zz"}} {
			if _, err := Record(q, state, args[0], args[1], a); CauseOf(err) != CauseUsage {
				t.Errorf("%v: %v", args, err)
			}
		}
		if got := len(tLedgerLines(t, w)); got != n+1 {
			t.Errorf("%d rows after the refused calls, want %d", got, n+1)
		}
	}
}

func TestRecordTool(t *testing.T) {
	w, _ := basetest.World(t)
	state := tState(w)
	a := tShard(w, "a.md")
	tool := ToolWrite{Tool: "Write", FilePath: a, AgentID: tAgent, Session: "s1", ToolUseID: "toolu_1", TranscriptPath: "/t.jsonl"}

	// A file that does not exist leaves no row, and no directory.
	rec, err := RecordTool(w, state, tool)
	if err != nil || rec.Status != RecordNotRecorded {
		t.Errorf("a missing file: %+v %v", rec, err)
	}
	if _, err := os.Stat(state); !os.IsNotExist(err) {
		t.Error("the state directory was made for nothing")
	}
	tPut(t, a, "a\n")
	if rec, err = RecordTool(w, state, tool); err != nil || rec.Status != RecordAppended {
		t.Fatalf("an agent's write: %+v %v", rec, err)
	}
	want := `{"v":1,"kind":"content-seal","ts":"2030-01-02T03:04:05Z","path":"` + tPath(w, a) + `","actor":"agent","agent_id":"` + tAgent + `","session":"s1","tool":"Write","tool_use_id":"toolu_1","transcript_path":"/t.jsonl","root":"` + w.Root + `","sha256":"` + Sha([]byte("a\n")) + `"}` + "\n"
	if got := tLedgerLines(t, w); len(got) != 1 || got[0] != want {
		t.Fatalf("the row:\n%v\nwant\n%s", got, want)
	}
	// The session's own edit: actor session, no agent id; the path given relative to the project.
	tPut(t, a, "edited\n")
	session := ToolWrite{Tool: "Edit", FilePath: tPath(w, a), Session: "s1"}
	if rec, err = RecordTool(w, state, session); err != nil || rec.Status != RecordAppended {
		t.Fatalf("the session's edit: %+v %v", rec, err)
	}
	if got, _ := LastToolRow(w, state, []string{a}); !got[0].Has || got[0].Row.Actor != ActorSession || got[0].Row.AgentID != "" || got[0].Row.Tool != "Edit" {
		t.Errorf("the session's row: %+v", got[0])
	}
	if got, _ := Check(w, state, []string{a}); got[0].Status != StatusMatch {
		t.Errorf("the session's row read back: %s", got[0].Status)
	}
	n := len(tLedgerLines(t, w))
	// Outside the sealed set, another tool, no path, a directory: no row.
	out := tPut(t, filepath.Join(state, tPlan, "s3", "arch-adversarial-p1.md"), "x\n")
	for name, tw := range map[string]ToolWrite{
		"outside the set":       {Tool: "Write", FilePath: out},
		"outside the state dir": {Tool: "Write", FilePath: tPut(t, filepath.Join(w.Root, "src", "a.md"), "x")},
		"a shell":               {Tool: "Bash", FilePath: a},
		"no path":               {Tool: "Write"},
		"a directory":           {Tool: "Write", FilePath: filepath.Dir(a) + "/sub.md"},
	} {
		if name == "a directory" {
			os.MkdirAll(tw.FilePath, 0o755)
		}
		if rec, err = RecordTool(w, state, tw); err != nil || rec.Status != RecordNotRecorded {
			t.Errorf("%s: %+v %v", name, rec, err)
		}
	}
	if got := len(tLedgerLines(t, w)); got != n {
		t.Fatalf("%d rows, want %d", got, n)
	}
	// A sealed file in ANOTHER tree's state directory: the row goes in this ledger with that tree as its root.
	wt, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	far := tPut(t, filepath.Join(wt, record.OutputName, "specs", "s3", "slug", "SPEC.md"), "spec\n")
	if rec, err = RecordTool(w, state, ToolWrite{Tool: "MultiEdit", FilePath: far}); err != nil || rec.Status != RecordAppended {
		t.Fatalf("another tree's file: %+v %v", rec, err)
	}
	last := tLedgerLines(t, w)[n]
	if !strings.Contains(last, `"path":"`+record.OutputName+`/specs/s3/slug/SPEC.md"`) || !strings.Contains(last, `"root":"`+wt+`"`) {
		t.Errorf("another tree's row: %s", last)
	}
	// It is no seal of this tree's file of the same path.
	here := tPut(t, filepath.Join(state, "specs", "s3", "slug", "SPEC.md"), "other\n")
	if got, _ := Check(w, state, []string{here}); got[0].Status != StatusNone {
		t.Errorf("another tree's row was read as this tree's: %s", got[0].Status)
	}
	// A tool's write is recorded where no planning directory exists yet: the ledger's directory is made, as
	// the hook makes it. A program's row is not (TestRecord).
	w3, _ := basetest.World(t)
	spec := tPut(t, filepath.Join(tState(w3), "specs", "s3", "slug", "SPEC.md"), "spec\n")
	if rec, err = RecordTool(w3, tState(w3), ToolWrite{Tool: "Write", FilePath: spec}); err != nil || rec.Status != RecordAppended || len(tLedgerLines(t, w3)) != 1 {
		t.Errorf("a tool's write with no planning directory: %+v %v", rec, err)
	}
	// A state directory of another name, and a World that cannot work: an error, never a panic.
	_, err = RecordTool(w, filepath.Join(w.Root, "elsewhere"), tool)
	tFault(t, "a state directory of another name", err, CauseUsage)
	broken := w
	broken.FS = nil
	if rec, err = RecordTool(broken, state, tool); err == nil || rec.Status != "" {
		t.Errorf("a World with no file system: %+v %v", rec, err)
	}
}

// prepGit runs git in a preparation.
func prepGit(m *basetest.Making, dir string, args ...string) error {
	out := base.Git(m.World, dir, append([]string{"-c", "user.name=t", "-c", "user.email=t@example.invalid"}, args...)...)
	if out.Err != nil || out.Exit != 0 {
		return fmt.Errorf("git %v: exit %d %v: %s", args, out.Exit, out.Err, out.Stderr)
	}
	return nil
}

// prepWorktree commits in the repository at dir and adds a detached linked worktree of it, the place "wt".
func prepWorktree(m *basetest.Making, dir string) error {
	if err := prepGit(m, dir, "commit", "-q", "--allow-empty", "-m", "base"); err != nil {
		return err
	}
	return prepGit(m, dir, "worktree", "add", "-q", "--detach", m.Place("wt"))
}

// linked is a project with one commit and a detached linked worktree outside it.
var linked = basetest.Prepare(func(m *basetest.Making) error { return prepWorktree(m, m.World.Root) })

// nestedLinked is linked with a second detached worktree nested in the project.
var nestedLinked = basetest.Prepare(func(m *basetest.Making) error {
	if err := prepWorktree(m, m.World.Root); err != nil {
		return err
	}
	return prepGit(m, m.World.Root, "worktree", "add", "-q", "--detach", filepath.Join(m.World.Root, ".claude", "worktrees", "dev"))
})

// tWorktree gives a copy of linked, and the path of its linked worktree.
func tWorktree(t *testing.T) (base.World, string) {
	t.Helper()
	w, _, places := linked.Copy(t)
	return w, places["wt"]
}

func tReviewShard(wt, name string) string {
	return filepath.Join(wt, "docs", "reviews", "s3", "shards", "1-code-review-abc123def456", name)
}

func tReviewRel(name string) string { return tReview + "s3/shards/1-code-review-abc123def456/" + name }

func TestReviewShard(t *testing.T) {
	basetest.Beside(t)
	w, wt := tWorktree(t)
	const mark = seatMarker + "review code-reviewer"
	f := tPut(t, tReviewShard(wt, "f.md"), "finding\n")
	// The worktree has a stale copy of the state directory with a row that would match: it is never read.
	stale := base.World{Root: wt, Cwd: wt, FS: w.FS, Now: w.Now}
	tRow(t, stale, record.ArtifactSeal{Path: tReviewRel("f.md"), Root: wt, Actor: ActorAgent, AgentID: tAgent, SHA256: Sha([]byte("finding\n"))})

	loc, err := ReviewLocate(w, f)
	if err != nil || loc.File != f || loc.Top != wt || loc.Rel != tReviewRel("f.md") || loc.State != tState(w) {
		t.Fatalf("ReviewLocate: %+v %v", loc, err)
	}
	// No ledger in the main checkout: refused outside legacy, "no row" under it; never sound.
	ans, err := ReviewShard(w, f, false)
	if err != nil || ans.Status != ReviewRefused || !strings.Contains(ans.Text, "carries no content-seal row") {
		t.Errorf("no ledger: %+v %v", ans, err)
	}
	if ans, err = ReviewShard(w, f, true); err != nil || ans.Status != ReviewNoRow {
		t.Errorf("no ledger, legacy: %+v %v", ans, err)
	}
	// A row at another root, and a row with no root, are not this shard's.
	tRow(t, w, record.ArtifactSeal{Path: tReviewRel("f.md"), Root: w.Root, Actor: ActorAgent, AgentID: tAgent, SHA256: Sha([]byte("finding\n"))})
	tPut(t, record.ArtifactLedgerPath(w), strings.Join(tLedgerLines(t, w), "")+
		`{"v":1,"kind":"content-seal","ts":"2030-01-01T00:00:00Z","path":"`+tReviewRel("f.md")+`","actor":"agent","sha256":"`+Sha([]byte("finding\n"))+`"}`+"\n")
	if ans, err = ReviewShard(w, f, false); err != nil || ans.Status != ReviewRefused || ans.HasRow {
		t.Errorf("rows at other roots: %+v %v", ans, err)
	}
	// The recorder's row: this path, this worktree.
	tool := ToolWrite{Tool: "Write", FilePath: f, AgentID: tAgent, Session: "s1"}
	if rec, err := RecordTool(w, tState(w), tool); err != nil || rec.Status != RecordAppended {
		t.Fatalf("RecordTool on a review shard: %+v %v", rec, err)
	}
	lines := tLedgerLines(t, w)
	if last := lines[len(lines)-1]; !strings.Contains(last, `"path":"`+tReviewRel("f.md")+`"`) || !strings.Contains(last, `"root":"`+wt+`"`) ||
		!strings.HasSuffix(last, `"sha256":"`+Sha([]byte("finding\n"))+`","body_sha":"`+Sha([]byte("finding\n"))+`"}`+"\n") {
		t.Errorf("the review row: %s", last)
	}
	if ans, err = ReviewShard(w, f, false); err != nil || ans.Status != ReviewSound || ans.Place != loc || !ans.HasRow {
		t.Errorf("a sound shard: %+v %v", ans, err)
	}
	// The old mark appended its marker through a shell after the seat's write: legacy accepts that, and only that.
	tPut(t, f, "finding\n"+mark+"\n")
	if ans, _ = ReviewShard(w, f, false); ans.Status != ReviewRefused || !strings.Contains(ans.Text, "changed after its last sealed write") {
		t.Errorf("a marker appended, not legacy: %+v", ans)
	}
	if ans, _ = ReviewShard(w, f, true); ans.Status != ReviewSound {
		t.Errorf("a marker appended, legacy: %+v", ans)
	}
	tPut(t, f, "finding\nanother line\n")
	if ans, _ = ReviewShard(w, f, true); ans.Status != ReviewRefused {
		t.Errorf("another line appended, legacy: %+v", ans)
	}
	// The mark's own row: RecordReview, with no command started.
	q := tQuiet(t, w)
	tPut(t, f, "finding\n"+mark+" sha=x\n")
	sha := Sha([]byte("finding\n" + mark + " sha=x\n"))
	if rec, err := RecordReview(q, tState(w), ProgramWait, Sha([]byte("finding\n")), loc); err != nil || rec.Status != RecordMoved {
		t.Errorf("RecordReview, bytes moved: %+v %v", rec, err)
	}
	if rec, err := RecordReview(q, tState(w), ProgramWait, sha, loc); err != nil || rec.Status != RecordAppended {
		t.Fatalf("RecordReview: %+v %v", rec, err)
	}
	lines = tLedgerLines(t, w)
	if last := lines[len(lines)-1]; !strings.Contains(last, `"actor":"program:`+ProgramWait+`"`) || !strings.Contains(last, `"root":"`+wt+`"`) ||
		!strings.Contains(last, `"body_sha":"`+Sha([]byte("finding\n"))+`"`) {
		t.Errorf("the mark's review row: %s", last)
	}
	if ans, _ = ReviewShard(w, f, false); ans.Status != ReviewSound {
		t.Errorf("after the mark's row: %+v", ans)
	}
	elsewhere := loc
	elsewhere.State = filepath.Join(wt, record.OutputName)
	_, err = RecordReview(q, tState(w), ProgramWait, sha, elsewhere)
	tFault(t, "a shard whose ledger is another state directory", err, CauseUsage)
	notShard := loc
	notShard.Rel = "src/a.md"
	if rec, err := RecordReview(q, tState(w), ProgramWait, sha, notShard); err != nil || rec.Status != RecordNotRecorded {
		t.Errorf("RecordReview on a file that is no shard: %+v %v", rec, err)
	}

	// A lead's edit re-seals the bytes, and the shard is refused: it is the reviewer's own.
	tPut(t, f, "the lead's text\n")
	if rec, err := RecordTool(w, tState(w), ToolWrite{Tool: "Edit", FilePath: f, Session: "s1"}); err != nil || rec.Status != RecordAppended {
		t.Fatalf("the session's edit: %+v %v", rec, err)
	}
	for _, legacy := range []bool{false, true} {
		if ans, _ = ReviewShard(w, f, legacy); ans.Status != ReviewRefused || !strings.Contains(ans.Text, "not by its reviewer") {
			t.Errorf("a session's last write (legacy %v): %+v", legacy, ans)
		}
	}

	// The verb compares a review shard the review way, however the file is named.
	g := tPut(t, tReviewShard(wt, "g.md"), "g\n")
	if rec, err := RecordTool(w, tState(w), ToolWrite{Tool: "Write", FilePath: g, AgentID: tAgent}); err != nil || rec.Status != RecordAppended {
		t.Fatalf("%+v %v", rec, err)
	}
	h := tPut(t, tReviewShard(wt, "h.md"), "h\n") // no row
	inside := w
	inside.Cwd = filepath.Dir(g)
	inside.FS = base.OSFS(inside.Cwd)
	link := filepath.Join(w.Root, "shards-link")
	if err := os.Symlink(filepath.Dir(g), link); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name string
		w    base.World
		file string
	}{{"absolute", w, g}, {"from inside its own directory", inside, "g.md"}, {"through a link", w, filepath.Join(link, "g.md")}} {
		tPut(t, g, "g\n")
		if res := base.Call(c.w, CheckVerb, c.file); res.Exit != 0 || res.Values["row"] != StatusMatch || string(res.Printed) != c.file+"\tmatch\n" {
			t.Errorf("%s, matching: %+v %q %q", c.name, res, res.Printed, res.PrintedErr)
		}
		tPut(t, g, "g, rewritten\n")
		if res := base.Call(c.w, CheckVerb, c.file); res.Exit != 1 || res.Values["row"] != StatusMismatch || len(res.Findings) != 1 {
			t.Errorf("%s, changed: %+v %q", c.name, res, res.Printed)
		}
	}
	if res := base.Call(w, CheckVerb, h); res.Exit != 1 || res.Values["row"] != StatusNone || len(res.Findings) != 1 {
		t.Errorf("a shard with no row: %+v", res)
	}
	// A review shard is recorded by RecordReview, and the check reads its row.
	n := len(tLedgerLines(t, w))
	loc, err = ReviewLocate(w, h)
	if err != nil {
		t.Fatal(err)
	}
	if rec, err := RecordReview(w, tState(w), ProgramWait, Sha([]byte("h\n")), loc); err != nil || rec.Status != RecordAppended || len(tLedgerLines(t, w)) != n+1 {
		t.Errorf("a review shard: %+v %v", rec, err)
	}
	if res := base.Call(w, CheckVerb, h); res.Exit != 0 || res.Values["row"] != StatusMatch {
		t.Errorf("the review row read back: %+v", res)
	}

	// Faults are neither a refusal nor a pass.
	if ans, err = ReviewShard(w, filepath.Join(wt, "nope.md"), false); err != nil || ans.Status != ReviewRefused || !strings.Contains(ans.Text, "is not a file") {
		t.Errorf("a missing shard: %+v %v", ans, err)
	}
	plain := tPut(t, filepath.Join(wt, "src", "a.md"), "x")
	_, err = ReviewShard(w, plain, false)
	tFault(t, "a file that is no review shard", err, CauseUsage)
	tPut(t, record.ArtifactLedgerPath(w), strings.Join(tLedgerLines(t, w), "")+"{torn\n")
	_, err = ReviewShard(w, g, false)
	tFault(t, "a ledger with a torn line", err, CauseLedger)
	_, err = ReviewShard(w, g, true)
	tFault(t, "a ledger with a torn line, legacy", err, CauseLedger)
	if res := base.Call(w, CheckVerb, g); res.Exit != 2 || res.Values["cause"] != CauseLedger {
		t.Errorf("the verb on a torn ledger: %+v", res)
	}
}

func TestReviewPlacement(t *testing.T) {
	w, _, places := nestedLinked.Copy(t)
	wt := places["wt"]
	f := tPut(t, tReviewShard(wt, "f.md"), "finding\n")
	tRow(t, w, record.ArtifactSeal{Path: tReviewRel("f.md"), Root: wt, Actor: ActorAgent, AgentID: tAgent, SHA256: Sha([]byte("finding\n"))})

	// A file git cannot place: an environment fault, from the functions and from the check verb.
	lost, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	stray := tPut(t, tReviewShard(lost, "f.md"), "finding\n")
	_, err = ReviewLocate(w, stray)
	tFault(t, "ReviewLocate outside every repository", err, CauseEnvironment)
	_, err = ReviewShard(w, stray, false)
	tFault(t, "ReviewShard outside every repository", err, CauseEnvironment)
	_, err = ReviewShard(w, stray, true)
	tFault(t, "ReviewShard outside every repository, legacy", err, CauseEnvironment)
	if res := base.Call(w, CheckVerb, stray); res.Exit != 2 || res.Values["cause"] != CauseEnvironment {
		t.Errorf("the check verb: %+v", res)
	}
	if rec, err := RecordTool(w, tState(w), ToolWrite{Tool: "Write", FilePath: stray}); err != nil || rec.Status != RecordNotRecorded {
		t.Errorf("RecordTool on a file git cannot place: %+v %v", rec, err)
	}
	_, err = ReviewLocate(w, filepath.Join(lost, "no-such-dir", "f.md"))
	tFault(t, "a directory that does not exist, outside every repository", err, CauseEnvironment)

	// A recorded shard whose own directory was removed is still placed in its worktree, and is a missing
	// file with a row: refused, exit 1, by the function and the verb alike. One with no row is refused too.
	gone := tReviewShard(wt, "f.md")
	if err := os.RemoveAll(filepath.Dir(filepath.Dir(gone))); err != nil { // the whole shards directory
		t.Fatal(err)
	}
	goneLoc, err := ReviewLocate(w, gone)
	if err != nil || goneLoc.Top != wt || goneLoc.Rel != tReviewRel("f.md") || goneLoc.File != gone || goneLoc.State != tState(w) {
		t.Errorf("a shard whose directory is gone: %+v %v", goneLoc, err)
	}
	if ans, err := ReviewShard(w, gone, false); err != nil || ans.Status != ReviewRefused {
		t.Errorf("ReviewShard on it: %+v %v", ans, err)
	}
	if res := base.Call(w, CheckVerb, gone); res.Exit != 1 || res.Values["row"] != StatusMismatch || len(res.Findings) != 1 {
		t.Errorf("the verb on it: %+v %q", res, res.PrintedErr)
	}
	if res := base.Call(w, CheckVerb, tReviewShard(wt, "never.md")); res.Exit != 1 || res.Values["row"] != StatusNone {
		t.Errorf("the verb on an unrecorded shard there: %+v %q", res, res.PrintedErr)
	}
	n := len(tLedgerLines(t, w))
	if rec, err := RecordTool(w, tState(w), ToolWrite{Tool: "Write", FilePath: gone, AgentID: tAgent}); err != nil || rec.Status != RecordNotRecorded || len(tLedgerLines(t, w)) != n {
		t.Errorf("RecordTool on a shard that is gone: %+v %v", rec, err)
	}
	if rec, err := RecordReview(w, tState(w), ProgramWait, Sha([]byte("finding\n")), goneLoc); err != nil || rec.Status != RecordMoved || len(tLedgerLines(t, w)) != n {
		t.Errorf("RecordReview on a shard that is gone: %+v %v", rec, err)
	}
	tPut(t, f, "finding\n")

	// A worktree nested in the checkout, removed whole: git would place its shard in the OUTER checkout,
	// where it is no review shard. That is "cannot place", never "outside the sealed set".
	nested := filepath.Join(w.Root, ".claude", "worktrees", "dev") // prepared
	inner := tPut(t, tReviewShard(nested, "f.md"), "finding\n")
	if rec, err := RecordTool(w, tState(w), ToolWrite{Tool: "Write", FilePath: inner, AgentID: tAgent}); err != nil || rec.Status != RecordAppended {
		t.Fatalf("%+v %v", rec, err)
	}
	if res := base.Call(w, CheckVerb, inner); res.Exit != 0 || res.Values["row"] != StatusMatch {
		t.Fatalf("the nested shard before removal: %+v %q", res, res.PrintedErr)
	}
	if err := os.RemoveAll(nested); err != nil {
		t.Fatal(err)
	}
	_, err = ReviewLocate(w, inner)
	tFault(t, "a shard whose nested worktree is gone", err, CauseEnvironment)
	if res := base.Call(w, CheckVerb, inner); res.Exit != 2 || res.Values["cause"] != CauseEnvironment || len(res.Printed) != 0 {
		t.Errorf("the verb on it: %+v %q", res, res.Printed)
	}
	if ans, err := ReviewShard(w, inner, false); err != nil || ans.Status != ReviewRefused {
		t.Errorf("ReviewShard on it: %+v %v", ans, err)
	}

	// An inherited GIT_DIR must not point the question at another repository. The test World starts its
	// commands with no GIT_ variable, so this one puts back, for every name a command does not drop, the
	// value a git hook would have exported. No question here reads a ref, so the reference backend is one git cannot open.
	other, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	basetest.EmptyAt(t, w, other)
	hooked := w
	asked := 0
	hooked.Run = func(c base.Cmd) base.Out {
		asked++
		for name, value := range map[string]string{"GIT_DIR": filepath.Join(other, ".git"), "GIT_WORK_TREE": other, "GIT_COMMON_DIR": filepath.Join(other, ".git"),
			"GIT_REFERENCE_BACKEND": "none://" + other} {
			if !slices.Contains(c.Unset, name) {
				c.Env = append(c.Env, name+"="+value)
			}
		}
		if c.Timeout == 0 {
			t.Errorf("git was started with no time limit: %v", c.Argv)
		}
		return w.Run(c)
	}
	loc, err := ReviewLocate(hooked, f)
	if err != nil || loc.Top != wt || loc.State != tState(w) || asked != 2 {
		t.Errorf("under an inherited GIT_DIR: %+v %v (%d commands)", loc, err, asked)
	}
	if ans, err := ReviewShard(hooked, f, false); err != nil || ans.Status != ReviewSound {
		t.Errorf("under an inherited GIT_DIR: %+v %v", ans, err)
	}
}

func tAdmit(t *testing.T, w base.World, file string) Admission {
	t.Helper()
	got, err := AdmitMarker(w, []string{file})
	if err != nil || len(got) != 1 || got[0].File != file {
		t.Fatalf("AdmitMarker(%s): %+v %v", file, got, err)
	}
	return got[0]
}

func TestAdmitMarker(t *testing.T) {
	basetest.Beside(t)
	for _, opts := range bothLayouts {
		w, _ := basetest.World(t, opts...)
		roles := filepath.Join(w.Root, "core", "team-roles")
		if len(opts) > 0 {
			roles = filepath.Join(w.Root, ".claude", "team-roles")
		}
		bare := seatMarker + "step-3 adversary shard=a"
		role := func(text string) { tPut(t, filepath.Join(roles, "adversary.md"), text) }
		f := tShard(w, "a.md")
		// The mark that each refusal of this seat's marker names.
		marks := "`" + record.EngineDir(w) + "/go/ai-dlc round mark " + f + " <step> adversary <shard>... findings=<n>`"

		_, err := AdmitMarker(w, nil)
		tFault(t, "no file", err, CauseUsage)
		_, err = AdmitMarker(w, []string{""})
		tFault(t, "only an empty name", err, CauseUsage)

		// Outside the sealed set a bare marker is admitted as before; so is a file with no marker.
		epic := tPut(t, filepath.Join(tState(w), tPlan, "epics", "part-1.md"), "text\n"+bare+"\n")
		if a := tAdmit(t, w, epic); !a.Admitted {
			t.Errorf("a file outside the sealed set: %+v", a)
		}
		if a := tAdmit(t, w, tPut(t, filepath.Join(w.Root, "notes.md"), bare+"\n")); !a.Admitted {
			t.Errorf("a file outside the state directory: %+v", a)
		}
		if a := tAdmit(t, w, tPut(t, f, "text\nno marker\n")); !a.Admitted {
			t.Errorf("no marker: %+v", a)
		}
		if a := tAdmit(t, w, filepath.Join(w.Root, "no-dir", "x.md")); a.Admitted || !strings.Contains(a.Text, "directory does not exist") {
			t.Errorf("a missing directory: %+v", a)
		}

		// A bare marker under seal: no role file refuses.
		tPut(t, f, "text\n"+bare+"\n\n")
		if a := tAdmit(t, w, f); a.Admitted || !strings.Contains(a.Text, "no readable role file") || !strings.Contains(a.Text, marks) {
			t.Errorf("no role file: %+v", a)
		}
		role("Write the shard.\n")
		if a := tAdmit(t, w, f); !a.Admitted {
			t.Errorf("role text with no mark instruction: %+v", a)
		}
		role("Run " + oldMarkText + "<shard> when done; on " + oldFallbackText + " append the line yourself.\n")
		if a := tAdmit(t, w, f); !a.Admitted {
			t.Errorf("role text with the fallback: %+v", a)
		}
		role("Run " + oldMarkText + "<shard> when done.\n")
		if a := tAdmit(t, w, f); a.Admitted || !strings.Contains(a.Text, "legacy window is closed") || !strings.Contains(a.Text, marks) {
			t.Errorf("role text with the old instruction: %+v", a)
		}
		role("Run ai-dlc " + MarkInstruction + "<shard> when done.\n")
		if a := tAdmit(t, w, f); a.Admitted {
			t.Errorf("role text with the new instruction: %+v", a)
		}
		// The same file spelled with a ".." in it is the same file, placed and judged the same way.
		if err := os.MkdirAll(filepath.Join(filepath.Dir(f), "sub"), 0o755); err != nil {
			t.Fatal(err)
		}
		for _, spelled := range []string{filepath.Dir(f) + "/sub/../a.md", tState(w) + "/" + tPlan + "/../" + tPath(w, f)[len(record.OutputName)+1:]} {
			if a := tAdmit(t, w, spelled); a.Admitted {
				t.Errorf("the new instruction, the file spelled %s: %+v", spelled, a)
			}
		}
		tPut(t, f, "text\n"+seatMarker+"step-3 Not/A-Role\n")
		if a := tAdmit(t, w, f); a.Admitted {
			t.Errorf("a seat that is no role name: %+v", a)
		}
		tPut(t, f, "text\n"+seatMarker+"step-3 ghost\n")
		if a := tAdmit(t, w, f); a.Admitted {
			t.Errorf("a seat with no role file: %+v", a)
		}
		// A repair marker names the remediator's role file.
		rep := tPut(t, filepath.Join(tState(w), tPlan, "s3", "arch-repair-p1.md"), "text\n"+repairMarker+"x\n")
		if a := tAdmit(t, w, rep); a.Admitted {
			t.Errorf("a repair marker with no role file: %+v", a)
		}
		tPut(t, filepath.Join(roles, repairSeat+".md"), "Run "+MarkInstruction+"<file>.\n")
		if a := tAdmit(t, w, rep); !a.Admitted {
			t.Errorf("a repair marker, role text without the repair instruction: %+v", a)
		}
		tPut(t, filepath.Join(roles, repairSeat+".md"), "Run "+MarkRepairInstruction+"<file>.\n")
		if a := tAdmit(t, w, rep); a.Admitted {
			t.Errorf("a repair marker, role text with the repair instruction: %+v", a)
		}

		// A marker with sha=: the body above it, then the seal row.
		body := "text\nmore\n"
		sealed := func(sha string) string { return body + bare + " sha=" + sha + "\n" }
		tPut(t, f, sealed(Sha([]byte(body))))
		if a := tAdmit(t, w, f); !a.Admitted {
			t.Errorf("a sealed marker, no row: %+v", a)
		}
		tPut(t, f, sealed(Sha([]byte("other"))))
		if a := tAdmit(t, w, f); a.Admitted || !strings.Contains(a.Text, "is not the body above it") || !strings.Contains(a.Text, marks) {
			t.Errorf("a sealed marker over a changed body: %+v", a)
		}
		tPut(t, f, sealed(""))
		if a := tAdmit(t, w, f); a.Admitted {
			t.Errorf("an empty sha=: %+v", a)
		}
		good := sealed(Sha([]byte(body)))
		tPut(t, f, good)
		tRow(t, w, programSeal(tPath(w, f), w.Root, ProgramWait, Sha([]byte(good)), ""))
		if a := tAdmit(t, w, f); !a.Admitted {
			t.Errorf("a sealed marker matching its row: %+v", a)
		}
		// The marker line rewritten so the body still hashes, but the file is not what was sealed.
		tPut(t, f, body+bare+"  sha="+Sha([]byte(body))+"\n")
		if a := tAdmit(t, w, f); a.Admitted || !strings.Contains(a.Text, "changed after its last sealed write") {
			t.Errorf("a sealed marker on a file that differs from its row: %+v", a)
		}
		// Several files: one answer each, in order, empty names passed over.
		got, err := AdmitMarker(w, []string{epic, "", f, rep})
		if err != nil || len(got) != 3 || !got[0].Admitted || got[1].Admitted || got[2].Admitted {
			t.Errorf("several files: %+v %v", got, err)
		}
		// A comparison that cannot run admits nothing.
		tPut(t, f, good)
		tPut(t, record.ArtifactLedgerPath(w), "{torn\n")
		_, err = AdmitMarker(w, []string{epic, f})
		tFault(t, "a ledger that does not parse", err, CauseLedger)
		// A row can make a file one of the sealed set wherever it stands, so a file that ends in a marker
		// is not answered without the ledger; one that ends in none is.
		_, err = AdmitMarker(w, []string{epic})
		tFault(t, "a file that ends in a marker, with a ledger that does not parse", err, CauseLedger)
		plain := tPut(t, tState(w)+"/"+tPlan+"/epics/part-2.md", "no marker\n")
		if a := tAdmit(t, w, plain); !a.Admitted {
			t.Errorf("a file with no marker needs no ledger: %+v", a)
		}
	}
}

func TestReplacedRows(t *testing.T) {
	rows := base.Replaced(replacedOld)
	if len(rows) != 11 {
		t.Fatalf("%d rows for the script, want 11", len(rows))
	}
	names := base.Names()
	verbs := 0
	for _, r := range rows {
		if r.Verb == "" {
			continue
		}
		verbs++
		name, ok := strings.CutPrefix(r.Verb, "ai-dlc ")
		if !ok || !slices.Contains(names, name) || name != CheckVerb {
			t.Errorf("the row for form %q names %q, which is no verb of this package", r.Form, r.Verb)
		}
	}
	if verbs != 1 {
		t.Errorf("%d rows name a verb, want 1", verbs)
	}
	if !strings.HasSuffix(replacedOld, "/content-seal."+"sh") {
		t.Error(replacedOld)
	}
}

// Twenty processes appending at once leave twenty whole rows: each append is one write, and needs no lock.
func TestTwentyAppends(t *testing.T) {
	basetest.Beside(t)
	const stateVar, fileVar, nVar = "SEAL_TEST_STATE", "SEAL_TEST_FILE", "SEAL_TEST_N"
	if state := os.Getenv(stateVar); state != "" {
		w, _ := basetest.World(t)
		file := os.Getenv(fileVar)
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for i := 0; i < 5; i++ {
			rec, err := Record(w, state, "appender-"+os.Getenv(nVar), Sha(data), file)
			if err != nil || rec.Status != RecordAppended {
				t.Fatalf("%+v %v", rec, err)
			}
		}
		return
	}
	w, _ := basetest.World(t)
	file := tPut(t, tShard(w, "a.md"), strings.Repeat("a long line of the shard\n", 40))
	var cmds []*exec.Cmd
	for i := 0; i < 20; i++ {
		cmd := exec.Command(os.Args[0], "-test.run=^TestTwentyAppends$")
		cmd.Dir = w.Root
		cmd.Env = append(basetest.CleanEnv(), stateVar+"="+tState(w), fileVar+"="+file, nVar+"="+strconv.Itoa(i))
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		cmds = append(cmds, cmd)
	}
	for _, cmd := range cmds {
		if err := cmd.Wait(); err != nil {
			t.Errorf("an appender failed: %v", err)
		}
	}
	got := record.ArtifactWrites(w)
	if got.Answer != record.ArtifactOK || got.Skipped != 0 || len(got.Rows) != 100 {
		t.Fatalf("the ledger: %v, %d skipped, %d rows", got.Answer, got.Skipped, len(got.Rows))
	}
	per := map[string]int{}
	for _, r := range got.Rows {
		if r.Kind != record.ArtifactKindSeal || r.Seal.Path != tPath(w, file) || r.Seal.Root != w.Root || len(r.Seal.SHA256) != 64 {
			t.Fatalf("a row that is not whole: %+v", r.Seal)
		}
		per[r.Seal.Actor]++
	}
	var actors []string
	for a, n := range per {
		if n != 5 {
			t.Errorf("%s left %d rows", a, n)
		}
		actors = append(actors, a)
	}
	sort.Strings(actors)
	if len(actors) != 20 {
		t.Errorf("%d appenders left rows: %v", len(actors), actors)
	}
	if lines := tLedgerLines(t, w); len(lines) != 100 {
		t.Errorf("%d lines", len(lines))
	}
}

// A name with ".." in it is the file the system opens for that name: a ".." after a link climbs from where
// the link leads. The tree the link leads into is the one judged; the tree beside the link, which holds
// the path the name is once its ".." is taken as text, is never read.
func TestCheckDotDotThroughLink(t *testing.T) {
	w, _ := basetest.World(t)
	// Beside the link: a shard its row matches. The name taken as text is this one.
	beside := tPut(t, tShard(w, "a.md"), "a\n")
	tRow(t, w, tAgentRow(w, beside, "a\n"))
	// Where the link leads: the same path in another tree, changed since its row.
	far := w
	far.Root = filepath.Join(w.Root, "store", "deep")
	a := tPut(t, tShard(far, "a.md"), "a\n")
	tRow(t, far, tAgentRow(far, a, "a\n"))
	tPut(t, a, "changed\n")
	if err := os.MkdirAll(filepath.Join(far.Root, "notes"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(far.Root, "notes"), filepath.Join(w.Root, "notes")); err != nil {
		t.Fatal(err)
	}
	in := far
	in.Cwd = filepath.Join(w.Root, "notes")
	in.FS = base.OSFS(in.Cwd)
	state := "../" + record.OutputName
	rel := "../" + tPath(far, a)
	if data, err := in.FS.ReadFile(rel); err != nil || string(data) != "changed\n" {
		t.Fatalf("the World reads %q %v for the name: the case is not the one meant", data, err)
	}
	for _, name := range []string{rel, filepath.Join(w.Root, "notes") + "/../" + tPath(far, a)} {
		got, err := Check(in, state, []string{name})
		if err != nil || got[0].Status != StatusMismatch {
			t.Errorf("Check(%s): %v %+v", name, err, got)
		}
		if res := base.Call(in, CheckVerb, name); res.Exit != 1 || res.Values["row"] != StatusMismatch {
			t.Errorf("the verb on %s: %+v %q", name, res, res.Printed)
		}
	}
	if rec, err := Record(in, state, "merge", Sha([]byte("changed\n")), rel); err != nil || rec.Status != RecordAppended {
		t.Errorf("Record on the same name: %+v %v", rec, err)
	}
	if got, _ := Check(in, state, []string{rel}); got[0].Status != StatusMatch {
		t.Errorf("after the program's row: %+v", got[0])
	}
	if lines := tLedgerLines(t, w); len(lines) != 1 {
		t.Errorf("the tree beside the link was written: %d rows", len(lines))
	}
	if lines := tLedgerLines(t, far); len(lines) != 2 || !strings.Contains(lines[1], `"root":"`+far.Root+`"`) {
		t.Errorf("the tree the link leads into: %q", lines)
	}
	// A ".." after a directory that does not exist climbs out of nothing: the file cannot be placed, and
	// it is never judged as the file the name would be with the ".." taken as text.
	_, err := Check(w, tState(w), []string{tState(w) + "/gone/../" + tPath(w, beside)[len(record.OutputName)+1:]})
	tFault(t, "a .. after a missing directory", err, CauseEnvironment)
	// A "." there is the missing directory itself: a sealed file whose directory was removed is still
	// found by its row, and reported gone, as by its plain name.
	goneDir := filepath.Join(filepath.Dir(filepath.Dir(beside)), "gone-p1")
	lost := tPut(t, filepath.Join(goneDir, "x.md"), "x\n")
	tRow(t, w, tAgentRow(w, lost, "x\n"))
	if err := os.RemoveAll(goneDir); err != nil {
		t.Fatal(err)
	}
	plain, err1 := Check(w, tState(w), []string{lost})
	dotted, err2 := Check(w, tState(w), []string{goneDir + "/./x.md"})
	if err1 != nil || err2 != nil || plain[0].Status != StatusMismatch || dotted[0].Status != plain[0].Status {
		t.Errorf("a . after a missing directory: %v %+v, and the plain name: %v %+v", err2, dotted, err1, plain)
	}
	// A state directory named by a step out of one of its own directories, or by its own ".", is the
	// directory the system resolves.
	if err := os.MkdirAll(filepath.Join(tState(w), "zz"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, state := range []string{tState(w) + "/zz/..", tState(w) + "/.", record.OutputName + "/zz/.."} {
		got, err := Check(w, state, []string{beside})
		if err != nil || got[0].Status != StatusMatch {
			t.Errorf("Check with the state directory named %s: %v %+v", state, err, got)
		}
		// The tool's path absolute, and relative to the project the state directory resolves into.
		for _, path := range []string{beside, tPath(w, beside)} {
			rec, err := RecordTool(w, state, ToolWrite{Tool: "Write", FilePath: path, AgentID: tAgent})
			if err != nil || rec.Status != RecordAppended {
				t.Errorf("RecordTool(%s) with the state directory named %s: %+v %v", path, state, rec, err)
			}
		}
	}
	if _, err := Check(w, tState(w)+"/zz/../..", []string{beside}); err == nil {
		t.Errorf("a state directory that resolves to another name was taken")
	}
}

// A recorded file whose directory is gone is a missing file with a row, a mismatch; a file under a directory
// that cannot be searched could not be placed, which is a fault and never "outside the sealed set".
func TestCheckUnplaceable(t *testing.T) {
	w, _ := basetest.World(t)
	state := tState(w)
	a := tPut(t, tShard(w, "a.md"), "a\n")
	tRow(t, w, tAgentRow(w, a, "a\n"))
	tRow(t, w, programSeal(tPath(w, a), w.Root, "merge", Sha([]byte("a\n")), ""))
	shards := filepath.Dir(filepath.Dir(a))
	if os.Geteuid() != 0 {
		if err := os.Chmod(shards, 0); err != nil {
			t.Fatal(err)
		}
		_, err := Check(w, state, []string{a})
		tFault(t, "Check under a closed directory", err, CauseEnvironment)
		_, _, err = NewestRow(w, state, a)
		tFault(t, "NewestRow under a closed directory", err, CauseEnvironment)
		_, err = LastToolRow(w, state, []string{a})
		tFault(t, "LastToolRow under a closed directory", err, CauseEnvironment)
		_, err = ProgramRow(w, state, "merge", []string{a})
		tFault(t, "ProgramRow under a closed directory", err, CauseEnvironment)
		_, err = Record(w, state, "merge", Sha([]byte("a\n")), a)
		tFault(t, "Record under a closed directory", err, CauseEnvironment)
		if res := base.Call(w, CheckVerb, a); res.Exit != 2 || res.Values["cause"] != CauseEnvironment || len(res.Printed) != 0 {
			t.Errorf("the verb under a closed directory: %+v %q", res, res.Printed)
		}
		if err := os.Chmod(shards, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.RemoveAll(filepath.Dir(shards)); err != nil { // the whole sprint directory
		t.Fatal(err)
	}
	got, err := Check(w, state, []string{a})
	if err != nil || got[0].Status != StatusMismatch || !got[0].HasRow || got[0].Have != "" {
		t.Errorf("a recorded file whose directory is gone: %v %+v", err, got)
	}
	if res := base.Call(w, CheckVerb, a); res.Exit != 1 || res.Values["row"] != StatusMismatch {
		t.Errorf("the verb: %+v", res)
	}
	if tool, err := LastToolRow(w, state, []string{a}); err != nil || !tool[0].Has {
		t.Errorf("LastToolRow: %+v %v", tool, err)
	}
	if att, err := ProgramRow(w, state, "merge", []string{a}); err != nil || att[0].Status != AttestNone {
		t.Errorf("ProgramRow on a file that is gone: %+v %v", att, err)
	}
	if rec, err := Record(w, state, "merge", Sha([]byte("a\n")), a); err != nil || rec.Status != RecordMoved {
		t.Errorf("Record on a file that is gone: %+v %v", rec, err)
	}
}

// A role file or a marked file that exists and cannot be read admits nothing.
func TestAdmitUnreadable(t *testing.T) {
	basetest.Beside(t)
	if os.Geteuid() == 0 {
		t.Skip("every file is readable to this user")
	}
	for _, opts := range bothLayouts {
		w, _ := basetest.World(t, opts...)
		dist := filepath.Join(w.Root, "core", "team-roles", "adversary.md")
		inst := filepath.Join(w.Root, ".claude", "team-roles", "adversary.md")
		f := tPut(t, tShard(w, "a.md"), "text\n"+seatMarker+"step-3 adversary\n")
		// The role file read first (the installed one) cannot be read; the next one would admit. It is not
		// fallen through to, and the marker is not admitted. With no second file the answer is the same.
		for _, second := range []bool{true, false} {
			os.Remove(dist)
			tPut(t, inst, "Write the shard.\n")
			if a := tAdmit(t, w, f); !a.Admitted {
				t.Fatalf("a readable role file with no instruction: %+v", a)
			}
			if second {
				tPut(t, dist, "Write the shard.\n")
			}
			if err := os.Chmod(inst, 0); err != nil {
				t.Fatal(err)
			}
			_, err := AdmitMarker(w, []string{f})
			tFault(t, fmt.Sprintf("an unreadable role file (a second one present: %v)", second), err, CauseEnvironment)
			os.Chmod(inst, 0o644)
		}
		if err := os.Chmod(f, 0); err != nil {
			t.Fatal(err)
		}
		_, err := AdmitMarker(w, []string{f})
		tFault(t, "a marked file that cannot be read", err, CauseEnvironment)
		os.Chmod(f, 0o644)
	}
}

// A tool's relative path is the project's, not the working directory's; and a row's root is the project
// with no link in it, the root every reader compares.
func TestRecordToolPlaces(t *testing.T) {
	w, _ := basetest.World(t, basetest.In("src/deep"))
	real := filepath.Join(w.Root, "store", "proj")
	a := tPut(t, filepath.Join(real, record.OutputName, tPlan, "s3", "shards", "arch-p1", "a.md"), "a\n")
	// The same relative path under the working directory holds other bytes.
	relPath := record.OutputName + "/" + tPlan + "/s3/shards/arch-p1/a.md"
	tPut(t, filepath.Join(w.Cwd, relPath), "the working directory's file\n")
	link := filepath.Join(w.Root, "proj")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	state := filepath.Join(link, record.OutputName)
	// A link elsewhere, for a path spelled through it and back with "..": the system climbs from where the
	// link leads, into another tree, whose own file is the one written. That file's bytes, that tree as
	// the root and that file's path are the row: one file decides all three.
	far := filepath.Join(w.Root, "far")
	if err := os.MkdirAll(filepath.Join(far, "deep"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(far, "deep"), filepath.Join(real, "notes")); err != nil {
		t.Fatal(err)
	}
	tPut(t, filepath.Join(far, relPath), "the far tree's file\n")
	for _, c := range []struct{ path, root, text string }{
		{relPath, real, "a\n"},
		{filepath.Join(state, tPlan, "s3", "shards", "arch-p1", "a.md"), real, "a\n"},
		{"notes/../" + relPath, far, "the far tree's file\n"},
		{real + "/notes/../" + relPath, far, "the far tree's file\n"},
		{link + "/notes/../" + relPath, far, "the far tree's file\n"},
	} {
		rec, err := RecordTool(w, state, ToolWrite{Tool: "Write", FilePath: c.path, AgentID: tAgent})
		if err != nil || rec.Status != RecordAppended {
			t.Fatalf("RecordTool(%s): %+v %v", c.path, rec, err)
		}
		data, err := os.ReadFile(filepath.Join(real, record.OutputName, tPlan, ".artifact-writes.jsonl"))
		if err != nil {
			t.Fatal(err)
		}
		lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
		if last := lines[len(lines)-1]; !strings.Contains(last, `"path":"`+relPath+`"`) || !strings.Contains(last, `"root":"`+c.root+`"`) || !strings.Contains(last, Sha([]byte(c.text))) {
			t.Errorf("the row for %s: %s", c.path, last)
		}
	}
	if got, err := Check(w, state, []string{a}); err != nil || got[0].Status != StatusMatch {
		t.Errorf("read back through the link: %v %+v", err, got)
	}
	// A file named with a closing slash is named as a directory, and a file that cannot be placed says so.
	for _, c := range []struct{ path, reason string }{
		{relPath + "/", "names a directory"},
		{record.OutputName + "/" + tPlan + "/s3/shards/gone/../arch-p1/a.md", "cannot be placed"},
	} {
		rec, err := RecordTool(w, state, ToolWrite{Tool: "Write", FilePath: c.path, AgentID: tAgent})
		if err != nil || rec.Status != RecordNotRecorded || !strings.Contains(rec.Reason, c.reason) {
			t.Errorf("RecordTool(%s): %+v %v, want %q", c.path, rec, err, c.reason)
		}
	}
}

// A state directory that is itself a link: the row's root is the directory the link is in, the root Record
// gives and Check looks under, so the row a tool's write left is the row its check finds.
func TestRecordToolStateIsALink(t *testing.T) {
	// The directory the link leads to has the state directory's name, or another.
	for _, name := range []string{record.OutputName, "store"} {
		w, _ := basetest.World(t)
		real := filepath.Join(w.Root, "elsewhere", name)
		a := tPut(t, filepath.Join(real, tPlan, "s3", "shards", "arch-p1", "a.md"), "a\n")
		if err := os.Symlink(real, tState(w)); err != nil {
			t.Fatal(err)
		}
		row := `"path":"` + record.OutputName + "/" + tPlan + `/s3/shards/arch-p1/a.md"`
		for _, path := range []string{record.OutputName + "/" + tPlan + "/s3/shards/arch-p1/a.md", tShard(w, "a.md"), a} {
			rec, err := RecordTool(w, tState(w), ToolWrite{Tool: "Write", FilePath: path, AgentID: tAgent})
			if err != nil || rec.Status != RecordAppended {
				t.Fatalf("%s: RecordTool(%s): %+v %v", name, path, rec, err)
			}
			lines := tLedgerLines(t, w)
			if last := lines[len(lines)-1]; !strings.Contains(last, `"root":"`+w.Root+`"`) || !strings.Contains(last, row) {
				t.Errorf("%s: the row for %s: %s", name, path, last)
			}
			if got, err := Check(w, tState(w), []string{path}); err != nil || got[0].Status != StatusMatch {
				t.Errorf("%s: the check of %s: %v %+v", name, path, err, got)
			}
		}
	}
}

// A state, planning or shard directory that is a link does not make a sealed file read as outside the
// sealed set, and a spelling with a ".." in it is placed as the plain spelling of the same file is;
// whether its row is found is not asserted here (TestSealMatrix asserts it).
func TestAdmitThroughLinks(t *testing.T) {
	basetest.Beside(t)
	bare := seatMarker + "step-3 adversary shard=a"
	closed := func(t *testing.T, w base.World) {
		tPut(t, filepath.Join(w.Root, "core", "team-roles", "adversary.md"), "Run "+oldMarkText+"<shard> when done.\n")
	}
	link := func(t *testing.T, to, at string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(to, at); err != nil {
			t.Fatal(err)
		}
	}
	refusedClosed := func(t *testing.T, w base.World, file string) {
		t.Helper()
		if a := tAdmit(t, w, file); a.Admitted || !strings.Contains(a.Text, "legacy window is closed") {
			t.Errorf("%s: %+v", file, a)
		}
	}
	rel := filepath.Join(tPlan, "s3", "shards", "arch-p1", "a.md")

	t.Run("the state directory is a link", func(t *testing.T) {
		w, _ := basetest.World(t)
		closed(t, w)
		real := filepath.Join(w.Root, "data", record.OutputName)
		tPut(t, filepath.Join(real, rel), "text\n"+bare+"\n")
		tPut(t, filepath.Join(real, tPlan, "s3", "shards", "arch-p1", "sub", "keep"), "")
		link(t, real, tState(w))
		refusedClosed(t, w, tShard(w, "a.md"))
		refusedClosed(t, w, filepath.Dir(tShard(w, "a.md"))+"/sub/../a.md")
		// The state directory named by climbing out of one of its own: the same state directory.
		tPut(t, filepath.Join(real, "zz", "keep"), "")
		refusedClosed(t, w, tState(w)+"/zz/../"+rel)
		refusedClosed(t, w, tState(w)+"/zz/./../"+rel)

		// A sealed file changed after its seal, its marker carrying the hash of the new body.
		f := tShard(w, "b.md")
		tPut(t, filepath.Join(real, tPlan, "s3", "shards", "arch-p1", "b.md"), "old\n")
		if rec, err := RecordTool(w, tState(w), ToolWrite{Tool: "Write", FilePath: f, AgentID: tAgent}); err != nil || rec.Status != RecordAppended {
			t.Fatalf("RecordTool: %+v %v", rec, err)
		}
		body := "new\n"
		tPut(t, filepath.Join(real, tPlan, "s3", "shards", "arch-p1", "b.md"), body+bare+" sha="+Sha([]byte(body))+"\n")
		for _, spelled := range []string{f, filepath.Dir(f) + "/sub/../b.md", tState(w) + "/zz/../" + filepath.Join(tPlan, "s3", "shards", "arch-p1", "b.md")} {
			if got, err := Check(w, tState(w), []string{spelled}); err != nil || got[0].Status != StatusMismatch {
				t.Fatalf("Check(%s): %v %+v", spelled, err, got)
			}
			if a := tAdmit(t, w, spelled); a.Admitted {
				t.Errorf("a file that no longer holds its seal, spelled %s: %+v", spelled, a)
			}
		}
	})
	t.Run("the state directory is reached through a second link", func(t *testing.T) {
		w, _ := basetest.World(t)
		closed(t, w)
		tPut(t, filepath.Join(tState(w), "zz", "keep"), "")
		link(t, filepath.Join(tState(w), "zz"), filepath.Join(w.Root, "a", "ln"))
		through := func(name string) string {
			return filepath.Join(w.Root, "a", "ln") + "/../" + filepath.Join(tPlan, "s3", "shards", "arch-p1", name)
		}
		// The text names a/planning-artifacts/..., the system opens the file in the state directory: a
		// sealed file is not admitted by a name that reads as another place, whatever its marker.
		twoFiles := func(file string) {
			t.Helper()
			if a := tAdmit(t, w, file); a.Admitted || !strings.Contains(a.Text, "follows a link") {
				t.Errorf("%s: %+v", file, a)
			}
		}
		tPut(t, tShard(w, "a.md"), "text\n"+bare+"\n")
		refusedClosed(t, w, tShard(w, "a.md")+"/") // a closing slash on a file's name: judged as the file
		twoFiles(through("a.md"))
		// The text names no planning directory at all, and the system opens the sealed file.
		link(t, filepath.Join(tState(w), tPlan, "s3"), filepath.Join(w.Root, "a", "lp"))
		twoFiles(filepath.Join(w.Root, "a", "lp") + "/../s3/shards/arch-p1/a.md")
		// A ".." out of a directory this process may not enter: the file cannot be placed, which is a
		// fault, never an admission and never "no such directory".
		if os.Geteuid() != 0 {
			shut := filepath.Join(filepath.Dir(tShard(w, "a.md")), "shut")
			tPut(t, filepath.Join(shut, "keep"), "")
			if err := os.Chmod(shut, 0); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { os.Chmod(shut, 0o755) })
			_, err := AdmitMarker(w, []string{shut + "/../a.md"})
			tFault(t, "a .. out of a closed directory", err, CauseEnvironment)
		}
		// A ".." out of a directory that is not there: no such directory, as for a plain name.
		if a := tAdmit(t, w, filepath.Dir(tShard(w, "a.md"))+"/nope/../a.md"); a.Admitted || !strings.Contains(a.Text, "its directory does not exist") {
			t.Errorf("a climb out of a missing directory: %+v", a)
		}
		// The other way round: the text names the sealed file and the system opens one outside the set.
		tPut(t, filepath.Join(w.Root, "out", "deep", "keep"), "")
		tPut(t, filepath.Join(w.Root, "out", "a.md"), "text\n"+bare+"\n")
		link(t, filepath.Join(w.Root, "out", "deep"), filepath.Join(filepath.Dir(tShard(w, "a.md")), "away"))
		twoFiles(filepath.Dir(tShard(w, "a.md")) + "/away/../a.md")
		// Neither reading is in the sealed set: admitted, as any file outside it is.
		link(t, filepath.Join(w.Root, "out", "deep"), filepath.Join(w.Root, "a", "lo"))
		if a := tAdmit(t, w, filepath.Join(w.Root, "a", "lo")+"/../a.md"); !a.Admitted {
			t.Errorf("a file outside the sealed set, named through a link: %+v", a)
		}
		// The same where the path as it reads names a directory that is not there: no such directory.
		tPut(t, filepath.Join(w.Root, "out", "deep", "a.md"), "text\n")
		if a := tAdmit(t, w, filepath.Join(w.Root, "a", "lo")+"/../deep/a.md"); a.Admitted || !strings.Contains(a.Text, "its directory does not exist") {
			t.Errorf("a file outside the sealed set whose path reads into a missing directory: %+v", a)
		}
		// A ".." through plain directories only, climbing out of the planning directory and back: the
		// state directory is still the one before the planning directory of the path as it reads.
		tPut(t, filepath.Join(w.Root, tPlan, "keep"), "")
		refusedClosed(t, w, filepath.Join(w.Root, tPlan)+"/../"+filepath.Join(record.OutputName, tPlan, "s3", "shards", "arch-p1", "a.md"))

		tPut(t, tShard(w, "b.md"), "old\n")
		if rec, err := RecordTool(w, tState(w), ToolWrite{Tool: "Write", FilePath: tShard(w, "b.md"), AgentID: tAgent}); err != nil || rec.Status != RecordAppended {
			t.Fatalf("RecordTool: %+v %v", rec, err)
		}
		body := "new\n"
		tPut(t, tShard(w, "b.md"), body+bare+" sha="+Sha([]byte(body))+"\n")
		if a := tAdmit(t, w, through("b.md")); a.Admitted {
			t.Errorf("a file that no longer holds its seal, named through a second link: %+v", a)
		}
		if a := tAdmit(t, w, filepath.Join(w.Root, tPlan)+"/../"+filepath.Join(record.OutputName, tPlan, "s3", "shards", "arch-p1", "b.md")); a.Admitted {
			t.Errorf("a file that no longer holds its seal, named by climbing out of a planning directory: %+v", a)
		}
	})
	t.Run("a name after a file, and a directory that cannot be entered", func(t *testing.T) {
		w, _ := basetest.World(t)
		x := tPut(t, filepath.Join(w.Root, "notes", "x.md"), "text\n"+bare+"\n")
		if a := tAdmit(t, w, x); !a.Admitted {
			t.Fatalf("a file outside the sealed set, by its plain name: %+v", a)
		}
		for _, file := range []string{x + "/.", x + "/../", x + "/./"} {
			if a := tAdmit(t, w, file); a.Admitted || !strings.Contains(a.Text, "its directory does not exist") {
				t.Errorf("%s: %+v", file, a)
			}
		}
		if os.Geteuid() != 0 {
			shut := filepath.Join(w.Root, "shut")
			in := tPut(t, filepath.Join(shut, "x.md"), "text\n"+bare+"\n")
			if err := os.Chmod(shut, 0); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { os.Chmod(shut, 0o755) })
			_, err := AdmitMarker(w, []string{in})
			tFault(t, "a file in a directory that cannot be entered", err, CauseEnvironment)
		}
	})
	t.Run("a state directory of another name", func(t *testing.T) {
		w, _ := basetest.World(t)
		other := filepath.Join(w.Root, "other-output")
		body := "new\n"
		f := tPut(t, filepath.Join(other, rel), body+bare+" sha="+Sha([]byte(body))+"\n")
		// No ledger there: no row can exist for the file, and its marker is admitted.
		if a := tAdmit(t, w, f); !a.Admitted {
			t.Fatalf("with no ledger under that name: %+v", a)
		}
		// A ledger there, whole or damaged, cannot be compared under that name: refused, never admitted.
		ledger := filepath.Join(other, tPlan, filepath.Base(record.ArtifactLedgerPath(w)))
		for _, text := range []string{"", "{}\n", "not a row\n"} {
			tPut(t, ledger, text)
			if a := tAdmit(t, w, f); a.Admitted || !strings.Contains(a.Text, "holds a write ledger") {
				t.Errorf("with a ledger holding %q under that name: %+v", text, a)
			}
		}
		// So is a ledger that is a link leading nowhere: the name is there.
		if err := os.Remove(ledger); err != nil {
			t.Fatal(err)
		}
		link(t, filepath.Join(other, "nowhere"), ledger)
		if a := tAdmit(t, w, f); a.Admitted || !strings.Contains(a.Text, "holds a write ledger") {
			t.Errorf("with a ledger that is a dangling link under that name: %+v", a)
		}
		// A marker whose hash is not the body's is refused for that, ledger or not.
		tPut(t, f, "edited\n"+bare+" sha="+Sha([]byte(body))+"\n")
		if a := tAdmit(t, w, f); a.Admitted || strings.Contains(a.Text, "holds a write ledger") {
			t.Errorf("a body that is not the marker's: %+v", a)
		}
	})
	for _, c := range []struct{ name, linked string }{
		{"the planning directory is a link", tPlan},
		{"the shard directory is a link", filepath.Join(tPlan, "s3", "shards", "arch-p1")},
	} {
		t.Run(c.name, func(t *testing.T) {
			w, _ := basetest.World(t)
			closed(t, w)
			away := filepath.Join(t.TempDir(), "away")
			tPut(t, filepath.Join(away, strings.TrimPrefix(rel, c.linked+"/")), "text\n"+bare+"\n")
			tPut(t, filepath.Join(away, "sub", "keep"), "")
			link(t, away, filepath.Join(tState(w), c.linked))
			refusedClosed(t, w, tShard(w, "a.md"))
			// With a ".." the spelling cannot be judged as text: a file spelled under the state directory
			// that is not in it is refused.
			spelled := filepath.Join(tState(w), c.linked) + "/sub/../" + strings.TrimPrefix(rel, c.linked+"/")
			if a := tAdmit(t, w, spelled); a.Admitted {
				t.Errorf("%s: %+v", spelled, a)
			}
		})
	}
}

// A file that moved after a wait's mark is compared and refused with the mark command of the engine the call runs.
func TestCheckNamesTheMarkByTheRunningEngine(t *testing.T) {
	w, _ := basetest.World(t)
	f := tPut(t, tShard(w, "a.md"), "one\n")
	if rec, err := Record(w, tState(w), ProgramWait, Sha([]byte("one\n")), f); err != nil || rec.Status != RecordAppended {
		t.Fatalf("%+v %v", rec, err)
	}
	tPut(t, f, "two\n")
	got, err := Check(w, tState(w), []string{f})
	if err != nil || len(got) != 1 || !strings.Contains(got[0].Text, "`"+record.EngineDir(w)+"/go/ai-dlc round mark ") {
		t.Errorf("%+v %v", got, err)
	}
}
