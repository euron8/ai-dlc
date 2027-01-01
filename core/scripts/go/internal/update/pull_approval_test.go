package update

import (
	"os"
	"strings"
	"syscall"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

func TestPullMergeApproval(t *testing.T) {
	basetest.Beside(t)
	w, c := basetest.WorldToChange(t, basetest.BetweenRuns)
	c.SetEnv("CLAUDE_CODE_SESSION_ID", "s1")
	req, ans := w.Root+"/"+pullRequestsRel, w.Root+"/"+pullAnswersRel
	run := w.Root + "/.git/ai-dlc-pull"
	snap, bound := run+"/dirty-snapshot", run+"/merge-approvals"

	said := 0
	want := func(name string, exit int, line string) {
		t.Helper()
		r := PullMergeApproval(w, nil)
		got := c.Stdout()[said:]
		said = len(c.Stdout())
		outcome := []string{"preapproved", "not-preapproved", "undecided"}[exit]
		if r.Exit != exit || r.Values["outcome"] != outcome || !strings.HasPrefix(got, line) || strings.Count(got, "\n") != 1 {
			t.Errorf("%s: %+v %q", name, r, got)
		}
	}
	// asks is the same with no release named, asked of the function that the verb and the delivery call.
	p, dir, err := pullProject(w)
	must(t, err)
	asks := func(name string, exit int, line string) {
		t.Helper()
		if a := pullApproval(w, p, dir, ""); a.Exit != exit || !strings.HasPrefix(a.line(), line) || strings.Contains(a.line(), "\n") {
			t.Errorf("%s: %+v %q", name, a, a.line())
		}
	}
	put := func(path, text string) {
		t.Helper()
		if err := os.RemoveAll(path); err != nil {
			t.Fatal(err)
		}
		if err := w.FS.Mkdir(path[:strings.LastIndex(path, "/")], 0o755); err != nil {
			t.Fatal(err)
		}
		if err := w.FS.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	gone := func(path string) {
		t.Helper()
		if err := os.RemoveAll(path); err != nil {
			t.Fatal(err)
		}
	}
	const (
		yes    = "MERGE-PREAPPROVED form=standing "
		no     = "MERGE-NOT-PREAPPROVED "
		cannot = no + pullRequestsRel + " cannot be read"
	)
	on := pullTestEntry("01", "(typed)", "s1", "ai-dlc-update merges pre-approved")

	want("no history", 1, cannot)
	put(req, on)
	want("standing", 0, yes)

	put(req, on+"\x00")
	asks("a NUL in the requests", 2, no+pullRequestsRel+" holds a NUL")
	put(req, on)
	put(ans, "\x00\n")
	asks("a NUL in the answers", 2, no+pullAnswersRel+" holds a NUL")
	put(ans, "")
	asks("an empty answers history", 0, yes)
	gone(ans)
	if err := os.Mkdir(ans, 0o755); err != nil {
		t.Fatal(err)
	}
	asks("answers a directory", 2, no+ans+" cannot be read")
	gone(ans)

	gone(req)
	if err := os.Mkdir(req, 0o755); err != nil {
		t.Fatal(err)
	}
	asks("requests a directory", 2, no+req+" cannot be read")
	gone(req)
	if err := os.Symlink("nowhere", req); err != nil {
		t.Fatal(err)
	}
	asks("a link to nothing", 2, no+req+" cannot be read")
	gone(req)
	if err := syscall.Mkfifo(req, 0o644); err != nil {
		t.Fatal(err)
	}
	asks("a fifo", 2, no+req+" cannot be read")
	put(req, on)
	if err := os.Chmod(req, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := os.ReadFile(req); err != nil {
		asks("no read permission", 2, no+req+" cannot be read")
	}
	put(req, on)

	put(snap, "junk\n")
	want("a snapshot that does not parse", 2, no+snap+" does not parse")
	gone(snap)
	if err := os.Mkdir(snap, 0o755); err != nil {
		t.Fatal(err)
	}
	want("a snapshot that is a directory", 2, no+snap+" cannot be read")
	gone(snap)

	put(req, pullTestEntry("02", "/ai-dlc-update", "s1", "merges-approved"))
	row := "2026-12-26T10:02:00Z -- /ai-dlc-update\t" + pullTestSha + "\n"
	want("pull, unbound", 0, "MERGE-PREAPPROVED form=pull ")
	put(bound, row)
	want("bound, no snapshot", 1, no+"the entry approved another pull")
	put(snap, "ai-dlc-dirty-snapshot 2 "+pullTestSha+" run-1\n")
	want("bound to this pull", 0, "MERGE-PREAPPROVED form=pull ")
	put(snap, "ai-dlc-dirty-snapshot 2 "+strings.Repeat("f", 40)+" run-1\n")
	want("bound to another", 1, no+"the entry approved another pull")
	put(bound, "junk\n")
	asks("a damaged approval row", 2, no+bound+" does not parse")
	gone(bound)
	if err := os.Mkdir(bound, 0o755); err != nil {
		t.Fatal(err)
	}
	asks("approvals a directory", 2, no+bound+" cannot be read")
	gone(bound)

	// A yes for a release known binds the entry to it, once; another release is refused from then on.
	sha2 := strings.Repeat("f", 40)
	holds := func(name, text string) {
		t.Helper()
		if b, err := os.ReadFile(bound); err != nil || string(b) != text {
			t.Errorf("%s: the bindings are %q %v", name, b, err)
		}
	}
	put(snap, "ai-dlc-dirty-snapshot 2 "+pullTestSha+" run-1\n")
	want("unbound, a release known", 0, "MERGE-PREAPPROVED form=pull ")
	want("the same again", 0, "MERGE-PREAPPROVED form=pull ")
	holds("bound by the answer", row)
	gone(bound)
	gone(snap)

	// Earlier engines bound in the worktree's own git directory; what is written goes to the shared one alone.
	own := t.TempDir()
	ownBound := own + "/ai-dlc-pull/merge-approvals"
	linked := func(name, theirs string, exit int) pullApprovalAnswer {
		t.Helper()
		a := pullApprovalOf(w, p, own, theirs)
		if a.Exit != exit {
			t.Errorf("%s: %+v", name, a)
		}
		return a
	}
	put(bound, row)
	linked("bound in the shared file, asked elsewhere", sha2, 1)
	linked("bound in the shared file, asked elsewhere for it", pullTestSha, 0)
	put(ownBound, strings.Replace(row, pullTestSha, sha2, 1))
	linked("the two files differ", pullTestSha, 1)
	gone(bound)
	linked("bound in the own file to another", pullTestSha, 1)
	must(t, pullApprovalBind(w, p, linked("bound in the own file", sha2, 0), sha2))
	holds("bound in the shared file too", strings.Replace(row, pullTestSha, sha2, 1))
	gone(bound)
	gone(ownBound)

	// A bare command of this session ends an unbound approval and no bound one.
	bare := record.UpdateBarePath(w.Root + "/.git")
	if bare != pullRunsFile(w.Root+"/.git", "bare-commands") {
		t.Errorf("the bare commands are kept at %s", bare)
	}
	put(bare, "2026-12-26T10:01:00Z\ts1\n2026-12-26T10:03:00Z\ts2\n")
	asks("a bare command before it, and another session's", 0, "MERGE-PREAPPROVED form=pull ")
	must(t, record.UpdateBareAppend(w, "2026-12-26T10:02:00Z", "s1"))
	asks("a bare command of its second", 1, no+"the entry was not bound to a release")
	put(bound, row)
	linked("a bare command after the binding", pullTestSha, 0)
	gone(bound)
	put(bare, "junk\n")
	asks("a damaged record of bare commands", 2, no+bare+" does not parse")
	gone(bare)
	must(t, os.Mkdir(bare, 0o755))
	asks("a record of bare commands that cannot be read", 2, no+bare+" cannot be read")
	gone(bare)
	c.SetEnv("CLAUDE_CODE_SESSION_ID", "s2")
	asks("another session", 1, no+"no standing approval")

	put(req, on)
	pullTestGit(t, w, "commit", "-q", "--allow-empty", "-m", "one")
	pullTestGit(t, w, "checkout", "-q", "-b", "ai-dlc-update/untangle-1")
	asks("an untangle branch", 1, no+"an untangle branch")
	pullTestGit(t, w, "tag", "ai-dlc-update/untangle-1")
	asks("an untangle branch with a tag of its name", 1, no+"an untangle branch")
	pullTestGit(t, w, "checkout", "-q", "-b", "ai-dlc-update/1.2.3-reconcile-1")
	asks("an update branch", 0, yes)
	pullTestGit(t, w, "checkout", "-q", "--detach")
	asks("on no branch", 1, no+"the checkout is on no branch")
	gone(w.Root + "/.git")
	want("no repository", 2, no+"git finds no repository at "+w.Root)

	run0 := w.Run
	w.Run = func(base.Cmd) base.Out {
		return base.Out{Exit: 128, Stderr: []byte("fatal: one\nhint: two\n")}
	}
	want("git says more than one line", 2, no+"git finds no repository at "+w.Root+": fatal: one\n")
	w.Run = run0
	if got := pullApprovalUnknown("a\nb\rc").line(); got != no+"a b c" {
		t.Errorf("a reason with line ends: %q", got)
	}

	if r := PullMergeApproval(w, []string{"x"}); r.Exit != 2 {
		t.Errorf("an argument: %+v", r)
	}
	var zero pullApprovalAnswer
	if zero.preapproved() || zero.line() != no {
		t.Errorf("the zero answer: %q", zero.line())
	}
}

// A linked worktree writes where every worktree reads.
func TestPullApprovalBindInALinkedWorktree(t *testing.T) {
	basetest.Beside(t)
	w, _, _, linked := reportWorld(t)
	p, err := ProjOpen(w, linked)
	must(t, err)
	must(t, pullApprovalBind(w, p, pullApprovalAnswer{Form: pullApprovalPull, Source: "h", Unbound: true}, pullTestSha))
	main, err := ProjOpen(w, w.Root)
	must(t, err)
	if rows, err := pullApprovalLook(w, main, w.Root+"/.git", "s1", "h"); err != nil || rows.Common != pullTestSha {
		t.Errorf("the first worktree reads %+v %v", rows, err)
	}
}
