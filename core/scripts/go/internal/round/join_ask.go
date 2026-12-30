package round

import (
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// joinIsFile and joinIsDir say whether a plain file, or a directory, stands at a path, a link followed. A path the
// system will not look at is an error.
func joinIsFile(w base.World, p string) (bool, error) {
	st, there, err := record.JoinStat(w, p)
	return there && st.IsRegular, err
}

func joinIsDir(w base.World, p string) (bool, error) {
	st, there, err := record.JoinStat(w, p)
	return there && st.IsDir, err
}

// joinUnlooked is what is said of a path the system will not look at.
func joinUnlooked(p string, err error) string { return p + " cannot be looked at: " + err.Error() }

// joinPhysical is a directory's path with no link in it and every name as it was asked for, or the path as given
// when nothing stands there. What is held to it is taken where the two are equal, so a path by other names is not.
func joinPhysical(w base.World, p string) (string, error) {
	_, real, err := base.PhysicalPathAsked(w.FS, w.Cwd, p)
	if err != nil && record.JoinNotThere(w, p, err) {
		return p, nil
	}
	return real, err
}

// joinGitTold is what one git printed. A git that did not run, or that failed, is a fault.
func joinGitTold(o base.Out, dir string) (out, fault string) {
	if o.Err != nil {
		return "", "git could not run in " + dir + ": " + o.Err.Error()
	}
	if o.Exit != 0 {
		said := ""
		if l := joinLines(o.Stderr); len(l) > 0 {
			said = ": " + l[0]
		}
		return "", "git failed in " + dir + " (exit " + strconv.Itoa(o.Exit) + ")" + said
	}
	return string(o.Stdout), ""
}

// joinGitAsk is what one git at the project root printed.
func joinGitAsk(w base.World, args ...string) (out, fault string) {
	return joinGitTold(base.Git(w, w.Root, args...), w.Root)
}

// joinGitHistory says whether the repository of dir has a commit to ask about; git starts the question in dir.
// false is git's own answer: dir is in no repository, or its branch has no commit yet. named: that git also
// takes the repository its environment names, which is never none.
func joinGitHistory(w base.World, dir string, named bool, git func(args ...string) base.Out) (has bool, fault string) {
	o := git("rev-parse", "--verify", "--quiet", "HEAD")
	if o.Err == nil && o.Exit == 1 {
		// The same exit for a branch git cannot read, whose name it then does not give.
		_, fault = joinGitTold(git("symbolic-ref", "-q", "HEAD"), dir)
		return false, fault
	}
	_, fault = joinGitTold(o, dir)
	if fault == "" {
		return true, ""
	}
	if o.Err == nil && !named {
		if none, why := joinNoRepository(w, dir); none || why != "" {
			return false, why
		}
	}
	return false, fault
}

// joinNoRepository: no directory from dir up holds a repository. It walks as record.RepositoryAbove does and keeps a walk
// of its own for its words: fault names the directory or the entry that could not be looked at.
func joinNoRepository(w base.World, dir string) (none bool, fault string) {
	real, err := base.PhysicalPath(w.FS, w.Cwd, dir)
	if err != nil {
		return false, "the directory " + dir + " cannot be resolved: " + err.Error()
	}
	for d := strings.TrimRight(real, "/"); ; d = d[:strings.LastIndexByte(d, '/')] {
		if _, there, err := record.JoinLstat(w, d+"/.git"); err != nil {
			return false, joinUnlooked(d+"/.git", err)
		} else if there {
			return false, ""
		}
		if d == "" {
			return true, ""
		}
	}
}

// joinNotAsHeld says that the last name of path is not the one its directory holds, "" where it is, or where nothing
// has it. A link is judged by its own name, whatever its text says. The names above it are not asked about.
func joinNotAsHeld(w base.World, path string) (string, error) {
	for len(path) > 1 && joinHasSuffix(path, "/") {
		path = joinDropSlash(path)
	}
	name := joinPathBase(path)
	if name == "/" || name == "." || name == ".." {
		return "", nil
	}
	if at, err := base.PhysicalFile(w.FS, w.Cwd, path); err != nil || joinPathBase(at) == name {
		return "", err
	}
	return path + " is not named as its directory holds it; give the name the directory shows", nil
}
