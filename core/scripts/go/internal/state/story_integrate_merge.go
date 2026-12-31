package state

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"strings"
	"sync/atomic"

	"ai-dlc/internal/base"
)

// storyIntegrateMerge is a merge under way: HEAD before it, every name the merge writes or takes away, the names it
// makes that were not in the tree before it, a directory before what is in it, and the directories it puts a file in
// place of, in the same order. leftOut is the names git's index flags as left out of the tree: git writes them for a
// conflict all the same, and tells of no change to them. moves is the submodules it records
// another commit of, moved those the run's merges before it did: git leaves their checkouts where they were. whole
// says that names are all of the merge's, and git's index tells of no other.
type storyIntegrateMerge struct {
	head          string
	names, absent []string
	moves, moved  []string
	changes       []storyIntegrateChange
	whole         bool
	dirs          []storyIntegrateDir
	leftOut       map[string]bool
}

type storyIntegrateDir struct {
	name string
	mode uint32
}

// merges merges every story branch that is not in HEAD yet.
func (r *storyIntegrateRun) merges() error {
	var under atomic.Pointer[storyIntegrateMerge] // read by the exit function, on another goroutine after a signal
	var taken atomic.Pointer[storyIntegrateCopyOut]
	r.w.AtExit(func(w base.World) {
		if under.Load() == nil && taken.Load() == nil {
			return
		}
		// Asked again: merges and other processes ran since. In a tree that is gone git would answer for the one above it.
		if top, exit, err := storyIntegrateGit(w, r.top, "rev-parse", "--show-toplevel"); err != nil || exit != 0 || top != r.top {
			fmt.Fprintf(w.Stderr, "%s: the merge under way was not undone: %s is no longer the top of a git tree\n", StoryIntegrateVerb, base.ShownName(r.top))
			return
		}
		if under.Load() == nil {
			// only the record's copy is out
		} else if left, err := storyIntegrateUndo(w, r.top, &under); err != nil {
			fmt.Fprintf(w.Stderr, "%s: the merge under way was not undone: %v\n", StoryIntegrateVerb, base.ShownName(err.Error()))
		} else if left != nil {
			fmt.Fprintf(w.Stderr, "%s: after the merge under way was undone, %v\n", StoryIntegrateVerb, base.ShownName(left.Error()))
		}
		if err := r.giveBack(w, &taken); err != nil {
			fmt.Fprintf(w.Stderr, "%s: %v\n", StoryIntegrateVerb, base.ShownName(err.Error()))
		}
	})
	var moved []string
	for _, b := range r.a.Branches {
		sha, err := r.commit(b)
		if err != nil {
			return err
		}
		if sha == "" {
			r.finding(StoryIntegrateNoRef + " " + base.ShownName(b))
			continue
		}
		if in, err := r.inHead(b, sha); err != nil {
			return err
		} else if in {
			r.note(StoryIntegrateAncestor + " " + b)
			continue
		}
		merged, err := false, r.takeOut(b, sha, moved, &taken)
		if err == nil {
			merged, err = r.mergeOne(b, sha, &under, &moved)
		}
		if !merged {
			head := ""
			if t := taken.Load(); t != nil {
				head = t.head
			}
			if back := r.giveBack(r.w, &taken); back != nil {
				return errors.Join(err, back)
			}
			if head != "" {
				r.head = head
			}
		}
		if err != nil {
			return err
		}
		taken.Store(nil)
		r.moved = moved
	}
	if r.a.Base == "" {
		return nil
	}
	if now, err := r.commit(r.a.Base); err != nil {
		return err
	} else if now != r.base {
		return fmt.Errorf("--base %s named %s before the merges and names another commit now; give the sprint's base as a commit", r.a.Base, r.base)
	}
	return nil
}

// mergeOne merges one branch. merged is false, with no error, for one that is left out with a finding.
func (r *storyIntegrateRun) mergeOne(b, sha string, under *atomic.Pointer[storyIntegrateMerge], moved *[]string) (merged bool, err error) {
	m, inWay, err := r.look(b, r.head, sha)
	if err != nil {
		return false, err
	}
	if inWay != "" { // git writes over an ignored file without a word
		why := "git does not track it"
		if m.leftOut[inWay] {
			why = "git's index flags it as left out of the tree"
		}
		fmt.Fprintf(r.w.Stderr, "%s: %s was not merged: %s is in the merge's way and %s\n", StoryIntegrateVerb, b, base.ShownName(inWay), why)
		r.finding(StoryIntegrateConflict + " " + b)
		return false, nil
	}
	m.moved = *moved
	if left := storyIntegrateSettled(r.w, r.top, m.moved); left != nil { // something wrote to it since the last look
		return false, fmt.Errorf("before the merge of %s, %w", b, left)
	}
	if err := r.still(); err != nil {
		return false, fmt.Errorf("before the merge of %s, %w", b, err)
	}
	under.Store(&m)
	// --commit: the repository's configuration may ask for merges that stop before the commit.
	out := base.Git(r.w, r.top, "merge", "--commit", "--no-ff", "--no-edit", "-m", "Merge "+b+" into sprint branch", sha)
	if out.Err == nil && out.Exit == 0 {
		if err := r.landed(b, sha); err != nil {
			left, undo := storyIntegrateUndo(r.w, r.top, under)
			if undo != nil {
				return false, fmt.Errorf("%w; it was not undone: %w", err, undo)
			}
			if left != nil {
				return false, fmt.Errorf("%w; after it was undone, %w", err, left)
			}
			return false, err
		}
		under.Store(nil)
		*moved = slices.Concat(*moved, m.moves)
		r.note(StoryIntegrateMerged + " " + b)
		if r.head, err = r.commit("HEAD"); err != nil { // the merge moved it
			return false, err
		}
		return true, nil
	}
	// Without a refresh: git would note as unchanged a file that only the story's attributes make read as HEAD's.
	files, err := r.must("-c", "diff.autoRefreshIndex=false", "diff", "--name-only", "--diff-filter=U")
	if err != nil {
		return false, err
	}
	stopped, err := r.stopped(out)
	if err != nil {
		return false, err
	}
	if stopped {
		under.Store(nil) // what the merge did not write is not put back, whatever comes next
		if m, err = r.wrote(b, m); err != nil {
			return false, fmt.Errorf("git did not end the merge of %s, and what it wrote cannot be told: %w", b, err)
		}
		under.Store(&m)
	}
	left, err := storyIntegrateUndo(r.w, r.top, under)
	if err != nil {
		return false, fmt.Errorf("the merge of %s failed and was not undone: %w", b, err)
	}
	if left != nil { // not the merge's: the next merge would start on it
		return false, fmt.Errorf("after the merge of %s failed and was undone, %w", b, left)
	}
	if out.Err != nil {
		return false, fmt.Errorf("git merge did not run: %w", out.Err)
	}
	if out.Exit > 2 { // 1: a conflict or a hook, 2: a file it could not write; git died with any other
		return false, fmt.Errorf("git merge %s ended with exit %d and was undone: %s", b, out.Exit, strings.TrimRight(string(out.Stderr), "\n"))
	}
	line := StoryIntegrateConflict + " " + b
	if files != "" {
		for _, f := range storyIntegrateLines(files) {
			line += " " + base.ShownName(f)
		}
	} else { // no file is in conflict: git's own words are the only account of it
		fmt.Fprintf(r.w.Stderr, "%s: git merge %s: %s\n", StoryIntegrateVerb, b, base.ShownName(strings.TrimRight(string(out.Stdout)+string(out.Stderr), "\n")))
	}
	r.finding(line)
	return false, nil
}

// still is an error when HEAD is no longer where the run left it. It is asked directly before each merge: another process
// can have switched the branch or committed, and --onto was judged before the first merge.
func (r *storyIntegrateRun) still() error {
	ref, _, err := storyIntegrateAsk(r.w, r.top, "symbolic-ref", "--quiet", "HEAD")
	if err != nil {
		return err
	}
	head, err := r.commit("HEAD")
	if err != nil {
		return err
	}
	was, is := strings.TrimPrefix(r.onRef, "refs/heads/"), strings.TrimPrefix(ref, "refs/heads/")
	if ref != r.onRef {
		return fmt.Errorf("HEAD moved: it was %s and is %s; check out %s and run again", cmp.Or(was, "detached"), cmp.Or(is, "detached"), cmp.Or(was, r.head))
	}
	if head != r.head {
		return fmt.Errorf("HEAD moved: %s was at %s and is at %s, which this run did not make; look at what was committed there, then run again", cmp.Or(was, "a detached HEAD"), r.head, head)
	}
	return nil
}

// inHead says whether HEAD holds a branch's commit.
func (r *storyIntegrateRun) inHead(branch, sha string) (bool, error) {
	_, exit, err := storyIntegrateGit(r.w, r.top, "merge-base", "--is-ancestor", sha, "HEAD")
	if err == nil && exit != 0 && exit != 1 {
		err = fmt.Errorf("git cannot tell whether %s is in HEAD (exit %d)", branch, exit)
	}
	return exit == 0, err
}

// stopped says whether git merge ended before it wrote its index: it exits 2, not merging, when a file is in its
// way, with nothing written, and when it cannot write one, with others written.
func (r *storyIntegrateRun) stopped(out base.Out) (bool, error) {
	if out.Err != nil || out.Exit != 2 {
		return false, nil
	}
	merging, err := storyIntegrateMerging(r.w, r.top)
	return !merging, err
}

// wrote is what a merge that stopped so did write: the files and links git would store as what it would write, and
// those it would take away that are gone. One that holds anything else can be someone else's, and is told of where git
// tracks none.
func (r *storyIntegrateRun) wrote(branch string, m storyIntegrateMerge) (storyIntegrateMerge, error) {
	var names, files []string
	blobs := map[string]string{} // by file, what it would hold
	for _, c := range m.changes {
		st, there, err := storyIntegrateThere(r.w.FS.Lstat, r.top+"/"+c.Path)
		switch {
		case err != nil:
			return m, err
		case c.Status == 'D':
			if !there {
				names = append(names, c.Path)
			}
		case there && !st.IsDir:
			files, blobs[c.Path] = append(files, c.Path), c.Blob
		}
	}
	holds, err := r.stored(files)
	if err != nil {
		return m, err
	}
	for _, f := range files {
		if holds[f] == blobs[f] {
			names = append(names, f)
		} else if slices.Contains(m.absent, f) {
			fmt.Fprintf(r.w.Stderr, "%s: %s is left as it is: it is not what the merge of %s would write there\n", StoryIntegrateVerb, base.ShownName(f), branch)
		}
	}
	m.names, m.whole = names, true
	var dirs []storyIntegrateDir
	for _, d := range m.dirs {
		st, there, err := storyIntegrateThere(r.w.FS.Lstat, r.top+"/"+d.name)
		if err != nil {
			return m, err
		}
		if !there || st.IsDir || slices.Contains(names, d.name) {
			dirs = append(dirs, d)
		}
	}
	m.dirs = dirs
	var absent []string
	for _, name := range m.absent {
		st, there, err := storyIntegrateThere(r.w.FS.Lstat, r.top+"/"+name)
		if err != nil {
			return m, err
		}
		if there && (st.IsDir || slices.Contains(names, name)) {
			absent = append(absent, name)
		}
	}
	m.absent = absent
	return m, nil
}

// stored is, for each file and link, the object git would store it as, "" for what git stores none of.
func (r *storyIntegrateRun) stored(files []string) (map[string]string, error) {
	is := map[string]string{}
	hash := func(stdin string, args ...string) ([]string, error) {
		out := r.w.Run(base.Cmd{Dir: r.top, Stdin: []byte(stdin), Argv: append([]string{"git", "hash-object"}, args...)})
		if out.Err != nil || out.Exit != 0 {
			return nil, fmt.Errorf("git hash-object: exit %d: %v %s", out.Exit, out.Err, strings.TrimRight(string(out.Stderr), "\n"))
		}
		return storyIntegrateLines(string(out.Stdout)), nil
	}
	var plain []string
	for _, f := range files {
		st, err := r.w.FS.Lstat(r.top + "/" + f)
		if err != nil {
			return nil, err
		}
		var has []string
		switch {
		case st.IsLink:
			to, err := r.w.FS.Readlink(r.top + "/" + f)
			if err != nil {
				return nil, err
			}
			has, err = hash(to, "--stdin")
			if err != nil {
				return nil, err
			}
		case !st.IsRegular:
			continue
		case strings.Contains(f, "\n") || strings.HasPrefix(f, "\""): // git reads a name a line
			if has, err = hash("", "--", f); err != nil {
				return nil, err
			}
		default:
			plain = append(plain, f)
			continue
		}
		if len(has) == 1 {
			is[f] = has[0]
		}
	}
	if len(plain) > 0 {
		has, err := hash(strings.Join(plain, "\n")+"\n", "--stdin-paths")
		if err != nil {
			return nil, err
		}
		if len(has) != len(plain) {
			return nil, fmt.Errorf("git hash-object told of %d files, not %d", len(has), len(plain))
		}
		for i, f := range plain {
			is[f] = has[i]
		}
	}
	return is, nil
}

// landed is an error when a merge git reported as done is not in HEAD.
func (r *storyIntegrateRun) landed(branch, sha string) error {
	in, err := r.inHead(branch, sha)
	if err == nil && !in {
		err = fmt.Errorf("git merge %s reported no failure and did not end in a commit of the merge", branch)
	}
	return err
}

// strategy refuses, before a merge, a merge strategy the repository sets: what such a merge writes cannot be told
// before it.
func (r *storyIntegrateRun) strategy() error {
	if len(r.a.Branches) == 0 {
		return nil
	}
	set, exit, err := storyIntegrateGit(r.w, r.top, "config", "-z", "--get-regexp", `^(pull\.twohead|branch\..*\.mergeoptions)$`)
	if err != nil {
		return err
	}
	if exit != 0 && exit != 1 { // 1: nothing is set
		return fmt.Errorf("git cannot read the repository's settings (exit %d)", exit)
	}
	if s := storyIntegrateStrategy(set, r.onRef); s != "" {
		return fmt.Errorf("the repository sets a merge strategy (%s); the names such a merge writes cannot be told before it, so it could not be undone", s)
	}
	return nil
}

// look finds what the merge of a commit will write, before it starts: git makes the merged tree beside the
// working tree, a conflict's files included, and its names are compared with HEAD's. A rename on either side has
// the merge write names neither commit's own changes hold. inWay is a file the merge would write over and git
// does not track, "" for none.
func (r *storyIntegrateRun) look(branch, head, sha string) (m storyIntegrateMerge, inWay string, err error) {
	// HEAD and the commit are named as git merge has them: the names of a conflict's files hold them.
	out := base.Git(r.w, r.top, "merge-tree", "--write-tree", "--name-only", "--no-messages", "HEAD", sha)
	tree, _, _ := strings.Cut(string(out.Stdout), "\n")
	if out.Err != nil {
		return m, "", fmt.Errorf("git did not run: %w", out.Err)
	}
	if out.Exit != 0 && out.Exit != 1 || !storyIntegrateSha(tree) { // 1: a conflict
		return m, "", fmt.Errorf("git cannot tell what the merge of %s would write (exit %d): %s", branch, out.Exit, strings.TrimRight(string(out.Stderr), "\n"))
	}
	raw, err := r.must("diff-tree", "-r", "-z", "--raw", "--no-renames", head, tree, "--")
	if err != nil {
		return m, "", err
	}
	changes, ok := storyIntegrateChanges(raw)
	if !ok {
		return m, "", fmt.Errorf("git's list of what the merge of %s would write cannot be read", branch)
	}
	listed, err := r.must("ls-files", "-t", "-z")
	if err != nil {
		return m, "", err
	}
	m = storyIntegrateMerge{head: head, changes: changes, leftOut: storyIntegrateLeftOut(listed)}
	gone := map[string]bool{} // what HEAD holds and the merge takes away
	for _, c := range changes {
		m.names = append(m.names, c.Path)
		if c.New == storyIntegrateModule {
			m.moves = append(m.moves, c.Path)
		}
		if c.Status == 'D' {
			gone[c.Path] = true
		}
	}
	holds := map[string]bool{} // for each name looked at: whether something can be under it
	for _, c := range changes {
		if c.replacesModule() { // git empties the directory for it, whatever the caller has there
			st, there, err := storyIntegrateThere(r.w.FS.Lstat, r.top+"/"+c.Path)
			if err != nil {
				return m, "", err
			}
			if there && st.IsDir {
				if inWay, err := r.inside(&m, c.Path, st, nil); err != nil || inWay != "" {
					return m, inWay, err
				}
			}
		}
		if m.leftOut[c.Path] {
			if _, there, err := storyIntegrateThere(r.w.FS.Lstat, r.top+"/"+c.Path); err != nil || there {
				return m, c.Path, err
			}
		} else if c.Status != 'A' {
			continue
		}
		under := true
		for _, name := range storyIntegratePrefixes(c.Path) {
			if known, seen := holds[name]; seen {
				under = known
				continue
			}
			var st base.Info
			there := false
			if under {
				if st, there, err = storyIntegrateThere(r.w.FS.Lstat, r.top+"/"+name); err != nil {
					return m, "", err
				}
			}
			under = there && st.IsDir
			holds[name] = under
			switch {
			case !there:
				m.absent = append(m.absent, name)
			case st.IsDir && name == c.Path && c.New != storyIntegrateModule:
				if inWay, err = r.inside(&m, name, st, gone); err != nil || inWay != "" {
					return m, inWay, err
				}
			case !st.IsDir && !gone[name]:
				if renamed, err := r.renamed(name, gone); err != nil || !renamed {
					return m, name, err
				}
			}
		}
	}
	return m, "", nil
}

// inside records a directory the merge puts a file in place of, and those in it. inWay is a file in it that is
// not HEAD's.
func (r *storyIntegrateRun) inside(m *storyIntegrateMerge, dir string, st base.Info, gone map[string]bool) (inWay string, err error) {
	m.dirs = append(m.dirs, storyIntegrateDir{dir, st.Mode & 0o777})
	names, err := r.w.FS.ReadDir(r.top + "/" + dir)
	if err != nil {
		return "", err
	}
	for _, n := range names {
		name := dir + "/" + n
		st, err := r.w.FS.Lstat(r.top + "/" + name)
		if err != nil {
			return "", err
		}
		if st.IsDir {
			if inWay, err := r.inside(m, name, st, gone); err != nil || inWay != "" {
				return inWay, err
			}
		} else if !gone[name] {
			return name, nil
		}
	}
	return "", nil
}

// renamed says whether a name leads to a file of HEAD's that the merge takes away under another spelling, on a
// file system that takes both spellings for one. Which of the two the disk holds does not matter: a name is a file
// of its own when the disk holds both.
func (r *storyIntegrateRun) renamed(name string, gone map[string]bool) (bool, error) {
	exact, err := r.listed(name)
	if err != nil {
		return false, err
	}
	for g := range gone {
		same, err := r.w.FS.SameFile(r.top+"/"+g, r.top+"/"+name)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return false, err
		}
		if !same { // a name that leads to nothing is no file of the other's
			continue
		}
		if !exact {
			return true, nil
		}
		if both, err := r.listed(g); err != nil || !both {
			return err == nil, err
		}
	}
	return false, nil
}

// listed says whether the disk holds a name in this very spelling.
func (r *storyIntegrateRun) listed(name string) (bool, error) {
	dir := r.top
	for _, over := range storyIntegratePrefixes(name) {
		names, err := r.w.FS.ReadDir(dir)
		if err != nil {
			return false, err
		}
		if !slices.Contains(names, storyIntegrateBase(over)) {
			return false, nil
		}
		dir = r.top + "/" + over
	}
	return true, nil
}

// storyIntegrateRemoveNew takes away what a merge that did not end in a commit wrote under names that were not in
// the tree before it, and makes the directories again that it put a file in place of. A directory that holds
// something else by now stays. Nothing is taken away through a link.
func storyIntegrateRemoveNew(w base.World, top string, m storyIntegrateMerge) error {
	for i := len(m.absent) - 1; i >= 0; i-- { // what is in a directory goes before the directory
		path := top + "/" + m.absent[i]
		st, there, err := storyIntegrateThere(w.FS.Lstat, path)
		if err != nil {
			return err
		}
		if !there {
			continue // the merge did not come to it
		}
		if through, err := storyIntegrateThroughLink(w, top, m.absent[i]); err != nil {
			return err
		} else if through {
			continue
		}
		if st.IsDir {
			if names, err := w.FS.ReadDir(path); err != nil {
				return err
			} else if len(names) > 0 {
				continue
			}
		}
		if err := w.FS.Remove(path); err != nil {
			return err
		}
	}
	for _, d := range m.dirs { // a directory before what is in it
		path := top + "/" + d.name
		st, there, err := storyIntegrateThere(w.FS.Lstat, path)
		if err != nil {
			return err
		}
		if there && st.IsDir {
			continue
		}
		if there {
			if err := w.FS.Remove(path); err != nil {
				return err
			}
		}
		if err := w.FS.Mkdir(path, d.mode); err != nil {
			return err
		}
	}
	return nil
}

// storyIntegrateThroughLink says whether a name in the tree goes through a link.
func storyIntegrateThroughLink(w base.World, top, name string) (bool, error) {
	over := storyIntegratePrefixes(name)
	for _, dir := range over[:len(over)-1] {
		if st, err := w.FS.Lstat(top + "/" + dir); err != nil || st.IsLink {
			return err == nil, err
		}
	}
	return false, nil
}

// storyIntegrateSettled is an error when a merge is under way in the tree or a tracked file differs from HEAD. A
// name in moved does not count.
func storyIntegrateSettled(w base.World, top string, moved []string) error {
	merging, err := storyIntegrateMerging(w, top)
	if err != nil {
		return err
	}
	if merging {
		return errors.New("a merge is under way in the sprint tree")
	}
	changed, err := storyIntegrateMust(w, top, "status", "--porcelain", "-z", "--no-renames", "--untracked-files=no")
	if err != nil {
		return err
	}
	if _, names := storyIntegrateSplit(storyIntegrateChanged(changed), moved); len(names) > 0 {
		return fmt.Errorf("the sprint tree has uncommitted changes: %q", names)
	}
	return nil
}

func storyIntegrateMerging(w base.World, top string) (bool, error) {
	_, yes, err := storyIntegrateAsk(w, top, "rev-parse", "--verify", "--quiet", "MERGE_HEAD")
	return yes, err
}

// storyIntegrateUndo takes a merge that did not end in a commit out of the tree, which had no change before it. The
// merge's files are those the merged tree told of and those git's index has otherwise than HEAD: a merge driver or
// a setting can have git write a file the merged tree did not tell of. A git stopped half way may have written files
// and not its index, nor said that it is merging. The index is put back, then the merge's new files, then its other
// files. Any other file stays as it is, and left says that the tree is not HEAD's for it. Nothing in
// a submodule is written. under is empty after an undo; one that is cut short leaves in it what the next needs.
func storyIntegrateUndo(w base.World, top string, under *atomic.Pointer[storyIntegrateMerge]) (left, err error) {
	m := *under.Load()
	// A setting can hide renames' old names and submodules from the list.
	staged, err := storyIntegrateMust(w, top, "diff-index", "--cached", "--name-only", "--no-renames", "--ignore-submodules=none", "-z", "HEAD", "--")
	if err != nil {
		return nil, err
	}
	if !m.whole {
		m.names = slices.Concat(m.names, storyIntegrateFields(staged))
	}
	under.Store(&m) // before the reset, after which the index says nothing of the merge
	// Not `reset --merge`, which refuses where the merge made a directory of HEAD's file. This ends the merge too.
	// --no-refresh: git would note as unchanged a file that only the story's attributes make read as HEAD's.
	if _, err := storyIntegrateMust(w, top, "reset", "-q", "--no-refresh", "HEAD", "--"); err != nil {
		return nil, err
	}
	head, err := storyIntegrateMust(w, top, "rev-parse", "--verify", "HEAD^{commit}")
	if err != nil {
		return nil, err
	}
	if strings.TrimSuffix(head, "\n") != m.head { // the merge was committed: its files are HEAD's
		under.Store(nil)
		return nil, nil
	}
	if err := storyIntegrateRemoveNew(w, top, m); err != nil {
		return nil, err
	}
	if err := storyIntegrateLeaveOut(w, top, m, under); err != nil {
		return nil, err
	}
	listed, err := storyIntegrateMust(w, top, "ls-files", "-t", "-s", "-z")
	if err != nil {
		return nil, err
	}
	var back []storyIntegrateEntry
	for _, e := range storyIntegrateOnDisk(listed, m.names) {
		if taken, err := storyIntegrateTaken(w, top, e); err != nil {
			return nil, err
		} else if !taken {
			back = append(back, e)
		}
	}
	if err := storyIntegratePutBack(w, top, back); err != nil {
		return nil, err
	}
	left = storyIntegrateSettled(w, top, m.moved)
	under.Store(nil)
	return left, nil
}

// storyIntegrateLeaveOut flags the merge's files again that were left out of the tree: git takes the flag off a file in
// conflict. One that stands by now is git's doing, by a merge the merged tree did not tell of: it loses the flag, under
// which git would tell of no change to it, and is written again with the rest. under is told, because git takes a file away
// to write it: an undo after one that was cut short there must not take it for a file left out.
func storyIntegrateLeaveOut(w base.World, top string, m storyIntegrateMerge, under *atomic.Pointer[storyIntegrateMerge]) error {
	names := map[string]string{} // by git's option
	still := maps.Clone(m.leftOut)
	for _, n := range m.names {
		if !m.leftOut[n] {
			continue
		}
		_, there, err := storyIntegrateThere(w.FS.Lstat, top+"/"+n)
		if err != nil {
			return err
		}
		if there {
			names["--no-skip-worktree"] += n + "\x00"
			delete(still, n)
		} else {
			names["--skip-worktree"] += n + "\x00"
		}
	}
	for option, list := range names {
		out := w.Run(base.Cmd{Dir: top, Stdin: []byte(list), Argv: []string{"git", "update-index", option, "-z", "--stdin"}})
		if out.Err != nil || out.Exit != 0 {
			return fmt.Errorf("git update-index: exit %d: %v %s", out.Exit, out.Err, strings.TrimRight(string(out.Stderr), "\n"))
		}
	}
	m.leftOut = still // a map of its own: the exit function may be reading the first
	under.Store(&m)
	return nil
}

// storyIntegrateTaken says whether something git would take away to write a file stands in its place: the merge's own
// is gone by now, so a directory with something in it there, or a file or link where the path has a directory, is
// someone else's. A submodule's directory is not looked into: git writes nothing in it.
func storyIntegrateTaken(w base.World, top string, e storyIntegrateEntry) (bool, error) {
	over := storyIntegratePrefixes(e.Name)
	for _, name := range over {
		st, there, err := storyIntegrateThere(w.FS.Lstat, top+"/"+name)
		if err != nil || !there {
			return false, err
		}
		if name != e.Name && !st.IsDir {
			return true, nil
		}
		if name == e.Name && st.IsDir && !e.module() {
			names, err := w.FS.ReadDir(top + "/" + name)
			return len(names) > 0, err
		}
	}
	return false, nil
}

// storyIntegratePutBack has git write HEAD's file over each name, whatever git holds of it: what the story changed can
// make the merge's text read as HEAD's. Git writes by what is on disk as it starts, the story's attributes and programs
// among it, so it writes twice, and the second time by HEAD's. Git ends at a file such a program fails on, with others
// not written: the first time each is then written on its own.
func storyIntegratePutBack(w base.World, top string, back []storyIntegrateEntry) error {
	if len(back) == 0 {
		return nil
	}
	var names, entries strings.Builder
	for _, e := range back {
		names.WriteString(e.Name + "\x00")
		entries.WriteString(e.Is + "\t" + e.Name + "\x00")
	}
	git := func(stdin string, args ...string) (failed, err error) {
		out := w.Run(base.Cmd{Dir: top, Stdin: []byte(stdin), Argv: append([]string{"git"}, args...)})
		if out.Err != nil {
			return nil, fmt.Errorf("git did not run: %w", out.Err)
		}
		if out.Exit != 0 {
			return fmt.Errorf("git could not put the files back: exit %d: %s", out.Exit, strings.TrimRight(string(out.Stderr), "\n")), nil
		}
		return nil, nil
	}
	write := []string{"-c", "core.fileMode=true", "--literal-pathspecs", "checkout", "-q", "--no-recurse-submodules", "HEAD",
		"--pathspec-from-file=-", "--pathspec-file-nul"}
	for first := true; ; first = false {
		// An entry given anew has no note of the file's time and size: git writes the file and does not trust them.
		if failed, err := git(entries.String(), "update-index", "-z", "--index-info"); err != nil || failed != nil {
			return cmp.Or(err, failed)
		}
		failed, err := git(names.String(), write...)
		if err != nil || !first {
			return cmp.Or(err, failed)
		}
		if failed == nil {
			continue
		}
		for _, e := range back {
			if _, err := git(e.Name+"\x00", write...); err != nil {
				return err
			}
		}
	}
}
