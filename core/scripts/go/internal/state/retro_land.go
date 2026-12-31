package state

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// RetroLandVerb checks out main at the merged trunk.
const RetroLandVerb = "retro land"

func init() {
	base.Register(base.Verb{Name: RetroLandVerb, Usage: "(no arguments)", Run: RetroLand})
}

const retroMain = "refs/heads/main"

// RetroLand lands the work tree on main at origin/main. The session's hooks go on writing their files under the
// state directory meanwhile, and a checkout refuses to replace a changed one: each such file is saved below the
// git directory, reset, and put back afterwards with what a hook added, also when a signal that can be caught
// ends the process. A write between the last read of a file and its replacement is lost. A changed file of anyone
// else is never touched.
func RetroLand(w base.World, args []string) base.Result {
	if len(args) != 0 {
		return base.Usage(w, RetroLandVerb)
	}
	w, no := retroOwn(w, RetroLandVerb)
	if no != nil {
		return *no
	}
	l := &retroLanding{}
	fail := func(err error) base.Result { l.restore(w); return retroCannot(w, RetroLandVerb, err) }
	if err := retroTopIsRoot(w); err != nil {
		return fail(err)
	}
	if _, err := retroGit(w, "fetch", "origin", "main"); err != nil {
		return fail(err)
	}
	moving, err := retroMoving(w)
	if err != nil {
		return fail(err)
	}
	inHead, there, err := retroStands(w, moving)
	if err != nil {
		return fail(err)
	}
	if onDisk, _ := retroHold(moving, inHead, there, nil, ""); len(onDisk) > 0 {
		fmt.Fprintln(w.Stdout, "LAND: HARD_BLOCK on-disk — main at origin/main tracks these paths, HEAD does not, and a file is on disk at each; move each aside and re-run the block")
		for _, p := range onDisk {
			fmt.Fprintln(w.Stdout, "ON-DISK "+base.ShownName(p))
		}
		return retroAnswer(1, "on-disk")
	}
	if err := l.aside(w, moving); err != nil {
		l.restore(w)
		fmt.Fprintf(w.Stdout, "LAND: HARD_BLOCK hook-dirt — %v\n", retroSaid(err))
		return fail(err)
	}
	if _, err := retroGit(w, "fetch", "origin", "main"); err != nil {
		return fail(err)
	}
	grew, err := l.grew(w)
	if err != nil {
		return fail(err)
	}
	if len(grew) > 0 {
		l.restore(w)
		fmt.Fprintf(w.Stdout, "LAND: HARD_BLOCK hook-dirt — a hook wrote %s while it was set aside; each file is restored with that write; main was not checked out: re-run `%s`\n", retroShownAll(grew), base.Command(RetroLandVerb))
		return retroAnswer(1, "hook-dirt")
	}
	// Nothing is printed while a file is reset: a reader of the output that went away ends the process at a print.
	why, gitSaid := "", []byte(nil)
	for _, step := range [][]string{{"checkout", "main"}, {"merge", "--ff-only", "origin/main"}} {
		out := base.Git(w, w.Root, step...)
		if out.Err != nil {
			return fail(retroGitError(step, out))
		}
		if out.Exit != 0 {
			why = retroGitError(step, out).Error()
			gitSaid = out.Stderr
			break
		}
	}
	if why == "" {
		if why, err = retroNotLanded(w); err != nil {
			return fail(err)
		}
	}
	l.restore(w)
	if said := strings.TrimRight(string(gitSaid), "\n"); said != "" {
		fmt.Fprintf(w.Stderr, "%s: git: %s\n", RetroLandVerb, base.ShownName(said))
	}
	if why == "" {
		fmt.Fprintln(w.Stdout, "LAND: main at origin/main")
		return retroAnswer(0, "landed")
	}
	elsewhere, err := retroMainElsewhere(w)
	if err != nil {
		return fail(err)
	}
	fmt.Fprintf(w.Stdout, "LAND: HARD_BLOCK — not on main at origin/main; main is checked out in worktree: %s (%s)\n", base.ShownName(elsewhere), base.ShownName(why))
	return retroAnswer(1, "not-on-main")
}

// retroMoving is every path that differs between HEAD and main, where there is one, or origin/main.
func retroMoving(w base.World) ([]string, error) {
	refs := []string{retroTrunk}
	kind, err := retroObjectType(w, retroMain)
	if err != nil {
		return nil, err
	}
	if kind != "" {
		refs = append(refs, retroMain)
	}
	var out []string
	for _, ref := range refs {
		names, err := retroGitNames(w, "diff", "-z", "--name-only", "--no-renames", "HEAD", ref)
		if err != nil {
			return nil, err
		}
		out = append(out, names...)
	}
	return out, nil
}

// retroNotLanded says what HEAD is when it is not branch main at origin/main; "" when it is.
func retroNotLanded(w base.World) (string, error) {
	at, err := retroHeadBranch(w)
	if err != nil {
		return "", err
	}
	if at != "main" {
		return "HEAD is not branch main", nil
	}
	shas, err := retroGitLine(w, "rev-parse", "HEAD", retroTrunk)
	if err != nil {
		return "", err
	}
	if head, trunk, _ := strings.Cut(shas, "\n"); head != trunk {
		return "main is at " + head + ", which origin/main does not hold", nil
	}
	return "", nil
}

// retroMainElsewhere is the other work tree main is checked out in, "none" when there is none.
func retroMainElsewhere(w base.World) (string, error) {
	text, err := retroGit(w, "worktree", "list", "--porcelain")
	if err != nil {
		return "", err
	}
	tree := ""
	for _, l := range retroLines(text) {
		if p, ok := strings.CutPrefix(l, "worktree "); ok {
			tree = p
		} else if l == "branch "+retroMain {
			if same, err := w.FS.SameFile(tree, w.Root); err != nil || !same {
				return tree, nil
			}
		}
	}
	return "none", nil
}

// retroSetAside is one file that is, or is about to be, reset.
type retroSetAside struct {
	path, blob  string // blob: what HEAD held
	same        bool   // the trunk holds what HEAD does
	saved, head []byte
}

// retroLanding is the files set aside. The verb and the exit function both put them back; whichever takes the
// guard first does it, once. No command is run while the guard is held: after a signal the verb's own commands
// never end, and the exit function would wait for one for good.
type retroLanding struct {
	mu     sync.Mutex
	dir    string
	files  []retroSetAside
	closed bool // the putting back has begun: no further file is reset
	done   bool // the files are put back
	unsaid string
}

// aside saves and resets the hook-written files that stand in the checkout's way. When one path in the way is
// not such a file, or could not be put back whole, nothing is set aside: git then refuses the checkout itself.
func (l *retroLanding) aside(w base.World, moving []string) error {
	dirty, err := retroGitNames(w, "diff", "-z", "--name-only", "--no-renames", "HEAD", "--")
	if err != nil {
		return err
	}
	paths := retroInTheWay(dirty, retroSet(moving))
	if len(paths) == 0 {
		return nil
	}
	schema, err := record.StatefileSchemaRead(w)
	if err != nil {
		fmt.Fprintf(w.Stderr, "%s: which files a hook writes is not known, so none is set aside: %v\n", RetroLandVerb, retroSaid(err))
		return nil
	}
	owned := retroHookOwned(schema)
	var files []retroSetAside
	for _, p := range paths {
		if !owned[p] {
			return nil
		}
		st, err := w.FS.Lstat(retroAt(w, p))
		if err != nil || !st.IsRegular {
			return nil
		}
		f := retroSetAside{path: p}
		if f.blob, err = retroBlobAt(w, "HEAD", p); err != nil {
			return err
		}
		trunk, err := retroBlobAt(w, retroTrunk, p)
		if err != nil {
			return err
		}
		if f.blob == "" || trunk == "" {
			return nil
		}
		if f.head, err = retroBlobBytes(w, f.blob); err != nil {
			return err
		}
		if f.saved, err = w.FS.ReadFile(retroAt(w, p)); err != nil {
			return err
		}
		if f.same = trunk == f.blob; !retroMayAside(f.same, f.head, f.saved) {
			return nil
		}
		files = append(files, f)
	}
	// Kept for the whole landing. A hook of the project that moves the git directory, at a reset or the checkout, ends it: the
	// copies then lie where it was, or are made there anew. Nothing reads them back; what is restored is held in memory.
	common, err := record.GitCommonDir(w, w.Root)
	if err != nil {
		return err
	}
	l.dir = common + "/ai-dlc-land-hook-dirt/" + w.Now().UTC().Format("20060102T150405Z") + "-" + strconv.Itoa(w.Pid)
	if err := w.FS.Mkdir(l.dir, 0o755); err != nil {
		return fmt.Errorf("could not create %s; nothing set aside: %w", base.ShownName(l.dir), err)
	}
	// Said before the first reset: a process that is killed outright puts nothing back.
	fmt.Fprintf(w.Stdout, "LAND-HOOK-DIRT: saving %d file(s) a hook writes in %s\n", len(files), base.ShownName(l.dir))
	if w.AtExit != nil {
		w.AtExit(func(x base.World) { l.restore(x) })
		// A signal that came before the registration has run the exit functions already: the verb's Sleep does
		// not return then, and nothing is reset.
		w.Sleep(0)
	}
	for _, f := range files {
		if err := l.set(w, f); err != nil {
			return fmt.Errorf("could not set %s aside into %s: %w", base.ShownName(f.path), base.ShownName(l.dir), err)
		}
	}
	return nil
}

// set saves a file and gives it HEAD's text. The write goes through only when the file still holds the bytes
// that were saved. The guard is held throughout, so that no file is reset after the exit function has put the
// others back.
func (l *retroLanding) set(w base.World, f retroSetAside) error {
	from, to := retroAt(w, f.path), l.dir+"/"+f.path
	st, err := w.FS.Stat(from)
	if err != nil {
		return err
	}
	if err := w.FS.Mkdir(to[:strings.LastIndexByte(to, '/')], 0o755); err != nil {
		return err
	}
	err = l.reset(w, f, func(now []byte) error {
		if !retroMayAside(f.same, f.head, now) {
			return errors.New("a hook rewrote it")
		}
		return w.FS.WriteFile(to, now, st.Mode&0o777)
	})
	if err != nil {
		return err
	}
	// What was staged goes back to HEAD's text too.
	_, err = retroGit(w, "--literal-pathspecs", "reset", "-q", "HEAD", "--", f.path)
	return err
}

// reset puts a file on the list only when it was reset: one that was not is left as it is.
func (l *retroLanding) reset(w base.World, f retroSetAside, save func(now []byte) error) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed {
		return errors.New("the process is ending")
	}
	path := retroAt(w, f.path)
	err := record.RetroRewrite(w, path, f.saved, func(now []byte) ([]byte, error) {
		if err := save(now); err != nil {
			return nil, err
		}
		f.saved = append([]byte{}, now...)
		return f.head, nil
	})
	reset := err == nil
	if err != nil && !bytes.Equal(f.saved, f.head) {
		// A write can fail after the file was replaced.
		now, rerr := w.FS.ReadFile(path)
		reset = rerr == nil && bytes.Equal(now, f.head)
	}
	if reset {
		l.files = append(l.files, f)
	}
	return err
}

// grew is the files that are no longer what HEAD holds: a hook wrote since they were reset.
func (l *retroLanding) grew(w base.World) ([]string, error) {
	var out []string
	for _, f := range l.files {
		now, err := retroGitLine(w, "--literal-pathspecs", "hash-object", "--", f.path)
		if err != nil {
			if there, derr := retroOnDisk(w, retroAt(w, f.path)); derr != nil || there {
				return nil, err
			}
		}
		if now != f.blob {
			out = append(out, f.path)
		}
	}
	return out, nil
}

func retroBlobBytes(w base.World, blob string) ([]byte, error) {
	text, err := retroGit(w, "cat-file", "blob", blob)
	return append([]byte{}, text...), err
}

// restore puts every file back, once, and says of each how once all are back.
func (l *retroLanding) restore(w base.World) {
	l.mu.Lock()
	l.closed = true
	files, done := append([]retroSetAside(nil), l.files...), l.done
	l.mu.Unlock()
	defer l.say(w)
	if done || len(files) == 0 {
		return
	}
	trunk, unknown := make([][]byte, len(files)), make([]error, len(files))
	for i, f := range files {
		blob, err := retroBlobAt(w, "HEAD", f.path)
		if err == nil && blob != "" {
			trunk[i], err = retroBlobBytes(w, blob)
		}
		unknown[i] = err
	}

	l.mu.Lock()
	defer l.mu.Unlock()
	if l.done {
		return
	}
	l.done = true
	var said, notes []string
	for i, f := range files {
		how, note := "", ""
		if unknown[i] != nil {
			how, note = "FAILED", fmt.Sprintf("git does not say what HEAD holds (%v)", retroSaid(unknown[i]))
		} else if h, n, err := retroPutBack(w, f, trunk[i]); err != nil {
			how, note = "FAILED", fmt.Sprintf("the write failed (%v)", retroSaid(err))
		} else {
			how, note = h, n
		}
		said = append(said, base.ShownName(f.path)+" "+how)
		if note != "" {
			notes = append(notes, fmt.Sprintf("LAND-HOOK-DIRT: NOT RESTORED %s — %s, the working copy is saved at %s\n", base.ShownName(f.path), note, base.ShownName(l.dir+"/"+f.path)))
		}
	}
	l.unsaid = strings.Join(notes, "") + fmt.Sprintf("LAND-HOOK-DIRT: set aside in %s: %s\n", base.ShownName(l.dir), strings.Join(said, "; "))
}

// say prints what restore has to say, at least once. The guard is free by then: a print can start the exit
// function, which takes it. After a signal the verb's Sleep does not return, and the exit function says it. The
// text is dropped only once it is printed. A signal before that, or a print that failed, has the exit function say
// it. After a signal between the print and the drop it is said twice.
func (l *retroLanding) say(w base.World) {
	l.mu.Lock()
	text := l.unsaid
	l.mu.Unlock()
	if text == "" {
		return
	}
	w.Sleep(0)
	if _, err := io.WriteString(w.Stdout, text); err != nil {
		return
	}
	l.mu.Lock()
	l.unsaid = ""
	l.mu.Unlock()
}

// errRetroStays ends a write that has become needless.
var errRetroStays = errors.New("the file stays as it is")

func retroPutBack(w base.World, f retroSetAside, trunk []byte) (how, note string, err error) {
	path := retroAt(w, f.path)
	now, found, err := retroRead(w, path)
	if err != nil {
		return "", "", err
	}
	if !found {
		text, write, how, note := retroBack(f.saved, f.head, trunk, nil)
		if write {
			err = retroWrite(w, path, text)
		}
		return how, note, err
	}
	err = record.RetroRewrite(w, path, append([]byte{}, now...), func(now []byte) ([]byte, error) {
		var text []byte
		var write bool
		if text, write, how, note = retroBack(f.saved, f.head, trunk, append([]byte{}, now...)); !write {
			return nil, errRetroStays
		}
		return text, nil
	})
	if errors.Is(err, errRetroStays) {
		err = nil
	}
	return how, note, err
}
