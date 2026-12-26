package hooks

import (
	"strconv"
	"strings"

	"ai-dlc/internal/base"
)

// writeUnless is err, or nil when it means only that nothing is there.
func writeUnless(err error) error {
	if base.NothingThere(err) {
		return nil
	}
	return err
}

// writeWhy is a reason as an answer prints it: on one line, for it may hold a file's name or what git wrote.
func writeWhy(why string) string { return base.ShownName(strings.TrimRight(why, ".\n")) }

// writeFileNamed is the file a path names, with no link in its directory: as the directories hold its names, and as
// they were asked for, in the path and in the text of each link on the way. Names below a directory that is not
// there are kept as given. A compare that refuses when two paths are equal reads both.
func writeFileNamed(w base.World, p string) (stored, asked string, err error) {
	if stored, err = base.PhysicalFile(w.FS, w.Root, p); err != nil {
		return "", "", err
	}
	p = strings.TrimRight(p, "/")
	if !strings.HasPrefix(p, "/") {
		p = w.Root + "/" + p
	}
	for cut := strings.LastIndexByte(p, '/'); cut >= 0; cut = strings.LastIndexByte(p[:cut], '/') {
		_, dir, err := base.PhysicalPathAsked(w.FS, w.Root, p[:cut+1])
		if err == nil {
			return stored, strings.TrimRight(dir, "/") + "/" + p[cut+1:], nil
		}
		if !base.NothingThere(err) {
			return "", "", err
		}
	}
	return stored, stored, nil
}

// writeRootNamed is the root as the directories hold its names and as they were asked for, each with a slash after it.
func writeRootNamed(w base.World) ([]string, error) {
	stored, asked, err := base.PhysicalPathAsked(w.FS, w.Root, w.Root)
	if err != nil {
		return nil, err
	}
	return []string{strings.TrimRight(stored, "/") + "/", strings.TrimRight(asked, "/") + "/"}, nil
}

// writeGitWhy is why a git call gave no answer.
func writeGitWhy(what string, out base.Out) string {
	if out.Err != nil {
		return "git " + what + " did not finish: " + out.Err.Error()
	}
	return "git " + what + " gave no answer (exit " + strconv.Itoa(out.Exit) + ")"
}

// writeGitAbove is the nearest directory, at or above dir, that holds a .git of any kind; "" when none does.
func writeGitAbove(w base.World, dir string) (string, error) {
	at, err := base.PhysicalPath(w.FS, w.Root, dir)
	if err != nil {
		return "", writeUnless(err)
	}
	for at = strings.TrimRight(at, "/"); ; at = at[:strings.LastIndexByte(at, '/')] {
		_, err := w.FS.Lstat(at + "/.git")
		if err == nil {
			return at + "/", nil
		}
		if err = writeUnless(err); err != nil {
			return "", err
		}
		if at == "" {
			return "", nil
		}
	}
}
