package hooks

import (
	"strings"

	"ai-dlc/internal/base"
)

// remedTreesOnDisk is the directories that `git worktree list` names for the project at root, read from the records git
// makes the list from, for when that git failed: the main tree, and for each linked one the file gitdir that git keeps
// about it. Nothing is read in a worktree but in the project's own. why is a reason that a tree may be missing here, ""
// where every record was read. A project in no repository has no such tree.
func remedTreesOnDisk(w base.World, root string) (dirs []string, why string) {
	common, why := remedCommonDir(w, root)
	if common == "" {
		return nil, why
	}
	dirs = []string{strings.TrimSuffix(common, "/.git")}
	kept := common + "/worktrees"
	names, err := w.FS.ReadDir(kept)
	if err != nil {
		if !base.NothingThere(err) {
			why = err.Error()
		}
		return dirs, why
	}
	for _, name := range names {
		dir, there, bad := remedLeadsTo(w, kept+"/"+name, "gitdir")
		if bad != "" && why == "" {
			why = bad
		}
		if there {
			dirs = append(dirs, strings.TrimSuffix(dir, "/.git"))
		}
	}
	return dirs, why
}

// remedCommonDir is the directory in which the project's repository keeps what its worktrees share, as its directories
// hold it. "" is a project in no repository, or, with a reason, one whose repository could not be told. As for git, the
// first entry above the project that names a repository is the one, also when it leads to nothing.
func remedCommonDir(w base.World, root string) (common, why string) {
	for at := root; ; at = at[:strings.LastIndexByte(at, '/')] {
		entry := at + "/.git"
		st, err := w.FS.Stat(entry)
		switch {
		case base.NothingThere(err):
		case err != nil:
			return "", err.Error()
		case st.IsDir:
			_, head := w.FS.Lstat(entry + "/HEAD")
			_, objects := w.FS.Lstat(entry + "/objects")
			if !base.NothingThere(head) || !base.NothingThere(objects) { // git passes by a directory that is no repository
				return remedHeldDir(w, entry)
			}
		default:
			text, _, why := remedLine(w, entry)
			if why != "" {
				return "", why
			}
			own, ok := strings.CutPrefix(text, "gitdir: ")
			if !ok || own == "" {
				return "", entry + " does not say where the repository is"
			}
			own = remedFrom(at, own)
			shared, there, why := remedLeadsTo(w, own, "commondir")
			if why != "" {
				return "", why
			}
			if !there { // only the directory of a linked worktree has the file
				shared = own
			}
			return remedHeldDir(w, shared)
		}
		if at == "" {
			return "", ""
		}
	}
}

func remedHeldDir(w base.World, dir string) (held, why string) {
	form, ok := remedDirForm(w, dir)
	if !ok {
		return "", dir + " is no directory that can be entered"
	}
	return form.Held, ""
}

// remedLeadsTo is the path that a file of git's in dir holds, taken from dir. there is false when there is no such file.
func remedLeadsTo(w base.World, dir, name string) (path string, there bool, why string) {
	text, there, why := remedLine(w, dir+"/"+name)
	return remedFrom(dir, text), there, why
}

func remedFrom(dir, path string) string {
	if strings.HasPrefix(path, "/") {
		return path
	}
	return dir + "/" + path
}

// remedLine is a file of git's that holds one path, without the line end. Anything but a plain file could be
// waited for without end, and is not read.
func remedLine(w base.World, file string) (text string, there bool, why string) {
	st, err := w.FS.Stat(file)
	if base.NothingThere(err) {
		return "", false, ""
	}
	if err == nil && !st.IsRegular {
		return "", false, file + " is no plain file"
	}
	var data []byte
	if err == nil {
		data, err = w.FS.ReadFile(file)
	}
	if err != nil {
		return "", false, err.Error()
	}
	return strings.TrimRight(string(data), "\r\n"), true, ""
}
