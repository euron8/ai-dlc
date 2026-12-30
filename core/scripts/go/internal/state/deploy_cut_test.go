package state

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

func cutCommits(keys string) (out []deployCommit) {
	for i, k := range strings.Fields(keys) {
		out = append(out, deployCommit{k + string(rune('0'+i)), k})
	}
	return out
}

func TestDeployCompare(t *testing.T) {
	basetest.Beside(t)
	for _, c := range []struct {
		want, got string
		stands    deployStanding
		more      string
	}{
		{"a b c", "a b c", deployWhole, ""},
		{"a b c", "a b", deployPart, ""},
		{"a b c", "", deployPart, ""},
		{"a b c", "a b c x", deployOther, "x3"},
		{"a b c", "a c", deployOther, "c1"},
		{"a b c", "x a b c", deployOther, "x0 a1 b2 c3"},
		{"a b c", "b a c", deployOther, "b0 a1 c2"},
		{"k k", "k", deployPart, ""},
		{"k k", "k k", deployWhole, ""},
		{"k", "k k", deployOther, "k1"},
		{"", "", deployWhole, ""},
		{"", "x", deployOther, "x0"},
	} {
		if stands, more := deployCompare(cutCommits(c.want), cutCommits(c.got)); stands != c.stands || strings.Join(more, " ") != c.more {
			t.Errorf("%q on %q: %d %q", c.want, c.got, stands, more)
		}
	}
}

func TestDeployCutNames(t *testing.T) {
	basetest.Beside(t)
	for _, c := range []struct{ recorded, taken, want string }{
		{"work/seven", "main", "work/seven"},
		{"work/seven", "main work/seven", "ai-dlc/sprint-7"},
		{"", "main", "ai-dlc/sprint-7"},
		{"main", "", "ai-dlc/sprint-7"},
		{nextBranch, "", "ai-dlc/sprint-7"},
		{"", "ai-dlc/sprint-7", "ai-dlc/sprint-7-back"},
		{"", "ai-dlc/sprint-7 ai-dlc/sprint-7-back", "ai-dlc/sprint-7-back-2"},
	} {
		if got := deployReturnName("7", c.recorded, strings.Fields(c.taken)); got != c.want {
			t.Errorf("%+v: %s", c, got)
		}
	}
	for p, want := range map[string]string{
		"_bmad-output/specs/s8/one/.memlog.md":                            "_bmad-output/specs/s7/one/.memlog.md",
		"_bmad-output/planning-artifacts/s8/architecture-spine/A.md":      "_bmad-output/planning-artifacts/s7/architecture-spine/A.md",
		"_bmad-output/planning-artifacts/s8/architecture-spine-lint.json": "",
		"_bmad-output/planning-artifacts/s8/stories/story-1.md":           "",
		"_bmad-output/specs/s80/one/SPEC.md":                              "",
	} {
		if got := deployCopiedFrom("7", p); got != want {
			t.Errorf("%s: a copy of %q", p, got)
		}
	}
}

// whyIf is the word of a case that changes the repository itself, and none for one that leaves that to the program.
func whyIf(changes bool) []basetest.WhyChange {
	if changes {
		return []basetest.WhyChange{basetest.OnlyThisTest}
	}
	return nil
}

func TestDeployBest(t *testing.T) {
	basetest.Beside(t)
	const own = "ai-dlc/sprint-7"
	for _, c := range []struct{ recorded, head, list, want string }{
		{"", "", "a b", "a b"},
		{"", "b", "a b", "b"},
		{"b", "", "a b", "b"},
		{"b", "a", "a b", "b"},
		{"", "a", "a " + own, own},
		{"gone", "main", "a " + own, own},
		{nextBranch, "a", "a " + own, "a"},
		{nextBranch, nextBranch, "a " + own, own + " a"},
		{nextBranch, "", "", ""},
	} {
		var list []deployHolder
		for _, name := range strings.Fields(c.list) {
			list = append(list, deployHolder{name: name})
		}
		var got []string
		for _, h := range deployBest("7", c.recorded, c.head, list) {
			got = append(got, h.name)
		}
		if strings.Join(got, " ") != c.want {
			t.Errorf("%+v: %q", c, got)
		}
	}
}

// onNext is the subjects of the commits of the next sprint's branch past the trunk, oldest first.
func (x *routeKit) onNext() string {
	x.t.Helper()
	return strings.ReplaceAll(x.git("log", "--reverse", "--format=%s", "origin/main.."+nextBranch), "\n", "|")
}

func (x *routeKit) onBranch() string { x.t.Helper(); return x.git("rev-parse", "--abbrev-ref", "HEAD") }

// refs is every branch with its commit, and what HEAD is.
func (x *routeKit) refs() string {
	x.t.Helper()
	return x.onBranch() + "\n" + x.git("for-each-ref", "refs/heads")
}

// moveTrunk gives the trunk a commit.
func (x *routeKit) moveTrunk(files map[string]string) {
	x.t.Helper()
	x.rev = x.squash() // named by its place until now
	was := x.onBranch()
	x.git("checkout", "-q", "--detach", "origin/main")
	for rel, text := range files {
		x.put(rel, text)
		x.git("add", rel)
	}
	x.git("commit", "-q", "-m", "more trunk")
	x.git("push", "-q", "origin", "HEAD:main")
	x.git("checkout", "-q", was)
}

var cutTyped = regexp.MustCompile("`([^`]+)`")

// typed runs, in a project, every command that a text quotes: git's own, and verbs of this program.
func (x *routeKit) typed(text string) {
	x.t.Helper()
	verbs := map[string]func(base.World, []string) base.Result{
		DeployRecordMergeVerb: DeployRecordMerge, DeployUnrouteVerb: DeployUnroute, DeployRouteVerb: DeployRoute}
	n := 0
	for _, m := range cutTyped.FindAllStringSubmatch(text, -1) {
		n++
		if words, ok := strings.CutPrefix(strings.TrimPrefix(m[1], "scripts/ai-dlc/go/"), "ai-dlc "); ok {
			known := false
			for verb, run := range verbs {
				if rest, ok := strings.CutPrefix(words, verb+" "); ok {
					known = true
					x.must(run, strings.Fields(strings.ReplaceAll(rest, "<DP id of the checkpoint>", "DP-7-2"))...)
				}
			}
			if !known {
				x.t.Fatalf("nothing types %q", m[1])
			}
			continue
		}
		words, ok := strings.CutPrefix(m[1], "git ")
		if !ok {
			x.t.Fatalf("nothing types %q", m[1])
		}
		x.git(strings.Fields(words)...)
	}
	if n == 0 {
		x.t.Fatalf("no command in %q", text)
	}
}

// preflight fails unless the session check finds the snapshot's branch checked out.
func (x *routeKit) preflight(label string, exit int) {
	x.t.Helper()
	for _, step := range []string{deployStep, deployNextStep} {
		x.put(record.OutputName+"/../core/skills/ai-dlc/steps/"+step, "# a step\n")
	}
	r := retroCall(x.w, SessionPreflight, "--today", "2030-01-02")
	if out := string(r.Printed) + string(r.PrintedErr); r.Exit != exit || strings.Contains(out, "check 5") {
		x.t.Errorf("%s: preflight exit %d\n%s", label, r.Exit, out)
	}
}

// The next sprint's branch stands on the trunk with every commit made after the merge, the open changes of the pipeline's files and the copies in it.
func TestDeployRouteCuts(t *testing.T) {
	basetest.Beside(t)
	x := nextBeside(t, basetest.OnlyThisTest)
	tracked, answers := retroStateRel("log"), "docs/escalations/answers.md"
	x.put(tracked, "1\n")
	x.put(answers, "1\n")
	older := retroStateRel("specs", "s8", "one", "SPEC.md")
	x.put(older, "an older copy\n")
	x.git("add", tracked, answers, older)
	x.git("commit", "-q", "-m", "late")
	x.put(tracked, "2\n")
	x.put(answers, "2\n")
	x.put("stray", "mine\n")
	x.put(retroStateRel("notes"), "mine\n")
	x.must(record.SnapshotUpdate, "--set", "branch", "sprint", deployPosition)
	x.want("routed", 0, "routed", DeployRoute, nextReply, "ROUTE: HEAD is "+nextBranch+", cut at "+x.git("rev-parse", "origin/main"), "3 commit(s) past PR head "+x.head, "carried onto "+nextBranch)
	x.routed("routed")
	if got := x.onNext(); got != "deploy-validate: sprint-merge record, PR #12 squash "+x.squash()+"|late|chore(s7): bookkeeping before the branch of sprint 8" {
		t.Errorf("carried %q", got)
	}
	if up := x.git("for-each-ref", "--format=%(upstream)", "refs/heads/"+nextBranch); up != "" {
		t.Errorf("the branch follows %q", up)
	}
	for rel, want := range map[string]string{
		tracked: "2\n", answers: "2\n", "trunk": "1\n",
		retroStateRel("specs", "s8", "one", "SPEC.md"):                                    "the spec\n",
		retroStateRel("specs", "s8", "one", ".memlog.md"):                                 "the log\n",
		retroStateRel(retroPlanning, "s8", "architecture-spine", "ARCHITECTURE-SPINE.md"): "the spine\n",
		nextLocked: "- R2\n",
	} {
		if got := x.git("show", nextBranch+":"+rel); got+"\n" != want {
			t.Errorf("%s is %q on the branch", rel, got)
		}
	}
	if x.there(retroStateRel(retroPlanning, "s8", "architecture-spine-lint.json")) {
		t.Error("the lint is copied")
	}
	if got := x.git("status", "--porcelain", "--untracked-files=all", "--", "stray", retroStateRel("notes")); got != "?? _bmad-output/notes\n?? stray" {
		t.Errorf("the files that are not the route's: %q", got)
	}
	x.preflight("routed", 0)
	was, refs := x.files(), x.refs()
	x.want("again", 0, "already", DeployRoute, nextReply)
	if x.same("again", was); x.refs() != refs {
		t.Error("a second run moved a branch")
	}
	x.want("unrouted", 0, "unrouted", DeployUnroute, unrouteArgs, "RECORD: branch: sprint\n", nextBranch+" is deleted")
	x.back("unrouted")
	x.preflight("unrouted", 1) // check 7: the sprint stays closed
	if x.get(answers) != "2\n" || x.get("stray") != "mine\n" {
		t.Error("a file went away with the branch")
	}
}

// A commit that does not apply stays open on the branch, and the same command goes on once a hand has finished the pick: by
// a new content, and by the trunk's own. The commit's message has a line that git drops at the end of a pick.
func TestDeployRouteConflict(t *testing.T) {
	for _, c := range []struct {
		name, content string
		more, empty   bool
	}{
		{"the last commit", "both\n", false, false},
		{"one before the last", "both\n", true, false},
		{"the last commit, to the trunk's content", "trunk\n", false, true},
		{"one before the last, to the trunk's content", "trunk\n", true, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			basetest.Beside(t)
			x := nextAt(t, nextStopped, "origin/main~1", "sprint~2", basetest.OnlyThisTest)
			x.git("checkout", "-q", "sprint")
			x.git("branch", "-q", "-D", nextBranch)
			x.put("work", "late\n")
			x.git("commit", "-q", "-a", "-m", "late\n\ntext\n#12 is a line\nmore text")
			if c.more {
				x.put("fine", "1\n")
				x.git("add", "fine")
				x.git("commit", "-q", "-m", "fine")
			}
			x.moveTrunk(map[string]string{"work": "trunk\n"})
			out := x.want(c.name, 1, "conflict", DeployRoute, nextReply, "ROUTE: HARD_BLOCK conflict \u2014 the commit "+x.git("log", "-1", "--format=%H", "--grep=^late", "sprint"), "The files: work.", "`git cherry-pick --continue`")
			if x.onBranch() != nextBranch || x.git("diff", "--name-only", "--diff-filter=U") != "work" || strings.Contains(out, "--skip") {
				t.Errorf("%s: HEAD is %s\n%s", c.name, x.onBranch(), out)
			}
			x.stands(c.name, "7", deployStep)
			x.want(c.name+", not resolved", 1, "carry", DeployRoute, nextReply, "a pick is going on there")
			x.want(c.name+", unroute", 1, "carry", DeployUnroute, unrouteArgs, "`git cherry-pick --continue`")
			x.put("work", c.content)
			x.git("add", "work")
			// The first command the text names is refused by git when the pick is empty, and only then.
			cont := []string{"cherry-pick", "--continue"}
			got := x.w.Run(base.Cmd{Dir: x.w.Root, Argv: append([]string{"git"}, cont...)})
			if (got.Exit != 0) != c.empty {
				t.Fatalf("%s: git %v: exit %d\n%s%s", c.name, cont, got.Exit, got.Stdout, got.Stderr)
			}
			if c.empty {
				x.git("commit", "--allow-empty", "--no-edit")
				if c.more {
					x.git(cont...)
				}
				if body := x.git("log", "-2", "--format=%B"); !strings.Contains(body, "# Conflicts:") {
					t.Errorf("%s: git left no comment in %q", c.name, body)
				}
			} else if body := x.git("log", "-2", "--format=%B"); strings.Contains(body, "#12") {
				t.Errorf("%s: git kept the line in %q", c.name, body)
			}
			x.want(c.name+", finished", 0, "routed", DeployRoute, nextReply)
			x.routed(c.name)
			if x.get("work") != c.content || c.more && !x.there("fine") {
				t.Errorf("%s: the files are not the hand's", c.name)
			}
		})
	}
}

// A commit whose content the trunk has already is carried as an empty one, with no stop.
func TestDeployRouteEmptyPick(t *testing.T) {
	basetest.Beside(t)
	x := nextAt(t, nextStopped, "origin/main~1", "sprint~2", basetest.OnlyThisTest)
	x.git("checkout", "-q", "sprint")
	x.git("branch", "-q", "-D", nextBranch)
	x.put("work", "late\n")
	x.git("commit", "-q", "-a", "-m", "late")
	x.moveTrunk(map[string]string{"work": "late\n"})
	x.want("routed", 0, "routed", DeployRoute, nextReply)
	x.routed("routed")
	if got := x.onNext(); !strings.HasSuffix(got, "|late") || x.git("diff", "--name-only", nextBranch+"~1", nextBranch) != "" {
		t.Errorf("carried %q", got)
	}
}

// With HEAD back on the sprint branch, a branch that holds every commit is taken as it is, and one that does not is cut again.
func TestDeployRouteTakesOrCuts(t *testing.T) {
	const amended = "whole, with a file that a hand moved there"
	late := func(x *routeKit, name string) {
		x.put(name, "1\n")
		x.git("add", name)
		x.git("commit", "-q", "--date=2030-01-02T00:00:00Z", "-m", "one text")
	}
	for _, c := range []struct {
		name  string
		make  func(x *routeKit)
		taken bool
		holds string
	}{
		{"whole", func(x *routeKit) {}, true, ""},
		{"whole, beside two branches of an earlier commit", func(x *routeKit) {
			x.git("branch", "a", "sprint~1")
			x.git("branch", "b", "sprint~1")
		}, true, ""},
		{amended, func(x *routeKit) {
			x.git("checkout", "-q", nextBranch)
			x.put("eight", "1\n")
			x.git("add", "eight")
			x.git("commit", "-q", "--amend", "--no-edit")
		}, true, "eight"},
		{"a merge at the tip", func(x *routeKit) {
			x.git("checkout", "-q", "-b", "side")
			late(x, "k1")
			x.git("checkout", "-q", "sprint")
			x.git("merge", "-q", "--no-ff", "-m", "a merge", "side")
			x.git("checkout", "-q", nextBranch)
			x.git("cherry-pick", "side")
			x.git("branch", "-q", "-D", "side")
		}, true, "k1"},
		{"a later commit", func(x *routeKit) { late(x, "k1") }, false, "k1"},
		{"a merged side whose clock is behind", func(x *routeKit) {
			late(x, "k1")
			x.git("checkout", "-q", "-b", "side")
			x.put("k1", "2\n")
			x.w.Run(base.Cmd{Dir: x.w.Root, Argv: []string{"git", "commit", "-q", "-a", "-m", "after it"}, Env: []string{"GIT_COMMITTER_DATE=2001-01-01T00:00:00Z"}})
			if at := x.git("log", "-1", "--format=%cs"); at != "2001-01-01" {
				x.t.Fatalf("the commit is of %s", at)
			}
			x.git("checkout", "-q", "sprint")
			x.git("merge", "-q", "--no-ff", "-m", "a merge", "side")
			x.git("branch", "-q", "-D", "side")
		}, false, "k1"},
		{"two commits of one second and one text, the first carried", func(x *routeKit) {
			late(x, "k1")
			x.git("checkout", "-q", nextBranch)
			x.git("cherry-pick", "sprint")
			x.git("checkout", "-q", "sprint")
			late(x, "k2")
		}, false, "k1 k2"},
	} {
		t.Run(c.name, func(t *testing.T) {
			basetest.Beside(t)
			x := nextAt(t, nextStopped, "origin/main~1", "sprint~2", basetest.OnlyThisTest)
			x.git("checkout", "-q", "sprint")
			c.make(x)
			x.git("checkout", "-q", "sprint")
			was := x.git("rev-parse", nextBranch)
			x.want(c.name, 0, "routed", DeployRoute, nextReply)
			x.routed(c.name)
			if now := x.git("rev-parse", nextBranch); (now == was) != c.taken {
				t.Errorf("%s: the branch was %s and is %s", c.name, was, now)
			}
			for _, f := range strings.Fields(c.holds) {
				if !x.there(f) {
					t.Errorf("%s: %s is not carried", c.name, f)
				}
			}
			if c.name == amended {
				x.want(c.name+", taken back", 1, "branch", DeployUnroute, unrouteArgs, "brings: eight")
				return
			}
			x.want(c.name+", taken back", 0, "unrouted", DeployUnroute, unrouteArgs) // only a branch that holds them in their order
		})
	}
}

type cutKilled struct{}

// dies runs the route and ends it at a command: before it, or after what instead does in its place.
func (x *routeKit) dies(at func(argv string) bool, instead func()) (died bool) {
	x.t.Helper()
	run := x.w.Run
	defer func() {
		x.w.Run = run
		if r := recover(); r != nil {
			if _, ok := r.(cutKilled); !ok {
				panic(r)
			}
			died = true
		}
	}()
	x.w.Run = func(c base.Cmd) base.Out {
		if at(strings.Join(c.Argv, " ")) {
			x.w.Run = run
			instead()
			panic(cutKilled{})
		}
		return run(c)
	}
	x.run(DeployRoute, nextReply...)
	return false
}

// A route that ends at any of its git writes is finished by the same command. The state after a write is the state before the
// next one, so the last alone is seen after it too.
func TestDeployRouteKilled(t *testing.T) {
	const last = "cherry-pick"
	for _, c := range []struct {
		at    string
		after bool
	}{{"add -u", false}, {"add --", false}, {"commit -q", false}, {"checkout -q --no-track", false}, {last, false}, {last, true}} {
		name := map[bool]string{false: "before ", true: "after "}[c.after] + c.at
		t.Run(name, func(t *testing.T) {
			basetest.Beside(t)
			x := nextBeside(t, whyIf(c.at == last)...)
			x.put(x.live, x.get(x.live)+"\n")
			var whole string
			if !x.dies(func(argv string) bool { whole = argv; return strings.Contains(argv, " "+c.at) }, func() {
				if c.after {
					x.git(strings.Fields(strings.TrimPrefix(whole, "git "))...)
				}
			}) {
				t.Fatalf("%s: the route does not run it", name)
			}
			x.stands(name, "7", deployStep)
			if on := x.onBranch(); (on == nextBranch) != (c.at == last) {
				t.Errorf("%s: HEAD is %s", name, on)
			} else if on == nextBranch && !c.after {
				x.typed(x.want(name+", again", 1, "carry", DeployRoute, nextReply, "not every commit is carried"))
			}
			x.want(name+", on", 0, "routed", DeployRoute, nextReply)
			x.routed(name)
		})
	}
}

// An open pick that somebody aborted is no finished carry: the refusal names the way back, and the route cuts anew.
func TestDeployRouteAborted(t *testing.T) {
	basetest.Beside(t)
	x := nextBeside(t, basetest.BetweenRuns)
	x.put("work", "late\n")
	x.git("commit", "-q", "-a", "-m", "late")
	x.moveTrunk(map[string]string{"work": "trunk\n"})
	x.must(record.SnapshotUpdate, "--set", deployStepKey, deployStep, deployPosition)
	x.want("a conflict", 1, "conflict", DeployRoute, nextReply)
	x.git("cherry-pick", "--abort")
	x.want("aborted, unroute", 1, "carry", DeployUnroute, unrouteArgs, "the route is not finished")
	x.typed(x.want("aborted", 1, "carry", DeployRoute, nextReply, "not every commit is carried"))
	x.want("cut anew", 1, "conflict", DeployRoute, nextReply)
	x.put("work", "both\n")
	x.git("add", "work")
	x.git("cherry-pick", "--continue")
	x.want("finished", 0, "routed", DeployRoute, nextReply)
	x.routed("finished")

	// With a file that a hand has moved, the branch is not cut anew: what is left is carried there.
	x = nextBeside(t, basetest.BetweenRuns)
	x.git("add", retroStateRel(record.SnapshotName))
	x.git("commit", "-q", "-m", "the snapshot")
	x.put("work", "late\n")
	x.git("commit", "-q", "-a", "-m", "late")
	x.put("last", "1\n")
	x.git("add", "last")
	x.git("commit", "-q", "-m", "last")
	x.moveTrunk(map[string]string{"work": "trunk\n"})
	x.want("a conflict before the last", 1, "conflict", DeployRoute, nextReply)
	x.put("moved", "late\n")
	x.git("checkout", "-q", "HEAD", "--", "work")
	x.git("add", "moved")
	x.git("commit", "-q", "--no-edit")
	x.git("cherry-pick", "--quit")
	x.want("one is left", 1, "carry", DeployRoute, nextReply, "brings: moved", "Carry what is left here", x.git("rev-parse", "sprint"))
	// Of two branches of the same rank one can read whole and miss a commit of the other: only HEAD tells the sprint's own.
	const differs = "differs by the sprint's branch: check out the one of these that sprint 7 was merged from: "
	x.git("branch", "b-fix", "sprint~1")
	x.want("two with commits left", 1, "carry", DeployRoute, nextReply, differs+"b-fix sprint,", "nothing was written")
	x.git("branch", "z-fix", "sprint~2")
	x.want("the last is whole", 1, "carry", DeployRoute, nextReply, differs, "z-fix", "nothing was written")
	x.git("branch", "-m", "z-fix", "a-fix")
	x.want("the first is whole", 1, "carry", DeployRoute, nextReply, differs, "a-fix", "nothing was written")
	x.git("checkout", "-q", "sprint")
	x.typed(x.want("from the sprint's own", 1, "carry", DeployRoute, nextReply, "brings: moved", "Carry what is left there"))
	x.want("carried by hand", 0, "routed", DeployRoute, nextReply)
	x.routed("carried by hand")
	if !x.there("moved") || !x.there("last") {
		t.Error("a file is gone")
	}
}

// A route that is finished and has work of the next sprint on its branch is neither taken nor cut again from the sprint
// before, though the snapshot there still stands before the route. The trunk has moved on meanwhile.
func TestDeployRouteLeavesWork(t *testing.T) {
	basetest.Beside(t)
	x := nextBeside(t, basetest.BetweenRuns)
	snap := retroStateRel(record.SnapshotName)
	x.git("add", snap)
	x.git("commit", "-q", "-m", "the snapshot")
	x.must(DeployRoute, nextReply...)
	x.put("story", "1\n")
	x.git("add", "-u")
	x.git("add", "story")
	x.git("commit", "-q", "-m", "a story of sprint 8")
	x.git("checkout", "-q", "sprint")
	x.moveTrunk(map[string]string{"other": "1\n"})
	x.stands("on the sprint branch", "7", deployStep)
	refs := x.refs()
	x.want("a story", 1, "branch", DeployRoute, nextReply, nextBranch+" holds commits that are not those made on sprint after the merge", x.git("rev-parse", nextBranch), "neither taken nor deleted")
	x.want("a story, unroute", 1, "branch", DeployUnroute, unrouteArgs, "sprint 8 is not taken back")
	if x.refs() != refs {
		t.Errorf("a branch moved:\n%s\n%s", refs, x.refs())
	}
	// The control: with the story's commit taken away the branch is whole again, and is taken as it is.
	x.git("branch", "-q", "-f", nextBranch, nextBranch+"~1")
	was := x.git("rev-parse", nextBranch)
	x.want("no story", 0, "routed", DeployRoute, nextReply)
	x.routed("no story")
	if x.git("rev-parse", nextBranch) != was {
		t.Error("the branch was cut again")
	}
}

// Routed, taken back, a commit, and routed again up to the middle of the carry: the command that the refusal names goes on.
func TestDeployRouteKilledInMidCarry(t *testing.T) {
	basetest.Beside(t)
	x := nextBeside(t, basetest.BetweenRuns)
	x.must(DeployRoute, nextReply...)
	x.must(DeployUnroute, unrouteArgs...)
	x.put("late", "1\n")
	x.git("add", "late")
	x.git("commit", "-q", "-m", "late")
	if !x.dies(func(argv string) bool { return strings.Contains(argv, " cherry-pick ") }, func() {
		x.git(append([]string{"cherry-pick"}, strings.Fields(x.git("rev-list", "--reverse", "-3", "sprint"))[0])...)
	}) {
		t.Fatal("nothing is picked")
	}
	refs := x.refs()
	out := x.want("in the middle", 1, "carry", DeployRoute, nextReply, "HEAD is "+nextBranch+" and not every commit is carried", "nothing was written")
	x.want("in the middle, unroute", 1, "carry", DeployUnroute, unrouteArgs, "the route is not finished")
	if x.refs() != refs {
		t.Error("a refusal moved a branch")
	}
	x.typed(out)
	x.want("finished", 0, "routed", DeployRoute, nextReply)
	x.routed("finished")
	if want := x.git("log", "--reverse", "--no-merges", "--format=%s", "sprint", "--not", x.head, "origin/main"); x.onNext() != strings.ReplaceAll(want, "\n", "|") || !x.there("late") {
		t.Errorf("carried %q, want %q", x.onNext(), want)
	}
}

// A pick that fails with no conflict leaves HEAD where it was, and no branch.
func TestDeployRouteCarryFails(t *testing.T) {
	basetest.Beside(t)
	x := nextBeside(t)
	run, fail := x.w.Run, true
	x.w.Run = func(c base.Cmd) base.Out {
		if fail && len(c.Argv) > 1 && c.Argv[1] == "cherry-pick" {
			return base.Out{Exit: 1, Stderr: []byte("a hook says no\n")}
		}
		return run(c)
	}
	x.want("the pick fails", 1, "carry", DeployRoute, nextReply, "a hook says no", "HEAD is sprint again and "+nextBranch+" is deleted")
	if x.onBranch() != "sprint" || strings.Contains(x.refs(), nextBranch) {
		t.Errorf("left behind:\n%s", x.refs())
	}
	x.stands("the pick fails", "7", deployStep)
	fail = false
	x.want("again", 0, "routed", DeployRoute, nextReply)
	x.routed("again")
}

// What the route refuses before its first write, each beside the project that it routes.
func TestDeployRouteNowhere(t *testing.T) {
	basetest.Beside(t)
	refused := func(x *routeKit, label, word string, says ...string) string {
		t.Helper()
		was, refs := x.files(), x.refs()
		out := x.want(label, 1, word, DeployRoute, nextReply, append(says, "ROUTE: HARD_BLOCK "+word+" \u2014 ")...)
		if x.same(label, was); x.refs() != refs {
			t.Errorf("%s: a branch moved", label)
		}
		return out
	}
	routed := func(x *routeKit, label string) {
		t.Helper()
		x.want(label, 0, "routed", DeployRoute, nextReply)
		x.routed(label)
	}

	x := nextBeside(t, basetest.BetweenRuns)
	x.git("rm", "-q", "--cached", nextLocked)
	if err := os.Rename(filepath.Join(x.w.Root, nextLocked), filepath.Join(x.w.Root, "kept")); err != nil {
		t.Fatal(err)
	}
	refused(x, "no requirements of the next sprint", "plan", nextLocked+" is absent")
	x.put(nextLocked, "- R2\n")
	x.put("trunk", "mine\n")
	refused(x, "a new file where the trunk has one", "held", "move each aside: trunk")
	if err := os.Remove(filepath.Join(x.w.Root, "trunk")); err != nil {
		t.Fatal(err)
	}
	x.git("push", "-q", "origin", "sprint:"+nextBranch)
	refused(x, "the branch is on origin", "branch", "origin has a branch "+nextBranch)
	x.git("push", "-q", "origin", ":"+nextBranch)
	x.git("branch", nextBranch, x.git("commit-tree", "-p", "origin/main", "-m", "a sprint's work", "origin/main^{tree}"))
	refused(x, "the branch holds other work", "branch", x.git("rev-parse", nextBranch))
	x.git("branch", "-q", "-D", nextBranch)
	copied := retroStateRel("specs", "s8", "one", "SPEC.md")
	x.put(copied, "mine\n")
	refused(x, "a copy that somebody wrote", "held", "whose content is in no commit: "+copied)
	x.git("add", copied)
	x.git("commit", "-q", "-m", "kept")
	routed(x, "nothing in the way")

	// The merged head has a commit that the host made and the sprint's branch does not hold.
	x = nextBeside(t, basetest.BetweenRuns)
	x.must(DeployRecordMerge, "7", "12", x.git("commit-tree", "-p", x.head, "-m", "by the host", x.head+"^{tree}"), x.squash())
	x.typed(refused(x, "the head is not in the branch", "branch", "the branch sprint holds the merge record", "and not the head it names"))
	routed(x, "the head is merged")

	// Two branches hold the record and the head: the snapshot tells which one is the sprint's.
	x = nextBeside(t, basetest.BetweenRuns)
	x.git("branch", "a-fix")
	x.git("checkout", "-q", "main")
	x.put(deployMergeRel("7"), x.record())
	refused(x, "two branches", "branch", "check out the one of these that sprint 7 was merged from: a-fix sprint")
	x.must(record.SnapshotUpdate, "--set", "branch", "sprint", deployPosition)
	refused(x, "two branches and the snapshot's", "branch", "run `git checkout sprint`")
	if err := os.Remove(filepath.Join(x.w.Root, deployMergeRel("7"))); err != nil {
		t.Fatal(err)
	}
	x.git("checkout", "-q", "a-fix")
	x.typed(refused(x, "the other branch", "branch", "HEAD is a-fix", "run `git checkout sprint`"))
	routed(x, "the snapshot's branch")

	// HEAD is another branch: the sprint's own is there, is there without the record, and is gone.
	x = nextBeside(t, basetest.BetweenRuns)
	x.git("checkout", "-q", "-b", "other", x.head+"~1")
	out := refused(x, "another branch", "merge", deployMergeRel("7")+" is absent")
	x.put(deployMergeRel("7"), x.record())
	out = refused(x, "another branch, with a record on disk", "branch", "HEAD is other")
	if err := os.Remove(filepath.Join(x.w.Root, deployMergeRel("7"))); err != nil {
		t.Fatal(err)
	}
	x.typed(out)
	routed(x, "the sprint's branch again")

	x = nextBeside(t, basetest.BetweenRuns)
	x.git("reset", "-q", "HEAD~1") // the record is on disk alone
	x.typed(refused(x, "the record is in no commit", "branch", "the branch sprint does not hold the merge record"))
	routed(x, "the record is committed")

	x = nextBeside(t, basetest.BetweenRuns)
	x.must(record.SnapshotUpdate, "--set", "branch", "work/seven", deployPosition)
	x.git("checkout", "-q", "main")
	x.git("branch", "-q", "-D", "sprint")
	x.put(deployMergeRel("7"), x.record())
	out = refused(x, "the sprint's branch is gone", "branch", "HEAD is main", "`git checkout -b work/seven "+x.head+"`")
	x.typed(out)
	x.want("brought back", 0, "routed", DeployRoute, nextReply)
	x.routed("brought back")
}

// With HEAD on the finished branch and a status view back at the sprint before, the route is taken back by the command that the
// refusal names, and then made again.
func TestDeployRouteViewWentBack(t *testing.T) {
	basetest.Beside(t)
	x := nextAt(t, nextStopped, "origin/main~1", "sprint~2")
	x.put(nextView("planning"), nextClosed(x.evidence()))
	x.typed(x.want("a view went back", 1, "sprint", DeployRoute, nextReply, "HEAD is "+nextBranch+", cut already", "nothing was written"))
	x.back("taken back")
	x.want("made again", 0, "routed", DeployRoute, nextReply)
	x.routed("made again")
}

// The route commits the checkpoint, and carries that commit: neither makes it later than the reply that released the route.
func TestDeployRouteReplyOutlivesAStop(t *testing.T) {
	for _, staged := range []bool{false, true} {
		t.Run(map[bool]string{false: "new", true: "staged"}[staged], func(t *testing.T) {
			basetest.Beside(t)
			x := nextBeside(t, whyIf(staged)...)
			const reply = "2021-01-01T00:00:00Z -- text"
			args := []string{"next", "7", "--operator-reply", reply}
			x.history(record.DecHistEntry{Heading: reply, Body: "go"})
			x.want("a checkpoint of today", 1, "reply", DeployRoute, args, "is not later than the checkpoint")
			asked := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
			if err := os.Chtimes(filepath.Join(x.w.Root, deployCheckpointRel("7")), asked, asked); err != nil {
				t.Fatal(err)
			}
			if staged {
				x.git("add", deployCheckpointRel("7"))
			}
			x.put(deployCandidate(x.w)+"/x", "")
			x.want("stopped at the snapshot", 2, "refused", DeployRoute, args, "and HEAD is "+nextBranch)
			if err := os.RemoveAll(filepath.Join(x.w.Root, deployCandidate(x.w))); err != nil {
				t.Fatal(err)
			}
			x.want("again", 0, "routed", DeployRoute, args)
			x.routed("again")
		})
	}
}

// A commit that arrives after the branch was read keeps it.
func TestDeployUnrouteBranchMoves(t *testing.T) {
	basetest.Beside(t)
	x := nextAt(t, nextMoved, "origin/main~2", "sprint~2", basetest.OnlyThisTest)
	more, run := x.git("commit-tree", "-p", nextBranch, "-m", "more", nextBranch+"^{tree}"), x.w.Run
	x.w.Run = func(c base.Cmd) base.Out {
		if strings.Contains(strings.Join(c.Argv, " "), "ls-remote") {
			x.w.Run = run
			x.git("update-ref", "refs/heads/"+nextBranch, more)
		}
		return run(c)
	}
	x.want("moved", 2, "branch", DeployUnroute, unrouteArgs, "is not taken back whole")
	if at := x.git("rev-parse", nextBranch); at != more {
		t.Errorf("the branch is at %s, want %s", at, more)
	}
	x.want("again", 1, "branch", DeployUnroute, unrouteArgs, more, "is not taken back")
}

// An unroute that is stopped before it writes the snapshot has left the branch, and may have deleted it. The route does not call that done.
func TestDeployUnrouteKilled(t *testing.T) {
	for _, gone := range []bool{false, true} {
		t.Run(map[bool]string{false: "the branch is there", true: "the branch is gone"}[gone], func(t *testing.T) {
			basetest.Beside(t)
			x := nextAt(t, nextMoved, "origin/main~2", "sprint~2", basetest.OnlyThisTest)
			x.git("checkout", "-q", "sprint")
			if gone {
				x.git("branch", "-q", "-D", nextBranch)
			}
			x.typed(x.want("killed", 1, "branch", DeployRoute, nextReply, "the snapshot stands on "+nextBranch+" and HEAD is sprint", "nothing was written"))
			if gone {
				x.back("taken back")
				x.want("made again", 0, "routed", DeployRoute, nextReply)
				x.routed("made again")
			} else {
				x.want("on the branch again", 0, "already", DeployRoute, nextReply)
			}
		})
	}
}

// A route is taken back only while nothing of the next sprint is on its branch or beside it.
func TestDeployUnrouteBranch(t *testing.T) {
	const newStory = "a new story file"
	work, copied := retroStateRel("log"), retroStateRel("specs", "s8", "one", "SPEC.md")
	for _, c := range []struct {
		name, word string
		put        func(x *routeKit)
		undo       func(x *routeKit) // nil for a state that stays refused
		says       string
	}{
		{newStory, "sprint", func(x *routeKit) { x.put(retroStateRel(retroPlanning, "s8", "stories", "story-1.md"), "x\n") },
			func(x *routeKit) {
				os.RemoveAll(filepath.Join(x.w.Root, retroStateRel(retroPlanning, "s8", "stories")))
			}, "s8/stories/story-1.md"},
		{"a new file that is staged", "sprint", func(x *routeKit) {
			x.put(retroStateRel(retroImpl, "s8", "a"), "x\n")
			x.git("add", retroStateRel(retroImpl, "s8", "a"))
		}, func(x *routeKit) { x.git("rm", "-q", "-f", retroStateRel(retroImpl, "s8", "a")) }, "s8/a"},
		{"an edited copy", "sprint", func(x *routeKit) { x.put(copied, "mine\n") },
			func(x *routeKit) { x.git("checkout", "-q", "--", copied) }, copied},
		{"a file put into a carried commit", "branch", func(x *routeKit) {
			x.put("eight", "x\n")
			x.git("add", "eight")
			x.git("commit", "-q", "--amend", "--no-edit")
		}, func(x *routeKit) {
			x.git("rm", "-q", "eight")
			x.git("commit", "-q", "--amend", "--no-edit")
		}, nextBranch + " holds files that no commit made on sprint after the merge brings: eight"},
		{"a commit of the next sprint", "branch", func(x *routeKit) {
			x.put("eight", "x\n")
			x.git("add", "eight")
			x.git("commit", "-q", "-m", "eight")
		}, func(x *routeKit) { x.git("reset", "-q", "--keep", "HEAD~1") }, "holds commits that are not those made on sprint"},
		{"the branch on origin", "branch", func(x *routeKit) { x.git("push", "-q", "origin", nextBranch) },
			func(x *routeKit) { x.git("push", "-q", "origin", ":"+nextBranch) }, "origin has the branch"},
		{"a tracked file outside is changed", "held", func(x *routeKit) { x.put("work", "mine\n") },
			func(x *routeKit) { x.git("checkout", "-q", "--", "work") }, "changed: work"},
		{"a change that git cannot carry", "held", func(x *routeKit) { x.put(work, "mine\n") },
			func(x *routeKit) { x.git("checkout", "-q", "--", work) }, "cannot carry these files to sprint, which holds another content of each: " + work},
	} {
		t.Run(c.name, func(t *testing.T) {
			basetest.Beside(t)
			x := nextAt(t, nextMoved, "origin/main~2", "sprint~2", whyIf(c.name != newStory)...)
			c.put(x)
			was, refs := x.files(), x.refs()
			x.want(c.name, 1, c.word, DeployUnroute, unrouteArgs, c.says, "nothing was written")
			if x.same(c.name, was); x.refs() != refs {
				t.Errorf("%s: a branch moved", c.name)
			}
			c.undo(x)
			x.want(c.name+", undone", 0, "unrouted", DeployUnroute, unrouteArgs)
			x.back(c.name)
		})
	}
}

// While a planned sprint waits, neither a new pipeline nor the retro takes its place, and the command they name routes to it.
func TestDeployPlannedWaits(t *testing.T) {
	x := nextNew(t)
	both := routeEntry("DP-7-1", "retro", "7") + x.get(x.live)
	x.put(x.live, both)
	x.binds = ""
	id := func(w base.World, _ []string) base.Result { return record.SprintID(w, []string{"--root", x.w.Root}) }
	x.want("in progress", 0, "ok", id, nil, "7\n")
	x.closeSeven()
	was := x.files()
	x.want("done", 1, "planned", id, nil, "sprint 8 is planned and has not begun: "+nextLocked)
	out := x.want("the retro", 1, "planned", DeployRoute, []string{"retro", "7", "DP-7-1"}, "sprint 8 is planned and has not begun: "+nextLocked, "nothing was written")
	x.same("both refusals", was)
	x.typed(out)
	x.routed("the command that is named")
	x.want("begun", 0, "ok", id, nil, "8\n")

	x = nextNew(t)
	x.binds = ""
	x.put(x.live, both)
	x.closeSeven()
	if err := os.Rename(filepath.Join(x.w.Root, nextLocked), filepath.Join(x.w.Root, "kept")); err != nil {
		t.Fatal(err)
	}
	x.put(strings.Replace(nextLocked, "s8", "s9", 1), "- R3\n") // the near-miss
	x.want("withdrawn", 0, "ok", id, nil, "8\n")
	x.want("withdrawn, the retro", 0, "routed", DeployRoute, []string{"retro", "7", "DP-7-1"})
}

// A merge record that names what does not hold is not printed back: a squash off the trunk and a head off the branch ask for the
// three values anew, and a head that is no commit here is fetched.
func TestDeployRouteRecordThatDoesNotHold(t *testing.T) {
	basetest.Beside(t)
	x := nextBeside(t, basetest.OnlyThisTest)
	rel := deployMergeRel("7")
	other := x.git("commit-tree", "-p", x.head, "-m", "elsewhere", x.head+"^{tree}")
	const anew = "`scripts/ai-dlc/go/ai-dlc deploy record-merge 7 <pr-number> <pr-head> <squash>`"
	none := strings.Repeat("a", 40)
	for _, c := range []struct{ label, head, squash, says string }{
		{"the squash is off the trunk", x.head, other, "the squash " + other + " of " + rel + " is not on origin/main; run " + anew + " again"},
		{"the head is off the branch", other, x.squash(), "the head " + other + " of " + rel + " is not in sprint; run " + anew + " again"},
		{"the head is no commit", none, x.squash(), "the head " + none + " of " + rel + " is not a commit here; run `git fetch origin pull/12/head`, then the same command again"},
	} {
		x.put(rel, "12 "+c.head+" "+c.squash+"\n")
		was, refs := x.files(), x.refs()
		x.want(c.label, 1, "merge", DeployRoute, nextReply, c.says)
		if x.same(c.label, was); x.refs() != refs {
			t.Errorf("%s: a branch moved", c.label)
		}
	}
}

// A branch in a printed checkout is one word of a shell.
func TestDeployCutCheckoutQuotes(t *testing.T) {
	c := deployCut{n: "7", sprint: deployHolder{name: "wip;x"}}
	if got, want := c.checkout(), "run `git checkout 'wip;x'`"; got != want {
		t.Errorf("%q, want %q", got, want)
	}
}
