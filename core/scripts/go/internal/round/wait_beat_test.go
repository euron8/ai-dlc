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
	"ai-dlc/internal/steer"
)

// waitBeatTest is a project with a session of its own, and a clock that starts at the real time and moves with
// every sleep.
type waitBeatTest struct {
	t      *testing.T
	w      base.World
	c      *basetest.Control
	lead   string
	sleeps int                     // of the last call
	during func(n int)             // called before the clock moves in the n-th sleep of a call
	exits  []func(w base.World)    // of the last call
	files  func(f base.FS) base.FS // what the call's World reads through; nil for the World's own
}

func waitBeatNew(t *testing.T, opts ...basetest.Option) *waitBeatTest {
	t.Helper()
	w, c := basetest.World(t, opts...)
	return waitBeatIn(t, w, c)
}

// waitBeatIn is the session in a project that is there.
func waitBeatIn(t *testing.T, w base.World, c *basetest.Control) *waitBeatTest {
	t.Helper()
	b := &waitBeatTest{t: t, w: w, c: c}
	b.c.SetNow(time.Now())
	home := t.TempDir()
	b.c.SetEnv("HOME", home)
	b.c.SetEnv(waitDispatchSessionEnv, waitDispatchTestSession)
	b.lead = filepath.Join(home, ".claude", "projects", record.TranscriptSlug(b.w.Root), waitDispatchTestSession+".jsonl")
	return b
}

func (b *waitBeatTest) now() int64 { return b.w.Now().Unix() }

// put writes a file under the root, or an absolute one, last written ago seconds before now.
func (b *waitBeatTest) put(path, text string, ago int64) {
	b.t.Helper()
	if path[0] != '/' {
		path = b.w.Root + "/" + path
	}
	waitLeaseTestPut(b.t, path, text)
	at := time.Unix(b.now()-ago, 0)
	if err := os.Chtimes(path, at, at); err != nil {
		b.t.Fatal(err)
	}
}

// run is one beat and the end of its process.
func (b *waitBeatTest) run(args ...string) base.Result {
	b.t.Helper()
	r := b.start(args...)
	for i := len(b.exits) - 1; i >= 0; i-- {
		b.exits[i](b.w)
	}
	return r
}

func (b *waitBeatTest) start(args ...string) base.Result {
	b.t.Helper()
	b.sleeps, b.exits = 0, nil
	w := b.w
	w.AtExit = func(f func(w base.World)) { b.exits = append(b.exits, f) }
	if b.files != nil {
		w.FS = b.files(w.FS)
	}
	w.Sleep = func(d time.Duration) {
		b.sleeps++
		if b.sleeps > 2000 {
			b.t.Fatal("it sleeps for ever")
		}
		if b.during != nil {
			b.during(b.sleeps)
		}
		b.c.Advance(d)
	}
	return base.Call(w, WaitVerb, args...)
}

// at is a record of a target's join: its text, or "<none>".
func (b *waitBeatTest) at(target, ext string) string {
	b.t.Helper()
	return waitLeaseTestGet(b.path(target, ext))
}

func (b *waitBeatTest) path(target, ext string) string {
	return waitCounterDir(b.w) + "/" + waitKey("", target) + ext
}

// records is the names in the counter directory of the target's join.
func (b *waitBeatTest) records(target string) string {
	b.t.Helper()
	names, err := os.ReadDir(waitCounterDir(b.w))
	if err != nil {
		b.t.Fatal(err)
	}
	var out []string
	for _, n := range names {
		if strings.Contains(n.Name(), waitKey("", target)) {
			out = append(out, strings.Replace(n.Name(), waitKey("", target), "K", 1))
		}
	}
	return strings.Join(out, " ")
}

// want checks the exit, the sleeps and the values, given as name=value.
func (b *waitBeatTest) want(what string, r base.Result, exit, sleeps int, values ...string) {
	b.t.Helper()
	want := map[string]string{}
	if exit != 2 {
		for _, v := range []string{WaitValueDelivered, WaitValueWaiting, WaitValueUnfinished, WaitValueUnsettled, WaitValueSpent} {
			want[v] = ""
		}
	}
	for _, v := range values {
		name, value, _ := strings.Cut(v, "=")
		want[name] = value
	}
	same := len(want) == len(r.Values)
	for k, v := range want {
		same = same && r.Values[k] == v
	}
	if r.Exit != exit || b.sleeps != sleeps || !same {
		b.t.Errorf("%s: exit %d, %d sleeps, %q; want %d, %d, %q\n%s%s", what, r.Exit, b.sleeps, r.Values, exit, sleeps, want, r.Printed, r.PrintedErr)
	}
}

func (b *waitBeatTest) says(what string, r base.Result, lines ...string) {
	b.t.Helper()
	for _, l := range lines {
		if !strings.Contains("\n"+string(r.Printed), "\n"+l) {
			b.t.Errorf("%s: no line %q in\n%s", what, l, r.Printed)
		}
	}
}

func (b *waitBeatTest) not(what string, r base.Result, texts ...string) {
	b.t.Helper()
	for _, s := range texts {
		if strings.Contains(string(r.Printed), s) {
			b.t.Errorf("%s: %q is in\n%s", what, s, r.Printed)
		}
	}
}

// agent puts a dispatch of ago seconds before now on record: its ledger row, its meta file and its transcript.
func (b *waitBeatTest) agent(id string, ago int64, transcript string) {
	b.t.Helper()
	use := "toolu_" + id
	at := time.Unix(b.now()-ago, 0).UTC().Format("2006-01-02T15:04:05Z")
	path := record.SpawnLedgerPath(b.w)
	have, _ := os.ReadFile(path)
	b.put(path, string(have)+string(record.SpawnEncode(record.SpawnRow{TS: at, Role: "remediator", ToolUseID: use, Mark: "rendered", MarkFile: "d/x.md"})), 0)
	b.put(record.TranscriptSubagentMetaPath(b.lead, id), `{"description":"the work of `+id+`","toolUseId":"`+use+`"}`, ago)
	if have, err := os.ReadFile(b.lead); err != nil || len(have) == 0 {
		b.put(b.lead, "{}\n", ago)
	}
	b.turns(id, transcript)
}

func (b *waitBeatTest) turns(id, text string) {
	b.t.Helper()
	b.put(record.TranscriptSubagentPath(b.lead, id), text, 0)
}

func (b *waitBeatTest) turn(ago int64) string { return waitLiveTestLine(waitLiveTestAsst, b.now()-ago) }

// spend sets a join's count, as the beats before this one left it.
func (b *waitBeatTest) spend(target string, count int) {
	b.t.Helper()
	waitLeaseTestPut(b.t, b.path(target, ""), strconv.Itoa(count))
	waitLeaseTestPut(b.t, b.path(target, waitJoinedSinceExt), strconv.FormatInt(b.now()-30, 10))
}

// One path was written before the join armed, one is written during the beat, one never.
func TestWaitBeatWave(t *testing.T) {
	basetest.Beside(t)
	b := waitBeatNew(t)
	b.put("early.md", "x", 50)
	since := strconv.FormatInt(b.now()-60, 10)
	b.during = func(n int) {
		if n == 3 {
			b.put("mid.md", "x", 0)
		}
	}
	wave := []string{"early.md", "mid.md", "never.md", WaitSinceFlag, since}
	r := b.run(wave...)
	b.want("first beat", r, 0, 59, "delivered=early.md\nmid.md", "waiting=never.md")
	b.says("first beat", r, "DELIVERED early.md\n", "DELIVERED mid.md\n", "WAITING   never.md -- beat 1/6, ", "LIVENESS  unavailable", "BEAT COMPLETE -- 2 delivered, 1 still out.")
	if got := b.records("mid.md"); got != "K.delivered" {
		t.Errorf("mid.md keeps %q", got)
	}
	if !strings.Contains(string(r.PrintedErr), WaitSinceFlag+" without "+WaitDispatchFlag) {
		t.Errorf("no warning: %s", r.PrintedErr)
	}
	for _, s := range []string{"nothing checks the instant against the dispatch", "For a new dispatch, pass " + WaitDispatchFlag + " ", "For a seat sent back by message, " + WaitSinceFlag + " stands: its id is the first dispatch's."} {
		if !strings.Contains(string(r.PrintedErr), s) {
			t.Errorf("the warning does not say %q: %s", s, r.PrintedErr)
		}
	}
	b.during = nil
	for n := 2; n <= 6; n++ {
		r = b.run("never.md", WaitSinceFlag, since)
		b.want("beat "+strconv.Itoa(n), r, 0, 59, "waiting=never.md")
		if strings.Contains(string(r.PrintedErr), "nothing checks the instant") {
			t.Errorf("beat %d warns again: %s", n, r.PrintedErr)
		}
		b.says("beat", r, "WAITING   never.md -- beat "+strconv.Itoa(n)+"/6, ")
	}
	r = b.run("never.md")
	b.want("the seventh", r, 1, 0, "spent=never.md")
	b.says("the seventh", r, "NON-DELIVERY never.md -- absent after 6 beats.", "  A deliverable that was not written is Rule 20 non-delivery.")
	b.not("the seventh", r, "BEAT COMPLETE")
	// started again, the count is gone
	r = b.run("never.md", WaitResetFlag)
	b.want("again", r, 0, 59, "waiting=never.md")
	b.says("again", r, "WAITING   never.md -- beat 1/6, ")
}

func TestWaitBeatAllDelivered(t *testing.T) {
	b := waitBeatNew(t)
	b.put("a.md", "x", 0)
	r := b.run("a.md", WaitSinceFlag, strconv.FormatInt(b.now()-1, 10))
	b.want("at once", r, 0, 0, "delivered=a.md")
	b.says("at once", r, "DELIVERED a.md\n", "BEAT COMPLETE -- all 1 delivered.")
	b.during = func(int) { b.put("b.md", "x", 0) }
	r = b.run("b.md", "./b.md")
	b.want("two spellings are two joins", r, 0, 1, "delivered=b.md\n./b.md")
}

func TestWaitBeatOldAndEmptyFiles(t *testing.T) {
	basetest.Beside(t)
	b := waitBeatNew(t)
	written := b.now() - 120
	b.put("old.md", "x", 120)
	b.put("empty.md", "", 0)
	r := b.run("old.md", "empty.md")
	b.want("old and empty", r, 0, 59, "waiting=old.md\nempty.md")
	b.says("old and empty", r, "NOTE      old.md already had content when this join armed (2m old).",
		"    "+WaitCommand(WaitVerb, WaitDispatchFlag)+" ",
		"    "+WaitCommand(WaitVerb, WaitSinceFlag, "<seconds or 2006-01-02T15:04:05Z>", "<path>", "...")+
			"\n  For a seat sent back by message, never pass its first dispatch's id: give --since the time read just before the\n"+
			"  message. Where this join was given that --since, the file is the one it was sent back with: go on waiting.\n")
	b.not("old and empty", r, "NOTE      empty.md")
	b.not("the second beat", b.run("old.md"), "NOTE      old.md")
	// what the note says to do: the instant of a message sent before the file was written takes it, a later one does not
	r = b.run("old.md", WaitResetFlag, WaitSinceFlag, strconv.FormatInt(written+1, 10))
	b.want("an instant after the file", r, 0, 59, "waiting=old.md")
	b.says("an instant after the file", r, "NOTE      old.md already had content")
	b.want("an instant before the file", b.run("old.md", WaitSinceFlag, strconv.FormatInt(written, 10)), 0, 0, "delivered=old.md")
}

// Nothing is armed, and nothing sleeps, when the call is refused.
func TestWaitBeatRefused(t *testing.T) {
	basetest.Beside(t)
	b := waitBeatNew(t)
	state := record.OutputDir(b.w)
	if err := os.MkdirAll(b.w.Root+"/wt", 0o755); err != nil {
		t.Fatal(err)
	}
	for _, r := range []struct {
		word string
		args []string
	}{
		{"usage", nil},
		{"usage", []string{""}},
		{"usage", []string{"a.md", " \t"}},
		{"usage", []string{"a.md", "--quiet"}},
		{"usage", []string{"a.md", "b.md", "a.md"}},
		{"usage", []string{"a.md", WaitCompleteFlag, WaitCompleteRepairFlag}},
		{"dispatch", []string{"a.md", WaitDispatchFlag, "toolu_none"}},
		{"progress", []string{"a.md", WaitProgressPathFlag, "none"}},
		{"progress", []string{"a.md", WaitProgressPathFlag, state}},
		{"progress", []string{"a.md", WaitProgressPathFlag, b.w.Root}},
	} {
		got := b.run(r.args...)
		b.want(strings.Join(r.args, " "), got, 2, 0, "refused="+r.word)
		if len(got.Printed) != 0 || len(got.PrintedErr) == 0 {
			t.Errorf("%q: %s / %s", r.args, got.Printed, got.PrintedErr)
		}
		if n, _ := os.ReadDir(waitCounterDir(b.w)); len(n) != 0 {
			t.Errorf("%q: left %v", r.args, n)
		}
		if waitLeaseTestGet(record.LeasePath(b.w)) != "<none>" {
			t.Errorf("%q: left the lease", r.args)
		}
	}
	b.want("the twin", b.run("a.md", WaitProgressPathFlag, "wt"), 0, 59, "waiting=a.md")
}

// A setting no beat can run under is refused, and the refusal names it.
func TestWaitBeatRefusedSetting(t *testing.T) {
	basetest.Beside(t)
	for _, r := range []struct {
		name, value string
		sleeps      int // 0: refused
	}{
		{steer.MaxBeatsEnv, "0", 0},
		{steer.MaxBeatsEnv, "00", 0},
		{steer.MaxBeatsEnv, "1", 59},
		{waitBeatQuantumEnv, "10", 0},
		{waitBeatQuantumEnv, "11", 1},
		{waitBeatPollEnv, "0", 0},
		{waitBeatPollEnv, "600", 0},
		{waitBeatPollEnv, "599", 1},
		{waitBeatMarginEnv, "x", 0},
		{waitBeatMarginEnv, "0", 59},
	} {
		b := waitBeatNew(t)
		b.c.SetEnv(r.name, r.value)
		got := b.run("a.md")
		what := r.name + "=" + r.value
		if r.sleeps > 0 {
			b.want(what, got, 0, r.sleeps, "waiting=a.md")
			continue
		}
		b.want(what, got, 2, 0, "refused=usage")
		if !strings.Contains(string(got.PrintedErr), r.name) {
			t.Errorf("%s: %s", what, got.PrintedErr)
		}
		if _, err := os.Stat(waitCounterDir(b.w)); err == nil || waitLeaseTestGet(record.LeasePath(b.w)) != "<none>" {
			t.Errorf("%s: something was armed", what)
		}
	}
}

// A directory that takes no writes would let the wait run for ever: it is refused.
func TestWaitBeatNoCounts(t *testing.T) {
	basetest.Beside(t)
	b := waitBeatNew(t)
	b.files = func(f base.FS) base.FS { return waitBeatTestFS{f, waitBeatBoundExt} }
	b.want("no bound", b.run("a.md"), 2, 0, "refused="+waitBeatRefusedState)
	if _, err := os.Stat(waitCounterDir(b.w)); !os.IsNotExist(err) {
		t.Errorf("the counter directory is there: %v", err)
	}
	// the bound can be written and the count cannot
	b = waitBeatNew(t)
	b.files = func(f base.FS) base.FS { return waitBeatTestFS{f, "/" + waitKey("", "a.md")} }
	b.want("no count", b.run("a.md"), 2, 0, "refused="+waitBeatRefusedState, "waiting=a.md", "delivered=", "unfinished=", "unsettled=", "spent=")
	if got := b.at("a.md", ""); got != "<none>" {
		t.Errorf("counted: %s", got)
	}
	// it fails only once the beat is counted
	b = waitBeatNew(t)
	b.files = func(f base.FS) base.FS { return waitBeatTestCountFS{f, b.path("a.md", "")} }
	b.want("no charge", b.run("a.md"), 2, 0, "refused="+waitBeatRefusedState, "waiting=a.md", "delivered=", "unfinished=", "unsettled=", "spent=")
	// a path counted before the one that fails is not charged either: nothing slept
	b.want("no charge beside it", b.run("b.md", "a.md"), 2, 0, "refused="+waitBeatRefusedState, "waiting=b.md\na.md", "delivered=", "unfinished=", "unsettled=", "spent=")
	if got := b.at("b.md", ""); got != "0" {
		t.Errorf("b.md was charged: %s", got)
	}
	b.files = nil
	b.want("every count is written", b.run("b.md", "a.md"), 0, 59, "waiting=b.md\na.md")
	if b.at("b.md", "") != "1" || b.at("a.md", "") != "1" {
		t.Errorf("counts %s and %s", b.at("b.md", ""), b.at("a.md", ""))
	}
}

// waitBeatTestCountFS takes no count but 0.
type waitBeatTestCountFS struct {
	base.FS
	path string
}

func (f waitBeatTestCountFS) WriteFile(path string, data []byte, mode uint32) error {
	if path == f.path && string(data) != "0" {
		return errors.New("no write here")
	}
	return f.FS.WriteFile(path, data, mode)
}

// waitBeatTestFS refuses to write a file whose name closes with no, or holds it when it opens with a star.
type waitBeatTestFS struct {
	base.FS
	no string
}

func (f waitBeatTestFS) WriteFile(path string, data []byte, mode uint32) error {
	if waitHasSuffix(path, f.no) || f.no[0] == '*' && strings.Contains(path, f.no[1:]) {
		return errors.New("no write here")
	}
	return f.FS.WriteFile(path, data, mode)
}

// A beat goes on from the records an earlier beat left, and writes them byte for byte as it found their form.
func TestWaitBeatRecordsOnDisk(t *testing.T) {
	basetest.Beside(t)
	b := waitBeatNew(t)
	since := b.now() - 90
	put := func(ext, text string) { waitLeaseTestPut(t, b.path("a.md", ext), text) }
	put("", "4")
	put(".since", strconv.FormatInt(since, 10))
	put(".grants", "2")
	put(".bound", "6")
	b.want("carried on", b.run("a.md"), 0, 59, "waiting=a.md")
	for ext, want := range map[string]string{"": "5", ".since": strconv.FormatInt(since, 10), ".grants": "2", ".bound": "6"} {
		if got := b.at("a.md", ext); got != want {
			t.Errorf("%q holds %q, want %q", ext, got, want)
		}
	}
	// another bound: the count and the extensions are dropped, the instant is kept, no other join is touched
	other := b.path("b.md", "")
	waitLeaseTestPut(t, other, "3")
	b.c.SetEnv(steer.MaxBeatsEnv, "4")
	r := b.run("a.md")
	b.want("another bound", r, 0, 59, "waiting=a.md")
	b.says("another bound", r, "WAITING   a.md -- beat 1/4, ")
	if b.at("a.md", ".since") != strconv.FormatInt(since, 10) || b.at("a.md", ".grants") != "<none>" || b.at("a.md", ".bound") != "4" || waitLeaseTestGet(other) != "3" {
		t.Errorf("since %s grants %s bound %s other %s", b.at("a.md", ".since"), b.at("a.md", ".grants"), b.at("a.md", ".bound"), waitLeaseTestGet(other))
	}
	// a join with no bound of its own takes the directory's, which is never written
	whole := waitCounterDir(b.w) + "/.bound"
	waitLeaseTestPut(t, whole, "10\n")
	b.says("the directory's bound", b.run("b.md"), "WAITING   b.md -- beat 1/4, ")
	if waitLeaseTestGet(whole) != "10\n" {
		t.Error("the directory's bound was written")
	}
	waitLeaseTestPut(t, b.path("c.md", ""), "3")
	waitLeaseTestPut(t, whole, "4")
	b.says("the same bound", b.run("c.md"), "WAITING   c.md -- beat 4/4, ")
}

// A second wait of one shell looks once: it neither sleeps, nor is counted, nor moves the mark of work.
func TestWaitBeatChained(t *testing.T) {
	basetest.Beside(t)
	b := waitBeatNew(t, basetest.Ppid(waitChainTestShell))
	b.c.SetAlive(waitChainTestShell, b.w.Now().Add(-time.Hour))
	if err := os.MkdirAll(b.w.Root+"/wt", 0o755); err != nil {
		t.Fatal(err)
	}
	args := []string{"a.md", WaitProgressPathFlag, "wt"}
	b.want("the first", b.run(args...), 0, 59, "waiting=a.md")
	mark := waitProgressTestTime(t, b.path("a.md", waitProgressMarkTail))
	r := b.run(args...)
	b.want("the second", r, 0, 0, "waiting=a.md")
	b.says("the second", r, "WAITING   a.md -- beat 1/6 (no beat charged), ", "  NOTE: another wait already ran in this same shell call")
	b.not("the second", r, "BEAT COMPLETE")
	if b.at("a.md", "") != "1" || !waitProgressTestTime(t, b.path("a.md", waitProgressMarkTail)).Equal(mark) {
		t.Errorf("count %s", b.at("a.md", ""))
	}
	// at the bound it still sees the work its predecessor's window holds
	waitLeaseTestPut(t, b.path("a.md", ""), "6")
	b.put("wt/f", "x", 0)
	r = b.run(args...)
	b.want("at the bound", r, 0, 0, "waiting=a.md")
	b.says("at the bound", r, "PROGRESS  a.md -- ")
	b.put("a.md", "x", 0)
	b.want("delivered", b.run(args...), 0, 0, "delivered=a.md")
	b.c.SetDead(waitChainTestShell)
	b.want("a shell that cannot be read", b.run("c.md"), 0, 59, "waiting=c.md")
}

// One piece of work extends a wait once, however many waits of one shell look at it.
func TestWaitBeatChainedGrantsOnce(t *testing.T) {
	basetest.Beside(t)
	b := waitBeatNew(t, basetest.Ppid(waitChainTestShell))
	start := b.w.Now().Add(-time.Hour)
	shell := func(n int) { b.c.SetAlive(waitChainTestShell, start.Add(time.Duration(n)*time.Minute)) }
	shell(0)
	t0 := b.now()
	b.run("z.md")
	b.spend("a.md", 6)
	b.put(b.path("a.md", waitProgressMarkTail), "", b.now()-t0+60)
	b.put("wt/f", "x", b.now()-t0+30)
	args := []string{"a.md", WaitProgressPathFlag, "wt"}
	for n := 1; n <= 3; n++ {
		r := b.run(args...)
		b.want("chained", r, 0, 0, "waiting=a.md")
		if got := strings.Contains(string(r.Printed), "PROGRESS"); got != (n == 1) || b.at("a.md", waitBeatGrantsExt) != "1" || b.at("a.md", "") != "5" {
			t.Errorf("chained %d: extended %v, %s extensions, count %s", n, got, b.at("a.md", waitBeatGrantsExt), b.at("a.md", ""))
		}
	}
	shell(1)
	b.want("the beat it was given", b.run(args...), 0, 59, "waiting=a.md")
	shell(2)
	b.want("the same work again", b.run(args...), 1, 0, "spent=a.md")
}

// Work extends a spent wait one beat at a time, and the extensions end too.
func TestWaitBeatGrants(t *testing.T) {
	basetest.Beside(t)
	b := waitBeatNew(t)
	b.c.SetEnv(steer.MaxBeatsEnv, "2")
	if err := os.MkdirAll(b.w.Root+"/wt", 0o755); err != nil {
		t.Fatal(err)
	}
	b.during = func(int) { b.put("wt/f", "x", 0) }
	args := []string{"a.md", WaitProgressPathFlag, "wt"}
	for n := 1; n <= 4; n++ {
		r := b.run(args...)
		b.want("beat "+strconv.Itoa(n), r, 0, 59, "waiting=a.md")
		if n > 2 {
			b.says("extended", r, "PROGRESS  a.md -- work observed", "WAITING   a.md -- beat 2/2, ")
			if !strings.Contains(string(r.Printed), "(grant "+strconv.Itoa(n-2)+"/2)") || b.at("a.md", waitBeatGrantsExt) != strconv.Itoa(n-2) {
				t.Errorf("grant %s: %s", b.at("a.md", waitBeatGrantsExt), r.Printed)
			}
		} else {
			b.not("in its count", r, "PROGRESS")
		}
	}
	r := b.run(args...)
	b.want("spent", r, 1, 0, "spent=a.md")
	b.says("spent", r, "  NOTE: a.md still shows work, but all 2 extensions are spent.")
	b.not("spent", r, "PROGRESS")

	// one that cannot be counted is not given
	b.spend("b.md", 2)
	waitLeaseTestPut(t, b.path("b.md", waitProgressMarkTail), "")
	b.files = func(f base.FS) base.FS { return waitBeatTestFS{f, waitBeatGrantsExt} }
	b.want("no record of it", b.run("b.md", WaitProgressPathFlag, "wt"), 1, 0, "spent=b.md")
}

// The command a spent wait prints starts the spent join again, and neither the delivered nor the extended one.
func TestWaitBeatAgainSpentOnly(t *testing.T) {
	b := waitBeatNew(t)
	for _, p := range []string{"done.md", "grows.md", "open.md", "never.md"} {
		b.spend(p, 6)
	}
	b.put(b.path("grows.md", waitProgressMarkTail), "", 60)
	b.put("done.md", waitDeliverTestSealed("1\n"), 0)
	b.put("grows.md", "1\n", 0)
	b.put("open.md", "1\n", 300)
	b.put(b.path("open.md", waitProgressMarkTail), "", 60)
	r := b.run("done.md", "grows.md", "open.md", "never.md", WaitCompleteFlag)
	b.want("three", r, 1, 0, "delivered=done.md", "unfinished=grows.md", "spent=open.md\nnever.md")
	b.says("three", r, "    "+WaitCommand(WaitVerb, "never.md", WaitResetFlag, WaitDispatchFlag, "<the new dispatch's id>", WaitCompleteFlag)+"\n")
	// a wait that asks for no closing line
	b.spend("done.md", 6)
	b.put("done.md", "x", 0)
	r = b.run("done.md", "never.md")
	b.want("plain", r, 1, 0, "delivered=done.md", "spent=never.md")
	b.says("plain", r, "    "+WaitCommand(WaitVerb, "never.md", WaitResetFlag, WaitProgressPathFlag, "<its worktree>")+"\n")
}

// Under a closing line each target's own writes are its evidence, and extend no other target's wait.
func TestWaitBeatGrowingTarget(t *testing.T) {
	basetest.Beside(t)
	b := waitBeatNew(t)
	b.spend("a.md", 5)
	b.spend("b.md", 5)
	b.during = func(int) { b.put("a.md", "1\n", 0) }
	args := []string{"a.md", "b.md", WaitCompleteFlag}
	r := b.run(args...)
	b.want("the sixth", r, 0, 59, "unfinished=a.md", "waiting=b.md")
	b.says("the sixth", r, "WAITING   a.md -- beat 6/6, ", "UNFINISHED a.md -- ", "REVIEW SHARDS  silence ages unavailable")
	r = b.run(args...)
	b.want("spent beside an extended one", r, 1, 0, "unfinished=a.md", "spent=b.md")
	b.says("spent beside an extended one", r, "PROGRESS  a.md -- ", "NON-DELIVERY b.md -- absent after 6 beats.")
	b.not("spent beside an extended one", r, "NON-DELIVERY a.md")
	if b.at("a.md", "") != "5" || b.at("a.md", waitBeatGrantsExt) != "1" {
		t.Errorf("%s %s", b.at("a.md", ""), b.at("a.md", waitBeatGrantsExt))
	}
}

// A file that holds no closing mark keeps the wait for it going by being written, and no write stands for two beats: one
// touch in each beat carries it to the end of its extensions, and a beat with none ends it at once when its beats are spent.
func TestWaitBeatTouchedFile(t *testing.T) {
	basetest.Beside(t)
	for _, c := range []struct {
		name    string
		touched func(call int) bool
		waits   int // the calls that wait, before the one that is spent
	}{
		{"touched once in every beat", func(int) bool { return true }, 12},
		{"never touched", func(int) bool { return false }, 6},
		{"touched in the sixth beat alone", func(call int) bool { return call == 6 }, 7},
	} {
		b := waitBeatNew(t)
		b.put("a.md", "1\n", 0)
		for call := 1; call <= c.waits+1; call++ {
			name := c.name + ", call " + strconv.Itoa(call)
			b.during = func(n int) {
				if n == 30 && c.touched(call) {
					b.put("a.md", "1\n", 0)
				}
			}
			start := b.w.Now()
			r := b.run("a.md", WaitCompleteFlag)
			if call > c.waits {
				b.want(name, r, 1, 0, "spent=a.md")
				b.not(name, r, "PROGRESS")
				break
			}
			b.want(name, r, 0, 59, "unfinished=a.md")
			if call > 6 {
				b.says(name, r, "PROGRESS  a.md -- work observed")
				if got := b.at("a.md", waitBeatGrantsExt); got != strconv.Itoa(call-6) || !strings.Contains(string(r.Printed), "(grant "+got+"/6)") {
					t.Errorf("%s: grant %s\n%s", name, got, r.Printed)
				}
			} else {
				b.not(name, r, "PROGRESS")
			}
			// The mark is stamped by the disk, whose clock the test does not drive.
			waitProgressTestAt(t, b.path("a.md", waitProgressMarkTail), start)
		}
	}
}

// What a path beside it comes to takes nothing from a path whose file is touched: one delivered in the middle of a beat does
// not end that beat, and one that is spent leaves the beat just granted to be waited in full.
func TestWaitBeatTouchedBesideAnother(t *testing.T) {
	basetest.Beside(t)
	beat := func(b *waitBeatTest, args ...string) base.Result {
		start := b.w.Now()
		r := b.run(append(args, WaitCompleteFlag)...)
		waitProgressTestAt(t, b.path("a.md", waitProgressMarkTail), start) // the disk's clock is not driven
		return r
	}
	b := waitBeatNew(t)
	b.put("a.md", "1\n", 0)
	for call := 1; call <= 13; call++ {
		name := "a sibling delivered, call " + strconv.Itoa(call)
		b.during = func(n int) {
			if n == 3 && call == 6 {
				b.put("z.md", waitDeliverTestSealed("1\n"), 0)
			}
			if n == 30 {
				b.put("a.md", "1\n", 0)
			}
		}
		switch {
		case call < 6:
			b.want(name, beat(b, "a.md", "z.md"), 0, 59, "unfinished=a.md", "waiting=z.md")
		case call == 6:
			b.want(name, beat(b, "a.md", "z.md"), 0, 59, "delivered=z.md", "unfinished=a.md")
			if got := b.at("a.md", ""); got != "6" {
				t.Errorf("%s: count %s", name, got)
			}
		case call < 13:
			r := beat(b, "a.md")
			b.want(name, r, 0, 59, "unfinished=a.md")
			if grant := strconv.Itoa(call - 6); b.at("a.md", waitBeatGrantsExt) != grant || !strings.Contains(string(r.Printed), "(grant "+grant+"/6)") {
				t.Errorf("%s: grant %s\n%s", name, b.at("a.md", waitBeatGrantsExt), r.Printed)
			}
		default:
			b.want(name, beat(b, "a.md"), 1, 0, "spent=a.md")
		}
	}

	b = waitBeatNew(t)
	b.put("a.md", "1\n", 0)
	b.during = func(n int) {
		if n == 30 {
			b.put("a.md", "1\n", 0)
		}
	}
	for call := 1; call <= 6; call++ {
		b.want("a sibling spent, call "+strconv.Itoa(call), beat(b, "a.md", "b.md"), 0, 59, "unfinished=a.md", "waiting=b.md")
	}
	b.want("a sibling spent, call 7", beat(b, "a.md", "b.md"), 1, 0, "unfinished=a.md", "spent=b.md")
	if b.at("a.md", "") != "5" || b.at("a.md", waitBeatGrantsExt) != "1" {
		t.Errorf("a sibling spent: count %s, grants %s", b.at("a.md", ""), b.at("a.md", waitBeatGrantsExt))
	}
	b.during = nil
	r := beat(b, "a.md")
	b.want("the granted beat alone", r, 0, 59, "unfinished=a.md")
	b.not("the granted beat alone", r, "PROGRESS")
	if got := b.at("a.md", ""); got != "6" {
		t.Errorf("the granted beat alone: count %s", got)
	}
}

// A seat that runs its whole validation alone touches its file while that is still empty. An empty file is never the delivery. A
// plain join sees the touch only when the file is named as the place of the work too; a join for the closing line sees it alone.
func TestWaitBeatTouchedEmptyFile(t *testing.T) {
	basetest.Beside(t)
	for _, c := range []struct {
		name  string
		flags []string
		waits int
	}{
		{"a plain join that names it", []string{WaitProgressPathFlag, "a.md"}, 12},
		{"a plain join that does not", nil, 6},
		{"a join for the closing line", []string{WaitCompleteFlag}, 12},
	} {
		b := waitBeatNew(t)
		b.put("a.md", "", 0)
		b.during = func(n int) {
			if n == 30 {
				b.put("a.md", "", 0)
			}
		}
		for call := 1; call <= c.waits+1; call++ {
			name := c.name + ", call " + strconv.Itoa(call)
			start := b.w.Now()
			r := b.run(append([]string{"a.md"}, c.flags...)...)
			if call > c.waits {
				b.want(name, r, 1, 0, "spent=a.md")
				break
			}
			b.want(name, r, 0, 59, "waiting=a.md")
			if c.flags != nil {
				waitProgressTestAt(t, b.path("a.md", waitProgressMarkTail), start) // the disk's clock is not driven
			}
		}
	}
}

// The turns of the one agent of a serial repair extend the call, each counted, and stop at the bound.
func TestWaitBeatLiveExtension(t *testing.T) {
	basetest.Beside(t)
	for _, tc := range []struct {
		name   string
		flag   string
		count  int
		early  func(b *waitBeatTest, n int)
		sleeps int
		beats  string
	}{
		{"to the bound", WaitCompleteRepairFlag, 3, nil, 59 + 60 + 60, "6"},
		{"one beat left", WaitCompleteRepairFlag, 5, nil, 59, "6"},
		{"a seat's wait", WaitCompleteFlag, 3, nil, 59, "4"},
		{"a newer beat", WaitCompleteRepairFlag, 3, func(b *waitBeatTest, n int) {
			if n == 5 {
				waitLeaseTestPut(b.t, b.path("d/x.md", waitBeatArmExt), "77 1")
			}
		}, 59, "4"},
		{"a count that cannot be read", WaitCompleteRepairFlag, 3, func(b *waitBeatTest, n int) {
			if n == 5 {
				waitLeaseTestPut(b.t, b.path("d/x.md", ""), "x")
			}
		}, 59, "x"},
		{"at the bound", WaitCompleteRepairFlag, 6, nil, 59, "6"},
		{"a turn behind a NUL", WaitCompleteRepairFlag, 3, func(b *waitBeatTest, n int) {
			b.turns("a1", b.turn(1300)+"x\x00"+b.turn(0))
		}, 59, "4"},
		{"no turn in the second quantum", WaitCompleteRepairFlag, 3, func(b *waitBeatTest, n int) {
			if n > 59 {
				b.turns("a1", b.turn(int64(n-59)*10+1))
			}
		}, 59 + 60, "5"},
	} {
		b := waitBeatNew(t)
		b.agent("a1", 30, b.turn(20))
		b.spend("d/x.md", tc.count)
		b.during = func(n int) {
			b.turns("a1", b.turn(0))
			if tc.early != nil {
				tc.early(b, n)
			}
		}
		b.want(tc.name, b.run("d/x.md", tc.flag, WaitDispatchFlag, "a1"), 0, tc.sleeps, "waiting=d/x.md")
		if got := b.at("d/x.md", ""); got != tc.beats {
			t.Errorf("%s: count %s, want %s", tc.name, got, tc.beats)
		}
		if tc.flag == WaitCompleteFlag {
			if got := b.at("d/x.md", waitBeatArmExt); got != "<none>" {
				t.Errorf("%s: %s", tc.name, got)
			}
		}
	}
}

// At the bound: the agent's turn extends a repair wait and no other; the exit is 1 for every other reading.
func TestWaitBeatBoundAndAgent(t *testing.T) {
	basetest.Beside(t)
	const quantum = 600
	for _, tc := range []struct {
		name  string
		flags []string
		turns func(b *waitBeatTest) string
		exit  int
		line  string
		bare  bool
	}{
		{"live, a repair wait", []string{WaitCompleteRepairFlag}, func(b *waitBeatTest) string { return b.turn(5) }, 0, "PROGRESS  d/x.md -- work observed: agent-a1 took a turn", false},
		{"live, a plain wait", nil, func(b *waitBeatTest) string { return b.turn(5) }, 1, "  LIVE DISPATCH agent-a1 -- ", false},
		{"recent", []string{WaitCompleteRepairFlag}, func(b *waitBeatTest) string { return b.turn(quantum) }, 1, "  LIVE DISPATCH agent-a1 -- ", false},
		{"stopped", nil, func(b *waitBeatTest) string { return b.turn(2 * quantum) }, 1, "  STOPPED DISPATCH agent-a1 -- ", false},
		{"stopped, a turn behind a NUL", []string{WaitCompleteRepairFlag}, func(b *waitBeatTest) string {
			return b.turn(1300) + "x\x00" + b.turn(5)
		}, 1, "  STOPPED DISPATCH agent-a1 -- ", false},
		{"stalled", nil, func(b *waitBeatTest) string {
			return b.turn(1000) + waitLiveTestSends(b.now()-900, 150, 150, 150, 150, 150)
		}, 1, "  STALLED DISPATCH agent-a1 -- ", false},
		{"live, and a notice with no time", []string{WaitCompleteRepairFlag}, func(b *waitBeatTest) string {
			b.put(b.lead, `{"type":"queue-operation","c":"<task-id>a1</task-id><status>failed</status>"}`+"\n", 0)
			return b.turn(5)
		}, 1, "  A notice with no time says that this teammate ended; ", false},
		{"failed", nil, func(b *waitBeatTest) string { return b.turn(1300) + waitLiveTestSends(b.now()-1200) }, 1, "DISPATCH FAILED agent-a1 (the work of a1) -- ", true},
		{"none", nil, nil, 1, "NON-DELIVERY d/x.md -- absent after 6 beats.", true},
	} {
		b := waitBeatNew(t)
		b.spend("d/x.md", 6)
		args := append([]string{"d/x.md"}, tc.flags...)
		sleeps := 0
		if tc.exit == 0 {
			sleeps = 59
		}
		if tc.turns != nil {
			b.agent("a1", 30, tc.turns(b))
			args = append(args, WaitDispatchFlag, "a1")
		}
		r := b.run(args...)
		value := "spent=d/x.md"
		if tc.exit == 0 {
			value = "waiting=d/x.md"
		}
		b.want(tc.name, r, tc.exit, sleeps, value)
		b.says(tc.name, r, tc.line)
		if got := strings.Contains(string(r.Printed), "Re-dispatch the teammate ONCE"); got != tc.bare {
			t.Errorf("%s: the bare advice %v: %s", tc.name, got, r.Printed)
		}
	}
}

// An agent that died ends the beat once for each of its paths, and that beat costs nothing.
func TestWaitBeatEarlyEnd(t *testing.T) {
	basetest.Beside(t)
	b := waitBeatNew(t)
	b.agent("a1", 30, b.turn(20))
	b.agent("a2", 30, b.turn(20))
	b.during = func(n int) {
		b.turns("a2", b.turn(0))
		if n == 3 {
			b.put(b.lead, waitLiveTestNotice("a1", "failed", b.now()+1), 0)
		}
	}
	args := []string{"d/x.md", "y.md", WaitDispatchFlag, "a1", WaitDispatchFlag, "a2"}
	r := b.run(args...)
	b.want("the first beat to see it", r, 0, 6, "waiting=d/x.md\ny.md")
	b.says("the first beat to see it", r, "WAITING   d/x.md -- beat 0/6, ", "WAITING   y.md -- beat 0/6, ", "DISPATCH FAILED agent-a1 (the work of a1) -- ", "  This beat ended early on that report")
	b.not("the first beat to see it", r, "DISPATCH FAILED agent-a2")
	name := waitBeatFailedName("a1", waitKey("", "y.md"))
	if !waitDigits(waitLeaseTestGet(waitCounterDir(b.w) + "/" + name)) {
		t.Errorf("%s: %s", name, waitLeaseTestGet(waitCounterDir(b.w)+"/"+name))
	}
	b.during = nil
	r = b.run(args...)
	b.want("the next beat", r, 0, 59, "waiting=d/x.md\ny.md")
	b.says("the next beat", r, "WAITING   d/x.md -- beat 1/6, ", "DISPATCH FAILED agent-a1 ")
	b.not("the next beat", r, "ended early")
	// a path new to the wait ends it once more, and only that path is not charged
	r = b.run(append(args, "z.md")...)
	b.want("a new path", r, 0, 0, "waiting=d/x.md\ny.md\nz.md")
	b.says("a new path", r, "WAITING   d/x.md -- beat 1/6, ", "WAITING   z.md -- beat 0/6, ")
	// the records go with their own join
	b.put("y.md", "x", 0)
	b.run("y.md", WaitDispatchFlag, "a2")
	if got := b.records("y.md"); got != "K.delivered" {
		t.Errorf("y.md keeps %q", got)
	}
	if got := b.records("d/x.md"); !strings.Contains(got, "failed-a1-K") {
		t.Errorf("d/x.md keeps %q", got)
	}
}

// The beats that end early, and so are not charged, are bounded: a beat ends early at most once for each agent
// of the wait, target and join. With K agents, each dead before the first sleep of a call of its own, the
// call after the K-th sleeps and is charged.
func TestWaitBeatEarlyEndsAreBounded(t *testing.T) {
	basetest.Beside(t)
	b := waitBeatNew(t)
	agents := []string{"a1", "a2", "a3"}
	args := []string{"d/x.md"}
	for _, id := range agents {
		b.agent(id, 30, b.turn(20))
		args = append(args, WaitDispatchFlag, id)
	}
	notices := ""
	for _, id := range agents {
		notices += waitLiveTestNotice(id, "failed", b.now())
		b.put(b.lead, notices, 0)
		r := b.run(args...)
		b.want(id+" died", r, 0, 0, "waiting=d/x.md")
		b.says(id+" died", r, "  This beat ended early on that report")
		if got := b.at("d/x.md", ""); got != "<none>" {
			t.Errorf("%s died: count %s", id, got)
		}
	}
	for n := 1; n <= 2; n++ {
		b.want("no agent left to die", b.run(args...), 0, 59, "waiting=d/x.md")
		if got := b.at("d/x.md", ""); got != strconv.Itoa(n) {
			t.Errorf("charged beat %d: count %s", n, got)
		}
	}
}

// Where the early end cannot be recorded the beat runs its length: it would end early for ever.
func TestWaitBeatEarlyEndNotRecorded(t *testing.T) {
	basetest.Beside(t)
	b := waitBeatNew(t)
	b.agent("a1", 30, b.turn(1300)+waitLiveTestSends(b.now()-1200))
	b.files = func(f base.FS) base.FS { return waitBeatTestFS{f, "*/" + waitBeatFailedHead} }
	r := b.run("d/x.md", WaitDispatchFlag, "a1")
	b.want("not recorded", r, 0, 59, "waiting=d/x.md")
	b.says("not recorded", r, "WAITING   d/x.md -- beat 1/6, ", "DISPATCH FAILED agent-a1 ")
}

// An agent that ended without the closing line is named, unless the record holds one or another agent runs.
func TestWaitBeatFinished(t *testing.T) {
	basetest.Beside(t)
	b := waitBeatNew(t)
	b.agent("a1", 30, b.turn(20))
	b.put(b.lead, waitLiveTestNotice("a1", "completed", b.now()-10), 0)
	args := []string{"d/x.md", WaitCompleteRepairFlag, WaitDispatchFlag, "a1"}
	r := b.run(args...)
	b.want("finished", r, 0, 0, "waiting=d/x.md")
	b.says("finished", r, "DISPATCH FINISHED agent-a1 (the work of a1) -- ", "  This beat ended early on that report")
	b.says("its brief", r, "  its brief told it to close this record with a seat's mark", "    "+tByEngine(tBriefEngine(b.w), WaitMarkRepairVerb, "d/x.md", "<pass>"))
	b.put("d/x.md", "1\n"+WaitRepairToken+"1 \nmore\n", 0)
	r = b.run(args...)
	b.want("with a line of its own", r, 0, 59, "unfinished=d/x.md")
	b.not("with a line of its own", r, "DISPATCH FINISHED")
	b.agent("a2", 30, b.turn(20))
	b.put("d/x.md", "1\n", 0)
	b.not("beside another agent", b.run(append(args, WaitDispatchFlag, "a2")...), "DISPATCH FINISHED")
	b.put("d/x.md", waitBeatTestRepair("1\n"), 0)
	b.want("closed", b.run(args...), 0, 0, "delivered=d/x.md")
}

// The status names the same agents, and writes nothing.
func TestWaitBeatStatusAgents(t *testing.T) {
	b := waitBeatNew(t)
	b.says("no transcripts", base.Call(b.w, WaitStatusVerb, "d/x.md", WaitCompleteFlag), "REVIEW SHARDS  silence ages unavailable")
	b.agent("a1", 30, b.turn(1300)+waitLiveTestSends(b.now()-1200))
	before := waitStatusTestTree(t, b.w.Root)
	r := base.Call(b.w, WaitStatusVerb, "d/x.md", WaitCompleteFlag, WaitDispatchFlag, "a1")
	b.says("status", r, "WAITING   d/x.md -- ", "DISPATCH FAILED agent-a1 (the work of a1) -- ", "REVIEW SHARD d/x.md -- ", "STATUS -- 0 delivered, 1 not.")
	b.not("status", r, "LIVENESS", "ended early")
	if waitStatusTestTree(t, b.w.Root) != before {
		t.Error("the tree changed")
	}
	b.put("d/x.md", waitDeliverTestSealed("1\n"), 0)
	b.not("status, delivered", base.Call(b.w, WaitStatusVerb, "d/x.md", WaitCompleteFlag, WaitDispatchFlag, "a1"), "DISPATCH FAILED", "REVIEW SHARD")
}

// Every line that says the wait itself is the wrong act is on the standard output.
func TestWaitBeatLinesNeverHidden(t *testing.T) {
	basetest.Beside(t)
	b := waitBeatNew(t)
	b.c.SetEnv(waitBeatOpenRequestEnv, "99999")
	b.agent("a1", 5000, b.turn(4000)+waitLiveTestSends(b.now()-3900, 200, 200, 200, 200, 200))
	b.turns("b9", `{"brief":"write d/x.md"}`+"\n"+waitLiveTestLine(`{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Bash"}]},"timestamp":"`, b.now()-3000))
	r := b.run("d/x.md", WaitCompleteFlag, WaitDispatchFlag, "a1")
	b.want("a run", r, 0, 59, "waiting=d/x.md")
	b.says("a run", r, "TEAMMATE STALLED agent-a1.jsonl -- ", "TEAMMATE IDLE, DELIVERABLE ABSENT -- ", "REVIEW SHARD d/x.md -- not delivered; agent-b9 silent ", "REVIEW SEAT HUNG agent-b9 (d/x.md) -- ")
	b.not("a run", r, "LIVENESS")

	// a file its writer opened again after its marker was seen
	b = waitBeatNew(t)
	b.during = func(n int) {
		switch n {
		case 2:
			b.put("s.md", waitDeliverTestBare("1\n"), 0)
		case 4:
			b.put("s.md", waitDeliverTestSealed("2\n"), 0)
		case 3:
			b.put("s.md", "2\n", 0)
		}
	}
	r = b.run("s.md", WaitCompleteFlag)
	b.want("revised", r, 0, 4, "delivered=s.md")
	b.says("revised", r, "DELIVERED s.md\n", "REVISED-AFTER-MARKER 1 s.md --")
}

// A serial record joined for a seat's marker, whose writer was briefed to close it with one.
func TestWaitBeatWrongMark(t *testing.T) {
	basetest.Beside(t)
	b := waitBeatNew(t)
	b.agent("a1", 30, b.turn(20))
	path := record.SpawnLedgerPath(b.w)
	text := strings.Replace(waitLeaseTestGet(path), "d/x.md", "d/x-repair-p1.md", 1)
	b.put(path, text, 0)
	args := []string{"d/x-repair-p1.md", WaitCompleteFlag, WaitDispatchFlag, "a1"}
	r := b.run(args...)
	b.says("the first beat", r, "WARN: "+WaitVerb+": the brief of agent-a1 closes d/x-repair-p1.md", "    "+tByEngine(tBriefEngine(b.w), WaitMarkRepairVerb, "d/x-repair-p1.md", "<pass>"))
	b.not("the second beat", b.run(args...), "the brief of")
	args[1] = WaitCompleteRepairFlag
	b.not("the right marker", b.run(append(args, WaitResetFlag)...), "the brief of")
}

// A delivery marks the row of the agent that owed it and no other; a write that is refused costs a warning.
func TestWaitBeatRowOnDelivery(t *testing.T) {
	for _, refused := range []bool{false, true} {
		b := waitBeatNew(t)
		basetest.Stub(t, "check artifact-budget", func(w base.World, args []string) base.Result {
			if refused {
				return base.Result{Exit: 1}
			}
			return base.Result{Values: map[string]string{"tokens": "1", "budget": "9", "ceiling": "9", "bytes_per_token": "4"}}
		})
		b.agent("a1", 30, b.turn(20))
		table := func(status string) string {
			return "# Snapshot\n\n## " + record.InflightSection + "\n" + record.InflightHeader + "\na1 dev | dev | d/x.md | t | " + status +
				"\na2 dev | dev | d/x.md | t | in-flight\na3 dev | dev | y.md | t | in-flight\n"
		}
		snap := record.SnapshotPath(b.w)
		b.put(snap, table("in-flight"), 0)
		b.put("y.md", "x", 0)
		b.during = func(n int) {
			if waitLeaseTestGet(snap) != table("in-flight") {
				t.Error("a row was written before its path was delivered")
			}
			if n == 2 {
				b.put("d/x.md", "x", 0)
			}
		}
		r := b.run("y.md", "d/x.md", WaitDispatchFlag, "a1")
		b.want("delivered", r, 0, 2, "delivered=y.md\nd/x.md")
		want, warned := table("delivered-reachable"), 0
		if refused {
			want, warned = table("in-flight"), 1
		}
		if got := waitLeaseTestGet(snap); got != want {
			t.Errorf("refused %v: %s", refused, got)
		}
		if got := strings.Count(string(r.PrintedErr), "WARN: "+WaitVerb+": the In-Flight row of a1 "); got != warned {
			t.Errorf("refused %v: %d warnings: %s", refused, got, r.PrintedErr)
		}
	}
}

// One relative name from two directories is two joins.
func TestWaitBeatTwoDirectories(t *testing.T) {
	basetest.Beside(t)
	b := waitBeatNew(t)
	from := func(dir string) {
		if err := os.MkdirAll(b.w.Root+"/"+dir, 0o755); err != nil {
			t.Fatal(err)
		}
		b.w.Cwd = b.w.Root + "/" + dir
		b.w.FS = base.OSFS(b.w.Cwd)
	}
	from("one")
	b.want("one", b.run("1.md"), 0, 59, "waiting=1.md")
	from("two")
	b.during = func(int) { b.put("one/1.md", "x", 0) }
	r := b.run("1.md")
	b.want("two", r, 0, 59, "waiting=1.md")
	b.says("two", r, "WAITING   1.md -- beat 1/6, ")
	from("one")
	b.want("one again", b.run("1.md"), 0, 0, "delivered=1.md")
	if b.at("two/1.md", "") != "1" || b.at("one/1.md", "") != "<none>" {
		t.Errorf("two has %s, one has %s", b.at("two/1.md", ""), b.at("one/1.md", ""))
	}
}

// A path given from a subdirectory is the file its In-Flight row names from the root; a file of the same name
// elsewhere is not.
func TestWaitBeatRowFromASubdirectory(t *testing.T) {
	for dir, want := range map[string]string{"d": "delivered-reachable", "e": "in-flight"} {
		b := waitBeatNew(t)
		basetest.Stub(t, "check artifact-budget", func(w base.World, args []string) base.Result {
			return base.Result{Values: map[string]string{"tokens": "1", "budget": "9", "ceiling": "9", "bytes_per_token": "4"}}
		})
		b.agent("a1", 30, b.turn(20))
		b.put(record.SnapshotPath(b.w), "# Snapshot\n\n## "+record.InflightSection+"\n"+record.InflightHeader+"\na1 dev | dev | d/x.md | t | in-flight\n", 0)
		b.put(dir+"/x.md", "x", 0)
		b.w.Cwd = b.w.Root + "/" + dir
		b.w.FS = base.OSFS(b.w.Cwd)
		b.want(dir, b.run("x.md", WaitDispatchFlag, "a1"), 0, 0, "delivered=x.md")
		if got := waitLeaseTestGet(record.SnapshotPath(b.w)); !strings.Contains(got, "| d/x.md | t | "+want+"\n") {
			t.Errorf("from %s the row is\n%s", dir, got)
		}
	}
}

// The lease is written before the ledger is read and at every look, and never after the process was told to end.
func TestWaitBeatLease(t *testing.T) {
	basetest.Beside(t)
	b := waitBeatNew(t)
	lease := func() string { return waitLeaseTestGet(record.LeasePath(b.w)) }
	b.during = func(int) {
		if got, want := lease(), waitLeaseTestText(b.now()+30, b.w.Pid); got != want {
			t.Errorf("lease %q, want %q", got, want)
		}
	}
	b.run("a.md")
	if lease() != "<none>" {
		t.Errorf("left %s", lease())
	}
	b.files = func(f base.FS) base.FS {
		return waitBeatTestLedgerFS{f, record.SpawnLedgerPath(b.w), func() {
			if lease() == "<none>" {
				t.Error("the ledger was read with no lease")
			}
		}}
	}
	b.agent("a1", 5, b.turn(1))
	b.during = nil
	b.run("a.md", WaitDispatchFlag, "a1")
	b.files = nil
	// a signal between two looks
	b.during = func(n int) {
		if n == 3 {
			for i := len(b.exits) - 1; i >= 0; i-- {
				b.exits[i](b.w)
			}
		}
		if n >= 3 && lease() != "<none>" {
			t.Errorf("sleep %d: the lease came back: %s", n, lease())
		}
	}
	b.start("b.md")
	if lease() != "<none>" || waitLeaseTestGet(waitLeaseTestReg(b.w, b.w.Pid)) != "<none>" {
		t.Error("the lease or the registration came back")
	}
}

type waitBeatTestLedgerFS struct {
	base.FS
	path string
	then func()
}

func (f waitBeatTestLedgerFS) ReadFile(path string) ([]byte, error) {
	if path == f.path {
		f.then()
	}
	return f.FS.ReadFile(path)
}

// The row of a delivery is written though the conservation check could not judge the write: the beat says so, and why.
func TestWaitBeatRowNotJudged(t *testing.T) {
	for _, exit := range []int{0, 2} {
		b := waitBeatNew(t)
		basetest.Stub(t, "check artifact-budget", func(base.World, []string) base.Result {
			return base.Result{Values: map[string]string{"tokens": "1", "budget": "9", "ceiling": "9", "bytes_per_token": "4"}}
		})
		asked := 0
		basetest.Stub(t, "check snapshot-conservation", func(w base.World, _ []string) base.Result {
			asked++
			_, _ = w.Stderr.Write([]byte("the check's own words\n"))
			return base.Result{Exit: exit}
		})
		b.agent("a1", 30, b.turn(20))
		b.put(record.SnapshotPath(b.w), "# Snapshot\n\n## "+record.InflightSection+"\n"+record.InflightHeader+"\na1 dev | dev | d/x.md | t | in-flight\n", 0)
		b.put("d/x.md", "x", 0)
		r := b.run("d/x.md", WaitDispatchFlag, "a1")
		b.want("delivered", r, 0, 0, "delivered=d/x.md")
		if got := waitLeaseTestGet(record.SnapshotPath(b.w)); asked != 1 || !strings.Contains(got, "| d/x.md | t | delivered-reachable\n") {
			t.Fatalf("the check ends with %d, asked %d times; the row is\n%s", exit, asked, got)
		}
		on := string(r.PrintedErr)
		if strings.Contains(on, "NOT JUDGED by the conservation check (exit 2)") != (exit != 0) || strings.Contains(on, "the check's own words") != (exit != 0) || strings.Contains(on, "NOTE: "+WaitVerb+": a1 now stands as delivered-reachable") != (exit != 0) || strings.Contains(on, "was not set to") {
			t.Errorf("the check ends with %d: stderr %q", exit, on)
		}
	}
}
