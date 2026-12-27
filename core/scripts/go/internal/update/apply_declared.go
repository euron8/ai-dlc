package update

import (
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"ai-dlc/internal/base"
)

// applyReleaseFS reads files of one commit, by their paths in the distribution.
type applyReleaseFS struct {
	base.FS
	d   *Dist
	ref string
}

func (f applyReleaseFS) ReadFile(at string) ([]byte, error) {
	data, there, err := f.d.Show(f.ref, strings.TrimPrefix(at, "/"))
	if err == nil && !there {
		err = fs.ErrNotExist
	}
	return data, err
}

// ApplyDeclared is the project paths of every core file theirs declares, sorted.
func ApplyDeclared(d *Dist, theirs string) ([]string, error) {
	files, err := applyRelease(d, theirs)
	if err != nil {
		return nil, err
	}
	declared, err := applyDeclaredIn(d, theirs, files)
	var out []string
	for _, f := range declared {
		out = append(out, f.Project)
	}
	slices.Sort(out)
	return out, err
}

// applyDeclaredIn is the declared files by both their paths. The release's own list says what is core; every program
// under core/scripts is, and of a test all but its files in the first level whose names begin with a dot, which no
// install copies. A list that names none of the files is an error.
func applyDeclaredIn(d *Dist, theirs string, files map[string]DistFile) (out []applyFile, err error) {
	w := d.w
	w.Root, w.FS = "", applyReleaseFS{d.w.FS, d, theirs}
	globs, _, err := base.CoreGlobs(w)
	if err != nil {
		return nil, fmt.Errorf("which files are core at %s cannot be told: %w", base.ShownName(theirs), err)
	}
	other := false
	for core := range files {
		if test, isTest := strings.CutPrefix(core, "core/fixtures/"); isTest {
			name, rest, _ := strings.Cut(test, "/")
			if _, here := files["core/fixtures/"+name+"/.dist-only"]; here || rest == "" || strings.HasPrefix(rest, ".") {
				continue
			}
		}
		rel, placed := base.MapToInstalled(core)
		if !placed || !strings.HasPrefix(core, "core/") {
			continue
		}
		if _, is := base.IsCore(globs, rel); !is && !strings.HasPrefix(core, applyScriptsCore) {
			continue
		}
		other = other || !applyLate(core)
		out = append(out, applyFile{Core: core, Project: rel, Theirs: applyReleaseSide(files, core)})
	}
	if !other {
		return nil, errors.New("the release's list of core files names none of its files, so nothing can be told missing")
	}
	slices.SortFunc(out, func(a, b applyFile) int { return strings.Compare(a.Core, b.Core) })
	return out, nil
}

// missing is the declared files that the project does not hold as files. The Go tree is judged whole, elsewhere.
func (a *applyPull) missing(files map[string]DistFile) (out []applyFile, err error) {
	declared, err := applyDeclaredIn(a.refs.Dist, a.refs.Theirs, files)
	if err != nil {
		return nil, err
	}
	for _, f := range declared {
		if strings.HasPrefix(f.Core, applyGoTreeCore) {
			continue
		}
		info, there, err := a.refs.Proj.Stat(f.Project)
		if err != nil {
			return nil, err
		}
		if !there || !info.IsRegular {
			out = append(out, f)
		}
	}
	return out, nil
}

// modes is the core files the project holds in another mode than theirs.
func (a *applyPull) modes(files map[string]DistFile) (out []applyFile, err error) {
	for core := range files {
		if !strings.HasPrefix(core, "core/") || strings.HasPrefix(core, applyGoTreeCore) {
			continue
		}
		rel, placed := base.MapToInstalled(core)
		theirs := applyReleaseSide(files, core)
		if !placed || theirs.Mode == "" {
			continue
		}
		info, there, err := a.refs.Proj.Stat(rel)
		if err != nil {
			return nil, err
		}
		if !there || !info.IsRegular || (info.Mode&0o100 != 0) == (theirs.Mode == "755") {
			continue
		}
		out = append(out, applyFile{Core: core, Project: rel, Theirs: theirs})
	}
	slices.SortFunc(out, func(a, b applyFile) int { return strings.Compare(a.Core, b.Core) })
	return out, nil
}

// strays removes what an older engine left when it took a directory of programs for a file: scripts/ai-dlc/<dir>/
// <dir>.incoming.<digits>, a plain file, in a directory the release has.
func (a *applyPull) strays(files map[string]DistFile) error {
	seen := map[string]bool{}
	for _, core := range applyKeys(files) {
		rest, under := strings.CutPrefix(core, applyScriptsCore)
		dir, _, deeper := strings.Cut(rest, "/")
		if !under || !deeper || seen[dir] {
			continue
		}
		seen[dir] = true
		at := "scripts/ai-dlc/" + dir
		info, there, err := a.refs.Proj.Stat(at)
		if err != nil {
			return err
		}
		if !there || !info.IsDir {
			continue
		}
		root, err := a.refs.Proj.Path(at)
		if err != nil {
			return err
		}
		names, err := a.w.FS.ReadDir(root)
		if err != nil {
			return err
		}
		for _, n := range names {
			digits, is := strings.CutPrefix(n, dir+".incoming.")
			if !is || digits == "" || strings.Trim(digits, "0123456789") != "" {
				continue
			}
			info, there, err := a.refs.Proj.Lstat(at + "/" + n)
			if err != nil {
				return err
			}
			if !there || !info.IsRegular {
				continue
			}
			// Its name alone is no proof: what that engine left is git's listing of the directory.
			text, err := a.w.FS.ReadFile(root + "/" + n)
			if err != nil {
				return fmt.Errorf("%s could not be read: %w", base.ShownName(at+"/"+n), err)
			}
			first, _, _ := strings.Cut(string(text), "\n\n")
			if !strings.HasPrefix(first, "tree ") || !strings.HasSuffix(first, ":core/scripts/"+dir) {
				continue
			}
			a.rep.Wrote = true
			if err := a.w.FS.Remove(root + "/" + n); err != nil {
				return fmt.Errorf("%s could not be removed: %w", base.ShownName(at+"/"+n), err)
			}
			a.rep.Rows = append(a.rep.Rows, applyRowOf(ApplyResolved, "stray-removed", at+"/"+n, "an older engine left it inside the directory; no release has it"))
		}
	}
	return nil
}

func applyKeys(files map[string]DistFile) (names []string) {
	for n := range files {
		names = append(names, n)
	}
	slices.Sort(names)
	return names
}
