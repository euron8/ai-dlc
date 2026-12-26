package round

import (
	"errors"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
	"ai-dlc/internal/seal"
)

// waitGapFS asks no before each write; an error it gives is the write's.
type waitGapFS struct {
	base.FS
	no func(path, text string) error
}

func (f waitGapFS) WriteFile(path string, data []byte, mode uint32) error {
	if err := f.no(path, string(data)); err != nil {
		return err
	}
	return f.FS.WriteFile(path, data, mode)
}

var errWaitGap = errors.New("no write here")

// writes makes the beats of b ask no before each write.
func (b *waitBeatTest) writes(no func(path, text string) error) {
	b.files = func(f base.FS) base.FS { return waitGapFS{f, no} }
}

const waitGapClosed = "1\n" + WaitRepairToken + "1 \nmore\n" // it holds a repair's line, and does not end in it

// The first path is never delivered; the second is watched all the same.
func TestWaitBeatLooksAtEveryPath(t *testing.T) {
	basetest.Beside(t)
	b := waitBeatNew(t)
	b.during = func(n int) {
		switch n {
		case 2:
			b.put("s.md", waitDeliverTestBare("1\n"), 0)
		case 3:
			b.put("s.md", "2\n", 0)
		case 4:
			b.put("s.md", waitDeliverTestSealed("2\n"), 0)
		}
	}
	r := b.run("never.md", "s.md", WaitCompleteFlag)
	b.want("changed after its marker", r, 0, 59, "delivered=s.md", "waiting=never.md")
	b.says("changed after its marker", r, "REVISED-AFTER-MARKER 1 s.md --")

	b = waitBeatNew(t)
	b.during = func(n int) {
		if n == 2 {
			b.put("s.md", waitDeliverTestBare("1\n"), 0)
		}
		if n == 4 && b.at("s.md", waitJoinedSettleExt) == "<none>" {
			t.Error("the marker's window is not open")
		}
	}
	b.want("a bare marker", b.run("never.md", "s.md", WaitCompleteFlag), 0, 59, "delivered=s.md", "waiting=never.md")
}

// waitGapFinished is a repair wait whose one agent has finished, with x.md and y.md closed: its end is news for
// neither, until one is opened again.
func waitGapFinished(t *testing.T) (*waitBeatTest, []string) {
	b := waitBeatNew(t)
	b.agent("a1", 30, b.turn(20))
	b.put(b.lead, waitLiveTestNotice("a1", "completed", b.now()-10), 0)
	b.put("x.md", waitGapClosed, 0)
	b.put("y.md", waitGapClosed, 0)
	return b, []string{"x.md", "y.md", WaitCompleteRepairFlag, WaitDispatchFlag, "a1"}
}

func (b *waitBeatTest) counts(what string, want ...string) {
	b.t.Helper()
	for i, p := range []string{"x.md", "y.md"} {
		if got := b.at(p, ""); got != want[i] {
			b.t.Errorf("%s: %s counts %s, want %s", what, p, got, want[i])
		}
	}
}

// A beat that ends early costs no path of the call, and an agent's end takes a path's charge back once.
func TestWaitBeatEarlyEndGivesEveryPathBack(t *testing.T) {
	basetest.Beside(t)
	b, args := waitGapFinished(t)
	open := func(at int, path string) {
		b.during = func(n int) {
			if n == at {
				b.put(path, "1\n", 0)
			}
		}
	}
	open(3, "y.md")
	r := b.run(args...)
	b.want("one path of two", r, 0, 3, "unfinished=x.md\ny.md")
	b.says("one path of two", r, "WAITING   x.md -- beat 0/6, ", "WAITING   y.md -- beat 0/6, ", "DISPATCH FINISHED agent-a1 ", "  This beat ended early on that report: it is not charged")
	b.counts("one path of two", "0", "0")
	for _, p := range []string{"x.md", "y.md"} {
		if got := b.records(p); !strings.Contains(got, "failed-a1-K") {
			t.Errorf("%s keeps %q", p, got)
		}
	}
	// x.md had its charge back for this agent: the next beat runs its length and costs both
	open(2, "x.md")
	r = b.run(args...)
	b.want("the other path", r, 0, 59, "unfinished=x.md\ny.md")
	b.not("the other path", r, "ended early")
	b.counts("the other path", "1", "1")

	// one path had it in an earlier call, and the other opens in the middle of a beat
	b, args = waitGapFinished(t)
	b.put("x.md", "1\n", 0)
	b.want("x.md alone", b.run("x.md", WaitCompleteRepairFlag, WaitDispatchFlag, "a1"), 0, 0, "unfinished=x.md")
	open(3, "y.md")
	r = b.run(args...)
	b.want("never twice", r, 0, 59, "unfinished=x.md\ny.md")
	b.not("never twice", r, "ended early")
	b.counts("never twice", "1", "1")
}

// A path that was not charged gets nothing back.
func TestWaitBeatEarlyEndLeavesAnUnchargedPath(t *testing.T) {
	basetest.Beside(t)
	b, args := waitGapFinished(t)
	b.during = func(n int) {
		if n == 2 { // another wait starts x.md again
			waitLeaseTestPut(t, b.path("x.md", ""), "0")
		}
		if n == 3 {
			b.put("y.md", "1\n", 0)
		}
	}
	b.writes(func(path, text string) error {
		if path == b.path("x.md", "") && text == "1" { // another wait brings y.md to its bound just before this one counts it
			waitLeaseTestPut(t, b.path("y.md", ""), "6")
		}
		return nil
	})
	b.want("at its bound", b.run(args...), 0, 3, "unfinished=x.md\ny.md")
	b.counts("at its bound", "0", "6")
}

// Where an early end cannot be recorded for every path, or a charge cannot be taken back, the beat runs its length.
func TestWaitBeatEarlyEndAllOrNothing(t *testing.T) {
	basetest.Beside(t)
	for _, what := range []string{"a record", "a count"} {
		b, args := waitGapFinished(t)
		opened := false
		b.during = func(n int) {
			if n == 3 {
				b.put("y.md", "1\n", 0)
				opened = true
			}
		}
		bad := b.path("y.md", "")
		if what == "a record" {
			bad = waitCounterDir(b.w) + "/" + waitBeatFailedName("a1", waitKey("", "y.md"))
		}
		b.writes(func(path, _ string) error {
			if opened && path == bad {
				return errWaitGap
			}
			return nil
		})
		r := b.run(args...)
		b.want(what, r, 0, 59, "unfinished=x.md\ny.md")
		b.not(what, r, "ended early")
		b.counts(what, "1", "1")
		if got := b.records("x.md") + b.records("y.md"); strings.Contains(got, waitBeatFailedHead) {
			t.Errorf("%s: left %q", what, got)
		}
	}
}

// A refused call leaves no file and no directory.
func TestWaitBeatRefusedMakesNothing(t *testing.T) {
	basetest.Beside(t)
	for _, state := range []string{"", "deep/er", "/"} {
		b := waitBeatNew(t)
		if state == "/" {
			state = b.w.Root + "/abs/olute"
		}
		b.c.SetEnv(waitStateName(), state)
		for _, tc := range []struct {
			word  string
			lease bool // refused only once the ledger was read
			args  []string
		}{
			{"usage", false, []string{"a.md", "b.md", "a.md"}},
			{"usage", false, []string{"a.md", WaitCompleteFlag, WaitCompleteRepairFlag}},
			{"usage", false, []string{"a.md", WaitSinceFlag, "soon"}},
			{"progress", false, []string{"a.md", WaitProgressPathFlag, "none"}},
			{"dispatch", true, []string{"a.md", WaitDispatchFlag, "toolu_none"}},
			{"state", true, []string{"a.md"}},
		} {
			b.files = nil
			wrote := 0
			b.writes(func(path, _ string) error {
				wrote++
				if path == b.path("a.md", waitBeatBoundExt) {
					return errWaitGap
				}
				return nil
			})
			strict, before := waitStatusTestTree(t, b.w.Root), tWaitTree(t, b.w)
			what := "state " + state + ": " + strings.Join(tc.args, " ")
			b.want(what, b.run(tc.args...), 2, 0, "refused="+tc.word)
			tWaitSameTree(t, what, before, tWaitTree(t, b.w))
			if !tc.lease && (wrote != 0 || waitStatusTestTree(t, b.w.Root) != strict) {
				t.Errorf("%s: %d writes", what, wrote)
			}
			if tc.lease && wrote == 0 {
				t.Errorf("%s: no lease was written", what)
			}
		}
	}
	// what another wait keeps in the same directories stays
	b := waitBeatNew(t)
	until := waitLeaseTestSibling(t, b.w, b.c, waitLeaseTestPid)
	waitLeaseTestPut(t, record.LeasePath(b.w), waitLeaseTestText(until, waitLeaseTestPid))
	before := tWaitTree(t, b.w)
	b.want("beside another wait", b.run("a.md", WaitDispatchFlag, "toolu_none"), 2, 0, "refused=dispatch")
	tWaitSameTree(t, "beside another wait", before, tWaitTree(t, b.w))
}

// A call refused because one path's count cannot be written has changed no other path's join.
func TestWaitBeatPrepareAllOrNothing(t *testing.T) {
	basetest.Beside(t)
	for _, args := range [][]string{{"a.md", "b.md", WaitResetFlag}, {"a.md", "b.md"}} {
		b := waitBeatNew(t)
		mark := b.path("a.md", waitProgressMarkTail)
		for ext, text := range map[string]string{"": "4", ".since": "77", ".grants": "2", ".bound": "9", ".settle": "h 1", ".revised": "3", ".delivered": "h", ".arm": "7 7"} {
			b.put(b.path("a.md", ext), text, 500)
			b.put(b.path("b.md", ext), text, 500)
		}
		b.put(mark, "", 500)
		b.put(waitCounterDir(b.w)+"/"+waitBeatFailedName("a1", waitKey("", "a.md")), "5", 500)
		before, at := tWaitTree(t, b.w), waitProgressTestTime(t, mark)
		b.writes(func(path, _ string) error {
			if path == b.path("b.md", "") {
				return errWaitGap
			}
			return nil
		})
		r := b.run(args...)
		b.want("refused", r, 2, 0, "refused=state")
		tWaitSameTree(t, "refused", before, tWaitTree(t, b.w))
		if !strings.Contains(string(r.PrintedErr), "the count of b.md ") || strings.Contains(string(r.PrintedErr), "put back") || !waitProgressTestTime(t, mark).Equal(at) {
			t.Errorf("mark %v, %s", waitProgressTestTime(t, mark), r.PrintedErr)
		}
		b.files = nil
		b.want("the twin", b.run(args...), 0, 59, "waiting=a.md\nb.md")
		if got := b.records("a.md"); strings.Contains(got, "grants") || b.at("a.md", "") != "1" {
			t.Errorf("the twin keeps %q, count %s", got, b.at("a.md", ""))
		}
	}
	// a record that cannot be put back is named
	b := waitBeatNew(t)
	b.put(b.path("a.md", ""), "4", 0)
	n := 0
	b.writes(func(path, _ string) error {
		if path == b.path("a.md", "") {
			n++
		}
		if path == b.path("b.md", "") || n > 1 {
			return errWaitGap
		}
		return nil
	})
	if r := b.run("a.md", "b.md", WaitResetFlag); r.Exit != 2 || !strings.Contains(string(r.PrintedErr), b.path("a.md", "")+" could not be put back as it was") {
		t.Errorf("%d %s", r.Exit, r.PrintedErr)
	}
}

// A count that is there and cannot be read is not taken for none.
func TestWaitBeatCountThatCannotBeRead(t *testing.T) {
	b := waitBeatNew(t)
	b.put(waitCounterDir(b.w)+"/x", "", 0)
	if err := os.Symlink("/dev/null", b.path("a.md", "")); err != nil {
		t.Fatal(err)
	}
	b.want("a device", b.run("a.md"), 2, 0, "refused=state")
	b = waitBeatNew(t)
	b.put(b.path("a.md", ""), "6", 0)
	b.files = func(f base.FS) base.FS {
		return waitGapReadFS{f, b.path("a.md", ""), func() error { return errWaitGap }}
	}
	b.want("no read", b.run("a.md"), 2, 0, "refused=state")
	if got := b.at("a.md", ""); got != "6" {
		t.Errorf("the count became %s", got)
	}
}

// waitGapReadFS asks then before each read of one path; an error it gives is the read's.
type waitGapReadFS struct {
	base.FS
	path string
	then func() error
}

func (f waitGapReadFS) ReadFile(path string) ([]byte, error) {
	if path == f.path {
		if err := f.then(); err != nil {
			return nil, err
		}
	}
	return f.FS.ReadFile(path)
}

// A charge that cannot be taken back ends the call: its count is wrong.
func TestWaitBeatPutBackFails(t *testing.T) {
	b := waitBeatNew(t)
	charged := false
	b.writes(func(path, text string) error {
		if path == b.path("b.md", waitJoinedSinceExt) { // c.md is written after the first look at it, and seen at the next
			b.put("c.md", "x", 0)
		}
		if path == b.path("b.md", "") && text == "1" {
			charged = true
			return nil
		}
		if path == b.path("b.md", "") && charged || path == b.path("a.md", "") && text != "0" {
			return errWaitGap
		}
		return nil
	})
	r := b.run("c.md", "b.md", "a.md")
	b.want("wrong", r, 2, 0, "refused=state", "waiting=c.md\nb.md\na.md", "delivered=", "unfinished=", "unsettled=", "spent=")
	if !strings.Contains(string(r.PrintedErr), "REFUSED: "+WaitVerb+": the count of b.md is wrong and could not be put back to 0") {
		t.Errorf("said %s", r.PrintedErr)
	}
	b.not("wrong", r, "BEAT COMPLETE", "DELIVERED")
}

// The mark of work moves with every look at a path that is still out, so that work seen once extends no later
// beat. A wait chained to another in its shell call leaves it.
func TestWaitBeatMarkMovesWithEveryLook(t *testing.T) {
	basetest.Beside(t)
	for _, tc := range []struct {
		name   string
		exit   int
		sleeps int
		moves  bool
		set    func(b *waitBeatTest)
	}{
		{"it sleeps", 0, 59, true, func(b *waitBeatTest) {}},
		{"chained", 0, 0, false, func(b *waitBeatTest) {
			waitChainCheck(b.w, 600)
		}},
		{"ended early before its first sleep", 0, 0, true, func(b *waitBeatTest) {
			b.put(b.lead, waitLiveTestNotice("a1", "failed", b.now()), 0)
		}},
		{"its charge cannot be written", 2, 0, true, func(b *waitBeatTest) {
			b.writes(func(path, text string) error {
				if path == b.path("a.md", "") && text == "1" {
					return errWaitGap
				}
				return nil
			})
		}},
		{"spent", 1, 0, true, func(b *waitBeatTest) { b.spend("a.md", 6) }},
	} {
		b := waitBeatNew(t, basetest.Ppid(waitChainTestShell))
		b.c.SetAlive(waitChainTestShell, b.w.Now().Add(-time.Hour))
		b.put("wt/f", "x", 900)
		b.agent("a1", 30, b.turn(20))
		mark := b.path("a.md", waitProgressMarkTail)
		b.put(mark, "", 600)
		at := waitProgressTestTime(t, mark)
		tc.set(b)
		r := b.run("a.md", WaitProgressPathFlag, "wt", WaitDispatchFlag, "a1")
		if r.Exit != tc.exit || b.sleeps != tc.sleeps {
			t.Errorf("%s: exit %d, %d sleeps: %s%s", tc.name, r.Exit, b.sleeps, r.Printed, r.PrintedErr)
		}
		if moved := !waitProgressTestTime(t, mark).Equal(at); moved != tc.moves {
			t.Errorf("%s: the mark moved: %v", tc.name, moved)
		}
	}
}

// An extension that cannot be recorded in both its records is not given, and is not said.
func TestWaitBeatExtensionNotRecorded(t *testing.T) {
	basetest.Beside(t)
	for _, had := range []string{"<none>", "2"} {
		b := waitBeatNew(t)
		b.spend("a.md", 6)
		if had != "<none>" {
			b.put(b.path("a.md", waitBeatGrantsExt), had, 0)
		}
		b.put(b.path("a.md", waitProgressMarkTail), "", 60)
		b.put("wt/f", "x", 0)
		b.writes(func(path, text string) error {
			if path == b.path("a.md", "") && text == "5" {
				return errWaitGap
			}
			return nil
		})
		r := b.run("a.md", WaitProgressPathFlag, "wt")
		b.want("not recorded", r, 1, 0, "spent=a.md")
		b.not("not recorded", r, "PROGRESS", "extensions are spent")
		b.says("not recorded", r, "  NOTE: a.md still shows work, and its wait was not extended only because")
		if !strings.Contains(string(r.PrintedErr), "work was seen for a.md, and its wait is NOT extended") || b.at("a.md", waitBeatGrantsExt) != had || b.at("a.md", "") != "6" {
			t.Errorf("extensions %s, count %s: %s", b.at("a.md", waitBeatGrantsExt), b.at("a.md", ""), r.PrintedErr)
		}
	}
}

// At the bound a file that is there is never called absent, whatever its state and its agent's reading.
func TestWaitBeatBoundWithAFile(t *testing.T) {
	basetest.Beside(t)
	path := tWaitPlanning("s1/coe-repair-p1.md")
	const nothing = "NON-DELIVERY "
	type reading struct {
		name string
		put  func(b *waitBeatTest) // nil: no dispatch is given
		line string
		text string
	}
	turns := func(f func(b *waitBeatTest) string) func(b *waitBeatTest) {
		return func(b *waitBeatTest) { b.agent("a1", 30, f(b)) }
	}
	readings := []reading{
		{"none", nil, nothing, ""},
		{"live", turns(func(b *waitBeatTest) string { return b.turn(5) }), "  LIVE DISPATCH agent-a1 -- its own transcript took a turn ", "  That teammate is still working. A turn in its transcript extends no wait outside " + WaitCompleteRepairFlag},
		{"recent", turns(func(b *waitBeatTest) string { return b.turn(600) }), "  LIVE DISPATCH agent-a1 -- its own transcript took a turn ", "a teammate inside one long tool call is silent exactly like this."},
		{"recent, a request open", turns(func(b *waitBeatTest) string { return b.turn(1200) + waitLiveTestSends(b.now()-700) }),
			"  LIVE DISPATCH agent-a1 -- it is waiting on the model: last turn 1200s ago, request re-sent 700s ago:", "its request is still open: it goes on when the model answers."},
		{"stopped", turns(func(b *waitBeatTest) string { return b.turn(1200) }), nothing, ""},
		{"stalled", turns(func(b *waitBeatTest) string {
			return b.turn(1000) + waitLiveTestSends(b.now()-900, 150, 150, 150, 150, 150)
		}), "  STALLED DISPATCH agent-a1 -- ", "Do not re-dispatch it: a new agent on the"},
	}
	for _, f := range []struct {
		name, text string
		ago        int64
		line       string
	}{
		{"unfinished", "1\n", 5, "UNFINISHED " + path + " -- present, last non-blank line is not "},
		{"unsettled", waitDeliverTestBare("1\n"), 5, "UNSETTLED " + path + " -- marker present"},
		{"unchanged", waitDeliverTestSealed("1\n"), 300, "UNCHANGED " + path + " -- present"},
		{"seal broken", "0" + waitDeliverTestSealed("1\n"), 5, "UNFINISHED " + path + " -- its seat-complete: line carries sha= but the file changed"},
		{"marker refused", waitDeliverTestBare("1\n"), 5, "UNFINISHED " + path + " -- ends in seat-complete: but its marker is not admitted: "},
	} {
		for _, a := range readings {
			for _, own := range []bool{false, true} {
				if own && a.put != nil {
					continue
				}
				name := f.name + ", " + a.name + ", own job " + strconv.FormatBool(own)
				b := waitBeatNew(t)
				if f.name == "unsettled" { // the seat's role text does not know the mark yet, so a bare one is taken
					b.put("core/team-roles/adversary.md", "review\n", 0)
				}
				b.spend(path, 6)
				b.put(path, f.text, f.ago)
				args := []string{path, WaitCompleteFlag}
				if a.put != nil {
					a.put(b)
					args = append(args, WaitDispatchFlag, "a1")
				}
				if own {
					args = append(args, WaitOwnJobFlag)
				}
				r := b.run(args...)
				b.want(name, r, 1, 0, "spent="+path)
				b.says(name, r, "NON-DELIVERY "+path+" -- after 6 beats.", f.line, "  UNFINISHED or UNSETTLED is NOT absence", a.line)
				b.not(name, r, "absent after", "Re-dispatch the teammate ONCE")
				if !strings.Contains(string(r.Printed), a.text) {
					t.Errorf("%s: no %q in\n%s", name, a.text, r.Printed)
				}
				for _, word := range []string{"LIVE DISPATCH", "STOPPED DISPATCH", "STALLED DISPATCH"} {
					if strings.Contains(string(r.Printed), "\n  "+word) != strings.Contains(a.line, word) {
						t.Errorf("%s: %s in\n%s", name, word, r.Printed)
					}
				}
				if strings.Contains(string(r.Printed), "  OWN JOB: ") != own {
					t.Errorf("%s: the lines for an own job: %s", name, r.Printed)
				}
			}
		}
	}

	// a repair wait whose one agent has finished: its end is told where the record holds no closing line at all
	bare := "1\n" + WaitRepairToken + "1\n"
	for _, f := range []struct {
		name, text string
		ago        int64
		line       string
		told       bool
	}{
		{"unfinished", "1\n", 5, "UNFINISHED " + path + " -- present, last non-blank line is not ", true},
		{"unsettled", bare, 5, "UNSETTLED " + path + " -- marker present", false},
		{"unchanged", "1\n", 300, "UNCHANGED " + path + " -- present", true},
		{"seal broken", "0" + waitBeatTestRepair("1\n"), 5, "UNFINISHED " + path + " -- its repair-complete: serial line carries sha= but the file changed", false},
		{"marker refused", bare, 5, "UNFINISHED " + path + " -- ends in repair-complete: serial but its marker is not admitted: ", false},
	} {
		name := f.name + ", finished"
		b := waitBeatNew(t)
		if f.name == "unsettled" {
			b.put("core/team-roles/remediator.md", "repair\n", 0)
		}
		b.spend(path, 6)
		b.put(path, f.text, f.ago)
		b.agent("a1", 30, b.turn(20))
		b.put(b.lead, waitLiveTestNotice("a1", "completed", b.now()-10), 0)
		r := b.run(path, WaitCompleteRepairFlag, WaitDispatchFlag, "a1")
		b.want(name, r, 1, 0, "spent="+path)
		b.says(name, r, "NON-DELIVERY "+path+" -- after 6 beats.", f.line, "  UNFINISHED or UNSETTLED is NOT absence")
		b.not(name, r, "absent after", "Re-dispatch the teammate ONCE", "LIVE DISPATCH", "STOPPED DISPATCH", "PROGRESS")
		if strings.Contains(string(r.Printed), "\nDISPATCH FINISHED agent-a1 ") != f.told {
			t.Errorf("%s: the agent's end: %s", name, r.Printed)
		}
	}

	// a repair wait whose agent works on, with no extension left
	b := waitBeatNew(t)
	b.spend("x.md", 6)
	b.put(b.path("x.md", waitBeatGrantsExt), "6", 0)
	b.put("x.md", "1\n", 5)
	b.agent("a1", 30, b.turn(5))
	r := b.run("x.md", WaitCompleteRepairFlag, WaitDispatchFlag, "a1")
	b.want("every extension used", r, 1, 0, "spent=x.md")
	b.says("every extension used", r, "  LIVE DISPATCH agent-a1 -- ", "  That teammate is still writing, and every extension of this wait is spent.")
	b.not("every extension used", r, "PROGRESS", "Re-dispatch the teammate ONCE")
}

func TestWaitBeatEndsUnsettled(t *testing.T) {
	basetest.Beside(t)
	b := waitBeatNew(t)
	b.c.SetEnv(waitDeliverSettleEnv, "700")
	b.during = func(n int) {
		if n == 1 {
			b.put("a.md", waitDeliverTestBare("1\n"), 0)
		}
	}
	r := b.run("a.md", WaitCompleteFlag)
	b.want("unsettled", r, 0, 59, "unsettled=a.md")
	b.says("unsettled", r, "WAITING   a.md -- beat 1/6, ", "BEAT COMPLETE -- 0 delivered, 1 still out.")
	b.want("settled in the next", b.run("a.md", WaitCompleteFlag), 0, 13, "delivered=a.md")
}

// The lease is the root's wherever the counters are kept, and goes to another wait that is running.
func TestWaitBeatLeaseAndAnotherWait(t *testing.T) {
	basetest.Beside(t)
	b := waitBeatNew(t)
	b.c.SetEnv(waitStateName(), "elsewhere")
	b.c.SetAlive(waitLeaseTestPid, b.w.Now().Add(-time.Minute))
	lease := func() string { return waitLeaseTestGet(record.LeasePath(b.w)) }
	sibling := waitLeaseTestReg(b.w, waitLeaseTestPid)
	var until int64
	seen := 0
	b.during = func(int) {
		if got := lease(); got != waitLeaseTestText(b.now()+30, b.w.Pid) {
			t.Errorf("the lease is %q", got)
		}
		seen++
		until = b.now() + 25
		b.put(sibling, strconv.FormatInt(until, 10), 0)
	}
	b.want("beside it", b.run("a.md"), 0, 59, "waiting=a.md")
	if got := lease(); got != waitLeaseTestText(until, waitLeaseTestPid) || seen != 59 {
		t.Errorf("on return the lease is %q", got)
	}
	if b.at("a.md", "") != "1" || !strings.HasPrefix(b.path("a.md", ""), b.w.Root+"/elsewhere/") {
		t.Errorf("the count is %s at %s", b.at("a.md", ""), b.path("a.md", ""))
	}
	for _, name := range []string{waitBaseName(record.LeasePath(b.w)), waitBeatsName + "/" + waitLeaseRegName(waitLeaseTestPid)} {
		if got := waitLeaseTestGet(waitStateDir(b.w) + "/" + name); got != "<none>" {
			t.Errorf("%s is in the counters' directory: %q", name, got)
		}
	}

	// a signal between two looks: the exit functions run while the beat sleeps
	b = waitBeatNew(t)
	b.c.SetAlive(waitLeaseTestPid, b.w.Now().Add(-time.Minute))
	sibling = waitLeaseTestReg(b.w, waitLeaseTestPid)
	b.during = func(n int) {
		if n == 3 {
			until = b.now() + 25
			b.put(sibling, strconv.FormatInt(until, 10), 0)
			for i := len(b.exits) - 1; i >= 0; i-- {
				b.exits[i](b.w)
			}
		}
		if n >= 3 && lease() != waitLeaseTestText(until, waitLeaseTestPid) {
			t.Errorf("sleep %d: the lease is %q", n, lease())
		}
	}
	b.start("b.md")
	if b.sleeps < 4 || waitLeaseTestGet(waitLeaseTestReg(b.w, b.w.Pid)) != "<none>" {
		t.Errorf("%d sleeps, registration %q", b.sleeps, waitLeaseTestGet(waitLeaseTestReg(b.w, b.w.Pid)))
	}
}

func TestWaitBeatReadsTheLedgerUnderItsLease(t *testing.T) {
	basetest.Beside(t)
	b := waitBeatNew(t)
	b.agent("a1", 5, b.turn(1))
	reads := 0
	b.files = func(f base.FS) base.FS {
		return waitGapReadFS{f, record.SpawnLedgerPath(b.w), func() error {
			reads++
			if got := waitLeaseTestGet(record.LeasePath(b.w)); got != waitLeaseTestText(b.now()+30, b.w.Pid) {
				t.Errorf("read %d of the ledger, and the lease is %q", reads, got)
			}
			return nil
		}}
	}
	b.want("a dispatch", b.run("a.md", WaitDispatchFlag, "a1"), 0, 59, "waiting=a.md")
	if reads == 0 {
		t.Error("the ledger was not read")
	}
	reads = 0
	b.run("a.md", "a.md", WaitDispatchFlag, "a1")
	if reads != 0 {
		t.Errorf("a call its own words refuse read the ledger %d times", reads)
	}
}

// waitGapSecond is the World of a second worktree of w's project, and its root.
func waitGapSecond(t *testing.T, w base.World) base.World {
	t.Helper()
	git := func(args ...string) {
		t.Helper()
		if out := base.Git(w, "", args...); out.Err != nil || out.Exit != 0 {
			t.Fatalf("git %v: %v %s", args, out.Err, out.Stderr)
		}
	}
	git("-c", "user.name=t", "-c", "user.email=t@example.invalid", "commit", "-q", "--allow-empty", "-m", "one")
	parent, err := base.PhysicalPath(w.FS, w.Cwd, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	second := parent + "/second"
	git("worktree", "add", "-q", "--detach", second)
	in := w
	in.Cwd = second + "/a"
	if err := os.MkdirAll(in.Cwd, 0o755); err != nil {
		t.Fatal(err)
	}
	in.FS = base.OSFS(in.Cwd)
	in.Root = base.ResolveRoot(base.RootInputs{Cwd: in.Cwd, Has: func(p string) (bool, bool) {
		st, err := os.Stat(p)
		return err == nil, err == nil && st.IsDir()
	}})
	if in.Root != second {
		t.Fatalf("the root is %q, want %q", in.Root, second)
	}
	return in
}

// The two looks answer from the worktree and in the layout they are asked in, and change nothing.
func TestWaitLooksByPlaceAndLedger(t *testing.T) {
	basetest.Beside(t)
	for _, installed := range []bool{false, true} {
		for _, second := range []bool{false, true} {
			var opts []basetest.Option
			if installed {
				opts = append(opts, basetest.Installed())
			}
			b := waitBeatNew(t, opts...)
			main := b.w
			if second {
				b.w = waitGapSecond(t, main)
			}
			where := "installed " + strconv.FormatBool(installed) + ", second " + strconv.FormatBool(second) + ": "
			ledger := record.SpawnLedgerPath(b.w)
			target := b.w.Root + "/a.md"
			b.put(target, "x", 0)
			var read func() error
			ask := func(verb string, args ...string) base.Result {
				t.Helper()
				w := b.w
				w.FS = waitStatusTestFS{w.FS, t}
				if read != nil {
					w.FS = waitGapReadFS{w.FS, ledger, read}
				}
				one, two := waitStatusTestTree(t, main.Root), waitStatusTestTree(t, b.w.Root)
				r := base.Call(w, verb, args...)
				if waitStatusTestTree(t, main.Root) != one || waitStatusTestTree(t, b.w.Root) != two {
					t.Errorf("%s%s %q changed a tree", where, verb, args)
				}
				return r
			}
			status := []string{target, WaitDispatchFlag, "toolu_a"}
			refused := func(what, cause string) {
				t.Helper()
				if r := ask(WaitStatusVerb, status...); r.Exit != 2 || r.Values[WaitValueRefused] != waitStatusRefusedDispatch || len(r.Printed) != 0 {
					t.Errorf("%s%s: status %d %q %s", where, what, r.Exit, r.Values, r.Printed)
				}
				if r := ask(WaitDispatchTsVerb, "toolu_a"); r.Exit != 2 || r.Values[WaitValueRefused] != cause || len(r.Printed) != 0 {
					t.Errorf("%s%s: the time %d %q %s", where, what, r.Exit, r.Values, r.Printed)
				}
				// without a dispatch the status needs no ledger
				if r := ask(WaitStatusVerb, target, WaitSinceFlag, "0"); r.Exit != 0 || r.Values[WaitValueDelivered] != target {
					t.Errorf("%s%s: a plain status %d %q", where, what, r.Exit, r.Values)
				}
			}
			refused("a missing ledger", WaitDispatchCauseLedger)
			b.put(ledger, "", 0)
			refused("an empty ledger", WaitDispatchCauseNoRow)
			ts := time.Unix(b.now()-60, 0).UTC().Format("2006-01-02T15:04:05Z")
			b.put(ledger, waitDispatchRowText("toolu_a", "dev", ts), 0)
			read = func() error { return os.ErrPermission }
			refused("a ledger that cannot be read", WaitDispatchCauseLedger)
			read = nil
			if r := ask(WaitStatusVerb, status...); r.Exit != 0 || r.Values[WaitValueDelivered] != target {
				t.Errorf("%sstatus %d %q %s", where, r.Exit, r.Values, r.PrintedErr)
			}
			if r := ask(WaitDispatchTsVerb, "toolu_a"); r.Exit != 0 || string(r.Printed) != ts+"\n" {
				t.Errorf("%sthe time %d %q %s", where, r.Exit, r.Printed, r.PrintedErr)
			}
		}
	}
}

// The status and one look of the beat give the same class on the same files.
func TestWaitStatusAgreesWithTheBeat(t *testing.T) {
	basetest.Beside(t)
	b := waitBeatNew(t, basetest.Ppid(waitChainTestShell))
	b.c.SetAlive(waitChainTestShell, b.w.Now().Add(-time.Hour))
	b.run("z.md") // the next wait of this shell looks once and does not sleep
	refused := tWaitPlanning("s1/coe-repair-p1.md")
	paths := []string{"sealed.md", "still.md", "open.md", "broken.md", refused, "bare.md", "old.md", "none.md", "empty.md", "dir.md"}
	for name, text := range map[string]string{"sealed.md": waitDeliverTestSealed("1\n"), "still.md": waitDeliverTestBare("2\n"), "open.md": "1\n",
		"broken.md": "0" + waitDeliverTestSealed("1\n"), refused: waitDeliverTestBare("1\n"), "bare.md": waitDeliverTestBare("1\n"), "empty.md": ""} {
		b.put(name, text, 5)
	}
	b.put("old.md", waitDeliverTestSealed("1\n"), 500)
	if err := os.Mkdir(b.w.Root+"/dir.md", 0o755); err != nil {
		t.Fatal(err)
	}
	b.put(b.path("still.md", waitJoinedSettleExt), seal.Sha([]byte(waitDeliverTestBare("2\n")))+" "+strconv.FormatInt(b.now()-400, 10), 0)
	args := append(append([]string{}, paths...), WaitCompleteFlag, WaitSinceFlag, strconv.FormatInt(b.now()-60, 10))
	w, before := b.w, waitStatusTestTree(t, b.w.Root)
	w.FS = waitStatusTestFS{w.FS, t}
	status := base.Call(w, WaitStatusVerb, args...)
	if waitStatusTestTree(t, b.w.Root) != before {
		t.Error("the status changed the tree")
	}
	want := []string{"delivered=sealed.md\nstill.md", "unfinished=open.md\nbroken.md\n" + refused, "unsettled=bare.md", "waiting=old.md\nnone.md\nempty.md\ndir.md"}
	beat := b.run(args...)
	b.want("the beat", beat, 0, 0, want...)
	status.Values[WaitValueSpent] = "" // the beat's alone
	b.sleeps = 0
	b.want("the status", status, 0, 0, want...)
}

// A state directory of its own is no place to watch for work, nor is what holds it or lies in it.
func TestWaitBeatProgressInAStateDirectory(t *testing.T) {
	basetest.Beside(t)
	for _, state := range []string{"elsewhere/state", "/"} {
		b := waitBeatNew(t)
		if state == "/" {
			state = t.TempDir() + "/state"
		}
		b.c.SetEnv(waitStateName(), state)
		dir := waitStateDir(b.w)
		b.put(dir+"/sub/f", "x", 0)
		b.put(waitCounterDir(b.w)+"/sub/f", "x", 0)
		above, _, _ := waitCutLast(dir, "/")
		for _, path := range []string{dir, above, dir + "/sub", dir + "/sub/f", waitCounterDir(b.w), waitCounterDir(b.w) + "/sub"} {
			one, two := waitStatusTestTree(t, b.w.Root), waitStatusTestTree(t, above)
			b.want(path, b.run("a.md", WaitProgressPathFlag, path), 2, 0, "refused=progress")
			if waitStatusTestTree(t, b.w.Root) != one || waitStatusTestTree(t, above) != two {
				t.Errorf("%s: something was written", path)
			}
		}
		b.put("wt/f", "x", 0)
		b.want("the twin", b.run("a.md", WaitProgressPathFlag, "wt"), 0, 59, "waiting=a.md")
	}
	// counters kept at the root itself leave the places in the project free
	b := waitBeatNew(t)
	b.c.SetEnv(waitStateName(), b.w.Root)
	b.put("wt/f", "x", 0)
	b.want("counters at the root", b.run("a.md", WaitProgressPathFlag, "wt"), 0, 59, "waiting=a.md")
}

// The seal takes exactly this token for a serial repair's marker: with no sha= and no role file to ask, a line
// that opens with it is refused, and a line one byte short of it is no marker and is admitted.
func TestWaitRepairTokenIsTheSealsMarker(t *testing.T) {
	w, _ := basetest.World(t)
	file := tWaitPlanning("s1/coe-repair-p1.md")
	cut := WaitRepairToken[:len(WaitRepairToken)-1]
	for line, admitted := range map[string]bool{WaitRepairToken + "x": false, cut + "x": true, cut + "\tx": true, " " + WaitRepairToken + "x": true} {
		tWaitPut(t, w, file, "body\n"+line+"\n")
		got, err := seal.AdmitMarker(w, []string{file})
		if err != nil || len(got) != 1 || got[0].Admitted != admitted {
			t.Errorf("%q: %+v, %v; want admitted %v", line, got, err, admitted)
		}
	}
	text := "body\n" + WaitRepairToken + "x sha=" + seal.Sha([]byte("body\n")) + "\n"
	tWaitPut(t, w, file, text)
	if got, err := seal.AdmitMarker(w, []string{file}); err != nil || !got[0].Admitted {
		t.Errorf("a sealed line: %+v, %v", got, err)
	}
	tWaitPut(t, w, file, "x"+text)
	if got, err := seal.AdmitMarker(w, []string{file}); err != nil || got[0].Admitted {
		t.Errorf("a sealed line under another body: %+v, %v", got, err)
	}
}

// A wait whose shell cannot be read sleeps, and each one is counted.
func TestWaitBeatShellThatCannotBeRead(t *testing.T) {
	basetest.Beside(t)
	for _, tc := range []struct {
		name string
		opts []basetest.Option
	}{{"no parent", nil}, {"a parent with no start", []basetest.Option{basetest.Ppid(waitChainTestShell)}}} {
		b := waitBeatNew(t, tc.opts...)
		if len(tc.opts) > 0 {
			b.c.SetAlive(waitChainTestShell, time.Time{})
		}
		for n := 1; n <= 3; n++ {
			b.want(tc.name, b.run("a.md"), 0, 59, "waiting=a.md")
			if got := b.at("a.md", ""); got != strconv.Itoa(n) {
				t.Errorf("%s: after %d waits the count is %s", tc.name, n, got)
			}
		}
	}
}

// A beat that cannot be counted is refused, each time it is run, and counts nothing: let go on, it would never end.
// Its joins stay armed from the instant they have, and an extension that was given stays given.
func TestWaitBeatThatCannotBeCounted(t *testing.T) {
	basetest.Beside(t)
	const bad = "the count of a.md cannot be written ("
	no := []string{"refused=state", "delivered=", "unfinished=", "unsettled=", "spent="}
	setup := func(opts ...basetest.Option) *waitBeatTest {
		b := waitBeatNew(t, opts...)
		b.c.SetAlive(waitChainTestShell, b.w.Now().Add(-time.Hour))
		b.writes(func(path, text string) error {
			if path == b.path("a.md", "") && text != "0" && text != "3" {
				return errWaitGap
			}
			return nil
		})
		return b
	}
	refused := func(what string, b *waitBeatTest, args ...string) {
		t.Helper()
		r := b.run(args...)
		b.want(what, r, 2, 0, append(no, "waiting=b.md\na.md")...)
		if !strings.Contains(string(r.PrintedErr), "REFUSED: "+WaitVerb+": "+bad+b.path("a.md", "")+")") || !strings.Contains(string(r.PrintedErr), "No beat is counted, and the joins stay armed.") {
			t.Errorf("%s: said %s", what, r.PrintedErr)
		}
		b.not(what, r, "BEAT COMPLETE")
	}

	records := func(what string, b *waitBeatTest, want map[string]string) {
		t.Helper()
		for at, text := range want {
			path, ext, _ := strings.Cut(at, " ")
			if got := b.at(path, ext); got != text {
				t.Errorf("%s: %s holds %s, want %s", what, at, got, text)
			}
		}
	}

	// new joins, and a count that takes no write at the charge: both are armed. The shell keeps no marker of a wait that did not sleep, so the next one there is refused too
	b := setup(basetest.Ppid(waitChainTestShell))
	args := []string{"b.md", "a.md", WaitCompleteFlag}
	first := strconv.FormatInt(b.now(), 10)
	for _, what := range []string{"new joins", "again"} {
		refused(what, b, args...)
		records(what, b, map[string]string{"a.md ": "<none>", "b.md ": "0", "a.md .since": first, "b.md .since": first})
		b.c.Advance(5 * time.Second)
	}
	b.files = nil
	b.want("the count can be written", b.run(args...), 0, 59, "waiting=b.md\na.md")
	records("the count can be written", b, map[string]string{"a.md ": "1", "b.md ": "1", "a.md .since": first, "b.md .since": first})

	// joins that are armed keep their instant, their count and their extensions
	b = setup()
	since := strconv.FormatInt(b.now()-90, 10)
	for path, count := range map[string]string{"a.md": "3", "b.md": "6"} {
		for ext, text := range map[string]string{"": count, ".since": since, ".bound": "6", ".grants": "2"} {
			b.put(b.path(path, ext), text, 80)
		}
	}
	b.put(b.path("b.md", waitProgressMarkTail), "", 60)
	b.put("wt/f", "x", 0) // b.md is extended before a.md's count is refused
	refused("armed joins", b, "b.md", "a.md", WaitProgressPathFlag, "wt", WaitSinceFlag, strconv.FormatInt(b.now()-80, 10))
	records("armed joins", b, map[string]string{"a.md ": "3", "a.md .grants": "2", "a.md .since": since, "b.md ": "5", "b.md .grants": "3", "b.md .since": since})

	// a count of changes from an earlier round went when the join was armed, and does not come back as this one's
	b = setup()
	b.put(b.path("a.md", waitJoinedRevisedExt), "2", 500)
	b.want("an earlier round", b.run("a.md", WaitSinceFlag, strconv.FormatInt(b.now()-60, 10)), 2, 0, append(no, "waiting=a.md")...)
	if got := b.at("a.md", waitJoinedRevisedExt); got != "<none>" {
		t.Errorf("an earlier round's changes are back: %s", got)
	}

	// a join told to start again keeps nothing of the old one
	b = setup()
	b.put(b.path("a.md", ""), "6", 80)
	b.put(b.path("a.md", waitJoinedSinceExt), since, 80)
	b.put(waitCounterDir(b.w)+"/x", "", 80)
	b.want("started again", b.run("a.md", WaitResetFlag), 2, 0, append(no, "waiting=a.md")...)
	records("started again", b, map[string]string{"a.md ": "0", "a.md .since": strconv.FormatInt(b.now(), 10), "a.md .bound": "6"})

	// a path the same call delivered stays delivered
	b = setup()
	b.spend("d.md", 3)
	b.put("d.md", "x", 0)
	r := b.run("d.md", "a.md")
	b.want("beside a delivery", r, 2, 0, "refused=state", "delivered=d.md", "waiting=a.md", "unfinished=", "unsettled=", "spent=")
	if b.records("d.md") != "K.delivered" || b.records("a.md") != "K.bound K.since" {
		t.Errorf("d.md keeps %q, a.md %q", b.records("d.md"), b.records("a.md"))
	}
}

// The order of the arguments changes no answer.
func TestWaitBeatSameAnswerInEitherOrder(t *testing.T) {
	start := time.Now()
	run := func(paths ...string) string {
		b := waitBeatNew(t)
		b.c.SetNow(start)
		since := strconv.FormatInt(b.now(), 10)
		b.during = func(n int) {
			if n == 2 { // from here on its content stays the same
				b.put("marked.md", waitDeliverTestBare("1\n"), 0)
			}
		}
		out := ""
		for beat := 1; beat <= 3; beat++ {
			r := b.run(append(append([]string{}, paths...), WaitCompleteFlag, WaitSinceFlag, since)...)
			out += "beat " + strconv.Itoa(beat) + ": exit " + strconv.Itoa(r.Exit) + ", " + strconv.Itoa(b.sleeps) + " sleeps"
			for _, p := range []string{"marked.md", "never.md"} {
				class := "none"
				for name, value := range r.Values {
					if waitIndex("\n"+value+"\n", "\n"+p+"\n") >= 0 {
						class = name
					}
				}
				out += ", " + p + " " + class + " count " + b.at(p, "") + " revised " + b.at(p, waitJoinedRevisedExt)
			}
			out += "\n"
			if strings.Contains(string(r.Printed), "DELIVERED marked.md\n") {
				out += "delivered\n"
				paths = []string{"never.md"}
				b.during = nil
			}
		}
		return out
	}
	one, two := run("never.md", "marked.md"), run("marked.md", "never.md")
	if one != two {
		t.Errorf("never.md first:\n%smarked.md first:\n%s", one, two)
	}
	if want := "beat 1: exit 0, 59 sleeps, marked.md delivered count <none> revised <none>, never.md waiting count 1 revised <none>\ndelivered\n"; !strings.HasPrefix(one, want) {
		t.Errorf("got\n%swant it to open with\n%s", one, want)
	}
}
