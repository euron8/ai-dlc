package state

import (
	"os"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

func TestRetroHold(t *testing.T) {
	basetest.Beside(t)
	set := func(s string) map[string]bool { return retroSet(strings.Fields(s)) }
	for _, c := range []struct{ name, changed, inHead, there, tracked, skip, onDisk, dirty string }{
		{"nothing", "a b", "a b", "", "", "", "", ""},
		{"new on the trunk, on disk", "a b a", "b", "a", "", "", "a", ""},
		{"new on the trunk, not on disk", "a", "", "", "", "", "", ""},
		{"changed here and there", "a b", "a b", "", "a c", "", "", "a"},
		{"changed here only", "b", "a b", "", "a", "", "", ""},
		{"the state directory is committed first", "st/a b", "st/a b", "", "st/a b", "st/", "", "b"},
		{"and is not on another branch", "st/a", "st/a", "", "st/a", "", "", "st/a"},
		{"a name that opens like it", "st-x", "st-x", "", "st-x", "st/", "", "st-x"},
		{"new, on disk and staged", "a", "", "a", "a", "", "a", ""},
		{"new, on disk, under the state directory", "st/a", "", "st/a", "", "st/", "st/a", ""},
	} {
		onDisk, dirty := retroHold(strings.Fields(c.changed), set(c.inHead), set(c.there), set(c.tracked), c.skip)
		if strings.Join(onDisk, " ") != c.onDisk || strings.Join(dirty, " ") != c.dirty {
			t.Errorf("%s: on disk %q dirty %q", c.name, onDisk, dirty)
		}
	}
}

var (
	openA, openB, openC = strings.Repeat("a", 40), strings.Repeat("b", 40), strings.Repeat("c", 40)
)

func TestRetroRecordRead(t *testing.T) {
	basetest.Beside(t)
	good := "12 " + openA + " " + openB
	for text, want := range map[string]retroRecordState{
		"": retroRecordNone, "\n\n": retroRecordNone, good: retroRecordGood, good + "\n": retroRecordGood, good + "\n\n": retroRecordGood,
		good + "\nprose\n": retroRecordLonger, "prose\n" + good: retroRecordBad, good + " ": retroRecordBad, good + "\r\n": retroRecordBad,
		"#" + good: retroRecordBad, strings.ToUpper(good): retroRecordBad, "12 " + openA: retroRecordBad, good + "\x00": retroRecordBad,
	} {
		m, state, _ := retroRecordRead(text)
		if state != want || state == retroRecordGood && m != (retroMerged{"12", openA, openB}) {
			t.Errorf("%q: %v %v", text, state, m)
		}
	}
}

func TestRetroGhPick(t *testing.T) {
	basetest.Beside(t)
	row := func(n, h, m string) string { return n + " " + h + " " + m + "\n" }
	for _, c := range []struct{ name, text, pick, others, why string }{
		{"one", row("1", openA, openB), "1", "", ""},
		{"one of two", row("1", openA, openB) + row("2", openA, openC), "1", "2", ""},
		{"none", "", "", "", "gh lists no merged PR from s"},
		{"another merge", row("1", openA, openC), "", "", "not exactly one"},
		{"two with one merge", row("1", openA, openB) + row("2", openC, openB), "", "", "not exactly one"},
		{"a row that is none", row("1", openA, openB) + "2 null null\n", "", "", "a row that is not"},
	} {
		pick, others, why := retroGhPick(c.text, "s", openB)
		o := ""
		for _, x := range others {
			o += x.pr
		}
		if (c.why == "") != (why == "") || !strings.Contains(why, c.why) || why == "" && (pick.pr != c.pick || o != c.others) {
			t.Errorf("%s: %v %q %q", c.name, pick, o, why)
		}
	}
	if got := retroSameTree([]string{"t9 new", "t2 mid", "t1 old"}, []string{"t1", "t2"}); got != "mid" {
		t.Errorf("the newest of two is %q", got)
	}
	if got := retroForkOf([]string{"c", "b", "a"}, retroSet([]string{"a", "b"})); got != "b" {
		t.Errorf("the fork is %q", got)
	}
}

// openKit is a project whose sprint branch `sprint` was merged by a squash, with HEAD on the branch.
type openKit struct {
	*retroKit
	head, squash, main string
}

// openMade has the trunk where the branch left it; openMadeAhead has a commit of its own on the trunk before the squash,
// so that no two trees are the same.
var openMade, openMadeAhead = retroPrepare(func(x *retroMaking) { openMake(x, false) }), retroPrepare(func(x *retroMaking) { openMake(x, true) })

func openMake(x *retroMaking, ahead bool) {
	x.put("a", "1\n")
	x.put(retroStateRel("log"), "one\n")
	x.put(retroStateRel("staged"), "one\n")
	x.commit("base")
	x.git("checkout", "-q", "-b", "sprint")
	x.put("work", "1\n")
	x.commit("work")
	x.git("checkout", "-q", "main")
	if ahead {
		x.put("ahead", "1\n")
		x.commit("ahead")
	}
	x.git("merge", "-q", "--squash", "sprint")
	x.git("commit", "-q", "-m", "squash")
	x.remote()
	x.git("reset", "-q", "--hard", "HEAD^") // local main lags behind
	x.git("checkout", "-q", "sprint")
}

func openNew(t *testing.T, ahead bool, why ...basetest.WhyChange) *openKit {
	t.Helper()
	made := openMade
	if ahead {
		made = openMadeAhead
	}
	k := retroFrom(t, made, why, basetest.In("deep"))
	at := strings.Fields(k.git("rev-parse", "sprint", "origin/main", "main"))
	return &openKit{retroKit: k, head: at[0], squash: at[1], main: at[2]}
}

func (x *openKit) record(more string) {
	x.put(deployMergeRel("7"), "12 "+x.head+" "+x.squash+"\n"+more)
	x.commit("the record")
}

func (x *openKit) open(label string, exit int, outcome string, prints ...string) string {
	x.t.Helper()
	out := x.want(label, exit, outcome, RetroOpen, []string{"sprint", "7"}, prints...)
	if exit != 2 && strings.Count(out, "CARRY: ") != 1 {
		x.t.Errorf("%s: not one CARRY line\n%s", label, out)
	}
	if got := x.git("rev-parse", "main"); got != x.main {
		x.t.Errorf("%s: local main moved", label)
	}
	return out
}

// underivable asks head, which the verb asks once the retro branch is cut, about the sprint branch as it is now, and expects
// no head for that reason.
func (x *openKit) underivable(label, reason string) {
	x.t.Helper()
	o := retroOpening{w: retroWorld(x.w), branch: "sprint", n: "7", retro: "ai-dlc/retro/sprint-7", trunk: x.squash}
	if head, from, why, err := o.head("sprint"); err != nil || head != "" || !strings.Contains(why, reason) {
		x.t.Errorf("%s: %q %q %q %v, want %q", label, head, from, why, err, reason)
	}
}

// retry goes back to the sprint branch and drops the retro branch.
func (x *openKit) retry() {
	x.t.Helper()
	x.git("checkout", "-q", "sprint")
	x.git("branch", "-q", "-D", "ai-dlc/retro/sprint-7")
}

// carried is the subjects of the commits on HEAD past the trunk, oldest first.
func (x *openKit) carried() string {
	x.t.Helper()
	if at := x.git("symbolic-ref", "--short", "HEAD"); at != "ai-dlc/retro/sprint-7" {
		x.t.Errorf("HEAD is %s", at)
	}
	return strings.ReplaceAll(x.git("log", "--reverse", "--format=%s", "origin/main..HEAD"), "\n", "|")
}

func TestRetroOpenByTree(t *testing.T) {
	basetest.Beside(t)
	x := openNew(t, false, basetest.BetweenRuns)
	x.open("nothing after the merge", 0, "none", "CARRY: none — no sprint commit follows PR head "+x.head)
	if got := x.carried(); got != "" {
		t.Errorf("carried %q", got)
	}
	x.git("checkout", "-q", "sprint")
	x.open("the branch is there already", 1, "landing", "checkout -b ai-dlc/retro/sprint-7 origin/main failed; HEAD is still sprint")
	x.git("branch", "-q", "-D", "ai-dlc/retro/sprint-7")
	x.put("late", "1\n")
	x.commit("late one")
	x.put("late", "2\n")
	x.commit("late two")
	x.open("two late commits", 0, "carried", "CARRY: 2 commit(s) past PR head "+x.head+" carried onto the retro branch")
	if got := x.carried(); got != "late one|late two" {
		t.Errorf("carried %q", got)
	}
}

func TestRetroOpenByRecord(t *testing.T) {
	basetest.Beside(t)
	x := openNew(t, true, basetest.BetweenRuns)
	run := x.w.Run
	gh := base.Out{Exit: 1}
	x.w.Run = func(c base.Cmd) base.Out {
		if c.Argv[0] == "gh" {
			return gh
		}
		return run(c)
	}
	x.underivable("no record and gh fails", "gh fallback: gh pr list exited non-zero")
	gh = base.Out{Err: os.ErrNotExist}
	x.underivable("no gh", "gh fallback: gh unavailable")
	gh = base.Out{Stdout: []byte("12 " + x.head + " " + x.squash + "\n")}
	x.underivable("gh names a merge that is not the fork", "not exactly one merged PR from sprint has merge commit ")
	x.record("")
	x.put("late", "1\n")
	x.commit("late")
	x.open("the record", 0, "carried", "CARRY: 2 commit(s) past PR head "+x.head+" (merged PR #12, from the sprint-merge record)")
	if got := x.carried(); got != "the record|late" {
		t.Errorf("carried %q", got)
	}
}

func TestRetroOpenRecordRefused(t *testing.T) {
	basetest.Beside(t)
	x := openNew(t, true, basetest.BetweenRuns)
	x.record("prose\n")
	x.open("a record with a line below", 1, "underivable", "the record has 2 lines", "`scripts/ai-dlc/go/ai-dlc deploy record-merge 7 12 "+x.head+" "+x.squash+"`")
	x.retry()
	x.put(deployMergeRel("7"), "12 "+x.head+" "+x.head+"\n")
	x.commit("another squash")
	x.underivable("a squash that is not on the trunk", "squash "+x.head+" of #12 is not on origin/main")
	x.put(deployMergeRel("7"), "12 "+openA+" "+x.squash+"\n")
	x.commit("another head")
	x.underivable("a head that is nowhere", "not local and not fetchable")
	x.put(deployMergeRel("7"), "12 "+x.squash+" "+x.squash+"\n")
	x.commit("a head of another line")
	x.underivable("a head that is not on the branch", "is not an ancestor of the sprint tip")

	x = openNew(t, true, basetest.OnlyThisTest)
	x.put(deployMergeRel("7")+"/x", "12\n")
	x.commit("a directory")
	x.underivable("a record that is a directory", "it is no file but a tree")

	x = openNew(t, true, basetest.OnlyThisTest)
	x.git("update-index", "--add", "--cacheinfo", "160000,"+openA+","+deployMergeRel("7"))
	x.git("commit", "-q", "-m", "a submodule")
	x.underivable("a record that is a submodule", "it is no file but a commit")
}

// The pull request GitHub names is taken when its head has the content of its merge commit.
func TestRetroOpenByGitHub(t *testing.T) {
	basetest.Beside(t)
	x := openNew(t, false, basetest.OnlyThisTest)
	// The trunk's merge commit is the sprint's own fork point: the branch went on from it.
	x.git("reset", "-q", "--hard", x.squash)
	x.put("late", "1\n")
	x.commit("late")
	run, rows := x.w.Run, "12 "+x.head+" "+x.squash+"\n"
	x.w.Run = func(c base.Cmd) base.Out {
		if c.Argv[0] == "gh" {
			return base.Out{Stdout: []byte(rows)}
		}
		return run(c)
	}
	x.open("from gh", 0, "carried", "CARRY: 1 commit(s) past PR head "+x.head+" (merged PR #12, from gh)")
	if got := x.carried(); got != "late" {
		t.Errorf("carried %q", got)
	}
	rows += "13 " + x.head + " " + openC + "\n"
	x.underivable("one that cannot be compared", "merged PR(s) #13 from sprint descend from #12")

	y := openNew(t, true, basetest.OnlyThisTest)
	y.git("reset", "-q", "--hard", y.squash)
	y.put("late", "1\n")
	y.commit("late")
	run = y.w.Run
	rows = "12 " + y.head + " " + y.squash + "\n"
	y.w.Run = func(c base.Cmd) base.Out {
		if c.Argv[0] == "gh" {
			return base.Out{Stdout: []byte(rows)}
		}
		return run(c)
	}
	y.underivable("a head without the merge's content", "differs from the tree of merge commit "+y.squash+" of #12")
}

func TestRetroOpenHeld(t *testing.T) {
	basetest.Beside(t)
	x := openNew(t, false, basetest.BetweenRuns)
	other := x.git("rev-parse", "origin/main")
	// The trunk gets a new file and a change to one the sprint branch holds, and to one of the state directory.
	x.git("checkout", "-q", "--detach", "origin/main")
	x.put("new", "trunk\n")
	x.put("a", "trunk\n")
	x.put(retroStateRel("log"), "one\ntrunk\n")
	x.commit("more")
	x.git("push", "-q", "origin", "HEAD:main")
	x.git("checkout", "-q", "sprint")
	was := x.git("rev-parse", "HEAD")
	x.put("a", "mine\n")
	still := func(label string) {
		t.Helper()
		if x.git("rev-parse", "HEAD") != was || x.git("branch", "--list", "ai-dlc/*") != "" || x.get("a") != "mine\n" {
			t.Errorf("%s: something moved", label)
		}
	}
	out := x.open("a dirty path", 1, "dirty", "CARRY: HARD_BLOCK dirty — ", "\nDIRTY a\n")
	if strings.Contains(out, "ON-DISK ") {
		t.Error(out)
	}
	still("dirty")
	x.put("new", "mine\n")
	x.open("a file where the trunk has a new one", 1, "on-disk", "CARRY: HARD_BLOCK on-disk — ", "\nON-DISK new\nDIRTY a\n")
	if still("on disk"); x.get("new") != "mine\n" {
		t.Error("the file was written over")
	}
	if err := os.Remove(x.w.Root + "/new"); err != nil {
		t.Fatal(err)
	}
	syncTestLink(t, x.w, "nowhere", "new")
	x.open("a link that leads nowhere", 1, "on-disk", "\nON-DISK new\n")
	if err := os.Remove(x.w.Root + "/new"); err != nil {
		t.Fatal(err)
	}
	x.git("checkout", "-q", "--", "a")
	// A change under the state directory on another HEAD is refused, and nothing is committed.
	x.git("checkout", "-q", "--detach")
	x.put(retroStateRel("log"), "one\nmine\n")
	x.open("the state directory on a detached HEAD", 1, "dirty", "\nDIRTY "+retroStateRel("log")+"\n")
	if x.git("rev-parse", "HEAD") != was || other == was {
		t.Error("a commit was made on another HEAD")
	}
}

func TestRetroOpenBookkeeping(t *testing.T) {
	basetest.Beside(t)
	x := openNew(t, false, basetest.OnlyThisTest)
	log, staged := retroStateRel("log"), retroStateRel("staged")
	x.put(staged, "one\nstaged\n")
	x.git("add", staged)
	x.put(staged, "one\n")
	x.put(log, "one\nmine\n")
	x.put(retroStateRel("untracked"), "x\n")
	x.put("a", "mine\n")
	out := x.open("the state directory's changes", 0, "carried", "CARRY: 1 commit(s) past PR head ")
	kept := x.git("rev-parse", "sprint")
	if !strings.HasPrefix(out, "BOOKKEEPING "+kept+" 2 path(s)\n") || x.carried() != "chore(s7): bookkeeping before retro carry" {
		t.Errorf("%s\ncarried %q", out, x.carried())
	}
	if got := x.git("show", "--name-only", "--format=", "sprint"); got != log+"\n"+staged {
		t.Errorf("the commit holds %q", got)
	}
	if x.get(log) != "one\nmine\n" || x.get(staged) != "one\nstaged\n" || x.get("a") != "mine\n" {
		t.Error("a file is not what was committed")
	}

	// A sprint that landed whole before that commit: exactly the commit is carried.
	y := openNew(t, false, basetest.OnlyThisTest)
	y.git("checkout", "-q", "-B", "sprint", "origin/main")
	y.put(log, "one\nmine\n")
	y.open("landed, then changed", 0, "carried", "CARRY: 1 commit(s) past PR head "+y.squash+" (the sprint tip before the bookkeeping commit")
	z := openNew(t, false, basetest.OnlyThisTest)
	z.git("checkout", "-q", "-B", "sprint", "origin/main")
	z.open("landed", 0, "none", "CARRY: none — the sprint tip is already on origin/main")
}

func TestRetroOpenConflict(t *testing.T) {
	basetest.Beside(t)
	x := openNew(t, false, basetest.OnlyThisTest)
	x.put("work", "late\n")
	x.commit("late")
	x.put("fine", "1\n")
	x.commit("fine")
	x.git("checkout", "-q", "--detach", "origin/main")
	x.put("work", "trunk\n")
	x.commit("trunk")
	x.git("push", "-q", "origin", "HEAD:main")
	x.git("checkout", "-q", "sprint")
	x.open("a commit that does not apply", 1, "conflict", "CARRY: HARD_BLOCK conflict — ")
	if got := x.carried(); got != "" || x.git("status", "--porcelain") != "" || x.get("work") != "trunk\n" {
		t.Errorf("the retro branch is not at origin/main: %q", got)
	}
}

func TestRetroOpenRefusals(t *testing.T) {
	basetest.Beside(t)
	x := openNew(t, false, basetest.BetweenRuns)
	x.want("no such branch", 1, "unresolved", RetroOpen, []string{"sprint-x", "7"}, "CARRY: HARD_BLOCK unresolved — ")
	x.retry()
	for name, args := range map[string][]string{"no sprint": {"sprint"}, "a word": {"sprint", "s7"}, "an option": {"--all", "7"}, "nothing": {"", "7"}} {
		x.want(name, 2, "", RetroOpen, args)
	}
	x.git("remote", "remove", "origin")
	x.want("no remote", 2, "", RetroOpen, []string{"sprint", "7"}, "git fetch: ")
	if x.git("branch", "--list", "ai-dlc/*") != "" {
		t.Error("a branch was cut")
	}
	k := retroFrom(t, retroOne, nil)
	k.w.Root += "/core"
	k.want("a root that is not git's top", 2, "", RetroOpen, []string{"sprint", "7"}, "is not the top of its git work tree")
}
