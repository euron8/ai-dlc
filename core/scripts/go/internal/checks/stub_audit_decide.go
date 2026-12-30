package checks

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
)

// The four things a deferred piece of work must say beside its marker, one rule name each.
const (
	StubRuleItemRef  = "element1-item-ref"  // no numbered carry-over item is cited
	StubRuleItemOpen = "element2-item-open" // the cited item is not in the backlog, or not open there
	StubRuleFileLine = "element3-file-line" // no path:line reference
	StubRuleReason   = "element4-reason"    // no deferral reason, or one that says too little
)

const (
	stubContext    = 5  // lines read before the marker's own
	stubVocabLines = 10 // lines before the marker's own that may name a test double
	stubReasonLen  = 20 // characters a reason has at least
	stubReasonInk  = 10 // of them not spaces
)

// Two readings of a character outside ASCII are possible: a letter or a separator of some language, or bytes
// that are neither. Where a pattern makes a line a marker, the reading that finds more is used; where it
// lets a line off, or counts it as one of the four elements, both readings must agree.

// stubWideSpaces is every separator outside ASCII, for use inside a character class.
const stubWideSpaces = `\x{85}\x{A0}\x{1680}\x{180E}\x{2000}-\x{200A}\x{2028}\x{2029}\x{202F}\x{205F}\x{3000}`

// A marker word stands alone: no ASCII letter, digit or underscore on either side.
func stubWord(alternatives string) *regexp.Regexp {
	return regexp.MustCompile(`(^|[^0-9A-Za-z_])(` + alternatives + `)([^0-9A-Za-z_]|$)`)
}

// stubOtherWords are the marker words besides `stub`, each of which is a deferral whatever is said around it.
const stubOtherWords = `TODO|FIXME|wired later`

var (
	stubCodeRE  = stubWord(`NotImplementedError`)
	stubProseRE = stubWord(`stub|` + stubOtherWords)
	stubOtherRE = stubWord(stubOtherWords)

	// A phase number is a topic label unless the line also says that something is absent.
	stubPhaseRE  = regexp.MustCompile(`Phase [0-9]`)
	stubAbsentRE = regexp.MustCompile(`([Dd]eferr|[Pp]ending|TBD|[Pp]laceholder|[Nn]ot yet|[Yy]et to be|[Nn]o [^[:space:]]+ yet|[Nn]ot (wired|implemented|deployed|available|supported|populated)|[Ww]ill (be|supply)|[Uu]ntil .* (deployed|lands|ships))`)

	// A negation right before `stub`, with at most two words between and no punctuation. The first form is
	// what lets the word off; the second finds the longest text any reading could take for one, in which a
	// word of unfinished work keeps the marker. A dash or a curly quote may stand before the negation.
	stubNegatedRE     = regexp.MustCompile(`(^|[^0-9A-Za-z_\x{80}-\x{10FFFF}]|[\x{2010}-\x{2027}\x{2030}-\x{205E}])([Nn]o|[Nn]ot|[Nn]on|[Nn]ever)[[:space:]-]+([A-Za-z]+[[:space:]]+){0,2}$`)
	stubNegatedWideRE = regexp.MustCompile(`(^|[^0-9A-Za-z_])([Nn]o|[Nn]ot|[Nn]on|[Nn]ever)[[:space:]` + stubWideSpaces + `-]+([A-Za-z\x{80}-\x{10FFFF}]+[[:space:]` + stubWideSpaces + `]+){0,2}$`)
	stubUnfinishedRE  = stubWord(`implemented|wired|deployed|available|supported|populated|done|finished|ready|yet|op|functional|working|real|longer|impl|behaviou?r|blocking|production|complete`)

	stubVocabRE = regexp.MustCompile(`(AsyncMock|MagicMock|Mock\(|monkeypatch|test double|patch\()`)

	stubItemRE     = regexp.MustCompile(`Item ([0-9]+)`)
	stubFileLineRE = regexp.MustCompile(`(^|[[:space:]` + stubWideSpaces + `])[^[:space:]` + stubWideSpaces + `]+:[0-9]+([[:space:]]|$)`)
	stubBacklogRE  = regexp.MustCompile(`^- Item ([0-9]+)`)
	// The status is a field in brackets, never a word of the title.
	stubOpenRE = regexp.MustCompile(`\((OPEN|IN SPRINT [0-9]+)\)([[:space:]]|[.,;]|$)`)
)

// stubPlain says whether a line is text every reading takes the same way: UTF-8 with no NUL byte. A line that
// is not can still hold a marker, and never counts in a marker's favour.
func stubPlain(line string) bool {
	return utf8.ValidString(line) && !strings.Contains(line, "\x00")
}

// stubLines splits a file into lines; a last line with no newline counts.
func stubLines(text string) []string {
	if text == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(text, "\n"), "\n")
}

// stubHot says whether a path from the root names a file the rule reads: program source or a workflow.
func stubHot(path string) bool {
	path = strings.TrimPrefix(path, "./")
	for _, end := range []string{".py", ".ts", ".tsx", ".js", ".sh", ".sql"} {
		if strings.HasSuffix(path, end) {
			return true
		}
	}
	return strings.HasPrefix(path, ".github/workflows/") && strings.HasSuffix(path, ".yml")
}

// stubTestPath says whether a path names a test file.
func stubTestPath(path string) bool {
	return strings.HasPrefix(path, "tests/") || strings.Contains(path, "/tests/") ||
		strings.HasPrefix(path, "test_") || strings.Contains(path, "/test_") ||
		strings.Contains(path, "_test.") || strings.Contains(path, ".test.") ||
		strings.HasSuffix(path, "/conftest.py")
}

// stubOffRoot says why a path cannot be taken as one from the project root; "" when it can.
func stubOffRoot(path string) string {
	switch {
	case path == "":
		return "an empty path"
	case strings.HasPrefix(path, "/"):
		return "an absolute path"
	}
	for _, step := range strings.Split(path, "/") {
		if step == ".." {
			return `a path with a ".." step`
		}
	}
	return ""
}

var stubOpeners = []string{"#", "//", "--"}

// stubComment is a line from its first comment opener on, "" when it has none. An opener after a quote is
// text in a string, not a comment.
func stubComment(line string) string {
	at := -1
	for _, o := range stubOpeners {
		i := strings.Index(line, o)
		if i < 0 || strings.ContainsAny(line[:i], `'"`) {
			continue
		}
		if at < 0 || i < at {
			at = i
		}
	}
	if at < 0 {
		return ""
	}
	return line[at:]
}

// stubNegated says whether the text before the word `stub` denies it: "no inline stub", and not "not yet
// done stub", which defers.
func stubNegated(before string) bool {
	return stubNegatedRE.MatchString(before) && !stubUnfinishedRE.MatchString(stubNegatedWideRE.FindString(before))
}

// stubLive says whether a comment that holds a marker word defers something. testDouble: it stands in a test
// file near the words for a test double, where a stub is such a double. Every `stub` must be let off.
func stubLive(comment string, testDouble bool) bool {
	if stubOtherRE.MatchString(comment) {
		return true
	}
	if testDouble {
		return false
	}
	rest := comment
	for {
		before, after, found := strings.Cut(rest, "stub")
		if !found {
			return false
		}
		rest = after
		// The word with the byte on either side, put to the marker pattern itself.
		word := before[max(0, len(before)-1):] + "stub" + after[:min(1, len(after))]
		if stubProseRE.MatchString(word) && !stubNegated(before) {
			return true
		}
	}
}

// stubMarker says whether lines[i] marks deferred work.
func stubMarker(path string, lines []string, i int) bool {
	line := lines[i]
	if stubCodeRE.MatchString(line) {
		return true // a word of the language counts on any line
	}
	if comment := stubComment(line); stubProseRE.MatchString(comment) {
		double := false
		if stubTestPath(path) {
			for _, l := range lines[max(0, i-stubVocabLines) : i+1] {
				double = double || (stubPlain(l) && stubVocabRE.MatchString(l))
			}
		}
		if stubLive(comment, double) {
			return true
		}
	}
	return stubPhaseRE.MatchString(line) && stubAbsentRE.MatchString(line)
}

// stubBlanks takes the separators off the front of s: ASCII ones only, or every kind.
func stubBlanks(s string, wide bool) string {
	for s != "" {
		r, n := utf8.DecodeRuneInString(s)
		if !stubBlank(r, wide) {
			break
		}
		s = s[n:]
	}
	return s
}

func stubBlank(r rune, wide bool) bool {
	switch {
	case r == ' ' || (r >= '\t' && r <= '\r'):
		return true
	case !wide:
		return false
	}
	switch r {
	case 0x85, 0xA0, 0x1680, 0x180E, 0x2028, 0x2029, 0x202F, 0x205F, 0x3000:
		return true
	}
	return r >= 0x2000 && r <= 0x200A
}

// stubReason judges one line as the deferral reason. tried: some reading takes it for a reason long enough,
// so it is the one that is judged; why is "" when it is a good one.
func stubReason(line string) (tried bool, why string) {
	text := stubBlanks(line, true)
	sure := stubPlain(line) && text == stubBlanks(line, false)
	for _, o := range stubOpeners {
		if after, ok := strings.CutPrefix(text, o); ok {
			if o == "#" {
				after = strings.TrimPrefix(strings.TrimPrefix(after, "#"), "#")
			}
			text = strings.TrimPrefix(after, " ")
			break
		}
	}
	rest, ok := strings.CutPrefix(text, "deferral-reason:")
	if !ok {
		return false, ""
	}
	narrow, wide := stubBlanks(rest, false), stubBlanks(rest, true)
	narrowOK := narrow != rest && len(narrow) >= stubReasonLen
	wideOK := wide != rest && utf8.RuneCountInString(wide) >= stubReasonLen
	if !narrowOK && !wideOK {
		return false, ""
	}
	if !narrowOK || !wideOK || !sure {
		return true, "the 'deferral-reason:' line is under the length floor, or is not plain text"
	}
	ink := 0
	for _, r := range wide {
		if !stubBlank(r, true) {
			ink++
		}
	}
	if ink < stubReasonInk {
		return true, fmt.Sprintf("the deferral reason carries %d non-whitespace characters, under the density floor of %d", ink, stubReasonInk)
	}
	return true, ""
}

// StubBacklog is the carry-over backlog. Why is "" when it was read, and says why it was not otherwise.
type StubBacklog struct {
	Lines []string
	Why   string
}

// open says whether the first line for an item gives it the status OPEN or IN SPRINT <n>.
func (b StubBacklog) open(item string) bool {
	for _, l := range b.Lines {
		if m := stubBacklogRE.FindStringSubmatch(l); m != nil && m[1] == item {
			return stubPlain(l) && stubOpenRE.MatchString(l)
		}
	}
	return false
}

// StubReport is what auditing one file found. Blocked is not "" when an item is cited and the backlog could
// not be read: the audit stopped there and is no answer.
type StubReport struct {
	Markers  int
	Findings []base.Finding
	Blocked  string
}

// StubAuditFile holds every marker of deferred work in one file to the four elements, in order; a marker is
// reported for the first it lacks. path is from the project root.
func StubAuditFile(path, text string, backlog StubBacklog) StubReport {
	var rep StubReport
	lines := stubLines(text)
	for i := range lines {
		if !stubMarker(path, lines, i) {
			continue
		}
		rep.Markers++
		block := lines[max(0, i-stubContext) : i+1]
		rule, why, blocked := stubElements(block, backlog)
		if blocked != "" {
			rep.Blocked = fmt.Sprintf("%s:%d %s", base.ShownName(path), i+1, blocked)
			return rep
		}
		if rule != "" {
			rep.Findings = append(rep.Findings, base.Finding{Rule: rule, Path: base.ShownName(path), Line: i + 1, Text: why})
		}
	}
	return rep
}

// stubElements returns the first element a marker's block lacks; rule "" when it has all four.
func stubElements(block []string, backlog StubBacklog) (rule, why, blocked string) {
	item := ""
	for _, l := range block {
		if m := stubItemRE.FindStringSubmatch(l); m != nil {
			if stubPlain(l) {
				item = m[1]
			}
			break
		}
	}
	if item == "" {
		return StubRuleItemRef, "the comment block cites no 'Item N' carry-over reference", ""
	}
	if backlog.Why != "" {
		return "", "", fmt.Sprintf("cites Item %s, and the backlog %s", item, backlog.Why)
	}
	if !backlog.open(item) {
		return StubRuleItemOpen, "Item " + item + " is absent from the backlog, or is not OPEN / IN SPRINT", ""
	}
	where := false
	for _, l := range block {
		where = where || (stubPlain(l) && stubFileLineRE.MatchString(l))
	}
	if !where {
		return StubRuleFileLine, "no 'path:digits' reference in the comment block", ""
	}
	for _, l := range block {
		if tried, why := stubReason(l); why != "" {
			return StubRuleReason, why, ""
		} else if tried {
			return "", "", ""
		}
	}
	return StubRuleReason, "no 'deferral-reason:' line, or its body is under the length floor", ""
}

// stubArgs is the parsed command line.
type stubArgs struct {
	Root, Backlog, Manifest string
	Base, Head              string // a comparison of two commits; Base "" when paths were given
	Paths                   []string
}

// stubParse reads the arguments; a non-empty why says what is wrong with them.
func stubParse(args []string) (a stubArgs, why string) {
	a.Head = "HEAD"
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch arg {
		case "--root", "--backlog", "--manifest", "--changed-from":
			if i+1 >= len(args) || args[i+1] == "" {
				return a, arg + " needs a value"
			}
			i++
			switch arg {
			case "--root":
				a.Root = args[i]
			case "--backlog":
				a.Backlog = args[i]
			case "--manifest":
				a.Manifest = args[i]
			default:
				a.Base = args[i]
				if i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
					i++
					a.Head = args[i]
				}
			}
		default:
			if arg == "-h" || strings.HasPrefix(arg, "--") {
				return a, "unknown option " + strconv.Quote(arg)
			}
			if off := stubOffRoot(arg); off != "" {
				return a, off + " was given (" + strconv.Quote(arg) + "); name each file from the project root"
			}
			a.Paths = append(a.Paths, arg)
		}
	}
	switch {
	case a.Backlog != "" && strings.HasPrefix(a.Backlog, "/"):
		return a, "--backlog is a path from the project root, not an absolute one"
	case a.Base != "" && len(a.Paths) > 0:
		return a, "--changed-from and explicit paths are mutually exclusive"
	case a.Head == "" || strings.HasPrefix(a.Base, "-"):
		return a, "--changed-from needs the names of commits"
	}
	return a, ""
}

// stubCounts is what a run looked at.
type stubCounts struct {
	Given, Hot, Markers, Findings int
	Exempt, Unresolved, Missing   []string // paths as printed
	Audited                       int
}

func (c stubCounts) line() string {
	return fmt.Sprintf("%d path(s) given, %d hot-path, %d dropped upstream-owned, %d resolver-undetermined (in scope), %d not there, %d audited, %d stub marker(s) examined, %d finding(s)",
		c.Given, c.Hot, len(c.Exempt), len(c.Unresolved), len(c.Missing), c.Audited, c.Markers, c.Findings)
}

// values is the same for a caller of base.Call; the path lists have one path a line.
func (c stubCounts) values() map[string]string {
	return map[string]string{
		"given":            strconv.Itoa(c.Given),
		"hot":              strconv.Itoa(c.Hot),
		"exempt":           strconv.Itoa(len(c.Exempt)),
		"unresolved":       strconv.Itoa(len(c.Unresolved)),
		"missing":          strconv.Itoa(len(c.Missing)),
		"audited":          strconv.Itoa(c.Audited),
		"markers":          strconv.Itoa(c.Markers),
		"findings":         strconv.Itoa(c.Findings),
		"exempt-paths":     strings.Join(c.Exempt, "\n"),
		"unresolved-paths": strings.Join(c.Unresolved, "\n"),
		"missing-paths":    strings.Join(c.Missing, "\n"),
	}
}
