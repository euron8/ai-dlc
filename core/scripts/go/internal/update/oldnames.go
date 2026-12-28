package update

import (
	"bytes"
	"fmt"
	"io"
	"slices"
	"sort"
	"strings"

	"ai-dlc/internal/base"
)

// ReplacedVerb lists where a project's own files still name a script, hook or test of ours that a release deleted, and what
// took its place.
const ReplacedVerb = "replaced"

// oldNamesLocal may register an old hook, and git is usually told to ignore it.
const oldNamesLocal = ".claude/settings.local.json"

func init() {
	base.Register(base.Verb{Name: ReplacedVerb, Usage: oldNamesUsage, Run: OldNames})
}

// OldNames reads and writes nothing. It judges every file git tracks or would track, and the local settings, less the files
// that we install: those of the release the stamp names, and those of --theirs, for a call in a pull that has written the
// new files and not yet moved the stamp. The release is read from --dist, else from the clone the last pull left. Exit 0
// with Values["outcome"] "found" or "none", which is also the first line; 2, with nothing on standard output, when
// anything could not be read.
func OldNames(w base.World, args []string) base.Result {
	a, ok := oldNamesParse(args)
	if !ok {
		return base.Usage(w, ReplacedVerb)
	}
	if a.Root == "" {
		a.Root = w.Cwd // as `latest`: w.Root follows the program
	}
	rows := base.ReplacedAll()
	r, troubles := oldNamesRead(w, a, rows, base.ShippedTestNames())
	if len(troubles) > 0 {
		for _, t := range troubles {
			fmt.Fprintf(w.Stderr, "REFUSED: %s: %s\n", ReplacedVerb, t)
		}
		return base.Result{Exit: 2}
	}
	if _, err := io.WriteString(w.Stdout, r.Text(rows)); err != nil {
		return base.Refuse(w, "%s: the answer could not be written: %v", ReplacedVerb, err)
	}
	return base.Result{Values: map[string]string{"outcome": r.Outcome()}}
}

func oldNamesRead(w base.World, a oldNamesArgs, rows []base.Replacement, tests []string) (r oldNamesReport, troubles []string) {
	stop := func(format string, v ...any) (oldNamesReport, []string) {
		return oldNamesReport{}, []string{fmt.Sprintf(format, v...)}
	}
	p, err := ProjOpen(w, a.Root)
	if err != nil {
		return stop("the project cannot be read: %v", err)
	}
	if _, err := p.OwnGit(); err != nil {
		return stop("%v", err)
	}
	ours, err := oldNamesInstalled(w, p, a)
	if err != nil {
		return stop("which files here are ours cannot be told: %v", err)
	}
	files, err := oldNamesFiles(p)
	if err != nil {
		return stop("%v", err)
	}

	r.Counted = map[string]oldNamesCount{}
	shipped := map[string]bool{}
	for _, t := range tests {
		shipped[t] = true
	}
	dirs, _, err := p.Dirs(strings.TrimSuffix(oldNamesTests, "/"))
	if err != nil {
		troubles = append(troubles, err.Error())
	}
	var left []string
	for _, d := range dirs {
		if name := d[strings.LastIndex(d, "/")+1:]; shipped[name] {
			left = append(left, oldNamesTests+name)
		}
	}
	asShipped := map[string]bool{} // the files in them that are as we shipped them
	if len(left) > 0 {
		if r.Leftovers, r.Look, err = oldNamesLeft(w, p, a, left, asShipped); err != nil {
			troubles = append(troubles, err.Error())
		}
	}

	var mine, regular []string // the files that are here and not ours, and those of them that can be read
	for _, f := range files {
		if ours[f] || asShipped[f] {
			continue
		}
		// A repository inside the project is listed by its directory, with a closing slash when it is not tracked.
		info, there, err := p.Lstat(strings.TrimSuffix(f, "/"))
		switch {
		case err != nil:
			troubles = append(troubles, err.Error())
			continue
		case !there: // tracked, and deleted here
			continue
		case !info.IsRegular:
			r.NotJudged = append(r.NotJudged, base.ShownName(f)+": a link or another repository, not a file")
			mine = append(mine, f)
			continue
		}
		mine, regular = append(mine, f), append(regular, f)
	}

	olds := oldNamesList(rows, tests)
	finder, own := base.NewOldFinder(olds), oldNamesOwn(mine, olds)
	loose := oldNamesLooseOf(rows, tests, own, ours)
	for _, f := range regular {
		text, there, err := p.Read(f)
		if err != nil {
			troubles = append(troubles, err.Error())
			continue
		}
		if !there {
			continue
		}
		if bytes.IndexByte(text, 0) >= 0 {
			r.NotJudged = append(r.NotJudged, base.ShownName(f)+": not text")
			continue
		}
		r.Read++
		hits := finder.FindBut(string(text), func(name string) bool { return own.names(f, name) })
		if kind := oldNamesKind(f, string(text)); kind != "" && !a.All {
			r.Skimmed++
			if len(hits) > 0 {
				c := r.Counted[kind]
				r.Counted[kind] = oldNamesCount{c.Places + len(hits), c.Files + 1}
			}
			continue
		}
		for _, h := range hits {
			r.Hits = append(r.Hits, oldNamesHit{f, h})
		}
		r.May = append(r.May, loose.mays(f, string(text), hits)...)
	}
	return r, troubles
}

// oldNamesLeft parts the project's directories under the names of old tests: those that hold nothing but files we shipped at
// that place in some release up to the ones read, and those that hold anything else. A test that the release to come still has,
// or the installed one when no other is named, is in use and in neither.
func oldNamesLeft(w base.World, p Proj, a oldNamesArgs, dirs []string, asShipped map[string]bool) (left []string, look []oldNamesDir, err error) {
	inDist := func(rel string) string { return "core/fixtures/" + strings.TrimPrefix(rel, oldNamesTests) }
	d, refs, err := oldNamesReleases(w, p, a)
	if err != nil {
		return nil, nil, err
	}
	now, err := d.Files(refs[len(refs)-1])
	if err != nil {
		return nil, nil, err
	}
	dirs = slices.DeleteFunc(slices.Clone(dirs), func(dir string) bool {
		return slices.ContainsFunc(now, func(f DistFile) bool { return strings.HasPrefix(f.Path, inDist(dir)+"/") })
	})
	if len(dirs) == 0 {
		return nil, nil, nil
	}
	cut := d.Git(nil, "rev-parse", "--is-shallow-repository")
	if cut.Err != nil || cut.Exit != 0 {
		return nil, nil, fmt.Errorf("whether %s holds the whole history cannot be told%s", base.ShownName(d.Dir()), distSaid(cut))
	}
	if strings.TrimSuffix(string(cut.Stdout), "\n") != "false" {
		return nil, nil, fmt.Errorf("what the old tests under %s once held cannot be told: %s holds only a part of the history; give --dist a whole clone", oldNamesTests, base.ShownName(d.Dir()))
	}
	places := []string{"--"}
	for _, dir := range dirs {
		places = append(places, ":(literal)"+inDist(dir))
	}
	list := d.Git(nil, append(append([]string{"rev-list"}, refs...), places...)...)
	if list.Err != nil || list.Exit != 0 {
		return nil, nil, fmt.Errorf("the releases that held an old test could not be listed%s", distSaid(list))
	}
	raw := d.Git(list.Stdout, append([]string{"diff-tree", "--stdin", "--root", "-r", "-m", "-z", "--raw", "--no-abbrev", "--no-renames", "--no-commit-id"}, places...)...)
	if raw.Err != nil || raw.Exit != 0 {
		return nil, nil, fmt.Errorf("the files of the old tests could not be listed%s", distSaid(raw))
	}
	shipped, err := oldNamesShipped(string(raw.Stdout))
	if err != nil {
		return nil, nil, err
	}
	for _, dir := range dirs {
		all, err := oldNamesEntries(p, dir, nil)
		if err != nil {
			return nil, nil, err
		}
		var other []string
		for _, f := range all {
			if strings.HasSuffix(f, "/") {
				other = append(other, strings.TrimPrefix(strings.TrimPrefix(f, dir), "/")+"(an empty directory)")
				continue
			}
			if f == dir { // Dirs follows a link, and this does not
				other = append(other, "the directory itself is a link")
				continue
			}
			info, there, err := p.Lstat(f)
			if err != nil {
				return nil, nil, err
			}
			if there && info.IsRegular {
				id, _, err := p.Hash(f)
				if err != nil {
					return nil, nil, err
				}
				if shipped[inDist(f)][id] {
					asShipped[f] = true
					continue
				}
			}
			other = append(other, strings.TrimPrefix(strings.TrimPrefix(f, dir), "/"))
		}
		if len(other) > 0 {
			look = append(look, oldNamesDir{dir + "/", other})
		} else {
			left = append(left, dir+"/")
		}
	}
	return left, look, nil
}

// oldNamesEntries is all that lies at or below rel and is no directory, links and special files included, and each empty
// directory with a slash at its end.
func oldNamesEntries(p Proj, rel string, all []string) ([]string, error) {
	info, there, err := p.Lstat(rel)
	if err != nil || !there {
		return all, err
	}
	if !info.IsDir {
		return append(all, rel), nil
	}
	names, err := p.w.FS.ReadDir(p.root + "/" + rel)
	if err != nil {
		return nil, err
	}
	if len(names) == 0 {
		return append(all, rel+"/"), nil
	}
	sort.Strings(names)
	for _, name := range names {
		if all, err = oldNamesEntries(p, projBelow(rel, name), all); err != nil {
			return nil, err
		}
	}
	return all, nil
}

// oldNamesInstalled is the set of paths here that hold files of ours.
func oldNamesInstalled(w base.World, p Proj, a oldNamesArgs) (map[string]bool, error) {
	d, refs, err := oldNamesReleases(w, p, a)
	if err != nil {
		return nil, err
	}
	ours := map[string]bool{}
	for _, ref := range refs {
		files, err := d.Files(ref)
		if err != nil {
			return nil, err
		}
		oldNamesOurs(ours, files)
	}
	return ours, nil
}

// oldNamesReleases is the repository to read and the full ids of the releases: the installed one, and that of --theirs.
func oldNamesReleases(w base.World, p Proj, a oldNamesArgs) (*Dist, []string, error) {
	s, present, err := StampRead(p)
	if err != nil {
		return nil, nil, fmt.Errorf("%s cannot be read as a stamp: %w", StampRel, err)
	}
	if !present {
		return nil, nil, fmt.Errorf("the project has no %s", StampRel)
	}
	if s.Commit.Value == "" {
		return nil, nil, fmt.Errorf("%s names no commit", StampRel)
	}
	at := a.Dist
	if at == "" {
		var there bool
		if at, there, err = CloneFind(w, p.Root()); err != nil {
			return nil, nil, err
		}
		if !there {
			return nil, nil, fmt.Errorf("the project has no clone of the distribution: name a repository that holds the installed release with --dist")
		}
	} else if at, err = base.PhysicalPath(w.FS, w.Cwd, at); err != nil {
		return nil, nil, err
	}
	d := DistOpen(w, at)
	var refs []string
	for _, ref := range []string{s.Commit.Value, a.Theirs} {
		if ref == "" {
			continue
		}
		id, err := d.Commit(ref)
		if err != nil {
			return nil, nil, err
		}
		refs = append(refs, id)
	}
	return d, refs, nil
}

// oldNamesFiles is what git tracks or would track in the project, and the local settings, in the order of their names.
func oldNamesFiles(p Proj) ([]string, error) {
	out := p.Git(nil, "ls-files", "-z", "--cached", "--others", "--exclude-standard")
	if out.Err != nil || out.Exit != 0 {
		return nil, fmt.Errorf("git could not list the project's files%s", distSaid(out))
	}
	seen := map[string]bool{oldNamesLocal: true} // absent, it is passed over like any file deleted here
	for _, f := range strings.Split(string(out.Stdout), "\x00") {
		if f != "" {
			seen[f] = true
		}
	}
	files := make([]string, 0, len(seen))
	for f := range seen {
		files = append(files, f)
	}
	sort.Strings(files)
	return files, nil
}
