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

// waitDeliverTestWorld is a World whose Sleep fails the test. Its clock stands at basetest.Start.
func waitDeliverTestWorld(t *testing.T, opts ...basetest.Option) (base.World, *basetest.Control) {
	t.Helper()
	w, c := basetest.World(t, opts...)
	w.Sleep = func(time.Duration) { t.Error("it slept") }
	return w, c
}

var waitDeliverTestNow = basetest.Start.Unix()

// waitDeliverTestPut writes a file last written ago seconds before the clock's start.
func waitDeliverTestPut(t *testing.T, path, text string, ago int64) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	waitDeliverTestAge(t, path, ago)
}

func waitDeliverTestAge(t *testing.T, path string, ago int64) {
	t.Helper()
	at := time.Unix(waitDeliverTestNow-ago, 0)
	if err := os.Chtimes(path, at, at); err != nil {
		t.Fatal(err)
	}
}

// waitDeliverTestRead is a record's bytes; "none" when there is no such file.
func waitDeliverTestRead(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return "none"
	}
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// waitDeliverTestSealed is body closed by a seat's marker that binds it; ...Bare is the marker with no sha=.
func waitDeliverTestSealed(body string) string {
	return body + WaitSeatToken + "stories adversary 1 sha=" + seal.Sha([]byte(body)) + " findings=0\n"
}

func waitDeliverTestBare(body string) string {
	return body + WaitSeatToken + "stories adversary 1 findings=0\n"
}

func waitDeliverTestAsk(t *testing.T, w base.World, o waitOptions) waitDeliverAsk {
	t.Helper()
	if len(o.Paths) == 0 {
		o.Paths = []string{"a.md"}
	}
	ask, _, err := waitDeliverAskOf(w, o, new(string))
	if err != nil {
		t.Fatal(err)
	}
	return ask
}

func waitDeliverTestSince(ago int64) string { return strconv.FormatInt(waitDeliverTestNow-ago, 10) }

// Every shape of a closing line, on a file that is on time and whose content has been still for long.
func TestWaitDeliverMarkerShapes(t *testing.T) {
	basetest.Beside(t)
	bare := WaitSeatToken + "stories adversary 1 findings=0"
	const repair = WaitRepairToken + "p1"
	for _, c := range []struct {
		name, text, mode, class string
	}{
		{"last", "x\n" + bare + "\n", WaitCompleteFlag, WaitClassDelivered},
		{"last, no line end", "x\n" + bare, WaitCompleteFlag, WaitClassDelivered},
		{"trailing blanks", "x\n" + bare + "\n\n \t\n", WaitCompleteFlag, WaitClassDelivered},
		{"not last", bare + "\nx\n", WaitCompleteFlag, WaitClassUnfinished},
		{"no-break space below", "x\n" + bare + "\n\u00a0\n", WaitCompleteFlag, WaitClassUnfinished},
		{"open fence", "```\n" + bare + "\n", WaitCompleteFlag, WaitClassUnfinished},
		{"closed fence", "```\nx\n```\n" + bare + "\n", WaitCompleteFlag, WaitClassDelivered},
		{"shorter closer", "````\nx\n```\n" + bare + "\n", WaitCompleteFlag, WaitClassUnfinished},
		{"other fence character", "```\nx\n~~~\n" + bare + "\n", WaitCompleteFlag, WaitClassUnfinished},
		{"carriage return", "x\n" + bare + "\r\n", WaitCompleteFlag, WaitClassUnfinished},
		{"blank before", "x\n " + bare + "\n", WaitCompleteFlag, WaitClassUnfinished},
		{"tab for the space", "x\nseat-complete:\tstories adversary 1 findings=0\n", WaitCompleteFlag, WaitClassUnfinished},
		{"no-break space for the space", "x\nseat-complete:\u00a0stories adversary 1 findings=0\n", WaitCompleteFlag, WaitClassUnfinished},
		{"other letter case", "x\nSeat-complete: stories adversary 1 findings=0\n", WaitCompleteFlag, WaitClassUnfinished},
		{"a letter that only looks the same", "x\n\u0455eat-complete: stories adversary 1 findings=0\n", WaitCompleteFlag, WaitClassUnfinished},
		{"the long s", "x\n\u017feat-complete: stories adversary 1 findings=0\n", WaitCompleteFlag, WaitClassUnfinished},
		{"repair marker for a seat", "x\n" + repair + "\n", WaitCompleteFlag, WaitClassUnfinished},
		{"repair marker", "x\n" + repair + "\n", WaitCompleteRepairFlag, WaitClassDelivered},
		{"repair marker in an open fence", "~~~\n" + repair + "\n", WaitCompleteRepairFlag, WaitClassUnfinished},
		{"seat marker for a repair", "x\n" + bare + "\n", WaitCompleteRepairFlag, WaitClassUnfinished},
		{"two spaces in the repair marker", "x\nrepair-complete:  serial p1\n", WaitCompleteRepairFlag, WaitClassUnfinished},
	} {
		t.Run(c.name, func(t *testing.T) {
			w, _ := waitDeliverTestWorld(t)
			ask := waitDeliverTestAsk(t, w, waitOptions{Since: waitDeliverTestSince(900), Complete: c.mode == WaitCompleteFlag, CompleteRepair: c.mode == WaitCompleteRepairFlag})
			waitDeliverTestPut(t, w.Root+"/a.md", c.text, 600)
			j := waitJoinedOpen(w, ask, "a.md")
			waitDeliverTestPut(t, j.Base+waitJoinedSettleExt, seal.Sha([]byte(c.text))+" "+waitDeliverTestSince(181), 181)
			d := waitDeliverLook(w, ask, j)
			if d.Class != c.class || (d.Class == WaitClassUnfinished && d.Reason != waitDeliverUnfinished) {
				t.Errorf("%+v", d)
			}
		})
	}
}

func TestWaitDeliverSizeAndTime(t *testing.T) {
	w, _ := waitDeliverTestWorld(t)
	ask := waitDeliverTestAsk(t, w, waitOptions{Since: waitDeliverTestSince(100)})
	put := func(name, text string, ago int64) { waitDeliverTestPut(t, w.Root+"/"+name, text, ago) }
	put("fresh", "x", 99)
	put("equal", "x", 100)
	put("old", "x", 101)
	put("empty", "", 0)
	put("shut", "x", 0)
	if err := os.Chmod(w.Root+"/shut", 0); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(w.Root+"/dir", 0o755); err != nil {
		t.Fatal(err)
	}
	waitDeliverTestAge(t, w.Root+"/dir", 0)
	link := func(to, name string) {
		if err := os.Symlink(to, w.Root+"/"+name); err != nil {
			t.Fatal(err)
		}
	}
	link("old", "link-to-old")
	link("fresh", "old-link")
	touch := func(name string, ago int64) { // the link's own time
		at := time.Unix(waitDeliverTestNow-ago, 0).UTC().Format("200601021504.05")
		if out := w.Run(base.Cmd{Argv: []string{"touch", "-h", "-t", at, w.Root + "/" + name}, Env: []string{"TZ=UTC"}}); out.Exit != 0 || out.Err != nil {
			t.Fatalf("%v %s", out.Err, out.Stderr)
		}
	}
	link("fresh", "link")
	touch("old-link", 101)
	touch("link", 0)
	touch("link-to-old", 0)
	for name, want := range map[string]string{"fresh": "", "equal": "", "link": "", "old": waitDeliverUnchanged, "link-to-old": waitDeliverUnchanged,
		"old-link": waitDeliverUnchanged, "empty": waitDeliverAbsent, "missing": waitDeliverAbsent, "dir": waitDeliverUnreadable, "shut": waitDeliverUnreadable} {
		if name == "shut" && os.Getuid() == 0 {
			continue // that user can read every file
		}
		d := waitDeliverLook(w, ask, waitJoinedOpen(w, ask, name))
		if d.Reason != want || (d.Class == WaitClassDelivered) != (want == "") || (name == "dir" && !strings.Contains(d.Why, "no plain file")) {
			t.Errorf("%s: %+v", name, d)
		}
	}
}

func TestWaitJoinedArm(t *testing.T) {
	w, c := waitDeliverTestWorld(t)
	ask := waitDeliverTestAsk(t, w, waitOptions{})
	j := waitJoinedArm(w, ask, "a.md")
	if !j.First || waitDeliverTestRead(t, j.Base+waitJoinedSinceExt) != waitDeliverTestSince(0) {
		t.Errorf("%+v", j)
	}
	if want := waitCounterDir(w) + "/" + waitKey("", "a.md"); j.Base != want {
		t.Errorf("%s, not %s", j.Base, want)
	}
	// a later beat takes the stored instant up; a file written before it is not delivered
	c.Advance(50 * time.Second)
	waitDeliverTestPut(t, w.Root+"/a.md", "x", 1)
	j = waitJoinedArm(w, ask, "a.md")
	if d := waitDeliverPoll(w, ask, j); j.First || j.Instant.At != waitDeliverTestNow || d.Reason != waitDeliverUnchanged {
		t.Errorf("%+v %+v", j, d)
	}
	// an earlier instant is taken and stored, a later one is not
	early, later := ask, ask
	early.Since = waitJoinTime{At: waitDeliverTestNow - 1, Given: true}
	later.Since = waitJoinTime{At: waitDeliverTestNow + 9, Given: true}
	if j = waitJoinedArm(w, later, "a.md"); waitDeliverTestRead(t, j.Base+waitJoinedSinceExt) != waitDeliverTestSince(0) {
		t.Error("a later instant was stored")
	}
	j = waitJoinedArm(w, early, "a.md")
	if d := waitDeliverPoll(w, early, j); waitDeliverTestRead(t, j.Base+waitJoinedSinceExt) != waitDeliverTestSince(1) || d.Class != WaitClassDelivered {
		t.Errorf("%+v", d)
	}
	// the join another beat ended is still this one's
	if err := os.Remove(j.Base + waitJoinedSinceExt); err != nil {
		t.Fatal(err)
	}
	if d := waitDeliverPoll(w, early, j); d.Class != WaitClassDelivered || waitDeliverTestRead(t, j.Base+waitJoinedSinceExt) != "none" {
		t.Errorf("%+v", d)
	}
}

// The settle window over a file that is polled: opened, held, restarted by a change, closed with the marker.
func TestWaitDeliverPollSettle(t *testing.T) {
	w, c := waitDeliverTestWorld(t)
	ask := waitDeliverTestAsk(t, w, waitOptions{Complete: true})
	file := w.Root + "/a.md"
	j := waitJoinedArm(w, ask, "a.md")
	settle, revised := j.Base+waitJoinedSettleExt, j.Base+waitJoinedRevisedExt
	expect := func(step, class, record, count string) {
		t.Helper()
		if d := waitDeliverPoll(w, ask, j); d.Class != class {
			t.Errorf("%s: %+v", step, d)
		}
		if got := waitDeliverTestRead(t, settle); got != record {
			t.Errorf("%s: the settle record is %q, not %q", step, got, record)
		}
		if got := waitDeliverTestRead(t, revised); got != count {
			t.Errorf("%s: the count is %q, not %q", step, got, count)
		}
	}
	rec := func(text string, after int64) string {
		return seal.Sha([]byte(text)) + " " + strconv.FormatInt(waitDeliverTestNow+after, 10)
	}
	one, two := waitDeliverTestBare("1\n"), waitDeliverTestBare("2\n")
	expect("absent", WaitClassWaiting, "none", "none")
	waitDeliverTestPut(t, file, one, 0)
	expect("first seen", WaitClassUnsettled, rec(one, 0), "none")
	c.Advance(180 * time.Second)
	expect("the window", WaitClassUnsettled, rec(one, 0), "none")
	if err := os.Remove(settle); err != nil { // another beat ended its own join
		t.Fatal(err)
	}
	expect("record removed", WaitClassUnsettled, rec(one, 0), "none")
	waitDeliverTestPut(t, file, two, 0)
	expect("changed", WaitClassUnsettled, rec(two, 180), "1")
	waitDeliverTestPut(t, file, "2\n", 0)
	expect("marker gone", WaitClassUnfinished, "none", "2")
	expect("marker still gone", WaitClassUnfinished, "none", "2")
	waitDeliverTestPut(t, file, two, 0)
	expect("marked again", WaitClassUnsettled, rec(two, 180), "2")
	c.Advance(181 * time.Second)
	expect("one second past the window", WaitClassDelivered, rec(two, 180), "2")

	d := waitDeliverPoll(w, ask, j)
	waitJoinedConsume(w, j, d)
	for ext, want := range map[string]string{waitJoinedDeliveredExt: seal.Sha([]byte(two)), waitJoinedSinceExt: "none", waitJoinedSettleExt: "none", waitJoinedRevisedExt: "2"} {
		if got := waitDeliverTestRead(t, j.Base+ext); got != want {
			t.Errorf("consumed: %s is %q", ext, got)
		}
	}
	waitJoinedReset(w, ask, "a.md")
	for _, ext := range []string{waitJoinedDeliveredExt, waitJoinedRevisedExt} {
		if got := waitDeliverTestRead(t, j.Base+ext); got != "none" {
			t.Errorf("reset: %s is %q", ext, got)
		}
	}
	if c.Stderr() != "" {
		t.Error(c.Stderr())
	}
}

func TestWaitDeliverPollSealed(t *testing.T) {
	w, _ := waitDeliverTestWorld(t)
	ask := waitDeliverTestAsk(t, w, waitOptions{Complete: true})
	j := waitJoinedArm(w, ask, "a.md")
	sealed := waitDeliverTestSealed("1\n")
	for _, c := range []struct{ name, text, class, reason string }{
		{"sealed", sealed, WaitClassDelivered, ""},
		{"changed after it", "0" + sealed, WaitClassUnfinished, waitDeliverSealBroken},
		{"empty sha", strings.Replace(sealed, seal.Sha([]byte("1\n")), "", 1), WaitClassUnfinished, waitDeliverSealBroken},
	} {
		waitDeliverTestPut(t, w.Root+"/a.md", c.text, 0)
		waitDeliverTestPut(t, j.Base+waitJoinedSettleExt, seal.Sha([]byte(c.text))+" 1", 0)
		d := waitDeliverPoll(w, ask, j)
		if d.Class != c.class || d.Reason != c.reason || d.Hash != seal.Sha([]byte(c.text)) {
			t.Errorf("%s: %+v", c.name, d)
		}
		if waitDeliverTestRead(t, j.Base+waitJoinedSettleExt) != "none" || waitDeliverTestRead(t, j.Base+waitJoinedRevisedExt) != "none" {
			t.Errorf("%s: a seal needs no settle record and counts no change", c.name)
		}
	}
	waitJoinedConsume(w, j, waitDelivery{Class: WaitClassUnfinished, Hash: "h"})
	if waitDeliverTestRead(t, j.Base+waitJoinedDeliveredExt) != "none" {
		t.Error("a file that is not delivered was consumed")
	}
}

func TestWaitDeliverWindowIsTheCallers(t *testing.T) {
	w, c := waitDeliverTestWorld(t)
	text := waitDeliverTestBare("1\n")
	waitDeliverTestPut(t, w.Root+"/a.md", text, 0)
	for value, want := range map[string]string{"": WaitClassDelivered, "60": WaitClassDelivered, "200": WaitClassDelivered, "201": WaitClassUnsettled, "99999999999999999999": WaitClassUnsettled} {
		c.SetEnv(waitDeliverSettleEnv, value)
		ask := waitDeliverTestAsk(t, w, waitOptions{Complete: true, Since: waitDeliverTestSince(900)})
		j := waitJoinedOpen(w, ask, "a.md")
		waitDeliverTestPut(t, j.Base+waitJoinedSettleExt, seal.Sha([]byte(text))+" "+waitDeliverTestSince(201), 0)
		if d := waitDeliverLook(w, ask, j); d.Class != want {
			t.Errorf("%q: %+v", value, d)
		}
	}
}

func TestWaitDeliverHeaderCheck(t *testing.T) {
	w, c := waitDeliverTestWorld(t)
	one := func(s string) string { return strings.Replace(s, "findings=0", "findings=1", 1) }
	sound := one(waitDeliverTestSealed(mergeAdvHdrTestShard(t)))
	unsound := one(waitDeliverTestSealed(mergeAdvHdrTestShard(t, "findings_major: 1", "findings_major: 2")))
	ask := waitDeliverTestAsk(t, w, waitOptions{Complete: true, ShardHeader: WaitHeaderConvergence})
	j := waitJoinedArm(w, ask, "a.md")
	waitDeliverTestPut(t, w.Root+"/a.md", sound, 0)
	if d := waitDeliverPoll(w, ask, j); d.Class != WaitClassDelivered {
		t.Errorf("%+v", d)
	}
	waitDeliverTestPut(t, w.Root+"/a.md", unsound, 0)
	waitDeliverTestPut(t, j.Base+waitJoinedSettleExt, "h 1", 0)
	d := waitDeliverPoll(w, ask, j)
	if d.Class != WaitClassUnfinished || d.Reason != waitDeliverHeader || d.Why == "" {
		t.Errorf("%+v", d)
	}
	if waitDeliverTestRead(t, j.Base+waitJoinedSettleExt) != "h 1" {
		t.Error("a refused header touched the settle record")
	}
	// a check that could not run is no pass
	ask.Header = "both"
	waitDeliverTestPut(t, w.Root+"/a.md", sound, 0)
	if d := waitDeliverPoll(w, ask, j); d.Reason != waitDeliverHeader || d.Why == "" {
		t.Errorf("%+v", d)
	}
	ask.Header = ""
	waitDeliverTestPut(t, w.Root+"/a.md", unsound, 0)
	if d := waitDeliverPoll(w, ask, j); d.Class != WaitClassDelivered {
		t.Errorf("no header asked for: %+v", d)
	}
	if c.Stdout()+c.Stderr() != "" {
		t.Errorf("printed: %s%s", c.Stdout(), c.Stderr())
	}
}

// waitDeliverTestFS answers the nth read of one file with what the test says.
type waitDeliverTestFS struct {
	base.FS
	path  string
	reads int
	nth   int
	data  []byte
	err   error
}

func (f *waitDeliverTestFS) ReadFile(p string) ([]byte, error) {
	if p == f.path {
		if f.reads++; f.reads == f.nth {
			return f.data, f.err
		}
	}
	return f.FS.ReadFile(p)
}

func TestWaitDeliverMarkerAdmission(t *testing.T) {
	w, _ := waitDeliverTestWorld(t)
	shards := waitStateDir(w) + "/" + "planning-artifacts" + "/s1/shards/x"
	file := shards + "/1.md"
	text := waitDeliverTestBare("1\n")
	waitDeliverTestPut(t, file, text, 0)
	ask := waitDeliverTestAsk(t, w, waitOptions{Complete: true, Since: waitDeliverTestSince(900)})
	still := func(target string) *waitJoined {
		j := waitJoinedOpen(w, ask, target)
		waitDeliverTestPut(t, j.Base+waitJoinedSettleExt, seal.Sha([]byte(text))+" 1", 0)
		return j
	}
	if d := waitDeliverPoll(w, ask, still(file)); d.Class != WaitClassUnfinished || d.Reason != waitDeliverRefused || d.Why == "" {
		t.Errorf("no role file: %+v", d)
	}
	if got := waitDeliverTestRead(t, waitJoinedBase(ask, file)+waitJoinedSettleExt); got != "none" {
		t.Errorf("a refused marker keeps a settle record: %q", got)
	}
	// the same file by a name outside the sealed directory
	if err := os.Symlink(shards, w.Root+"/by"); err != nil {
		t.Fatal(err)
	}
	if d := waitDeliverLook(w, ask, still("by/1.md")); d.Reason != waitDeliverRefused {
		t.Errorf("through a link: %+v", d)
	}
	role := filepath.Dir(waitStateDir(w)) + "/core/team-roles/adversary.md"
	waitDeliverTestPut(t, role, "text older than the mark\n", 0)
	if d := waitDeliverLook(w, ask, still(file)); d.Class != WaitClassDelivered {
		t.Errorf("an open window: %+v", d)
	}
	if d := waitDeliverLook(w, ask, still("by/1.md")); d.Class != WaitClassDelivered {
		t.Errorf("an open window, through a link: %+v", d)
	}
	// the admission could not read the file: refused, not passed
	broken := w
	broken.FS = &waitDeliverTestFS{FS: w.FS, path: file, nth: 2, err: errors.New("no")}
	if d := waitDeliverLook(broken, ask, still(file)); d.Class != WaitClassUnfinished || d.Reason != waitDeliverRefused {
		t.Errorf("an admission that could not run: %+v", d)
	}
}

// The seal's ledger decides whether a sealed file changed after its last write. A row whose
// path no line can hold is not passed over: the file is not delivered.
func TestWaitDeliverSealRowWithANUL(t *testing.T) {
	for _, r := range []struct{ name, tail, class string }{
		{"the path as it is", "", WaitClassUnfinished},
		{"a NUL after the path", "\x00", WaitClassUnfinished},
	} {
		w, _ := waitDeliverTestWorld(t)
		file := waitStateDir(w) + "/" + "planning-artifacts" + "/s1/shards/x/1.md"
		waitDeliverTestPut(t, file, waitDeliverTestSealed("1\n"), 0)
		waitDeliverTestPut(t, record.ArtifactLedgerPath(w), string(record.ArtifactSealEncode(record.ArtifactSeal{
			TS: "2026-01-01T00:00:00Z", Path: strings.TrimPrefix(file, w.Root+"/") + r.tail, Actor: seal.ActorAgent,
			SHA256: seal.Sha([]byte("other bytes"))})), 0)
		ask := waitDeliverTestAsk(t, w, waitOptions{Complete: true, Since: waitDeliverTestSince(900)})
		if d := waitDeliverLook(w, ask, waitJoinedOpen(w, ask, file)); d.Class != r.class {
			t.Errorf("%s: %+v, want %s", r.name, d, r.class)
		}
	}
}

func TestWaitDeliverChangedWhileJudged(t *testing.T) {
	w, _ := waitDeliverTestWorld(t)
	waitDeliverTestPut(t, w.Root+"/a.md", waitDeliverTestSealed("1\n"), 0)
	ask := waitDeliverTestAsk(t, w, waitOptions{Complete: true, Since: waitDeliverTestSince(9)})
	j := waitJoinedOpen(w, ask, "a.md")
	real := w.FS
	w.FS = &waitDeliverTestFS{FS: real, path: "a.md", nth: 2, data: []byte("other\n")}
	if d := waitDeliverLook(w, ask, j); d.Class != WaitClassUnsettled {
		t.Errorf("%+v", d)
	}
	w.FS = &waitDeliverTestFS{FS: real, path: "a.md", nth: 3, data: []byte("other\n")}
	if d := waitDeliverLook(w, ask, j); d.Class != WaitClassDelivered {
		t.Errorf("%+v", d)
	}
}

// One name armed from two directories is two joins.
func TestWaitJoinedTwoDirectories(t *testing.T) {
	w, _ := waitDeliverTestWorld(t)
	in := func(dir string) base.World {
		x := w
		x.Cwd = w.Root + "/" + dir
		if err := os.MkdirAll(x.Cwd, 0o755); err != nil {
			t.Fatal(err)
		}
		x.FS = base.OSFS(x.Cwd)
		return x
	}
	a, b := in("a"), in("b")
	askA, askB := waitDeliverTestAsk(t, a, waitOptions{}), waitDeliverTestAsk(t, b, waitOptions{})
	ja := waitJoinedArm(a, askA, "1.md")
	if jb := waitJoinedOpen(b, askB, "1.md"); jb.Base == ja.Base || jb.Instant.Given {
		t.Errorf("%+v %+v", ja, jb)
	}
	if root := waitJoinedOpen(w, waitDeliverTestAsk(t, w, waitOptions{}), "a/1.md"); root.Base != ja.Base || !root.Instant.Given {
		t.Errorf("the same file from the root: %+v %+v", ja, root)
	}
}

// A record of an earlier round goes when a later one is armed; one written in this round stays.
func TestWaitJoinedRounds(t *testing.T) {
	w, _ := waitDeliverTestWorld(t)
	ask := waitDeliverTestAsk(t, w, waitOptions{Since: waitDeliverTestSince(100)})
	base := waitJoinedBase(ask, "a.md")
	for ago, want := range map[int64]string{101: "none", 100: "2"} {
		for _, ext := range []string{waitJoinedRevisedExt, waitJoinedDeliveredExt} {
			waitDeliverTestPut(t, base+ext, "2", ago)
			waitJoinedArm(w, ask, "a.md")
			if got := waitDeliverTestRead(t, base+ext); got != want {
				t.Errorf("%s written %d s ago: %q", ext, ago, got)
			}
		}
	}
}

// Bytes the header check refused, or could not judge, stay refused for a beat's process; a status asks afresh,
// and so does a beat once the bytes change, and after a pass.
func TestWaitDeliverHeaderStaysRefused(t *testing.T) {
	w, _ := waitDeliverTestWorld(t)
	sound := strings.Replace(waitDeliverTestSealed(mergeAdvHdrTestShard(t)), "findings=0", "findings=1", 1)
	waitDeliverTestPut(t, w.Root+"/a.md", sound, 0)
	ask := waitDeliverTestAsk(t, w, waitOptions{Complete: true})
	j := waitJoinedArm(w, ask, "a.md")
	poll := func(step, header, reason string) {
		t.Helper()
		ask.Header = header
		if d := waitDeliverPoll(w, ask, j); d.Reason != reason || (reason != "" && d.Why == "") {
			t.Errorf("%s: %+v", step, d)
		}
	}
	poll("could not run", "both", waitDeliverHeader)
	poll("it can run now", WaitHeaderConvergence, waitDeliverHeader)
	j = waitJoinedArm(w, ask, "a.md")
	poll("a pass", WaitHeaderConvergence, "")
	poll("a refusal", WaitHeaderElicitation, waitDeliverHeader)
	poll("the same bytes", WaitHeaderConvergence, waitDeliverHeader)
	if d := waitDeliverLook(w, ask, j); d.Class != WaitClassDelivered {
		t.Errorf("a status: %+v", d)
	}
	waitDeliverTestPut(t, w.Root+"/a.md", sound+"\n", 0)
	poll("other bytes", WaitHeaderConvergence, "")
	waitDeliverTestPut(t, w.Root+"/a.md", sound, 0)
	poll("the first bytes again", WaitHeaderConvergence, "")
}

func TestWaitDeliverMarkerStaysRefused(t *testing.T) {
	w, _ := waitDeliverTestWorld(t)
	file := waitStateDir(w) + "/" + "planning-artifacts" + "/s1/shards/x/1.md"
	text := waitDeliverTestBare("1\n")
	waitDeliverTestPut(t, file, text, 0)
	ask := waitDeliverTestAsk(t, w, waitOptions{Complete: true})
	j := waitJoinedArm(w, ask, file)
	poll := func(step string, w base.World, reason string) {
		t.Helper()
		if d := waitDeliverPoll(w, ask, j); d.Reason != reason {
			t.Errorf("%s: %+v", step, d)
		}
	}
	role := w.Root + "/core/team-roles/adversary.md"
	waitDeliverTestPut(t, role, "text older than the mark\n", 0)
	broken := w
	broken.FS = &waitDeliverTestFS{FS: w.FS, path: file, nth: 2, err: errors.New("no")}
	poll("could not run", broken, waitDeliverRefused)
	poll("it can run now", w, waitDeliverRefused)
	j = waitJoinedArm(w, ask, file)
	poll("a pass", w, waitDeliverUnsettled)
	if err := os.Remove(role); err != nil {
		t.Fatal(err)
	}
	poll("a refusal", w, waitDeliverRefused)
	waitDeliverTestPut(t, role, "text older than the mark\n", 0)
	poll("the same bytes", w, waitDeliverRefused)
	if d := waitDeliverLook(w, ask, j); d.Reason != waitDeliverUnsettled {
		t.Errorf("a status: %+v", d)
	}
	waitDeliverTestPut(t, file, text+"\n", 0)
	poll("other bytes", w, waitDeliverUnsettled)
}

// The count of changes stops at the largest number; it does not turn over to a small one.
func TestWaitDeliverReviseAtTheLargest(t *testing.T) {
	for was, want := range map[string]string{"": "1", "4": "5", "9223372036854775806": "9223372036854775807",
		"9223372036854775807": "9223372036854775807", "9223372036854775808": "9223372036854775807"} {
		w, _ := waitDeliverTestWorld(t)
		waitDeliverTestPut(t, w.Root+"/a.md", "x\n", 0)
		j := waitJoinedOpen(w, waitDeliverTestAsk(t, w, waitOptions{Complete: true, Since: waitDeliverTestSince(9)}), "a.md")
		path := j.Base + waitJoinedRevisedExt
		waitDeliverTestPut(t, path, was, 0)
		waitJoinedRevise(w, j)
		if got := waitJoinedRead(w, path); got != want {
			t.Errorf("after %q the count is %q, want %q", was, got, want)
		}
	}
}
