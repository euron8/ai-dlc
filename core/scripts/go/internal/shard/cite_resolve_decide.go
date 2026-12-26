package shard

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
)

// The words role prose acts on. A cited path with no line resolves as cited.
const (
	citeWordSuffix    = "SUFFIX"
	citeWordAmbiguous = "AMBIGUOUS"
	citeWordAbsent    = "ABSENT"
	citeWordFound     = "FOUND"
)

// citeResolveRow is one distinct cited path and how it resolved.
type citeResolveRow struct {
	Cited  string
	Kind   string // one of the four words
	Target string // SUFFIX: the one tracked path that ends in it
	Count  int    // AMBIGUOUS: how many tracked paths end in it
}

// citeResolvePaths returns the distinct backticked cited paths of the subject texts, in order of first citation.
func citeResolvePaths(texts [][]byte) []string {
	var out []string
	seen := map[string]bool{}
	for _, text := range texts {
		for _, s := range CiteSpans(text) {
			if s.Ticked && !seen[s.Path] {
				seen[s.Path] = true
				out = append(out, s.Path)
			}
		}
	}
	return out
}

// citeResolveTracked splits what `git ls-files -z` printed.
func citeResolveTracked(listing []byte) []string {
	var out []string
	for _, p := range strings.Split(string(listing), "\x00") {
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

// citeResolveClass classes each cited path against the tracked files, the directories above them, and the set
// of cited paths present on disk. A path is FOUND when it is tracked or on disk exactly as cited; else SUFFIX
// when exactly one tracked file or directory ends in its components, AMBIGUOUS when more do, ABSENT when none.
func citeResolveClass(cited, tracked []string, onDisk map[string]bool) []citeResolveRow {
	exact := map[string]bool{}
	byLast := map[string][]string{}
	add := func(p string) {
		if p == "" || exact[p] {
			return
		}
		exact[p] = true
		last := p[strings.LastIndex(p, "/")+1:]
		byLast[last] = append(byLast[last], p)
	}
	for _, f := range tracked {
		for i := 0; i < len(f); i++ {
			if f[i] == '/' {
				add(f[:i])
			}
		}
		add(f)
	}
	rows := make([]citeResolveRow, 0, len(cited))
	for _, c := range cited {
		key := strings.TrimSuffix(c, "/")
		if exact[key] || onDisk[c] {
			rows = append(rows, citeResolveRow{Cited: c, Kind: citeWordFound})
			continue
		}
		var hits []string
		for _, p := range byLast[key[strings.LastIndex(key, "/")+1:]] {
			if strings.HasSuffix(p, "/"+key) {
				hits = append(hits, p)
			}
		}
		switch len(hits) {
		case 0:
			rows = append(rows, citeResolveRow{Cited: c, Kind: citeWordAbsent})
		case 1:
			rows = append(rows, citeResolveRow{Cited: c, Kind: citeWordSuffix, Target: hits[0]})
		default:
			rows = append(rows, citeResolveRow{Cited: c, Kind: citeWordAmbiguous, Count: len(hits)})
		}
	}
	return rows
}

// citeResolveText is the block a seat brief carries: the header, then one line for each path that did not
// resolve as cited, in order of first citation.
func citeResolveText(subjects int, rows []citeResolveRow) string {
	n := map[string]int{}
	for _, r := range rows {
		n[r.Kind]++
	}
	var b strings.Builder
	fmt.Fprintf(&b, "cited-paths: %d subject file(s), %d cited, %d found, %d resolved by suffix, %d ambiguous, %d absent\n",
		subjects, len(rows), n[citeWordFound], n[citeWordSuffix], n[citeWordAmbiguous], n[citeWordAbsent])
	for _, r := range rows {
		switch r.Kind {
		case citeWordSuffix:
			fmt.Fprintf(&b, "%s %s %s\n", r.Kind, r.Cited, base.ShownName(r.Target))
		case citeWordAmbiguous:
			fmt.Fprintf(&b, "%s %s %d\n", r.Kind, r.Cited, r.Count)
		case citeWordAbsent:
			fmt.Fprintf(&b, "%s %s\n", r.Kind, r.Cited)
		}
	}
	return b.String()
}
