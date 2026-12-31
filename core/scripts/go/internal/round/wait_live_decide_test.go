package round

import (
	"math"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"ai-dlc/internal/record"
)

const (
	waitLiveTestSend = `{"type":"api-request","timestamp":"`
	waitLiveTestAsst = `{"parentUuid":"x","type":"assistant","message":{"role":"assistant","content":[{"type":"text"}]},"timestamp":"`
	waitLiveTestTool = `{"type":"assistant","message":{"content":[{"type":"tool_use","id":"t","name":"Bash"}]},"timestamp":"`
	waitLiveTestUser = `{"type":"user","message":{"role":"user","content":"x"},"timestamp":"`
	waitLiveTestNote = `{"type":"attachment","timestamp":"`
	waitLiveTestBlob = `{"type":"api-request-blob","copy":{"type":"user"},"timestamp":"`
)

// waitLiveTestLine is a line of that kind, stamped as the harness stamps it.
func waitLiveTestLine(kind string, at int64) string {
	return kind + time.Unix(at, 0).UTC().Format("2006-01-02T15:04:05") + `.123Z"}` + "\n"
}

// 2026-02-28T23:50:00Z: ten minutes before a month ends.
const waitLiveTestT0 = int64(1772322600)

func waitLiveTestSends(from int64, gaps ...int64) string {
	out := waitLiveTestLine(waitLiveTestSend, from)
	for _, g := range gaps {
		from += g
		out += waitLiveTestLine(waitLiveTestSend, from)
	}
	return out
}

func TestWaitLiveNewestTurn(t *testing.T) {
	x := waitLiveRead([]byte(waitLiveTestLine(waitLiveTestAsst, waitLiveTestT0+900)+
		waitLiveTestLine(waitLiveTestUser, waitLiveTestT0)+
		waitLiveTestLine(waitLiveTestNote, waitLiveTestT0+5000)+
		waitLiveTestLine(waitLiveTestBlob, waitLiveTestT0+6000)), waitLiveStallGap)
	if at := waitLiveAt(x.Turn, 7); at != waitLiveTestT0+900 {
		t.Errorf("newest turn %q is %d, want the largest stamp of a turn, %d", x.Turn, at, waitLiveTestT0+900)
	}
	if x.Turn[:10] != "2026-03-01" {
		t.Errorf("newest turn %q is not past the month's end", x.Turn)
	}
}

func TestWaitLiveUnexpectedLines(t *testing.T) {
	for _, r := range []struct{ name, line, turn string }{
		{"not JSON", "garbage\n", ""},
		{"a spaced key is no turn", `{"type": "assistant","timestamp":"2026-01-01T00:00:00Z"}` + "\n", ""},
		{"a list", `["type","assistant"]` + "\n", ""},
		{"a turn with no stamp", `{"type":"assistant"}` + "\n", ""},
		{"a turn with a short stamp", `{"type":"assistant","timestamp":"2026-01-01"}` + "\n", ""},
		{"a line cut off after its stamp", `{"type":"user","timestamp":"2026-01-01T00:00:00`, "2026-01-01T00:00:00"},
		{"quoted inside a text", `{"type":"system","t":"\"type\":\"user\"","timestamp":"2026-01-01T00:00:00Z"}` + "\n", ""},
		{"blank lines", "\n \n", ""},
		{"a turn behind a NUL", "x\x00" + `{"type":"assistant","timestamp":"2026-01-01T00:00:00Z"}` + "\n", ""},
		{"a turn before a NUL", `{"type":"assistant","timestamp":"2026-01-01T00:00:00Z"` + "\x00junk\n", "2026-01-01T00:00:00"},
		{"a turn whose stamp is behind a NUL", `{"type":"assistant",` + "\x00" + `"timestamp":"2026-01-01T00:00:00Z"}` + "\n", ""},
		{"a NUL inside the stamp", `{"type":"assistant","timestamp":"2026-01-01T00` + "\x00" + `:00:00Z"}` + "\n", ""},
		{"a turn on the line after a NUL", "x\x00y\n" + `{"type":"user","timestamp":"2026-01-01T00:00:00Z"}` + "\n", "2026-01-01T00:00:00"},
	} {
		if x := waitLiveRead([]byte(r.line), waitLiveStallGap); x.Turn != r.turn || x.Runs != 0 {
			t.Errorf("%s: turn %q runs %d, want %q and 0", r.name, x.Turn, x.Runs, r.turn)
		}
	}
	if at := waitLiveAt("2026-13-01T00:00:00", 42); at != 42 {
		t.Errorf("a stamp that is no instant gave %d, want the write time", at)
	}
}

func TestWaitLiveStalled(t *testing.T) {
	b := waitLiveDefaults(600)
	g := b.StallGap
	turn := waitLiveTestLine(waitLiveTestAsst, waitLiveTestT0-10)
	for _, r := range []struct {
		name string
		text string
		runs int
		slow int
		want bool
	}{
		{"four slow gaps", turn + waitLiveTestSends(waitLiveTestT0, g, g, g, g), 5, 4, false},
		{"five slow gaps over the month's end", turn + waitLiveTestSends(waitLiveTestT0, g, g, g, g, g), 6, 5, true},
		{"the last gap one second short", turn + waitLiveTestSends(waitLiveTestT0, g, g, g, g, g, g-1), 7, 0, false},
		{"the gap over the month's end one second short", turn + waitLiveTestSends(waitLiveTestT0+1, g, g, g, g, g-1), 6, 0, false},
		{"the first gap one second short", turn + waitLiveTestSends(waitLiveTestT0, g-1, g, g, g, g), 6, 4, false},
		{"closed by a turn", waitLiveTestSends(waitLiveTestT0, g, g, g, g, g) + turn, 0, 0, false},
		{"not closed by an attachment and a blob", waitLiveTestSends(waitLiveTestT0, g, g, g, g, g) +
			waitLiveTestLine(waitLiveTestNote, waitLiveTestT0) + waitLiveTestLine(waitLiveTestBlob, waitLiveTestT0), 6, 5, true},
		{"not closed by a turn behind a NUL", waitLiveTestSends(waitLiveTestT0, g, g, g, g, g) + "x\x00" + turn, 6, 5, true},
		{"a send with no stamp breaks the streak", waitLiveTestSends(waitLiveTestT0, g, g, g, g, g) +
			`{"type":"api-request"}` + "\n", 7, 0, false},
	} {
		x := waitLiveRead([]byte(r.text), g)
		if x.Runs != r.runs || x.Slow != r.slow || waitLiveStalled(x, b) != r.want {
			t.Errorf("%s: runs %d slow %d stalled %v, want %d %d %v", r.name, x.Runs, x.Slow, waitLiveStalled(x, b), r.runs, r.slow, r.want)
		}
	}
}

// waitLiveTestTag is the opening tag of a notice, taken from the harness-origin declaration of the tree this test is
// built from. No file of this package writes it out.
var waitLiveTestTag = sync.OnceValue(func() string {
	for _, dir := range []string{"../../../../schemas/", "../../../../../.claude/schemas/"} {
		data, err := os.ReadFile(dir + "harness-origin.json")
		if err != nil {
			continue
		}
		o, err := record.StatefileOriginParse(data)
		if tag, ok := o.NotificationTag(); err == nil && ok {
			return tag
		}
	}
	panic("no harness-origin declaration that names the notice's tag beside this source")
})

func waitLiveTestNotice(id, status string, at int64) string {
	tag := waitLiveTestTag()
	return waitLiveTestLine(`{"type":"queue-operation","content":"`+tag+`>\n<task-id>`+id+`</task-id>\n<status>`+status+
		`</status>\n<summary>Agent \"x\" ended\nnow</summary>\n</`+tag[1:]+`>","timestamp":"`, at)
}

func waitLiveTestAgent(own, lead string, now int64) waitLiveAgent {
	return waitLiveJudge(waitLiveAgent{ID: "a1", HasFile: own != "", Text: waitLiveRead([]byte(own), waitLiveStallGap), Mtime: waitLiveTestT0,
		Notice: waitLiveNotices([]byte(lead), []string{"a1"})["a1"]}, now, waitLiveDefaults(600))
}

func TestWaitLiveNoticeEnd(t *testing.T) {
	own := waitLiveTestLine(waitLiveTestAsst, waitLiveTestT0)
	now := waitLiveTestT0 + 60
	failed := waitLiveTestNotice("a1", "failed", waitLiveTestT0+5)
	untimed := func(status, summary string) string {
		return `{"type":"queue-operation","c":"<task-id>a1</task-id><status>` + status + `</status>` + summary + `"}` + "\n"
	}
	told := func(status string, at int64) string {
		return waitLiveTestLine(`{"type":"user","message":{"role":"user","content":"<task-id>a1</task-id><status>`+status+`</status>"},"timestamp":"`, at)
	}
	for _, r := range []struct{ name, own, lead, end string }{
		{"no notice", own, "", waitLiveEndNone},
		{"another agent's notice", own, waitLiveTestNotice("a12", "failed", waitLiveTestT0+5), waitLiveEndNone},
		{"failed is the newest thing", own, failed, waitLiveEndFailed},
		{"failed at the same stamp", own, waitLiveTestNotice("a1", "failed", waitLiveTestT0), waitLiveEndFailed},
		{"failed, and a newer turn", own + waitLiveTestLine(waitLiveTestUser, waitLiveTestT0+6), failed, waitLiveEndNone},
		{"failed, and a newer attachment", own + waitLiveTestLine(waitLiveTestNote, waitLiveTestT0+6), failed, waitLiveEndNone},
		{"failed with no transcript", "", failed, waitLiveEndFailed},
		{"completed", own, waitLiveTestNotice("a1", "completed", waitLiveTestT0+5), waitLiveEndCompleted},
		{"the last notice counts", own, failed + waitLiveTestNotice("a1", "killed", waitLiveTestT0+6), waitLiveEndNone},
		{"a notice quoted in a send", own, waitLiveTestSend + `x","c":"<task-id>a1</task-id><status>failed</status>"}` + "\n", waitLiveEndNone},
		{"a notice in another kind of line", own, `{"type":"system","c":"<task-id>a1</task-id><status>failed</status>","timestamp":"2027-01-01T00:00:00Z"}` + "\n", waitLiveEndNone},
		{"failed, and a newer turn behind a NUL", own + "x\x00" + waitLiveTestLine(waitLiveTestUser, waitLiveTestT0+6), failed, waitLiveEndFailed},
		{"failed, and a newer turn before a NUL", own + strings.Replace(waitLiveTestLine(waitLiveTestUser, waitLiveTestT0+6), "}\n", "\x00}\n", 1), failed, waitLiveEndNone},
		{"failed, told in a turn", own, told("failed", waitLiveTestT0+5), waitLiveEndFailed},
		{"failed, behind a NUL", own, "x\x00" + told("failed", waitLiveTestT0+5), waitLiveEndNone},
		{"failed, its status behind a NUL", own, strings.Replace(failed, "<status>", "\x00<status>", 1), waitLiveEndNone},
		{"failed, and a later killed behind a NUL", own, failed + "x\x00" + told("killed", waitLiveTestT0+6), waitLiveEndFailed},
		{"failed at no time", own, untimed("failed", "<summary>Agent ended</summary>"), waitLiveEndFailed},
		{"completed at no time", own, untimed("completed", "<summary>Agent ended</summary>"), waitLiveEndCompleted},
		{"killed at no time", own, untimed("killed", "<summary>Agent ended</summary>"), waitLiveEndNone},
		{"failed at no time, with no transcript", "", untimed("failed", ""), waitLiveEndFailed},
		{"completed at no time, with no transcript and no summary", "", untimed("completed", ""), waitLiveEndUnplaced},
		{"failed at no time, with no summary", own, untimed("failed", ""), waitLiveEndUnplaced},
		{"failed on a day that is none", own, strings.Replace(failed, failed[strings.Index(failed, "\"timestamp\":\""):], "\"timestamp\":\"9999-02-30T00:00:00Z\"}\n", 1), waitLiveEndFailed},
	} {
		if a := waitLiveTestAgent(r.own, r.lead, now); a.End != r.end {
			t.Errorf("%s: end %q, want %q", r.name, a.End, r.end)
		}
	}
	if n := waitLiveNotices([]byte(failed), []string{"a1"})["a1"]; n.Summary != `Agent "x" ended now` {
		t.Errorf("summary %q", n.Summary)
	}
}

func TestWaitLiveInstant(t *testing.T) {
	for stamp, want := range map[string]int64{
		"2026-03-02T00:00:00": 1772409600, "2026-02-30T00:00:00": 1772409600, "2026-02-00T00:00:00": 1769817600,
		"2026-04-31T23:59:60": 1777680000, "2026-13-01T00:00:00": -1, "2026-00-01T00:00:00": -1, "2026-01-32T00:00:00": -1,
		"2026-01-01T24:00:00": -1, "2026-01-01T00:60:00": -1, "2026-01-01T00:00:61": -1, "2026-02-3\xd9\xa0T00:00:00": -1,
		"2026-02-30 00:00:00": -1, "2026-02-30T00:00:0": -1, "": -1, "5": -1,
	} {
		if got, ok := waitLiveInstant(stamp); ok != (want >= 0) || ok && got != want {
			t.Errorf("%q: %d %v, want %d", stamp, got, ok, want)
		}
	}
	open := waitLiveAgent{HasFile: true, Text: waitLiveText{Turn: "2026-02-28T00:00:00", Open: "2026-02-30T00:00:00"}}
	if d := waitLiveDispatchOf(open, false, 1772409600+10, waitLiveDefaults(600)); d.Class != waitLiveRecent || d.Sent != 10 {
		t.Errorf("a send open since then: %+v", d)
	}
	if got := waitLiveHushed([]waitLiveAgent{{ID: "a", End: waitLiveEndUnplaced}, {ID: "b", End: waitLiveEndFailed}, {ID: "c", End: waitLiveEndUnread}, {ID: "d"}}); len(got) != 2 || got[0] != "b" || got[1] != "c" {
		t.Errorf("hushed: %q", got)
	}
	// a request sent on such a day fails its agent, and a turn on one keeps nobody alive
	b := waitLiveDefaults(600)
	x := waitLiveText{LastSend: "2026-02-30T00:00:00.000Z", Turn: "2026-02-30T00:00:00"}
	now := int64(1772409600) + b.OpenRequest
	if a := waitLiveJudge(waitLiveAgent{HasFile: true, Text: x, Mtime: now}, now, b); a.End != waitLiveEndFailed || a.OpenFor != b.OpenRequest {
		t.Errorf("an open request: %+v", a)
	}
	x.LastSend = ""
	if d := waitLiveDispatchOf(waitLiveAgent{HasFile: true, Text: x, Mtime: now}, false, now, b); d.Class != waitLiveStopped {
		t.Errorf("a turn: %+v", d)
	}
}

func TestWaitLiveOpenRequest(t *testing.T) {
	b := waitLiveDefaults(600)
	own := waitLiveTestLine(waitLiveTestAsst, waitLiveTestT0-5) + waitLiveTestSends(waitLiveTestT0) +
		waitLiveTestLine(waitLiveTestNote, waitLiveTestT0+900)
	if a := waitLiveTestAgent(own, "", waitLiveTestT0+b.OpenRequest-1); a.End != waitLiveEndNone || a.OpenPast {
		t.Errorf("one second under the bound: %+v", a)
	}
	a := waitLiveTestAgent(own, "", waitLiveTestT0+b.OpenRequest)
	if a.End != waitLiveEndFailed || !a.OpenPast || a.OpenFor != b.OpenRequest || a.NoticeFailed {
		t.Errorf("at the bound: %+v", a)
	}
	if a := waitLiveTestAgent(own+waitLiveTestLine(waitLiveTestUser, waitLiveTestT0+1), "", waitLiveTestT0+9999); a.End != waitLiveEndNone {
		t.Errorf("answered: %+v", a)
	}
	done := waitLiveTestNotice("a1", "completed", waitLiveTestT0+9000)
	if a := waitLiveTestAgent(own, done, waitLiveTestT0+9999); a.End != waitLiveEndFailed {
		t.Errorf("an open request beside a completed notice: %+v", a)
	}
}

func TestWaitLiveFinished(t *testing.T) {
	done, failed, running := waitLiveAgent{ID: "a", End: waitLiveEndCompleted}, waitLiveAgent{ID: "b", End: waitLiveEndFailed}, waitLiveAgent{ID: "c"}
	if !waitLiveFinished(done, false, false) {
		t.Error("completed, no marker line, no running sibling: not finished")
	}
	if waitLiveFinished(done, true, false) || waitLiveFinished(done, false, true) || waitLiveFinished(failed, false, false) || waitLiveFinished(running, false, false) {
		t.Error("finished with a marker line, a running sibling, or no completion")
	}
	all := []waitLiveAgent{done, failed, running}
	if waitLiveSiblingRunning(all, []string{"a", "b"}) {
		t.Error("completed and failed read as running")
	}
	if !waitLiveSiblingRunning(all, []string{"a", "c"}) || !waitLiveSiblingRunning(all, nil) || !waitLiveSiblingRunning(all, []string{"a", "z"}) {
		t.Error("a running, an unknown or an unresolved sibling is not seen")
	}
	if !waitLiveRepairLine([]byte("x\n"+WaitRepairToken+"p1\n")) || !waitLiveRepairLine([]byte(WaitRepairToken)) || waitLiveRepairLine([]byte("x "+WaitRepairToken)) {
		t.Error("the marker line is not read at a line's start only")
	}
}

func TestWaitLiveDispatchClass(t *testing.T) {
	b := waitLiveDefaults(600)
	turn := waitLiveTestLine(waitLiveTestAsst, waitLiveTestT0)
	g := b.StallGap
	for _, r := range []struct {
		name     string
		own      string
		finished bool
		after    int64
		want     string
		sent     int64
	}{
		{"one second inside the beat", turn, false, 599, waitLiveLive, 0},
		{"at the beat", turn, false, 600, waitLiveRecent, 0},
		{"one second inside idle", turn, false, 1199, waitLiveRecent, 0},
		{"at idle", turn, false, 1200, waitLiveStopped, 0},
		{"at idle, a send open", turn + waitLiveTestSends(waitLiveTestT0+500), false, 1200, waitLiveRecent, 700},
		{"at idle, the open send at idle too", turn + waitLiveTestSends(waitLiveTestT0), false, 1200, waitLiveNone, 0},
		{"a send is no turn", turn + waitLiveTestSends(waitLiveTestT0+590), false, 600, waitLiveRecent, 0},
		{"finished, however fresh", turn, true, 1, waitLiveStopped, 0},
		{"stalled, however fresh", turn + waitLiveTestSends(waitLiveTestT0, g, g, g, g, g), false, 10, waitLiveWedged, 0},
		{"a turn ahead of the clock", turn, false, -50, waitLiveLive, 0},
		{"no transcript", "", false, 1, waitLiveNone, 0},
	} {
		now := waitLiveTestT0 + r.after
		d := waitLiveDispatchOf(waitLiveTestAgent(r.own, "", now), r.finished, now, b)
		if d.Class != r.want || d.Sent != r.sent || d.HasSent != (r.sent > 0) || d.Age < 0 {
			t.Errorf("%s: %+v, want %s sent %d", r.name, d, r.want, r.sent)
		}
	}
	for after, want := range map[int64]string{0: waitLiveRecent, 1199: waitLiveRecent, 1200: waitLiveStopped} {
		a := waitLiveAgent{HasFile: true, Mtime: waitLiveTestT0, End: waitLiveEndUnplaced}
		if d := waitLiveDispatchOf(a, false, waitLiveTestT0+after, b); d.Class != want || !d.Unplaced || waitLiveAdvanced(d, 0) {
			t.Errorf("an end that cannot be placed, after %d seconds: %+v, want %s and never live", after, d, want)
		}
	}
	d := waitLiveDispatch{Class: waitLiveLive, Turn: 100}
	if waitLiveAdvanced(d, 100) || !waitLiveAdvanced(d, 99) || waitLiveAdvanced(waitLiveDispatch{Class: waitLiveRecent, Turn: 100}, 99) {
		t.Error("only a live agent's turn strictly after the instant goes on")
	}
}

func TestWaitLiveSession(t *testing.T) {
	b := waitLiveDefaults(600)
	file := func(name, text string) waitLiveFile {
		return waitLiveFile{Name: name, Text: waitLiveRead([]byte(text), b.StallGap), Mtime: waitLiveTestT0}
	}
	g := b.StallGap
	files := []waitLiveFile{
		file("agent-a.jsonl", waitLiveTestLine(waitLiveTestAsst, waitLiveTestT0)),
		file("agent-b.jsonl", waitLiveTestLine(waitLiveTestAsst, waitLiveTestT0+1190)),
		file("agent-c.jsonl", waitLiveTestLine(waitLiveTestAsst, waitLiveTestT0)+waitLiveTestSends(waitLiveTestT0, g, g, g, g, g)),
	}
	now := waitLiveTestT0 + 1200
	if s := waitLiveSessionOf(files, nil, nil, now, b); !s.Known || s.Quiet != 10 || waitLiveIdle(s, b) || len(s.Stalled) != 1 || s.Stalled[0] != (waitLiveStall{"agent-c.jsonl", 6, 5}) {
		t.Errorf("whole session: %+v", s)
	}
	if s := waitLiveSessionOf(files, []string{"a"}, nil, now, b); s.Quiet != 1200 || !waitLiveIdle(s, b) || len(s.Stalled) != 0 {
		t.Errorf("another teammate's turn hides the joined one's silence: %+v", s)
	}
	if s := waitLiveSessionOf(files, []string{"a"}, nil, now-1, b); waitLiveIdle(s, b) {
		t.Errorf("idle one second early: %+v", s)
	}
	if s := waitLiveSessionOf(files, nil, []string{"c"}, now, b); len(s.Stalled) != 0 {
		t.Errorf("a failed agent is called stalled too: %+v", s)
	}
	if s := waitLiveSessionOf(files, []string{"z"}, nil, now, b); s.Known || waitLiveIdle(s, b) {
		t.Errorf("no transcript of the scope: %+v", s)
	}
}

// A seat is found by its brief, the transcript's first line, up to its first NUL.
func TestWaitLiveFirst(t *testing.T) {
	for text, want := range map[string]string{
		"write d/s1.md\nd/s2.md\n": "write d/s1.md", "write d/s1.md": "write d/s1.md", "": "", "\nd/s1.md": "",
		"write \x00d/s1.md\n": "write ", "write d/s1.md\x00\n": "write d/s1.md", "\x00d/s1.md": "",
	} {
		if got := waitLiveFirst([]byte(text)); got != want {
			t.Errorf("%q: %q, want %q", text, got, want)
		}
	}
}

func TestWaitLiveSeat(t *testing.T) {
	b := waitLiveDefaults(600)
	first := `{"type":"user","message":{"role":"user","content":"write d/s1.md"},"timestamp":"2026-01-01T00:00:00Z"}`
	read := func(tail string, after int64) waitLiveSeat {
		f := waitLiveFile{Name: "agent-a.jsonl", First: first, Text: waitLiveRead([]byte(first+"\n"+tail), b.StallGap), Mtime: 1}
		return waitLiveSeatOf([]waitLiveFile{f}, "d/s1.md", "d/s1.md", "/r/d/s1.md", waitLiveTestT0+after, b)
	}
	tool := waitLiveTestLine(waitLiveTestTool, waitLiveTestT0)
	if s := read(tool, 1199); s.Hung || s.Named != 1 || s.Agent != "a" || s.Silent != 1199 {
		t.Errorf("one second under the bound: %+v", s)
	}
	if s := read(tool, 1200); !s.Hung || s.Tool != "Bash" {
		t.Errorf("at the bound: %+v", s)
	}
	if s := read(tool+waitLiveTestLine(waitLiveTestUser, waitLiveTestT0), 5000); s.Hung {
		t.Errorf("the tool answered: %+v", s)
	}
	if s := read(waitLiveTestLine(waitLiveTestAsst, waitLiveTestT0), 5000); s.Hung {
		t.Errorf("a turn with no tool use: %+v", s)
	}
	copied := strings.Replace(waitLiveTestTool, `{"type":"assistant"`, `{"type":"api-request-blob","m":{"type":"assistant"}`, 1)
	blob := waitLiveTestLine(copied, waitLiveTestT0)
	s := read(blob, 1200)
	if lines := waitLiveSeatLines(s, b); !s.Hung || len(lines) < 2 || !strings.HasPrefix(lines[1], waitLiveWordHung+" agent-a (") || !strings.Contains(lines[1], " a Bash tool_use with no result for 20m") {
		t.Errorf("a tool use copied into a blob line: %+v, %q", s, lines)
	}
	if s := read(blob, 1199); s.Hung {
		t.Errorf("the same, one second under the bound: %+v", s)
	}
	if s := read(blob+waitLiveTestLine(waitLiveTestUser, waitLiveTestT0), 5000); s.Hung {
		t.Errorf("the same, answered: %+v", s)
	}
	if s := read(tool+waitLiveTestSend+"2026-01-01T00:00:00Z\",\"m\":{\"type\":\"assistant\"}}\n", 5000); !s.Hung {
		t.Errorf("a plain send after it is no turn: %+v", s)
	}
	two := []waitLiveFile{{Name: "agent-a.jsonl", First: first, Mtime: 5}, {Name: "agent-b.jsonl", First: first, Mtime: 9},
		{Name: "agent-c.jsonl", First: first, Mtime: 9}, {Name: "agent-d.jsonl", First: "other", Mtime: 99}}
	if s := waitLiveSeatOf(two, "d/s1.md", "d/s1.md", "/r/d/s1.md", 100, b); s.Agent != "b" || s.Named != 3 {
		t.Errorf("the transcript written last: %+v", s)
	}
	if s := waitLiveSeatOf(two, "d/s2.md", "d/s2.md", "/r/d/s2.md", 100, b); s.Named != 0 {
		t.Errorf("no brief names it: %+v", s)
	}
}

func TestWaitLiveBounds(t *testing.T) {
	if b := waitLiveDefaults(600); b != (waitLiveBounds{600, 1200, 1200, 1200, 120, 5}) {
		t.Errorf("defaults %+v", b)
	}
	for in, want := range map[string]int64{"": 7, "12x": 7, "-1": 7, " 5": 7, "0": 0, "090": 90, "99999999999999999999": math.MaxInt64} {
		if got := waitLiveBoundOr(in, 7); got != want {
			t.Errorf("setting %q = %d, want %d", in, got, want)
		}
	}
	if waitLiveScanDue(100, 159, 10) || !waitLiveScanDue(100, 160, 10) || waitLiveScanDue(100, 189, 90) || !waitLiveScanDue(100, 190, 90) {
		t.Error("the scan's cadence")
	}
}

func TestWaitLiveLines(t *testing.T) {
	b := waitLiveDefaults(600)
	again := WaitCommand(WaitVerb, "d/x.md", WaitResetFlag)
	a := waitLiveAgent{ID: "a1", Description: "fix\nit", Notice: waitLiveNotice{At: "T1", Summary: "S"}, NoticeFailed: true, OpenPast: true, OpenFor: 1300}
	d := waitLiveDispatch{Agent: "a1", Path: "/p/agent-a1.jsonl", Age: 61}
	as := func(class string) waitLiveDispatch { x := d; x.Class = class; return x }
	seat := waitLiveSeat{Target: "s.md", Named: 2, Agent: "a1", Silent: 1260, Hung: true, Tool: "Bash"}
	for _, r := range []struct {
		lines []string
		at    int
		want  string
	}{
		{waitLiveLivenessLines(waitLiveSession{}), 0, "LIVENESS  unavailable "},
		{waitLiveLivenessLines(waitLiveSession{Known: true, Quiet: 180}), 0, "LIVENESS  a teammate in this session took a turn 3m ago."},
		{waitLiveStalledLines(waitLiveStall{"agent-c.jsonl", 6, 5}, b), 0, "TEAMMATE STALLED agent-c.jsonl -- its last 6 requests have had no reply, and the last 5 gaps"},
		{waitLiveIdleLines(waitLiveSession{Known: true, Quiet: 1200}), 0, "TEAMMATE IDLE, DELIVERABLE ABSENT -- "},
		{waitLiveFailedLines(a, "", []string{"x", "y"}, b), 0, "DISPATCH FAILED agent-a1 (fix it) -- the harness reported it failed, and its last request"},
		{waitLiveFailedLines(a, "", []string{"x", "y"}, b), 4, "  Not delivered: x y"},
		{waitLiveFinishedLines("/e x", waitLiveAgent{ID: "a1"}, "r.md", false), 0, "DISPATCH FINISHED agent-a1 (no meta.json) -- "},
		{waitLiveFinishedLines("/e x", a, "r.md", true), 5, "    " + tByEngine("'/e x'", WaitMarkVerb, WaitMarkRepairFlag, "r.md", "<pass>")},
		{waitLiveDispatchLines(as(waitLiveLive), true, again), 0, "  LIVE DISPATCH agent-a1 -- its own transcript took a turn 61s ago:"},
		{waitLiveDispatchLines(as(waitLiveRecent), true, again), 1, "    /p/agent-a1.jsonl"},
		{waitLiveDispatchLines(as(waitLiveStopped), true, again), 0, "  STOPPED DISPATCH agent-a1 -- its own transcript last took a turn 61s ago:"},
		{waitLiveDispatchLines(as(waitLiveWedged), true, again), 0, "  STALLED DISPATCH agent-a1 -- the model is not answering it; last turn 61s ago:"},
		{waitLiveDispatchLines(as(waitLiveWedged), true, again), 5, "    " + again},
		{waitLiveSeatLines(seat, b), 0, "REVIEW SHARD s.md -- not delivered; agent-a1 silent 21m (2 transcripts name it)"},
		{waitLiveSeatLines(seat, b), 1, "REVIEW SEAT HUNG agent-a1 (s.md) -- its transcript ends in a Bash tool_use with no result for 21m (bound 1200s)"},
		{waitLiveSeatLines(waitLiveSeat{Target: "s.md"}, b), 0, "REVIEW SHARD s.md -- not delivered; no agent transcript's brief names this path"},
		{[]string{waitLiveSeatsUnavailable()}, 0, "REVIEW SHARDS  silence ages unavailable "},
	} {
		if r.at >= len(r.lines) || !strings.HasPrefix(r.lines[r.at], r.want) {
			t.Errorf("line %d of %q does not open %q", r.at, r.lines, r.want)
		}
	}
	if waitLiveDispatchLines(as(waitLiveNone), true, again) != nil {
		t.Error("a reading that says nothing printed lines")
	}
}

// A delivery whose seal no longer holds is closed again by a mark of the engine the call runs, in both forms.
func TestWaitDeliverSealBrokenRunsTheCallsEngine(t *testing.T) {
	for _, row := range []struct{ token, verb string }{{WaitSeatToken, WaitMarkVerb}, {WaitRepairToken, WaitMarkRepairVerb}} {
		line := waitDeliverLine(waitDeliverAsk{Token: row.token, Engine: "/e x/scripts/ai-dlc"}, "r.md", waitDelivery{Reason: waitDeliverSealBroken})
		if want := "'/e x/scripts/ai-dlc'/go/ai-dlc " + row.verb + " r.md "; !strings.Contains(line, want) {
			t.Errorf("%s: %q does not hold %q", row.token, line, want)
		}
	}
}
