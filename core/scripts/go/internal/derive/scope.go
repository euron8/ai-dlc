package derive

import (
	"errors"
	"fmt"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// A Gate is the live gate of a tree: the pass whose verdict carries the greatest stamp.
type Gate struct {
	Stem    string   // the live pass's stem; "" when the tree has no conforming verdict
	Verdict string   // the live verdict file's path
	Stems   []string // the stem of every conforming verdict, in name order
}

// rootOf is the root a function works in: the one given, or the World's.
func rootOf(w base.World, root string) string {
	if root == "" {
		root = w.Root
	}
	got, _ := rootPath(w, root)
	return got
}

// rootPath is a root a caller gave as the system resolves it, with no link and no ".." left in it. One that
// is not there is left as given, against the working directory and not cleaned: every read and every command
// on it then fails as the system fails on it. So is one asked for by another name than the stored one: a
// path is under it by the name it was given. An error means it is there, or may be, and cannot be resolved,
// or that it was asked for by another name and through a link or a dot, so that no one text is its path.
func rootPath(w base.World, p string) (string, error) {
	got, held, err := base.PhysicalPathHeld(w.FS, w.Cwd, p)
	if err == nil && held {
		return got, nil
	}
	if err != nil && !base.NothingThere(err) {
		return against(w, p), fmt.Errorf("the root %s cannot be resolved: %v", base.ShownName(p), err)
	}
	at := against(w, p)
	if err == nil {
		if at = strings.TrimRight(at, "/"); !straight(w, at) {
			return at, fmt.Errorf("the root %s cannot be resolved: it is given by another name than the stored one, through a link or a dot; give %s", base.ShownName(p), base.ShownName(got))
		}
	}
	return at, nil
}

// straight says whether an absolute path passes no link, no "." or ".." and no empty name.
func straight(w base.World, p string) bool {
	at := ""
	for _, name := range strings.Split(strings.TrimPrefix(p, "/"), "/") {
		if name == "" || name == "." || name == ".." {
			return false
		}
		at += "/" + name
		if st, err := w.FS.Lstat(at); err == nil && st.IsLink {
			return false
		}
	}
	return true
}

// against is a path as given, a relative one against the working directory.
func against(w base.World, p string) string {
	if strings.HasPrefix(p, "/") {
		return p
	}
	return w.Cwd + "/" + p
}

// resolved is a target or a record a caller gave as the system resolves it, so a name cut from it is the
// name of what is there; one that does not resolve is left as given. A directory whose name cannot be
// resolved, or was asked for by another name than the stored one, ends in "/.": no name is cut from it, so
// it is taken for no sprint directory and nothing in it is left out of a check.
func resolved(w base.World, p string) string {
	got, held, err := base.PhysicalPathHeld(w.FS, w.Cwd, p)
	if err != nil {
		got = against(w, p)
	} else if held {
		return got
	}
	if st, err := w.FS.Stat(got); err == nil && st.IsDir {
		got += "/."
	}
	return got
}

// LiveGate picks the live gate of a tree. No gate directory, or no conforming verdict in it, is no gate,
// not an error; a gate directory or a verdict in it that cannot be read is one.
func LiveGate(w base.World, root string) (Gate, error) {
	dir := rootOf(w, root) + "/" + out + "/" + gateDirName
	names, err := w.FS.ReadDir(dir)
	if base.NothingThere(err) {
		return Gate{}, nil
	}
	if err != nil {
		return Gate{}, err
	}
	var files []string
	for _, n := range names {
		if !strings.HasSuffix(n, verdictSuffix) {
			continue
		}
		st, err := w.FS.Stat(dir + "/" + n)
		if err != nil && !base.NothingThere(err) {
			return Gate{}, err
		}
		if err == nil && !st.IsDir {
			files = append(files, n)
		}
	}
	live, stems := pickLiveGate(files)
	g := Gate{Stem: live, Stems: stems}
	if live != "" {
		g.Verdict = dir + "/" + live + verdictSuffix
	}
	return g, nil
}

// A scoper classifies paths of one tree; the sprint and the live gate are resolved once, on first use.
type scoper struct {
	w       base.World
	root    string
	ready   bool
	current int
	stem    string
}

// resolve reads the current sprint and the live gate. An unresolved root or sprint is an error: a scope is
// never guessed and never defaulted to past.
func (sc *scoper) resolve() error {
	if sc.ready {
		return nil
	}
	if _, err := rootPath(sc.w, sc.root); err != nil {
		return fmt.Errorf("%v. A scope is never guessed.", err)
	}
	n, err := record.SprintNext(sc.w, sc.root)
	if err != nil {
		return fmt.Errorf("the current sprint cannot be resolved (%v). A scope is never guessed.", err)
	}
	gate, err := LiveGate(sc.w, sc.root)
	if err != nil {
		return fmt.Errorf("the live gate cannot be read (%v). A scope is never guessed.", err)
	}
	sc.current, sc.stem, sc.ready = n, gate.Stem, true
	return nil
}

func (sc *scoper) scope(p string) string { return classify(p, sc.stem, sc.current) }

// Scope answers the scope of each root-relative path, one token per path in the order given: HISTORY,
// CURRENT, PAST or LIVING. All or nothing: an empty path, or a sprint that cannot be resolved, is an error
// and no token is returned. No path at all needs no sprint.
func Scope(w base.World, root string, paths []string) ([]string, error) {
	if len(paths) == 0 {
		return nil, nil
	}
	for _, p := range paths {
		if p == "" {
			return nil, errors.New("an empty path was given; no scope was answered")
		}
	}
	sc := &scoper{w: w, root: rootOf(w, root)}
	if err := sc.resolve(); err != nil {
		return nil, err
	}
	tokens := make([]string, len(paths))
	for i, p := range paths {
		tokens[i] = sc.scope(p)
	}
	return tokens, nil
}
