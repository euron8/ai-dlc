package record

import (
	"bytes"
	"fmt"
	"path"
	"sort"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
)

// SprintPair is one entry key with the story file it declares.
type SprintPair struct {
	Key, File string
}

// SprintHistory is what the commits of the implementation view added or removed since the sprint's stories
// directory was created. Since is always set: an answer with nothing added or removed is still an answer.
type SprintHistory struct {
	Since  string       // the commit that created the stories directory
	Files  []string     // each declared file some commit added or removed, sorted
	Pairs  []SprintPair // with keys asked for: each (key, file) pair some commit added or removed, sorted
	Window []SprintPair // with keys and a base: each pair some version from the base through the ref carries
}

// SprintStoryAt is one story's status at a commit, and the status of the entry that names it there. An
// empty status is an absence and the reason says why.
type SprintStoryAt struct {
	Tracked     bool   // the story file is tracked at the commit
	Status      string // the story file's own status
	How         string // the grammar that answered, or why there is no status
	RowStatus   string // the status of the one entry that resolves to the story
	RowKey      string // that entry's key
	RowLine     int
	RowWhy      string // why there is no row status
	ViewMissing bool   // the view gave no answer at the commit (RowWhy says which way)
}

// sprintRefObject is one answer of git's batch reader.
type sprintRefObject struct {
	Kind string // blob, tree, commit, tag; "" when the name is of nothing
	Data []byte // the content; nil for a header-only reading
}

// sprintBatchParse reads the answers git gives, in order, to n names. With content each answer is a header
// line, the bytes and a line feed; a name of nothing answers one line ending in "missing".
func sprintBatchParse(out []byte, n int, content bool) ([]sprintRefObject, error) {
	objs := make([]sprintRefObject, 0, n)
	for len(objs) < n {
		nl := bytes.IndexByte(out, '\n')
		if nl < 0 {
			return nil, fmt.Errorf("git answered %d of %d names", len(objs), n)
		}
		hdr := strings.Split(string(out[:nl]), " ")
		out = out[nl+1:]
		switch {
		case len(hdr) >= 2 && hdr[len(hdr)-1] == "missing":
			objs = append(objs, sprintRefObject{})
		case len(hdr) == 3:
			o := sprintRefObject{Kind: hdr[1]}
			if content {
				size, err := strconv.Atoi(hdr[2])
				if err != nil || size < 0 || size+1 > len(out) {
					return nil, fmt.Errorf("git answered %q", strings.Join(hdr, " "))
				}
				o.Data = out[:size]
				out = out[size+1:]
			}
			objs = append(objs, o)
		default:
			return nil, fmt.Errorf("git answered %q", strings.Join(hdr, " "))
		}
	}
	return objs, nil
}

// sprintRefPathOK reports whether a path can be asked of a commit: inside the tree, and on one line.
func sprintRefPathOK(rel string) bool {
	return rel != "" && rel != "." && !strings.HasPrefix(rel, "..") && !strings.HasPrefix(rel, "/") && !strings.Contains(rel, "\n")
}

// sprintTreeNames reads a one-level listing (records ending in a zero byte) and gives the base names of the
// files directly inside dir.
func sprintTreeNames(out []byte, dir string) []string {
	var names []string
	for _, rec := range strings.Split(string(out), "\x00") {
		meta, p, ok := strings.Cut(rec, "\t")
		if !ok {
			continue
		}
		f := strings.Split(meta, " ")
		if len(f) >= 2 && f[1] == "blob" && path.Dir(p) == dir {
			names = append(names, path.Base(p))
		}
	}
	sort.Strings(names)
	return names
}

// sprintPairsOf lists the (key, file) pairs of a view's text: the entries that declare a file.
func sprintPairsOf(s *SprintSchema, data []byte) map[SprintPair]bool {
	out := map[SprintPair]bool{}
	_, entries := sprintParseEntries(s, sprintFold(string(data)))
	for _, e := range entries {
		if f := e.Fields["file"]; f != "" {
			out[SprintPair{e.Key, f}] = true
		}
	}
	return out
}

func sprintFilesOf(pairs map[SprintPair]bool) map[string]bool {
	out := map[string]bool{}
	for p := range pairs {
		out[p.File] = true
	}
	return out
}

// sprintHistoryStep is one commit of the walk: the view's pairs there and at its first parent.
type sprintHistoryStep struct {
	Commit    string
	Cur, Prev map[SprintPair]bool
}

// sprintHistoryDecide collects what the walk's commits added or removed. Only the symmetric difference of
// each commit against its first parent counts: a value every version carried unchanged was never added or
// removed. retired holds the values the creating commit removed that were an earlier sprint's stories: the
// roll retired them, and they are not this sprint's.
func sprintHistoryDecide(steps []sprintHistoryStep, born string, retired map[string]bool) (files []string, pairs []SprintPair) {
	namedFiles := map[string]bool{}
	namedPairs := map[SprintPair]bool{}
	for _, st := range steps {
		cur, prev := sprintFilesOf(st.Cur), sprintFilesOf(st.Prev)
		dropped := map[string]bool{}
		for v := range sprintSymDiff(cur, prev) {
			if st.Commit == born && retired[v] {
				dropped[v] = true
				continue
			}
			namedFiles[v] = true
		}
		for p := range sprintSymDiff(st.Cur, st.Prev) {
			if !dropped[p.File] {
				namedPairs[p] = true
			}
		}
	}
	return sprintSortedKeysOf(namedFiles), sprintSortedPairs(namedPairs)
}

func sprintSymDiff[K comparable](a, b map[K]bool) map[K]bool {
	out := map[K]bool{}
	for k := range a {
		if !b[k] {
			out[k] = true
		}
	}
	for k := range b {
		if !a[k] {
			out[k] = true
		}
	}
	return out
}

func sprintSortedPairs(set map[SprintPair]bool) []SprintPair {
	out := make([]SprintPair, 0, len(set))
	for p := range set {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Key != out[j].Key {
			return out[i].Key < out[j].Key
		}
		return out[i].File < out[j].File
	})
	return out
}

// sprintRowHit is one entry that resolves to the story asked about.
type sprintRowHit struct {
	Key, Status string
	HasStatus   bool
	Line        int
}

// sprintRowDecide fills the row half of a story's status at a commit from the entries that resolve to it.
func sprintRowDecide(at *SprintStoryAt, hits []sprintRowHit, viewRel, storyRel, short string, sprint int) {
	switch {
	case len(hits) == 0:
		at.RowWhy = fmt.Sprintf("no entry of %s (sprint %d) names %s at %s", base.ShownName(viewRel), sprint, base.ShownName(storyRel), short)
	case len(hits) > 1:
		keys := make([]string, len(hits))
		for i, h := range hits {
			keys[i] = h.Key
		}
		at.RowWhy = fmt.Sprintf("%d entries of %s name %s (%s)", len(hits), base.ShownName(viewRel), base.ShownName(storyRel), strings.Join(keys, ", "))
	case !hits[0].HasStatus:
		at.RowWhy = fmt.Sprintf("entry %s carries no `status:` (line %d)", hits[0].Key, hits[0].Line)
	default:
		at.RowStatus, at.RowKey, at.RowLine = hits[0].Status, hits[0].Key, hits[0].Line
	}
}

func sprintShort(sha string) string {
	if len(sha) > 12 {
		return sha[:12]
	}
	return sha
}

// sprintItoa writes a number.
func sprintItoa(n int) string { return strconv.Itoa(n) }
