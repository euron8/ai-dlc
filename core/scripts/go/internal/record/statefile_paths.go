package record

import (
	"bytes"
	"errors"
	"path/filepath"
	"strings"

	"ai-dlc/internal/base"
)

// OutputName is the directory under the project root that holds the pipeline's state, in both layouts.
const OutputName = "_bmad-output"

// OutputDir is the state directory of the World's project.
func OutputDir(w base.World) string { return filepath.Join(w.Root, OutputName) }

// OutputPath is a path under the state directory, given with forward slashes.
func OutputPath(w base.World, rel string) string {
	return filepath.Join(OutputDir(w), filepath.FromSlash(rel))
}

// OursPath is where a file of ours is in the World's tree, from its path in the distribution
// ("core/schemas/x.json"). ok is false for a file that is not installed.
func OursPath(w base.World, distPath string) (string, bool) {
	p, ok := base.InLayout(w.Layout, distPath)
	if !ok {
		return "", false
	}
	return filepath.Join(w.Root, filepath.FromSlash(p)), true
}

// GitCommonDir is the directory git keeps what every worktree of a repository shares, as an absolute path.
// dir is where to ask from; "" asks from where the caller stands. The caller's git variables are not asked: a verb
// that must refuse a GIT_DIR of another repository asks base.OwnGitWorld first.
func GitCommonDir(w base.World, dir string) (string, error) {
	// git answers with an absolute path itself: its own relative answer is relative to the directory's REAL
	// place, which is not where a path through a link says it is.
	out := base.Git(base.GitWorld(w), dir, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if out.Err != nil {
		return "", out.Err
	}
	got := strings.TrimRight(string(out.Stdout), "\n")
	if out.Exit != 0 || got == "" {
		return "", errors.New("git rev-parse --git-common-dir: " + base.ShownName(base.TrimSpaceC(string(out.Stderr))))
	}
	if !filepath.IsAbs(got) {
		return "", errors.New("git rev-parse --git-common-dir answered a path that is not absolute: " + base.ShownName(got))
	}
	return filepath.Clean(got), nil
}

// NoRepository says whether a git that failed in dir failed because dir is in no repository: git said so, asked under
// LC_ALL=C, and neither dir nor a directory above it holds a repository's entry, since git says the same of a damaged
// one. Any other failure is false: git has not answered.
func NoRepository(w base.World, dir string, out base.Out) bool {
	if out.Err != nil || !strings.HasPrefix(string(out.Stderr), "fatal: not a git repository (or any") {
		return false
	}
	there, err := RepositoryAbove(w, dir)
	return err == nil && !there
}

// RefUnread says whether git could not read what stands behind a name: a branch, a remote's branch or HEAD. It is asked
// after a git that ended with 1 for the name, which it does alike for a name that leads to no commit, for a branch whose
// file it cannot read, and for one that holds an id with nothing behind it: a branch that is there leads to a commit. The
// words it looks for are git's own, so git is run with LC_ALL=C. out holds the reason. A git before 2.43 does not know
// the question, and the name then leads to none.
func RefUnread(git func(args ...string) base.Out, name string) (out base.Out, unread bool) {
	refs := []string{"refs/heads/" + name, "refs/remotes/" + name}
	if name == "HEAD" {
		if out = git("symbolic-ref", "--quiet", "HEAD"); out.Err != nil || out.Exit != 0 {
			return out, true
		}
		refs = []string{strings.TrimRight(string(out.Stdout), "\n")}
	}
	for _, ref := range refs {
		out = git("show-ref", "--exists", ref)
		// It ends with 1 too for a name below a branch's own file and for one that no file can have: no branch has them.
		none := bytes.Contains(out.Stderr, []byte("Not a directory")) || bytes.Contains(out.Stderr, []byte("File name too long"))
		if out.Err == nil && out.Exit == 0 { // git had no words for this
			return base.Out{Exit: 1, Stderr: []byte(ref + " is there and leads to no commit\n")}, true
		}
		if out.Err != nil || out.Exit == 1 && !none {
			return out, true
		}
	}
	return out, false
}

// ObjectUnread says whether git could not look among its objects while it answered. For a short id it then says that there
// is no such object, with this on Stderr alone; it says the same beside a good answer, so it is asked after a "no". Git is
// run with LC_ALL=C.
func ObjectUnread(out base.Out) bool {
	return bytes.Contains(append([]byte("\n"), out.Stderr...), []byte("\nerror: unable to open "))
}

// RepositoryAbove says whether dir or a directory above it holds a repository's entry, by the disk alone. An error means
// that it cannot be told.
func RepositoryAbove(w base.World, dir string) (bool, error) {
	at, err := base.PhysicalPath(w.FS, w.Cwd, dir)
	if err != nil {
		return false, err
	}
	for ; ; at = at[:strings.LastIndexByte(at, '/')] {
		if _, err := w.FS.Lstat(at + "/.git"); err == nil {
			return true, nil
		} else if !base.NothingThere(err) {
			return false, err
		}
		if at == "" {
			return false, nil
		}
	}
}
