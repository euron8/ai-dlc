package round

import (
	"sort"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/record"
)

// joinRouteNames: two spellings of one path, the longer ending in a slash and the shorter.
func joinRouteNames(long, short string) bool {
	return long == short || strings.HasSuffix(long, "/"+short)
}

// joinRouteResolveOne is the written file a cited token names: equal to it, or its tail after a slash. A token
// naming none, or several, names no file.
func joinRouteResolveOne(paths []string, token string) (path string, ok bool) {
	if token == "" {
		return "", false
	}
	for _, p := range paths {
		if !joinRouteNames(p, token) || ok && p == path {
			continue
		}
		if ok {
			return "", false
		}
		path, ok = p, true
	}
	return path, ok
}

// joinRouteResolve is every written file the tokens name, sorted, each once.
func joinRouteResolve(paths, tokens []string) (out []string) {
	seen := map[string]bool{}
	for _, t := range tokens {
		if p, ok := joinRouteResolveOne(paths, t); ok && !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	sort.Strings(out)
	return out
}

// joinRouteDir is the repair directory of the round whose record is given: where its route file and its parts
// are.
func joinRouteDir(recordPath string) string {
	dir, name := ".", recordPath
	if at := strings.LastIndex(recordPath, "/"); at >= 0 {
		dir, name = recordPath[:at], recordPath[at+1:]
	}
	return dir + "/shards/" + strings.TrimSuffix(name, ".md")
}

// joinRouteLastShard is the part named by the last shard marker of a joined record; "" when it has none.
func joinRouteLastShard(rec []byte) string {
	name := ""
	for _, l := range joinLines(rec) {
		if n, ok := joinRouteMarker(l); ok {
			name = n
		}
	}
	return name
}

// joinRouteMarker reads a `<!-- shard: NAME -->` line.
func joinRouteMarker(l string) (name string, ok bool) {
	rest, ok := strings.CutPrefix(l, "<!-- shard: ")
	if !ok {
		return "", false
	}
	name, ok = strings.CutSuffix(strings.TrimRight(rest, base.Blanks), " -->")
	return name, ok && name != "" && !strings.Contains(name, " ")
}

var (
	joinRouteSource = regexp.MustCompile("^[ \t]*-?[ \t]*[*_`]*source[*_`]*:")
	joinRouteToken  = regexp.MustCompile(`[A-Za-z0-9_][A-Za-z0-9_./-]*\.md#[A-Za-z0-9][A-Za-z0-9._-]*`)
)

// joinRouteTokens is every finding a `source:` line names; none for another line.
func joinRouteTokens(l string) (out []string) {
	if !joinRouteSource.MatchString(l) {
		return nil
	}
	for _, t := range joinRouteToken.FindAllString(joinAfterColon(l), -1) {
		out = append(out, strings.TrimRight(t, ".-"))
	}
	return out
}

// joinRouteOpenIn is what the coverage of a route file is judged on.
type joinRouteOpenIn struct {
	Route record.JoinPartition // the file of round one's directory
	// Records are the bytes of round one's record and then of every later one, in order.
	Records [][]byte
	// LastPart is the part joinRouteLastShard names in the first record; LastPartRead is false when it could
	// not be read, and then no token of the first record covers anything.
	LastPart     []byte
	LastPartRead bool
	// Empty is a route file of no bytes: it has no row and its count is printed.
	Empty bool
}

// joinRouteOpen answers which routed findings no later repair names as its source: one CROSS-OPEN line each and
// the count. A token counts in any record after the first; in the first only past the part the join wrote last,
// where the serial writers append. A route file with another header prints nothing.
func joinRouteOpen(in joinRouteOpenIn) (lines []string, open int) {
	if in.Empty {
		return []string{"CROSS-OPEN-COUNT: 0"}, 0
	}
	if !in.Route.Header {
		return nil, 0
	}
	have, base, bare := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for i, rec := range in.Records {
		all := joinFieldLines(rec)
		from := 0
		if i == 0 {
			from = len(all)
			for n, l := range all {
				if _, ok := joinRouteMarker(l); ok && in.LastPartRead {
					// the marker, the part's own lines, and the text after them
					from = n + 1 + len(joinLines(in.LastPart))
				}
			}
		}
		for n := from; n < len(all); n++ {
			for _, t := range joinRouteTokens(all[n]) {
				norm := record.JoinPartitionKeyNorm(t)
				have[norm], base[joinBase(norm)] = true, true
				if !strings.Contains(t, "/") {
					bare[norm] = true
				}
			}
		}
	}
	same := map[string]int{}
	for _, r := range in.Route.Rows {
		same[joinBase(record.JoinPartitionKeyNorm(r.Key))]++
	}
	for _, r := range in.Route.Rows {
		norm := record.JoinPartitionKeyNorm(r.Key)
		tail := joinBase(norm)
		covered := have[norm] || bare[tail] && same[tail] == 1
		if !strings.Contains(norm, "/") {
			covered = base[tail]
		}
		if !covered {
			lines = append(lines, "CROSS-OPEN: "+r.Key)
			open++
		}
	}
	return append(lines, "CROSS-OPEN-COUNT: "+strconv.Itoa(open)), open
}
