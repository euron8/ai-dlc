package record

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"

	"ai-dlc/internal/base"
)

func init() {
	base.Register(base.Verb{Name: SnapshotRotateVerb, Usage: snapshotRotateUsage, Run: SnapshotRotate})
}

// snapshotRotation is one run: its files as absolute paths, and what git said about the archive.
type snapshotRotation struct {
	w        base.World
	keep     int
	apply    bool
	history  string
	archive  string
	snapshot string // "" when nothing is absorbed
	gitRoot  string // "" outside a git work tree
	ignored  bool   // git ignores the archive
}

// snapshotRotatePlan is what a run found in the files and will do with them.
type snapshotRotatePlan struct {
	noHistory    bool
	old          []byte // the history as read
	mode         uint32
	cut          snapshotRotateCut
	snapshot     []byte // the snapshot as read
	snapshotMode uint32
	hasArchive   bool
}

// SnapshotRotate moves the older part of the snapshot's history into the archive, and with --absorb a stale
// snapshot whole. Without --apply it only says what it would do. The archive is written and staged before
// anything shrinks, so a stop at any point leaves every line in at least one file.
func SnapshotRotate(w base.World, args []string) base.Result {
	a, bad := snapshotRotateParse(args)
	if bad != "" {
		fmt.Fprintf(w.Stderr, "%s: %s\nusage: %s %s\n", SnapshotRotateVerb, base.ShownName(bad), SnapshotRotateVerb, snapshotRotateUsage)
		return base.Result{Exit: 2}
	}
	r := snapshotRotation{w: w, keep: a.Keep, apply: a.Apply, history: SnapshotHistoryPath(w)}
	// A path the caller names is taken as the system resolves it; one that does not resolve is refused
	// here, before anything is read or written.
	named := func(flag, p string, into *string) bool {
		if p == "" {
			return true
		}
		got, err := namedFile(w, p)
		if err != nil {
			fmt.Fprintf(w.Stderr, "%s: %s names a path that does not resolve: '%s' (%s). Nothing written.\n", SnapshotRotateVerb, flag, base.ShownName(p), base.ShownName(err.Error()))
			return false
		}
		*into = got
		return true
	}
	if !named("the history", a.History, &r.history) {
		return base.Result{Exit: 2}
	}
	r.archive = filepath.Join(filepath.Dir(r.history), filepath.FromSlash(SnapshotArchiveRel))
	if !named("--archive", a.Archive, &r.archive) || !named("--absorb", a.Absorb, &r.snapshot) {
		return base.Result{Exit: 2}
	}
	if a.Absorb != "" {
		if st, err := w.FS.Stat(r.snapshot); err != nil || st.IsDir {
			fmt.Fprintf(w.Stderr, "%s: --absorb names no file: '%s'. Nothing written.\n", SnapshotRotateVerb, base.ShownName(a.Absorb))
			return base.Result{Exit: 2}
		}
	}
	// Which files the paths lead to decides what may be written, so a path that cannot be resolved is refused.
	var stuck error
	physical := func(p string) (got, asked string) {
		got, asked, err := r.physical(p)
		if err != nil && stuck == nil {
			stuck = err
		}
		return got, asked
	}
	dir := filepath.Dir(r.history)
	history, _ := physical(r.history)
	archive, _ := physical(r.archive)
	// The two directories are compared by the names they were asked for: a directory asked for by another name
	// than the history's is not taken as the same one.
	_, inDir := physical(snapshotRotateDirAsked(a.History, r.history))
	absorb, absorbDir := "", inDir
	if r.snapshot != "" {
		absorb, _ = physical(r.snapshot)
		_, absorbDir = physical(snapshotRotateDirAsked(a.Absorb, r.snapshot))
	}
	if stuck != nil {
		fmt.Fprintf(w.Stderr, "%s: a file named cannot be resolved: %s. Nothing written.\n", SnapshotRotateVerb, base.ShownName(stuck.Error()))
		return base.Result{Exit: 2}
	}
	if one, other := snapshotRotateSameFile(history, archive, absorb); one != "" {
		fmt.Fprintf(w.Stderr, "%s: %s names the same file as %s (history %s, archive %s). Nothing written.\n", SnapshotRotateVerb, one, other, base.ShownName(r.history), base.ShownName(r.archive))
		return base.Result{Exit: 2}
	}
	if absorbDir != inDir {
		return r.refuse("--absorb names a file outside the history's directory: %s is not in %s, so the lock beside the history would not cover it. "+
			"Nothing written. Name the snapshot beside the history and re-run.", r.snapshot, dir)
	}
	if err := r.ownGit(); err != nil {
		fmt.Fprintf(w.Stderr, "%s: REFUSED -- %v. Nothing written.\n", SnapshotRotateVerb, err)
		return base.Result{Exit: 2}
	}
	if err := r.askGit(); err != nil {
		return r.refuse("git could not answer about the archive %s: %v. Nothing written. Fix the cause and re-run.", r.archive, err)
	}
	if r.apply && r.isDir(dir) { // no directory: no history and no snapshot, so nothing to lock or write
		unlock, err := w.Lock(SnapshotLockAt(w, filepath.Join(dir, SnapshotName)))
		if err != nil {
			res := r.refuse("could not take the snapshot lock: %v. Nothing written: %s is unchanged. Re-run when the other writer is done.", err, r.history)
			res.Exit, res.Values = 2, map[string]string{SnapshotRefusedKey: SnapshotRefusedLock} // a lock not got is exit 2, as the writer answers it
			return res
		}
		defer unlock()
	}
	p, why := r.read()
	if why != "" {
		return r.refuse("%s Nothing written.", why)
	}
	if !r.apply {
		r.say(p, "would be ", " Re-run with --apply to write.")
		return base.Result{}
	}
	return r.write(p)
}

// snapshotRotateDirAsked is the directory of a file as the caller asked for it, or of the default when none was.
func snapshotRotateDirAsked(asked, file string) string {
	if asked == "" {
		return filepath.Dir(file)
	}
	return dirAsNamed(asked)
}

// physical is a path with every link resolved, and beside it the same with every name as it was asked for; a
// path whose directory does not exist yet is its own. Any other path that cannot be resolved is an error.
func (r snapshotRotation) physical(p string) (got, asked string, err error) {
	got, asked, err = base.PhysicalPathAsked(r.w.FS, r.w.Cwd, p)
	if base.NothingThere(err) {
		return p, p, nil
	}
	return got, asked, err
}

func (r snapshotRotation) isDir(p string) bool {
	st, err := r.w.FS.Stat(p)
	return err == nil && st.IsDir
}

// refuse prints why nothing more is done and answers exit 1.
func (r snapshotRotation) refuse(format string, args ...any) base.Result {
	fmt.Fprintf(r.w.Stderr, "%s: REFUSED -- %s\n", SnapshotRotateVerb, base.ShownName(fmt.Sprintf(format, args...)))
	return base.Result{Exit: 1}
}

// ownGit makes every git of the run answer for the directory it is started in. A caller's GIT_DIR has to be that of
// the work tree askGit will find; where the files are in none, it has to name none.
func (r *snapshotRotation) ownGit() error {
	at, own := "", base.GitWorld(r.w)
	for _, d := range []string{filepath.Dir(r.history), filepath.Dir(r.archive)} {
		if !r.w.EnvSet("GIT_DIR") || !r.isDir(d) {
			continue
		}
		if out := base.Git(own, d, "rev-parse", "--show-toplevel"); out.Err == nil && out.Exit == 0 {
			at = d
			break
		}
		if at == "" {
			at = d
		}
	}
	if at != "" {
		if _, err := base.OwnGitWorld(r.w, at); err != nil {
			return err
		}
	}
	r.w = own
	return nil
}

// askGit finds the work tree, from the history's directory or else the archive's, and whether it ignores the
// archive. An ignored archive is outside what the conservation rule reads, so a move there is a deletion.
func (r *snapshotRotation) askGit() error {
	for _, d := range []string{filepath.Dir(r.history), filepath.Dir(r.archive)} {
		if !r.isDir(d) {
			continue
		}
		out := base.Git(r.w, d, "rev-parse", "--show-toplevel")
		if out.Err != nil {
			return out.Err
		}
		if top := strings.TrimRight(string(out.Stdout), "\n"); out.Exit == 0 && top != "" {
			r.gitRoot = top
			break
		}
	}
	if r.gitRoot == "" {
		return nil
	}
	out := base.Git(r.w, r.gitRoot, "check-ignore", "-q", "--", r.archive)
	if out.Err != nil {
		return out.Err
	}
	if out.Exit > 1 {
		return errors.New("git check-ignore: " + base.TrimSpaceC(string(out.Stderr)))
	}
	r.ignored = out.Exit == 0
	return nil
}

// read reads the files and decides; a non-empty why is a refusal.
func (r snapshotRotation) read() (p snapshotRotatePlan, why string) {
	st, err := r.w.FS.Lstat(r.history)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		p.noHistory = true
	case err != nil:
		return p, fmt.Sprintf("the history cannot be read: %v. Fix the cause and re-run.", err)
	case st.IsLink:
		return p, fmt.Sprintf("the history is a symlink: %s. The new history replaces it by a rename, which would turn the link into a file "+
			"and orphan its target. Name the link's target and re-run.", r.history)
	default:
		if p.old, err = r.w.FS.ReadFile(r.history); err != nil {
			return p, fmt.Sprintf("the history cannot be read: %v. Fix the cause and re-run.", err)
		}
		p.mode = st.Mode
	}
	p.cut = snapshotRotateCutHistory(p.old, r.keep)
	if p.cut.Refuse != "" {
		return p, fmt.Sprintf("'%s' %s, then re-run.", r.history, p.cut.Refuse)
	}
	if r.snapshot != "" {
		st, err := r.w.FS.Stat(r.snapshot)
		if err == nil {
			p.snapshot, err = r.w.FS.ReadFile(r.snapshot)
		}
		if err != nil {
			return p, fmt.Sprintf("the snapshot to absorb cannot be read: %v. Fix the cause and re-run.", err)
		}
		p.snapshotMode = st.Mode
	}
	if st, err := r.w.FS.Stat(r.archive); err == nil {
		if st.IsDir {
			return p, fmt.Sprintf("the archive is a directory: %s. Name a file and re-run.", r.archive)
		}
		p.hasArchive = true
	} else if !errors.Is(err, fs.ErrNotExist) {
		return p, fmt.Sprintf("the archive cannot be read: %v. Fix the cause and re-run.", err)
	}
	if r.ignored && (len(p.cut.Moved) > 0 || r.snapshot != "" || r.apply && p.hasArchive) {
		return p, fmt.Sprintf("the archive path is git-ignored: %s. The conservation rule reads tracked files only, so every line moved there "+
			"would count as destroyed. Un-ignore the path, or pass --archive with one that is tracked, and re-run.", r.archive)
	}
	return p, ""
}

// say prints the one line of a run: what moved and what the absorb did. would is "would be " in a report.
func (r snapshotRotation) say(p snapshotRotatePlan, would, tail string) {
	line := ""
	c := p.cut
	switch {
	case p.noHistory:
		line = fmt.Sprintf("no history at '%s' -- nothing to rotate;", base.ShownName(r.history))
	case len(c.Moved) == 0:
		line = fmt.Sprintf("%d entr(ies) present, keeping %d -- nothing to rotate (%d lines stay);", c.Entries, r.keep, snapshotRotateLines(p.old))
	default:
		line = fmt.Sprintf("%d of %d entr(ies), %d of %d lines (%d bytes) %smoved, %d preamble + %d live lines stay;", c.MovedEntries, c.Entries,
			snapshotRotateLines(c.Moved), snapshotRotateLines(p.old), len(c.Moved), would, c.Preamble, snapshotRotateLines(c.Kept)-c.Preamble)
	}
	switch {
	case r.snapshot == "":
	case len(p.snapshot) == 0:
		line += fmt.Sprintf(" %s is already empty, nothing to absorb;", base.ShownName(r.snapshot))
	default:
		line += fmt.Sprintf(" %s (%d lines) %sabsorbed and emptied, never removed;", base.ShownName(r.snapshot), snapshotRotateLines(p.snapshot), would)
	}
	fmt.Fprintf(r.w.Stdout, "%s: %s archive: %s.%s\n", SnapshotRotateVerb, line, base.ShownName(r.archive), tail)
}

// write appends to the archive, stages it, and only then shrinks the history and empties the snapshot.
func (r snapshotRotation) write(p snapshotRotatePlan) base.Result {
	var add []byte
	if len(p.cut.Moved) > 0 {
		add = append(add, snapshotRotateMovedBlock(r.history, p.cut)...)
	}
	if len(p.snapshot) > 0 {
		add = append(add, snapshotRotateAbsorbedBlock(r.snapshot, p.snapshot)...)
	}
	unchanged := r.history
	if r.snapshot != "" {
		unchanged += " and " + r.snapshot
	}
	if len(add) > 0 {
		if err := r.appendArchive(add); err != nil {
			return r.refuse("could not append to the archive %s: %v. Nothing was cut: %s unchanged. "+
				"Make the archive a writable regular file and re-run; the re-run may append a duplicate block, which conserves it.", r.archive, err, unchanged)
		}
	}
	if r.gitRoot != "" && (len(add) > 0 || p.hasArchive) {
		// An archive that is not tracked is outside the conservation rule, so one left unstaged is staged too.
		if out := base.Git(r.w, r.gitRoot, "add", "--", r.archive); out.Err != nil || out.Exit != 0 {
			return r.refuse("could not stage the archive %s (git add failed: %s). Nothing was cut: %s unchanged. "+
				"Fix the cause (an index.lock, a read-only .git) and re-run; the re-run may append a duplicate block, which conserves it.",
				r.archive, snapshotRotateGitWhy(out), unchanged)
		}
	}
	if len(p.cut.Moved) > 0 {
		err := r.same(r.history, p.old)
		if err == nil {
			err = r.w.FS.WriteFile(r.history, p.cut.Kept, p.mode)
		}
		if err != nil {
			return r.refuse("writing the new history failed: %v. %s unchanged, and the archive %s holds the moved lines too, which conserves them. "+
				"Fix the cause and re-run: the re-run appends them to the archive again.", err, unchanged, r.archive)
		}
	}
	if len(p.snapshot) > 0 {
		err := r.same(r.snapshot, p.snapshot)
		if err == nil { // through a link to the file itself, so the link stays one
			var file string
			if file, _, err = r.physical(r.snapshot); err == nil {
				err = r.w.FS.WriteFile(file, nil, p.snapshotMode)
			}
		}
		if err != nil {
			return r.refuse("%s was appended to the archive %s but is NOT emptied: %v. It still holds all of its content; do not write over it as if it were empty. "+
				"Fix the cause and re-run: the re-run appends it to the archive again (a duplicate block that conserves it), then empties it.", r.snapshot, r.archive, err)
		}
	}
	r.say(p, "", "")
	return base.Result{}
}

// appendArchive appends to the archive in one write, after its heading when it is new or empty, and checks
// that the file grew by that much.
func (r snapshotRotation) appendArchive(add []byte) error {
	if err := r.w.FS.Mkdir(filepath.Dir(r.archive), 0o755); err != nil {
		return err
	}
	st, err := r.w.FS.Stat(r.archive)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if st.Size == 0 {
		add = append([]byte(snapshotRotateArchiveHeading), add...)
	}
	if err := r.w.FS.Append(r.archive, add, 0o644); err != nil {
		return err
	}
	now, err := r.w.FS.Stat(r.archive)
	if err != nil {
		return err
	}
	if now.Size != st.Size+int64(len(add)) {
		return fmt.Errorf("it grew by %d bytes where %d were written", now.Size-st.Size, len(add))
	}
	return nil
}

// same is an error when a file no longer holds what this run read. A writer that takes no lock, or an archive
// that is this file under a name the path test cannot see, is caught here before anything is cut.
func (r snapshotRotation) same(path string, read []byte) error {
	now, err := r.w.FS.ReadFile(path)
	if err != nil {
		return err
	}
	if !bytes.Equal(now, read) {
		return fmt.Errorf("%s changed while this ran", path)
	}
	return nil
}

// snapshotRotateGitWhy is what a failed git command said.
func snapshotRotateGitWhy(out base.Out) string {
	if out.Err != nil {
		return out.Err.Error()
	}
	return base.TrimSpaceC(string(out.Stderr))
}
