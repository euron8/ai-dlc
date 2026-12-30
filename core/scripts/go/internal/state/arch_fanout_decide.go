package state

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/round"
)

// Which citations a change may have made stale: a line that moved is cited by number somewhere else.

var (
	archHunkRe   = regexp.MustCompile(`^@@ -([0-9]{1,9})(?:,([0-9]{1,9}))? \+([0-9]{1,9})(?:,([0-9]{1,9}))? @@`)
	archSprintRe = regexp.MustCompile(`^(s[0-9]+|sprint-[0-9]+)$`)
)

// The records no repair may touch: what a review read stays as it was read. A directory of one of these names
// anywhere above a file, or a file name of one of these forms, makes it one.
var (
	archFrozenDirs  = []string{"archive", "gate-adjudication", "stories-party-mode", "reviews", "advanced-elicitation"}
	archFrozenNames = regexp.MustCompile(`(?s)^(.*-adversarial-p.*\.md|.*-ar-pass.*\.md|.*-repair.*\.md|verdict-.*|.*\.pre\..*|.*-history\.md|.*-archive\.md|.*-archive-.*\.md|.*advelicit.*|.*advanced-elicitation.*)$`)
)

// archCitable says whether a citation can name a file with this one's ending. The reader of citations is asked with
// a plain name, because a file whose own name no citation can hold still holds citations.
func archCitable(p string) bool {
	name := p[strings.LastIndexByte(p, '/')+1:]
	dot := strings.LastIndexByte(name, '.')
	if dot < 0 {
		return false
	}
	probe := "a" + name[dot:]
	cites := round.JoinCites(probe + ":1")
	return len(cites) == 1 && cites[0].Path == probe
}

// archShifts is, for each file a diff without context changes, the first old line from which its lines moved. A
// hunk that puts as many lines as it takes moves nothing. The lines of a hunk are counted, never read as headers.
func archShifts(diff string) (map[string]int, error) {
	out := map[string]int{}
	file, named := "", false
	lines := retroLines(diff)
	for i := 0; i < len(lines); i++ {
		l := lines[i]
		switch {
		case strings.HasPrefix(l, "diff --git "):
			file, named = "", false
		case strings.HasPrefix(l, "+++ "):
			p, err := archDiffPath(l[4:])
			if err != nil {
				return nil, err
			}
			file, named = p, true
		case strings.HasPrefix(l, "@@ "):
			m := archHunkRe.FindStringSubmatch(l)
			if m == nil || !named {
				return nil, fmt.Errorf("line %d of the diff is no hunk header of a named file", i+1)
			}
			count := func(s string) int {
				if s == "" {
					return 1
				}
				return retroAtoi(s)
			}
			at, was, is := retroAtoi(m[1]), count(m[2]), count(m[4])
			for left := was + is; left > 0; {
				i++
				if i >= len(lines) {
					return nil, fmt.Errorf("the diff ends inside a hunk of %s", file)
				}
				if !strings.HasPrefix(lines[i], `\`) {
					left--
				}
			}
			if was != is && file != "" && archCitable(file) {
				if first, seen := out[file]; !seen || at < first {
					out[file] = at
				}
			}
		}
	}
	return out, nil
}

// archDiffPath is the path of a +++ line; "" for a file that is gone.
func archDiffPath(s string) (string, error) {
	if strings.HasPrefix(s, `"`) {
		raw, ok := archUnquote(s)
		if !ok {
			return "", fmt.Errorf("the diff names a file as %s", s)
		}
		s = raw
	} else {
		s = strings.TrimSuffix(s, "\t") // git closes a name that holds a blank with a tab
	}
	if s == "/dev/null" {
		return "", nil
	}
	p, ok := strings.CutPrefix(s, "b/")
	if !ok {
		return "", fmt.Errorf("the diff names a file as %s", s)
	}
	return p, nil
}

// archUnquote reads a name as git quotes it: C escapes and three octal digits.
func archUnquote(s string) (string, bool) {
	if len(s) < 2 || s[len(s)-1] != '"' {
		return "", false
	}
	s = s[1 : len(s)-1]
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' {
			b.WriteByte(s[i])
			continue
		}
		if i++; i >= len(s) {
			return "", false
		}
		if at := strings.IndexByte(`abtnvfr"\`, s[i]); at >= 0 {
			b.WriteByte("\a\b\t\n\v\f\r\"\\"[at])
			continue
		}
		if i+3 > len(s) {
			return "", false
		}
		n, err := strconv.ParseUint(s[i:i+3], 8, 8)
		if err != nil {
			return "", false
		}
		b.WriteByte(byte(n))
		i += 2
	}
	return b.String(), true
}

// archCorpus is the files whose citations are read, in order and each once, and how many of them lie in the
// sprint's own directories. sprint is s and its number, "" for none; state is the state directory's name.
func archCorpus(files []string, state, sprint string, frozenToo bool) (corpus []string, own int) {
	seen := map[string]bool{}
	for _, p := range files {
		if seen[p] || !archCitable(p) {
			continue
		}
		mine := sprint != "" && (strings.HasPrefix(p, state+"/planning-artifacts/"+sprint+"/") ||
			strings.HasPrefix(p, state+"/implementation-artifacts/"+sprint+"/"))
		rest, top := strings.CutPrefix(p, state+"/")
		if !mine && !strings.HasPrefix(p, "docs/") && (!top || strings.Contains(rest, "/")) {
			continue
		}
		if !frozenToo && archFrozen(p, sprint) {
			continue
		}
		seen[p] = true
		corpus = append(corpus, p)
		if mine {
			own++
		}
	}
	return corpus, own
}

// archFrozen says whether a file is a record that stays as it is: by a directory, by its name, or by a sprint
// other than the current one.
func archFrozen(p, sprint string) bool {
	parts := strings.Split(p, "/")
	for _, d := range parts[:len(parts)-1] {
		if retroHas(archFrozenDirs, d) || strings.HasPrefix(d, "archive-") || (archSprintRe.MatchString(d) && d != sprint) {
			return true
		}
	}
	return archFrozenNames.MatchString(parts[len(parts)-1])
}

// archStale is one citation to check.
type archStale struct {
	file        string
	line        int
	target      string
	cited, from int
}

// archMoved is the citations of one line of a file that name a shifted file at or below its first shift. A
// citation may name a file by any tail of its path; one that fits several files is listed for each. A citation of
// several lines is listed once for a file, by the first of its numbers that moved.
func archMoved(file string, line int, cites []round.JoinCite, shifts map[string]int) []archStale {
	var out []archStale
	for _, c := range cites {
		for p, from := range shifts {
			if p != c.Path && !strings.HasSuffix(p, "/"+c.Path) {
				continue
			}
			for _, n := range append([]int{c.Line}, c.More...) {
				if n >= from {
					out = append(out, archStale{file, line, p, n, from})
					break
				}
			}
		}
	}
	return out
}

// archWorklist is the citations in order, each once.
func archWorklist(all []archStale) []archStale {
	sort.Slice(all, func(i, j int) bool {
		a, b := all[i], all[j]
		switch {
		case a.file != b.file:
			return a.file < b.file
		case a.line != b.line:
			return a.line < b.line
		case a.target != b.target:
			return a.target < b.target
		}
		return a.cited < b.cited
	})
	var out []archStale
	for i, s := range all {
		if i == 0 || s != all[i-1] {
			out = append(out, s)
		}
	}
	return out
}
