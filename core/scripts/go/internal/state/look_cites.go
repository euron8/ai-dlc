package state

import (
	"errors"
	"fmt"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
	"ai-dlc/internal/shard"
)

const (
	lookCiteFlag    = "--cite"
	lookFindingFlag = "--finding"
	lookContextFlag = "--context"
	lookSubjectFlag = "--subject-dir"
)

// lookGuard judges a file against the protected sets of the trees it may belong to.
type lookGuard struct {
	w    base.World
	sets []record.ProtectedSet
	// lower is each set in small letters: where a name opens a file in any letter case, a file asked for in
	// another case is the same protected file.
	lower []record.ProtectedSet
	root  []string
	cwd   string // where the caller stands
}

// lookGuardFor takes the set of the tree asked about and, when the caller's own project is another one, that
// project's as well: a tree named by a flag does not take a file out of the set that protects it.
func lookGuardFor(l *lookRun) (g lookGuard) {
	g.w, g.cwd = l.w, l.cwd()
	g.add(l.w)
	if l.asked.Root == "" {
		return g
	}
	root, err := base.PhysicalPath(l.w.FS, l.w.Cwd, l.asked.Root)
	if err != nil {
		root = l.asked.Root
	}
	if root != l.w.Root {
		g.add(lookAt(l.asked, root))
	}
	return g
}

func (g *lookGuard) add(w base.World) {
	set := record.ProtectedLoad(w)
	low := record.ProtectedSet{Root: base.LowerASCII(set.Root), BadFile: set.BadFile}
	for _, p := range set.Patterns {
		low.Patterns = append(low.Patterns, base.LowerASCII(p))
	}
	for _, p := range set.Rooted {
		low.Rooted = append(low.Rooted, base.LowerASCII(p))
	}
	for _, p := range set.Excludes {
		low.Excludes = append(low.Excludes, base.LowerASCII(p))
	}
	g.sets, g.lower = append(g.sets, set), append(g.lower, low)
	g.root = append(g.root, w.Root)
}

// asked is a file's whole path from the caller's directory by the names it was asked for: a link in it keeps its
// name, and a step up out of a link goes where the system goes.
func (g lookGuard) asked(file string) (path string, err error) {
	if !strings.HasPrefix(file, "/") {
		file = g.cwd + "/" + file
	}
	for _, part := range strings.Split(file, "/") {
		switch part {
		case "", ".":
			continue
		case "..":
			if path == "" {
				continue
			}
			at, err := g.w.FS.Lstat(path)
			if err != nil {
				return "", err
			}
			if at.IsLink {
				if path, err = base.PhysicalPath(g.w.FS, "/", path); err != nil {
					return "", err
				}
			}
			path, _, _ = lookCutLast(path, "/")
		default:
			path += "/" + part
		}
	}
	return path, nil
}

// trail is a file's whole path as it was asked for, and every path it goes on to, one link at a time, to the file. A
// path stands there twice: by the names asked for, and with every name as its directory holds it.
func (g lookGuard) trail(file string) (paths []string, err error) {
	for range 40 {
		path, err := g.asked(file)
		if err != nil {
			return paths, err
		}
		paths = append(paths, path)
		link := ""
		for i := 1; i <= len(path) && link == ""; i++ {
			if i < len(path) && path[i] != '/' {
				continue
			}
			if at, err := g.w.FS.Lstat(path[:i]); err != nil {
				return paths, err
			} else if at.IsLink {
				link = path[:i]
			}
		}
		held, err := g.held(path)
		if err != nil {
			return paths, err
		}
		paths = append(paths, held)
		if link == "" {
			return paths, nil
		}
		to, err := g.w.FS.Readlink(link)
		if err != nil {
			return paths, err
		}
		if !strings.HasPrefix(to, "/") {
			up, _, _ := lookCutLast(link, "/")
			to = up + "/" + to
		}
		file = to + path[len(link):]
	}
	return paths, errors.New("too many links")
}

// held is a whole path with each name as its directory holds it; a link in it keeps its own name. A directory of the
// tree asked about that cannot be listed does not say how it holds a name, and that is an error.
func (g lookGuard) held(path string) (held string, err error) {
	for i := 1; i <= len(path); i++ {
		if i < len(path) && path[i] != '/' {
			continue
		}
		up, _, _ := lookCutLast(path[:i], "/")
		if up == "" {
			up = "/"
		}
		if _, err := g.w.FS.ReadDir(up); err != nil && g.inside(up) {
			return "", err
		}
		at, err := base.PhysicalFile(g.w.FS, "/", path[:i])
		if err != nil {
			return "", err
		}
		_, name, _ := lookCutLast(at, "/")
		held += "/" + name
	}
	return held, nil
}

// inside says whether a directory is the tree asked about, or stands in it; one that cannot be told is. Of the caller's
// own project, where that is another tree, the resolver itself refuses such a directory.
func (g lookGuard) inside(dir string) bool {
	at, err := base.PhysicalPath(g.w.FS, "/", dir)
	if err != nil {
		return true
	}
	for {
		if same, err := g.w.FS.SameFile(at, g.root[0]); err != nil || same {
			return true
		}
		if at == "/" {
			return false
		}
		if at, _, _ = lookCutLast(at, "/"); at == "" {
			at = "/"
		}
	}
}

// protects says whether a file's lines are withheld: the path it was asked for by is protected, or one that path
// goes on to by a link, or the file at the end, or where it leads cannot be told. path is the first, whole.
func (g lookGuard) protects(file string) (path string, yes bool) {
	names, err := g.trail(file)
	if len(names) == 0 {
		return file, true
	}
	path = names[0]
	if err != nil {
		return path, true
	}
	led, err := base.PhysicalPath(g.w.FS, g.w.Cwd, file)
	if err != nil {
		return path, true
	}
	names = append(names, led)
	for i := range g.sets {
		if g.names(i, names) {
			return path, true
		}
	}
	return path, false
}

func (g lookGuard) names(i int, names []string) bool {
	for _, path := range names {
		for _, p := range []string{lookRel(g.root[i], path), path} {
			if g.sets[i].Protected(p) || g.lower[i].Protected(base.LowerASCII(p)) {
				return true
			}
		}
	}
	return false
}

// LookCites is the verb: the lines a finding cites, or the lines of the cites given. The lines of a protected
// file are not printed: a row names the file and the lines to read.
func LookCites(w base.World, args []string) base.Result {
	l, res, stop := lookStart(w, LookCitesVerb, args, map[string]int{
		lookCiteFlag: lookFlagMany, lookFindingFlag: lookFlagValue, lookContextFlag: lookFlagValue, lookSubjectFlag: lookFlagValue,
	})
	if stop {
		return res
	}
	in := shard.CiteShowInput{Root: l.w.Root, Cites: l.args.Many[lookCiteFlag], Finding: l.args.Value[lookFindingFlag],
		SubjectDir: l.args.Value[lookSubjectFlag]}
	ok := len(l.args.Words) == 1 && len(in.Cites) == 0 || len(l.args.Words) == 0 && len(in.Cites) > 0
	if context, given := l.args.Value[lookContextFlag]; given && context != "0" {
		var is bool
		in.Context, is = lookNumber(context)
		ok = ok && is
	}
	if !ok {
		return base.Usage(w, LookCitesVerb)
	}
	if len(l.args.Words) == 1 {
		in.FindingsPath = l.args.Words[0]
	}
	shown, err := shard.CiteShow(l.w, in)
	if err != nil {
		return base.Refuse(w, "%s: %v", LookCitesVerb, err)
	}
	guard, withheld := lookGuardFor(l), 0
	for _, item := range shown.Items {
		path, protected := "", false
		if item.File != "" {
			path, protected = guard.protects(item.File)
		}
		if protected {
			withheld++
			l.rows.unresolved("%s protected", base.ShownName(item.Cite))
			plan := "PLAN " + l.rel(path)
			if !item.NoSpan {
				plan += fmt.Sprintf(" offset=%d limit=%d", item.A, item.B-item.A+1)
			}
			l.rows.add("%s", plan)
			continue
		}
		for _, row := range lookCiteRows(shard.CiteShowResult{Items: []shard.CiteItem{item}}) {
			l.rows = append(l.rows, lookRow{Text: row, Open: item.State == shard.CiteUnresolved})
		}
	}
	summary := lookLines(shard.CiteShowText(shown))
	last := summary[len(summary)-1]
	if withheld > 0 {
		last += fmt.Sprintf(" (%d withheld as protected)", withheld)
	}
	l.rows.add("%s", last)
	return l.end()
}

// lookCiteRows is a result as the show prints it, less its last line.
func lookCiteRows(r shard.CiteShowResult) []string {
	lines := lookLines(shard.CiteShowText(r))
	return lines[:len(lines)-1]
}
