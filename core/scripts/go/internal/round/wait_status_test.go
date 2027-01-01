package round

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
	"ai-dlc/internal/seal"
)

// waitStatusTestFS fails the test at every call that would change a file.
type waitStatusTestFS struct {
	base.FS
	t *testing.T
}

func (f waitStatusTestFS) no(op, path string) error {
	f.t.Errorf("it called %s on %s", op, path)
	return fs.ErrPermission
}
func (f waitStatusTestFS) WriteFile(p string, _ []byte, _ uint32) error { return f.no("WriteFile", p) }
func (f waitStatusTestFS) Append(p string, _ []byte, _ uint32) error    { return f.no("Append", p) }
func (f waitStatusTestFS) Remove(p string) error                        { return f.no("Remove", p) }
func (f waitStatusTestFS) Mkdir(p string, _ uint32) error               { return f.no("Mkdir", p) }
func (f waitStatusTestFS) Rename(p, _ string) error                     { return f.no("Rename", p) }

func waitStatusTestTree(t *testing.T, root string) string {
	t.Helper()
	var b strings.Builder
	err := filepath.Walk(root, func(p string, st os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		var data []byte
		if st.Mode().IsRegular() {
			if data, err = os.ReadFile(p); err != nil {
				return err
			}
		}
		fmt.Fprintf(&b, "%s %v %v %s\n", p, st.Mode(), st.ModTime(), seal.Sha(data))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// waitStatusTestRun runs the verb in a World that can change nothing.
func waitStatusTestRun(t *testing.T, w base.World, args ...string) base.Result {
	t.Helper()
	before := waitStatusTestTree(t, w.Root)
	w.FS = waitStatusTestFS{w.FS, t}
	w.Run = func(c base.Cmd) base.Out { t.Errorf("it started %q", c.Argv); return base.Out{Exit: 1} }
	r := base.Call(w, WaitStatusVerb, args...)
	if waitStatusTestTree(t, w.Root) != before {
		t.Error("the tree changed")
	}
	return r
}

func TestWaitStatusClasses(t *testing.T) {
	w, _ := waitDeliverTestWorld(t)
	put := func(name, text string, ago int64) { waitDeliverTestPut(t, w.Root+"/"+name, text, ago) }
	put("done.md", waitDeliverTestSealed("1\n"), 5)
	put("open.md", "1\n", 5)
	put("bare.md", waitDeliverTestBare("1\n"), 5)
	put("broken.md", "0"+waitDeliverTestSealed("1\n"), 5)
	put("old.md", waitDeliverTestSealed("1\n"), 11)
	r := waitStatusTestRun(t, w, WaitCompleteFlag, WaitSinceFlag, waitDeliverTestSince(10), "done.md", "open.md", "bare.md", "broken.md", "old.md", "none.md")
	if r.Exit != 0 || !reflect.DeepEqual(r.Values, map[string]string{WaitValueDelivered: "done.md", WaitValueUnfinished: "open.md\nbroken.md",
		WaitValueUnsettled: "bare.md", WaitValueWaiting: "old.md\nnone.md"}) {
		t.Errorf("%d %q %s", r.Exit, r.Values, r.PrintedErr)
	}
	want := []string{"DELIVERED done.md", "UNFINISHED open.md --", "UNSETTLED bare.md --", "UNFINISHED broken.md --", "WAITING   old.md --", "WAITING   none.md --",
		waitLiveSeatsUnavailable(), "STATUS -- 1 delivered, 5 not."}
	lines := strings.Split(strings.TrimSuffix(string(r.Printed), "\n"), "\n")
	if len(lines) != len(want) {
		t.Fatalf("%q", lines)
	}
	for i := range want {
		if !strings.HasPrefix(lines[i], want[i]) {
			t.Errorf("%q, not %q", lines[i], want[i])
		}
	}
	if !strings.Contains(lines[3], tByEngine(tBriefEngine(w), WaitMarkVerb, "broken.md")) {
		t.Errorf("no command to mark it again: %s", lines[3])
	}
	// the silence of a shard's agent is a matter of the seats' join alone
	if r = waitStatusTestRun(t, w, WaitSinceFlag, waitDeliverTestSince(10), "none.md"); r.Values[WaitValueWaiting] != "none.md" || strings.Contains(string(r.Printed), waitLiveWordShards) {
		t.Errorf("without %s: %q %s", WaitCompleteFlag, r.Values, r.Printed)
	}
}

// With no join and no instant nothing is delivered, whatever is there; the counter directory is not made.
func TestWaitStatusNoJoin(t *testing.T) {
	w, _ := waitDeliverTestWorld(t)
	waitDeliverTestPut(t, w.Root+"/a.md", "x", 0)
	r := waitStatusTestRun(t, w, "a.md")
	if r.Values[WaitValueWaiting] != "a.md" || !strings.Contains(string(r.Printed), "no join armed") {
		t.Errorf("%q %s", r.Values, r.Printed)
	}
	if r = waitStatusTestRun(t, w, "none.md"); !strings.Contains(string(r.Printed), "no join armed") {
		t.Errorf("a missing file: %s", r.Printed)
	}
	if _, err := os.Stat(waitCounterDir(w)); !os.IsNotExist(err) {
		t.Errorf("the counter directory: %v", err)
	}
	waitJoinedArm(w, waitDeliverTestAsk(t, w, waitOptions{}), "a.md")
	if r = waitStatusTestRun(t, w, "a.md"); r.Values[WaitValueDelivered] != "a.md" {
		t.Errorf("armed: %q", r.Values)
	}
}

func TestWaitStatusRefused(t *testing.T) {
	w, _ := waitDeliverTestWorld(t)
	waitDeliverTestPut(t, w.Root+"/a.md", "x", 0)
	for _, args := range [][]string{{}, {""}, {"a.md", " "}, {"a.md", WaitResetFlag}, {"a.md", WaitSinceFlag, "soon"}, {"a.md", WaitCompleteFlag, WaitCompleteRepairFlag}} {
		r := waitStatusTestRun(t, w, args...)
		if r.Exit != 2 || !reflect.DeepEqual(r.Values, map[string]string{WaitValueRefused: waitStatusRefusedUsage}) || len(r.Printed) != 0 || len(r.PrintedErr) == 0 {
			t.Errorf("%q: %+v", args, r)
		}
	}
	// a caller that makes the options itself is held to the same rules
	for _, o := range []WaitStatusOptions{{Complete: true, CompleteRepair: true}, {ShardHeader: WaitHeaderConvergence}, {Complete: true, ShardHeader: "both"}, {Since: "soon"}, {Dispatch: []string{""}}} {
		if s, err := WaitStatusOf(w, o, []string{"a.md"}); err == nil || len(s.Lines) != 0 {
			t.Errorf("%+v: %+v", o, s)
		}
	}
	if _, err := WaitStatusOf(w, WaitStatusOptions{}, []string{"a.md", "\t"}); err == nil {
		t.Error("a blank path was taken")
	}
	if s, err := WaitStatusOf(w, WaitStatusOptions{Since: "0"}, []string{"a.md"}); err != nil || s.Paths[0].Class != WaitClassDelivered {
		t.Errorf("the twin: %+v %v", s, err)
	}
}

// A path a beat consumed: its join is gone, and it is still not one that was never joined.
func TestWaitStatusConsumed(t *testing.T) {
	w, _ := waitDeliverTestWorld(t)
	text := waitDeliverTestBare("1\n")
	waitDeliverTestPut(t, w.Root+"/a.md", text, 50)
	ask := waitDeliverTestAsk(t, w, waitOptions{Complete: true})
	record := waitJoinedBase(ask, "a.md") + waitJoinedDeliveredExt
	revised := waitJoinedBase(ask, "a.md") + waitJoinedRevisedExt
	hash := seal.Sha([]byte(text))
	class := func(o WaitStatusOptions) string {
		t.Helper()
		s, err := WaitStatusOf(w, o, []string{"a.md"})
		if err != nil {
			t.Fatal(err)
		}
		return s.Paths[0].Class + " " + s.Paths[0].Lines[0]
	}
	waitDeliverTestPut(t, record, hash, 40)
	if got := class(WaitStatusOptions{Complete: true}); !strings.HasPrefix(got, "delivered DELIVERED a.md -- consumed") {
		t.Error(got)
	}
	waitDeliverTestPut(t, record, hash+"\n", 40)
	if got := class(WaitStatusOptions{Complete: true, Since: waitDeliverTestSince(50)}); !strings.HasPrefix(got, "delivered") {
		t.Error(got)
	}
	// a round that began after the record was written does not inherit it
	if got := class(WaitStatusOptions{Complete: true, Since: waitDeliverTestSince(39)}); !strings.HasPrefix(got, "waiting") {
		t.Error(got)
	}
	// nor one that began after the file was
	if got := class(WaitStatusOptions{Complete: true, Since: waitDeliverTestSince(45)}); !strings.HasPrefix(got, "waiting") {
		t.Error(got)
	}
	// the record answers for the wait and the window, not for the closing line
	if got := class(WaitStatusOptions{CompleteRepair: true}); !strings.HasPrefix(got, "unfinished") {
		t.Error(got)
	}
	waitDeliverTestPut(t, record, seal.Sha([]byte("other")), 40)
	if got := class(WaitStatusOptions{Complete: true}); !strings.HasPrefix(got, "waiting") {
		t.Error(got)
	}
	for ago, want := range map[int64]int{40: 2, 51: 1} {
		waitDeliverTestPut(t, revised, "3", ago)
		s, err := WaitStatusOf(w, WaitStatusOptions{Since: waitDeliverTestSince(50)}, []string{"a.md"})
		if err != nil || len(s.Paths[0].Lines) != want {
			t.Errorf("counted %d s ago: %q %v", ago, s.Paths[0].Lines, err)
		} else if want == 2 && !strings.HasPrefix(s.Paths[0].Lines[1], "REVISED-AFTER-MARKER 3 a.md --") {
			t.Error(s.Paths[0].Lines[1])
		}
	}
}

// The status and the beat's own look give one answer, before the window has passed and after it.
func TestWaitStatusSettle(t *testing.T) {
	w, c := waitDeliverTestWorld(t)
	waitDeliverTestPut(t, w.Root+"/a.md", waitDeliverTestBare("1\n"), 0)
	ask := waitDeliverTestAsk(t, w, waitOptions{Complete: true})
	j := waitJoinedArm(w, ask, "a.md")
	waitDeliverPoll(w, ask, j)
	c.SetNow(basetest.Start.Add(180e9))
	if r := waitStatusTestRun(t, w, WaitCompleteFlag, "a.md"); r.Values[WaitValueUnsettled] != "a.md" {
		t.Errorf("%q", r.Values)
	}
	c.SetNow(basetest.Start.Add(181e9))
	if r := waitStatusTestRun(t, w, WaitCompleteFlag, "a.md"); r.Values[WaitValueDelivered] != "a.md" {
		t.Errorf("%q", r.Values)
	}
}

func TestWaitStatusDispatch(t *testing.T) {
	w, _ := waitDeliverTestWorld(t)
	if _, refusal := waitDispatchResolve(w, []string{"toolu_none"}, new(string)); strings.Contains(refusal, "not built yet") {
		s, err := WaitStatusOf(w, WaitStatusOptions{Dispatch: []string{"toolu_none"}}, []string{"a.md"})
		if err == nil || len(s.Lines) != 0 {
			t.Errorf("a dispatch that is not answered for: %+v", s)
		}
		t.Skip(refusal)
	}
	waitDeliverTestPut(t, record.SpawnLedgerPath(w), `{"v":1,"ts":"2030-01-02T03:03:05Z","role":"dev","tool_use_id":"toolu_first"}`+"\n"+
		`{"v":1,"ts":"2030-01-02T03:03:15Z","role":"dev","tool_use_id":"toolu_second"}`+"\n", 0)
	waitDeliverTestPut(t, w.Root+"/a.md", "x", 60)
	both := []string{WaitDispatchFlag, "toolu_second", WaitDispatchFlag, "toolu_first", "a.md"}
	if r := waitStatusTestRun(t, w, both...); r.Values[WaitValueDelivered] != "a.md" {
		t.Errorf("%q %s", r.Values, r.PrintedErr)
	}
	if r := waitStatusTestRun(t, w, WaitDispatchFlag, "toolu_first", "none.md"); r.Values[WaitValueWaiting] != "none.md" || strings.Contains(string(r.Printed), waitLiveWordShards) {
		t.Errorf("a dispatch without %s: %q %s", WaitCompleteFlag, r.Values, r.Printed)
	}
	if r := waitStatusTestRun(t, w, append([]string{WaitSinceFlag, waitDeliverTestSince(60)}, both...)...); r.Exit != 0 {
		t.Errorf("an equal instant: %s", r.PrintedErr)
	}
	if r := waitStatusTestRun(t, w, append([]string{WaitSinceFlag, waitDeliverTestSince(59)}, both...)...); r.Exit != 2 || r.Values[WaitValueRefused] != waitStatusRefusedSince ||
		!strings.Contains(string(r.PrintedErr), "is 1 s after the earliest dispatch it joins") ||
		!strings.Contains(string(r.PrintedErr), "leave "+WaitSinceFlag+" out: "+WaitDispatchFlag+" alone sets the join to the dispatch.") ||
		!strings.Contains(string(r.PrintedErr), "leave "+WaitDispatchFlag+" out and give "+WaitSinceFlag+" the time read just before the message.") {
		t.Errorf("a later instant: %+v %s", r, r.PrintedErr)
	}
	if r := waitStatusTestRun(t, w, WaitDispatchFlag, "toolu_none", "a.md"); r.Exit != 2 || r.Values[WaitValueRefused] != waitStatusRefusedDispatch {
		t.Errorf("an id of no dispatch: %+v", r)
	}
}
