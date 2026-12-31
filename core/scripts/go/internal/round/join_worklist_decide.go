package round

import (
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
)

const (
	joinWlMinText  = 30      // the shortest replaced fragment that is looked for, in characters
	joinWlMaxShown = 160     // the longest fragment printed whole, in characters
	joinWlMaxLine  = 1 << 40 // a line number above this reads as this: no file has such a line
)

// JoinWorklistResult is the serial worklist of one joined repair. The rows of each kind are in the order they
// are printed.
type JoinWorklistResult struct {
	Files        int // assessed: the file and its pre-repair copy were both read
	Hits         int // over every replaced text
	Replaced     []JoinWorklistReplaced
	Moved        []JoinWorklistMoved
	Unassessable []JoinWorklistUnassessable
	Lines        []string // what the verb prints
}

// JoinWorklistReplaced is one replaced range of one file, with the fragments of its old text that the new
// text of the range does not hold. Line numbers start at 1 and both ends are included.
type JoinWorklistReplaced struct {
	File              string // from the project root; the whole path for a file outside it
	OldFirst, OldLast int
	NewFirst, NewLast int
	Entries           []JoinWorklistEntry // the record's entries that cite the range, sorted, each once
	Texts             []JoinWorklistText
}

// JoinWorklistEntry is one entry of the joined record.
type JoinWorklistEntry struct{ Shard, Heading string }

// String is the entry as printed.
func (e JoinWorklistEntry) String() string { return e.Shard + "#" + e.Heading }

// JoinWorklistText is one replaced fragment, whole, and every line where it still stands.
type JoinWorklistText struct {
	Text string
	Hits []JoinWorklistHit
}

// JoinWorklistHit is a line a replaced fragment still stands in.
type JoinWorklistHit struct {
	File string
	Line int
}

// JoinWorklistMoved is a cite whose cited line is no longer at the number cited.
type JoinWorklistMoved struct {
	File    string // the citing file
	Line    int    // the citing line
	Text    string // the citing line's text; not printed
	Path    string // the cited path as written
	Target  string // the repaired file it names
	OldLine int
	NewLine int // 0 when Gone
	Gone    bool
}

// JoinWorklistUnassessable is a file, or a whole repair directory, no worklist could be made for.
type JoinWorklistUnassessable struct{ File, Reason string }

// JoinCite is one `path:N` cite: the path as written, the first line number, and the numbers after it in the
// forms `N-M` and `N,M`.
type JoinCite struct {
	Path string
	Line int
	More []int
}

var (
	joinWlCiteRe   = regexp.MustCompile("`?\\.?/?([A-Za-z0-9._][A-Za-z0-9._/+-]*\\.(?:md|json|jsonl|sh|ts|tsx|js|jsx|py|yaml|yml|sql|txt|toml)):(\\p{Nd}+)((?:[-,]\\p{Nd}+)*)`?")
	joinWlEditRe   = regexp.MustCompile(`([A-Za-z0-9._/+-]+\.[A-Za-z0-9]+):(\p{Nd}+)(?:-(\p{Nd}+))?`)
	joinWlNumberRe = regexp.MustCompile(`\p{Nd}+`)
)

// JoinCites reads every `path:N` cite in a text, in backticks or bare.
func JoinCites(text string) []JoinCite {
	var out []JoinCite
	for _, m := range joinWlCiteRe.FindAllStringSubmatch(text, -1) {
		c := JoinCite{Path: m[1], Line: joinWlNumber(m[2])}
		for _, n := range joinWlNumberRe.FindAllString(m[3], -1) {
			c.More = append(c.More, joinWlNumber(n))
		}
		out = append(out, c)
	}
	return out
}

// joinWlNumber is the value of a run of decimal digits.
func joinWlNumber(s string) int {
	n := 0
	for _, r := range s {
		n = min(n*10+joinWlDigit(r), joinWlMaxLine)
	}
	return n
}

// joinWlDigit is the value of one decimal digit: the digits of every script stand in tens, zero first.
func joinWlDigit(r rune) int {
	for _, t := range unicode.Nd.R16 {
		if r >= rune(t.Lo) && r <= rune(t.Hi) {
			return int(r-rune(t.Lo)) % 10
		}
	}
	for _, t := range unicode.Nd.R32 {
		if r >= rune(t.Lo) && r <= rune(t.Hi) {
			return int(r-rune(t.Lo)) % 10
		}
	}
	return 0
}

// joinWlSpace: a white-space character: the ASCII six, the four separators 0x1c-0x1f, and Unicode's others.
func joinWlSpace(r rune) bool {
	switch {
	case r >= '\t' && r <= '\r', r >= 0x1c && r <= ' ', r == 0x85, r == 0xa0, r == 0x1680,
		r >= 0x2000 && r <= 0x200a, r == 0x2028, r == 0x2029, r == 0x202f, r == 0x205f, r == 0x3000:
		return true
	}
	return false
}

// joinWlLines splits a text into its lines. A line ends at a line feed, a carriage return (with the line feed
// after it), a vertical tab, a form feed, 0x1c-0x1e, or U+0085, U+2028 or U+2029.
func joinWlLines(data []byte) []string {
	var out []string
	start := 0
	for i := 0; i < len(data); {
		n := 0
		switch c := data[i]; {
		case c == '\r' && i+1 < len(data) && data[i+1] == '\n':
			n = 2
		case c >= '\n' && c <= '\r', c >= 0x1c && c <= 0x1e:
			n = 1
		case c == 0xc2 && i+1 < len(data) && data[i+1] == 0x85:
			n = 2
		case c == 0xe2 && i+2 < len(data) && data[i+1] == 0x80 && (data[i+2] == 0xa8 || data[i+2] == 0xa9):
			n = 3
		}
		if n == 0 {
			i++
			continue
		}
		out = append(out, string(data[start:i]))
		i += n
		start = i
	}
	if start < len(data) {
		out = append(out, string(data[start:]))
	}
	return out
}

// joinWlChars is a text's characters; a byte that is part of none is one of its own, unlike any character.
func joinWlChars(s string) []rune {
	out := make([]rune, 0, len(s))
	for i := 0; i < len(s); {
		r, n := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && n == 1 {
			r = -rune(s[i])
		}
		out = append(out, r)
		i += n
	}
	return out
}

// joinWlHolds says whether s stands in line, character for character.
func joinWlHolds(line, s string) bool {
	if !strings.Contains(line, s) {
		return false
	}
	if utf8.ValidString(line) && utf8.ValidString(s) {
		return true
	}
	in, want := joinWlChars(line), joinWlChars(s)
	for i := 0; i+len(want) <= len(in); i++ {
		if slices.Equal(in[i:i+len(want)], want) {
			return true
		}
	}
	return false
}

// joinWlSplit cuts a line at the white space after a sentence's punctuation mark (. ; : ! ?), at an em dash
// with white space on both sides, and at a pipe.
func joinWlSplit(line string) []string {
	run := func(i int) int { // the end of the white space that starts at i
		for i < len(line) {
			r, n := utf8.DecodeRuneInString(line[i:])
			if !joinWlSpace(r) {
				break
			}
			i += n
		}
		return i
	}
	var out []string
	start := 0
	for i := 0; i < len(line); {
		if line[i] == '|' {
			out = append(out, line[start:i])
			i++
			start = i
			continue
		}
		end := run(i)
		if end == i {
			_, n := utf8.DecodeRuneInString(line[i:])
			i += n
			continue
		}
		if i > 0 && strings.IndexByte(".;:!?", line[i-1]) >= 0 {
			out = append(out, line[start:i])
			start = end
		} else if rest, dash := strings.CutPrefix(line[end:], "—"); dash {
			after := len(line) - len(rest)
			if past := run(after); past > after {
				out = append(out, line[start:i])
				start, end = past, past
			}
		}
		i = end
	}
	return append(out, line[start:])
}

// joinWlFragments is the replaced text worth looking for: each piece of the old lines, bare of list, quote,
// table and code marks at its ends, that is long enough and that no new line holds. Each once.
func joinWlFragments(old, now []string) []string {
	var out []string
	for _, l := range old {
		for _, s := range joinWlSplit(l) {
			s = strings.Trim(s, " \t-*`|>")
			if utf8.RuneCountInString(s) < joinWlMinText || slices.Contains(out, s) {
				continue
			}
			if !slices.ContainsFunc(now, func(l string) bool { return joinWlHolds(l, s) }) {
				out = append(out, s)
			}
		}
	}
	return out
}

// joinWlShown is a fragment as printed: cut when it is long.
func joinWlShown(s string) string {
	if utf8.RuneCountInString(s) <= joinWlMaxShown {
		return s
	}
	at := 0
	for range joinWlMaxShown - 3 {
		_, n := utf8.DecodeRuneInString(s[at:])
		at += n
	}
	return s[:at] + "..."
}

// joinWlCitation is one range an entry's `edit:` line cites.
type joinWlCitation struct {
	Entry       JoinWorklistEntry
	Path        string
	First, Last int
}

// joinWlCitations reads the joined record. An entry is under the last shard comment above it, or under the
// record's own name when there is none.
func joinWlCitations(name string, data []byte) []joinWlCitation {
	var out []joinWlCitation
	shard, heading := name, ""
	for _, l := range joinWlLines(data) {
		if rest, ok := strings.CutPrefix(l, "<!-- shard: "); ok {
			if n := strings.IndexFunc(rest, joinWlSpace); n > 0 && strings.HasPrefix(rest[n:], " -->") {
				shard = rest[:n]
				continue
			}
		}
		if rest, ok := strings.CutPrefix(l, "### "); ok {
			heading = strings.TrimFunc(rest, joinWlSpace)
			continue
		}
		if heading == "" || !strings.HasPrefix(l, "- edit:") {
			continue
		}
		for _, m := range joinWlEditRe.FindAllStringSubmatch(l, -1) {
			c := joinWlCitation{JoinWorklistEntry{shard, heading}, m[1], joinWlNumber(m[2]), joinWlNumber(m[2])}
			if m[3] != "" {
				c.Last = joinWlNumber(m[3])
			}
			out = append(out, c)
		}
	}
	return out
}

// joinWlPart is one repair part of a file: its lines before the repair, and its section copy's path from the
// project root, "-" for a part that edits the file itself.
type joinWlPart struct {
	First, Last int
	Section     string
}

// joinWlText is a file as it stands now.
type joinWlText struct {
	Name  string // as printed
	Lines []string
}

// joinWlFile is an assembled file with its pre-repair copy.
type joinWlFile struct {
	joinWlText
	Before []string
	Parts  []joinWlPart
}

// joinWlRound is what a worklist is made from.
type joinWlRound struct {
	Files        []joinWlFile
	Others       []joinWlText // files that cannot be assessed and are still searched
	Unassessable []JoinWorklistUnassessable
	Citations    []joinWlCitation
}

// joinWlMap says where each old line stands now, by its number from 1; 0 is gone.
func joinWlMap(ops []joinWlOp, lenOld int) []int {
	to := make([]int, lenOld+1)
	for _, o := range ops {
		if o.Kind == joinWlEqual {
			for k := range o.Old1 - o.Old0 {
				to[o.Old0+k+1] = o.New0 + k + 1
			}
		}
	}
	return to
}

// joinWlWhere is where an old line stands now; 0 for one that is gone or never was.
func joinWlWhere(to []int, line int) int {
	if line < 1 || line >= len(to) {
		return 0
	}
	return to[line]
}

// joinWlStart is the line a section copy's first line is now at in the assembled file: the first unchanged
// line at or after the section's old start, less its distance from it.
func joinWlStart(to []int, first int) int {
	for k := first; k < len(to); k++ {
		if at := joinWlWhere(to, k); at > 0 {
			return at - (k - first)
		}
	}
	return first
}

// joinWlEntries is the entries whose cited range meets a replaced range: a cite of the section copy of a part
// that holds the range is counted from where that section now starts, a cite of the file itself is taken as it is.
func joinWlEntries(f joinWlFile, o joinWlOp, to []int, cites []joinWlCitation) []JoinWorklistEntry {
	var out []JoinWorklistEntry
	either := func(a, b string) bool { return strings.HasSuffix(a, b) || strings.HasSuffix(b, a) }
	for _, p := range f.Parts {
		if o.Old1 < p.First || o.Old0+1 > p.Last {
			continue
		}
		for _, c := range cites {
			lo, hi := c.First, c.Last
			if p.Section != "-" && either(c.Path, p.Section) {
				start := joinWlStart(to, p.First)
				lo, hi = start+lo-1, start+hi-1
			} else if !either(c.Path, f.Name) {
				continue
			}
			if hi >= o.New0+1 && lo <= max(o.New0+1, o.New1) {
				out = append(out, c.Entry)
			}
		}
	}
	slices.SortFunc(out, func(a, b JoinWorklistEntry) int { return strings.Compare(a.String(), b.String()) })
	return slices.CompactFunc(out, func(a, b JoinWorklistEntry) bool { return a.String() == b.String() })
}

// joinWlDecide makes the worklist.
func joinWlDecide(r joinWlRound) JoinWorklistResult {
	res := JoinWorklistResult{Files: len(r.Files), Unassessable: r.Unassessable}
	var scan []joinWlText
	for _, f := range r.Files {
		scan = append(scan, f.joinWlText)
	}
	scan = append(scan, r.Others...)
	maps := make([][]int, len(r.Files))
	for n, f := range r.Files {
		ops := joinWlDiff(f.Before, f.Lines)
		maps[n] = joinWlMap(ops, len(f.Before))
		for _, o := range ops {
			if o.Kind == joinWlEqual {
				continue
			}
			texts := joinWlFragments(f.Before[o.Old0:o.Old1], f.Lines[o.New0:o.New1])
			if len(texts) == 0 {
				continue
			}
			row := JoinWorklistReplaced{File: f.Name, OldFirst: o.Old0 + 1, OldLast: max(o.Old0+1, o.Old1),
				NewFirst: o.New0 + 1, NewLast: max(o.New0+1, o.New1), Entries: joinWlEntries(f, o, maps[n], r.Citations)}
			for _, s := range texts {
				t := JoinWorklistText{Text: s}
				for _, p := range scan {
					for i, l := range p.Lines {
						if joinWlHolds(l, s) {
							t.Hits = append(t.Hits, JoinWorklistHit{p.Name, i + 1})
						}
					}
				}
				res.Hits += len(t.Hits)
				row.Texts = append(row.Texts, t)
			}
			res.Replaced = append(res.Replaced, row)
		}
	}
	for _, p := range scan {
		for i, l := range p.Lines {
			for _, c := range JoinCites(l) {
				res.Moved = append(res.Moved, joinWlMoved(r.Files, maps, JoinWorklistMoved{File: p.Name, Line: i + 1, Text: l, Path: c.Path}, c)...)
			}
		}
	}
	res.Lines = joinWlPrint(res)
	return res
}

// joinWlMoved is one cite's rows: for each repaired file it names, by its whole path or by the end of it, each
// number that no longer holds the line it held.
func joinWlMoved(files []joinWlFile, maps [][]int, row JoinWorklistMoved, c JoinCite) []JoinWorklistMoved {
	var out []JoinWorklistMoved
	name := strings.TrimLeft(c.Path, "./")
	for n, f := range files {
		if f.Name != name && !strings.HasSuffix(f.Name, "/"+name) {
			continue
		}
		for _, k := range append([]int{c.Line}, c.More...) {
			at := joinWlWhere(maps[n], k)
			if at == k && at > 0 {
				continue
			}
			row.Target, row.OldLine, row.NewLine, row.Gone = f.Name, k, at, at == 0
			out = append(out, row)
		}
	}
	return out
}

// joinWlPrint is the worklist as printed.
func joinWlPrint(res JoinWorklistResult) []string {
	var out []string
	add := func(format string, a ...any) { out = append(out, fmt.Sprintf(format, a...)) }
	shown := base.ShownName
	for _, r := range res.Replaced {
		var names []string
		for _, e := range r.Entries {
			names = append(names, shown(e.Shard)+"#"+base.ShownLine(e.Heading))
		}
		who := ""
		if len(names) > 0 {
			who = "  entries: " + strings.Join(names, "; ")
		}
		add("REPLACED %s:%d-%d -> %d-%d%s", shown(r.File), r.OldFirst, r.OldLast, r.NewFirst, r.NewLast, who)
		for _, t := range r.Texts {
			add("  text: %s", base.ShownLine(joinWlShown(t.Text)))
			for _, h := range t.Hits {
				add("    HIT %s:%d", shown(h.File), h.Line)
			}
		}
	}
	for _, m := range res.Moved {
		to := "gone" // the cite itself is a run of path letters
		if !m.Gone {
			to = fmt.Sprint(m.NewLine)
		}
		add("MOVED-CITE %s:%d  %s:%d -> %s", shown(m.File), m.Line, m.Path, m.OldLine, to)
	}
	for _, u := range res.Unassessable {
		add("UNASSESSABLE %s: %s", shown(u.File), shown(u.Reason))
	}
	add("SUMMARY files %d replaced %d hits %d moved-cites %d unassessable %d",
		res.Files, len(res.Replaced), res.Hits, len(res.Moved), len(res.Unassessable))
	return out
}
