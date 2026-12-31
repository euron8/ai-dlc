package round

import (
	"math"
	"strings"
	"testing"

	"ai-dlc/internal/record"
	"ai-dlc/internal/seal"
)

func TestWaitBeatLimits(t *testing.T) {
	for _, r := range []struct {
		quantum, poll, margin, max string
		want                       waitBeatLimits
		bad                        string // the setting the refusal opens with; "" when a beat can run
	}{
		{"", "", "", "", waitBeatLimits{600, 10, 10, 6}, ""},
		{"700", "20", "30", "3", waitBeatLimits{700, 20, 30, 3}, ""},
		{"700", "20", "5", "03", waitBeatLimits{700, 20, 20, 3}, ""},
		{"2", "1", "0", "1", waitBeatLimits{2, 1, 1, 1}, ""},
		{"1", "", "", "", waitBeatLimits{600, 10, 10, 6}, waitBeatQuantumEnv + " is '1'"},
		{"0600", "", "", "", waitBeatLimits{600, 10, 10, 6}, waitBeatQuantumEnv + " is '0600'"},
		{"1000000000", "", "", "", waitBeatLimits{600, 10, 10, 6}, waitBeatQuantumEnv},
		{"", "0", "", "", waitBeatLimits{600, 10, 10, 6}, waitBeatPollEnv},
		{"", "0.5", "", "", waitBeatLimits{600, 10, 10, 6}, waitBeatPollEnv},
		{"", "", "x", "", waitBeatLimits{600, 10, 10, 6}, waitBeatMarginEnv},
		{"", "", "-1", "", waitBeatLimits{600, 10, 10, 6}, waitBeatMarginEnv},
		{"11", "10", "", "", waitBeatLimits{11, 10, 10, 6}, ""},
		{"10", "9", "", "", waitBeatLimits{10, 9, 10, 6}, "a beat of 10 s"},
		{"10", "10", "0", "", waitBeatLimits{10, 10, 10, 6}, "a beat of 10 s"},
	} {
		got, why := waitBeatLimitsOf(r.quantum, r.poll, r.margin, r.max)
		if got != r.want || (why == "") != (r.bad == "") || !strings.HasPrefix(why, r.bad) {
			t.Errorf("%q %q %q %q: %+v %q, want %+v %q", r.quantum, r.poll, r.margin, r.max, got, why, r.want, r.bad)
		}
	}
}

// No number, or one too large to be meant, gives the default; a number below the default does not.
func TestWaitBeatMax(t *testing.T) {
	for _, r := range []struct {
		setting string
		max     int
		ok      bool
	}{
		{"", 6, true}, {"1", 1, true}, {"01", 1, true}, {"999999999", 999999999, true},
		{"0", 6, false}, {"00", 6, false}, {"0000000000", 6, false}, {"-1", 6, false}, {"-0", 6, false}, {"+0", 6, false},
		{"abc", 6, true}, {"1.5", 6, true}, {" ", 6, true}, {"-", 6, true}, {"-x", 6, true}, {"99999999999999999999", 6, true}, {"-99999999999999999999", 6, false},
		{" 5", 6, false}, {"\n5", 6, false}, {"5 ", 6, false}, {"+5", 6, false}, {"0000000005", 6, false},
		{" 6", 6, true}, {"0000000006", 6, true}, {"+7", 6, true},
	} {
		if max, ok := waitBeatMax(r.setting); max != r.max || ok != r.ok {
			t.Errorf("%q: %d %v, want %d %v", r.setting, max, ok, r.max, r.ok)
		}
	}
}

func TestWaitBeatRecords(t *testing.T) {
	for text, want := range map[string]int{"": 0, "5": 5, "-1": 0, "5 ": 0, "x": 0, "99999999999999999999": math.MaxInt} {
		if got := waitBeatCount(text); got != want {
			t.Errorf("count %q: %d", text, got)
		}
	}
	for text, want := range map[string]bool{"": false, "6": false, " 6 \n7": false, "10": true, "06": true, "6 6": true, "x": true} {
		if got := waitBeatBoundMoved(text, 6); got != want {
			t.Errorf("bound %q: %v", text, got)
		}
	}
	for name, want := range map[string]bool{waitBeatFailedName("a-1", "123"): true, "failed-a-1234": false, "failed-a-0123": false, "failed-123": false, "failed--123": false, "123": false, ".failed-a-123": false} {
		if got := waitBeatFailedOf(name, "123"); got != want {
			t.Errorf("%q: %v", name, got)
		}
	}
}

func TestWaitBeatSweep(t *testing.T) {
	for _, r := range []struct {
		count, grants int
		moved, live   bool
		act           string
		byLive        bool
	}{
		{5, 0, false, false, waitBeatPending, false},
		{5, 6, true, true, waitBeatPending, false},
		{6, 0, false, false, waitBeatSpent, false},
		{6, 0, true, false, waitBeatGrant, false},
		{6, 5, true, true, waitBeatGrant, false},
		{6, 5, false, true, waitBeatGrant, true},
		{6, 6, true, true, waitBeatSpent, false},
		{7, 0, false, false, waitBeatSpent, false},
	} {
		if act, by := waitBeatSweep(r.count, r.grants, 6, r.moved, r.live); act != r.act || by != r.byLive {
			t.Errorf("%+v: %s %v", r, act, by)
		}
	}
}

// Every threshold at its value and one second or one beat inside it.
func TestWaitBeatStep(t *testing.T) {
	l := waitBeatLimits{Quantum: 600, Poll: 10, Reserve: 10, Max: 6}
	begin := waitBeatBegin(l, true, 1000)
	if begin.Deadline != 1590 {
		t.Fatalf("%+v", begin)
	}
	slept := begin
	slept.Charged = true
	unslept := slept
	unslept.Unslept = true
	plain := slept
	plain.Extends = false
	live := func(turn int64) waitLiveDispatch { return waitLiveDispatch{Class: waitLiveLive, Turn: turn} }
	ready := waitBeatSeen{Looked: true, Newest: true, Dispatch: live(1001), Counted: true, Count: 5}
	with := func(f func(s *waitBeatSeen)) waitBeatSeen { s := ready; f(&s); return s }
	for _, r := range []struct {
		name  string
		state waitBeatState
		seen  waitBeatSeen
		now   int64
		act   string
	}{
		{"first look", begin, waitBeatSeen{}, 1000, waitBeatCharge},
		{"first look over the whole length", begin, waitBeatSeen{}, 1590, waitBeatCharge},
		{"the same, and an agent ended", begin, waitBeatSeen{Ended: true}, 1590, waitBeatEarly},
		{"an extension", unslept, waitBeatSeen{}, 1010, waitBeatSleep},
		{"an extension its first look used up", unslept, ready, 1590, waitBeatSleep},
		{"an extension, and an agent ended", unslept, waitBeatSeen{Ended: true}, 1010, waitBeatEarly},
		{"an extension, and all is delivered", unslept, waitBeatSeen{Delivered: true}, 1010, waitBeatStop},
		{"later look", slept, waitBeatSeen{}, 1010, waitBeatSleep},
		{"delivered", begin, waitBeatSeen{Delivered: true}, 1000, waitBeatStop},
		{"delivered beside an end", slept, waitBeatSeen{Delivered: true, Ended: true}, 1010, waitBeatStop},
		{"an agent ended", slept, waitBeatSeen{Ended: true}, 1010, waitBeatEarly},
		{"an agent ended before the first sleep", begin, waitBeatSeen{Ended: true}, 1000, waitBeatEarly},
		{"one second before the deadline", plain, waitBeatSeen{}, 1589, waitBeatSleep},
		{"at the deadline", plain, waitBeatSeen{}, 1590, waitBeatStop},
		{"at the deadline beside an end", plain, waitBeatSeen{Ended: true}, 1590, waitBeatStop},
		{"one second before it, a repair wait", slept, waitBeatSeen{}, 1589, waitBeatSleep},
		{"at it, a repair wait", slept, waitBeatSeen{}, 1590, waitBeatLook},
		{"the agent took a turn", slept, ready, 1590, waitBeatExtend},
		{"its turn is the quantum's first second", slept, with(func(s *waitBeatSeen) { s.Dispatch = live(1000) }), 1590, waitBeatStop},
		{"it is only recent", slept, with(func(s *waitBeatSeen) { s.Dispatch.Class = waitLiveRecent }), 1590, waitBeatStop},
		{"it is stalled", slept, with(func(s *waitBeatSeen) { s.Dispatch.Class = waitLiveWedged }), 1590, waitBeatStop},
		{"a later beat may extend", slept, with(func(s *waitBeatSeen) { s.Newest = false }), 1590, waitBeatStop},
		{"the count is at its bound", slept, with(func(s *waitBeatSeen) { s.Count = 6 }), 1590, waitBeatStop},
		{"the count cannot be read", slept, with(func(s *waitBeatSeen) { s.Counted, s.Count = false, 0 }), 1590, waitBeatStop},
		{"another wait than a repair's", plain, ready, 1590, waitBeatStop},
	} {
		next, act := waitBeatStep(r.state, r.seen, r.now)
		if act != r.act {
			t.Errorf("%s: %s, want %s", r.name, act, r.act)
		}
		want := r.state
		switch r.act {
		case waitBeatCharge:
			want.Charged = true
		case waitBeatExtend:
			want.Start, want.Deadline, want.Unslept = 1590, 2190, true
		case waitBeatSleep:
			want.Unslept = false
		}
		if next != want {
			t.Errorf("%s: %+v, want %+v", r.name, next, want)
		}
	}
}

// A whole beat on written times: how many sleeps, how many charges, and never past the quantum.
func TestWaitBeatStepBeat(t *testing.T) {
	l := waitBeatLimits{Quantum: 600, Poll: 10, Reserve: 10, Max: 6}
	s, now, sleeps, charges, act := waitBeatBegin(l, false, 0), int64(0), 0, 0, ""
	for {
		if s, act = waitBeatStep(s, waitBeatSeen{}, now); act == waitBeatStop {
			break
		}
		if act == waitBeatCharge {
			charges++
		}
		sleeps++
		now += 10
	}
	if sleeps != 59 || charges != 1 || now > 600 {
		t.Errorf("%d sleeps, %d charges, %d s", sleeps, charges, now)
	}
}

func TestWaitBeatRowNames(t *testing.T) {
	table := func(rows ...string) record.InflightTable {
		return record.InflightParse([]byte("## " + record.InflightSection + "\n" + record.InflightHeader + "\n" + strings.Join(rows, "\n") + "\n"))
	}
	row := func(agent, path, status string) string { return agent + " | dev | " + path + " | t | " + status }
	for _, r := range []struct {
		name  string
		table record.InflightTable
		want  bool
	}{
		{"its row", table(row("a1", "`d/x.md`", "in-flight")), true},
		{"its row, in full", table(row("a1 dev", "/r/d/x.md", "in-flight")), true},
		{"another agent", table(row("a12", "d/x.md", "in-flight")), false},
		{"another path", table(row("a1", "x.md", "in-flight")), false},
		{"not in flight", table(row("a1", "d/x.md", "stopped")), false},
		{"other words after the status", table(row("a1", "d/x.md", "in-flight; late")), false},
		{"other letters", table(row("A1", "d/x.md", "in-flight")), false},
		{"its ended row above its open one", table(row("a1", "d/y.md", "stopped"), row("a1", "d/x.md", "in-flight")), true},
		{"no agent", table(row("", "d/x.md", "in-flight")), false},
		{"no path", table(row("a1", "", "in-flight")), false},
		{"no table", record.InflightTable{}, false},
	} {
		if got := waitBeatRowNames(r.table, "a1", "/r", waitBeatPlace("/r", "d/", "x.md")); got != r.want {
			t.Errorf("%s: %v", r.name, got)
		}
	}
}

func TestWaitBeatSeatBriefed(t *testing.T) {
	roots := []string{"/r", "/private/r"}
	row := func(role, mark, file string) *record.SpawnRow {
		return &record.SpawnRow{Role: role, Mark: mark, MarkFile: file}
	}
	for _, r := range []struct {
		name string
		row  *record.SpawnRow
		want bool
	}{
		{"named", row("remediator", "rendered", "d/x.md"), true},
		{"named from here", row("remediator", "rendered", "./d/x.md"), true},
		{"named in full", row("remediator", "rendered", "/private/r/d/x.md"), true},
		{"another tree", row("remediator", "rendered", "/other/d/x.md"), false},
		{"another role", row("dev", "rendered", "d/x.md"), false},
		{"not rendered", row("remediator", "typed", "d/x.md"), false},
		{"a way up", row("remediator", "rendered", "d/../d/x.md"), false},
		{"a placeholder", row("remediator", "rendered", "<file>"), false},
		{"no row", nil, false},
	} {
		if got := waitBeatSeatBriefed(r.row, "x.md", "d/", roots); got != r.want {
			t.Errorf("%s: %v", r.name, got)
		}
	}
	for target, want := range map[string]bool{"d/a-repair-p2.md": true, "a-repair-p2.md": true, "a-repair-p.md": false, "a-repair-p2x.md": false,
		"a-repair.md": false, "shards/a-repair-p2.md": false, "/x/shards/1/a-repair-p2.md": false} {
		if got := waitBeatSerialRecord(target, ""); got != want {
			t.Errorf("%s: %v", target, got)
		}
	}
	if waitBeatSerialRecord("a-repair-p2.md", "shards/1/") {
		t.Error("a part armed from inside its shard directory is no serial record")
	}
}

func TestWaitBeatAgain(t *testing.T) {
	o := waitOptions{Paths: []string{"a b.md", "it's.md", "c.md"}, Since: "7", Dispatch: []string{"a1"}, ProgressPaths: []string{"p"}, OwnJob: true}
	if got, want := waitBeatAgain(o, ""), WaitCommand(WaitVerb, "'a b.md'", `'it'\''s.md'`, "c.md", "--reset", "--since", "7", "--dispatch", "a1", "--progress-path", "p", "--own-job"); got != want {
		t.Errorf("%s\n%s", got, want)
	}
	o = waitOptions{Paths: []string{"c.md"}, Since: "7", Dispatch: []string{"a1"}, Complete: true, ShardHeader: "convergence"}
	if got, want := waitBeatAgain(o, "<id>"), WaitCommand(WaitVerb, "c.md", "--reset", "--dispatch", "<id>", "--complete", "--shard-header", "convergence"); got != want {
		t.Errorf("%s\n%s", got, want)
	}
}

// What a spent wait says for each state of the file crossed with each reading of its agent.
func TestWaitBeatOverLines(t *testing.T) {
	const bare = "Re-dispatch the teammate ONCE"
	files := []struct{ reason, line string }{
		{waitDeliverAbsent, "NON-DELIVERY x.md -- absent after 6 beats."},
		{waitDeliverUnfinished, "UNFINISHED x.md -- "},
		{waitDeliverUnsettled, "UNSETTLED x.md -- "},
		{waitDeliverUnchanged, "UNCHANGED x.md -- "},
		{waitDeliverSealBroken, "UNFINISHED x.md -- "},
		{waitDeliverRefused, "UNFINISHED x.md -- "},
		{waitDeliverHeader, "UNFINISHED x.md -- "},
		{waitDeliverUnreadable, "UNFINISHED x.md -- "},
	}
	agents := []struct{ class, line string }{
		{waitLiveNone, ""},
		{waitLiveLive, "  LIVE DISPATCH agent-a1 -- "},
		{waitLiveRecent, "  LIVE DISPATCH agent-a1 -- "},
		{waitLiveStopped, "  STOPPED DISPATCH agent-a1 -- "},
		{waitLiveWedged, "  STALLED DISPATCH agent-a1 -- "},
	}
	for _, f := range files {
		for _, a := range agents {
			for _, own := range []bool{false, true} {
				for _, finished := range []bool{false, true} {
					o := waitOptions{Paths: []string{"x.md"}, Complete: true, OwnJob: own}
					over := []waitBeatOver{{Target: "x.md", Delivery: waitDelivery{Reason: f.reason}, Working: true}}
					text := "\n" + strings.Join(waitBeatOverLines(waitDeliverAsk{Token: WaitSeatToken}, o, over, waitLiveDispatch{Class: a.class, Agent: "a1"}, finished, 6), "\n") + "\n"
					name := strings.Join([]string{f.reason, a.class}, ", ")
					absent := f.reason == waitDeliverAbsent
					if !strings.Contains(text, "\n"+f.line) || strings.Contains(text, "absent after") != absent {
						t.Errorf("%s: %s", name, text)
					}
					said := a.line != "" && (a.class != waitLiveStopped || absent)
					if a.line != "" && strings.Contains(text, "\n"+a.line) != said {
						t.Errorf("%s: the agent's lines: %s", name, text)
					}
					if got, want := strings.Contains(text, "OWN JOB: "), own && !said; got != want {
						t.Errorf("%s own %v: %s", name, own, text)
					}
					if got, want := strings.Contains(text, bare), absent && !said && !own && !finished; got != want {
						t.Errorf("%s own %v finished %v: the bare advice %v: %s", name, own, finished, got, text)
					}
					if got, want := strings.Contains(text, "all 6 extensions are spent"), a.class == waitLiveNone || a.class == waitLiveStopped; got != want {
						t.Errorf("%s: the note on extensions: %s", name, text)
					}
				}
			}
		}
	}
	// a wait that asks for no closing line: a file from before the join is still named as there
	text := strings.Join(waitBeatOverLines(waitDeliverAsk{}, waitOptions{Paths: []string{"x.md"}}, []waitBeatOver{{Target: "x.md", Delivery: waitDelivery{Reason: waitDeliverUnchanged}}},
		waitLiveDispatch{Class: waitLiveNone}, false, 6), "\n")
	if !strings.Contains(text, "UNCHANGED x.md") || !strings.Contains(text, bare) || strings.Contains(text, "absent after") ||
		!strings.Contains(text, waitBeatAgain(waitOptions{Paths: []string{"x.md"}}, "", WaitProgressPathFlag, "<its worktree>")) {
		t.Error(text)
	}
}

// waitBeatTestRepair is body closed by a serial repair's marker that binds it.
func waitBeatTestRepair(body string) string {
	return body + WaitRepairToken + "1 sha=" + seal.Sha([]byte(body)) + "\n"
}

func TestWaitBeatWordOddBytes(t *testing.T) {
	for in, want := range map[string]string{
		"a \x1b[2Jb'c\\d\n.md": `$'a \033[2Jb\047c\\d\012.md'`, "\xff7": `$'\3777'`, "a\u20286": `$'a\342\200\2506'`,
		"a\u00e9.md": "'a\u00e9.md'", "a b": "'a b'", "a.md": "a.md", "": "''",
	} {
		if got := waitBeatWord(in); got != want {
			t.Errorf("%q: %s, want %s", in, got, want)
		}
	}
}
