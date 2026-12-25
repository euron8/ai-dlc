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
	return resolved(w, root)
}

// resolved is a path a caller gave as the system resolves it: no link and no ".." left in it, so what is
// cut from it or compared with it as text is cut from the path the file is at. One that does not resolve
// is left as given, against the working directory and not cleaned: every read and every command on it
// then fails as the system fails on it.
func resolved(w base.World, p string) string {
	if got, err := base.PhysicalPath(w.FS, w.Cwd, p); err == nil {
		return got
	}
	if strings.HasPrefix(p, "/") {
		return p
	}
	return w.Cwd + "/" + p
}

// LiveGate picks the live gate of a tree. No gate directory, or no conforming verdict in it, is no gate,
// not an error.
func LiveGate(w base.World, root string) Gate {
	dir := rootOf(w, root) + "/" + out + "/" + gateDirName
	names, err := w.FS.ReadDir(dir)
	if err != nil {
		return Gate{}
	}
	var files []string
	for _, n := range names {
		if !strings.HasSuffix(n, verdictSuffix) {
			continue
		}
		if st, err := w.FS.Stat(dir + "/" + n); err == nil && !st.IsDir {
			files = append(files, n)
		}
	}
	live, stems := pickLiveGate(files)
	g := Gate{Stem: live, Stems: stems}
	if live != "" {
		g.Verdict = dir + "/" + live + verdictSuffix
	}
	return g
}

// A scoper classifies paths of one tree; the sprint and the live gate are resolved once, on first use.
type scoper struct {
	w       base.World
	root    string
	ready   bool
	current int
	stem    string
}

// resolve reads the current sprint and the live gate. An unresolved sprint is an error: a scope is never
// guessed and never defaulted to past.
func (sc *scoper) resolve() error {
	if sc.ready {
		return nil
	}
	n, err := record.SprintNext(sc.w, sc.root)
	if err != nil {
		return fmt.Errorf("the current sprint cannot be resolved (%v). A scope is never guessed.", err)
	}
	sc.current, sc.stem, sc.ready = n, LiveGate(sc.w, sc.root).Stem, true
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
