package update

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"

	"ai-dlc/internal/base"
)

const (
	selfupBranchHead = "ai-dlc-update/self-update-"
	selfupLockName   = "self-update.go.lock"
	selfupNoteName   = "self-update.go.note"
	selfupIndexName  = "self-update.go.index"
	selfupLineName   = "self-update.go.line"
)

// selfupPush is one push at work.
type selfupPush struct {
	*selfupDesk
	gitDir, dir string // the project's own git directory, and the pull's directory in it
	from        selfupStand
	again       string // this very call
	remote, url string // url "" for a project with no remote at all
	note        selfupNote
	record      []byte // the gate record's bytes
	made        bool   // the self-update's commit exists
	here        bool   // its branch exists
	left        string // the branch of a stopped push that recover took back and did not drop, because it has moved
	pushRecord  string
	remade      bool                 // mend put back a file this very program is built from
	texts       map[string][2]string // taughtMade's answer for a commit gone on with
}

func selfupPushRun(w base.World, args []string) base.Result {
	return selfupPushWith(w, selfupReal, args)
}

func selfupPushWith(w base.World, ask selfupAsk, args []string) base.Result {
	dist, rest, ok := selfupArgs(args, 4)
	if !ok {
		return base.Usage(w, SelfupPushVerb)
	}
	p := &selfupPush{remote: rest[3]}
	unlock, locked, resumed := func() {}, error(nil), false
	defer func() { unlock() }()
	d, stopped := selfupOpen(w, ask, SelfupRange{Dist: dist, Base: rest[0], Theirs: rest[1], Consumer: rest[2]}, func(d *selfupDesk) []SelfupRow {
		p.selfupDesk = d
		err := p.placed()
		if err == nil {
			err = w.FS.Mkdir(p.dir, 0o755)
		}
		if err == nil {
			var release func()
			if release, locked = w.Lock(base.LockSpec{Dir: p.dir + "/" + selfupLockName}); locked != nil {
				err = locked
			} else {
				unlock = release
				again := ""
				resumed, again, err = p.recover()
				if err == nil && p.remade {
					// This program was built from a mix of two releases, so it decides nothing.
					err = fmt.Errorf("an earlier push left the source of ai-dlc-update half written; it is whole again. Run `%s` once more: the program is then built from it", again)
				}
			}
		}
		if err != nil {
			return []SelfupRow{{selfupRowUndecided, "-", err.Error()}}
		}
		return nil
	})
	p.selfupDesk = d
	if locked != nil {
		return base.Refuse(w, "%s: another self-update of this project is running, or its lock cannot be taken: %v", SelfupPushVerb, locked)
	}
	if stopped != nil {
		return p.rows(stopped)
	}
	if err := p.remotes(); err != nil {
		// No answer is printed here, and the note of the push that was taken back is gone: the branch it left is named now or never.
		kept := ""
		if p.left != "" {
			kept = fmt.Sprintf(". The branch %s, which an earlier push left and which has moved since, was kept", base.ShownName(p.left))
		}
		return base.Refuse(w, "%s: %v%s", SelfupPushVerb, err, kept)
	}
	p.again = NextStep(SelfupPushVerb, "--dist", d.refs.Dist.Dir(), d.refs.Base, d.refs.Theirs, d.refs.Proj.Root(), p.remote)
	return p.whole(resumed)
}

// placed finds the project's own git directory, and the pull's directory in it.
func (p *selfupPush) placed() error {
	gitDir, err := p.refs.Proj.GitDir()
	p.gitDir, p.dir = gitDir, selfupArtifactsDir(gitDir)
	return err
}

// remotes finds the one url a push goes to. git runs the pre-push file once for each url of a remote, and one
// pinned push cannot stand for that, so a remote with more than one is refused.
func (p *selfupPush) remotes() error {
	run := p.refs.Proj.Run
	all, err := selfupGit(run, base.Cmd{}, "remote")
	if err != nil || all == "" {
		return err
	}
	got, err := selfupGit(run, base.Cmd{}, "remote", "get-url", "--push", "--all", p.remote)
	if err != nil {
		return err
	}
	urls := strings.Split(strings.TrimSuffix(got, "\n"), "\n")
	if len(urls) != 1 || urls[0] == "" {
		return fmt.Errorf("the remote %s has %d push urls, and this pushes to exactly one: give it a single push url", base.ShownName(p.remote), len(urls))
	}
	p.url = urls[0]
	return nil
}

func (p *selfupPush) whole(resumed bool) base.Result {
	var err error
	// Read before anything is judged: the commit is made over the project's commit that was judged.
	if p.from, err = p.stand(); err != nil {
		return p.undecided("-", err)
	}
	j := selfupJudged{}
	if err := p.planned(&j); err != nil {
		return p.undecided("machinery", err)
	}
	if !resumed {
		if r := p.fresh(j.plan, p.from.branch); r != nil {
			return *r
		}
	}
	var touched []string
	if resumed {
		if touched, err = p.ours(); err != nil {
			return p.rows([]SelfupRow{{selfupRowDefer, p.note.Branch, fmt.Sprintf("this branch is not one the self-update can go on with: %v. Nothing was pushed and nothing deleted. Go on with it by `%s`; or, if it is not wanted, go back to %s, drop this branch, then remove %s.", err, p.note.Again, base.ShownName(p.note.Old), base.ShownName(p.notePath()))}})
		}
	}
	if len(touched) > 0 {
		dirty, err := p.uncommitted(touched)
		if err != nil {
			return p.undecided("-", err)
		}
		if len(dirty) > 0 {
			return p.dirty(dirty)
		}
	}
	refusal, err := p.approved(j.plan, touched)
	if err != nil {
		return p.undecided("gate record", err)
	}
	if refusal != "" {
		if resumed {
			if err := p.back(); err != nil {
				fmt.Fprintf(p.w.Stderr, "%s: %v\n", SelfupPushVerb, err)
			}
		}
		return p.refused(refusal)
	}
	if !resumed {
		p.note.Old = p.from.branch
		if r := p.write(j.plan); r != nil {
			return *r
		}
	}
	if p.url == "" {
		return p.finish("NO-REMOTE", "no-remote", 0)
	}
	return p.send()
}

// write makes the commit and moves the project onto it. A nil answer: it did.
func (p *selfupPush) write(plan selfupPlan) *base.Result {
	stop := func(r base.Result) *base.Result { return &r }
	if err := p.still(); err != nil {
		return stop(p.undecided("-", err))
	}
	entries, blobs, paths, err := p.slice(plan)
	if err != nil {
		return stop(p.undecided("-", err))
	}
	texts, err := p.taughtEntries(plan.Texts)
	if err != nil {
		return stop(p.undecided("-", err))
	}
	for _, t := range texts {
		entries, paths = append(entries, t), append(paths, t.Path)
	}
	var j selfupJudged
	if err := p.goTree(&j); err != nil {
		return stop(p.undecided(incomingGo, err))
	}
	if j.rows != nil {
		return stop(p.rows(j.rows))
	}
	run := p.refs.Proj.Run
	if _, tracked, err := p.refs.Proj.Head(p.note.Record); err != nil {
		return stop(p.undecided("-", err))
	} else if tracked {
		paths = append(paths, p.note.Record)
	}
	dirty, err := p.uncommitted(paths)
	if err != nil {
		return stop(p.undecided("-", err))
	}
	if len(dirty) > 0 {
		return stop(p.dirty(dirty))
	}
	version, stampID, err := p.stamped()
	if err != nil {
		return stop(p.undecided(StampRel, err))
	}
	recordID, err := p.keep(p.record)
	if err != nil {
		return stop(p.undecided("-", err))
	}
	entries = append(entries, selfupEntry{StampRel, "100644", stampID}, selfupEntry{p.note.Record, "100644", recordID})
	if err := p.carry(blobs); err != nil {
		return stop(p.undecided("-", err))
	}
	from := p.stamp.SkillVersion.Value
	if from == "" {
		from = p.stamp.Version.Value
	}
	commit, err := selfupCommitMake(run, p.w.FS, selfupCommit{
		Parent: p.from.commit, Entries: entries, Index: p.dir + "/" + selfupIndexName,
		Message: "chore(ai-dlc-update): self-update " + from + " → " + version + "\n",
	})
	if err != nil {
		return stop(p.undecided("-", err))
	}
	// Read before the last look at the project, so that an apply that begins in between is seen by one of the two.
	if p.note.Marker, err = p.marker(); err != nil {
		return stop(p.undecided(KeyApplyingRel, err))
	}
	// The release's programs were built meanwhile, which can take minutes.
	if err := p.still(); err != nil {
		return stop(p.undecided("-", err))
	}
	p.note.Commit, p.note.Again = commit, p.again
	p.note.Branch = selfupBranchHead + version + "-" + p.w.Now().UTC().Format(selfupStamp)
	if err := p.move(); err != nil {
		if back := p.back(); back != nil {
			err = errors.Join(err, back)
		}
		return stop(p.undecided("-", err))
	}
	return nil
}

// slice is the commit's files but the stamp and the gate record, their contents' ids, and every path of the
// project that must hold no uncommitted work. The Go tree is in it whole, or not at all when it is theirs already.
func (p *selfupPush) slice(plan selfupPlan) (entries []selfupEntry, blobs, paths []string, err error) {
	files, err := p.refs.Dist.Files(p.refs.Theirs)
	if err != nil {
		return nil, nil, nil, err
	}
	at := map[string]DistFile{}
	for _, f := range files {
		at[f.Path] = f
	}
	put := func(core string) error {
		f, ok := at[core]
		if !ok {
			return fmt.Errorf("%s is not in the incoming release", base.ShownName(core))
		}
		place, err := selfupPlace(core)
		if err != nil {
			return err
		}
		entries, blobs = append(entries, selfupEntry{place, f.Mode, f.Blob}), append(blobs, f.Blob)
		return nil
	}
	for _, f := range plan.Write {
		if err := put(f.Core); err != nil {
			return nil, nil, nil, err
		}
		paths = append(paths, entries[len(entries)-1].Path)
	}
	place, err := selfupPlace(incomingGo)
	if err != nil {
		return nil, nil, nil, err
	}
	have, err := incomingHave(p.refs.Proj, place)
	if err != nil {
		return nil, nil, nil, err
	}
	if differ, _ := incomingDiff(have, incomingWant(files)); len(differ) > 0 {
		paths = append(paths, place)
		in := map[string]bool{}
		for _, f := range files {
			if strings.HasPrefix(f.Path, selfupGoDir) {
				if err := put(f.Path); err != nil {
					return nil, nil, nil, err
				}
				in[entries[len(entries)-1].Path] = true
			}
		}
		old, err := selfupGit(p.refs.Proj.Run, base.Cmd{}, "ls-tree", "-r", "-z", "--name-only", "--full-tree", p.from.commit, place+"/")
		if err != nil {
			return nil, nil, nil, err
		}
		for _, o := range strings.Split(old, "\x00") {
			if o != "" && !in[o] {
				entries = append(entries, selfupEntry{Path: o})
			}
		}
	}
	return entries, blobs, append(paths, StampRel), nil
}

// stamped is the incoming version, and the id of the stamp with its tool pair moved to it.
func (p *selfupPush) stamped() (version, id string, err error) {
	text, present, err := p.refs.Dist.Show(p.refs.Theirs, "VERSION")
	if err != nil {
		return "", "", err
	}
	if version = base.TrimSpaceC(string(text)); !present || !stampVersion(version) {
		return "", "", errors.New("the incoming release does not say which version it is")
	}
	old, present, err := p.refs.Proj.Read(StampRel)
	if err != nil || !present {
		return "", "", errors.Join(err, errors.New("the stamp could not be read again"))
	}
	next, err := stampRewrite(old, nil, &StampPair{version, p.refs.Theirs})
	if err != nil {
		return "", "", err
	}
	id, err = p.keep(next)
	return version, id, err
}

// keep puts bytes into the project's object store, as they are.
func (p *selfupPush) keep(b []byte) (id string, err error) {
	got, err := selfupGit(p.refs.Proj.Run, base.Cmd{Stdin: b}, "hash-object", "-w", "--stdin")
	return strings.TrimSuffix(got, "\n"), err
}

// carry copies the release's contents into the project's object store.
func (p *selfupPush) carry(blobs []string) error {
	pack := p.refs.Dist.Git([]byte(strings.Join(blobs, "\n")+"\n"), "pack-objects", "--stdout", "-q")
	if pack.Err != nil || pack.Exit != 0 {
		return fmt.Errorf("the release's files could not be read%s", distSaid(pack))
	}
	_, err := selfupGit(p.refs.Proj.Run, base.Cmd{Stdin: pack.Stdout}, "unpack-objects", "-q")
	return err
}

func (p *selfupPush) notePath() string { return p.dir + "/" + selfupNoteName }

func (p *selfupPush) recordPath() string { return p.refs.Proj.Root() + "/" + p.note.Record }

// move takes the project onto the commit. The note is written first, so that a kill in between can be put right.
// The gate record steps aside: git will not check out over an untracked file, whatever it holds.
func (p *selfupPush) move() error {
	if err := p.aim(false); err != nil {
		return err
	}
	p.made = true
	if err := selfupBranchMake(p.refs.Proj.Run, p.note.Branch, p.note.Commit); err != nil {
		return err
	}
	p.here = true
	if _, tracked, err := p.refs.Proj.Head(p.note.Record); err != nil {
		return err
	} else if !tracked {
		if err := p.w.FS.Remove(p.recordPath()); err != nil {
			return err
		}
	}
	moved, words, err := p.to(p.note.Branch)
	if err != nil {
		return err
	}
	if !moved {
		return fmt.Errorf("git would not move the project onto the self-update: %s", base.ShownName(words))
	}
	paths, _, err := p.changed()
	if err != nil {
		return err
	}
	if dirty, err := p.uncommitted(paths); err != nil {
		return err
	} else if len(dirty) > 0 {
		return fmt.Errorf("git moved the project onto the self-update and could not write %d of its files, %s the first: %s", len(dirty), base.ShownName(dirty[0]), base.ShownName(words))
	}
	return nil
}

// aim writes the note for a checkout that goes to the self-update, or back. The way out by git alone is the Go tree of
// the side it goes to.
func (p *selfupPush) aim(back bool) error {
	_, other, err := p.changed()
	if err != nil {
		return err
	}
	wanted := p.note.Commit
	if back {
		other, wanted = wanted, other
	}
	if p.note.Whole, err = selfupWhole(other, wanted); err != nil {
		return err
	}
	text, err := selfupNoteText(p.note)
	if err != nil {
		return err
	}
	return p.w.FS.WriteFile(p.notePath(), text, 0o644)
}

// to moves the project's files. A stop in the middle can leave a Go tree that does not build, and then no verb starts:
// what to do is said before, and needs git alone.
func (p *selfupPush) to(branch string) (moved bool, words string, err error) {
	fmt.Fprintf(p.w.Stderr, "%s: git now moves the project to %s. If that is cut short and ai-dlc-update no longer starts, run `%s` in the project, then `%s`. If git says that %s or another lock file exists, first see that no git runs in the project, and remove that file.\n", SelfupPushVerb, base.ShownName(branch), p.note.Whole, p.note.Again, base.ShownName(p.gitDir+"/index.lock"))
	return selfupSwitch(p.refs.Proj.Run, branch)
}

// openOperation is an error when an operation of git is open in the project, or when that could not be read: a push that
// was begun is then neither gone on with nor taken back. where is what the caller knows of the project, and again the
// command that takes the push up once the operation has ended. The git directory is taken from the project's opening, which forgets it
// when a command of the project has run, as the pre-push file does: that file may have moved it.
func (p *selfupPush) openOperation(where, again string) error {
	dir, err := p.refs.Proj.GitDir()
	what := ""
	if err == nil {
		what, err = pullOpen(p.w, dir)
	}
	if err != nil {
		return fmt.Errorf("%swhether an operation of git is open in the project could not be read, so nothing was changed. See to that, then run `%s`: %w", where, again, err)
	}
	if what == "" {
		return nil
	}
	state, way := pullOpenState(what)
	return fmt.Errorf("%sa %s is %s in the project, so the push that was begun here was left as it stands and nothing was changed. How it ends is for whoever began it to decide. %s Then run `%s`", where, what, state, way, again)
}

// begun is openOperation of a project that a push stands on, and where the project is. The pre-push file runs for minutes, and an
// operation can begin in that time. During a rebase HEAD names no branch, so the operation is asked for before err is an error.
func (p *selfupPush) begun() (on string, open, err error) {
	on, err = selfupHead(p.refs.Proj.Run)
	where := "the project is on " + base.ShownName(on) + ", and "
	if err != nil {
		where = err.Error() + ", and "
	}
	return on, p.openOperation(where, p.note.Again), err
}

// back returns the project to the branch it was on, with the gate record in the tree, and drops the self-update's
// own branch. What it cannot undo it leaves whole and says. In the middle of an operation of git it changes nothing.
func (p *selfupPush) back() error {
	on, open, err := p.begun()
	if open != nil {
		return open
	}
	if err != nil {
		return err
	}
	if err := p.mend(); err != nil {
		return err
	}
	words := ""
	if on == p.note.Branch {
		if err := p.aim(true); err != nil {
			return fmt.Errorf("the project is still on %s: %w", p.note.Branch, err)
		}
		moved := false
		moved, words, err = p.to(p.note.Old)
		if err != nil {
			return err
		}
		if !moved {
			return fmt.Errorf("the project is still on %s: git would not go back to %s: %s", p.note.Branch, base.ShownName(p.note.Old), base.ShownName(words))
		}
	}
	paths, _, err := p.changed()
	if err != nil {
		return err
	}
	if dirty, err := p.uncommitted(paths); err != nil {
		return err
	} else if len(dirty) > 0 {
		return fmt.Errorf("the project is on %s, and %d of its files are not as that has them, %s the first; the next push puts back what git could not write and names the rest: %s", base.ShownName(p.note.Old), len(dirty), base.ShownName(dirty[0]), base.ShownName(words))
	}
	return p.restore()
}

// restore puts back what a move took, the project being off the self-update's branch.
func (p *selfupPush) restore() error {
	_, present, err := p.refs.Proj.Lstat(p.note.Record)
	if err != nil {
		return err
	}
	if !present {
		// git takes a directory away with its last file.
		dir, err := p.refs.Proj.Path(selfupReports)
		if err != nil {
			return err
		}
		if err := p.w.FS.Mkdir(dir, 0o755); err != nil {
			return err
		}
		if err := p.w.FS.WriteFile(p.recordPath(), p.record, 0o644); err != nil {
			return err
		}
	}
	if p.here {
		if err := selfupBranchDrop(p.refs.Proj.Run, p.note.Branch, p.note.Commit); err != nil {
			return err
		}
		p.here = false
	}
	return p.w.FS.Remove(p.notePath())
}

// recover looks for the note of a call that did not end. It answers true when the project stands on that call's
// commit and this one goes on from there; in every other case the project is as before that call, but in the middle
// of an operation of git, where nothing is changed and that is the error. again is the command the note holds.
func (p *selfupPush) recover() (resumed bool, again string, err error) {
	text, err := p.w.FS.ReadFile(p.notePath())
	if base.NothingThere(err) {
		return false, again, nil
	}
	if err != nil {
		return false, again, err
	}
	note, err := selfupNoteParse(text)
	if err != nil {
		return false, again, fmt.Errorf("%s: %w", base.ShownName(p.notePath()), err)
	}
	again = note.Again
	p.note.Branch = note.Branch // the answer names it where it is there, also when nothing is taken up
	// Before anything is written: going on and going back both move the project or its files.
	if err := p.openOperation("", note.Again); err != nil {
		return false, again, err
	}
	run := p.refs.Proj.Run
	refs, err := selfupGit(run, base.Cmd{}, "for-each-ref", "--format=%(objectname)", "refs/heads/"+note.Branch)
	if err != nil {
		return false, again, err
	}
	tip := strings.TrimSuffix(refs, "\n")
	on, err := selfupHead(run)
	if err != nil {
		return false, again, err
	}
	record, err := selfupGit(run, base.Cmd{}, "cat-file", "blob", note.Commit+":"+note.Record)
	if err != nil && on != note.Branch && tip == "" {
		// Its branch is gone, and git has dropped the commit since. With the gate record in the tree nothing is left.
		if _, there, err := p.refs.Proj.Lstat(note.Record); err != nil {
			return false, again, err
		} else if there {
			return false, again, p.w.FS.Remove(p.notePath())
		}
	}
	if err != nil {
		return false, again, fmt.Errorf("what an earlier push left cannot be put right, because the commit it made cannot be read. See that the project is as it should be, then remove %s: %w", base.ShownName(p.notePath()), err)
	}
	p.note, p.record, p.made, p.here = note, []byte(record), true, tip == note.Commit
	if on == note.Branch {
		if !p.here {
			return false, again, fmt.Errorf("the project is on %s, which is no longer at the commit the self-update made: finish or drop that branch by hand, then remove %s", note.Branch, base.ShownName(p.notePath()))
		}
		return true, again, p.mend()
	}
	if err := p.mend(); err != nil {
		return false, again, err
	}
	moved := !p.here && tip != ""
	if err := p.restore(); err != nil {
		return false, again, err
	}
	if moved {
		p.left = note.Branch
	}
	p.note, p.record, p.made, p.here = selfupNote{}, nil, false, false
	return false, again, nil
}

// ours holds the commit the project stands on against what the self-update writes for this range, path by path,
// and answers the paths.
func (p *selfupPush) ours() (paths []string, err error) {
	run := p.refs.Proj.Run
	paths, parent, err := p.changed()
	if err != nil {
		return nil, err
	}
	files, err := p.refs.Dist.Files(p.refs.Theirs)
	if err != nil {
		return nil, err
	}
	machinery, err := p.ask.machinery(p.refs.Dist, p.refs.Base, p.refs.Theirs)
	if err != nil {
		return nil, err
	}
	in := map[string]bool{}
	for _, m := range machinery {
		in[m] = true
	}
	want := map[string]selfupEntry{}
	for _, f := range files {
		if place, ok := base.MapToInstalled(f.Path); ok && (in[f.Path] || strings.HasPrefix(f.Path, selfupGoDir)) {
			want[place] = selfupEntry{place, f.Mode, f.Blob}
		}
	}
	_, stampID, err := p.stamped()
	if err != nil {
		return nil, err
	}
	want[StampRel] = selfupEntry{StampRel, "100644", stampID}
	recordID, err := p.keep(p.record)
	if err != nil {
		return nil, err
	}
	want[p.note.Record] = selfupEntry{p.note.Record, "100644", recordID}
	have, err := selfupListed(run, p.note.Commit)
	if err != nil {
		return nil, err
	}
	goPlace, err := selfupPlace(incomingGo)
	if err != nil {
		return nil, err
	}
	if p.texts, err = p.taughtMade(paths, parent, have); err != nil {
		return nil, err
	}
	for _, path := range paths {
		if _, ok := p.texts[path]; ok {
			continue
		}
		// A path the commit took out is the self-update's only in the Go tree.
		if _, stays := have[path]; want[path] != have[path] || !stays && !strings.HasPrefix(path, goPlace+"/") {
			return nil, fmt.Errorf("its commit holds %s, which is not what this release brings", base.ShownName(path))
		}
	}
	// The Go tree is whole, whether or not the commit touched it.
	for path := range have {
		if strings.HasPrefix(path, goPlace+"/") && want[path] != have[path] {
			return nil, fmt.Errorf("%s is not the incoming release's", base.ShownName(path))
		}
	}
	for path := range want {
		if strings.HasPrefix(path, goPlace+"/") && want[path] != have[path] {
			return nil, fmt.Errorf("%s is missing or is not the incoming release's", base.ShownName(path))
		}
	}
	if have[StampRel] != want[StampRel] {
		return nil, errors.New("its stamp is not moved to the incoming release")
	}
	sort.Strings(paths)
	return paths, nil
}

// selfupListed is every file of a commit of the project.
func selfupListed(run selfupRun, commit string) (map[string]selfupEntry, error) {
	got, err := selfupGit(run, base.Cmd{}, "ls-tree", "-r", "-z", "--full-tree", commit)
	if err != nil {
		return nil, err
	}
	have := map[string]selfupEntry{}
	for _, l := range strings.Split(strings.TrimSuffix(got, "\x00"), "\x00") {
		head, path, ok := strings.Cut(l, "\t")
		f := strings.Split(head, " ")
		if !ok || len(f) != 3 {
			return nil, fmt.Errorf("git ls-tree: a line cannot be read: %s", base.ShownName(l))
		}
		have[path] = selfupEntry{path, f[0], f[2]}
	}
	return have, nil
}

// send runs the project's pre-push file as git would, and pushes the one commit it judged.
func (p *selfupPush) send() base.Result {
	hook, set, err := p.hook()
	if err != nil {
		return p.unsure("pre-push", err)
	}
	if hook == "" {
		fmt.Fprintf(p.w.Stderr, "%s: git runs no pre-push file here; pushing.\n", SelfupPushVerb)
		return p.push()
	}
	run := p.refs.Proj.Run
	out := run(base.Cmd{Argv: []string{"git", "ls-remote", p.url, "refs/heads/" + p.note.Branch}})
	if out.Err != nil || out.Exit != 0 {
		p.w.Stderr.Write(out.Stderr)
		return p.transport(out)
	}
	remote, err := selfupRemoteSha(out.Stdout, p.note.Branch)
	if err != nil {
		return p.unsure(p.remote, err)
	}
	line := selfupRefLine(p.note.Branch, p.note.Commit, remote)
	fmt.Fprintf(p.w.Stderr, "%s: running what git runs before a push here (%s), once; it can take minutes.\n", SelfupPushVerb, base.ShownName(hook))
	var kept bytes.Buffer
	both := io.MultiWriter(&kept, p.w.Stderr) // one writer for the two streams keeps their order
	argv := []string{hook, p.remote, p.url}
	if set {
		// Each of them reads the line from its start, so it has to be a file.
		at := p.dir + "/" + selfupLineName
		if err := p.w.FS.WriteFile(at, line, 0o644); err != nil {
			return p.unsure("pre-push", err)
		}
		defer p.w.FS.Remove(at)
		argv = []string{"git", "hook", "run", "--to-stdin=" + at, "pre-push", "--", p.remote, p.url}
	}
	call := base.Cmd{Argv: argv, ToOutputEnd: true, Stdin: line, Stdout: both, Stderr: both, Group: base.GroupShared}
	if out = run(call); base.NoProgram(out.Err) {
		call.Argv = append([]string{"/bin/sh"}, call.Argv...) // as git does with a hook that has no "#!" line
		out = run(call)
	}
	if out.Err != nil {
		return p.unsure("pre-push", fmt.Errorf("the pre-push file could not be run to its end: %w", out.Err))
	}
	if out.Exit != 0 {
		why := selfupHookWhy(kept.Bytes())

		r := p.failedWith(fmt.Sprintf("HOOK-REFUSED %d %s", out.Exit, why), "hook-refused", 1, func() {
			probe := fmt.Sprintf("%s exit %d, fed: %s", hook, out.Exit, line)
			p.reported("HOOK-REFUSED; nothing was pushed", probe, kept.Bytes())
		})
		r.Values["hook_exit"], r.Values["phases"] = fmt.Sprint(out.Exit), why
		return r
	}
	now, err := selfupGit(run, base.Cmd{}, "for-each-ref", "--format=%(objectname)", "refs/heads/"+p.note.Branch)
	if err != nil {
		return p.unsure(p.note.Branch, err)
	}
	if now = strings.TrimSuffix(now, "\n"); now != p.note.Commit {
		fmt.Fprintf(p.w.Stderr, "%s: the pre-push file moved %s from %s to %s. It judged the first, so nothing was pushed.\n", SelfupPushVerb, p.note.Branch, p.note.Commit, base.ShownName(now))
		p.here = now != ""
		return p.finish("BRANCH-MOVED", "branch-moved", 1)
	}
	judged := p.url
	if err := p.remotes(); err != nil {
		return p.unsure(p.remote, err)
	}
	if p.url != judged {
		return p.unsure(p.remote, errors.New("the remote's push url was changed while the pre-push file ran, and it judged a push to the old one: nothing was pushed. See that the url is the one you mean, then push again"))
	}
	return p.push()
}

// hook is the file git would run before a push; "" when it would run none. set is true when git's settings name a
// hook too: git then runs them all, the file among them, and hook is what they are called. A git that knows no such
// setting answers 1 or 129.
func (p *selfupPush) hook() (hook string, set bool, err error) {
	list := p.refs.Proj.Run(base.Cmd{Argv: []string{"git", "hook", "list", "pre-push"}, Env: []string{"LC_ALL=C"}})
	if list.Err != nil || list.Exit != 0 && list.Exit != 1 && list.Exit != 129 {
		return "", false, fmt.Errorf("git's list of pre-push hooks could not be read%s", distSaid(list))
	}
	if list.Exit == 0 {
		for _, l := range strings.Split(strings.TrimSuffix(string(list.Stdout), "\n"), "\n") {
			if l != "" && l != "hook from hookdir" && !strings.HasPrefix(l, "disabled\t") {
				return "git hook run pre-push", true, nil
			}
		}
	}
	got, err := selfupGit(p.refs.Proj.Run, base.Cmd{}, "rev-parse", "--git-path", "hooks/pre-push")
	if err != nil {
		return "", false, err
	}
	at := strings.TrimSuffix(got, "\n")
	if !strings.HasPrefix(at, "/") {
		at = p.refs.Proj.Root() + "/" + at
	}
	info, err := p.w.FS.Stat(at)
	if base.NothingThere(err) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	if !info.IsRegular || info.Mode&0o111 == 0 {
		return "", false, nil
	}
	return at, false, nil
}

// push sends one commit to one branch: no tag, no other ref, whatever git's settings say.
func (p *selfupPush) push() base.Result {
	// Nothing is pushed in the middle of an operation, however the pre-push file answered.
	if _, open, _ := p.begun(); open != nil {
		return p.unsure(p.note.Branch, open)
	}
	run := p.refs.Proj.Run
	out := run(base.Cmd{Argv: []string{"git", "push", "--no-verify", "--no-follow-tags", "--recurse-submodules=no", p.remote, p.note.Commit + ":refs/heads/" + p.note.Branch}, Stdout: p.w.Stderr, Stderr: p.w.Stderr})
	if out.Err != nil || out.Exit != 0 {
		return p.transport(out)
	}
	if _, err := selfupGit(run, base.Cmd{}, "branch", "--set-upstream-to="+p.remote+"/"+p.note.Branch, p.note.Branch); err != nil {
		fmt.Fprintf(p.w.Stderr, "%s: the push landed; only its upstream could not be set: %v\n", SelfupPushVerb, err)
	}
	return p.finish("PUSHED", "pushed", 0)
}

func (p *selfupPush) transport(out base.Out) base.Result {
	if out.Err != nil {
		fmt.Fprintf(p.w.Stderr, "%s: %v\n", SelfupPushVerb, shownErr(out.Err))
	}
	return p.failed(fmt.Sprintf("TRANSPORT %d", out.Exit), "transport", 2)
}

// reported writes the push record. Losing it is said and changes no answer.
func (p *selfupPush) reported(head, probe string, output []byte) {
	rel, err := p.report("self-update-push-", selfupProbeText(head, probe, output))
	if err == nil {
		p.pushRecord = rel
		err = p.listed(rel)
	}
	if err != nil {
		fmt.Fprintf(p.w.Stderr, "%s: the push record could not be kept: %v\n", SelfupPushVerb, err)
	}
}

// failed goes back to the old branch and answers.
func (p *selfupPush) failed(line, outcome string, exit int) base.Result {
	return p.failedWith(line, outcome, exit, func() {})
}

func (p *selfupPush) failedWith(line, outcome string, exit int, then func()) base.Result {
	if err := p.back(); err != nil {
		fmt.Fprintf(p.w.Stderr, "%s: %v\n", SelfupPushVerb, err)
	}
	then()
	return p.end(line, outcome, exit)
}

// finish answers with the project left on the self-update's branch, its work ended.
func (p *selfupPush) finish(line, outcome string, exit int) base.Result {
	if err := p.w.FS.Remove(p.notePath()); err != nil {
		fmt.Fprintf(p.w.Stderr, "%s: %v\n", SelfupPushVerb, err)
	}
	return p.end(line, outcome, exit)
}

func (p *selfupPush) undecided(subject string, err error) base.Result {
	return p.rows([]SelfupRow{{selfupRowUndecided, subject, err.Error()}})
}

// rows answers with rows as the gate prints them.
func (p *selfupPush) rows(rows []SelfupRow) base.Result {
	outcome := selfupVerdict(rows)
	var lines []string
	for _, r := range rows {
		lines = append(lines, selfupRowLine(r))
	}
	return p.end(strings.Join(lines, "\n"), outcome, selfupExit(outcome))
}

// refused answers that no gate record allows this push.
func (p *selfupPush) refused(why string) base.Result {
	p.reported("GATE-RECORD-REFUSED; no hook ran, nothing was pushed", "range "+p.refs.Base+" -> "+p.refs.Theirs, []byte(why))
	return p.end("GATE-RECORD-REFUSED "+strings.NewReplacer("\t", " ", "\n", " ").Replace(why), "gate-record-refused", 1)
}

// end prints the answer: its first line, then a line for each thing that exists.
func (p *selfupPush) end(line, outcome string, exit int) base.Result {
	v := map[string]string{"outcome": outcome}
	fmt.Fprintln(p.w.Stdout, line)
	say := func(key, value string) {
		if value != "" {
			v[key] = value
			fmt.Fprintln(p.w.Stdout, strings.Replace(key, "_", "-", 1)+": "+value)
		}
	}
	// Where the project stands is read, not remembered: a hook or a refused checkout may have had the last word.
	on, onErr := selfupHead(p.refs.Proj.Run)
	// A branch a self-update push made and did not drop is named from wherever the project stands. It is asked for: a hook may have taken it.
	left := false
	if p.note.Branch != "" {
		refs, err := selfupGit(p.refs.Proj.Run, base.Cmd{}, "for-each-ref", "--format=%(objectname)", "refs/heads/"+p.note.Branch)
		left = err == nil && refs != "" || p.here && err != nil && onErr == nil
	}
	switch {
	case onErr == nil && strings.HasPrefix(on, selfupBranchHead):
		say("branch", on)
	case left:
		say("branch", p.note.Branch)
	case onErr != nil:
		say("branch", "unread")
	}
	// Apart from `branch`, which is this call's: an earlier push's branch that was kept, while it is there. One that cannot be looked
	// up is named too.
	if p.left != "" {
		if refs, err := selfupGit(p.refs.Proj.Run, base.Cmd{}, "for-each-ref", "--format=%(objectname)", "refs/heads/"+p.left); err != nil || refs != "" {
			say("left_branch", p.left)
		}
	}
	if outcome == "pushed" || outcome == "no-remote" {
		say("sha", p.note.Commit)
	}
	say("gate_record", p.note.Record)
	say("push_record", p.pushRecord)
	if p.made {
		fmt.Fprintln(p.w.Stdout, "pre-commit: not run, because the commit was made from git's own objects")
	}
	return base.Result{Exit: exit, Values: v}
}

// unsure goes back to the old branch and answers that it could not tell.
func (p *selfupPush) unsure(subject string, err error) base.Result {
	return p.failed(selfupRowLine(SelfupRow{selfupRowUndecided, subject, err.Error()}), SelfupUndecided, 2)
}

// uncommitted is what in these places, a file or a directory each, is not as the project's last commit has it, an
// ignored file included: git overwrites one of those without a word.
func (p *selfupPush) uncommitted(paths []string) ([]string, error) {
	status := p.refs.Proj.Run(base.Cmd{Argv: append([]string{"git", "--literal-pathspecs", "status", "--porcelain", "-z", "--no-renames", "--untracked-files=all", "--ignored", "--"}, paths...)})
	if status.Err != nil || status.Exit != 0 {
		return nil, fmt.Errorf("the project's status could not be read%s", distSaid(status))
	}
	return selfupDirty(status.Stdout), nil
}

func (p *selfupPush) dirty(paths []string) base.Result {
	r := p.end(fmt.Sprintf("PATH-UNCOMMITTED %d", len(paths)), "path-uncommitted", 1)
	for _, d := range paths {
		fmt.Fprintln(p.w.Stdout, "path: "+base.ShownName(d))
	}
	return r
}

// fresh is what a call that goes on from no other one looks at before the gate record. A nil answer: there is
// something to write, and nothing uncommitted in its way.
func (p *selfupPush) fresh(plan selfupPlan, head string) *base.Result {
	stop := func(r base.Result) *base.Result { return &r }
	places, err := p.places(plan)
	if err != nil {
		return stop(p.undecided("-", err))
	}
	// Every file the stamp will speak for, one that is the release's already included: the commit is made over the
	// project's last one, so a file that is right on the disk alone would be missing from it without a word.
	dirty, err := p.uncommitted(places)
	if err != nil {
		return stop(p.undecided("-", err))
	}
	if len(dirty) > 0 {
		return stop(p.dirty(dirty))
	}
	if err := p.unhidden(places); err != nil {
		return stop(p.undecided("-", err))
	}
	entries, _, _, err := p.slice(plan)
	if err != nil {
		return stop(p.undecided("-", err))
	}
	if len(entries) == 0 {
		return stop(p.end("NOTHING", "nothing", 0))
	}
	if strings.HasPrefix(head, selfupBranchHead) {
		return stop(p.rows([]SelfupRow{{selfupRowDefer, head, "the project is on the branch of another self-update: merge or drop that branch first."}}))
	}
	return nil
}

// places is the project's place of every machinery file the range changes and the project did not edit, the Go
// tree's, and those of the texts whose examples are rendered.
func (p *selfupPush) places(plan selfupPlan) ([]string, error) {
	r := p.refs
	machinery, err := p.ask.machinery(r.Dist, r.Base, r.Theirs)
	if err != nil {
		return nil, err
	}
	in := map[string]bool{}
	for _, m := range machinery {
		in[m] = !strings.HasPrefix(m, selfupGoDir)
	}
	for _, f := range plan.Carried {
		in[f.Core] = false
	}
	changed, err := r.Dist.Changes(r.Base, r.Theirs)
	if err != nil {
		return nil, err
	}
	goPlace, err := selfupPlace(incomingGo)
	if err != nil {
		return nil, err
	}
	out := []string{goPlace}
	for _, t := range plan.Texts {
		out = append(out, t.Place)
	}
	for _, c := range changed {
		if !in[c.Path] || c.Status == 'D' {
			continue
		}
		place, err := selfupPlace(c.Path)
		if err != nil {
			return nil, err
		}
		out = append(out, place)
	}
	return out, nil
}
