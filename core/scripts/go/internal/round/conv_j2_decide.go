package round

import (
	"sort"
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/record"
)

// Arm J2: the file a met series notarized still holds the bytes it notarized, or repair records carry it from
// those bytes to the ones on disk.

// The releases from which each part of the arm binds a series.
const (
	convJ2Release        = "0.669.0"  // one file
	convJ2SubjectRelease = "0.738.0"  // the files of a requirements subject
	convJ2StoryRelease   = "0.913.0"  // the stories a test strategy maps tests to
	convJ2ListRelease    = "0.1563.0" // the stories a pass lists with their shas
)

// convJ2Noted is one word of a stories list: the story it names and the sha it gives.
type convJ2Noted struct{ Word, Stem, Sha string }

// convJ2StoryList is the words of an artifact_sha value that is a list of stems with their shas, each as written;
// nil when no word joins a stem to something with `@` or `=`.
func convJ2StoryList(list string) []convJ2Noted {
	var out []convJ2Noted
	listed := false
	for _, w := range base.FieldsAwk(list) {
		n := convJ2Noted{Word: w}
		if i := strings.IndexAny(w, "=@"); i > 0 {
			n.Stem, n.Sha, listed = strings.TrimSuffix(w[:i], ".md"), base.LowerASCII(w[i+1:]), true
		}
		out = append(out, n)
	}
	if !listed {
		return nil
	}
	return out
}

const (
	convJ2Spec     = "SPEC" + ".md"
	convJ2Manifest = "requirements-subject" + ".md"
	convJ2Strategy = "test-strategy" + ".md"
	convJ2Reopen   = "REOPEN_AFTER_MET"
)

// convJ2InSubject says whether a file belongs to one sprint: the specification, or anything under a sprint's
// own planning directory.
func convJ2InSubject(path string) bool {
	if convBase(path) == convJ2Spec {
		return true
	}
	const sprint = convPlanning + "s"
	for rest := path; ; {
		i := strings.Index(rest, sprint)
		if i < 0 {
			return false
		}
		rest = rest[i+len(sprint):]
		if rest != "" && base.IsDigitC(rest[0]) && strings.Contains(rest[1:], "/") {
			return true
		}
	}
}

// convJ2IsSha says whether a value is exactly one sha256.
func convJ2IsSha(v string) bool { return len(v) == 64 && convKeep(v, base.IsXDigitC) == v }

// convJ2Words cuts a text at its blanks.
func convJ2Words(s string) []string {
	var out []string
	start := -1
	for i := 0; i <= len(s); i++ {
		blank := i == len(s) || base.IsSpaceC(s[i])
		switch {
		case !blank && start < 0:
			start = i
		case blank && start >= 0:
			out = append(out, s[start:i])
			start = -1
		}
	}
	return out
}

// convJ2Low lowers a sha word. In a `<stem>=<sha>` word (the separator may be `@`) the stem stays as written.
func convJ2Low(word string) string {
	i := strings.IndexAny(word, "=@") + 1
	return word[:i] + base.LowerASCII(word[i:])
}

func convJ2LowAll(words []string) []string {
	for i, w := range words {
		words[i] = convJ2Low(w)
	}
	return words
}

// convJ2Token is the sha the first word of a stem gives in a list; "" when no word opens with the stem, as
// written, and a separator.
func convJ2Token(stem string, words []string) string {
	for _, w := range words {
		if rest, ok := strings.CutPrefix(w, stem); ok && rest != "" && (rest[0] == '=' || rest[0] == '@') {
			return rest[1:]
		}
	}
	return ""
}

// convJ2RepairName says whether a name is a repair record of a numbered pass.
func convJ2RepairName(name string) bool {
	i := strings.Index(name, "-repair-p")
	return i >= 0 && name[0] != '.' && strings.HasSuffix(name[i+len("-repair-p"):], ".md")
}

// convJ2SubjectName says whether a name is a repair record a requirements subject may be carried by.
func convJ2SubjectName(name string) bool {
	i := strings.Index(name, "repair")
	return i >= 0 && name[0] != '.' && strings.HasSuffix(name[i+len("repair"):], ".md")
}

// convJ2Link is one repair: a file's bytes before and after, and the record that says so.
type convJ2Link struct{ Before, After, Record string }

// The ends of a walk over repair links.
const (
	convJ2Complete   = "complete"
	convJ2Incomplete = "incomplete"
	convJ2Fork       = "fork"
)

// convJ2Steps is how many links a walk may take; the bytes wanted must be reached before the last of them.
const convJ2Steps = 64

// convJ2Walk follows the links from one sha to another. Two links from the sha it stands on are a fork, whose
// records are named; no link from it, or too many steps, leaves the walk incomplete.
func convJ2Walk(from, to string, links []convJ2Link) (end string, forks []string) {
	cur := from
	for step := 0; step < convJ2Steps; step++ {
		if cur == to {
			return convJ2Complete, nil
		}
		var hits []convJ2Link
		for _, l := range links {
			if l.Before == cur {
				hits = append(hits, l)
			}
		}
		if len(hits) > 1 {
			for _, l := range hits {
				forks = append(forks, l.Record)
			}
			return convJ2Fork, forks
		}
		if len(hits) == 0 {
			return convJ2Incomplete, nil
		}
		cur = hits[0].After
	}
	return convJ2Incomplete, nil
}

// convJ2Once drops the links that change nothing and every repeat of a pair of shas.
func convJ2Once(links []convJ2Link) []convJ2Link {
	var out []convJ2Link
	seen := map[[2]string]bool{}
	for _, l := range links {
		pair := [2]string{l.Before, l.After}
		if l.Before == l.After || seen[pair] {
			continue
		}
		seen[pair] = true
		out = append(out, l)
	}
	return out
}

// convJ2What says how a walk that did not complete ended.
func convJ2What(end string, forks []string) string {
	if end == convJ2Fork {
		return "two or more repair entries start from the same sha (" + strings.Join(forks, " ") + "), so its history forks"
	}
	return "no chain of repair records runs from the notarized sha to the one on disk"
}

// convJ2Entry is one `artifact:` line of a repair record with the first before and after sha lists under it.
type convJ2Entry struct {
	Artifact      string // the first word of the value
	Before, After []string
}

// convJ2Entries reads a record's entries, one opened by each `artifact:` line that names something. With own
// set, only the entries that carry a disposition, an edit and a derivation themselves count, and lines inside a
// code fence are not read.
func convJ2Entries(text []byte, own bool) []convJ2Entry {
	var fence mergeReviewFence
	return convJ2Read(text, own, func(_ int, line string) bool { return own && fence.Skip(line) })
}

// convJ2OpenEntries is, for a record with a code fence still open at its end, the entries of the whole record that
// count on their own, every line below the one that opened that fence read as unfenced; nil when every fence closes.
func convJ2OpenEntries(text []byte) []convJ2Entry {
	_, open := record.FenceLines(text)
	if open == 0 {
		return nil
	}
	var fence mergeReviewFence
	return convJ2Read(text, true, func(nr int, line string) bool { return nr <= open && fence.Skip(line) })
}

// convJ2OddFence is the number of the first line, from 1, that holds a fence mark behind a blank that is neither
// space nor tab; 0 for none.
func convJ2OddFence(text []byte) int {
	mark := func(s string) bool { return strings.HasPrefix(s, "```") || strings.HasPrefix(s, "~~~") }
	for i, line := range record.ConvRepairLines(text) {
		if mark(base.TrimLeftSpaceC(line)) && !mark(strings.TrimLeft(line, base.Blanks)) {
			return i + 1
		}
	}
	return 0
}

// convJ2Read reads the entries over the lines quoted does not take; nr is the line's number, from 1.
func convJ2Read(text []byte, own bool, quoted func(nr int, line string) bool) []convJ2Entry {
	var out []convJ2Entry
	var cur convJ2Entry
	var has [3]bool
	flush := func() {
		if cur.Artifact != "" && (!own || has == [3]bool{true, true, true}) {
			out = append(out, cur)
		}
		cur, has = convJ2Entry{}, [3]bool{}
	}
	for i, line := range record.ConvRepairLines(text) {
		if quoted(i+1, line) {
			continue
		}
		if rest, ok := record.ConvRepairLabel(line, "artifact"); ok {
			flush()
			if w := convJ2Words(record.ConvRepairText(rest)); len(w) > 0 {
				cur.Artifact = w[0]
			}
			continue
		}
		if rest, ok := record.ConvRepairLabel(line, "artifact_sha_before"); ok {
			if len(cur.Before) == 0 {
				cur.Before = convJ2LowAll(convJ2Words(record.ConvRepairText(rest)))
			}
			continue
		}
		if rest, ok := record.ConvRepairLabel(line, "artifact_sha_after"); ok {
			if len(cur.After) == 0 {
				cur.After = convJ2LowAll(convJ2Words(record.ConvRepairText(rest)))
			}
			continue
		}
		for i, l := range convHLabels {
			if _, ok := record.ConvRepairLabel(line, l); ok {
				has[i] = true
			}
		}
	}
	flush()
	return out
}

// convJ2Pair is a link when both ends are one sha256.
func convJ2Pair(before, after, name string) (convJ2Link, bool) {
	return convJ2Link{before, after, name}, convJ2IsSha(before) && convJ2IsSha(after)
}

// convJ2Head is the first word of a list, "" of none.
func convJ2Head(words []string) string {
	if len(words) == 0 {
		return ""
	}
	return words[0]
}

// convJ2Listed is every file a subject manifest lists, wherever the line stands: its stem and its path.
func convJ2Listed(manifest []byte) (files [][2]string) {
	for _, l := range mergeAdvLines(manifest) {
		rest, ok := strings.CutPrefix(strings.Trim(l, " \t"), "file:")
		if !ok || rest == "" || (rest[0] != ' ' && rest[0] != '\t') {
			continue
		}
		rest = strings.TrimLeft(rest, " \t")
		if i := strings.IndexAny(rest, " \t"); i > 0 {
			files = append(files, [2]string{rest[:i], strings.TrimLeft(rest[i:], " \t")})
		}
	}
	return files
}

// convJ2Row is one repair of one stem of a subject.
type convJ2Row struct {
	Stem string
	Link convJ2Link
}

// convJ2Moved is a stem whose bytes on disk are not the ones notarized.
type convJ2Moved struct{ Stem, Path, Was, Now string }

// convJ2Rows is what one entry of a record says about the moved stems: an entry over the manifest gives each
// stem's sha from its two lists; an entry over a stem's own file gives that stem its one pair. over is the file
// the entry names, manifest and root where the subject is.
func convJ2Rows(e convJ2Entry, over, manifest, root, name string, moved []convJ2Moved) (rows []convJ2Row) {
	for _, m := range moved {
		var before, after string
		switch over {
		case manifest:
			before, after = convJ2Token(m.Stem, e.Before), convJ2Token(m.Stem, e.After)
		case root + "/" + m.Path:
			before, after = strings.Join(e.Before, " "), strings.Join(e.After, " ")
		default:
			continue
		}
		if l, ok := convJ2Pair(before, after, name); ok {
			rows = append(rows, convJ2Row{m.Stem, l})
		}
	}
	return rows
}

// convJ2Unproved is how a moved stem's repairs end short of the bytes on disk; "" when they reach them. A path
// with a blank in it can be named by no entry.
func convJ2Unproved(m convJ2Moved, rows []convJ2Row) string {
	if len(convJ2Words(convHWide(m.Path))) != 1 {
		return "its path holds a blank, so no repair entry can name it"
	}
	var links []convJ2Link
	for _, r := range rows {
		if r.Stem == m.Stem {
			links = append(links, r.Link)
		}
	}
	end, forks := convJ2Walk(m.Was, m.Now, convJ2Once(links))
	if end == convJ2Complete {
		return ""
	}
	return convJ2What(end, forks)
}

var (
	convJ2Heading  = regexp.MustCompile(`^#+[ \t]`)
	convJ2HeadID   = regexp.MustCompile(`[Ss]tory[ \t]+([0-9]+\.[0-9]+[a-z]?)`)
	convJ2Rule     = regexp.MustCompile(`^\|[ \t:|-]*-[ \t:|-]*$`)
	convJ2MapRow   = regexp.MustCompile("^\\|[ \t]*`?S(T?[0-9]+-)?[0-9]")
	convJ2Sprint   = regexp.MustCompile(`^S[0-9]+-`)
	convJ2StoryID  = regexp.MustCompile(`^[0-9]+\.[0-9]+[a-z]?$`)
	convJ2HoldsOne = regexp.MustCompile(`[0-9]\.[0-9]`)
)

// convJ2StoryIDs is the stories a test strategy maps tests to, each once, sorted: in a table with a column
// headed `story` or `story id`, that column's ids, a sprint prefix dropped; in a table without one, the story of
// the heading it stands under. unread is the cells of that column that hold a number like an id and are none.
func convJ2StoryIDs(text []byte) (ids, unread []string) {
	col, prev, under := 0, "", ""
	found, odd := map[string]bool{}, map[string]bool{}
	for _, l := range mergeAdvLines(text) {
		if !strings.HasPrefix(l, "|") {
			col, prev = 0, ""
			if convJ2Heading.MatchString(l) {
				under = ""
				if m := convJ2HeadID.FindStringSubmatch(l); m != nil {
					under = m[1]
				}
			}
			continue
		}
		if convJ2Rule.MatchString(l) {
			col = 0
			heads := strings.Split(prev, "|")
			for i := 1; i < len(heads)-1; i++ {
				if h := base.LowerASCII(strings.Trim(heads[i], " \t")); h == "story" || h == "story id" {
					col = i
					break
				}
			}
			prev = ""
			continue
		}
		prev = l
		if !convJ2MapRow.MatchString(l) {
			continue
		}
		if col == 0 {
			if under != "" {
				found[under] = true
			}
			continue
		}
		cells := strings.Split(l, "|")
		if col >= len(cells)-1 {
			continue
		}
		cell := strings.Trim(cells[col], " \t")
		cell = cell[len(convJ2Sprint.FindString(cell)):]
		if convJ2StoryID.MatchString(cell) {
			found[cell] = true
		} else if convJ2HoldsOne.MatchString(cell) {
			odd[cell] = true
		}
	}
	return convJ2Sorted(found), convJ2Sorted(odd)
}

func convJ2Sorted(set map[string]bool) []string {
	var out []string
	for s := range set {
		out = append(out, s)
	}
	sort.Strings(out)
	return out
}

// convJ2StoryDiff is what changed between two sorted sets of ids: `-` and each id gone, then `+` and each new
// one; "" when they are equal.
func convJ2StoryDiff(before, after []string) string {
	var out []string
	less := func(sign string, a, b []string) {
		in := map[string]bool{}
		for _, s := range b {
			in[s] = true
		}
		for _, s := range a {
			if !in[s] {
				out = append(out, sign+s)
			}
		}
	}
	less("-", before, after)
	less("+", after, before)
	return strings.Join(out, " ")
}
