package update

import (
	"errors"
	"regexp"
	"slices"
	"strings"

	"ai-dlc/internal/record"
)

// A commit can name two entries and change a file both have receipts on. When every change it makes to the
// file of one entry stands where the other entry's text is, it answers for the other one.

// ledgerSpot is a theirs_has or theirs_lacks receipt placed at theirs: the entry it belongs to, the file it
// reads and the texts it looks for.
type ledgerSpot struct {
	Entry, Path string
	Texts       []string
}

// ledgerSpan is a commit that names the entry: its message, and the changes to the entry's own files that
// `git diff-tree --stdin -m -r -p -U0` prints for it, or for the whole release it cuts.
type ledgerSpan struct {
	Message string
	Diff    []byte
}

// ledgerKey is what an entry goes by in a commit's message: its id, or its whole label when it has none.
func ledgerKey(label string) string {
	if id := record.LedgerEntryID(label); id != "" {
		return id
	}
	return label
}

// ledgerPlace finds the file a receipt's path means at theirs: the path itself, or the one file of the
// distribution with its name. ok is false when there is no such file or more than one.
func ledgerPlace(path string, files []string) (at string, ok bool) {
	if path == "" || strings.Contains(path, `\`) {
		return "", false
	}
	base := path[strings.LastIndexByte(path, '/')+1:]
	n := 0
	for _, f := range files {
		if f == path || strings.HasPrefix(f, strings.TrimSuffix(path, "/")+"/") {
			return path, true
		}
		if f[strings.LastIndexByte(f, '/')+1:] == base {
			at = f
			n++
		}
	}
	if n != 1 {
		return "", false
	}
	return at, true
}

// ledgerNamesWhole says whether a message holds key where it does not go on into a longer id. A full stop
// behind it that ends a sentence is no part of an id.
func ledgerNamesWhole(message, key string) bool {
	if key == "" {
		return false
	}
	idByte := func(i int, dot bool) bool {
		if i >= len(message) {
			return false
		}
		c := message[i]
		return c >= '0' && c <= '9' || c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c == '_' || c == '-' || dot && c == '.'
	}
	for from := 0; ; from++ {
		at := strings.Index(message[from:], key)
		if at < 0 {
			return false
		}
		from += at
		end := from + len(key)
		if !idByte(end, true) || message[end] == '.' && !idByte(end+1, false) {
			return true
		}
	}
}

// ledgerChange holds the lines a commit adds to or takes out of one file, against one of its parents.
type ledgerChange struct {
	Path  string
	Lines []string
}

var (
	errLedgerDiffPath = errors.New("the diff names a file this program did not ask for")
	ledgerCommitLine  = regexp.MustCompile(`^(?:[0-9a-f]{40}|[0-9a-f]{64})$`)
)

// ledgerChanges reads a diff that was asked for paths and nothing else.
func ledgerChanges(diff []byte, paths []string) ([]ledgerChange, error) {
	var (
		out    []ledgerChange
		first  int // the first change against the parent being read
		now    = -1
		inHunk bool
	)
	for _, l := range strings.Split(string(diff), "\n") {
		switch {
		case ledgerCommitLine.MatchString(l):
			first, now, inHunk = len(out), -1, false
		case strings.HasPrefix(l, "diff --git "):
			i := slices.IndexFunc(paths, func(p string) bool { return l == "diff --git a/"+p+" b/"+p })
			if i < 0 {
				return nil, errLedgerDiffPath
			}
			inHunk = false
			// A file that turned into a link is printed twice: taken out, then added.
			now = slices.IndexFunc(out[first:], func(c ledgerChange) bool { return c.Path == paths[i] })
			if now >= 0 {
				now += first
				continue
			}
			now, out = len(out), append(out, ledgerChange{Path: paths[i]})
		case strings.HasPrefix(l, "@@"):
			inHunk = now >= 0
		case inHunk && (strings.HasPrefix(l, "+") || strings.HasPrefix(l, "-")):
			out[now].Lines = append(out[now].Lines, l[1:])
		}
	}
	return out, nil
}

// ledgerAttributed says whether all the commits that name an entry answer for other entries, and for which.
// mine are the entry's own receipts, all of them; others are those of every other open entry. There must be
// a change, no change may hold a text of mine, and each must hold a text that an entry the same commit names
// in full looks for in the same file.
func ledgerAttributed(mine, others []ledgerSpot, commits []ledgerSpan) (to []string, ok bool, err error) {
	var paths []string
	for _, m := range mine {
		paths = ledgerAdd(paths, m.Path)
	}
	some := false
	for _, c := range commits {
		changes, err := ledgerChanges(c.Diff, paths)
		if err != nil {
			return nil, false, err
		}
		for _, ch := range changes {
			some = true
			if slices.ContainsFunc(mine, ch.holds) {
				return nil, false, nil
			}
			found := false
			for _, o := range others {
				if ch.holds(o) && ledgerNamesWhole(c.Message, o.Entry) {
					found, to = true, ledgerAdd(to, o.Entry)
				}
			}
			if !found {
				return nil, false, nil
			}
		}
	}
	return to, some, nil
}

// holds says whether a changed line holds a text the receipt looks for in this file.
func (c ledgerChange) holds(s ledgerSpot) bool {
	return s.Path == c.Path && slices.ContainsFunc(c.Lines, func(l string) bool {
		return slices.ContainsFunc(s.Texts, func(t string) bool { return strings.Contains(l, t) })
	})
}
