package release

import (
	"slices"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
)

// One checkout serves every receipt of a call, one after another. It is used again only when it is shown to be
// as it was made; where that cannot be shown it is removed and a new one is made.

// backlogTree is the checkout a run made last, and what it was when it was made.
type backlogTree struct {
	dir    string
	free   bool                      // the receipt that had it has given it back
	spent  bool                      // a receipt left a process running, which can still write in it
	files  map[string]backlogTreeRow // every path in it but its own git file
	git    map[string]backlogTreeGit // its git file and what its own git directory holds
	edited []string                  // the paths this program changed in it since it was last shown to be clean
}

// backlogTreeRow is one path of a checkout. When is the time of the last write, 0 for a directory: a
// file made there and removed again moves that of its directory.
type backlogTreeRow struct {
	Mode                   uint32
	IsDir, IsLink, Regular bool
	Size                   int64
	When                   int64
}

func backlogTreeRowOf(i base.Info) backlogTreeRow {
	r := backlogTreeRow{Mode: i.Mode, IsDir: i.IsDir, IsLink: i.IsLink, Regular: i.IsRegular}
	if !i.IsDir || i.IsLink {
		r.Size, r.When = i.Size, i.ModTime.UnixNano()
	}
	return r
}

// backlogTreeGit is one file or directory of a checkout's own git directory.
type backlogTreeGit struct {
	Mode uint32
	Data string
}

// backlogTreeOwnWrites are the files of a checkout's git directory, beside HEAD, that this program's own commit and
// its undoing write.
var backlogTreeOwnWrites = []string{"COMMIT_EDITMSG", "logs/HEAD"}

// backlogWalk calls visit for every path under dir, dir itself first, and leaves out the names skip gives, which are
// paths from dir.
func backlogWalk(w base.World, dir string, skip map[string]bool, visit func(path string, info base.Info)) error {
	var walk func(p string, info base.Info) error
	walk = func(p string, info base.Info) error {
		visit(p, info)
		if !info.IsDir || info.IsLink {
			return nil
		}
		names, err := w.FS.ReadDir(p)
		if err != nil {
			return err
		}
		for _, name := range names {
			at := p + "/" + name
			if skip[at[len(dir)+1:]] {
				continue
			}
			info, err := w.FS.Lstat(at)
			if err != nil {
				return err
			}
			if err := walk(at, info); err != nil {
				return err
			}
		}
		return nil
	}
	info, err := w.FS.Lstat(dir)
	if err != nil {
		return err
	}
	return walk(dir, info)
}

// backlogTreeFiles is every path of a checkout but its git file.
func backlogTreeFiles(w base.World, dir string) (map[string]backlogTreeRow, error) {
	out := map[string]backlogTreeRow{}
	err := backlogWalk(w, dir, map[string]bool{".git": true}, func(p string, info base.Info) {
		out[strings.TrimPrefix(p[len(dir):], "/")] = backlogTreeRowOf(info)
	})
	return out, err
}

// backlogTreeGitDir is a checkout's own git directory, "" when its git file names none.
func backlogTreeGitDir(gitFile string) string {
	at, ok := strings.CutPrefix(strings.TrimSuffix(gitFile, "\n"), "gitdir: ")
	if !ok || !strings.HasPrefix(at, "/") {
		return ""
	}
	return at
}

// backlogTreeGitRead is what the git directory a checkout's git file names holds: the commit it is on, its settings,
// its log. The index is left out: git itself is asked about it.
func backlogTreeGitRead(w base.World, gitFile string) (map[string]backlogTreeGit, bool) {
	at := backlogTreeGitDir(gitFile)
	if at == "" {
		return nil, false
	}
	out, ok := map[string]backlogTreeGit{".git": {Data: gitFile}}, true
	err := backlogWalk(w, at, map[string]bool{"index": true}, func(p string, info base.Info) {
		name := strings.TrimPrefix(p[len(at):], "/")
		switch {
		case info.IsDir && !info.IsLink:
			out[name+"/"] = backlogTreeGit{Mode: info.Mode}
		case info.IsRegular:
			data, err := w.FS.ReadFile(p)
			out[name], ok = backlogTreeGit{info.Mode, string(data)}, ok && err == nil
		default:
			ok = false
		}
	})
	return out, ok && err == nil
}

// backlogTreeNew records what a checkout is now, just made; nil when that cannot be read, and then it serves once.
func backlogTreeNew(w base.World, dir string) *backlogTree {
	files, err := backlogTreeFiles(w, dir)
	file, fileErr := w.FS.ReadFile(dir + "/.git")
	git, ok := backlogTreeGitRead(w, string(file))
	if err != nil || fileErr != nil || !ok {
		return nil
	}
	return &backlogTree{dir: dir, files: files, git: git}
}

// sameGit says whether the checkout's git file and its own git directory are as they were, but for the names given.
// The git file is compared first: one that names another git directory is not followed there.
func (c *backlogTree) sameGit(w base.World, but ...string) bool {
	file, err := w.FS.ReadFile(c.dir + "/.git")
	if err != nil || string(file) != c.git[".git"].Data {
		return false
	}
	now, ok := backlogTreeGitRead(w, string(file))
	if !ok {
		return false
	}
	left := len(now)
	for name, was := range c.git {
		got, had := now[name]
		if had {
			left--
		}
		if (!had || got != was) && !slices.Contains(but, name) {
			return false
		}
	}
	for _, name := range but {
		if _, had := now[name]; had {
			if _, knew := c.git[name]; !knew {
				left--
			}
		}
	}
	return left == 0
}

// undo takes back what this program changed in a checkout: its commit and the paths it wrote or removed. It moves no
// branch: the checkout is put on the commit itself. No git is started where a receipt changed anything else of the git
// directory: it could then act on another checkout.
func (c *backlogTree) undo(w base.World, head string) bool {
	if !c.sameGit(w, append([]string{"HEAD"}, backlogTreeOwnWrites...)...) {
		return false
	}
	out := backlogGit(w, c.dir, "checkout", "-q", "-f", "--detach", head)
	if out.Err != nil || out.Exit != 0 {
		return false
	}
	at := backlogTreeGitDir(c.git[".git"].Data)
	for _, name := range backlogTreeOwnWrites {
		var err error
		if was, had := c.git[name]; had {
			err = w.FS.WriteFile(at+"/"+name, []byte(was.Data), was.Mode)
		} else {
			err = w.FS.Remove(at + "/" + name)
		}
		if err != nil {
			return false
		}
	}
	return true
}

// clean says whether a checkout is as it was made, after this program's own changes are undone. What cannot be read is
// not clean. The paths, their kinds, modes, sizes and times are compared, so a file, an ignored file or a directory
// left behind is seen; git says whether each tracked file holds what the commit does, and whether the index hides one;
// the checkout's own git directory is compared byte for byte, so a commit, a branch and a setting are seen. Not seen
// are the time of a directory, the time a file was last read, and a file's flags and extended attributes.
func (c *backlogTree) clean(w base.World, head string) bool {
	if len(c.edited) > 0 && !c.undo(w, head) {
		return false
	}
	if !c.sameGit(w) {
		return false
	}
	files, err := backlogTreeFiles(w, c.dir)
	if err != nil || len(files) != len(c.files) {
		return false
	}
	// A path that was undone has the time git wrote it back.
	for _, p := range c.edited {
		now, had := files[p]
		was, knew := c.files[p]
		if had && knew {
			was.When = now.When
			c.files[p] = was
		}
	}
	for p, was := range c.files {
		if now, had := files[p]; !had || now != was {
			return false
		}
	}
	if !c.sameContent(w) {
		return false
	}
	index := backlogGit(w, c.dir, "ls-files", "-v")
	if index.Err != nil || index.Exit != 0 {
		return false
	}
	for _, l := range strings.Split(strings.TrimSuffix(string(index.Stdout), "\n"), "\n") {
		if !strings.HasPrefix(l, "H ") {
			return false // a mark that makes git pass over the file
		}
	}
	c.edited = nil
	return true
}

// sameContent says whether each tracked file holds what the commit does. Git takes a file for unchanged, unread, when its
// size and its times to the second are those in an index that is newer than the file. So it is asked with a copy of the
// index that is older than every file, and reads them all; the checkout's own index keeps its time.
func (c *backlogTree) sameContent(w base.World) bool {
	at := backlogTreeGitDir(c.git[".git"].Data) + "/index"
	if info, err := w.FS.Lstat(at); err != nil || !info.IsRegular {
		return false // a link: what is written there later is not in this checkout
	}
	index, err := w.FS.ReadFile(at)
	old := c.dir + ".index"
	if err != nil || w.FS.WriteFile(old, index, 0o600) != nil {
		return false
	}
	if out := w.Run(base.Cmd{Dir: c.dir, Argv: []string{"touch", "-t", "197101010000", old}}); out.Err != nil || out.Exit != 0 {
		return false
	}
	out := w.Run(base.Cmd{Dir: c.dir, Argv: []string{"git", "-c", "core.fsmonitor=false", "--no-optional-locks", "status", "--porcelain", "--untracked-files=no"},
		Unset: backlogGitUnset, Env: append([]string{"GIT_INDEX_FILE=" + old}, backlogGitEnv...)})
	return out.Err == nil && out.Exit == 0 && len(out.Stdout) == 0
}

// edits notes paths this program is about to change in the checkout it holds.
func (s *backlogScorer) edits(dir string, paths ...string) {
	if c := s.r.tree; c != nil && c.dir == dir {
		c.edited = append(c.edited, paths...)
	}
}

// left notes the checkout as spent when a process that a receipt started there still runs. The receipt is in a process
// group of its own, whose number it wrote to pidFile before anything else. What cannot be told counts as running. A
// process that has left the group is not seen.
func (s *backlogScorer) left(dir, pidFile string) {
	c := s.r.tree
	if c == nil || c.dir != dir {
		return
	}
	pid, err := s.r.W.FS.ReadFile(pidFile)
	group, ok := backlogCount(string(pid))
	ps := s.r.W.Run(base.Cmd{Dir: s.r.work, Argv: []string{"ps", "-A", "-o", "pgid="}})
	if err != nil || !ok || ps.Err != nil || ps.Exit != 0 {
		c.spent = true
		return
	}
	for _, g := range strings.Split(string(ps.Stdout), "\n") {
		if base.TrimBlank(g) == strconv.Itoa(group) {
			c.spent = true
		}
	}
}
