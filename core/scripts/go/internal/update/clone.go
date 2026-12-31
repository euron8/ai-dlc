package update

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"ai-dlc/internal/base"
)

// CloneSpec says which release a pull wants. An empty Theirs is upstream's main. Refs are commits that must
// resolve in the clone as well, as the stamp's two; an empty one is skipped.
type CloneSpec struct {
	Project, Upstream string
	Theirs            string
	Refs              []string
	proj              Proj // the opening of Project that the command has already, if it has one
}

// CloneRelease is the private bare clone and what was asked of it, every ref as its full commit id. Ask the clone by
// those ids: it does not hold the names upstream gives them.
type CloneRelease struct {
	Dir    string
	Theirs string
	Refs   map[string]string // each asked ref to its commit
}

// CloneStop is the error of CloneFetch and CloneFind for a cause they can name. Nothing is offered in the clone's
// place.
type CloneStop struct{ Cause, Remedy string }

func (e *CloneStop) Error() string { return e.Cause + "; " + e.Remedy }

const (
	cloneDir  = "ai-dlc-dist"         // in the project's common git directory; an older engine made it there too
	cloneLock = "ai-dlc-dist.go.lock" // not the older engine's own
	clonePart = "ai-dlc-dist.build."  // and a process id: a clone being made
	cloneHead = "refs/heads/main"
	clonePins = "refs/ai-dlc-pin/"
	cloneAsk  = "refs/ai-dlc-asked" // what a tag or a branch named last was; upstream's own names would go stale here

	cloneLockWait = 2 * time.Minute
	cloneNetWait  = 30 * time.Minute
)

// cloneRepo is the clone's place and how git is run on it.
type cloneRepo struct {
	w        base.World
	common   string
	dir      string
	upstream string
	env      []string
}

// git runs git with the clone named outright, so no setting about bare repositories and no directory above
// decides what is read. It never asks anybody anything.
func (c *cloneRepo) git(args ...string) base.Out {
	return c.run(0, append([]string{"--git-dir=" + c.dir}, args...)...)
}

func (c *cloneRepo) run(limit time.Duration, args ...string) base.Out {
	return c.w.Run(base.Cmd{
		Dir: c.common, Argv: append([]string{"git"}, args...), Timeout: limit,
		Unset: append(DistGitVars(), "SSH_ASKPASS", "GIT_ASKPASS"),
		Env:   append([]string{"GIT_TERMINAL_PROMPT=0", "GIT_ASKPASS=", "LC_ALL=C"}, c.env...),
	})
}

// quietSSH keeps ssh from asking for a password or about a host, unless the user chose how ssh is run.
func (c *cloneRepo) quietSSH() {
	if c.w.Env("GIT_SSH_COMMAND") == "" && c.w.Env("GIT_SSH") == "" && len(c.run(0, "config", "--get", "core.sshCommand").Stdout) == 0 {
		c.env = []string{"GIT_SSH_COMMAND=ssh -oBatchMode=yes"}
	}
}

// failed is the stop for a git call that went to upstream.
func (c *cloneRepo) failed(what string, out base.Out) error {
	said := string(out.Stderr)
	if cloneSignIn(said) {
		return &CloneStop{what + " failed on signing in" + distSaid(out),
			"set up a credential helper or an ssh key for " + base.ShownName(c.upstream) + ", or give the stamp's upstream a local path"}
	}
	return &CloneStop{what + " failed" + distSaid(out), "check that " + base.ShownName(c.upstream) + " can be reached, and run this again"}
}

// place is an address made comparable: a directory of this machine by its path with no link in it.
func (c *cloneRepo) place(u string) (string, error) {
	u = cloneTrimURL(u)
	if u == "" || cloneRemote(u) {
		return strings.TrimSuffix(u, ".git"), nil
	}
	for _, dir := range []string{u, u + ".git"} {
		info, err := c.w.FS.Stat(dir)
		if base.NothingThere(err) || err == nil && !info.IsDir {
			continue
		}
		if err != nil {
			return "", err
		}
		real, err := base.PhysicalPath(c.w.FS, c.w.Cwd, dir)
		return strings.TrimSuffix(real, ".git"), err
	}
	return strings.TrimSuffix(u, ".git"), nil
}

// cloneStarted hands on w with its commands watched, for one question to the clone, and the end of that question. After a
// command that could not be started no other is run but the removal of what this program made, and the end is that
// command and its reason, whatever the callers in between made of it. A time limit is a command that did start.
func cloneStarted(w base.World) (base.World, func(error) error) {
	var stop *CloneStop
	run := w.Run
	w.Run = func(c base.Cmd) base.Out {
		if stop != nil && c.Argv[0] != "rm" {
			return base.Out{Exit: -1, Err: stop}
		}
		out := run(c)
		if out.Err != nil && stop == nil && !errors.Is(out.Err, base.ErrTimeout) && !errors.Is(out.Err, base.ErrIdle) {
			stop = &CloneStop{c.Argv[0] + " could not be started, so nothing was found out about the clone: " + base.ShownName(out.Err.Error()), "run this again"}
		}
		return out
	}
	return w, func(err error) error {
		if stop != nil {
			return stop
		}
		return err
	}
}

// cloneAt finds where the project keeps its clone.
func cloneAt(w base.World, had Proj, project string) (*cloneRepo, error) {
	p, err := projShared(w, had, project)
	if err != nil {
		return nil, &CloneStop{"the project " + base.ShownName(project) + " is no directory that can be read: " + err.Error(), "name the project's root"}
	}
	common, err := p.CommonDir()
	if err != nil {
		return nil, &CloneStop{err.Error(), "the release is kept in the project's git directory and nowhere else: make the project a git repository"}
	}
	if _, err := p.OwnGit(); err != nil {
		return nil, &CloneStop{err.Error(), "unset GIT_DIR and run this again"}
	}
	if strings.Contains(common, ":") {
		return nil, &CloneStop{"the project's git directory " + base.ShownName(common) + " has a colon in its path, and git cannot be kept to a repository there", "move the project to a path without one"}
	}
	return &cloneRepo{w: w, common: common, dir: common + "/" + cloneDir}, nil
}

// there says whether anything is at the clone's place.
func (c *cloneRepo) there() (bool, error) {
	_, err := c.w.FS.Lstat(c.dir)
	if base.NothingThere(err) {
		return false, nil
	}
	return err == nil, err
}

// whole refuses a clone that cannot be used.
func (c *cloneRepo) whole() error {
	shown := base.ShownName(c.dir)
	if out := c.git("rev-parse", "--is-bare-repository"); out.Err != nil || out.Exit != 0 || string(out.Stdout) != "true\n" {
		return &CloneStop{shown + " is there and is not a bare git repository", "move it aside and run this again to make a new one"}
	}
	return nil
}

// usable is whole, and refuses a clone with no main or one git will not open by its directory.
func (c *cloneRepo) usable() error {
	shown := base.ShownName(c.dir)
	if _, ok := c.resolve(cloneHead); !ok {
		return &CloneStop{shown + " holds no " + cloneHead, "check that the stamp's upstream has a branch main"}
	}
	if _, err := DistOpen(c.w, c.dir).Commit(cloneHead); err != nil {
		return &CloneStop{"git will not open " + shown + " by its directory: " + err.Error(), "if safe.bareRepository is set to explicit, unset it or allow this repository, and run this again"}
	}
	return nil
}

func (c *cloneRepo) resolve(ref string) (id string, ok bool) {
	out := c.git("rev-parse", "-q", "--verify", "--end-of-options", ref+"^{commit}")
	id = strings.TrimSuffix(string(out.Stdout), "\n")
	return id, out.Err == nil && out.Exit == 0 && distIsID(id)
}

// sameOrigin refuses a clone of another repository.
func (c *cloneRepo) sameOrigin() error {
	shown := base.ShownName(c.dir)
	out := c.git("config", "--get", "remote.origin.url")
	have := strings.TrimSuffix(string(out.Stdout), "\n")
	if out.Err != nil || out.Exit != 0 || have == "" {
		return &CloneStop{shown + " does not say what it is a clone of", "move it aside and run this again to make a new one"}
	}
	a, err := c.place(have)
	if err != nil {
		return err
	}
	b, err := c.place(c.upstream)
	if err != nil {
		return err
	}
	if a != b {
		return &CloneStop{shown + " is a clone of " + base.ShownName(have) + " and not of " + base.ShownName(c.upstream),
			"if " + base.ShownName(c.upstream) + " is meant, run `git --git-dir=" + nextQuote(c.dir) + " remote set-url origin " + nextQuote(c.upstream) + "`; otherwise correct the upstream line of the stamp"}
	}
	return nil
}

// make builds the clone beside its place and moves it there. Another process that got there first keeps the place:
// a directory is never moved over one that holds anything.
func (c *cloneRepo) make() error {
	old, err := c.w.FS.ReadDir(c.common)
	if err != nil {
		return err
	}
	for _, name := range old { // under the lock no other build of this engine is running
		if pid, ok := strings.CutPrefix(name, clonePart); ok && incomingPid(pid) > 0 {
			if err := distRemoveTree(c.w, c.common+"/"+name); err != nil {
				return err
			}
		}
	}
	part := c.common + "/" + clonePart + strconv.Itoa(c.w.Pid)
	c.w.AtExit(func(w base.World) { _ = distRemoveTree(w, part) })
	from := c.upstream
	if !cloneRemote(from) {
		for _, dir := range []string{from, from + ".git"} {
			if info, err := c.w.FS.Stat(dir); err == nil && info.IsDir {
				if from, err = base.PhysicalPath(c.w.FS, c.w.Cwd, dir); err != nil {
					return err
				}
				break
			}
		}
	}
	out := c.run(cloneNetWait, "clone", "--quiet", "--bare", "--single-branch", "--branch", "main", "--no-tags", "--", from, part)
	if out.Err != nil || out.Exit != 0 {
		return errors.Join(c.failed("cloning main from "+base.ShownName(c.upstream), out), distRemoveTree(c.w, part))
	}
	if err := c.w.FS.Rename(part, c.dir); err != nil {
		if there, _ := c.there(); !there {
			return errors.Join(err, distRemoveTree(c.w, part))
		}
		return distRemoveTree(c.w, part)
	}
	return nil
}

// distRemoveTree removes a directory this program made, and everything in it.
func distRemoveTree(w base.World, dir string) error {
	out := w.Run(base.Cmd{Argv: []string{"rm", "-rf", "--", dir}})
	if out.Err != nil || out.Exit != 0 {
		return fmt.Errorf("%s could not be removed%s", base.ShownName(dir), distSaid(out))
	}
	return nil
}

func (c *cloneRepo) fetch(spec string) base.Out {
	return c.run(cloneNetWait, "--git-dir="+c.dir, "fetch", "--quiet", "--no-tags", "origin", spec)
}

// ref is the commit of a ref a caller names, fetched by its name when that is needed. A commit that is not on main is
// pinned, so the clone's own housekeeping keeps it.
func (c *cloneRepo) ref(ref string) (string, error) {
	const typo = "correct it: a typing error, a ref upstream does not carry, or a commit of the project where one of the release belongs"
	kind, name := cloneRef(ref)
	from := base.ShownName(c.upstream)
	ask := ref
	switch kind {
	case cloneMain:
		ask = cloneHead
	case cloneID:
		id, ok := c.resolve(ref)
		if !ok && len(ref) != 40 {
			return "", &CloneStop{base.ShownName(ref) + " is in no release here, and the start of an id cannot be fetched", "name the branch or the tag, or give the full id"}
		}
		if !ok {
			if out := c.fetch(ref); out.Err != nil || out.Exit != 0 {
				return "", &CloneStop{base.ShownName(ref) + " could not be fetched from " + from + distSaid(out), typo}
			}
			if id, ok = c.resolve(ref); !ok {
				return "", &CloneStop{base.ShownName(ref) + " is no commit of " + from, typo}
			}
		}
		if len(ref) == 40 {
			return id, c.pin(id)
		}
		return id, nil
	case cloneTag, cloneBranch, cloneName:
		at, err := c.named(kind, name)
		if err != nil {
			return "", err
		}
		if at == "" {
			return "", &CloneStop{base.ShownName(ref) + " is no tag and no branch of " + from, typo}
		}
		if out := c.fetch("+" + at + ":" + cloneAsk); out.Err != nil || out.Exit != 0 {
			return "", c.failed("fetching "+base.ShownName(at)+" from "+from, out)
		}
		id, ok := c.resolve(cloneAsk)
		if !ok {
			return "", &CloneStop{base.ShownName(at) + " of " + from + " is no commit", typo}
		}
		return id, c.pin(id)
	case cloneAsIs: // it starts from a ref, and that is asked of upstream first
		cut := strings.IndexAny(ref, "~^:")
		if cut <= 0 {
			return "", &CloneStop{base.ShownName(ref) + " is no name of a commit", typo}
		}
		id, err := c.ref(ref[:cut])
		if err != nil {
			return "", err
		}
		ask = id + ref[cut:]
	}
	id, ok := c.resolve(ask)
	if !ok {
		return "", &CloneStop{base.ShownName(ref) + " is no commit of " + from, typo}
	}
	return id, nil
}

// named is the full name of the tag or the branch upstream has under name now; "" when it has none. The clone may still
// hold one that upstream moved or deleted, so the clone is not asked.
func (c *cloneRepo) named(kind cloneRefKind, name string) (string, error) {
	tag, branch := "refs/tags/"+name, "refs/heads/"+name
	out := c.run(cloneNetWait, "--git-dir="+c.dir, "ls-remote", "--refs", "origin", tag, branch)
	if out.Err != nil || out.Exit != 0 {
		return "", c.failed("asking "+base.ShownName(c.upstream)+" for "+base.ShownName(name), out)
	}
	has := map[string]bool{}
	for _, line := range strings.Split(string(out.Stdout), "\n") {
		_, at, _ := strings.Cut(line, "\t")
		has[at] = true
	}
	switch {
	case has[tag] && kind != cloneBranch:
		return tag, nil
	case has[branch] && kind != cloneTag:
		return branch, nil
	}
	return "", nil
}

func (c *cloneRepo) pin(id string) error {
	if out := c.git("merge-base", "--is-ancestor", id, cloneHead); out.Err == nil && out.Exit == 0 {
		return nil
	}
	if out := c.git("update-ref", clonePins+id, id); out.Err != nil || out.Exit != 0 {
		return fmt.Errorf("%s could not be kept in %s%s", id, base.ShownName(c.dir), distSaid(out))
	}
	return nil
}

// CloneFetch makes the project's private clone of upstream, or brings its main to where upstream's is, and resolves the
// refs. The clone's HEAD is its main, so a commit is on upstream's main when it is HEAD or older. Upstream is always asked;
// CloneFind is for a form that must not ask it.
func CloneFetch(w base.World, s CloneSpec) (rel CloneRelease, err error) {
	w, end := cloneStarted(w)
	defer func() {
		if err = end(err); err != nil {
			rel = CloneRelease{}
		}
	}()
	if s.Upstream == "" || strings.HasPrefix(s.Upstream, "-") || strings.ContainsAny(s.Upstream, "\n\x00") {
		return CloneRelease{}, &CloneStop{"the stamp's upstream names no repository", "say which address or directory the release is cloned from"}
	}
	c, err := cloneAt(w, s.proj, s.Project)
	if err != nil {
		return CloneRelease{}, err
	}
	c.upstream = s.Upstream
	unlock, err := w.Lock(base.LockSpec{Dir: c.common + "/" + cloneLock, Wait: cloneLockWait})
	if err != nil {
		return CloneRelease{}, &CloneStop{"the project's git directory could not be locked: " + err.Error(),
			"let any other update of this project end, and see that " + base.ShownName(c.common) + " can be written"}
	}
	defer unlock()
	return c.release(s)
}

// release is CloneFetch under its lock.
func (c *cloneRepo) release(s CloneSpec) (CloneRelease, error) {
	c.quietSSH()
	there, err := c.there()
	if err != nil {
		return CloneRelease{}, err
	}
	if !there {
		if err := c.make(); err != nil {
			return CloneRelease{}, err
		}
	}
	if err := c.whole(); err != nil {
		return CloneRelease{}, err
	}
	if err := c.sameOrigin(); err != nil {
		return CloneRelease{}, err
	}
	if there {
		if out := c.run(cloneNetWait, "--git-dir="+c.dir, "fetch", "--quiet", "--no-tags", "--prune", "origin", "+"+cloneHead+":"+cloneHead); out.Err != nil || out.Exit != 0 {
			return CloneRelease{}, c.failed("fetching main from "+base.ShownName(c.upstream), out)
		}
	}
	if err := c.usable(); err != nil {
		return CloneRelease{}, err
	}
	theirs := s.Theirs
	if theirs == "" {
		theirs = cloneHead
	}
	out := CloneRelease{Dir: c.dir, Refs: map[string]string{}}
	if out.Theirs, err = c.ref(theirs); err != nil {
		return CloneRelease{}, err
	}
	for _, r := range s.Refs {
		if r == "" || out.Refs[r] != "" {
			continue
		}
		if out.Refs[r], err = c.ref(r); err != nil {
			return CloneRelease{}, err
		}
	}
	return out, nil
}

// CloneFind is the project's private clone as it stands: nothing is fetched and nothing is made. Not
// present: the project has none yet.
func CloneFind(w base.World, project string) (dir string, present bool, err error) {
	return cloneFind(w, Proj{}, project)
}

// cloneFind is CloneFind for a command that may have the project open already.
func cloneFind(w base.World, had Proj, project string) (dir string, present bool, err error) {
	w, end := cloneStarted(w)
	defer func() {
		if err = end(err); err != nil {
			dir, present = "", false
		}
	}()
	c, err := cloneAt(w, had, project)
	if err != nil {
		return "", false, err
	}
	there, err := c.there()
	if err != nil || !there {
		return "", false, err
	}
	if err := c.whole(); err != nil {
		return "", false, err
	}
	if err := c.usable(); err != nil {
		return "", false, err
	}
	return c.dir, true, nil
}
