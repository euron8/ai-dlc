package release

import (
	"errors"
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
	judged := leadAsks(l.w.Root, "merge-tree") // after the first look at the window, before the lock
	put(t, base.World{Root: l.home}, "a/push.rc", "1\n")

	var free func()
	r, came := l.between(LeadRestack, []string{"--branch", "b"}, leadMoment{judged, func() {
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
	r, came = l.between(LeadRestack, []string{"--branch", "c"}, leadMoment{judged, func() { l.want(LeadWindowClose, 0, "") }})
	if came != 1 || r.Exit != 0 || l.state(leadWindowFile) != "no file" || strings.Contains(l.c.Stdout(), "c holds the window now") {
		t.Errorf("the window is closed meanwhile: %d moment(s), exit %d %v, window %q\n%s", came, r.Exit, r.Values, l.state(leadWindowFile), l.c.Stdout())
	}
}

// A restack that stamps the members again leaves the old release whole when it may not make it void, and names the
// commands that end it: a second restack to that name is refused, for the name holds the new stamp by then.
func TestLeadRestackKeepsAHeldRelease(t *testing.T) {
	t.Parallel()
	l := newLeadLab(t)
	l.plainStamp("a")
	main := l.base
	stamping := leadAsks(l.w.Root, "worktree add") // after the look at the window that restack begins with
	restack := func(from, to string, w base.World, moments ...leadMoment) (r base.Result, came int, said string) {
		main = l.commit(main, "a file of its own\n", map[string]string{"for-" + to: "x\n"})
		l.moveMain(main)
		before := len(l.c.Stderr())
		r, came = l.between(func(x base.World, args []string) base.Result { x.Lock = w.Lock; return LeadRestack(x, args) }, []string{"--release", from, "--branch", to}, moments...)
		return r, came, l.c.Stderr()[before:]
	}
	stands := func(from, to string) bool {
		return l.state(from+"/branch") == from+"\n" && l.there(l.home+"/"+from+"/tree") && l.state(to+"/stamp") != "no file"
	}

	open := func(name string) { l.want(LeadWindowOpen, 0, "", "--release", name, "--confirmed", "s") }
	late, opened := l.w, false
	late.Lock = func(s base.LockSpec) (func(), error) { // the last moment before the look that decides
		if !opened && l.state("c/stamp") != "no file" {
			opened = true
			open("b")
		}
		return l.w.Lock(s)
	}
	for _, c := range []struct {
		from, to string
		w        base.World
		moments  []leadMoment
	}{
		{"a", "b", l.w, []leadMoment{{stamping, func() { open("a") }}}},
		{"b", "c", late, nil},
	} {
		stamp := l.state(c.from + "/stamp")
		r, came, said := restack(c.from, c.to, c.w, c.moments...)
		if came != len(c.moments) || r.Exit != 1 || r.Values["outcome"] != "R2" || !stands(c.from, c.to) || !strings.HasPrefix(l.state(leadWindowFile), "branch "+c.from+"\nstamp "+stamp) {
			t.Fatalf("a window opened for %s meanwhile: %d moment(s), exit %d %v, window %q, both stand %v", c.from, came, r.Exit, r.Values, l.state(leadWindowFile), stands(c.from, c.to))
		}
		if !strings.Contains(said, LeadWindowCloseVerb+" --release "+c.from+", then "+LeadVoidVerb+" --release "+c.from) {
			t.Errorf("the way on is not named:\n%s", said)
		}
		l.want(LeadWindowClose, 0, "", "--release", c.from)
		l.want(LeadVoid, 0, "", "--release", c.from)
	}

	free := func() {}
	recorded := leadAsks(l.w.Root, "ls-remote") // the void's first question, once the new stamp is made
	r, came, said := restack("c", "d", l.w, leadMoment{stamping, func() {}}, leadMoment{recorded, func() {
		var err error
		if free, err = l.w.Lock(base.LockSpec{Dir: l.home + "/" + leadWindowFile + ".lock"}); err != nil {
			t.Fatal(err)
		}
	}})
	free()
	if came != 2 || r.Exit != 1 || r.Values["outcome"] != "W1" || !stands("c", "d") {
		t.Errorf("the record is in use: %d moment(s), exit %d %v, both stand %v", came, r.Exit, r.Values, stands("c", "d"))
	}
	if !strings.Contains(said, LeadVoidVerb+" --release c") || strings.Contains(said, "run the same command again") {
		t.Errorf("the way on is not named:\n%s", said)
	}
	l.want(LeadVoid, 0, "", "--release", "c")

	plain := l.w.Run
	l.w.Run = func(c base.Cmd) base.Out {
		if strings.Contains(strings.Join(c.Argv, " "), "ls-remote") && l.state("e/stamp") != "no file" {
			return base.Out{Exit: 128, Stderr: []byte("no route\n")}
		}
		return plain(c)
	}
	r, _, said = restack("d", "e", l.w)
	l.w.Run = plain
	if r.Exit != 2 || !stands("d", "e") || !strings.Contains(said, "no route") || !strings.Contains(said, LeadVoidVerb+" --release d") {
		t.Errorf("origin is gone after the new stamp: exit %d %v, both stand %v\n%s", r.Exit, r.Values, stands("d", "e"), said)
	}
	l.want(LeadVoid, 0, "", "--release", "d")
}

// A step that works on a release a restack or a void changed meanwhile stops, and nothing is recorded or removed.
func TestLeadStepsSeeAChangedRelease(t *testing.T) {
	t.Parallel()
	l := newLeadLab(t)
	l.plainStamp("a")
	same := l.commit(l.base, "the same tree\n", nil)
	open := func(name string) []string { return []string{"--release", name, "--confirmed", "s"} }
	restack := func(name string) func() { return func() { l.want(LeadRestack, 0, "", "--branch", name) } }
	for _, c := range []struct{ name, from, to, main string }{
		{"under a new name alone", "a", "b", l.base},
		{"onto another main", "b", "c", same},
	} {
		l.moveMain(c.main)
		r, came := l.between(LeadWindowOpen, open(c.from), leadMoment{leadAsks(l.home+"/a/tree", "status"), restack(c.to)})
		if came != 1 || r.Exit != 2 || l.state(leadWindowFile) != "no file" || l.rev("HEAD") != l.base {
			t.Errorf("restacked %s: %d moment(s), exit %d %v, HEAD %s, window %q", c.name, came, r.Exit, r.Values, l.rev("HEAD"), l.state(leadWindowFile))
		}
		LeadWindowClose(l.w, nil)
	}

	l.moveMain(l.commit(same, "the same tree again\n", nil))
	r, came := l.between(LeadVoid, nil, leadMoment{leadAsks(l.w.Root, "ls-remote"), func() { LeadRestack(l.w, []string{"--branch", "d"}) }})
	if came != 1 || r.Exit != 2 || l.state("a/branch") != "d\n" || !l.there(l.home+"/a/tree") {
		t.Errorf("a void beside a restack: %d moment(s), exit %d %v, branch %q", came, r.Exit, r.Values, l.state("a/branch"))
	}

	// Made void after the last look at its worktree, right before the lock is taken.
	w, voided := l.w, false
	w.Lock = func(s base.LockSpec) (func(), error) {
		if !voided {
			voided = true
			l.want(LeadVoid, 0, "")
		}
		return l.w.Lock(s)
	}
	before := len(l.c.Stderr())
	r = LeadWindowOpen(w, open("d"))
	if said := l.c.Stderr()[before:]; !voided || r.Exit != 2 || !strings.Contains(said, "another step changed") || l.state(leadWindowFile) != "no file" || l.rev("HEAD") != l.base {
		t.Errorf("made void: exit %d %v, HEAD %s, window %q\n%s", r.Exit, r.Values, l.rev("HEAD"), l.state(leadWindowFile), said)
	}
}

// A restack that moves a stamp works on the release as it read it, or leaves it as another step made it.
func TestLeadRestackLeavesAChangedRelease(t *testing.T) {
	t.Parallel()
	l := newLeadLab(t)
	l.plainStamp("a")
	main := l.base
	judged := leadAsks(l.w.Root, "merge-tree") // after the looks at the release, before the first change
	restack := func(name string, m leadMoment) (base.Result, int, string) {
		l.git("-C", l.home+"/a/tree", "reset", "-q", "--hard", strings.TrimSuffix(l.state("a/stamp"), "\n")) // each case begins whole
		main = l.commit(main, "the same tree\n", nil)
		l.moveMain(main)
		before := len(l.c.Stderr())
		r, came := l.between(LeadRestack, []string{"--branch", name}, m)
		return r, came, l.c.Stderr()[before:]
	}
	at := func() string { return l.git("-C", l.home+"/a/tree", "rev-parse", "HEAD") + "\n" }

	r, came, said := restack("b", leadMoment{judged, func() { l.want(LeadRestack, 0, "", "--branch", "x") }})
	if came != 1 || r.Exit != 2 || l.state("a/branch") != "x\n" || l.state("a/base") != main+"\n" || at() != l.state("a/stamp") || !strings.Contains(said, "another step changed") {
		t.Errorf("restacked meanwhile: %d moment(s), exit %d %v, branch %q, worktree at its stamp %v\n%s", came, r.Exit, r.Values, l.state("a/branch"), at() == l.state("a/stamp"), said)
	}

	edit := "someone's edit\n"
	r, came, said = restack("c", leadMoment{judged, func() { put(t, base.World{Root: l.home}, "a/tree/tool.txt", edit) }})
	if came != 1 || r.Exit != 1 || r.Values["outcome"] != "R1" || l.state("a/tree/tool.txt") != edit || l.state("a/branch") != "x\n" {
		t.Errorf("a file edited meanwhile: %d moment(s), exit %d %v, the file %q\n%s", came, r.Exit, r.Values, l.state("a/tree/tool.txt"), said)
	}

	var other base.Result
	r, came, said = restack("d", leadMoment{leadAsks(l.home+"/a/tree", "rebase -q"), func() { other = LeadVoid(l.w, nil) }})
	if came != 1 || other.Exit != 1 || other.Values["outcome"] != "W1" || r.Exit != 0 || l.state("a/branch") != "d\n" || at() != l.state("a/stamp") {
		t.Errorf("a void while the stamp moves: %d moment(s), the void exit %d %v, the restack exit %d %v\n%s", came, other.Exit, other.Values, r.Exit, r.Values, said)
	}

	r, came, said = restack("e", leadMoment{judged, func() { l.want(LeadVoid, 0, "") }})
	if came != 1 || r.Exit != 2 || l.there(l.home+"/a") || !strings.Contains(said, "another step changed") {
		t.Errorf("made void meanwhile: %d moment(s), exit %d %v, a there %v\n%s", came, r.Exit, r.Values, l.there(l.home+"/a"), said)
	}
}

// Two steps that want one new name at the same moment: one gets it, and the other records nothing.
func TestLeadNameGoesToOneRelease(t *testing.T) {
	t.Parallel()
	l := newLeadLab(t)
	a := l.plainStamp("a")
	building := leadAsks(l.w.Root, "worktree add")
	member := func(name string) []string {
		return []string{"--branch", name, l.commit(l.base, name+"\n", map[string]string{name: "x\n"})}
	}

	r, came := l.between(LeadStamp, member("b"), leadMoment{building, func() { l.want(LeadRestack, 0, "", "--release", "a", "--branch", "b") }})
	if came != 1 || r.Exit != 1 || r.Values["outcome"] != "S12" || l.state("a/branch") != "b\n" || l.state("b/stamp") != "no file" || l.there(l.home+"/b/tree") {
		t.Errorf("a restack takes the name of a stamp in work: %d moment(s), exit %d %v, a/branch %q, b/stamp %q", came, r.Exit, r.Values, l.state("a/branch"), l.state("b/stamp"))
	}

	r, came = l.between(LeadRestack, []string{"--release", "a", "--branch", "c"}, leadMoment{leadAsks(l.w.Root, "merge-tree"), func() { l.want(LeadStamp, 0, "", member("c")...) }})
	if came != 1 || r.Exit != 1 || r.Values["outcome"] != "S12" || l.state("a/branch") != "b\n" || l.state("a/stamp") != a+"\n" || l.state("c/branch") != "c\n" {
		t.Errorf("a stamp takes the name of a restack in work: %d moment(s), exit %d %v, a/branch %q, c/branch %q", came, r.Exit, r.Values, l.state("a/branch"), l.state("c/branch"))
	}

	// The record is in use for a moment when the stamp is built.
	busy := l.w
	busy.Lock = func(s base.LockSpec) (func(), error) {
		if strings.HasSuffix(s.Dir, leadWindowFile+".lock") && s.Wait == 0 {
			return nil, errors.New("held for a moment")
		}
		return l.w.Lock(s)
	}
	if r = LeadStamp(busy, member("e")); r.Exit != 0 || l.state("e/stamp") != r.Values["stamp"]+"\n" {
		t.Errorf("a built stamp does not wait for the record: exit %d %v", r.Exit, r.Values)
	}

	var other base.Result
	r, came = l.between(LeadStamp, member("d"), leadMoment{building, func() { other = LeadStamp(l.w, member("d")) }})
	if came != 1 || other.Exit != 1 || other.Values["outcome"] != "W1" || r.Exit != 0 || l.state("d/stamp") != r.Values["stamp"]+"\n" || l.git("-C", l.home+"/d/tree", "rev-parse", "HEAD") != r.Values["stamp"] {
		t.Errorf("two stamps of one name: %d moment(s), the second exit %d %v, the first exit %d %v, d/stamp %q", came, other.Exit, other.Values, r.Exit, r.Values, l.state("d/stamp"))
	}
}

// A step that finds the worktree off its stamp because a restack is moving it says to run it again, not to put the
// worktree back.
func TestLeadStepsBesideAMove(t *testing.T) {
	t.Parallel()
	l := newLeadLab(t)
	l.plainStamp("a")
	l.moveMain(l.commit(l.base, "the same tree\n", nil))
	r, came := l.between(LeadRestack, []string{"--branch", "b"}, leadMoment{leadAsks(l.home+"/a/tree", "rebase -q"), func() {
		l.want(LeadRestack, 1, "W1", "--branch", "c")
		l.want(LeadWindowOpen, 1, "W1", "--confirmed", "s")
		l.want(LeadPush, 1, "W1")
		l.want(LeadStatus, 0, "")
		l.want(LeadStamp, 1, "W1", "--branch", "b", l.commit(l.base, "b\n", map[string]string{"b": "x\n"})) // the very name the restack takes
	}})
	if came != 1 || r.Exit != 0 || l.state("a/branch") != "b\n" || l.git("-C", l.home+"/a/tree", "rev-parse", "HEAD")+"\n" != l.state("a/stamp") {
		t.Errorf("the restack: %d moment(s), exit %d %v, branch %q", came, r.Exit, r.Values, l.state("a/branch"))
	}
}
