package release

import (
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// leadMoment is something that happens while a step runs: do is run when the first command that at picks has given
// its answer, before the step has it.
type leadMoment struct {
	at func(base.Cmd) bool
	do func()
}

// between runs a step with moments in it, which come in the order given, and answers how many came. What a moment
// runs itself has none in it.
func (l *leadLab) between(run func(base.World, []string) base.Result, args []string, moments ...leadMoment) (r base.Result, came int) {
	plain := l.w.Run
	w := l.w
	w.Run = func(c base.Cmd) base.Out {
		out := plain(c)
		if came < len(moments) && moments[came].at(c) {
			came++
			moments[came-1].do()
		}
		return out
	}
	return run(w, args), came
}

// leadAsks picks a command that runs in a directory and holds the words given.
func leadAsks(dir, words string) func(base.Cmd) bool {
	return func(c base.Cmd) bool { return c.Dir == dir && strings.Contains(strings.Join(c.Argv, " "), words) }
}

func (l *leadLab) plainStamp(name string) string {
	l.t.Helper()
	return l.want(LeadStamp, 0, "", "--branch", name, l.commit(l.base, name+"\n", map[string]string{name: "x\n"})).Values["stamp"]
}

// The way back that an opening records is where the main checkout stands when it takes the window, not where another
// opening had put it for a while.
func TestLeadWindowRecordsTheTrueWayBack(t *testing.T) {
	t.Parallel()
	l := newLeadLab(t)
	a, b := l.plainStamp("a"), l.plainStamp("b")
	openB := func() { l.want(LeadWindowOpen, 0, "", "--release", "b", "--confirmed", "s") }
	closeB := func() { l.want(LeadWindowClose, 0, "", "--release", "b") }
	openA := []string{"--release", "a", "--confirmed", "s"}
	// The look at a's worktree comes after a found no window, and before it looks at the main checkout.
	looked, head := leadAsks(l.home+"/a/tree", "status"), leadAsks(l.w.Root, "HEAD^{commit}")

	r, came := l.between(LeadWindowOpen, openA, leadMoment{looked, openB}, leadMoment{head, closeB})
	if came < 1 || r.Exit != 1 || r.Values["outcome"] != "W1" || !strings.HasPrefix(l.state(leadWindowFile), "branch b\nstamp "+b+"\nrestore "+l.base+"\n") || l.rev("HEAD") != b {
		t.Errorf("a while b holds the window: %d moment(s), exit %d %v, HEAD %s, window %q; the base is %s", came, r.Exit, r.Values, l.rev("HEAD"), l.state(leadWindowFile), l.base)
	}
	for _, name := range []string{"a", "b"} { // whichever of them holds it
		LeadWindowClose(l.w, []string{"--release", name})
	}
	l.git("checkout", "-q", "--detach", l.base)

	r, came = l.between(LeadWindowOpen, openA, leadMoment{looked, func() { openB(); closeB() }})
	if came != 1 || r.Exit != 0 || r.Values["restore"] != l.base || l.rev("HEAD") != a {
		t.Errorf("a after b has closed: %d moment(s), exit %d %v, HEAD %s", came, r.Exit, r.Values, l.rev("HEAD"))
	}
	l.want(LeadWindowClose, 0, "")

	// Nobody can take the window between a's look at HEAD and its record.
	var other base.Result
	r, came = l.between(LeadWindowOpen, openA, leadMoment{head, func() {
		other = LeadWindowOpen(l.w, []string{"--release", "b", "--confirmed", "s"})
	}})
	if came != 1 || other.Exit != 1 || other.Values["outcome"] != "W1" || r.Exit != 0 || r.Values["restore"] != l.base || l.rev("HEAD") != a {
		t.Errorf("b while a takes the window: %d moment(s), b exit %d %v, a exit %d %v, HEAD %s", came, other.Exit, other.Values, r.Exit, r.Values, l.rev("HEAD"))
	}
}

// A push gate that starts while a close fetches origin's main keeps the main checkout where it is.
func TestLeadWindowCloseLooksAfterItsFetch(t *testing.T) {
	t.Parallel()
	l := newLeadLab(t)
	a := l.plainStamp("a")
	l.want(LeadWindowOpen, 0, "", "--confirmed", "s")
	pid := 4194001
	r, came := l.between(LeadWindowClose, []string{"--abandon"}, leadMoment{leadAsks(l.w.Root, "fetch -q origin main"), func() {
		l.c.SetAlive(pid, basetest.Start)
		put(t, base.World{Root: l.w.Root + "/.git"}, leadGateMarker+itoa(pid), itoa(pid)+" Wed Jan  2 03:04:05 2030\n")
	}})
	if came != 1 || r.Exit != 1 || r.Values["outcome"] != "W3" || l.rev("HEAD") != a || !strings.HasPrefix(l.state(leadWindowFile), "branch a\n") {
		t.Errorf("%d moment(s), exit %d %v, HEAD %s, window %q", came, r.Exit, r.Values, l.rev("HEAD"), l.state(leadWindowFile))
	}
	l.c.SetDead(pid)
	l.want(LeadWindowClose, 0, "", "--abandon")
}

// A close moves the main checkout for the window it read, and for no other that was opened while it fetched.
func TestLeadWindowCloseLeavesAnother(t *testing.T) {
	t.Parallel()
	l := newLeadLab(t)
	l.plainStamp("a")
	b := l.plainStamp("b")
	fetch, abandon := leadAsks(l.w.Root, "fetch -q origin main"), []string{"--release", "a", "--abandon"}
	open := func(name, by string) { l.want(LeadWindowOpen, 0, "", "--release", name, "--confirmed", by) }
	shut := func() { l.want(LeadWindowClose, 0, "", "--release", "a") }
	for _, c := range []struct {
		name    string
		do      func()
		exit    int
		outcome string
		record  string
		head    string
	}{
		{"another release's", func() { shut(); open("b", "s") }, 1, "W1", "branch b\n", b},
		{"the same release's, opened again", func() { shut(); open("a", "t") }, 1, "W1", "branch a\n", "a"},
		{"none any more", shut, 2, "", "no file", l.base},
	} {
		open("a", "s")
		r, came := l.between(LeadWindowClose, abandon, leadMoment{fetch, c.do})
		if c.head == "a" {
			c.head = l.rev("HEAD")
			if c.head == l.base {
				t.Errorf("%s: the main checkout was moved", c.name)
			}
		}
		if came != 1 || r.Exit != c.exit || r.Values["outcome"] != c.outcome || !strings.HasPrefix(l.state(leadWindowFile), c.record) || l.rev("HEAD") != c.head {
			t.Errorf("%s: %d moment(s), exit %d %v, HEAD %s, window %q", c.name, came, r.Exit, r.Values, l.rev("HEAD"), l.state(leadWindowFile))
		}
		LeadWindowClose(l.w, nil)
		l.git("checkout", "-q", "--detach", l.base)
	}

	// Nobody can take the window's record between the move of the checkout and the end of the close.
	open("a", "s")
	var other base.Result
	r, came := l.between(LeadWindowClose, []string{"--release", "a"}, leadMoment{leadAsks(l.w.Root, "checkout -q --detach"), func() {
		other = LeadWindowClose(l.w, []string{"--release", "a"})
	}})
	if came != 1 || other.Exit != 1 || other.Values["outcome"] != "W1" || r.Exit != 0 || l.rev("HEAD") != l.base || l.state(leadWindowFile) != "no file" {
		t.Errorf("a close in a close: %d moment(s), the inner exit %d %v, the outer exit %d %v, HEAD %s, window %q", came, other.Exit, other.Values, r.Exit, r.Values, l.rev("HEAD"), l.state(leadWindowFile))
	}
}

// A landing moves the main checkout only while nobody can take the window.
func TestLeadLandedKeepsTheWindowShut(t *testing.T) {
	t.Parallel()
	l := newLeadLab(t)
	a, b := l.plainStamp("a"), l.plainStamp("b")
	main := l.git("commit-tree", "-p", l.base, "-m", "a (#5)", a+"^{tree}")
	l.moveMain(main)
	l.pulls = []leadLabPull{{number: "5", branch: "a", state: "MERGED", head: a, merge: main}}
	var other base.Result
	r, came := l.between(LeadLanded, []string{"--release", "a", "--handoff-dir", l.home}, leadMoment{leadAsks(l.w.Root, "status"), func() {
		other = LeadWindowOpen(l.w, []string{"--release", "b", "--confirmed", "s"})
	}})
	if came != 1 || other.Exit != 1 || other.Values["outcome"] != "W1" || r.Exit != 0 || l.rev("HEAD") != main || l.state(leadWindowFile) != "no file" {
		t.Errorf("%d moment(s), b exit %d %v, landing exit %d %v, HEAD %s, window %q", came, other.Exit, other.Values, r.Exit, r.Values, l.rev("HEAD"), l.state(leadWindowFile))
	}
	if r := l.want(LeadWindowOpen, 0, "", "--release", "b", "--confirmed", "s"); r.Values["restore"] != main || l.rev("HEAD") != b {
		t.Errorf("a window after the landing: %v, HEAD %s", r.Values, l.rev("HEAD"))
	}
}

// What origin holds is asked again when the pull request has been opened: the merge that follows rests on it.
func TestLeadMergeLooksAgainAfterOpening(t *testing.T) {
	t.Parallel()
	l := newLeadLab(t)
	a := l.plainStamp("a")
	l.shell(l.want(LeadPush, 0, "").Values["line"])
	opened := func(c base.Cmd) bool {
		return len(l.pulls) > 0 && strings.HasPrefix(strings.Join(c.Argv, " "), "gh pr list")
	}
	next := l.commit(l.base, "another\n", map[string]string{"z": "z\n"})
	for _, c := range []struct {
		name, main string
		do         func()
	}{
		{"the branch is gone", l.base, func() { l.git("push", "-q", "--no-verify", "origin", ":refs/heads/a") }},
		{"main moved", next, func() { l.moveMain(next) }},
	} {
		l.pulls, l.ghCalls = nil, nil
		l.git("push", "-q", "--no-verify", "origin", a+":refs/heads/a")
		l.git("-C", l.origin, "update-ref", "refs/heads/main", l.base)
		before := len(l.c.Stderr())
		r, came := l.between(LeadMerge, nil, leadMoment{opened, c.do})
		said, calls := l.c.Stderr()[before:], strings.Join(l.ghCalls, "\n")
		if came != 1 || r.Exit != 1 || r.Values["outcome"] != "M1" || !strings.Contains(said, "#41") {
			t.Errorf("%s: %d moment(s), exit %d %v\n%s", c.name, came, r.Exit, r.Values, said)
		}
		if strings.Contains(calls, "pr merge") || len(l.pulls) != 1 || l.pulls[0].state != "OPEN" || l.git("-C", l.origin, "rev-parse", "main") != c.main {
			t.Errorf("%s: gh was asked\n%s\nand the pull requests are %+v", c.name, calls, l.pulls)
		}
	}

	// A request that somebody merged as soon as it was open is merged, and main has moved for that reason.
	l.pulls, l.ghCalls = nil, nil
	l.git("push", "-q", "--no-verify", "origin", "+"+a+":refs/heads/a")
	l.git("-C", l.origin, "update-ref", "refs/heads/main", l.base)
	created := func(c base.Cmd) bool { return strings.HasPrefix(strings.Join(c.Argv, " "), "gh pr create") }
	before := len(l.c.Stderr())
	r, came := l.between(LeadMerge, nil, leadMoment{created, func() {
		l.gh([]string{"pr", "merge", "41", "--subject", "a (#41)", "--body-file", l.home + "/a/body"})
	}})
	if n := strings.Count(strings.Join(l.ghCalls, "\n"), "pr merge"); came != 1 || r.Exit != 0 || r.Values["pull"] != "41" || r.Values["main"] != l.pulls[0].merge || n != 1 {
		t.Errorf("merged by another: %d moment(s), exit %d %v, %d merge(s) asked of gh\n%s", came, r.Exit, r.Values, n, l.c.Stderr()[before:])
	}
}

// A stamp is one commit on its base, also when a receipt that ran in its worktree made a commit there.
func TestLeadStampIsOneCommitOnItsBase(t *testing.T) {
	t.Parallel()
	l := newLeadLab(t)
	closing := func(name, receipt string) []string {
		return []string{"--version", "1.6.0", "--branch", name, l.member("First", "two text", "**LANDED (v"+leadPH+").** x\nverify: sh "+receipt, nil)}
	}
	before := len(l.c.Stderr())
	r := LeadStamp(l.w, closing("bad", "git commit -q --allow-empty -m x"))
	if said := l.c.Stderr()[before:]; r.Exit != 1 || r.Values["outcome"] != "S7" || !strings.Contains(said, "is not one commit on its base") {
		t.Errorf("a receipt that commits: exit %d %v\n%s", r.Exit, r.Values, said)
		if r.Exit == 0 {
			t.Errorf("the parent of that stamp is %s, the base %s", l.rev(r.Values["stamp"]+"^"), l.base)
		}
	}
	if good := l.want(LeadStamp, 0, "", closing("good", "git log -1")...).Values["stamp"]; l.rev(good+"^") != l.base {
		t.Errorf("the parent of %s is not the base", good)
	}
}

// A restack that cannot have the window's record leaves the release as it was, so that the same command can be run
// again; and it says that the release holds the window only when it does.
func TestLeadRestackBesideTheWindow(t *testing.T) {
	t.Parallel()
	l := newLeadLab(t)
	old := l.plainStamp("a")
	l.want(LeadWindowOpen, 0, "", "--confirmed", "s")
	first := l.commit(l.base, "the same tree\n", nil)
	l.moveMain(first)
	rebased := leadAsks(l.home+"/a/tree", "rebase -q")
	put(t, base.World{Root: l.home}, "a/push.rc", "1\n")

	var free func()
	r, came := l.between(LeadRestack, []string{"--branch", "b"}, leadMoment{rebased, func() {
		var err error
		if free, err = l.w.Lock(base.LockSpec{Dir: l.home + "/" + leadWindowFile + ".lock"}); err != nil {
			t.Fatal(err)
		}
	}})
	free()
	if came != 1 || r.Exit != 1 || r.Values["outcome"] != "W1" || l.state("a/stamp") != old+"\n" || l.state("a/branch") != "a\n" || l.state("a/push.rc") != "1\n" ||
		l.git("-C", l.home+"/a/tree", "rev-parse", "HEAD") != old || !strings.HasPrefix(l.state(leadWindowFile), "branch a\nstamp "+old+"\n") {
		t.Errorf("the record is in use: %d moment(s), exit %d %v, stamp %q, window %q", came, r.Exit, r.Values, l.state("a/stamp"), l.state(leadWindowFile))
	}
	again := LeadRestack(l.w, []string{"--branch", "b"})
	if moved := again.Values["stamp"]; again.Exit != 0 || l.state("a/stamp") != moved+"\n" || !strings.HasPrefix(l.state(leadWindowFile), "branch b\nstamp "+moved+"\n") || !strings.Contains(l.c.Stdout(), "b holds the window now") {
		t.Errorf("run again: exit %d %v, window %q", again.Exit, again.Values, l.state(leadWindowFile))
	}

	l.moveMain(l.commit(first, "the same tree again\n", nil))
	r, came = l.between(LeadRestack, []string{"--branch", "c"}, leadMoment{rebased, func() { l.want(LeadWindowClose, 0, "") }})
	if came != 1 || r.Exit != 0 || l.state(leadWindowFile) != "no file" || strings.Contains(l.c.Stdout(), "c holds the window now") {
		t.Errorf("the window is closed meanwhile: %d moment(s), exit %d %v, window %q\n%s", came, r.Exit, r.Values, l.state(leadWindowFile), l.c.Stdout())
	}
}
