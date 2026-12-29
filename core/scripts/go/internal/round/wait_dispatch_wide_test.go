package round

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

const (
	waitDispatchWideAt  = "2030-01-02T02:04:05Z"
	waitDispatchWideNot = "2030-01-02T02:00:00Z"
	waitDispatchWideRun = `{"type":"assistant","timestamp":"2030-01-02T02:04:05.123Z","message":{"id":"m","role":"assistant","content":[{"type":"tool_use","id":"toolu_r1","name":"Agent","input":{"prompt":"go"}}]}}` + "\n"
)

// waitDispatchWideCase is one state of a session's records and what the resolver answers for an id. The session has
// the teammates a1, whose dispatch has a row, and r1, whose has none and stands in the lead's transcript.
type waitDispatchWideCase struct {
	what, id string
	set      func(s *waitDispatchScene)
	cause    string // "" is the time waitDispatchWideAt
	fault    bool
	waits    bool // a wait resolves the id too
}

// moved puts the session's files under another project's name.
func (s *waitDispatchScene) moved(name string) {
	s.t.Helper()
	if err := os.Rename(filepath.Dir(s.lead), filepath.Join(filepath.Dir(filepath.Dir(s.lead)), name)); err != nil {
		s.t.Fatal(err)
	}
}

// session gives the session, with its files, another id.
func (s *waitDispatchScene) session(id string) {
	s.t.Helper()
	old := strings.TrimSuffix(s.lead, ".jsonl")
	for _, end := range []string{"", ".jsonl"} {
		if err := os.Rename(old+end, filepath.Join(filepath.Dir(old), id)+end); err != nil {
			s.t.Fatal(err)
		}
	}
	s.c.SetEnv(waitDispatchSessionEnv, id)
}

func (s *waitDispatchScene) gone(path string) {
	s.t.Helper()
	if err := os.RemoveAll(path); err != nil {
		s.t.Fatal(err)
	}
}

// second gives another project a session of the same id, whose teammate a1 is of the dispatch use.
func (s *waitDispatchScene) second(name, use string) {
	s.t.Helper()
	other := filepath.Join(filepath.Dir(filepath.Dir(s.lead)), name, filepath.Base(s.lead))
	s.put(other, "")
	s.put(record.TranscriptSubagentMetaPath(other, "a1"), `{"toolUseId":"`+use+`"}`)
}

// dangling gives another project a link to nothing, at name.
func (s *waitDispatchScene) dangling(project, name string) {
	s.t.Helper()
	at := filepath.Join(filepath.Dir(filepath.Dir(s.lead)), project, name)
	s.put(filepath.Dir(at)+"/x", "")
	if err := os.Symlink("nowhere", at); err != nil {
		s.t.Fatal(err)
	}
}

func waitDispatchWideCases() []waitDispatchWideCase {
	type scene = *waitDispatchScene
	row := waitDispatchRowText("toolu_a1", "n1", waitDispatchWideAt)
	run := waitDispatchWideRun
	led := func(rows ...string) func(scene) { return func(s scene) { s.ledger(rows...) } }
	lead := func(data string) func(scene) { return func(s scene) { s.put(s.lead, data) } }
	meta := func(agent, data string) func(scene) { return func(s scene) { s.meta(agent, data) } }
	beside := func(data string) func(scene) { // the transcript, beside a damaged file of a teammate that nobody asks for
		return func(s scene) {
			s.meta("zz", "\x00")
			s.put(s.lead, data)
		}
	}
	noSession := func(s scene) { s.c.SetEnv(waitDispatchSessionEnv, "") }
	elsewhere := func(s scene) {
		dir := filepath.Join(s.home, "mates")
		s.put(dir+"/agent-a1.meta.json", `{"toolUseId":"toolu_a1"}`)
		s.c.SetEnv(waitDispatchDirEnv, dir)
	}
	emptyDir := func(s scene) {
		elsewhere(s)
		s.gone(s.home + "/mates/agent-a1.meta.json")
	}
	const twoLines = "{\"toolUseId\":\"toolu_a1\",\n\"x\":{\"toolUseId\":\"toolu_a1\"}}"
	return []waitDispatchWideCase{
		{"all in order, by the agent id", "a1", nil, "", false, true},
		{"all in order, without a row", "toolu_r1", nil, "", false, true},
		{"no such teammate", "a2", nil, WaitDispatchCauseNoAgent, false, false},
		{"no such dispatch", "toolu_zz", nil, WaitDispatchCauseNoRow, false, false},

		// other letters
		{"the agent id in other letters", "A1", nil, "", false, false},
		{"the meta file in other letters", "a1", func(s scene) {
			s.gone(record.TranscriptSubagentMetaPath(s.lead, "a1"))
			s.meta("A1", `{"toolUseId":"toolu_a1"}`)
		}, "", false, false},

		// the ledger
		{"a row and its twin with the id escaped", "a1", led(row, strings.Replace(row, "toolu_a1", `toolu\u005fa1`, 1)), "", false, false},
		{"a row and a twin with a blank", "toolu_a1", led(row, `{"tool_use_id": "toolu_a1"}`+"\n"), "", false, false},
		{"two rows", "a1", led(row, row), WaitDispatchCauseManyRows, false, false},
		{"a cut row and an escaped twin", "a1", led(row[:len(row)-6]+"\n", strings.Replace(row, "toolu_a1", `toolu\u005fa1`, 1)), WaitDispatchCauseUnsure, false, false},
		{"a row cut short", "a1", led(row[:len(row)-6] + "\n"), WaitDispatchCauseDamagedRow, false, false},
		{"a day that is none", "a1", led(strings.Replace(row, "2030-01-02", "2029-02-30", 1)), WaitDispatchCauseTime, false, false},
		{"a time before 1970", "a1", led(strings.Replace(row, "2030-01-02", "1969-01-01", 1)), WaitDispatchCauseTime, false, false},
		{"text after the time's Z", "a1", led(strings.Replace(row, waitDispatchWideAt, waitDispatchWideAt+"x", 1)), WaitDispatchCauseTime, false, false},
		{"two times in one row", "a1", led(strings.Replace(row, "{", `{"ts":"2031-01-01T00:00:00Z",`, 1)), WaitDispatchCauseTime, false, false},
		{"text after the row", "a1", led(strings.TrimSuffix(row, "\n") + " x\n"), WaitDispatchCauseDamagedRow, false, false},
		{"a byte-order mark before the row", "a1", led("\ufeff" + row), WaitDispatchCauseDamagedRow, false, false},
		{"a name with nothing after the @", "n1@", nil, "", false, false},
		{"a name and two teams", "n1@b@c", nil, "", false, false},
		{"a name with nothing after the @ and a cut row", "n1@", led(row[:len(row)-6] + "\n"), WaitDispatchCauseUnsure, false, false},
		{"no name before the @", "@b", nil, WaitDispatchCauseID, false, false},
		{"no session, a name with nothing after the @", "n1@", noSession, "", false, false},
		{"no session, a row and its twin with the id escaped", "toolu_a1", func(s scene) {
			noSession(s)
			s.ledger(row, strings.Replace(row, "toolu_a1", `toolu\u005fa1`, 1))
		}, "", false, false},
		{"two projects, a name with nothing after the @", "n1@", func(s scene) { s.second("-other-project", "toolu_a1") }, "", false, false},

		{"rows that end in a carriage return", "A1", led(strings.TrimSuffix(row, "\n") + "\r\n"), "", false, false},
		{"a tab in the time", "a1", led(strings.Replace(row, waitDispatchWideAt, "2030-01-02\t02:04:05Z", 1)), WaitDispatchCauseDamagedRow, false, false},
		{"a wide blank after the time, by a name and nothing after the @", "n1@", led(strings.Replace(row, waitDispatchWideAt, waitDispatchWideAt+"\u00a0", 1)), WaitDispatchCauseUnsure, false, false},
		{"a row that is no text", "a1", led(strings.Replace(row, `"dev"`, "\"\xff\"", 1)), WaitDispatchCauseDamagedRow, false, false},
		{"a row that is no text, by a name and nothing after the @", "n1@", led(strings.Replace(row, `"dev"`, "\"\xff\"", 1)), WaitDispatchCauseUnsure, false, false},
		{"a ledger with a NUL byte", "a1", led(row, "\x00\n"), WaitDispatchCauseLedger, true, false},
		// where the session's files are
		{"the lead's transcript gone", "a1", func(s scene) { s.gone(s.lead) }, "", false, false},
		{"the lead's transcript gone, no such teammate", "a2", func(s scene) { s.gone(s.lead) }, WaitDispatchCauseNoAgent, false, false},
		{"the lead's transcript gone, a dispatch without a row", "toolu_r1", func(s scene) { s.gone(s.lead) }, WaitDispatchCauseNoRow, false, false},
		{"nothing of the session", "a1", func(s scene) { s.gone(filepath.Dir(s.lead)) }, WaitDispatchCauseNoSession, true, false},
		{"under another project", "a1", func(s scene) { s.moved("-other-project") }, "", false, false},
		{"under another project, no such teammate", "a2", func(s scene) { s.moved("-other-project") }, WaitDispatchCauseNoAgent, false, false},
		{"under another project, a dispatch without a row", "toolu_r1", func(s scene) { s.moved("-other-project") }, "", false, false},
		{"under another project, a teammate started by name", "a3", func(s scene) {
			s.meta("a3", `{"agentType":"dev"}`)
			s.moved("-other-project")
		}, WaitDispatchCauseNamed, false, false},
		{"under two projects", "a1", func(s scene) { s.second("-other-project", "toolu_a1") }, WaitDispatchCauseTranscript, true, false},
		{"under two projects, a teammate neither started", "a2", func(s scene) { s.second("-other-project", "toolu_a1") }, WaitDispatchCauseNoAgent, false, false},
		{"under two projects, a dispatch neither knows", "toolu_zz", func(s scene) { s.second("-other-project", "toolu_a1") }, WaitDispatchCauseNoRow, false, false},
		{"under two projects, an oddly spelled ledger line of a dispatch neither knows", "toolu_zz", func(s scene) {
			s.second("-other-project", "toolu_a1")
			s.ledger(row, `{"tool_use_id": "toolu_zz"}`+"\n")
		}, WaitDispatchCauseDamagedRow, false, false},
		{"under two projects, a teammate one of them started", "a1", func(s scene) {
			s.second("-other-project", "toolu_a1")
			s.gone(record.TranscriptSubagentMetaPath(filepath.Join(record.TranscriptProjectsDir(s.w), "-other-project", filepath.Base(s.lead)), "a1"))
		}, WaitDispatchCauseTranscript, true, false},
		{"under two projects, a time in one of them", "toolu_r1", func(s scene) { s.second("-other-project", "toolu_a1") }, WaitDispatchCauseTranscript, true, false},
		{"under two projects, started by name in the last", "a3", func(s scene) {
			s.second("-other-project", "toolu_a1")
			s.meta("a3", `{"agentType":"dev"}`)
			s.second("zz-project", "toolu_a1")
		}, WaitDispatchCauseNamed, false, false},
		{"under two projects, a meta file cut short in one", "a3", func(s scene) {
			s.second("-other-project", "toolu_a1")
			s.meta("a3", `{"agentType":"d`)
		}, WaitDispatchCauseTranscript, true, false},
		{"teammates under two projects and no transcript", "a1", func(s scene) {
			s.second("-other-project", "toolu_a1")
			s.gone(s.lead)
			s.gone(filepath.Join(filepath.Dir(filepath.Dir(s.lead)), "-other-project", filepath.Base(s.lead)))
		}, WaitDispatchCauseTranscript, true, false},
		{"teammates of two dispatches under two projects", "a1", func(s scene) {
			s.ledger(row, waitDispatchRowText("toolu_b", "", waitDispatchWideNot))
			s.second("-a-project", "toolu_b")
			s.gone(filepath.Join(filepath.Dir(filepath.Dir(s.lead)), "-a-project", filepath.Base(s.lead)))
		}, WaitDispatchCauseManyTimes, false, true},

		// the variable
		{"the variable and no session", "a1", func(s scene) {
			s.c.SetEnv(waitDispatchDirEnv, record.TranscriptSubagentDir(s.lead))
			s.c.SetEnv(waitDispatchSessionEnv, "")
		}, "", false, false},
		{"the variable, no session and no such teammate", "a2", func(s scene) {
			s.c.SetEnv(waitDispatchDirEnv, record.TranscriptSubagentDir(s.lead))
			s.c.SetEnv(waitDispatchSessionEnv, "")
		}, WaitDispatchCauseNoAgent, false, false},
		{"the variable, no session, a dispatch without a row", "toolu_r1", func(s scene) {
			s.c.SetEnv(waitDispatchDirEnv, record.TranscriptSubagentDir(s.lead))
			s.c.SetEnv(waitDispatchSessionEnv, "")
		}, "", false, false},
		{"a directory of another name", "a1", func(s scene) {
			elsewhere(s)
			s.c.SetEnv(waitDispatchSessionEnv, "")
		}, "", false, false},
		{"the variable and the session give two times", "a1", func(s scene) {
			elsewhere(s)
			s.ledger(row, waitDispatchRowText("toolu_b", "", waitDispatchWideNot))
			s.meta("a1", `{"toolUseId":"toolu_b"}`)
		}, WaitDispatchCauseManyTimes, false, true},

		{"the variable names a directory without the teammate", "a1", emptyDir, WaitDispatchCauseTranscript, true, true},
		{"the variable names a directory without it, a dispatch without a row", "toolu_r1", emptyDir, WaitDispatchCauseTranscript, true, true},
		{"the variable names a directory without it, a dispatch with a row", "toolu_a1", emptyDir, "", false, true},
		{"the variable names nothing that is there", "a1", func(s scene) { s.c.SetEnv(waitDispatchDirEnv, s.home+"/none") }, WaitDispatchCauseTranscript, true, true},
		{"the variable names one where it was started by name", "a1", func(s scene) {
			elsewhere(s)
			s.put(s.home+"/mates/agent-a1.meta.json", `{"agentType":"dev"}`)
		}, WaitDispatchCauseTranscript, true, true},
		{"the variable with a slash after it, a dispatch without a row", "toolu_r1", func(s scene) {
			s.c.SetEnv(waitDispatchDirEnv, record.TranscriptSubagentDir(s.lead)+"/")
		}, WaitDispatchCauseTranscript, true, true},
		{"a second directory without the teammate", "a1", func(s scene) {
			s.put(filepath.Join(record.TranscriptProjectsDir(s.w), "-a-first", waitDispatchTestSession, "subagents", "x"), "")
		}, WaitDispatchCauseTranscript, true, true},
		{"a session id with a blank in it", "a1", func(s scene) { s.session("s 1") }, WaitDispatchCauseTranscript, true, false},
		{"a session id with a wide blank in it", "a1", func(s scene) { s.session("s\u00a01") }, WaitDispatchCauseTranscript, true, false},
		{"a session id that opens with a dot", "a1", func(s scene) { s.session(".s1") }, WaitDispatchCauseTranscript, true, false},

		// the meta file
		{"a meta file cut short", "a1", meta("a1", `{"toolUseId":"toolu_a1","x`), WaitDispatchCauseMetaFile, false, false},
		{"a cut meta file by other letters", "A1", meta("a1", `{"toolUseId":"toolu_a1","x`), WaitDispatchCauseUnsure, false, false},
		{"two lines of the id, by other letters", "A1", meta("a1", twoLines), WaitDispatchCauseMetaFile, false, false},
		{"two lines of the id", "a1", meta("a1", twoLines), WaitDispatchCauseMetaFile, false, false},
		{"an empty id and another line's, by other letters", "A1", meta("a1", "{\"toolUseId\":\"\",\n\"x\":{\"toolUseId\":\"toolu_gone\"}}"), WaitDispatchCauseMetaFile, false, false},
		{"two lines of the id where the variable says", "a1", func(s scene) {
			elsewhere(s)
			s.gone(record.TranscriptSubagentMetaPath(s.lead, "a1"))
			s.put(s.home+"/mates/agent-a1.meta.json", twoLines)
		}, WaitDispatchCauseMetaFile, false, false},
		{"two lines of the id under another of two projects", "a1", func(s scene) {
			s.second("-other-project", "toolu_a1")
			s.gone(filepath.Join(record.TranscriptProjectsDir(s.w), "-other-project", filepath.Base(s.lead)))
			s.gone(record.TranscriptSubagentMetaPath(s.lead, "a1"))
			s.put(record.TranscriptSubagentMetaPath(filepath.Join(record.TranscriptProjectsDir(s.w), "-other-project", filepath.Base(s.lead)), "a1"), twoLines)
		}, WaitDispatchCauseMetaFile, false, false},
		{"its own file with a NUL byte", "a1", meta("a1", "{\"toolUseId\":\"toolu_a1\"}\x00"), WaitDispatchCauseMetaFile, true, false},
		{"its own file with a NUL byte, by other letters", "A1", meta("a1", "{\"toolUseId\":\"toolu_a1\"}\x00"), WaitDispatchCauseMetaFile, true, false},
		{"a meta file named for nobody", "toolu_r1", func(s scene) {
			s.gone(record.TranscriptSubagentMetaPath(s.lead, "r1"))
			s.meta("", `{"toolUseId":"toolu_r1"}`)
		}, WaitDispatchCauseUnsure, false, false},
		{"a teammate started by name", "a1", meta("a1", `{"agentType":"dev","description":"d"}`), WaitDispatchCauseNamed, false, false},
		{"a named one's file cut short", "a1", meta("a1", `{"agentType":"dev","descr`), WaitDispatchCauseMetaFile, false, false},
		{"an empty id", "a1", meta("a1", `{"agentType":"dev","toolUseId":""}`), WaitDispatchCauseMetaFile, false, false},
		{"a blank after the colon", "a1", meta("a1", `{"toolUseId": "toolu_a1"}`), WaitDispatchCauseMetaFile, false, false},
		{"an escaped key", "a1", meta("a1", `{"toolUse\u0049d":"toolu_a1"}`), WaitDispatchCauseMetaFile, false, false},
		{"a nested id", "a1", meta("a1", `{"x":{"toolUseId": "toolu_a1"}}`), WaitDispatchCauseMetaFile, false, false},
		{"an empty object", "a1", meta("a1", `{}`), WaitDispatchCauseMetaFile, false, false},
		{"an empty file", "a1", meta("a1", ``), WaitDispatchCauseMetaFile, false, false},
		{"bytes that are no text", "a1", meta("a1", `{"agentType":"`+"\xff"+`"}`), WaitDispatchCauseMetaFile, false, false},
		{"another's file with a NUL byte", "toolu_r1", meta("zz", "\x00"), WaitDispatchCauseMetaFile, true, false},
		{"another's file with a NUL byte, under another project", "toolu_r1", func(s scene) {
			s.meta("zz", "\x00")
			s.moved("-other-project")
		}, WaitDispatchCauseMetaFile, true, false},
		{"another's file with a NUL byte, a dispatch the transcript does not name", "toolu_r1", beside(""), WaitDispatchCauseNoRow, false, false},
		{"another's file with a NUL byte, an agent whose dispatch the transcript does not name", "a1", func(s scene) {
			beside(run)(s)
			s.ledger(waitDispatchRowText("toolu_b", "", waitDispatchWideNot))
		}, WaitDispatchCauseNoRow, false, false},
		{"another's file with a NUL byte, an id its own file and the transcript spell with an escape", "a9", func(s scene) {
			beside(strings.Replace(run, "toolu_r1", `toolu\u005fr1`, 1))(s)
			s.meta("a9", `{"toolUseId":"toolu\u005fr1"}`)
			s.moved("-other-project")
			s.c.SetEnv(waitDispatchDirEnv, record.TranscriptSubagentDir(filepath.Join(filepath.Dir(filepath.Dir(s.lead)), "-other-project", filepath.Base(s.lead))))
		}, WaitDispatchCauseMetaFile, true, false},
		{"another's file with a NUL byte, an id its own file alone spells with an escape", "a9", func(s scene) {
			beside(run)(s)
			s.meta("a9", `{"toolUseId":"toolu\u005Fr1"}`)
			s.moved("-other-project")
		}, WaitDispatchCauseMetaFile, true, false},
		{"under two projects, a link to nothing in one", "a1", func(s scene) { s.dangling("-a-project", waitDispatchTestSession+"/subagents") }, WaitDispatchCauseTranscript, true, true},
		{"under two projects, a link to nothing in one, a dispatch without a row", "toolu_r1", func(s scene) { s.dangling("-a-project", waitDispatchTestSession+"/subagents") }, WaitDispatchCauseTranscript, true, true},
		{"under two projects, a link to nothing as the transcript of one", "a1", func(s scene) { s.dangling("-a-project", waitDispatchTestSession+".jsonl") }, WaitDispatchCauseTranscript, true, true},
		{"another's file with a NUL byte, a transcript that quotes a record of it", "toolu_r1", beside(`{"text":"| toolu_r1 | {\"id\":\"toolu_r1\"}"}` + "\n"), WaitDispatchCauseNoRow, false, false},
		{"another's file with a NUL byte, a transcript that names a longer id", "toolu_r1", beside(strings.Replace(run, "toolu_r1", "toolu_r12", 1)), WaitDispatchCauseNoRow, false, false},
		{"another's file with a NUL byte, a line cut short", "toolu_r1", beside(run[:len(run)-6] + "\n"), WaitDispatchCauseMetaFile, true, false},
		{"another's file with a NUL byte, a line cut short in the id's string", "toolu_r1", beside(run[:strings.Index(run, "toolu_r1")+8]), WaitDispatchCauseMetaFile, true, false},
		{"another's file with a NUL byte, a line with a blank", "toolu_r1", beside(strings.Replace(run, `"id":"toolu`, `"id": "toolu`, 1)), WaitDispatchCauseMetaFile, true, false},
		{"another's file with a NUL byte, a line with the id escaped", "toolu_r1", beside(strings.Replace(run, "toolu_r1", `toolu\u005fr1`, 1)), WaitDispatchCauseMetaFile, true, false},
		{"another's file with a NUL byte, only the answer to it", "toolu_r1", beside(`{"type":"user","message":{"content":[{"tool_use_id":"toolu_r1","type":"tool_result"}]}}` + "\n"), WaitDispatchCauseMetaFile, true, false},
		{"another's file with a NUL byte, and the transcript with one", "toolu_r1", beside("\x00\n"), WaitDispatchCauseMetaFile, true, false},
		{"another's file with a NUL byte, and no transcript", "toolu_r1", func(s scene) {
			beside("")(s)
			s.gone(s.lead)
		}, WaitDispatchCauseMetaFile, true, false},
		{"its teammate's file with a NUL byte, a dispatch the transcript does not name", "toolu_r1", func(s scene) {
			s.put(s.lead, "")
			s.meta("r1", "{\"toolUseId\":\"toolu_r1\"}\x00")
		}, WaitDispatchCauseMetaFile, true, false},
		{"another's file with a NUL byte, a dispatch with a row", "a1", meta("zz", "\x00"), "", false, false},

		// the lead's line
		{"a transcript with a NUL byte", "toolu_r1", lead(run + "\x00\n"), WaitDispatchCauseTranscript, true, false},
		{"a line cut short", "toolu_r1", lead(run[:len(run)-6] + "\n"), WaitDispatchCauseUnsure, false, false},
		{"a side line", "toolu_r1", lead(strings.Replace(run, `"type"`, `"isSidechain":true,"type"`, 1)), WaitDispatchCauseUnsure, false, false},
		{"a line of two times", "toolu_r1", lead(strings.Replace(run, `"message"`, `"x":{"timestamp":"2030-01-02T02:00:00.000Z"},"message"`, 1)), WaitDispatchCauseUnsure, false, false},
		{"another tool's line", "toolu_r1", lead(strings.Replace(run, `"Agent"`, `"Bash"`, 1)), WaitDispatchCauseUnsure, false, false},
		{"a role spelled with an escape", "toolu_r1", lead(strings.Replace(run, `"prompt"`, `"subagent\u005ftype"`, 1)), WaitDispatchCauseUnsure, false, false},
		{"a line that is no text", "toolu_r1", lead(strings.Replace(run, `"go"`, "\"\xff\"", 1)), WaitDispatchCauseUnsure, false, false},
		{"a second line with a blank", "toolu_r1", lead(run + strings.Replace(run, `"id":"toolu`, `"id": "toolu`, 1)), WaitDispatchCauseUnsure, false, false},
		{"a role", "toolu_r1", lead(strings.Replace(run, `"prompt"`, `"subagent_type"`, 1)), WaitDispatchCauseNoRow, false, false},
		{"the directory of the role files", "toolu_r1", lead(strings.Replace(run, `"go"`, `"no team-roles/ path"`, 1)), "", false, true},
		{"a role file", "toolu_r1", lead(strings.Replace(run, `"go"`, `"read team-roles/dev.md"`, 1)), WaitDispatchCauseNoRow, false, false},
		{"a role line", "toolu_r1", lead(strings.Replace(run, `"go"`, `"go\nrole: dev"`, 1)), WaitDispatchCauseNoRow, false, false},
		{"a line cut short that names the directory of the role files", "toolu_r1", lead(strings.TrimSuffix(strings.Replace(run, `"go"`, `"no team-roles/ path"`, 1), "}]}}\n") + "\n"), WaitDispatchCauseUnsure, false, false},
		{"a line cut short that names a role file", "toolu_r1", lead(strings.TrimSuffix(strings.Replace(run, `"go"`, `"read team-roles/dev.md"`, 1), "}]}}\n") + "\n"), WaitDispatchCauseUnsure, false, false},
		{"two lines", "toolu_r1", lead(run + run), WaitDispatchCauseNoRow, false, false},
		{"a ledger line that names it with a blank, and a name in other letters", "R1", led(row, `{"tool_use_id": "toolu_r1"}`+"\n"), WaitDispatchCauseUnsure, false, false},
	}
}

// waitDispatchWideScene is the state of one case in a project that other cases have used: the ledger, the home directory
// and the environment, all that a case sets, are its own.
func waitDispatchWideScene(t *testing.T, w base.World, control *basetest.Control, c waitDispatchWideCase) *waitDispatchScene {
	s := waitDispatchIn(t, w, control)
	s.c.SetEnv(waitDispatchDirEnv, "")
	s.gone(record.SpawnLedgerPath(s.w))
	s.ledger(waitDispatchRowText("toolu_a1", "n1", waitDispatchWideAt))
	s.put(s.lead, waitDispatchWideRun)
	s.meta("a1", `{"toolUseId":"toolu_a1","agentType":"x"}`)
	s.meta("r1", `{"toolUseId":"toolu_r1","agentType":"x"}`)
	if c.set != nil {
		c.set(s)
	}
	return s
}

// waitDispatchWideWorld is a project whose repository answers each question once: the cases ask it the same one, and
// none of them changes the repository. A command that is no question to git fails the test.
func waitDispatchWideWorld(t *testing.T) (base.World, *basetest.Control) {
	t.Helper()
	w, control := basetest.World(t)
	run, known := w.Run, map[string]base.Out{}
	w.Run = func(c base.Cmd) base.Out {
		if len(c.Argv) < 2 || c.Argv[0] != "git" || c.Argv[1] != "rev-parse" {
			t.Errorf("started %q", c.Argv)
		}
		key := fmt.Sprintf("%q %q", c.Dir, c.Argv)
		if _, asked := known[key]; !asked {
			known[key] = run(c)
		}
		return known[key]
	}
	return w, control
}

// waitDispatchFolds says whether the disk opens a file by its name in other letters.
func waitDispatchFolds(t *testing.T) bool {
	dir := t.TempDir()
	if err := os.WriteFile(dir+"/a", nil, 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := os.Stat(dir + "/A")
	return err == nil
}

func TestWaitDispatchWide(t *testing.T) {
	folds := waitDispatchFolds(t)
	w, control := waitDispatchWideWorld(t)
	for _, c := range waitDispatchWideCases() {
		t.Run(c.what, func(t *testing.T) {
			if strings.Contains(c.what, "other letters") && !folds {
				t.Skip("this disk opens a file by its stored name alone")
			}
			s := waitDispatchWideScene(t, w, control, c)
			ts := ""
			if c.cause == "" {
				ts = waitDispatchWideAt
			}
			before := s.tree()
			s.want(c.what, c.id, "", ts, c.cause, c.fault)
			if d := WaitDispatchTime(s.w, c.id, ""); d.Note != "" {
				t.Errorf("a note: %q", d.Note)
			}
			if s.tree() != before {
				t.Error("the reading wrote something")
			}
			// what a wait goes by is no wider than it was
			if rows, no := waitDispatchResolve(s.w, []string{c.id}, new(string)); (no == "") != c.waits || (len(rows) == 1) != c.waits {
				t.Errorf("a wait: %+v %q", rows, no)
			}
		})
	}
}

// A directory that may not be looked at is no session without teammates.
func TestWaitDispatchWideUnread(t *testing.T) {
	w, control := waitDispatchWideWorld(t)
	s := waitDispatchWideScene(t, w, control, waitDispatchWideCase{})
	s.gone(s.lead)
	top := record.TranscriptProjectsDir(s.w)
	readable := s.w.FS
	for _, path := range []string{top, record.TranscriptSubagentDir(s.lead), record.TranscriptSubagentMetaPath(s.lead, "a1")} {
		s.w.FS = waitUnreadFS{readable, func(p string) bool { return p == path }}
		s.want("unread "+path, "a1", "", "", WaitDispatchCauseTranscript, true)
	}
	// a file that cannot be read beside one that is no text: nothing is known, whatever the transcript names
	s.meta("b", "\x00")
	s.put(s.lead, "")
	s.w.FS = waitUnreadFS{readable, func(p string) bool { return p == record.TranscriptSubagentMetaPath(s.lead, "r1") }}
	s.want("unread beside a damaged one", "toolu_r1", "", "", WaitDispatchCauseTranscript, true)
	s.w.FS = readable
	s.want("damaged alone", "toolu_r1", "", "", WaitDispatchCauseNoRow, false)
	s.want("read", "a1", "", waitDispatchWideAt, "", false)
}

// A directory of another project that cannot be looked into is passed over beside the one place of the session, and is
// named; the answer is no other than without it. Beside no place, or two, nothing is known.
func TestWaitDispatchWideClosed(t *testing.T) {
	w, control := waitDispatchWideWorld(t)
	second := func(s *waitDispatchScene) { s.second("-other-project", "toolu_a1") }
	for _, c := range []struct {
		what, id string
		set      func(s *waitDispatchScene)
		cause    string
		fault    bool
		named    bool
	}{
		{"a teammate", "a1", nil, "", false, true},
		{"a dispatch without a row", "toolu_r1", nil, "", false, true},
		{"two directories closed", "a1", nil, "", false, true},
		{"no such teammate", "a2", nil, WaitDispatchCauseNoAgent, false, true},
		{"no such dispatch", "toolu_zz", nil, WaitDispatchCauseNoRow, false, true},
		{"a dispatch with a row", "toolu_a1", nil, "", false, false},
		{"a damaged record", "a1", func(s *waitDispatchScene) { s.meta("a1", `{"toolUseId":"toolu_a1","x`) }, WaitDispatchCauseMetaFile, false, true},
		{"nothing of the session elsewhere", "a1", func(s *waitDispatchScene) { s.gone(filepath.Dir(s.lead)) }, WaitDispatchCauseTranscript, true, false},
		{"two places, a time", "a1", second, WaitDispatchCauseTranscript, true, false},
		{"two places, no such teammate", "a2", second, WaitDispatchCauseTranscript, true, false},
		{"its transcript is seen there", "a1", func(s *waitDispatchScene) { s.second("-a\nclosed", "toolu_a1") }, WaitDispatchCauseTranscript, true, false},
		{"its transcript is seen there, no such teammate", "a2", func(s *waitDispatchScene) { s.second("-a\nclosed", "toolu_a1") }, WaitDispatchCauseTranscript, true, false},
		{"its transcript is seen there, no such dispatch", "toolu_zz", func(s *waitDispatchScene) { s.second("-a\nclosed", "toolu_a1") }, WaitDispatchCauseTranscript, true, false},
		{"its own directory is seen there, no such dispatch", "toolu_zz", func(s *waitDispatchScene) { s.second("-a\nclosed", "toolu_a1") }, WaitDispatchCauseTranscript, true, false},
		{"a link to nothing as its transcript is seen there", "a1", func(s *waitDispatchScene) { s.dangling("-a\nclosed", waitDispatchTestSession+".jsonl") }, WaitDispatchCauseTranscript, true, false},
		{"its own directory is seen there", "a1", func(s *waitDispatchScene) { s.second("-a\nclosed", "toolu_a1") }, WaitDispatchCauseTranscript, true, false},
		{"its own directory is seen there, no such teammate", "a2", func(s *waitDispatchScene) { s.second("-a\nclosed", "toolu_a1") }, WaitDispatchCauseTranscript, true, false},
		{"the variable", "a1", func(s *waitDispatchScene) {
			s.c.SetEnv(waitDispatchDirEnv, record.TranscriptSubagentDir(s.lead))
		}, "", false, false},
	} {
		s := waitDispatchWideScene(t, w, control, waitDispatchWideCase{set: c.set})
		shut := filepath.Join(record.TranscriptProjectsDir(s.w), "-a\nclosed")
		s.put(shut+"/x", "")
		names := base.ShownName(shut)
		if c.what == "two directories closed" {
			s.put(shut+"2/x", "")
			names += ", " + base.ShownName(shut+"2")
		}
		s.w.FS = waitUnreadFS{s.w.FS, func(p string) bool {
			seen := strings.Contains(c.what, "transcript is seen") && strings.HasSuffix(p, ".jsonl") ||
				strings.Contains(c.what, "directory is seen") && strings.HasSuffix(p, "/"+waitDispatchTestSession)
			return (strings.HasPrefix(p, shut+"/") || strings.HasPrefix(p, shut+"2/")) && !seen
		}}
		ts := ""
		if c.cause == "" {
			ts = waitDispatchWideAt
		}
		s.want(c.what, c.id, "", ts, c.cause, c.fault)
		d := WaitDispatchTime(s.w, c.id, "")
		if want := "could not be looked into for this session: " + names; (d.Note != "") != c.named || c.named && d.Note != want ||
			strings.Contains(d.Why, "could not be looked into") {
			t.Errorf("%s: %+v", c.what, d)
		}
		if c.named {
			res := base.Call(s.w, WaitDispatchTsVerb, c.id)
			if (res.Exit == 0) != d.Found || !strings.HasPrefix(string(res.PrintedErr), WaitDispatchTsVerb+": "+d.Note+"\n") {
				t.Errorf("%s: the verb: %d %q %q", c.what, res.Exit, res.Printed, res.PrintedErr)
			}
		}
	}
}

// A line of the lead's transcript that is damaged still tells the budget check a time where its own timestamp is whole
// in it. The answer is a refusal all the same, for the verb and for a wait, and a time in any other text is none.
func TestWaitDispatchDamagedLead(t *testing.T) {
	const at = `"timestamp":"2030-01-02T02:04:05.123Z"`
	const said = `"message":{"id":"m","role":"assistant","content":[{"type":"tool_use","id":"toolu_r1","name":"Agent","input":{"prompt":"go`
	const first, last, end = `{"type":"assistant",` + at + `,` + said, `{"type":"assistant",` + said, `"}}]}`
	whole := last + end + `,` + at + `}`
	put := func(data string) func(*waitDispatchScene) {
		return func(s *waitDispatchScene) { s.put(s.lead, data) }
	}
	unsure, unread, none := WaitDispatchCauseUnsure, WaitDispatchCauseTranscript, WaitDispatchCauseNoRow
	w, control := waitDispatchWideWorld(t)
	for _, c := range []struct {
		what, cause string
		line        int // 0: no time is given
		set         func(*waitDispatchScene)
	}{
		{"cut behind the timestamp", unsure, 2, put("{}\n" + first + "\n")},
		{"cut behind the timestamp, no line end", unsure, 1, put(first)},
		{"cut before the timestamp", none, 0, put(last + "\n")},
		{"cut in the timestamp", none, 0, put(last + end + `,"timestamp":"2030-01-02T02:04:05.123Z` + "\n")},
		{"cut behind its quote", unsure, 1, put(last + end + `,` + at + "\n")},
		{"a bad byte", unsure, 1, put(last + "\xff" + end + `,` + at + "}\n")},
		{"a tab", unsure, 1, put(last + "\t" + end + `,` + at + "}\n")},
		{"a NUL on the line", unread, 1, put(last + "\x00" + end + `,` + at + "}\n")},
		{"a NUL on another line", unread, 3, put("{}\n\x00\n" + whole + "\n")},
		{"a NUL, cut before the timestamp", unread, 0, put(last + "\x00\n")},
		{"a NUL, a line of a role", unread, 0, put(strings.Replace(whole, `"prompt"`, `"subagent_type":"dev","prompt"`, 1) + "\n\x00\n")},
		{"a NUL, a prompt that names a role", unread, 0, put(strings.Replace(whole, `"go"`, `"role: dev"`, 1) + "\n\x00\n")},
		{"a NUL, two lines", unread, 0, put(whole + "\n" + whole + "\n\x00\n")},
		{"a NUL, an echo beside it", unread, 2, put(waitDispatchEcho + `-blob","x":{"id":"toolu_r1"}}` + "\n" + whole + "\n\x00\n")},
		{"a NUL, a teammate's own line", unread, 0, put(strings.Replace(whole, `{`, `{"isSidechain":true,`, 1) + "\n\x00\n")},
		{"a NUL, no line of the lead's", unread, 0, put(strings.Replace(whole, `"type":"assistant"`, `"type":"user"`, 1) + "\n\x00\n")},
		{"another record's time, joined by a cut", unsure, 0, put(`{"type":"user",` + at + `,"message":{"content":"cut` + last + "\n")},
		{"a hole that joins two dispatches", unread, 0, put(last + strings.Repeat("\x00", 200) + end + `,` + at + "}\n")},
		{"a hole of bytes that are no text", unsure, 0, put(last + strings.Repeat("\xff", 5) + end + `,` + at + "}\n")},
		{"a hole before the message, behind another record's time", unread, 0, put(`{"type":"assistant",` + at + `,"x":"` + strings.Repeat("\x00", 200) + `",` + said + "\n")},
		{"one character that is damaged", unsure, 1, put(last + "\xff\xff\xff\xff" + end + `,` + at + "}\n")},
		{"a hole behind the id and the timestamp", unread, 1, put(first + strings.Repeat("\x00", 200) + "\n")},
		{"a time inside the message", unsure, 0, put(strings.Replace(last, `"id":"m"`, `"id":"m",`+at, 1) + "\n")},
		{"two timestamps", unsure, 0, put(`{` + at + `,` + first[1:] + "\n")},
		{"a day no month has", unsure, 0, put(strings.Replace(first, "01-02T", "02-30T", 1) + "\n")},
		{"no seconds", none, 0, put(strings.Replace(first, ":05.123Z", "Zx", 1) + "\n")},
		{"a head that is lost", unsure, 0, put(first[1:] + "\n")},
		{"the id outside the message", unsure, 0, put(`{"type":"assistant",` + at + `,"x":{"id":"toolu_r1"},"message":{"content":"cut` + "\n")},
		{"a ledger row in another spelling", WaitDispatchCauseDamagedRow, 0, func(s *waitDispatchScene) {
			s.ledger(`{"tool_use_id": "toolu_r1"}` + "\n")
			s.put(s.lead, first)
		}},
		{"a damaged ledger row beside it", WaitDispatchCauseDamagedRow, 0, func(s *waitDispatchScene) {
			s.ledger(`{"tool_use_id":"toolu_r1"` + "\n")
			s.put(s.lead, first)
		}},
		{"a damaged meta file beside it", unread, 0, func(s *waitDispatchScene) {
			s.meta("r1", `{"toolUseId":"toolu_r1","x`)
			s.put(s.lead, whole+"\n\x00\n")
		}},
		{"two places", unread, 0, func(s *waitDispatchScene) {
			s.second("-other-project", "toolu_a1")
			s.put(s.lead, whole+"\n\x00\n")
		}},
	} {
		t.Run(c.what, func(t *testing.T) {
			s := waitDispatchWideScene(t, w, control, waitDispatchWideCase{set: c.set})
			want := ""
			if c.line > 0 {
				want = waitDispatchWideAt
			}
			d := WaitDispatchTime(s.w, "toolu_r1", "")
			if d.Found || d.TS != "" || d.Epoch != 0 || d.Cause != c.cause || d.DamagedTS != want || want != "" && d.DamagedLine != c.line {
				t.Errorf("%+v, want cause %q and %q of line %d", d, c.cause, want, c.line)
			}
			if res := base.Call(s.w, WaitDispatchTsVerb, "toolu_r1"); res.Exit != 2 || len(res.Printed) != 0 || strings.Contains(string(res.PrintedErr), waitDispatchWideAt) {
				t.Errorf("the verb: %d %q %q", res.Exit, res.Printed, res.PrintedErr)
			}
			if rows, no := waitDispatchResolve(s.w, []string{"toolu_r1"}, new(string)); rows != nil || no == "" || strings.Contains(no, waitDispatchWideAt) {
				t.Errorf("a wait: %+v %q", rows, no)
			}
		})
	}
	s := waitDispatchWideScene(t, w, control, waitDispatchWideCase{set: put(whole + "\n")})
	if d := WaitDispatchTime(s.w, "toolu_r1", ""); !d.Found || d.TS != waitDispatchWideAt || d.DamagedTS != "" {
		t.Errorf("a whole transcript: %+v", d)
	}
}
