package round

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

const waitDispatchTestSession = "0a1b2c3d-aaaa-bbbb-cccc-000000000001"

// waitDispatchScene is a project with a session of its own. Its World fails the test on a sleep or a lock.
type waitDispatchScene struct {
	t    *testing.T
	w    base.World
	c    *basetest.Control
	home string
	lead string
}

func waitDispatchNew(t *testing.T) *waitDispatchScene {
	t.Helper()
	w, c := basetest.World(t)
	return waitDispatchIn(t, w, c)
}

// waitDispatchIn is a scene in a project that is there, with a home directory of its own.
func waitDispatchIn(t *testing.T, w base.World, c *basetest.Control) *waitDispatchScene {
	t.Helper()
	s := &waitDispatchScene{t: t, w: w, c: c, home: t.TempDir()}
	s.w.Sleep = func(time.Duration) { t.Error("slept") }
	s.w.Lock = func(base.LockSpec) (func(), error) {
		t.Error("asked for a lock")
		return nil, errors.New("no lock here")
	}
	s.c.SetEnv("HOME", s.home)
	s.c.SetEnv(waitDispatchSessionEnv, waitDispatchTestSession)
	s.lead = filepath.Join(s.home, ".claude", "projects", record.TranscriptSlug(s.w.Root), waitDispatchTestSession+".jsonl")
	return s
}

func (s *waitDispatchScene) put(path, data string) {
	s.t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		s.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		s.t.Fatal(err)
	}
}

func (s *waitDispatchScene) ledger(rows ...string) {
	s.t.Helper()
	s.put(record.SpawnLedgerPath(s.w), strings.Join(rows, ""))
}

func (s *waitDispatchScene) meta(agent, data string) {
	s.t.Helper()
	s.put(record.TranscriptSubagentMetaPath(s.lead, agent), data)
}

// noCommand makes any command the World starts fail the test.
func (s *waitDispatchScene) noCommand() {
	s.w.Run = func(c base.Cmd) base.Out {
		s.t.Errorf("started %q", c.Argv)
		return base.Out{Err: errors.New("no command here")}
	}
}

// tree is every path under the project and the home directory with its bytes and the time it was written.
func (s *waitDispatchScene) tree() string {
	s.t.Helper()
	var b strings.Builder
	for _, top := range []string{s.w.Root, s.home} {
		err := filepath.WalkDir(top, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			info, err := d.Info()
			if err != nil {
				return err
			}
			var data []byte
			if info.Mode().IsRegular() {
				if data, err = os.ReadFile(p); err != nil {
					return err
				}
			}
			fmt.Fprintf(&b, "%s %v %d %q\n", p, info.Mode(), info.ModTime().UnixNano(), data)
			return nil
		})
		if err != nil {
			s.t.Fatal(err)
		}
	}
	return b.String()
}

func waitDispatchRowText(use, name, ts string) string {
	return string(record.SpawnEncode(record.SpawnRow{TS: ts, Name: name, Role: "dev", ToolUseID: use}))
}

const (
	waitDispatchTS1 = "2030-01-01T00:00:01Z"
	waitDispatchTS2 = "2030-01-01T00:00:02Z"
)

// want asks for one id's time: a cause of "" is ts, anything else that refusal.
func (s *waitDispatchScene) want(what, id, ledger, ts, cause string, fault bool) {
	s.t.Helper()
	d, got := waitDispatchAsk(s.w, id, ledger, new(string))
	if d != WaitDispatchTime(s.w, id, ledger) {
		s.t.Errorf("%s: the two readings differ", what)
	}
	if got != cause || d.Found != (cause == "") || d.TS != ts || d.Fault != fault || d.ID != id {
		s.t.Errorf("%s: %+v cause %q, want ts %q cause %q fault %v", what, d, got, ts, cause, fault)
	}
	if d.Cause != got || (d.Why == "" || d.Remedy == "") != d.Found || strings.ContainsAny(d.Why+d.Remedy, "\n\r") || d.Found != (d.Epoch > 0) {
		s.t.Errorf("%s: %+v", what, d)
	}
}

// A dispatch with a row is answered from the ledger alone: no session is needed and no command is started.
func TestWaitDispatchLedgerForms(t *testing.T) {
	s := waitDispatchNew(t)
	s.noCommand()
	s.c.SetEnv(waitDispatchSessionEnv, "")
	s.ledger(waitDispatchRowText("toolu_a", "dev", waitDispatchTS1), waitDispatchRowText("call_b", "", waitDispatchTS2),
		waitDispatchRowText("toolu_t", "twice", waitDispatchTS1), waitDispatchRowText("toolu_u", "twice", waitDispatchTS2),
		waitDispatchRowText("toolu_v", "", waitDispatchTS1), waitDispatchRowText("toolu_v", "", waitDispatchTS2),
		waitDispatchRowText("toolu_v", "first", waitDispatchTS2),
		waitDispatchRowText("", "unheld", waitDispatchTS1), waitDispatchRowText("toolu_s", "", "1893456001"),
		`{"tool_use_id": "toolu_w","ts":"2030-01-01T00:00:01Z"}`+"\n",
		`{"tool_use_id":"toolu_x","ts": "2030-01-01T00:00:01Z"}`+"\n",
		`{"tool_use_id":"toolu_y","ts":"2030-01-01T00:00:01Z","x":{"ts":"2030-01-01T00:00:02Z"}}`+"\n",
		`{"tool_use_id":"toolu_z","ts":"2030`+"\n")
	s.want("a tool-use id", "toolu_a", "", waitDispatchTS1, "", false)
	s.want("a local model's id", "call_b", "", waitDispatchTS2, "", false)
	s.want("a named teammate", "dev@team", "", waitDispatchTS1, "", false)
	s.want("no such name", "de@team", "", "", WaitDispatchCauseNoRow, false)
	s.want("a name in another case", "DEV@team", "", "", WaitDispatchCauseNoRow, false)
	s.want("a name on two rows", "twice@team", "", "", WaitDispatchCauseManyRows, false)
	s.want("either of its ids", "toolu_u", "", waitDispatchTS2, "", false)
	s.want("no such id", "toolu_c", "", "", WaitDispatchCauseNoRow, false)
	s.want("an id on more than one row", "toolu_v", "", "", WaitDispatchCauseManyRows, false)
	s.want("a name on one row whose id is on more", "first@team", "", "", WaitDispatchCauseManyRows, false)
	s.want("a row that holds no id", "unheld@team", "", "", WaitDispatchCauseNoToolUse, false)
	s.want("no name", "@team", "", "", WaitDispatchCauseID, false)
	s.want("a ts that is no stamp", "toolu_s", "", "", WaitDispatchCauseTime, false)
	s.want("a key spelled with a blank", "toolu_w", "", "", WaitDispatchCauseDamagedRow, false)
	s.want("a ts spelled with a blank", "toolu_x", "", "", WaitDispatchCauseTime, false)
	s.want("two ts", "toolu_y", "", "", WaitDispatchCauseTime, false)
	s.want("a line cut off", "toolu_z", "", "", WaitDispatchCauseDamagedRow, false)
	for _, bad := range []string{"", "toolu_a\t", "toolu_a\u00a0", "toolu_a ", " toolu_a", "toolu_a\n", "toolu_a toolu_u", "toolu_\u00e1"} {
		s.want("the id "+fmt.Sprintf("%q", bad), bad, "", "", WaitDispatchCauseID, false)
	}
}

func TestWaitDispatchLedgerFile(t *testing.T) {
	s := waitDispatchNew(t)
	s.noCommand()
	s.c.SetEnv(waitDispatchSessionEnv, "")
	own := record.SpawnLedgerPath(s.w)
	s.want("no ledger", "toolu_a", "", "", WaitDispatchCauseLedger, true)
	s.want("no ledger, a bad id", "a b", "", "", WaitDispatchCauseID, false)
	s.ledger("")
	s.want("an empty ledger", "toolu_a", "", "", WaitDispatchCauseNoRow, false)
	row := waitDispatchRowText("toolu_a", "dev", waitDispatchTS1)
	s.ledger(row, "\x00\n")
	s.want("a NUL byte", "toolu_a", "", "", WaitDispatchCauseLedger, true)
	s.ledger(row, "\n")
	s.want("the row", "toolu_a", "", waitDispatchTS1, "", false)

	other := filepath.Join(s.w.Root, "other.jsonl")
	s.put(other, waitDispatchRowText("toolu_a", "dev", waitDispatchTS2))
	s.want("another ledger", "toolu_a", other, waitDispatchTS2, "", false)
	s.want("another ledger, from where the caller stands", "toolu_a", "other.jsonl", waitDispatchTS2, "", false)
	s.want("a ledger that is not there", "toolu_a", other+"\nx", "", WaitDispatchCauseLedger, true)
	s.want("a directory", "toolu_a", s.w.Root, "", WaitDispatchCauseLedger, true)
	s.want("a device, which reads as empty", "toolu_a", "/dev/null", "", WaitDispatchCauseLedger, true)

	if err := os.Chmod(own, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := os.ReadFile(own); err != nil { // a superuser reads it all the same
		s.want("a ledger that may not be read", "toolu_a", "", "", WaitDispatchCauseLedger, true)
	}
	if err := os.Remove(own); err != nil {
		t.Fatal(err)
	}
	s.want("another ledger with no own one", "toolu_a", other, waitDispatchTS2, "", false)
}

func TestWaitDispatchAgentID(t *testing.T) {
	s := waitDispatchNew(t)
	s.ledger(waitDispatchRowText("toolu_a", "", waitDispatchTS1))
	s.want("no transcript of this session", "abc123", "", "", WaitDispatchCauseNoSession, true)
	s.put(s.lead, "{}\n")
	s.want("a session with no teammate", "abc123", "", "", WaitDispatchCauseNoAgent, false)
	s.meta("bad", "{")
	s.meta("abc123", `{"toolUseId":"toolu_a"}`)
	s.meta("named", `{"agentType":"dev"}`)
	s.meta("blank", `{"toolUseId": "toolu_a"}`)
	s.meta("gone", `{"toolUseId":"toolu_gone"}`)
	s.want("the agent id", "abc123", "", waitDispatchTS1, "", false)
	s.want("the start of one", "abc12", "", "", WaitDispatchCauseNoAgent, false)
	s.want("a named teammate's", "named", "", "", WaitDispatchCauseNamed, false)
	s.want("a key spelled with a blank", "blank", "", "", WaitDispatchCauseMetaFile, false)
	s.want("a dispatch with no row", "gone", "", "", WaitDispatchCauseNoRow, false)
	s.meta("nul", "{\"toolUseId\":\"toolu_a\"}\x00")
	s.want("a meta file that is no text", "nul", "", "", WaitDispatchCauseMetaFile, true)
	s.c.SetEnv(waitDispatchSessionEnv, "")
	s.want("no session", "abc123", "", "", WaitDispatchCauseNoSession, true)
	s.want("no session, the tool-use id", "toolu_a", "", waitDispatchTS1, "", false)
}

func TestWaitDispatchRoleless(t *testing.T) {
	const use, cut = waitDispatchUse, "2030-01-02T03:04:05Z"
	plain := waitDispatchLine(use, "Agent", `{"prompt":"go"}`, "") + "\n"
	s := waitDispatchNew(t)
	s.ledger(waitDispatchRowText("toolu_a", "", waitDispatchTS1))
	s.put(s.lead, plain)
	s.want("a dispatch that started nobody", use, "", "", WaitDispatchCauseNoRow, false)
	s.meta("abc123", `{"toolUseId":"`+use+`"}`)
	s.want("one line", use, "", cut, "", false)
	s.want("one line, by the agent id", "abc123", "", cut, "", false)
	s.put(s.lead, plain+plain)
	s.want("two lines", use, "", "", WaitDispatchCauseNoRow, false)
	s.put(s.lead, plain+waitDispatchEcho+`-blob","x":{"id":"`+use+`"}}`+"\n")
	s.want("an echo beside it", use, "", cut, "", false)
	s.put(s.lead, waitDispatchLine(use, "Agent", `{"subagent_type":"dev"}`, "")+"\n")
	s.want("a role", use, "", "", WaitDispatchCauseNoRow, false)
	s.put(s.lead, plain+"\x00\n")
	s.want("a transcript that is no text", use, "", "", WaitDispatchCauseTranscript, true)
	s.put(s.lead, plain)
	s.ledger(`{"tool_use_id": "` + use + `"}` + "\n")
	s.want("a ledger line that names it all the same", use, "", "", WaitDispatchCauseDamagedRow, false)
	s.ledger(waitDispatchRowText(use, "", waitDispatchTS1))
	s.want("the row comes first", use, "", waitDispatchTS1, "", false)
	if err := os.Remove(record.SpawnLedgerPath(s.w)); err != nil {
		t.Fatal(err)
	}
	s.want("no ledger at all", use, "", "", WaitDispatchCauseLedger, true)
}

func TestWaitDispatchResolve(t *testing.T) {
	s := waitDispatchNew(t)
	if rows, no := waitDispatchResolve(s.w, nil, new(string)); rows != nil || no != "" {
		t.Errorf("no id: %v %q", rows, no)
	}
	marked := string(record.SpawnEncode(record.SpawnRow{TS: waitDispatchTS2, Role: "remediator", ToolUseID: "toolu_a",
		Mark: "rendered", MarkFile: "x.md"}))
	s.ledger(marked, waitDispatchRowText("toolu_n", "dev", waitDispatchTS1), waitDispatchRowText("toolu_two", "", waitDispatchTS1))
	s.put(s.lead, waitDispatchLine(waitDispatchUse, "Agent", `{}`, "")+"\n")
	s.meta("aaa", `{"toolUseId":"toolu_a"}`)
	s.meta("free", `{"toolUseId":"`+waitDispatchUse+`"}`)
	s.meta("two1", `{"toolUseId":"toolu_two"}`)
	s.meta("two2", `{"toolUseId":"toolu_two"}`)
	s.meta("broken", `{`)
	rows, no := waitDispatchResolve(s.w, []string{"toolu_a", "aaa", "dev@team", waitDispatchUse}, new(string))
	if no != "" || len(rows) != 4 {
		t.Fatalf("%d row(s), %q", len(rows), no)
	}
	for i, want := range []struct {
		id, agent, use, ts string
		row                bool
	}{
		{"toolu_a", "aaa", "toolu_a", waitDispatchTS2, true},
		{"aaa", "aaa", "toolu_a", waitDispatchTS2, true},
		{"dev@team", "", "toolu_n", waitDispatchTS1, true},
		{waitDispatchUse, "free", waitDispatchUse, "2030-01-02T03:04:05Z", false},
	} {
		r := rows[i]
		transcript := ""
		if want.agent != "" {
			transcript = record.TranscriptSubagentPath(s.lead, want.agent)
		}
		if r.ID != want.id || r.Agent != want.agent || r.ToolUse != want.use || r.TS != want.ts || r.Epoch <= 0 ||
			(r.Row != nil) != want.row || r.Transcript != transcript {
			t.Errorf("%s: %+v", want.id, r)
		}
	}
	if r := rows[0].Row; r.Role != "remediator" || r.Mark != "rendered" || r.MarkFile != "x.md" || !r.Has("shard") || r.Shard != "" {
		t.Errorf("the ledger row: %+v", r)
	}

	// two teammates say the dispatch is theirs
	for _, id := range []string{"toolu_two", "two1", "two2"} {
		rows, no := waitDispatchResolve(s.w, []string{"toolu_a", id}, new(string))
		if rows != nil || !strings.Contains(no, fmt.Sprintf("%q", id)) || !strings.Contains(no, "toolu_two: agent-two1, agent-two2.") {
			t.Errorf("%s: %+v %q", id, rows, no)
		}
	}
	for _, bad := range []string{"toolu_gone", "a b", "zzz"} {
		rows, no := waitDispatchResolve(s.w, []string{"toolu_a", bad, "aaa"}, new(string))
		if rows != nil || !strings.Contains(no, fmt.Sprintf("%q", bad)) || strings.Contains(no, "\n") {
			t.Errorf("%q: %v %q", bad, rows, no)
		}
	}

	s.c.SetEnv(waitDispatchSessionEnv, "")
	rows, no = waitDispatchResolve(s.w, []string{"toolu_a"}, new(string))
	if no != "" || len(rows) != 1 || rows[0].Agent != "" || rows[0].Transcript != "" || rows[0].TS != waitDispatchTS2 {
		t.Errorf("no session: %+v %q", rows, no)
	}
	if _, no = waitDispatchResolve(s.w, []string{"aaa"}, new(string)); no == "" {
		t.Error("no session: an agent id resolved")
	}
}

func TestWaitDispatchTsVerb(t *testing.T) {
	s := waitDispatchNew(t)
	s.put(s.lead, "{}\n")
	s.meta("abc123", `{"toolUseId":"toolu_a"}`)
	other := filepath.Join(s.w.Root, "other.jsonl")
	s.put(other, waitDispatchRowText("toolu_a", "", waitDispatchTS2))
	run := func(args ...string) base.Result {
		t.Helper()
		before := s.tree()
		res := base.Call(s.w, WaitDispatchTsVerb, args...)
		if s.tree() != before {
			t.Errorf("%q changed the tree", args)
		}
		return res
	}
	bad := func(cause string, args ...string) {
		t.Helper()
		res := run(args...)
		if res.Exit != 2 || len(res.Values) != 1 || res.Values[WaitValueRefused] != cause || len(res.Printed) != 0 ||
			!strings.HasPrefix(string(res.PrintedErr), WaitDispatchTsVerb+": ") {
			t.Errorf("%q: %d %v %q %q, want %s", args, res.Exit, res.Values, res.Printed, res.PrintedErr, cause)
		}
	}
	good := func(ts string, args ...string) {
		t.Helper()
		res := run(args...)
		if res.Exit != 0 || string(res.Printed) != ts+"\n" || len(res.PrintedErr) != 0 || len(res.Values) != 1 ||
			res.Values[WaitValueTS] != ts {
			t.Errorf("%q: %d %v %q %q, want %s", args, res.Exit, res.Values, res.Printed, res.PrintedErr, ts)
		}
	}
	// With no ledger the directory it would stand in is not there, and is not made.
	bad(WaitDispatchCauseLedger, "toolu_a")
	good(waitDispatchTS2, "toolu_a", WaitLedgerFlag, other)
	s.ledger(waitDispatchRowText("toolu_a", "", waitDispatchTS1))
	good(waitDispatchTS1, "toolu_a")
	good(waitDispatchTS1, "abc123")
	good(waitDispatchTS2, WaitLedgerFlag, other, "toolu_a")
	good(waitDispatchTS2, "abc123", WaitLedgerFlag, "other.jsonl")
	bad(WaitDispatchCauseUsage)
	bad(WaitDispatchCauseUsage, "")
	bad(WaitDispatchCauseUsage, "toolu_a", "")
	bad(WaitDispatchCauseUsage, "toolu_a", "toolu_a")
	bad(WaitDispatchCauseUsage, "toolu_a", WaitLedgerFlag)
	bad(WaitDispatchCauseUsage, "toolu_a", WaitLedgerFlag, "")
	bad(WaitDispatchCauseUsage, "toolu_a", WaitLedgerFlag, other, WaitLedgerFlag, other)
	bad(WaitDispatchCauseUsage, WaitLedgerFlag, other)
	bad(WaitDispatchCauseUsage, "toolu_a", WaitSinceFlag, "1")
	bad(WaitDispatchCauseUsage, "-toolu_a")
	bad(WaitDispatchCauseUsage, "toolu_a", WaitLedgerFlag+"="+other)
	bad(WaitDispatchCauseID, "toolu_a toolu_a")
	bad(WaitDispatchCauseID, "toolu_a\n")
	bad(WaitDispatchCauseNoAgent, "TOOLU_a")
	bad(WaitDispatchCauseNoRow, "toolu_b")
	bad(WaitDispatchCauseLedger, "toolu_a", WaitLedgerFlag, s.w.Root)
	s.ledger(waitDispatchRowText("toolu_a", "", waitDispatchTS1), waitDispatchRowText("toolu_a", "", waitDispatchTS1))
	bad(WaitDispatchCauseManyRows, "toolu_a")
}
