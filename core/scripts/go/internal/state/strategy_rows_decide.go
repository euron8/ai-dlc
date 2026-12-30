package state

import (
	"bytes"
	"fmt"
	"sort"
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/record"
	"ai-dlc/internal/round"
)

// StrategyRule is the rule every finding of the strategy verbs is reported under.
const StrategyRule = "strategy"

// strategyFile is a file as it was read.
type strategyFile struct {
	Path string
	Data []byte
}

// strategyText is a file's lines, which of them stand in a code fence, and the line a fence opened on that is
// never closed, 0 for none.
type strategyText struct {
	Lines  []string
	Fenced []bool
	Open   int
}

// live says whether line i, from 0, is outside every fence.
func (t strategyText) live(i int) bool { return !t.Fenced[i] }

// strategyRead cuts a file into lines. A last line with no line end is a line. why says what cannot be read,
// and line where: a NUL, at which other readers of the same file end the line.
func strategyRead(data []byte) (t strategyText, line int, why string) {
	if at := bytes.IndexByte(data, 0); at >= 0 {
		return t, 1 + bytes.Count(data[:at], []byte("\n")), "the line holds a NUL byte"
	}
	if len(data) > 0 {
		t.Lines = strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	}
	t.Fenced, t.Open = round.MergeReviewFenceLines(data)
	return t, 0, ""
}

func strategyOpenText(open int) string {
	return fmt.Sprintf("a fence opened at line %d is never closed", open)
}

// strategyStory is one story file: its id, its acceptance criteria and its strategy table.
type strategyStory struct {
	Path        string
	ID          string // S<sprint>-<epic>.<story>
	Epic, Story string // digits
	Text        strategyText
	ACs         []strategyAC
	Sections    []int // the line of each Acceptance Criteria heading or label
	Table       strategyTable
}

// under is the story's part of a strategy id, `<epic>.<story>`.
func (s strategyStory) under() string { return s.Epic + "." + s.Story }

// number is that part as two numbers, leading zeros dropped: 1.01 and 1.1 are one story.
func (s strategyStory) number() string {
	return strings.TrimLeft(s.Epic, "0") + "." + strings.TrimLeft(s.Story, "0")
}

// strategyAC is one acceptance criterion: its label and the letters its text enumerates.
type strategyAC struct {
	Label string // AC<digits> and at most one small letter
	Line  int    // from 1
	Cases int    // lettered cases from (a) on; under 2, the criterion is one case
}

func strategyRefusal(path string, line int, format string, a ...any) base.Finding {
	return base.Finding{Rule: StrategyRule, Path: path, Line: line, Text: "REFUSED -- " + fmt.Sprintf(format, a...)}
}

var strategyIDForm = regexp.MustCompile(`^S[0-9]+-([0-9]+)\.([0-9]+)$`)

// strategyIdentity finds a story's id: the second field of the `id:` line of its frontmatter. A file whose
// first line that is not blank opens no frontmatter, or that has no `id:` line, is no story. A file that has one where it cannot
// be taken for the story's id is refused, never passed over.
func strategyIdentity(path string, lines []string) (id string, story bool, bad []base.Finding) {
	at, first := -1, -1
	for i, l := range lines {
		if strings.HasPrefix(l, "id:") {
			at = i
			break
		}
	}
	opens := false
	for i, l := range lines {
		if l = strings.TrimRight(strings.TrimPrefix(l, "\ufeff"), " \t\r"); l != "" {
			first, opens = i, l == "---"
			break
		}
	}
	if at < 0 || !opens {
		return "", false, nil
	}
	if lines[0] != "---" {
		return "", false, []base.Finding{strategyRefusal(path, first+1, "the frontmatter does not open on line 1 with exactly `---`, so the id at line %d is not read", at+1)}
	}
	end := -1
	for i := 1; i < len(lines); i++ {
		if strings.TrimRight(lines[i], base.Blanks) == "---" {
			end = i
			break
		}
	}
	if end < 0 || at > end {
		return "", false, []base.Finding{strategyRefusal(path, at+1, "the `id:` line is not inside the frontmatter")}
	}
	if f := base.FieldsBlank(lines[at]); len(f) >= 2 && f[0] == "id:" && strategyIDForm.MatchString(f[1]) {
		return f[1], true, nil
	}
	return "", false, []base.Finding{strategyRefusal(path, at+1, "the id line %q names no S<N>-<epic>.<story>", lines[at])}
}

// strategyStories reads the story files of a directory in story order: by epic, then story, as numbers. bad
// is every file that cannot be read as a story, and stories then holds the others: a NUL, an id that is not
// one, a fence never closed, and two files with one epic and story number.
func strategyStories(files []strategyFile) (stories []strategyStory, bad []base.Finding) {
	by := map[string][]string{}
	for _, f := range files {
		text, line, why := strategyRead(f.Data)
		if why != "" {
			bad = append(bad, strategyRefusal(f.Path, line, "%s", why))
			continue
		}
		id, story, no := strategyIdentity(f.Path, text.Lines)
		bad = append(bad, no...)
		if !story {
			continue
		}
		m := strategyIDForm.FindStringSubmatch(id)
		s := strategyStory{Path: f.Path, ID: id, Epic: m[1], Story: m[2], Text: text}
		by[s.number()] = append(by[s.number()], s.Path)
		if text.Open > 0 {
			bad = append(bad, strategyRefusal(f.Path, text.Open, "%s", strategyOpenText(text.Open)))
		}
		s.ACs, s.Sections = strategyCriteria(text)
		s.Table = strategyReadTable(text)
		stories = append(stories, s)
	}
	sort.SliceStable(stories, func(i, j int) bool {
		a, b := stories[i], stories[j]
		switch {
		case strategyLess(a.Epic, b.Epic) || strategyLess(b.Epic, a.Epic):
			return strategyLess(a.Epic, b.Epic)
		case strategyLess(a.Story, b.Story) || strategyLess(b.Story, a.Story):
			return strategyLess(a.Story, b.Story)
		}
		return a.Path < b.Path
	})
	for _, s := range stories {
		if same := by[s.number()]; len(same) > 1 {
			bad = append(bad, strategyRefusal(s.Path, 0, "its id %s names story %s, and more than one file does: %s", s.ID, s.under(), strings.Join(strategyShown(same), ", ")))
		}
	}
	return stories, bad
}

// strategyUnderived is why a story's rows cannot be derived: not exactly one Acceptance Criteria section, no
// criterion under it, or one label twice under it.
func strategyUnderived(s strategyStory) (bad []base.Finding) {
	seen := map[string]int{}
	for _, ac := range s.ACs {
		if first, dup := seen[ac.Label]; dup {
			bad = append(bad, strategyRefusal(s.Path, ac.Line, "%s opens a criterion at line %d and again here; a label names one strategy id, so a story carries it once", ac.Label, first))
			continue
		}
		seen[ac.Label] = ac.Line
	}
	switch {
	case len(s.Sections) == 0:
		bad = append(bad, strategyRefusal(s.Path, 0, "no Acceptance Criteria heading or bold label; put `## Acceptance Criteria` over the story's `- **AC<n>` lines"))
	case len(s.Sections) > 1:
		bad = append(bad, strategyRefusal(s.Path, s.Sections[1], "%d Acceptance Criteria sections; a story carries exactly one", len(s.Sections)))
	case len(s.ACs) == 0:
		bad = append(bad, strategyRefusal(s.Path, s.Sections[0], "no `- **AC<n>` line under its Acceptance Criteria section"))
	}
	return bad
}

var (
	// The whole of a heading's text after its `#` run, and the whole of a bold label's line, in small letters.
	strategyACHeading = regexp.MustCompile(`^[ \t]*\**[ \t]*acceptance[ \t]+criteria[ \t]*\**[ \t]*:?[ \t]*\**[ \t]*$`)
	strategyACLabel   = regexp.MustCompile(`^[ \t]*\*\*[ \t]*acceptance[ \t]+criteria[ \t]*:?[ \t]*\*\*[ \t]*:?[ \t]*$`)
	strategyACOpens   = regexp.MustCompile(`^- \*\*(AC[0-9]+[a-z]?)`)
)

// strategyCriteria reads the criteria under the story's Acceptance Criteria sections. A section opens on a
// heading of level 1 to 6 or on a bold label alone on its line, which takes the level of the nearest heading
// above it. It ends at the next heading of its own level or a shallower one; under a label with no heading
// above it, at any heading. A deeper heading ends the criterion open at it and not the section. A fenced line
// is none of these; inside a criterion it is that criterion's text, not read for letters.
func strategyCriteria(t strategyText) (acs []strategyAC, sections []int) {
	acs, sections, _ = strategySection(t)
	return acs, sections
}

// strategySection is strategyCriteria and, for each line, whether it stands in such a section.
func strategySection(t strategyText) (acs []strategyAC, sections []int, in []bool) {
	in = make([]bool, len(t.Lines))
	var (
		on           bool
		level, above int
		body         []string // the open criterion's lines
		live         []bool
	)
	flush := func() {
		if body != nil {
			acs[len(acs)-1].Cases = strategyLetters(body, live)
		}
		body, live = nil, nil
	}
	for i, l := range t.Lines {
		if i > 0 {
			in[i-1] = on
		}
		if t.live(i) {
			if strings.HasPrefix(l, "#") {
				flush()
				text := strings.TrimLeft(l, "#")
				above = len(l) - len(text)
				if above <= 6 && strategyACHeading.MatchString(base.LowerASCII(text)) {
					on, level, sections = true, above, append(sections, i+1)
				} else if on && above <= level {
					on = false
				}
				continue
			}
			if strategyACLabel.MatchString(base.LowerASCII(l)) {
				flush()
				on, level, sections = true, above, append(sections, i+1)
				if above == 0 {
					level = 7
				}
				continue
			}
			if m := strategyACOpens.FindStringSubmatch(l); on && m != nil {
				flush()
				acs = append(acs, strategyAC{Label: m[1], Line: i + 1})
				body, live = []string{l}, []bool{true}
				continue
			}
		}
		if body != nil {
			body, live = append(body, l), append(live, t.live(i))
		}
	}
	if n := len(in); n > 0 {
		in[n-1] = on
	}
	flush()
	return acs, sections, in
}

var (
	strategyListHead = regexp.MustCompile(`^[ \t]*(?:(?:[-*+]|[0-9]+\.)[ \t]+)?(?:\*\*)?\(([a-z])\)`)
	strategyLetter   = regexp.MustCompile(`\([a-z]\)`)
	// What stands before a letter that names something elsewhere: a word or a closing bracket it touches, a
	// kind of thing or its id, or `answer`.
	strategyTouches = regexp.MustCompile(`[A-Za-z0-9_)]$`)
	strategyCites   = regexp.MustCompile(`(?:[Rr]ule|[Oo]ption|[Ss]tory|FR|AD|[Ss]tep|[Ii]tem|[Ss]ection|[Aa]rm|AC[0-9]+[a-z]?)(?:-[A-Za-z0-9.]+)* $`)
	strategyAnswers = regexp.MustCompile(`[Aa]nswer $`)
	strategyAfter   = regexp.MustCompile(`(?:^|[^A-Za-z])(?:of|to|in|for|by|from|at|on|with|per|see|under|than|against) $`)
)

// strategyLetters counts the cases a criterion's text enumerates: the run of parenthesized small letters from
// (a) on. When its lines open with such letters and those run from (a) to (b) or further, they
// alone are counted. Otherwise the letters of its text are, less those that cite something: each is judged on
// the text between the letter before it and itself.
func strategyLetters(body []string, live []bool) int {
	heads := map[byte]bool{}
	var text []string
	for i, l := range body {
		if !live[i] {
			continue
		}
		text = append(text, l)
		if m := strategyListHead.FindStringSubmatch(l); m != nil {
			heads[m[1][0]] = true
		}
	}
	if n := strategyRun(heads); n >= 2 {
		return n
	}
	seen := map[byte]bool{}
	s := strings.Join(text, "\n")
	for {
		at := strategyLetter.FindStringIndex(s)
		if at == nil {
			return strategyRun(seen)
		}
		letter, before := s[at[0]+1], s[:at[0]]
		s = s[at[1]:]
		if strategyTouches.MatchString(before) || strategyCites.MatchString(before) || strategyAnswers.MatchString(before) {
			continue
		}
		if letter == 'a' && strategyAfter.MatchString(before) {
			continue
		}
		seen[letter] = true
	}
}

// strategyRun is how many letters from a on are there with none missing.
func strategyRun(seen map[byte]bool) (n int) {
	for c := byte('a'); c <= 'z' && seen[c]; c++ {
		n++
	}
	return n
}

// strategyCounts is what `--letters` was given: the number of cases by `<story id>:AC<label>`.
type strategyCounts map[string]int

var strategyCountForm = regexp.MustCompile(`^(S[0-9]+-[0-9]+\.[0-9]+:AC[0-9]+[a-z]?)=0*([0-9]{1,2})$`)

// strategyReadCounts reads the values of `--letters`. why is what is wrong with one of them.
func strategyReadCounts(given []string) (counts strategyCounts, why string) {
	counts = strategyCounts{}
	for _, g := range given {
		m := strategyCountForm.FindStringSubmatch(g)
		if m == nil {
			return nil, fmt.Sprintf("--letters %q is not <story id>:AC<label>=<number of cases>", g)
		}
		k := 0
		for _, c := range []byte(m[2]) {
			k = k*10 + int(c-'0')
		}
		if k > 26 {
			return nil, fmt.Sprintf("--letters %q asks for more cases than there are letters", g)
		}
		if _, twice := counts[m[1]]; twice {
			return nil, fmt.Sprintf("--letters names %s twice", m[1])
		}
		counts[m[1]] = k
	}
	return counts, ""
}

// strategyUnused lists, in order, the criteria `--letters` names that no story has.
func strategyUnused(counts strategyCounts, stories []strategyStory) (none []string) {
	there := map[string]bool{}
	for _, s := range stories {
		for _, ac := range s.ACs {
			there[s.ID+":"+ac.Label] = true
		}
	}
	for name := range counts {
		if !there[name] {
			none = append(none, name)
		}
	}
	sort.Strings(none)
	return none
}

// strategyDerive is the rows of one story's strategy table: for each criterion, in the order of the file, a
// row for each lettered case, or one row with the case `-`.
func strategyDerive(sprint string, s strategyStory, counts strategyCounts) (rows []record.StrategyRow) {
	for _, ac := range s.ACs {
		n := ac.Cases
		if k, ok := counts[s.ID+":"+ac.Label]; ok {
			n = k
		}
		id := "ST" + sprint + "-" + s.under() + "-" + ac.Label
		if n < 2 {
			rows = append(rows, record.StrategyRow{ID: id, Case: "-"})
			continue
		}
		for i := 0; i < n; i++ {
			rows = append(rows, record.StrategyRow{ID: id, Case: string(rune('a' + i))})
		}
	}
	return rows
}

// strategyMapping is the mapping rows of the strategy document for every story, in story order.
func strategyMapping(sprint string, stories []strategyStory, counts strategyCounts) (lines []string) {
	for _, s := range stories {
		for _, r := range strategyDerive(sprint, s, counts) {
			lines = append(lines, "| "+r.ID+" | "+r.Case+" | "+s.ID+" |")
		}
	}
	return lines
}

// strategyPaths is the paths findings name, each once, one a line.
func strategyPaths(fs []base.Finding) string {
	var out []string
	seen := map[string]bool{}
	for _, f := range fs {
		if !seen[f.Path] {
			seen[f.Path] = true
			out = append(out, base.ShownName(f.Path))
		}
	}
	return strings.Join(out, "\n")
}

// strategyShown is names as they are printed.
func strategyShown(names []string) []string {
	var out []string
	for _, n := range names {
		out = append(out, base.ShownName(n))
	}
	return out
}
