package round

import (
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/seal"
)

// The reading of one review shard: one pass, line by line, over the bytes. It is a different reader from the
// adversarial one: findings are `#### ` headings under containers, and hand-overs are read.

// mergeReviewValue is a `label: value` line that a shard carries exactly once.
type mergeReviewValue struct {
	Count int    // how many such lines stand outside fences
	Text  string // the first line's value, trimmed; "-" for an empty value or no line
	Word  string // the first word of Text: what a check compares
}

// mergeReviewFinding is one `#### ` heading under `## Findings`.
type mergeReviewFinding struct {
	Line         int
	PartsLines   int    // how many `parts:` lines it carries
	Parts        string // the last `parts:` value with every blank removed; "-" for none
	HandOvers    int    // how many `handover:` lines it carries
	HandOverRuns int    // how many `handover-run:` lines it carries
}

// mergeReviewHandLine is one `handover: <AC>` line inside a finding, or, with Run, one
// `handover-run: <ordinal> <AC> <result>` line.
type mergeReviewHandLine struct {
	Run     bool
	Line    int
	Finding int      // the line of the finding heading it stands under
	Words   []string // the blank-separated words of its value; "-" alone for an empty value
}

// mergeReviewShard is what mergeReviewParse read. A line number is 0 when there is no such line.
type mergeReviewShard struct {
	Findings    []mergeReviewFinding  // in file order; the finding count is their number
	Hands       []mergeReviewHandLine // both kinds in file order: the first bad one is the refusal
	ReviewedSha mergeReviewValue
	Verdict     mergeReviewValue
	Declared    mergeReviewValue // `handovers: <n>`; blanks inside the value read as "_"
	HasFindings bool             // a `## Findings` section is there
	StrayParts  int              // first `parts:` line that stands in no finding
	StrayHand   int              // first hand-over line that stands in no finding
	BadHand     int              // first malformed hand-over line
	Criteria    int              // how many Acceptance Criteria sections
	Deferred    int              // how many Deferred sections
	Critical    int              // findings under the Critical container
	Important   int              // findings under the Important container
	Unclassed   int              // first finding with no container above it
}

// HandOverCount is how many `handover:` lines stand in findings: what a part shard's declared count must equal.
func (s mergeReviewShard) HandOverCount() int {
	n := 0
	for _, h := range s.Hands {
		if !h.Run {
			n++
		}
	}
	return n
}

var (
	mergeReviewFindingsRE = regexp.MustCompile(`^## Findings[ \t]*$`)
	mergeReviewCriteriaRE = regexp.MustCompile(`^###?[ \t]+acceptance criteria`)
	mergeReviewDeferredRE = regexp.MustCompile(`^###?[ \t]+deferred`)
	mergeReviewStrayHand  = regexp.MustCompile(`^[ \t]*([-*+][ \t]+)?handover(-run)?[ \t]*:`)
	mergeReviewBadHand    = regexp.MustCompile("^[ \t>*_`+-]*([0-9]+\\.[ \t]*)?[ \t>*_`+-]*hand[- ]?over(-run)?[*_` \t]*:" +
		`|^([0-9]+\.[ \t]+)?hand-?over[^a-z0-9]+[a-z0-9][a-z0-9._-]*[0-9][a-z0-9._-]*([^a-z0-9._-]|$)` +
		`|^([0-9]+\.[ \t]+)?hand-?over-run[^a-z0-9]+[0-9]+[^a-z0-9]+[a-z0-9]`)
	mergeReviewStrayParts = regexp.MustCompile(`^[ \t]*([-*+][ \t]+)?parts:`)
)

// mergeReviewText is the bytes as the checks read them: a line ends for them at its first NUL.
func mergeReviewText(data []byte) []byte {
	if !strings.Contains(string(data), "\x00") {
		return data
	}
	lines := strings.Split(string(data), "\n")
	for i, l := range lines {
		lines[i], _, _ = strings.Cut(l, "\x00")
	}
	return []byte(strings.Join(lines, "\n"))
}

// mergeReviewLines is the lines of mergeReviewText.
func mergeReviewLines(data []byte) []string { return mergeAdvLines(mergeReviewText(data)) }

// mergeReviewNoBlanks removes every blank and tab.
func mergeReviewNoBlanks(s string) string {
	return strings.NewReplacer(" ", "", "\t", "").Replace(s)
}

// mergeReviewSquash replaces every run of blanks and tabs with one "_".
func mergeReviewSquash(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != ' ' && s[i] != '\t' {
			b.WriteByte(s[i])
		} else if i == 0 || (s[i-1] != ' ' && s[i-1] != '\t') {
			b.WriteByte('_')
		}
	}
	return b.String()
}

// mergeReviewDash is s, or "-" when it is empty.
func mergeReviewDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

// mergeReviewFence follows code fences. A fence opens on a run of three or more backticks (no other backtick
// on the line) or tildes, and closes on a line holding nothing but a run of the same character at least as
// long.
type mergeReviewFence struct {
	open bool
	char byte
	size int
}

// Skip takes the next line and says whether it is a fence line or stands inside a fence.
func (f *mergeReviewFence) Skip(line string) bool {
	if f.open {
		if mergeAdvFenceEnd.MatchString(line) {
			if run := mergeReviewNoBlanks(line); run[0] == f.char && len(run) >= f.size {
				f.open = false
			}
		}
		return true
	}
	if !mergeAdvFenceStart.MatchString(line) {
		return false
	}
	rest := strings.TrimLeft(line, " \t")
	f.open, f.char, f.size = true, rest[0], len(mergeAdvFenceRun.FindString(rest))
	return true
}

// mergeReviewUnder says whether a container heading's text, in small letters, opens with the container name:
// the name must end where a word ends.
func mergeReviewUnder(text, name string) bool {
	n := base.LowerASCII(name)
	if n == "" || !strings.HasPrefix(text, n) {
		return false
	}
	if len(text) == len(n) {
		return true
	}
	c := text[len(n)]
	return !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9')
}

// mergeReviewParse reads a review shard. critical and important are the first two container names of the role
// file's template, "" when it declares none: then no finding is classed.
func mergeReviewParse(data []byte, critical, important string) mergeReviewShard {
	var (
		s         mergeReviewShard
		fence     mergeReviewFence
		in        bool   // under `## Findings`
		container string // "critical", "important" or ""
		under     bool   // a `### ` heading stands above in this section
		open      = -1   // index of the finding being read
	)
	once := func(v *mergeReviewValue, line, label string, squash bool) {
		if !strings.HasPrefix(line, label) {
			return
		}
		if v.Count++; v.Count > 1 {
			return
		}
		v.Text = strings.Trim(line[len(label):], " \t")
		if squash {
			v.Text = mergeReviewSquash(v.Text)
		}
	}
	hand := func(run bool, value string, nr int) {
		w := base.FieldsBlank(value)
		if len(w) == 0 {
			w = []string{"-"}
		}
		s.Hands = append(s.Hands, mergeReviewHandLine{Run: run, Line: nr, Finding: s.Findings[open].Line, Words: w})
	}
	for i, line := range mergeReviewLines(data) {
		nr := i + 1
		if fence.Skip(line) {
			continue
		}
		once(&s.ReviewedSha, line, "reviewed-sha:", false)
		once(&s.Verdict, line, "shard-verdict:", false)
		once(&s.Declared, line, "handovers:", true)
		lower := base.LowerASCII(line)
		if mergeReviewCriteriaRE.MatchString(lower) {
			s.Criteria++
		}
		if mergeReviewDeferredRE.MatchString(lower) {
			s.Deferred++
		}
		switch {
		case strings.HasPrefix(line, "## "):
			open = -1
			in = mergeReviewFindingsRE.MatchString(line)
			s.HasFindings = s.HasFindings || in
			container, under = "", false
			continue
		case strings.HasPrefix(line, "### "):
			open = -1
			under = true
			text := strings.TrimLeft(lower[len("###"):], " \t")
			switch {
			case mergeReviewUnder(text, critical):
				container = "critical"
			case mergeReviewUnder(text, important):
				container = "important"
			default:
				container = ""
			}
			continue
		case in && strings.HasPrefix(line, "#### "):
			s.Findings = append(s.Findings, mergeReviewFinding{Line: nr, Parts: "-"})
			open = len(s.Findings) - 1
			if !under && s.Unclassed == 0 {
				s.Unclassed = nr
			}
			switch container {
			case "critical":
				s.Critical++
			case "important":
				s.Important++
			}
			continue
		case open >= 0 && strings.HasPrefix(line, "parts:"):
			s.Findings[open].PartsLines++
			s.Findings[open].Parts = mergeReviewDash(mergeReviewNoBlanks(line[len("parts:"):]))
			continue
		case open >= 0 && strings.HasPrefix(line, "handover:"):
			s.Findings[open].HandOvers++
			hand(false, line[len("handover:"):], nr)
			continue
		case open >= 0 && strings.HasPrefix(line, "handover-run:"):
			s.Findings[open].HandOverRuns++
			hand(true, line[len("handover-run:"):], nr)
			continue
		}
		if mergeReviewStrayHand.MatchString(lower) {
			if s.StrayHand == 0 {
				s.StrayHand = nr
			}
			continue
		}
		if s.BadHand == 0 && mergeReviewBadHand.MatchString(lower) {
			s.BadHand = nr
		}
		if s.StrayParts == 0 && mergeReviewStrayParts.MatchString(line) {
			s.StrayParts = nr
		}
	}
	for _, v := range []*mergeReviewValue{&s.ReviewedSha, &s.Verdict, &s.Declared} {
		v.Text = mergeReviewDash(v.Text)
		v.Word = base.FieldsBlank(v.Text)[0]
	}
	return s
}

// mergeReviewSameSet says whether a column-0 `<label>:` line outside a fence cites exactly the wanted ordinals.
// Order, padding and repeats on the line are free; want holds each ordinal once.
func mergeReviewSameSet(data []byte, label string, want []string) bool {
	wanted := map[string]bool{}
	n := 0
	for _, w := range want {
		if w != "" {
			wanted[mergeAdvNumber(w)] = true
			n++
		}
	}
	var fence mergeReviewFence
	for _, line := range mergeReviewLines(data) {
		if fence.Skip(line) || !strings.HasPrefix(line, label+":") {
			continue
		}
		got := map[string]bool{}
		ok := true
		for _, c := range strings.FieldsFunc(line[len(label)+1:], func(r rune) bool { return r == ' ' || r == ',' || r == '\t' }) {
			if strings.Trim(c, "0123456789") != "" {
				continue
			}
			c = mergeAdvNumber(c)
			got[c] = true
			ok = ok && wanted[c]
		}
		if ok && len(got) == n {
			return true
		}
	}
	return false
}

// mergeReviewMarkLabel opens a shard's completion marker.
const mergeReviewMarkLabel = "seat-complete: "

// mergeReviewMark is the words of a shard's completion marker.
type mergeReviewMark struct {
	There    bool   // the file's last non-blank line opens with the marker's label
	Shard    string // its fourth word: the shard it names
	Keys     int    // how many `key=` words it carries
	Key      string // the last one's value
	HasSha   bool   // the last non-blank line carries a `sha=` word, marker or not
	Sha      string // the last one's value
	Findings string // the count it ends in; "-" for none
}

var mergeReviewMarkCount = regexp.MustCompile(`findings=([0-9]+)[ \t]*$`)

// mergeReviewMarkRead reads the last non-blank line of a shard, whatever fence is open there.
func mergeReviewMarkRead(data []byte) mergeReviewMark {
	line := seal.LastLine(mergeReviewText(data))
	m := mergeReviewMark{There: strings.HasPrefix(line, mergeReviewMarkLabel), Findings: "-"}
	for i, w := range base.FieldsBlank(line) {
		if m.There && i == 3 {
			m.Shard = w
		}
		if v, ok := strings.CutPrefix(w, "key="); ok && m.There {
			m.Keys++
			m.Key = v
		}
		if v, ok := strings.CutPrefix(w, "sha="); ok {
			m.HasSha, m.Sha = true, v
		}
	}
	if c := mergeReviewMarkCount.FindStringSubmatch(line); c != nil {
		m.Findings = c[1]
	}
	return m
}

var mergeReviewMarkFence = regexp.MustCompile("^[ \t]*(```+|~~~+)")

// mergeReviewHasMarker says whether a file ends in a completion marker: its last non-blank line opens with the
// label, holds no carriage return and stands in no open fence.
func mergeReviewHasMarker(data []byte) bool {
	text := mergeReviewText(data)
	var open byte
	size := 0
	for _, line := range mergeAdvLines(text) {
		head := mergeReviewMarkFence.FindString(line)
		if head == "" {
			continue
		}
		run, rest := strings.TrimLeft(head, " \t"), line[len(head):]
		switch {
		case open == 0:
			if run[0] != '`' || !strings.Contains(rest, "`") {
				open, size = run[0], len(run)
			}
		case run[0] == open && len(run) >= size && strings.Trim(rest, " \t\r") == "":
			open, size = 0, 0
		}
	}
	last := seal.LastLine(text)
	return open == 0 && !strings.Contains(last, "\r") && strings.HasPrefix(last, mergeReviewMarkLabel)
}

// What a marker's hash says about the text above it.
const (
	mergeReviewSealed    = "sealed" // the hash is that of the text
	mergeReviewBroken    = "broken" // it is another one, or empty
	mergeReviewNoMarkSha = "legacy" // the last line names no hash
)

// mergeReviewSealOf compares the hash on a file's last line with the text above that line.
func mergeReviewSealOf(data []byte) string {
	m := mergeReviewMarkRead(data)
	switch {
	case !m.HasSha:
		return mergeReviewNoMarkSha
	case m.Sha != "" && m.Sha == seal.BodyHash(mergeReviewText(data), false):
		return mergeReviewSealed
	}
	return mergeReviewBroken
}
