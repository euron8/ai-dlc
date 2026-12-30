package release

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"ai-dlc/internal/base"
)

// The release steps' own state: a directory for each release under the release home, one value a file, and
// the record of the window. Nothing of it is in a project.

// The files of a release's directory.
const (
	leadStampFile   = "stamp"
	leadPushRC      = "push.rc"
	leadPushLog     = "push.log"
	leadHomeEnv     = "AI_DLC_RELEASE_HOME"
	leadWindowFile  = ".window"
	leadRetries     = 5
	leadRetryPause  = 2 * time.Second
	leadGateMarker  = "ai-dlc-gate-held."
	leadTimeForm    = "2006-01-02 15:04:05 MST"
	leadUpdatesFile = "handoff-line34-updates"
)

// leadDesk is where a step works: the main checkout, the common git directory and the release home. Both git places are asked
// once for the step and kept, by the exit function of an opening too. A receipt, a hook or a git worktree command ends that
// answer when it moves the repository; the next git at Main, or the next look into Common, then fails, and the step ends with
// that error or the exit function says that the checkout may not be back. A repository put in the same place is not seen. A file
// of a commit that this step has read already is answered without git.
type leadDesk struct {
	W      base.World
	Verb   string
	Main   commitFiles // the main checkout, and the files of commits this step has read
	Common string
	Home   string
}

// leadRelease is one stamped release.
type leadRelease struct {
	Dir                          string
	Tree                         leadRepo // its worktree
	Branch, Base, Version, Stamp string
	Object                       string            // the stamp's tree
	Ways                         map[string]string // while it is built: a path members change, and the merge attribute, not the plain one, it had when a member was picked
}

// leadOpen finds them. The main checkout is the first worktree git lists, whichever one the caller stands
// in.
func leadOpen(w base.World, verb string) (*leadDesk, error) {
	out, err := leadRepo{w, w.Root}.want("worktree", "list", "--porcelain", "-z")
	if err != nil {
		return nil, err
	}
	first := strings.SplitN(string(out), "\x00\x00", 2)[0]
	var main string
	for _, f := range strings.Split(first, "\x00") {
		if p, ok := strings.CutPrefix(f, "worktree "); ok {
			main = p
		}
		if f == "bare" {
			return nil, fmt.Errorf("the first worktree of %s is a bare repository, so there is no main checkout", w.Root)
		}
	}
	if st, err := w.FS.Stat(main); main == "" || err != nil || !st.IsDir {
		return nil, fmt.Errorf("the main checkout cannot be found from %s", w.Root)
	}
	d := &leadDesk{W: w, Verb: verb, Main: commitFiles{leadRepo: leadRepo{w, main}}}
	if d.Common, err = d.Main.line("rev-parse", "--path-format=absolute", "--git-common-dir"); err != nil {
		return nil, err
	}
	if d.Home = w.Env(leadHomeEnv); d.Home == "" {
		h := w.Env("HOME")
		if h == "" {
			return nil, fmt.Errorf("neither %s nor HOME is set, so there is no release home", leadHomeEnv)
		}
		d.Home = h + "/.cache/ai-dlc/releases"
	}
	if d.Home[0] != '/' {
		return nil, fmt.Errorf("the release home '%s' is not an absolute path", d.Home)
	}
	if base.ShownName(d.Home) != d.Home { // it stands in the push line, which is printed to be run
		return nil, fmt.Errorf("the release home %s holds a character that is not printed as it is", d.Home)
	}
	if err := w.FS.Mkdir(d.Home, 0o755); err != nil {
		return nil, fmt.Errorf("the release home cannot be made: %v", err)
	}
	return d, nil
}

func (d *leadDesk) say(format string, a ...any) {
	fmt.Fprintf(d.W.Stdout, "%s: %s\n", d.Verb, base.ShownName(fmt.Sprintf(format, a...)))
}
func (d *leadDesk) note(text string) { d.say("read: %s", text) }

// leadStep runs a step: it opens the desk, and turns a refusal into exit 1 with its row and any other
// error into exit 2.
func leadStep(w base.World, verb string, run func(d *leadDesk) (map[string]string, error)) base.Result {
	if w.Layout != base.Distribution {
		return claimCannot(w, verb, claimOutside, "the release steps run in the AI/DLC repository only; nothing was written")
	}
	d, err := leadOpen(w, verb)
	var values map[string]string
	if err == nil {
		values, err = run(d)
	}
	if err == nil {
		if values == nil {
			values = map[string]string{}
		}
		values["outcome"] = ""
		return base.Result{Values: values}
	}
	var no *leadRefusal
	if !errors.As(err, &no) {
		return claimCannot(w, verb, "", "cannot run: %v", err)
	}
	for _, l := range no.Detail {
		fmt.Fprintf(w.Stderr, "  | %s\n", base.ShownName(l))
	}
	fmt.Fprintf(w.Stderr, "%s: REFUSED %s: %s\n", verb, no.Row, base.ShownName(no.What))
	if no.Read != "" {
		fmt.Fprintf(w.Stderr, "%s:   read: %s\n", verb, base.ShownName(no.Read))
	}
	if no.Fix != "" {
		fmt.Fprintf(w.Stderr, "%s:   remedy: %s\n", verb, base.ShownName(no.Fix))
	}
	if values == nil {
		values = map[string]string{}
	}
	values["outcome"] = no.Row
	return base.Result{Exit: 1, Values: values}
}

// read reads a file that may not be there, a path the caller typed among them; anything else that keeps it from being read is an error.
func (d *leadDesk) read(path string) (leadFile, error) { return leadRead(path, d.W.FS.ReadFile) }

// readPlain is read for a name that a listing gave, or one inside a listed directory: a pipe there is an error and is never opened.
func (d *leadDesk) readPlain(path string) (leadFile, error) {
	return leadRead(path, func(p string) ([]byte, error) { return base.ReadPlain(d.W.FS, p) })
}

func leadRead(path string, from func(path string) ([]byte, error)) (leadFile, error) {
	b, err := from(path)
	if err != nil {
		if base.NothingThere(err) {
			return leadFile{}, nil
		}
		return leadFile{}, fmt.Errorf("%s cannot be read: %v", path, err)
	}
	return leadFile{b, true}, nil
}

// first is the first line of a file in a release's directory, "" when the file is not there.
func (d *leadDesk) first(path string) (string, error) {
	f, err := d.readPlain(path)
	line, _, _ := strings.Cut(string(f.Data), "\n")
	return line, err
}

func (d *leadDesk) write(path, text string) error {
	if err := d.W.FS.WriteFile(path, []byte(text), 0o644); err != nil {
		return fmt.Errorf("%s cannot be written: %v", path, err)
	}
	return nil
}

func (d *leadDesk) remove(dir string, names ...string) error {
	for _, n := range names {
		if err := d.W.FS.Remove(dir + "/" + n); err != nil {
			return fmt.Errorf("%s/%s cannot be removed: %v", dir, n, err)
		}
	}
	return nil
}

func (d *leadDesk) there(path string) (bool, error) {
	_, err := d.W.FS.Lstat(path)
	if err != nil && base.NothingThere(err) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("%s cannot be read: %v", path, err)
	}
	return true, nil
}

// leadHeld is one directory of the release home that holds a stamp.
type leadHeld struct {
	Name, Branch, Stamp string
	Void                bool
	Object              bool // this repository holds the stamp; not asked of a void one
	Tree                bool // its worktree is there
}

// held lists them, in name order.
func (d *leadDesk) held() ([]leadHeld, error) {
	names, err := d.W.FS.ReadDir(d.Home)
	if err != nil {
		return nil, fmt.Errorf("the release home cannot be listed: %v", err)
	}
	sort.Strings(names)
	var out []leadHeld
	for _, n := range names {
		if n[0] == '.' {
			continue
		}
		dir := d.Home + "/" + n
		f, err := d.readPlain(dir + "/" + leadStampFile)
		if err != nil {
			return nil, err
		}
		if !f.Has {
			continue
		}
		h := leadHeld{Name: n, Void: strings.Contains(n, leadVoidMark)}
		h.Stamp, _, _ = strings.Cut(string(f.Data), "\n")
		if h.Branch, err = d.first(dir + "/branch"); err != nil {
			return nil, err
		}
		if !h.Void && claimObjectNameRe.MatchString(h.Stamp) { // no step asks it of a void one
			if _, h.Object, err = d.Main.commit(h.Stamp); err != nil {
				return nil, err
			}
		}
		if h.Tree, err = d.there(dir + "/tree"); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, nil
}

// taken is the stamped release that holds a name, nil when none does; the release in the directory own is
// passed over. Two names that differ in the case of letters a to z alone are one name: a branch and a directory are files,
// and a disk may hold them as one. Beside that the disk is asked.
func (d *leadDesk) taken(all []leadHeld, name, own string) (*leadHeld, error) {
	at, err := d.there(d.Home + "/" + name)
	if err != nil {
		return nil, err
	}
	for i, h := range all {
		dir := d.Home + "/" + h.Name
		if h.Void || dir == own {
			continue
		}
		same := base.LowerASCII(h.Name) == base.LowerASCII(name) || base.LowerASCII(h.Branch) == base.LowerASCII(name)
		if !same && at {
			if same, err = d.W.FS.SameFile(dir, d.Home+"/"+name); err != nil {
				return nil, err
			}
		}
		if same {
			return &all[i], nil
		}
	}
	return nil, nil
}

// leadPick chooses the release a step works on: the one named, else the only one that holds a worktree.
func leadPick(all []leadHeld, want string) (leadHeld, error) {
	var hit []leadHeld
	var names []string
	for _, h := range all {
		if h.Void {
			continue
		}
		if h.Object {
			names = append(names, h.Branch)
		}
		if want != "" && (h.Name == want || h.Branch == want) || want == "" && h.Object && h.Tree {
			hit = append(hit, h)
		}
	}
	if len(hit) == 1 {
		return hit[0], nil
	}
	list := "none"
	if len(names) > 0 {
		list = strings.Join(names, " ")
	}
	if want != "" {
		return leadHeld{}, fmt.Errorf("%d releases answer to --release %s; stamped: %s", len(hit), want, list)
	}
	return leadHeld{}, fmt.Errorf("%d releases hold a worktree, so --release <branch> is needed; stamped: %s", len(hit), list)
}

// release reads the state of one release that held lists.
func (d *leadDesk) release(h leadHeld) (*leadRelease, error) {
	r := &leadRelease{Dir: d.Home + "/" + h.Name}
	r.Tree = leadRepo{d.W, r.Dir + "/tree"}
	for _, f := range []struct {
		to   *string
		name string
	}{{&r.Branch, "branch"}, {&r.Base, "base"}, {&r.Version, "version"}, {&r.Stamp, leadStampFile}} {
		v, err := d.first(r.Dir + "/" + f.name)
		if err != nil {
			return nil, err
		}
		*f.to = v
	}
	if !claimObjectNameRe.MatchString(r.Base) || !claimObjectNameRe.MatchString(r.Stamp) || leadBranchWrong(r.Branch) != "" {
		return nil, fmt.Errorf("the state in %s does not name a branch, a base and a stamp", r.Dir)
	}
	here := h.Object && h.Stamp == r.Stamp // held asked git about this very stamp
	var err error
	if !here {
		if _, here, err = d.Main.commit(r.Stamp); err != nil {
			return nil, err
		}
	}
	if !here {
		return nil, fmt.Errorf("the state in %s names the stamp %s, which this repository does not hold", r.Dir, r.Stamp)
	}
	r.Object, err = d.Main.line("rev-parse", "--verify", r.Stamp+"^{tree}")
	return r, err
}

func (d *leadDesk) choose(want string) (*leadRelease, error) {
	all, err := d.held()
	if err != nil {
		return nil, err
	}
	h, err := leadPick(all, want)
	if err != nil {
		return nil, err
	}
	return d.release(h)
}

// remote reads what origin holds now.
func (d *leadDesk) remote(branch string) (leadRemote, error) {
	b, err := d.Main.want("ls-remote", "origin", claimLocalMain, "refs/heads/"+branch, "refs/heads/"+leadAbsentBranch)
	if err != nil {
		return leadRemote{}, fmt.Errorf("origin cannot be read: %v", err)
	}
	return leadRemoteRefs(b, branch)
}

// fetchMain brings origin's main here, and sees that it brought the commit named.
func (d *leadDesk) fetchMain(sha string) error {
	for n := 1; ; n++ {
		out := d.Main.git("fetch", "-q", "origin", "main")
		if out.Err == nil && out.Exit == 0 {
			if _, ok, err := d.Main.commit(sha); err != nil {
				return err
			} else if ok {
				return nil
			}
		}
		d.note(fmt.Sprintf("fetch %d of %d did not bring %s", n, leadRetries, sha))
		if n == leadRetries {
			return fmt.Errorf("origin/main (%s) cannot be fetched; run the same command again", sha)
		}
		d.W.Sleep(leadRetryPause)
	}
}

// unclean says what keeps a work tree from being clean, "" when nothing does.
func (r leadRepo) unclean() (string, error) {
	paths, err := r.changes()
	if err != nil || len(paths) == 0 {
		return "", err
	}
	return r.Dir + " is not clean: " + paths[0], nil
}

func (r leadRepo) changes() ([]string, error) {
	return r.lines("--no-optional-locks", "status", "--porcelain", "--untracked-files=normal")
}

// astray says why a release's worktree is not its stamp, "" when it is. A restack that moves the stamp takes the worktree
// off it for a while, under the lock, so a worktree that is off its stamp is looked at again there: a step beside such
// a restack is refused (W1) and is not told to put the worktree back. A step that holds the lock calls offStamp.
func (d *leadDesk) astray(r *leadRelease) (why string, err error) {
	if why, err = d.offStamp(r); err != nil || why == "" {
		return why, err
	}
	err = d.underWindowLock(func() error {
		if err := d.changed(r); err != nil {
			return err
		}
		why, err = d.offStamp(r)
		return err
	})
	return why, err
}

// offStamp is that look, made once.
func (d *leadDesk) offStamp(r *leadRelease) (string, error) {
	if ok, err := d.isWorktree(r.Tree.Dir); err != nil {
		return "", err
	} else if !ok {
		return "the release's worktree " + r.Tree.Dir + " is gone or is no worktree of this repository", nil
	}
	h, ok, err := r.Tree.commit("HEAD")
	if err != nil {
		return "", err
	}
	if !ok {
		return "", fmt.Errorf("HEAD of %s cannot be read", r.Tree.Dir)
	}
	if h != r.Stamp {
		return fmt.Sprintf("HEAD of %s is %s, not the stamp %s", r.Tree.Dir, h, r.Stamp), nil
	}
	return r.Tree.unclean()
}

// isWorktree says whether a directory is the top of a linked worktree of this repository, and no link to
// one. One that is there and is not is an answer of no, so nothing is ever cleaned or removed in it.
func (d *leadDesk) isWorktree(dir string) (bool, error) {
	for _, p := range []string{dir, dir + "/.git"} {
		st, err := d.W.FS.Lstat(p)
		if err != nil {
			if base.NothingThere(err) {
				return false, nil
			}
			return false, fmt.Errorf("%s cannot be read: %v", dir, err)
		}
		if st.IsLink || p == dir && !st.IsDir || p != dir && !st.IsRegular {
			return false, nil
		}
	}
	r := leadRepo{d.W, dir}
	common, err := r.line("rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return false, err
	}
	if same, err := d.W.FS.SameFile(common, d.Common); err != nil || !same {
		return false, err
	}
	return true, r.top()
}

// dropUnfinished removes the worktree of a stamp that was never finished: it holds only what this program
// built. A directory with a stamp, or one that is no worktree, is left alone.
func (d *leadDesk) dropUnfinished(dir string) error {
	tree := dir + "/tree"
	if ok, err := d.there(dir + "/" + leadStampFile); err != nil {
		return err
	} else if ok {
		return fmt.Errorf("%s belongs to a stamp", dir)
	}
	if st, err := d.W.FS.Lstat(dir); err != nil {
		return err
	} else if st.IsLink {
		return fmt.Errorf("%s is a link; nothing is written or cleaned behind it", dir)
	}
	if ok, err := d.there(tree); err != nil || !ok {
		return err
	}
	if ok, err := d.isWorktree(tree); err != nil {
		return err
	} else if !ok {
		return fmt.Errorf("%s is not a worktree of this repository; it is left as it is", tree)
	}
	r := leadRepo{d.W, tree}
	for _, args := range [][]string{{"reset", "-q", "--hard"}, {"clean", "-fdq"}} {
		if _, err := r.want(args...); err != nil {
			return fmt.Errorf("the unfinished worktree %s cannot be cleaned: %v", tree, err)
		}
	}
	if _, err := d.Main.want("worktree", "remove", tree); err != nil {
		return fmt.Errorf("the unfinished worktree %s cannot be removed: %v", tree, err)
	}
	return nil
}

// window reads the record of the window; nil when none is held.
func (d *leadDesk) window() (*leadWindow, error) {
	f, err := d.read(d.windowPath())
	if err != nil || !f.Has {
		return nil, err
	}
	w, err := leadWindowOf(f.Data)
	if err != nil {
		return nil, fmt.Errorf("the window's record %s cannot be used: %v", d.windowPath(), err)
	}
	return &w, nil
}

func (d *leadDesk) windowPath() string { return d.Home + "/" + leadWindowFile }

// underWindowLock runs a read of that record, and what is done on the strength of it, as one step.
func (d *leadDesk) underWindowLock(f func() error) error { return d.underWindowLockWithin(0, f) }

// leadRecordWait is how long a built stamp waits for the lock: refused, it would be built again, which can take minutes.
const leadRecordWait = 2 * time.Minute

func (d *leadDesk) underWindowLockWithin(wait time.Duration, f func() error) error {
	unlock, err := d.W.Lock(base.LockSpec{Dir: d.windowPath() + ".lock", Wait: wait})
	if err != nil {
		return leadRefuse("W1", "another step is at the window's record", err.Error(), "run the same command again")
	}
	defer unlock()
	return f()
}

// changed stops a step whose release another step moved, renamed or made void since the step read it. It is asked under
// the lock, which a restack and a void hold while they write.
func (d *leadDesk) changed(r *leadRelease) error {
	for _, f := range []struct{ name, was string }{{leadStampFile, r.Stamp}, {"branch", r.Branch}} {
		if is, err := d.first(r.Dir + "/" + f.name); err != nil {
			return err
		} else if is == "" {
			return fmt.Errorf("another step changed the release %s: its %s, %s, is gone; see %s", r.Branch, f.name, f.was, LeadStatusVerb)
		} else if is != f.was {
			return fmt.Errorf("another step changed the release %s: its %s was %s and is %s now; see %s", r.Branch, f.name, f.was, base.ShownName(is), LeadStatusVerb)
		}
	}
	return nil
}

// leadWords takes the option that names a release, and its value, out of a step's words, wherever it stands.
func leadWords(args []string) (want string, rest []string, err error) {
	for i := 0; i < len(args); i++ {
		if args[i] != "--release" {
			rest = append(rest, args[i])
			continue
		}
		if i++; i >= len(args) || args[i] == "" || args[i][0] == '-' {
			return "", nil, fmt.Errorf("--release needs a value")
		}
		if want != "" {
			return "", nil, fmt.Errorf("--release is given twice")
		}
		want = args[i]
	}
	return want, rest, nil
}

// leadChosen is leadStep for a step that works on one release and takes no other word.
func leadChosen(w base.World, verb string, args []string, run func(d *leadDesk, r *leadRelease) (map[string]string, error)) base.Result {
	return leadStep(w, verb, func(d *leadDesk) (map[string]string, error) {
		want, rest, err := leadWords(args)
		if err != nil {
			return nil, err
		}
		if len(rest) > 0 {
			return nil, fmt.Errorf("unknown argument %s", rest[0])
		}
		r, err := d.choose(want)
		if err != nil {
			return nil, err
		}
		return run(d, r)
	})
}
