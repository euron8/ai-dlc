package round

import (
	"errors"
	"fmt"
	"io/fs"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// Evidence of work is a change between two looks, not a state: a file changed once stays changed long after the
// work on it stopped. So a join keeps a mark, an empty file whose time is the evidence's start. A wait that will
// sleep puts the mark's time forward after it has looked; one that will not sleep only looks, so that the
// time its predecessor opened stays open for the next.

// waitProgressLease is the name of the lease's file.
var waitProgressLease = waitBaseName(record.LeasePath(base.World{}))

// waitProgressSeen is what a look found.
type waitProgressSeen struct {
	Moved bool   // something was written after the mark
	Path  string // the first such file found; "" when nothing moved

	Unread []waitUnread // what was looked at before it and cannot be read
}

// waitProgressMarkPath is the mark of the join kept under key (waitKey).
func waitProgressMarkPath(w base.World, key string) string {
	return waitCounterDir(w) + "/" + key + waitProgressMarkTail
}

// waitProgressRefusal says why one of the paths may not be watched for progress: the first refusal in the order
// given, with no word before it and no newline at its end; "" when all may be. Whether two names are one
// directory is asked of the system, so a link, or a name in other letters on a disk that reads both as one, is
// seen through.
func waitProgressRefusal(w base.World, paths []string) string {
	for _, p := range paths {
		if why := waitProgressRefused(w, p); why != "" {
			return fmt.Sprintf("%s '%s' %s", WaitProgressPathFlag, base.ShownName(p), why)
		}
	}
	return ""
}

func waitProgressRefused(w base.World, p string) string {
	if waitHasPrefix(p, "-") {
		return "opens with a dash, as a flag does. Write it with ./ before it."
	}
	st, err := w.FS.Lstat(p)
	switch {
	case p == "" || errors.Is(err, fs.ErrNotExist):
		return "does not exist, so no work would ever be seen there. Name the directory or the file the work is written to, and make it first."
	case err != nil:
		return fmt.Sprintf("cannot be read: %v.", err)
	case st.IsLink:
		return "is a link, and links are not followed when work is looked for. Name the place it leads to."
	case !st.IsDir && !st.IsRegular:
		return "is neither a directory nor a file."
	}
	real, err := base.PhysicalPath(w.FS, w.Cwd, p)
	if err != nil {
		return fmt.Sprintf("cannot be resolved: %v.", err)
	}
	if waitProgressSkipped(waitProgressLast(real)) || waitProgressSkipped(waitProgressLast(p)) {
		return "is a place where nothing is ever counted as work. Name the place the work is written to."
	}
	for _, dir := range []string{waitStateDir(w), record.OutputDir(w)} {
		full, err := base.PhysicalNew(w.FS, w.Cwd, dir)
		if err != nil {
			return fmt.Sprintf("cannot be told apart from %s, which cannot be resolved: %v.", base.ShownName(dir), err)
		}
		if hit, err := waitProgressAmong(w, real, waitProgressUp(full)); err != nil {
			return fmt.Sprintf("cannot be told apart from %s: %v.", base.ShownName(dir), err)
		} else if hit {
			return fmt.Sprintf("is the state directory (%s) or contains it. The wait writes its own counters and lease there and the lead writes there every turn, so progress would always be seen and the wait would never end. Name the place the work is written to, such as the teammate's worktree.", base.ShownName(dir))
		}
	}
	for _, dir := range []string{waitCounterDir(w), waitLeaseDir(w)} {
		full, err := base.PhysicalNew(w.FS, w.Cwd, dir)
		if err != nil {
			return fmt.Sprintf("cannot be told apart from %s, which cannot be resolved: %v.", base.ShownName(dir), err)
		}
		if hit, err := waitProgressAmong(w, real, waitProgressUp(full)); err != nil {
			return fmt.Sprintf("cannot be told apart from %s: %v.", base.ShownName(dir), err)
		} else if hit {
			return fmt.Sprintf("holds the directory a wait keeps its counters in (%s leads to %s), so the wait's own writes would be seen as progress. Name the place the work is written to.", base.ShownName(dir), base.ShownName(full))
		}
		if hit, err := waitProgressAmong(w, dir, waitProgressUp(real)); err != nil {
			return fmt.Sprintf("cannot be told apart from %s: %v.", base.ShownName(dir), err)
		} else if hit {
			return fmt.Sprintf("is inside the directory a wait keeps its counters in (%s), so the wait's own writes would be seen as progress. Name the place the work is written to.", base.ShownName(dir))
		}
	}
	inside, err := waitProgressInState(w, real)
	if err != nil {
		return fmt.Sprintf("cannot be told apart from %s: %v.", base.ShownName(waitStateDir(w)), err)
	}
	if inside {
		return fmt.Sprintf("is inside the state directory (%s), which holds the wait's records and no one's work. Name the place the work is written to.", base.ShownName(waitStateDir(w)))
	}
	return ""
}

// waitProgressInState says whether real lies in a state directory of its own: one that is not the root's output
// directory, where work is written too, and that does not hold the project, where every path would lie in it.
func waitProgressInState(w base.World, real string) (bool, error) {
	state := waitStateDir(w)
	in, err := waitProgressAmong(w, state, waitProgressUp(real))
	if err != nil || !in {
		return false, err
	}
	root, err := base.PhysicalPath(w.FS, w.Cwd, w.Root)
	if err != nil {
		return false, err
	}
	shared, err := waitProgressAmong(w, state, append(waitProgressUp(root), record.OutputDir(w)))
	return !shared, err
}

// waitProgressAmong says whether path is one of the directories, by what the system says they are. One that is
// not there is none of them.
func waitProgressAmong(w base.World, path string, dirs []string) (bool, error) {
	for _, dir := range dirs {
		same, err := w.FS.SameFile(path, dir)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return false, err
		}
		if err == nil && same {
			return true, nil
		}
	}
	return false, nil
}

// waitProgressSample looks for a file under the paths written after the mark of the join kept under key; a path
// may be a file. With no mark yet nothing has moved. No link is followed, and the mark is not touched.
func waitProgressSample(w base.World, paths []string, key string) waitProgressSeen {
	return waitProgressLook(w, key, func(mark base.Info, unread *[]waitUnread) string {
		for _, p := range paths {
			if hit := waitProgressWalk(w, p, mark, unread); hit != "" {
				return hit
			}
		}
		return ""
	})
}

// waitProgressTarget is the look for a target that is its own evidence: only the target itself, a plain file,
// written after its own mark. A directory, and a target not there yet, have not moved.
func waitProgressTarget(w base.World, target, key string) waitProgressSeen {
	return waitProgressLook(w, key, func(mark base.Info, unread *[]waitUnread) string {
		st, err := w.FS.Stat(target)
		if err == nil && !st.IsRegular {
			return ""
		}
		if err == nil {
			st, err = w.FS.Lstat(target)
		}
		if err != nil {
			waitProgressUnread(unread, target, err)
			return ""
		}
		if !waitProgressNewer(st.ModTime, mark.ModTime) {
			return ""
		}
		return target
	})
}

func waitProgressLook(w base.World, key string, find func(mark base.Info, unread *[]waitUnread) string) waitProgressSeen {
	var seen waitProgressSeen
	mark, err := w.FS.Stat(waitProgressMarkPath(w, key))
	if err != nil {
		waitProgressUnread(&seen.Unread, waitProgressMarkPath(w, key), err)
	} else if mark.IsRegular {
		seen.Path = find(mark, &seen.Unread)
		seen.Moved = seen.Path != ""
	}
	return seen
}

// waitProgressUnread keeps a place that is there and cannot be read.
func waitProgressUnread(unread *[]waitUnread, path string, err error) {
	if !errors.Is(err, fs.ErrNotExist) {
		*unread = append(*unread, waitUnread{path, err})
	}
}

// waitProgressStamp puts the mark's time to now.
func waitProgressStamp(w base.World, key string) {
	path := waitProgressMarkPath(w, key)
	if err := w.FS.WriteFile(path, nil, 0o644); err != nil {
		fmt.Fprintf(w.Stderr, "NOTE: %s: the progress mark %s cannot be written, so the next wait looks from the earlier mark on: %v.\n", WaitVerb, base.ShownName(path), err)
	}
}

// waitProgressWalk is the first plain file at or under p written after the mark; "" when there is none. What
// cannot be read shows no work and is kept in unread.
func waitProgressWalk(w base.World, p string, mark base.Info, unread *[]waitUnread) string {
	if waitProgressSkipped(waitProgressLast(p)) {
		return ""
	}
	st, err := w.FS.Lstat(p)
	switch {
	case err != nil:
		waitProgressUnread(unread, p, err)
		return ""
	case st.IsLink:
		return ""
	case st.IsRegular && waitProgressNewer(st.ModTime, mark.ModTime):
		return p
	case !st.IsDir:
		return ""
	}
	names, err := w.FS.ReadDir(p)
	if err != nil {
		waitProgressUnread(unread, p, err)
		return ""
	}
	for _, name := range names {
		if hit := waitProgressWalk(w, p+"/"+name, mark, unread); hit != "" {
			return hit
		}
	}
	return ""
}
