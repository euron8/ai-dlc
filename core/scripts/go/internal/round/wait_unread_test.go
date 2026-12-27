package round

import (
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// waitUnreadFS fails every reading of the paths no names.
type waitUnreadFS struct {
	base.FS
	no func(path string) bool
}

func (f waitUnreadFS) Stat(path string) (base.Info, error) {
	if f.no(path) {
		return base.Info{}, os.ErrPermission
	}
	return f.FS.Stat(path)
}

func (f waitUnreadFS) ReadFile(path string) ([]byte, error) {
	if f.no(path) {
		return nil, os.ErrPermission
	}
	return f.FS.ReadFile(path)
}

func (f waitUnreadFS) ReadDir(path string) ([]string, error) {
	if f.no(path) {
		return nil, os.ErrPermission
	}
	return f.FS.ReadDir(path)
}

// unread makes the beats of b fail to read one path; "" is none.
func (b *waitBeatTest) unread(path string) {
	b.files = func(f base.FS) base.FS {
		return waitUnreadFS{f, func(p string) bool { return p == path }}
	}
}

const waitUnreadSays = " cannot be read, so nothing is said or decided from it: "

// A record of the join that is there and cannot be read refuses the call; the same record, read, does not.
func TestWaitUnreadRecordIsRefused(t *testing.T) {
	basetest.Beside(t)
	for _, ext := range []string{"", waitBeatBoundExt, waitJoinedSinceExt, waitJoinedSettleExt, waitJoinedRevisedExt, waitJoinedDeliveredExt,
		waitBeatGrantsExt, waitBeatArmExt, waitProgressMarkTail, "the bound of every join"} {
		for _, readable := range []bool{true, false} {
			b := waitBeatNew(t)
			b.spend("a.md", 1)
			path := b.path("a.md", ext)
			if ext == "the bound of every join" {
				path = waitCounterDir(b.w) + "/" + waitBeatBoundExt
			}
			text := "1"
			if ext == waitJoinedSinceExt {
				text = waitLeaseTestGet(path)
			}
			b.put(path, text, 0)
			if readable {
				b.want("read "+ext, b.run("a.md"), 0, 59, "waiting=a.md")
				continue
			}
			b.unread(path)
			r := b.run("a.md")
			b.want("unread "+ext, r, 2, 0, "refused=state")
			if got := waitLeaseTestGet(path); got != text || !strings.Contains(string(r.PrintedErr), " a.md cannot be ") {
				t.Errorf("%q: it holds %q, not %q, and the call said %s", ext, got, text, r.PrintedErr)
			}
			if got := b.at("a.md", ""); got != "1" {
				t.Errorf("%q: the count is %s", ext, got)
			}
			if got := waitLeaseTestGet(record.LeasePath(b.w)); got != "<none>" {
				t.Errorf("%q: the lease stays: %s", ext, got)
			}
		}
	}
}

// A bound of every join is read only for a join that has none of its own.
func TestWaitUnreadSharedBoundOfAJoinWithItsOwn(t *testing.T) {
	basetest.Beside(t)
	b := waitBeatNew(t)
	b.spend("a.md", 1)
	b.put(b.path("a.md", waitBeatBoundExt), "6", 0)
	shared := waitCounterDir(b.w) + "/" + waitBeatBoundExt
	b.put(shared, "6", 0)
	b.unread(shared)
	b.want("its own", b.run("a.md"), 0, 59, "waiting=a.md")
}

func TestWaitUnreadRecordRefusesAStatus(t *testing.T) {
	for _, ext := range []string{waitJoinedSinceExt, waitJoinedSettleExt, waitJoinedRevisedExt, waitJoinedDeliveredExt} {
		b := waitBeatNew(t)
		b.put("a.md", "x", 0)
		b.spend("a.md", 1)
		if ext != waitJoinedSinceExt {
			b.put(b.path("a.md", ext), "1", 0)
		}
		if r := waitStatusTestRun(t, b.w, "a.md"); r.Exit != 0 || r.Values[WaitValueDelivered] != "a.md" {
			t.Errorf("read %s: %d %q %s", ext, r.Exit, r.Values, r.PrintedErr)
		}
		w := b.w
		w.FS = waitUnreadFS{w.FS, func(p string) bool { return p == b.path("a.md", ext) }}
		if r := waitStatusTestRun(t, w, "a.md"); r.Exit != 2 || r.Values[WaitValueRefused] != waitStatusRefusedState || len(r.Printed) != 0 {
			t.Errorf("unread %s: %d %q %s", ext, r.Exit, r.Values, r.Printed)
		}
	}
}

// The one agent of a dispatch is told only when every meta file of the session is read.
func TestWaitUnreadMetaFile(t *testing.T) {
	basetest.Beside(t)
	s := waitDispatchNew(t)
	s.ledger(waitDispatchRowText("toolu_a", "", waitDispatchTS1))
	s.put(s.lead, waitDispatchLine(waitDispatchUse, "Agent", `{}`, "")+"\n")
	s.meta("aaa", `{"toolUseId":"toolu_a"}`)
	s.meta("free", `{"toolUseId":"`+waitDispatchUse+`"}`)
	s.meta("other", `{"toolUseId":"toolu_a"}`)
	other := record.TranscriptSubagentMetaPath(s.lead, "other")
	dir := record.TranscriptSubagentDir(s.lead)
	if rows, no := waitDispatchResolve(s.w, []string{"toolu_a"}, new(string)); rows != nil || !strings.Contains(no, "agent-aaa, agent-other.") {
		t.Errorf("two agents say so: %+v %q", rows, no)
	}
	readable := s.w.FS
	for _, path := range []string{other, dir} {
		s.w.FS = waitUnreadFS{readable, func(p string) bool { return p == path }}
		for _, id := range []string{"toolu_a", "aaa"} {
			if rows, no := waitDispatchResolve(s.w, []string{id}, new(string)); rows != nil || !strings.Contains(no, "cannot be ") {
				t.Errorf("%s, %s: %+v %q", path, id, rows, no)
			}
		}
		s.want("a dispatch with no row", waitDispatchUse, "", "", WaitDispatchCauseTranscript, true)
		s.want("a dispatch with a row", "toolu_a", "", waitDispatchTS1, "", false)
	}
	s.w.FS = readable
	if err := os.Remove(other); err != nil {
		t.Fatal(err)
	}
	if rows, no := waitDispatchResolve(s.w, []string{"toolu_a"}, new(string)); no != "" || rows[0].Agent != "aaa" {
		t.Errorf("one agent says so: %+v %q", rows, no)
	}
}

// What is only watched and cannot be read is named once, and ends no beat, extends none and calls nobody finished,
// failed, silent or idle.
func TestWaitUnreadTranscripts(t *testing.T) {
	basetest.Beside(t)
	const verdicts = "DISPATCH |TEAMMATE |LIVE DISPATCH|REVIEW SEAT HUNG| silent "
	none := func(b *waitBeatTest, what string, r base.Result) {
		b.t.Helper()
		for _, v := range strings.Split(verdicts, "|") {
			b.not(what, r, v)
		}
	}
	// the lead's transcript is found, and then its text cannot be read
	hide := func(b *waitBeatTest, path string) {
		b.files = func(f base.FS) base.FS { return waitGapReadFS{f, path, func() error { return os.ErrPermission }} }
	}
	for _, unread := range []string{"", "lead", "agent"} {
		// the harness reported the agent failed
		b := waitBeatNew(t)
		b.agent("a1", 30, b.turn(20))
		b.put(b.lead, waitLiveTestNotice("a1", "failed", b.now()), 0)
		path := map[string]string{"lead": b.lead, "agent": record.TranscriptSubagentPath(b.lead, "a1")}[unread]
		args := []string{"a.md", WaitDispatchFlag, "a1"}
		if unread == "" {
			r := b.run(args...)
			b.want("failed", r, 0, 0, "waiting=a.md")
			b.says("failed", r, "DISPATCH FAILED agent-a1 ")
		} else {
			hide(b, path)
			r := b.run(args...)
			b.want("failed, unread "+unread, r, 0, 59, "waiting=a.md")
			none(b, "failed, unread "+unread, r)
			if n := strings.Count(string(r.Printed), path+waitUnreadSays); n != 1 {
				t.Errorf("unread %s is named %d times in\n%s", unread, n, r.Printed)
			}
		}

		// a repair's wait is spent, and its agent took a turn just now
		b = waitBeatNew(t)
		b.agent("a1", 30, b.turn(1))
		path = map[string]string{"lead": b.lead, "agent": record.TranscriptSubagentPath(b.lead, "a1")}[unread]
		b.spend("a.md", 6)
		args = []string{"a.md", WaitCompleteRepairFlag, WaitDispatchFlag, "a1"}
		if unread == "" {
			r := b.run(args...)
			if b.says("live", r, waitBeatWordProgress); r.Exit != 0 || b.sleeps == 0 {
				t.Errorf("live: exit %d, %d sleeps", r.Exit, b.sleeps)
			}
			continue
		}
		hide(b, path)
		r := b.run(args...)
		b.want("live, unread "+unread, r, 1, 0, "spent=a.md")
		none(b, "live, unread "+unread, r)
		if got := b.at("a.md", waitBeatGrantsExt); got != "<none>" {
			t.Errorf("unread %s: %s extensions", unread, got)
		}
	}
}

// Silence is judged over every transcript of the session, or, with dispatches, over theirs.
func TestWaitUnreadSilence(t *testing.T) {
	basetest.Beside(t)
	for _, tc := range []struct {
		name, unread string
		args         []string
		idle         bool
	}{
		{"all read", "", nil, true},
		{"one of the session's", "a2", nil, false},
		{"another teammate's", "a2", []string{WaitDispatchFlag, "a1"}, true},
		{"the dispatch's own", "a1", []string{WaitDispatchFlag, "a1"}, false},
		{"the directory", "dir", nil, false},
	} {
		b := waitBeatNew(t)
		b.agent("a1", 5000, b.turn(4000))
		b.agent("a2", 5000, b.turn(4000))
		path := record.TranscriptSubagentPath(b.lead, tc.unread)
		if tc.unread == "dir" {
			path = record.TranscriptSubagentDir(b.lead)
		}
		b.unread(path)
		r := b.run(append([]string{"a.md"}, tc.args...)...)
		b.want(tc.name, r, 0, 59, "waiting=a.md")
		if got := strings.Contains(string(r.Printed), waitLiveWordIdle); got != tc.idle {
			t.Errorf("%s: idle %v in\n%s", tc.name, got, r.Printed)
		}
		if got := strings.Contains(string(r.Printed), path+waitUnreadSays); got == tc.idle {
			t.Errorf("%s: named %v in\n%s", tc.name, got, r.Printed)
		}
	}
}

func TestWaitUnreadSeat(t *testing.T) {
	b := waitLiveDefaults(600)
	brief := `{"type":"user","message":{"role":"user","content":"write d/s1.md"},"timestamp":"2026-01-01T00:00:00Z"}` + "\n"
	w, transcript := waitLiveTestTree(t, "", map[string]string{"one": brief + waitLiveTestLine(waitLiveTestTool, waitLiveTestT0), "two": brief})
	now := int64(waitLiveTestT0 + 1200)
	if seats, unread, ok := waitLiveSeatsRead(w, transcript, []string{"d/s1.md"}, now, b); !ok || len(unread) != 0 || seats[0].Named != 2 {
		t.Errorf("read: %+v %v", seats, unread)
	}
	two := record.TranscriptSubagentPath(transcript, "two")
	w.FS = waitUnreadFS{w.FS, func(p string) bool { return p == two }}
	seats, unread, ok := waitLiveSeatsRead(w, transcript, []string{"d/s1.md"}, now, b)
	if !ok || len(unread) != 1 || unread[0].Path != two || seats[0] != (waitLiveSeat{Target: "d/s1.md", Unread: true}) {
		t.Errorf("unread: %+v %v %v", seats, unread, ok)
	}
	if lines := waitLiveSeatLines(seats[0], b); len(lines) != 1 || !strings.Contains(lines[0], "is not judged") {
		t.Errorf("said %q", lines)
	}
}

// A repair's record that cannot be read may be closed: its agent is not said to have left it open.
func TestWaitUnreadTargetOfAFinishedAgent(t *testing.T) {
	basetest.Beside(t)
	for _, readable := range []bool{true, false} {
		b, args := waitGapFinished(t)
		b.put("x.md", "1\n", 0)
		if !readable {
			b.unread("x.md")
		}
		r := b.run(args...)
		if got := strings.Contains(string(r.Printed), "DISPATCH FINISHED agent-a1 "); got != readable || (b.sleeps == 0) != readable {
			t.Errorf("readable %v: finished %v, %d sleeps\n%s", readable, got, b.sleeps, r.Printed)
		}
	}
}

func TestWaitUnreadSnapshot(t *testing.T) {
	basetest.Beside(t)
	for _, readable := range []bool{true, false} {
		b := waitBeatNew(t)
		b.agent("a1", 30, b.turn(20))
		b.put(b.lead, waitLiveTestNotice("a1", "failed", b.now()), 0)
		path := record.SnapshotPath(b.w)
		b.put(path, "# none\n", 0)
		claim := "In-Flight row claims deliverable: none "
		if !readable {
			b.unread(path)
			claim = "In-Flight row claims deliverable: not known"
		}
		r := b.run("a.md", WaitDispatchFlag, "a1")
		b.says("the claim", r, "  "+claim)
		if got := strings.Contains(string(r.Printed), path+waitUnreadSays); got == readable {
			t.Errorf("readable %v: named %v in\n%s", readable, got, r.Printed)
		}
	}
	b := waitBeatNew(t)
	b.agent("a1", 30, b.turn(20))
	b.put("a.md", "x", 0)
	b.put(record.SnapshotPath(b.w), "# none\n", 0)
	b.unread(record.SnapshotPath(b.w))
	r := b.run("a.md", WaitDispatchFlag, "a1")
	b.want("delivered", r, 0, 0, "delivered=a.md")
	if !strings.Contains(string(r.PrintedErr), "no In-Flight row was set to delivered-reachable for a.md") {
		t.Errorf("said %s", r.PrintedErr)
	}
}

// A place that cannot be read shows no work; the one beside it still does.
func TestWaitUnreadProgress(t *testing.T) {
	basetest.Beside(t)
	for _, tc := range []struct {
		name, unread, fresh string
		exit                int
	}{
		{"all read", "", "wt/a/f", 0},
		{"the directory with the work", "wt/a", "wt/a/f", 1},
		{"the directory beside it", "wt/a", "wt/b/f", 0},
	} {
		b := waitBeatNew(t)
		b.put("wt/a/f", "x", 900)
		b.put("wt/b/f", "x", 900)
		b.spend("a.md", 6)
		b.put(b.path("a.md", waitProgressMarkTail), "", 60)
		b.put(tc.fresh, "x", 0)
		b.unread(tc.unread)
		r := b.run("a.md", WaitProgressPathFlag, "wt")
		if r.Exit != tc.exit || (b.sleeps == 0) != (tc.exit == 1) {
			t.Errorf("%s: exit %d, %d sleeps\n%s", tc.name, r.Exit, b.sleeps, r.Printed)
		}
		if got := strings.Contains(string(r.Printed), "wt/a"+waitUnreadSays); got != (tc.unread != "") {
			t.Errorf("%s: named %v in\n%s", tc.name, got, r.Printed)
		}
	}
}

// A lease or a registration that cannot be read stays, and is said once however often the wait stamps.
func TestWaitUnreadLease(t *testing.T) {
	w, c := waitLeaseTestWorld(t)
	waitLeaseTestPut(t, record.LeasePath(w), "1 "+strconv.Itoa(waitLeaseTestPid)) // run out: a wait that reads it takes it
	readable := w.FS
	unread := func(path string) { w.FS = waitUnreadFS{readable, func(p string) bool { return p == path }} }
	unread(record.LeasePath(w))
	l := waitLeaseOpen(w, 10)
	l.Stamp()
	l.Close()
	if got := waitLeaseTestGet(record.LeasePath(w)); got != "1 "+strconv.Itoa(waitLeaseTestPid) {
		t.Errorf("the lease is %q", got)
	}
	if n := strings.Count(c.Stderr(), "so it is left as it is"); n != 1 {
		t.Errorf("said %d times: %s", n, c.Stderr())
	}
	w.FS = readable
	l = waitLeaseOpen(w, 10)
	if got := waitLeaseTestGet(record.LeasePath(w)); got != waitLeaseTestText(w.Now().Unix()+30, w.Pid) {
		t.Errorf("read, the lease is %q", got)
	}
	l.Close()

	// the holder's registration, as a stamp finds it
	for _, hidden := range []bool{false, true} {
		w, c := waitLeaseTestWorld(t)
		waitLeaseTestSibling(t, w, c, waitLeaseTestPid)
		c.SetDead(waitLeaseTestPid)
		found := waitLeaseTestText(w.Now().Unix()+20, waitLeaseTestPid)
		waitLeaseTestPut(t, record.LeasePath(w), found)
		reg := waitLeaseTestReg(w, waitLeaseTestPid)
		if hidden {
			w.FS = waitUnreadFS{w.FS, func(p string) bool { return p == reg }}
		}
		waitLeaseOpen(w, 10)
		if got := waitLeaseTestGet(record.LeasePath(w)); (got == found) != hidden {
			t.Errorf("the holder's registration unread %v: the lease is %q", hidden, got)
		}
	}

	// a registration, as the end of a wait finds it
	for _, hidden := range []bool{false, true} {
		w, c := waitLeaseTestWorld(t)
		l := waitLeaseOpen(w, 10)
		until := waitLeaseTestSibling(t, w, c, waitLeaseTestPid)
		reg, want := waitLeaseTestReg(w, waitLeaseTestPid), waitLeaseTestText(until, waitLeaseTestPid)
		if hidden {
			want = "<none>"
			w.FS = waitGapReadFS{w.FS, reg, func() error { return os.ErrPermission }}
		}
		l.end(w)
		if got := waitLeaseTestGet(record.LeasePath(w)); got != want || waitLeaseTestGet(reg) == "<none>" {
			t.Errorf("unread %v: the lease is %q, want %q; the registration is %q", hidden, got, want, waitLeaseTestGet(reg))
		}
	}
}

// An old marker that cannot be read stays, and this shell's own makes no second wait skip its sleep.
func TestWaitUnreadShellMarker(t *testing.T) {
	for _, which := range []string{"", "own", "old"} {
		hidden := which == "own"
		w, c, _ := waitChainTestWorld(t)
		waitChainCheck(w, 600)
		own := waitCounterDir(w) + "/" + waitChainName(w.Ppid)
		old := waitCounterDir(w) + "/" + waitChainName(waitLeaseTestPid)
		waitLeaseTestPut(t, old, "1 x")
		past := w.Now().Add(-48 * time.Hour)
		if err := os.Chtimes(old, past, past); err != nil {
			t.Fatal(err)
		}
		if which != "" {
			no := map[string]string{"own": own, "old": old}[which]
			w.FS = waitGapReadFS{w.FS, no, func() error { return os.ErrPermission }}
		}
		if got := waitChainCheck(w, 600); got == hidden {
			t.Errorf("unread %v: chained %v", hidden, got)
		}
		if got := waitLeaseTestGet(old); (got == "<none>") != (which != "old") {
			t.Errorf("unread %q: the old marker is %q", which, got)
		}
		if got := strings.Contains(c.Stderr(), "marker "+own+" cannot be read"); got != hidden {
			t.Errorf("unread %v: said %q", hidden, c.Stderr())
		}
	}
}
