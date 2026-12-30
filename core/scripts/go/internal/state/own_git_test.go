package state

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// Every verb that writes by what git says refuses a GIT_DIR that is another repository's, before it writes: neither
// repository and no file changes. The other one holds the same commits, so no later question of a verb would fail.
func TestStateRefusesAnothersGitDir(t *testing.T) {
	session := func(t *testing.T) (base.World, *basetest.Control) {
		w, c := sessionTestWorld(t)
		syncTestPut(t, w, "work.txt", "two\n")
		return w, c
	}
	for _, r := range []struct {
		name  string
		world func(t *testing.T) (base.World, *basetest.Control)
		run   func(base.World, []string) base.Result
		args  []string
	}{
		{"handoff-commit", session, SessionHandoffCommit, nil},
		{"handoff-finish", func(t *testing.T) (base.World, *basetest.Control) { return sessionTestWorld(t) }, SessionHandoffFinish, nil},
		{"handoff-blocked", session, SessionHandoffBlocked, nil},
		{"artifact-paths", func(t *testing.T) (base.World, *basetest.Control) {
			x := syncPathsNew(t, map[string]string{syncPathsTestPlan + "/sprint-7-plan.md": "a\n"})
			return x.w, x.c
		}, SyncArtifactPaths, []string{"--apply"}},
		{"ignore", func(t *testing.T) (base.World, *basetest.Control) {
			w, c := sessionTestWorld(t)
			syncTestStateSchema(t, w, syncTestStatePaths)
			return w, c
		}, SyncIgnore, nil},
		{"integrate", func(t *testing.T) (base.World, *basetest.Control) {
			f := storyIntegrateCopy(t, storyIntegrateOneStory)
			return f.w, f.c
		}, StoryIntegrate, []string{"--onto", "sprint", "s1"}},
	} {
		t.Run(r.name, func(t *testing.T) {
			w, c := r.world(t)
			twin := basetest.Twin(t, w)
			before := basetest.Held(t, w.Root, twin)
			for _, dir := range []string{twin, twin + "/nowhere"} {
				said := len(c.Stderr())
				got := r.run(basetest.Inherit(w, "GIT_DIR", dir), r.args)
				if text := c.Stderr()[said:]; got.Exit != 2 || !strings.Contains(text, "GIT_DIR") || !strings.Contains(text, dir) {
					t.Errorf("GIT_DIR=%s: exit %d: %s", dir, got.Exit, text)
				}
				if basetest.Held(t, w.Root, twin) != before {
					t.Fatalf("GIT_DIR=%s: a refusal changed a file", dir)
				}
			}
			// The control: the same call does change the project when the variable is its own, and only the project.
			theirs, said := basetest.Held(t, twin), len(c.Stderr())
			got := r.run(basetest.Inherit(w, "GIT_DIR", w.Root+"/.git"), r.args)
			if strings.Contains(c.Stderr()[said:], "GIT_DIR") || r.name != "handoff-blocked" && (got.Exit != 0 || basetest.Held(t, w.Root, twin) == before) {
				t.Errorf("its own GIT_DIR: exit %d: %s", got.Exit, c.Stderr())
			}
			if basetest.Held(t, twin) != theirs {
				t.Error("its own GIT_DIR: the other repository changed")
			}
		})
	}
}

// The names beside GIT_DIR lead git elsewhere too: a commit under them is whole in the project and nowhere else.
func TestSessionHandoffCommitDropsGitVars(t *testing.T) {
	for _, name := range []string{"GIT_OBJECT_DIRECTORY", "GIT_INDEX_FILE", "GIT_REFERENCE_BACKEND"} {
		t.Run(name, func(t *testing.T) {
			w, c := sessionTestWorld(t)
			// The hook sees what the verb's git was given.
			sessionTestHooks(t, w, "pre-commit", "env | grep ^"+name+"= > .git/seen; exit 0\n")
			syncTestPut(t, w, "work.txt", "two\n")
			twin := basetest.Twin(t, w)
			theirs := basetest.Held(t, twin)
			value := map[string]string{"GIT_OBJECT_DIRECTORY": twin + "/objects", "GIT_INDEX_FILE": twin + "/index", "GIT_REFERENCE_BACKEND": "files://" + twin}[name]
			if got := SessionHandoffCommit(basetest.Inherit(w, name, value), nil); got.Exit != 0 {
				t.Fatalf("exit %d: %s", got.Exit, c.Stderr())
			}
			if basetest.Held(t, twin) != theirs {
				t.Error("the other repository changed")
			}
			if got := sessionTestGit(t, w, "show", "HEAD:work.txt"); got != "two" {
				t.Errorf("the project's HEAD holds %q", got)
			}
			if seen, err := os.ReadFile(filepath.Join(w.Root, ".git", "seen")); err != nil || strings.Contains(string(seen), twin) {
				t.Errorf("the commit hook saw %q, %v", seen, err)
			}
		})
	}
}

// The project's own suite is not git: it sees what the caller set.
func TestStoryIntegrateSuiteKeepsGitVars(t *testing.T) {
	f := storyIntegrateCopy(t, storyIntegrateOneStory)
	f.w = basetest.Inherit(f.w, "GIT_PREFIX", "mine/")
	StoryIntegrate(f.w, []string{"--onto", "sprint", "--suite", `printf '%s' "$GIT_PREFIX" > .git/seen`, "--suite-summary", ".git/summary", "s1"})
	if seen, err := os.ReadFile(f.path(".git/seen")); err != nil || string(seen) != "mine/" {
		t.Errorf("the suite saw %q, %v: %s", seen, err, f.c.Stderr())
	}
}

// The two questions other callers may ask are answered for the project, whatever the caller's GIT_DIR names.
func TestSessionArmsAskTheProject(t *testing.T) {
	w, _ := sessionTestWorldToChange(t, sessionTestOne, basetest.OnlyThisTest)
	twin := basetest.Twin(t, w)
	sessionTestGit(t, w, "remote", "add", "origin", "/nowhere/origin.git")
	in := basetest.Inherit(w, "GIT_DIR", twin)
	if met, why := SessionPushArm(in); met || why == "" {
		t.Errorf("the project has a remote and no upstream: %v %q", met, why)
	}
	syncTestPut(t, w, "work.txt", "two\n")
	sessionTestGit(t, basetest.Inherit(w, "GIT_DIR", twin), "add", "work.txt")
	sessionTestGit(t, basetest.Inherit(w, "GIT_DIR", twin), "commit", "-q", "-m", "theirs")
	if dirty, readable := SessionCommitArm(in); !readable || len(dirty) != 1 {
		t.Errorf("the project's change is uncommitted: %q %v", dirty, readable)
	}
}

// Check 5 reads the project's branch. The other repository stands on the branch the snapshot names, so it passed.
func TestSessionPreflightAsksTheProject(t *testing.T) {
	sessionTestNoBudget(t)
	w, c := sessionTestWorldToChange(t, sessionTestSeven, basetest.OnlyThisTest)
	syncTestPut(t, w, "_bmad-output/pipeline-snapshot.md", sessionTestSnapshot(sessionTestStepLine+"- branch: work/seven\n"+sessionTestGateLine, ""))
	twin := basetest.Twin(t, w)
	sessionTestGit(t, w, "checkout", "-q", "-B", "work/other")
	for _, r := range []struct {
		name, value, says string
		exit              int
	}{{"GIT_DIR", w.Root + "/.git", "check 5", 1}, {"GIT_REFERENCE_BACKEND", "files://" + twin, "check 5", 1},
		{"GIT_DIR", twin, "environment's GIT_DIR", 2}, {"GIT_DIR", twin + "/nowhere", "environment's GIT_DIR", 2}} {
		out, errs := len(c.Stdout()), len(c.Stderr())
		if got := SessionPreflight(basetest.Inherit(w, r.name, r.value), nil); got.Exit != r.exit || !strings.Contains(c.Stdout()[out:]+c.Stderr()[errs:], r.says) {
			t.Errorf("%s=%s: exit %d: %s%s", r.name, r.value, got.Exit, c.Stdout()[out:], c.Stderr()[errs:])
		}
	}
}

// A capture names the commit its suite ran on. The suite itself keeps the caller's variables.
func TestSessionCaptureNamesTheProjectsCommit(t *testing.T) {
	w, c := sessionTestWorldToChange(t, sessionTestOne, basetest.OnlyThisTest)
	sessionTestAdmission(t, c)
	twin := basetest.Twin(t, w)
	sessionTestGit(t, w, "commit", "-q", "--allow-empty", "-m", "ahead")
	head := sessionTestGit(t, w, "rev-parse", "HEAD")
	run := func(name, value string) (base.Result, string) {
		os.Remove(w.Root + "/run.txt")
		os.Remove(w.Root + "/ran")
		said := len(c.Stderr())
		got := SessionAdmit(basetest.Inherit(w, name, value), []string{"--capture", "run.txt", "--", "sh", "-c", `printf %s "$` + name + `" > ran`})
		return got, c.Stderr()[said:]
	}
	for name, value := range map[string]string{"GIT_DIR": w.Root + "/.git", "GIT_REFERENCE_BACKEND": "files://" + twin} {
		got, _ := run(name, value)
		held, _ := os.ReadFile(w.Root + "/run.txt")
		if saw, _ := os.ReadFile(w.Root + "/ran"); got.Exit != 0 || !strings.Contains(string(held), head) || string(saw) != value {
			t.Errorf("%s=%s: exit %d, the suite saw %q, the capture %s", name, value, got.Exit, saw, held)
		}
	}
	got, said := run("GIT_DIR", twin)
	if _, err := os.Stat(w.Root + "/ran"); got.Exit != 2 || err == nil || !strings.Contains(said, "environment's GIT_DIR") {
		t.Errorf("another repository: exit %d, the suite ran: %v: %s", got.Exit, err == nil, said)
	}
}

// What a signal sets off undoes the work in the project's own index too, whichever index the caller named.
func TestStateUndoesInTheProjectsIndex(t *testing.T) {
	basetest.Beside(t)
	for _, name := range []string{"GIT_UNREAD", "GIT_INDEX_FILE"} {
		t.Run("sync artifact-paths, "+name, func(t *testing.T) {
			x := syncPathsCopy(t, syncPathsThreeMade)
			twin := basetest.Twin(t, x.w)
			theirs := basetest.Held(t, twin)
			e, after := base.NewExits(), false
			w := basetest.Inherit(x.w, name, twin+"/index").WithExits(e)
			run := w.Run
			w.Run = func(c base.Cmd) base.Out {
				out := run(c)
				if !after && syncPathsIsUpdate(c) {
					after = true
					if p := e.Run(); len(p) > 0 {
						t.Errorf("panics: %v", p)
					}
					out.Exit = 143
				}
				return out
			}
			SyncArtifactPaths(w, []string{"--apply"})
			if !after || !strings.Contains(x.c.Stderr(), "0 moved back, 3 staged") {
				t.Errorf("signalled %v: %s", after, x.c.Stderr())
			}
			if basetest.Held(t, twin) != theirs {
				t.Error("the other repository changed")
			}
		})
		t.Run("story integrate, "+name, func(t *testing.T) {
			f := storyIntegrateCopy(t, storyIntegrateOneStory)
			twin := basetest.Twin(t, f.w)
			theirs := basetest.Held(t, twin)
			before := f.git("status", "--porcelain")
			e, after := base.NewExits(), false
			w := basetest.Inherit(f.w, name, twin+"/index").WithExits(e)
			run := w.Run
			w.Run = func(c base.Cmd) base.Out {
				if after || len(c.Argv) < 2 || c.Argv[1] != "merge" {
					return run(c)
				}
				after = true
				c.Argv = append([]string{"git", "merge", "--no-commit"}, c.Argv[3:]...)
				if out := run(c); out.Exit != 0 || f.git("status", "--porcelain") == before {
					t.Fatalf("the merge left nothing to undo: %s", out.Stderr)
				}
				if p := e.Run(); len(p) > 0 {
					t.Errorf("panics: %v", p)
				}
				return base.Out{Exit: 143}
			}
			func() {
				defer func() { _ = recover() }() // the verb's World ended with the signal
				StoryIntegrate(w, []string{"--onto", "sprint", "s1"})
			}()
			if got := f.git("status", "--porcelain"); !after || got != before {
				t.Errorf("signalled %v, left %q, before %q: %s", after, got, before, f.c.Stderr())
			}
			if basetest.Held(t, twin) != theirs {
				t.Error("the other repository changed")
			}
		})
	}
}

// An empty GIT_DIR names no repository to git, and is not an unset one.
func TestSessionHandoffCommitEmptyGitDir(t *testing.T) {
	w, _ := sessionTestWorld(t)
	syncTestPut(t, w, "work.txt", "two\n")
	head := sessionTestGit(t, w, "rev-parse", "HEAD")
	if r := SessionHandoffCommit(basetest.Inherit(w, "GIT_DIR", ""), nil); r.Exit != 2 || sessionTestGit(t, w, "rev-parse", "HEAD") != head {
		t.Errorf("empty: exit %d", r.Exit)
	}
	if r := SessionHandoffCommit(w, nil); r.Exit != 0 || sessionTestGit(t, w, "rev-parse", "HEAD") == head {
		t.Errorf("unset: exit %d", r.Exit)
	}
}

// A write that would lose most of a snapshot is refused whatever the caller's GIT_DIR names. The conservation check
// refuses such a caller, and `snapshot update` writes where that check cannot judge: it must be asked of the project.
func TestSnapshotUpdateKeepsItemsUnderAnothersGitDir(t *testing.T) {
	for _, name := range []string{"unset", "own", "another", "nothing", "empty"} {
		t.Run(name, func(t *testing.T) {
			w, c := basetest.WorldToChange(t, basetest.OnlyThisTest, basetest.Installed())
			s := &scene{t, w, c}
			var items, args []string
			for i := range 70 {
				items = append(items, fmt.Sprintf("- question %02d is one that nobody has answered so far, and it is long", i))
				if i < 60 {
					args = append(args, "--close-item", fmt.Sprintf("question %02d", i))
				}
			}
			s.put(sceneSnapshot, snapshotWith(items...))
			s.put(sceneImpl+"/gate-metrics.jsonl", fmt.Sprintf("{\"gate\":\"g\",\"sha\":%q}\n", s.commit()))
			before := basetest.Held(t, filepath.Dir(s.abs(sceneSnapshot)))
			twin := basetest.Twin(t, s.w)
			if dir, set := map[string]string{"own": s.w.Root + "/.git", "another": twin, "nothing": twin + "/nowhere", "empty": ""}[name]; set {
				s.w = basetest.Inherit(s.w, "GIT_DIR", dir)
			}
			res := base.Call(s.w, record.SnapshotUpdateVerb, args...)
			if res.Exit != 1 || res.Values["refused"] != record.SnapshotRefusedConservation {
				t.Errorf("exit %d, refused %q: %s", res.Exit, res.Values["refused"], res.PrintedErr)
			}
			if basetest.Held(t, filepath.Dir(s.abs(sceneSnapshot))) != before {
				t.Error("a refused write changed a file")
			}
		})
	}
}
