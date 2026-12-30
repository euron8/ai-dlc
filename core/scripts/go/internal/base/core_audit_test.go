package base_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

const (
	auditStep  = ".claude/skills/ai-dlc/steps/retro.md"
	auditHook  = ".claude/hooks/ai-dlc-core-guard.sh"
	auditList  = ".claude/skills/ai-dlc/core-manifest.md"
	auditMark  = ".claude/.ai-dlc-version"
	auditPull  = "chore(ai-dlc-update): 2.0.0"
	auditOther = "src/app.txt"
)

// A git hook exports GIT_DIR and its like to what it starts. The git commands here write, so they must reach
// the test's own repository and no other, whoever runs the tests; nor may a person's configuration matter.
func init() {
	for _, kv := range os.Environ() {
		if name, _, _ := strings.Cut(kv, "="); strings.HasPrefix(name, "GIT_") {
			os.Unsetenv(name)
		}
	}
	os.Setenv("GIT_CONFIG_GLOBAL", basetest.GitConfig())
	os.Setenv("GIT_CONFIG_SYSTEM", "/dev/null")
}

// auditCmd is a git command in the root, under an identity and settings of its own.
func auditCmd(w base.World, args []string) base.Cmd {
	argv := append([]string{"git", "-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null", "-c", "maintenance.auto=false"}, args...)
	return base.Cmd{Dir: w.Root, Argv: argv, Env: []string{
		"GIT_AUTHOR_NAME=a", "GIT_AUTHOR_EMAIL=a@example.com", "GIT_COMMITTER_NAME=a", "GIT_COMMITTER_EMAIL=a@example.com"}}
}

// auditRun runs git in the root and returns its trimmed output.
func auditRun(t *testing.T, w base.World, args ...string) string {
	t.Helper()
	out := w.Run(auditCmd(w, args))
	if out.Err != nil || out.Exit != 0 {
		t.Fatalf("git %q: %v, exit %d: %s", args, out.Err, out.Exit, out.Stderr)
	}
	return strings.TrimSpace(string(out.Stdout))
}

// auditCommit commits everything in the working tree and returns the commit.
func auditCommit(t *testing.T, w base.World, subject string) string {
	t.Helper()
	auditRun(t, w, "add", "-A")
	auditRun(t, w, "commit", "-q", "--allow-empty", "-m", subject)
	return auditRun(t, w, "rev-parse", "HEAD")
}

func auditDelete(t *testing.T, w base.World, path string) {
	t.Helper()
	if err := os.Remove(filepath.Join(w.Root, path)); err != nil {
		t.Fatal(err)
	}
}

// The states the tests begin from. auditStarted is a layered project with one commit, tagged base, on the branch main.
var (
	auditStarted = basetest.Prepare(auditStart, basetest.Installed())
	// auditTweaked is auditStarted with one uncited edit of core, committed, for the test that rewrites its settings.
	auditTweaked = basetest.Prepare(auditTweak, basetest.Installed())
	// auditTweakedShared is the same state for the tests that write nothing.
	auditTweakedShared = basetest.Share(auditTweak, basetest.Installed())
	// auditSquashing is auditStarted with the update's own commit on the branch update, and its tree merged into
	// main and not yet committed.
	auditSquashing = basetest.Prepare(func(m *basetest.Making) error {
		if err := auditStart(m); err != nil {
			return err
		}
		if err := errors.Join(auditMake(m, "checkout", "-q", "-b", "update"),
			auditLay(m, map[string]string{auditMark: "version: 2.0.0\n", auditStep: "two\n"}),
			os.Remove(filepath.Join(m.World.Root, auditHook))); err != nil {
			return err
		}
		for _, args := range [][]string{{"add", "-A"}, {"commit", "-q", "--allow-empty", "-m", auditPull}, {"checkout", "-q", "main"},
			{"merge", "-q", "--squash", "update"}} {
			if err := auditMake(m, args...); err != nil {
				return err
			}
		}
		return nil
	}, basetest.Installed())
)

func auditTweak(m *basetest.Making) error {
	if err := auditStart(m); err != nil {
		return err
	}
	return errors.Join(auditLay(m, map[string]string{auditStep: "mine\n"}), auditMake(m, "add", "-A"),
		auditMake(m, "commit", "-q", "--allow-empty", "-m", "tweak a step"))
}

func auditStart(m *basetest.Making) error {
	if err := auditLay(m, map[string]string{auditMark: "version: 1.0.0\n", ".claude/skills/ai-dlc/overrides/README.md": "mine\n",
		".claude/skills/ai-dlc/extensions/README.md": "mine\n", auditList: coreTestList, auditStep: "one\n", auditHook: "one\n",
		auditOther: "one\n"}); err != nil {
		return err
	}
	for _, args := range [][]string{{"add", "-A"}, {"commit", "-q", "--allow-empty", "-m", "start"}, {"tag", "base"}} {
		if err := auditMake(m, args...); err != nil {
			return err
		}
	}
	return nil
}

// auditLay is corePut for a preparation.
func auditLay(m *basetest.Making, files map[string]string) error {
	for path, text := range files {
		p := filepath.Join(m.World.Root, path)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			return err
		}
	}
	return nil
}

// auditMake is auditRun for a preparation.
func auditMake(m *basetest.Making, args ...string) error {
	out := m.World.Run(auditCmd(m.World, args))
	if out.Err != nil || out.Exit != 0 {
		return fmt.Errorf("git %q: %v, exit %d: %s", args, out.Err, out.Exit, out.Stderr)
	}
	return nil
}

// auditProject is a copy of auditStarted for a test that changes it with git.
func auditProject(t *testing.T, why basetest.WhyChange) (base.World, *basetest.Control) {
	t.Helper()
	w, c, _ := auditStarted.CopyToChange(t, why)
	return w, c
}

// auditOperator stands in for the verb that answers for the operator. It returns the questions it was asked.
func auditOperator(t *testing.T, accepted base.Result, releases map[string]int) *[]string {
	t.Helper()
	asked := &[]string{}
	basetest.Stub(t, "check escalation-resolution", func(w base.World, args []string) base.Result {
		*asked = append(*asked, strings.Join(args, " "))
		w.Stdout.Write([]byte("stub answer\n"))
		w.Stderr.Write([]byte("stub trouble\n"))
		if len(args) == 1 && args[0] == "accepted" {
			return accepted
		}
		if len(args) == 3 && args[0] == "releases" && args[1] == "CORE-EDIT" {
			if exit, ok := releases[args[2]]; ok {
				return base.Result{Exit: exit}
			}
			return base.Result{Exit: 1}
		}
		t.Errorf("asked %q", args)
		return base.Result{Exit: 2}
	})
	return asked
}

// auditWant runs the audit and checks its exit and what it printed.
func auditWant(t *testing.T, w base.World, c *basetest.Control, exit int, says []string, args ...string) {
	t.Helper()
	out, errs := len(c.Stdout()), len(c.Stderr())
	got := base.PathsCoreAudit(w, args)
	all := c.Stdout()[out:] + c.Stderr()[errs:]
	if got.Exit != exit {
		t.Errorf("exit %d, want %d:\n%s", got.Exit, exit, all)
	}
	if all == "" {
		t.Error("nothing was printed")
	}
	for _, s := range says {
		if !strings.Contains(all, s) {
			t.Errorf("does not say %q:\n%s", s, all)
		}
	}
	if exit != 0 && strings.Contains(all, "PASS") || strings.Contains(all, "DORMANT") && strings.Contains(all, "PASS") {
		t.Errorf("says PASS:\n%s", all)
	}
}

func TestPathsCoreAuditDormant(t *testing.T) {
	for _, gone := range []string{auditMark, ".claude/skills/ai-dlc/overrides/README.md", ".claude/skills/ai-dlc/extensions/README.md"} {
		w, c := auditProject(t, basetest.OnlyThisTest)
		auditDelete(t, w, gone)
		auditCommit(t, w, "without it")
		corePut(t, w, auditStep, "edited\n")
		auditCommit(t, w, "edit")
		auditWant(t, w, c, 0, []string{"DORMANT"}, "HEAD~1")
	}
}

func TestPathsCoreAuditClean(t *testing.T) {
	w, c := auditProject(t, basetest.BetweenRuns)
	auditWant(t, w, c, 0, []string{"N/A"}, "base")
	corePut(t, w, auditOther, "two\n")
	auditCommit(t, w, "work")
	auditWant(t, w, c, 0, []string{"PASS"}, "base", "HEAD")
}

func TestPathsCoreAuditReconcile(t *testing.T) {
	w, c := auditProject(t, basetest.OnlyThisTest)
	corePut(t, w, auditStep, "two\n")
	auditCommit(t, w, auditPull)
	auditWant(t, w, c, 0, []string{"PASS", auditStep}, "base")
}

// auditSquash leaves the update's own commit on the branch update, and its tree on main under another
// subject.
func auditSquash(t *testing.T, change func(w base.World)) (base.World, *basetest.Control) {
	t.Helper()
	w, c, _ := auditSquashing.CopyToChange(t, basetest.OnlyThisTest)
	change(w)
	auditCommit(t, w, "Update AI/DLC (#12)")
	return w, c
}

func TestPathsCoreAuditSquash(t *testing.T) {
	w, c := auditSquash(t, func(base.World) {})
	auditWant(t, w, c, 0, []string{"PASS (content arm)", auditStep, auditHook}, "base")
}

func TestPathsCoreAuditSquashChanged(t *testing.T) {
	auditOperator(t, base.Result{Exit: 1}, nil)
	for name, change := range map[string]func(t *testing.T, w base.World){
		"content": func(t *testing.T, w base.World) { corePut(t, w, auditStep, "two, and mine\n") },
		"mode": func(t *testing.T, w base.World) {
			if err := os.Chmod(filepath.Join(w.Root, auditStep), 0o755); err != nil {
				t.Fatal(err)
			}
		},
		"stamp": func(t *testing.T, w base.World) { corePut(t, w, auditMark, "version: 2.0.1\n") },
	} {
		t.Run(name, func(t *testing.T) {
			w, c := auditSquash(t, func(w base.World) { change(t, w) })
			says := []string{"FAIL", auditStep}
			if name == "stamp" {
				says = append(says, "no reconcile commit with the same installed stamp")
			}
			auditWant(t, w, c, 1, says, "base")
		})
	}
}

// A reconcile inside the range does not vouch for a later commit of the same range.
func TestPathsCoreAuditReconcileInRange(t *testing.T) {
	auditOperator(t, base.Result{Exit: 1}, nil)
	w, c := auditProject(t, basetest.OnlyThisTest)
	corePut(t, w, auditStep, "two\n")
	auditCommit(t, w, auditPull)
	corePut(t, w, auditStep, "three\n")
	auditCommit(t, w, "edit")
	corePut(t, w, auditStep, "two\n")
	again := auditCommit(t, w, "put back")
	auditWant(t, w, c, 1, []string{"FAIL", again + " " + auditStep + " ::"}, "base")
}

// auditEdited reads the shared tweaked project, and gives the commit that edited core.
func auditEdited(t *testing.T) (base.World, *basetest.Control, string) {
	t.Helper()
	w, c, _ := auditTweakedShared.ReadOnly(t)
	return w, c, auditRun(t, w, "rev-parse", "HEAD")
}

func TestPathsCoreAuditEdit(t *testing.T) {
	asked := auditOperator(t, base.Result{Exit: 1}, nil)
	w, c, sha := auditEdited(t)
	auditWant(t, w, c, 1, []string{"FAIL", sha, auditStep, "tweak a step"}, "base")
	if got := strings.Join(*asked, "|"); got != "accepted|releases CORE-EDIT "+auditStep {
		t.Errorf("asked %q", got)
	}
}

// The answer is the same from a subdirectory, and under configuration that changes what git prints.
func TestPathsCoreAuditFromSubdir(t *testing.T) {
	auditOperator(t, base.Result{Exit: 1}, nil)
	w, c, _ := auditTweaked.Copy(t, basetest.In("some/subdir"))
	sha := auditRun(t, w, "rev-parse", "HEAD")
	corePut(t, w, ".git/config", "[core]\n\trepositoryformatversion = 0\n\tbare = false\n\tquotePath = true\n"+
		"[diff]\n\trelative = true\n\trenames = true\n[log]\n\tshowRoot = false\n\tshowSignature = true\n[i18n]\n\tlogOutputEncoding = UTF-16\n")
	auditWant(t, w, c, 1, []string{"FAIL", sha, auditStep}, "base")
}

// The project audited is the World's root, not the repository the caller stands in.
func TestPathsCoreAuditFromElsewhere(t *testing.T) {
	auditOperator(t, base.Result{Exit: 1}, nil)
	w, c, sha := auditEdited(t)
	other, _ := basetest.World(t)
	w.Cwd, w.FS, w.Run = other.Cwd, other.FS, other.Run
	auditWant(t, w, c, 1, []string{"FAIL", sha}, "base")
}

func TestPathsCoreAuditCitation(t *testing.T) {
	auditOperator(t, base.Result{}, nil)
	w, c, sha := auditEdited(t)
	auditWant(t, w, c, 0, []string{"PASS (with citation)", "stub answer", sha, "only that one is present"}, "base")
}

func TestPathsCoreAuditCitationUnknown(t *testing.T) {
	for name, r := range map[string]base.Result{"exit 2": {Exit: 2}, "a skip": {Status: "SKIP", Reason: "empty"}} {
		t.Run(name, func(t *testing.T) {
			auditOperator(t, r, nil)
			w, c, _ := auditEdited(t)
			auditWant(t, w, c, 2, nil, "base")
			if !strings.Contains(c.Stderr(), "stub trouble") {
				t.Errorf("the called verb's reason is lost: %s", c.Stderr())
			}
		})
	}
	t.Run("not built", func(t *testing.T) {
		w, c, _ := auditEdited(t)
		auditWant(t, w, c, 2, []string{"not built"}, "base")
	})
}

func TestPathsCoreAuditTimedDecision(t *testing.T) {
	const skill = ".claude/skills/ai-dlc/SKILL.md"
	for _, c := range []struct {
		name     string
		edits    []string
		releases map[string]int
		exit     int
		says     []string
	}{
		{"every path named", []string{auditStep, skill}, map[string]int{auditStep: 0, skill: 0}, 0, []string{"PASS (timed decision)", auditStep, skill}},
		{"one path not named", []string{auditStep, skill}, map[string]int{auditStep: 0}, 1, []string{"FAIL", "cleared by a timed decision:\n  " + auditStep}},
		{"a chain path", []string{auditStep, auditHook}, map[string]int{auditStep: 0, auditHook: 0}, 1, []string{"FAIL", auditHook + " (in the verifying chain"}},
		{"no answer for one", []string{auditStep, skill}, map[string]int{auditStep: 0, skill: 2}, 2, []string{"stub trouble"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			asked := auditOperator(t, base.Result{Exit: 1}, c.releases)
			w, ctl := auditProject(t, basetest.OnlyThisTest)
			for _, p := range c.edits {
				corePut(t, w, p, "mine\n")
			}
			auditCommit(t, w, "edit")
			auditWant(t, w, ctl, c.exit, c.says, "base")
			if strings.Contains(strings.Join(*asked, "|"), auditHook) {
				t.Errorf("a timed decision was asked for a chain path: %q", *asked)
			}
		})
	}
}

// A range that takes its own edit out of the manifest is judged by the manifest it started from.
func TestPathsCoreAuditShrunkManifest(t *testing.T) {
	auditOperator(t, base.Result{Exit: 1}, nil)
	w, c := auditProject(t, basetest.OnlyThisTest)
	corePut(t, w, auditList, "core_manifest:\n  - SKILL.md\n")
	corePut(t, w, auditStep, "mine\n")
	sha := auditCommit(t, w, "tidy")
	auditWant(t, w, c, 1, []string{"FAIL", sha + " " + auditStep + " ::", sha + " " + auditList + " ::"}, "base")
}

func TestPathsCoreAuditManifestAtBase(t *testing.T) {
	auditOperator(t, base.Result{Exit: 1}, nil)
	t.Run("none: the working tree's, with a note", func(t *testing.T) {
		w, c := auditProject(t, basetest.OnlyThisTest)
		auditDelete(t, w, auditList)
		auditCommit(t, w, "no manifest")
		corePut(t, w, auditList, coreTestList)
		corePut(t, w, auditStep, "mine\n")
		auditCommit(t, w, "edit")
		auditWant(t, w, c, 1, []string{"NOTE", "FAIL", auditStep}, "HEAD~1")
	})
	t.Run("one with no list is not passed over", func(t *testing.T) {
		w, c := auditProject(t, basetest.OnlyThisTest)
		corePut(t, w, auditList, "nothing\n")
		auditCommit(t, w, "no list")
		corePut(t, w, auditList, coreTestList)
		corePut(t, w, auditStep, "mine\n")
		auditCommit(t, w, "edit")
		auditWant(t, w, c, 2, []string{"cannot audit"}, "HEAD~1")
	})
	t.Run("setup sites brings its fixture list", func(t *testing.T) {
		w, c := auditProject(t, basetest.OnlyThisTest)
		auditDelete(t, w, auditList)
		corePut(t, w, ".claude/skills/ai-dlc-update/reconcile/setup-sites.md", "core_manifest:\n  - core/hooks/*\n")
		corePut(t, w, ".claude/skills/ai-dlc-update/fixture-manifest.md", "core_manifest:\n  - core/fixtures/one/**\n")
		auditCommit(t, w, "older layout")
		corePut(t, w, "tests/fixtures/one/run", "mine\n")
		auditCommit(t, w, "edit")
		auditWant(t, w, c, 1, []string{"FAIL", "tests/fixtures/one/run"}, "HEAD~1")
	})
}

func TestPathsCoreAuditNames(t *testing.T) {
	auditOperator(t, base.Result{Exit: 1}, nil)
	t.Run("a quoted core path", func(t *testing.T) {
		w, c := auditProject(t, basetest.OnlyThisTest)
		corePut(t, w, ".claude/skills/ai-dlc/steps/a\tb.md", "mine\n")
		auditCommit(t, w, "edit")
		auditWant(t, w, c, 2, []string{`steps/a\tb.md`}, "base")
	})
	t.Run("a non-ASCII core path", func(t *testing.T) {
		w, c := auditProject(t, basetest.OnlyThisTest)
		corePut(t, w, ".claude/skills/ai-dlc/steps/\u65e5.md", "mine\n")
		auditCommit(t, w, "edit")
		auditWant(t, w, c, 1, []string{"FAIL", "steps/\u65e5.md"}, "base")
	})
	t.Run("a core path renamed away", func(t *testing.T) {
		w, c := auditProject(t, basetest.OnlyThisTest)
		auditRun(t, w, "mv", auditStep, "src/retro.md")
		auditCommit(t, w, "move")
		auditWant(t, w, c, 1, []string{"FAIL", auditStep}, "base")
	})
}

// A merge of a reconcile is no edit; a merge that changes core itself is one.
func TestPathsCoreAuditMerge(t *testing.T) {
	auditOperator(t, base.Result{Exit: 1}, nil)
	merge := func(t *testing.T, edit bool) (base.World, *basetest.Control, string) {
		w, c := auditProject(t, basetest.OnlyThisTest)
		auditRun(t, w, "checkout", "-q", "-b", "update")
		corePut(t, w, auditStep, "two\n")
		auditCommit(t, w, auditPull)
		auditRun(t, w, "checkout", "-q", "main")
		corePut(t, w, auditOther, "two\n")
		auditCommit(t, w, "work")
		auditRun(t, w, "merge", "-q", "--no-ff", "--no-commit", "update")
		if edit {
			corePut(t, w, auditStep, "mine\n")
		}
		return w, c, auditCommit(t, w, "Merge update")
	}
	w, c, _ := merge(t, false)
	auditWant(t, w, c, 0, []string{"PASS"}, "base")
	w, c, sha := merge(t, true)
	auditWant(t, w, c, 1, []string{"FAIL", sha}, "base")
}

func TestPathsCoreAuditCannotRun(t *testing.T) {
	w, c := auditProject(t, basetest.BetweenRuns)
	auditWant(t, w, c, 2, []string{"no-such-ref"}, "no-such-ref")
	auditWant(t, w, c, 2, []string{"other-ref"}, "base", "other-ref")
	auditWant(t, w, c, 2, []string{"--all"}, "--all")
	for _, args := range [][]string{nil, {""}, {"base", ""}, {"a", "b", "c"}} {
		auditWant(t, w, c, 2, []string{"usage:"}, args...)
	}
	// Two histories with nothing in common have no three-dot comparison: that is no clean range.
	auditRun(t, w, "checkout", "-q", "--orphan", "alone")
	corePut(t, w, auditStep, "mine\n")
	auditCommit(t, w, "alone")
	auditWant(t, w, c, 2, []string{"cannot audit"}, "base")

	if err := os.RemoveAll(filepath.Join(w.Root, ".git")); err != nil {
		t.Fatal(err)
	}
	w, c = auditOutside(t, w)
	auditWant(t, w, c, 2, []string{"git repository"}, "base")
}

// auditOutside gives the World a fresh Control, so that earlier output is not read again.
func auditOutside(t *testing.T, w base.World) (base.World, *basetest.Control) {
	t.Helper()
	fresh, c := basetest.World(t, basetest.Installed())
	fresh.Root, fresh.Cwd, fresh.Run = w.Root, w.Cwd, w.Run
	return fresh, c
}

// A merge that puts an old release's core file back lists the path under no commit: the merge's content is
// one parent's, and that parent's commits are before the base. The path is still an edit of core, judged at
// the head: refused with no citation, and passed when the tree keeps the update's file.
func TestPathsCoreAuditMergeTakesAnOldSide(t *testing.T) {
	auditOperator(t, base.Result{Exit: 1}, nil)
	// merged builds: the first release, the update (the base), one commit of work, then a merge whose
	// second parent is the first release's commit. An ancestor cannot be merged by `git merge`, so the
	// merge commit is written directly from the working tree.
	merged := func(t *testing.T, takeOld bool) (base.World, *basetest.Control, string) {
		w, c := auditProject(t, basetest.OnlyThisTest)
		old := auditRun(t, w, "rev-parse", "HEAD")
		corePut(t, w, auditStep, "two\n")
		auditCommit(t, w, auditPull)
		auditRun(t, w, "tag", "-f", "base")
		corePut(t, w, auditOther, "work\n")
		auditCommit(t, w, "work")
		if takeOld {
			corePut(t, w, auditStep, "one\n")
		}
		auditRun(t, w, "add", "-A")
		sha := auditRun(t, w, "commit-tree", auditRun(t, w, "write-tree"), "-p", "HEAD", "-p", old, "-m", "Merge the old line")
		auditRun(t, w, "reset", "-q", "--hard", sha)
		return w, c, sha
	}
	w, c, sha := merged(t, true)
	if listed := auditRun(t, w, "log", "-c", "--no-renames", "--root", "--name-only", "--format=", "base..HEAD"); strings.Contains(listed, auditStep) {
		t.Fatalf("the seed is wrong: a commit of the range lists the path: %q", listed)
	}
	auditWant(t, w, c, 1, []string{"FAIL", sha, auditStep, "no commit of the range lists this path"}, "base")
	// Nearest quiet case: the same merge, with the update's file kept: no core path changes.
	w, c, _ = merged(t, false)
	auditWant(t, w, c, 0, []string{"PASS"}, "base")
}

// The range is the project's own: a repository in which the base stands on its HEAD answered that nothing changed.
func TestPathsCoreAuditRefusesAnothersGitDir(t *testing.T) {
	auditOperator(t, base.Result{Exit: 1}, nil)
	w, c, _ := auditEdited(t)
	// The twin is this repository with its branch put back on the base.
	twin := basetest.Twin(t, w)
	if err := os.WriteFile(filepath.Join(twin, "refs", "heads", "main"), []byte(auditRun(t, w, "rev-parse", "base")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	auditWant(t, basetest.Inherit(w, "GIT_DIR", twin), c, 2, []string{"cannot audit", "GIT_DIR names"}, "base")
	auditWant(t, basetest.Inherit(w, "GIT_DIR", w.Root+"/.git"), c, 1, []string{"FAIL"}, "base")
	auditWant(t, basetest.Inherit(w, "GIT_REFERENCE_BACKEND", "files://"+twin), c, 1, []string{"FAIL"}, "base")
}
