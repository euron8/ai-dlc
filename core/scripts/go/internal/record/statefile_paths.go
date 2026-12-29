package record

import (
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
		return "", errors.New("git rev-parse --git-common-dir: " + base.TrimSpaceC(string(out.Stderr)))
	}
	if !filepath.IsAbs(got) {
		return "", errors.New("git rev-parse --git-common-dir answered a path that is not absolute: " + got)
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
	at, err := base.PhysicalPath(w.FS, w.Cwd, dir)
	if err != nil {
		return false
	}
	for {
		if there, err := AdjudThere(w, at+"/.git"); err != nil || there {
			return false
		}
		if at == "" {
			return true
		}
		at = at[:strings.LastIndexByte(at, '/')]
	}
}
