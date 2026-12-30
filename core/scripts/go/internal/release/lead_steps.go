package release

import (
	"fmt"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// The names of the steps from a stamp to its landing.
const (
	LeadPushVerb       = "release push"
	LeadVerifyPushVerb = "release verify-push"
	LeadMergeVerb      = "release merge"
	LeadLandedVerb     = "release landed"
	LeadVoidVerb       = "release void"
	LeadStatusVerb     = "release status"
)

func init() {
	const one = "[--release <branch>]"
	for _, v := range []base.Verb{
		{Name: LeadStampVerb, Usage: "[--version <v>] --branch <branch> [--subject-file <file>] [--consumer-candidate <id>]... [--not-discharged <id>]... <member sha>...", Run: LeadStamp},
		{Name: LeadPushVerb, Usage: one, Run: LeadPush},
		{Name: LeadVerifyPushVerb, Usage: one, Run: LeadVerifyPush},
		{Name: LeadMergeVerb, Usage: one, Run: LeadMerge},
		{Name: LeadLandedVerb, Usage: one + " [--no-detach] [--next-id BL-<n>] [--roster-file <file>] --handoff-dir <dir>", Run: LeadLanded},
		{Name: LeadWindowOpenVerb, Usage: one + " --confirmed <session>...", Run: LeadWindowOpen},
		{Name: LeadWindowCloseVerb, Usage: one + " [--abandon]", Run: LeadWindowClose},
		{Name: LeadWindowStatusVerb, Usage: "", Run: LeadWindowStatus},
		{Name: LeadRestackVerb, Usage: one + " --branch <new branch> [--version <v>]", Run: LeadRestack},
		{Name: LeadVoidVerb, Usage: one, Run: LeadVoid},
		{Name: LeadStatusVerb, Usage: one, Run: LeadStatus},
	} {
		base.Register(v)
	}
}

// leadHook is the hook of a push as a work tree carries it.
const leadHook = "." + "githooks/pre-push"

func (d *leadDesk) time() string { return d.W.Now().Format(leadTimeForm) }

func leadRestackFix(r *leadRelease) string {
	return LeadRestackVerb + " --release " + r.Branch + " --branch <new name>"
}

// LeadPush prints the one line that pushes the stamp, and runs nothing. The hook is compared with the stamp's here and
// once more by the line itself, directly before it pushes: the window can be closed between the two. What changes after the
// line's own look and before the hook has written its gate marker is not seen.
//
// Exit 0: Values "line". Exit 1, Values "outcome": U1 the worktree is not the stamp or is not clean; U2 the
// branch is on origin already; U3 origin's main is not the stamp's base; U4 the push would not run the
// stamp's own hook; W1 another step is at the window's record, as a restack that moves this stamp is. Exit 2: it
// could not run, or another step changed the release meanwhile.
func LeadPush(w base.World, args []string) base.Result {
	return leadChosen(w, LeadPushVerb, args, func(d *leadDesk, r *leadRelease) (map[string]string, error) {
		if why, err := d.astray(r); err != nil {
			return nil, err
		} else if why != "" {
			return nil, leadRefuse("U1", why, "stamp "+r.Stamp, "put the worktree back, or void and stamp again")
		}
		origin, err := d.remote(r.Branch)
		if err != nil {
			return nil, err
		}
		if origin.Branch != "" {
			return nil, leadRefuse("U2", "the branch "+r.Branch+" is on origin already", "it holds "+origin.Branch, "delete it there, or "+leadRestackFix(r))
		}
		if origin.Main != r.Base {
			return nil, leadRefuse("U3", "origin/main is not the stamp's base", "origin/main "+origin.Main+", base "+r.Base, leadRestackFix(r))
		}
		path, why, err := d.hookOf(r)
		if err != nil {
			return nil, err
		}
		if why != "" {
			return nil, leadRefuse("U4", "the hook this push would run is not the stamp's own", path+" "+why, LeadWindowOpenVerb+" --release "+r.Branch+" --confirmed <session>...")
		}
		own, err := d.Main.all(r.Stamp, leadHook) // held since hookOf read it, and there
		if err != nil {
			return nil, err
		}
		line := leadPushLine(r.Tree.Dir, r.Stamp, own[0].blob, r.Branch, r.Dir+"/"+leadPushLog, r.Dir+"/"+leadPushRC)
		d.say("run this line after the advisor call, as a script of its own (it ends its shell when the hook is not the stamp's):")
		fmt.Fprintln(d.W.Stdout, line)
		return map[string]string{"line": line}, nil
	})
}

// hookOf finds the hook a push from the release's worktree would run, and why it is not the stamp's own, ""
// when it is.
func (d *leadDesk) hookOf(r *leadRelease) (path, why string, err error) {
	if path, err = r.Tree.line("rev-parse", "--path-format=absolute", "--git-path", "hooks/pre-push"); err != nil {
		return "", "", err
	}
	own, has, err := d.Main.at(r.Stamp, leadHook)
	if err != nil {
		return path, "", err
	}
	f, err := d.read(path)
	if err != nil {
		return path, "", err
	}
	switch {
	case !has:
		return path, "is there or not, and the stamp carries no " + leadHook, nil
	case !f.Has:
		return path, "is not there", nil
	case string(f.Data) != string(own):
		return path, "does not hold the stamp's text", nil
	}
	st, err := d.W.FS.Stat(path)
	if err != nil {
		return path, "", fmt.Errorf("%s cannot be read: %v", path, err)
	}
	if st.Mode&0o111 == 0 {
		return path, "is not executable, so git would run no hook", nil
	}
	return path, "", nil
}

// leadPushed reads whether the push went out: the refusal, or nil.
func (d *leadDesk) pushed(r *leadRelease) (leadRemote, *leadRefusal, error) {
	f, err := d.readPlain(r.Dir + "/" + leadPushRC)
	if err != nil {
		return leadRemote{}, nil, err
	}
	switch exit := leadExit(f); exit {
	case "0":
	case leadPushHeld:
		win, err := d.window()
		if err != nil {
			return leadRemote{}, nil, err
		}
		first := LeadWindowOpenVerb + " --release " + r.Branch + " --confirmed <session>..."
		if win != nil && win.Stamp == r.Stamp { // the record says so; what the main checkout looks like it does not say
			first = "this release holds the window already: see what changed in the main checkout with git -C " + leadQuote(d.Main.Dir) + " status, put that right (keep what is somebody's work), then " +
				LeadWindowCloseVerb + " --release " + r.Branch + ", then " + first
		}
		return leadRemote{}, leadRefuse("V1", "the push did not start, for the hook it would have run was not the stamp's own", "exit "+exit+" in "+r.Dir+"/"+leadPushRC,
			first+", then "+LeadPushVerb+" --release "+r.Branch), nil
	default:
		return leadRemote{}, leadRefuse("V1", "the push's exit file is "+exit, "read from "+r.Dir+"/"+leadPushRC, "a red push: send each failing unit in "+leadPushLog+" to its owner"), nil
	}
	origin, err := d.remote(r.Branch)
	if err != nil {
		return origin, nil, err
	}
	if origin.Branch != r.Stamp {
		is := origin.Branch
		if is == "" {
			is = "nothing"
		}
		return origin, leadRefuse("V2", "origin holds "+is+" at "+r.Branch+", not the stamp "+r.Stamp, "origin answers for main: "+origin.Main, "the push did not go out; run it again"), nil
	}
	return origin, nil, nil
}

// LeadVerifyPush says whether the push went out: its exit file is 0 and origin holds the stamp.
//
// Exit 0: it did. Exit 1, Values "outcome": V1 the exit file is not 0, with words of its own when the push line did not
// start the push because its hook was not the stamp's; V2 origin does not hold the stamp. Exit 2: it could not run. A hook
// that was changed after the line's look and before its gate marker is not seen here either.
func LeadVerifyPush(w base.World, args []string) base.Result {
	return leadChosen(w, LeadVerifyPushVerb, args, func(d *leadDesk, r *leadRelease) (map[string]string, error) {
		_, bad, err := d.pushed(r)
		if err != nil {
			return nil, err
		}
		if bad != nil {
			return nil, bad
		}
		d.say("push verified: %s holds %s (tree %s)", r.Branch, r.Stamp, r.Object)
		return nil, nil
	})
}

// gh runs the GitHub client in the main checkout and takes only exit 0 for an answer.
func (d *leadDesk) gh(args ...string) (string, error) {
	out := d.W.Run(base.Cmd{Dir: d.Main.Dir, Argv: append([]string{"gh"}, args...), Unset: leadUnset})
	if out.Err != nil || out.Exit != 0 {
		return "", fmt.Errorf("gh %s %s: %s", args[0], args[1], leadWhy(out))
	}
	return string(out.Stdout), nil
}

func (d *leadDesk) pull(r *leadRelease) (leadPull, error) {
	out, err := d.gh("pr", "list", "--head", r.Branch, "--state", "all", "--json", "number,state,headRefOid", "--jq", `.[] | "\(.number) \(.state) \(.headRefOid)"`)
	if err != nil {
		return leadPull{}, err
	}
	p, others, err := leadPulls([]byte(out), r.Stamp)
	for _, o := range others {
		d.note("pull request " + o)
	}
	return p, err
}

// LeadMerge opens the stamp's pull request when it has none and squash-merges it. Run again after a stop at
// any point it goes on from there: a request that is open is used, and one that is merged is left.
//
// Exit 0: merged (Values "pull", "main"). Exit 1, Values "outcome" M1: the push is not verified, or origin's
// main moved. Exit 2: it could not run.
func LeadMerge(w base.World, args []string) base.Result {
	return leadChosen(w, LeadMergeVerb, args, func(d *leadDesk, r *leadRelease) (map[string]string, error) {
		p, err := d.pull(r)
		if err != nil {
			return nil, err
		}
		if p.Merged {
			d.note("pull request #" + p.Number + " is merged already")
		} else if p, err = d.squash(r, p); err != nil {
			return nil, err
		}
		origin, err := d.remote(r.Branch)
		if err != nil {
			return nil, err
		}
		if err := d.fetchMain(origin.Main); err != nil {
			return nil, err
		}
		d.say("merged #%s; origin/main is %s", p.Number, origin.Main)
		d.say("  next: %s --release %s --handoff-dir <dir>", LeadLandedVerb, r.Branch)
		return map[string]string{"pull": p.Number, "main": origin.Main}, nil
	})
}

// mayMerge refuses a merge of a push that is not verified, or onto a main that is not the stamp's base. also is the
// end of what it says.
func (d *leadDesk) mayMerge(r *leadRelease, also string) error {
	origin, bad, err := d.pushed(r)
	if err != nil {
		return err
	}
	if bad != nil {
		return leadRefuse("M1", "the push is not verified ("+bad.Row+"): "+bad.What+also, bad.Read, LeadVerifyPushVerb+" --release "+r.Branch)
	}
	if origin.Main != r.Base {
		return leadRefuse("M1", "origin/main is not the stamp's base"+also, "origin/main "+origin.Main+", base "+r.Base, leadRestackFix(r))
	}
	return nil
}

func (d *leadDesk) squash(r *leadRelease, p leadPull) (leadPull, error) {
	if err := d.mayMerge(r, ""); err != nil {
		return p, err
	}
	subject, err := d.first(r.Dir + "/subject")
	if err != nil {
		return p, err
	}
	body := r.Dir + "/body"
	if f, err := d.readPlain(body); err != nil {
		return p, err
	} else if subject == "" || !f.Has {
		return p, fmt.Errorf("%s does not hold the release's subject and body", r.Dir)
	}
	if p.Number == "" {
		if _, err := d.gh("pr", "create", "--base", "main", "--head", r.Branch, "--title", backlogFirst(subject, 250), "--body-file", body); err != nil {
			return p, fmt.Errorf("the pull request cannot be opened, run merge again: %v", err)
		}
		if p, err = d.pull(r); err != nil {
			return p, err
		}
		if p.Number == "" {
			return p, fmt.Errorf("gh lists no pull request of %s after opening one; run merge again", r.Branch)
		}
		if p.Merged {
			d.note("pull request #" + p.Number + " is merged already")
			return p, nil
		}
		// Asked again: origin may have moved while the request was opened. What moves after this look is not seen here;
		// the landing judges the tree that came of it.
		if err := d.mayMerge(r, "; pull request #"+p.Number+" was opened and is not merged"); err != nil {
			return p, err
		}
	}
	if _, err := d.gh("pr", "merge", p.Number, "--squash", "--subject", subject+" (#"+p.Number+")", "--body-file", body); err != nil {
		now, perr := d.pull(r)
		if perr != nil {
			return p, perr
		}
		if !now.Merged {
			return p, fmt.Errorf("#%s cannot be merged, run merge again: %v", p.Number, err)
		}
		d.note("gh failed, and pull request #" + now.Number + " is merged")
		p = now
	}
	return p, nil
}

// LeadLanded judges that what is on origin's main is the tree that was pushed, moves the main checkout to
// it, and writes the landing's record, its list of moved files and its LANDED line into the handoff
// directory. Every value comes from git and is found not empty before anything moves; the two files and the
// line are read back.
//
// Exit 0: Values "commit", "pull", "record", "moved". Exit 1, Values "outcome": D1 no merged pull request
// holds the stamp, or what landed is not the pushed tree; D2 the main checkout may not move; D3 a written
// file does not hold the values; W1 another step is at the window's record. Exit 2: it could not run.
func LeadLanded(w base.World, args []string) base.Result {
	return leadStep(w, LeadLandedVerb, func(d *leadDesk) (map[string]string, error) {
		want, rest, err := leadWords(args)
		if err != nil {
			return nil, err
		}
		ask, err := leadLandedWords(rest)
		if err != nil {
			return nil, err
		}
		if st, err := d.W.FS.Stat(ask.Dir); err != nil || !st.IsDir {
			return nil, fmt.Errorf("the handoff directory %s is not a directory that can be read", ask.Dir)
		}
		roster := ""
		if ask.Roster != "" {
			f, err := d.read(ask.Roster)
			if err != nil {
				return nil, err
			}
			roster = strings.TrimSuffix(string(f.Data), "\n")
			if roster == "" || strings.Contains(roster, "\n") {
				return nil, fmt.Errorf("the roster file %s must hold one line", ask.Roster)
			}
		}
		r, err := d.choose(want)
		if err != nil {
			return nil, err
		}
		p, err := d.pull(r)
		if err != nil {
			return nil, err
		}
		if !p.Merged {
			is := "none"
			if p.Number != "" {
				is = "#" + p.Number + ", open"
			}
			return nil, leadRefuse("D1", "no merged pull request holds the stamp", "gh answers: "+is, LeadMergeVerb+" --release "+r.Branch)
		}
		land, main, err := d.landing(r, p, ask.NextID)
		if err != nil {
			return nil, err
		}
		told, err := leadRecordOf(land)
		if err != nil {
			return nil, err
		}
		d.say("landed: %s (PR #%s), tree %s equals the pushed tree; its parent's differs", land.Commit, p.Number, land.Tree)
		if main != land.Commit {
			d.note("origin/main " + main + " is newer than this landing")
		}
		detached, err := d.settle(r, main, ask.Detach)
		if err != nil {
			return nil, err
		}
		return d.tell(r, p, ask, land, told, detached, roster)
	})
}

type leadLandedAsk struct {
	Detach      bool
	NextID      int
	Roster, Dir string
}

func leadLandedWords(args []string) (leadLandedAsk, error) {
	a := leadLandedAsk{Detach: true}
	given := map[string]bool{}
	for i := 0; i < len(args); i++ {
		o := args[i]
		switch o {
		case "--no-detach":
			a.Detach = false
			continue
		case "--next-id", "--roster-file", "--handoff-dir":
		default:
			return a, fmt.Errorf("unknown argument %s", o)
		}
		if i++; i >= len(args) || args[i] == "" || args[i][0] == '-' {
			return a, fmt.Errorf("%s needs a value", o)
		}
		if given[o] {
			return a, fmt.Errorf("%s is given twice", o)
		}
		given[o] = true
		switch o {
		case "--next-id":
			n := strings.TrimPrefix(args[i], "BL-")
			id, err := strconv.Atoi(n)
			if err != nil || !leadDigitsRe.MatchString(n) {
				return a, fmt.Errorf("--next-id takes BL-<n>, not %s", args[i])
			}
			a.NextID = id
		case "--roster-file":
			a.Roster = args[i]
		default:
			a.Dir = args[i]
		}
	}
	if a.Dir == "" {
		return a, fmt.Errorf("--handoff-dir <dir> is needed")
	}
	return a, nil
}

// landing reads the merge commit and refuses one that is not on origin's main, or whose tree is not the
// pushed one. main is origin's main as it is now.
func (d *leadDesk) landing(r *leadRelease, p leadPull, next int) (l leadLanding, main string, err error) {
	out, err := d.gh("pr", "view", p.Number, "--json", "mergeCommit", "--jq", ".mergeCommit.oid")
	if err != nil {
		return l, "", err
	}
	l = leadLanding{Commit: strings.TrimSuffix(out, "\n"), Stamp: r.Stamp, Pull: p.Number, Version: r.Version, NextID: next}
	if !claimObjectNameRe.MatchString(l.Commit) {
		return l, "", fmt.Errorf("gh names no merge commit of #%s: %q", p.Number, backlogFirst(l.Commit, 80))
	}
	origin, err := d.remote(r.Branch)
	if err != nil {
		return l, "", err
	}
	main = origin.Main
	if err := d.fetchMain(main); err != nil {
		return l, main, err
	}
	_, ok, err := d.Main.commit(l.Commit)
	if err != nil {
		return l, main, err
	}
	on := ""
	if ok {
		if on, err = d.Main.mergeBase(l.Commit, main); err != nil {
			return l, main, err
		}
	}
	if on != l.Commit {
		return l, main, leadRefuse("D1", "the merge commit of #"+p.Number+" ("+l.Commit+") is not on origin/main", "origin/main is "+main, "read the pull request")
	}
	ps, err := d.Main.parents(l.Commit)
	if err != nil {
		return l, main, err
	}
	if len(ps) != 1 {
		return l, main, leadRefuse("D1", "the merge commit of #"+p.Number+" is not a squash: it has "+strconv.Itoa(len(ps))+" parents", "it is "+l.Commit, "read the pull request")
	}
	l.Parent = ps[0]
	if l.Tree, err = d.Main.line("rev-parse", "--verify", l.Commit+"^{tree}"); err != nil {
		return l, main, err
	}
	before, err := d.Main.line("rev-parse", "--verify", l.Parent+"^{tree}")
	if err != nil {
		return l, main, err
	}
	if l.Tree != r.Object {
		return l, main, leadRefuse("D1", "what landed is not the tree that was pushed", "landed "+l.Tree+", pushed "+r.Object+", its parent "+before, "main moved before the merge: the landed tree was never judged")
	}
	if before == l.Tree {
		return l, main, leadRefuse("D1", "the landed tree is also its parent's, so the comparison shows nothing", "landed "+l.Tree+", parent "+before, "")
	}
	if l.Subject, _, err = d.words(l.Commit); err != nil {
		return l, main, err
	}
	v, _, err := d.Main.at(l.Commit, leadVersionPath)
	if err != nil {
		return l, main, err
	}
	l.File = strings.TrimSuffix(string(v), "\n")
	if l.Ledgers, err = d.ledgers(l.Commit); err != nil {
		return l, main, err
	}
	l.Moved, err = d.Main.lines("-c", "core.quotePath=false", "diff", "--name-only", "--no-renames", "--no-ext-diff", l.Parent, l.Commit)
	return l, main, err
}

// settle moves the main checkout to origin's main, lets go of the window when this release holds it, and
// removes the release's worktree. It answers where the main checkout stands, "" when it was not moved.
func (d *leadDesk) settle(r *leadRelease, main string, detach bool) (string, error) {
	at := ""
	if detach {
		// Under the lock, so that no window opens between the look at its record and the move.
		if err := d.underWindowLock(func() error {
			win, err := d.window()
			if err != nil {
				return err
			}
			if win != nil && win.Stamp != r.Stamp {
				return leadRefuse("D2", win.Branch+" holds the window, so the main checkout stays where it is", d.windowPath(), "close that window, or give --no-detach")
			}
			if why, err := d.Main.unclean(); err != nil {
				return err
			} else if why != "" {
				return leadRefuse("D2", "the main checkout is not clean", why, "clean it, or give --no-detach")
			}
			if _, err := d.Main.want("checkout", "-q", "--detach", main); err != nil {
				return fmt.Errorf("the main checkout cannot be detached at %s: %v", main, err)
			}
			d.say("main checkout detached at %s", main)
			if win == nil {
				return nil
			}
			if err := d.remove(d.Home, leadWindowFile); err != nil {
				return err
			}
			d.say("window closed")
			return nil
		}); err != nil {
			return "", err
		}
		at = main
	} else {
		win, err := d.window()
		if err != nil {
			return "", err
		}
		d.note("the main checkout was not moved")
		if win != nil && win.Stamp == r.Stamp {
			d.note("the window is still held by this release")
		}
	}
	if there, err := d.there(r.Tree.Dir); err != nil {
		return "", err
	} else if there {
		if _, err := d.Main.want("worktree", "remove", r.Tree.Dir); err != nil {
			d.note(r.Tree.Dir + " was not removed: " + err.Error())
		} else {
			d.say("worktree removed")
		}
	}
	return at, nil
}

// tell writes the landing's files and reads them back.
func (d *leadDesk) tell(r *leadRelease, p leadPull, ask leadLandedAsk, land leadLanding, told leadRecord, detached, roster string) (map[string]string, error) {
	recordFile, movedFile := ask.Dir+"/landed-"+told.Name+".txt", ask.Dir+"/moved-by-"+told.Name+".txt"
	text, moved := told.Values, strings.Join(land.Moved, "\n")+"\n"
	if roster != "" {
		text += roster + "\n"
	}
	if err := d.write(recordFile, text); err != nil {
		return nil, err
	}
	if err := d.write(movedFile, moved); err != nil {
		return nil, err
	}
	again, _, err := d.landing(r, p, ask.NextID)
	if err != nil {
		return nil, err
	}
	retold, err := leadRecordOf(again)
	if err != nil {
		return nil, err
	}
	for _, f := range []struct{ path, want string }{{recordFile, retold.Values}, {movedFile, strings.Join(again.Moved, "\n") + "\n"}} {
		is, err := d.read(f.path)
		if err != nil {
			return nil, err
		}
		if !strings.HasPrefix(string(is.Data), f.want) {
			return nil, leadRefuse("D3", f.path+" does not hold the values git gives", "", "run landed again")
		}
	}
	updates := ask.Dir + "/" + leadUpdatesFile + backlogMD
	f, err := d.read(updates)
	if err != nil {
		return nil, err
	}
	if leadLandedLineIn(f.Data, land.Commit) != "" {
		d.note(leadUpdatesFile + backlogMD + " has the LANDED line already")
	} else {
		line := leadLandedLine(told, land, d.W.Now().Format("15:04 MST Jan 02"), detached, roster)
		add := line + "\n"
		if n := len(f.Data); n > 0 && f.Data[n-1] != '\n' {
			add = "\n" + add
		}
		if err := d.W.FS.Append(updates, []byte(add), 0o644); err != nil {
			return nil, fmt.Errorf("the LANDED line cannot be added to %s: %v", updates, err)
		}
		d.say("%s", line)
	}
	if f, err = d.read(updates); err != nil {
		return nil, err
	}
	if lacks := leadLineLacks(leadLandedLineIn(f.Data, land.Commit), retold); len(lacks) > 0 {
		return nil, leadRefuse("D3", "the LANDED line of "+updates+" does not hold the values git gives (listed above)", "", "correct or delete that line, then run landed again", lacks...)
	}
	d.say("written: %s, %s", recordFile, movedFile)
	return map[string]string{"commit": land.Commit, "pull": p.Number, "record": recordFile, "moved": movedFile}, nil
}

// LeadVoid puts a stamp out of use: its worktree is removed and its directory keeps its files under a name
// no step picks.
//
// Exit 0: Values "kept". Exit 1, Values "outcome": X1 the worktree is not clean; W1 another step is at the
// window's record. Nothing is removed then. Exit 2: it could not run, or another step changed the release meanwhile.
func LeadVoid(w base.World, args []string) base.Result {
	return leadChosen(w, LeadVoidVerb, args, func(d *leadDesk, r *leadRelease) (map[string]string, error) {
		kept, err := d.void(r, false)
		if err != nil {
			return nil, err
		}
		return map[string]string{"kept": kept}, nil
	})
}

// void does it. again says that a restack asks, which has stamped the release under another name: it does not make a
// release void that holds the window.
func (d *leadDesk) void(r *leadRelease, again bool) (string, error) {
	kept := r.Dir + leadVoidMark + leadShort(r.Stamp)
	origin, err := d.remote(r.Branch)
	if err != nil {
		return "", err
	}
	// Under the lock, so that no window opens for the release between the look at the record and the new name of its
	// directory. The looks come before the first removal.
	if err := d.underWindowLock(func() error {
		if err := d.changed(r); err != nil {
			return err
		}
		win, err := d.window()
		if err != nil {
			return err
		}
		holds := win != nil && win.Stamp == r.Stamp
		if holds && again {
			return leadRefuse("R2", "a window was opened for "+r.Branch+" while its members were stamped again, so both stamps stand", "the main checkout stands at "+r.Stamp,
				LeadWindowCloseVerb+" --release "+r.Branch+", then "+LeadVoidVerb+" --release "+r.Branch)
		}
		if ok, err := d.there(kept); err != nil {
			return err
		} else if ok {
			return fmt.Errorf("%s is there already", kept)
		}
		there, err := d.there(r.Tree.Dir)
		if err != nil {
			return err
		}
		if there {
			if ok, err := d.isWorktree(r.Tree.Dir); err != nil {
				return err
			} else if !ok {
				return fmt.Errorf("%s is not a worktree of this repository; it is left as it is", r.Tree.Dir)
			}
			paths, err := r.Tree.changes()
			if err != nil {
				return err
			}
			if len(paths) > 0 {
				return leadRefuse("X1", "the worktree of "+r.Branch+" is not clean (its paths are listed above); nothing is removed", fmt.Sprintf("%d path(s) in %s", len(paths), r.Tree.Dir),
					"keep or remove them, then "+LeadVoidVerb+" --release "+r.Branch, paths...)
			}
			if _, err := d.Main.want("worktree", "remove", r.Tree.Dir); err != nil {
				return fmt.Errorf("%s cannot be removed: %v", r.Tree.Dir, err)
			}
		}
		if origin.Branch != "" {
			d.note(r.Branch + " is on origin at " + origin.Branch + "; a new push needs another name or that branch deleted")
		}
		if holds {
			d.note("this release holds the window: " + LeadWindowCloseVerb + " --abandon")
		}
		if err := d.W.FS.Rename(r.Dir, kept); err != nil {
			return fmt.Errorf("%s cannot be marked void: %v", r.Dir, err)
		}
		return nil
	}); err != nil {
		return "", err
	}
	d.say("void: %s %s; kept in %s", r.Branch, r.Stamp, kept)
	return kept, nil
}

// leadMain is what this repository holds of a commit origin answered with as its main.
type leadMain struct {
	SHA  string
	Here bool
	Top  []string // "<tree> <commit>" of the commit itself
	From string   // the base the commits of Log are counted from
	Log  []string // the same line of each commit of main since From
}

// main reads it for a release's base. was is what is known already: what this answered for the release before, while
// origin's main is the same commit. That a commit is not here is asked again.
func (d *leadDesk) main(sha, from string, was leadMain) (m leadMain, err error) {
	read := func(args ...string) ([]string, error) {
		return d.Main.lines(append([]string{"-c", "log.showSignature=false", "log", "--no-color", "--format=%T %H"}, args...)...)
	}
	if m = was; !was.Here || was.SHA != sha {
		m = leadMain{SHA: sha}
		if _, m.Here, err = d.Main.commit(sha); err != nil || !m.Here {
			return m, err
		}
	}
	if m.From != from {
		if m.Log, err = read("--first-parent", from+".."+sha); err != nil {
			return m, err
		}
		m.From = from
	}
	if m.Top == nil {
		m.Top, err = read("-1", sha)
	}
	return m, err
}

// landedAs is the commit of main that holds the stamp's tree, "" when none does.
func (m leadMain) landedAs(r *leadRelease) string {
	for _, lines := range [][]string{m.Top, m.Log} {
		for _, l := range lines {
			if tree, sha, ok := strings.Cut(l, " "); ok && tree == r.Object {
				return sha
			}
		}
	}
	return ""
}

// LeadStatus says where each release stands. It changes nothing.
func LeadStatus(w base.World, args []string) base.Result {
	return leadStep(w, LeadStatusVerb, func(d *leadDesk) (map[string]string, error) {
		want, rest, err := leadWords(args)
		if err != nil {
			return nil, err
		}
		if len(rest) > 0 {
			return nil, fmt.Errorf("unknown argument %s", rest[0])
		}
		all, err := d.held()
		if err != nil {
			return nil, err
		}
		n := 0
		var main leadMain
		for _, h := range all {
			if want != "" && h.Branch != want && h.Name != want {
				continue
			}
			n++
			switch {
			case h.Void:
				d.say("%s: void", h.Name)
			case !h.Object:
				d.say("%s: its stamp's commit is not here", h.Branch)
			default:
				r, err := d.release(h)
				if err != nil {
					return nil, err
				}
				if main, err = d.stands(r, main); err != nil {
					return nil, err
				}
			}
		}
		if n == 0 {
			d.say("no release is stamped in %s", d.Home)
		}
		win, err := d.window()
		if err != nil {
			return nil, err
		}
		if win == nil {
			d.say("no window is held")
		} else {
			d.say("window held by %s", win.Branch)
		}
		return map[string]string{"releases": strconv.Itoa(n)}, nil
	})
}

// stands says where one release stands. was and main are what main answered for the release before and for this one.
func (d *leadDesk) stands(r *leadRelease, was leadMain) (main leadMain, err error) {
	version := r.Version
	if version == "" {
		version = "none"
	}
	d.say("%s: stamp %s, tree %s, version %s", r.Branch, r.Stamp, r.Object, version)
	origin, err := d.remote(r.Branch)
	if err != nil {
		return main, err
	}
	if main, err = d.main(origin.Main, r.Base, was); err != nil {
		return main, err
	}
	if main.Here {
		if as := main.landedAs(r); as != "" {
			d.say("  landed: %s holds the stamp's tree on origin/main", as)
			return main, nil
		}
	} else {
		d.note("origin/main " + origin.Main + " is not fetched here, so a landing cannot be read")
	}
	if origin.Main == r.Base {
		d.say("  base: origin/main")
	} else {
		d.say("  base: %s, origin/main is %s", r.Base, origin.Main)
	}
	why, err := d.offStamp(r) // with no lock: this step changes nothing, and is never refused beside another
	if err != nil {
		return main, err
	}
	if why == "" {
		why = "clean at the stamp"
	}
	d.say("  worktree: %s", why)
	running := func(log, rc, none string) (string, bool, error) {
		l, err := d.readPlain(r.Dir + "/" + log)
		if err != nil {
			return "", false, err
		}
		f, err := d.readPlain(r.Dir + "/" + rc)
		if err != nil {
			return "", false, err
		}
		switch exit := leadExit(f); {
		case exit != "absent":
			return "exit " + exit, exit == "0", nil
		case l.Has:
			return "running or stopped, no exit file", false, nil
		}
		return none, false, nil
	}
	is, ok, err := running(leadPushLog, leadPushRC, "not made")
	if err != nil {
		return main, err
	}
	switch {
	case ok && origin.Branch == r.Stamp:
		is = "verified, ready to merge"
	case origin.Branch != "":
		is += ", the branch on origin holds " + origin.Branch
	case ok:
		is += ", and the branch is not on origin"
	}
	d.say("  push: %s", is)
	return main, nil
}

// leadMemberNames reads a file of a stamp that holds one name a line.
func leadMemberNames(f leadFile) []string { return record.LedgerSplit(f.Data) }
