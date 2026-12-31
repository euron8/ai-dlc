package round

import (
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// joinAskMade is the project of joinAskTestSeats: a seat and its row committed at second 900, the rulebook at 1000.
var joinAskMade = basetest.Prepare(func(m *basetest.Making) error {
	w := m.World
	seats := record.OutputPath(w, joinSeatParty+"/s7")
	put := func(path, text string) error {
		if err := w.FS.Mkdir(path[:strings.LastIndexByte(path, '/')], 0o755); err != nil {
			return err
		}
		return w.FS.WriteFile(path, []byte(text), 0o644)
	}
	commit := func(at int) error {
		if err := joinSeatTestGit(w, at, "add", "-A"); err != nil {
			return err
		}
		return joinSeatTestGit(w, at, "commit", "-q", "--allow-empty", "-m", "x")
	}
	if err := put(seats+"/p-tea-1.md", "x"); err != nil {
		return err
	}
	if err := joinSeatTestDispatch(w, seats, "tea", "1/1", "", 900); err != nil {
		return err
	}
	if err := commit(900); err != nil {
		return err
	}
	if err := put(w.Root+"/"+joinSeatRulebook, "x\nThe "+joinSeatRowToken+".\n"); err != nil {
		return err
	}
	return commit(1000)
}, basetest.Installed())

// joinAskTestSeats is a scene whose one round is judged by git: its seat was added before the install.
func joinAskTestSeats(t *testing.T) *joinSeatScene {
	w, _, _ := joinAskMade.Copy(t)
	s := &joinSeatScene{t: t, w: w, seats: record.OutputPath(w, joinSeatParty+"/s7")}
	s.want("readable", []string{joinSeatSkipLegacy("p")}, nil, "")
	return s
}

func (s *joinSeatScene) faults(label string) {
	s.t.Helper()
	got := JoinSeatRound(s.w, "p", 7, "")
	if got.Fault == "" || !reflect.DeepEqual(got, JoinSeatAnswer{Fault: got.Fault}) {
		s.t.Errorf("%s: %+v", label, got)
	}
}

// A path the system will not look at is a fault, never a path with nothing at it.
func TestJoinSeatUnlooked(t *testing.T) {
	basetest.Beside(t)
	if os.Geteuid() == 0 {
		t.Skip("every directory can be searched")
	}
	s := joinAskTestSeats(t)
	for _, dir := range []string{
		s.w.Root + "/.claude/skills", // the rulebook lies below it
		s.seats,                      // listed, and no name in it can be looked at
		record.OutputPath(s.w, joinSeatParty),
	} {
		if err := os.Chmod(dir, 0o600); err != nil {
			t.Fatal(err)
		}
		s.faults(dir)
		if err := os.Chmod(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	loop := s.seats + "/p-dev-1.md"
	if err := os.Symlink(loop, loop); err != nil {
		t.Fatal(err)
	}
	s.faults("a seat file that is a link to itself")
	if err := os.Remove(loop); err != nil {
		t.Fatal(err)
	}
	s.want("looked at again", []string{joinSeatSkipLegacy("p")}, nil, "")
}

// A plain file on the way to a path, and a name nothing stands at, are nothing there.
func TestJoinStat(t *testing.T) {
	s := joinSeatTestScene(t)
	s.put(s.w.Root+"/f", "x")
	for _, p := range []string{"/f/a", "/f/a/b", "/f/", "/none", "/none/a"} {
		if _, there, err := record.JoinStat(s.w, s.w.Root+p); there || err != nil {
			t.Errorf("%s: %v %v", p, there, err)
		}
	}
	if st, there, err := record.JoinStat(s.w, s.w.Root+"/f"); !there || err != nil || !st.IsRegular {
		t.Errorf("a file: %v %v", there, err)
	}
	s.put(s.seats, "a file where the seat directory would be")
	s.want("no seat directory", []string{joinSeatSkipNone("p", s.seats)}, nil, "")
}

// Every git the round's date rests on must answer: one that starts and fails is a fault.
func TestJoinSeatGitFails(t *testing.T) {
	basetest.Beside(t)
	s := joinAskTestSeats(t)
	run := s.w.Run
	for _, word := range []string{"HEAD", "-S" + joinSeatRowToken, "--is-shallow-repository", "status", "--diff-filter=A"} {
		hit := 0
		s.w.Run = func(c base.Cmd) base.Out {
			if slices.Contains(c.Argv, word) {
				hit++
				return base.Out{Exit: 128, Stderr: []byte("fatal: no\n")}
			}
			return run(c)
		}
		s.faults(word)
		if hit == 0 {
			t.Errorf("%s: never asked", word)
		}
	}
	s.w.Run = run
	s.want("git answers again", []string{joinSeatSkipLegacy("p")}, nil, "")
}

// Git's own two answers that there is no history are a round that cannot be dated; a history git cannot read is
// a fault.
func TestJoinSeatGitHistory(t *testing.T) {
	basetest.Beside(t)
	s := joinSeatTestScene(t)
	s.seat("p-tea-1.md", "x")
	s.rulebook()
	undated := []string{joinSeatSkipInstall(s.w.Root, false)}
	if err := os.RemoveAll(s.w.Root + "/.git"); err != nil {
		t.Fatal(err)
	}
	s.want("no repository", undated, nil, "")
	env := s.w.Env
	s.w.Env = func(k string) string {
		if k == "GIT_DIR" {
			return "/none"
		}
		return env(k)
	}
	s.faults("the environment names a repository git cannot open")
	s.w.Env = env
	basetest.EmptyAtToChange(t, s.w, s.w.Root, basetest.BetweenRuns)
	s.want("no commit yet", undated, nil, "")
	s.commit(1000)
	s.want("committed", []string{joinSeatSkipLegacy("p")}, nil, "")
	head, err := s.w.FS.ReadFile(s.w.Root + "/.git/HEAD")
	if err != nil {
		t.Fatal(err)
	}
	ref := s.w.Root + "/.git/" + string(head[len("ref: "):len(head)-1])
	s.put(ref, "junk\n")
	s.faults("a branch git cannot read")
	s.put(s.w.Root+"/.git/HEAD", "junk\n")
	s.faults("a repository git does not know as one")
}

// joinTestIsDir is joinIsDir for a test that expects an answer.
func joinTestIsDir(w base.World, p string) bool {
	is, err := joinIsDir(w, p)
	return err == nil && is
}

// Nothing stands below a plain file; any other error is one. A name that is a link to itself is looked at as a name.
func TestJoinNotThere(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.World(t)
	joinPartTestPut(t, w, w.Root+"/f", "x")
	loop := w.Root + "/loop"
	if err := os.Symlink(loop, loop); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{w.Root + "/f/a/b", w.Root + "/none/a"} {
		if got, err := joinPhysical(w, p); got != p || err != nil {
			t.Errorf("%s: %s %v", p, got, err)
		}
	}
	if got, err := joinPhysical(w, "f/a/b"); got != "f/a/b" || err != nil {
		t.Errorf("from the working directory: %s %v", got, err)
	}
	if _, err := joinPhysical(w, loop+"/a"); err == nil {
		t.Error("below a link to itself: no error")
	}
	if _, _, err := record.JoinStat(w, loop); err == nil {
		t.Error("a link to itself, followed: no error")
	}
	if st, there, err := record.JoinLstat(w, loop); !there || err != nil || !st.IsLink {
		t.Errorf("a link to itself, not followed: %v %v", there, err)
	}
}

// Rows and lines that cannot be read, and a git answer that says no, each beside the neighbour that is no fault.
func TestJoinDamaged(t *testing.T) {
	basetest.Beside(t)
	seats := joinAskTestSeats(t)
	if err := seats.w.FS.Append(record.SpawnLedgerPath(seats.w), []byte("{\"role\":\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	seats.faults("a spawn row that is no JSON")

	s := joinTestNew(t)
	if res, _, errs := s.join(); res.Exit != 0 {
		t.Fatal(errs)
	}
	route, rec := record.JoinPartitionPath(s.dir), s.slot+"/stories-repair-p1.md"
	for _, c := range []struct {
		text string
		exit int
	}{{"", 0}, {record.JoinPartitionHeader + "\nserial\t2.md#F-9\t-\n", 0}, {record.JoinPartitionHeader + "\nserial\t2.md#F-9\n", 2}, {"junk\n", 2}} {
		joinPartTestPut(t, s.w, route, c.text)
		if res, _, errs := joinRecTestRun(s.w, s.c, JoinRecordEscalations, "--sprint", "7", rec); res.Exit != c.exit {
			t.Errorf("route %q: exit %d %s", c.text, res.Exit, errs)
		}
	}

	for _, c := range []struct {
		dir  string
		exit int
	}{{"none", 1}, {"f", 1}, {"loop", 2}} {
		s := joinDocTestNew(t)
		s.repaired()
		joinPartTestPut(t, s.w, s.w.Root+"/f", "x")
		if err := os.Symlink(s.w.Root+"/loop", s.w.Root+"/loop"); err != nil {
			t.Fatal(err)
		}
		res, _, errs := s.run("--document", s.doc, s.w.Root+"/"+c.dir+"/planning-artifacts/s7/shards/prd-repair-p1", "--since", s.one[0], "--until", s.one[1])
		if res.Exit != c.exit {
			t.Errorf("repair dir %s: exit %d %s", c.dir, res.Exit, errs)
		}
	}
}

// A commit that holds no memlog, after one that did, is no failure of git's; a tree in no repository has no floor
// and no round to commit.
func TestJoinGitAnswersNo(t *testing.T) {
	basetest.Beside(t)
	r := joinSpecTestCommittedToChange(t, basetest.OnlyThisTest)
	r.git("rm", "-q", "--cached", "--", joinSpecTestOwn)
	r.git("commit", "-q", "-m", "gone")
	r.want("taken out of the last commit", r.records("x"), "", 1, "1 uncorrected")
	if err := os.RemoveAll(r.w.Root + "/.git"); err != nil {
		t.Fatal(err)
	}
	r.want("no repository", r.records("x"), "skip", 0, "is not in a repository whose top is the project root")

	w, run := joinUnlookedScenes["second round"](t)
	if err := os.RemoveAll(w.Root + "/.git"); err != nil {
		t.Fatal(err)
	}
	if res := run(); res.Exit != 0 {
		t.Errorf("a second round in no repository: exit %d", res.Exit)
	}
	w, run = joinUnlookedScenes["second round"](t)
	joinPartTestPut(t, *w, w.Root+"/.git/HEAD", "junk\n")
	if res := run(); res.Exit != 2 {
		t.Errorf("a second round in a repository git cannot read: exit %d", res.Exit)
	}
}

// A sprint or a pass past what the program can hold is no round it can judge.
func TestJoinNumbersPastHolding(t *testing.T) {
	const far = "99999999999999999999"
	s := joinTestNew(t)
	joinPartTestPut(t, s.w, s.slot+"/shards/stories-repair-p"+far+"/1.md", joinPartTestGood)
	if res, _, errs := s.join("--pass", far); res.Exit != 2 {
		t.Errorf("a pass: exit %d %s", res.Exit, errs)
	}
	slot := record.OutputPath(s.w, "planning-artifacts/s"+far)
	joinPartTestPut(t, s.w, slot+"/shards/stories-repair-p1/1.md", joinPartTestGood)
	if res, _, errs := s.join("--sprint", far); res.Exit != 2 {
		t.Errorf("a sprint: exit %d %s", res.Exit, errs)
	}
}

// A second round whose state directory is a link into another repository: git is asked about the record there.
func TestJoinRoundCommitOtherRepository(t *testing.T) {
	basetest.Beside(t)
	for _, c := range []struct {
		label  string
		commit bool
		exit   int
	}{{"committed there", true, 0}, {"not committed there", false, 1}} {
		w, run := joinUnlookedScenes["second round"](t)
		other := *w
		other.Root = t.TempDir()
		state := record.OutputDir(*w)
		if err := os.Mkdir(other.Root+"/kept", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(state, other.Root+"/kept/state"); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(other.Root+"/kept/state", state); err != nil {
			t.Fatal(err)
		}
		if c.commit {
			basetest.EmptyAtToChange(t, other, other.Root, basetest.OnlyThisTest)
			(&joinSeatScene{t: t, w: other}).commit(1000)
		} else {
			basetest.EmptyAt(t, other, other.Root)
		}
		if res := run(); res.Exit != c.exit {
			t.Errorf("%s: exit %d, want %d", c.label, res.Exit, c.exit)
		}
	}
}

// Seat files outside the project's repository have no date there; a git that fails over them for another reason is a
// fault.
func TestJoinSeatOutside(t *testing.T) {
	basetest.Beside(t)
	s := joinAskTestSeats(t)
	inside := JoinSeatRound(s.w, "p", 7, record.OutputDir(s.w))
	if inside.Fault != "" || !reflect.DeepEqual(inside.Skips, []string{joinSeatSkipLegacy("p")}) {
		t.Errorf("inside: %+v", inside)
	}
	out := t.TempDir() + "/" + record.OutputName
	if err := os.Rename(record.OutputDir(s.w), out); err != nil {
		t.Fatal(err)
	}
	got := JoinSeatRound(s.w, "p", 7, out)
	if !reflect.DeepEqual(got, JoinSeatAnswer{Skips: []string{joinSeatSkipUndatable("p", 1)}}) {
		t.Errorf("outside: %+v", got)
	}

	beside := t.TempDir()
	if err := os.Rename(s.w.Root, beside+"/proj"); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(out, beside+"/"+record.OutputName); err != nil {
		t.Fatal(err)
	}
	moved := s.w
	moved.Root, moved.Cwd = beside+"/proj", beside+"/proj"
	if got = JoinSeatRound(moved, "p", 7, "../"+record.OutputName); !reflect.DeepEqual(got, JoinSeatAnswer{Skips: []string{joinSeatSkipUndatable("p", 1)}}) {
		t.Errorf("outside, by a step back: %+v", got)
	}
	// A neighbour whose name only starts as the project's does.
	next := beside + "/proj2/" + record.OutputName
	if err := os.Mkdir(beside+"/proj2", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(beside+"/"+record.OutputName, next); err != nil {
		t.Fatal(err)
	}
	if got = JoinSeatRound(moved, "p", 7, next); !reflect.DeepEqual(got, JoinSeatAnswer{Skips: []string{joinSeatSkipUndatable("p", 1)}}) {
		t.Errorf("outside, in a neighbour: %+v", got)
	}
	if err := os.Rename(next, out); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(beside+"/proj", s.w.Root); err != nil {
		t.Fatal(err)
	}

	run, state := s.w.Run, record.OutputDir(s.w)
	failing := func(words ...string) func(base.Cmd) base.Out {
		return func(c base.Cmd) base.Out {
			for _, word := range words {
				if slices.Contains(c.Argv, word) {
					return base.Out{Exit: 128, Stderr: []byte("fatal: no\n")}
				}
			}
			return run(c)
		}
	}
	s.w.Run = failing("status", "--show-toplevel")
	if got = JoinSeatRound(s.w, "p", 7, out); got.Fault == "" {
		t.Errorf("outside, and git does not name its top: %+v", got)
	}
	s.w.Run = failing("status")
	if err := os.Symlink(out, state); err != nil {
		t.Fatal(err)
	}
	if got = JoinSeatRound(s.w, "p", 7, state); got.Fault == "" {
		t.Errorf("a link in the repository, which git can ask through: %+v", got)
	}
	alias := t.TempDir() + "/alias"
	if err := os.Symlink(s.w.Root, alias); err != nil {
		t.Fatal(err)
	}
	if got = JoinSeatRound(s.w, "p", 7, alias+"/"+record.OutputName); got.Fault == "" {
		t.Errorf("a link in the repository, by another name of the root: %+v", got)
	}
	if err := os.Remove(state); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(out, state); err != nil {
		t.Fatal(err)
	}
	if got = JoinSeatRound(s.w, "p", 7, alias+"/"+record.OutputName); got.Fault == "" {
		t.Errorf("inside, by another name of the root: %+v", got)
	}
	if out, why := joinSeatOutside(s.w, alias); out || why != "" {
		t.Errorf("the top of the repository, by another name: %v %s", out, why)
	}
}

// A place that cannot be looked at is an error, and neither kept nor none.
func TestJoinLaneCopiesAt(t *testing.T) {
	basetest.Beside(t)
	s := joinDocTestNew(t)
	s.keep()
	at, err := JoinLaneCopiesAt(s.w, s.lane)
	if at != s.dir+"/sections" || err != nil {
		t.Fatalf("kept: %q %v", at, err)
	}
	f := &joinUnlookedFS{FS: s.w.FS, spell: func(p string) string { return p }}
	s.w.FS = f
	if _, err := JoinLaneCopiesAt(s.w, s.lane); err != nil || len(f.asked) == 0 {
		t.Fatalf("asked %q: %v", f.asked, err)
	}
	for _, q := range slices.Clone(f.asked) {
		f.fail = q
		if at, err := JoinLaneCopiesAt(s.w, s.lane); at != "" || err == nil {
			t.Errorf("%s: %q %v", q, at, err)
		}
	}
}
