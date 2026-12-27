package release

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
)

// repoTree is this repository's files, each listed and read at most once in a run.
type repoTree struct {
	w     base.World
	lists map[string][]string
	bytes map[string][]byte
}

func newRepoTree(w base.World) *repoTree {
	return &repoTree{w: w, lists: map[string][]string{}, bytes: map[string][]byte{}}
}

// data is a file's bytes, by its path from the root.
func (t *repoTree) data(rel string) ([]byte, error) {
	if b, ok := t.bytes[rel]; ok {
		return b, nil
	}
	in, err := t.w.FS.Stat(repoAt(t.w, rel))
	if err != nil {
		return nil, fmt.Errorf("%s cannot be read: %w", base.ShownName(rel), err)
	}
	if !in.IsRegular {
		return nil, fmt.Errorf("%s is no plain file", base.ShownName(rel))
	}
	b, err := t.w.FS.ReadFile(repoAt(t.w, rel))
	if err != nil {
		return nil, fmt.Errorf("%s cannot be read: %w", base.ShownName(rel), err)
	}
	t.bytes[rel] = b
	return b, nil
}

// text is a file's text. Bytes that are not UTF-8 text are an error.
func (t *repoTree) text(rel string) (string, error) {
	b, err := t.data(rel)
	if err != nil {
		return "", err
	}
	return repoTextOf(rel, b)
}

// has says whether a plain file stands at a path; an error is a path that could not be asked about.
func (t *repoTree) has(rel string) (bool, error) {
	in, err := t.w.FS.Stat(repoAt(t.w, rel))
	if base.NothingThere(err) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("%s cannot be read: %w", base.ShownName(rel), err)
	}
	return in.IsRegular, nil
}

// under is every plain file below a directory, sorted, as paths from the root. A directory that is not there
// has none. A link or a special file on the way is an error: the walk cannot say what it holds.
func (t *repoTree) under(dir string) ([]string, error) {
	if l, ok := t.lists[dir]; ok {
		return l, nil
	}
	in, err := t.w.FS.Lstat(repoAt(t.w, dir))
	if base.NothingThere(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("%s cannot be listed: %w", base.ShownName(dir), err)
	}
	if !in.IsDir {
		return nil, fmt.Errorf("%s is no directory", base.ShownName(dir))
	}
	names, err := t.w.FS.ReadDir(repoAt(t.w, dir))
	if err != nil {
		return nil, fmt.Errorf("%s cannot be listed: %w", base.ShownName(dir), err)
	}
	var out []string
	for _, n := range names {
		p := dir + "/" + n
		in, err := t.w.FS.Lstat(repoAt(t.w, p))
		switch {
		case err != nil:
			return nil, fmt.Errorf("%s cannot be read: %w", base.ShownName(p), err)
		case in.IsDir:
			more, err := t.under(p)
			if err != nil {
				return nil, err
			}
			out = append(out, more...)
		case in.IsRegular:
			out = append(out, p)
		default:
			return nil, fmt.Errorf("%s is neither a plain file nor a directory", base.ShownName(p))
		}
	}
	t.lists[dir] = out
	return out, nil
}

// texts is every file below the directories whose name ends in suffix, with its text, in path order for each
// directory. None at all is an error: a rule that read nothing has judged nothing.
func (t *repoTree) texts(suffix string, dirs ...string) ([]repoFile, error) {
	var out []repoFile
	for _, d := range dirs {
		l, err := t.under(d)
		if err != nil {
			return nil, err
		}
		for _, p := range l {
			if !strings.HasSuffix(p, suffix) {
				continue
			}
			s, err := t.text(p)
			if err != nil {
				return nil, err
			}
			out = append(out, repoFile{Path: p, Text: s})
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no %s file under %s", suffix, strings.Join(dirs, ", "))
	}
	return out, nil
}
