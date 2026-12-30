package update

import (
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"

	"ai-dlc/internal/base"
)

// Proj reads one project by names relative to its root. A name with a ".." part, a leading "/" or no
// letters is an error, never "absent", and so is anything that could not be read.
// Goroutines may share one, but not while a command runs that may move the repository.
type Proj struct {
	w      base.World
	root   string
	gitDir *atomic.Pointer[string] // what GitDir found, for every holder of this opening; nil in it: nothing, or no more
	common *atomic.Pointer[string] // what CommonDir found, held and ended as gitDir is
	blobs  *projBlobs
}

// ProjOpen makes the reader for the project at root, a directory.
func ProjOpen(w base.World, root string) (Proj, error) {
	if root == "" {
		return Proj{}, errors.New("no project was named")
	}
	real, err := base.PhysicalPath(w.FS, w.Cwd, root)
	if err != nil {
		return Proj{}, err
	}
	info, err := w.FS.Stat(real)
	if err != nil {
		return Proj{}, err
	}
	if !info.IsDir {
		return Proj{}, fmt.Errorf("%s is not a directory", base.ShownName(root))
	}
	return Proj{w: w, root: real, gitDir: new(atomic.Pointer[string]), common: new(atomic.Pointer[string]), blobs: &projBlobs{}}, nil
}

// projShared is ProjOpen for a caller handed had, an opening of the same project (or none: Proj{}): the two are one opening then. What
// had found out, the git directories and the blobs read, is not asked again, and what ends it for one ends it for both.
func projShared(w base.World, had Proj, root string) (Proj, error) {
	p, err := ProjOpen(w, root)
	if err == nil && had.root == p.root && had.gitDir != nil {
		p.gitDir, p.common, p.blobs = had.gitDir, had.common, had.blobs
	}
	return p, err
}

// projBlobs is the blobs read by id in one opening. An id names the same bytes for ever.
type projBlobs struct {
	mu   sync.Mutex
	held map[string][]byte
}

// blob is the bytes of the blob id: read asks for them once, and a failure is not remembered. No caller changes them.
func (b *projBlobs) blob(id string, read func() ([]byte, error)) ([]byte, error) {
	if b == nil { // no project is open
		return read()
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if data, ok := b.held[id]; ok {
		return data, nil
	}
	data, err := read()
	if err != nil {
		return nil, err
	}
	if b.held == nil {
		b.held = map[string][]byte{}
	}
	b.held[id] = slices.Clip(data)
	return b.held[id], nil
}

// Root is the project's directory, with no link in it.
func (p Proj) Root() string { return p.root }

// Path is where rel is, asking nothing of the disk.
func (p Proj) Path(rel string) (string, error) {
	if p.root == "" {
		return "", errors.New("no project is open")
	}
	if err := projGuard(rel); err != nil {
		return "", err
	}
	return p.root + "/" + rel, nil
}

// look asks the disk about rel.
func (p Proj) look(rel string, ask func(string) (base.Info, error)) (base.Info, bool, error) {
	at, err := p.Path(rel)
	if err != nil {
		return base.Info{}, false, err
	}
	info, err := ask(at)
	if base.NothingThere(err) {
		return base.Info{}, false, nil
	}
	return info, err == nil, err
}

// Stat follows a link; a link to nothing is not present.
func (p Proj) Stat(rel string) (info base.Info, present bool, err error) {
	return p.look(rel, p.w.FS.Stat)
}

// Lstat does not follow a link.
func (p Proj) Lstat(rel string) (info base.Info, present bool, err error) {
	return p.look(rel, p.w.FS.Lstat)
}

// Read is the file's bytes. Anything there that is not a plain file is an error.
func (p Proj) Read(rel string) (data []byte, present bool, err error) {
	info, present, err := p.Stat(rel)
	if err != nil || !present {
		return nil, false, err
	}
	if !info.IsRegular {
		return nil, false, fmt.Errorf("%s is not a plain file", base.ShownName(rel))
	}
	data, err = p.w.FS.ReadFile(p.root + "/" + rel)
	return data, err == nil, err
}

// Hash is the blob id of the file's raw bytes, no filter applied.
func (p Proj) Hash(rel string) (id string, present bool, err error) {
	data, present, err := p.Read(rel)
	if err != nil || !present {
		return "", false, err
	}
	return projBlobID(data), true, nil
}

// Walk is every plain file at or below rel, in the order of the names' bytes, named from the root. It follows
// no link, and a directory that cannot be listed fails it whole.
func (p Proj) Walk(rel string) (files []string, present bool, err error) {
	info, present, err := p.Lstat(rel)
	if err != nil || !present {
		return nil, false, err
	}
	if files, err = p.walk(rel, info, nil); err != nil {
		return nil, false, err
	}
	sort.Strings(files)
	return files, true, nil
}

func (p Proj) walk(rel string, info base.Info, files []string) ([]string, error) {
	if info.IsRegular {
		return append(files, rel), nil
	}
	if !info.IsDir {
		return files, nil
	}
	names, err := p.w.FS.ReadDir(p.root + "/" + rel)
	if err != nil {
		return nil, err
	}
	for _, name := range names {
		at := projBelow(rel, name)
		below, err := p.w.FS.Lstat(p.root + "/" + at)
		if err != nil {
			return nil, err
		}
		if files, err = p.walk(at, below, files); err != nil {
			return nil, err
		}
	}
	return files, nil
}

// Dirs is the directories directly in rel whose names open with no dot, links to directories included, named
// from the root. Not present: rel is no directory.
func (p Proj) Dirs(rel string) (dirs []string, present bool, err error) {
	info, present, err := p.Stat(rel)
	if err != nil || !present || !info.IsDir {
		return nil, false, err
	}
	names, err := p.w.FS.ReadDir(p.root + "/" + rel)
	if err != nil {
		return nil, false, err
	}
	for _, name := range names {
		if strings.HasPrefix(name, ".") {
			continue
		}
		at := projBelow(rel, name)
		below, there, err := p.Stat(at)
		if err != nil {
			return nil, false, err
		}
		if there && below.IsDir {
			dirs = append(dirs, at)
		}
	}
	return dirs, true, nil
}

// Head is the object id the project's HEAD holds at rel, of a file or of a directory. A project with no commit
// is an error.
func (p Proj) Head(rel string) (blob string, present bool, err error) { return p.in("HEAD", rel) }

// in is what Head is, of another commit.
func (p Proj) in(commit, rel string) (blob string, present bool, err error) {
	if _, err := p.Path(rel); err != nil {
		return "", false, err
	}
	out := p.Git(nil, "--literal-pathspecs", "ls-tree", "-l", "-z", commit, "--", strings.TrimSuffix(rel, "/"))
	if out.Err != nil || out.Exit != 0 {
		return "", false, fmt.Errorf("the project's %s could not be asked for %s%s", commit, base.ShownName(rel), distSaid(out))
	}
	t, err := distParseTree(out.Stdout)
	if err != nil {
		return "", false, err
	}
	e, present, err := t.find(rel)
	return e.id, present, err
}

// gitPath is one directory git names.
func (p Proj) gitPath(flag string) (string, error) {
	out := p.Git(nil, "rev-parse", flag)
	at := strings.TrimSuffix(string(out.Stdout), "\n")
	if out.Err != nil || out.Exit != 0 || at == "" {
		return "", fmt.Errorf("%s has no git directory%s", base.ShownName(p.root), distSaid(out))
	}
	return base.PhysicalPath(p.w.FS, p.root, at)
}

// GitDir is this worktree's own git directory. It is kept until Run starts anything that may run a command or a hook of the project,
// which may move or break it; a failure is not kept. Whoever starts such a thing past Run calls moved, or asks gitPath afterwards.
func (p Proj) GitDir() (string, error) { return p.kept(p.gitDir, "--absolute-git-dir") }

// CommonDir is the git directory that the project's worktrees share, kept as GitDir is.
func (p Proj) CommonDir() (string, error) { return p.kept(p.common, "--git-common-dir") }

// kept is the directory held, or else what git names now, which is then held. A failure is not.
func (p Proj) kept(held *atomic.Pointer[string], flag string) (string, error) {
	if held != nil {
		if at := held.Load(); at != nil {
			return *at, nil
		}
	}
	at, err := p.gitPath(flag)
	if err == nil && held != nil {
		held.Store(&at)
	}
	return at, err
}

// OwnGit is GitDir for a verb that judges or writes the project, asked before anything else: base.OwnGitDir refuses a
// caller whose GIT_DIR is not the project's. Every other call here drops the variable.
//
// The environment is looked at anew each time. With no GIT_DIR in it there is nothing to judge, so what GitDir remembers
// is the answer; when that look-up fails, base.OwnGitDir says why.
func (p Proj) OwnGit() (gitDir string, err error) {
	if p.root != "" && !p.w.EnvSet("GIT_DIR") {
		if at, err := p.GitDir(); err == nil {
			return at, nil
		}
	}
	return base.OwnGitDir(p.w, p.root)
}

// Git runs git in the project, the variables of DistGitVars dropped, and leaves its exit to the caller. A call
// that needs one of them, as an index file of its own, goes through Run.
func (p Proj) Git(stdin []byte, args ...string) base.Out {
	return p.Run(base.Cmd{Argv: append([]string{"git"}, args...), Stdin: stdin})
}

// Run starts a command in the project's root, whatever c.Dir says. The variables of DistGitVars are dropped from
// what the command inherits; one that c.Env sets reaches it.
func (p Proj) Run(c base.Cmd) base.Out {
	if p.root == "" {
		return base.Out{Exit: 2, Err: errors.New("no project is open")}
	}
	c.Dir = p.root
	c.Unset = append(append([]string(nil), c.Unset...), DistGitVars()...)
	out := p.w.Run(c)
	if !projOnlyReads(c.Argv) {
		p.moved()
	}
	return out
}

// moved ends what GitDir and CommonDir found, for every holder of this opening. Whoever starts a program in the project past Run calls
// it, or asks gitPath afterwards.
func (p Proj) moved() {
	if p.gitDir != nil {
		p.gitDir.Store(nil)
	}
	if p.common != nil {
		p.common.Store(nil)
	}
}

// projReads is the git commands that run no hook and no filter of the project and move nothing, in the forms this package types.
// Not among them: status and diff, which may write the index anew, and what talks to a remote.
var projReads = map[string]bool{
	"cat-file": true, "check-attr": true, "check-ignore": true, "commit-tree": true, "config": true,
	"diff-tree": true, "for-each-ref": true, "hash-object": true, "log": true, "ls-files": true, "ls-tree": true,
	"merge-base": true, "merge-file": true, "pack-objects": true, "reflog": true, "remote": true, "rev-list": true, "rev-parse": true,
	"symbolic-ref": true,
}

// projOnlyReads says whether a command leaves what GitDir found as it was. One that is not known does not.
func projOnlyReads(argv []string) bool {
	if len(argv) > 1 && argv[0] == "bash" && argv[1] == "-n" {
		return true // it parses, and runs nothing
	}
	if len(argv) == 0 || argv[0] != "git" {
		return false
	}
	for i := 1; i < len(argv); i++ {
		switch {
		case argv[i] == "-c" || argv[i] == "-C":
			i++
		case argv[i] == "--no-optional-locks" || argv[i] == "--literal-pathspecs":
		case strings.HasPrefix(argv[i], "-"):
			return false // it may take the next word as its value
		default:
			// The filter that a path has is a program that the project names.
			filters := argv[i] == "hash-object" && slices.ContainsFunc(argv[i:], func(a string) bool { return strings.HasPrefix(a, "--path") })
			return projReads[argv[i]] && !filters
		}
	}
	return false
}
