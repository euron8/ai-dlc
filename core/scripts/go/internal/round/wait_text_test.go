package round

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
	"ai-dlc/internal/seal"
)

// waitTextRows is bodies that are no text, each beside a neighbour that is.
var waitTextRows = []struct {
	name, body string
	plain      bool
}{
	{"plain", "body\n", true},
	{"a letter that is not ASCII", "b\u00e9dy\u00a0\u2028\n", true},
	{"a NUL in a line", "bo\x00dy\n", false},
	{"a line that is a NUL", "body\n\x00\n", false},
	{"a NUL in a fence", "x\n```\x00`\ntext\n", false},
	{"bytes that are no UTF-8", "bo\xff\xfedy\n", false},
	{"a letter cut off", "body\xc3\n", false},
	{"a letter written too long", "body\xc0\xaf\n", false},
}

// A sealed marker closes a file that is text, and no other; without a completing wait the bytes do not matter.
func TestWaitTextThatIsNoneIsNotClosed(t *testing.T) {
	basetest.Beside(t)
	for _, tc := range waitTextRows {
		for _, token := range []string{WaitSeatToken, WaitRepairToken} {
			w, _ := waitDeliverTestWorld(t)
			flag, line := WaitCompleteFlag, token+"a b 1 sha="+seal.Sha([]byte(tc.body))+" findings=1\n"
			if token == WaitRepairToken {
				flag, line = WaitCompleteRepairFlag, token+"1 sha="+seal.Sha([]byte(tc.body))+"\n"
			}
			waitDeliverTestPut(t, w.Root+"/a.md", tc.body+line, 0)
			want := WaitValueUnfinished
			if tc.plain {
				want = WaitValueDelivered
			}
			r := waitStatusTestRun(t, w, "a.md", flag, WaitSinceFlag, waitDeliverTestSince(1))
			if strings.Contains(string(r.Printed), "it is no text: ") == tc.plain {
				t.Errorf("%s, %s: %s", tc.name, flag, r.Printed)
			}
			if r.Exit != 0 || r.Values[want] != "a.md" {
				t.Errorf("%s, %s: %d %q", tc.name, flag, r.Exit, r.Values)
			}
			if r := waitStatusTestRun(t, w, "a.md", WaitSinceFlag, waitDeliverTestSince(1)); r.Values[WaitValueDelivered] != "a.md" {
				t.Errorf("%s, no marker asked for: %q", tc.name, r.Values)
			}
		}
	}
}

func TestWaitTextThatIsNoneIsNotMarked(t *testing.T) {
	basetest.Beside(t)
	for _, tc := range waitTextRows {
		for _, args := range [][]string{{"a.md", "adv", "s1", "1", "findings=0"}, {WaitMarkRepairFlag, "a.md", "1"}} {
			w, _ := waitDeliverTestWorld(t)
			waitDeliverTestPut(t, w.Root+"/a.md", tc.body, 0)
			r := base.Call(w, WaitMarkVerb, args...)
			marked := waitLeaseTestGet(w.Root+"/a.md") != tc.body
			if marked != tc.plain || (r.Exit == 0) != tc.plain || !tc.plain && (r.Exit != 1 || r.Values[WaitValueRefused] != waitMarkCauseFile) {
				t.Errorf("%s, %q: exit %d %q, marked %v: %s", tc.name, args, r.Exit, r.Values, marked, r.PrintedErr)
			}
		}
	}
	w, _ := waitDeliverTestWorld(t)
	waitDeliverTestPut(t, w.Root+"/pl\nain/a.md", "body\n", 0)
	w.Cwd = w.Root + "/pl\nain"
	w.FS = base.OSFS(w.Cwd)
	if r := base.Call(w, WaitMarkVerb, "a.md", "adv", "s1", "1", "findings=0"); r.Exit != 2 || r.Values[WaitValueRefused] != waitMarkCauseUsage {
		t.Errorf("from a directory with a line end: exit %d: %s", r.Exit, r.PrintedErr)
	}
	for word, exit := range map[string]int{"a\u00e9": 0, "a\xff": 2, "a\x00": 2} {
		for _, args := range [][]string{{"a.md", word, "s1", "1", "findings=0"}, {"a.md", "adv", word, "1", "findings=0"}, {"a.md", "adv", "s1", word, "findings=0"}, {WaitMarkRepairFlag, "a.md", word}} {
			w, _ := waitDeliverTestWorld(t)
			waitDeliverTestPut(t, w.Root+"/a.md", "1\n", 0)
			if r := base.Call(w, WaitMarkVerb, args...); r.Exit != exit {
				t.Errorf("%q: exit %d: %s", args, r.Exit, r.PrintedErr)
			}
		}
	}
}

// A record that holds a NUL byte is one that cannot be read, and not a 0.
func TestWaitTextRecordWithANul(t *testing.T) {
	basetest.Beside(t)
	for _, ext := range []string{"", waitBeatBoundExt, waitBeatGrantsExt, waitJoinedSinceExt, "shared"} {
		for _, text := range []string{"6", "6\x00", "\x006"} {
			b := waitBeatNew(t)
			b.spend("a.md", 6)
			path := b.path("a.md", ext)
			if ext == "shared" {
				path = waitCounterDir(b.w) + "/" + waitBeatBoundExt
			}
			b.put(path, text, 0)
			r := b.run("a.md")
			if text == "6" {
				b.want("read "+ext, r, 1, 0, "spent=a.md")
				continue
			}
			b.want("a NUL in "+ext, r, 2, 0, "refused=state")
			if got := waitLeaseTestGet(path); got != text {
				t.Errorf("%q: it became %q", ext, got)
			}
			if r := b.run("a.md", WaitResetFlag); r.Exit != 0 || b.at("a.md", "") != "1" {
				t.Errorf("a NUL in %q, started again: exit %d, count %s: %s", ext, r.Exit, b.at("a.md", ""), r.PrintedErr)
			}
		}
	}
}

// waitTextSlowFS lets time pass at each look at a target.
type waitTextSlowFS struct {
	base.FS
	look func(path string)
}

func (f waitTextSlowFS) Stat(path string) (base.Info, error) {
	f.look(path)
	return f.FS.Stat(path)
}

// A wait ends however long its looks take: a first look as long as the whole beat is counted all the same.
func TestWaitBeatOfSlowLooksEnds(t *testing.T) {
	basetest.Beside(t)
	for _, slow := range []time.Duration{0, time.Second, time.Minute} {
		b := waitBeatNew(t)
		b.c.SetEnv(waitBeatQuantumEnv, "11")
		b.c.SetEnv("AI_DLC_MAX_WAIT_BEATS", "2")
		b.files = func(f base.FS) base.FS {
			return waitTextSlowFS{f, func(path string) {
				if path == "a.md" {
					b.c.Advance(slow)
				}
			}}
		}
		for n, exit := range []int{0, 0, 1, 1} {
			if r := b.run("a.md"); r.Exit != exit || (b.sleeps == 0) != (exit == 1) {
				t.Errorf("looks of %v, call %d: exit %d, %d sleeps\n%s", slow, n+1, r.Exit, b.sleeps, r.Printed)
			}
		}
	}
}

// One reading of a count or of the extensions that fails, wherever it falls, never makes them less.
func TestWaitBeatOneFailedReadOfACount(t *testing.T) {
	basetest.Beside(t)
	refused, ran := 0, 0
	for _, ext := range []string{"", waitBeatGrantsExt} {
		for nth := 1; nth <= 9; nth++ {
			b := waitBeatNew(t)
			b.spend("a.md", 5)
			b.put(b.path("a.md", waitBeatGrantsExt), "3", 0)
			b.put(b.path("a.md", waitBeatBoundExt), "6", 0)
			n := 0
			b.files = func(f base.FS) base.FS {
				return waitGapReadFS{f, b.path("a.md", ext), func() error {
					if n++; n == nth {
						return errors.New("no read now")
					}
					return nil
				}}
			}
			r := b.run("a.md")
			count, err := strconv.Atoi(b.at("a.md", ""))
			if err != nil || count < 5 || count > 6 || b.at("a.md", waitBeatGrantsExt) != "3" {
				t.Errorf("%q, reading %d: the count is %s, the extensions %s", ext, nth, b.at("a.md", ""), b.at("a.md", waitBeatGrantsExt))
			}
			switch {
			case r.Exit == 2 && count == 5 && b.sleeps == 0:
				refused++
			case r.Exit == 0 && count == 6 && b.sleeps > 0:
				ran++
			default:
				t.Errorf("%q, reading %d: exit %d, count %d, %d sleeps", ext, nth, r.Exit, count, b.sleeps)
			}
			if got := waitLeaseTestGet(record.LeasePath(b.w)); got != "<none>" {
				t.Errorf("%q, reading %d: the lease stays", ext, nth)
			}
		}
	}
	if refused == 0 || ran == 0 {
		t.Errorf("%d refused, %d ran: one of them was never tried", refused, ran)
	}
}

// A wait whose extensions are used up gets no other when their record cannot be read, whichever reading fails.
func TestWaitBeatOneFailedReadOfTheExtensions(t *testing.T) {
	basetest.Beside(t)
	failed := 0
	for _, had := range []string{"3", "6"} {
		for nth := 0; nth <= 5; nth++ {
			b := waitBeatNew(t)
			b.spend("a.md", 6)
			b.put(b.path("a.md", waitBeatGrantsExt), had, 0)
			b.put(b.path("a.md", waitProgressMarkTail), "", 600)
			b.put("wt/f", "x", 10)
			n := 0
			b.files = func(f base.FS) base.FS {
				return waitGapReadFS{f, b.path("a.md", waitBeatGrantsExt), func() error {
					if n++; n == nth {
						return errors.New("no read now")
					}
					return nil
				}}
			}
			r := b.run("a.md", WaitProgressPathFlag, "wt")
			got := b.at("a.md", waitBeatGrantsExt)
			switch {
			case n < nth || nth == 0:
				if want := map[string]int{"3": 0, "6": 1}[had]; r.Exit != want {
					t.Errorf("%s extensions, every reading good: exit %d: %s", had, r.Exit, r.Printed)
				}
			case r.Exit == 0 && (had != "3" || got != "4"), r.Exit != 0 && (got != had || b.sleeps != 0):
				t.Errorf("%s extensions, reading %d fails: exit %d, %d sleeps, now %s: %s", had, nth, r.Exit, b.sleeps, got, r.Printed)
			case r.Exit == 2:
				failed++
			}
		}
	}
	if failed < 2 {
		t.Errorf("only %d failed readings refused the wait", failed)
	}
}

// A refused call leaves alone the join of a path that another wait has delivered, or gone on with, meanwhile.
func TestWaitBeatRefusedLeavesAnothersJoin(t *testing.T) {
	basetest.Beside(t)
	for _, at := range []string{"before the beat", "at its charge"} {
		for _, other := range []string{"none", "delivered", "goes on"} {
			b := waitBeatNew(t)
			for ext, text := range map[string]string{"": "2", waitJoinedSinceExt: strconv.FormatInt(b.now()-300, 10), waitBeatBoundExt: "6"} {
				b.put(b.path("a.md", ext), text, 300)
			}
			before := b.records("a.md")
			done := false
			b.writes(func(path, text string) error {
				if path != b.path("b.md", "") || at == "at its charge" && text != "1" || done {
					return nil
				}
				done = true
				files, err := filepath.Glob(b.path("a.md", "") + "*")
				if err != nil || len(files) == 0 {
					t.Fatalf("no record of a.md: %v", err)
				}
				switch other {
				case "delivered":
					for _, f := range files {
						if err := os.Remove(f); err != nil {
							t.Fatal(err)
						}
					}
				case "goes on":
					waitLeaseTestPut(t, b.path("a.md", ""), "5")
				}
				return errWaitGap
			})
			if r := b.run("a.md", "b.md"); r.Exit != 2 || b.sleeps != 0 || r.Values[WaitValueRefused] != waitBeatRefusedState {
				t.Errorf("%s, %s: exit %d, %d sleeps, %q", at, other, r.Exit, b.sleeps, r.Values)
			}
			got, count := b.records("a.md"), b.at("a.md", "")
			switch {
			case !done:
				t.Errorf("%s: the write never failed", at)
			case other == "none" && got != before, other == "delivered" && got != "", other == "goes on" && count != "5":
				t.Errorf("%s, %s: the records are %q, count %s; before %q", at, other, got, count, before)
			}
		}
	}
}

// Transcripts that cannot be read are named, and are not the same as none.
func TestWaitTranscriptsThatCannotBeRead(t *testing.T) {
	basetest.Beside(t)
	for _, tc := range []struct {
		name string
		at   func(b *waitBeatTest) string
	}{
		{"all", func(b *waitBeatTest) string { return record.TranscriptProjectsDir(b.w) }},
		{"the project's", func(b *waitBeatTest) string { return filepath.Dir(b.lead) }},
		{"the session's", func(b *waitBeatTest) string { return b.lead }},
	} {
		b := waitBeatNew(t)
		b.agent("a1", 30, b.turn(20))
		if err := os.WriteFile(record.TranscriptProjectsDir(b.w)+"/a-file", nil, 0o644); err != nil {
			t.Fatal(err)
		}
		if u, ok := waitTranscriptUnread(b.w); ok {
			t.Fatalf("readable, and %v is named", u)
		}
		at := tc.at(b)
		st, err := os.Stat(at)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(at, 0); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(at, st.Mode().Perm()) })
		r := b.run("a.md")
		b.want(tc.name, r, 0, 59, "waiting=a.md")
		if n := strings.Count(string(r.Printed), "NOTE: "+at); n != 1 {
			t.Errorf("%s: named %d times: %s", tc.name, n, r.Printed)
		}
		b.want(tc.name+", for a dispatch", b.run("a.md", WaitDispatchFlag, "a1"), 2, 0, "refused=dispatch")
		if r := b.run("a.md", WaitDispatchFlag, "toolu_a1"); r.Exit != 2 || b.sleeps != 0 || !strings.Contains(string(r.PrintedErr), at) {
			t.Errorf("%s, for a tool-use id: exit %d, %d sleeps: %s", tc.name, r.Exit, b.sleeps, r.PrintedErr)
		}
	}
}

// A path with a line end in it cannot stand on a line, and is not marked.
func TestWaitMarkPathWithALineEnd(t *testing.T) {
	basetest.Beside(t)
	for dir, exit := range map[string]int{"plain": 0, "plain\n": 2, "pl\nain": 2, "1-code-review-0123456789a\n": 2} {
		for _, args := range [][]string{{WaitMarkRepairFlag, dir + "/a.md", "1"}, {dir + "/a.md", "adv", "s1", "1", "findings=0"}} {
			w, _ := waitDeliverTestWorld(t)
			waitDeliverTestPut(t, w.Root+"/"+dir+"/a.md", "body\n", 0)
			if r := base.Call(w, WaitMarkVerb, args...); r.Exit != exit || exit == 2 && r.Values[WaitValueRefused] != waitMarkCauseUsage {
				t.Errorf("%q: exit %d: %s", args, r.Exit, r.PrintedErr)
			}
		}
	}
}

// Another wait's beat on a path of a refused call is kept, whenever it falls: its count, and the join it armed.
func TestWaitBeatRefusedKeepsAnothersBeat(t *testing.T) {
	basetest.Beside(t)
	for _, kind := range []string{"armed, charged", "new, charged", "armed, joined", "new, joined"} {
		armed, more := strings.Contains(kind, "armed"), strings.Count(kind, "charged") // a wait that has only joined writes the same bytes
		for _, at := range []string{"before it prepares", "before its charge", "after its charge"} {
			b := waitBeatNew(t)
			if armed {
				for ext, text := range map[string]string{"": "2", waitJoinedSinceExt: strconv.FormatInt(b.now()-300, 10), waitBeatBoundExt: "6"} {
					b.put(b.path("a.md", ext), text, 300)
				}
			}
			since := strconv.FormatInt(b.now()-300, 10)
			if !armed {
				since = strconv.FormatInt(b.now(), 10)
			}
			want, done := "", false
			beat := func() { // what a beat of the other wait leaves
				done = true
				n, _ := strconv.Atoi(b.at("a.md", ""))
				if want = strconv.Itoa(n + more); at == "after its charge" {
					want = strconv.Itoa(n + more - 1) // this call's own beat is in it
				}
				waitTextTestOther(t, b.path("a.md", ""), strconv.Itoa(n+more))
				waitTextTestOther(t, b.path("a.md", waitJoinedSinceExt), since)
				waitTextTestOther(t, b.path("a.md", waitBeatBoundExt), "6")
			}
			b.writes(func(path, text string) error {
				switch {
				case path == b.path("a.md", waitBeatBoundExt) && at == "before it prepares" && !done:
					beat()
				case path == b.path("b.md", waitJoinedSinceExt) && at == "before its charge" && !done:
					beat()
				case path == b.path("b.md", "") && text == "1":
					if at == "after its charge" {
						beat()
					}
					return errWaitGap
				}
				return nil
			})
			r := b.run("a.md", "b.md")
			if r.Exit != 2 || b.sleeps != 0 || !done {
				t.Errorf("%s, %s: exit %d, %d sleeps, the other ran: %v", kind, at, r.Exit, b.sleeps, done)
			}
			if at != "before it prepares" && !strings.Contains(string(r.PrintedErr), "No beat is counted, and the joins stay armed.") {
				t.Errorf("%s, %s: the join it left is not named: %s", kind, at, r.PrintedErr)
			}
			got, _ := strconv.Atoi(b.at("a.md", ""))
			if least, _ := strconv.Atoi(want); got < least || got > least+1 || b.at("a.md", waitJoinedSinceExt) != since || b.at("a.md", waitBeatBoundExt) != "6" {
				t.Errorf("%s, %s: count %d, want %s; since %s, want %s; bound %s", kind, at, got, want, b.at("a.md", waitJoinedSinceExt), since, b.at("a.md", waitBeatBoundExt))
			}
		}
	}
}

// A wait is started again over any record that cannot be read.
func TestWaitBeatResetOverAnUnreadableRecord(t *testing.T) {
	basetest.Beside(t)
	for _, ext := range []string{"", waitBeatBoundExt, waitBeatGrantsExt, waitJoinedSinceExt, waitJoinedSettleExt, waitJoinedDeliveredExt, waitJoinedRevisedExt} {
		b := waitBeatNew(t)
		b.spend("a.md", 6)
		b.put(b.path("a.md", ext), "6", 0)
		if err := os.Chmod(b.path("a.md", ext), 0); err != nil {
			t.Fatal(err)
		}
		b.want("carried on, "+ext, b.run("a.md"), 2, 0, "refused=state")
		if r := b.run("a.md", WaitResetFlag); r.Exit != 0 || b.sleeps == 0 || b.at("a.md", "") != "1" {
			t.Errorf("started again over %q: exit %d, count %s: %s", ext, r.Exit, b.at("a.md", ""), r.PrintedErr)
		}
	}
	// refused at a later path, it says which count it could not put back
	b := waitBeatNew(t)
	b.spend("a.md", 6)
	if err := os.Chmod(b.path("a.md", ""), 0); err != nil {
		t.Fatal(err)
	}
	b.writes(func(path, text string) error {
		if path == b.path("b.md", "") {
			return errWaitGap
		}
		return nil
	})
	if r := b.run("a.md", "b.md", WaitResetFlag); r.Exit != 2 || !strings.Contains(string(r.PrintedErr), "What "+b.path("a.md", "")+" held could not be read, and it is started again.") {
		t.Errorf("refused at the second path: exit %d: %s", r.Exit, r.PrintedErr)
	}
}

// waitTextTestOther is another wait's write: at a time no write of this call has.
func waitTextTestOther(t *testing.T, path, text string) {
	t.Helper()
	waitLeaseTestPut(t, path, text)
	at := time.Now().Add(time.Second)
	if err := os.Chtimes(path, at, at); err != nil {
		t.Fatal(err)
	}
}

// A count that cannot be read refuses the beat wherever that shows, and what it leaves is what it says it leaves.
func TestWaitBeatRefusedAtACount(t *testing.T) {
	// beside is a call whose reads of one path's count fail once then says so, and that asks no before each write.
	beside := func(b *waitBeatTest, path string, fails *bool, no func(path, text string) error) {
		b.files = func(f base.FS) base.FS {
			return waitGapFS{waitGapReadFS{f, b.path(path, ""), func() error {
				if *fails {
					return errWaitGap
				}
				return nil
			}}, no}
		}
	}

	var b *waitBeatTest
	var fails bool
	keeps := func(what, path, count, since string) {
		t.Helper()
		if c, s, m := b.at(path, ""), b.at(path, waitJoinedSinceExt), b.at(path, waitBeatBoundExt); c != count || s != since || m != "6" {
			t.Errorf("%s: %s keeps count %s, instant %s, bound %s; want %s, %s, 6", what, path, c, s, m, count, since)
		}
	}

	// the second path's count cannot be read: nothing of the first is written
	b, fails = waitBeatNew(t), true
	b.put(b.path("b.md", ""), "1", 0)
	beside(b, "b.md", &fails, func(path, _ string) error {
		if waitHasPrefix(path, b.path("a.md", "")) {
			t.Errorf("written before the refusal: %s", path)
		}
		return nil
	})
	b.put(b.path("a.md", waitJoinedSinceExt), "77", 300) // armed by an earlier call: the refusal does not say that none is
	r := b.run("a.md", "b.md")
	b.want("before a write", r, 2, 0, "refused=state")
	if said := string(r.PrintedErr); !strings.Contains(said, "No beat ran, and this call armed no join.") || b.at("a.md", waitJoinedSinceExt) != "77" {
		t.Errorf("before a write: instant %s: %s", b.at("a.md", waitJoinedSinceExt), said)
	}

	// new joins, and one count that was bad before the call: nothing is armed, for either path
	for _, kind := range []string{"unreadable", "a directory"} {
		b = waitBeatNew(t)
		if kind == "a directory" {
			b.put(b.path("b.md", "")+"/x", "", 0)
		} else {
			b.put(b.path("b.md", ""), "0", 0)
			if err := os.Chmod(b.path("b.md", ""), 0); err != nil {
				t.Fatal(err)
			}
		}
		for _, call := range []string{"first", "second"} {
			b.want(kind+", "+call, b.run("a.md", "b.md"), 2, 0, "refused=state")
			if a, bad := b.records("a.md"), b.records("b.md"); a != "" || bad != "K" {
				t.Errorf("%s, %s call: a.md keeps %q, b.md %q", kind, call, a, bad)
			}
		}
	}

	// a charge that cannot be read again is not called taken back
	b, fails = waitBeatNew(t), false
	beside(b, "a.md", &fails, func(path, text string) error {
		if path == b.path("b.md", "") && text == "1" {
			fails = true
			return errWaitGap
		}
		return nil
	})
	r = b.run("a.md", "b.md")
	if said := string(r.PrintedErr); r.Exit != 2 || !strings.Contains(said, "the count of a.md is wrong and could not be put back to 0") || strings.Contains(said, "No beat is counted") {
		t.Errorf("a charge that cannot be read again: exit %d: %s", r.Exit, said)
	}
	now := strconv.FormatInt(b.now(), 10)
	keeps("a charge that cannot be read again", "a.md", "1", now)
	keeps("a charge that cannot be read again", "b.md", "<none>", now)

	// refused in the shell call of another wait, it leaves that one's marker
	for _, second := range []bool{false, true} {
		b, fails = waitBeatNew(t, basetest.Ppid(waitChainTestShell)), false
		b.c.SetAlive(waitChainTestShell, b.w.Now().Add(-time.Hour))
		b.put(b.path("a.md", ""), "0", 0)
		if second {
			waitChainCheck(b.w, 600)
		}
		beside(b, "a.md", &fails, func(path, _ string) error {
			fails = fails || path == b.path("a.md", waitJoinedSinceExt)
			return nil
		})
		b.want("refused in a shell call", b.run("a.md"), 2, 0, "refused=state", "waiting=a.md", "delivered=", "unfinished=", "unsettled=", "spent=")
		keeps("refused in a shell call", "a.md", "0", strconv.FormatInt(b.now(), 10))
		if there := waitLeaseTestGet(waitCounterDir(b.w)+"/"+waitChainName(waitChainTestShell)) != "<none>"; there != second {
			t.Errorf("another wait ran there: %v; the marker is there: %v", second, there)
		}
	}
}

// A beat another wait counts while this one starts is kept, whatever becomes of this one.
func TestWaitBeatStartKeepsAnothersCount(t *testing.T) {
	basetest.Beside(t)
	for _, had := range []string{"", "2"} {
		for _, chained := range []bool{false, true} {
			b := waitBeatNew(t, basetest.Ppid(waitChainTestShell))
			b.c.SetAlive(waitChainTestShell, b.w.Now().Add(-time.Hour))
			if had != "" {
				for ext, text := range map[string]string{"": had, waitJoinedSinceExt: strconv.FormatInt(b.now()-300, 10), waitBeatBoundExt: "6"} {
					b.put(b.path("a.md", ext), text, 300)
				}
			}
			if chained {
				waitChainCheck(b.w, 600)
			}
			n, _ := strconv.Atoi(had)
			b.writes(func(path, text string) error {
				if path == b.path("a.md", waitBeatBoundExt) {
					waitTextTestOther(t, b.path("a.md", ""), strconv.Itoa(n+1))
				}
				if path == b.path("a.md", "") && text == b.at("a.md", "") {
					t.Errorf("the count %s is written back", text)
				}
				return nil
			})
			sleeps, want := 59, n+2
			if chained {
				sleeps, want = 0, n+1
			}
			b.want("beside another's beat", b.run("a.md"), 0, sleeps, "waiting=a.md")
			if got := b.at("a.md", ""); got != strconv.Itoa(want) {
				t.Errorf("count %q before, chained %v: %s, want %d", had, chained, got, want)
			}
		}
	}
}

// Under another repository's GIT_DIR the session's transcript is not looked for, and the wait says so.
func TestWaitTranscriptUnderAnothersGitDir(t *testing.T) {
	basetest.Beside(t)
	for _, own := range []bool{true, false} {
		b := waitBeatNew(t)
		b.agent("a1", 30, b.turn(20))
		dir := b.w.Root + "/.git"
		if !own {
			dir = basetest.Twin(t, b.w)
		}
		b.w = basetest.Inherit(b.w, "GIT_DIR", dir)
		beat := b.run("a.md")
		if n := strings.Count(string(beat.Printed), "NOTE: this session's transcript cannot be read"); (n == 1) == own || n > 1 {
			t.Errorf("own %v: said %d times: %s", own, n, beat.Printed)
		}
		if r := b.run("a.md", WaitDispatchFlag, "toolu_a1"); strings.Contains(string(r.PrintedErr), "GIT_DIR") == own {
			t.Errorf("own %v, for a tool-use id: exit %d: %s", own, r.Exit, r.PrintedErr)
		}
	}
}
