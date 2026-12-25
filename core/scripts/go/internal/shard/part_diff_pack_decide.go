package shard

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"ai-dlc/internal/record"
)

// partDiffFile is one reviewable file and its weight: added plus deleted lines, at least 1.
type partDiffFile struct {
	Path   string
	Weight int
}

// partDiffTestStem is the test grammar, the only one here: `test_<stem>.<ext>`, `<stem>_test.<ext>`,
// `<stem>.test.<ext>`, `<stem>.spec.<ext>`, judged on the base name.
func partDiffTestStem(p string) (stem string, isTest bool) {
	b := p[strings.LastIndexByte(p, '/')+1:]
	name := partDiffNoExt(b)
	if name == b {
		return "", false
	}
	if s, ok := strings.CutPrefix(name, "test_"); ok && s != "" {
		return s, true
	}
	for _, end := range []string{"_test", ".test", ".spec"} {
		if s, ok := strings.CutSuffix(name, end); ok && s != "" {
			return s, true
		}
	}
	return "", false
}

// partDiffNoExt is the base name less its last extension. A name ending in a dot has none.
func partDiffNoExt(b string) string {
	if i := strings.LastIndexByte(b, '.'); i >= 0 && i < len(b)-1 {
		return b[:i]
	}
	return b
}

// partDiffAtom is what the packer moves: a file and the tests paired with it.
type partDiffAtom struct {
	path   string
	weight int
	files  []string
	depth  int
	leaf   bool
}

// key is the group the atom is in at its present depth: `a/b/` for a directory, `a/b/*` for the files directly
// in it, `*` for the files at the root, and the path itself for an atom that stands alone.
func (a partDiffAtom) key() string {
	if a.leaf {
		return a.path
	}
	c := strings.Split(a.path, "/")
	switch {
	case len(c)-1 >= a.depth:
		return strings.Join(c[:a.depth], "/") + "/"
	case len(c) == 1:
		return "*"
	}
	return strings.Join(c[:len(c)-1], "/") + "/*"
}

func partDiffTop(p string) string {
	top, _, _ := strings.Cut(p, "/")
	return top
}

// partDiffPair makes the atoms. A test joins the one non-test file of the diff with its stem under the same
// first path component; with none, or two, it stays an atom of its own.
func partDiffPair(files []partDiffFile) []partDiffAtom {
	type where struct{ top, stem string }
	subjects := map[where][]int{}
	var atoms []partDiffAtom
	for _, f := range files {
		if _, test := partDiffTestStem(f.Path); test {
			continue
		}
		k := where{partDiffTop(f.Path), partDiffNoExt(f.Path[strings.LastIndexByte(f.Path, '/')+1:])}
		subjects[k] = append(subjects[k], len(atoms))
		atoms = append(atoms, partDiffAtom{path: f.Path, weight: f.Weight, files: []string{f.Path}, depth: 1})
	}
	for _, f := range files {
		stem, test := partDiffTestStem(f.Path)
		if !test {
			continue
		}
		if to := subjects[where{partDiffTop(f.Path), stem}]; len(to) == 1 {
			atoms[to[0]].weight += f.Weight
			atoms[to[0]].files = append(atoms[to[0]].files, f.Path)
			continue
		}
		atoms = append(atoms, partDiffAtom{path: f.Path, weight: f.Weight, files: []string{f.Path}, depth: 1})
	}
	return atoms
}

// partDiffDeepen splits every group that weighs over 1/k of the total and can split. Whether a group splits
// depends on that group alone, so the order they are taken in does not matter.
func partDiffDeepen(atoms []partDiffAtom, k int) {
	total := 0
	for _, a := range atoms {
		total += a.weight
	}
	for moved := true; moved; {
		moved = false
		groups := map[string][]int{}
		weight := map[string]int{}
		for i, a := range atoms {
			groups[a.key()] = append(groups[a.key()], i)
			weight[a.key()] += a.weight
		}
		for g, in := range groups {
			if weight[g]*k <= total {
				continue
			}
			switch {
			case strings.HasSuffix(g, "/"):
				for _, i := range in {
					atoms[i].depth++
				}
				moved = true
			case (g == "*" || strings.HasSuffix(g, "/*")) && len(in) >= 2:
				for _, i := range in {
					atoms[i].leaf = true
				}
				moved = true
			}
		}
	}
}

// partDiffSet is THE PART SET: which parts these files make in at most k parts. A non-empty residue is one more
// part, last, with the key `residue`. serial is not empty when they do not partition, and says why.
// The answer depends on nothing but the arguments: a merge makes the map again and compares every byte.
func partDiffSet(files []partDiffFile, residue []string, k int) (rows []record.PartDiffRow, serial string) {
	atoms := partDiffPair(files)
	partDiffDeepen(atoms, k)
	extra := 0
	if len(residue) > 0 {
		extra = 1
	}

	weight := map[string]int{}
	var groups []string
	for _, a := range atoms {
		if _, seen := weight[a.key()]; !seen {
			groups = append(groups, a.key())
		}
		weight[a.key()] += a.weight
	}
	if len(groups)+extra < 2 {
		one := ""
		if len(groups) > 0 {
			one = groups[0]
		}
		return nil, fmt.Sprintf("one group (%s); a review with one group has no independent parts", one)
	}
	partDiffInsert(groups, func(a, b string) bool {
		return weight[a] < weight[b] || (weight[a] == weight[b] && a > b)
	})

	bins := make([]struct {
		weight int
		keys   []string
	}, k)
	binOf := map[string]int{}
	for _, g := range groups {
		to := 0
		for b := range bins {
			if bins[b].weight < bins[to].weight {
				to = b
			}
		}
		bins[to].weight += weight[g]
		bins[to].keys = append(bins[to].keys, g)
		binOf[g] = to
	}
	parts := 0
	for _, b := range bins {
		if b.weight > 0 {
			parts++
		}
	}
	if parts+extra < 2 {
		return nil, "one part after packing"
	}
	width := len(strconv.Itoa(parts + extra))
	add := func(key string, files []string) {
		rows = append(rows, record.PartDiffRow{Ordinal: fmt.Sprintf("%0*d", width, len(rows)+1), Groups: key, Files: files})
	}
	for b, bin := range bins {
		if bin.weight == 0 {
			continue
		}
		var in []string
		for _, a := range atoms {
			if binOf[a.key()] == b {
				in = append(in, a.files...)
			}
		}
		partDiffInsert(in, partDiffAfter)
		add(partDiffKey(bin.keys), in)
	}
	if extra == 1 {
		rest := append([]string(nil), residue...)
		partDiffInsert(rest, partDiffAfter)
		add("residue", rest)
	}
	return rows, ""
}

// partDiffKey is THE PART KEY: a part's group keys, sorted, joined by a comma. Nothing takes it apart again.
func partDiffKey(groups []string) string {
	s := append([]string(nil), groups...)
	partDiffInsert(s, partDiffAfter)
	return strings.Join(s, ",")
}

var partDiffTwoBlanks = regexp.MustCompile(`[ \t][ \t]`)

// partDiffKeyFault is why no shard line can carry a map's keys byte for byte; "" when it can.
func partDiffKeyFault(rows []record.PartDiffRow) string {
	kinds := []struct {
		what string
		has  func(s string) bool
	}{
		{"a run of two blanks", partDiffTwoBlanks.MatchString},
		{"a leading blank", func(s string) bool { return strings.HasPrefix(s, " ") || strings.HasPrefix(s, "\t") }},
		{"a trailing blank", func(s string) bool { return strings.HasSuffix(s, " ") || strings.HasSuffix(s, "\t") }},
	}
	for _, r := range rows {
		for _, k := range kinds {
			if !k.has(r.Groups) {
				continue
			}
			from := r.Files[0]
			for _, f := range r.Files {
				if k.has(f) {
					from = f
					break
				}
			}
			return fmt.Sprintf("part %s groups column '%s' carries %s, from the file '%s', so no shard line can carry its key byte for byte; review it whole",
				r.Ordinal, r.Groups, k.what, from)
		}
	}
	return ""
}

// partDiffInsert is an insertion sort. partDiffAfter is not a total order over a mix of names and numbers, so
// the algorithm is part of the answer; package sort would give another one.
func partDiffInsert(s []string, after func(a, b string) bool) {
	for i := 1; i < len(s); i++ {
		x, j := s[i], i-1
		for ; j >= 0 && after(s[j], x); j-- {
			s[j+1] = s[j]
		}
		s[j+1] = x
	}
}

var partDiffNumber = regexp.MustCompile(`^[ \t]*[+-]?([0-9]+\.?[0-9]*|\.[0-9]+)([eE][+-]?[0-9]+)?[ \t]*$`)

// partDiffAfter is the order of keys and files inside a part: bytes, except that two names that are both plain
// numbers (`9` and `10` at the root) are ordered as numbers. Every manifest written before this package orders
// them so, and a merge compares the bytes.
func partDiffAfter(a, b string) bool {
	if partDiffNumber.MatchString(a) && partDiffNumber.MatchString(b) {
		x, _ := strconv.ParseFloat(strings.Trim(a, " \t"), 64)
		y, _ := strconv.ParseFloat(strings.Trim(b, " \t"), 64)
		return x > y
	}
	return a > b
}
