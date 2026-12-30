package release

import (
	"errors"
	"fmt"
	"strings"
	"sync/atomic"

	"ai-dlc/internal/base"
)

// The names of the window's steps and of the restack.
const (
	LeadWindowOpenVerb   = "release window open"
	LeadWindowCloseVerb  = "release window close"
	LeadWindowStatusVerb = "release window status"
	LeadRestackVerb      = "release restack"
)

// liveGates is the push gates that run now, by pid, and the count of markers whose process ended.
func (d *leadDesk) liveGates() (live []string, dead int, err error) {
	names, err := d.W.FS.ReadDir(d.Common)
	if err != nil {
		return nil, 0, fmt.Errorf("%s cannot be listed: %v", d.Common, err)
	}
	for _, n := range names {
		pid, ok := strings.CutPrefix(n, leadGateMarker)
		if !ok {
			continue
		}
		f, err := d.readPlain(d.Common + "/" + n)
		if err != nil {
			return nil, 0, err
		}
		if !f.Has {
			continue // its push ended between the two looks
		}
		text := f.Data
		if len(text) == 0 {
			text = []byte(pid) // its hook has made it and not written it yet
		}
		if leadGateLive(text, d.W.Now().Location(), d.W.Alive) {
			live = append(live, pid)
		} else {
			dead++
		}
	}
	return live, dead, nil
}

// mayMove refuses to move a main checkout that is not clean, or while a push gate runs.
func (d *leadDesk) mayMove() error {
	if why, err := d.Main.unclean(); err != nil {
		return err
	} else if why != "" {
		return leadRefuse("W2", "the main checkout is not clean", why, "clean it")
	}
	live, dead, err := d.liveGates()
	if err != nil {
		return err
	}
	if len(live) > 0 {
		return leadRefuse("W3", "a push gate is live (pid "+strings.Join(live, " ")+"); it must end before the main checkout moves", fmt.Sprintf("%d dead marker(s) beside it", dead), "wait for that push to end")
	}
	if dead > 0 {
		d.note(fmt.Sprintf("%d push-gate marker(s) of ended processes", dead))
	}
	return nil
}

// LeadWindowOpen moves the main checkout to the stamp, so that a push runs the stamp's own hook, and
// records what to go back to. The record is written before the checkout moves; a step that fails or is
// stopped after that puts the checkout back and takes the record away.
//
// Exit 0: open (Values "restore"). Exit 1, Values "outcome": W1 a window is held; W2 the main checkout is
// not clean; W3 a push gate is live; W4 no session is named; W5 a push would still not run the stamp's hook.
// Exit 2: it could not run, or another step changed the release meanwhile.
func LeadWindowOpen(w base.World, args []string) base.Result {
	return leadStep(w, LeadWindowOpenVerb, func(d *leadDesk) (map[string]string, error) {
		want, rest, err := leadWords(args)
		if err != nil {
			return nil, err
		}
		var names []string
		if len(rest) > 0 {
			if rest[0] != "--confirmed" {
				return nil, fmt.Errorf("unknown argument %s", rest[0])
			}
			names = rest[1:]
		}
		for _, n := range names {
			if n == "" || n[0] == '-' || strings.Contains(n, "\n") {
				return nil, fmt.Errorf("'%s' is no session's name", n)
			}
		}
		r, err := d.choose(want)
		if err != nil {
			return nil, err
		}
		taken := func(now *leadWindow) error {
			return leadRefuse("W1", now.Branch+" holds the window", "opened "+now.Opened+", restores "+now.Restore, LeadWindowCloseVerb)
		}
		if now, err := d.window(); err != nil {
			return nil, err
		} else if now != nil {
			return nil, taken(now)
		}
		if len(names) == 0 {
			return nil, leadRefuse("W4", "no --confirmed name is given", "0 names", "ask each session, then give the names that answered")
		}
		if why, err := d.astray(r); err != nil {
			return nil, err
		} else if why != "" {
			return nil, fmt.Errorf("%s", why)
		}
		var was string
		if err := d.underWindowLock(func() error {
			// Asked again: another step may have taken the window since the look above.
			now, err := d.window()
			if err != nil {
				return err
			}
			if now != nil {
				return taken(now)
			}
			if err := d.changed(r); err != nil {
				return err
			}
			// The main checkout is looked at only here. An opening records the window before it moves the checkout, and
			// an opening that failed or a close takes the record away after its move, so what is seen here is no such
			// step's halfway state. An opening whose own window is closed before its checkout is the exception.
			if err := d.mayMove(); err != nil {
				return err
			}
			var ok bool
			if was, ok, err = d.Main.commit("HEAD"); err != nil {
				return err
			}
			if !ok {
				return fmt.Errorf("HEAD of the main checkout cannot be read")
			}
			return d.write(d.windowPath(), leadWindow{r.Branch, r.Stamp, was, d.time(), strings.Join(names, " ")}.text())
		}); err != nil {
			return nil, err
		}
		var open atomic.Bool
		d.W.AtExit(func(x base.World) {
			if !open.Load() {
				d.putBack(x, r.Stamp, was)
			}
		})
		if _, err := d.Main.want("checkout", "-q", "--detach", r.Stamp); err != nil {
			return nil, fmt.Errorf("the main checkout cannot be detached at the stamp: %v", err)
		}
		path, why, err := d.hookOf(r)
		if err != nil {
			return nil, err
		}
		if why != "" {
			return nil, leadRefuse("W5", "a push would not run the stamp's hook; the main checkout goes back to "+leadShort(was)+" and the window is not held", path+" "+why, "see core.hooksPath")
		}
		own, _, err := d.Main.at(r.Stamp, leadHook)
		if err != nil {
			return nil, err
		}
		before, _, err := d.Main.at(r.Base, leadHook)
		if err != nil {
			return nil, err
		}
		if string(own) == string(before) {
			d.note("the stamp's hook is its base's: this release needs no window")
		} else {
			d.note("a push would run the stamp's hook, which differs from its base's")
		}
		open.Store(true)
		d.say("window open: the main checkout is at %s; close restores %s", r.Stamp, was)
		return map[string]string{"restore": was}, nil
	})
}

// putBack undoes an opening that did not end: the checkout first, then the record. A record that is not
// this opening's, and one whose checkout could not go back, stays.
func (d *leadDesk) putBack(x base.World, stamp, was string) {
	b := &leadDesk{W: x, Verb: d.Verb, Main: commitFiles{leadRepo: leadRepo{x, d.Main.Dir}}, Common: d.Common, Home: d.Home}
	now, err := b.window()
	if err == nil && (now == nil || now.Stamp != stamp || now.Restore != was) {
		return
	}
	if err == nil {
		_, err = b.Main.want("checkout", "-q", "--detach", was)
	}
	if err == nil {
		err = b.remove(b.Home, leadWindowFile)
	}
	if err != nil {
		fmt.Fprintf(x.Stderr, "%s: the main checkout may not be back at %s, and %s stays: %v\n", d.Verb, was, base.ShownName(b.windowPath()), base.ShownName(err.Error()))
	}
}

// LeadWindowClose moves the main checkout back to where it was when the window opened, or with --abandon to
// origin's main, and takes the record away.
//
// Exit 0: closed (Values "main"). Exit 1, Values "outcome": W1 the window's record is no longer the one
// this close read, or another step is at it; W2, W3 as for an opening. The window stays held. Exit 2: it
// could not run, or no window is held.
func LeadWindowClose(w base.World, args []string) base.Result {
	return leadStep(w, LeadWindowCloseVerb, func(d *leadDesk) (map[string]string, error) {
		want, rest, err := leadWords(args)
		if err != nil {
			return nil, err
		}
		abandon := len(rest) > 0 && rest[0] == "--abandon"
		if abandon {
			rest = rest[1:]
		}
		if len(rest) > 0 {
			return nil, fmt.Errorf("unknown argument %s", rest[0])
		}
		now, err := d.window()
		if err != nil {
			return nil, err
		}
		if now == nil {
			return nil, fmt.Errorf("no window is held")
		}
		if want != "" && now.Branch != want {
			return nil, fmt.Errorf("%s holds the window, not %s", now.Branch, want)
		}
		to := now.Restore
		if abandon {
			origin, err := d.remote(now.Branch)
			if err != nil {
				return nil, err
			}
			to = origin.Main
			if err := d.fetchMain(to); err != nil {
				return nil, err
			}
		}
		if err := d.underWindowLock(func() error {
			// Asked again: in the time since the first look, a fetch among it, this window may have been closed and
			// another opened, a push gate may have started, or a file have changed.
			held, err := d.window()
			if err != nil {
				return err
			}
			if held == nil {
				return fmt.Errorf("no window is held any more: another step closed it")
			}
			if *held != *now {
				return leadRefuse("W1", "the window is not the one this close was started for: "+held.Branch+" holds it", "opened "+held.Opened+", restores "+held.Restore, LeadWindowStatusVerb)
			}
			if err := d.mayMove(); err != nil {
				return err
			}
			if _, err := d.Main.want("checkout", "-q", "--detach", to); err != nil {
				return fmt.Errorf("the main checkout cannot be detached at %s, and the window stays held: %v", to, err)
			}
			return d.remove(d.Home, leadWindowFile)
		}); err != nil {
			return nil, err
		}
		d.say("window closed: the main checkout is at %s", to)
		return map[string]string{"main": to}, nil
	})
}

// LeadWindowStatus says who holds the window. Values "held": the branch, or "".
func LeadWindowStatus(w base.World, args []string) base.Result {
	return leadStep(w, LeadWindowStatusVerb, func(d *leadDesk) (map[string]string, error) {
		if len(args) > 0 {
			return nil, fmt.Errorf("unknown argument %s", args[0])
		}
		now, err := d.window()
		if err != nil {
			return nil, err
		}
		if now == nil {
			d.say("no window is held")
			return map[string]string{"held": ""}, nil
		}
		d.say("window held:")
		for _, l := range strings.Split(strings.TrimSuffix(now.text(), "\n"), "\n") {
			d.say("  %s", l)
		}
		return map[string]string{"held": now.Branch}, nil
	})
}

// LeadRestack puts a stamp on origin's main as it is now, under a new branch name. When the stamp's tree
// stays what it is there, the commit moves; when it changes, the recorded members are stamped again and the
// old stamp is made void.
//
// Exit 0: Values "stamp", "moved" ("yes", or "no" for a new stamp). Exit 1, Values "outcome": R1 it cannot
// be put there under these arguments, or a member of it landed on its own, which landedMembers looks for; R2 the
// release holds the window and its tree changes; S12 the new name holds a stamp; W1 another step is at the window's
// record, and the stamp is not moved; X1 as for a void; any row of a stamp. When the members are stamped again, R2, W1
// and X1 can also come after the new stamp is recorded: the old one stands beside it then, and the refusal names the
// void that ends it. Exit 2: it could not run, or another step changed the release meanwhile.
func LeadRestack(w base.World, args []string) base.Result {
	return leadStep(w, LeadRestackVerb, func(d *leadDesk) (map[string]string, error) {
		want, rest, err := leadWords(args)
		if err != nil {
			return nil, err
		}
		ask, _, err := leadStampWords(append(append([]string{}, rest...), "HEAD"))
		if err != nil || len(ask.Members) != 1 || len(ask.Candidates) > 0 {
			if err == nil {
				err = fmt.Errorf("it takes --branch and --version only")
			}
			return nil, err
		}
		for i := 0; i < len(rest); i += 2 {
			if rest[i] == "--subject-file" {
				return nil, fmt.Errorf("unknown argument %s", rest[i])
			}
		}
		if err := d.branchName(ask.Branch); err != nil {
			return nil, err
		}
		r, err := d.choose(want)
		if err != nil {
			return nil, err
		}
		return d.restack(r, ask.Branch, ask.Version)
	})
}

func (d *leadDesk) restack(r *leadRelease, branch, version string) (map[string]string, error) {
	if err := d.nameFree(r, branch); err != nil {
		return nil, err
	}
	origin, err := d.remote(branch)
	if err != nil {
		return nil, err
	}
	main := origin.Main
	if err := d.fetchMain(main); err != nil {
		return nil, err
	}
	now, err := d.main(main, r.Base, leadMain{SHA: main, Here: true})
	if err != nil {
		return nil, err
	}
	if as := now.landedAs(r); as != "" {
		return nil, leadRefuse("R1", "the tree of "+r.Branch+" is on origin/main already, so there is nothing to restack", as+" on origin/main has the stamp's tree "+r.Object, LeadLandedVerb+" --release "+r.Branch+" --handoff-dir <dir>")
	}
	if version != "" && r.Version == "" {
		return nil, leadRefuse("R1", r.Branch+" has no version, and a restack stamps the same release again, so it takes no --version", "--version gives "+version, "leave --version out, or void it and stamp with --version")
	}
	if why, err := d.astray(r); err != nil {
		return nil, err
	} else if why != "" {
		return nil, leadRefuse("R1", why, "stamp "+r.Stamp, "put the worktree back")
	}
	win, err := d.window()
	if err != nil {
		return nil, err
	}
	held := win != nil && win.Stamp == r.Stamp
	f, err := d.readPlain(r.Dir + "/members")
	if err != nil {
		return nil, err
	}
	members := leadMemberNames(f)
	if len(members) == 0 {
		return nil, fmt.Errorf("%s does not name the members and the subject", r.Dir)
	}
	if f, err = d.readPlain(r.Dir + "/candidates"); err != nil {
		return nil, err
	}
	candidates := leadMemberNames(f)
	all, landed, err := d.landedMembers(r, main, members)
	if err != nil {
		return nil, err
	}
	if landed > 0 {
		subject, err := d.first(r.Dir + "/subject")
		if err != nil {
			return nil, err
		}
		detail, fix := leadWithoutLanded(r.Branch, r.Version, leadPlainSubject(subject, r.Version), main, all, candidates)
		return nil, leadRefuse("R1", "a member of "+r.Branch+" landed on its own (listed above), and a restack would keep it in the release's message", fmt.Sprintf("%d of %d member(s) on origin/main %s", landed, len(members), main),
			fix, detail...)
	}
	// The tree a move would give, made with no worktree touched. A conflict gives none.
	out := d.Main.git("merge-tree", "--write-tree", "--merge-base="+r.Base, main, r.Stamp)
	if out.Err != nil || out.Exit > 1 {
		return nil, fmt.Errorf("git merge-tree: %s", leadWhy(out))
	}
	if out.Exit == 1 || strings.TrimSuffix(string(out.Stdout), "\n") != r.Object {
		return d.stampAgain(r, members, candidates, branch, version, main, held)
	}
	// That tree was judged on the old base. A move keeps what main changed since only when the stamp holds each such
	// path as main has it; a merge by an attribute or a setting can give the stamp's tree and drop main's change.
	theirs, err := d.Main.raw(r.Base, main)
	if err != nil {
		return nil, err
	}
	ours, err := d.Main.raw(r.Base, r.Stamp)
	if err != nil {
		return nil, err
	}
	for p, c := range theirs {
		if ours[p].New != c.New {
			return d.stampAgain(r, members, candidates, branch, version, main, held)
		}
	}
	if version != "" {
		return nil, leadRefuse("R1", "the tree does not change on origin/main, so the stamp only moves, and a move cannot change the version", "the recorded version is "+r.Version+", --version gives "+version, "leave --version out")
	}
	return d.move(r, branch, main)
}

// landedMembers says of each member whether origin's main holds its own change already, and counts those. Such a member's
// change, put on main, leaves main's tree as it is, and put on the release's base it does not. The second question passes
// over a member that changes nothing, and one that takes back what another member changed. Two are not seen: a member that
// landed in a versioned release, which writes its ledger text anew, and one whose lines main changed again after it landed.
// The subjects are read only when a member landed.
func (d *leadDesk) landedMembers(r *leadRelease, main string, members []string) (all []leadStanding, landed int, err error) {
	if main == r.Base {
		return nil, 0, nil
	}
	trees, err := d.Main.lines("rev-parse", main+"^{tree}", r.Base+"^{tree}")
	if err != nil {
		return nil, 0, err
	}
	if len(trees) != 2 {
		return nil, 0, fmt.Errorf("git rev-parse in %s did not name the trees of %s and %s", d.Main.Dir, main, r.Base)
	}
	for _, sha := range members {
		ps, err := d.Main.parents(sha)
		if err != nil {
			return nil, 0, err
		}
		if len(ps) != 1 {
			return nil, 0, fmt.Errorf("member %s of %s does not have exactly one parent", sha, r.Branch)
		}
		m := leadStanding{SHA: sha, Parent: ps[0]}
		if m.Landed, err = d.addsNothing(sha, m.Parent, main, trees[0]); err != nil {
			return nil, 0, err
		}
		if m.Landed {
			before, err := d.addsNothing(sha, m.Parent, r.Base, trees[1])
			if err != nil {
				return nil, 0, err
			}
			m.Landed = !before
		}
		if m.Landed {
			landed++
		}
		all = append(all, m)
	}
	if landed == 0 {
		return all, 0, nil
	}
	for i := range all {
		if all[i].Subject, _, err = d.words(all[i].SHA); err != nil {
			return nil, 0, err
		}
	}
	return all, landed, nil
}

// leadNoAttributes is git's name of the empty tree, which holds no attributes file.
const leadNoAttributes = "4b825dc642cb6eb9a060e54bf8d69288fbee4904"

// addsNothing says whether a member's change, put on a commit, gives that commit's own tree. A conflict does not. The
// repository's merge settings and the attributes files of its work tree are kept out: a union merge can drop the
// member's change.
func (d *leadDesk) addsNothing(member, parent, onto, tree string) (bool, error) {
	out := d.Main.git("--attr-source="+leadNoAttributes, "-c", "merge.default=text", "-c", "merge.renames=true", "-c", "merge.directoryRenames=conflict", "-c", "merge.renameLimit=7000",
		"-c", "merge.renormalize=false", "merge-tree", "--write-tree", "--merge-base="+parent, onto, member)
	if out.Err != nil || out.Exit != 0 && out.Exit != 1 {
		return false, fmt.Errorf("git merge-tree of member %s: %s", leadShort(member), leadWhy(out))
	}
	return out.Exit == 0 && strings.TrimSuffix(string(out.Stdout), "\n") == tree, nil
}

// nameFree refuses a new name for a stamped release that another release holds.
func (d *leadDesk) nameFree(r *leadRelease, branch string) error {
	all, err := d.held()
	if err != nil {
		return err
	}
	own := "" // its own name is no other release's, but only as it is written
	if branch == r.Branch || d.Home+"/"+branch == r.Dir {
		own = r.Dir
	}
	if h, err := d.taken(all, branch, own); err != nil {
		return err
	} else if h != nil {
		return leadRefuse("S12", branch+" already holds a stamp", "stamp "+h.Stamp+" in "+d.Home+"/"+h.Name, "choose another name")
	}
	return nil
}

// move puts the stamp's commit on origin's main; its tree stays the same. All of it is under the lock, the rebase too: an
// opening, a void and another restack write there, so none of them meets the release between two stamps, and the old
// stamp is the right place to put the worktree back to.
func (d *leadDesk) move(r *leadRelease, branch, main string) (map[string]string, error) {
	old, stamp, holds := r.Stamp, "", false
	if err := d.underWindowLock(func() error {
		// Asked again: before the lock another step may have changed the release, or taken the new name, or somebody
		// edited a file of its worktree, which the way back would drop.
		if err := d.changed(r); err != nil {
			return err
		}
		if err := d.nameFree(r, branch); err != nil {
			return err
		}
		if why, err := d.offStamp(r); err != nil {
			return err
		} else if why != "" {
			return leadRefuse("R1", why, "stamp "+old, "put the worktree back")
		}
		var err error
		stamp, holds, err = d.moveLocked(r, branch, main)
		return err
	}); err != nil {
		return nil, err
	}
	if holds {
		d.note(branch + " holds the window now")
	}
	d.say("restacked: %s on origin/main %s, tree unchanged, branch %s (was %s on %s); push it with %s", stamp, main, branch, leadShort(old), r.Branch, LeadPushVerb+" --release "+branch)
	return map[string]string{"stamp": stamp, "moved": "yes"}, nil
}

// moveLocked does it and answers the new stamp, and whether the release holds the window.
func (d *leadDesk) moveLocked(r *leadRelease, branch, main string) (stamp string, holds bool, err error) {
	old := r.Stamp
	back := func(err error) error {
		if _, berr := r.Tree.want("reset", "-q", "--hard", old); berr != nil {
			return fmt.Errorf("%v; and %s cannot be put back at %s: %v", err, r.Tree.Dir, old, berr)
		}
		return err
	}
	out := r.Tree.git("-c", "rerere.enabled=false", "-c", "rebase.backend=merge", "rebase", "-q", "--no-update-refs", "--onto", main, r.Base)
	if out.Err != nil || out.Exit != 0 {
		r.Tree.git("rebase", "--abort")
		return "", false, back(leadRefuse("R1", "the stamp does not rebase onto origin/main", leadWhy(out), "run restack again; a repeat goes to the owner of this program"))
	}
	stamp, ok, err := r.Tree.commit("HEAD")
	if err != nil {
		return "", false, back(err)
	}
	if !ok {
		return "", false, back(fmt.Errorf("the moved commit cannot be read"))
	}
	object, err := r.Tree.line("rev-parse", "--verify", stamp+"^{tree}")
	if err != nil {
		return "", false, back(err)
	}
	ps, err := d.Main.parents(stamp)
	if err != nil {
		return "", false, back(err)
	}
	was, err := d.Main.want("log", "-1", "--no-color", "--format=%B", old)
	if err != nil {
		return "", false, back(err)
	}
	is, err := d.Main.want("log", "-1", "--no-color", "--format=%B", stamp)
	if err != nil {
		return "", false, back(err)
	}
	if object != r.Object || len(ps) != 1 || ps[0] != main || string(was) != string(is) {
		return "", false, back(leadRefuse("R1", "the moved commit is not the stamp on origin/main", "tree "+object+", parents "+strings.Join(ps, " "), "run restack again; a repeat goes to the owner of this program"))
	}
	if err := d.judgeClaim(r, "R1", main+".."+stamp, 0); err != nil {
		return "", false, back(err)
	}
	win, err := d.window()
	if err != nil {
		return "", false, back(err)
	}
	if err := d.remove(r.Dir, leadPushLog, leadPushRC, "accept-absent", "on"); err != nil {
		return "", false, back(err)
	}
	// The stamp is written last: until then the state names a stamp its worktree is not at, and every step
	// refuses it.
	for _, f := range []struct{ name, text string }{{"base", main}, {"branch", branch}, {leadStampFile, stamp}} {
		if err := d.write(r.Dir+"/"+f.name, f.text+"\n"); err != nil {
			return "", false, err
		}
	}
	if win == nil || win.Stamp != old {
		return stamp, false, nil
	}
	win.Branch, win.Stamp = branch, stamp
	return stamp, true, d.write(d.windowPath(), win.text())
}

// stampAgain stamps the members, as the release records them and its candidate lines, on origin's main, then makes the old
// stamp void. The old one stands until the new one is recorded.
func (d *leadDesk) stampAgain(r *leadRelease, members, candidates []string, branch, version, main string, held bool) (map[string]string, error) {
	if held {
		return nil, leadRefuse("R2", r.Branch+" holds the window and its tree changes on origin/main", "the main checkout stands at "+r.Stamp+"; origin/main "+main,
			LeadWindowCloseVerb+" --release "+r.Branch+", restack, then "+LeadWindowOpenVerb+" for "+branch)
	}
	if branch == r.Branch || d.Home+"/"+branch == r.Dir {
		return nil, leadRefuse("R1", "the tree changes on origin/main, so the members are stamped again, and that needs a name "+r.Branch+" does not hold", "origin/main "+main+", base "+r.Base, "restack --branch <a new name>")
	}
	ask := leadStampAsk{Version: version, Branch: branch, Again: r.Branch, Members: members, Candidates: candidates}
	if version == "" {
		ask.Version = r.Version
	}
	subject, err := d.first(r.Dir + "/subject")
	if err != nil {
		return nil, err
	}
	if subject == "" {
		return nil, fmt.Errorf("%s does not name the members and the subject", r.Dir)
	}
	ask.Subject = leadPlainSubject(subject, r.Version)
	d.note("the tree changes on origin/main " + main + ": the members are stamped again as " + branch + ", and " + r.Branch + " stands until that stamp is recorded")
	n, err := d.stamp(ask)
	if err != nil {
		return nil, err
	}
	if _, err := d.void(r, true); err != nil {
		// The new name holds its stamp now, so the same restack would be refused (S12).
		var no *leadRefusal
		if !errors.As(err, &no) {
			return nil, fmt.Errorf("%s is stamped, and %s could not be made void: %v; see %s, and when %s still stands, %s --release %s", branch, r.Branch, err, LeadStatusVerb, r.Branch, LeadVoidVerb, r.Branch)
		}
		if no.Row == "W1" {
			no.Fix = branch + " is stamped and " + r.Branch + " still stands: " + LeadVoidVerb + " --release " + r.Branch
		}
		return nil, err
	}
	d.say("restacked: %s is stamped again as %s; push it with %s", r.Branch, branch, LeadPushVerb+" --release "+branch)
	return map[string]string{"stamp": n.Stamp, "moved": "no"}, nil
}
