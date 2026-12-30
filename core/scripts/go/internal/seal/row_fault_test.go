package seal

import (
	"os"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// fSwap is a row's line with one piece of its text replaced.
func fSwap(t *testing.T, line, old, with string) string {
	t.Helper()
	if !strings.Contains(line, old) {
		t.Fatalf("the row %q holds no %q", line, old)
	}
	return strings.Replace(line, old, with, 1)
}

// fNames: the refusal is of the ledger's second line, and its reason opens with the field the cell is named for.
func fNames(err error, cell string) bool {
	_, why, _ := strings.Cut(err.Error(), "line 2 of the write ledger ")
	_, why, _ = strings.Cut(why, " is a seal row that has ")
	if key, ok := strings.CutPrefix(cell, "key "); ok {
		key, _, _ = strings.Cut(key, ":")
		rest, ok := strings.CutPrefix(why, `a key "`+key)
		return ok && rest[0] != '"'
	}
	field, _, _ := strings.Cut(cell, ":")
	for _, head := range []string{"no ", "a ", "an empty ", "the "} {
		if rest, ok := strings.CutPrefix(why, head+field); ok {
			return rest[0] == ' ' || rest[0] == ','
		}
	}
	return false
}

// A seal row whose tree or path cannot be read makes every question to the ledger a Fault. Beside each stands a row
// that differs from it in that one field and is read: this tree's, which refuses the file, or another tree's.
func TestRowThatCannotBeRead(t *testing.T) {
	basetest.Beside(t)
	const fault, refuses, others = "exit 2 ledger", "exit 1", "exit 0 match"
	w, _ := basetest.World(t)
	f := tPut(t, tShard(w, "a.md"), uMarked("text\n"))
	row := tAgentRow(w, f, uMarked("text\n"))
	row.Root, row.TS = w.Root, "2030-01-02T03:04:05Z"
	good := tSeal(row) // of the file's bytes
	row.SHA256 = Sha([]byte("other\n"))
	bad := tSeal(row) // of other bytes
	root, path, ts := `"root":"`+w.Root+`"`, `"path":"`+row.Path+`"`, `"ts":"`+row.TS+`"`
	for _, c := range []struct{ name, old, with, want string }{
		{"as it is", "", "", refuses},
		{"root: bytes that are no UTF-8 at its end", root, `"root":"` + w.Root + "\xff\"", fault},
		{"root: bytes that are no UTF-8 at its start", root, "\"root\":\"\xff" + w.Root + `"`, fault},
		{"root: U+FFFD", root, `"root":"` + w.Root + `\ufffd"`, fault},
		{"root: a NUL", root, `"root":"` + w.Root + `\u0000"`, fault},
		{"root: a tab", root, `"root":"` + w.Root + `\t"`, fault},
		{"root: a next-line control", root, `"root":"` + w.Root + `\u0085"`, fault},
		{"root: a number", root, `"root":5`, fault},
		{"root: zero", root, `"root":0`, fault},
		{"root: a list", root, `"root":["` + w.Root + `"]`, fault},
		{"root: an object", root, `"root":{}`, fault},
		{"root: true", root, `"root":true`, fault},
		{"root: null names no tree", root, `"root":null`, refuses},
		{"root: false names no tree", root, `"root":false`, refuses},
		{"root: empty names no tree", root, `"root":""`, refuses},
		{"root: absent names no tree", root + ",", "", refuses},
		{"root: another tree", root, `"root":"` + w.Root + `x"`, others},
		{"root: another tree with a letter outside ASCII", root, `"root":"` + w.Root + "\u00e9\"", others},
		{"root: another tree with a space", root, `"root":"` + w.Root + ` "`, others},
		{"path: a number", path, `"path":5`, fault},
		{"path: null", path, `"path":null`, fault},
		{"path: empty", path, `"path":""`, fault},
		{"path: absent", path + ",", "", fault},
		{"path: another file", path, `"path":"` + row.Path + `x"`, others},
		{"actor: bytes that are no UTF-8", `"agent"`, "\"ag\xffent\"", fault},
		{"actor: a number", `"agent"`, `7`, fault},
		{"actor: null", `"agent"`, `null`, fault},
		{"actor: empty", `"agent"`, `""`, fault},
		{"actor: absent", `"actor":"agent",`, "", fault},
		{"actor: no word a writer uses", `"agent"`, `"Agent"`, fault},
		{"actor: a program with no name", `"agent"`, `"program:"`, fault},
		{"actor: a program", `"agent"`, `"program:x"`, refuses},
		{"actor: the session", `"agent"`, `"session"`, refuses},
		{"ts: bytes that are no UTF-8", ts, "\"ts\":\"\xff" + row.TS + `"`, fault},
		{"ts: a number", ts, `"ts":5`, fault},
		{"ts: null", ts, `"ts":null`, fault},
		{"ts: absent", ts + ",", "", fault},
		{"ts: empty", ts, `"ts":""`, refuses},
		{"key root: bytes that are no UTF-8", `"root":`, "\"root\xff\":", fault},
		{"key path: bytes that are no UTF-8", `"path":`, "\"path\xff\":", fault},
		{"key root: a control character", `"root":`, `"root\u0001":`, fault},
		{"a key that no reader asks for", `"session":`, `"sess":`, refuses},
	} {
		tPut(t, record.ArtifactLedgerPath(w), good+fSwap(t, bad, c.old, c.with))
		if got := rCheck(w, f); got != c.want {
			t.Errorf("%s: check %q, want %q", c.name, got, c.want)
		}
		_, _, e1 := NewestRow(w, tState(w), f)
		_, e2 := LastToolRow(w, tState(w), []string{f})
		_, _, e3 := FirstToolTime(w, tState(w))
		_, e4 := ProgramRow(w, tState(w), "merge", []string{f})
		_, e5 := AdmitMarker(w, []string{f})
		for i, err := range []error{e1, e2, e3, e4, e5} {
			if (err != nil) != (c.want == fault) || err != nil && (CauseOf(err) != CauseLedger || !fNames(err, c.name)) {
				t.Errorf("%s: question %d: %v", c.name, i+1, err)
			}
		}
	}

	// With its root key damaged another tree's row would name no tree, and so answer for this file.
	row.Root, row.SHA256 = w.Root+"x", Sha([]byte(uMarked("text\n")))
	away := tSeal(row)
	for old, want := range map[string]string{"": refuses, `"root":`: fault} {
		with := ""
		if old != "" {
			with = "\"root\xff\":"
		}
		tPut(t, record.ArtifactLedgerPath(w), bad+fSwap(t, away, old, with))
		if got := rCheck(w, f); got != want {
			t.Errorf("another tree's matching row, %q replaced: %q, want %q", old, got, want)
		}
	}
	// A row of another kind is no seal row, whatever it holds.
	tPut(t, record.ArtifactLedgerPath(w), good+fSwap(t, fSwap(t, bad, record.ArtifactKindSeal, record.ArtifactKindWrite), root, `"root":5`))
	if got := rCheck(w, f); got != others {
		t.Errorf("a write row whose root is a number: %q", got)
	}
}

// A review shard in a linked worktree is judged by the main checkout's ledger.
func TestReviewRowThatCannotBeRead(t *testing.T) {
	basetest.Beside(t)
	w, wt := tWorktree(t)
	if err := os.MkdirAll(tState(w)+"/"+tPlan, 0o755); err != nil {
		t.Fatal(err)
	}
	f := tPut(t, tReviewShard(wt, "f.md"), "text\n")
	line := func(text string) string {
		return tSeal(record.ArtifactSeal{Path: tReviewRel("f.md"), Root: wt, Actor: ActorAgent, AgentID: tAgent, Tool: "Write", SHA256: Sha([]byte(text))})
	}
	for _, c := range []struct{ name, old, with, want string }{
		{"as it is", "", "", ReviewRefused},
		{"another worktree's", wt + `"`, wt + `x"`, ReviewSound},
		{"bytes that are no UTF-8", wt + `"`, wt + "\xff\"", "fault ledger"},
		{"a number", `"root":"` + wt + `"`, `"root":5`, "fault ledger"},
		{"a damaged key", `"root":`, "\"root\xff\":", "fault ledger"},
	} {
		tPut(t, record.ArtifactLedgerPath(w), line("text\n")+fSwap(t, line("other\n"), c.old, c.with))
		if got := uReviewSay(w, f); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	// The shard's own bytes, last written by the lead's session: no reviewer's work.
	for actor, want := range map[string]string{`"agent"`: ReviewSound, `"session"`: ReviewRefused, "\"session\xff\"": "fault ledger"} {
		tPut(t, record.ArtifactLedgerPath(w), line("text\n")+fSwap(t, line("text\n"), `"actor":"agent"`, `"actor":`+actor))
		if got := uReviewSay(w, f); got != want {
			t.Errorf("actor %q: %q, want %q", actor, got, want)
		}
	}
}

// The rows this program writes are read back, whatever readable name the tree has: they answer for the bytes they
// were taken from and refuse others. A tree whose name could not be read back gets no row.
func TestTreesThatAreReadBack(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.World(t)
	for _, c := range []struct {
		name, dir string
		read      bool
	}{
		{"a space", "a b", true}, {"letters outside ASCII", "p\u00e9\u4e2d", true}, {"a space outside ASCII", "a\u00a0b", true},
		{"a linked worktree", "", true}, {"a tab", "a\tb", false}, {"U+FFFD", "a\ufffdb", false},
	} {
		at := w
		if at.Root = w.Root + "/" + c.dir; c.dir == "" {
			at, at.Root = tWorktree(t) // a copy of its own, with the linked worktree
		}
		f := tPut(t, tShard(at, "a.md"), "text\n")
		wrote, moved, want := "recorded", "refused", "match"
		if !c.read {
			wrote, moved, want = "fault usage", "none", "none"
		}
		if got := rTool(at, tState(at), f); got != wrote {
			t.Errorf("%s: the tool's row: %q, want %q", c.name, got, wrote)
		}
		if rec, err := Record(at, tState(at), "merge", Sha([]byte("text\n")), f); (err == nil && rec.Status == RecordAppended) != c.read {
			t.Errorf("%s: the program's row: %+v %v", c.name, rec, err)
		}
		if got := rStatus(at, tState(at), f); got != want {
			t.Errorf("%s: its own bytes: %q, want %q", c.name, got, want)
		}
		tPut(t, f, "other\n")
		if got := rStatus(at, tState(at), f); got != moved {
			t.Errorf("%s: other bytes: %q, want %q", c.name, got, moved)
		}
		if n := len(tLedgerLines(t, at)); (n == 2) != c.read {
			t.Errorf("%s: %d rows", c.name, n)
		}
	}
}

// A row of the session's write that cannot be read never lets an older row answer who wrote a file last, or when the
// recorder first ran.
func TestWriterThatCannotBeRead(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.World(t)
	f := tPut(t, tShard(w, "a.md"), "text\n")
	row := tAgentRow(w, f, "text\n")
	row.Root, row.TS = w.Root, "2030-01-01T00:00:02Z"
	first := tSeal(row)
	row.Actor, row.AgentID, row.TS = ActorSession, "", "2030-01-01T00:00:01Z"
	second := tSeal(row)
	for _, c := range []struct {
		name, old, with string
		read            bool
	}{
		{"as it is", "", "", true}, {"another tool", `"tool":"Write"`, `"tool":"Edit"`, true},
		{"a damaged actor", `"session","agent_id"`, "\"sess\xffion\",\"agent_id\"", false}, {"a damaged ts", `"ts":"`, "\"ts\":\"\xff", false},
	} {
		tPut(t, record.ArtifactLedgerPath(w), first+fSwap(t, second, c.old, c.with))
		last, e1 := LastToolRow(w, tState(w), []string{f})
		ts, _, e2 := FirstToolTime(w, tState(w))
		if !c.read {
			tFault(t, c.name+": the last tool row", e1, CauseLedger)
			tFault(t, c.name+": the first tool time", e2, CauseLedger)
			continue
		}
		if e1 != nil || e2 != nil || last[0].Row.Actor != ActorSession || ts != row.TS {
			t.Errorf("%s: %+v %q %v %v", c.name, last, ts, e1, e2)
		}
	}
}
