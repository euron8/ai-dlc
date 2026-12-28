package update

import (
	"slices"
	"strings"

	"ai-dlc/internal/base"
)

// classifyRetiredTable is the replaced programs a text may use, by every way to write one.
type classifyRetiredTable struct {
	rows map[string][]base.Replacement // by the old file
	full map[string]string             // its two whole paths, to the old file
	tail map[string][]string           // an end of one of them, of two parts or more, to the old files
	bare map[string]string             // its file name alone, where that names one old file
}

// classifyRetiredTableOf makes it from the rows whose old file the release does not hold. named is base.Replaced, which
// says which old file a name with no directory means.
func classifyRetiredTableOf(rows []base.Replacement, gone func(old string) bool, named func(string) []base.Replacement) classifyRetiredTable {
	n := classifyRetiredTable{map[string][]base.Replacement{}, map[string]string{}, map[string][]string{}, map[string]string{}}
	for _, r := range rows {
		if _, seen := n.rows[r.Old]; !seen && gone(r.Old) {
			n.rows[r.Old] = nil
			whole := []string{r.Old}
			if at, ok := base.MapToInstalled(r.Old); ok {
				whole = append(whole, at)
			}
			for _, path := range whole {
				n.full[path] = r.Old
				parts := strings.Split(path, "/")
				for i := 0; i < len(parts)-1; i++ {
					end := strings.Join(parts[i:], "/")
					if !slices.Contains(n.tail[end], r.Old) {
						n.tail[end] = append(n.tail[end], r.Old)
					}
				}
			}
			name := r.Old[strings.LastIndex(r.Old, "/")+1:]
			if found := named(name); len(found) > 0 && found[0].Old == r.Old {
				n.bare[name] = r.Old
			}
		}
		if _, live := n.rows[r.Old]; live {
			n.rows[r.Old] = append(n.rows[r.Old], r)
		}
	}
	return n
}

func classifyRetiredByte(c byte) bool { return base.IsAlnumC(c) || strings.IndexByte("._-/+", c) >= 0 }

// means is the old files one word of a line names. before is the byte in front of the word, 0 at the line's start.
// A variable's name in front is no part of the path. Two parts or more that end an old path name it; a file name
// under another directory of the line's own does not.
func (n classifyRetiredTable) means(word string, before byte) []string {
	word = strings.TrimLeft(strings.TrimRight(word, "./-+"), "-+")
	if before == '$' {
		_, word, _ = strings.Cut(word, "/")
	}
	var parts []string
	for _, p := range strings.Split(word, "/") {
		switch {
		case p == "" || p == ".":
		case p == ".." && len(parts) == 0:
		case p == "..":
			parts = parts[:len(parts)-1]
		default:
			parts = append(parts, p)
		}
	}
	if len(parts) == 0 {
		return nil
	}
	for i := range parts {
		if old, is := n.full[strings.Join(parts[i:], "/")]; is {
			return []string{old}
		}
	}
	if len(parts) > 1 {
		return n.tail[strings.Join(parts, "/")]
	}
	if old, is := n.bare[parts[0]]; is {
		return []string{old}
	}
	return nil
}

// uses is a row for each line of a text and each old file it names. A comment line of a file that is no prose uses
// nothing.
func (n classifyRetiredTable) uses(f classifyRetiredText, prose bool) (rows []ClassifyFinding) {
	for i, line := range strings.Split(f.Text, "\n") {
		if !prose && strings.HasPrefix(base.TrimLeftSpaceC(line), "#") {
			continue
		}
		seen := classifyRetiredSet{}
		for at := 0; at < len(line); at++ {
			if !classifyRetiredByte(line[at]) {
				continue
			}
			end, before := at, byte(0)
			for end < len(line) && classifyRetiredByte(line[end]) {
				end++
			}
			if at > 0 {
				before = line[at-1]
			}
			for _, old := range n.means(line[at:end], before) {
				if !seen[old] {
					seen[old] = true
					rows = append(rows, ClassifyFinding{Status: ClassifyRetiredName, Path: f.Path, Line: i + 1, Detail: n.say(old)})
				}
			}
			at = end
		}
	}
	return rows
}

// say is an old file and what took its place: every row of it, each with the use it stands for.
func (n classifyRetiredTable) say(old string) string {
	at, ok := base.MapToInstalled(old)
	if !ok {
		at = old
	}
	var said []string
	for _, r := range n.rows[old] {
		what := r.Note
		if r.Verb != "" {
			what = "its place is taken by `" + strings.TrimSuffix(NextProgram, "ai-dlc-update") + r.Verb + "`; it may take other words than the old program did"
		}
		if r.Form != "" {
			what = "for " + r.Form + ": " + what
		}
		said = append(said, what)
	}
	return at + " is gone from the release; " + strings.Join(said, "; ")
}
