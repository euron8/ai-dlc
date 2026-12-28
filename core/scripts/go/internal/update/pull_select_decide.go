package update

import (
	"fmt"
	"strconv"
	"strings"
)

// Which changed files belong to the pull and which are the project's own.

// pullStatusParse reads `git status --porcelain=v1 -z` and `git ls-files -s -z`. A rename or copy is two rows, the
// new path and then the old one, under one pair number. The Work of every row is "-": the caller stores the blobs.
func pullStatusParse(status, index []byte) ([]pullStatusRow, error) {
	blobs := map[string]string{}
	entries, err := pullZeroSplit(index)
	if err != nil {
		return nil, fmt.Errorf("the list of the index: %w", err)
	}
	for _, e := range entries {
		meta, path, ok := strings.Cut(e, "\t")
		f := strings.Split(meta, " ")
		if !ok || path == "" || len(f) != 3 || !pullIsID(f[1]) {
			return nil, fmt.Errorf("the list of the index holds a line that is not an entry")
		}
		if f[2] == "0" {
			blobs[path] = f[1]
		}
	}
	entries, err = pullZeroSplit(status)
	if err != nil {
		return nil, fmt.Errorf("the status: %w", err)
	}
	var rows []pullStatusRow
	add := func(xy, path, pair string) {
		blob := blobs[path]
		if blob == "" {
			blob = "-"
		}
		rows = append(rows, pullStatusRow{XY: xy, Index: blob, Work: "-", Path: path, Pair: pair})
	}
	pairs := 0
	for i := 0; i < len(entries); i++ {
		e := entries[i]
		if len(e) < 4 || e[2] != ' ' {
			return nil, fmt.Errorf("the status holds a line that is not an entry")
		}
		xy, path := e[:2], e[3:]
		if !strings.ContainsAny(xy, "RC") {
			add(xy, path, "-")
			continue
		}
		if i++; i == len(entries) || entries[i] == "" {
			return nil, fmt.Errorf("the status names a renamed file without its old name")
		}
		pairs++
		add(xy, path, strconv.Itoa(pairs))
		add(xy, entries[i], strconv.Itoa(pairs)+"o")
	}
	return rows, nil
}

// pullZeroSplit cuts a NUL-ended list. A list whose last entry does not end was cut short.
func pullZeroSplit(b []byte) ([]string, error) {
	if len(b) == 0 {
		return nil, nil
	}
	if b[len(b)-1] != 0 {
		return nil, fmt.Errorf("it is cut short")
	}
	return strings.Split(string(b[:len(b)-1]), "\x00"), nil
}

// pullSelectIn is what the selection is decided on.
type pullSelectIn struct {
	Before   []pullStatusRow // changed when the pull began
	Now      []pullStatusRow
	Keep     map[string]bool // named by this pull's own records
	Hold     map[string]bool // an override that cannot be told from the project's edit: never taken
	State    []string        // the pipeline's state paths, less the directories a pull may repair; nil: not known
	Ignored  []string        // ignored when the pull began; a directory ends in "/"
	Leftover []string        // directories an interrupted apply left beside the Go tree: never the project's or the pull's
}

// pullSelected is the answer: the rows a commit takes, and two lists of rows left out that the operator is told of.
type pullSelected struct {
	Take         []pullStatusRow
	WasIgnored   []string // untracked, and ignored when the pull began
	NewOverrides []string // named by the pull, but no commit held them when it began
}

// pullSelect takes a changed path that a record of this pull names, that was changed before and whose index entry
// moved since, or that was clean when the pull began and is neither the pipeline's state nor a file ignored then. A file of
// the Go tree is taken though it was ignored then: a commit without it cannot be built, and deliver first refuses a tree that is not the release's.
// Both halves of a rename go together.
func pullSelect(in pullSelectIn) pullSelected {
	before := map[string]pullStatusRow{}
	for _, r := range in.Before {
		before[r.Path] = r
	}
	ignored := pullSet(in.Ignored)
	wasIgnored := func(p string) bool {
		if strings.HasPrefix(p, applyGoTreeRel+"/") {
			return false
		}
		if ignored[p] {
			return true
		}
		for i := 0; i < len(p)-1; i++ {
			if p[i] == '/' && ignored[p[:i+1]] {
				return true
			}
		}
		return false
	}
	newOverride := func(p string) bool {
		b, ok := before[p]
		return ok && (strings.IndexByte("?ARC", b.XY[0]) >= 0 || b.XY[1] == 'R' || b.XY[1] == 'C') && pullIsOverride(p)
	}
	var out pullSelected
	taken, left, pairNow, pairBefore := map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{}
	var now []pullStatusRow
	for _, r := range in.Now {
		if !pullUnder(r.Path, in.Leftover) {
			now = append(now, r)
		}
	}
	for _, r := range now {
		b, was := before[r.Path]
		switch {
		case newOverride(r.Path):
			if in.Keep[r.Path] {
				out.NewOverrides = append(out.NewOverrides, r.Path)
			}
			continue
		case in.Hold[r.Path]:
			continue
		}
		clean := !was && !pullUnder(r.Path, in.State)
		if clean && r.XY == "??" && wasIgnored(r.Path) && !in.Keep[r.Path] {
			left[r.Path] = true
			continue
		}
		if in.Keep[r.Path] || (was && r.Index != b.Index) || clean {
			taken[r.Path] = true
			if g := strings.TrimSuffix(r.Pair, "o"); g != "-" {
				pairNow[g] = true
			}
			if g := strings.TrimSuffix(b.Pair, "o"); was && g != "-" {
				pairBefore[g] = true
			}
		}
	}
	for _, r := range now {
		if newOverride(r.Path) || in.Hold[r.Path] {
			continue
		}
		b, was := before[r.Path]
		if taken[r.Path] || pairNow[strings.TrimSuffix(r.Pair, "o")] || (was && pairBefore[strings.TrimSuffix(b.Pair, "o")]) {
			out.Take = append(out.Take, r)
		} else if left[r.Path] {
			out.WasIgnored = append(out.WasIgnored, r.Path)
		}
	}
	return out
}

// pullIsOverride: p is below the overrides directory of a skill.
func pullIsOverride(p string) bool {
	rest, ok := strings.CutPrefix(p, ".claude/skills/")
	skill, rest, cut := strings.Cut(rest, "/")
	return ok && cut && skill != "" && strings.HasPrefix(rest, "overrides/")
}

// pullUnder: p is one of the paths, or below one of them.
func pullUnder(p string, paths []string) bool {
	for _, d := range paths {
		if d != "" && (p == d || strings.HasPrefix(p, d+"/")) {
			return true
		}
	}
	return false
}

func pullSet(paths []string) map[string]bool {
	m := make(map[string]bool, len(paths))
	for _, p := range paths {
		m[p] = true
	}
	return m
}

// pullUnmerged is the first selected path git has not merged, "" for none.
func pullUnmerged(rows []pullStatusRow) string {
	for _, r := range rows {
		switch r.XY {
		case "UU", "AA", "DD", "AU", "UD", "UA", "DU":
			return r.Path
		}
	}
	return ""
}
