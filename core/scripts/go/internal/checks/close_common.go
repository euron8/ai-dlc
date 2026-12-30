package checks

import (
	"bytes"
	"strings"

	"ai-dlc/internal/base"
)

// closeShell ends the name of each program this unit replaces.
const closeShell = "." + "sh"

// closeGitUnset are the names every git this unit starts, and the project's own programs, are started without: a git
// hook exports them, and a git that obeyed them would answer about the repository being pushed.
var closeGitUnset = base.GitVars()

// closeGit runs git in dir, with its words untranslated; an empty dir is where the caller stands.
func closeGit(w base.World, dir string, args ...string) base.Out {
	if dir == "" {
		dir = w.Cwd
	}
	return w.Run(base.Cmd{Dir: dir, Argv: append([]string{"git"}, args...), Env: []string{"LC_ALL=C"}, Unset: closeGitUnset})
}

// closeLook looks at paths and keeps the first thing that kept one from being looked at. Nothing is at a path
// that is not there, or that leads through a plain file; after anything else its answers mean nothing, and
// err says why.
type closeLook struct {
	w   base.World
	err error
}

func (l *closeLook) at(p string, look func(string) (base.Info, error)) (in base.Info, there bool) {
	in, err := look(p)
	if err == nil {
		return in, true
	}
	if base.NothingThere(err) {
		return base.Info{}, false
	}
	if l.err == nil {
		l.err = err
	}
	return base.Info{}, false
}

func (l *closeLook) isDir(p string) bool {
	in, _ := l.at(p, l.w.FS.Stat)
	return in.IsDir
}

func (l *closeLook) isFile(p string) bool {
	in, _ := l.at(p, l.w.FS.Stat)
	return in.IsRegular
}

// isThere is whether a name is there, a link that leads nowhere included.
func (l *closeLook) isThere(p string) bool {
	_, there := l.at(p, l.w.FS.Lstat)
	return there
}

// closeTrunk is the trunk's name: AI_DLC_TRUNK, or main when that is unset or empty.
func closeTrunk(w base.World) string {
	if t := w.Env("AI_DLC_TRUNK"); t != "" {
		return t
	}
	return "main"
}

// closeAbs is a path a caller gave, taken against where the caller stands. Nothing in it is cleaned.
func closeAbs(w base.World, p string) string {
	if p == "" || strings.HasPrefix(p, "/") {
		return p
	}
	return w.Cwd + "/" + p
}

// closeCallOwn runs one of this unit's own verb functions in this process with its output kept: what it
// wrote comes back in Printed and PrintedErr, and nothing reaches the caller's Stdout or Stderr.
func closeCallOwn(w base.World, run func(base.World, []string) base.Result, args ...string) base.Result {
	var out, errb bytes.Buffer
	w.Stdout, w.Stderr = &out, &errb
	res := run(w, args)
	res.Printed, res.PrintedErr = out.Bytes(), errb.Bytes()
	return res
}

// closeWorldAt is the World as a caller standing in dir, with dir as the project root, would have it: a
// relative path given to FS, a command with no Dir or a relative one, and a relative lock directory are all
// taken against dir. The layout is read from dir's own markers. A command started through it does not
// inherit AI_DLC_PROJECT_ROOT, which names the caller's own project and not dir.
func closeWorldAt(w base.World, dir string) base.World {
	inner, run, lock := w.FS, w.Run, w.Lock
	at := func(p string) string {
		if p == "" {
			return dir
		}
		if strings.HasPrefix(p, "/") {
			return p
		}
		return dir + "/" + p
	}
	w.Root, w.Cwd = dir, dir
	w.Layout = base.LayoutOf(dir, func(p string) (bool, bool) {
		in, err := inner.Stat(at(p))
		return err == nil, err == nil && in.IsDir
	})
	w.FS = closeFSAt{inner: inner, at: at}
	w.Run = func(c base.Cmd) base.Out {
		c.Dir = at(c.Dir)
		c.Unset = append(append([]string(nil), c.Unset...), "AI_DLC_PROJECT_ROOT")
		return run(c)
	}
	w.Lock = func(l base.LockSpec) (func(), error) {
		l.Dir = at(l.Dir)
		return lock(l)
	}
	return w
}

// closeFSAt is a file system whose relative paths are taken against another directory.
type closeFSAt struct {
	inner base.FS
	at    func(string) string
}

func (f closeFSAt) ReadFile(p string) ([]byte, error) { return f.inner.ReadFile(f.at(p)) }
func (f closeFSAt) ReadTail(p string, max int64) ([]byte, error) {
	return f.inner.ReadTail(f.at(p), max)
}
func (f closeFSAt) Stat(p string) (base.Info, error)   { return f.inner.Stat(f.at(p)) }
func (f closeFSAt) Lstat(p string) (base.Info, error)  { return f.inner.Lstat(f.at(p)) }
func (f closeFSAt) Readlink(p string) (string, error)  { return f.inner.Readlink(f.at(p)) }
func (f closeFSAt) ReadDir(p string) ([]string, error) { return f.inner.ReadDir(f.at(p)) }
func (f closeFSAt) Glob(pat string) ([]string, error)  { return f.inner.Glob(f.at(pat)) }
func (f closeFSAt) Remove(p string) error              { return f.inner.Remove(f.at(p)) }
func (f closeFSAt) Mkdir(p string, mode uint32) error  { return f.inner.Mkdir(f.at(p), mode) }
func (f closeFSAt) Rename(from, to string) error       { return f.inner.Rename(f.at(from), f.at(to)) }
func (f closeFSAt) SameFile(a, b string) (bool, error) { return f.inner.SameFile(f.at(a), f.at(b)) }
func (f closeFSAt) WriteFile(p string, data []byte, mode uint32) error {
	return f.inner.WriteFile(f.at(p), data, mode)
}
func (f closeFSAt) Append(p string, data []byte, mode uint32) error {
	return f.inner.Append(f.at(p), data, mode)
}
