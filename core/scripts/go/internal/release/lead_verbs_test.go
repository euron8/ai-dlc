package release

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// A release from its stamp to its landing, in the order the lead runs it.
func TestLeadReleaseEndToEnd(t *testing.T) {
	t.Parallel()
	l := newLeadLab(t)
	hook := strings.Replace(leadLabHook, "#!/bin/sh\n", "#!/bin/sh\n# the release's own\n", 1)
	a := l.member("First", "one text", "**LANDED (v"+leadPH+").** closed", map[string]string{"tool.txt": "A\nb\nc\nd\ne\n", leadHook: hook})
	b := l.member("Second", "two text", "**PARTIAL (v"+leadPH+").** half", map[string]string{"tool.txt": "a\nb\nc\nd\nE\n", "new file": "n\n"})
	head := l.rev("HEAD")

	r := l.want(LeadStamp, 0, "", "--version", "1.6.0", "--branch", "rel", a, b)
	stamp := r.Values["stamp"]
	if l.rev(stamp+"^") != l.base || l.rev(stamp+"^{tree}") != r.Values["tree"] || strings.TrimSpace(l.state("rel/stamp")) != stamp {
		t.Fatalf("the stamp: %+v", r.Values)
	}
	for path, want := range map[string]string{
		leadVersionPath:   "1.6.0\n",
		"tool.txt":        "A\nb\nc\nd\nE\n",
		"new file":        "n\n",
		leadChangelogPath: string(claimSwap([]byte(leadLabLog), "# Changes\n\n", "# Changes\n\n## [1.6.0] - 2030-01-02\n\n### First\n\n- First text\n\n### Second\n\n- Second text\n\n")),
		leadBacklogPath:   "# Backlog\n\npreamble\n\n## BL-2 \u2014 two\n\ntwo text\n**PARTIAL (v1.6.0).** half\nverify: manual\n",
		leadArchivePath:   leadLabArch + "## BL-1 \u2014 one\n\none text\n**LANDED (v1.6.0).** closed\nverify: manual\n\n",
	} {
		if got := l.file(stamp, path); got != want {
			t.Errorf("%s of the stamp: %q, want %q", path, got, want)
		}
	}
	message := "1.6.0: First\n\n== First ==\n\nFirst body\n\n== Second ==\n\nSecond body\n\nMembers (commit, subject):\n- " + a + " First\n- " + b + " Second\n\nCo-Authored-By: T <t@example.invalid>\n"
	if _, got, _ := strings.Cut(git(t, l.w, "cat-file", "commit", stamp), "\n\n"); got != message {
		t.Errorf("message %q, want %q", got, message)
	}
	if l.rev("HEAD") != head || l.git("status", "--porcelain") != "" || l.git("for-each-ref", "refs/heads") != "" {
		t.Error("a stamp moved the main checkout or made a branch")
	}

	// A push now would run the main checkout's hook, which is not the stamp's.
	l.want(LeadPush, 1, "U4")
	l.want(LeadWindowOpen, 1, "W4")
	l.want(LeadWindowOpen, 0, "", "--confirmed", "one", "two")
	if l.rev("HEAD") != stamp || !strings.Contains(l.state(".window"), "branch rel\nstamp "+stamp+"\nrestore "+head+"\n") || !strings.HasSuffix(l.state(".window"), "confirmed one two\n") {
		t.Fatalf("the window: HEAD %s, %q", l.rev("HEAD"), l.state(".window"))
	}
	l.want(LeadWindowOpen, 1, "W1")
	if l.want(LeadWindowStatus, 0, "").Values["held"] != "rel" {
		t.Error("the window's status names another holder")
	}

	common := l.w.Root + "/.git/"
	seen := func(name string) string { b, _ := os.ReadFile(common + name); return string(b) }
	if err := os.WriteFile(common+"hook.exit", []byte("3"), 0o644); err != nil {
		t.Fatal(err)
	}
	l.want(LeadVerifyPush, 1, "V1") // no push was made
	red := l.want(LeadPush, 0, "").Values["line"]
	l.shell(red)
	if l.state("rel/push.rc") != "1\n" || !strings.Contains(l.state("rel/push.log"), "words\n") || l.git("ls-remote", "origin", "refs/heads/rel") != "" {
		t.Errorf("a hook that refused: exit %q, %q", l.state("rel/push.rc"), l.state("rel/push.log"))
	}
	l.want(LeadVerifyPush, 1, "V1")
	first := l.state("rel/push.log")
	os.Remove(common + "hook.exit")
	os.Remove(common + "hook.lines")

	l.want(LeadMerge, 1, "M1")
	line := l.want(LeadPush, 0, "").Values["line"]
	if l.git("ls-remote", "origin", "refs/heads/rel") != "" {
		t.Error("printing the push line pushed")
	}
	l.shell(line)
	// What a push gives the hook: the remote, the line of a branch origin does not hold, and the stamp's worktree.
	dir, err := filepath.EvalSymlinks(l.home + "/rel/tree")
	if err != nil {
		t.Fatal(err)
	}
	lines, args := stamp+" "+stamp+" refs/heads/rel "+strings.Repeat("0", 40)+"\n", "origin|"+l.origin+"|"
	if seen("hook.lines") != lines || seen("hook.args") != args || strings.TrimSpace(seen("hook.pwd")) != dir {
		t.Errorf("a push gives the hook %q %q in %q, want %q %q in %q", seen("hook.lines"), seen("hook.args"), seen("hook.pwd"), lines, args, dir)
	}
	l.want(LeadVerifyPush, 0, "")
	// Each attempt's words stay under a name of their own when the next one is made and when push.log goes.
	second := l.state("rel/push.log")
	if err := os.Remove(l.home + "/rel/push.log"); err != nil {
		t.Fatal(err)
	}
	attempts, _ := filepath.Glob(l.home + "/rel/push.log.*")
	texts := map[string]int{}
	for _, a := range attempts {
		b, _ := os.ReadFile(a)
		texts[string(b)]++
	}
	if len(attempts) != 2 || first == second || texts[first] != 1 || texts[second] != 1 {
		t.Errorf("the attempts %q hold %v, want %q and %q", attempts, texts, first, second)
	}
	put(t, base.World{Root: l.home}, "rel/push.log", second)
	l.want(LeadPush, 1, "U2")
	l.want(LeadLanded, 1, "D1", "--handoff-dir", l.home)

	l.ghFails = "merge" // it merges and answers 1
	l.want(LeadMerge, 0, "")
	l.ghFails = ""
	calls := len(l.ghCalls)
	l.want(LeadMerge, 0, "")
	if got := strings.Join(l.ghCalls[calls:], "\n"); strings.Contains(got, "create") || strings.Contains(got, "merge") {
		t.Errorf("a merge run again asked for %s", got)
	}
	main := l.pulls[0].merge
	if got := l.git("-C", l.origin, "log", "-1", "--format=%s", "main"); got != "1.6.0: First (#41)" || l.pulls[0].title != "1.6.0: First" {
		t.Errorf("subject %q, title %q", got, l.pulls[0].title)
	}

	desk := t.TempDir()
	put(t, base.World{Root: desk}, "roster", "Two sessions hold.\n")
	put(t, base.World{Root: desk}, leadUpdatesFile+backlogMD, "- a line with no end")
	args2 := []string{"--release", "rel", "--next-id", "BL-9", "--roster-file", desk + "/roster", "--handoff-dir", desk}
	l.want(LeadLanded, 0, "", args2...)
	if l.rev("HEAD") != main || l.state(".window") != "no file" || l.there(l.home+"/rel/tree") {
		t.Errorf("after the landing: HEAD %s, window %q", l.rev("HEAD"), l.state(".window"))
	}
	record := get(t, base.World{Root: desk}, "landed-1.6.0.txt")
	for _, want := range []string{"origin/main: " + main + " (PR #41, tree " + r.Values["tree"] + ", pushed commit " + stamp + ", version 1.6.0)\n", "subject: 1.6.0: First (#41)\n",
		"push hooks changed: " + leadHook + "\n", "section [1.6.0]: 10 lines md5 ", leadBacklogPath + ": 1 entries, 1 verify lines\n", leadArchivePath + ": 2 entries, 2 verify lines\n",
		"moved files: 7\n", "next version: 1.7.0\n", "next free id: BL-9\n", "Two sessions hold.\n"} {
		if !strings.Contains(record, want) {
			t.Errorf("the record lacks %q:\n%s", want, record)
		}
	}
	if n := strings.Count(get(t, base.World{Root: desk}, "moved-by-1.6.0.txt"), "\n"); n != 7 {
		t.Errorf("%d moved files listed", n)
	}
	updates := get(t, base.World{Root: desk}, leadUpdatesFile+backlogMD)
	if !strings.HasPrefix(updates, "- a line with no end\nLANDED 03:04 UTC Jan 02:1.6.0 is origin/main "+main+" (PR #41, tree ") || !strings.HasSuffix(updates, "Two sessions hold. Next free id BL-9.\n") {
		t.Errorf("the LANDED line: %q", updates)
	}
	l.want(LeadLanded, 0, "", args2...)
	if again := get(t, base.World{Root: desk}, leadUpdatesFile+backlogMD); again != updates {
		t.Errorf("a landing told twice: %q", again)
	}
	put(t, base.World{Root: desk}, leadUpdatesFile+backlogMD, strings.Replace(updates, "Moved files: moved-by-1.6.0.txt (7).", "", 1))
	l.want(LeadLanded, 1, "D3", args2...)
}

func TestLeadStampRefusals(t *testing.T) {
	t.Parallel()
	l := newLeadLab(t)
	good := l.member("First", "one text", "more", map[string]string{"tool.txt": "A\nb\nc\nd\ne\n"})
	other := l.member("Second", "two text", "more", nil)
	plain := l.commit(l.base, "plain\n", map[string]string{"x": "x\n"})
	merge := l.git("commit-tree", "-p", l.base, "-p", good, "-m", "m", good+"^{tree}")
	stray := l.commit(l.commit(l.base, "not a member\n", map[string]string{"y": "y\n"}), "stray\n", map[string]string{"x": "x\n"})
	id := "PC-S" + "12-OLD"
	named := l.member("Named", "one text", "see "+id, nil)
	bundle := func(more ...string) []string { return append([]string{"--version", "1.6.0", "--branch", "r"}, more...) }
	long := l.home + "x"
	put(t, base.World{Root: "/"}, long, strings.Repeat("x", 801)+"\nsecond line\n")
	// A member's version file is judged before its ledgers are read, and its parents before its message: each pair
	// below offends in both, and beside it stands the later offence alone.
	noLog := map[string]string{leadChangelogPath: leadLabGone, leadChangelogPath + "/x": "x\n"}
	moved := map[string]string{leadChangelogPath: leadLabGone, leadChangelogPath + "/x": "x\n", leadVersionPath: "1.6.0\n"}
	// An encoding git does not know keeps it from rewriting the bytes of a message, when the commit is made and when
	// it is printed.
	unread := l.git("-c", "i18n.commitEncoding=x-none", "commit-tree", "-p", l.base, "-m", "\xff", good+"^{tree}")
	unreadMerge := l.git("-c", "i18n.commitEncoding=x-none", "commit-tree", "-p", l.base, "-p", good, "-m", "\xff", good+"^{tree}")
	// says is a part of the words of a refusal whose outcome other refusals have too.
	says := map[string]string{
		"two parents": "exactly one parent",
		"the version file moved, and a changelog that is no plain file": "changes " + leadVersionPath,
		"a changelog that is no plain file":                             leadChangelogPath + " is not a plain file",
		"two parents and a message that is not UTF-8":                   "exactly one parent",
		"a message that is not UTF-8":                                   "cannot be read: it holds a NUL byte or is not UTF-8",
	}
	// Of the refusals made on texts alone, S5, S6, S10 and S13 have a row here, which holds that the stamp asks for them. Their
	// other cases are beside the functions: TestLeadCut (S10), TestLeadBuild (S5, S6), TestLeadJudgeStamped (S5), TestLeadUnnamed (S13).
	for _, c := range []struct {
		name    string
		exit    int
		outcome string
		args    []string
	}{
		{"no such commit", 1, "S1", bundle(strings.Repeat("1", 40))},
		{"two parents", 1, "S1", bundle(merge)},
		{"a member twice", 1, "S1", bundle(good, good)},
		{"a parent that is not on the base", 1, "S1", bundle(stray)},
		{"the version file moved", 1, "S1", bundle(l.commit(l.base, "v\n", map[string]string{leadVersionPath: "1.6.0\n"}))},
		{"one line of code changed twice", 1, "S2", bundle(good, l.member("Third", "two text", "", map[string]string{"tool.txt": "Z\nb\nc\nd\ne\n"}))},
		{"a member that is on the base already", 1, "S3", []string{"--branch", "r", l.commit(l.base, "nothing\n", nil)}},
		{"the base's version", 1, "S5", []string{"--version", "1.5.0", "--branch", "r", good}},
		{"a lower minor with more digits", 1, "S5", []string{"--version", "1.4.99", "--branch", "r", good}},
		{"release text without a version", 1, "S6", []string{"--branch", "r", good}},
		{"a close with no outcome of its version", 1, "S5", bundle(l.member("Fourth", "one text", "<br>**PARTIAL (v"+leadPH+").** x", nil))},
		{"a backlog with no newline at its end", 1, "S10", bundle(l.member("Sixth", "", "", map[string]string{leadBacklogPath: leadLabLive + "x"}))},
		{"one line of an entry changed twice", 1, "S9", bundle(good, l.member("Fifth", "one text", "less", nil))},
		{"a close whose receipt fails", 1, "S7", bundle(l.member("Failing", "two text", "**LANDED (v"+leadPH+").** x\nverify: sh false", nil))},
		{"a subject too long", 1, "S11", bundle("--subject-file", long, good)},
		{"an id the message does not name", 1, "S13", bundle(named)},
		{"no branch", 2, "", []string{good}},
		{"no member", 2, "", []string{"--branch", "r"}},
		{"a branch that is main", 2, "", []string{"--branch", "main", good}},
		{"a branch with a slash", 2, "", []string{"--branch", "a/b", good}},
		{"a branch git refuses", 2, "", []string{"--branch", "a..b", good}},
		{"a void name", 2, "", []string{"--branch", "r.void-x", good}},
		{"not a version", 2, "", []string{"--version", "1.6", "--branch", "r", good}},
		{"a stacked base", 2, "", bundle("--on", good, other)},
		{"an id that is none", 2, "", bundle("--not-discharged", "PC-7", good)},
		{"an id twice", 2, "", bundle("--not-discharged", id, "--consumer-candidate", id, named)},
		{"a subject file that is not there", 2, "", bundle("--subject-file", long+"y", good)},
		{"the version file moved, and a changelog that is no plain file", 1, "S1", bundle(l.commit(l.base, "v\n", moved))},
		{"a changelog that is no plain file", 2, "", bundle(l.commit(l.base, "v\n", noLog))},
		{"two parents and a message that is not UTF-8", 1, "S1", bundle(unreadMerge)},
		{"a message that is not UTF-8", 2, "", bundle(unread)},
	} {
		before := l.c.Stderr()
		r := LeadStamp(l.w, c.args)
		if r.Exit != c.exit || r.Values["outcome"] != c.outcome {
			t.Errorf("%s: exit %d %q, want %d %q\n%s", c.name, r.Exit, r.Values["outcome"], c.exit, c.outcome, l.c.Stderr()[len(before):])
		}
		if s := l.c.Stderr()[len(before):]; !strings.Contains(s, says[c.name]) {
			t.Errorf("%s: the refusal does not say %q:\n%s", c.name, says[c.name], s)
		}
		if l.state("r/stamp") != "no file" || l.there(l.home+"/r/tree") {
			t.Fatalf("%s: a refused stamp left a stamp or a worktree", c.name)
		}
	}
	if n := strings.Count(l.git("worktree", "list"), "\n"); n != 0 || l.rev("HEAD") != l.base {
		t.Errorf("%d worktree(s) left, HEAD %s", n, l.rev("HEAD"))
	}
	// The nearest misses, each a stamp of its own.
	for _, args := range [][]string{
		{"--version", "1.6.0", "--branch", "a", "--not-discharged", id, named},
		{"--branch", "b", plain},
		{"--version", "1.10.0", "--branch", "c", "--subject-file", l.home + "s", good, other},
	} {
		put(t, base.World{Root: "/"}, l.home+"s", strings.Repeat("x", 792)+"\n")
		l.want(LeadStamp, 0, "", args...)
	}
	if got := l.git("log", "-1", "--format=%b", strings.TrimSpace(l.state("a/stamp"))); !strings.Contains(got, "\nNot-discharged: "+id+"\n") {
		t.Errorf("the message does not name the id: %q", got)
	}
	l.want(LeadStamp, 1, "S12", "--version", "1.6.0", "--branch", "a", good)
	// Three releases hold a worktree: one has to be named.
	l.want(LeadPush, 2, "")
	l.want(LeadPush, 2, "", "--release", "z")
	l.want(LeadPush, 0, "", "--release", "b")
	l.want(LeadStatus, 0, "")
	if out := l.c.Stdout(); !strings.Contains(out, "b: stamp "+strings.TrimSpace(l.state("b/stamp"))) || !strings.Contains(out, "no window is held") {
		t.Errorf("status: %s", out)
	}
}

// What an ended or killed stamp left is cleared by the next one of its name, and only that.
func TestLeadStampAfterAStoppedOne(t *testing.T) {
	t.Parallel()
	l := newLeadLabLinked(t, labStampTree) // the worktree that a stopped stamp left, at the desk's base
	good := l.member("First", "one text", "more", nil)
	put(t, base.World{Root: l.home}, "r/tree/left", "x\n")
	put(t, base.World{Root: l.home}, "r/precheck.rc", "0\n")
	put(t, base.World{Root: l.home}, "r/push.rc", "0\n")
	l.want(LeadStamp, 0, "", "--version", "1.6.0", "--branch", "r", good)
	if l.there(l.home+"/r/tree/left") || l.state("r/push.rc") != "no file" || l.state("r/precheck.rc") != "no file" {
		t.Error("an old run's files stand beside the new stamp")
	}
	put(t, base.World{Root: l.home}, "q/tree/work", "x\n")
	l.want(LeadStamp, 2, "", "--version", "1.6.0", "--branch", "q", good)
	if !l.there(l.home + "/q/tree/work") {
		t.Error("a directory that is no worktree was cleared")
	}
}

// The steps after a stamp when what they stand on moved.
func TestLeadStepsRefuse(t *testing.T) {
	t.Parallel()
	l := newLeadLab(t)
	r := l.want(LeadStamp, 0, "", "--version", "1.6.0", "--branch", "r", l.member("First", "one text", "more", nil))
	tree := l.home + "/r/tree"
	put(t, base.World{Root: tree}, "left", "x\n")
	l.want(LeadPush, 1, "U1")
	l.want(LeadVoid, 1, "X1")
	l.want(LeadRestack, 1, "R1", "--branch", "s")
	if !l.there(tree + "/left") {
		t.Fatal("a refusal removed a file of the worktree")
	}
	os.Remove(tree + "/left")
	line := l.want(LeadPush, 0, "").Values["line"]

	put(t, base.World{Root: l.home}, "r/push.rc", "0\n")
	l.want(LeadVerifyPush, 1, "V2")
	for _, rc := range []string{"", "0 \n", "1\n", "00x\n"} {
		put(t, base.World{Root: l.home}, "r/push.rc", rc)
		l.want(LeadVerifyPush, 1, "V1")
	}
	hook := l.w.Root + "/" + leadHook
	os.Chmod(hook, 0o644)
	l.want(LeadPush, 1, "U4") // git runs no hook that is not executable
	os.Chmod(hook, 0o755)
	l.shell(line)
	l.want(LeadVerifyPush, 0, "")

	l.moveMain(l.commit(l.base, "another\n", map[string]string{"z": "z\n"}))
	l.want(LeadMerge, 1, "M1")
	l.git("push", "-q", "--no-verify", "origin", ":refs/heads/r")
	l.want(LeadPush, 1, "U3")

	// The tree of the merge is not the stamp's: another commit landed under it.
	l.shell(line)
	l.pulls = []leadLabPull{{number: "5", branch: "r", state: "MERGED", head: r.Values["stamp"], merge: l.git("-C", l.origin, "rev-parse", "main")}}
	l.want(LeadLanded, 1, "D1", "--handoff-dir", l.home)
	// A commit with the stamp's own tree that is not on origin's main has landed nothing.
	l.pulls[0].merge = l.git("commit-tree", "-p", l.base, "-m", "x", r.Values["stamp"]+"^{tree}")
	l.want(LeadLanded, 1, "D1", "--handoff-dir", l.home)
	l.pulls[0].merge = l.commit(l.base, "nowhere\n", nil)
	l.want(LeadLanded, 1, "D1", "--handoff-dir", l.home)
	l.pulls[0].head = l.base
	l.want(LeadLanded, 1, "D1", "--handoff-dir", l.home)
	if l.rev("HEAD") != l.base {
		t.Error("a refused landing moved the main checkout")
	}

	// An origin that answers for the branch nobody makes answers for anything.
	l.git("push", "-q", "--no-verify", "origin", l.base+":refs/heads/"+leadAbsentBranch)
	l.want(LeadPush, 2, "")
	l.want(LeadVerifyPush, 2, "")
}

func TestLeadWindow(t *testing.T) {
	t.Parallel()
	l := newLeadLab(t)
	stamp := l.want(LeadStamp, 0, "", "--version", "1.6.0", "--branch", "r", l.member("First", "one text", "more", nil)).Values["stamp"]
	marker := base.World{Root: l.w.Root + "/.git"}
	open := func(exit int, outcome string) { t.Helper(); l.want(LeadWindowOpen, exit, outcome, "--confirmed", "s") }
	put(t, l.w, "left", "x\n")
	open(1, "W2")
	os.Remove(l.w.Root + "/left")

	pid := 4194001
	l.c.SetAlive(pid, basetest.Start)
	put(t, marker, leadGateMarker+itoa(pid), itoa(pid)+" Wed Jan  2 03:04:05 2030\n")
	open(1, "W3")
	l.want(LeadWindowClose, 2, "")
	if l.state(".window") != "no file" || l.rev("HEAD") != l.base {
		t.Fatal("a refused window was opened")
	}
	// The same pid, given to a process that started later, holds nothing; its marker is counted and left.
	l.c.SetAlive(pid, basetest.Start.Add(1e9))
	open(0, "")
	if !l.there(l.w.Root+"/.git/"+leadGateMarker+itoa(pid)) || !strings.Contains(l.c.Stdout(), "1 push-gate marker(s) of ended processes") {
		t.Error("a dead marker was removed or not told")
	}
	l.c.SetAlive(pid, basetest.Start)
	l.want(LeadWindowClose, 1, "W3")
	l.c.SetDead(pid)
	l.want(LeadWindowClose, 2, "", "--release", "x")
	l.want(LeadWindowClose, 0, "")
	if l.rev("HEAD") != l.base || l.state(".window") != "no file" {
		t.Error("a closed window left the checkout or the record")
	}

	// With --abandon it goes to origin's main.
	open(0, "")
	main := l.commit(l.base, "another\n", map[string]string{"z": "z\n"})
	l.moveMain(main)
	l.want(LeadWindowClose, 0, "", "--abandon")
	if l.rev("HEAD") != main {
		t.Errorf("HEAD %s, want origin's main", l.rev("HEAD"))
	}
	l.git("checkout", "-q", "--detach", l.base)

	// A push that would not run the stamp's hook even then: the checkout goes back when the verb ends.
	put(t, base.World{Root: l.home}, "hooks/pre-push", "#!/bin/sh\n")
	l.git("config", "core.hooksPath", l.home+"/hooks")
	l.c.SetEnv("unused", "")
	got := base.RunProgram(l.w, "ai-dlc-release", strings.Split(LeadWindowOpenVerb+" --release r --confirmed s", " "))
	if got != 1 || !strings.Contains(l.c.Stderr(), "REFUSED W5") || l.rev("HEAD") != l.base || l.state(".window") != "no file" {
		t.Errorf("exit %d, HEAD %s, window %q\n%s", got, l.rev("HEAD"), l.state(".window"), l.c.Stderr())
	}

	put(t, base.World{Root: l.home}, leadWindowFile, "branch r\n")
	l.want(LeadWindowStatus, 2, "")
	open(2, "")
	put(t, base.World{Root: l.home}, leadWindowFile, leadWindow{"other", l.base, l.base, "x", "y"}.text())
	l.pulls = []leadLabPull{{number: "5", branch: "r", state: "MERGED", head: stamp}}
	l.pulls[0].merge = l.git("commit-tree", "-p", main, "-m", "1.6.0: First (#5)", stamp+"^{tree}")
	l.moveMain(l.pulls[0].merge)
	l.want(LeadLanded, 1, "D2", "--handoff-dir", l.home)
	l.want(LeadLanded, 0, "", "--no-detach", "--handoff-dir", l.home)
	if l.rev("HEAD") != l.base || l.state(leadWindowFile) == "no file" {
		t.Error("a landing that moves nothing moved the checkout or took another's window")
	}
}

func TestLeadRestack(t *testing.T) {
	t.Parallel()
	l := newLeadLab(t)
	a := l.member("First", "one text", "**LANDED (v"+leadPH+").** x", map[string]string{"tool.txt": "A\nb\nc\nd\ne\n"})
	old := l.want(LeadStamp, 0, "", "--version", "1.6.0", "--branch", "r", a).Values["stamp"]
	put(t, base.World{Root: l.home}, "r/push.rc", "0\n")
	l.want(LeadWindowOpen, 0, "", "--confirmed", "s")
	l.git("config", "rebase.updateRefs", "true") // with it a plain rebase takes every branch at the old stamp along
	l.git("branch", "kept", old)

	// A commit with the same tree under main: the stamp moves, and the window it holds goes with it.
	same := l.commit(l.base, "the same tree\n", nil)
	l.moveMain(same)
	l.want(LeadRestack, 1, "R1", "--branch", "s", "--version", "1.7.0")
	r := l.want(LeadRestack, 0, "", "--branch", "s")
	moved := r.Values["stamp"]
	if r.Values["moved"] != "yes" || l.rev(moved+"^") != same || l.rev(moved+"^{tree}") != l.rev(old+"^{tree}") || l.git("log", "-1", "--format=%B", moved) != l.git("log", "-1", "--format=%B", old) {
		t.Fatalf("moved: %+v", r.Values)
	}
	if l.state("r/branch") != "s\n" || l.state("r/base") != same+"\n" || l.state("r/push.rc") != "no file" || !strings.HasPrefix(l.state(".window"), "branch s\nstamp "+moved+"\n") {
		t.Errorf("the state after a move: %q %q %q", l.state("r/branch"), l.state("r/base"), l.state(".window"))
	}
	l.want(LeadPush, 0, "") // the main checkout stands at the old stamp, whose hook has the same text
	if l.rev("kept") != old {
		t.Errorf("the restack moved another branch from %s to %s", old, l.rev("kept"))
	}

	// A commit that changes a ledger: the tree changes, so the members are stamped again.
	clean := l.commit(same, "a file of its own\n", map[string]string{"z": "z\n"})
	l.moveMain(clean) // it applies, and the tree is another
	l.want(LeadRestack, 1, "R2", "--branch", "t")
	next := l.commit(clean, "1.6.0: another\n", map[string]string{leadVersionPath: "1.6.0\n",
		leadChangelogPath: string(claimSwap([]byte(leadLabLog), "# Changes\n\n", "# Changes\n\n## [1.6.0] - 2029-02-01\n\n### Z\n\n- z\n\n"))})
	l.moveMain(next)
	l.want(LeadRestack, 1, "R2", "--branch", "t")
	l.want(LeadWindowClose, 0, "")
	l.want(LeadRestack, 1, "R1", "--branch", "s", "--version", "1.7.0")
	l.want(LeadRestack, 1, "S5", "--branch", "t")
	if l.state("r/stamp") != moved+"\n" {
		t.Fatal("a restack that was refused took the old stamp")
	}
	r = l.want(LeadRestack, 0, "", "--branch", "t", "--version", "1.7.0")
	if r.Values["moved"] != "no" || l.rev(r.Values["stamp"]+"^") != next || l.file(r.Values["stamp"], leadVersionPath) != "1.7.0\n" {
		t.Errorf("stamped again: %+v", r.Values)
	}
	if got := l.git("log", "-1", "--format=%s", r.Values["stamp"]); got != "1.7.0: First" {
		t.Errorf("subject %q", got)
	}
	if l.there(l.home+"/r") || !l.there(l.home+"/r"+leadVoidMark+leadShort(moved)) {
		t.Error("the old stamp still stands")
	}
	l.want(LeadStamp, 0, "", "--branch", "u", l.commit(l.base, "plain\n", map[string]string{"x": "x\n"}))
	l.want(LeadRestack, 1, "S12", "--release", "t", "--branch", "u")
	l.want(LeadRestack, 1, "R1", "--release", "u", "--branch", "v", "--version", "1.9.0")
	l.want(LeadVoid, 0, "", "--release", "u")
	l.moveMain(r.Values["stamp"])
	l.want(LeadRestack, 1, "R1", "--branch", "w")
}

// A restack does not move a stamp over a change of main's that a merge by an attribute or a setting drops.
func TestLeadRestackKeepsWhatMainChanged(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ name, attribute, config, row string }{
		{"by an attribute", "tool.txt merge=union\n", "text", "S3"},
		{"by a setting", "# none\n", "union", "S2"},
	} {
		l := newLeadLab(t)
		l.git("config", "merge.default", c.config)
		l.base = l.commit(l.base, "attributes\n", map[string]string{"." + "gitattributes": c.attribute})
		l.moveMain(l.base)
		l.git("checkout", "-q", "--detach", l.base)
		l.want(LeadStamp, 0, "", "--branch", "r", l.commit(l.base, "one\n", map[string]string{"tool.txt": "A\nb\nc\nd\ne\n"}))
		l.moveMain(l.commit(l.base, "main removes a line\n", map[string]string{"tool.txt": "b\nc\nd\ne\n"}))
		if r := LeadRestack(l.w, []string{"--release", "r", "--branch", "s"}); r.Exit != 1 || r.Values["outcome"] != c.row {
			t.Errorf("%s: exit %d %q moved %q, want 1 %s", c.name, r.Exit, r.Values["outcome"], r.Values["moved"], c.row)
		}
	}
}

// The steps answer from the paths they are given, whatever git variables the caller's shell holds.
func TestLeadIgnoresTheCallersGit(t *testing.T) {
	t.Parallel()
	l := newLeadLab(t)
	callersGit(l)
	l.want(LeadStamp, 0, "", "--version", "1.6.0", "--branch", "r", l.member("First", "one text", "**LANDED (v"+leadPH+").** x", nil))
	l.want(LeadPush, 0, "")
	l.want(LeadStatus, 0, "")
	l.want(LeadWindowOpen, 0, "", "--confirmed", "s")
	l.want(LeadWindowClose, 0, "")
	l.want(LeadVoid, 0, "")
}

// Outside this repository, and with no release home that can be named, a step writes nothing.
func TestLeadStepsNeedTheirPlace(t *testing.T) {
	t.Parallel()
	l := newLeadLab(t)
	n := 0
	for _, v := range base.Verbs() {
		if !strings.HasPrefix(v.Name, "release ") {
			continue
		}
		n++
		w := l.w
		w.Layout = base.Installed
		if r := v.Run(w, nil); r.Exit != 2 || r.Values["outcome"] != claimOutside {
			t.Errorf("%s in an installed tree: %+v", v.Name, r)
		}
	}
	if n != 13 {
		t.Errorf("%d release verbs, want 13", n)
	}
	for _, home := range []string{"relative/home", ""} {
		l.c.SetEnv(leadHomeEnv, home)
		l.want(LeadStatus, 2, "")
	}
	if l.there(l.home) || l.there(l.w.Root+"/relative") {
		t.Error("a release home was made")
	}
}
