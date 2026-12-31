package round

import (
	"fmt"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// joinSeatScene is a project with a seat directory of sprint 7; its install commit is at second 1000.
type joinSeatScene struct {
	t     *testing.T
	w     base.World
	seats string
}

func joinSeatTestScene(t *testing.T) *joinSeatScene {
	w, _ := basetest.World(t, basetest.Installed())
	return &joinSeatScene{t: t, w: w, seats: record.OutputPath(w, joinSeatParty+"/s7")}
}

// joinSeatTestSceneToChange is joinSeatTestScene for a test that then commits to the project.
func joinSeatTestSceneToChange(t *testing.T, why basetest.WhyChange) *joinSeatScene {
	w, _ := basetest.WorldToChange(t, why, basetest.Installed())
	return &joinSeatScene{t: t, w: w, seats: record.OutputPath(w, joinSeatParty+"/s7")}
}

func (s *joinSeatScene) put(path, text string) {
	s.t.Helper()
	if i := strings.LastIndexByte(path, '/'); i > 0 {
		if err := s.w.FS.Mkdir(path[:i], 0o755); err != nil {
			s.t.Fatal(err)
		}
	}
	if err := s.w.FS.WriteFile(path, []byte(text), 0o644); err != nil {
		s.t.Fatal(err)
	}
}

func (s *joinSeatScene) seat(name, text string) { s.t.Helper(); s.put(s.seats+"/"+name, text) }

func (s *joinSeatScene) rulebook() {
	s.t.Helper()
	s.put(s.w.Root+"/"+joinSeatRulebook, "x\nThe "+joinSeatRowToken+".\n")
}

func (s *joinSeatScene) git(at int, args ...string) {
	s.t.Helper()
	if err := joinSeatTestGit(s.w, at, args...); err != nil {
		s.t.Fatal(err)
	}
}

// joinSeatTestGit is one git command of the scene at a second of the epoch.
func joinSeatTestGit(w base.World, at int, args ...string) error {
	date := "@" + strconv.Itoa(at) + " +0000"
	o := w.Run(base.Cmd{Dir: w.Root, Env: []string{"GIT_COMMITTER_DATE=" + date, "GIT_AUTHOR_DATE=" + date},
		Argv: append([]string{"git", "-c", "user.name=t", "-c", "user.email=t@localhost", "-c", "commit.gpgsign=false"}, args...)})
	if o.Err != nil || o.Exit != 0 {
		return fmt.Errorf("git %v: %v %s", args, o.Err, o.Stderr)
	}
	return nil
}

func (s *joinSeatScene) commit(at int) {
	s.t.Helper()
	s.git(at, "add", "-A")
	s.git(at, "commit", "-q", "--allow-empty", "-m", "x")
}

// row adds one dispatch at a second of the epoch.
func (s *joinSeatScene) row(role, shard, file string, at int64) {
	s.t.Helper()
	if err := joinSeatTestDispatch(s.w, s.seats, role, shard, file, at); err != nil {
		s.t.Fatal(err)
	}
}

func joinSeatTestDispatch(w base.World, seats, role, shard, file string, at int64) error {
	sprint := int64(7)
	r := record.SpawnRow{TS: joinSeatTestStamp(at), Sprint: &sprint, Role: role, RoleContractCited: true, Shard: shard}
	if file != "" {
		r.MarkFile = seats + "/" + file
	}
	return record.SpawnAppend(w, r)
}

func joinSeatTestStamp(at int64) string {
	two := func(n int64) string { return string([]byte{byte('0' + n/10), byte('0' + n%10)}) }
	return "1970-01-01T" + two(at/3600) + ":" + two(at/60%60) + ":" + two(at%60) + "Z"
}

func (s *joinSeatScene) want(label string, skips, refusals []string, line string) {
	s.t.Helper()
	got := JoinSeatRound(s.w, "p", 7, "")
	if !reflect.DeepEqual(got, JoinSeatAnswer{Refusals: refusals, Skips: skips, Line: line}) {
		s.t.Errorf("%s: %+v", label, got)
	}
}

// Must-not 15, 46: before a round is judged the rulebook must carry the sentence and its install be datable, and
// no skip stands beside the positive line.
func TestJoinSeatRoundSkips(t *testing.T) {
	basetest.Beside(t)
	s := joinSeatTestSceneToChange(t, basetest.BetweenRuns)
	none := []string{joinSeatSkipNone("p", s.seats)}
	s.want("no directory", none, nil, "")
	s.seat("p-tea.md", "x")
	s.seat("p-tea-cross-1x.md", "x")
	s.seat("p-q-tea-1.md", "x")
	s.want("no sharded seat", none, nil, "")
	s.seat("p-tea-1.md", "x")
	s.row("tea", "1/1", "", 2000)
	s.want("no rulebook", []string{joinSeatSkipRulebook(s.w.Root + "/" + joinSeatRulebook)}, nil, "")
	s.rulebook()
	s.want("rulebook not committed", []string{joinSeatSkipInstall(s.w.Root, false)}, nil, "")
	s.commit(1000)
	s.want("joined", nil, nil, "SEAT-ROUND: p 1 seat(s) joined to rows")

	cut, _, _ := convShallowOlder.Copy(t)
	clone := cut.Root + "/shallow"
	s.w = cut
	s.w.Root = clone
	s.seats = record.OutputPath(s.w, joinSeatParty+"/s7")
	s.seat("p-tea-1.md", "x")
	s.row("tea", "1/1", "", 2000)
	s.want("shallow clone", []string{joinSeatSkipInstall(clone, true)}, nil, "")
}

// Must-not 15: how a round with no row at or after the install is dated.
func TestJoinSeatRoundEra(t *testing.T) {
	basetest.Beside(t)
	s := joinSeatTestSceneToChange(t, basetest.BetweenRuns)
	ledger := record.SpawnLedgerPath(s.w)
	miss := func(shard string) []string {
		return joinSeatRefusals([]joinSeatFinding{{Step: "p", File: "p-tea-1.md", Seat: "tea", Ord: "1", K: shard}}, nil, ledger, "7")
	}
	s.seat("p-tea-1.md", "x")
	s.commit(900)
	s.rulebook()
	s.seat("q-tea-1.md", "x")
	s.commit(1000)
	legacy := []string{joinSeatSkipLegacy("p")}
	s.want("added before", legacy, nil, "")
	if got := JoinSeatRound(s.w, "q", 7, ""); !reflect.DeepEqual(got, JoinSeatAnswer{Skips: []string{joinSeatSkipLegacy("q")}}) {
		t.Errorf("added by the install commit: %+v", got)
	}
	s.row("tea", "1/1", "", 900)
	s.want("added before, a row before", legacy, nil, "")
	s.seat("p-tea-1.md", "changed")
	s.want("not as committed", []string{joinSeatSkipUndatable("p", 1)}, nil, "")
	s.commit(1100)
	s.want("a committed change is no add", legacy, nil, "")

	s.seat("p-tea-cross.md", "x")
	s.want("never committed", []string{joinSeatSkipUndatable("p", 2)}, nil, "")
	s.commit(1200)
	got := JoinSeatRound(s.w, "p", 7, "")
	if len(got.Refusals) != 2 || got.Refusals[0] != miss("K")[0] || len(got.Skips) != 0 || got.Line != "" {
		t.Errorf("one added after: %+v", got)
	}
	s.row("tea", "1/1", "", 2000)
	s.row("tea", "", "p-tea-cross.md", 2000)
	s.want("rows after", nil, nil, "SEAT-ROUND: p 2 seat(s) joined to rows")

	if err := s.w.FS.Remove(ledger); err != nil {
		t.Fatal(err)
	}
	s.want("no ledger", nil, []string{joinSeatRefuseNoLedger(ledger)}, "")
	if got := JoinSeatRound(s.w, "q", 7, ""); len(got.Refusals) != 0 || len(got.Skips) != 1 {
		t.Errorf("no ledger and a legacy round: %+v", got)
	}
}

// A state directory is taken from the project root, its ledger with it.
func TestJoinSeatRoundStateDir(t *testing.T) {
	basetest.Beside(t)
	s := joinSeatTestSceneToChange(t, basetest.OnlyThisTest)
	s.rulebook()
	s.commit(1000)
	s.put("other/"+joinSeatParty+"/s7/p-tea-1.md", "x")
	s.put("other/spawn-ledger"+".jsonl", joinSeatTestRow("tea", "7", "1/1", "", joinSeatTestStamp(2000)))
	for _, dir := range []string{"other", "other/", s.w.Root + "/other"} {
		if got := JoinSeatRound(s.w, "p", 7, dir); got.Line != "SEAT-ROUND: p 1 seat(s) joined to rows" {
			t.Errorf("%q: %+v", dir, got)
		}
	}
	for _, step := range []string{"", "a/b", "*", "\u00e9"} {
		if got := JoinSeatRound(s.w, step, 7, ""); got.Fault == "" || len(got.Skips)+len(got.Refusals) != 0 {
			t.Errorf("step %q: %+v", step, got)
		}
	}
	if got := JoinSeatRound(s.w, "p", -1, ""); got.Fault == "" {
		t.Errorf("sprint -1: %+v", got)
	}
}

// A file that is there and cannot be read is a fault, never a pass and never a refusal.
func TestJoinSeatUnreadable(t *testing.T) {
	basetest.Beside(t)
	if os.Geteuid() == 0 {
		t.Skip("every file can be read")
	}
	s := joinSeatTestSceneToChange(t, basetest.OnlyThisTest)
	s.rulebook()
	s.seat("p-tea-1.md", "x")
	s.row("tea", "1/1", "", 2000)
	s.commit(1000)
	recs := []joinFile{{Name: "r", Data: []byte("- source: p-tea-1.md#1\n")}}
	for _, path := range []string{s.w.Root + "/" + joinSeatRulebook, record.SpawnLedgerPath(s.w), s.seats, s.seats + "/p-tea-1.md"} {
		st, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		mode := os.FileMode(0)
		if st.IsDir() {
			mode = 0o300
		}
		if err := os.Chmod(path, mode); err != nil {
			t.Fatal(err)
		}
		got := joinSeatCheck(s.w, s.seats, recs, false)
		if err := os.Chmod(path, st.Mode().Perm()); err != nil {
			t.Fatal(err)
		}
		if got.Fault == "" || len(got.Refusals)+len(got.Skips) != 0 {
			t.Errorf("%s: %+v", path, got)
		}
	}
	if got := joinSeatCheck(s.w, s.seats, recs, false); !reflect.DeepEqual(got, joinSeatReport{}) {
		t.Errorf("all readable: %+v", got)
	}
}

// Must-not 15, 36: the whole check, for a round's records and for one part.
func TestJoinSeatCheck(t *testing.T) {
	basetest.Beside(t)
	s := joinSeatTestSceneToChange(t, basetest.BetweenRuns)
	recs := []joinFile{{Name: "r", Data: []byte("- source: p-tea-1.md#1\n- source: q-tea-1.md#1\n")}}
	s.seat("p-tea-1.md", "x")
	s.seat("p-dev-1.md", "seat-complete: p dev 1 findings=0\n")
	unfinished := "seat file p-tea-1.md does not end in its 'seat-complete:' line while its step 'p' is in the marker era (p-dev-1.md); that seat had not finished, and a repair applying it applies unfinished findings"
	skip := joinSeatSkipRulebook(s.w.Root + "/" + joinSeatRulebook)
	if got := joinSeatCheck(s.w, s.seats, recs, false); !reflect.DeepEqual(got, joinSeatReport{Refusals: []string{unfinished}, Skips: []string{skip}}) {
		t.Errorf("round: %+v", got)
	}
	if got := joinSeatCheck(s.w, s.seats, recs, true); !reflect.DeepEqual(got, joinSeatReport{Warnings: []string{"WARN: the join will refuse: " + unfinished}, Skips: []string{"NOTE: " + skip}}) {
		t.Errorf("part: %+v", got)
	}
	s.rulebook()
	s.commit(1000)
	s.seat("p-pm-1.md", "x")
	s.commit(1100)
	s.row("tea", "1/1", "", 2000)
	s.row("dev", "1/1", "", 2000)
	got := joinSeatCheck(s.w, s.seats, recs, false)
	if len(got.Skips) != 0 || len(got.Refusals) != 2 || !strings.HasPrefix(got.Refusals[0], "seat file p-pm-1.md is a sharded party seat (pm, shard 1/1) with no role-bound row") || got.Refusals[1] != unfinished {
		t.Errorf("both checks: %+v", got)
	}
	if got := joinSeatCheck(s.w, s.seats, recs, true); len(got.Refusals) != 0 || len(got.Warnings) != 2 {
		t.Errorf("both checks, a part: %+v", got)
	}
	if got := joinSeatCheck(s.w, s.seats, []joinFile{{Name: "r", Data: []byte("- edit: x\n")}}, false); !reflect.DeepEqual(got, joinSeatReport{}) {
		t.Errorf("nothing cited: %+v", got)
	}
	if got := joinSeatCheck(s.w, s.w.Root, recs, false); got.Fault == "" {
		t.Errorf("no seat directory's name: %+v", got)
	}
}
