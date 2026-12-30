package release

import (
	"os"
	"strings"
	"testing"

	"ai-dlc/internal/base"
)

// failGit is a World whose git fails as in a damaged repository, each command whose words hold the text given.
func failGit(w base.World, words string) base.World {
	run := w.Run
	w.Run = func(c base.Cmd) base.Out {
		if strings.Contains(strings.Join(c.Argv, " "), words) {
			return base.Out{Exit: 128, Stderr: []byte("fatal: bad config line 8\n")}
		}
		return run(c)
	}
	return w
}

// A git that failed is told from a git that said no: the first ends the judgement with git's reason, the second is an
// answer. Each row stands beside its answer.
func TestBacklogGitFails(t *testing.T) {
	w, _ := scoreRepo(t, map[string]string{"src/a.txt": "the phrase\n", ledgerRel: pre + entry("1", "verify: manual")})
	root := strings.TrimRight(git(t, w, "rev-parse", "HEAD"), "\n")
	put(t, w, "src/a.txt", "gone\n")
	put(t, w, ledgerRel, pre+entry("1", "verify: manual")+entry("2", "**LANDED (v1.5.0, verified 0123456).**\nverify: manual"))
	save(t, w)
	failed := func(name string, err error) {
		t.Helper()
		if err == nil || !strings.Contains(err.Error(), "bad config line 8") {
			t.Errorf("%s: %v, want git's reason", name, err)
		}
	}

	for _, c := range []struct{ name, base, want string }{
		{"the base", root, root},
		{"a base that names no commit", "no-such-ref", ""},
	} {
		if r, err := backlogRunOpen(w, c.base, backlogPushLimits); err != nil || r.MergeBase != c.want {
			t.Errorf("%s: %+v %v, want the merge base %q", c.name, r, err, c.want)
		}
	}
	for _, words := range []string{"--quiet HEAD^{commit}", "merge-base"} {
		_, err := backlogRunOpen(failGit(w, words), root, backlogPushLimits)
		failed("open, "+words, err)
	}
	_, err := backlogRunOpen(failGit(failGit(w, "merge-base"), "no-such-ref^{commit}"), "no-such-ref", backlogPushLimits)
	failed("open, a base that git does not look up", err)

	_, err = backlogRunOpen(failGit(w, "--show-toplevel"), root, backlogPushLimits)
	failed("open, the tree", err)
	r, err := backlogRunOpen(w, root, backlogPushLimits)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := backlogEffTreeOf(r).Touched("src/a.txt", "no commit has this"); err != nil || got {
		t.Errorf("a phrase that no commit touched: %v %v", got, err)
	}
	if v := backlogTextShaRule(r, nil); v.Err != nil || len(v.Findings) != 1 || !strings.Contains(v.Findings[0].Text, "does not name a commit") {
		t.Errorf("a sha that names no commit: %+v", v)
	}
	if _, err := backlogScoreStart(r); err != nil {
		t.Errorf("the base is there: %v", err)
	}
	open := r.W
	r.W = failGit(open, "log -S")
	_, err = backlogEffTreeOf(r).Touched("src/a.txt", "the phrase")
	failed("the history", err)
	r.W = failGit(open, "0123456^{commit}")
	v := backlogTextShaRule(r, nil)
	failed("an added sha", v.Err)
	for _, words := range []string{root + "^{commit}", "ls-tree -r"} {
		r.W = failGit(open, words)
		_, err = backlogScoreStart(r)
		failed("the scorer, "+words, err)
	}
	gone := "tools/x" + scoreExt
	_, err = backlogScoreReason(failGit(w, "ls-tree"), 127, []byte("bash: "+gone+": No such file or directory\n"), w.Root, "bash "+gone, root)
	failed("a script that is not there", err)

	// A short id among objects that git may not open, and a branch whose file it cannot read, are no missing commits.
	shut := w.Root + "/.git/objects/" + root[:2]
	if err := os.Chmod(shut, 0); err != nil {
		t.Fatal(err)
	}
	if _, _, err := backlogCommit(w, w.Root, root[:8]); err == nil || !strings.Contains(err.Error(), "Permission denied") {
		t.Errorf("objects that cannot be read: %v", err)
	}
	if err := os.Chmod(shut, 0o755); err != nil {
		t.Fatal(err)
	}
	file := w.Root + "/.git/" + strings.TrimSpace(git(t, w, "symbolic-ref", "HEAD"))
	if err := os.Chmod(file, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(file, 0o644) })
	if _, err := backlogRunOpen(w, root, backlogPushLimits); err == nil || !strings.Contains(err.Error(), "could not look for the commit HEAD") {
		t.Errorf("a branch that cannot be read: %v", err)
	}
}

// A close line's sha that git did not look up refuses no entry: the rotation could not judge.
func TestBacklogRotateGitFails(t *testing.T) {
	w, _, _ := rotWorld(t)
	put(t, w, ledgerRel, pre+entry("1", "verify: manual"))
	sha := backlogTextCommit(t, w, "one")
	put(t, w, ledgerRel, pre+entry("1", "verify: manual")+entry("2", "**LANDED (v1.5.0, verified "+sha+").**\nverify: manual"))
	if r := BacklogRotate(failGit(w, sha+"^{commit}"), []string{"report"}); r.Exit != 2 {
		t.Errorf("git fails: %+v, want Exit 2", r)
	}
	if r := BacklogRotate(w, []string{"report"}); r.Exit != 0 {
		t.Errorf("git answers: %+v, want Exit 0", r)
	}
	put(t, w, ledgerRel, pre+entry("1", "verify: manual")+entry("2", "**LANDED (v1.5.0, verified 0123456).**\nverify: manual"))
	if r := BacklogRotate(w, []string{"report"}); r.Exit != 1 {
		t.Errorf("no such commit: %+v, want Exit 1", r)
	}
}

// Where a receipt's script is not there and git does not say whether the base held it, no rule judges the receipt.
func TestBacklogScoreGitFails(t *testing.T) {
	was, is := "tools/was"+scoreExt, "tools/is"+scoreExt
	shut := entry("3", sh("bash "+was)+"\n**LANDED (v1.5.0).** ok")
	open := pre + entry("1", sh("bash "+was)) + entry("3", sh("bash "+was))
	w, _ := scoreRepo(t, map[string]string{was: "exit 1\n", is: "exit 1\n", ledgerRel: open})
	git(t, w, "rm", "-q", was)
	for _, c := range []struct {
		name, ledger, asked, after string // git fails once a command has held the word after
		rule                       func(*backlogRun) backlogVerdict
	}{
		{"open entries", open, was, "", backlogScoreRules},
		{"closed entries", pre + entry("1", "verify: manual") + shut, was, "", backlogClosedRules},
		{"traced reads, the script gone", pre + entry("1", sh("bash "+was)), was, "", backlogTraceRule},
		{"traced reads, a script removed for it", pre + entry("1", sh("bash "+is)), is, "--pathspec-from-file", backlogTraceRule},
	} {
		put(t, w, ledgerRel, c.ledger)
		save(t, w)
		r := scoreRunOf(t, w)
		r.W = failGit(w, "--full-tree")
		run, begun := r.W.Run, false
		r.W.Run = func(cmd base.Cmd) base.Out {
			begun = begun || strings.Contains(strings.Join(cmd.Argv, " "), c.after)
			if begun && cmd.Argv[len(cmd.Argv)-1] == c.asked {
				return run(cmd)
			}
			return w.Run(cmd)
		}
		if v := c.rule(r); v.Err == nil || !strings.Contains(v.Err.Error(), "bad config line 8") {
			t.Errorf("%s: git fails: %+v, want git's reason", c.name, v)
		}
		// After it, for an answer is recorded and replayed.
		if v := c.rule(scoreRunOf(t, w)); v.Err != nil {
			t.Errorf("%s: git answers: %v", c.name, v.Err)
		}
	}
}
