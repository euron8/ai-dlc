package update

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"ai-dlc/internal/base"
)

// selfupStand is where the project stands: its branch, the commit of that branch, and whether an apply has begun.
type selfupStand struct {
	branch, commit string
	applying       bool // an apply is at work, or was left unfinished
}

func (p *selfupPush) stand() (s selfupStand, err error) {
	run := p.refs.Proj.Run
	if s.branch, err = selfupHead(run); err != nil {
		// git leaves a rebase on no branch: the operation says more than that.
		if open := p.midway(); open != nil {
			err = fmt.Errorf("%w; %w", err, open)
		}
		return s, err
	}
	got, err := selfupGit(run, base.Cmd{}, "rev-parse", "--verify", "refs/heads/"+s.branch+"^{commit}")
	if err != nil {
		return s, err
	}
	s.commit = strings.TrimSuffix(got, "\n")
	_, s.applying, err = p.refs.Proj.Lstat(KeyApplyingRel)
	return s, err
}

// midway is an error when an operation of git is open in the project, or when that could not be read.
func (p *selfupPush) midway() error {
	what, err := pullOpen(p.w, p.gitDir)
	if err != nil {
		return fmt.Errorf("whether an operation of git is open could not be read: %w", err)
	}
	if what == "" {
		return nil
	}
	state, way := pullOpenState(what)
	return fmt.Errorf("a %s is %s in the project, and a checkout would end it or carry it onto the self-update's branch. The self-update was not begun. How it ends is for whoever began it to decide. %s Then start the update again from its first step", what, state, way)
}

// still is an error when the project no longer stands where it was judged, or when an operation of git is open
// there, which a checkout would end or carry along.
func (p *selfupPush) still() error {
	now, err := p.stand()
	if err != nil {
		return err
	}
	if now.applying != p.from.applying {
		return fmt.Errorf("an apply began or ended in the project meanwhile (%s). Nothing was written; let it end, run `%s`, then push again", KeyApplyingRel, p.gateLine())
	}
	if now != p.from {
		return fmt.Errorf("the project was on %s at %s and is now on %s at %s: somebody worked in it meanwhile. Nothing was written; run `%s`, then push again",
			base.ShownName(p.from.branch), p.from.commit, base.ShownName(now.branch), now.commit, p.gateLine())
	}
	return p.midway()
}

// selfupWhole is the two git commands that give the project the whole Go tree of the commit wanted, whatever a checkout
// or a mending between it and the other one left. The first makes git know every file only the other side has, and the
// second then takes those away: one restore alone leaves them, in a tree of two releases. The first may fail, on a side
// that has no Go tree. They touch nothing beside that tree; the push then puts the project where it belongs.
func selfupWhole(other, wanted string) (string, error) {
	place, err := selfupPlace(incomingGo)
	one := func(commit string) string {
		return "git restore --source=" + commit + " --staged --worktree -- " + place
	}
	return one(other) + "; " + one(wanted), err
}

// changed is every path the self-update's commit changes, and the commit it was made over.
func (p *selfupPush) changed() (paths []string, parent string, err error) {
	run := p.refs.Proj.Run
	parents, err := selfupGit(run, base.Cmd{}, "rev-list", "--parents", "-n", "1", p.note.Commit)
	if err != nil {
		return nil, "", err
	}
	ids := strings.Split(strings.TrimSuffix(parents, "\n"), " ")
	if len(ids) != 2 {
		return nil, "", errors.New("its commit has not exactly one parent")
	}
	raw, err := selfupGit(run, base.Cmd{}, "diff-tree", "-r", "-z", "--no-renames", "--name-only", ids[1], p.note.Commit)
	if err != nil {
		return nil, "", err
	}
	for _, path := range strings.Split(raw, "\x00") {
		if path != "" {
			paths = append(paths, path)
		}
	}
	return paths, ids[1], nil
}

// leftBy says whether what is at path is what git can have left there when it was writing one of these entries.
func (p *selfupPush) leftBy(path string, entries ...selfupEntry) (bool, error) {
	info, present, err := p.refs.Proj.Lstat(path)
	if err != nil || !present {
		return err == nil, err
	}
	if !info.IsRegular {
		return false, nil
	}
	data, _, err := p.refs.Proj.Read(path)
	if err != nil {
		return false, err
	}
	for _, e := range entries {
		if e.Blob == "" {
			continue
		}
		if projBlobID(data) == e.Blob {
			return true, nil
		}
		text, err := selfupGit(p.refs.Proj.Run, base.Cmd{}, "cat-file", "blob", e.Blob)
		if err != nil {
			return false, err
		}
		if strings.HasPrefix(text, string(data)) {
			return true, nil
		}
	}
	return false, nil
}

// mend puts right what a checkout that was cut short left. A path of the self-update's commit whose file is gone, or
// holds what either side of that commit has or only the beginning of it, is given the content of the commit the project
// stands on: git moves HEAD and answers 0 even when it could not write a file to its end, and this mending can be
// stopped too. A file that holds anything else is somebody's work and stays, and so is one that is staged with anything
// but what the checkout was bringing: git stages the files before it moves HEAD, on the way there and on the way back.
// Where an apply has worked since, nothing is put back: it writes the very bytes a checkout does.
func (p *selfupPush) mend() error {
	run := p.refs.Proj.Run
	paths, parent, err := p.changed()
	if err != nil {
		return err
	}
	dirty, err := p.uncommitted(paths)
	if err != nil {
		return err
	}
	on, err := selfupHead(run)
	if err != nil {
		return err
	}
	if since, err := p.overtaken(on, parent, dirty); err != nil {
		return err
	} else if since {
		return errors.New(selfupAppliedSince)
	}
	if len(dirty) == 0 {
		return nil
	}
	// HEAD moves last, so a checkout that was stopped was on its way to the other side.
	toward := p.note.Commit
	if on == p.note.Branch {
		toward = parent
	}
	here, err := selfupListed(run, "HEAD")
	if err != nil {
		return err
	}
	left, err := selfupListed(run, toward)
	if err != nil {
		return err
	}
	staged, err := p.staged()
	if err != nil {
		return err
	}
	goPlace, err := selfupPlace(incomingGo)
	if err != nil {
		return err
	}
	var again strings.Builder
	var gone []string
	for _, d := range dirty {
		in, isStaged := staged[d]
		if isStaged && in != left[d] {
			continue
		}
		if ours, err := p.leftBy(d, left[d], here[d]); err != nil {
			return err
		} else if !ours {
			continue
		}
		fmt.Fprintf(p.w.Stderr, "%s: putting back %s, which a self-update left half done\n", SelfupPushVerb, base.ShownName(d))
		p.remade = p.remade || strings.HasPrefix(d, goPlace+"/")
		if _, tracked := here[d]; tracked || isStaged {
			again.WriteString(d + "\x00")
		} else {
			gone = append(gone, d)
		}
	}
	if again.Len() > 0 {
		if err := p.locked(); err != nil {
			return err
		}
		if _, err := selfupGit(run, base.Cmd{Stdin: []byte(again.String()), Env: []string{"GIT_LITERAL_PATHSPECS=1"}},
			"restore", "--source=HEAD", "--staged", "--worktree", "--pathspec-from-file=-", "--pathspec-file-nul"); err != nil {
			return err
		}
	}
	for _, d := range gone {
		if err := p.w.FS.Remove(p.refs.Proj.Root() + "/" + d); err != nil {
			return err
		}
	}
	return nil
}

// staged is every path whose entry in the project's index is not its last commit's; an empty one for a path taken out.
func (p *selfupPush) staged() (map[string]selfupEntry, error) {
	got, err := selfupGit(p.refs.Proj.Run, base.Cmd{}, "diff-index", "--cached", "--raw", "--no-abbrev", "-z", "--no-renames", "HEAD")
	if err != nil {
		return nil, err
	}
	out := map[string]selfupEntry{}
	parts := strings.Split(strings.TrimSuffix(got, "\x00"), "\x00")
	if got == "" {
		return out, nil
	}
	for i := 0; i < len(parts); i += 2 {
		f := strings.Split(parts[i], " ")
		if len(f) != 5 || i+1 == len(parts) {
			return nil, fmt.Errorf("git diff-index: a line cannot be read: %s", base.ShownName(parts[i]))
		}
		out[parts[i+1]] = selfupEntry{}
		if f[4] != "D" {
			out[parts[i+1]] = selfupEntry{parts[i+1], f[1], f[3]}
		}
	}
	return out, nil
}

// locked is an error while git's own lock on the project's index is there. A git that was killed leaves it, and only
// a person can tell that from a git at work.
func (p *selfupPush) locked() error {
	at := p.gitDir + "/index.lock"
	if _, err := p.w.FS.Lstat(at); err == nil {
		return fmt.Errorf("%s is there: git is at work in the project, or was killed and left it. When no git runs there, remove that file, then push again", base.ShownName(at))
	} else if !base.NothingThere(err) {
		return err
	}
	return nil
}

// unhidden is an error when git was told not to look at a file (update-index --assume-unchanged or --skip-worktree)
// and the file is not what the project's last commit has: git's status is silent about it, so the commit would lack it
// without a word. A hidden file that is as committed, or absent as in a sparse checkout, is no matter.
func (p *selfupPush) unhidden(places []string) error {
	got, err := selfupGit(p.refs.Proj.Run, base.Cmd{}, append([]string{"--literal-pathspecs", "ls-files", "-v", "-z", "--"}, places...)...)
	if err != nil {
		return err
	}
	for _, l := range strings.Split(got, "\x00") {
		if len(l) < 3 || l[0] != 'S' && (l[0] < 'a' || l[0] > 'z') {
			continue
		}
		now, present, err := p.refs.Proj.Hash(l[2:])
		if err != nil {
			return err
		}
		was, _, err := p.refs.Proj.Head(l[2:])
		if err != nil {
			return err
		}
		if present && now != was {
			return fmt.Errorf("%s has an edit that git was told not to look at: run `git update-index --no-assume-unchanged -- %s`, then `git update-index --no-skip-worktree -- %s`, commit or undo the edit, run `%s`, then push again", base.ShownName(l[2:]), nextQuote(l[2:]), nextQuote(l[2:]), p.gateLine())
		}
	}
	return nil
}

// selfupAppliedSince is what to do where an apply came after a push that was stopped. Once that pull is committed no file
// is left to put back, and on the project's old branch the next push drops what the stopped one left in git.
const selfupAppliedSince = "a self-update push was stopped here, and an apply has written in the project since, or somebody has changed " + KeyApplyingRel + " or " + StampRel + ". What the push left cannot be told from that work, so nothing was put back. Finish that pull and commit it, then run the self-update again. If that pull was given up, or no apply ran, first put the files it wrote back as the project's last commit has them, " + StampRel + " too, then remove " + KeyApplyingRel + ", then run the self-update again."

// marker is the content id of the marker an unfinished apply leaves.
func (p *selfupPush) marker() (string, error) {
	id, present, err := p.refs.Proj.Hash(KeyApplyingRel)
	if err == nil && !present {
		id = selfupNoMarker
	}
	return id, err
}

// appliedSince says whether an apply has worked in the project since the push of the note began. One that is unfinished
// has written its marker; a finished one has taken it away and moved the stamp's rulebook pair, which no side of the
// self-update's commit does. A marker that is gone with the stamp as it was is an older pull that was given up. parent is
// the commit the self-update's was made over.
func (p *selfupPush) appliedSince(parent string) (bool, error) {
	if now, err := p.marker(); err != nil || now != p.note.Marker && now != selfupNoMarker {
		return err == nil, err
	}
	var sides []selfupEntry
	for _, commit := range []string{parent, p.note.Commit} {
		files, err := selfupListed(p.refs.Proj.Run, commit)
		if err != nil {
			return false, err
		}
		sides = append(sides, files[StampRel])
	}
	left, err := p.leftBy(StampRel, sides...)
	return !left, err
}

// overtaken says whether an apply since the push of the note forbids to put files back or to move the project. Paths of the
// commit that are not as committed are one sign to ask at; the gate record is none, for the push itself leaves it. On the
// self-update's branch it is always asked: the apply found the machinery in place there, and nothing of it is dirty.
// Elsewhere a clean project is not asked, so that a pull that was committed ends the matter.
func (p *selfupPush) overtaken(on, parent string, dirty []string) (bool, error) {
	if on != p.note.Branch && !slices.ContainsFunc(dirty, func(d string) bool { return d != p.note.Record }) {
		return false, nil
	}
	return p.appliedSince(parent)
}

// noted finds the note of a push that did not end, and reads it into p.
func (p *selfupPush) noted() (present bool, err error) {
	if err := p.placed(); err != nil {
		return false, err
	}
	text, err := p.w.FS.ReadFile(p.notePath())
	if base.NothingThere(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if p.note, err = selfupNoteParse(text); err != nil {
		return false, fmt.Errorf("%s: %w", base.ShownName(p.notePath()), err)
	}
	return true, nil
}

// SelfupPushUnfinished says whether a self-update push of this project was stopped before its end, and names the command
// that puts it right. It writes nothing. An apply asks it before it reads or writes a file of the project: what a stopped
// push left would pass for the project's own edits, and a later push would take the apply's files for its own. Once an
// apply has worked there the answer is false, because the push then waits for that pull to be committed.
func SelfupPushUnfinished(w base.World, project string) (remedy string, unfinished bool, err error) {
	return selfupPushUnfinished(w, Proj{}, project)
}

// selfupPushUnfinished is SelfupPushUnfinished for a command that may have the project open already.
func selfupPushUnfinished(w base.World, had Proj, project string) (remedy string, unfinished bool, err error) {
	proj, err := projShared(w, had, project)
	if err != nil {
		return "", false, err
	}
	p := &selfupPush{selfupDesk: &selfupDesk{w: w}}
	p.refs.Proj = proj
	if present, err := p.noted(); err != nil || !present {
		return "", false, err
	}
	if _, parent, err := p.changed(); err == nil {
		if since, err := p.appliedSince(parent); err != nil || since {
			return "", false, err
		}
	} // a commit git has dropped since: the push clears its note, or says what to do
	return p.note.Again, true, nil
}

// cutShort is the row for a project whose files a push was writing when it was stopped; nil for any other. The mix
// would read as edits of the project's own, and the push puts it right by itself.
func (d *selfupDesk) cutShort() []SelfupRow {
	p := &selfupPush{selfupDesk: d}
	unread := func(err error) []SelfupRow {
		return []SelfupRow{{selfupRowUndecided, "-", fmt.Sprintf("whether an earlier self-update push was cut short is not known: %v.", err)}}
	}
	if present, err := p.noted(); err != nil {
		return unread(err)
	} else if !present {
		return nil
	}
	// Asked wherever the branch stands, as the push asks it: and before HEAD, which names no branch during a rebase.
	if open := p.openOperation("a self-update push did not end, and ", p.note.Again); open != nil {
		return []SelfupRow{{selfupRowUndecided, "-", open.Error() + "."}}
	}
	tip, err := selfupGit(d.refs.Proj.Run, base.Cmd{}, "for-each-ref", "--format=%(objectname)", "refs/heads/"+p.note.Branch)
	if err != nil {
		return unread(err)
	}
	if strings.TrimSuffix(tip, "\n") != p.note.Commit {
		return nil // the files are written after the branch is made
	}
	paths, parent, err := p.changed()
	if err != nil {
		return unread(err)
	}
	dirty, err := p.uncommitted(paths)
	if err != nil {
		return unread(err)
	}
	on, err := selfupHead(d.refs.Proj.Run)
	if err != nil {
		return unread(err)
	}
	if since, err := p.overtaken(on, parent, dirty); err != nil {
		return unread(err)
	} else if since {
		return []SelfupRow{{selfupRowUndecided, "-", selfupAppliedSince}}
	}
	for _, f := range dirty {
		if f == p.note.Record {
			continue
		}
		why := fmt.Sprintf("a self-update push did not end, and files it writes are not as committed (%s among them). Run `%s`: it puts back what git left half done and goes on. An edit of the project's own stays, and the push names it.", base.ShownName(f), p.note.Again)
		if err := p.locked(); err != nil {
			why += fmt.Sprintf(" First: %v.", err)
		}
		return []SelfupRow{{selfupRowUndecided, "-", why}}
	}
	return nil
}
