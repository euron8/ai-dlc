package state

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
	"ai-dlc/internal/steer"
)

const sessionTestID = "-c user.name=t -c user.email=t@example.invalid -c commit.gpgsign=false -c core.autocrlf=false"

// sessionTestGit runs git through the World and fails the test unless it exits 0.
func sessionTestGit(t *testing.T, w base.World, args ...string) string {
	t.Helper()
	out := base.Git(w, w.Root, append(strings.Fields(sessionTestID), args...)...)
	if out.Err != nil || out.Exit != 0 {
		t.Fatalf("git %v: %v exit %d: %s", args, out.Err, out.Exit, out.Stderr)
	}
	return strings.TrimRight(string(out.Stdout), "\n")
}

// sessionTestHome gives every program a test starts a home and a temporary directory of its own.
func sessionTestHome(t *testing.T) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("TMPDIR", t.TempDir())
}

// The states the session tests begin from: a project with one commit, in each layout, and the one of the remedy (session_blocked_test.go).
var (
	sessionTestOne          = basetest.Prepare(sessionTestFirst)
	sessionTestOneInstalled = basetest.Prepare(sessionTestFirst, basetest.Installed())
	sessionTestOneRemote    = basetest.Prepare(func(m *basetest.Making) error { return errors.Join(sessionTestFirst(m), sessionTestRemote(m)) })

	// sessionTestStory has a linked worktree on the branch story.
	sessionTestStory = basetest.Prepare(func(m *basetest.Making) error {
		return errors.Join(sessionTestFirst(m), sessionTestGits(m.World, []string{"worktree", "add", "-q", "-b", "story", m.Place("story")}))
	})
)

// sessionTestRemote names a remote that is nowhere.
func sessionTestRemote(m *basetest.Making) error {
	return sessionTestGits(m.World, []string{"remote", "add", "o", "/nowhere"})
}

func sessionTestFirst(m *basetest.Making) error {
	return sessionTestCommit(m.World, "first", map[string]string{"work.txt": "one\n"})
}

// sessionTestCommit writes files into the project of w and commits all that is there, ignored or not.
func sessionTestCommit(w base.World, message string, files map[string]string) error {
	if err := sessionTestFiles(w, files); err != nil {
		return err
	}
	return sessionTestGits(w, []string{"add", "-A", "-f"}, []string{"commit", "-q", "-m", message})
}

func sessionTestFiles(w base.World, files map[string]string) error {
	for rel, text := range files {
		at := filepath.Join(w.Root, rel)
		if err := errors.Join(os.MkdirAll(filepath.Dir(at), 0o755), os.WriteFile(at, []byte(text), 0o644)); err != nil {
			return err
		}
	}
	return nil
}

// sessionTestGits runs git in the project of w, one command after another, for a preparation, which has no test to fail.
func sessionTestGits(w base.World, commands ...[]string) error {
	for _, args := range commands {
		if out := base.Git(w, w.Root, append(strings.Fields(sessionTestID), args...)...); out.Err != nil || out.Exit != 0 {
			return fmt.Errorf("git %q: %v exit %d: %s", args, out.Err, out.Exit, out.Stderr)
		}
	}
	return nil
}

// sessionTestWorld is a World over a copy of sessionTestOne, whose commands commit under a made-up name.
func sessionTestWorld(t *testing.T, opts ...basetest.Option) (base.World, *basetest.Control) {
	t.Helper()
	return sessionTestCopy(t, sessionTestOne, opts...)
}

// sessionTestWorldToChange is the same for a test that changes the repository with git, and says why.
func sessionTestWorldToChange(t *testing.T, made *basetest.Prepared, why basetest.WhyChange, opts ...basetest.Option) (base.World, *basetest.Control) {
	t.Helper()
	sessionTestHome(t)
	w, c, _ := made.CopyToChange(t, why, opts...)
	return sessionTestNamed(w), c
}

func sessionTestCopy(t *testing.T, made *basetest.Prepared, opts ...basetest.Option) (base.World, *basetest.Control) {
	t.Helper()
	sessionTestHome(t)
	w, c, _ := made.Copy(t, opts...)
	return sessionTestNamed(w), c
}

func sessionTestNamed(w base.World) base.World {
	run := w.Run
	w.Run = func(c base.Cmd) base.Out {
		c.Env = append([]string{"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.invalid",
			"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.invalid"}, c.Env...)
		return run(c)
	}
	return w
}

func sessionTestWant(t *testing.T, label string, r base.Result, exit int, outcome string) {
	t.Helper()
	if r.Exit != exit || r.Values[sessionOutcome] != outcome || r.Status != "" {
		t.Fatalf("%s: exit %d outcome %q status %q, want exit %d outcome %q", label, r.Exit, r.Values[sessionOutcome], r.Status, exit, outcome)
	}
}

func sessionTestHas(t *testing.T, label, text string, want ...string) {
	t.Helper()
	for _, s := range want {
		if !strings.Contains(text, s) {
			t.Errorf("%s: %q is not in:\n%s", label, s, text)
		}
	}
}

// Every row of this unit names a verb the package registers, but the one for the probe, which only
// programs asked and which has no verb.
func TestSessionReplaced(t *testing.T) {
	names := base.Names()
	rows, bare := 0, 0
	for _, old := range []string{"handoff-run", "resume-preflight", "step-resume-ranges", "suite-admission"} {
		for _, r := range base.Replaced("core/scripts/" + old + ".sh") {
			rows++
			if r.Verb == "" {
				bare++
				if old != "suite-admission" || r.Form != "--probe"+"-only" {
					t.Errorf("%s %q names no verb", old, r.Form)
				}
				continue
			}
			if verb, ok := strings.CutPrefix(r.Verb, "ai-"+"dlc "); !ok || !slices.Contains(names, verb) {
				t.Errorf("%s %q: no verb %q", old, r.Form, r.Verb)
			}
		}
	}
	if rows != 8 || bare != 1 {
		t.Errorf("%d rows, %d without a verb; want 8 and 1", rows, bare)
	}
}

func TestSessionNames(t *testing.T) {
	if SessionClearPauseVerb != steer.VerbSessionClearPause {
		t.Error("the steering audit counts another command than the one that clears the flag")
	}
	names := base.Names()
	for _, v := range []string{SessionHandoffCommitVerb, SessionHandoffFinishVerb, SessionHandoffBlockedVerb, SessionClearPauseVerb,
		SessionPreflightVerb, SessionResumeRangesVerb, SessionAdmitVerb} {
		if !slices.Contains(names, v) {
			t.Errorf("%q is not registered", v)
		}
	}
}

const sessionTestStep = "# Step\n\nintro\n\n## Resume\n\n| Value | Section |\n|---|---|\n| `one` | x |\n| `two` | y |\n\n## Body\n\n### one. First\na\n\n#### deeper\nb\n\n### note\nc\n\n### two. Second\nd\n"

func TestSessionResumeRanges(t *testing.T) {
	f := func(s string) string { return strings.ReplaceAll(s, "~", "```") }
	for name, c := range map[string]struct{ value, text, want string }{
		"a row":                             {"s.md#one", sessionTestStep, "1-11 14-22\n"},
		"the last row, to the end":          {"s.md#two", sessionTestStep, "1-11 23-24\n"},
		"no line feed at the end":           {"s.md#two", strings.TrimSuffix(sessionTestStep, "\n"), "1-11 23-24\n"},
		"a value that is no row":            {"s.md#note", sessionTestStep, ""},
		"no Resume":                         {"s.md#one", strings.Replace(sessionTestStep, "## Resume", "## Resumes", 1), ""},
		"Resume with a carriage return":     {"s.md#one", strings.Replace(sessionTestStep, "## Resume", "## Resume\r", 1), "1-11 14-22\n"},
		"Resume and a wide space":           {"s.md#one", strings.Replace(sessionTestStep, "## Resume", "## Resume\u00a0", 1), ""},
		"a row behind a wide space":         {"s.md#one", strings.Replace(sessionTestStep, "| `one`", "|\u3000`one`", 1), ""},
		"a row behind a tab":                {"s.md#one", strings.Replace(sessionTestStep, "| `one`", "|\t`one`", 1), "1-11 14-22\n"},
		"two headings":                      {"s.md#one", sessionTestStep + "### one. Again\n", ""},
		"a second heading in a fence":       {"s.md#one", sessionTestStep + f("~\n### one. Again\n~\n"), "1-11 14-22\n"},
		"a row in a fence":                  {"s.md#one", strings.Replace(sessionTestStep, "| `one` | x |\n", f("~\n| `one` | x |\n~\n"), 1), ""},
		"the only heading in a fence":       {"s.md#one", strings.Replace(sessionTestStep, "### one. First\n", f("~\n### one. First\n~\n"), 1), ""},
		"a tilde fence":                     {"s.md#one", strings.Replace(sessionTestStep, "a\n", "~~~\n## not a heading\n~~~\n", 1), "1-11 14-24\n"},
		"a heading of a higher level":       {"s.md#one", strings.Replace(sessionTestStep, "c\n", "# up\nc\n", 1), "1-11 14-20\n"},
		"the section before the head's end": {"s.md#one", "### one. x\n\n## Resume\n| `one` | x |\n## Body\n", ""},
		// The shell's reading ends the longer fence at the shorter one inside it, and would cut the section
		// at the heading that is still in the fence.
		"a fence inside a longer one": {"s.md#one", strings.Replace(sessionTestStep, "a\n", f("~`\n~\n~\n~\n# not a heading\n~`\n"), 1), ""},
	} {
		got, err := SessionResumeRanges(c.value, []byte(c.text), false)
		if err != nil || got != c.want {
			t.Errorf("%s: %q, %v; want %q", name, got, err, c.want)
		}
	}
	got, err := SessionResumeRanges("s.md#one", []byte(sessionTestStep+f("~\n### hidden\n~\n")), true)
	if want := "1-11 14-22\n14: ### one. First\n20: ### note\n23: ### two. Second\n"; err != nil || got != want {
		t.Errorf("with headings: %q, %v", got, err)
	}
	for _, v := range []string{"", "s.md", "s.txt#one", "a/s.md#one", "s.md#", "s.md#a b", "s.md#one\n", "s.md#\u00e9"} {
		if got, err := SessionResumeRanges(v, []byte(sessionTestStep), true); err == nil || got != "" {
			t.Errorf("value %q answered %q", v, got)
		}
	}
	if got, err := SessionResumeRanges("s.md#one", []byte(sessionTestStep+"\x00"), false); err == nil || got != "" {
		t.Errorf("a step file with a NUL answered %q", got)
	}
}

func TestSessionResumeRangesVerb(t *testing.T) {
	w, c := basetest.World(t, basetest.In("sub"))
	syncTestPut(t, w, "sub/s.md", sessionTestStep)
	syncTestPut(t, w, "sub/none.md", "# x\n")
	if err := os.Mkdir(filepath.Join(w.Cwd, "d.md"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/dev/null", filepath.Join(w.Cwd, "null.md")); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{"s.md", w.Cwd + "/s.md"} {
		before := c.Stdout()
		if r := SessionResumeRangesRun(w, []string{"s.md#one", file}); r.Exit != 0 || c.Stdout() != before+"1-11 14-22\n" {
			t.Errorf("%s: %+v %q", file, r, c.Stdout())
		}
	}
	before := c.Stdout()
	if r := SessionResumeRangesRun(w, []string{"none.md#one", "none.md"}); r.Exit != 0 || r.Status != "" {
		t.Errorf("no ranges: %+v", r)
	}
	for _, args := range [][]string{{}, {"s.md#one"}, {"s.md#one", "s.md", "--heading"}, {"s.md#one", "none.md"}, {"gone.md#one", "gone.md"},
		{"d.md#one", "d.md"}, {"null.md#one", "null.md"}, {"s.md", "s.md"}} {
		if r := SessionResumeRangesRun(w, args); r.Exit != 2 {
			t.Errorf("%v: %+v", args, r)
		}
	}
	if c.Stdout() != before {
		t.Errorf("a refusal, or no ranges, printed %q", strings.TrimPrefix(c.Stdout(), before))
	}
}

func sessionTestHooks(t *testing.T, w base.World, name, body string) {
	t.Helper()
	syncTestPut(t, w, ".git/hooks/"+name, "#!/bin/sh\n"+body)
	syncTestChmod(t, w, ".git/hooks/"+name, 0o755)
}

func TestSessionHandoffCommit(t *testing.T) {
	w, c := sessionTestWorldToChange(t, sessionTestOne, basetest.BetweenRuns)
	head := func() string { return sessionTestGit(t, w, "rev-parse", "HEAD") }
	first := head()
	sessionTestWant(t, "a clean tree", SessionHandoffCommit(w, nil), 0, sessionNothingToCommit)
	if head() != first {
		t.Fatal("a clean tree made a commit")
	}

	syncTestPut(t, w, "work.txt", "two\n")
	syncTestPut(t, w, "new/file.txt", "x\n")
	syncTestPut(t, w, record.OutputName+"/notes.md", "x\n")
	syncTestPut(t, w, ".claude/settings.local.json", "{}\n")
	syncTestPut(t, w, ".claude/worktrees/a/f", "x\n")
	syncTestPut(t, w, ".claude/worktrees-not/f", "x\n")
	sessionTestWant(t, "work", SessionHandoffCommit(w, nil), 0, sessionCommitted)
	if got := sessionTestGit(t, w, "show", "--name-only", "--format=%s", "HEAD"); got != SessionHandoffSubject+"\n\n.claude/worktrees-not/f\n"+record.OutputName+"/notes.md\nnew/file.txt\nwork.txt" {
		t.Errorf("committed:\n%s", got)
	}
	sessionTestHas(t, "stdout", c.Stdout(), "NEXT: git push -u origin HEAD")

	// Both paths ignored: git add would fail on an exclusion that names one.
	syncTestPut(t, w, ".gitignore", ".claude/worktrees\n.claude/settings.local.json\n")
	sessionTestWant(t, "ignored", SessionHandoffCommit(w, nil), 0, sessionCommitted)

	// A tracked settings file stays as HEAD has it, staged or not.
	sessionTestGit(t, w, "add", "-f", ".claude/settings.local.json")
	sessionTestGit(t, w, "commit", "-q", "-m", "tracked")
	syncTestPut(t, w, ".claude/settings.local.json", "{\"a\":1}\n")
	sessionTestGit(t, w, "add", "-f", ".claude/settings.local.json")
	sessionTestWant(t, "a tracked settings file", SessionHandoffCommit(w, nil), 0, sessionNothingToCommit)
	if got := sessionTestGit(t, w, "show", "HEAD:.claude/settings.local.json"); got != "{}" {
		t.Errorf("HEAD holds %q", got)
	}

	// A refusing hook: nothing is committed and what it printed is passed on.
	sessionTestHooks(t, w, "pre-commit", "echo said on out; echo said on err >&2; exit 1\n")
	syncTestPut(t, w, "work.txt", "three\n")
	at := head()
	sessionTestWant(t, "a refusing hook", SessionHandoffCommit(w, nil), 1, sessionGitRefused)
	sessionTestHas(t, "the hook's words", c.Stderr(), "said on out", "said on err", "never --no-verify")
	if head() != at {
		t.Error("the hook was skipped")
	}

	// A commit that was not started: the reason is printed, and no hook is blamed.
	run := w.Run
	w.Run = func(c base.Cmd) base.Out {
		if len(c.Argv) > 1 && c.Argv[1] == "commit" {
			return base.Out{Exit: -1, Err: errors.New("git was not started: no room")}
		}
		return run(c)
	}
	before := len(c.Stderr())
	sessionTestWant(t, "a commit that was not started", SessionHandoffCommit(w, nil), 1, sessionGitRefused)
	if said := c.Stderr()[before:]; !strings.Contains(said, "git commit was not run: git was not started: no room. Run ") || strings.Contains(said, "hook may") {
		t.Errorf("a commit that was not started: %q", said)
	}
	w.Run = run

	// A hook that dirties the tree after the commit: the path is named.
	sessionTestHooks(t, w, "pre-commit", "exit 0\n")
	sessionTestHooks(t, w, "post-commit", "echo x > late.txt\n")
	sessionTestWant(t, "dirty after the commit", SessionHandoffCommit(w, nil), 1, sessionDirty)
	sessionTestHas(t, "the dirty path", c.Stderr(), "?? late.txt")

	if r := SessionHandoffCommit(w, []string{"x"}); r.Exit != 2 {
		t.Errorf("an argument: %+v", r)
	}
	gone := w
	gone.Root = t.TempDir()
	if r := SessionHandoffCommit(gone, nil); r.Exit != 2 {
		t.Errorf("no repository: %+v", r)
	}
}

// A project below the top of its repository commits the whole repository and leaves out its own two paths.
func TestSessionHandoffCommitBelowTheTop(t *testing.T) {
	w, _ := sessionTestWorld(t)
	sub := w
	sub.Root = filepath.Join(w.Root, "app")
	syncTestPut(t, w, "app/x", "x\n")
	syncTestPut(t, w, "beside", "x\n")
	syncTestPut(t, w, "app/.claude/settings.local.json", "{}\n")
	sessionTestWant(t, "below the top", SessionHandoffCommit(sub, nil), 0, sessionCommitted)
	if got := sessionTestGit(t, w, "show", "--name-only", "--format=", "HEAD"); got != "app/x\nbeside" {
		t.Errorf("committed %q", got)
	}
	syncTestPut(t, w, record.OutputName+"/x", "x\n") // the top's, not this project's
	if dirty, ok := SessionCommitArm(sub); !ok || len(dirty) != 1 {
		t.Errorf("dirty %q, %v", dirty, ok)
	}
}

// From a second worktree of the repository the commit is that worktree's own.
func TestSessionHandoffCommitWorktree(t *testing.T) {
	sessionTestHome(t)
	w, _, places := sessionTestStory.Copy(t)
	w = sessionTestNamed(w)
	first, tree := sessionTestGit(t, w, "rev-parse", "HEAD"), places["story"]
	seat := w
	seat.Root, seat.Cwd, seat.FS = tree, tree, base.OSFS(tree)
	syncTestPut(t, seat, "story.txt", "x\n")
	syncTestPut(t, w, "beside.txt", "x\n")
	sessionTestWant(t, "a second worktree", SessionHandoffCommit(seat, nil), 0, sessionCommitted)
	if got := sessionTestGit(t, seat, "show", "--name-only", "--format=%P", "story"); got != first+"\n\nstory.txt" {
		t.Errorf("committed %q", got)
	}
	if sessionTestGit(t, w, "rev-parse", "HEAD") != first || !strings.Contains(sessionTestGit(t, w, "status", "--porcelain"), "?? beside.txt") {
		t.Error("the first worktree changed")
	}
}

// sessionTestHides is git with a configuration that hides untracked files.
func sessionTestHides(run func(base.Cmd) base.Out) func(base.Cmd) base.Out {
	return func(c base.Cmd) base.Out {
		if len(c.Argv) > 0 && c.Argv[0] == "git" {
			c.Argv = append([]string{"git", "-c", "status.showUntrackedFiles=no"}, c.Argv[1:]...)
		}
		return run(c)
	}
}

// What git's configuration hides is work all the same, and remotes git does not list do not hold a handoff.
func TestSessionHandoffGitAnswers(t *testing.T) {
	w, c := sessionTestWorldToChange(t, sessionTestOne, basetest.BetweenRuns)
	w.Run = sessionTestHides(w.Run)
	syncTestPut(t, w, "new.txt", "x\n")
	if dirty, ok := SessionCommitArm(w); !ok || len(dirty) != 1 || dirty[0] != "?? new.txt" {
		t.Errorf("%q %v", dirty, ok)
	}
	sessionTestWant(t, "a hidden file", SessionHandoffFinish(w, nil), 1, sessionDirty)
	sessionTestWant(t, "the commit", SessionHandoffCommit(w, nil), 0, sessionCommitted)

	sessionTestGit(t, w, "remote", "add", "origin", t.TempDir())
	sessionTestWant(t, "never pushed", SessionHandoffFinish(w, nil), 1, sessionUnpushed)
	run := w.Run
	w.Run = func(c base.Cmd) base.Out {
		if len(c.Argv) > 1 && c.Argv[len(c.Argv)-1] == "remote" {
			return base.Out{Exit: 128, Stderr: []byte("fatal: no answer\n")}
		}
		return run(c)
	}
	sessionTestWant(t, "no list of remotes", SessionHandoffFinish(w, nil), 0, sessionFinished)
	sessionTestHas(t, "what was not read", c.Stderr(), "git did not list the remotes", "no answer")
}

func TestSessionPushJudge(t *testing.T) {
	for _, c := range []struct {
		remotes, up, ahead string
		met, unread, none  bool
	}{
		{"", "", "", true, false, true},
		{"origin", "", "", false, false, false},
		{"origin", "origin/x", "0", true, false, false},
		{"origin", "origin/x", "3", false, false, false},
		{"origin", "origin/x", "", true, true, false},
		{"origin", "origin/x", "3x", true, true, false},
		{"origin", "origin/x", "\u0663", true, true, false},
	} {
		p := sessionPushJudge(c.remotes, c.up, c.ahead)
		if p.Met != c.met || p.NoRemote != c.none || c.met && (p.Why != "") != c.unread || !c.met && p.Why == "" {
			t.Errorf("%+v: %+v", c, p)
		}
	}
}

// sessionTestState is every file a finish changes, and the rest of the state directory.
func sessionTestState(t *testing.T, w base.World) string {
	t.Helper()
	return syncTestTree(t, w, record.OutputName) + "\n" + sessionTestGit(t, w, "rev-parse", "HEAD") + "\n" + sessionTestGit(t, w, "status", "--porcelain", "--ignored")
}

func TestSessionHandoffFinish(t *testing.T) {
	w, c := sessionTestWorldToChange(t, sessionTestOne, basetest.BetweenRuns)
	remote := basetest.EmptyBareAtToChange(t, w, filepath.Join(t.TempDir(), "remote"), basetest.BetweenRuns)
	if err := record.HandoffEnter(w); err != nil {
		t.Fatal(err)
	}
	refused := func(label string, args []string, outcome string) {
		t.Helper()
		before := sessionTestState(t, w)
		sessionTestWant(t, label, SessionHandoffFinish(w, args), 1, outcome)
		sessionTestSame(t, label, before, sessionTestState(t, w))
	}
	for _, args := range [][]string{{"x"}, {"--unpublished"}, {"--unpublished", "broken"}, {"--unpublished", "offline", "x"}} {
		if r := SessionHandoffFinish(w, args); r.Exit != 2 {
			t.Errorf("%v: %+v", args, r)
		}
	}
	syncTestPut(t, w, "new.txt", "x\n")
	refused("dirty", nil, sessionDirty)
	refused("dirty with a waiver", []string{"--unpublished", "offline"}, sessionDirty)
	sessionTestWant(t, "the commit", SessionHandoffCommit(w, nil), 0, sessionCommitted)

	sessionTestGit(t, w, "remote", "add", "origin", remote)
	refused("never pushed", nil, sessionUnpushed)
	sessionTestGit(t, w, "push", "-q", "-u", "origin", "HEAD")
	syncTestPut(t, w, "new.txt", "y\n")
	SessionHandoffCommit(w, nil)
	refused("one commit ahead", nil, sessionUnpushed)
	sessionTestHas(t, "why", c.Stderr(), "HEAD is 1 commit(s) ahead of origin/", "--unpublished <no-remote|offline|protected>")
	for _, kind := range []record.PrepushKind{record.PrepushKindBlocked, record.PrepushKindRefused, record.PrepushKindRefused} {
		if err := record.PrepushAppend(w, w.Root, kind, ""); err != nil {
			t.Fatal(err)
		}
		if kind == record.PrepushKindRefused && record.PrepushStateFor(w, w.Root, "").State == record.PrepushRefusedOnce {
			told := c.Stderr()
			refused("the hook refused it once", nil, sessionUnpushed) // which does not hold the waiver back
			sessionTestHas(t, "the hook refused it once", strings.TrimPrefix(c.Stderr(), told), "--unpublished <no-remote|offline|protected>")
			continue
		}
		refused("the hook refused it", []string{"--unpublished", "offline"}, sessionHookRefused)
		told := c.Stderr()
		refused("the hook refused it, no reason given", nil, sessionUnpushed)
		if said := strings.TrimPrefix(c.Stderr(), told); strings.Contains(said, "--unpublished") {
			t.Errorf("a waiver is offered that is refused:\n%s", said)
		}
	}
	if err := record.PrepushAppend(w, w.Root, record.PrepushKindGreen, ""); err != nil {
		t.Fatal(err)
	}

	// The waiver holds for a push the hook did not refuse. The flag keeps its text and gets a new time.
	if err := record.HandoffPauseRaiseWith(w, "cycle text\n"); err != nil {
		t.Fatal(err)
	}
	flag := record.HandoffPauseFlagPath(w)
	old := basetest.Start.AddDate(-5, 0, 0)
	if err := os.Chtimes(flag, old, old); err != nil {
		t.Fatal(err)
	}
	out := c.Stdout()
	sessionTestWant(t, "waived", SessionHandoffFinish(w, []string{"--unpublished", "offline"}), 0, sessionFinished)
	if text, up, err := record.HandoffPauseText(w); err != nil || !up || text != "cycle text\n" || syncTestTime(t, flag).Equal(old) {
		t.Errorf("the flag: %q %v %v, time %v", text, up, err, syncTestTime(t, flag))
	}
	if in, _ := record.HandoffEntered(w); in {
		t.Error("the entry marker stands")
	}
	if on, _ := record.HandoffDriverSignalled(w, record.HandoffDriverHandoff); !on {
		t.Error("no driver signal")
	}
	said := strings.TrimPrefix(c.Stdout(), out)
	sessionTestHas(t, "waived", said, "the push did not land (offline)")
	if !strings.HasSuffix(said, SessionResumeBlock) {
		t.Errorf("it does not end with the block:\n%s", said)
	}

	sessionTestGit(t, w, "push", "-q")
	out = c.Stdout()
	sessionTestWant(t, "pushed", SessionHandoffFinish(w, []string{"--unpublished", "offline"}), 0, sessionFinished)
	if strings.Contains(strings.TrimPrefix(c.Stdout(), out), "did not land") {
		t.Error("a push that landed is said not to have")
	}
}

// Each of the three acts of a finish that cannot be done ends it there, in order, and it is not reported done.
func TestSessionHandoffFinishOrder(t *testing.T) {
	for i, name := range []string{"handoff", "flag", "marker"} {
		w, c := sessionTestWorld(t)
		if err := record.HandoffEnter(w); err != nil {
			t.Fatal(err)
		}
		block := map[string]func() string{
			"handoff": func() string { return record.OutputPath(w, ".driver") },
			"flag":    func() string { return record.HandoffPauseFlagPath(w) + "/x" },
			"marker":  func() string { return record.HandoffEntryMarkerPath(w) + "/x" },
		}[name]()
		if name == "marker" {
			if err := os.Remove(record.HandoffEntryMarkerPath(w)); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.MkdirAll(filepath.Dir(block), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(block, nil, 0o644); err != nil {
			t.Fatal(err)
		}
		if r := SessionHandoffFinish(w, nil); r.Exit != 2 || strings.Contains(c.Stdout(), "resume") {
			t.Errorf("%s: %+v %q", name, r, c.Stdout())
		}
		signalled, _ := record.HandoffDriverSignalled(w, record.HandoffDriverHandoff)
		st, err := os.Stat(record.HandoffPauseFlagPath(w))
		if paused := err == nil && st.Mode().IsRegular(); signalled != (i > 0) || paused != (i > 1) || !syncTestExists(w, strings.TrimPrefix(record.HandoffEntryMarkerPath(w), w.Root)) {
			t.Errorf("%s: signalled %v, paused %v", name, signalled, paused)
		}
	}
}

func TestSessionClearPause(t *testing.T) {
	w, c := basetest.World(t)
	w.Run = func(base.Cmd) base.Out { t.Error("it started a command"); return base.Out{Exit: 1} }
	if err := os.Mkdir(record.OutputDir(w), 0o755); err != nil {
		t.Fatal(err)
	}
	flag := record.HandoffPauseFlagPath(w)
	for name, make := range map[string]func() error{
		"absent":        func() error { return nil },
		"present":       func() error { return record.HandoffPauseRaise(w) },
		"dangling link": func() error { return os.Symlink("nowhere", flag) },
	} {
		if err := make(); err != nil {
			t.Fatal(err)
		}
		if r := SessionClearPause(w, nil); r.Exit != 0 {
			t.Errorf("%s: %+v %s", name, r, c.Stderr())
		}
		if _, err := os.Lstat(flag); !os.IsNotExist(err) {
			t.Errorf("%s: the flag is there", name)
		}
	}
	sessionTestHas(t, "stdout", c.Stdout(), flag)
	if err := os.MkdirAll(flag+"/x", 0o755); err != nil {
		t.Fatal(err)
	}
	if r := SessionClearPause(w, nil); r.Exit != 1 {
		t.Errorf("a flag that cannot be removed: %+v", r)
	}
	if r := SessionClearPause(w, []string{"x"}); r.Exit != 2 {
		t.Errorf("an argument: %+v", r)
	}
}

// sessionTestSame fails with the lines that differ.
func sessionTestSame(t *testing.T, label, before, after string) {
	t.Helper()
	b, a := strings.Split(before, "\n"), strings.Split(after, "\n")
	for _, l := range b {
		if !slices.Contains(a, l) {
			t.Errorf("%s: gone: %s", label, l)
		}
	}
	for _, l := range a {
		if !slices.Contains(b, l) {
			t.Errorf("%s: new: %s", label, l)
		}
	}
}

// The Resume table of the shipped retro step and its numbered sections are one set, and each value gives its own section.
func TestSessionRangesOfTheRetroStep(t *testing.T) {
	_, text, err := retroShipped(base.Distribution, "core/skills/ai-dlc/steps/retro"+".md")
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(text, "\n")
	fenced := sessionFencesStrict(lines)
	at := slices.Index(lines, "## Resume")
	if at < 0 {
		t.Fatal("the step has no Resume section")
	}
	rows, sections, numbered := map[string]bool{}, map[string]bool{}, regexp.MustCompile(`^### ([0-9]+[a-z]?)\. `)
	inTable := true
	for i := at + 1; i < len(lines); i++ {
		if strings.HasPrefix(lines[i], "## ") {
			inTable = false
		}
		if m := sessionRowRE.FindStringSubmatch(lines[i]); m != nil && inTable {
			rows[m[1]] = true
		}
		if m := numbered.FindStringSubmatch(lines[i]); m != nil && !fenced[i] {
			sections[m[1]] = true
		}
	}
	if len(rows) == 0 || !sections["1"] || rows["1"] {
		t.Fatalf("rows %v, sections %v", rows, sections)
	}
	delete(sections, "1") // the step's beginning: a lead there reads the file from its top
	if !maps.Equal(rows, sections) {
		t.Errorf("the table's rows %v are not the numbered sections %v", rows, sections)
	}
	for v := range rows {
		got, err := SessionResumeRanges("retro"+".md#"+v, []byte(text), false)
		var head, start, end int
		if n, _ := fmt.Sscanf(got, "1-%d %d-%d\n", &head, &start, &end); err != nil || n != 3 {
			t.Errorf("%s: %q %v", v, got, err)
			continue
		}
		if !strings.HasPrefix(lines[start-1], "### "+v+". ") {
			t.Errorf("%s begins at %q", v, lines[start-1])
		}
	}
}
