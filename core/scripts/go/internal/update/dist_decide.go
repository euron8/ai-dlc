package update

import (
	"bytes"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
)

// DistFile is one file of a commit's tree.
type DistFile struct{ Path, Mode, Blob string }

// DistChange is one path that differs between two commits: 'A', 'D', 'M' or 'T'. A rename is a D and an A.
type DistChange struct {
	Status byte
	Path   string
}

// DistGitVars is base.GitVars: every git this package starts has them dropped, and a caller that starts a shell of its
// own drops the same ones.
func DistGitVars() []string { return base.GitVars() }

// distEntry is one line of a tree listing. bad: the tree names it and its object is not there to read, or it
// is a commit of another repository.
type distEntry struct {
	mode, kind, id string
	bad            bool
}

// distTree is a whole commit's tree by exact path, directories included.
type distTree struct {
	files   []DistFile
	entries map[string]distEntry
}

// distParseTree reads what `git ls-tree -r -t -l -z --full-tree` wrote. A line of any other shape is an error.
func distParseTree(out []byte) (distTree, error) {
	t := distTree{entries: map[string]distEntry{}}
	if len(out) > 0 && out[len(out)-1] != 0 {
		return distTree{}, errors.New("the tree listing is cut off")
	}
	for _, line := range bytes.Split(out, []byte{0}) {
		if len(line) == 0 {
			continue
		}
		head, path, ok := strings.Cut(string(line), "\t")
		f := base.FieldsBlank(head)
		if !ok || path == "" || len(f) != 4 || !distIsID(f[2]) {
			return distTree{}, fmt.Errorf("a line of the tree listing cannot be read: %s", base.ShownName(string(line)))
		}
		e := distEntry{mode: f[0], kind: f[1], id: f[2]}
		switch e.kind {
		case "tree":
		case "blob":
			_, err := strconv.ParseInt(f[3], 10, 64) // git writes BAD for an object it has not got
			e.bad = err != nil
		default:
			e.bad = true
		}
		if _, twice := t.entries[path]; twice {
			return distTree{}, fmt.Errorf("the tree names %s twice", base.ShownName(path))
		}
		t.entries[path] = e
		if e.kind != "tree" {
			t.files = append(t.files, DistFile{Path: path, Mode: e.mode, Blob: e.id})
		}
	}
	return t, nil
}

// find is the entry spelled exactly path. A directory answers to its name with a slash after it as well.
func (t distTree) find(path string) (e distEntry, present bool, err error) {
	if path == "" || strings.IndexByte(path, 0) >= 0 {
		return distEntry{}, false, fmt.Errorf("%s names no path of a release", base.ShownName(path))
	}
	e, present = t.entries[path]
	if !present && strings.HasSuffix(path, "/") {
		e, present = t.entries[path[:len(path)-1]]
		present = present && e.kind == "tree"
	}
	if present && e.bad {
		return distEntry{}, false, fmt.Errorf("the release names %s and its object cannot be read", base.ShownName(path))
	}
	return e, present, nil
}

// distIsID says whether s is a full object id.
func distIsID(s string) bool {
	if len(s) != 40 {
		return false
	}
	for i := 0; i < len(s); i++ {
		if !base.IsDigitC(s[i]) && (s[i] < 'a' || s[i] > 'f') {
			return false
		}
	}
	return true
}

// distUnder says whether path is one of the given places or below one. A place that ends in a slash is a
// directory: a file of that name is not it. No place at all is everywhere.
func distUnder(path string, under []string) bool {
	for _, u := range under {
		dir := strings.TrimSuffix(u, "/") + "/"
		if path == u || strings.HasPrefix(path, dir) {
			return true
		}
	}
	return len(under) == 0
}

// distDiff is what changed from a to b, in the order of the paths' bytes.
func distDiff(a, b distTree, under []string) []DistChange {
	was := map[string]DistFile{}
	for _, f := range a.files {
		was[f.Path] = f
	}
	var out []DistChange
	add := func(status byte, path string) {
		if distUnder(path, under) {
			out = append(out, DistChange{Status: status, Path: path})
		}
	}
	for _, f := range b.files {
		old, ok := was[f.Path]
		delete(was, f.Path)
		switch {
		case !ok:
			add('A', f.Path)
		case old.Mode[:3] != f.Mode[:3]:
			add('T', f.Path)
		case old != f:
			add('M', f.Path)
		}
	}
	for path := range was {
		add('D', path)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}
