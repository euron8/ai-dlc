package state

import (
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// retroHandsOn makes a verb and every command it starts inherit the variables given, as a git hook hands them on. One the
// verb drops stays dropped.
func retroHandsOn(k *retroKit, vars ...string) {
	for _, v := range vars {
		name, value, _ := strings.Cut(v, "=")
		k.w = basetest.Inherit(k.w, name, value)
	}
}

// A verb whose script asked git, or started a rule or a command that does, refuses a caller whose GIT_DIR is not the
// project's and leaves everything as it was. The others do not ask. They start no git, but for the one that pauses (see
// below) and the two on discharges, which ask where the main checkout is with GIT_DIR dropped, as the script does.
func TestRetroOwnRepository(t *testing.T) {
	basetest.Beside(t)
	asks := map[string][]string{
		RetroOpenVerb: {"sprint/7", "7"}, RetroGateVerb: {"--sprint", "7"}, RetroMergeVerb: {"5"}, RetroLandVerb: {},
		RetroSprintCloseVerb: {"7", "done"}, RetroAnchorVerb: {"7"}, RetroCommitVerb: {"7"}, RetroFinishVerb: {"7", "5"},
		RetroFalsifiersVerb: {"7"}, ArchCloseVerb: {"--sprint", "7"}, ArchPrenonceVerb: {"--sprint", "7"}, ArchFanoutVerb: {"HEAD"},
		DeployRecordMergeVerb: {"7", "5", strings.Repeat("a", 40), strings.Repeat("b", 40)}, DeployLiteralsVerb: {"HEAD", "here"},
		DeployPvcVerb: {"7"}, DeployRouteVerb: {"retro", "7", "DP-7-1"}, DeployUnrouteVerb: {"7"},
	}
	silent := map[string]bool{RetroArchiveBacklogVerb: true, RetroArchiveEscalationsVerb: true, RetroBlockedVerb: true,
		RetroLabelSourcesVerb: true, ArchIndexVerb: true, DeployEnterVerb: true, DeployFreshnessVerb: true, DeploySmokeVerb: true,
		DeployQuietVerb: true, DeployPreRollVerb: true, DeployDischargeVerb: true, DeployDischargeCheckpointVerb: true}
	k, other := retroNewToChange(t, basetest.OnlyThisTest), retroNewToChange(t, basetest.OnlyThisTest)
	for _, x := range []*retroKit{k, other} {
		x.put("a", "here\n")
		x.put(retroStateRel(retroPlanning, "s7", "keep"), "")
		x.commit("one")
	}
	state := func(x *retroKit) string {
		return x.git("status", "--porcelain", "--ignored") + x.git("for-each-ref") + x.git("rev-parse", "HEAD")
	}
	here, there := state(k), state(other)
	plain := k.w
	for name, dir := range map[string]string{"no repository": k.w.Root + "/none", "another repository": other.w.Root + "/.git"} {
		k.w = plain
		retroHandsOn(k, "GIT_DIR="+dir)
		// The control: a git that drops nothing does get the variable.
		out := k.w.Run(base.Cmd{Dir: k.w.Root, Argv: []string{"git", "rev-parse", "--absolute-git-dir"}})
		if got := strings.TrimSpace(string(out.Stdout)); got == k.w.Root+"/.git" || (out.Exit == 0) != (dir != k.w.Root+"/none") {
			t.Fatalf("%s: git did not get GIT_DIR: exit %d, %q", name, out.Exit, got)
		}
		seen := 0
		for _, v := range base.Verbs() {
			if group, _, _ := strings.Cut(v.Name, " "); group != "retro" && group != "architecture" && group != "deploy" {
				continue
			}
			args, does := asks[v.Name]
			if does == silent[v.Name] {
				t.Errorf("%s stands in both lists or in neither", v.Name)
			}
			if !does {
				continue
			}
			seen++
			if r, said := k.run(v.Run, args...); r.Exit != 2 || !strings.Contains(said, "GIT_DIR names") && !strings.Contains(said, "names no git repository") {
				t.Errorf("%s, %s: exit %d, %q", v.Name, name, r.Exit, said)
			}
		}
		k.w = plain
		if seen != len(asks) || state(k) != here || state(other) != there {
			t.Errorf("%s: %d verbs asked of %d, or a repository changed", name, seen, len(asks))
		}
	}
	retroHandsOn(k, "GIT_DIR="+k.w.Root+"/.git")
	k.want("the project's own GIT_DIR, as a hook exports it", 0, "present", DeployLiterals, []string{"HEAD", "here"})
	k.w = plain
	retroHandsOn(k, "GIT_DIR="+k.w.Root+"/none")
	k.want("an index that is not committed", 1, "no-slot", ArchClose, []string{"--sprint", "8", "--no-commit"})
}

// After a failed push a caller whose GIT_DIR is not the project's is paused and the operator told, and the project's
// own record, which would allow another push, is not used.
func TestRetroOwnRepositoryPause(t *testing.T) {
	basetest.Beside(t)
	for name, own := range map[string]bool{"no repository": false, "the project's own": true} {
		k := retroNewToChange(t, basetest.OnlyThisTest)
		k.put(retroStateRel("keep"), "")
		head := k.commit("one")
		k.put(".git/ai-dlc-prepush-refusals", "1 REFUSED "+head+"\n")
		dir := k.w.Root + "/none"
		if own {
			dir = k.w.Root + "/.git"
		}
		retroHandsOn(k, "GIT_DIR="+dir)
		flag := retroStateRel("pipeline-paused" + ".flag")
		if own {
			k.want(name, 1, retroPushAgain, RetroBlocked, nil, "PUSH: REPUSH")
		} else {
			k.want(name, 1, retroPushNoVerdict, RetroBlocked, nil, "REPORT to the operator in ONE line", "names no git repository", "pause flag set at")
		}
		if k.there(flag) == own {
			t.Errorf("%s: the pause flag is there: %v", name, !own)
		}
	}
}

// retroOwnTrees is a project with an architecture to close, and the place "second", a worktree of it on the branch side.
var retroOwnTrees, retroOwnTreesInstalled = retroPrepare(retroOwnMake), retroPrepare(retroOwnMake, basetest.Installed())

func retroOwnMake(x *retroMaking) {
	x.put(retroStateRel(retroPlanning, "s7")+"/ARCHITECTURE-SPINE-adversarial-p1"+".md", "verdict: PASS\nartifact_sha: abc\n")
	x.put("docs/architecture"+".md", "## A\nx\n")
	x.put("sub/keep", "")
	x.commit("base")
	x.git("worktree", "add", "-q", "-b", "side", x.m.Place("second"))
}

// Run in a second worktree, from a directory below its top, a verb reads and commits there and leaves the first one
// alone, in either layout. The second worktree's own git directory passes, as a hook exports it; the first one's does
// not.
func TestRetroSecondWorktree(t *testing.T) {
	basetest.Beside(t)
	args := []string{"--sprint", "7"}
	for name, made := range map[string]*basetest.Prepared{"distribution": retroOwnTrees, "installed": retroOwnTreesInstalled} {
		k := retroFrom(t, made, nil)
		first := k.git("rev-parse", "HEAD")
		second := *k
		second.w.Root = k.places["second"]
		second.w.Cwd = second.w.Root + "/sub"
		plain := second.w
		retroHandsOn(&second, "GIT_DIR="+k.w.Root+"/.git")
		second.want(name+", the first one's git directory", 2, "", ArchClose, args, "GIT_DIR names")
		second.w = plain
		retroHandsOn(&second, "GIT_DIR="+k.w.Root+"/.git/worktrees/second")
		second.want(name, 0, "committed", ArchClose, args, "architecture close: committed ")
		second.w = plain
		if got := second.git("log", "--format=%s", first+"..side"); got != "chore(s7): architecture validation cycle closed -- changelog records, index" {
			t.Errorf("%s: the second worktree's commits: %q", name, got)
		}
		if k.git("rev-parse", "HEAD") != first || k.git("status", "--porcelain") != "" {
			t.Errorf("%s: the first worktree moved: %s", name, k.git("status", "--porcelain"))
		}
	}
}

// A tree in no repository is judged without one, and not by the repository a caller's GIT_DIR names.
func TestArchPrenonceNoRepository(t *testing.T) {
	basetest.Beside(t)
	k, bare := retroNew(t), t.TempDir()
	args := []string{"--sprint", "7", "--root", bare}
	plain := k.w
	for name, dir := range map[string]string{"unset": "", "none": bare + "/none"} {
		k.w = plain
		if dir != "" {
			retroHandsOn(k, "GIT_DIR="+dir)
		}
		if r, said := k.run(ArchPrenonce, args...); r.Exit != 0 || !strings.Contains(said, "E3 ") {
			t.Errorf("%s: exit %d, %q", name, r.Exit, said)
		}
	}
	k.w = plain
	retroHandsOn(k, "GIT_DIR="+k.w.Root+"/.git")
	k.want("another project's", 2, "", ArchPrenonce, args, "GIT_DIR names a git repository, and ")
}
