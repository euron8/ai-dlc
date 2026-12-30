package hooks

import (
	"io/fs"
	"slices"
	"strings"

	"ai-dlc/internal/base"
)

// remedPlaceOf resolves an edit's path. A relative one is taken from the project's root. The path is resolved
// both with its ".." cut out as text and as the system walks it; when the system walks to no place that form is left
// out.
func remedPlaceOf(w base.World, raw string) remedPlace {
	abs := raw
	if !strings.HasPrefix(abs, "/") {
		abs = strings.TrimSuffix(w.Root, "/") + "/" + raw
	}
	p := remedPlace{Raw: raw, Lex: remedCollapse(abs)}
	add := func(to *[]remedForm, form remedForm, ok bool) {
		if ok && !slices.Contains(*to, form) {
			*to = append(*to, form)
		}
	}
	form, ok := remedNamed(w, p.Lex)
	add(&p.Named, form, ok)
	at := strings.TrimRight(abs, "/")
	if cut := strings.LastIndexByte(at, '/'); cut >= 0 && !remedDots(at[cut+1:]) {
		form, ok = remedResolve(w, at[:cut])
		add(&p.Named, form.under(at[cut:]), ok)
	}
	for _, text := range []string{p.Lex, abs} {
		form, ok = remedResolve(w, text)
		add(&p.Leads, form, ok)
	}
	return p
}

func remedDots(name string) bool { return name == "." || name == ".." }

// remedResolve is where an absolute path leads, every link followed. A name the resolver gives no answer for is
// kept as given under the place its directory leads to: one that is not there, or one whose directory may not be
// listed. ok is false when a "." or ".." cannot be taken.
func remedResolve(w base.World, abs string) (form remedForm, ok bool) {
	links := remedMaxLinks
	return remedWalk(w, abs, &links)
}

// remedMaxLinks is how many links one path may pass through where the resolver gives no answer. No system it runs on
// passes through more, so what is behind a further one is a file nobody can open by that path.
const remedMaxLinks = 40

func remedWalk(w base.World, abs string, links *int) (remedForm, bool) {
	abs = strings.TrimRight(abs, "/")
	if abs == "" {
		return remedForm{Asked: "/", Held: "/"}, true
	}
	if held, asked, err := base.PhysicalPathAsked(w.FS, w.Cwd, abs); err == nil {
		return remedForm{Asked: asked, Held: held}, true
	}
	cut := strings.LastIndexByte(abs, '/')
	name := abs[cut+1:]
	dir, ok := remedWalk(w, abs[:cut], links)
	if !ok {
		return remedForm{}, false
	}
	if remedDots(name) {
		if st, err := w.FS.Stat(dir.Held); err != nil || !st.IsDir {
			return remedForm{}, false
		}
		if name == ".." {
			dir = remedForm{Asked: remedDirOf(dir.Asked), Held: remedDirOf(dir.Held)}
		}
		return dir, true
	}
	at := dir.under("/" + name)
	if st, err := w.FS.Lstat(at.Held); err != nil || !st.IsLink || *links == 0 {
		return at, true
	}
	*links--
	to, err := w.FS.Readlink(at.Held)
	if err != nil {
		return at, true
	}
	if !strings.HasPrefix(to, "/") {
		to = strings.TrimSuffix(dir.Held, "/") + "/" + to
	}
	return remedWalk(w, to, links)
}

// remedNamed is where an absolute path with no ".." names a file: the deepest directory that is there resolved, and
// the names after it as given, a link that is no directory among them.
func remedNamed(w base.World, abs string) (remedForm, bool) {
	dir, rest := abs, ""
	for dir != "" {
		if st, err := w.FS.Stat(dir); err == nil && st.IsDir {
			break
		}
		cut := strings.LastIndexByte(dir, '/')
		dir, rest = dir[:cut], dir[cut:]+rest
	}
	form, ok := remedResolve(w, dir)
	return form.under(rest), ok
}

// remedRegular says whether a path leads to a plain file: reading anything else could wait for ever.
func remedRegular(w base.World, path string) bool {
	st, err := w.FS.Stat(path)
	return err == nil && st.IsRegular
}

// remedDirForm is a directory as the system resolves it; ok is false for a path that is no directory.
func remedDirForm(w base.World, dir string) (remedForm, bool) {
	if st, err := w.FS.Stat(dir); err != nil || !st.IsDir {
		return remedForm{}, false
	}
	return remedResolve(w, dir)
}

// remedLook is the project's files for the pick of the live gate. A verdict file that cannot be looked at is no pass
// there, and must not keep the others from being judged.
type remedLook struct{ base.FS }

func (l remedLook) Stat(path string) (base.Info, error) {
	st, err := l.FS.Stat(path)
	if err != nil {
		err = fs.ErrNotExist
	}
	return st, err
}

// remedProduct is a lead's edit of product code: the tree it is in and the path inside it.
type remedProduct struct{ Tree, Rel string }

// remedProductOf says whether the path is product code of the project or of one of its worktrees. A file in a tree is
// judged by its own name, link or not; only a name outside every tree is judged by the file it leads to. Whatever
// cannot be told is not product code. Where git does not list the worktrees they are read from its records on disk;
// unsure is why a tree may be missing there, and is "" for product code and for a path that is in a known tree, and not
// under its .claude/worktrees/, in every way it was judged. Some readers of git's list stop at its first line that is not UTF-8 text and names no tree: a path is
// judged by the trees they see too.
func remedProductOf(w base.World, place remedPlace, root string) (product remedProduct, ok bool, unsure string) {
	if root == "" {
		return remedProduct{}, false, ""
	}
	trees, sound := []string{root}, []string{root}
	listed, inTree, open := false, false, false // open: in one of its ways the path can be in a tree that is not known
	for i, form := range append(slices.Clone(place.Named), place.Leads...) {
		if i >= len(place.Named) && inTree {
			break
		}
		rel, in := form.within(root)
		if in && remedOwnTree(rel) {
			inTree = true
			continue
		}
		if !listed {
			listed = true
			var dirs []string
			seen := 0
			if out := base.Git(w, root, "worktree", "list", "--porcelain"); out.Err == nil && out.Exit == 0 {
				dirs, seen = remedWorktrees(string(out.Stdout))
			} else {
				if dirs, unsure = remedTreesOnDisk(w, root); unsure != "" {
					unsure = "git did not list the worktrees" + base.GitSaid(out) + "; " + unsure
				}
				seen = len(dirs)
			}
			for i, d := range dirs {
				if t, ok := remedDirForm(w, d); ok {
					trees = append(trees, t.Held)
					if i < seen {
						sound = append(sound, t.Held)
					}
				}
			}
		}
		tree := remedLongest(form.Held, trees)
		if tree == "" {
			open = true
			continue
		}
		inTree = true
		for _, tree := range slices.Compact([]string{tree, remedLongest(form.Held, sound)}) {
			if tree == "" {
				continue
			}
			rel, _ = form.within(tree)
			open = open || strings.HasPrefix(rel, ".claude/worktrees/")
			if !remedMayBeProduct(rel) || remedInConflict(w, form.Asked) {
				continue
			}
			if roots, err := base.ArtifactScanRoots(w, w.Root, ""); err == nil && remedInRoots(rel, roots) {
				continue
			}
			return remedProduct{Tree: tree, Rel: rel}, true, ""
		}
	}
	if !open {
		unsure = ""
	}
	return remedProduct{}, false, unsure
}

func remedInConflict(w base.World, path string) bool {
	if !remedRegular(w, path) {
		return false
	}
	data, err := w.FS.ReadFile(path)
	return err == nil && remedConflict(data)
}
