package round

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/record"
)

func TestJoinRowTimes(t *testing.T) {
	const from = "2030-01-02T00:00:00Z"
	good := func(ts string) string { return `{"kind":"content-seal","ts":"` + ts + `"}` }
	const before, start = "2030-01-01T23:59:59Z", from
	for _, c := range []struct{ name, row, why string }{
		{"empty", `{"ts":""}`, "has no time (its ts is empty)"},
		{"absent", `{"kind":"x"}`, "has no ts"},
		{"null", `{"ts":null}`, "has a ts that is no text"},
		{"a number", `{"ts":5}`, "has a ts that is no text"},
		{"a list", `{"ts":["` + start + `"]}`, "has a ts that is no text"},
		{"a raw byte", "{\"ts\":\"20\xff0-01-02T00:00:00Z\"}", `has a ts "20�0-01-02T00:00:00Z" that is no time`},
		{"a letter for a digit", `{"ts":"2O30-01-02T00:00:00Z"}`, `has a ts "2O30-01-02T00:00:00Z" that is no time`},
		{"a key with a control character", `{"t\u0007s":"` + start + `"}`, "has no ts and has a key that cannot be read"},
		{"a key that cannot be read", "{\"t\xff\":\"" + start + "\"}", "has no ts and has a key that cannot be read"},
	} {
		for _, p := range []struct {
			name         string
			above, below []string
			old          bool
		}{
			{"alone", nil, nil, false},
			{"above a row from before", nil, []string{good(before)}, true},
			{"far above a row from before", nil, []string{`{"ts":""}`, `{"ts":7}`, good(before), good(start)}, true},
			{"above a row from the start on", nil, []string{good(start)}, false},
			{"above a later row and then an earlier one", nil, []string{good(start), good(before)}, false},
			{"below a row from before", []string{good(before)}, nil, false},
			{"below a row from the start on, above one from before", []string{good(start)}, []string{good(before)}, false},
			{"above a row with no time", nil, []string{`{"ts":""}`}, false},
		} {
			lines := append(append(append([]string{}, p.above...), c.row), p.below...)
			rows, _, answer := record.ArtifactParse([]byte(strings.Join(lines, "\n") + "\n"))
			if answer != record.ArtifactOK {
				t.Fatalf("%s: %s", c.name, answer)
			}
			got, there := joinRowTimes(rows, from)[len(p.above)+1]
			if !there || got.Why != c.why || got.Old != p.old {
				t.Errorf("%s, %s: got %v %+v, want %q %v", c.name, p.name, there, got, c.why, p.old)
			}
			if got := joinRowTimes(rows, "")[len(p.above)+1]; got.Old {
				t.Errorf("%s, %s: old with no start", c.name, p.name)
			}
		}
	}
	rows, _, _ := record.ArtifactParse([]byte(good(before) + "\n" + good(start) + "\n"))
	if got := joinRowTimes(rows, from); len(got) != 0 {
		t.Errorf("rows with a time: %v", got)
	}
}

// A row whose time cannot be read, through the whole join: it stops the join only where it may be a write of this
// round to a file the round holds. Else the join goes on, says the line, and writes the record it writes without it.
func TestJoinRowWithNoTime(t *testing.T) {
	s := joinTestNew(t)
	ledger := record.ArtifactLedgerPath(s.w)
	was, err := os.ReadFile(ledger)
	if err != nil {
		t.Fatal(err)
	}
	const slot = record.OutputName + "/planning-artifacts/s7"
	row := func(ts, file, more string) string {
		return `{"kind":"artifact-write",` + ts + `"path":` + file + more + "}\n"
	}
	const by, held, other = `,"agent_id":"b2"`, `"` + slot + `/tree/a.md"`, `"` + record.OutputName + `/planning-artifacts/s8/x.md"`
	const older = `{"kind":"artifact-write","ts":"2001-01-01T00:00:00Z","path":"x","agent_id":""}` + "\n"
	in := s.args[9]
	remedy := "so whether it was made in this round cannot be told; find in that agent's transcript what it wrote and when, and correct the line (where no time can be found, give this round's --until: the write then counts); take the line out only when the write was made outside this round; then run `scripts/ai-dlc/go/" + "ai-dlc round join <the arguments of this round's join>` again"
	clean := ""
	for _, c := range []struct{ name, before, after, fault, note string }{
		{"no such row", "", "", "", ""},
		{"empty", "", row(`"ts":"",`, held, by), "holds at line 2 a write to " + slot + "/tree/a.md by agent b2 that has no time (its ts is empty), " + remedy, ""},
		{"no agent that can be read", "", row(`"ts":"",`, held, `,"agent_id":"b 2"`), "by an agent whose id cannot be read that has no time", ""},
		{"no path that can be read", "", row(`"ts":5,`, "7", by), "a write to a path that is not readable text by agent b2 that has a ts that is no text", ""},
		{"an empty path", "", row(`"ts":"",`, `""`, by), "a write to a path that is not readable text by agent b2", ""},
		{"an empty path, its time readable", "", row(`"ts":"`+in+`",`, `""`, by), "holds a write by agent b2 at " + in + " whose path is not readable text", ""},
		{"a control character in the directory", "", row(`"ts":"",`, `"`+record.OutputName+`/pl\u0001nning-artifacts/s7/tree/a.md"`, by), "a write to a path that is not readable text by agent b2", ""},
		{"a control character in the directory, its time readable", "", row(`"ts":"`+s.args[11]+`",`, `"`+record.OutputName+`/pl\u0001nning-artifacts/s7/tree/a.md"`, by), "holds a write by agent b2 at " + s.args[11] + " whose path is not readable text", ""},
		{"a line end in the path", "", row(`"ts":"",`, `"`+record.OutputName+`/x\ny.md"`, by), "a write to a path that is not readable text by agent b2", ""},
		{"an agent under a key that cannot be read", "", row(`"ts":"`+in+`",`, held, ",\"agent\xffid\":\"b2\""), "that has no agent_id and has a key that cannot be read", ""},
		{"from before the round", row(`"ts":"",`, held, by) + older, "", "", "written before this round: 1"},
		{"a text that sorts into the window, from before the round", row(`"ts":"`+in+`x",`, held, by) + older, "", "", "written before this round: 1"},
		{"no path, from before the round", row(`"ts":"",`, "7", by) + older, "", "", "written before this round: 1"},
		{"another file", "", row(`"ts":"",`, other, by), "", "on no file this round holds: 2"},
		{"both", row(`"ts":"",`, held, by) + row(`"ts":7,`, held, by) + older, row(`"ts":"",`, other, by), "", "written before this round: 1, 2; on no file this round holds: 5"},
		{"the lead's", "", row(`"ts":"",`, held, `,"agent_id":""`), "", ""},
	} {
		if err := os.WriteFile(ledger, []byte(c.before+string(was)+c.after), 0o644); err != nil {
			t.Fatal(err)
		}
		res, out, errs := joinCovTestRun(s.w, s.c, s.args...)
		if c.fault != "" {
			joinCovTestRefused(t, s.w, s.dir, 2, c.fault, res, out, errs)
			continue
		}
		body := joinCovTestJoined(t, s.w, s.dir, res, out, errs)
		if clean == "" {
			clean = body
		}
		want := ""
		if c.note != "" {
			want = "WRITE-LEDGER: agents' rows whose time cannot be read, by line -- " + c.note + "\n"
		}
		if body == "" || body != clean || !strings.HasPrefix(out, want+"JOINED: ") || strings.Contains(errs, "WRITE-LEDGER") {
			t.Errorf("%s: want %q\nout %s\nerr %s\nrecord\n%s", c.name, want, out, errs, body)
		}
		os.Remove(joinCovTestRecord(s.dir))
		os.Remove(record.JoinPlanPath(s.dir))
	}
	// A cited file whose only row has no time and is from before the round: the remedy names no write of it.
	if err := os.WriteFile(ledger, []byte(row(`"ts":"",`, held, by)+older+row(`"ts":"`+in+`",`, `"`+slot+`/tree/b.md"`, by)), 0o644); err != nil {
		t.Fatal(err)
	}
	lost, saidOut, saidErr := joinCovTestRun(s.w, s.c, s.args...)
	joinCovTestRefused(t, s.w, s.dir, 1, "in the window -- the file was written through Bash", lost, saidOut, saidErr)
	// A re-run asks when a part's own record was written, so such a row on it stops the join.
	mine := row(`"ts":"",`, `"`+slot+`/shards/stories-repair-p1/1.md"`, by)
	if err := os.WriteFile(ledger, []byte(string(was)+mine), 0o644); err != nil {
		t.Fatal(err)
	}
	res, out, errs := joinCovTestRun(s.w, s.c, append(append([]string{}, s.args...), "--rerun", "1.md@"+in)...)
	joinCovTestRefused(t, s.w, s.dir, 2, "holds at line 2 a write to "+slot+"/shards/stories-repair-p1/1.md by agent b2", res, out, errs)
}

func TestJoinWritesUnread(t *testing.T) {
	s := joinTestNew(t)
	const since = "2030-01-02T00:00:00Z"
	const none = "no write row for agent b2: it made no write these rows cover, or this is not the id its Agent result returned\n"
	for _, c := range []struct{ name, rows, plain, from string }{
		{"no time", `{"ts":"","path":"p","agent_id":"b2"}`, "p\n", "p\nline 1 of the write ledger has no time (its ts is empty), so it may be from before " + since + "\n"},
		{"a number", `{"ts":5,"path":"p","agent_id":"b2"}`, "p\n", "p\nline 1 of the write ledger has a ts that is no text, so it may be from before " + since + "\n"},
		{"no time, from before", `{"ts":"","path":"p","agent_id":"b2"}` + "\n" + `{"ts":"2030-01-01T00:00:00Z","path":"q","agent_id":""}`, "p\n", ""},
		{"no path", `{"ts":"2030-01-03T00:00:00Z","path":7,"agent_id":"b2"}`, "line 1 of the write ledger has a path that cannot be read, so the file it names cannot be told\n", "line 1 of the write ledger has a path that cannot be read, so the file it names cannot be told\n"},
		{"an empty path", `{"ts":"2030-01-03T00:00:00Z","path":"","agent_id":"b2"}`, "line 1 of the write ledger has a path that cannot be read, so the file it names cannot be told\n", "line 1 of the write ledger has a path that cannot be read, so the file it names cannot be told\n"},
		{"a path with a byte that cannot be read", "{\"ts\":\"2030-01-03T00:00:00Z\",\"path\":\"p\xff\",\"agent_id\":\"b2\"}", "p�\nline 1 of the write ledger has a path that cannot be read, so the file it names cannot be told\n", "p�\nline 1 of the write ledger has a path that cannot be read, so the file it names cannot be told\n"},
		{"no path, from before", `{"ts":"2030-01-01T00:00:00Z","path":7,"agent_id":"b2"}`, "line 1 of the write ledger has a path that cannot be read, so the file it names cannot be told\n", ""},
		{"an agent that is no text", `{"ts":"2030-01-03T00:00:00Z","path":"p","agent_id":7}`, none + "line 1 of the write ledger has an agent_id that cannot be read, so it may be agent b2's; it names p\n", none + "line 1 of the write ledger has an agent_id that cannot be read, so it may be agent b2's; it names p\n"},
		{"an agent with a byte that cannot be read", "{\"ts\":\"\",\"path\":7,\"agent_id\":\"b\xff\"}", none + "line 1 of the write ledger has an agent_id that cannot be read, so it may be agent b2's; it has a path that cannot be read, so the file it names cannot be told\n",
			none + "line 1 of the write ledger has an agent_id that cannot be read, so it may be agent b2's; it has a path that cannot be read, so the file it names cannot be told; it has no time (its ts is empty), so it may be from before " + since + "\n"},
		{"an agent under a key that cannot be read", "{\"ts\":\"2030-01-03T00:00:00Z\",\"path\":\"p\",\"agent\xff\":\"b2\"}", none + "line 1 of the write ledger has an agent_id that cannot be read, so it may be agent b2's; it names p\n", none + "line 1 of the write ledger has an agent_id that cannot be read, so it may be agent b2's; it names p\n"},
		{"another agent's", `{"ts":"","path":7,"agent_id":"b3"}`, none, none},
		{"the lead's", `{"ts":"","path":"p","agent_id":""}` + "\n" + `{"ts":"","path":"p","agent_id":null}` + "\n" + `{"ts":"","path":"p"}`, none, none},
	} {
		text := strings.ReplaceAll(c.rows, `{"ts"`, `{"kind":"artifact-write","ts"`) + "\n"
		if err := os.WriteFile(record.ArtifactLedgerPath(s.w), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		for args, want := range map[string]string{"b2": c.plain, "b2 --since " + since: c.from} {
			n := len(s.c.Stdout())
			res := JoinWrites(s.w, strings.Fields(args))
			got := s.c.Stdout()[n:]
			if res.Exit != 0 || got != want+joinWritesNotCovered+"\n" || res.Values["paths"] != fmt.Sprint(strings.Count("\n"+want, "\np")) {
				t.Errorf("%s, %s: exit %d %v\n got %s\nwant %s", c.name, args, res.Exit, res.Values, got, want)
			}
		}
	}
}

// The one write of a sprint's memlog, its time unreadable and no part citing it: the join stops, so the question
// whether its new Render line has a write of the SPEC behind it is not answered by "no write of the memlog".
func TestJoinSubjRowWithNoTime(t *testing.T) {
	s := joinSubjTestNew(t, joinSubjTestSetup{four: true})
	s.repaired("")
	s.change(s.dir()+"/3.md", joinSubjTestSpec+", "+joinSubjTestLog, joinSubjTestSpec)
	ledger := strings.TrimPrefix(record.ArtifactLedgerPath(s.w), s.w.Root+"/")
	lines := strings.SplitAfter(s.read(ledger), "\n")
	for i, l := range lines {
		if strings.Contains(l, joinSubjTestSpec) {
			lines[i] = strings.Replace(l, `"tool":"Write"`, `"tool":"Edit"`, 1)
		}
		if strings.Contains(l, joinSubjTestLog) {
			lines[i] = strings.Replace(l, joinSubjTestIn, "", 1)
		}
	}
	s.put(ledger, strings.Join(lines, ""))
	res, out, errs := s.join()
	if want := "holds at line 4 a write to " + joinSubjTestLog + " by agent a3 that has no time"; res.Exit != 2 || strings.Contains(out, "JOINED: ") || !strings.Contains(errs, want) {
		t.Errorf("exit %d\nout %s\nerr %s\nwant %s", res.Exit, out, errs, want)
	}
}

// The refusal's remedy, followed: the round's --until, given for the time that cannot be found, makes the row a
// write of the round in a re-run too, where the rows from before the re-run's start are set aside.
func TestJoinRowWithNoTimeRemedy(t *testing.T) {
	s := joinTestNew(t) // a1's write, 30 minutes back
	at := func(minutes int) string {
		return s.w.Now().UTC().Add(-time.Duration(minutes) * time.Minute).Format(joinStamp)
	}
	s.wrote("a1", "shards/stories-repair-p1/1.md", at(29))
	s.wrote("a2", "tree/a.md", at(10))
	s.wrote("a2", "shards/stories-repair-p1/1.md", at(9))
	args := append(append([]string{}, s.args...), "--rerun", "1.md@"+at(20))
	ledger := record.ArtifactLedgerPath(s.w)
	was, err := os.ReadFile(ledger)
	if err != nil {
		t.Fatal(err)
	}
	row := func(ts string) string {
		return `{"kind":"artifact-write","ts":"` + ts + `","path":"` + record.OutputName + `/planning-artifacts/s7/tree/a.md","agent_id":"b2"}` + "\n"
	}
	for _, c := range []struct {
		ts, want string
		exit     int
	}{{"", "give this round's --until: the write then counts", 2}, {s.args[11], "was written by more than one agent in the window: a2, b2", 1}} {
		joinPartTestPut(t, s.w, ledger, string(was)+row(c.ts))
		res, out, errs := joinCovTestRun(s.w, s.c, args...)
		joinCovTestRefused(t, s.w, s.dir, c.exit, c.want, res, out, errs)
	}
	joinPartTestPut(t, s.w, ledger, string(was))
	res, out, errs := joinCovTestRun(s.w, s.c, args...)
	joinCovTestJoined(t, s.w, s.dir, res, out, errs)
}
